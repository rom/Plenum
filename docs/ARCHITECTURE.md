# Architecture

Plenum is a single statically linked Go binary. The binary embeds the Svelte web app, the example templates and the database migrations. It needs a SQL database (SQLite, PostgreSQL or MariaDB/MySQL) and nothing else.

## Components

```mermaid
flowchart LR
  subgraph Clients
    P[Participant phone<br/>Svelte, EventSource]
    C[Presenter console]
    S[Big screen]
    E[Editor / Admin]
  end
  subgraph plenum[plenum binary]
    MW[HTTP middleware<br/>headers, CSP, rate limit,<br/>request id, metrics, recover]
    PA[Participant API<br/>join / respond / Q&A]
    OA[Operator API<br/>RBAC, MFA, OIDC, CSRF]
    LV[live.Manager<br/>one Session per presentation]
    TK((broadcast ticker<br/>250 ms))
    WR[batched writer]
    ST[store<br/>SQL dialects]
    HD[harden<br/>Landlock, seccomp, caps]
  end
  DB[(SQLite / PostgreSQL / MariaDB)]
  IDP[OIDC IdP]

  P -- POST answers --> MW --> PA --> LV
  P -- SSE snapshots --- MW
  C -- controls --> MW --> OA --> LV
  S -- SSE presenter frames --- MW
  E --> OA --> ST
  LV --> TK
  LV --> WR --> ST --> DB
  OA -. login .-> IDP
```

## Package map

| Package | Responsibility |
|---|---|
| `cmd/plenum` | `main`: calls `app.Main` |
| `internal/app` | Command line, wiring (`Build`), serving and graceful shutdown (`Serve`), bootstrap admin, systemd `sd_notify` |
| `internal/config` | YAML loading, defaults, `${ENV}` expansion, `*_file` secrets, validation |
| `internal/server` | HTTP routes and middleware, participant and operator handlers, SSE, static app serving |
| `internal/live` | Realtime engine: sessions, presenter state, tallies, snapshots, batched persistence |
| `internal/store` | SQL persistence for three dialects, migrations, batch operations |
| `internal/model` | Domain types, validation and normalisation, answer validation |
| `internal/auth` | Argon2id passwords, TOTP, RBAC, HMAC token signer, OIDC relying party |
| `internal/moderation` | Multilingual profanity filter |
| `internal/textutil` | Sanitising untrusted text (invisible and bidi characters, whitespace, length) |
| `internal/ratelimit` | Sharded token buckets with bounded memory |
| `internal/export` | CSV and a dependency-free XLSX writer, result sheets |
| `internal/convert` | PPTX and outline parsing, question suggestion, theme extraction, recaps |
| `internal/theme` | 22 colour themes, WCAG contrast checks, CSS generation |
| `internal/qrcode` | SVG QR codes |
| `internal/metrics` | Minimal Prometheus registry |
| `internal/harden` | Linux sandbox (no_new_privs, capabilities, Landlock, seccomp); no-op elsewhere |
| `examples` | Embedded example presentations, which double as templates |
| `web` | Svelte 5 + Vite single page app; `web/dist` is embedded by `web/embed.go` |

## The live session: a single source of truth

Every running presentation has exactly one in-memory `live.Session`, created by `live.Manager.Get`. Concurrent loads of the same presentation share one load call. A session holds:

* the presentation (slides and settings), swapped in place when the editor saves;
* the presenter `State`: `active`, `slide_index`, `results_visible`, `locked`, `revealed`, per-slide `rounds`, hidden words, quiz timer;
* per-slide data for the **current round**: responses keyed by participant, text entries, entry counts per participant;
* participants, Q&A questions and their votes, and the reaction counters since the last frame;
* the subscribers (open SSE streams), each tagged *participant* or *presenter*.

All mutations take the session mutex. They validate the input, enqueue the database write, and only then update memory. When the write queue is full, the answer is refused with `busy` and memory is not changed, so the client's retry is safe. Because the server owns the state, a participant who joins or reconnects mid-presentation immediately sees the current question in the first frame.

### Snapshot broadcasting

```mermaid
sequenceDiagram
  participant Phones as 2000 phones
  participant API as respond handler
  participant S as Session
  participant T as Ticker (250 ms)
  participant Big as Big screen
  Phones->>API: POST respond (burst)
  API->>S: Respond() → version++
  Note over S: tallies are updated in memory
  T->>S: tick(): version changed?
  S->>S: encode ParticipantFrame once,<br/>encode PresenterFrame once
  S-->>Phones: same bytes to every subscriber
  S-->>Big: presenter bytes
```

* A single manager goroutine ticks every `broadcast_interval` (250 ms).
* For each session whose `version` changed, it serialises **one** frame per audience and hands the same byte slice to every subscriber.
* A thousand votes in one second therefore cost about four encodes, not a thousand pushes.
* Each subscriber has a one-slot channel. If a slow client has not consumed the previous frame, that frame is replaced, so the client always gets the newest state and the server never buffers without limit. Skipped frames are counted in `plenum_live_dropped_frames_total`.
* Frames are complete snapshots rather than deltas. Clients never need to reconcile missed updates.
* Heartbeat `ping` frames go out every 20 s when nothing else is pending.
* Quiz deadlines are evaluated in `tick` (`autoReveal`), so the reveal happens on time even when nobody votes.

### Batched persistence

```mermaid
flowchart LR
  R[Respond / Ask / Vote / Moderate] -- enqueue non-blocking --> Q[[channel, 65536]]
  Q --> W[writer goroutine]
  W -- every 500 ms or 1000 ops --> TX[(one transaction)]
  TX -- failure --> RETRY[retry each op in its own tx]
```

* `store.Op` values (`PutResponse`, `PutEntry`, `PutParticipant`, `PutQuestion`, `DeleteQuestion`, `SetVote`) are upserts. Replaying them is idempotent.
* A failing batch is retried op by op, so one bad row cannot lose the whole batch.
* Presenter `State` is saved separately every `persist_interval` (2 s), and on shutdown.
* On graceful shutdown, `Manager.Close()` stops the ticker, saves all states and drains the queue.
* If the process crashes, at most about 0.5 s of answers can be lost. This is an accepted trade-off for burst throughput.

### Restart recovery

When a session is loaded, `live_state` gives the presenter position and rounds. `LoadResults` then rebuilds participants, current-round responses and entries, questions and votes. Phones reconnect automatically (EventSource retry, plus jittered backoff in the client) and re-join with their stored token, so their earlier answers are recognised.

Sessions with no subscribers are unloaded after `idle_unload_after` (6 h).

## Why Server-Sent Events, not WebSockets

* **Traffic is mostly one-way.** The server pushes snapshots; participants send rare, small answers. Answers use plain `POST`, which is idempotent per participant, retried by the client, and easy to rate-limit and observe.
* **It works through proxies.** SSE is ordinary HTTP. It passes corporate proxies, school filters and load balancers that break WebSocket upgrades, and it multiplexes over HTTP/2.
* **Reconnection is built in.** `EventSource` reconnects automatically, which matters on conference Wi-Fi.
* **The client stays light.** There is no socket library or protocol framing. The frame is the state.

A WebSocket transport is on the [roadmap](ROADMAP.md) for environments that need it. The snapshot model works the same over either transport.

## Persistence model

Every timestamp is a `BIGINT` of Unix milliseconds. Documents are stored as JSON text. This keeps the schema identical across databases.

| Table | Key | Contents |
|---|---|---|
| `schema_migrations` | – | Applied version |
| `users` | `id`; unique `email` | Role, Argon2id hash, TOTP secret and last step, MFA flag, OIDC subject, lockout counters |
| `auth_sessions` | `id` = SHA-256 of the cookie token | User, expiry, MFA passed, CSRF token, user agent |
| `presentations` | `id`; unique `code` | Owner, title, `doc` (settings + slides JSON), archived |
| `live_state` | `presentation_id` | Serialised presenter `State` |
| `responses` | (`presentation_id`, `slide_id`, `round`, `participant_id`) | Answer JSON, quiz score |
| `text_entries` | `id` | Word-cloud and open-text entries with moderation `status` |
| `participants` | (`presentation_id`, `id`) | Optional nickname. No IP address, user agent or other identifier. |
| `qa_questions`, `qa_votes` | `id`; (`question_id`, `participant_id`) | Q&A |
| `media` | `id` | Uploaded image bytes and MIME type |
| `audit_log` | `id`, indexed by `ts` | Append-only security events |

Reset creates a new **round** instead of deleting data, so results history is preserved and exports stay consistent.

### Multi-database dialects

`store/dialect.go` keeps the differences small and explicit:

* **Placeholders:** queries use `?`, which is rewritten to `$n` for PostgreSQL.
* **DDL type tokens:** `{KEY}`, `{DOC}`, `{BLOB}`, `{BOOL}` and similar map to the right type per database (for example `MEDIUMTEXT` and `LONGBLOB` on MySQL, plus a utf8mb4 table option).
* **Upserts:** `ON CONFLICT … DO UPDATE` on SQLite and PostgreSQL, `ON DUPLICATE KEY UPDATE` on MySQL. `insertIgnore` handles idempotent votes.
* **Unique violations** are detected portably (SQLite and MySQL error text, PostgreSQL code `23505`, MySQL `1062`).
* **SQLite** uses `modernc.org/sqlite` (pure Go), so the binary stays `CGO_ENABLED=0`. That is also a requirement for applying Landlock and capability changes to every thread (`syscall.AllThreadsSyscall`).

Migrations are versioned lists of statements, each applied in a transaction. A database newer than the binary is refused.

## Request pipeline

`middleware` (every request) → optional per-IP API rate limit → `ServeMux` route (Go 1.22 patterns) → `requireAuth` / `requirePerm` (session cookie, CSRF, MFA state, role permission) → handler → ownership check (`auth.CanOnPresentation`) → domain call → JSON response or `fail()` error mapping.

The participant routes use `withParticipant`: join code → presentation → session, followed by verification of the participant token.

## Startup and shutdown

1. Load and validate the configuration. Build the logger. Load or create `secret.key`.
2. Open the database and run migrations. Load templates. Create the live manager and the HTTP server.
3. Create the bootstrap admin if the user table is empty.
4. Bind the listener and load TLS.
5. **Apply the sandbox:** no_new_privs → drop capabilities → Landlock → seccomp. Nothing after this point needs new files outside the allowed paths, new privileges, or `execve`.
6. Serve. Notify systemd (`READY=1`). The retention job runs every `purge_interval`.
7. On SIGTERM: `STOPPING=1`, cancel the base context (this ends SSE streams), `http.Server.Shutdown`, close the live manager (flush), close the database.

## Scaling

A single node handles thousands of concurrent participants per presentation. The costs per tick are O(subscribers) channel sends of a shared byte slice, plus one tally per changed session. `cmd/plenum-loadtest` exercises this (see [TESTS.md](TESTS.md#load-testing)).

Current limits:

* **The live state lives in one process.** Run one instance, or pin each presentation to one instance with sticky routing by join code.
* **SQLite** serialises writes. The batched writer makes this fine for a single node, but use PostgreSQL or MariaDB for larger installations.

Horizontal scaling plan ([ROADMAP](ROADMAP.md)):

1. **Session ownership:** each presentation is owned by one node (a consistent hash on the presentation ID, or a lease row in the database). Other nodes proxy or redirect participant traffic for that code.
2. **Fan-out:** the owner publishes snapshot bytes to NATS or Redis pub/sub. Edge nodes hold the SSE connections and forward the latest frame (the same one-slot semantics).
3. **Shared limits:** rate limit buckets move to Redis, or stay node-local with sticky routing.
