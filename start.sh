#!/usr/bin/env bash
# Starts testgem on this machine.
#
#   ./start.sh            start the app (builds it first when the code changed)
#   ./start.sh --rebuild  build again, then start
#   ./start.sh dev        development mode: live reload of the screens
#   ./start.sh stop       stop the PostgreSQL container
#
# The database is the SQLite file data/testgem.db, with no other program.
# With TESTGEM_DATABASE_URL=postgres://... the app uses PostgreSQL; the
# address of the local one (Docker, port 5433) starts its container.
#
# The script never needs root. It stops with a clear message when a tool is missing.

set -euo pipefail

# Work from the folder of this script, from any current folder.
cd "$(dirname "${BASH_SOURCE[0]}")"
ROOT="$(pwd)"

# The data folder holds the encryption key and the uploaded files. A fixed
# path makes sure that each start finds the same key.
export TESTGEM_DATA_DIR="${TESTGEM_DATA_DIR:-$ROOT/data}"
ADDR="${TESTGEM_ADDR:-127.0.0.1:8787}"
PORT="${ADDR##*:}"

say()  { printf '\033[1m==>\033[0m %s\n' "$*"; }
fail() { printf '\033[31mStopped:\033[0m %s\n' "$*" >&2; exit 1; }

need() {
  command -v "$1" >/dev/null 2>&1 || fail "\"$1\" is not installed. $2"
}

port_in_use() {
  # "localhost" covers programs that listen on IPv4 or on IPv6.
  (exec 3<>"/dev/tcp/localhost/$1") 2>/dev/null || (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null
}

# True when the app uses the local PostgreSQL of compose.yaml.
uses_local_postgres() {
  [[ "${TESTGEM_DATABASE_URL:-}" == postgres*://*@127.0.0.1:5433/* || "${TESTGEM_DATABASE_URL:-}" == postgres*://*@localhost:5433/* ]]
}

start_db() {
  if [[ "${TESTGEM_DATABASE_URL:-}" != postgres* ]]; then
    say "Database: SQLite file ${TESTGEM_DATABASE_URL:-$TESTGEM_DATA_DIR/testgem.db}"
    # Before 2026-12-03 an empty TESTGEM_DATABASE_URL meant the PostgreSQL in
    # Docker. When its data is still here and there is no SQLite file yet,
    # start it, so that testgem can see the old install and stop with a
    # message in place of making a new, empty one.
    if [[ -z "${TESTGEM_DATABASE_URL:-}" && ! -e "$TESTGEM_DATA_DIR/testgem.db" ]] \
      && command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1 \
      && [[ -n "$(docker volume ls -q --filter label=com.docker.compose.volume=testgem-db 2>/dev/null)" ]]; then
      say "Found the PostgreSQL data of an older testgem. Starting it, so that testgem can check it."
      if docker compose up -d --wait >/dev/null 2>&1; then
        ./scripts/pg-sort-rules.sh || fail "The indexes of the old PostgreSQL did not rebuild. See the message above."
      else
        say "The old PostgreSQL did not start. testgem cannot check it."
      fi
    fi
    return
  fi
  if ! uses_local_postgres; then
    say "Database: PostgreSQL at the address in TESTGEM_DATABASE_URL"
    return
  fi
  need docker "Install Docker, then run this script again."
  docker info >/dev/null 2>&1 || fail "Docker does not answer. Start Docker, then run this script again."
  say "Starting the database (PostgreSQL in Docker, port 5433)"
  docker compose up -d --wait >/dev/null 2>&1 || fail "The database did not start. Run \"docker compose up\" in $ROOT to see why."
  # The image changed on 2026-12-03, and the old data sorts text in another
  # order. The script rebuilds the indexes one time.
  ./scripts/pg-sort-rules.sh || fail "The indexes of the database did not rebuild. See the message above."
  # The tests use a second database. Make it when it is not there.
  if ! docker compose exec -T db psql -U testgem -tc "select 1 from pg_database where datname = 'testgem_test'" | grep -q 1; then
    docker compose exec -T db psql -U testgem -qc "create database testgem_test" >/dev/null
  fi
}

# True when the program is missing or older than the code.
needs_build() {
  [[ ! -x bin/testgem ]] && return 0
  [[ -n "$(find cmd internal go.mod go.sum web/src web/index.html web/package.json web/embed.go \
            -newer bin/testgem -type f -print -quit 2>/dev/null)" ]]
}

build() {
  need go "Install Go 1.25 or newer."
  need pnpm "Install pnpm (https://pnpm.io)."
  say "Building the screens"
  # Show the build output only when the build fails.
  local out
  out="$(cd web && pnpm install --frozen-lockfile --silent 2>&1 && pnpm build 2>&1)" || { printf '%s\n' "$out" >&2; fail "The screens did not build."; }
  say "Building the server"
  go build -o bin/testgem ./cmd/testgem
}

case "${1:-}" in
  stop)
    need docker "Nothing to stop."
    say "Stopping the PostgreSQL container (the data stays)"
    docker compose stop >/dev/null
    exit 0
    ;;

  dev)
    need go "Install Go 1.25 or newer."
    need pnpm "Install pnpm (https://pnpm.io)."
    start_db
    port_in_use "$PORT" && fail "Port $PORT is in use. Another testgem runs already, or set TESTGEM_ADDR to another port."
    # The screens use 5173, or the next free port after it.
    WEB_PORT=5173
    while port_in_use "$WEB_PORT"; do
      WEB_PORT=$((WEB_PORT + 1))
      (( WEB_PORT < 5193 )) || fail "Ports 5173 to 5192 are all in use. Stop one of the programs that use them."
    done
    (( WEB_PORT == 5173 )) || say "Port 5173 is in use. The screens use port $WEB_PORT."
    [[ -d web/node_modules ]] || (cd web && pnpm install --frozen-lockfile --silent)
    # Stop both programs when this script ends, also on Ctrl+C. The programs
    # in the background do not get Ctrl+C from the terminal, so the script
    # stops them itself.
    stop_all() {
      trap - INT TERM EXIT
      kill 0 2>/dev/null
    }
    trap stop_all INT TERM EXIT
    say "Starting the server (the first start compiles it, this takes some seconds)"
    TESTGEM_DEV=1 TESTGEM_PUBLIC_URL="http://localhost:$WEB_PORT" go run ./cmd/testgem &
    server=$!
    # The screens need the server. Wait until it answers.
    until port_in_use "$PORT"; do
      kill -0 "$server" 2>/dev/null || fail "The server did not start. See the message above."
      sleep 0.3
    done
    say "Starting the screens. Open http://localhost:$WEB_PORT  (Ctrl+C stops both)"
    # --strictPort: stop with an error when the port was taken in the meantime.
    # Without it the screens move to a port that the server does not know.
    (cd web && pnpm dev --port "$WEB_PORT" --strictPort) &
    wait
    ;;

  ""|--rebuild)
    start_db
    if [[ "${1:-}" == "--rebuild" ]] || needs_build; then
      build
    fi
    port_in_use "$PORT" && fail "Port $PORT is in use. Another testgem runs already, or set TESTGEM_ADDR to another port."
    export TESTGEM_PUBLIC_URL="${TESTGEM_PUBLIC_URL:-http://localhost:$PORT}"
    say "testgem runs at $TESTGEM_PUBLIC_URL  (Ctrl+C stops it)"
    say "Data folder: $TESTGEM_DATA_DIR"
    exec ./bin/testgem
    ;;

  *)
    sed -n '2,9p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
    exit 1
    ;;
esac
