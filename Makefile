# Developer shortcuts. Secrets are read from .env (see .env.example).
COMPOSE := docker compose --env-file .env -f deploy/compose.yaml
# Loads .env into a recipe's shell without echoing it.
LOAD_ENV := set -a; . ./.env; set +a
# Pinned tools; `go run` builds each on first use (sqlc needs a C compiler).
SQLC := go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1
LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0

.PHONY: help up down db migrate scrape catalog analyze api psql logs sqlc test test-db verify web verify-web addon harvest

help: ## Show targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-10s %s\n", $$1, $$2}'

up: ## Start the stack (db + migrations + api)
	$(COMPOSE) up -d --build

down: ## Stop the stack (data is kept in the db-data volume)
	$(COMPOSE) down

db: ## Start only Postgres
	$(COMPOSE) up -d --wait db

migrate: ## Apply migrations and role passwords
	$(COMPOSE) run --rm --build migrate

scrape: ## Get the current hour's listings once (stores nothing new if already done)
	$(COMPOSE) run --rm --build scraper

catalog: ## Sync the item/recipe catalog once and log a summary
	$(COMPOSE) run --rm --build catalog

analyze: ## Analyze new data once and log a summary
	$(COMPOSE) run --rm --build analyzer

api: ## Start the built site and its API at http://localhost:8080
	$(COMPOSE) up -d --build api

psql: ## Open psql as the owner
	$(COMPOSE) exec db psql -U ah_owner -d ah

logs: ## Follow service logs
	$(COMPOSE) logs -f

sqlc: ## Regenerate internal/store/db from internal/store/queries
	$(SQLC) generate

test: ## Unit tests only (database tests skip)
	go test ./...

# Uses the database in TEST_DATABASE_URL if set (CI, cloud sessions), or else
# starts the compose one.
ifdef TEST_DATABASE_URL
test-db: ## All tests, including against Postgres
	go test -race ./...
else
test-db: db
	@$(LOAD_ENV); TEST_DATABASE_URL="postgres://ah_owner:$$POSTGRES_PASSWORD@localhost:5432/postgres?sslmode=disable" go test -race ./...
endif

web: ## Run the site at http://localhost:5173, reloading on every change (needs `make api`)
	cd web && npm install && npm run dev

addon: ## Copy our addon into the game: make addon WOW_DIR=<game folder> (addon/README.md)
	scripts/addon.sh install

harvest: ## Copy what the addon saved into addon/harvest/: make harvest WOW_DIR=<game folder>
	scripts/addon.sh harvest

verify-web: ## Everything CI runs for web/
	cd web && npm ci && npm run typecheck && npm run lint && npm test && npm run build

verify: ## Everything CI runs for Go; run it before every push
	test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)
	go build ./...
	go vet ./...
	$(SQLC) diff
	$(LINT) run ./...
	$(MAKE) test-db
