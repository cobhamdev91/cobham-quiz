.PHONY: up-lan up-public down dev-deps migrate-up seed bootstrap-admin test-backend test-frontend sqlc

ENV_LAN ?= deploy/env/.env.lan.example
ENV_PUBLIC ?= deploy/env/.env.public.example

up-lan:
	./scripts/start-lan.sh --detached

up-public:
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
	cd backend && go run github.com/sqlc-dev/sqlc/cmd/sqlc@latest generate

test-backend:
	cd backend && go test ./... -v

test-frontend:
	cd frontend && bun run test && bun run build
