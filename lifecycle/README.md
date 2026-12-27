# Lifecycle

From the repository root, run `docker build -f lifecycle/Dockerfile -t lifecycle .`.
Use fresh disposable containers. For example, run `docker run --rm -e PORT=8080 lifecycle start 6 /tmp/startup`.

For slow starts with image probes, use the `-kuma` variant. It inherits the real `extra/healthcheck` from Uptime Kuma, which checks `PORT` or 3001 every minute. Use the default Alpine variant for scenarios without an image probe.

- `console` serves the hostname on 8080 and prints `started HOST`. Every 500 ms it consumes `/tmp/rotate`, `/tmp/after` and `/tmp/exit` in that order. Each prints `ACTION HOST` to stderr. `rotate` first writes 3072 lines of 4096 x characters to stdout. `exit` returns code 1.
- `logs` deliberately prints synthetic `API_TOKEN` and `DATABASE_URL` values across 31 lines to exercise log redaction. Never supply real credentials.
- `flood` prints 64,000 lines of 1,000 characters then `done writing`. Both log modes stay alive until SIGTERM.
- `unreachable` reports a queue failure on stderr and exits 1 after five seconds.
- `stamp` prints `STAMP` for a Scheduled Job. `A` waits 120 seconds after printing and exits 0 so the next rollout overlaps the Run. `B` exits 23 immediately. Any other value fails with exit code 1.
- `worker` prints `worker HOST` and exits on SIGTERM. If `/tmp/consumer-exit` is a FIFO, it creates `/tmp/consumer-exit.ready` and waits for the writer to close before exiting.
- `shutdown` serves `ready` on 8080, then `SIGTERM` after that signal. Use SIGKILL to stop it.
- `port` listens on `PORT` and returns the connection's local port.
- `start [--port PORT] SECONDS [JOURNAL]` logs `start`, then `step` every five seconds until `complete`. It then serves `ok` on `PORT` or 3001. `--port` overrides both. SIGTERM logs `sigterm` and exits 0 at any stage. Each timestamped line goes to stdout and, if supplied, appends to the journal.
- `probe [--status] URL` prints the HTTP body and optionally the status code on the same line. It rejects redirects and times out after five seconds.
