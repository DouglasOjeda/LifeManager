.DEFAULT_GOAL := help

# Load local config from .env when it exists (cp .env.example .env).
-include .env
export

.PHONY: help dev api web test test-api test-web lint lint-api lint-web build \
	db-up db-down db-reset db-shell migrate migration sqlc lmctl docker-build

help: ## Show this list of targets
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z0-9_-]+:.*## / {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

dev: ## Run the API (:8080) and web app (:5173) together
	@$(MAKE) -j2 api web

api: ## Run the Go API on :8080 with hot reload (air)
	cd api && go tool air

web: ## Run the Vite dev server on :5173
	cd web && npm run dev

test: test-api test-web ## Run all tests

test-api: ## Run Go tests
	cd api && go test ./...

test-web: ## Run web tests (Vitest, once)
	cd web && npm test -- --run

lint: lint-api lint-web ## Run all linters

lint-api: ## Run go vet and golangci-lint
	cd api && go vet ./... && go tool golangci-lint run ./...

lint-web: ## Run oxlint, the TypeScript check and Prettier on the web app
	cd web && npm run lint && npx tsc -b && npx prettier --check .

build: ## Build the API binary (api/bin/server) and the web app (web/dist)
	cd api && go build -o bin/server ./cmd/server
	cd web && npm run build

docker-build: ## Build the API image for linux/arm64 (the prod server) as lifemanager-api:local
	docker buildx build --platform linux/arm64 -t lifemanager-api:local --load api

db-up: ## Start local Postgres and test Postgres, wait until healthy
	docker compose up -d --wait db db_test

db-down: ## Stop local Postgres (keeps data)
	docker compose down

db-reset: ## Wipe local Postgres data, start it again and migrate
	docker compose down -v
	$(MAKE) db-up
	$(MAKE) migrate

db-shell: ## Open psql on the local database
	docker compose exec db psql -U lifemanager

migrate: ## Apply migrations to the local database
	cd api && go run ./cmd/server migrate

migration: ## Create a new migration: make migration name=add_things
	@test -n "$(name)" || (echo "usage: make migration name=add_things" && exit 1)
	cd api && go tool goose -s -dir db/migrations create $(name) sql

sqlc: ## Regenerate api/internal/store from SQL
	cd api && go tool sqlc generate

lmctl: ## Run the admin CLI: make lmctl args="list-users"
	cd api && go run ./cmd/lmctl $(args)
