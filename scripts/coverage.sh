#!/usr/bin/env bash
# Runs all Go tests with coverage and fails if the total is below the floor.
# Usage: scripts/coverage.sh [floor-percent]
set -euo pipefail
FLOOR="${1:-90}"
cd "$(dirname "$0")/.."
LOG="$(mktemp)"
trap 'rm -f "$LOG"' EXIT
if ! go test -count=1 -covermode=atomic -coverprofile=coverage.out ./... >"$LOG" 2>&1; then
  cat "$LOG"
  exit 1
fi
grep -E '^(ok|FAIL|---)' "$LOG" || true
TOTAL=$(go tool cover -func=coverage.out | awk '/^total:/ {sub(/%/,"",$3); print $3}')
go tool cover -html=coverage.out -o coverage.html
echo "Total statement coverage: ${TOTAL}% (floor ${FLOOR}%) - HTML report: coverage.html"
awk -v t="$TOTAL" -v f="$FLOOR" 'BEGIN { exit (t+0 >= f+0) ? 0 : 1 }' || { echo "FAIL: coverage below floor"; exit 1; }
