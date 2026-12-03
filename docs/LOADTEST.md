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

> **Measured on a single 4-vCPU container, generator and nodes co-located —
> a lower bound, not a capacity claim.** Every Plenum node, every generator
> process, PostgreSQL and Redis shared the same 4 vCPUs, and the container
> also ran unrelated background work (about 0.9 cores; see "host CPU" of the
> 1 000-participant runs, where Plenum and the generator together used less
> than 0.15 cores). Three nodes on one machine do not have more CPU than
> one node: the 3-node runs show that the cluster path (relays, the bus,
> forwarding to the owner, shared rate limits) works and what it costs, not
> how it scales.

**Setup (2026-12-03).** Intel Xeon @ 2.10 GHz, 4 vCPUs, 15 GiB RAM, Linux
6.18, open-file limit 20 000 per process (hard). Go 1.26.11, PostgreSQL
16.15 (`max_connections` 100, `synchronous_commit` on), Redis 7.0.15, all on
`localhost`. Plenum from this repository with
[`scripts/loadtest-cluster.sh`](../scripts/loadtest-cluster.sh): cluster mode
with a Redis bus and `rate_limit.shared: true` (runs A–C: one node with
`cluster.enabled: false`, still PostgreSQL and shared rate limits),
`broadcast_interval` 250 ms, `database.max_open_conns` 20, logging at warn;
the full configuration is
[`examples/loadtest/cluster-baseline-2026-12-03/plenum.yaml`](../examples/loadtest/cluster-baseline-2026-12-03/plenum.yaml).
Presentation: [`cluster-deck.yaml`](../examples/loadtest/cluster-deck.yaml).
Load: ramp 30 s (60 s from 10 000 participants), then 120 s; the presenter
advances every 8 s ±10 %; every participant answers every question after a
random 0–3 s delay (so about participants/3 answers per second right after
each slide change); participants are spread round robin over the nodes,
join on their stream node and answer on a random node (so two thirds of the
answers are forwarded to the owner). Runs with 10 000 or more participants
use 2–3 generator processes (`SHARDS`) because of the per-process file
limit. Each row is one run; the per-run reports and JSON summaries are in
[`examples/loadtest/cluster-baseline-2026-12-03/`](../examples/loadtest/cluster-baseline-2026-12-03).

| Run | Nodes | Transport | Participants (joined) | Answers accepted (409s) | Vote POST p50 / p99 | Vote round trip p50 / p95 / p99 | Slide propagation p50 / p95 / p99 | Unexpected errors | Reconnects | Lost votes (results API / DB) | Peak RSS per node | Host CPU cores avg / busiest 2 s | Criteria |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| A | 1 | SSE | 1 000 (1 000) | 5 000 (0) | 0.7 / 7.4 ms | 134 / 247 / 257 ms | 153 / 242 / 244 ms | 0 | 0 | 0 / 0 | 84 MiB | 0.97 / 1.42 | pass |
| B | 1 | SSE | 5 000 (5 000) | 25 000 (0) | 0.8 / 59 ms | 156 / 272 / 295 ms | 142 / 267 / 307 ms | 0 | 0 | 0 / 0 | 329 MiB | 1.04 / 2.21 | pass |
| C | 1 | SSE | 10 000 (10 000) | 49 860 (140) | 7.4 / 163 ms | 183 / 319 / 374 ms | 228 / 313 / 367 ms | 0 | 0 | 0 / 0 | 638 MiB | 1.51 / 3.52 | pass |
| D | 3 | SSE | 1 000 (1 000) | 5 000 (0) | 1.1 / 9.0 ms | 134 / 247 / 257 ms | 99 / 247 / 250 ms | 0 | 0 | 0 / 0 | 61, 52, 53 MiB | 0.98 / 1.64 | pass |
| E | 3 | SSE | 5 000 (5 000) | 25 000 (0) | 1.2 / 97 ms | 169 / 289 / 326 ms | 136 / 307 / 317 ms | 0 | 0 | 0 / 0 | 148, 124, 125 MiB | 1.19 / 2.76 | pass |
| F | 3 | WebSocket | 5 000 (5 000) | 25 000 (0) | 5.3 / 173 ms | 198 / 346 / 438 ms | 103 / 237 / 295 ms | 0 | 0 | 0 / 0 | 160, 136, 135 MiB | 1.43 / 3.28 | pass |
| G | 3 | mixed; join and answer on *another* node | 5 000 (5 000) | 24 972 (28) | 7.4 / 257 ms | 198 / 352 / 456 ms | 176 / 301 / 339 ms | 0 | 0 | 0 / 0 | 157, 133, 132 MiB | 1.87 / 3.66 | pass |
| H | 3 | SSE | 10 000 (10 000) | 49 888 (112) | 39 / 826 ms | 233 / 626 / 968 ms | 198 / 313 / 319 ms | 0 | 0 | 0 / 0 | 301, 259, 252 MiB | 1.08 / 3.68 | pass |
| I | 3 | WebSocket | 10 000 (10 000) | 49 783 (217) | 119 / 826 ms | 313 / 794 / 1 047 ms | 215 / 332 / 360 ms | 0 | 0 | 0 / 0 | 311, 265, 277 MiB | 1.20 / 3.85 | pass |
| J | 3 | SSE | 15 000 (15 000) | 74 647 (353) | 233 / 1 496 ms | 494 / 1 277 / 1 652 ms | 257 / 397 / 413 ms | 0 | 0 | 0 / 0 | 459, 372, 386 MiB | 1.63 / 4.10 | pass |
| K | 3 | SSE | 20 000 (20 000) | 99 023 (977) | 876 / 3 437 ms | 1 438 / 3 175 / 3 794 ms | 237 / 374 / 447 ms | 0 | 0 | 0 / 0 | 766, 594, 627 MiB | 1.93 / 4.10 | **fail** (p99 vote round trip 3.8 s > 2 s) |

The first node in each 3-node row is the session owner. "409s" are answers
refused because the slide had moved on during the answer delay (expected,
not errors). Per-node propagation in the 3-node runs is up to ~70 ms higher
on the relay nodes than on the owner (one bus hop through Redis), e.g. run J: owner p50 219 ms, relays 289 and 284 ms.

**Where it stops on this machine.** 15 000 participants on 3 nodes is the
largest run that met every criterion; at 20 000 the answer bursts after each
slide change (about 6 700 answers per second for 3 s, all executed by the
owner) saturate the 4 vCPUs (busiest 2 s: 4.1 cores busy), and the p99 vote
round trip grows to 3.8 s. Slide propagation stayed below 0.5 s in every
run, and no run lost, duplicated or failed to show a single accepted
answer. The generators were not the bottleneck (≤ 0.65 cores each in their
busiest 2 s, ≤ 600 MiB, ≤ 12 300 file descriptors), but they compete for
the same cores, so these figures say nothing about what one Plenum node
does on dedicated hardware.

## Findings

These came out of building and running the cluster test; the first two
were fixed in the code, with regression tests.

1. **A database query per participant request (fixed).** Every answer,
   question, upvote and reaction looked the join code up in the database.
   At 15 000 participants on 3 nodes the owner's connection pool (20) was
   the bottleneck, not the CPU: 60 637 pool waits
   (`plenum_db_wait_count_total`), vote POST p50 2.1 s and p99 8 s while
   the owner used 0.35 cores, write-queue depth up to 40 000, and a lease
   renewal that timed out waiting for a connection. A loaded session is now
   found through an in-memory join-code index (`live.Manager.LoadedByCode`;
   archived and deleted presentations behave as before). Same run
   afterwards: 43 pool waits, vote POST p50 0.4 s; with the next fix and
   the measurement fix below, run J passes.
   Test: `TestRespond_LoadedSessionSkipsCodeQuery` (answers and reactions
   work with the presentations table renamed away).
2. **Lease renewal retried too late (fixed).** A failed renewal was retried
   one full interval (`lease_ttl/3`) later; the local deadline is
   `lease_ttl − lease_ttl/5`, so two slow database moments in a row would
   have dropped every session of the node (streams closed, answers refused
   until another node takes over). Failed renewals are now retried after
   `interval/5`. Test: `TestClusterRenewRetriesSoonAfterFailure`. This
   complements a separate change merged from the main line (a746725): a
   lease that expired in the database but still names the node and was
   never taken over is renewed instead of treated as lost, so a renewal
   outage longer than the TTL no longer drops sessions either; local
   fencing still refuses service while the lease is unconfirmed.
3. **Measurement artefacts in the tool (fixed in the tool).** A presenter
   advancing on an exact 8 s period kept a fixed phase against the 250 ms
   broadcast ticker, so propagation came out as either ~12 ms or ~195 ms
   depending on the run; the period is now jittered ±10 %. And because the
   deck wraps around, a frame that reached a phone before the presenter's
   control response was measured against the previous visit of the same
   slide (41 s outliers on the owner at 15 000); it now counts as 0 and is
   reported as `propagation_early`.
4. **Shared rate limits fall back to local under bursts (by design;
   watch it).** From 10 000 participants the owner's Redis calls for rate
   limiting (about 2.5 per answer: the per-participant answer limit and the
   per-address join-code-miss check) exceeded the 100 ms timeout during
   answer bursts on the saturated machine. In run J, 95 293 of the owner's
   190 022 shared rate-limit decisions (`plenum_ratelimit_shared_fallbacks_total`)
   were made with node-local buckets (run H: 33 745; run K: 150 234). Limits stayed in force, nothing failed, and the fallback is the
   documented policy, but on real infrastructure this counter should stay
   at 0; if it does not, Redis or the 16-connection pool is too slow.
5. **No lost or duplicated votes.** In all 11 runs the results API tally
   and the rows in PostgreSQL matched the answers that received `200`
   exactly, including runs where two thirds of the answers were forwarded
   to the owner and where the owner was CPU-saturated. Answers carry an
   `Idempotency-Key`, so client retries never double count.
6. **Dropped frames are cheap.** Under saturation relay nodes skipped frames
   for slow readers (run J: 3 060, run K: 22 197 of ~3.6 and ~5.2 million
   delivered) (`plenum_live_dropped_frames_total`); the
   one-slot "latest wins" delivery means the client got the newer frame
   instead, never a backlog, and no stream reconnected in any run.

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
