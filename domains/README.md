# Domains

Build from the repository root with `docker build -f domains/Dockerfile -t domains .`.
Run `go test ./domains` and `go vet ./domains` with Go 1.27.
HTTP listens on `PORT` (default 8080) and echoes the original path and query, including HTTP-01 challenges.

## Gateway domains

In `gateway_domains.spec.ts`, use the published image by digest instead of Python and set the entrypoint to `domains gateway NAME`, for example `domains gateway Shop`. Keep the HTTP and internal port at 8080. A GET of `/products?q=x` returns `Shop /products?q=x`. On 8444 the process serves a fresh self-signed P-256 certificate with CN `application.test`. Its key never leaves memory. The TLS response body is the visitor address or `none`, without a newline.

Replace the Python network check with `kubectl exec ... -c web -- domains probe LOCAL PEER`. Pass the API service name and the other Environment's fully qualified service name, without ports. The probe prints the HTTPS status from `https://example.com/`, then the body from `http://LOCAL:8080/`. Keep the assertion for `200` followed by `Api /` on the next line. It resolves `PEER` and `kubernetes.default.svc.cluster.local` over IPv4 and tries TCP ports 8080 and 443 respectively. It prints `HOST blocked` for each failed connection. A DNS failure, a successful connection to either restricted target or a failed HTTP check exits nonzero. A failed dial alone cannot distinguish network policy from a stopped service.

## Custom domains

For the wildcard passthrough application in `custom_domains.spec.ts`, select this image instead of the Node fixture. Replace `ownTlsEntrypoint` in `harness/custom_domains.ts` with `domains custom 8444` (use the configured TLS port). Keep `ownCertificateFor` and inject its `certificate` and `key` as sensitive runtime environment variables `TLS_CERT_BASE64` and `TLS_KEY_BASE64`. Both are already base64-encoded PEM. Do not interpolate them into the entrypoint or logs. The process fails at startup if the pair cannot be loaded. Compare the observed serial to the original as before.

HTTP returns `app-http PATH`, TLS returns `app-tls visitor=ADDRESS` followed by a newline. Both modes detect a PROXY v2 prefix per connection, so toggling forwarding requires no application restart. They report the TCP/IPv4 source from the prefix, never the socket peer or an HTTP header. With no prefix they report `none`. Custom mode reports `other` for TCP/IPv6, while gateway mode rejects it. Use only on disposable test networks: the application trusts the supplied prefix.
