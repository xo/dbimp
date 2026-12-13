package dbimp

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// The keys of the query of a DSN that set up TLS. A driver that takes the key
// tls takes these three too, and each of them needs tls=true.
const (
	KeyTLS           = "tls"
	KeyTLSCA         = "tls_ca"
	KeyTLSServerName = "tls_server_name"
	KeyTLSSkipVerify = "tls_skip_verify"
)

// TLS holds the options of a TLS connection, beyond the choice to use TLS.
// The zero value checks the certificate of the server against the system
// roots and against the host of the DSN.
//
// A server that a tunnel or a port forward reaches has a certificate for the
// name of the service, not for the address that the caller dials. ServerName
// and CA keep the check complete in that case. SkipVerify turns the check
// off, so a caller sets it only for a server that it cannot verify.
type TLS struct {
	// CA is the PEM text of the certificates that sign the certificate of
	// the server. When it is set, the driver trusts these certificates and
	// no others, and it ignores the system roots. The key tls_ca takes the
	// PEM text, or the path of a file that holds it, and ParseTLS reads the
	// file, so CA always holds the text.
	CA string
	// ServerName is the name that the certificate of the server must hold.
	// It is also the name that the driver sends in the handshake. It is the
	// host of the DSN when it is empty.
	ServerName string
	// SkipVerify is true to accept any certificate. The connection is
	// encrypted, but it is open to a man in the middle.
	SkipVerify bool
}

// ParseTLS reads the keys tls_ca, tls_server_name and tls_skip_verify of q.
// The query must come from NewQuery with the three keys known. enabled is the
// value of the key tls: a key of TLS with TLS off is an error, because it
// would have no effect and the caller would think that the check is on. A CA
// together with SkipVerify is an error too, because the one contradicts the
// other.
func ParseTLS(q Query, enabled bool) (TLS, error) {
	t := TLS{
		CA:         q.String(KeyTLSCA, ""),
		ServerName: q.String(KeyTLSServerName, ""),
	}
	var err error
	if t.SkipVerify, err = q.Bool(KeyTLSSkipVerify, false); err != nil {
		return TLS{}, err
	}
	for _, key := range []string{KeyTLSCA, KeyTLSServerName, KeyTLSSkipVerify} {
		if q.Has(key) && !enabled {
			return TLS{}, fmt.Errorf("parsing key %q: it needs %s=true: %w", key, KeyTLS, ErrInvalidValue)
		}
	}
	if q.Has(KeyTLSCA) && t.CA == "" {
		return TLS{}, fmt.Errorf("parsing key %q: the value is empty: %w", KeyTLSCA, ErrInvalidValue)
	}
	if q.Has(KeyTLSServerName) && t.ServerName == "" {
		return TLS{}, fmt.Errorf("parsing key %q: the value is empty: %w", KeyTLSServerName, ErrInvalidValue)
	}
	if t.CA != "" && !strings.Contains(t.CA, "-----BEGIN") {
		//nolint:gosec // The caller names the file with tls_ca, as a person names a CA file for any client.
		b, err := os.ReadFile(t.CA)
		if err != nil {
			return TLS{}, fmt.Errorf("parsing key %q: reading the file: %w: %w", KeyTLSCA, ErrInvalidValue, err)
		}
		t.CA = string(b)
	}
	if t.CA != "" && t.SkipVerify {
		return TLS{}, fmt.Errorf("parsing key %q: %s and %s together: %w", KeyTLSCA, KeyTLSCA, KeyTLSSkipVerify, ErrInvalidValue)
	}
	if _, err := t.Config(true); err != nil {
		return TLS{}, err
	}
	return t, nil
}

// Values sets the keys of t in v, for the DSN of a driver. It sets a key only
// when its value is not the zero value.
func (t TLS) Values(v url.Values) {
	if t.CA != "" {
		v.Set(KeyTLSCA, t.CA)
	}
	if t.ServerName != "" {
		v.Set(KeyTLSServerName, t.ServerName)
	}
	if t.SkipVerify {
		v.Set(KeyTLSSkipVerify, strconv.FormatBool(true))
	}
}

// Config returns the configuration for the transport of a connector. It
// returns nil when enabled is false, and then the transport speaks plain
// HTTP. The minimum version is TLS 1.2.
func (t TLS) Config(enabled bool) (*tls.Config, error) {
	if !enabled {
		return nil, nil
	}
	cfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: t.ServerName,
	}
	if t.CA != "" {
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM([]byte(t.CA)) {
			return nil, fmt.Errorf("reading the certificates of %s: no certificate in PEM form: %w", KeyTLSCA, ErrInvalidValue)
		}
		cfg.RootCAs = pool
	}
	//nolint:gosec // The caller asks for it with tls_skip_verify, for a server that it cannot verify.
	cfg.InsecureSkipVerify = t.SkipVerify
	return cfg, nil
}
