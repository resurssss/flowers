# Shared settings of the acceptance tools. Not run on its own: the other tools
# source it. Addresses can be changed with environment variables.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
GATEWAY="${GATEWAY:-http://localhost:8080}"
MAILPIT="${MAILPIT:-http://localhost:8025}"
PROMETHEUS="${PROMETHEUS:-http://localhost:9090}"

# envval NAME: the value of NAME from the root .env (or .env.example), without
# sourcing the file (JWT_PRIVATE_KEY and SMTP_FROM do not survive `source`).
envval() {
  local f="$ROOT/.env"
  [[ -f "$f" ]] || f="$ROOT/.env.example"
  grep -E "^$1=" "$f" | tail -1 | cut -d= -f2- | sed -e 's/^"//' -e 's/"$//'
}

die() { echo "error: $*" >&2; exit 1; }

need() { command -v "$1" >/dev/null || die "$1 is not installed"; }
need curl
need python3
