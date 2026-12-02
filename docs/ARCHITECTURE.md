# Plenum Architecture

This document describes how Plenum is built: one Go process with an embedded
Svelte single-page app, an in-memory live engine, and a SQL store that works on
SQLite, PostgreSQL or MariaDB. Security controls are in
[SECURITY.md](SECURITY.md), threats in [THREATMODEL.md](THREATMODEL.md), and
planned work in [ROADMAP.md](ROADMAP.md).

## Contents

1. [Overview](#1-overview)
2. [Repository layout](#2-repository-layout)
3. [Components](#3-components)
   1. [`cmd/plenum` CLI](#31-cmdplenum-cli)
   2. [`internal/config`](#32-internalconfig)
   3. [`internal/store`](#33-internalstore)
   4. [`internal/auth`](#34-internalauth)
   5. [`internal/audit`](#35-internalaudit)
   6. [`internal/live` (real-time engine)](#36-internallive-real-time-engine)
   7. [`internal/slides`](#37-internalslides)
   8. [`internal/export`](#38-internalexport)
   9. [`internal/server`](#39-internalserver)
   10. [`internal/webui`](#310-internalwebui)
   11. [`internal/hardening`](#311-internalhardening)
4. [Request lifecycle](#4-request-lifecycle)
5. [Live voting sequence](#5-live-voting-sequence)
6. [State and persistence model](#6-state-and-persistence-model)
7. [Concurrency model](#7-concurrency-model)
8. [Scalability and the load test](#8-scalability-and-the-load-test)
9. [Frontend architecture](#9-frontend-architecture)
10. [Build and embedding](#10-build-and-embedding)
11. [Current limitations](#11-current-limitations)

---

## 1. Overview

```mermaid
flowchart LR
  subgraph Clients
    P["Phones<br/>(participant view /j/:code)"]
    S["Big screen<br/>(/app/screen/:id)"]
    PR["Presenter / editor / admin<br/>(/app/...)"]
  end
  RP["Reverse proxy (optional)<br/>TLS, SSE pass-through"]
  subgraph Plenum["plenum serve (single Go process, sandboxed)"]
    WEB["Embedded SPA<br/>internal/webui"]
    MW["Middleware<br/>headers · observe · authenticate"]
    H["Handlers<br/>auth · content · live · admin · metrics"]
    subgraph LIVE["Live engine (internal/live)"]
      R1["Room A<br/>(state + answers in memory)"]
      R2["Room B"]
      BW["Batch writer<br/>(write-behind, 200 ms)"]
    end
    SL["slides: validate · aggregate · generate · themes"]
    AU["audit (hash chain)"]
    EX["export CSV/XLSX"]
  end
  DB[("SQLite (WAL) / PostgreSQL / MariaDB")]
  FS[("data_dir<br/>assets/, tmp/, secret.key")]
  IDP["OIDC IdP"]

  P & S & PR --> RP --> MW
  MW --> WEB
  MW --> H
  H --> LIVE
  H --> SL
  H --> AU
  H --> EX
  R1 & R2 -- "SSE snapshots every<br/>broadcast_interval" --> MW
  BW --> DB
  H --> DB
  AU --> DB
  H --> FS
  H <--> IDP
```

Key design decisions (they follow REQUIREMENTS **TE-7**, **TE-8** and **TE-9**):

- **Single source of truth.** Each running session has exactly one `live.Room` in memory. A participant who joins at any moment receives the current full state.
- **Aggregate on the server, broadcast at a fixed cadence.** Votes change memory immediately. Snapshots are coalesced and sent every `live.broadcast_interval` (default 250 ms), never once per vote.
- **Full, idempotent snapshots.** A lost message or a reconnect heals itself with the next snapshot. There are no deltas to replay.
- **Write-behind persistence.** Votes are batched into one transaction per 200 ms, which absorbs the "everyone votes at once" peak.
- **SSE first, polling as fallback.** The client is light, needs no WebSocket upgrade, and works through strict proxies.
- **One static binary.** The UI is embedded with `go:embed`. The binary is built with `CGO_ENABLED=0` and uses pure-Go SQLite (`modernc.org/sqlite`).

## 2. Repository layout

| Path | Contents |
|---|---|
| `cmd/plenum/` | The CLI and server entry point (`main.go`) |
| `cmd/plenum-loadtest/` | Load generator that simulates thousands of phones |
| `internal/config/` | YAML config: defaults, `${ENV}` expansion, `*_file` secrets, validation |
| `internal/store/` | `database/sql` persistence, dialect layer, migrations |
| `internal/auth/` | argon2id, tokens, TOTP and sealing, OIDC, RBAC |
| `internal/audit/` | Hash-chained audit logger and verifier |
| `internal/live/` | Engine, Room, batch writer |
| `internal/slides/` | Slide types and validation, payload validation, aggregation, themes, templates, generators, deck format, profanity filter |
| `internal/export/` | CSV and XLSX export |
| `internal/server/` | HTTP routes, middleware, handlers, rate limiter, metrics |
| `internal/webui/` | `go:embed` of the built SPA (`dist/`) |
| `internal/hardening/` | Landlock, seccomp, capabilities, privilege drop |
| `internal/version/` | Version, commit and date set with `-ldflags` |
| `web/` | Svelte 5 + Vite source (`src/`), unit tests (Vitest) |
| `config/` | Sample configs: dev, SQLite, PostgreSQL, MariaDB, OIDC, Docker, production |
| `deploy/` | systemd, AppArmor, SELinux, seccomp, Docker Compose, Kubernetes, nginx |
| `examples/` | Example decks, generator inputs, branding, API scripts |
| `assets/` | Logo and favicon sources |
| `scripts/coverage.sh` | Enforces the 90 % coverage floor |
| `docs/` | This documentation set |

## 3. Components

### 3.1 `cmd/plenum` CLI

```
plenum serve | migrate | user create | user list | user set-role | user reset-mfa
       import | audit verify | config check | version        [-config file]
```

- **Config path.** `-config`, then `$PLENUM_CONFIG`, then `./plenum.yaml`, then built-in defaults.
- **`serve`** runs these steps in order:
  1. load the config
  2. open the store and auto-migrate
  3. create `data_dir`/`tmp`
  4. `server.New` (seed themes, bootstrap admin, OIDC discovery)
  5. **bind the listener**
  6. `hardening.Apply`
  7. `Serve` until SIGINT or SIGTERM, then shut down gracefully (`shutdown_timeout`) and flush the live engine
- **`user create`** reads the password from stdin. An empty password creates an SSO-only user.
- **`user set-role` and `user reset-mfa`** revoke the user's sessions. All three user commands write audit entries with the actor `cli:$USER`.
- **`import`** parses YAML or JSON decks with the same validator the API uses.

### 3.2 `internal/config`

- Every option has a secure default in `config.Default()`.
- `Load` expands `${VAR}` references and decodes with `KnownFields(true)`, so typos are errors. The config file may be at most 1 MiB.
- It resolves `*_file` secrets, refusing files that are group- or world-readable, then runs `Validate`. `Validate` checks ranges, CIDRs, roles, colours, and that at least one login method is enabled.
- The sections are `server`, `database`, `storage`, `auth` (`mfa`, `oidc`, `bootstrap`), `live`, `branding`, `monitoring`, `audit`, `logging`, `hardening` and `limits`. The full reference is in CONFIG.md.

### 3.3 `internal/store`

- **Drivers:** `modernc.org/sqlite` (pure Go), `jackc/pgx/v5` and `go-sql-driver/mysql`. `mariadb` is accepted as an alias for `mysql`.
- **Dialect layer:**
  - SQL is written once with `?` placeholders. `Store.q` rewrites them to `$1…$n` for PostgreSQL.
  - DDL uses the tokens `{{TEXT}}`, `{{SERIAL}}` and `{{ENGINE}}`. `render` maps them to `TEXT`, `MEDIUMTEXT`, `BIGSERIAL`, `AUTO_INCREMENT` or `INTEGER PRIMARY KEY AUTOINCREMENT`, plus InnoDB and utf8mb4 for MariaDB.
  - Uniqueness violations are mapped to `ErrConflict` and missing rows to `ErrNotFound`.
- **SQLite:** WAL; `busy_timeout(5000)` and `foreign_keys(1)` are added to the DSN so that **every** pooled connection gets them; at most 4 connections (one writer, concurrent readers).
- **MariaDB:** `charset=utf8mb4` and `multiStatements=false` are added to the DSN unless it already sets them.
- **Migrations:**
  - An ordered list of SQL scripts (`migrate.go`). Each script is applied in its own transaction and recorded in `schema_migrations`.
  - Applied migrations are never edited; changes are appended as new scripts.
  - They run on start-up when `auto_migrate` is true, or with `plenum migrate`.
  - The overview reports `schema` and `latest_schema`.
- **IDs and time:** IDs are 96-bit random hex (`NewID`). Timestamps are Unix milliseconds (`Now`).

### 3.4 `internal/auth`

- Password hashing and policy (argon2id).
- Random tokens, stored as SHA-256 hashes.
- TOTP (RFC 6238) with an AES-256-GCM `Sealer` for secrets, and recovery codes.
- OIDC: discovery, PKCE S256, nonce, claim extraction, MFA detection from `amr`/`acr`, and role mapping.
- RBAC: three roles (`admin`, `presenter`, `auditor`) mapped to eight permissions (`rbac.go`).

Details are in [SECURITY.md §3](SECURITY.md#3-application-security).

### 3.5 `internal/audit`

- `Logger.Record` serialises writes under a mutex.
- The chain head is loaded lazily from the database.
- Each entry stores `prev_hash` and `hash = SHA-256(prev ‖ length-prefixed fields)`.
- Writes use a context detached from the request.
- Entries are optionally also written to the log as `audit` lines.
- `Verify` walks the chain in pages of 1000 from the oldest retained entry.

### 3.6 `internal/live` (real-time engine)

```mermaid
classDiagram
  class Engine {
    rooms map[sessionID]*Room
    streams map[ip]int
    writer *batchWriter
    filter *slides.Filter
    Start() Room() RoomByCode() End()
    ReloadPresentation() ExpireStale()
    AcquireStream(ip) ReleaseStream(ip)
  }
  class Room {
    state State
    slides, cfgs
    answers[slide][participant][]answer
    questions, voted, reactions
    subs set~Subscriber~
    resultsCache[slide]
    dirtyResults, dirtyAudience
    Join() Submit() AskQuestion() Upvote() React() Apply()
    Subscribe() Unsubscribe()
    AudienceSnapshot() PresenterSnapshot()
  }
  class batchWriter {
    pending []op
    enqueue(op) flush()
  }
  class Subscriber {
    C chan []byte (cap 16)
    presenter bool
  }
  Engine "1" o-- "*" Room
  Engine "1" *-- "1" batchWriter
  Room "1" o-- "*" Subscriber
```

**The Room is the single source of truth.** A room holds:

- the presenter-controlled `State`: `slide_index`, `revealed`, `locked`, `show_correct`, `slide_started_at`, `blank`, `show_join`, `version`
- the slides and their parsed configs
- every answer, the participants' nicknames and count, the Q&A questions and votes, and the reaction counters

How rooms are created and kept up to date:

- **Loading.** Rooms are loaded lazily on the first access by session ID or join code. The writer is flushed first, then the state, participants, responses and questions are rebuilt from the database (`loadRoom`). A restarted server therefore picks up running sessions without losing their state. Corrupt response rows are skipped, so a bad row never crashes a room.
- **Presenter edits.** Editing a presentation calls `ReloadPresentation`, so running sessions see the change immediately.

**Write-behind batch writer** (`writer.go`):

- `Submit` updates memory, then **enqueues** an insert, a delete (when an answer is changed) or a clear (on reset).
- The writer flushes every 200 ms, or immediately once 2000 operations are pending. It writes in **one transaction**, preserving order.
- If a batch fails, it is retried one operation at a time, so one bad row cannot drop the others. Failures are counted in `plenum_db_flush_errors_total`.
- Presenter state changes (`Apply`) are written synchronously with a version guard (`saveMu`, `savedVersion`). Joins, questions and upvotes are also written synchronously, because they need unique-constraint checks.

**Coalesced snapshot broadcast** (`Room.loop`):

- A mutation sets `dirtyResults` and/or `dirtyAudience` and sends a non-blocking `kick`. On the next tick of `live.broadcast_interval`, `broadcastNow` runs if anything is pending.
- `broadcastNow` builds **one** audience snapshot and **one** presenter snapshot. Each is marshalled once into an SSE frame (`event: snapshot`), and the same bytes go to every subscriber of that kind.
- Thousands of votes within one interval therefore cost one aggregation and one marshal per snapshot kind.
- Presenter controls (`Apply`) call `broadcastNow` immediately, so slide changes are not delayed by a tick.
- Aggregated results are cached per slide (`resultsCache`), and the cache entry is invalidated by a submit to that slide.
- A heartbeat comment (`: ping`) is sent every `live.heartbeat_interval` (20 s) to keep proxies from closing idle streams.
- If a subscriber's buffer is full, the frame is **dropped** for that subscriber and counted (`plenum_dropped_messages_total`). The next full snapshot heals the gap, so one slow phone never blocks the room.

**Audience and presenter filtering.**

| Field | Audience snapshot | Presenter snapshot |
|---|---|---|
| Current slide config | `PublicConfig`: notes removed; quiz `correct` flags removed until `show_correct` | Full, including `notes` |
| Results | Only if `show_results_to_audience` and the results are visible (revealed, or `hide_results_until_reveal`/`results_visibility: on_reveal` not set), or a correct answer or leaderboard is shown | Always (`results_all`) |
| Q&A | `approved` and `answered` questions only | All questions, including `pending` and `hidden` |
| Other | status, code, title, theme, settings, locked, deadline, `server_time`, `version` | Also `state`, participants, online count, reactions, slide strip with response counts, leaderboard |

When results are hidden from the audience, the audience snapshot is not
rebuilt on every vote, because `dirtyAudience` is only set when the audience
can see results. A participant's own answers come from `/me`, which redacts
quiz scoring until the answer is revealed.

**SSE and polling fallback.**

- `GET /api/v1/join/{code}/stream` (audience) and `GET /api/v1/sessions/{id}/stream` (presenter and big screen) send `retry: 2000` and then an initial full snapshot on subscribe.
- After that they stream frames with a 15 s write deadline per frame.
- `GET /api/v1/join/{code}/state` returns the same audience snapshot as JSON, for polling.
- Streams are counted per client IP (`max_streams_per_ip`).

**Reconnection** (client, `web/src/lib/stream.ts`, `pages/Participant.svelte`):

```mermaid
stateDiagram-v2
  [*] --> connecting
  connecting --> live: snapshot received
  live --> reconnecting: EventSource error
  reconnecting --> live: snapshot
  reconnecting --> reconnecting: backoff 0.5 s·2^n (≤10 s, ±40 % jitter)
  reconnecting --> polling: 3 failures (participant view)
  polling --> polling: GET /state every 2.5 s (8 s when hidden)
  polling --> connecting: retry SSE every 30 s / browser "online"
  live --> [*]: status=ended / 404 / 410
```

- The participant token is kept in `localStorage` and in a cookie. Joining again with the token returns the same identity, so earlier votes are kept (**TE-8**).
- Answers that fail with a network error go into an **offline queue** in `localStorage`. The queue is flushed on reconnect or on the browser's `online` event, and then `/me` restores the confirmed answers.
- The presenter and big-screen views use the same backoff but have no polling URL.

### 3.7 `internal/slides`

| Area | Files | Responsibility |
|---|---|---|
| Types and validation | `types.go` | Ten slide types: `multiple_choice`, `word_cloud`, `open_ended`, `scales`, `ranking`, `qa`, `quiz`, `leaderboard`, `form`, `content`. `Parse`/`Normalize` validate configs with `DisallowUnknownFields`, defaults, allow-lists, limits and `SafeURL`. `PublicConfig` produces the audience view of a config. |
| Payloads and aggregation | `results.go` | `ValidatePayload` checks each answer against its slide config. `ScoreQuiz` scores quizzes (points and optional speed bonus). `Aggregate` produces deterministic results per type: counts and percentages, word frequencies, averages and distributions, Borda-style ranking scores, form tallies. `Leaderboard` ranks quiz players. `CleanText` normalises text. |
| Themes | `themes.go` | 25 built-in themes, seeded as `builtin-<key>` and refreshed on upgrade. `ValidateTheme` uses allow-lists so theme values are safe as CSS variables. |
| Templates | `deck.go`, `templates/*.yaml` | Seven embedded ready-made decks (icebreaker, retrospective, all-hands, classroom quiz, workshop kickoff, training feedback, remote meeting). |
| Deck format | `deck.go` | Portable YAML/JSON import and export (`ParseDeck`, `MarshalYAML`) and presentation settings. |
| Generators | `generate.go` | Deterministic heuristics, with no AI or network access. `ParseOutline` and `FromOutline` turn Markdown or plain text into slides in `mixed`, `quiz` or `poll` mode. `ParsePPTX` extracts text from PowerPoint files, with zip-bomb limits. `ParseConversation`, `Keywords`, `Summarize` and `FromConversation` turn transcripts or session answers into a summary deck. LLM-backed generation is on the roadmap. |
| Moderation | `filter.go` | A whole-word, case-insensitive profanity mask. |

### 3.8 `internal/export`

- CSV gives either one row per answer or a per-option summary (`kind=summary`).
- XLSX is a minimal OOXML file written with `archive/zip`: a summary sheet plus answer rows.
- Every cell goes through `SafeCell`, which neutralises formulas.
- Participants appear only as pseudonyms (`P-xxxxxx`).

### 3.9 `internal/server`

Routes are registered in `routes.go`. These are the groups:

| Group | Routes (prefix `/api/v1` unless noted) | Guard |
|---|---|---|
| Health | `/healthz`, `/readyz` (DB ping), `/info` | public |
| Monitoring | `/metrics` (Prometheus text), `/admin/overview` | monitoring token or `system:read` |
| Auth | `auth/login`, `logout`, `me`, `mfa/{verify,setup,enable,disable}`, `password`, `oidc/{login,callback}` | mixed |
| Content | `presentations` CRUD, `import`, `duplicate`, `export`, `slides` CRUD and `order`, `templates`, `generate/{outline,pptx,conversation}`, `themes`, `assets` | `presentation:own` or `theme:own` plus an owner check |
| Live (presenter) | `presentations/{id}/sessions`, `sessions` list and get, `control`, `end`, `stream`, `results`, `export`, `to-slides` | owner, `results:all` or `presentation:all` |
| Audience | `join/{code}`, `stream`, `state`, `me`, `deck`, `answer`, `questions`, `questions/{qid}/upvote`, `react`, `nickname` | participant token |
| Admin | `admin/users` CRUD, `reset-mfa`, `admin/audit`, `admin/audit/verify` | `user:manage` or `audit:read` |
| SPA | `/` (any other path) | public; falls back to `index.html` for client-side routes |

Middleware runs outermost first:

```
securityHeaders → observe → authenticate → recordPattern → ServeMux → requireAuth(perm) / requireLogin / requireMonitoring → handler
```

- `observe` assigns the request ID, recovers panics, records metrics (labelled by **route pattern**, to bound cardinality) and writes the debug access log.
- `authenticate` resolves the session cookie into a `Principal`.
- The rate limiters are in-memory token buckets (`ratelimit.go`). Background maintenance runs every 5 minutes: session purge, stale-room expiry, result and audit retention, and limiter garbage collection.

### 3.10 `internal/webui`

`//go:embed all:dist` embeds the build output. `FS()` returns `nil` if the UI
has not been built; the server then still runs, API-only, and shows a "run
`make web`" hint. Hashed `/assets/*` files are served as immutable;
`index.html` is served `no-cache`.

### 3.11 `internal/hardening`

Applied after the listener is bound. The steps are, in order: privilege drop,
`no_new_privs`, capabilities, Landlock and a seccomp deny-list. On non-Linux
systems this is a no-op. See [SECURITY.md §2.1](SECURITY.md#21-in-process-hardening-internalhardening).

## 4. Request lifecycle

```mermaid
sequenceDiagram
  autonumber
  participant B as Browser
  participant RP as Reverse proxy
  participant SH as securityHeaders
  participant OB as observe
  participant AU as authenticate
  participant MX as ServeMux + requireAuth
  participant H as Handler
  participant DB as Store
  B->>RP: HTTPS request (cookie, X-CSRF-Token)
  RP->>SH: HTTP + X-Forwarded-For
  SH->>OB: CSP, HSTS, nosniff ... set
  OB->>AU: request ID, panic guard, timer
  AU->>DB: user_sessions by SHA-256(cookie)
  AU->>DB: users by id (disabled? role?)
  AU->>MX: Principal in context
  MX->>MX: login? MFA done? CSRF ok? permission? API rate limit?
  MX->>H: call
  H->>H: decode (JSON only, size limit, unknown fields rejected)
  H->>DB: parameterised SQL / owner check (404 if foreign)
  H-->>B: JSON (Cache-Control: no-store)
  OB->>OB: metrics by route pattern, debug access log
```

## 5. Live voting sequence

```mermaid
sequenceDiagram
  autonumber
  participant Ph as Phone
  participant H as handleAnswer
  participant R as Room (mutex)
  participant W as Batch writer
  participant L as Room loop (ticker)
  participant Sc as Big screen (SSE)
  participant DB as Database
  Ph->>H: POST /api/v1/join/{code}/answer (Bearer token)
  H->>R: RoomByCode (memory; DB on first use)
  H->>DB: participant by SHA-256(token)
  H->>H: submit rate limit (participant + IP)
  H->>R: Submit(slide, participant, payload)
  R->>R: active? locked? deadline? ValidatePayload, duplicate rules
  R->>R: add answer in memory, drop results cache, dirtyResults=true
  R->>W: enqueue INSERT (non-blocking)
  R->>L: kick (non-blocking)
  H-->>Ph: 200 {ok, answers} ("Your vote is registered")
  Note over L: on next tick (default 250 ms)
  L->>R: build presenter (+ audience if visible) snapshot once
  L-->>Sc: event: snapshot (full, idempotent)
  L-->>Ph: event: snapshot (only if results visible to audience)
  Note over W: every 200 ms or 2000 ops
  W->>DB: one transaction with all pending ops
```

## 6. State and persistence model

The tables are defined in `internal/store/migrate.go` (migration 1):

```mermaid
erDiagram
  users ||--o{ user_sessions : has
  users ||--o{ presentations : owns
  users ||--o{ assets : owns
  presentations ||--o{ slides : contains
  presentations ||--o{ live_sessions : "runs as"
  live_sessions ||--o{ participants : has
  live_sessions ||--o{ responses : collects
  live_sessions ||--o{ questions : collects
  questions ||--o{ question_votes : has
  themes ||..o{ presentations : "theme_id"
```

| Table | Purpose | Notable columns |
|---|---|---|
| `users` | Staff accounts | `email` (unique), `role`, `password_hash` (argon2id), `totp_secret` (sealed), `totp_enabled`, `recovery_codes` (hashes), `oidc_issuer`/`oidc_subject`, `disabled`, `failed_logins`, `locked_until` |
| `user_sessions` | Login sessions | `id_hash` (SHA-256 of the token, primary key), `csrf`, `mfa_passed`, `expires_at`, `last_seen`, `ip`, `user_agent` |
| `themes` | Built-in and custom themes | `owner_id` (empty = shared or built-in), `config` (validated JSON) |
| `presentations` | Decks | `owner_id`, `title`, `theme_id`, `settings` (JSON) |
| `slides` | Slides of a deck | `position`, `type`, `config` (normalised JSON) |
| `assets` | Uploaded images and fonts (metadata) | `kind`, `mime` (sniffed), `size`, `sha256`; the bytes are in `data_dir/assets/<id>` |
| `live_sessions` | Runs of a presentation | `code`, `status` (`active`/`ended`), `state` (JSON `live.State`), `started_at`, `ended_at` |
| `participants` | Anonymous audience members | `token_hash` (unique), `nickname`; **no IP or user agent** |
| `responses` | Answers | `slide_id`, `participant_id`, `payload` (JSON), `created_at` |
| `questions` | Q&A | `body`, `status` (`pending`/`approved`/`answered`/`hidden`), `upvotes`, `answered_at` |
| `question_votes` | Upvote deduplication | primary key `(question_id, participant_id)` |
| `audit_log` | Audit trail | serial `id`, `ts`, actor, action, target, `ip`, `outcome`, `details`, `prev_hash`, `hash` |
| `schema_migrations` | Applied migrations | `version`, `applied_at` |

Where state lives:

| State | Authoritative copy | Persisted |
|---|---|---|
| Presenter state (slide, reveal, lock …) | Room memory | Synchronously on each control (`SaveLiveState`, version-guarded) |
| Answers | Room memory | Asynchronously by the batch writer (≤ 200 ms) |
| Participants, questions, upvotes | DB and room memory | Synchronously |
| Reactions | Room memory only | No (transient counters, cleared after each broadcast) |
| Login sessions, users, content | DB | Synchronously |
| Rate-limit buckets, TOTP replay steps, stream counts | Process memory | No |

**Lifecycle and retention.** Sessions are ended explicitly, or after
`live.session_expiry` (default 72 h). Ended sessions are deleted after
`live.results_retention`. Audit entries are deleted after `audit.retention`.
These jobs run every 5 minutes.

## 7. Concurrency model

| Lock / goroutine | Protects / does |
|---|---|
| `net/http` goroutine per request | Every handler; each SSE stream holds its goroutine until the client disconnects |
| `Engine.mu` | The room map and per-IP stream counts. Held briefly; never held while doing DB I/O for a room load. |
| `Room.mu` (RWMutex) | All room state. `Submit` and `Apply` take the write lock. Snapshot building takes the lock and marshals the JSON while holding it, which is a short critical section. `send` holds the read lock while doing non-blocking channel sends. |
| `Room.saveMu` | Orders persistence of presenter state; `savedVersion` prevents writing an older state over a newer one. |
| Room loop goroutine (one per room) | Ticker for broadcasts, heartbeat, and `kick` coalescing; closes subscriber channels on stop. |
| Batch writer goroutine (one per engine) | `mu` guards the pending slice. `flushMu` serialises flushes, which are also called by room load, end and export to read their own writes. |
| `audit.Logger.mu` | Keeps the hash chain linear within the process. |
| `limiter.mu`, `Server.totpMu`, `Server.oidcMu` | Rate buckets, TOTP replay map, lazy OIDC provider. |

Rules:

- No lock is held across network writes to clients. Channel sends never block.
- DB I/O for answers is outside the room lock (via the writer).
- Joins and questions write to the DB first, then update memory under the lock.

The engine is covered by `-race` tests in `internal/live/concurrency_test.go`:

- join and vote storms with exact tallies
- the session ending during voting
- races between presenter controls
- subscriber churn with slow clients
- races between concurrent room loads
- order-independent results

## 8. Scalability and the load test

`cmd/plenum-loadtest` simulates the peak from **TE-7**:

- Every client joins over a ramp and opens an SSE stream.
- Each client votes the moment its stream shows a new interactive question.
- The tool reports join latency, time to first snapshot, vote latency, reaction time (from slide change to accepted vote) and errors.
- Clients send distinct `X-Forwarded-For` addresses (`10.x.y.z`), so the test needs the loopback in `server.trusted_proxies`. Without it, every client shares one per-IP rate-limit bucket.

```sh
make loadtest
./bin/plenum-loadtest -url http://127.0.0.1:8080 -code 123456 -clients 2000 -ramp 8s
```

**Measured result** (single process, SQLite in WAL mode):

| Metric | Result |
|---|---|
| Simulated phones | 2,000, joining over 8 s |
| Questions | 3 |
| Votes accepted | **6,000**, with **0 errors** and **exact tallies** |
| Vote request latency p99 | **5 ms** |
| First snapshot latency p99 | **1 ms** |
| Resident memory | **~135 MB** RSS |

Why it scales:

- A vote is O(1) work in memory plus a queued insert.
- Aggregation happens once per tick per room, not once per vote.
- Fan-out reuses one marshalled frame.
- The database sees about 5 transactions per second instead of thousands of single-row inserts.

Each SSE connection costs one goroutine and one file descriptor, which is why
`LimitNOFILE=65536` is set in the systemd unit. `/metrics` exposes the live
gauges and counters: rooms, participants, subscribers, votes, broadcasts,
dropped messages and flush errors.

## 9. Frontend architecture

| Area | Implementation (`web/src`) |
|---|---|
| Framework | Svelte 5 (runes: `$state`, `$derived`, `$effect`) + TypeScript, built by Vite |
| Router | `lib/router.svelte.ts`: a minimal History-API router with `:param` matching. `App.svelte` holds the route table. Short links such as `/123456` map to the participant view. Routes that need login redirect to `/login?next=…` until the session is fully authenticated (MFA included). |
| Pages | `Home` (enter code), `Participant` (`/j/:code`), `Login`, `Dashboard`, `Editor`, `Presenter`, `Screen` (big screen), `Results`, `Sessions`, `Themes`, `Admin`, `Account`, `NotFound` |
| Components | `SlideView` (renders any slide and its results), `SlideEditor`, `QRCode`, `Countdown`, `Modal`, `Toasts`, `LangPicker`, `AppShell` |
| Charts | `components/charts`: `BarChart`, `DonutChart`, `DotsChart`, `WordCloud`, `RankingChart`, `ScaleChart`, `TextWall`, `QAList`, `Leaderboard`, `FormResults`, `AnimatedNumber` (results animate, **DP-3**) |
| Voting UI | `components/vote`: `VoteChoice`, `VoteWords`, `VoteText`, `VoteScales`, `VoteRanking`, `VoteForm`, `VoteQA` |
| Data | `lib/api.ts` is a fetch wrapper: JSON, `X-CSRF-Token` for staff calls, `Bearer` participant token, typed `ApiError`, `withRetry` with exponential backoff and jitter. `lib/stream.ts` handles SSE, reconnect and polling. `lib/session.svelte.ts` holds the logged-in user and CSRF token. |
| i18n | `lib/i18n.svelte.ts` with dictionaries in `locales/{en,sv,nb,da,fi}.ts` (**I18N-1**). The language is chosen from `localStorage`, then `navigator.languages` (`no`/`nn` → `nb`), then English. A presentation's `settings.language` sets the participants' language unless they chose one themselves. `locales.test.ts` checks that every language has every key. |
| Theming | `lib/theme.ts` maps a validated theme to CSS custom properties (`--t-bg`, `--t-text`, `--t-primary`, `--t-accent`, `--t-card`, `--t-radius`, `--t-font-heading`/`--t-font-body`, palette `--c0…`). Custom fonts are loaded from uploaded assets. `SlideView` sets `container-type: size` and sizes text and spacing in **container-query units** (`cqh`, `cqw`), so one slide renders identically as an editor thumbnail, a presenter preview, a phone or a projector. |
| Code-splitting | Only `Home` and `Participant` are bundled eagerly. Every presenter and admin page is loaded with a dynamic `import()`, so phones download only the small participant bundle (**TE-8**: a light client). In the current build, the entry chunk is about 215 KB minified (about 70 KB gzip) and the presenter pages are separate chunks. |
| Accessibility and motion | Large tap targets and one thing per screen (**DP-1**). A reduce-motion preference is stored locally (`plenum.reduceMotion`). |

## 10. Build and embedding

```mermaid
flowchart LR
  A["web/ (Svelte + TS)"] -- "make web<br/>npm ci && vite build" --> B["internal/webui/dist/"]
  B -- "go:embed all:dist" --> C["make server<br/>CGO_ENABLED=0 go build -trimpath<br/>-ldflags version/commit/date"]
  C --> D["bin/plenum (static)"]
  D --> E["Dockerfile: distroless/static:nonroot"]
  D --> F["make release: linux/darwin × amd64/arm64"]
```

- `make build` builds the web UI, the server and the load test. `make dev` runs the backend plus the Vite dev server (port 5173), which proxies `/api` to `:8080`.
- `make check` runs `gofmt`, `vet`, `-race` tests, the coverage floor (`scripts/coverage.sh`, 90 %) and the web tests (Vitest plus `svelte-check`).
- The Vite build sets `assetsInlineLimit: 0`, so every asset is a file and the CSP stays strict.

## 11. Current limitations

- **Single instance.**
  - Rooms, the rate-limit buckets, per-IP stream counts, TOTP replay state and the audit chain head all live in one process.
  - Two replicas would each load their own copy of a room and fork the audit chain. The Kubernetes manifest therefore uses `replicas: 1` and the `Recreate` strategy.
  - Horizontal scaling (room ownership, a shared pub/sub bus for snapshot fan-out, sticky routing by join code) is on [ROADMAP.md](ROADMAP.md).
- **Vertical limits.** Capacity is bounded by file descriptors, memory and CPU on one host. Each open stream costs one goroutine and one file descriptor.
- **Durability window.** Up to one batch interval (200 ms) of answers can be lost on a hard crash. A graceful shutdown flushes them.
- **No WebSockets.** Upstream messages are ordinary HTTP POSTs. This is deliberate, because it keeps the client simple and proxy-friendly.
- **Heuristic generators.** Outline, PPTX and conversation generation are deterministic; pluggable LLMs are on the roadmap.
- **Not implemented** (see [ROADMAP.md](ROADMAP.md)): shared or team presentations, uploaded video (https links only), PowerPoint, Teams or Zoom add-ins, and analytics across sessions beyond per-session results.
