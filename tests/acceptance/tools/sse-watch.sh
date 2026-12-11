#!/usr/bin/env bash
# Listens to the buyer's SSE stream as the site does (fetch with Authorization:
# Bearer) and prints every event with the time it arrived (UTC, milliseconds).
#
#   TOKEN=<buyer token> tests/acceptance/tools/sse-watch.sh 60 > sse.log &
#
# Argument: how many seconds to listen (default 60). Pings are not printed.
. "$(dirname "$0")/common.sh"

seconds="${1:-60}"
[[ -n "${TOKEN:-}" ]] || die "set TOKEN to a buyer token"

python3 - "$GATEWAY/api/orders/stream" "$TOKEN" "$seconds" <<'EOF'
import datetime, sys, time, urllib.request

url, token, seconds = sys.argv[1], sys.argv[2], float(sys.argv[3])
req = urllib.request.Request(url, headers={"Authorization": "Bearer " + token, "Accept": "text/event-stream"})
deadline = time.time() + seconds
try:
    with urllib.request.urlopen(req, timeout=seconds + 5) as resp:
        print(f"{datetime.datetime.now(datetime.timezone.utc).isoformat(timespec='milliseconds')} connected HTTP {resp.status}", flush=True)
        event = ""
        for raw in resp:
            line = raw.decode().rstrip("\n")
            if line.startswith("event:"):
                event = line[6:].strip()
            elif line.startswith("data:"):
                now = datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="milliseconds")
                print(f"{now} {event or 'message'} {line[5:].strip()}", flush=True)
            elif line == "":
                event = ""
            if time.time() > deadline:
                break
except Exception as e:  # timeout or a closed stream ends the watch
    print(f"{datetime.datetime.now(datetime.timezone.utc).isoformat(timespec='milliseconds')} closed: {e}", flush=True)
EOF
