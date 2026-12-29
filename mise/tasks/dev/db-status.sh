#!/usr/bin/env sh
#MISE description="Show local migration status"
set -eu

. ./mise/lib/database.sh

connect
migrate status
