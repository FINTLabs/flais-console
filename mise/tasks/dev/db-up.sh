#!/usr/bin/env sh
#MISE description="Start local PostgreSQL and wait for health"
set -eu

. ./mise/lib/database.sh

start
