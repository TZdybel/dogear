#!/bin/sh
# coverage.sh <least percent> : runs all tests, tells how much of the program they
# reach, and fails if that is less. The tools for maintainers don't count.
set -eu
file="$(mktemp)"
trap 'rm -f "$file"' EXIT
go test -race -coverprofile="$file" -coverpkg=./cmd/...,./internal/...,./web/... ./...
total="$(go tool cover -func="$file" | awk '/^total:/ { sub("%", "", $3); print $3 }')"
echo "Tests reach $total% of the program."
if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
  echo "Tests reach **$total%** of the program. At least $1% are needed." >> "$GITHUB_STEP_SUMMARY"
fi
awk -v total="$total" -v least="$1" 'BEGIN { exit !(total + 0 >= least + 0) }' || { echo "At least $1% are needed." >&2; exit 1; }
