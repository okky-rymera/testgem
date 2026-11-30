.PHONY: db dev-api dev-web types web build test lint e2e

# Start the local PostgreSQL (Docker, port 5433).
db:
	docker compose up -d --wait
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

# The server tests need the database from `make db`.
test:
	go test ./... -count=1
	cd web && pnpm exec tsc -b
	cd reporter && node --test

lint:
	go vet ./...
	cd web && pnpm lint

# Browser tests of the whole app (Playwright, in e2e/). They build the app,
# then start it on port 8788 with its own empty database (testgem_e2e) and
# with local stand-ins for the Claude API and the GitHub API.
# One file: make e2e ARGS=03-cases    With the browser on screen: make e2e ARGS=--headed
e2e: db build
	cd e2e && pnpm install --frozen-lockfile && pnpm exec playwright install chromium && pnpm exec playwright test $(ARGS)
