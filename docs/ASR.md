# Architecturally Significant Requirements (ASR)

Requirements that shape the architecture, each with a quality-attribute
scenario, the decision it drove and how it is verified. IDs refer to
[REQUIREMENTS.md](REQUIREMENTS.md).

## Contents

1. [Summary](#summary)
2. [ASR scenarios](#asr-scenarios)
3. [Architecture decision records](#architecture-decision-records)
4. [Trade-offs and sensitivity points](#trade-offs-and-sensitivity-points)

## Summary

| ASR | Quality attribute | Source | Priority |
|---|---|---|---|
| ASR-1 | Performance under burst load | TE-7 | High |
| ASR-2 | Availability on unstable networks | TE-8 | High |
| ASR-3 | Consistency of the shared state | TE-9 | High |
| ASR-4 | Usability: vote in < 10 s, no login | NH-1, DP-1, DP-7 | High |
| ASR-5 | Security: least privilege on the host | SE-1…SE-8 | High |
| ASR-6 | Security: identity, access and accountability | TE-6 | High |
| ASR-7 | Privacy and data residency | LT-1 | High |
| ASR-8 | Accessibility | LT-2, A11Y-1 | High |
| ASR-9 | Portability (DBs, OS) | TE-2, TE-3 | Medium |
| ASR-10 | Integrity of audience input on the big screen | SE-9, SE-10 | High |
| ASR-11 | Testability (≥ 90 % coverage, categories) | TS-1…TS-17 | High |
| ASR-12 | Deployability and operability | TE-4, TE-5 | Medium |
| ASR-13 | Brandability without security regressions | BR-1, BR-2 | Medium |

## ASR scenarios

### ASR-1 Burst load
- **Stimulus:** the presenter advances; 2,000 participants vote within ~2 s.
- **Environment:** single instance, SQLite (WAL), 2 vCPU.
- **Response:** every vote accepted or rejected with a clear status; big screen updates smoothly.
- **Measure:** vote request p99 < 100 ms; result latency on screen ≤ broadcast interval + 100 ms; zero lost votes.
- **Decisions:** in-memory Room per session; **server-side aggregation**; coalesced snapshot broadcast every `live.broadcast_interval` (250 ms) instead of per vote; write-behind batch writer (one transaction per 200 ms); audience snapshots only change when state changes (votes do not fan out to 2,000 phones unless results are visible to them).
- **Verification:** `plenum-loadtest` (measured: 6,000 votes, 0 errors, p99 5 ms); concurrency tests with exact tallies under `-race`.

### ASR-2 Unstable networks
- **Stimulus:** a participant's wifi drops for 20 s, during which they vote.
- **Response:** the vote is delivered when the connection returns; the UI shows it as registered; no double vote.
- **Decisions:** SSE with client backoff + jitter and polling fallback; full idempotent snapshots (a missed message heals with the next one); offline answer queue on the device; `GET /join/{code}/me` restores answered state; server-side one-answer rules make retries safe.
- **Verification:** resilience tests (reconnect receives current snapshot), slow-consumer drop tests.

### ASR-3 Single source of truth
- **Stimulus:** a participant joins mid-session or reloads.
- **Response:** sees the current question within one round-trip.
- **Decisions:** presenter-controlled `State` lives in the Room, is persisted on every change and sent in full on subscribe; versioned saves prevent stale writes; rooms are rebuilt from the database after a restart.
- **Verification:** restart/reload tests in `internal/live`.

### ASR-4 Frictionless participation
- **Stimulus:** a first-time participant scans the QR code.
- **Response:** answers within 10 s with one tap; confirmation shown.
- **Decisions:** no accounts for participants ever; anonymous device token issued silently; one question per screen; single-choice votes submit on tap; code-split bundle so presenter/admin code is not downloaded by phones.

### ASR-5 Least privilege on the host
- **Stimulus:** remote code execution in a dependency.
- **Response:** attacker cannot exec programs, read outside config/data, load modules, ptrace or escalate.
- **Decisions:** in-process sandbox after binding sockets (privilege drop → no_new_privs → capabilities → Landlock → seccomp); systemd sandboxing; AppArmor and SELinux policies; distroless non-root container with seccomp allowlist; pure-Go SQLite (no cgo) to enable static binaries and all-thread syscalls.
- **Verification:** child-process tests that the filters are active (exec denied, paths blocked).

### ASR-6 Identity, access, accountability
- **Decisions:** RBAC with permissions (not role checks) in handlers; OIDC with PKCE/nonce; TOTP MFA required per role; CSRF synchronizer tokens; hash-chained audit log with verification API/CLI.
- **Verification:** security test suite (authz matrix, IDOR, CSRF, MFA replay, lockout).

### ASR-7 Privacy and residency
- **Decisions:** self-hosted only (data never leaves the customer's infrastructure); participants stored as random IDs and hashed tokens — no IP addresses, no user agents, no names unless the presenter asks for nicknames; exports use pseudonyms; retention jobs (`live.results_retention`, `audit.retention`).

### ASR-8 Accessibility
- **Decisions:** semantic HTML and native controls, visible focus, 44 px targets, screen-reader alternatives for every chart, keyboard alternatives for drag-and-drop ranking, `prefers-reduced-motion` and an account-level reduce-motion switch, theme contrast validated in tests and warned about in the designer.

### ASR-9 Portability
- **Decisions:** `database/sql` with a dialect layer (placeholder rebinding, DDL type tokens); SQL kept portable; Linux-specific hardening behind build tags with macOS no-ops.

### ASR-10 Integrity of what appears on the big screen
- **Decisions:** profanity masking on word clouds, open answers, Q&A and nicknames; optional pre-moderation of Q&A; reset and hide controls; per-IP and per-participant rate limits; join flood limits.

### ASR-11 Testability
- **Decisions:** pure packages (`slides`, `export`, `audit`) separated from I/O; deterministic generators and layouts; injectable clocks in rate limiters; coverage gate in `make coverage`.

### ASR-12 Operability
- **Decisions:** one static binary with embedded UI; YAML config with strict unknown-key detection and `config check`; health/readiness/metrics/overview endpoints; structured JSON logs.

### ASR-13 Brandability without CSS injection
- **Decisions:** themes are data, not CSS: every value validated against allow-lists (hex colours, font-name charset, uploaded-asset or plain https URLs) and applied as CSS custom properties.

## Architecture decision records

| ADR | Decision | Alternatives considered | Rationale |
|---|---|---|---|
| ADR-1 | Go + embedded Svelte 5 SPA | Node/Next.js, Elixir/Phoenix | Single static binary, small memory, strong stdlib HTTP; Svelte gives fine-grained reactivity and transitions with a small runtime |
| ADR-2 | Server-Sent Events + REST POST | WebSockets | Works through strict proxies, automatic browser reconnect, one-way fan-out is all we need; POSTs get normal HTTP rate limiting and status codes |
| ADR-3 | Full snapshots, coalesced | Event deltas per vote | Idempotent, self-healing after drops/reconnects; bounded message rate independent of vote rate |
| ADR-4 | In-memory Room + write-behind batches | Write-through per vote | Absorbs bursts (one fsync per batch); trade-off: ≤ 200 ms of votes at risk on a crash |
| ADR-5 | Pure-Go SQLite (modernc) | mattn/go-sqlite3 (cgo) | No cgo: static builds, cross-compilation to macOS, `AllThreadsSyscall` for capability dropping |
| ADR-6 | Hash-chained audit table | External log only | Tamper evidence inside the same trust domain; verifiable via API/CLI; can also stream to stdout/SIEM |
| ADR-7 | Deterministic heuristic generators | LLM-only | Offline, private, testable; LLMs become an opt-in provider later (roadmap) |
| ADR-8 | Numeric join codes, 6 digits | Words, longer codes | Fast to type on phones and read from the back row; guessing mitigated by rate limits and short session lifetime |
| ADR-9 | Container-query units on the slide stage | Viewport units, JS scaling | Same markup renders projector, preview and thumbnail; thumbnails are 1280×720 scaled for fidelity |

## Trade-offs and sensitivity points

- **No-login voting vs. ballot stuffing (SE-10):** device token + cookie + per-IP rate limits stop casual double voting and naive scripts; a determined attacker with many IPs can still add votes. Mitigations on the roadmap: proof-of-work joins, presenter-side anomaly alerts. Organisations that need one-person-one-vote should use SSO-protected sessions (roadmap).
- **Broadcast interval:** lower = livelier, higher = cheaper. 250 ms keeps perceived latency low while capping message rate at 4/s per stream.
- **Per-IP limits vs. NAT:** whole classrooms share one IP; `live.max_streams_per_ip` and `limits.join_per_minute` must be raised for large venues behind one NAT, and `server.trusted_proxies` configured behind proxies.
- **Single instance:** simple and fast; scaling out needs pub/sub and room ownership (release 0.3).
