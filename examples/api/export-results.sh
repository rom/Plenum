#!/bin/sh
# Download results as Excel and CSV. Requires: . ./login.sh first.
# Usage: ./export-results.sh <presentation-id>
set -eu
ID=${1:?presentation id}
: "${BASE:?run . ./login.sh first}"
for f in xlsx csv; do
  curl -fsS -b "$COOKIES" -OJ "$BASE/api/v1/presentations/$ID/results/export/$f"
done
ls -l ./*-results-*
