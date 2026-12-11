#!/usr/bin/env bash
# One API call through the gateway, saved as evidence.
#
#   TOKEN=... EVIDENCE_DIR=tests/acceptance/runs/<run>/AT-ORD-03 \
#     tests/acceptance/tools/api.sh POST /api/orders '{"flowers":[...]}' [extra curl args]
#
# Body: a JSON string, @file, or - for none. Extra arguments go to curl as they
# are, for example -H 'Idempotency-Key: k1'.
# Prints the response body to stdout and "HTTP <code> X-Request-ID <id>" to
# stderr. With EVIDENCE_DIR set, writes NN-<method>-<path>.txt there: the
# request, the status, the response headers and the body.
. "$(dirname "$0")/common.sh"

method="${1:?usage: api.sh METHOD PATH [BODY|-|@file] [curl args...]}"
path="${2:?path is required, for example /api/catalog/items}"
body="${3:--}"
shift $(( $# >= 3 ? 3 : $# ))

args=(-sS -X "$method" -D /tmp/bloomy-headers.$$ -o /tmp/bloomy-body.$$ -w '%{http_code}')
[[ -n "${TOKEN:-}" ]] && args+=(-H "Authorization: Bearer $TOKEN")
if [[ "$body" != "-" ]]; then
  args+=(-H 'Content-Type: application/json' --data-binary "$body")
fi

code=$(curl "${args[@]}" "$@" "$GATEWAY$path")
rid=$(grep -i '^x-request-id:' /tmp/bloomy-headers.$$ | tail -1 | cut -d' ' -f2 | tr -d '\r' || true)

if [[ -n "${EVIDENCE_DIR:-}" ]]; then
  mkdir -p "$EVIDENCE_DIR"
  n=$(( $(find "$EVIDENCE_DIR" -maxdepth 1 -name '[0-9][0-9]-*.txt' | wc -l) + 1 ))
  name=$(printf '%02d-%s-%s.txt' "$n" "$method" "$(echo "$path" | sed -E -e 's|^/api/||' -e 's|[^A-Za-z0-9]+|_|g' | cut -c1-60)")
  {
    echo "# $(date -u +%Y-%m-%dT%H:%M:%SZ)"
    echo "$method $path"
    [[ "$body" != "-" ]] && echo "$body"
    echo
    echo "HTTP $code"
    cat /tmp/bloomy-headers.$$
    cat /tmp/bloomy-body.$$
    echo
  } >"$EVIDENCE_DIR/$name"
fi

cat /tmp/bloomy-body.$$
echo
echo "HTTP $code X-Request-ID ${rid:-none}" >&2
rm -f /tmp/bloomy-headers.$$ /tmp/bloomy-body.$$
