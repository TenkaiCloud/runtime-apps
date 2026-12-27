# Database traffic

Build from the repository root with `docker build -f traffic/Dockerfile -t traffic .`.
The image carries `/traffic`, a static binary, not the database clients. Copy it
out with `docker create` and `docker cp`, then bind-mount it read-only in the
service image. For example, with `writes(n int primary key)` in database `app`:

```sh
id=$(docker create traffic)
docker cp "$id:/traffic" ./traffic-bin
docker rm "$id"
docker run -i --rm --network "$network" -v "$PWD/traffic-bin:/traffic:ro" \
  --entrypoint /traffic postgres:17-alpine postgresql "$host" 1 30 < password-file
```

Supply the password for `tenkai` as one line on stdin, then close stdin. Each
attempt starts a fresh CLI. The client accepts no SQL or scripts.

`/traffic MODE HOST FIRST SECONDS` numbers attempts from FIRST, waits 100 ms
between attempts and gives each one five seconds. It reports
`number start_ms end_ms confirmed instance`, `... unanswered -` or
`... refused first-error-line` on stdout. Times are Unix milliseconds. Keep
the container until its logs have been collected. A timeout does not prove
that the database rejected the write.

| Mode | Write | Instance |
| --- | --- | --- |
| `postgresql` | Number in `writes`, over TLS | Server IP |
| `mysql` | Number, `w` and hostname in `writes` | Server hostname |
| `mysql-pair` | Same number in `entries` and `postings` in one transaction | `-` |
| `move-mysql`, `move-mariadb` | Number in `writes` | `-` |
| `move-redis`, `move-valkey` | Add to `tenkai:writes`, confirm only a new member | `-` |

`/traffic read-instance HOST SECONDS UNTIL` reads the PostgreSQL server IP.
`read-notes` reads the body from `notes`. Both require TLS, pause 200 ms between
reads and stop after three matches, not necessarily consecutive. They print
`start_ms end_ms read value` or `start_ms end_ms none` on error or timeout.
Touch `/tmp/tenkai-stop` inside a reader or numbered writer to finish after
the current attempt.

`/traffic continuous HOST SECONDS` inserts default rows into
`tenkai_runtime_writes` and prints only the serials PostgreSQL returns.
It pauses 200 ms between attempts, keeps libpq's default TLS policy and uses
a two-second connection timeout without imposing a query timeout.

For `traffic endpoint`, see [endpoint traffic](endpoint.md).
