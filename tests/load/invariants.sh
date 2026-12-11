#!/usr/bin/env bash
# Business invariants after a load test (plan, section 10). Every database is
# separate (database per service), so the checks compare the results of separate
# read-only queries.
#
#   tests/load/invariants.sh snapshot stock-before.txt      # before the test
#   tests/load/invariants.sh check stock-before.txt SINCE    # after; SINCE = UTC start time
#
# check prints one line per invariant (OK / FAIL) and exits 1 if any FAIL.
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../.." && pwd)"
SQL="$ROOT/tests/acceptance/tools/sql.sh"
export SQL_RAW=1

q() { "$SQL" "$1" "$2"; }

case "${1:-}" in
  snapshot)
    q catalog "SELECT id, stock FROM items ORDER BY id" >"$2"
    ;;
  check)
    before="$2"
    since="$3"
    tmp="$(mktemp -d)"
    q catalog "SELECT id, stock FROM items ORDER BY id" >"$tmp/stock_after"
    q catalog "SELECT i.id, i.stock - COALESCE(SUM(ri.qty) FILTER (WHERE r.order_id IS NOT NULL), 0)
               FROM items i
               LEFT JOIN reservation_items ri ON ri.item_id = i.id
               LEFT JOIN reservations r ON r.order_id = ri.order_id AND r.status = 'active' AND r.expires_at > now()
               GROUP BY i.id, i.stock" >"$tmp/available"
    q order "SELECT oi.item_id, SUM(oi.qty) FROM order_items oi JOIN orders o ON o.id = oi.order_id
             WHERE o.created_at >= '$since'
               AND o.status IN ('paid','assembling','assembled','handed_over','delivered','picked_up')
             GROUP BY oi.item_id" >"$tmp/sold"
    q order "SELECT count(*), COALESCE(SUM(total), 0) FROM orders
             WHERE status IN ('paid','assembling','assembled','handed_over','delivered','picked_up')" >"$tmp/orders_paid"
    q order "SELECT count(*) FROM orders WHERE refund_status = 'refunded'" >"$tmp/orders_refunded"
    q order "SELECT count(*) FROM orders WHERE status IN ('reserving','awaiting_payment','payment_timeout')" >"$tmp/orders_stuck"
    q payment "SELECT count(*), COALESCE(SUM(amount), 0) FROM payments WHERE status = 'succeeded'" >"$tmp/payments_ok"
    q payment "SELECT count(*) FROM payments WHERE status = 'refunded'" >"$tmp/payments_refunded"
    for db in account catalog order payment; do
      if [[ "$(q "$db" "SELECT to_regclass('outbox_events') IS NOT NULL")" == t ]]; then
        echo "$db|$(q "$db" "SELECT count(*) FROM outbox_events WHERE published_at IS NULL")"
      fi
    done >"$tmp/outbox"
    user=$(grep -E '^RABBITMQ_USER=' "$ROOT/.env" | cut -d= -f2)
    pass=$(grep -E '^RABBITMQ_PASSWORD=' "$ROOT/.env" | cut -d= -f2)
    port=$(grep -E '^RABBITMQ_UI_PORT=' "$ROOT/.env" | cut -d= -f2)
    curl -fsS -u "$user:$pass" "http://localhost:${port:-15672}/api/queues/%2F/bloomy.dlq" >"$tmp/dlq" 2>/dev/null || echo '{}' >"$tmp/dlq"

    python3 - "$before" "$tmp" <<'EOF'
import json, os, sys
before_file, d = sys.argv[1], sys.argv[2]
read = lambda name: [l.split("|") for l in open(os.path.join(d, name)).read().split("\n") if l.strip()]
before = {r[0]: int(r[1]) for r in (l.split("|") for l in open(before_file).read().split("\n") if l.strip())}
after = {r[0]: int(r[1]) for r in read("stock_after")}
sold = {r[0]: int(r[1]) for r in read("sold")}
fails = 0

def report(ok, text):
    global fails
    print(("OK   " if ok else "FAIL ") + text)
    fails += 0 if ok else 1

neg = [r for r in read("available") if int(r[1]) < 0]
report(not neg, f"available stock never below zero: {len(neg)} items below zero {neg[:5]}")

bad = [(i, before.get(i), after.get(i), sold.get(i, 0)) for i in after
       if i in before and before[i] - after[i] != sold.get(i, 0)]
report(not bad, f"stock before − stock after = sold in paid orders since the start, per item: {len(bad)} mismatches {bad[:5]}")

(op, ot), = [(int(a), int(b)) for a, b in read("orders_paid")]
(pp, pt), = [(int(a), int(b)) for a, b in read("payments_ok")]
report(op == pp and ot == pt, f"paid orders = succeeded payments: orders {op} / {ot} kop., payments {pp} / {pt} kop.")

(orf,), = read("orders_refunded"); (prf,), = read("payments_refunded")
report(orf == prf, f"refunded orders = refunded payments: {orf} / {prf}")

(stuck,), = read("orders_stuck")
report(int(stuck) == 0, f"no order left in reserving / awaiting_payment / payment_timeout: {stuck}")

outbox = read("outbox")
report(all(int(n) == 0 for _, n in outbox), "outbox fully published: " + ", ".join(f"{db} {n}" for db, n in outbox))

dlq = json.load(open(os.path.join(d, "dlq")))
n = dlq.get("messages")
report(n == 0, f"dead letter queue bloomy.dlq is empty: {n if n is not None else 'RabbitMQ API not reachable'}")
sys.exit(1 if fails else 0)
EOF
    ;;
  *) sed -n '2,10p' "$0"; exit 2 ;;
esac
