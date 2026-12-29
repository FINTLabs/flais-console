#!/usr/bin/env sh
#MISE description="List unformatted Go files and fail if any are found"
set -eu

files=$(gofmt -l .) || exit 1
if [ -n "$files" ]; then
  printf '%s\n' "$files"
  exit 1
fi
