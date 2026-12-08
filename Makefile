.PHONY: help env up down reset logs ps fmt vet test test-integration tidy

help: ## list commands
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  make %-18s %s\n", $$1, $$2}'

env: ## create .env from .env.example (only if it does not exist)
	@test -f .env || (cp .env.example .env && echo ".env created")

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

vet: ## static checks
	cd pkg && go vet ./...

test: ## unit tests (no Docker needed)
	cd pkg && go test -race ./...

test-integration: env ## tests against real PostgreSQL and RabbitMQ (docker compose up -d postgres rabbitmq first)
	cd pkg && BLOOMY_TEST_PG='postgres://catalog:catalog@localhost:5433/catalog_db?sslmode=disable' \
		BLOOMY_TEST_AMQP="amqp://bloomy:bloomy@localhost:5672/" BLOOMY_TEST_RABBIT_API="http://bloomy:bloomy@localhost:15672" go test -race -count=1 ./integration

tidy: ## go mod tidy in every module
	@for d in pkg services/*/; do [ -f $$d/go.mod ] && (cd $$d && go mod tidy); done; true
