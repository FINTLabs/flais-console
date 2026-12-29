#!/usr/bin/env sh
#MISE description="Apply pending migrations to local PostgreSQL"
set -eu

. ./mise/lib/database.sh

connect
migrate up
