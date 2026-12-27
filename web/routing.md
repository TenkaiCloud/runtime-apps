# Routing

From the repository root, run `docker build -f web/Dockerfile -t web .` then `docker run --rm web routing COMMAND`. `PORT` defaults to 8080.

- `loopback DIGEST` listens only on 127.0.0.1:8080 and deliberately prints the fake `API_TOKEN` and three-line `SIGNING_KEY` to test log redaction. Never supply real credentials. Pass the hex SHA-256 of the token, one newline and the key.
- `traffic` reports the request URI, forwarded headers and hostname on 8080. `/stream` uses `text/event-stream`.
- `private` reports hostname, peer IP and listener port on 80, 8081 and 8082. `/ready` logs whether `X-Check` arrived, never its value. The runtime must allow an unprivileged process to bind port 80.
- `compression` serves 4096 plain bytes on `PORT`, with an event stream type on `/events` and the hostname instead on `/task`. The proxy decides whether to compress.
- `host NAME` returns the name and incoming Host on `PORT`.
- `tcp` and `tcp-identify` send a hostname banner then echo bytes on 2222. HTTP on `PORT` returns `ok` or `Hostname: HOST`, respectively.
- `internal VERSION` serves the version on HTTP 8080 and sends it on TCP 9000. It holds connections for one hour even if the client half-closes, unless the client sends `done` followed by a newline. `internal-broken VERSION` omits HTTP.
- `internal-probe HOST` samples TCP 9000 every 200 ms and prints `UNIXSECONDS versionByName versionByCachedIPv4`. It resolves the name on each sample and keeps the first IPv4 address from startup for the second connection. Each path has one second to answer or reports `closed`.
- `internal-hold HOST` prints the version from one connection to TCP 9000, then `closed UNIXSECONDS` when that connection closes. It never reconnects.
- `internal-once HOST` prints one version from TCP 9000 or `closed` if the connection fails or the version does not arrive within two seconds.
- `replica` serves `ok` on HTTP 8080 and prefixes one line on TCP 9000 with `pong:`.
- `replica-probe VIP:PORT DURATION` runs inside the DNS observer. It sends `ping-N` over a fresh TCP connection and expects `pong:ping-N`, with two seconds per socket operation. It prints `tcp N START_MS END_MS ok|fail DETAIL` in Unix milliseconds for every attempt, without retries or pauses. It finishes the current attempt when `/tmp/tenkai-stop` appears or the duration expires (for example, `175s`).
