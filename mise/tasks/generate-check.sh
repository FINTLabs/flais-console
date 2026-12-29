#!/usr/bin/env sh
#MISE description="Check generated Go files without modifying the working tree"
set -eu

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp sqlc.yaml "$tmp/"
cp -R db "$tmp/"
(cd "$tmp" && sqlc generate)
diff -ru "$tmp/internal/database/dbgen" internal/database/dbgen
