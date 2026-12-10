#!/bin/sh
# Runs before nginx starts (the official image runs every script in
# /docker-entrypoint.d). Does nothing outside Kubernetes, so the config stays
# the same as in compose.
#  - resolver: the DNS server of the cluster instead of Docker's 127.0.0.11
#  - upstreams: nginx's resolver does not use the search domains of the pod, so
#    "order" would not be found; the full name order.<namespace>.svc.cluster.local is.
set -eu
[ -n "${KUBERNETES_SERVICE_HOST:-}" ] || exit 0

ns=$(cat /var/run/secrets/kubernetes.io/serviceaccount/namespace 2>/dev/null || echo default)
dns=$(awk '/^nameserver/ {print $2; exit}' /etc/resolv.conf)

sed -i "s|resolver 127.0.0.11|resolver ${dns}|" /etc/nginx/nginx.conf
sed -i -E "s#(http://)(account|catalog|order|payment|minio):#\1\2.${ns}.svc.cluster.local:#" /etc/nginx/locations/*.conf
echo "k8s-entrypoint: resolver ${dns}, namespace ${ns}"
