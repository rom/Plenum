#!/bin/sh
# Join a running presentation as an anonymous participant and answer the
# current multiple choice / quiz question with the first option.
# Usage: ./join-and-vote.sh 123456 [http://localhost:8080]
set -eu
CODE=${1:?join code}
BASE=${2:-http://localhost:8080}
JOIN=$(curl -fsS -H 'Content-Type: application/json' -d "{\"code\":\"$CODE\"}" "$BASE/api/v1/join")
TOKEN=$(printf '%s' "$JOIN" | python3 -c 'import sys,json;print(json.load(sys.stdin)["token"])')
STATE=$(curl -fsS -H "X-Participant: $TOKEN" "$BASE/api/v1/live/$CODE/state")
# Build a valid answer for whatever type the current slide is.
BODY=$(printf '%s' "$STATE" | python3 -c '
import sys, json
s = json.load(sys.stdin).get("slide") or {}
t, o = s.get("type"), [x["id"] for x in s.get("options") or []]
a = {"multiple_choice": {"choices": o[:1]}, "quiz": {"choices": o[:1]},
     "ranking": {"order": o}, "scale": {"scores": {i: s.get("scale_max", 5) for i in o}},
     "word_cloud": {"words": ["curious"]}, "open_text": {"text": "Hello from the API"}}.get(t)
print(json.dumps({"slide_id": s["id"], "answer": a}) if a else "")
')
[ -n "$BODY" ] || { echo "no interactive question is active"; exit 1; }
curl -fsS -H "X-Participant: $TOKEN" -H 'Content-Type: application/json' -d "$BODY" "$BASE/api/v1/live/$CODE/respond"
echo
echo "Watching live updates (Ctrl-C to stop):"
curl -sN "$BASE/api/v1/live/$CODE/stream?t=$TOKEN"
