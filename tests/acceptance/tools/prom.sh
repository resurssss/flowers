#!/usr/bin/env bash
# An instant PromQL query; prints "labels value" lines.
#
#   tests/acceptance/tools/prom.sh 'sum(bloomy_orders_paid_total)'
. "$(dirname "$0")/common.sh"

q="${1:?usage: prom.sh 'PROMQL'}"
curl -fsS --get "$PROMETHEUS/api/v1/query" --data-urlencode "query=$q" | python3 -c '
import json, sys
d = json.load(sys.stdin)
if d.get("status") != "success":
    sys.exit("prometheus: " + json.dumps(d))
for r in d["data"]["result"]:
    labels = ",".join(f"{k}={v}" for k, v in sorted(r["metric"].items()) if k != "__name__")
    print(labels or "-", r["value"][1])
'
