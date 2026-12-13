package elasticsearch_test

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/xo/dbimp"
	"github.com/xo/dbimp/dbimptest"
	"github.com/xo/dbimp/elasticsearch"
)

// tlsDSN returns the DSN of a server at addr with the query.
func tlsDSN(addr, query string) string {
	return "elasticsearch://" + addr + "?" + query
}

func TestTLSOptionsRoundTrip(t *testing.T) {
	t.Parallel()
	_, ca := dbimptest.TLSServer(t, "svc.ns.svc", http.NotFoundHandler())
	dsn := tlsDSN("127.0.0.1:1", "tls=true&tls_ca="+url.QueryEscape(ca)+"&tls_server_name=svc.ns.svc")
	cfg, err := elasticsearch.ParseDSN(dsn)
	if err != nil {
		t.Fatalf("ParseDSN = %v", err)
	}
	if want := (dbimp.TLS{CA: ca, ServerName: "svc.ns.svc"}); cfg.TLSOptions != want {
		t.Fatalf("TLSOptions = %+v, want %+v", cfg.TLSOptions, want)
	}
	back, err := elasticsearch.ParseDSN(cfg.FormatDSN())
	if err != nil || back.TLSOptions != cfg.TLSOptions {
		t.Errorf("ParseDSN(FormatDSN) = %+v, %v, want %+v", back, err, cfg.TLSOptions)
	}
	skip, err := elasticsearch.ParseDSN(tlsDSN("h", "tls=true&tls_skip_verify=true"))
	if err != nil || !skip.TLSOptions.SkipVerify {
		t.Errorf("ParseDSN(skip) = %+v, %v", skip, err)
	}
}

func TestTLSOptionsRefused(t *testing.T) {
	t.Parallel()
	for _, query := range []string{
		"tls_server_name=svc.ns.svc",
		"tls_skip_verify=true",
		"tls_ca=x",
		"tls=true&tls_ca=-----BEGIN+nothing",
		"tls=true&tls_skip_verify=maybe",
		"tls=true&tls_server_name=",
	} {
		if _, err := elasticsearch.ParseDSN(tlsDSN("h", query)); !errors.Is(err, dbimp.ErrInvalidValue) {
			t.Errorf("ParseDSN(%q) = %v, want ErrInvalidValue", query, err)
		}
	}
}

// TestTLSOptionsCheckTheCertificate dials a server whose certificate names
// a Service, at 127.0.0.1, as a port forward does. A certificate error means
// that the check ran. Any other error is the fake answer, which is not the
// subject.
func TestTLSOptionsCheckTheCertificate(t *testing.T) {
	t.Parallel()
	const name = "svc.ns.svc"
	srv, ca := dbimptest.TLSServer(t, name, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{}"))
	}))
	addr := srv.Listener.Addr().String()
	esc := url.QueryEscape(ca)
	for _, tt := range []struct {
		name, query string
		verified    bool
	}{
		{"no options", "tls=true", false},
		{"the name only", "tls=true&tls_server_name=" + name, false},
		{"the authority only", "tls=true&tls_ca=" + esc, false},
		{"the authority and a wrong name", "tls=true&tls_ca=" + esc + "&tls_server_name=other.ns.svc", false},
		{"the authority and the name", "tls=true&tls_ca=" + esc + "&tls_server_name=" + name, true},
		{"skip", "tls=true&tls_skip_verify=true", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg, err := elasticsearch.ParseDSN(tlsDSN(addr, tt.query))
			if err != nil {
				t.Fatalf("ParseDSN = %v", err)
			}
			c := elasticsearch.NewConnector(*cfg)
			db := sql.OpenDB(c)
			defer db.Close()
			err = db.PingContext(context.Background())
			sawCert := err != nil && strings.Contains(err.Error(), "certificate")
			if tt.verified && sawCert {
				t.Errorf("Ping = %v, want no error about the certificate", err)
			}
			if !tt.verified && !sawCert {
				t.Errorf("Ping = %v, want an error about the certificate", err)
			}
		})
	}
}

func TestTLSOptionsErrorComesOutOfConnect(t *testing.T) {
	t.Parallel()
	c := elasticsearch.NewConnector(elasticsearch.Config{Host: "127.0.0.1", Port: 1, TLS: true, TLSOptions: dbimp.TLS{CA: "not a certificate"}})
	if _, err := c.Connect(context.Background()); !errors.Is(err, dbimp.ErrInvalidValue) {
		t.Errorf("Connect = %v, want ErrInvalidValue", err)
	}
}
