#!/usr/bin/env sh
#MISE description="Check generated Go files without modifying the working tree"
set -eu

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp sqlc.yaml "$tmp/"
for dir in internal/database/migrations internal/*/queries; do
    mkdir -p "$tmp/$dir"
    cp -R "$dir/." "$tmp/$dir/"
done
(cd "$tmp" && sqlc generate)
for queries in internal/*/queries; do
    feature=${queries%/queries}
    out="$feature/${feature##*/}sql"
    diff -ru "$tmp/$out" "$out"
done
