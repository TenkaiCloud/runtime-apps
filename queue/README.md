# Queue

Build from the repository root with `docker build -f queue/Dockerfile -t queue .`. The image runs `queue`. Use an isolated test network and a fresh broker per scenario. The HTTP API has no authentication.

- `queue broker` serves an in-memory FIFO and event journal on port 8080.
- `queue observe [PATH]` calls the local broker. Try `state` (default), `enqueue/hold-3/next-5` or `release`. Use unique job names ending in a positive integer. The effect adds that amount to the balance. Only the owner's ack removes the pending delivery.
- `queue consumer BROKER VERSION` claims one job at a time. `hold` jobs wait for release or SIGTERM. On SIGTERM the busy consumer records a stop, waits three seconds, finishes the job and exits. `crash` jobs exit 1 after the effect but before ack. Only the first consumer of each `partial` version starts. `blocked` exits 42 before release.
- `queue probe CONSUMER` prints `VERSION:9000` and `VERSION:9001` on separate lines from the two TCP listeners.
- `queue report BROKER` records a start with its hostname. Before release it waits for SIGTERM, records a stop and exits 23. Runs started after release exit 0.

Pass hostnames without ports. Run `go test ./queue` from the repository root.
