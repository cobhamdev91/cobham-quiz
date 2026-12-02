.PHONY: up-lan up-public down dev-deps migrate-up seed bootstrap-admin sqlc fmt-check lint-backend lint-frontend test-backend test-backend-race test-frontend test-all

ENV_LAN ?= deploy/env/.env.lan.example
ENV_PUBLIC ?= deploy/env/.env.public
SQLC_VERSION ?= v1.28.0

up-lan:
	./scripts/start-lan.sh --detached

up-public:
	@if [ "$(ENV_PUBLIC)" = "deploy/env/.env.public.example" ] && [ "$(ALLOW_EXAMPLE_ENV)" != "1" ]; then \
		echo "ERROR: Refusing to start public profile with .env.public.example (set ALLOW_EXAMPLE_ENV=1 for local dev)"; \
		exit 1; \
	fi
	docker compose --env-file $(ENV_PUBLIC) --profile public up -d --build

down:
	docker compose --profile lan --profile public down

dev-deps:
	docker compose -f docker-compose.yml -f docker-compose.dev.yml --env-file $(ENV_LAN) up -d postgres redis minio

migrate-up:
	docker compose exec backend /app/server migrate up

seed:
	docker compose exec backend /app/server seed

bootstrap-admin:
	docker compose exec backend /app/server bootstrap-admin

sqlc:
	cd backend && go run github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION) generate

fmt-check:
	cd backend && test -z "$$(gofmt -l .)"

lint-backend: fmt-check
	cd backend && go vet ./...
	cd backend && go mod tidy -diff

lint-frontend:
	cd frontend && bun run lint && bun run typecheck

test-backend:
	cd backend && go test -count=1 ./...

test-backend-race:
	cd backend && go test -race -count=1 ./...

test-frontend:
	cd frontend && bun run lint && bun run typecheck && NO_COLOR=1 CI=true bun run test && bun run build

test-all: lint-backend test-backend-race test-frontend
