#!/usr/bin/env bash
# Logs in through the gateway and prints the JWT.
#
#   tests/acceptance/tools/login.sh EMAIL PASSWORD
#   tests/acceptance/tools/login.sh florist     # staff account from .env
#   tests/acceptance/tools/login.sh admin
. "$(dirname "$0")/common.sh"

case "${1:?usage: login.sh EMAIL PASSWORD | florist | admin}" in
  florist) email=$(envval FLORIST_EMAIL); password=$(envval FLORIST_PASSWORD) ;;
  admin) email=$(envval ADMIN_EMAIL); password=$(envval ADMIN_PASSWORD) ;;
  *) email="$1"; password="${2:?password is required}" ;;
esac

body=$(python3 -c 'import json,sys; print(json.dumps({"email": sys.argv[1], "password": sys.argv[2]}))' "$email" "$password")
resp=$(curl -sS -w '\n%{http_code}' -H 'Content-Type: application/json' -d "$body" "$GATEWAY/api/account/login")
code=$(tail -1 <<<"$resp")
[[ "$code" == 200 ]] || die "login $email: HTTP $code $(head -1 <<<"$resp")"
head -1 <<<"$resp" | python3 -c 'import json,sys; print(json.load(sys.stdin)["token"])'
