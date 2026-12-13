package dbimp_test

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xo/dbimp"
	"github.com/xo/dbimp/dbimptest"
)

// tlsQuery returns the query of a DSN with the keys of TLS known.
func tlsQuery(t *testing.T, raw string) dbimp.Query {
	t.Helper()
	q, err := dbimp.NewQuery(&url.URL{RawQuery: raw}, dbimp.KeyTLS, dbimp.KeyTLSCA, dbimp.KeyTLSServerName, dbimp.KeyTLSSkipVerify)
	if err != nil {
		t.Fatalf("NewQuery(%q) = %v", raw, err)
	}
	return q
}

func TestTLSChecksTheCertificate(t *testing.T) {
	t.Parallel()
	const name = "db-es-http.ns.svc"
	srv, ca := dbimptest.TLSServer(t, name, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	for _, tt := range []struct {
		name string
		tls  dbimp.TLS
		ok   bool
	}{
		{"no options", dbimp.TLS{}, false},
		{"the name only", dbimp.TLS{ServerName: name}, false},
		{"the authority only", dbimp.TLS{CA: ca}, false},
		{"the authority and a wrong name", dbimp.TLS{CA: ca, ServerName: "other.ns.svc"}, false},
		{"the authority and the name", dbimp.TLS{CA: ca, ServerName: name}, true},
		{"skip", dbimp.TLS{SkipVerify: true}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg, err := tt.tls.Config(true)
			if err != nil {
				t.Fatalf("Config = %v", err)
			}
			tr := dbimp.NewTransport(cfg)
			defer tr.CloseIdleConnections()
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL, nil)
			if err != nil {
				t.Fatalf("NewRequestWithContext = %v", err)
			}
			res, err := dbimp.NewClient(tr, false).Do(req)
			if tt.ok {
				if err != nil {
					t.Fatalf("Get = %v, want nil", err)
				}
				_ = res.Body.Close()
				return
			}
			if err == nil {
				_ = res.Body.Close()
				t.Fatal("Get took a certificate that it cannot verify")
			}
			if !strings.Contains(err.Error(), "certificate") {
				t.Errorf("Get = %v, want an error about the certificate", err)
			}
		})
	}
}

func TestTLSConfigOff(t *testing.T) {
	t.Parallel()
	cfg, err := dbimp.TLS{CA: "x", SkipVerify: true}.Config(false)
	if cfg != nil || err != nil {
		t.Errorf("Config(false) = %v, %v, want nil, nil", cfg, err)
	}
}

func TestParseTLS(t *testing.T) {
	t.Parallel()
	_, ca := dbimptest.TLSServer(t, "a.b.svc", http.NotFoundHandler())
	file := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(file, []byte(ca), 0o600); err != nil {
		t.Fatal(err)
	}
	escaped := url.QueryEscape(ca)
	for _, tt := range []struct {
		raw     string
		enabled bool
		want    dbimp.TLS
		err     error
	}{
		{"", true, dbimp.TLS{}, nil},
		{"", false, dbimp.TLS{}, nil},
		{"tls_server_name=a.b.svc", true, dbimp.TLS{ServerName: "a.b.svc"}, nil},
		{"tls_skip_verify=true", true, dbimp.TLS{SkipVerify: true}, nil},
		{"tls_ca=" + escaped + "&tls_server_name=a.b.svc", true, dbimp.TLS{CA: ca, ServerName: "a.b.svc"}, nil},
		{"tls_ca=" + url.QueryEscape(file), true, dbimp.TLS{CA: ca}, nil},
		{"tls_server_name=a.b.svc", false, dbimp.TLS{}, dbimp.ErrInvalidValue},
		{"tls_skip_verify=true", false, dbimp.TLS{}, dbimp.ErrInvalidValue},
		{"tls_ca=" + escaped, false, dbimp.TLS{}, dbimp.ErrInvalidValue},
		{"tls_ca=" + escaped + "&tls_skip_verify=true", true, dbimp.TLS{}, dbimp.ErrInvalidValue},
		{"tls_ca=", true, dbimp.TLS{}, dbimp.ErrInvalidValue},
		{"tls_server_name=", true, dbimp.TLS{}, dbimp.ErrInvalidValue},
		{"tls_skip_verify=maybe", true, dbimp.TLS{}, dbimp.ErrInvalidValue},
		{"tls_ca=-----BEGIN+nothing", true, dbimp.TLS{}, dbimp.ErrInvalidValue},
		{"tls_ca=" + url.QueryEscape(filepath.Join(t.TempDir(), "none.pem")), true, dbimp.TLS{}, dbimp.ErrInvalidValue},
	} {
		got, err := dbimp.ParseTLS(tlsQuery(t, tt.raw), tt.enabled)
		if !errors.Is(err, tt.err) {
			t.Errorf("ParseTLS(%.40q, %v) error = %v, want %v", tt.raw, tt.enabled, err, tt.err)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseTLS(%.40q, %v) = %+v, want %+v", tt.raw, tt.enabled, got, tt.want)
		}
	}
}

func TestTLSValuesRoundTrip(t *testing.T) {
	t.Parallel()
	_, ca := dbimptest.TLSServer(t, "a.b.svc", http.NotFoundHandler())
	want := dbimp.TLS{CA: ca, ServerName: "a.b.svc"}
	v := url.Values{}
	want.Values(v)
	got, err := dbimp.ParseTLS(tlsQuery(t, v.Encode()), true)
	if err != nil || got != want {
		t.Errorf("ParseTLS(Values) = %+v, %v, want %+v", got, err, want)
	}
	v = url.Values{}
	dbimp.TLS{}.Values(v)
	if len(v) != 0 {
		t.Errorf("Values of the zero value = %v, want none", v)
	}
	dbimp.TLS{SkipVerify: true}.Values(v)
	if v.Get(dbimp.KeyTLSSkipVerify) != "true" {
		t.Errorf("Values of SkipVerify = %v", v)
	}
}
