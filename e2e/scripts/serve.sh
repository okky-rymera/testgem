#!/usr/bin/env bash
# Starts the testgem program for the e2e tests, on an empty database.
# Playwright runs this script (see playwright.config.ts). It never needs root.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."

[[ -x bin/testgem ]] || { echo "bin/testgem is missing. Run \"make build\" first." >&2; exit 1; }

# Each test session starts with an empty database and an empty data folder.
# This is a separate database: the data of the normal app stays untouched.
psql() { docker compose exec -T db psql -U testgem -d postgres -q "$@"; }
psql -c "drop database if exists testgem_e2e with (force)" -c "create database testgem_e2e"
rm -rf e2e/.data && mkdir -p e2e/.data

export TESTGEM_ADDR="127.0.0.1:${E2E_PORT:-8788}"
export TESTGEM_PUBLIC_URL="http://127.0.0.1:${E2E_PORT:-8788}"
export TESTGEM_DATABASE_URL="postgres://testgem:testgem@127.0.0.1:5433/testgem_e2e?sslmode=disable"
export TESTGEM_DATA_DIR="$PWD/e2e/.data"
export TESTGEM_SECRET_KEY="e2e test passphrase"
export TESTGEM_ANTHROPIC_BASE_URL="http://127.0.0.1:${E2E_AI_PORT:-8790}"
export TESTGEM_GITHUB_API="http://127.0.0.1:${E2E_GITHUB_PORT:-8791}"
unset TESTGEM_DEV TESTGEM_GITHUB_CLIENT_ID TESTGEM_GITHUB_CLIENT_SECRET
exec ./bin/testgem
