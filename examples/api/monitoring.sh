#!/usr/bin/env bash
# Health, readiness, Prometheus metrics and the overview API.
BASE="${BASE:-http://localhost:8080}"
curl -s "$BASE/healthz"; echo
curl -s "$BASE/readyz"; echo
curl -s -H "Authorization: Bearer $PLENUM_MONITORING_TOKEN" "$BASE/metrics" | grep -E '^plenum_(votes|joins|live)'
curl -s -H "Authorization: Bearer $PLENUM_MONITORING_TOKEN" "$BASE/api/v1/admin/overview" | jq '{uptime_sec, database, live: {rooms: (.live.rooms|length), streams: .live.streams}, hardening}'
