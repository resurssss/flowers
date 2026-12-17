#!/bin/sh
# Build the images into the Minikube node and deploy the stack. The same script is
# used by `make k8s-deploy` and by the deploy-dev job in CI.
#
#   infrastructure/k8s/deploy.sh [build|apply|wait|smoke|all]    (default: all)
#
# MINIKUBE_PROFILE: Minikube profile (default: bloomy). NAMESPACE: default bloomy.
set -eu

profile="${MINIKUBE_PROFILE:-bloomy}"
ns="${NAMESPACE:-bloomy}"
root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"

build() {
  # build with the local Docker, then copy the images into the Minikube node
  # (no registry; pods use imagePullPolicy IfNotPresent)
  for svc in account catalog order payment; do
    docker build -q -f infrastructure/Dockerfile --build-arg SERVICE="$svc" -t "bloomy-$svc:dev" .
  done
  docker build -q -f infrastructure/nginx/Dockerfile -t bloomy-gateway:dev .
  for img in account catalog order payment gateway; do
    minikube -p "$profile" image load --overwrite=true "bloomy-$img:dev"
  done
}

apply() {
  # the pod template of a Job cannot be changed: a repeated deploy would fail
  # when it changed (the job is safe to run again, it only creates the bucket)
  kubectl -n "$ns" delete job/minio-init --ignore-not-found >/dev/null
  kubectl kustomize --load-restrictor=LoadRestrictionsNone infrastructure/k8s | kubectl apply -f -
  # one JWT signing key for all Account replicas, made once and kept across deploys
  if ! kubectl -n "$ns" get secret bloomy-jwt >/dev/null 2>&1; then
    key=$(openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 2>/dev/null)
    kubectl -n "$ns" create secret generic bloomy-jwt --from-literal=JWT_PRIVATE_KEY="$key" >/dev/null
  fi
  # the images are rebuilt under the same tag: new pods are needed to pick them up
  kubectl -n "$ns" rollout restart deployment/account deployment/catalog deployment/order \
    deployment/payment deployment/gateway >/dev/null
}

wait_ready() {
  kubectl -n "$ns" rollout status statefulset/postgres --timeout=300s
  kubectl -n "$ns" rollout status statefulset/rabbitmq --timeout=300s
  for d in redis minio mailpit account catalog order payment gateway prometheus grafana; do
    kubectl -n "$ns" rollout status "deployment/$d" --timeout=300s
  done
  kubectl -n "$ns" wait --for=condition=complete job/minio-init --timeout=300s
}

smoke() {
  # through the gateway, the way a browser goes: public routes only
  # port-forward works the same on Linux (CI) and on macOS with the Docker driver,
  # where the NodePort is not reachable from the host
  port=18080
  kubectl -n "$ns" port-forward svc/gateway "$port":80 >/dev/null 2>&1 &
  pf=$!
  trap 'kill $pf 2>/dev/null' EXIT
  url="http://127.0.0.1:$port"
  i=0
  until curl -s -o /dev/null --max-time 2 "$url/healthz"; do
    i=$((i + 1)); [ "$i" -lt 30 ] || { echo "gateway is not reachable"; return 1; }
    sleep 1
  done
  echo "gateway: $url"
  check() {
    code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "$url$1" || true)
    echo "  $1 -> $code (expected $2)"
    [ "$code" = "$2" ] || { echo "smoke check failed: $1"; return 1; }
  }
  check /healthz 200
  check /api/orders 401          # no token: the service itself checks JWT
  check /api/orders/slots 401
  check / 200                    # the site
}

case "${1:-all}" in
  build) build ;;
  apply) apply ;;
  wait) wait_ready ;;
  smoke) smoke ;;
  all) build; apply; wait_ready; smoke ;;
  *) echo "usage: $0 [build|apply|wait|smoke|all]"; exit 2 ;;
esac
