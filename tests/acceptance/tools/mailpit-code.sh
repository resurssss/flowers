#!/usr/bin/env bash
# Prints the 6-digit code from the newest Bloomy email to an address.
#
#   tests/acceptance/tools/mailpit-code.sh buyer-01@test.bloomy [timeout_seconds]
#
# Waits up to timeout_seconds (default 15) for the email. Prints the code and,
# on stderr, the Mailpit message id (evidence for the case).
. "$(dirname "$0")/common.sh"

email="${1:?usage: mailpit-code.sh EMAIL [TIMEOUT]}"
timeout="${2:-15}"

for _ in $(seq "$timeout"); do
  id=$(curl -fsS --get "$MAILPIT/api/v1/search" --data-urlencode "query=to:\"$email\"" --data-urlencode "limit=1" |
    python3 -c 'import json,sys; m=json.load(sys.stdin).get("messages") or []; print(m[0]["ID"] if m else "")')
  if [[ -n "$id" ]]; then
    code=$(curl -fsS "$MAILPIT/api/v1/message/$id" |
      python3 -c 'import json,re,sys; t=json.load(sys.stdin).get("Text",""); m=re.search(r"\b(\d{6})\b", t); print(m.group(1) if m else "")')
    [[ -n "$code" ]] || die "message $id has no 6-digit code"
    echo "mailpit message id: $id" >&2
    echo "$code"
    exit 0
  fi
  sleep 1
done
die "no email to $email in ${timeout}s"
