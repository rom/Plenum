# Load testing a Plenum cluster

This document describes how Plenum is load tested across several nodes, the
baselines measured so far, and the procedure for the 50 000-participant test
on real infrastructure.

> **Status.** The tooling and a small-scale baseline are published. The
> 50 000-participant run has **not** been done yet: the numbers below were
> measured on a single 4-vCPU container with the generator and every node
> co-located. They are a lower bound, not a capacity claim.

Contents: [Tools](#tools) · [What is measured](#what-is-measured) ·
[Measured baselines](#measured-baselines) · [Findings](#findings) ·
[Running it locally](#running-it-locally) ·
[50 000 participants on Kubernetes](#50-000-participants-on-kubernetes) ·
[Pass/fail criteria](#passfail-criteria)

## Tools

| Tool | Purpose |
|---|---|
| [`cmd/plenum-loadtest`](../cmd/plenum-loadtest) | The load generator. Simulated participants join with the code, hold a realtime stream (Server-Sent Events, WebSocket or both), answer every new question after a random delay, and optionally one process presents (advances slides) and checks the tally at the end. |
| [`scripts/loadtest-cluster.sh`](../scripts/loadtest-cluster.sh) | Starts N nodes on one machine in cluster mode (PostgreSQL in a scratch schema, Redis bus, shared rate limits), creates a presenter and a presentation, runs the generator shards, merges their results, checks the database, records CPU and RSS of every process, and stops everything it started. |
| [`deploy/kubernetes/loadtest`](../deploy/kubernetes/loadtest) | Indexed Job (one generator shard per pod), headless Service, Helm values for 50 000 participants, generator image, and the procedure. |
| [`examples/loadtest/cluster-deck.yaml`](../examples/loadtest/cluster-deck.yaml) | The presentation used: multiple choice, scale, word cloud (one word), ranking, multiple choice. |

### Generator flags for clusters

| Flag | Meaning |
|---|---|
| `-urls a,b,c` | Node base URLs. Participant *g* streams from node *g* mod N. `dns+http://name:8080` expands to every address of `name` (a Kubernetes headless Service). `-url` still works for one node. |
| `-transport sse\|ws\|mixed` | Stream transport; `mixed` alternates per participant. |
| `-join-node`, `-vote-node` `same\|next\|random` | Where a participant joins and answers, relative to its stream node. `next` always uses another node, so every request is forwarded to the session owner or served by a relay. |
| `-presenter-url` | Node the presenter drives (default: the first URL). |
| `-shard i/n` | Run slice *i* of *n* of `-participants` (contiguous blocks, so every shard covers every node). `env/n` takes *i* from `JOB_COMPLETION_INDEX` (Indexed Jobs). Shard 0 presents and reads `/metrics` by default (`-drive`, `-scrape`). |
| `-start-at` | RFC 3339 time or Unix seconds: shards started at different moments begin together. |
| `-json file`, `-json-stdout` | Machine-readable summary (to a file, or as one `PLENUM-LOADTEST-JSON {...}` line for container logs). |
| `plenum-loadtest merge [-json out] files...` | Combines shard summaries (JSON files or logs), recomputes lost votes, prints the report, evaluates the criteria (exit status 3 on failure). |
| `-metrics-urls`, `PLENUM_METRICS_TOKEN` | Nodes whose `/metrics` are read (default `-urls`). |
| `-max-p95-propagation`, `-max-p99-vote-rtt`, `-max-error-rate`, `-min-joined`, `-criteria=false` | Pass/fail thresholds. |

The presenter's password comes from `PLENUM_PASSWORD`. `go run ./cmd/plenum-loadtest -h` lists every flag.

## What is measured

All times are taken on the generator's own clock, so generator and server
clocks never need to agree. Percentiles come from mergeable log-bucket
histograms (2 % resolution, exact minimum and maximum), so shards and nodes
combine exactly.

| Metric | Definition |
|---|---|
| Join latency | `POST /api/v1/join` until the token arrives (per join node). |
| Vote POST | `POST …/respond` until `200`. |
| **Vote round trip** | From sending the answer until the voter's *own* stream delivers a frame whose `version` is at least the `version` in the answer's receipt (the session version right after the answer was applied: the first frame that includes it). This covers forwarding to the owner, the paced broadcast (250 ms), the bus hop and the relay. Answers accepted more than 5 s before the end whose frame never arrived are counted as "never seen in the stream". |
| **Slide propagation** | From the *completion* of the presenter's `next` request (the change is applied then) until the participant's stream shows the new slide, per stream node. Only live changes count (not the first frame after a connect). The presenter waits the advance interval ±10 % at random, because a fixed period keeps the same phase against the server's 250 ms broadcast ticker and biased the figure (always ~10 ms or always ~200 ms in early runs). Measured by the shard that presents. |
| Frames | Frames received, frames older than one already seen ("stale"), stream reconnects, peak streams held per node. |
| Errors | By kind: `join_<status>`, `vote_<status>`, `stream_<status|net|closed>`, `ws_…`. `vote_409` ("not the current slide": the slide moved during the answer delay) is expected and does not count as an error. |
| **Tally** | After the run (and `-settle`) the presenter reads `GET /api/v1/presentations/{id}/results`; respondents per slide and round are compared with the answers that got `200`. Answers use an `Idempotency-Key`, so a retried answer never counts twice and the comparison is exact. `scripts/loadtest-cluster.sh` also counts the rows in PostgreSQL. |
| Server side | Every node's `/metrics` before, every 5 s (peaks of gauges) and after (deltas of counters): `plenum_streams_open`, `plenum_live_*`, `plenum_cluster_*`, `plenum_ratelimit_shared_*`, `plenum_db_wait_count_total`, `plenum_goroutines`. The local script adds CPU seconds and peak RSS per process from `/proc`, and whole-machine CPU. |
| Generator | CPU seconds, peak RSS, peak open file descriptors and the file limit, so a saturated generator is visible. |

## Measured baselines

TABLE

## Findings

FINDINGS

## Running it locally

```bash
# PostgreSQL and Redis must be running; the script creates and drops a
# schema plenum_lt_<pid> in PG_DSN's database.
PG_DSN='postgres://plenum:plenum@localhost:5432/plenum?sslmode=disable' \
REDIS_URL=redis://localhost:6379/0 \
NODES=3 PARTICIPANTS=5000 TRANSPORT=sse RAMP=30s DURATION=120s \
  scripts/loadtest-cluster.sh
```

Other settings (environment): `CLUSTER=0` (one plain node), `SHARDS`,
`JOIN_NODE`, `VOTE_NODE` (default `random`), `ADVANCE` (8 s),
`VOTE_DELAY` (3 s), `BASE_PORT` (18080), `DECK`, `OUT` (default
`loadtest-results/<time>-…`), `KEEP=1`. Each run writes the shard
summaries, `summary.json`/`summary.txt`, node logs, `/proc` samples,
database counts and the generated configuration (secret redacted).

**Per-address limits.** All simulated participants come from 127.0.0.1, so
the script raises the per-IP limits instead of disabling rate limiting
(which stays on, shared through Redis, and is therefore exercised):
`rate_limit.join_per_minute_per_ip`, `api_per_minute_per_ip`,
`server.websocket.max_per_ip` (the per-node WebSocket connection cap, never
shared), and `live.max_participants` (10 000 by default per presentation).
Real tests come from many addresses (one per generator pod) or go through a
proxy listed in `server.trusted_proxies`; size the per-IP limits for the
participants behind each address.

**Generator limits.** One generator process needs one file descriptor per
participant plus a few hundred; this container's hard limit is 20 000 per
process, so larger local runs use `SHARDS=2` or more. Ephemeral ports are
per destination, so one machine can hold more connections than its port
range as long as they spread over several node ports.

## 50 000 participants on Kubernetes

The procedure, node sizes, kernel and ingress settings are in
[deploy/kubernetes/loadtest/README.md](../deploy/kubernetes/loadtest/README.md).
In short: 5 Plenum pods (`values-50k.yaml`) behind the Service and an
ingress-nginx Ingress, PostgreSQL and Redis; an Indexed Job of 10 generator
pods on separate nodes, 5 000 participants each from its own pod IP,
`-transport mixed -join-node random -vote-node random`, a 2-minute ramp
and 10 minutes of slides every ~8 s; `plenum-loadtest merge` on the 10 pod
logs gives the verdict.

## Pass/fail criteria

| Criterion | Target |
|---|---|
| Participants joined | 100 % |
| p95 slide propagation | < 1 s |
| p99 vote round trip | < 2 s |
| Unexpected errors / requests | < 0.1 % |
| Accepted answers never seen in the voter's stream | 0 |
| Lost votes (accepted, not in the results API tally) | 0 |

Without fixed thresholds but reported, and expected to be 0 without a
deliberate pod restart: stream reconnects, `plenum_cluster_leases_lost_total`,
`plenum_cluster_lease_renew_errors_total`,
`plenum_cluster_bus_publish_errors_total`. `plenum_live_dropped_frames_total`
(a slow client got the newest frame instead of an older one) and
`plenum_ratelimit_shared_fallbacks_total` are watched as signs of saturation.
