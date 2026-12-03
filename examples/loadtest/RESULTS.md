# Load test results

Single node, SQLite. For several nodes (cluster mode), WebSocket and the
50 000-participant procedure see [docs/LOADTEST.md](../../docs/LOADTEST.md).

Tool: [`cmd/plenum-loadtest`](../../cmd/plenum-loadtest) — each simulated
participant joins with the code, keeps a Server-Sent Events stream open
(exactly like a phone) and answers every new question after a random delay.
With `-admin-email/-presentation` the tool also acts as presenter, advancing
slides on a timer and measuring **slide propagation**: time from the
presenter's "next" request until each participant's stream shows the new
question.

## Environment

* 4 vCPU cloud container, Linux 6.18.44-fc-v1098, Go 1.26.0
* Server and load generator on the **same machine** (they compete for CPU)
* SQLite (WAL), `rate_limit.enabled: false`, `broadcast_interval: 250ms`, logging at warn
* Presentation: [`all-hands-pulse.yaml`](../presentations/all-hands-pulse.yaml)
  (word cloud, multiple choice, scale, Q&A, open text)
* Date: 2026-12-02

## Run 1 — 2 000 participants, 20 s ramp, 60 s, slide change every 8 s

```
plenum-loadtest -participants 2000 -ramp 20s -duration 60s -vote-delay 3s -advance 8s ...
  joined            2000 / 2000
  join latency      n=2000 p50=700µs p95=10ms p99=40.7ms max=131.3ms
  vote latency      n=8000 p50=700µs p95=25.8ms p99=46.1ms max=143.7ms
  slide propagation n=10000 p50=162.8ms p95=192ms p99=204.6ms max=208.3ms
  votes accepted    8000
  frames received   215801 (2698/s)
  errors            none
```

## Run 2 — 5 000 participants joining within 5 s (spike), 45 s, slide change every 6 s

```
plenum-loadtest -participants 5000 -ramp 5s -duration 45s -vote-delay 2s -advance 6s ...
  joined            5000 / 5000
  join latency      n=5000 p50=600µs p95=20.1ms p99=47.4ms max=63ms
  vote latency      n=16000 p50=800µs p95=96.8ms p99=143.1ms max=228.3ms
  slide propagation n=25000 p50=232ms p95=308.5ms p99=335ms max=342.2ms
  votes accepted    16000
  frames received   252704 (5049/s)
  errors            vote_409=4000
```

Server side after run 2 (`/metrics`): `plenum_live_dropped_frames_total 0`,
`plenum_live_writes_failed_total 0`, 31 003 batched writes persisted.
Peak server RSS ≈ 290 MB with 5 000 open streams.

## Observations

* **Votes are cheap.** Median vote latency stays below 1 ms; tails come from
  the load generator sharing the CPU. Votes update memory immediately and are
  written to the database in batches (≤ 500 ms), so the database is never in
  the hot path.
* **Updates are paced, not per vote.** Each tick (250 ms) serialises one
  snapshot per audience and fans the same bytes out; 16 000 votes caused only
  ~200 broadcasts. Slide propagation is therefore ≈ one tick + network:
  p50 160–230 ms, p99 ≤ 335 ms even with 5 000 phones.
* **No slow-client backlog.** Each stream holds at most one pending frame
  (latest wins); 0 frames were dropped in these runs.
* **The 4 000 HTTP 409s in run 2 are intentional limits, not failures**: the
  same presentation was reused from run 1, so the word cloud and open text
  slides already held 2 000 entries each and reached
  `live.max_open_text_per_slide` (default 5 000) — the server answered
  "limit reached". Raise that setting for very large audiences.
* File descriptors: every participant holds one connection. The service unit
  sets `LimitNOFILE=65536`; reverse proxies need similar limits
  (see `examples/nginx`).

## Reproduce

```bash
make build && go build -o bin/plenum-loadtest ./cmd/plenum-loadtest
bin/plenum serve -dev -config <config with rate_limit.enabled: false>
# create + start a presentation (examples/api/create-from-yaml.sh), then:
PLENUM_PASSWORD=... bin/plenum-loadtest -url http://localhost:8080 -code <code> \
  -participants 2000 -ramp 20s -duration 60s -admin-email admin@localhost -presentation <id>
```

Keep rate limiting enabled in production; disable it only for load tests
from a single machine (all simulated participants share one IP address).
