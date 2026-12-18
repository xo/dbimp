package elasticsearch

import "net/http"

// WrapTransport replaces the transport of the client of c with the one that f
// returns for it, so that a test can count the requests that the connector
// sends.
func (c *Connector) WrapTransport(f func(http.RoundTripper) http.RoundTripper) {
	c.client.Transport = f(c.client.Transport)
}
