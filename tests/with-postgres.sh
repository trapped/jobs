#!/usr/bin/env bash
# pg_virtualenv creates the private test cluster and owns cleanup. The temporary
# login is inherited through libpq variables so it needn't be put in a URL.
set -euo pipefail
: "${PGPORT:?Run under pg_virtualenv}" "${PGUSER:?Run under pg_virtualenv}"
# The runner can inherit the C locale and create an SQL_ASCII cluster.
# DBOS uses pgx simple protocol for maintenance locks, which requires UTF8.
createdb --template=template0 --encoding=UTF8 --locale=C.UTF-8 jobs_test
export JOBS_TEST_DATABASE_URL="postgres://localhost:$PGPORT/jobs_test?sslmode=disable"
exec "$@"
