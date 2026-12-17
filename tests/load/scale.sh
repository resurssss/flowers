#!/usr/bin/env bash
# LT-12: the same load on more and more copies of every service.
#
#   tests/load/run.sh up && tests/load/run.sh seed      # once, as for the other tests
#   tests/load/scale.sh                                  # steps 1 5 10 30
#   STEPS="1 30" SCALE=3 HOLD=3m tests/load/scale.sh
#   PG100=1 tests/load/scale.sh                          # PostgreSQL limit before the fix (compose.pg100.yaml)
#
# Every step: docker compose --scale account=N catalog=N order=N payment=N, wait for
# the replicas, then k6 lt-12-replicas.js (the load model × SCALE) together with
# sseprobe (SSE status latency across all Order replicas), then the business
# invariants. Results: tests/load/runs/<date>-lt-12/step-NN/ and summary.md
# (one row per step). The services go back to one copy at the end (KEEP=1 keeps them).
#
# JWT_PRIVATE_KEY must be set (in .env or the environment): without it every Account
# copy makes its own key and a token from one copy is rejected by the others.
set -euo pipefail

scale_to_one() {
  log "back to one copy of every service"
  "${LOAD[@]}" up -d --no-deps --wait --scale account=1 --scale catalog=1 --scale order=1 --scale payment=1 "${SERVICES[@]}" >/dev/null 2>&1 || true
}
back_to_one() { [[ "${KEEP:-0}" == 1 ]] || scale_to_one; } # also on an error: other tests expect one copy
trap back_to_one EXIT

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../.." && pwd)"
cd "$ROOT"
[[ -f .env ]] || cp .env.example .env

FILES=(-f docker-compose.yml -f tests/load/compose.loadtest.yaml)
[[ "${PG100:-0}" == 1 ]] && FILES+=(-f tests/load/compose.pg100.yaml)
LOAD=(docker compose "${FILES[@]}" --profile loadtest)
STEPS="${STEPS:-1 5 10 30}"
SCALE="${SCALE:-3}"
HOLD="${HOLD:-3m}"
QUIET="${QUIET:-90}"
SERVICES=(account catalog order payment)

log() { echo "[$(date -u +%H:%M:%S)] $*"; }

key="${JWT_PRIVATE_KEY:-$(grep -E '^JWT_PRIVATE_KEY=' .env | cut -d= -f2- || true)}"
if [[ -z "$key" ]]; then
  echo "JWT_PRIVATE_KEY is empty: Account copies would sign with different keys." >&2
  echo "Set it in .env (see .env.example) or export it for this run." >&2
  exit 2
fi

seconds() { local d="$1" t=0; [[ "$d" =~ ([0-9]+)m ]] && t=$((t + ${BASH_REMATCH[1]} * 60)); [[ "$d" =~ ([0-9]+)s ]] && t=$((t + ${BASH_REMATCH[1]})); echo "$t"; }
hold_s=$(seconds "$HOLD")

run="$HERE/runs/$(date +%Y-%m-%d-%H%M)-lt-12${PG100:+-pg100}"
mkdir -p "$run" && chmod 777 "$run"
{
  echo "test: lt-12 replicas, steps: $STEPS, load: model × $SCALE for 30s + $HOLD, pg100: ${PG100:-0}"
  echo "commit: $(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
  echo "started: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "host: $(uname -srm)"
  echo "docker: $(docker info --format '{{.NCPU}} CPUs, {{.MemTotal}} bytes' 2>/dev/null)"
  echo "postgres max_connections: $("${LOAD[@]}" exec -T postgres psql -U postgres -tAc 'show max_connections' 2>/dev/null || echo ?)"
} >"$run/meta.txt"

# recreate PostgreSQL if its max_connections differs from the files used now
"${LOAD[@]}" up -d --wait postgres >/dev/null
echo "postgres max_connections (in use): $("${LOAD[@]}" exec -T postgres psql -U postgres -tAc 'show max_connections')" >>"$run/meta.txt"

# wait_reachable <seconds>: until every copy answers /health on its own address
# from the gateway and from order-1; prints "<reachable>/<all>"
wait_reachable() {
  local limit=$1 start=$SECONDS ips bad all proj=${COMPOSE_PROJECT_NAME:-bloomy}
  while :; do
    ips=$(for s in "${SERVICES[@]}"; do
      docker ps -q --filter "label=com.docker.compose.project=$proj" --filter "label=com.docker.compose.service=$s"
    done | xargs docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}')
    all=$(echo "$ips" | wc -w | tr -d ' ')
    bad=0
    for from in "$proj-nginx-1" "$proj-order-1"; do
      bad=$(( bad + $(docker exec "$from" sh -c "for ip in $(echo $ips); do (wget -q -T 1 -O /dev/null http://\$ip:8081/health 2>/dev/null || echo x) & done; wait" | grep -c x || true) ))
    done
    if [[ $bad == 0 || $(( SECONDS - start )) -ge $limit ]]; then
      echo "$(( all - bad / 2 ))/$all"
      return
    fi
    sleep 3
  done
}

replicas() { # running and healthy copies of a service
  local s="$1" all healthy
  all=$("${LOAD[@]}" ps --format '{{.Service}} {{.State}}' "$s" 2>/dev/null | grep -c " running" || true)
  healthy=$("${LOAD[@]}" ps --format '{{.Service}} {{.Status}}' "$s" 2>/dev/null | grep -c "(healthy)" || true)
  echo "$healthy/$all"
}

for n in $STEPS; do
  step="$run/step-$(printf %02d "$n")"
  mkdir -p "$step" && chmod 777 "$step"
  log "step $n: scaling ${SERVICES[*]} to $n"
  since="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  # before scaling: with many copies PostgreSQL may have no free connection left
  "$HERE/invariants.sh" snapshot "$step/stock-before.txt"
  t0=$SECONDS
  up_ok=1
  "${LOAD[@]}" up -d --no-deps --wait --wait-timeout 240 \
    --scale account="$n" --scale catalog="$n" --scale order="$n" --scale payment="$n" \
    "${SERVICES[@]}" >"$step/up.log" 2>&1 || up_ok=0
  up_s=$(( SECONDS - t0 ))
  # "healthy" is checked inside the container. On Docker Desktop a container that
  # has just started may still be unreachable from the others for a minute or two,
  # yet its address is already in the DNS. Wait until every copy answers over the
  # network from the gateway and from Order, as a Kubernetes readiness probe would.
  t1=$SECONDS
  reachable=$(wait_reachable 240)
  net_s=$(( SECONDS - t1 ))
  # nginx resolves the names every 5 s; give it and the JWKS caches a moment
  sleep 10
  {
    echo "scale: $n, compose up --wait ok: $up_ok, took ${up_s}s"
    echo "reachable over the network: $reachable, waited ${net_s}s"
    for s in "${SERVICES[@]}"; do echo "$s healthy/running: $(replicas "$s")"; done
    echo "containers running: $(docker ps -q | wc -l | tr -d ' ')"
    echo "postgres connections: $("${LOAD[@]}" exec -T postgres psql -U postgres -tAc 'select count(*) from pg_stat_activity' 2>/dev/null)"
  } >"$step/replicas.txt"
  cat "$step/replicas.txt"

  docker stats --no-stream --format '{{.Name}},{{.CPUPerc}},{{.MemUsage}}' >"$step/stats-before.csv" 2>/dev/null || true

  log "step $n: k6 (model × $SCALE) and sseprobe"
  rel="$(basename "$run")/$(basename "$step")"
  ("${LOAD[@]}" run --rm --no-deps sseprobe -listeners "${LISTENERS:-100}" -buyers 10 -every 2s \
    -duration "$(( hold_s + 30 ))s" -out "/results/$rel/sseprobe.json" >"$step/sseprobe.log" 2>&1 || true) &
  probe=$!
  # docker stats in the middle of the hold
  (sleep $(( 30 + hold_s / 2 )); docker stats --no-stream --format '{{.Name}},{{.CPUPerc}},{{.MemUsage}}' >"$step/stats-load.csv" 2>/dev/null || true) &
  sampler=$!
  code=0
  "${LOAD[@]}" run --rm --no-deps k6 run --out experimental-prometheus-rw --tag "testid=lt-12-x$n" \
    -e SCALE="$SCALE" -e HOLD="$HOLD" --summary-export "/results/$rel/summary.json" \
    /scripts/lt-12-replicas.js >"$step/k6.log" 2>&1 || code=$?
  wait "$probe" "$sampler" 2>/dev/null || true
  echo "$code" >"$step/k6-exit.txt"
  {
    echo "postgres connections after load: $("${LOAD[@]}" exec -T postgres psql -U postgres -tAc 'select count(*) from pg_stat_activity' 2>/dev/null)"
    echo "restarts: $(docker ps -a --filter "label=com.docker.compose.project=${COMPOSE_PROJECT_NAME:-bloomy}" --format '{{.Names}} {{.Status}}' | grep -cE 'Restarting|Exited \([1-9]' || true)"
    echo "log lines 'too many clients': $("${LOAD[@]}" logs --since "$since" "${SERVICES[@]}" 2>/dev/null | grep -c 'too many clients' || true)"
    echo "log lines level ERROR: $("${LOAD[@]}" logs --since "$since" "${SERVICES[@]}" 2>/dev/null | grep -c '"level":"ERROR"' || true)"
  } >>"$step/replicas.txt"
  "${LOAD[@]}" logs --since "$since" "${SERVICES[@]}" 2>/dev/null | grep '"level":"ERROR"' | head -200 >"$step/errors.log" || true

  log "step $n: k6 exit $code; ${QUIET}s of quiet, then the invariants"
  sleep "$QUIET"
  # with many copies the check itself may get no PostgreSQL connection: try, and if
  # it cannot connect, go back to one copy first (the next step scales up again)
  echo "invariants with $n copies running: $(SQL_RAW=1 "$ROOT/tests/acceptance/tools/sql.sh" order 'SELECT 1' >/dev/null 2>&1 && echo connected || echo 'no connection (PostgreSQL slots are used up)')" >>"$step/replicas.txt"
  grep -q 'no connection' "$step/replicas.txt" && scale_to_one
  inv=0
  "$HERE/invariants.sh" check "$step/stock-before.txt" "$since" >"$step/invariants.txt" 2>&1 || inv=$?
  echo "$inv" >"$step/invariants-exit.txt"
  grep -E '^(OK|FAIL)' "$step/invariants.txt" | sed 's/^/  /' || sed 's/^/  /' "$step/invariants.txt"
done


python3 - "$run" <<'EOF'
import json, os, re, sys
run = sys.argv[1]
rows = []
for d in sorted(os.listdir(run)):
    if not d.startswith("step-"):
        continue
    p = os.path.join(run, d)
    def read(name, default=""):
        try:
            return open(os.path.join(p, name)).read()
        except OSError:
            return default
    rep = read("replicas.txt")
    m = {}
    try:
        m = json.load(open(os.path.join(p, "summary.json")))["metrics"]
    except Exception:
        pass
    def p95(name):
        v = m.get(f"http_req_duration{{name:{name}}}", {}).get("p(95)")
        return f"{v:.0f}" if v is not None else "—"
    reqs = m.get("http_reqs", {})
    failed = m.get("http_req_failed", {}).get("value")
    checks = m.get("checks", {}).get("value")
    sse = {}
    try:
        sse = json.load(open(os.path.join(p, "sseprobe.json")))
    except Exception:
        pass
    inv = read("invariants.txt")
    fails = len(re.findall(r"^FAIL", inv, re.M))
    oks = len(re.findall(r"^OK", inv, re.M))
    healthy = " ".join(re.findall(r"^(\w+) healthy/running: (\S+)", rep, re.M) and
                       [f"{s}={v}" for s, v in re.findall(r"^(\w+) healthy/running: (\S+)", rep, re.M)])
    pg = re.search(r"postgres connections after load: (\d+)", rep)
    tmc = re.search(r"too many clients': (\d+)", rep)
    rows.append([
        d[5:].lstrip("0") or "0", healthy, read("k6-exit.txt").strip() or "?",
        f"{reqs.get('count', 0)} ({reqs.get('rate', 0):.0f}/s)",
        f"{failed * 100:.2f}" if failed is not None else "—",
        f"{checks * 100:.1f}" if checks is not None else "—",
        p95("catalog_list"), p95("order_create"), p95("pay_confirm"), p95("orders_list"),
        f"{sse.get('p95_ms', 0):.0f} / {sse.get('missing', '?')} / {sse.get('stream_drops', '?')}" if sse else "—",
        pg.group(1) if pg else "?", tmc.group(1) if tmc else "?",
        f"{oks} OK, {fails} FAIL" if inv else "—",
    ])
head = ["копий", "healthy/running", "k6 exit", "запросов", "ошибок %", "checks %",
        "p95 витрина, мс", "p95 заказ, мс", "p95 оплата, мс", "p95 мои заказы, мс",
        "SSE p95 мс / потеряно / обрывы", "соединений PG", "too many clients", "инварианты"]
with open(os.path.join(run, "summary.md"), "w") as f:
    f.write("# LT-12: одна и та же нагрузка на 1…N копиях каждого сервиса\n\n")
    f.write(open(os.path.join(run, "meta.txt")).read().replace("\n", "  \n") + "\n")
    f.write("| " + " | ".join(head) + " |\n| " + " | ".join("---" for _ in head) + " |\n")
    for r in rows:
        f.write("| " + " | ".join(r) + " |\n")
    f.write("\nk6 exit: 0 — все пороги SLO выполнены, 99 — нарушен порог. Подробности — в папках step-NN.\n")
print(open(os.path.join(run, "summary.md")).read())
EOF
log "done: $run"
