#!/usr/bin/env bash
# Registers a buyer through the gateway (code from Mailpit) and prints the JWT.
# If the buyer already exists, just logs in.
#
#   tests/acceptance/tools/register-buyer.sh buyer-01@test.bloomy [PASSWORD] [PHONE] [NAME]
#
# Defaults: password Bloomy2026, a phone made from the email (unique per email),
# name "Тест Покупатель".
. "$(dirname "$0")/common.sh"

email="${1:?usage: register-buyer.sh EMAIL [PASSWORD] [PHONE] [NAME]}"
password="${2:-Bloomy2026}"
phone="${3:-$(python3 -c 'import hashlib,sys; print("+7900" + str(int(hashlib.sha1(sys.argv[1].encode()).hexdigest(), 16))[:7])' "$email")}"
name="${4:-Тест Покупатель}"
here="$(dirname "$0")"

if token=$("$here/login.sh" "$email" "$password" 2>/dev/null); then
  echo "$token"
  exit 0
fi

body=$(python3 -c 'import json,sys; print(json.dumps({"name": sys.argv[1], "phone": sys.argv[2], "email": sys.argv[3], "password": sys.argv[4]}))' "$name" "$phone" "$email" "$password")
code=$(curl -sS -o /tmp/bloomy-register.$$ -w '%{http_code}' -H 'Content-Type: application/json' -d "$body" "$GATEWAY/api/account/register")
[[ "$code" == 202 ]] || die "register $email: HTTP $code $(cat /tmp/bloomy-register.$$)"
rm -f /tmp/bloomy-register.$$

otp=$("$here/mailpit-code.sh" "$email")
body=$(python3 -c 'import json,sys; print(json.dumps({"email": sys.argv[1], "code": sys.argv[2]}))' "$email" "$otp")
resp=$(curl -sS -w '\n%{http_code}' -H 'Content-Type: application/json' -d "$body" "$GATEWAY/api/account/register/confirm")
[[ "$(tail -1 <<<"$resp")" == 200 ]] || die "confirm $email: $(head -1 <<<"$resp")"
head -1 <<<"$resp" | python3 -c 'import json,sys; print(json.load(sys.stdin)["token"])'
