#!/usr/bin/env bash
# Load tests of Bloomy (plan, sections 8–10). Run from anywhere:
#
#   tests/load/run.sh up          # stand + load profile (raised gateway limits, k6, exporters)
#   tests/load/run.sh seed        # once: buyers load-0001… for k6 and sseprobe
#   tests/load/run.sh prepare     # before each test: stock 100000, payment flags off
#   tests/load/run.sh lt-02       # a test: lt-01 … lt-10 (lt-11: see k8s)
#   tests/load/run.sh k8s lt-11   # Kubernetes (Minikube): k6-operator, see tests/load/k8s
#   tests/load/run.sh status | down
#
# Every test writes tests/load/runs/<date>-<id>/: meta.txt, k6.log, summary.json,
# stats.csv (docker stats every 10 s), prom.txt (snapshot of key metrics),
# invariants.txt (tests/load/invariants.sh). Exit code = k6 exit code
# (99: a threshold failed), or 1 when an invariant is broken.
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../.." && pwd)"
cd "$ROOT"
[[ -f .env ]] || cp .env.example .env

BASE=(docker compose -f docker-compose.yml)
LOAD=(docker compose -f docker-compose.yml -f tests/load/compose.loadtest.yaml --profile loadtest)
prom_port=$(grep -E '^PROMETHEUS_PORT=' .env | cut -d= -f2 || true)
PROM="${PROMETHEUS:-http://localhost:${prom_port:-9090}}"
QUIET="${QUIET:-300}" # seconds to wait after a test before the invariants (unpaid orders time out in 5 min)

log() { echo "[$(date -u +%H:%M:%S)] $*"; }

# The gateway config of the load stand: the same files, limits ×1000 and large bursts
# (one k6 IP sends up to ~1000 req/s in a stress past ×5).
generate_nginx() {
  local out="$HERE/.generated/nginx"
  rm -rf "$out" && mkdir -p "$out/locations"
  sed -E -e 's/rate=10r\/s/rate=10000r\/s/' -e 's/rate=30r\/m/rate=30000r\/m/' -e 's/rate=2r\/s/rate=2000r\/s/' \
    infrastructure/nginx/nginx.conf >"$out/nginx.conf"
  for f in infrastructure/nginx/locations/*.conf; do
    sed -E 's/burst=[0-9]+/burst=2000/' "$f" >"$out/locations/$(basename "$f")"
  done
}

k6() { # k6 <run dir name> <script> [k6 args...]
  local dir="$1" script="$2"
  shift 2
  "${LOAD[@]}" run --rm --no-deps k6 run \
    --out experimental-prometheus-rw --tag "testid=$dir" \
    --summary-export "/results/$dir/summary.json" "$@" "/scripts/$script"
}

stats_sampler() { # writes CSV until killed
  echo "time,container,cpu_percent,mem_usage" >"$1"
  while true; do
    docker stats --no-stream --format '{{.Name}},{{.CPUPerc}},{{.MemUsage}}' 2>/dev/null |
      sed "s|^|$(date -u +%Y-%m-%dT%H:%M:%SZ),|" >>"$1" || true
    sleep 10
  done
}

prom_snapshot() { # key metrics at the end of a test, over the test duration
  local range="$1" out="$2"
  python3 - "$PROM" "$range" >"$out" <<'EOF' || echo "prometheus snapshot failed" >>"$out"
import json, sys, urllib.parse, urllib.request
prom, rng = sys.argv[1], sys.argv[2]
queries = {
  "p95 by service, s": f'histogram_quantile(0.95, sum by (le, service) (rate(bloomy_http_request_duration_seconds_bucket{{port="public"}}[{rng}])))',
  "requests by service and code": f'sum by (service, code) (increase(bloomy_http_requests_total{{port="public"}}[{rng}]))',
  "5xx share by service": f'sum by (service) (increase(bloomy_http_requests_total{{port="public",code=~"5.."}}[{rng}])) / sum by (service) (increase(bloomy_http_requests_total{{port="public"}}[{rng}]))',
  "outgoing calls": f'sum by (service, target, result) (increase(bloomy_outgoing_requests_total[{rng}]))',
  "breaker state (max)": f'max_over_time(bloomy_circuit_breaker_state[{rng}])',
  "orders created / paid / cancelled": f'sum(increase(bloomy_orders_created_total[{rng}])) or vector(0)',
  "orders paid": f'sum(increase(bloomy_orders_paid_total[{rng}]))',
  "orders cancelled by reason": f'sum by (reason) (increase(bloomy_orders_cancelled_total[{rng}]))',
  "payments by status": f'sum by (status) (increase(bloomy_payments_total[{rng}]))',
  "sse connections (max)": f'max_over_time(sum(bloomy_sse_connections)[{rng}:15s])',
  "rabbitmq messages ready (max)": f'max_over_time(sum(rabbitmq_queue_messages_ready)[{rng}:15s])',
  "postgres connections (max)": f'max_over_time(sum by (datname) (pg_stat_activity_count)[{rng}:15s])',
  "redis hit ratio": f'sum(increase(redis_keyspace_hits_total[{rng}])) / (sum(increase(redis_keyspace_hits_total[{rng}])) + sum(increase(redis_keyspace_misses_total[{rng}])))',
}
for title, q in queries.items():
    url = prom + "/api/v1/query?" + urllib.parse.urlencode({"query": q})
    try:
        d = json.load(urllib.request.urlopen(url, timeout=10))
        rows = d["data"]["result"]
        print(f"## {title}")
        for r in rows:
            labels = ",".join(f"{k}={v}" for k, v in sorted(r["metric"].items()) if k != "__name__") or "-"
            print(f"  {labels}  {float(r['value'][1]):.4g}")
        if not rows:
            print("  (no data)")
    except Exception as e:
        print(f"## {title}\n  error: {e}")
EOF
}

# at <seconds> <command...>: run a command that many seconds after the test starts
at() {
  local delay="$1"
  shift
  (sleep "$delay" && log "chaos: $*" && "$@") &
  CHAOS+=($!)
}

run_test() {
  local id="$1" script
  case "$id" in
    lt-01) script=lt-01-smoke.js ;;
    lt-02) script=lt-02-load.js ;;
    lt-03) script=lt-03-stress.js ;;
    lt-04) script=lt-04-spike.js ;;
    lt-05) script=lt-05-soak.js ;;
    lt-06) script=lt-06-contention.js ;;
    lt-07) script=lt-07-cache.js ;;
    lt-08) script=lt-08-failures.js ;;
    lt-09) script=lt-09-limits.js ;;
    lt-10) script= ;;
    *) echo "unknown test $id" >&2; exit 2 ;;
  esac
  local dir run
  dir="$(date +%Y-%m-%d-%H%M)-$id"
  run="$HERE/runs/$dir"
  mkdir -p "$run" && chmod 777 "$run"
  {
    echo "test: $id"
    echo "commit: $(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
    echo "started: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
    echo "host: $(uname -srm)"
    if [[ "$(uname)" == Darwin ]]; then
      echo "cpu: $(sysctl -n hw.ncpu) cores, $(sysctl -n machdep.cpu.brand_string 2>/dev/null)"
      echo "memory: $(( $(sysctl -n hw.memsize) / 1073741824 )) GB"
    else
      echo "cpu: $(nproc) cores"; echo "memory: $(free -g | awk '/Mem:/{print $2}') GB"
    fi
    echo "docker: $(docker info --format '{{.NCPU}} CPUs, {{.MemTotal}} bytes' 2>/dev/null)"
    echo; "${BASE[@]}" ps --format 'table {{.Service}}\t{{.Status}}'
  } >"$run/meta.txt"

  if [[ "$id" == lt-06 ]]; then # the contended stock is set before the snapshot
    "$ROOT/tests/acceptance/tools/seed-stock.sh" "${STOCK:-100}" 0b0e0000-0000-4000-8000-000000000105 >/dev/null
  fi
  local since; since="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  "$HERE/invariants.sh" snapshot "$run/stock-before.txt"
  stats_sampler "$run/stats.csv" & local sampler=$!
  CHAOS=()
  local start=$SECONDS code=0

  case "$id" in
    lt-02)
      # SSE latency next to the load: 200 streams, one advance every 2 s (SSE_DURATION = the k6 run)
      ("${LOAD[@]}" run --rm --no-deps sseprobe -listeners 200 -buyers 20 -every 2s -duration "${SSE_DURATION:-17m}" \
        -out "/results/$dir/sseprobe.json" >"$run/sseprobe.log" 2>&1 || true) & CHAOS+=($!)
      ;;
    lt-07)
      at 300 "${BASE[@]}" stop redis
      at 480 "${BASE[@]}" start redis
      ;;
    lt-08)
      at 300 "${BASE[@]}" stop catalog
      at 360 "${BASE[@]}" start catalog
      at 660 "${BASE[@]}" stop payment
      at 720 "${BASE[@]}" start payment
      ;;
    lt-09)
      log "gateway with the real limits for LT-09"
      "${BASE[@]}" up -d --force-recreate nginx >/dev/null
      sleep 5
      ;;
  esac

  log "running $id"
  if [[ "$id" == lt-10 ]]; then
    "${LOAD[@]}" run --rm --no-deps sseprobe -listeners "${LISTENERS:-500}" -buyers 40 -every 1s \
      -duration "${DURATION:-10m}" -out "/results/$dir/sseprobe.json" 2>&1 | tee "$run/sseprobe.log" || code=$?
  else
    k6 "$dir" "$script" 2>&1 | tee "$run/k6.log" || code=$? # pipefail: the k6 exit code
  fi
  local elapsed=$(( SECONDS - start ))
  for p in ${CHAOS[@]+"${CHAOS[@]}"}; do wait "$p" 2>/dev/null || true; done
  kill "$sampler" 2>/dev/null || true

  if [[ "$id" == lt-09 ]]; then
    log "gateway back to the load profile"
    "${LOAD[@]}" up -d --force-recreate nginx >/dev/null
  fi
  if [[ "$id" == lt-07 || "$id" == lt-08 ]]; then
    "${BASE[@]}" start redis catalog payment >/dev/null 2>&1 || true
  fi

  prom_snapshot "$(( elapsed + 30 ))s" "$run/prom.txt"
  if [[ "$id" =~ ^lt-0[234568]$ ]]; then # tests that may leave unpaid orders
    log "waiting ${QUIET}s before the invariants (QUIET=…)"
    sleep "$QUIET"
  fi
  local inv=0
  "$HERE/invariants.sh" check "$run/stock-before.txt" "$since" | tee "$run/invariants.txt" || inv=$?
  log "done: $run (k6 exit $code, invariants exit $inv)"
  [[ $code -ne 0 ]] && exit "$code"
  exit "$inv"
}

case "${1:-}" in
  up)
    generate_nginx
    # without the profile: the stand itself, with the load nginx and prometheus
    docker compose -f docker-compose.yml -f tests/load/compose.loadtest.yaml up -d --build --wait
    "${LOAD[@]}" up -d postgres-exporter redis-exporter
    "${LOAD[@]}" build sseprobe
    "${LOAD[@]}" pull k6
    log "load stand is up; Grafana http://localhost:3000, Prometheus $PROM"
    ;;
  down)
    "${LOAD[@]}" rm -sf postgres-exporter redis-exporter 2>/dev/null || true
    "${BASE[@]}" up -d --force-recreate nginx prometheus
    log "nginx and prometheus are back to the normal config"
    ;;
  status) "${LOAD[@]}" ps ;;
  seed)
    d="$(date +%Y-%m-%d-%H%M)-seed"; mkdir -p "$HERE/runs/$d" && chmod 777 "$HERE/runs/$d"
    k6 "$d" seed-users.js
    ;;
  prepare)
    d="$(date +%Y-%m-%d-%H%M)-prepare"; mkdir -p "$HERE/runs/$d" && chmod 777 "$HERE/runs/$d"
    k6 "$d" prepare.js
    ;;
  lt-*) run_test "$1" ;;
  k8s) shift; exec "$HERE/k8s/run-k8s.sh" "$@" ;;
  *) sed -n '2,16p' "$0"; exit 2 ;;
esac
