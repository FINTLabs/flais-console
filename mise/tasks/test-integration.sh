#!/usr/bin/env sh
#MISE description="Run integration tests against disposable PostgreSQL"
set -eu

. ./mise/lib/database.sh

docker info >/dev/null || { echo "Integration tests require a running Docker daemon." >&2; exit 1; }
docker compose version >/dev/null
suffix=$(uuidgen)
project="flais-console-test-$(echo "$suffix" | tr '[:upper:]' '[:lower:]')"
export CONSOLE_PORT=0
trap 'compose down -v --timeout 5' EXIT
trap 'exit 1' HUP INT TERM
start
connect
export CONSOLE_TEST_URL="$local_url"
go test -tags=integration -count=1 ./internal/database -run '^TestUnmigrated$'
migrate up
migrate up
go test -tags=integration -count=1 ./internal/database -run '^TestUsers$'
go test -tags=integration -count=1 ./internal/usersync/usersyncer
go test -tags=integration -count=1 ./internal/auth/authn ./internal/auth/middleware -run '^(TestCallback|TestOauth2Authentication)$'
migrate down
go test -tags=integration -count=1 ./internal/auth/middleware -run '^TestSessionRollback$'
migrate down
go test -tags=integration -count=1 ./internal/database -run '^TestRollbackDeletion$'
migrate up
go test -tags=integration -count=1 ./internal/database -run '^TestMigrateDeletion$'
migrate down
migrate down
migrate down
go test -tags=integration -count=1 ./internal/database -run '^TestBeforeSync$'
migrate down
go test -tags=integration -count=1 ./internal/database -run '^TestUnmigrated$'
migrate up
go test -tags=integration -count=1 ./internal/database -run '^TestUsers$'
go test -tags=integration -count=1 ./internal/usersync/usersyncer
go test -tags=integration -count=1 ./internal/auth/authn ./internal/auth/middleware -run '^(TestCallback|TestOauth2Authentication)$'
