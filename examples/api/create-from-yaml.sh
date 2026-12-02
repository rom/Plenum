#!/bin/sh
# Create a presentation from a YAML file (e.g. ../presentations/workshop-retro.yaml)
# and start it. Requires: . ./login.sh first.
# Usage: ./create-from-yaml.sh ../presentations/all-hands-pulse.yaml
set -eu
FILE=${1:?yaml file}
: "${BASE:?run . ./login.sh first}"
P=$(curl -fsS -b "$COOKIES" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/yaml' \
  --data-binary "@$FILE" "$BASE/api/v1/presentations/import")
ID=$(printf '%s' "$P" | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
CODE=$(printf '%s' "$P" | python3 -c 'import sys,json;print(json.load(sys.stdin)["code"])')
curl -fsS -b "$COOKIES" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"action":"start"}' "$BASE/api/v1/presentations/$ID/live" >/dev/null
echo "id:      $ID"
echo "join:    $BASE/j/$CODE   (code $CODE)"
echo "present: $BASE/present/$ID"
