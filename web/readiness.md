# Readiness and draining

Use only on disposable test clusters. From the repository root:

```sh
go test ./web
docker build -f web/Dockerfile -t web .
docker run --rm --name web -e MODE=example -e PORT=9090 -p 127.0.0.1:9090:9090 web readiness apply
```

In another terminal, `curl -i http://127.0.0.1:9090/ready` returns 503. Run `docker exec web web control ready` and repeat the request for 200. The control socket is `/tmp/web.sock` inside the container. Use one server per container, with a private writable `/tmp`.

## Client changes

Set the Web command to `/usr/local/bin/web readiness MODE_NAME` with the arguments below. Run `kubectl exec POD -c web -- web control COMMAND` on the target Pod instead of issuing HTTP mutations from the peer. Keep observations separate: a command returning success says nothing about traffic, readiness or restarts.

* `apply` requires `MODE` and `PORT` (8080 or 9090). Both ports listen. GET returns `hostname listening-port sha256(MODE)` with a hex digest. Only `/ready` can return 503. Both ports start ready for PORT=8080, blocked otherwise. Use `control ready` instead of POST `/`. Repeat the peer GET and verify a timeout, not a refusal, on the other port. Continue sampling the Service throughout.
* `withdrawal` listens on 8080. GET returns `hostname sha256(MODE)`. `/ready` starts at 200 only for `MODE` beginning with `serve:`. Select the first running Pod by name and IP, run `control ready` on that Pod alone and check its digest from the peer. Observe both revisions through DNS.
* `replica` listens on 8080. Use `control root CODE`, `control status CODE` and `control startup CODE` for `/`, `/ready` and `/startup`. Defaults are 404, 302 to `/ok` and 503. Both probe paths require `X-Check: expected`. Status 0 waits two seconds then returns 200. `/counts` reports root plus authorized readiness checks, then `/work` hits. Changing a code resets only the first counter. `/work` always returns the hostname.

  The image has no Python. Run the observer in a separate allowed client Pod. Synchronize it with the harness at each control boundary. Keep its established Service socket open across changes while also sampling fresh connections. Read counters directly on each Pod. For restart, set `startup 200` only on the first process. After the peer reads `/state`, run `control exit` (process exits 1, exec may disconnect). Check EOF or reset, a new instance UUID and startup history through the Service. `/state` includes the remote TCP port and `[unix_seconds,status]` pairs. After 102 seconds of process uptime `/startup` returns 200 regardless of the override.
* `image original PEER` or `image broken PEER` takes a peer DNS name without port. Build this variant with `--build-arg RUNTIME=docker.io/louislam/uptime-kuma@sha256:431fee3be822b04861cf0e35daf4beef6b7cb37391c5f26c3ad6e12ce280fe18` to inherit the real image HEALTHCHECK. Do not use the default Alpine variant to prove image health. `/` counts checks and drops the connection unless original gets 200 from the peer root on 8080. Other paths return `version:checks`. Change the peer root locally and verify its HTTP reply separately.
* `drain` needs two distinct image digests. Build the replacement with `--build-arg REVISION=replacement`. Reuse each HTTP/1.1 connection after identifying its backend via `/`. GET `/download` promises 1 MiB of repeating bytes 0 through 255 and pauses halfway. `/cut` truncates only its own response at 524288 bytes as a negative control. POST `/upload` with Content-Length 1048576 and no Expect header. Send half, read two `100 Continue` markers (receipt and release), then send the rest. Verify `[length,sha256,signal]` without retrying. The gate waits up to 240 seconds.

  SIGTERM logs `signal hostname 15 unix_seconds`, opens the gate and stops accepting new connections while active transfers finish. On scale-down replace `/release` with a Service GET `/`, verify the surviving hostname, then run `control release` on that Pod only. Its upload must report 0, retiring uploads 15. Keep the peer's independent final-send barrier, signal log checks and byte/hash comparisons.

## Clients in the peer Pod

Run these commands after `web readiness`. The peer observes traffic. Only the harness changes the target through `web control` in that container.

* `watch apply SERVICE` and `watch withdrawal SERVICE` log milliseconds and the response or error for each new connection. `get IP PORT` checks Apply's selected port and requires a timeout on the other one. `read HOST PATH` prints the HTTP status and body without following redirects. Use `closed` in place of the path to require a failed TCP connection after resolving the address.
* `watch recovery SERVICE` requests `http://SERVICE:80/api` on a fresh connection without retries. Each request has a two-second deadline. The client waits 200 ms after each attempt. It logs `UNIX_MS HOSTNAME VERSION SHA256` or `UNIX_MS error REASON`, with the timestamp taken before connecting. Version A is whoami v1.9.0. Version B is v1.11.0, which adds `remoteAddr`. The digest covers the exact response body, including its final newline.
* `sample SERVICE` logs new connections to `/work` for seven seconds. Run `hold SERVICE` in a dedicated peer. It prints the backend and local address on the initial request, then leaves the socket idle. After each sample run `web control check STAGE` in that peer to repeat the request on the same socket and log the stage. End with `web control done` and verify every line. `restart SERVICE` prints the initial state, waits for EOF or reset and records fresh responses until a startup check passes. Check every earlier reply for premature admission.
* `transfer SERVICE download|upload|cut` discovers two backends and uses the same sockets for the transfers. After both `half` lines, the harness can start draining. `survivor SERVICE` identifies the remaining backend. Run `web control finish` in the upload peer to let it send the second half once the server releases it. Inspect both JSON receipts even if the peer exits successfully.
