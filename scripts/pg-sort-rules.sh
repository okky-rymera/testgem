#!/usr/bin/env bash
# Rebuilds the indexes of the local PostgreSQL in Docker (compose.yaml) one
# time after the change of its image.
#
# Before 2026-12-03 the image was postgres:17-alpine. Now it is
# pgvector/pgvector:pg17, on the same data. Alpine (musl) sorts text by its
# bytes, and Debian (glibc) sorts it as a person reads it ("a" before "B").
# So each text index that the old image made is in the wrong order: a lookup
# can miss a row that is there, and a unique index can let a copy in.
# PostgreSQL gives no warning, because musl has no version for its sort rules.
#
# A database that the old image made has no stored version of its sort
# rules, while the new image has one. For each such database, this script
# rebuilds the indexes, then stores the version, so the next start skips it.
# PostgreSQL refuses "alter database … refresh collation version" from no
# version, so the script writes the version into pg_database itself.
#
# start.sh and "make db" run this script after the container starts.

set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

psql() { docker compose exec -T db psql -U testgem -v ON_ERROR_STOP=1 -qtA "$@"; }

dbs="$(psql -d postgres -c "
  select datname from pg_database
  where datallowconn and datlocprovider = 'c'
    and datcollversion is null and pg_database_collation_actual_version(oid) is not null")"

for d in $dbs; do
  echo "Rebuilding the indexes of the database \"$d\": the PostgreSQL image sorts text in another order now."
  if ! psql -d "$d" -c "reindex database \"$d\""; then
    echo "Stopped: the indexes of the database \"$d\" did not rebuild." >&2
    echo "While the index was in the wrong order, a copy of a unique value could get in. Remove the copy that the message above names, then run $0 again." >&2
    exit 1
  fi
  psql -d postgres -c "update pg_database set datcollversion = pg_database_collation_actual_version(oid) where datname = '$d'"
done
