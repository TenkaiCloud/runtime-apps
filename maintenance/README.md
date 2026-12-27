# Maintenance

Build from the repository root with `docker build -f maintenance/Dockerfile -t maintenance .`. Run `docker run --rm --name shop -p 127.0.0.1:8080:8080 maintenance Shop`. Use `docker kill --signal TERM shop` to release held exchanges. Allow eight seconds for exit.

For `web_application_maintenance.spec.ts`, deploy the published image by digest with `['maintenance', name]` instead of the Node entrypoint. Use `Shop` and `Neighbour`. Replace the peer's `node -e` fetch with `maintenance probe HOST` inside Neighbour, where HOST is Shop's runtime name. The probe prints the body even on 503, or `blocked` and a connection error code after refusal, unreachable host or a four-second timeout. Other errors fail the command.

- HTTP 8080 returns the name, including on `/health`. Shop's `/` deliberately returns 503, `Retry-After: 300` and `X-Tenkai-Origin: maintenance:via_upstream` so the gateway must replace the origin. A WebSocket upgrade sends `OK` and waits for TERM to close with code 1000.
- `/download` sends half of 1 MiB of repeating `abcd` before TERM and half afterwards. Keep `/upload` open until the download finishes. Its receipt is `bytes:sha256` in decimal and lowercase hex.
- TLS 8444 accepts HTTP/2 directly. TLS 8445 requires a PROXY v2 TCP/IPv4 header first, including at least the 12 address and port bytes. Both use the same in-memory self-signed certificate for `application.test`. These are wire probes, not a general gRPC service. POST a framed message to `/probe.Service/Echo` or `/probe.Service/Hold` and end the request. Both echo the bytes with `application/grpc`. Hold delays the `grpc-status: 0` trailer until TERM.

The Dockerfile follows gateway's pinned builder and unprivileged Alpine runtime. Go generates the certificate and consumes the PROXY header before TLS, without OpenSSL, temporary keys or a loopback relay. Run `go test ./maintenance` to check the HTTP/2 exchange and rejection of bare TLS on the PROXY listener.
