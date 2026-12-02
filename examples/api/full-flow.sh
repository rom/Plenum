#!/usr/bin/env bash
# End-to-end API walkthrough: log in, create a deck from a template, start a
# session, join as a participant, vote, read results and export Excel.
# Requires: curl, jq. Usage: BASE=http://localhost:8080 EMAIL=admin@example.org PASSWORD=... ./full-flow.sh
set -euo pipefail
BASE="${BASE:-http://localhost:8080}"
JAR="$(mktemp)"; trap 'rm -f "$JAR"' EXIT
J=(-sS --fail-with-body -b "$JAR" -c "$JAR" -H 'Content-Type: application/json')

CSRF=$(curl "${J[@]}" -X POST "$BASE/api/v1/auth/login" -d "$(jq -n --arg e "$EMAIL" --arg p "$PASSWORD" '{email:$e,password:$p}')" | jq -r .csrf)
P=$(curl "${J[@]}" -H "X-CSRF-Token: $CSRF" -X POST "$BASE/api/v1/templates/icebreaker/use" | jq -r .id)
S=$(curl "${J[@]}" -H "X-CSRF-Token: $CSRF" -X POST "$BASE/api/v1/presentations/$P/sessions")
SID=$(jq -r .id <<<"$S"); CODE=$(jq -r .code <<<"$S")
echo "Session $SID — audience joins at $BASE/j/$CODE"

# Move to the word cloud (slide 2)
curl "${J[@]}" -H "X-CSRF-Token: $CSRF" -X POST "$BASE/api/v1/sessions/$SID/control" -d '{"action":"next"}' >/dev/null

# A participant: no login, just a code
TOKEN=$(curl -sS -H 'Content-Type: application/json' -X POST "$BASE/api/v1/join/$CODE" -d '{}' | jq -r .token)
SLIDE=$(curl -sS "$BASE/api/v1/join/$CODE/state" | jq -r .slide.id)
curl -sS -H 'Content-Type: application/json' -H "Authorization: Bearer $TOKEN" \
  -X POST "$BASE/api/v1/join/$CODE/answer" -d "{\"slide_id\":\"$SLIDE\",\"payload\":{\"words\":[\"curious\"]}}" | jq .

sleep 0.5
curl "${J[@]}" "$BASE/api/v1/sessions/$SID/results" | jq '.slides[] | {type: .slide.type, respondents: .results.respondents, words: .results.words}'
curl "${J[@]}" -o "results-$CODE.xlsx" "$BASE/api/v1/sessions/$SID/export?format=xlsx"
echo "Saved results-$CODE.xlsx"
