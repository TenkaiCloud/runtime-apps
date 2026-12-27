# Routing

From the repository root, run `docker build -f routing/Dockerfile -t routing .` then `docker run --rm routing COMMAND`. `PORT` defaults to 8080.

- `loopback DIGEST` listens only on 127.0.0.1:8080 and deliberately prints the fake `API_TOKEN` and three-line `SIGNING_KEY` to test log redaction. Never supply real credentials. Pass the hex SHA-256 of the token, one newline and the key.
- `traffic` reports the request URI, forwarded headers and hostname on 8080. `/stream` uses `text/event-stream`.
- `private` reports hostname, peer IP and listener port on 80, 8081 and 8082. `/ready` logs whether `X-Check` arrived, never its value. The runtime must allow an unprivileged process to bind port 80.
- `compression` serves 4096 plain bytes on `PORT`, with an event stream type on `/events` and the hostname instead on `/task`. The proxy decides whether to compress.
- `host NAME` returns the name and incoming Host on `PORT`.
- `tcp` and `tcp-identify` send a hostname banner then echo bytes on 2222. HTTP on `PORT` returns `ok` or `Hostname: HOST`, respectively.
- `internal VERSION` serves the version on HTTP 8080 and sends it on TCP 9000, holding connections for one hour. `internal-broken VERSION` omits HTTP.
- `replica` serves `ok` on HTTP 8080 and prefixes one line on TCP 9000 with `pong:`.
