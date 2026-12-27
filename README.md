# Runtime apps

This is the default repository for Tenkai test applications. Use a separate repository only when the test depends on the repository itself or a different toolchain. Applications, probes and tests use only the Go standard library. Run `go test ./...` on Linux with Go 1.27.

These applications deliberately fail on disposable test clusters. Run them on isolated networks, never in production. Build an image from the root with `docker build -f APP/Dockerfile -t APP .`, replacing `APP` with the directory name.

- [Domains](domains/) serves application certificates and reports PROXY v2 addresses.
- [Files](files/) records writes before readiness, during traffic and after SIGTERM.
- [Ledger](ledger/) records command attempts and effects, including duplicates.
- [Lifecycle](lifecycle/) exercises startup, shutdown, logs and port changes.
- [Load](load/) consumes CPU and memory under container limits.
- [Maintenance](maintenance/) holds WebSocket, HTTP and gRPC exchanges through shutdown.
- [Payments](payments/) consumes Redis Streams and checks recovery after a restart.
- [Queue](queue/) separates delivery, effects and acknowledgement across restarts.
- [Readiness](readiness/) controls probes and holds transfers open during draining.
- [Routing](routing/) reports what reaches an HTTP or TCP listener.

## Gateway

Build from the repository root with `docker build -f gateway/Dockerfile -t gateway .` and run `docker run --rm --name gateway -p 127.0.0.1:8080:8080 gateway`. The server listens on `PORT`, defaulting to 8080.

`/ready` starts at 503. Run `docker exec gateway gateway ready` to return 200. Use `fail` to return 503 again. `/work` still returns the hostname and records `/tmp/work`, so a test can detect traffic that reached an unready replica. `slow` delays new requests to `/` for two minutes. `fast` restores normal service for new requests. Controls affect only that container and are never HTTP routes.

`/held` creates `/tmp/held` on arrival and replies after 12 seconds. Use a fresh container for each scenario. `/stream` sends a dot every five seconds for 65 seconds, then `end`. These durations reproduce the in-flight request and stream checks of the Gateway scenario.

From the same container run `gateway probe LOCAL_SERVICE PEER_SERVICE` to resolve both IPv4 names and report TCP outcomes on port 8080 in argument order. A DNS error fails the command. Check the local connection before interpreting a peer failure.

## Dockerfile build targets

Use `whoami-stages` as the build directory in a Git deployment. The test exercises the builder's choice of stage, so it needs source code rather than a published image.

`docker build whoami-stages` builds the final `server` stage with an HTTP health check. `docker build --target worker whoami-stages` builds the `worker` stage without one. Both listen on port 8080 and return their stage as JSON.

## Update an image

CI tests on AMD64 and builds Linux AMD64 and ARM64 images on pull requests and main. Run **Runtime applications** manually on main to publish `ghcr.io/tenkaicloud/runtime-<app>:sha-<full-commit>` for Gateway and each app listed above. Use the directory name for `<app>`. Files and ledger get a `-b` tag suffix and readiness a `-replacement` suffix for their second manifests.

Use lifecycle or readiness with the `-kuma` suffix for the image health check. This variant inherits Uptime Kuma's `extra/healthcheck` and working directory. The Alpine variants have no image health check.

Inspect the reference with `docker buildx imagetools inspect` and take the top-level digest, not a platform digest. On each runner use an empty Docker configuration directory and run `docker --config "$empty_dir" pull ghcr.io/tenkaicloud/runtime-<app>@sha256:<digest>` without signing in. Verify the scenario on both architectures before updating the pinned reference.
