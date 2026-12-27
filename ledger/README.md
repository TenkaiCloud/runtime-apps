# Ledger

From the repository root, run `go test ./ledger`. Build both revisions for deployment and rollback. The version label changes the image digest without changing the executable. Pin separate digests, not two tags on one image.

```sh
for rev in A B; do
  docker build -f ledger/Dockerfile --build-arg REVISION=$rev -t ledger:$rev .
done
```

Use fresh containers on an isolated network. All servers listen on port 8080. `HOST` is a service name without a port.

* `ledger orders` writes IDs 1 through 20000 into an empty `orders(id integer primary key)` table, committing each separately. Bind `DB_HOST` and `DB_PASSWORD` for the `tenkai` role on PostgreSQL database `app` with TLS.
* `ledger commands` records attempts then effects. `ledger up HOST` and `ledger down HOST` POST `/up/$STAMP` and `/down/$STAMP`.
* `ledger jobs` records `[action,path,Unix seconds]` for `write` then `finish`. `ledger write HOST` POSTs the hostname as the path.
* Inside the server, `ledger state` or `ledger events` prints the in-memory register. Every POST counts, even after disconnect. Between entries it waits up to 900 seconds (then HTTP 504). `ledger release` calls GET `/release` to unblock all current and future writes. POST clients wait up to 930 seconds.
* `ledger shop` answers `/`. `ledger notes` also serves `/note`, creating `/tmp/note` only if missing. `ledger note HOST` prints it. `ledger recover HOST` retries only unreachable connections for up to a minute and prints the single GET's status and body as JSON. Run `ledger overwrite` on a disposable copy: it prints the original then writes `half` every second until killed.
* `ledger fail` exits 23. `ledger report` prints `STAMP`; A sleeps 120 seconds and exits 0, anything else exits 23. This depends on the environment, not the image label.
* `ledger preview` serves `/version` from the file baked into the Git build. Copy `/usr/local/bin/ledger` into the official MySQL 8.4 image for its `mysql` client. Bind `PG_URL` and `MYSQL_URL` on a private network. `ledger receipt seed` creates a receipt in each database, `ledger receipt read` verifies both. `ledger receipt deny OTHER_DATABASE BASE_PG_HOST BASE_MYSQL_HOST` reads both before checking PostgreSQL 42501 and MySQL 1044 on the other preview, then requires DNS to resolve and TCP to time out for both base services.
