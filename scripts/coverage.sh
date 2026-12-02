#!/bin/sh
# Run all Go tests with coverage across internal packages and fail when the
# total is below the floor (default 90%).
#   COVER_FLOOR=92 scripts/coverage.sh
set -eu
cd "$(dirname "$0")/.."
FLOOR=${COVER_FLOOR:-90}
OUT=${COVER_OUT:-coverage.out}
go test -covermode=atomic -coverpkg=./internal/...,./examples/... -coverprofile="$OUT" ./... "$@"
TOTAL=$(go tool cover -func="$OUT" | awk '/^total:/ {sub("%","",$3); print $3}')
go tool cover -html="$OUT" -o coverage.html 2>/dev/null || true
echo "total coverage: ${TOTAL}% (floor ${FLOOR}%)"
if awk -v t="$TOTAL" -v f="$FLOOR" 'BEGIN { exit !(t+0 < f+0) }'; then
	echo "FAIL: coverage ${TOTAL}% is below the ${FLOOR}% floor" >&2
	exit 1
fi
