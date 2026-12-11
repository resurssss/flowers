#!/usr/bin/env bash
# Log lines of the gateway and the services that carry one correlation id.
#
#   tests/acceptance/tools/logs.sh 3f1c9a...   [services...]
#
# Default services: nginx account catalog order payment.
. "$(dirname "$0")/common.sh"

rid="${1:?usage: logs.sh X-REQUEST-ID [service...]}"
shift
services=("$@")
[[ ${#services[@]} -gt 0 ]] || services=(nginx account catalog order payment)
cd "$ROOT"
for s in "${services[@]}"; do
  docker compose logs --no-color --no-log-prefix "$s" 2>/dev/null | grep -F "$rid" | sed "s/^/$s | /" || true
done
