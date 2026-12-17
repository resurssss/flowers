#!/usr/bin/env bash
# Sets the stock of every item as the florist would (PUT /api/catalog/items/{id}/stock).
#
#   tests/acceptance/tools/seed-stock.sh            # 500 of every item
#   tests/acceptance/tools/seed-stock.sh 100000     # before a load test
#   tests/acceptance/tools/seed-stock.sh 100 0b0e0000-0000-4000-8000-000000000105   # one item
. "$(dirname "$0")/common.sh"

stock="${1:-500}"
shift || true
token=$("$(dirname "$0")/login.sh" florist)

ids=()
[[ $# -gt 0 ]] && ids=("$@")
if [[ ${#ids[@]} -eq 0 ]]; then
  admin=$("$(dirname "$0")/login.sh" admin)
  # a while loop, not mapfile: macOS ships bash 3.2
  while IFS= read -r id; do ids+=("$id"); done < <(curl -fsS -H "Authorization: Bearer $admin" "$GATEWAY/api/catalog/admin/items" |
    python3 -c 'import json,sys; [print(i["id"]) for i in json.load(sys.stdin) if i.get("is_active")]')
fi

for id in "${ids[@]}"; do
  # the real gateway allows 10 requests/s (burst 20): on 429 wait and try again
  for attempt in 1 2 3 4 5; do
    code=$(curl -sS -o /dev/null -w '%{http_code}' -X PUT -H "Authorization: Bearer $token" \
      -H 'Content-Type: application/json' -d "{\"stock\":$stock}" "$GATEWAY/api/catalog/items/$id/stock")
    [[ "$code" == 429 ]] || break
    sleep 1
  done
  echo "$id stock=$stock HTTP $code"
  [[ "$code" == 200 ]] || die "could not set stock of $id"
done
