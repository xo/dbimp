# D238. Four drivers take the options tls_ca, tls_server_name and tls_skip_verify

Status: Decided on 2026-12-14.

The `dbfwd` session forwards a database on Kubernetes to a local port and gives `usql` a URL such as
`https://elastic:...@127.0.0.1:41234/?tls=true`. Some operators serve TLS on that endpoint. These are ECK for
Elasticsearch, OpenSearch with `spec.security.tls.http`, Solr with TLS, and kube-arangodb. The certificate names the
cluster Service, for example `<name>-es-http.<ns>.svc`, and not `127.0.0.1`. A driver that checks the certificate
refuses the connection, and the `dbfwd` fixtures turned TLS off.

A maintainer decided on 2026-12-14 that the drivers `elasticsearch`, `opensearch`, `solr` and `arangodb` take three more keys
in the query of the DSN, and that the check of the certificate stays on unless a person turns it off. Each key needs
`tls=true`, and a DSN that sets one with TLS off is refused, because the key would have no effect and the caller
would think that the check is on.

- `tls_server_name=<name>`: the name that the certificate must hold. The driver also sends it in the handshake. The
  default is the host of the DSN.
- `tls_ca=<PEM text or the path of a file>`: the certificates that sign the certificate of the server. The driver
  trusts these and no others, and ignores the system roots. The driver reads a file when the value has no `-----BEGIN`,
  and then the Config holds the text, so `FormatDSN` writes the text. `dbfwd` passes the PEM text, because a CA
  certificate is not a secret and a text needs no temporary file.
- `tls_skip_verify=true`: accept any certificate. The connection is encrypted and open to a man in the middle. It is
  a last resort for a certificate that the caller cannot find. A tool must never set it by default. `tls_ca` and
  `tls_skip_verify` together are refused.

`tls_ca` with `tls_server_name` is the complete and safe form. `tls_server_name` alone works only when the certificate
chains to a system root, which an operator certificate does not.

## Where it is written

The root package holds one type, `dbimp.TLS`, with `ParseTLS`, `Values` and `Config`, so that the four drivers agree
(D4). Each driver has the field `Config.TLSOptions`. An error in the options of a `Config` that a caller built by
hand comes out of `Connect`, because `NewConnector` returns no error. The test server of `dbimptest.TLSServer` has a
certificate for a name that holds no IP address, as a Service has, and the tests dial it at `127.0.0.1`.

Other drivers that take `tls` do not have the keys. A maintainer or a consumer adds them in a later decision, with the same
helper.
