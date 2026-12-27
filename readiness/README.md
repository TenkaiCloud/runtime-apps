# Readiness and draining

Use only on disposable test clusters. From the repository root:

```sh
go test ./readiness
docker build -f readiness/Dockerfile -t readiness .
docker run --rm --name web -e MODE=example -e PORT=9090 -p 127.0.0.1:9090:9090 readiness apply
```

In another terminal, `curl -i http://127.0.0.1:9090/ready` returns 503. Run `docker exec web readiness control ready` and repeat the request for 200. The control socket is `/tmp/readiness.sock` inside the container. Use one server per container, with a private writable `/tmp`.

## Client changes

Set the Web command to `/usr/local/bin/readiness MODE_NAME` with the arguments below. Run `kubectl exec POD -c web -- readiness control COMMAND` on the target Pod instead of issuing HTTP mutations from the peer. Keep observations separate: a command returning success says nothing about traffic, readiness or restarts.

* `apply` requires `MODE` and `PORT` (8080 or 9090). Both ports listen. GET returns `hostname listening-port sha256(MODE)` with a hex digest. Only `/ready` can return 503. Both ports start ready for PORT=8080, blocked otherwise. Use `control ready` instead of POST `/`. Repeat the peer GET and verify a timeout, not a refusal, on the other port. Continue sampling the Service throughout.
* `withdrawal` listens on 8080. GET returns `hostname sha256(MODE)`. `/ready` starts at 200 only for `MODE` beginning with `serve:`. Select the first running Pod by name and IP, run `control ready` on that Pod alone and check its digest from the peer. Observe both revisions through DNS.
* `replica` listens on 8080. Use `control root CODE`, `control status CODE` and `control startup CODE` for `/`, `/ready` and `/startup`. Defaults are 404, 302 to `/ok` and 503. Both probe paths require `X-Check: expected`. Status 0 waits two seconds then returns 200. `/counts` reports root plus authorized readiness checks, then `/work` hits. Changing a code resets only the first counter. `/work` always returns the hostname.

  The image has no Python. Run the observer in a separate allowed client Pod. Synchronize it with the harness at each control boundary. Keep its established Service socket open across changes while also sampling fresh connections. Read counters directly on each Pod. For restart, set `startup 200` only on the first process. After the peer reads `/state`, run `control exit` (process exits 1, exec may disconnect). Check EOF or reset, a new instance UUID and startup history through the Service. `/state` includes the remote TCP port and `[unix_seconds,status]` pairs. After 102 seconds of process uptime `/startup` returns 200 regardless of the override.
* `image original PEER` or `image broken PEER` takes a peer DNS name without port. Build this variant with `--build-arg RUNTIME=docker.io/louislam/uptime-kuma@sha256:431fee3be822b04861cf0e35daf4beef6b7cb37391c5f26c3ad6e12ce280fe18` to inherit the real image HEALTHCHECK. Do not use the default Alpine variant to prove image health. `/` counts checks and drops the connection unless original gets 200 from the peer root on 8080. Other paths return `version:checks`. Change the peer root locally and verify its HTTP reply separately.
* `drain` needs two distinct image digests. Build the replacement with `--build-arg REVISION=replacement`. Reuse each HTTP/1.1 connection after identifying its backend via `/`. GET `/download` promises 1 MiB of repeating bytes 0 through 255 and pauses halfway. `/cut` truncates only its own response at 524288 bytes as a negative control. POST `/upload` with Content-Length 1048576 and no Expect header. Send half, read two `100 Continue` markers (receipt and release), then send the rest. Verify `[length,sha256,signal]` without retrying. The gate waits up to 240 seconds.

  SIGTERM logs `signal hostname 15 unix_seconds`, opens the gate and stops accepting new connections while active transfers finish. On scale-down replace `/release` with a Service GET `/`, verify the surviving hostname, then run `control release` on that Pod only. Its upload must report 0, retiring uploads 15. Keep the peer's independent final-send barrier, signal log checks and byte/hash comparisons.
