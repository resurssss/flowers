#!/usr/bin/env bash
# A read-only SQL query in a service database (inside the postgres container).
#
#   tests/acceptance/tools/sql.sh order "SELECT status, total FROM orders ORDER BY created_at DESC LIMIT 5"
#
# Databases: account, catalog, order, payment. The session is read-only
# (default_transaction_read_only), so an INSERT, UPDATE or DELETE fails.
# SQL_RAW=1: rows only, columns separated by "|" (for scripts).
. "$(dirname "$0")/common.sh"

svc="${1:?usage: sql.sh account|catalog|order|payment \"SELECT ...\"}"
query="${2:?query is required}"
case "$svc" in account | catalog | order | payment) ;; *) die "unknown database $svc" ;; esac

password=$(envval "$(echo "$svc" | tr a-z A-Z)_DB_PASSWORD")
format=(-P pager=off)
[[ -n "${SQL_RAW:-}" ]] && format=(-t -A -F '|')
cd "$ROOT"
docker compose exec -T \
  -e PGPASSWORD="$password" \
  -e PGOPTIONS='-c default_transaction_read_only=on' \
  postgres psql -h localhost -U "$svc" -d "${svc}_db" -v ON_ERROR_STOP=1 "${format[@]}" -c "$query"
