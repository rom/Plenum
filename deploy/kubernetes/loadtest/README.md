# 50 000-participant load test on Kubernetes

This directory runs [`plenum-loadtest`](../../../cmd/plenum-loadtest) as an
Indexed Job against a Helm install of Plenum in cluster mode. The method, the
metrics and the published small-scale baseline are in
[docs/LOADTEST.md](../../../docs/LOADTEST.md); this file is the procedure.

| File | Contents |
|---|---|
| `values-50k.yaml` | Helm values on top of your cluster values: 5 pods, resources, stream and audience limits, per-IP limits for 5 000 participants per generator address |
| `job.yaml` | headless Service (one DNS record per Plenum pod), ConfigMap, Secret and the Indexed Job (10 pods × 5 000 participants) |
| `Dockerfile` | the generator image (`plenum-loadtest` only, distroless, nonroot) |

## Shape of the test

* **Plenum:** 5 pods (`replicaCount: 5`), PostgreSQL, Redis as bus and for
  shared rate limits, behind the chart's Service and an ingress-nginx
  Ingress (`ingress.nginxStreaming: true`).
* **Generators:** 10 pods, one per node, 5 000 participants each, every one
  from its own pod IP. All start at `START_AT`; pod 0 also presents
  (advances a slide every ~8 s, jittered ±10 %), reads `/metrics` of every
  Plenum pod before, during (every 5 s, peaks) and after the run, and reads
  the results API at the end.
* **Audience:** 50 000 participants join over 2 minutes, then stay 10
  minutes; each answers every new question after a random 0–3 s delay
  (≈ 6 250 answers/s right after each slide change), half over Server-Sent
  Events and half over WebSocket (`TRANSPORT=mixed`), joining and voting on
  random pods (`-join-node random -vote-node random`), so most answers are
  forwarded to the session owner.

## Sizing

| Component | Suggested | Why |
|---|---|---|
| Plenum nodes | 5 × 4 vCPU / 8 GiB (requests 3 CPU / 3 GiB) | ~10 000 streams per pod. On the 4-vCPU test machine a node held 5 000 streams at ~160 MiB RSS for the owner; frame fan-out and TLS dominate CPU. |
| Generator nodes | 10 × 2–4 vCPU / 4 GiB, a separate node pool | the generator used ~0.35 GiB and ~0.2 CPU per 5 000 participants locally (plain HTTP); TLS through the Ingress costs more. A generator that runs out of CPU reports its own latency, not Plenum's. |
| PostgreSQL | 4 vCPU, `max_connections` ≥ 5 × `database.max_open_conns` (40) + headroom | batched answer writes (≤ 1 000 rows per transaction) plus lease renewals |
| Redis | 1–2 vCPU | bus fan-out (one message per frame per audience) and ~3 rate-limit calls per answer |
| ingress-nginx | ≥ 3 replicas, `worker-connections` ≥ 65536 | 50 000 long-lived upstream and downstream connections |

## Kernel and limits

* **File descriptors:** each stream is one socket on the generator, on the
  ingress controller (two: client and upstream) and on Plenum. Container
  runtimes usually give 1 048 576; check with
  `kubectl exec <pod> -- sh -c 'ulimit -n'` (on Plenum pods use the
  generator image or an ephemeral debug container). The generator raises its
  soft limit to the hard limit and warns when it is too low.
* **Ephemeral ports:** the Job sets `net.ipv4.ip_local_port_range=1024 65000`
  (a namespaced, safe sysctl). ingress-nginx opens one upstream connection
  per stream, so give its pods the same sysctl, or several controller
  replicas.
* **Connection tracking:** 50 000 streams plus API traffic through
  kube-proxy/the ingress need `net.netfilter.nf_conntrack_max` ≥ 262 144 on
  the ingress and Plenum nodes (a node-level sysctl).
* **Backlog:** `net.core.somaxconn` ≥ 4 096 on Plenum nodes for join spikes.

## Ingress timeouts

The chart's `ingress.nginxStreaming: true` sets `proxy-buffering: off` and
one-hour read/send timeouts, which streams need. Also check:

* the cloud load balancer's idle timeout (often 60 s): Plenum sends a
  heartbeat every 20 s (`live.heartbeat_interval`) and WebSocket pings every
  25 s, so ≥ 60 s is enough;
* `upstream-keepalive-connections` large enough for the answer POSTs;
* the controller's `worker-connections` and its own file limit.

## Procedure

1. **Install Plenum** with your cluster values and `values-50k.yaml`:
   ```bash
   helm upgrade --install plenum deploy/helm/plenum -n plenum \
     -f my-cluster-values.yaml -f deploy/kubernetes/loadtest/values-50k.yaml
   kubectl -n plenum rollout status deploy/plenum
   ```
   `my-cluster-values.yaml` sets the image, `publicURL`, the Ingress host,
   `database.driver: postgres` with `secrets.databaseDsn`, and
   `cluster.bus` (Redis). Keep rate limiting on: with one address per
   generator pod and `trustedProxies` set, the limits in `values-50k.yaml`
   are what a real audience behind 10 NAT addresses would need.
2. **Create the presenter and a fresh presentation** (results of earlier
   runs would distort the tally):
   ```bash
   kubectl -n plenum exec deploy/plenum -- env PLENUM_PASSWORD='<password>' \
     plenum user add -email loadtest@example.org -role presenter
   BASE=https://plenum.example.org . examples/api/login.sh loadtest@example.org
   examples/api/create-from-yaml.sh examples/loadtest/cluster-deck.yaml   # prints id and code
   ```
3. **Build and push the generator image**, then edit `job.yaml`: image,
   ConfigMap (`CODE`, `PRESENTATION`, `URLS`, `START_AT` a few minutes
   ahead), Secret (`PLENUM_PASSWORD`, `PLENUM_METRICS_TOKEN`).
   ```bash
   docker build -f deploy/kubernetes/loadtest/Dockerfile -t <registry>/plenum-loadtest .
   docker push <registry>/plenum-loadtest
   kubectl -n plenum apply -f deploy/kubernetes/loadtest/job.yaml
   kubectl -n plenum get pods -l app.kubernetes.io/part-of=plenum-loadtest -w
   ```
   While it runs, watch the Plenum pods (`kubectl top pod`, or Grafana on
   `plenum_streams_open`, `plenum_live_write_queue_depth`,
   `plenum_cluster_*`, `plenum_ratelimit_shared_fallbacks_total`).
4. **Collect and merge** when the Job has completed:
   ```bash
   mkdir -p results
   for i in $(seq 0 9); do
     kubectl -n plenum logs "$(kubectl -n plenum get pod -l batch.kubernetes.io/job-completion-index=$i,app.kubernetes.io/part-of=plenum-loadtest -o name)" > results/shard-$i.log
   done
   go run ./cmd/plenum-loadtest merge -json results/summary.json results/shard-*.log | tee results/summary.txt
   ```
   `merge` reads the `PLENUM-LOADTEST-JSON` line of each log, adds up the
   histograms and counters, takes the server metrics and the results API
   tally from pod 0, recomputes lost votes from all shards' accepted
   answers, prints the report and exits with status 3 when a criterion
   fails.
5. **Database cross-check** (optional): count stored answers per slide and
   compare with `accepted_by_slide` in `summary.json`:
   ```sql
   SELECT slide_id || '/' || round, count(DISTINCT participant_id) FROM (
     SELECT slide_id, round, participant_id FROM responses WHERE presentation_id = '<id>'
     UNION ALL SELECT slide_id, round, participant_id FROM text_entries WHERE presentation_id = '<id>') t
   GROUP BY 1 ORDER BY 1;
   ```
6. **Clean up:** `kubectl -n plenum delete -f deploy/kubernetes/loadtest/job.yaml`.

## Pass/fail criteria

`merge` (and a single-process run) evaluates these; the defaults are the
published targets and can be changed with flags.

| Criterion | Target | Flag |
|---|---|---|
| Participants joined | 100 % (50 000) | `-min-joined 1.0` |
| p95 slide propagation (presenter's "next" completed → frame on the phone, generator clock) | < 1 s | `-max-p95-propagation 1s` |
| p99 vote round trip (answer POST sent → the voter's own stream shows a version that includes it) | < 2 s | `-max-p99-vote-rtt 2s` |
| Unexpected errors / requests (everything except 409 "not the current slide") | < 0.1 % | `-max-error-rate 0.001` |
| Accepted answers whose frame never reached the voter | 0 | — |
| Lost votes: accepted answers (HTTP 200) missing from the results API tally | 0 | — |

Also read, without a fixed threshold: per-node propagation (relay nodes
add one bus hop), `plenum_live_dropped_frames_total` (slow clients; frames
are replaced, never queued), `plenum_cluster_bus_publish_errors_total` and
`plenum_cluster_leases_lost_total` (must be 0), stream reconnects (must be 0
without a deliberate pod restart), and the generators' own CPU.

Propagation is measured only by pod 0, which drives the presenter: its 5 000
participants are spread over all Plenum pods, so every pod is sampled. The
other shards measure everything else (joins, answers, round trips, frames).
