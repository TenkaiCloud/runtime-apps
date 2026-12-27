# Payments

Build from the repository root with `docker build -f payments/Dockerfile -t payments .`. With the legacy Docker builder on Linux AMD64, add `--build-arg BUILDPLATFORM=linux/amd64 --build-arg TARGETARCH=amd64`. Run `go test ./payments` and `go vet ./payments` with Go 1.27.

Use a fresh database and a private test network for each scenario. The recovery scenarios use the same stream and group for different orders. Bind `REDIS_URL` through the environment only. The client checks the `redis` scheme, user `tenkai`, expected hostname, port 6379 and database `/0`. It requires `NOAUTH` before authentication and `PONG` afterwards. The connection uses plaintext RESP2.

The image entrypoint is `payments`. Omit that first word for `docker run` arguments. Include it when overriding the executable or using `kubectl exec`. No command takes a URL, password or program as an argument.

## Cache eviction

Run `payments fill-cache` in the network namespace of the disposable Redis or Valkey container. Set the binding host to `127.0.0.1`. The client sets `hot` to `1`, reads it 50 times, then writes 400,000 distinct 1 KiB values without changing the memory limit. It prints `{"reads":50,"writes":400000}` only if every reply matched. The counts exclude authentication and the initial `SET hot`. Check eviction, `hot` and restart behavior separately with the database CLI.

## Project pause and recovery

Replace the worker's inline consumer with `payments redis durable HOST consume`. Run it as PID 1 and give it time to finish on SIGTERM. The first worker reads two orders. At shutdown it adds the first amount to `paid`, acknowledges that delivery and waits for `WAITAOF 1 0 4000` on its original connection. A broken connection fails the worker. Later starts increment `starts` and wait for SIGTERM without reading or paying again.

Replace the two inline observations with these commands in the worker container. Parse stdout as JSON instead of comparing Python representations. Redis bulk strings remain strings.

- `payments redis durable HOST before` returns the first three fields of `XPENDING`. Expect `[2,"17-0","23-0"]`.
- `payments redis durable HOST after` reads the counters and pending summary, then delivers all unread orders to `next`. Run it once. The read changes the pending list. Expect the following object, including the stream name in the full `XREADGROUP` reply.

```json
{"starts":"2","paid":"17","pending":[1,"23-0","23-0"],"unread":[["orders",[["31-0",["amount","31"]]]]]}
```

## Redis and Valkey member recovery

Replace the reader's HTTP server with `payments serve`. It returns HTTP 200 on port 8080 without checking Redis or serving files. Run `payments ENGINE USAGE HOST PHASE` in that same container for each observation. Use `redis` or `valkey` and `durable`, `snapshots` or `cache`. The reader needs writable `/tmp` and must outlive database restarts. Redis needs JSON commands. Durable needs AOF and `WAITAOF`.

Keep the existing phase arguments and line-oriented output:

- `version` prints the engine version. `write` prints the session expiry in Unix milliseconds, called `T` below. It pays invoice 17 by exclusively creating `/tmp/invoice-17` and leaves the delivery pending.
- `snapshot` prints `waiting` or `saved`. Wait for `saved` before crashing a snapshots database.
- `crash:T` prints a JSON line with `unreachableMs` and `pongMs`, then `pending`. Only this phase retries an unreachable host before sending any command.
- `T` alone reclaims the delivery, verifies that the payment already exists and acknowledges it. Expect `reclaimed, already paid`.
- `resume:T` prints `acknowledged`. `resize:T:medium` and `resize:T:small` check the memory limit and print the durable resize counter.

For cache, the post-restart checks instead require an empty database, write a key and print `empty`. Restart it between those checks.
