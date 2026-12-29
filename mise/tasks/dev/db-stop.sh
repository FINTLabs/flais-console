#!/usr/bin/env sh
#MISE description="Stop local PostgreSQL and retain its volume"
set -eu

. ./mise/lib/database.sh

compose stop postgres
