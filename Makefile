.DEFAULT_GOAL := help

.PHONY: help dev api web test test-api test-web lint lint-api lint-web build db-up migrate sqlc

help: ## Show this list of targets
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z0-9_-]+:.*## / {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

dev: ## Run the API (:8080) and web app (:5173) together
	@$(MAKE) -j2 api web

api: ## Run the Go API
	cd api && go run ./cmd/server

web: ## Run the Vite dev server on :5173
	cd web && npm run dev

test: test-api test-web ## Run all tests

test-api: ## Run Go tests
	cd api && go test ./...

test-web: ## Run web tests
	@echo "web tests added in ticket 004"

lint: lint-api lint-web ## Run all linters

lint-api: ## Run go vet and golangci-lint
	cd api && go vet ./... && go tool golangci-lint run ./...

lint-web: ## Run the web linter
	cd web && npm run lint

build: ## Build the API binary (api/bin/server) and the web app (web/dist)
	cd api && go build -o bin/server ./cmd/server
	cd web && npm run build

db-up: ## Start local Postgres
	@echo "added in ticket 002"

migrate: ## Apply migrations to the local database
	@echo "added in ticket 002"

sqlc: ## Regenerate api/internal/store from SQL
	@echo "added in ticket 002"
