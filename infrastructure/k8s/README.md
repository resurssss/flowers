# Kubernetes (Minikube)

The whole stack from `docker-compose.yml` in a cluster: PostgreSQL, Redis,
RabbitMQ, MinIO, Mailpit, four services, the gateway, Prometheus and Grafana.
It is for development and for the demo, not for production.

## Run

Needs Docker, `minikube` and `kubectl`.

```bash
make k8s-start     # a cluster named "bloomy" (4 CPU, 4 GB)
make k8s-deploy    # builds the images inside Minikube, applies, waits, checks
make k8s-url       # the gateway on http://localhost:8080 (port-forward)
```

`make k8s-deploy` is `infrastructure/k8s/deploy.sh all`, the same script that the
`deploy-dev` job in CI runs. Steps can be run alone: `build`, `apply`, `wait`, `smoke`.

Other windows into the cluster:

```bash
kubectl -n bloomy port-forward svc/grafana 3000:3000      # admin / admin
kubectl -n bloomy port-forward svc/prometheus 9090:9090
kubectl -n bloomy port-forward svc/mailpit 8025:8025      # emails with codes
kubectl -n bloomy port-forward svc/rabbitmq 15672:15672   # bloomy / bloomy
```

`make k8s-status` shows the pods, `make k8s-stop` stops the cluster (data stays),
`make k8s-delete` removes it.

## What is where

| File | Content |
|---|---|
| `config.yaml`, `secret.yaml` | settings and passwords (same values as `.env.example`) |
| `data.yaml` | PostgreSQL and RabbitMQ (StatefulSet, volume), Redis, MinIO and the job that creates the photo bucket, Mailpit |
| `account.yaml` … `payment.yaml` | Service + Deployment of each Go service |
| `gateway.yaml` | nginx (image from `infrastructure/nginx/Dockerfile`), NodePort 30080 |
| `observability.yaml`, `prometheus.yml` | Prometheus (finds pods by annotations) and Grafana with the same dashboard |
| `kustomization.yaml` | puts it together; ConfigMaps for init script, nginx plugins and dashboards are generated from the files that compose uses too |

## Decisions

- **Probes.** `/health` (alive) is liveness and startup; `/ready` (database answers)
  is readiness. RabbitMQ is not in readiness on purpose: orders are accepted and
  go through the outbox while the broker is down. A startup probe gives a service
  3 minutes to wait for its database and for Account (JWKS).
- **Replicas.** Catalog and Order run two copies (every copy keeps its own SSE
  clients and its own events queue). Account runs one but can be scaled: all
  copies sign with the key from the Secret `bloomy-jwt`, which `deploy.sh` makes
  once. PostgreSQL allows 600 connections, enough for 30 copies of each
  service (tested: about 200 in use under load). Payment runs one: its
  settler is a single worker; two would be safe (rows are claimed with leases) but
  there is nothing to gain in dev.
- **Images.** `bloomy-<service>:dev` are built inside the Minikube Docker, no
  registry. Third-party images are pinned to a version, as in compose.
- **Gateway.** The same `nginx.conf` and `locations/` as in compose. Nginx does
  not use the pod's search domains, so the image entrypoint
  (`nginx/k8s-entrypoint.sh`) puts the cluster DNS in `resolver` and the full
  service names in the upstreams. Outside Kubernetes it does nothing.
- **Secrets.** `secret.yaml` holds dev values and is committed. For a real
  cluster create `bloomy-secrets` by hand and do not apply that file.
- **Data.** PostgreSQL, RabbitMQ and MinIO have volumes (survive `minikube stop`).
  The databases and users are made by `postgres/init-db.sh` on the first start
  of an empty volume, as in compose.
- **Old volumes.** Volumes live as long as the cluster. If the database schema or
  the MinIO image changes under an existing cluster (a migration was edited, an
  image was swapped), the services can fail to start on the old data. In dev
  start clean: `make k8s-delete`, then `make k8s-start` and `make k8s-deploy`.
