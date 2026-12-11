#!/usr/bin/env bash
# Load tests in Minikube (stand S2) with k6-operator: several k6 runner pods share
# the load, past the gateway (MODE=direct), straight to the services of namespace bloomy.
#
#   tests/load/run.sh k8s install     # once: k6-operator v1.8.0 into the cluster
#   tests/load/run.sh k8s seed        # buyers load-0001… in the cluster's database
#   tests/load/run.sh k8s prepare     # stock 100000, payment flags off
#   tests/load/run.sh k8s lt-03       # stress, 4 runner pods
#   tests/load/run.sh k8s lt-08       # target load (2 runners), one Order pod deleted at minute 3
#   tests/load/run.sh k8s lt-11       # scaling: Order and Catalog with 1, then 2 replicas
#   tests/load/run.sh k8s clean       # delete finished TestRuns
#
# Needs a cluster from `make k8s-start && make k8s-deploy`. Results:
# tests/load/runs/<date>-k8s-<id>/ (k6 output of every runner pod, kubectl top if available).
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../../.." && pwd)"
NS=bloomy
OPERATOR=v1.8.0
K6_IMAGE=grafana/k6:2.4.0
kc() { kubectl -n "$NS" "$@"; }
log() { echo "[$(date -u +%H:%M:%S)] $*"; }

scripts_configmap() {
  kubectl create configmap bloomy-k6-scripts -n "$NS" --from-file="$ROOT/tests/load/k6" \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
}

# testrun NAME SCRIPT PARALLELISM [extra k6 args as one string]
testrun() {
  local name="$1" script="$2" parallelism="$3" args="${4:-}"
  scripts_configmap
  kc delete testrun "$name" --ignore-not-found >/dev/null
  cat <<EOF | kc apply -f - >/dev/null
apiVersion: k6.io/v1alpha1
kind: TestRun
metadata:
  name: $name
spec:
  parallelism: $parallelism
  script:
    configMap:
      name: bloomy-k6-scripts
      file: $script
  arguments: --tag testid=$name $args
  runner:
    image: $K6_IMAGE
    env:
      - { name: MODE, value: direct }
      - { name: ACCOUNT_URL, value: "http://account:8080" }
      - { name: CATALOG_URL, value: "http://catalog:8080" }
      - { name: ORDER_URL, value: "http://order:8080" }
      - { name: PAYMENT_URL, value: "http://payment:8080" }
      - { name: MAILPIT_URL, value: "http://mailpit:8025" }
      - { name: K6_NO_USAGE_REPORT, value: "true" }
      - { name: FLORIST_EMAIL, valueFrom: { secretKeyRef: { name: bloomy-secrets, key: FLORIST_EMAIL } } }
      - { name: FLORIST_PASSWORD, valueFrom: { secretKeyRef: { name: bloomy-secrets, key: FLORIST_PASSWORD } } }
      - { name: ADMIN_EMAIL, valueFrom: { secretKeyRef: { name: bloomy-secrets, key: ADMIN_EMAIL } } }
      - { name: ADMIN_PASSWORD, valueFrom: { secretKeyRef: { name: bloomy-secrets, key: ADMIN_PASSWORD } } }
EOF
  log "TestRun $name: $script, $parallelism runner pod(s)"
  local stage=""
  until [[ "$stage" == finished || "$stage" == error ]]; do
    sleep 10
    stage=$(kc get testrun "$name" -o jsonpath='{.status.stage}' 2>/dev/null || true)
    printf '.'
  done
  echo
  log "TestRun $name: $stage"
}

collect() { # collect NAME DIR
  mkdir -p "$2"
  kc logs -l "k6_cr=$1,runner=true" --tail=-1 --prefix >"$2/k6.log" 2>&1 || true
  kc get pods -o wide >"$2/pods.txt" 2>&1 || true
  kubectl top pods -n "$NS" >"$2/top.txt" 2>&1 || echo "kubectl top: enable metrics-server (minikube addons enable metrics-server -p bloomy)" >"$2/top.txt"
  log "results: $2"
}

scale() {
  kc scale deploy/order deploy/catalog --replicas="$1" >/dev/null
  kc rollout status deploy/order --timeout=180s >/dev/null
  kc rollout status deploy/catalog --timeout=180s >/dev/null
  log "order and catalog: $1 replica(s)"
}

stamp="$(date +%Y-%m-%d-%H%M)"
case "${1:-}" in
  install)
    kubectl apply --server-side -f "https://raw.githubusercontent.com/grafana/k6-operator/$OPERATOR/bundle.yaml"
    kubectl -n k6-operator-system rollout status deploy --timeout=180s
    ;;
  seed) testrun bloomy-seed seed-users.js 1 && collect bloomy-seed "$ROOT/tests/load/runs/$stamp-k8s-seed" ;;
  prepare) testrun bloomy-prepare prepare.js 1 && collect bloomy-prepare "$ROOT/tests/load/runs/$stamp-k8s-prepare" ;;
  lt-03) testrun bloomy-lt-03 lt-03-stress.js "${PARALLELISM:-4}" && collect bloomy-lt-03 "$ROOT/tests/load/runs/$stamp-k8s-lt-03" ;;
  lt-08)
    (sleep 180 && pod=$(kc get pods -l app=order -o name | head -1) && log "deleting $pod" && kc delete "$pod" --wait=false) &
    testrun bloomy-lt-08 lt-11-scaling.js 2 "-e SCALE=1 -e DURATION=8m"
    collect bloomy-lt-08 "$ROOT/tests/load/runs/$stamp-k8s-lt-08"
    wait
    ;;
  lt-11)
    for r in 1 2; do
      scale "$r"
      testrun "bloomy-lt-11-r$r" lt-11-scaling.js "${PARALLELISM:-2}" "-e SCALE=${SCALE:-2.5} -e DURATION=${DURATION:-10m}"
      collect "bloomy-lt-11-r$r" "$ROOT/tests/load/runs/$stamp-k8s-lt-11-r$r"
    done
    scale 2 # as in the manifests
    ;;
  clean) kc delete testrun --all ;;
  *) sed -n '2,14p' "$0"; exit 2 ;;
esac
