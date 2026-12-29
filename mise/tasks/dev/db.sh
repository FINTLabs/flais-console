#!/usr/bin/env sh
#MISE description="Start PostgreSQL, migrate and run the HTTP server"
set -eu

. ./mise/lib/database.sh

start
connect
migrate up
export DATABASE_URL="$local_url"
exec go run ./cmd/flais-console
