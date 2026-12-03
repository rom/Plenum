#!/usr/bin/env bash
# Run a cluster load test on one machine: N Plenum nodes in cluster mode
# (PostgreSQL + Redis bus + shared rate limits) on distinct ports, a fresh
# presenter account and presentation, one or more load generator shards,
# /metrics of every node before/after, CPU and RSS of every process, and a
# database check that every accepted answer was stored. See docs/LOADTEST.md.
#
#   PG_DSN=postgres://plenum:plenum@localhost:5432/plenum?sslmode=disable \
#   REDIS_URL=redis://localhost:6379/0 \
#   NODES=3 PARTICIPANTS=2000 TRANSPORT=sse DURATION=120s scripts/loadtest-cluster.sh
#
# Settings (environment):
#   NODES=3             Plenum nodes (1 = a single node, still in cluster mode
#                       unless CLUSTER=0)
#   CLUSTER=1           cluster mode (0: one plain node, needs NODES=1)
#   PARTICIPANTS=1000   participants in total
#   SHARDS=1            generator processes (each runs PARTICIPANTS/SHARDS)
#   TRANSPORT=sse       sse, ws or mixed
#   JOIN_NODE=same      same, next or random (relative to the stream node)
#   VOTE_NODE=random    same, next or random
#   RAMP=30s DURATION=120s ADVANCE=8s VOTE_DELAY=3s
#   BASE_PORT=18080     node i listens on BASE_PORT+i
#   DECK=examples/loadtest/cluster-deck.yaml
#   OUT=loadtest-results/<timestamp>   results directory
#   PG_DSN, REDIS_URL   the database (a scratch schema is created and dropped)
#                       and the Redis used for the bus and the rate limits
#   KEEP=1              keep the temporary directory and the schema
#
# Everything this script starts is stopped on exit (also on Ctrl-C).
set -euo pipefail
cd "$(dirname "$0")/.."

NODES=${NODES:-3}
CLUSTER=${CLUSTER:-1}
PARTICIPANTS=${PARTICIPANTS:-1000}
SHARDS=${SHARDS:-1}
TRANSPORT=${TRANSPORT:-sse}
JOIN_NODE=${JOIN_NODE:-same}
VOTE_NODE=${VOTE_NODE:-random}
RAMP=${RAMP:-30s}
DURATION=${DURATION:-120s}
ADVANCE=${ADVANCE:-8s}
VOTE_DELAY=${VOTE_DELAY:-3s}
BASE_PORT=${BASE_PORT:-18080}
DECK=${DECK:-examples/loadtest/cluster-deck.yaml}
PG_DSN=${PG_DSN:-postgres://plenum:plenum@localhost:5432/plenum?sslmode=disable}
REDIS_URL=${REDIS_URL:-redis://localhost:6379/0}
OUT=${OUT:-loadtest-results/$(date -u +%Y%m%dT%H%M%SZ)-n${NODES}-p${PARTICIPANTS}-${TRANSPORT}}
LABEL=${LABEL:-"$NODES node(s), $PARTICIPANTS participants, $TRANSPORT, join $JOIN_NODE, vote $VOTE_NODE, $SHARDS generator(s), $(nproc) vCPUs co-located"}

if [ "$CLUSTER" = 0 ] && [ "$NODES" != 1 ]; then
	echo "CLUSTER=0 needs NODES=1" >&2
	exit 2
fi
for t in psql curl python3; do
	command -v "$t" >/dev/null || { echo "missing $t" >&2; exit 2; }
done

mkdir -p "$OUT" bin
OUT=$(cd "$OUT" && pwd)
TMP=$(mktemp -d)
SCHEMA="plenum_lt_$$"
PIDS=()
SAMPLER=""

cleanup() {
	set +e
	[ -n "$SAMPLER" ] && kill "$SAMPLER" 2>/dev/null
	for p in "${PIDS[@]}"; do kill -TERM "$p" 2>/dev/null; done
	for p in "${PIDS[@]}"; do
		for _ in $(seq 1 50); do kill -0 "$p" 2>/dev/null || break; sleep 0.2; done
		kill -KILL "$p" 2>/dev/null
	done
	wait 2>/dev/null
	if [ "${KEEP:-0}" = 1 ]; then
		echo "kept $TMP and schema $SCHEMA"
	else
		psql -q "$PG_DSN" -c "DROP SCHEMA IF EXISTS $SCHEMA CASCADE" >/dev/null 2>&1
		rm -rf "$TMP"
	fi
}
trap cleanup EXIT
trap 'exit 130' INT TERM

echo "== build"
CGO_ENABLED=0 go build -o bin/plenum ./cmd/plenum
CGO_ENABLED=0 go build -o bin/plenum-loadtest ./cmd/plenum-loadtest

echo "== database schema $SCHEMA"
psql -q "$PG_DSN" -c "CREATE SCHEMA $SCHEMA" >/dev/null
sep='?'
case "$PG_DSN" in *\?*) sep='&' ;; esac
DSN="${PG_DSN}${sep}search_path=${SCHEMA}"

SECRET=$(head -c 48 /dev/urandom | base64 | tr -d '\n/+=' | head -c 48)
CLUSTER_ENABLED=true
[ "$CLUSTER" = 0 ] && CLUSTER_ENABLED=false
# One file for every node; node id, port and advertise URL come from the
# environment. Rate limits stay on (and shared through Redis) but are
# raised: every simulated participant comes from 127.0.0.1. Real tests come
# from many addresses or set server.trusted_proxies (see docs/LOADTEST.md).
cat >"$TMP/plenum.yaml" <<EOF
server:
  listen: 127.0.0.1:\${PLENUM_PORT}
  public_url: http://127.0.0.1:\${PLENUM_PORT}
  max_streams: 100000
  websocket:
    enabled: true
    max_per_ip: 100000
database:
  driver: postgres
  dsn: "$DSN"
  max_open_conns: 20
  max_idle_conns: 10
auth:
  secret_key: "$SECRET"
cluster:
  enabled: $CLUSTER_ENABLED
  node_id: \${PLENUM_NODE_ID}
  advertise_url: http://127.0.0.1:\${PLENUM_PORT}
  lease_ttl: 15s
  bus:
    kind: redis
    url: "$REDIS_URL"
rate_limit:
  enabled: true
  shared: true
  redis:
    url: "$REDIS_URL"
  join_per_minute_per_ip: 10000000
  api_per_minute_per_ip: 100000000
  respond_per_minute: 600
  code_misses_per_minute_per_ip: 1000
live:
  max_participants: 100000
  max_open_text_per_slide: 200000
logging:
  level: warn
  format: text
metrics:
  enabled: true
hardening:
  data_dir: \${PLENUM_DATA_DIR}
EOF

export PLENUM_PORT=$BASE_PORT PLENUM_NODE_ID=lt-0 PLENUM_DATA_DIR="$TMP/node-0"
mkdir -p "$TMP/node-0"
bin/plenum migrate -config "$TMP/plenum.yaml" >"$OUT/migrate.log" 2>&1
EMAIL=loadtest@example.org
PASSWORD=$(head -c 24 /dev/urandom | base64 | tr -d '\n/+=')
PLENUM_PASSWORD="$PASSWORD" bin/plenum user add -config "$TMP/plenum.yaml" -email "$EMAIL" -role presenter -name "Load test" >/dev/null

echo "== start $NODES node(s)"
URLS=()
for i in $(seq 0 $((NODES - 1))); do
	port=$((BASE_PORT + i))
	mkdir -p "$TMP/node-$i"
	PLENUM_PORT=$port PLENUM_NODE_ID="lt-$i" PLENUM_DATA_DIR="$TMP/node-$i" \
		bin/plenum serve -config "$TMP/plenum.yaml" >"$OUT/node-$i.log" 2>&1 &
	PIDS+=($!)
	URLS+=("http://127.0.0.1:$port")
done
for u in "${URLS[@]}"; do
	for _ in $(seq 1 100); do
		curl -fsS "$u/readyz" >/dev/null 2>&1 && break
		sleep 0.2
	done
	curl -fsS "$u/readyz" >/dev/null || { echo "node $u not ready" >&2; exit 1; }
done
NODE_PIDS=("${PIDS[@]}")
URL_LIST=$(IFS=,; echo "${URLS[*]}")

echo "== presentation"
BASE=${URLS[0]}
COOKIES="$TMP/cookies"
curl -fsS -c "$COOKIES" -H 'Content-Type: application/json' \
	-d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}" "$BASE/api/v1/auth/login" >/dev/null
CSRF=$(curl -fsS -b "$COOKIES" "$BASE/api/v1/auth/me" | python3 -c 'import sys,json;print(json.load(sys.stdin)["csrf"])')
P=$(curl -fsS -b "$COOKIES" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/yaml' \
	--data-binary "@$DECK" "$BASE/api/v1/presentations/import")
PRES=$(printf '%s' "$P" | python3 -c 'import sys,json;print(json.load(sys.stdin)["id"])')
CODE=$(printf '%s' "$P" | python3 -c 'import sys,json;print(json.load(sys.stdin)["code"])')
curl -fsS -b "$COOKIES" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
	-d '{"action":"start"}' "$BASE/api/v1/presentations/$PRES/live" >/dev/null
echo "presentation $PRES code $CODE"

# CPU (utime+stime ticks) and RSS of every node, every 2 s.
sample() {
	local tck
	tck=$(getconf CLK_TCK)
	while :; do
		local now
		now=$(date +%s.%N)
		for i in "${!NODE_PIDS[@]}"; do
			local p=${NODE_PIDS[$i]}
			[ -r "/proc/$p/stat" ] || continue
			local st rss
			st=$(awk '{print $14+$15}' "/proc/$p/stat")
			rss=$(awk '/^VmRSS/ {print $2*1024}' "/proc/$p/status")
			echo "$now node-$i $st $tck $rss"
		done
		# Whole machine: busy jiffies (user, nice, system, irq, softirq).
		echo "$now host $(awk '/^cpu / {print $2+$3+$4+$7+$8}' /proc/stat) $tck 0"
		for p in $(pgrep -f "bin/plenum-loadtest .*-code $CODE" || true); do
			[ -r "/proc/$p/stat" ] || continue
			echo "$now gen-$p $(awk '{print $14+$15}' "/proc/$p/stat") $tck $(awk '/^VmRSS/ {print $2*1024}' "/proc/$p/status")"
		done
		sleep 2
	done
}
sample >"$OUT/proc-samples.txt" 2>/dev/null &
SAMPLER=$!

echo "== load ($PARTICIPANTS participants, $SHARDS generator(s))"
START_AT=$(($(date +%s) + 2))
GEN=()
for s in $(seq 0 $((SHARDS - 1))); do
	PLENUM_PASSWORD="$PASSWORD" bin/plenum-loadtest -urls "$URL_LIST" -code "$CODE" \
		-participants "$PARTICIPANTS" -shard "$s/$SHARDS" -start-at "$START_AT" \
		-transport "$TRANSPORT" -join-node "$JOIN_NODE" -vote-node "$VOTE_NODE" \
		-ramp "$RAMP" -duration "$DURATION" -advance "$ADVANCE" -vote-delay "$VOTE_DELAY" \
		-admin-email "$EMAIL" -presentation "$PRES" -settle 5s -label "$LABEL" \
		-json "$OUT/shard-$s.json" >"$OUT/shard-$s.log" 2>&1 &
	GEN+=($!)
	PIDS+=($!)
done
status=0
for g in "${GEN[@]}"; do wait "$g" || status=$?; done
kill "$SAMPLER" 2>/dev/null || true
SAMPLER=""

echo "== merge"
merge_status=0
bin/plenum-loadtest merge -json "$OUT/summary.json" "$OUT"/shard-*.json | tee "$OUT/summary.txt" || merge_status=$?

echo "== database check"
# Accepted answers per slide and round (from the merged summary) against
# rows in the database once every node has flushed.
for u in "${URLS[@]}"; do curl -fsS "$u/metrics" | grep -E '^plenum_live_write_queue_depth' || true; done >"$OUT/queue-depth.txt"
sleep 2
PGOPTIONS="-c search_path=$SCHEMA" psql -At -F' ' "$PG_DSN" -c "SELECT slide_id || '/' || round, count(DISTINCT participant_id) FROM (
	SELECT slide_id, round, participant_id FROM responses WHERE presentation_id = '$PRES'
	UNION ALL SELECT slide_id, round, participant_id FROM text_entries WHERE presentation_id = '$PRES') t
	GROUP BY 1 ORDER BY 1" >"$OUT/db-counts.txt"
python3 - "$OUT/summary.json" "$OUT/db-counts.txt" <<'PY' | tee -a "$OUT/summary.txt"
import json, sys
acc = json.load(open(sys.argv[1]))["accepted_by_slide"]
db = {}
for line in open(sys.argv[2]):
    k, v = line.split()
    db[k] = int(v)
lost = sum(max(0, acc.get(k, 0) - db.get(k, 0)) for k in set(acc) | set(db))
extra = sum(max(0, db.get(k, 0) - acc.get(k, 0)) for k in set(acc) | set(db))
print(f"  database          {sum(db.values())} answers stored, {sum(acc.values())} accepted: {lost} lost, {extra} extra")
PY

echo "== process usage"
python3 - "$OUT/proc-samples.txt" <<'PY' | tee "$OUT/proc-usage.txt" | tee -a "$OUT/summary.txt"
import sys, collections
first, last, prev, peak = {}, {}, {}, collections.Counter()
busiest = collections.Counter()  # highest 2 s average, in cores
for line in open(sys.argv[1]):
    t, name, ticks, tck, rss = line.split()
    t, ticks, tck, rss = float(t), int(float(ticks)), int(tck), int(float(rss))
    first.setdefault(name, (t, ticks / tck))
    if name in prev and t > prev[name][0]:
        busiest[name] = max(busiest[name], (ticks / tck - prev[name][1]) / (t - prev[name][0]))
    prev[name] = last[name] = (t, ticks / tck)
    peak[name] = max(peak[name], rss)
for name in sorted(first):
    (t0, c0), (t1, c1) = first[name], last[name]
    cores = (c1 - c0) / (t1 - t0) if t1 > t0 else 0
    mem = f", peak RSS {peak[name] / 2**20:6.0f} MiB" if peak[name] else " (all processes)"
    print(f"  {name:12s} cpu {c1 - c0:7.1f} s over {t1 - t0:5.0f} s (avg {cores:4.2f} cores, busiest 2 s {busiest[name]:4.2f} cores){mem}")
PY
cp "$TMP/plenum.yaml" "$OUT/plenum.yaml"
sed -i "s/secret_key: .*/secret_key: <redacted>/" "$OUT/plenum.yaml"
echo "results in $OUT"
[ "$status" = 0 ] || [ "$status" = 3 ] || exit "$status"
exit "$merge_status"
