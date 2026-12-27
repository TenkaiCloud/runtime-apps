# Files

Build from the repository root with `docker build -f files/Dockerfile -t files .`. Build with `--build-arg REVISION=B` for a second image digest. Read `/etc/revision` in the rollback command to identify which image ran it. Use fresh volumes on disposable clusters.

- `files serve` answers `ok` on `/` and reads `/data/note` on each GET `/note`. Override port 8080 with `--port 9999` for a candidate that listens on the wrong port. `--container` exposes the hostname at `/container`.
- Mount `/data` for `--note VALUE`, `--upload` and `--writes`. They respectively overwrite `note` at startup, write `uploaded` on GET `/cgi-bin/upload`, and create a marker on GET `/cgi-bin/write?write-13`. A write succeeds only after the directory sync. Use a new name per request.
- `files writer VERSION` appends VERSION to `/tmp/writes` before listening on 8080 and every 250 ms thereafter. Read `/writes` or inspect the volume independently to detect even a short restart of an obsolete version.
- `files journal` appends `start ID` to `/tmp/events` and `stop ID` four seconds after SIGTERM. Mount `/tmp` to detect a volume copied before shutdown completed.
- `files start` replaces `/tmp/start` with a fresh UUID. `files starts` appends one to `/tmp/starts` instead. Read `/start` or `/starts` and `/marker` on port 8080.
