# Linux process observer

Build from the repository root with `docker build -f observer/Dockerfile -t observer .`.
The real-runtime harness copies `/observer` from the image with `/bin/cp` into a
private directory on a disposable Manager. It runs there, not in a Pod. It needs
the host's `/proc`, clock and K3s binary even while the Manager API is down.

`observer find /var/tmp` looks for a single `tenkai-build-*/image.tar` and a
single leaf process writing it on stdout. It prints the PID, start ticks, Unix
timestamp and path, or nothing if the observation is ambiguous. Pass the PID,
ticks and path to `observer wait PID START_TICKS ARCHIVE`. It opens a Linux
pidfd, verifies the same process still writes the archive and prints the Unix
timestamp when that process exits. Linux must support pidfds.

When invoked through a `k3s` symlink, the observer reads `observer.json` next to
the executable. The harness supplies `binary` (original K3s or mirror wrapper),
`args` (exact kubectl wait arguments), `marker` (new directory), `controller`
and `query` (UID and desired replica count). It delegates all other commands
and all retries. For the first matching wait it checks for three desired replicas
and a live kubectl child before sending SIGTERM. `marker/result` records the
controller state, PID, arguments, signal delivery or `none`, and exit status.
The harness restores the original command and removes the files after the test.
