.PHONY: db dev-api dev-web types web build test lint e2e e2e-postgres

# testgem runs on SQLite (the default: data/testgem.db) or on PostgreSQL
# (TESTGEM_DATABASE_URL=postgres://...). The tests check both.

# Start the local PostgreSQL with pgvector (Docker, port 5433). Only the
# tests on PostgreSQL and an app with a postgres:// address need it.
db:
	docker compose up -d --wait
	./scripts/pg-sort-rules.sh
	@docker compose exec -T db psql -U testgem -tc "select 1 from pg_database where datname = 'testgem_test'" | grep -q 1 \
		|| docker compose exec -T db psql -U testgem -c "create database testgem_test"

# Run the Go server for development. The screens come from `make dev-web`.
dev-api:
	TESTGEM_DEV=1 TESTGEM_PUBLIC_URL=http://localhost:5173 go run ./cmd/testgem

# Run the screens with live reload on http://localhost:5173.
dev-web:
	cd web && pnpm dev

# Make the TypeScript types from internal/api/types.go.
types:
	go tool tygo generate

web:
	cd web && pnpm install --frozen-lockfile && pnpm build

# Build one program file with the screens inside: bin/testgem.
build: web
	go build -o bin/testgem ./cmd/testgem

# The Go tests run on SQLite, then the database tests again on the
# PostgreSQL of `make db`.
test: db
	go test ./... -count=1
	TESTGEM_TEST_DB=postgres go test ./internal/server ./internal/db -count=1
	cd web && pnpm exec tsc -b
	cd reporter && node --test

lint:
	go vet ./...
	cd web && pnpm lint

# Browser tests of the whole app (Playwright, in e2e/). They build the app,
# then start it on port 8788 with its own empty SQLite database
# (e2e/.data/testgem.db) and with local stand-ins for the Claude API, the
# embedding APIs and the GitHub API. e2e-postgres runs them on PostgreSQL
# (the database testgem_e2e of `make db`).
# One file: make e2e ARGS=03-cases    With the browser on screen: make e2e ARGS=--headed
e2e: build
	cd e2e && pnpm install --frozen-lockfile && pnpm exec playwright install chromium && pnpm exec playwright test $(ARGS)

e2e-postgres: db build
	cd e2e && pnpm install --frozen-lockfile && pnpm exec playwright install chromium && E2E_DB=postgres pnpm exec playwright test $(ARGS)
