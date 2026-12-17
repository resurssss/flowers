.PHONY: help env up down reset logs ps fmt vet test test-integration tidy docs k8s-start k8s-deploy k8s-status k8s-url k8s-stop k8s-delete

SERVICES := account catalog order payment
# Every workspace module separately: in a Go workspace ./services/... does not
# match packages of several modules at once.
MODULES := ./pkg/... $(foreach s,$(SERVICES),./services/$(s)/...)

help: ## list commands
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  make %-18s %s\n", $$1, $$2}'

env: ## create .env from .env.example; generate the JWT signing key if it is empty
	@test -f .env || (cp .env.example .env && echo ".env created")
	@# one key for good: with an empty key Account makes a new one at every start and
	@# everybody is logged out (the other services learn a new key at most every 5 min)
	@if grep -q '^JWT_PRIVATE_KEY=$$' .env; then \
		K=$$(openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 2>/dev/null | awk 'NF {printf "%s\\n", $$0}'); \
		[ -n "$$K" ] || { echo "openssl failed: JWT_PRIVATE_KEY left empty"; exit 1; }; \
		K="$$K" awk '/^JWT_PRIVATE_KEY=$$/ {print "JWT_PRIVATE_KEY=" ENVIRON["K"]; next} {print}' .env > .env.tmp && \
		mv .env.tmp .env && echo "JWT_PRIVATE_KEY generated in .env"; \
	fi

up: env ## start everything
	docker compose up -d --build

down: ## stop everything, keep data
	docker compose down

reset: ## stop everything and DELETE all data (databases, queues, photos)
	docker compose down -v

logs: ## follow logs of all containers
	docker compose logs -f --tail=100

ps: ## container status
	docker compose ps

fmt: ## format Go code
	gofmt -l -w pkg services

vet: ## static checks of pkg and all services
	go vet $(MODULES)

test: ## unit tests of pkg and all services (no Docker needed)
	go test -race $(MODULES)

test-integration: env ## tests against real PostgreSQL and RabbitMQ (docker compose up -d postgres rabbitmq first)
	@# own databases and RabbitMQ vhost: the running stand is not touched (INC-005)
	@for u in account catalog order payment; do \
		docker compose exec -T postgres psql -U postgres -tAc "SELECT 1 FROM pg_database WHERE datname = '$${u}_it'" | grep -q 1 || \
		docker compose exec -T postgres psql -U postgres -qc "CREATE DATABASE $${u}_it OWNER \"$$u\""; \
	done
	@docker compose exec -T rabbitmq rabbitmqctl -q add_vhost bloomy_it >/dev/null 2>&1 || true
	@docker compose exec -T rabbitmq rabbitmqctl -q set_permissions -p bloomy_it bloomy '.*' '.*' '.*' >/dev/null
	cd pkg && BLOOMY_TEST_PG='postgres://catalog:catalog@localhost:5433/catalog_it?sslmode=disable' \
		BLOOMY_TEST_AMQP="amqp://bloomy:bloomy@localhost:5672/bloomy_it" BLOOMY_TEST_RABBIT_API="http://bloomy:bloomy@localhost:15672" go test -race -count=1 ./integration
	BLOOMY_TEST_PG='postgres://account:account@localhost:5433/account_it?sslmode=disable' go test -race -count=1 ./services/account/...
	BLOOMY_TEST_PG='postgres://payment:payment@localhost:5433/payment_it?sslmode=disable' go test -race -count=1 ./services/payment/...
	BLOOMY_TEST_PG='postgres://order:order@localhost:5433/order_it?sslmode=disable' go test -race -count=1 ./services/order/...

tidy: ## go mod tidy in every module
	@for d in pkg services/*/; do [ -f $$d/go.mod ] && (cd $$d && go mod tidy); done; true

SWAG := github.com/swaggo/swag/cmd/swag@v1.16.4

docs: ## regenerate services/<name>/docs/swagger.json from the handler comments (swag)
	@for s in $(SERVICES); do \
		echo "swagger: $$s"; \
		go run $(SWAG) init --quiet -g main.go -d services/$$s,pkg -o services/$$s/docs --outputTypes json --parseInternal || exit 1; \
	done

# Kubernetes in Minikube (profile bloomy, see infrastructure/k8s/README.md)
k8s-start: ## start the Minikube cluster
	minikube start -p bloomy --driver=docker --cpus=4 --memory=4096

k8s-deploy: ## build the images into Minikube, deploy, wait, check through the gateway
	infrastructure/k8s/deploy.sh all

k8s-status: ## pods of the bloomy namespace
	kubectl -n bloomy get pods,svc

k8s-url: ## open the gateway on http://localhost:8080 (the site and /api), Ctrl+C to stop
	kubectl -n bloomy port-forward svc/gateway 8080:80

k8s-stop: ## stop the cluster, keep data
	minikube stop -p bloomy

k8s-delete: ## delete the cluster with all its data
	minikube delete -p bloomy
