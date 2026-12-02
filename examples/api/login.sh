#!/bin/sh
# Source this: logs in and exports COOKIES and CSRF for the other scripts.
# Usage: . ./login.sh admin@example.org [http://localhost:8080]   (password from $PLENUM_PASSWORD or prompt)
BASE=${2:-${BASE:-http://localhost:8080}}
EMAIL=${1:?e-mail}
if [ -z "${PLENUM_PASSWORD:-}" ]; then printf 'Password: '; stty -echo; read -r PLENUM_PASSWORD; stty echo; echo; fi
COOKIES=$(mktemp)
curl -fsS -c "$COOKIES" -H 'Content-Type: application/json' \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PLENUM_PASSWORD\"}" "$BASE/api/v1/auth/login" >/dev/null
CSRF=$(curl -fsS -b "$COOKIES" "$BASE/api/v1/auth/me" | python3 -c 'import sys,json;print(json.load(sys.stdin)["csrf"])')
export BASE COOKIES CSRF
echo "logged in as $EMAIL (cookies in $COOKIES)"
