# Runtime apps

These Go applications deliberately fail on disposable test clusters. Never use them for production traffic. Applications, probes and tests use only the Go standard library. Run `go test ./...` with Go 1.27.

## Gateway

Build from the repository root with `docker build -f gateway/Dockerfile -t gateway .` and run `docker run --rm --name gateway -p 127.0.0.1:8080:8080 gateway`. The server listens on `PORT`, defaulting to 8080.

`/ready` starts at 503. Run `docker exec gateway gateway ready` to return 200. Use `fail` to return 503 again. `/work` still returns the hostname and records `/tmp/work`, so a test can detect traffic that reached an unready replica. `slow` delays new requests to `/` for two minutes. `fast` restores normal service for new requests. Controls affect only that container and are never HTTP routes.

`/held` creates `/tmp/held` on arrival and replies after 12 seconds. Use a fresh container for each scenario. `/stream` sends a dot every five seconds for 65 seconds, then `end`. These durations reproduce the in-flight request and stream checks of the Gateway scenario.

From the same container run `gateway probe LOCAL_SERVICE PEER_SERVICE` to resolve both IPv4 names and report TCP outcomes on port 8080 in argument order. A DNS error fails the command. Check the local connection before interpreting a peer failure.

## Dockerfile build targets

Use `whoami-stages` as the build directory in a Git deployment. The test exercises the builder's choice of stage, so it needs source code rather than a published image.

`docker build whoami-stages` builds the final `server` stage with an HTTP health check. `docker build --target worker whoami-stages` builds the `worker` stage without one. Both listen on port 8080 and return their stage as JSON.

## Update an image

CI tests on AMD64 and builds Linux AMD64 and ARM64 images on pull requests and main. Run **Runtime applications** manually on main to publish `ghcr.io/tenkaicloud/runtime-gateway:sha-<full-commit>`. Inspect the reference with `docker buildx imagetools inspect` and take the top-level digest, not a platform digest. On each runner use an empty Docker configuration directory and run `docker --config "$empty_dir" pull ghcr.io/tenkaicloud/runtime-gateway@sha256:<digest>` without signing in. Verify the scenario on both architectures before updating the pinned reference.
