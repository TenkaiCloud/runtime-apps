# Endpoint replica loss

Copy the static `/traffic` binary out of the image. The host supplies curl and
the database containers supply their own clients. Use a new prefix or fresh
containers for each run. Keep credential files private (mode 0600).

`traffic endpoint s3 HOST BUCKET REGION SEED PREFIX STOP DURATION` runs on the
edge node. `PREFIX.credentials` is a curl config with one `user = "ID:SECRET"`
line. Curl signs each request with AWS SigV4, routes HOST to 127.0.0.1:443 and
trusts `/srv/tenkai/https-readiness/ca.crt`. Two writers PUT distinct
`probe-WORKER-SEQUENCE.txt` objects while two readers GET `seed-read.txt`.
Success requires HTTP 200 and, for GET, the exact SEED body. Create STOP to
finish. Read `PREFIX.log` after `PREFIX.done` appears.

`traffic endpoint mysql|postgresql read|write HOST DURATION` runs once per
container on the application's network. Start one reader and one writer in
parallel. Write `/tmp/credentials` as the container user with mode 0600, using
a MySQL `[client]` file or PostgreSQL password file for user `tenkai` and
database `app`. Writers insert
successive numbers into `writes` and report the server name or address. Readers
report the highest number. Create `/tmp/tenkai-stop` in both containers and
collect each `/tmp/requests.log` once `/tmp/tenkai-done` appears there.

Each stream opens one connection per attempt, without retries or pauses, with
a two-second connect timeout and five-second request limit. STOP or DURATION
(e.g. `175s`) ends the loop after the current attempt. Each log line records
`kind sequence start_ms end_ms ok|fail detail` on the host's Unix clock. S3
adds `100000 * worker` to the sequence. Failures include the exit status and
a single-line diagnostic. A done marker means all streams closed their log,
not that all requests succeeded.
