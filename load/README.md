# Load

Run only on an isolated test network with CPU and memory limits. Do not expose these routes to public traffic. HTTP modes listen on port 8080.

The two Worker modes open no ports. `load cpu` burns one core continuously. `load memory` waits a minute before touching 400 MiB under a 256 MiB limit.

`load build` returns the `VERSION` set by the scenario's Dockerfile. `/burn` sends the version before consuming CPU for two minutes while the next version builds.

`load shop` returns `shop` immediately except on `/work`, which spends one CPU second on the request thread and returns `worked`.

`load telemetry` returns `ok`. `/slow` returns 503 after 300 ms, `/events` sets the event stream content type and `/mode` returns 201 when `MODE=applied`. `/peak` holds 128 MiB and consumes CPU for 12 seconds. `/burn` consumes CPU for three minutes. `/memory` replies 413, waits a second, then touches 400 MiB to trigger an actual kernel OOM kill under a 256 MiB limit.
