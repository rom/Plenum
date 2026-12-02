# Generators: slides → questions, conversation → slides

Plenum generates interactive decks with deterministic, offline heuristics (no
data leaves your server). Try them from the dashboard or the API:

```bash
# Outline / Markdown → mixed deck (polls, rankings, confidence scales, Q&A)
curl -b cookies.txt -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d "$(jq -Rs '{title:"Strategy 2027", mode:"mixed", text:.}' strategy-outline.md)" \
  http://localhost:8080/api/v1/generate/outline

# "Term: definition" lines → quiz with distractors and a leaderboard
curl ... -d "$(jq -Rs '{mode:"quiz", text:.}' strategy-outline.md)" .../api/v1/generate/outline

# PowerPoint → questions (titles, bullets and speaker notes are extracted)
curl -b cookies.txt -H "X-CSRF-Token: $CSRF" -F file=@deck.pptx -F mode=poll \
  http://localhost:8080/api/v1/generate/pptx

# Meeting transcript → summary deck (themes, decisions, action items, open questions)
curl ... -d "$(jq -Rs '{title:"Steering group", text:.}' meeting-transcript.txt)" \
  http://localhost:8080/api/v1/generate/conversation
```

Add `?preview=1` to any generator to get the deck JSON without saving it.
