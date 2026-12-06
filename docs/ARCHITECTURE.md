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
| `internal/config` | YAML loading, defaults, `${ENV}` expansion, `*_file` secrets, validation; the settings schema and the admin-settings overlay (`schema.go`, `source.go`) |
| `internal/server` | HTTP routes and middleware, participant and operator handlers, SSE, static app serving |
| `internal/live` | Realtime engine: sessions, presenter state, tallies, snapshots, batched persistence; the rehearsal sandbox and simulated audience (`rehearsal.go`, `simulate.go`, `simwords.go`) |
| `internal/store` | SQL persistence for three dialects, migrations, batch operations |
| `internal/model` | Domain types, validation and normalisation, answer validation |
| `internal/auth` | Argon2id passwords, TOTP, RBAC, HMAC token signer, OIDC relying party, SAML 2.0 service provider (metadata, AuthnRequest, strict response parsing and verification, assertion decryption) |
| `internal/auth/samltest` | Test-only in-process SAML IdP: certificates, metadata, signed/encrypted responses, mutation hooks for attack tests |
| `internal/scim` | SCIM 2.0 protocol pieces without I/O: filter and path parser/evaluator, schemas, ServiceProviderConfig, error format |
| `internal/mail` | E-mail: message rendering in five languages, SMTP and in-memory senders, a bounded background outbox |
| `internal/moderation` | Multilingual profanity filter |
| `internal/textutil` | Sanitising untrusted text (invisible and bidi characters, whitespace, length) |
| `internal/ratelimit` | Sharded token buckets with bounded memory |
| `internal/catalogue` | Content catalogue logic without I/O: question statistics (correct share, time, option distribution, discrimination index, flags, small-group suppression), the random draw (sampling, placing drawn slides into a deck), and the `plenum-catalogue` import/export format |
| `internal/analytics` | Analytics over time: assigns stored answers to sessions, aggregates sessions, rounds and cohorts, comparisons with deltas, trends, small-group suppression, comparison sheets and the report trend section |
| `internal/spread` | The spread of the answers to a question without I/O: five-number summary, mean and standard deviation, distributions, Wilson intervals of shares, agreement and consensus indices, small-group suppression; used by `internal/live` (presenter results), `internal/analytics` and the exports |
| `internal/export` | CSV and a dependency-free XLSX writer, result sheets; results reports (one layout engine drawing PDF and PowerPoint pages, plus Markdown) |
| `internal/pdf` | Small PDF 1.4 writer: vector shapes, standard Helvetica text (WinAnsi), PNG/JPEG images |
| `internal/wordgroup` | Deterministic merging of similar words (folding, plural stemming, typo distance), keyword themes for open text, and the key that groups identical open answers (`ReplyKey`) |
| `internal/ai` | Optional AI assistant (off by default): `Provider` interface with stdlib HTTP backends for Ollama, OpenAI-compatible chat completions and the Anthropic Messages API; client with failover, timeouts, size and concurrency limits; redaction and data wrapping of prompts; strict JSON output parsing and validation for question drafts, summaries and follow-ups |
| `internal/convert` | PPTX and outline parsing (speaker notes, pictures), question suggestion, theme extraction, recaps, question-file import (CSV, XLSX, Kahoot, Mentimeter), Plenum Markdown |
| `internal/theme` | 22 colour themes, WCAG contrast checks, CSS generation |
| `internal/qrcode` | SVG and PNG QR codes |
| `internal/integrations` | SSRF-safe downloader for "Present in Plenum"; manifest templating, packaging (Teams and Google Slides zips) and validation |
| `integrations` | Embedded sources of the PowerPoint add-in, Teams and Zoom apps and Google Slides add-on (`integrations/embed.go`); `cmd/plenum-integrations` builds the packages offline |
| `internal/metrics` | Minimal Prometheus registry |
| `internal/cluster/bus` | Scale-out bus: `Bus` interface over Redis, NATS and an in-memory hub (tests); signed message envelopes |
| `internal/redis` | Small stdlib Redis client (RESP2, pooling, TLS, AUTH/ACL, pub/sub with reconnect, scripts), reusable for shared rate limits; `redistest` is a fake server |
| `internal/nats` | Small stdlib NATS core client (publish/subscribe, reconnect, TLS, user/password or token); `natstest` is a fake server |
| `internal/auditchain` | Audit hash chain (canonical encoding, verification), signed export ZIP (JSONL, manifest, Ed25519 signature), key files |
| `internal/certreload` | Built-in TLS key pair that follows renewals of its files (mtime, size, inode; symlink swaps), keeping the served pair when a new one does not load |
| `internal/harden` | Linux sandbox (no_new_privs, capabilities, Landlock, seccomp); no-op elsewhere |
| `examples` | Embedded example presentations, which double as templates |
| `web` | Svelte 5 + Vite single page app; `web/dist` is embedded by `web/embed.go` |

## The live session: a single source of truth

Every running presentation has exactly one in-memory `live.Session`, created by `live.Manager.Get`. Concurrent loads of the same presentation share one load call. A session holds:

* the presentation (slides and settings), swapped in place when the editor saves;
* the presenter `State`: `active`, `slide_index`, `results_visible`, `locked`, `revealed`, per-slide `rounds`, hidden words, quiz timer, and the quiz team of each participant (team play);
* the presenter `State`: `active`, `slide_index`, `results_visible`, `locked`, `revealed`, per-slide `rounds`, hidden words, quiz timer, voting timer (`timer_*`: an absolute deadline, or the remaining time while paused);
* per-slide data for the **current round**: responses keyed by participant, text entries, entry counts per participant;
* participants, Q&A questions and their votes, and the reaction counters since the last frame (the running totals per slide are part of the persisted `State`, `state.reactions`);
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
* Countdown deadlines (`internal/live/timer.go`) are evaluated in `tick` and again before every answer (`autoExpire`), so the server locks the slide at the deadline (unless the slide only shows the clock) even between ticks and even when no presenter is connected. The deadline is part of the persisted `State`, so a restart keeps it. In a self-paced survey an automatic countdown runs per participant instead: its start (server clock, per slide and round) is set by `POST /live/{code}/countdown` or the first answer, stored in `countdown_starts` through the batched writer (`store.PutCountdownStart`, an insert-or-ignore, so the first start wins), and checked in `respond` (`selfDeadline`, 3 s grace). The participant record holds the starts of the current rounds as a cache: the session reads them back with its other participant data when a node loads it (after a restart, or when it takes over the lease in a cluster), before it serves any request, and only the lease holder writes, so a start missing from the cache has not been stored either. In durable mode the countdown request waits for the start's commit (at most `live.commit_timeout`) before it returns the deadline; a start whose write failed or could not be queued is written again on the next open or answer. The clock is injectable (`Manager.now`), which makes the tests deterministic.
* Hidden slides are skipped by `next`/`prev` (`visibleStep`); `goto` can still reach them. The presenter frame lists their indexes in `hidden_slides`.
* Start, pause and end screens (`internal/live/special.go`) are views, not tallies: `specialView` projects the current `start`/`pause`/`end` slide, or the screen the presenter showed over the deck, into `special` on both frames. The overlay (`State.interstitial` `{kind, slide, since, until}`) and a pause slide's break (`break_slide`, `break_until`, set when the slide is entered) live in the persisted `State`, so they survive reconnects and restarts and move with the session to a new owner node in a cluster like any other control (no new tables). While an overlay is up, `respond` returns `ErrLocked`; navigation and `stop` clear it. Exports, reports and analytics skip the three types because they are not interactive.

### Q&A moderation and the participant projection

Q&A moderation (`internal/live/qa.go`) lives in the same session as everything else, so moderators, the presenter console, the big screen and the phones all see one state through the usual frames. Moderators subscribe to the presenter stream through `/qa/stream` and `/qa/ws`, which need the `moderate` action instead of `present`.

### Co-hosts

A co-host is a personal share grant with role `co-host` and a set of capabilities stored with it (`presentation_access.caps`, `auth.Caps`). `auth.Allowed` adds each capability's action (`replies` → `moderate_replies`, `qa` → `moderate`, `followup` → `followup`, `slides` → `navigate`; any of them → `cohost`) to the share role's actions, capped by the account role as usual. The capabilities sit beside the share role in `auth.Subject`, so the strongest of a personal and a group grant never loses them. The co-host console uses `GET …/cohost` (snapshot and deck outline), the presenter stream through `…/cohost/stream|ws` (needs `cohost`), `POST …/cohost` for the six live controls in `cohostControls` (each checked against its action), the Q&A routes for `qa`, and `…/live/followup` for `followup`. All of them are presentation-scoped, so in cluster mode they are proxied to the lease holder and the streams relayed, exactly like the presenter's.

Presence and the activity line live in the session's memory on the lease holder (`live/cohost.go`), like the rest of the live state: `CohostBeat` records the console's heartbeat (`POST …/cohost/presence`, forgotten by the tick 45 s after the last beat), `NoteCohost` appends an activity entry (merging repeats within two minutes, at most 20 kept). Both bump the version and go out only in the presenter frame, so every node's relayed presenter stream carries them and the big screen and phones never see them. Nothing is stored; the audit log stays the record.

* **One projection point.** `sortedQuestions(audience)` builds the question list for both audiences. For participants and the big screen it drops pending, hidden and merged questions, keeps only public replies (without author or visibility), adds the follow-up status only when `qa_publish_followup` is on and the session is not live, and never copies labels, assignees or merged originals. The presenter frame gets everything. Tests decode the participant, big-screen and REST frames and check that none of these fields appear.
* **Merging without double counting.** `merged_into` points a duplicate at the question that was kept. Votes stay on the original rows, and a question's count is the size of the union of its own voters and its duplicates' voters, computed when the frame is built. Unmerging only clears `merged_into`, so each question gets its own votes back exactly. Merges are flattened (a merged question's duplicates move to the new target), so the union is one level deep.
* **Opening hours.** `qa_opens_at` / `qa_closes_at` gate asking and voting (`qaGate`) independently of `State.active`. The tick checks the window (`autoQAWindow`) and bumps the version when it opens or closes, so phones update on time; phones also schedule a re-render at the next boundary using `server_time`.
* **Commands.** `Session.Moderate` validates and applies every moderation command under the session mutex, enqueues the write and bumps the version, like the presenter actions. Replies, labels and label links are separate tables (`qa_replies`, `qa_labels`, `qa_question_labels`); labels belong to the presentation and survive "erase results".

### Batched persistence and durable receipts

```mermaid
flowchart LR
  R[Respond / Ask / Vote / Moderate] -- enqueue non-blocking --> Q[[channel, 65536]]
  Q --> W[writer goroutine]
  W -- every 500 ms or 1000 ops --> TX[(one transaction)]
  W -- commit_delay after a waiting answer --> TX
  TX -- failure --> RETRY[retry each op in its own tx]
  TX -- committed --> C[resolve the answers' Commits]
  C --> H[answer handlers send "saved"]
```

Answers change the in-memory session at once; the database write happens in batches on one writer goroutine (`internal/live/writer.go`). What a receipt promises depends on the **receipt mode** (`live.durability`, see [CONFIG.md](CONFIG.md#live)):

| Mode | When the phone gets its receipt | What the receipt means | A crash of the process can lose |
|---|---|---|---|
| `durable` (default) | after the transaction that holds the answer has committed (group commit) | **saved**: the answer is in the database | answers whose receipt said *sent* or that got no receipt; the phone still has them and sends them again |
| `fast` | at once | **sent**: the server has the answer in memory | up to one write interval (`min(persist_interval, 500ms)`) of answers, all of them receipted as *sent*, never as *saved* |

Exam mode (`participant_access: sso`) and presentations with `durable_answers: true` (binding votes) are always `durable`, whatever the server-wide mode (`live.DurabilityOf`).

**Group commit.** In durable mode every answer is queued together with a `Commit` (`internal/live/durable.go`). The writer flushes at most `live.commit_delay` (10 ms) after the first op that someone waits for, and takes everything queued by then into the same transaction. A burst of a thousand answers therefore still becomes a handful of transactions, and each answer waits for about `commit_delay` plus one commit. The answer handler (`writeReceipt` in `internal/server/participant.go`) waits for its `Commit` at most `live.commit_timeout` (5 s):

* committed: `200` with `"saved": true`;
* still waiting after `commit_timeout` (the database is slow): `202` with `"saved": false`. The answer counts; the phone keeps it queued as *sent* and asks again with the same key, which waits for the same write;
* the write failed: `503 not_saved` with `Retry-After`. The phone retries; the retry writes the answer again (see below).

Measured with `cmd/plenum-loadtest` on SQLite (4 vCPU, shared machine): 300 participants, 1 800 answers: p50 0.6 ms / p99 2.6 ms in fast mode, p50 9.9 ms / p99 36 ms in durable mode. A burst of 1 000 participants answering within 200 ms (5 000 answers): p50 0.7 ms / p99 13–18 ms fast, p50 14 ms / p99 42 ms durable, with 124 transactions instead of 16 and no errors. The latency cost of durable receipts is about one `commit_delay` plus one commit per answer; throughput is unchanged. `plenum_answer_commit_wait_seconds` shows the real wait.

**Exactly once.** Every keyed answer is written with its idempotency key (`store.PutAnswerKey`, table `answer_keys`, primary key `(presentation_id, participant_id, idem_key)`) as one `store.Atomic` unit, so the key is stored if and only if the answer is, also when a failed batch is retried op by op. Each participant keeps its 16 most recent keys in memory (`participant.keys`); on load the session reads them back from `answer_keys`. A repeated key never applies the answer twice:

* a key from the database is confirmed as saved at once;
* a key whose write is still running waits for the same `Commit`;
* a key whose write failed (or that was accepted in fast mode before the presentation became durable) is written again: the ops are upserts and the key insert ignores duplicates. A failed choice answer that the participant has since replaced is not written over the newer one; the retry gets `409 superseded`.

**Other facts.**

* `store.Op` values (`PutResponse`, `PutEntry`, `PutParticipant`, `PutQuestion`, `DeleteQuestion`, `SetVote`, `PutAnswerKey`, `Atomic`) are upserts. Replaying them is idempotent.
* A failing batch is retried op by op, so one bad row cannot lose the whole batch. `store.Apply` reports which ops still failed (`store.ApplyError`); the writer fails exactly those ops' Commits.
* Q&A questions, upvotes, nicknames and moderation are batched as before and never wait: their receipts mean *accepted*. Questions are still created exactly once (derived ids, see below).
* In durable mode SQLite runs with `synchronous=FULL`, so a committed answer also survives a power loss, not only a crash of the process. PostgreSQL (`synchronous_commit=on`) and MySQL/MariaDB (`innodb_flush_log_at_trx_commit=1`) are durable at commit with their default settings; if you relax those, *saved* means less.
* Presenter `State` is saved separately every `persist_interval` (2 s), and on shutdown.
* On graceful shutdown, `Manager.Close()` stops the ticker, saves all states and drains the queue.
* The crash tests (`internal/app/crash_test.go`) start a real server process, hold it at failpoints (`internal/failpoint`) before the write, after the write and before the receipt, kill it with `SIGKILL` and check the database and the retries; see [TESTS.md](TESTS.md#crash-tests).

### Restart recovery

When a session is loaded, `live_state` gives the presenter position and rounds. `LoadResults` then rebuilds participants, current-round responses and entries, questions, votes, the recent answer keys and the current-round starts of per-participant countdowns (`countdown_starts`). Phones reconnect automatically (EventSource retry, plus jittered backoff in the client) and re-join with their stored token, so their earlier answers are recognised.

Answers can be newer than the saved presenter state (it is saved every `persist_interval`). If the database holds answers in a later round than the state knows (results were reset just before a crash), the session adopts that round (`catchUpRounds`): rounds only grow, so a stored answer in a later round proves the reset happened, and saved answers are never hidden.

Sessions with no subscribers are unloaded after `idle_unload_after` (6 h).

### Offline answer queue

Participants on conference Wi-Fi lose connectivity for seconds or minutes, close tabs and let their phones sleep. Their answers must still count, and must count **once**.

```mermaid
sequenceDiagram
  participant UI as Participant view
  participant Q as Outbox (web/src/lib/outbox.ts)
  participant DB as IndexedDB
  participant API as POST respond / questions
  participant S as Session
  UI->>Q: enqueue(kind, path, body), new idempotency key
  Q->>DB: save the queue (before sending)
  UI-->>UI: "Waiting for connection" / "Sending…"
  Q->>API: Idempotency-Key: k (in order, one at a time)
  API->>S: RespondDurable(pid, k, …)
  S-->>API: receipt + Commit (or the remembered ones, replayed)
  API->>API: wait for the commit (durable mode, ≤ commit_timeout)
  alt committed
    API-->>Q: 200 saved
    Q->>DB: remove the item
    Q-->>UI: "Your answer is saved" (green tick)
  else not committed yet
    API-->>Q: 202 not saved
    Q->>DB: mark the item accepted, keep it first
    Q-->>UI: "Sent"
    Q->>API: same key again after a backoff
  end
```

**Client (`web/src/lib/outbox.ts`):**

* Every state-changing participant action (answers, Q&A questions, upvotes, nickname) becomes a queue item `{id, kind, path, body, slot, meta, createdAt, attempts}`. The queue never looks inside `body`, so new answer types need no changes.
* `id` is 24 random base64url characters and is sent as `Idempotency-Key`.
* A newer action with the same `slot` replaces an unsent older one (a changed multiple-choice answer, a toggled upvote). Word-cloud, open-text and Q&A items have no slot, so each one is kept.
* **Storage:** the queue is stored per join code and participant (`<code>:<participant>`) in IndexedDB (database `plenum`, store `outbox`). If IndexedDB is missing or fails to open, the queue falls back to `localStorage`, and then to memory (private mode). If a write fails (quota), the queue switches to memory and the page asks the participant to keep it open. Loaded data is validated item by item. When the server assigns a new participant id, the queue moves to the new key.
* **Flushing:** items are sent strictly in order, one at a time. A flush runs on page load (after re-joining with the stored token), when the SSE stream (re)opens, on the `online` event, when the page becomes visible, after each enqueue, and on a timer with exponential backoff and full jitter (`lib/backoff.ts`, 1 s → 30 s). A `Retry-After` header on 429 or 503 overrides the backoff.
* **Receipts:** an answer leaves the queue only when the server settled it (`settled`, `lib/receipt.ts`). A durable receipt that is not saved yet (`202`, `"saved": false`) marks the item `accepted`: it stays first in the queue, the UI shows *sent*, and it is sent again with the same key after a backoff (1 s → 15 s) until the server says *saved*. A newer answer in the same slot does not replace an accepted one. The participant view shows three states per slide: *waiting for connection* (queued), *sent* (accepted; in fast mode this is final) and *saved* (durable). Only *saved* shows the green tick, and each change is announced in the page's live region. After a reload the phone uses its own record of saved answers and the server's view (`/me` returns `durability` and `unsaved`).
* **Outcomes:** network errors, 408, 429 and 5xx are retried. A 401 triggers one re-join per flush. Every other 4xx (`not_current`, `closed`, `locked`, `time_up`, `limit`, `rejected`, `invalid`, `not_found` …) can never succeed, so the item is dropped with an unobtrusive message and the queue continues with the next item. `already_answered` and `superseded` (a newer answer replaced this one) are treated as confirmed. Items older than 12 hours are dropped as expired. The queue holds at most 200 items.
* Several tabs of the same participant may flush the same queue. The server's idempotency makes that harmless.

**Server (`internal/live/idempotency.go`):**

* Answers: under the session mutex, `RespondDurable` checks the participant's recent answer keys (16 per participant, read back from `answer_keys` after a restart; see [durable receipts](#batched-persistence-and-durable-receipts)). A repeated key returns the first receipt with `Idempotency-Replayed: true` and changes nothing. Only successful answers are remembered.
* Q&A questions: `AskKeyed` checks a bounded FIFO map from (participant, key) to the first result, with 4096 keys per session by default (`live.Config.MaxIdempotencyKeys`).
* Word-cloud and open-text entries and Q&A questions created with a key get a **derived id**: `SHA-256(kind, presentation, participant, key)`, encoded like `model.NewID`. These ids are persisted, so a retry is still recognised after its key was evicted from memory or after a server restart, and the `PutEntry`/`PutQuestion` upserts stay idempotent.
* Choice, scale and ranking answers replace the previous answer, so they are idempotent even without a key. A repeated quiz answer with the same key is replayed instead of returning `already_answered`.

### Skip logic and team play

* **Skip logic** (`model/branching.go`) is stateless: a participant's path through a self-paced survey is a pure function of the deck and their own current-round answers (the `model.SurveyPath` walk, run by `live/ahead.go` over the visible self-paced questions in the participant's order). The session recomputes it under the mutex for each answer and refuses slides off the path (`not_on_path`), so an edited deck or a changed earlier answer takes effect at once and nothing extra is stored. Targets must lie after their slide, so every walk moves forward and ends; the walk also ignores invalid targets at run time. `web/src/lib/readahead.ts` runs the identical walk over the questions the phone has, so it can move on while its answers wait in the offline queue.
* **Self-paced read-ahead** (`live/ahead.go`): the participant frame is serialized once per tick and broadcast to every phone (and relayed between nodes), so it cannot carry anything personal; in audience pace it carries no questions at all, only `deck`, a hash of the participant projection of the self-paced questions (content, rounds, phases, revealed answers, skip logic). Each phone fetches its own window with `POST /live/{code}/ahead`: the server keeps, per participant and in memory only, the set of questions handed out (`participant.ahead`) and grows it from the question the phone is on by `ReadAhead` (2) steps along every possible branch (all rule targets and the "otherwise" target). The phone may only move the window from a question it was given or has answered; anything else moves it one read-ahead on from the last question it was given before that point, which is what tapping *Next* does anyway. After a restart or a move to another node the set is rebuilt from the first question and the participant's answers. The window holds the questions the participant has reached, so going back needs nothing, and the next ones, so moving on is instant and works briefly offline (the phone keeps the window in `localStorage` for an offline reload); past it the phone says the next question loads once it is back online. With `shuffle_questions` (no skip logic) the server also decides each participant's order (`paceOrder`, keyed on the session seed and the participant), so the read-ahead and `next` in receipts follow it. The window uses the same projection as presenter pace (`publicSlide`), so no correct answer leaves the server before it is revealed.
* **Team play** (`live/teams.go`): team assignments live in the persisted presenter `State` (no schema change) and are never sent to presenters or participants; only per-team sizes and standings are. On load, assignments of participants that no longer exist (erased results) are dropped. Team sizes are kept incrementally, so balancing a join costs O(teams). Team standings are computed from the same per-participant quiz scores as the individual leaderboard.

### Progress meter

The progress meter (`settings.progress`, `model/progress.go`) needs no state of its own. In presenter pace `live/progress.go` derives `{current, total, counted}` from the deck and the current slide index each time a frame is built: it counts visible slides that are interactive (`SlideType.Interactive`, so new question types count without a special case) or all visible slides, and the participant frame carries only these numbers, never titles or ids of hidden slides. Because the count is recomputed from `s.pres`, drawn catalogue questions, follow-ups inserted during the session, rehearsal runs (the same `Session` in the sandbox) and team quizzes need nothing extra. In audience pace the server sends no position: frames are broadcast to everyone, while progress there is personal, so the phone computes it from its read-ahead window, its own path (`aheadPath`, the same walk as skip logic, with the server's path for the part it has not received) and its own answers, including those still in the offline queue. With skip logic the path can still change, so the total is shown as an estimate. The drawing is one component (`ProgressMeter.svelte`) over pure geometry helpers in `web/src/lib/progress.ts`, used by the phone, the big screen and the settings previews.

## Collaborative editing

`internal/collab` holds the merge logic and the presence hub; `internal/server/collab.go` wires them to HTTP.

* **Revisions and compare-and-swap.** `presentations.revision` is bumped by every save. The editor's saves go through `store.UpdatePresentationRev`, an `UPDATE … WHERE id=? AND revision=?` that fails with `ErrStale` when someone else saved in between; the handler then re-reads and re-merges (at most 4 attempts). Saves of one presentation are also serialised in-process by a striped lock, so the retry is only needed across processes.
* **Three-way merge without history.** Instead of keeping old versions, the document carries `collab`: for every slide, for the settings and for the order, the revision and user of its last change. A patch lists the parts the client changed and the revision of each part it started from. A part with a newer stamp than its base was changed by someone else: that is a conflict; everything else applies. `collab.Stamp` compares the old and new document per part (as JSON) after normalisation and stamps exactly what changed, so a no-op save writes nothing.
* **Order merge.** The client's order wins for the slides it knows; slides it did not know (added by others) keep their position relative to their previous neighbour; new slides go last. Skip-logic jumps that end up pointing backwards are pruned before validation.
* **The web client** keeps a *base* (the server's version of each part and its revision), sends `makePatch(base, local)`, and on every answer or "presentation updated" event rebases: parts the user has not touched take the server version, touched parts stay. The same rebase is applied to every undo/redo step, so undo never brings back an overwritten colleague's edit. Conflicted slides are pinned until the user picks *keep mine* (re-sent with the new base) or *take theirs*, each recorded as an undo step.
* **Presence hub.** One in-memory room per presentation: members (one per open editor connection), soft leases and the last update. Every change publishes a full snapshot frame to one-slot subscriber channels (the same latest-frame-wins pattern as live sessions), so a slow client never blocks the hub. Heartbeats keep a member (90 s) and a lease (20 s) alive; a sweeper goroutine, started only while rooms exist, removes expired ones and closes their streams with `bye`. A room holds at most 50 members. Presence is per process, like live sessions (see [Scaling](#scaling)).
* **Access.** Joining needs read access; edit mode, leases and patches need write access. Streams re-check access every 20 s, so revoking a grant ends the presence stream.

### Version history

`internal/store/versions.go` keeps whole copies of the document in `presentation_versions`; `internal/server/versions.go` decides when. Every save goes through `commitPres`, which after a successful write calls `versionBeforeEdit`: when the newest version is older than `versions.auto_interval` (or there is none) and does not already hold this revision, the state *before* the save becomes an automatic version, credited to whoever last changed it (from the `collab` stamps). Keeping the state before a burst of edits, rather than after, means a destructive edit after a quiet period never loses the last good state; continuous editing yields at most one version per interval and costs one indexed query per save otherwise. Session start, import and publishing as a template keep the current state (skipped when the newest version has the same revision; failures are logged, never block the action). A restore keeps the current state first and refuses if that fails, then saves the version's title, settings and slides through `commitPres` like any edit (stamps, presence update, live session update). `collab.Compare` matches slides by id and finds moved slides as those outside the longest common subsequence of the kept slides' order; the change summary of each version is computed against the one before it when it is stored. Pruning after each insert deletes the oldest automatic versions beyond `max_auto` or `max_bytes`. Documents are stored uncompressed, like the other document tables. A slide's history (`store.VersionSlides`) streams the versions oldest first, decodes only the slide with the wanted id from each, and reports the versions where it appears, changes (canonical JSON differs) or disappears; restoring one slide is done by the editor as an ordinary edit, so it merges with colleagues' work like any save.

### Follow-up inserts from the console

"Ask follow-up" (`internal/server/followup.go`, `collab.InsertAfter`) adds one slide from the presenter console or the phone remote without the editor. It is a structural operation of its own, not a client save:

* **Insert, not overwrite.** The client sends only the new question and the id of the slide to insert after. Under the presentation's save lock the server re-reads the stored document, inserts the slide directly after the anchor's *current* position, normalises, stamps (`collab.Stamp` marks exactly the new slide and the order) and writes with the same revision compare-and-swap as patches (retrying on `ErrStale`). Everything else is taken from the stored version, so concurrent editor saves are never overwritten and there is no last-writer-wins on the deck.
* **Merge with editors.** For an editor whose unsaved changes are based on the revision before the insert, the new slide is simply a part they never saw: their patch merges as usual (their slide edits, deletions and order apply; the new slide, not mentioned in their order, stays after its stored predecessor, see the order merge above). The insert is announced through the presence hub like any save, with `last.followup` naming the slide; the web editor rebases (keeping dirty slides) so it appears live. For the user who made the insert, the editor merges it into earlier undo steps *without* the slide and records it as its own step, so their undo removes it; other people's inserts are merged into every step, as with any remote change.
* **Moved or deleted anchor.** If the anchor was moved concurrently the slide follows it (reported as `moved` when the client's last-seen index differs); if it was deleted the slide is appended and the answer says `missing`, which the console shows.
* **Idempotency.** The slide id is derived from presentation, user and the client's `request_id` (`collab.FollowUpID`, SHA-256). A retry finds that id in the stored deck and answers with `replayed: true` without writing, also after a restart or on another process; the live session additionally remembers the request (bounded key memory), so a retry after an editor deleted the slide does not bring it back. Concurrent double clicks serialise on the save lock; across processes the revision check catches them.
* **Live session.** The commit hands the new document to the loaded session (`Session.UpdatePresentation`), which keeps the current slide by id, answers, rounds and participants; nothing restarts. Activation is `Session.Activate(slideID)`, which looks the slide up by id (immune to concurrent reorders), starts the session if needed and enters the slide unlocked.
* **Cluster.** The route is under `/api/v1/presentations/{id}/…` (and `/api/v1/remote/…` for the phone), so it is proxied to the session's owner node like every presenter action; the save lock, session memory and live update all happen there.
* **Access.** The console route needs write *and* present access, or a co-host grant with the `followup` capability (`auth.MayFollowUp`); the remote route needs a valid remote link whose presenter has both (moderators and viewers can do neither). Inserts are audited as `presentation.followup` (AI-assisted ones marked `assisted_by: "ai"`). AI suggestions come from `POST …/ai/followups?slide=<id>`, which only sends that question, its aggregated results and visible answers (and visible Q&A with `qa=1`) through the usual AI gate (server switch, per-presentation opt-out, per-user limit, redaction); they only prefill the dialog.

## Organisation template gallery

Published templates are content catalogue items of kind `template`, scope `org` and status `approved` (migration 12 moved the old `org_templates` rows there and dropped the table); `store/gallery.go` is a view over them that keeps the gallery API unchanged. Publishing needs the `template.publish` permission and share access to the source; using a template goes through the normal `createPresentation` path, so a used template is an ordinary new presentation with a fresh code, revision 1 and no results, grants or participants. Images are copied by reference (`/media/<id>`); publish checks that they exist. `auth.Policy` layers configured grants (`rbac.grants`) on top of the fixed role table; only `template.publish` and `catalogue.review` are grantable.

## Content catalogue

Reusable questions, slides, quiz sets and templates live in `catalogue_items` (metadata, scope, status of the latest version, the approved version, a usage counter) with their content in `catalogue_versions` (one row per version, the document as JSON). The pieces:

* **Access** is decided by pure functions in `internal/auth/catalogue.go` (`CanSeeCatalogue`, `CanManageCatalogue`, `CanPublishCatalogue`, `CanReviewCatalogue`, `CanUseCatalogue`) from the caller's role permissions, home unit path and administered units, and the item's scope, unit path, owner and status. Search pushes the same rules into SQL (`visibility()` in `store/catalogue.go`), so pages and totals only count what the caller may see.
* **Versions and review:** saving content replaces a draft or review version in place and otherwise appends version n+1 as a draft. Status changes are compare-and-set on the latest version (`SetCatalogueStatus` with the expected statuses), so two reviewers cannot both act on a stale view. Approving sets `approved_version`, which is what consumers, inserts and draws use until a newer version is approved.
* **Search** has to work the same on SQLite, PostgreSQL and MySQL without full-text extensions, so the store keeps its own term index: `catalogue_terms` (item, term, weight). Text is folded (case, accents, width) and split into words; non-ASCII letters that do not fold are hex-encoded so every term fits an ASCII `VARCHAR(64)` key. Title words weigh 3, tags, topic and objective 2, other text (options, explanations, description) 1, and tags are also stored as exact `#tag` terms. A query word matches by prefix with a range condition on the indexed `term` column (the hex spelling keeps byte order and every database's collation in agreement); relevance adds up, per query word, the best weight that matched. The index is rewritten in the same transaction as the item; each item records the index version it was built with, and items from an older version (or moved in by the migration) are re-indexed at start-up.
* **Provenance:** inserted and drawn slides carry `source {item, version, index, draw}`. `catalogue_usage` (presentation, slide → item, version) records every use for statistics and the usage counter; deleting a presentation removes its rows, and deleting a user removes their personal items.
* **Statistics** (`internal/catalogue/stats.go`) read the responses of the presentations that used an item (the newest 200) and aggregate them in memory: correct share, server-measured time to answer (`Answer.elapsed_ms`, set by the live engine for quiz answers), option distribution, and the discrimination index from each presentation's total quiz scores (top versus bottom 27 %). Nothing is cached, so deleted and expired results drop out immediately.
* **Random draws:** when a session starts (`trackRun`, or an explicit new session) and the presentation has `settings.draw`, `drawQuestions` samples candidates the starting user may use, places them into the presentation under the editing lock (`catalogue.ApplyDraw`: deterministic ids `dr_<item>_<index>`, the block replaces the previous draw, earlier draws not drawn again are hidden), saves through the normal collaborative commit path, and records the draw in `catalogue_draws` with the session id. A failed draw is logged and audited but never blocks the session.
* **Settings:** `app_settings` is a small key/value table for organisation-wide switches set in the UI; `catalogue.approved_only` restricts inserts and draws to approved versions.
* **Starter content and the question bank:** `internal/questionbank` embeds the curated question bank (`data/*.yaml`, one file per topic). Each question has a stable id, the language-neutral settings of its slide (type, quiz kind, option ids, correct answers, ranges) and its texts in each of the five languages; `Load` builds one slide per language and fails on a missing language, a count mismatch or a duplicate id, and its tests run every slide through `model.Normalize` in its language. `internal/server/catalogue_starter.go` turns the bank (and the interactive slides of the built-in examples) into approved organisation items tagged `starter`, each language version with `translation_group` `starter:<id>` (quiz sets: `starter-set:<topic>`), through the same `newItem` path and validation (`cleanDoc`) as user content. Re-adding is idempotent: an item is skipped when one with the starter tag has the same kind, language and title, or the same translation group and language. The group is only a link: each language version keeps its own scope, review status, versions and statistics, and `store.Translations` lists the versions of a page of results in one query under the caller's visibility rules, so the list and details can show *Also in …* and the editor can insert the version in the presentation's language.
* **Quiz generator:** `internal/quizgen` is pure logic without storage: `Spec` and `Pick` choose questions from candidates (balanced round robin over topics, duplicates by item, translation group or answer key dropped), `ParseText` reads the pasted text format line by line with per-line issue codes (mirrored in `web/src/lib/quizgen.ts` for the live preview, with shared test cases), and `Options`/`Assemble` add the start screen, the leaderboards and the podium. `internal/server/quizgen.go` gathers the candidates under the caller's catalogue view (question items, the questions of quiz sets, then the embedded bank), turns CSV through `convert.ImportQuestions`, and on create or insert re-validates every slide and rebuilds catalogue provenance only for items the caller may use. The AI source (`internal/server/quizgen_ai.go`) uses the shared AI gate and audit; `ai.QuizRequest` and `ai.ParseQuiz` (`internal/ai/quiz.go`) hold the prompt, the strict schema and the sanitiser, which drops any suggestion that does not fit its kind exactly.

## Why Server-Sent Events, not WebSockets

* **Traffic is mostly one-way.** The server pushes snapshots; participants send rare, small answers. Answers use plain `POST`, which is idempotent per participant, retried by the client, and easy to rate-limit and observe.
* **It works through proxies.** SSE is ordinary HTTP. It passes corporate proxies, school filters and load balancers that break WebSocket upgrades, and it multiplexes over HTTP/2.
* **Reconnection is built in.** `EventSource` reconnects automatically, which matters on conference Wi-Fi.
* **The client stays light.** There is no socket library or protocol framing. The frame is the state.

For environments that need it there is an optional **WebSocket transport** (`internal/server/ws.go`, using `github.com/coder/websocket`). It subscribes to the same `live.Subscriber` and writes the same frames, so nothing in the live session knows about it. It is read-only (a data message from the client closes it), checks the `Origin`, limits connections per address, counts towards `server.max_streams`, and pings for keepalive. The client (`web/src/lib/sse.ts`) starts with SSE (or WebSocket when `server.websocket.prefer` is set), switches transport after two failures, sticks to the one that worked, and polls the REST snapshot as a last resort.

## Links between presentations

A slide's `links` (`internal/model/links.go`) name another presentation and optionally one of its slides, by id. Nothing is checked when saving: a link may point to a presentation that is deleted or unshared later, so targets are checked when they are shown (`POST /links/resolve`) and when they are followed.

* **One session per presentation.** Following a link does not move answers or participants between sessions. Each presentation keeps its own `Session`, code, participant tokens, results and analytics runs; the audience *follows* the presenter instead. Following is two presenter requests (`internal/server/links.go`): `enter` on the target (`Session.EnterLinked`: start at the slide, store the way back in `State.LinkStack`) and then `leave` on the origin (`Session.LeaveTo`: stop, store `State.Forward` with the target's id, title, code and QR-only flag). Each request carries its own presentation id in the path, so in a cluster it is routed to that presentation's owner node like any other control; both force a state save, so the way back and the hand-over survive a restart or a lease move.
* **Phones and screens follow frames.** While a session is stopped with a `Forward`, its participant frame carries `follow` (`internal/live/links.go`), which reaches relayed streams on other nodes like any frame; phones navigate to `/j/<code>` of the target, carrying the nickname. The big screen (`/screen/<id>`) follows `state.forward` the same way, and the console opens the target's console. Embed screen frames drop `forward`, `link_stack` and slide links: an embed stays with its presentation.
* **No loops.** `Forward` always points to the presentation entered after it, and entering clears the entered presentation's own `Forward`, so when the console follows a link (enter, then leave) the forwards form a forest whose roots are running sessions and a phone following them ends at a running session. `leave` does not require the target to be running (in a cluster it runs on another node), so a presenter sending hand-crafted `leave` requests could point two stopped presentations at each other; phones therefore cap automatic moves at 8 a minute and then wait for a tap.
* **Next presentation.** `Settings.Next` chains presentations. The console runs the countdown and follows it like a link (`via` `chain` or `auto`), so a chain never advances without a presenter's console open. Loops are checked when saving (`checkChain` in `internal/server/links.go`, through presentations the saving user can read, at most `model.MaxChainWalk` steps, only when `next` changes) and allowed only with `allow_loop`; automatic starts are capped at `model.MaxAutoHops` in a row by counting the trailing `auto` steps of the checked way back (`live.AutoHops`).
* **The way back** is client-supplied (the console holds it) but checked per entry against the caller's present permission, with titles from the database; it is kept as `State.LinkStack` (newest last, at most `live.MaxLinkDepth` = 16), so the breadcrumb survives a reload of the console.

## Phone remote

A presenter's phone drives a presentation through a signed link instead of a login (`internal/server/remote.go`). The token binds presentation, user, expiry and a random **remote generation** kept in the persisted live state (`State.RemoteKey`, stripped from frames); revoking rotates it. Each request re-verifies the user and their right to present, then calls the same `Session.Control` as the console, restricted to a non-destructive allow-list, and is audited.

## Join codes and QR join links

Rules live in `internal/model/joincode.go` (normalisation, reserved words, offensive substrings via the live profanity filter); storage in `internal/store/joincodes.go` (migration 16); HTTP in `internal/server/joincode.go`.

* **Uniqueness without a global lock.** `presentations.code` stays unique. `join_code_holds(code PRIMARY KEY, presentation_id, released_at)` holds every code given up less than `live.code_quarantine` ago, plus a claim row per change. `SetPresentationCode` runs in one transaction: delete expired holds for the code, insert the hold (the primary key makes concurrent claims of one code serialise: exactly one wins on SQLite, PostgreSQL and MySQL), update the presentation, then insert a released hold for the old code. Random codes in `CreatePresentation` skip held codes.
* **Held codes.** A released hold admits nobody new; `HeldCodeOwner` lets a participant whose token belongs to the original presentation resume with the old code, and `presForCode` in cluster mode falls back to it (uncached) so routing finds the owner node.
* **Live sessions.** `Session.SetCode` swaps the code in the manager's code index under its lock, so lookups by the new code work at once and the old code stops resolving; connected streams are keyed by presentation and are unaffected.
* **QR-only.** `join_links(presentation_id, nonce, token_hash)`: the token is `HMAC(join-qr key, presentation ‖ nonce)` cut to 16 pseudonym characters, so the server can show it again from the nonce but only the token's hash is looked up. The live session gets the link through a `JoinLinker` callback and puts `{qr_only, url}` into presenter and screen frames (never participant frames). `POST /join/qr` exchanges the token for the code plus a signed per-presentation pass cookie; `codeAdmits` gates `/join`, `/access` and participant SSO for QR-only presentations on the pass, a valid participant token or the exam-mode cookie, and refuses with the unknown-code answer.
* **Big-screen QR.** `State.JoinQR` (actions `show_join_qr` / `hide_join_qr`, allowed for the phone remote) drives the full-screen overlay; QR images for links are rendered by `POST /api/v1/qr` from a whitelist of this server's join URLs.

## Question and quiz types (v0.7)

* **One quiz slide type, many kinds.** Every quiz variant is `type: quiz` with a `quiz_kind` (`model/quizkinds.go`), so the timer, reveal, teams, leaderboard and `scores()` stay one code path. `live.quizScore` computes `points × QuizCredit × speed factor`; `model.QuizCredit` (0–1) holds the per-kind rules (exact, partial positions or pairs, per item, closest-number fall-off). Yes/No, NPS, fill in the blanks and categorise are ordinary slide types (`model/questions.go`); yes/no reuses the choice tally, the others have their own (`live/questions.go`). No schema change: settings live in the slide JSON, answers (`blanks`, `buckets`, `grade`) in the response JSON, so all three SQL dialects work unchanged.
* **Typed answers** are compared through `textutil.AnswerKey` (NFD, accents and marks removed, Nordic letters folded, punctuation dropped, spaces collapsed) and, with `fuzzy`, an optimal-string-alignment distance with a length-based budget. Groups in the results use the same key, so "Oslo", "oslo!" and "Ösló" are one answer.
* **Keeping answers secret until the reveal.** `State.QuizSeed` is a random per-session secret, persisted with the state but stripped from presenter frames. `token(seed, slide, id)` (HMAC-SHA256) yields the shuffled order of order-quiz items and the opaque ids of matching partners (`PublicSlide.right`); `canonicalMatch` maps answers back before validation, so stored answers, exports and analytics only use canonical ids. `hideAnswers` applies the redaction to both the phone and the big-screen view.
* **Grading** is a presenter control (`grade`) that rewrites the stored response's `grade` and `score` through the batched writer, so leaderboards, team standings and exports follow from the same data. The queue (`results.quiz.grading`) is only in presenter frames and is keyed by a hash of slide and participant id.
* **Shuffled options** are a client concern: the phone orders options with a seeded Fisher–Yates shuffle keyed on participant and slide (`optionsFor` in `web/src/lib/slides.ts`) and still sends canonical option ids, so the server, results and exports are unchanged.
* **Cloud orientation** is a pure function of word, seed (the slide id, or slide id and blank) and `cloud_layout`: FNV-1a over UTF-16 code units, bucketed out of ten (`isVertical` in `internal/export/cloud.go` and `web/src/lib/wordcloud.ts`, kept in step by mirrored tests). Both layouts place words on a spiral with axis-aligned boxes that are swapped for vertical words, so collision checks use the rotated box. The PDF draws vertical words with a rotated text matrix, PPTX with a rotated text box (`rot="-5400000"`).

## Exercise types and two-axis positioning (v0.7)

* **Validation in the model.** `model/exercises.go` normalises the five exercise slide types (`quadrant_notes`, `prediction`, `before_after`, `best_worst`, `pairwise`) and the confidence flag; `model/positioning.go` adds presets, end labels and steps to the existing `matrix` type. Answers are normalised by `normalizeExerciseAnswer` with the same limits on every path (HTTP, offline queue resends, the rehearsal simulator), and positions are snapped to the slide's steps on the server, so stored answers are always on the grid.
* **Notes and reflections are entries.** Quadrant notes and prediction reflections reuse the entry pipeline of open text (profanity filter, moderation, `entry_status`, exports). The area of a note is the entry's `tag` column (migration 18, portable `ALTER TABLE … ADD COLUMN` on all three dialects).
* **Identical replies are grouped when results are built, not stored.** `internal/live/replies.go` groups the current round's entries of open text, quadrant note and reflection slides by `wordgroup.ReplyKey` (cached per entry), area and, for presenters, status, and counts distinct participants. Every entry keeps its own row and status; `entry_status` on a group writes all its entries as one `store.Atomic` op. Nothing new is stored.
* **The big screen's reply view is live state.** `State.RepliesSlide`, `RepliesTop` and `RepliesZoom` (JSON in the existing live state column, so no migration) hold the slide, the first reply shown and the id of the reply shown large; `internal/live/replyview.go` validates the `replies_*` controls against the audience's list and builds the presenter frame's `replies` from it for every frame, so a zoom never outlives the reply's visibility. Leaving the slide and `reset` clear it. The web side (`lib/replynav.ts`, `ReplyNavigator`, `ReplyZoom`, `SlideStage`) only renders the list from `top` and sends throttled scroll positions (at most four a second).
* **Phases are live state.** `State.Phases` maps a slide id to `predict`/`reflect` or `before`/`after`; the `phase` control (and `reveal` on a prediction slide) changes it and the snapshot carries it to phones (`PublicSlide.phase`) and the console. `hideAnswers` keeps a prediction's actual answer and explanation out of every view until `reflect`, and predictions sent after it get `ErrLocked`.
* **Before/after answers are merged server-side.** A phone sends a plain `number` or `choices`; `live` stores it into `before` or `after` of the participant's single response according to the phase, so each person's shift is a join on the participant id with no extra table. `tallyShift` withholds the per-person figures and transition cells below `max(live MinGroup (privacy.breakdown_min_group_size), settings.breakdown_min_group, 2)`.
* **Per-participant schedules.** Best–worst sets and pairwise pairs come from a deterministic generator (FNV-1a seed over `participant\0slide\0kind`, mulberry32) that `web/src/lib/exercises.ts` mirrors exactly; tests on both sides pin the same output. The phone can therefore show its rounds without a round trip, and `model.CheckSchedule` refuses answers that use anyone else's sets.
* **Aggregates.** `live/exercises.go` tallies areas, prediction distributions, shifts, best–worst scores, Bradley–Terry strengths (MM algorithm, 200 iterations at most, a virtual opponent for regularisation), plane dots and quadrant counts and the confidence summary. The same `Results` feed the big screen, phones, exports (`export/exercises.go`: CSV/XLSX rows, PDF/PPTX figures) and analytics (`analytics/exercises.go`: one metric per item, so trends across sessions work unchanged). CSV and Markdown import/export are in `convert/exercises.go` and `convert/markdown.go`; catalogue statistics treat a choice prediction like a choice question.

## Images, sliders and video

Image choice reuses the multiple-choice tally (`internal/live/results.go`); options carry `alt` text, which is also the result label when a picture has no caption. A slider is tallied like a number guess, but `internal/live/media.go` bins it over the slider's whole range and, once revealed, adds the target, tolerance, mean absolute error and share within tolerance; the reveal and the participant-frame filtering are the number guess's.

Slide videos (`model.Video`) are uploaded files in the `media` table or allow-listed embeds. `internal/server/video.go` sniffs uploads, serves them with `http.ServeContent` (ranges, `HEAD`, `If-Range`) from a size-bounded LRU cache shared by all viewers, and enforces the embed policy on save; `frame-src` is only added to the CSP for enabled providers. Playback on the big screen is part of the live `State`: `video_play`/`video_pause`/`video_restart`/`video_seek` store a position anchored to the server clock (`VideoPos` at `VideoAt`, plus elapsed time while playing) and bump `VideoSeq` on jumps. Presenter frames carry it as `video`; each screen computes the expected position from `server_time` and seeks only on a jump or when it drifts more than two seconds (`web/src/lib/media.ts`). Embeds are driven with the providers' postMessage APIs. Entering a slide resets playback to paused at 0.

Background pictures (`bg:<id>` references, `settings.background` and `slide.background`) add no tables: the 200 originals in `internal/art/backgrounds` are not built into anything. `scripts/backgrounds.py` (`make backgrounds`) writes deterministic WebP derivatives (`internal/art/backgrounds-web/full` at most 1920 pixels wide, `thumb` 400 pixels) and the manifest `internal/art/backgrounds.json` (names and keywords in five languages, size, average colour, tone and luminance percentiles); CI runs `--check` so the committed files cannot drift from the originals. `internal/art` embeds the derivatives and the manifest; `internal/server/artbg.go` serves only manifest ids at `/art/bg/<id>.webp` and `/art/bg/thumb/<id>.webp` with a long cache and an `ETag`. The web app bundles the manifest in a lazily loaded chunk (`web/src/lib/bglib.ts`), so it is fetched only when the picture library or a background name is shown. The live projection passes `slide.background` through unchanged; `SlideStage` resolves the slide's own background over the presentation's (`none` is the plain theme).

Picture transforms (`model.ImageFx`: `settings.background_fx`, `slide.background_fx`, `slide.image_fx`) are data, not pictures: no file is ever rendered or stored for an edited picture. `internal/model/imagefx.go` checks and canonicalises them (ranges, finite numbers, four decimals) on every save, import and collaborative edit; YAML imports are checked for `NaN` and infinities before the document is copied through JSON. Every viewer draws them with `FxPicture.svelte`, which lays the picture out with `fxLayout` (`web/src/lib/imagefx.ts`) for the size of its own place: 'cover' for backgrounds (the place stays covered when the picture is turned, moved or blurred, so no edge ever shows), 'contain' for slide pictures. The crop is a window over the picture, turned and mirrored about its centre with a CSS transform; colours and blur are a CSS filter, blur scaled to the place's width. That makes the big screen, the previews, phones and embeds show the same picture at any size. The background lies at the bottom of the stage under the theme decoration and the overlay (`.stage.has-bg::before`, opacity `--bg-veil`), whose automatic strength comes from the manifest's luminance percentiles and the theme's colours. Results exports do not draw slide pictures or backgrounds, so they need no transform renderer.

## Sound

Sound adds no realtime channel. `model.SlideSound` (an opening sound, a track, or silence) and `model.SoundSettings` (a background track and event targets) are part of the presentation; the participant projection (`PublicSlide`, `PublicSettings`) keeps only what plays on phones (`ForPhones`), so screen-only tracks and the console-only Q&A sound never leave the presenter frame. Every client derives its cues from the frames it already receives: `cuesFor` in `web/src/lib/sound.ts` compares the previous and next `CueState` (slide, reveal, seconds left, question, reaction and answer counts, the phone's own verdict) and returns the effects to play, and `trackFor` picks the slide's own track, silence or the background track. A small clock ticks only while a countdown runs. The same code runs in live sessions, rehearsals and embeds, so they stay in step without extra messages.

`SoundEngine` plays built-in effects synthesised with WebAudio (oscillators and noise, no files) and tracks with an `HTMLAudioElement`, with fades, a device volume and mute; a track that keeps its `src` across slides continues without a restart. The engine detects autoplay blocking (a suspended `AudioContext` or `NotAllowedError`) and the screen then shows an enable-sound overlay; phones are silent until the participant opts in. `soundDirector` (`web/src/state/sound.svelte.ts`) wires an engine to a view and stores the device's preference. The presenter's `sound_mute` and `phones_mute` are ordinary live actions in `State`; the participant frame carries `sound_muted`.

Visual slide effects (`model.SlideEffect`, `internal/model/effects.go`) are part of the slide document, so they need no table. `web/src/lib/effects.ts` holds the pure logic: `FxDirector` decides from each frame's live state (slide, `results_visible`/`revealed`, `locked`, the countdown's `expired`, the quiz deadline, `effects_off`) when an effect starts and stops, `Scene` simulates and draws the capped particle scenes on a 2D canvas, `motionAt` gives the shake and zoom, and `FlashGuard` spaces bright bursts. `components/SlideEffects.svelte` owns the canvas (behind the stage content at `z-index: -1`, `pointer-events: none`, `aria-hidden`), the animation frames, hidden tabs and reduced motion; `SlideStage` applies motions with the `translate` and `scale` properties so a frame's own transform stays. `effects_off` is a live action in `State`, seeded from `settings.effects_off` when a session starts; the participant frame carries `effects_off` and only effects marked for phones. Since v1.2 effects can also change the title (`typewriter`, `heartbeat`: `motionAt` returns a `title` part that `SlideStage` applies as the `--fx-title-clip` and `--fx-title-scale` custom properties, so the text stays in the page) and slide the content in (`reveal`, with an opacity); `palette` and `wind` are optional fields of the effect. "Play effect now" is the `effect_play` control: the last play is `State.EffectPlay` (`{seq, slide, at, effect}`, `internal/live/effects.go`), so it needs no table either; `FxDirector` starts each `seq` once over the slide's own effect, and `ParticipantFrame.effect_play` is set only on a slide whose effect is for phones.

Sound start times (`Sound.start`, `SoundSettings.offsets`) need two anchors from the server: `State.SlideAt` (set when a slide is entered) and `State.RevealAt` (set by `reveal` and by the automatic quiz reveal, which uses the deadline), copied into the participant frame as `slide_at`/`reveal_at`; the countdown's end is the existing quiz or timer deadline. They are part of the persisted state JSON, so no schema change. `web/src/lib/soundstart.ts` turns a start into a server time (`startTime`), decides between waiting, playing now, seeking a late soundtrack and skipping a late effect (`planStart`), and keeps one timeout per waiting sound (`StartScheduler.sync`, called on every frame with keys that name the slide visit, the countdown run or the reveal, so a pause cancels, extra time moves, and a reset or new slide starts over). The director converts with the frame's `server_time` offset, as countdowns do.

Uploaded audio goes through the media table like images and video: `internal/server/audio.go` sniffs MP3, ADTS AAC, M4A, Ogg (Opus/Vorbis) and WAV from the content and reads the duration from headers without decoding; `isVideoMIME` also covers `audio/*`, so audio is served from the same bounded cache with range requests. No schema change was needed.

## Embed links and integrations

Embed links (`internal/server/embed.go`) reuse the remote design with a separate signer purpose and generation (`State.EmbedKey`). They subscribe to a third audience, `live.AudienceScreen`, whose frame the session builds once per tick like the participant and presenter frames: a presenter frame redacted for the big screen. The PowerPoint add-in, the Teams and Zoom apps and the Google Slides add-on are static files embedded from `integrations/` and served under `/integrations/` with the server's address filled in (`internal/integrations`); they show `/embed` and the participant view in an iframe and drive slides through the remote API. Each of these routes gets its own CSP (`deriveCSP` in `internal/server/integrations.go`). See [INTEGRATIONS.md](INTEGRATIONS.md).

## Learning platforms (LTI 1.3)

`internal/lti` is the protocol layer and knows nothing about Plenum: claims and roles, the tool's RSA keys (generation, sealing, JWKS, signing with go-jose), id_token validation (go-oidc `IDTokenVerifier` over a caching `KeySet` that refetches the platform JWKS on an unknown `kid`, plus the LTI claim checks), the OIDC login request, the deep linking response and the AGS and NRPS clients with a token cache. `internal/lti/ltitest` is a fake platform (JWKS, token endpoint that verifies the client assertion, line items, scores, paged memberships) used by the server tests for complete flows.

`internal/server/lti*.go` wires it in:

* **Launch** (`lti_launch.go`): `/lti/login` stores state and nonce in `lti_states` and binds the state to the browser with a partitioned cookie; `/lti/launch` takes the state once, validates the token, records the nonce in `lti_once` and redirects to the SPA view `/embed/lti` with a signed single-use ticket in the fragment. The SPA exchanges the ticket (`POST /api/v1/lti/session`) for a participant token (learners) or a teacher context token (header `X-LTI-Context`). Tickets and context tokens are `auth.Signer` payloads of their own purpose; single use is enforced through `lti_once`, so it holds across cluster nodes.
* **Learners** become participants of the linked presentation under `partPseudo.Pseudonym("lti", presentation, issuer, sub)`, with a token from a separate signer (`ltiPart`). `participant_access: lti` makes `ssoGate` accept only such tokens; the live session itself is unchanged.
* **Teachers** are operator accounts found through `lti_accounts` (platform, keyed hash of `sub`). Presenting happens in a new window: a hand-off ticket starts a normal session there.
* **Course links** (`lti_links`) map (platform, deployment, resource link id) to a presentation and keep the AGS and NRPS endpoints from the latest launch. `lti_learners` holds one row per learner and link with the grade and its delivery state.
* **Grades** (`lti_grades.go`): `live.Session.Gradebook()` computes correctness scores without the speed bonus. Stopping a session (or "Send grades to LMS") marks learners `pending`; the maintenance loop sends due grades every 5 s. Each grade is claimed with a conditional update of `next_at`, so only one node sends it; failures back off exponentially with jitter.
* **CSP**: the origins of enabled platforms are computed when registrations change and kept in an atomic pointer; only `/embed/lti` and `/embed/j/…` add them to `frame-ancestors` and `form-action`.
* **Keys** live in `lti_keys`, sealed under a key derived from the master secret, so every node signs with the same key and rotation needs no restart.

Migration 14 adds the `lti_*` tables (independent of other tables).

## Rehearsal and demo runs (sandbox)

A rehearsal or demo run plays a presentation to a simulated audience ([USAGE.md](USAGE.md#rehearsal-and-demo-mode)). The requirement is that nothing of it ever reaches real data, so the isolation is **structural**, not a flag that every read path must remember to check:

* **A second engine without a database.** `live.Sandbox` (`internal/live/rehearsal.go`) owns its own `live.Manager`, created lazily by the server on the first start. Its `Store` is a `memStore`: `GetPresentation` returns the run's in-memory copy, `LoadLiveState` finds nothing, `SaveLiveState` is a no-op, `LoadResults` is empty, and `Apply` (the batched writer's only way out) counts and **discards** every operation. The sandbox holds no reference to `store.Store`, so a synthetic answer, a real phone's answer, a Q&A question or a reaction in a run cannot reach `responses`, `participants`, `text_entries`, `qa_questions`, `qa_votes` or `answer_keys`. Every results, export (CSV, XLSX, PDF, PPTX), analytics, insights, breakdown, report, catalogue-statistics, usage and DSAR path reads the database, so they see nothing. The engine runs with `fast` durability and no cluster hooks; it has no other hooks either, so features that hang off the real manager (quotas, notifications, and any future webhooks or LMS grade passback) are never called for a run.
* **Keyed apart.** The run is a deep copy of the presentation under the id `<presentation id>-<random id>` and its own join code, so its session never collides with the real live session of the same presentation, which can run at the same time on the same node. Participant tokens are signed for the run id and are useless for the real session. Settings that bind the run to real-world gates are cleared on the copy: exam mode (`participant_access` and its domains and groups), `durable_answers`, Q&A opening hours and the published follow-up list, and catalogue draws.
* **Join codes.** A run code has 12 digits: the real code followed by random digits when the real code has 4–10 digits (so a cluster can route it, below), otherwise 12 random digits. It is checked against the database and the other runs. It is registered for phones only when the starter allows real joiners; the participant handlers look up a code first in the real engine (`LoadedByCode`) and then in the sandbox, and a run session is marked (`Session.Rehearsal()`), so the frames carry `rehearsal` and the participant data export refuses it (`404 rehearsal`).
* **Simulated audience.** `live.Simulator` (`simulate.go`) acts only through the public `Session` methods (`Join`, `Respond`, `Ask`, `Upvote`, `React`), so every answer passes the same validation as a phone's. When a slide opens it plans, from a PCG generator keyed by the seed and the slide (and round, and quiz start), who answers, when and what: 78–95 % answer, with type-dependent delays, a share of changed answers, quiz correctness from a per-participant ability around the chosen skill, and words, sentences and questions from small phrase banks in the five UI languages (`simwords.go`). The plan does not depend on the random run id, so the same seed and the same presenter actions give the same audience. Reactions, Q&A questions (more on Q&A slides, at most 40 per run) and upvotes come from an ambient step every 1.5 s. The simulator keeps its own clock, scaled by the presenter's speed (0.5–8×) and stopped while paused; the sandbox ticker advances all runs every 100 ms (`Step`), and tests advance a fake clock by hand.
* **Access.** Only the user who started a run can open it (`/api/v1/rehearsals/{rid}/…`); every request re-checks that the presentation still exists and that the user may still present it, and answers `404` otherwise. Starting needs the present right, so viewers and Q&A moderators cannot. Per-command control is not audited (it leaves nothing behind), but `rehearsal.start` and `rehearsal.end` are, with the run id, mode, size, duration and counts — never content.
* **Ending.** `End` removes the run (its simulator is no longer advanced), computes the summary (time per slide from the simulator's slide visits, responses and interactions per slide, the three busiest slides), discards the session and forgets the copy and the code. The summary is returned once and not stored. Runs end by themselves after `rehearsal.max_duration` (audited by `system`), and all runs end when the server shuts down.
* **Load.** The sandbox counts simulated participants of all runs: a start that would exceed `rehearsal.max_synthetic_per_server`, or `max_runs`, gets `503 rehearsal_busy`; one run is limited to `max_synthetic_per_run` simulated plus `real_joiners` real participants; starts are rate-limited per user (`starts_per_hour`). Metric: `plenum_rehearsals_started_total{mode}`.

**Cluster behaviour.** Runs are node-local: they live in the memory of the node that started them and die with it (a drain or crash ends them; the presenter starts a new one). In cluster mode, starting a run first takes (or confirms) the real presentation's lease, so the run lives on the node that owns the presentation, and while the run lasts the sandbox renews that lease every tick (`KeepAlive`), even when no real session is open. Requests then find the run without any shared registry: `/api/v1/rehearsals/{rid}` routes by the presentation id at the start of the run id, and a 12-digit run code routes by its first `live.code_length` digits, the real code. Runs have no relays, so their console and phone streams are proxied to the owning node instead of relayed (`FlushInterval: -1`). The synthetic-participant cap is per node, so the cluster-wide maximum is the cap times the number of nodes.

## Scheduled sessions

A presentation can open by itself at set times ([USAGE.md](USAGE.md#scheduled-and-recurring-sessions), [API](API.md#scheduled-sessions)). The pieces:

* **`internal/schedule`** is pure logic: the definition (`Spec`: time zone, absolute or relative start, an RRULE subset with `daily`/`weekly`/`monthly`, interval, weekdays, count or until, a duration or end, reminder, catch-up policy), its validation, expansion into start times and ICS output. Local times are resolved in the IANA zone at each date, so a weekly 09:00 stays at 09:00 across daylight saving changes; a time that falls in a spring-forward gap moves forward by the gap and an ambiguous autumn time takes the first instance, as RFC 5545 specifies. `time/tzdata` is embedded as a fallback for images without a zone database. A start relative to *saving* is resolved once and stored as absolute, so editing does not drift it.
* **Store (migration 17).** `schedules` (one per presentation, the JSON definition, a `version` bumped on every save, `paused`, and the anchor presentation of relative starts), `schedule_occurrences` (one row per start: `schedule_id`, `okey`, `version`, `starts_at`, `ends_at`, `remind_at`, `status`, the claiming node and time, `session_id`, and when it was reminded, opened and closed) with a **unique index on `(schedule_id, okey)`**, and `schedule_recipients` (unique per schedule and address). Deleting a presentation deletes its schedule, starts and recipients; the sessions that ran are ordinary run sessions and follow the results.
* **The occurrence key.** `okey` is the nominal start (Unix ms) for absolute schedules; for a start anchored to another schedule it is the parent occurrence's key (so moving the parent's time keeps one child per parent start); for a start after another presentation's session end it is `-version` (so it fires once per saved version).
* **One occurrence, one session.** Opening an occurrence starts a new run session (see [Sessions, rounds and analytics](#sessions-rounds-and-analytics)) whose id **is the occurrence id** and whose label is the local start time (after the schedule's label). Results, reports, breakdowns, result links and trend analytics therefore work per occurrence with no new code, and opening is idempotent: a retried open finds its session and does not reset again.

**The scheduler** (`internal/server/scheduler.go`) runs on every node every `scheduler.interval` (and at once after a save), with no leader election. One tick:

1. **Materialise.** For each schedule, delete planned rows of older versions, then insert the starts from `max(saved at, now − catch_up_window)` to `now + lookahead` with `INSERT … ON CONFLICT DO NOTHING` (SQLite, PostgreSQL) or `INSERT IGNORE` (MySQL/MariaDB) through the dialect helper. Any number of nodes, restarts and retries produce each `(schedule, key)` once. Schedules anchored to another schedule run after the absolute ones in the same tick, so they see their parent's new rows.
2. **Open.** For each due row (`scheduled`, or `opening` whose claim is older than 2 minutes), skip it if its schedule is paused or the row is from an older version. If its window has ended, or it is later than `grace` and the policy is `skip` (or a later start of the same schedule is also due), a conditional update moves it to `missed`. Otherwise the node asks its live manager for the presentation's session: in cluster mode a session leased by another node returns `OwnedElsewhere` and this node does nothing, because the lease owner's scheduler will do it; otherwise the node holds (or takes) the lease. It then **claims** the row with `UPDATE … SET status='opening', claimed_by, claimed_at WHERE id=? AND version=? AND (status='scheduled' OR status='opening' AND claimed_at < stale) AND the schedule is not paused`. Only the node whose update changed one row continues. It closes an occurrence of the same presentation that is still open, starts the run (skipped when a run with the occurrence id exists), starts the first slide for self-paced presentations or with `auto_start`, and moves the row `opening → open` with the session id. A node that crashes after the claim leaves an `opening` row that another node takes over after 2 minutes; the steps it repeats are idempotent.
3. **Close.** Rows `open` whose `ends_at` passed are closed by the node that runs the session: the run is ended, the session stopped only if it is still the occurrence's own session (a session the presenter started since is left alone), the row moves `open → closed` conditionally, and LMS grades are sent as when a presenter ends a session. Rows without an end close once their session has ended.
4. **Remind.** Rows whose `remind_at` passed are claimed by setting `reminded_at` conditionally; the winner queues one e-mail per recipient.

Audit events: `schedule.save`, `.delete`, `.pause`, `.resume`, `.skip`, `.restore`, `.recipients_add`, `.recipient_remove` and `.unsubscribe` (counts only, never addresses) for people, and `schedule.open`, `.close` and `.missed` for the scheduler.

**Why this is exactly once.** Creation is guarded by the unique index, and every later step is a compare-and-set on `status` (and `version`), so two nodes racing on the same row cannot both win, whatever their clocks say. Clock skew between nodes only shifts *when* a node first sees a row as due, by at most the skew. The live side is guarded too: only the node holding the presentation's lease can change its session, and the run id makes a repeated open a no-op. The tests run concurrent schedulers on one store (SQLite and PostgreSQL), two nodes of a cluster ticking at the same moments, a restart in the middle of opening (stale claim), downtime with both catch-up policies, DST transitions, edits and pauses.

**Participants** get the current or next start in the join response (`schedule`) and from `GET /api/v1/live/{code}/schedule`, and see a countdown until the session opens; the join code is the presentation's, so one link serves the whole series. Rehearsal runs never have a schedule: the sandbox copy has another id, and `scheduleInfo` returns nothing for it.

**Recipients and e-mail.** Recipients are kept in `schedule_recipients`, a table that no results, export, analytics or participant code reads, and that has no link to participants or answers. Invitations, reminders and the presenter's "your session opened" message use the existing mail outbox (nothing is queued when `mail` is not configured), paced per node by `scheduler.mails_per_minute`. Each e-mail carries two HMAC-signed links derived from the master secret with separate purposes: a calendar link (`/api/v1/schedule/calendar.ics?t=`) and an unsubscribe link with the token in the fragment (`/unsubscribe#t=`), which needs a same-origin `POST` from the page, so link scanners cannot unsubscribe anyone. Both are rate-limited per address and stop working when the recipient is removed.

## Projector mode

`internal/theme` derives a boosted variant of every theme (`theme.Boost`: solid background, black/white text, other colours pushed until they meet 7:1 for text and 4.5:1 for graphics) and appends it to `/theme.css` under `[data-projector]`. Tests check every theme against those targets. The big screen sets `data-projector` from `settings.projector_mode` and two zoom variables from `settings.projector_scale` (50–300 %): `--ps` multiplies the stage's container-relative font sizes (`--stage-fs`, which charts and lists size from, and the title and body sizes in `web/src/projector.css`), `--pc` (the square root, kept within 0.8–1.5) the join bar, logo and footer; the word cloud reads the factor through a Svelte context and scales its font range. `projector.css` also removes decorations and thickens chart strokes in projector mode. The console, the phone remote (`POST /api/v1/remote/projector`) and the rehearsal console change the shared value, which every screen receives with the next presenter frame. A screen or embed window can override it locally (`web/src/lib/zoom.ts`): the override is stored in `localStorage` per presentation together with the shared value it was set against, and is dropped as soon as the shared value differs, so a later change from the console wins. The participant's text size is a device preference that scales the root font size (`html.pview`, `--pz`); the participant layout widens with the viewport (`--pw`, a clamp of `vw` and `rem`) and uses container queries on its main column for multi-column options and the side-by-side results, so browser zoom (a narrower CSS viewport) and the text size (larger `rem`) both fall back to the phone layout without JavaScript measuring.

## Audience language

A presentation's `settings.language` is the language of everything its audience sees; the presenter's interface language (`web/src/state/i18n.svelte.ts`, from the browser or the account) only covers presenter controls. The web client keeps the two apart with an audience translator in `web/src/state/audience.svelte.ts`:

* `provideAudience(get)` sets a Svelte context with the audience language. `SlideStage` provides it from its `settings` (so the big screen, embeds, the console's slide preview and the editor's preview follow the presentation), as do `Screen`, `Embed`, `Participant` and `SharedResults`; `AudienceScope` provides it around the editor's phone preview. An empty or unknown value defers to the outer context, then to the current language.
* Audience components call `audienceT()` once at initialisation and translate with `ta(key)`; `audienceLang()` gives the language for `Intl` formatting and `lang` attributes. Dictionaries load on demand and are reactive, so a text in a not-yet-loaded language shows English for a moment and then updates.
* Presenter-only controls inside audience views (the big screen's full-screen and zoom tools, the Q&A list's moderation buttons) use `tPresenter`, an alias of the interface translator, so the exception is explicit.
* `web/tests/audience.test.ts` follows the imports from the audience views (`Screen`, `Participant`, `Embed`, `SharedResults`, `QRJoin`, `SlideStage`) and fails if any of those components imports the interface `t` or `lang`, or uses `tPresenter` outside an allow-list; checks that every audience key exists and is translated in all five languages; and renders the big screen, the answer forms and the results of every question type, Q&A, banners, the countdown and the breakdown with server-side Svelte rendering, an English interface and a Finnish or Swedish audience, and fails on any English interface text in the output. The accessibility run checks the same on a real big screen and phone.

On the phone the whole interface also follows the presentation (`overrideLang`), including toasts, dialogs and announcements, and it follows a language change during the session. Server-generated audience texts take the presentation's language: default labels in `internal/model` (yes/no, NPS, confidence, best–worst), the starter title, question and options of a new presentation, the rehearsal phrase banks, AI summaries and word themes, report headings and chart labels, the shared-results PDF, and the participant's own export. Spreadsheet and data exports keep English headings so they stay machine-readable. Default texts the editor fills in for new slides, options, fields and quadrant presets are generated in the presentation's language too.

## Installable app and offline shell

`web/src/sw.ts` is built to `/sw.js` by a small Vite plugin, which also derives the cache version and precache list from the build (policy in `web/src/lib/swpolicy.ts`). The worker precaches the entry page, its hashed assets, the translations, `/theme.css`, the manifest and `offline.html`. Participant pages (`/j/…`) are network-first with the cached shell, then `offline.html`, as fallback; `/assets/*` are cache-first; API calls, streams, WebSockets, media and all presenter/admin pages are never handled, so operators never run stale code. A new build installs a new cache and deletes the old ones. The server serves `/sw.js` with `no-cache` and `Service-Worker-Allowed: /` under the normal CSP (`worker-src 'self'`). Together with the offline answer queue and the last frame kept in `localStorage`, a participant who reloads without network sees the question and their queued answers.

## In-app help

The help dialog (`web/src/components/HelpDialog.svelte`, opened through `web/src/state/help.svelte.ts`) shows the Markdown files in `docs/` without a server endpoint: Vite imports `USAGE.md`, `CHANGELOG.md`, `FAQ.md`, `TUTORIAL.md` and the translations in `docs/faq/` and `docs/tutorial/` as `?raw` strings, each in its own chunk that is fetched only when its tab is opened (`server.fs.allow` in `web/vite.config.ts` lets the dev server read `docs/`). The chunks are named after the files (`FAQ.sv-…js`), so the service worker's language-chunk rule does not precache them for participants. The dialog itself is a lazy chunk mounted on first use, so pages that never open the help do not load it.

`web/src/lib/markdown.ts` parses the subset the documents use (headings with GitHub-style ids, paragraphs, lists, tables, code, quotes, emphasis, links) into a small tree that `Markdown.svelte` renders as Svelte elements: there is no `{@html}`, raw HTML, images and Mermaid blocks are dropped, only `http(s)` and `mailto` links leave the app (in a new tab, `noopener noreferrer`), and links to `USAGE.md`, `CHANGELOG.md`, `FAQ.md`, `TUTORIAL.md` or `#anchors` become in-dialog navigation. Nesting is capped so hostile input cannot exhaust the stack. `web/src/lib/help.ts` holds the `?` key rule (not while typing), the tab keys, the FAQ format (`## Category` + `<!-- category: id -->`, `### Question?` + `<!-- id: id -->`) and the accent- and case-insensitive search. The keyboard shortcut list lives only in `web/src/lib/keys.ts`.

## AI assistant

`internal/ai` is optional and off by default (`ai.enabled`). The server builds one `ai.Client` from `ai.providers`; the HTTP handlers (`internal/server/ai.go`) decide *whether* a call may be made and *what* goes into it, the package decides *how* it is sent and parsed.

```mermaid
flowchart LR
  H[handler<br/>RBAC, CSRF] --> G{AI enabled?<br/>opt-out? per-user limit?}
  G -- no --> F[deterministic fallback<br/>convert.Suggest / Themes / Summarize]
  G -- yes --> C[collect: visible text only,<br/>no ids, nicknames, e-mail fields]
  C --> P[redact, bound, wrap as<br/>participant_data JSON]
  P --> R[Client.Run: providers in order,<br/>timeout, concurrency, size limits]
  R --> V[strict JSON decode,<br/>validate, sanitise]
  V -- invalid / error --> R
  V -- ok --> O[response with provenance<br/>+ audit ai.*]
  R -- all failed --> F
```

* **Provider interface:** `Complete(ctx, Request, maxOutput) (Response, error)`. A `Request` has a system prompt, messages, an optional JSON schema (enforced by Ollama's `format`) and a token limit. Backends are plain `net/http` clients that never follow redirects and map status codes to typed errors (`ErrAuth`, `ErrRateLimited`, `ErrTimeout`, …).
* **Client:** tries providers in order; a provider error *or* an output the feature cannot parse moves on to the next. Calls beyond `max_concurrent` fail fast with `ErrBusy`.
* **Features** (`features.go`) build the prompt from already-filtered data and parse the answer into Plenum types: question drafts become `model.Slide`s passed through `model.NormalizeSlide`; summary quotes must occur in the input; all text goes through `SanitizeOutput`.
* **Fallbacks:** every endpoint answers 200 with the built-in result and `ai.source = "fallback"` plus a reason, so the UI never depends on the AI being available.

## Persistence model

Every timestamp is a `BIGINT` of Unix milliseconds. Documents are stored as JSON text. This keeps the schema identical across databases.

| Table | Key | Contents |
|---|---|---|
| `schema_migrations` | – | Applied version |
| `users` | `id`; unique `email` | Role, Argon2id hash, TOTP secret, last step and the algorithm the authenticator app uses (`totp_algo`, migration 25; empty means SHA-1), MFA flag, OIDC subject, lockout counters, appearance of the app (`ui_theme`, migration 22; empty for the organisation default), when the welcome tour was finished or skipped (`tour_done`, Unix ms, migration 27; 0 shows it, accounts that had signed in before the migration count as done) |
| `auth_sessions` | `id` = SHA-256 of the cookie token | User, expiry, MFA passed, CSRF token, user agent |
| `presentations` | `id`; unique `code` | Owner, title, `doc` (settings + slides JSON, including `hidden` and `timer` per slide, and the `collab` change stamps), archived, `revision` |
| `folders` | `id`; unique (`owner_id`, `name_key`) | A user's dashboard folders (flat). `name_key` is a SHA-256 of the case-folded name, so the unique index has a fixed width on every database. `color` (migration 26) is a name from the folder palette in `internal/theme/folders.go` or `''`; `/theme.css` defines `--folder-<name>` per theme. |
| `presentation_folders` | (`user_id`, `presentation_id`) | Which of the user's folders a presentation is filed in. Per user, so it stays correct once presentations can be shared. |
| `presentation_tags` | (`presentation_id`, `tag`) | Normalised tags of a presentation |
| `live_state` | `presentation_id` | Serialised presenter `State` (including the big screen video playback) |
| `responses` | (`presentation_id`, `slide_id`, `round`, `participant_id`) | Answer JSON, quiz score |
| `text_entries` | `id` | Word-cloud and open-text entries with moderation `status` |
| `participants` | (`presentation_id`, `id`) | Optional nickname and `avatar` (a library avatar id, migration 28). No IP address, user agent or other identifier. |
| `qa_questions`, `qa_votes` | `id`; (`question_id`, `participant_id`) | Q&A |
| `media` | `id` | Uploaded image, video (MP4/WebM) and WebVTT caption bytes and MIME type |
| `audit_log` | `id`, indexed by `ts`, `seq` and (`actor`, `ts`) (migration 27, for each account's sign-in history) | Append-only security events, hash-chained: `seq`, `prev_hash`, `hash`. Successful sign-ins (`auth.login`) keep the method, the user agent (one line, at most 200 characters) and a fingerprint of the session in `detail` |
| `audit_head` | single row `id = 1` | Sequence number and hash of the newest audit entry; survives audit purges |
| `legal_holds` | `id`, indexed by `target_id` | Holds on presentations or users: reason, case reference, who and when, release |
| `presentation_retention` | `presentation_id` | Retention override in days (`-1` = until deleted); no row = organisation default |
| `trash` | `target_id`, indexed by `owner_id` | Soft-deleted presentations and users: label, who and when, purge time, previous disabled flag |
| `deletion_requests` | `id`, indexed by `status` | Four-eyes requests: action, target, requester, expiry, status, decider |
| `presentation_access` | (`presentation_id`, `user_id`), indexed by `user_id` | Share grants: role (viewer, co-host, moderator, editor, co-owner), `caps` (a co-host's capabilities, comma-separated, migration 30), granted by, created |
| `presentation_sessions` | `id`; unique (`presentation_id`, `seq`) | Sessions (runs) of a presentation: sequence number, label, cohort, started/ended time, closed flag |
| `user_tokens` | `id` (the selector), indexed by `user_id` | Password-reset and invitation links: purpose, SHA-256 of the verifier, expiry, used time |
| `catalogue_items` | `id`, indexed by (`scope`, `unit_id`), `owner_id`, (`kind`, `status`), `updated_at`, `uses`, `translation_group` | Content catalogue: kind, scope, unit, owner, status of the latest version, latest and approved version numbers, title, description, slide type, quiz kind, language, category, topic, objective, difficulty, tags, featured flag, use count, and the translation group that links the language versions of the same content (migration 24). Organisation templates are rows of kind `template` |
| `catalogue_versions` | (`item_id`, `version`) | Content (`doc`: title, settings, slides), status, review note, author, reviewer and times |
| `catalogue_terms` | (`item_id`, `term`), indexed by (`term`, `item_id`) | Search index: folded words and `#tags` with weights |
| `catalogue_usage` | (`presentation_id`, `slide_id`), indexed by (`item_id`, `created_at`) | Which slide of which presentation came from which item version |
| `catalogue_draws` | `id`, indexed by `presentation_id` | Random draws: session id and the drawn items, versions and slide ids |
| `app_settings` | `key` | Organisation-wide switches set in the UI (`catalogue.approved_only`), with who changed them and when |
| `report_definitions` | `id`, indexed by (`presentation_id`, `created_at`) | Saved report builder choices: name, spec JSON (format, sections, sessions, breakdown pairs), creator and times. Deleted with the presentation. Migration 13, which also indexes `participants` by (`presentation_id`, `created_at`) and `presentation_sessions` by `started_at` for the timeline and the usage dashboard. |
| `result_shares` | `id`, unique `token_hash`, indexed by `presentation_id` and `created_by` | Result sharing links (migration 15): SHA-256 of the token, label, spec JSON, mode, the frozen snapshot JSON with `data_since` (its oldest answer) and `erased_at`, creator, expiry, revocation and view counters. Deleted with the presentation and with the creator's account; revoked and expired rows are deleted 90 days later by the maintenance job. |
| `schedules` | `id`, unique `presentation_id` | Scheduled sessions (migration 17): the definition JSON, `version` (bumped on every save), `paused`, the anchor presentation of relative starts, creator and times. Deleted with the presentation. See [Scheduled sessions](#scheduled-sessions). |
| `schedule_occurrences` | `id`, **unique (`schedule_id`, `okey`)**, indexed by (`status`, `starts_at`) and `presentation_id` | One row per start: version, start, end, reminder time, status (`scheduled`, `opening`, `open`, `closed`, `skipped`, `missed`), claiming node and time, the session it opened, and when it was reminded, opened and closed. The unique key makes creation idempotent across nodes. |
| `schedule_recipients` | `id`, unique (`schedule_id`, `email`) | E-mail addresses for invitations and reminders, with their language and when they were invited. Kept apart from participants and answers; deleted with the schedule, on unsubscribe and with the presentation. |
| `answer_keys` | (`presentation_id`, `participant_id`, `idem_key`) | Idempotency keys of stored answers, so a resent answer is stored once ([durable receipts](#batched-persistence-and-durable-receipts)) |
| `countdown_starts` | (`presentation_id`, `participant_id`, `slide_id`, `round`), indexed by `started_at` | When each participant's own countdown started in a self-paced survey (migration 21), so a restart or a cluster takeover keeps the deadline ([snapshot broadcasting](#snapshot-broadcasting)). Participant data: deleted by erase results and approved erasures, and by the retention purge by `started_at`, with the same legal-hold rules as answers |
| `qa_replies`, `qa_labels`, `qa_question_labels` | `id`; (`question_id`, `label_id`) | Q&A moderation (migration 11): answers and private notes, labels and their assignment |
| `org_units`, `user_units`, `unit_admins`, `operator_groups`, `group_members`, `presentation_group_access`, `participant_sso` | | Units, groups, delegated administration, sharing with groups and exam-mode sign-in records ([units and groups](#units-groups-and-directory-sync)) |
| `saml_requests`, `saml_assertions`, `scim_users`, `scim_groups`, `scim_group_members` | | SAML request state and the assertion replay cache; SCIM provisioning ([single sign-on](#single-sign-on-and-provisioning)) |
| `live_leases` | `presentation_id` | Cluster mode: the owner node of a running session, with a fencing token ([scale-out](#scale-out)) |
| `lti_platforms`, `lti_keys`, `lti_once`, `lti_states`, `lti_accounts`, `lti_links`, `lti_learners` | | LTI 1.3 (migration 14): registered platforms, tool keys, single-use nonces and states, linked accounts, resource links and learner pseudonyms ([LTI](#learning-platforms-lti-13)) |
| `join_code_holds`, `join_links` | `code`; `presentation_id` | Quarantined join codes and QR join link token hashes (migration 16, [join codes](#join-codes-and-qr-join-links)) |
| `presentation_versions` | `id`; unique (`presentation_id`, `seq`), indexed by `author_id` | Version history (migration 29): kind (`auto`, `named`), reason, name, author, the presentation revision copied, title, slide count, size, change summary JSON against the version before, the document JSON (title, settings, slides; not compressed, like every other document), when the state was saved and when it was copied. Deleted with the presentation, kept in the trash; a deleted author is blanked. |
| `oauth_states` | `id`, indexed by `expires_at` and `user_id` | Pending signed-in Google imports (migration 19): the state (stored hashed) with purpose, user, login session and the import request, for 10 minutes; the PKCE verifier is derived from the state, not stored |

### Audit hash chain

All audit writes go through `Store.AppendAudit`. It holds a process-wide mutex and, in one transaction, increments `audit_head.seq` with `UPDATE … SET seq = seq + 1`, which takes a row lock on PostgreSQL and MySQL and the write lock on SQLite. It then reads the previous hash, computes `hash = SHA-256(canonical(entry, prev_hash))` (`auditchain.Hash`), inserts the entry and stores the new head. Concurrent requests, and a second process on the same database, therefore always extend the chain linearly. At startup, after the migrations, rows written before the chain existed are chained once, in (`ts`, `id`) order and in batches.

The audit purge deletes only a prefix (`seq` below a cut-off), and the cut-off stops before the first entry about an object under legal hold. What remains is still one contiguous chain whose first `prev_hash` is the anchor. The maintenance job logs the head (`audit anchor` with `seq` and `head_hash`) every `compliance.audit.anchor_interval`.

### Trash, holds and retention

* **Trash:** a trashed presentation keeps its rows. Every query that serves presentations (`Get`, `ByCode`, `List`, the shared list) excludes IDs found in `trash`, so it behaves as deleted until it is restored or purged.
* **Users:** a trashed user is disabled and their sessions are deleted. Restore puts back the previous disabled flag.
* **Purge jobs:** the maintenance job, which runs every `purge_interval`, hard-deletes trash entries that are due and not held. It also expires approval requests.
* **Retention:** `PurgeResults` deletes participant data per presentation using `config.RetentionDays(override)`, and skips presentations that are held directly or through their owner.

Reset creates a new **round** instead of deleting data, so results history is preserved and exports stay consistent.

### Sessions, rounds and analytics

A **session** (`presentation_sessions`) is one run of a presentation; **rounds** stay per question within a session. Answers carry no session id: `internal/analytics` assigns each response and text entry to the latest session that started at or before its timestamp (the first session also takes older ones). This is sound because a new session always follows a reset of all results, so answers of different sessions never share a round, and answers are only accepted while presenting. The server keeps the table in step with presenter commands (`trackRun`, under one mutex): `start` opens a session when there is none or the latest was closed, otherwise resumes it; `stop` records the end; `reset_all` closes the session and, while presenting, opens the next. **Start new session** does a `reset_all` and opens a session explicitly. Bookkeeping failures are logged and never block presenting. The results of one session (`?run=` on the results and export endpoints, `internal/server/runs.go`) are computed the same way: the stored answers in the session's time window, in the latest round of each slide within it, plus the participants and Q&A questions of that window, restored into a detached `live.Session` (`Manager.Detached`: not registered, never persisted, no subscribers), so every results view and export format works for an earlier session without touching the live one. The Sessions list (`GET /api/v1/sessions`) reads the sessions of the caller's presentations in chunked `IN` queries and counts participants and answers only for the page shown, from one query of answer times. The migration creates session 1 for every presentation that already has answers; a presentation with answers but no session (for example after its results were erased while presenting) gets one lazily on the first analytics request.

Aggregates are computed on request from `LoadResults` (nothing is cached): a session's result per question is its latest round in that session, a round group takes the k-th round of every question, a cohort is the union of its sessions. Figures are flattened into named values (`share:<option>`, `mean:<statement>`, …) so comparisons, trends, CSV/XLSX and the Markdown trend section share one representation. Small-group suppression happens in the aggregation, before any output is built.

### Breakdowns, insights and reports

**Breakdowns** (`internal/analytics/breakdown.go`) reuse the session index: `LoadResponses` reads only the two questions' rows, answers are assigned to sessions by time as above, and within the chosen session each participant's **final** answer per question is taken (latest round, then latest answer). The join on participant id happens in memory and the ids are dropped before anything is returned. Rows are built per source option plus *No answer*, then `suppress` applies the threshold `k` = max(`privacy.breakdown_min_group_size`, `settings.breakdown_min_group`) in one place: rows under `k` are merged into *Other (small groups)*, *Other* is grown with the smallest visible rows until it reaches `k`, and a target answered by fewer than `k` participants suppresses the whole table. Percentages and means are computed after the merge. The JSON, the CSV/XLSX sheet, the report slide and the big-screen overlay are all rendered from that one `Breakdown` value, so no output can show a cell the others hide. Ten thousand participants are joined and tabulated in a few milliseconds (`TestBreakdown_Performance10k`); the SQL side is two indexed range reads (`TestUsage_Logical10k` runs on SQLite and PostgreSQL in CI).

**Session insights** (`insights.go`) derive per-question response rate, funnel and drop-off, median time to the final answer (from the round's first answer, because slide display times are not stored), quiz difficulty and corrected point-biserial discrimination, a bucketed timeline of joins and answers (at most 120 buckets), and Q&A statistics from the existing Q&A tables (no schema change). Figures for fewer than `privacy.min_group_size` respondents are left out.

**Big-screen overlay** (`internal/live/overlay.go`): `POST /live/breakdown` stores a marshalled breakdown (≤ 256 KiB) on the live session together with the current slide index. `presenterFrame` includes it only while that slide is still current, so the screen drops it on the next slide; it is not persisted and does not update by itself (a snapshot, which also limits watching groups change answer by answer). In cluster mode the request is proxied to the owner node like other presenter actions.

**Report builder** (`internal/server/reportbuilder.go`): a spec of sections, sessions, breakdown pairs and a format is validated against the presentation and rendered with the existing `export` writers. PDF/PowerPoint/Markdown documents start from the normal report (title page, theme colours, logo) and append per-session question slides (`Index.QuestionSlides`), breakdown slides, insight slides, Q&A and themes, and an AI or fallback summary; `export.AddDataTables` adds a table after each chart. XLSX/CSV contain only aggregate sheets. Saved definitions (`report_definitions`) store the spec, never results; downloads are built from current data.

**Result sharing links** (`internal/server/resultshare.go`): a link is a random 256-bit token `r1_…` of which only the SHA-256 is stored; the recipients' page `/s/<token>` sends it to `GET /api/v1/shared/results` in the `X-Share-Token` header, so it never appears in a query string, and the access and panic logs redact `/s/` paths. Every request looks the hash up and re-checks the link (not revoked, not expired, snapshot not erased) and the presentation and creator (exists, not archived, creator enabled and still `auth.Allowed(ActShareResults)`), so a link is never stronger than the person who made it. The document is built from the same pieces as the report builder: stored sessions from the analytics index (`QuestionSlides`, already suppressed and limited to visible text), breakdowns from `Breakdown.ReportSlide`, and the latest session from `live.Session.ShareSnapshot`, which projects the results the way the audience sees them (correct answers only once revealed, visible text entries and themes only, Q&A visible or answered without nickname, labels, assignee or private replies). `sanitizeSlide` then drops pin positions and form free-text lists. The result is a `shareDoc` (JSON for the page, `export.Report` for the PDF). Live links are rebuilt at most every 5 s per link (an in-memory cache dropped on revoke and erasure; in a cluster the lease holder serves them); a frozen link stores the document at creation. Snapshots are erased with the results they came from: `DeleteResults` in the same transaction, retention (`PurgeBefore`, `purgeWhere`) by `data_since` with the same legal-hold condition as the answers, and revocation and expiry drop them too.
### Export formats: one report representation, many renderers

Every document or picture export goes through one intermediate representation, `export.Report` (`internal/export/report.go`): a title, theme colours, an optional logo and a list of sections (`ReportSlide`), each a list of typed **blocks** (`bars`, `columns`, `words`, `plot`, `table`, `list`, `stats`). Producers build a Report; renderers never look at slides, results or sheets.

```mermaid
flowchart LR
  accTitle: Export pipeline
  accDescr: Results, report builder specs, CSV or Excel sheets and slide content are turned into one Report of blocks. The page layout draws it on PDF, PowerPoint, SVG and raster canvases; the flow writer turns it into Word and RTF; Markdown walks the blocks directly.
  R["Live results<br/>BuildReport"] --> IR["export.Report<br/>sections of blocks"]
  B["Report builder"] --> IR
  T["Sheets (CSV/XLSX)<br/>TableReport"] --> IR
  C["Slide content<br/>ContentReport"] --> IR
  IR --> L["layout (report_layout.go)"]
  L --> PDF["PDF canvas"]
  L --> PPTX["PPTX canvas"]
  L --> SVG["SVG canvas"]
  L --> JPG["raster canvas → JPEG"]
  IR --> F["flow (docflow.go)"]
  F --> DOCX["DOCX"]
  F --> RTF["RTF"]
  L -. "blockPNG: charts" .-> F
  IR --> MD["Markdown"]
```

* **Producers:** `BuildReport` (results), the report builder (`reportDocument`), `TableReport` (any `[]Sheet`, one table section per sheet; first row is the header) and `ContentReport` (slides of a deck or catalogue items). `RenderDocument(rep, format)` in `internal/export/doc.go` is the only entry point the server uses; `server.renderDocument` adds a concurrency limit (`max(1, CPUs/2)` renders, 10 s wait, then `503`), `sendRendered` the headers, and `writeTables`/`tableFormat` give every CSV/XLSX endpoint the extra formats in one place.
* **Paged renderers** share the layout engine (`layout` in `report_layout.go`), which measures text with Helvetica metrics, wraps it and draws through the `canvas` interface (`newPage`, `rect`, `line`, `circle`, `textLines`, `textUp`, `image`). Backends: PDF operators, DrawingML shapes, SVG elements (`report_svg.go`) and an anti-aliased rasteriser (`report_raster.go`, `golang.org/x/image/vector` plus the embedded Go fonts for glyphs, scaled down when wider than the Helvetica measure). Tables taller than a page continue on the next page with the header repeated. Picture exports skip the title page, record a `pageInfo` (slide number and title) per page for the ZIP entry names, and stop at `MaxImagePages` (the largest picture export, 60 JPEG pages of a long table, takes about 2.5 s on one core: `BenchmarkRenderJPGMaxPages`).
* **Flowing renderers** (`docflow.go`): the Report is flattened into headings, paragraphs, tables, bullet lists and pictures. A chart block (`bars`, `columns`, `words`, `plot`) is drawn by the same layout code onto the raster canvas at the document's text width (`blockPNG`) and embedded as PNG, followed by `blockTable` (the same columns as the Markdown report). `report_docx.go` writes WordprocessingML with `archive/zip` and string templates; `report_rtf.go` writes 7-bit RTF with `\uN?` escapes and `\pngblip` pictures. Neither has dependencies beyond the standard library.
* **Safety:** all user text passes through one escaper per format (`xmlEscape`, `rtfText`, `mdText`); colours are checked hex values; SVG output contains only a fixed set of elements and attributes and no scripts, links or external references (`TestSVGPages` parses every page against an allowlist).

**Extension point for slide types.** A slide type only has to produce blocks to appear in every format:

1. Register a `BlockFunc` with `export.RegisterBlocks(type, fn)` (from an `init` function). It receives the slide, its presenter results, the report labels and the language, and returns bounded blocks. Registered functions take precedence over the built-in renderings (`newTypeBlocks`, `resultBlocks`).
2. A type with neither falls back to `genericBlocks` (`internal/export/blocks.go`): its aggregated `live.Results` are marshalled to JSON, numbers become a label/value `stats` block and lists of records become `table` blocks of their text and number fields. Identifiers and participant texts (`entries`) are never shown, so the fallback cannot leak what a specific rendering would hide.
3. Shared-result pages (for example a PDF of a shared results link) should call `BuildReport` and `RenderDocument` rather than drawing their own pages, so they pick up new types and formats automatically.

New block kinds need a case in `layout.measure`/`layout.block` (paged formats), `blockTable` and `isChart` (flowing formats) and `mdBlock` (Markdown).

**Usage dashboard** (`internal/server/usage.go`): two grouped queries, sessions started in the range (joined to the owner) and participant joins per owner and UTC day (`created_at - created_at % 86400000`, grouped by ordinal so the expression is portable across SQLite, PostgreSQL and MySQL), are attributed to the owner's unit and summed per day, ISO week or month in Go. Scope comes from the actor's unit tree, exactly as for user administration.

### Multi-database dialects

`store/dialect.go` keeps the differences small and explicit:

* **Placeholders:** queries use `?`, which is rewritten to `$n` for PostgreSQL.
* **DDL type tokens:** `{KEY}`, `{DOC}`, `{BLOB}`, `{BOOL}` and similar map to the right type per database (for example `MEDIUMTEXT` and `LONGBLOB` on MySQL, plus a utf8mb4 table option).
* **Upserts:** `ON CONFLICT … DO UPDATE` on SQLite and PostgreSQL, `ON DUPLICATE KEY UPDATE` on MySQL. `insertIgnore` handles idempotent votes.
* **Unique violations** are detected portably (SQLite and MySQL error text, PostgreSQL code `23505`, MySQL `1062`).
* **SQLite** uses `modernc.org/sqlite` (pure Go), so the binary stays `CGO_ENABLED=0`. That is also a requirement for applying Landlock and capability changes to every thread (`syscall.AllThreadsSyscall`).

Migrations are versioned lists of statements, each applied in a transaction. A database newer than the binary is refused.

Child rows of questions (votes, replies, label links) are purged together with their questions. PostgreSQL and SQLite use `DELETE … WHERE question_id IN (SELECT …)`; MySQL cannot select from the table it deletes from in a subquery, so it uses a multi-table `DELETE t FROM t JOIN qa_questions …` (`purgeChildren`).

## Single sign-on and provisioning

OIDC and SAML end in the same place: `upsertSSOUser` links the identity to an account (by subject, then by e-mail if allowed) and applies the mapped role. SAML keeps no in-memory state per login: the request ID lives in the `saml_requests` table (consumed once) and in a signed cookie, and seen assertion IDs live in `saml_assertions` until they expire. The maintenance loop purges both, and refreshes the IdP metadata every `metadata_refresh`.

```mermaid
sequenceDiagram
  participant B as Browser
  participant P as Plenum
  participant I as IdP
  B->>P: GET /api/v1/auth/saml/start
  P->>P: store request ID, sign cookie(ID, RelayState)
  P-->>B: 302 IdP?SAMLRequest=…&RelayState=…
  B->>I: authenticate
  I-->>B: auto-submit form
  B->>P: POST /api/v1/auth/saml/acs (SAMLResponse, RelayState, cookie)
  P->>P: check cookie + RelayState, parse strictly, verify signature,<br/>consume request ID, record assertion ID, map attributes
  P-->>B: 303 /dashboard + session cookie
```

SCIM (`/scim/v2/`, `internal/server/scim*.go`) works on the same `users` table. The extra SCIM attributes (`userName`, `externalId`, name parts) are in `scim_users`. Groups are reached only through the `store.SCIMGroupDirectory` interface (`CreateSCIMGroup`, `GetSCIMGroup`, `ListSCIMGroups`, `UpdateSCIMGroup`, `DeleteSCIMGroup`, `AddSCIMGroupMembers`, `RemoveSCIMGroupMembers`, `UserSCIMGroups`). The default implementation is the `scim_groups` and `scim_group_members` tables in `internal/store/scim.go`. `Server.SetSCIMGroupDirectory` can swap in another implementation, for example an adapter onto the operator groups (`store.GroupDirectory`, below), without touching the SCIM handlers. After each group or membership change, the affected users' roles are recomputed from `scim.group_role_mapping`.

List requests load a snapshot of users and groups and filter it in memory. This bounds the work per request and keeps SCIM filters away from SQL entirely; it is fine for the thousands of operator accounts Plenum targets.
## Units, groups and directory sync

Organisational units (`org_units`, a tree of at most 5 levels), home units (`user_units`), unit admins (`unit_admins`), operator groups (`operator_groups`, `group_members`) and group grants (`presentation_group_access`) are in `internal/store/units.go`. All permission decisions stay in `internal/auth`: `auth.Allowed` for presentations (with the strongest of user and group grants, plus `UnitScope` read access for unit admins) and `auth.CanAdminUser` for accounts. `internal/server/org.go` builds an `auth.Actor` (role plus administered units) per request and computes unit paths from the tree.

The server reads groups through the small `store.GroupDirectory` interface (`GetGroup`, `ListGroups`, `GroupsOfUser`, `ListGroupMembers`), implemented by `*store.Store`. A SCIM 2.0 provisioning endpoint (with its own `scim_groups` tables) can map onto it in either of two ways:

* **Sync:** each SCIM Group upsert writes `operator_groups` (keyed by a link table `scim_groups.id → operator_groups.id`, or an `external_id` column) and replaces `group_members` from the SCIM `members` list (SCIM user IDs resolved to Plenum user IDs). Grants in `presentation_group_access` keep referring to the stable Plenum group ID, so renames and membership changes from the IdP apply immediately and deleting the SCIM group removes its grants. A unit can come from an enterprise extension attribute (for example `urn:…:plenum:unit`) or from the group name prefix.
* **Adapter:** implement `GroupDirectory` over the SCIM tables directly and pass it to the server instead of the store; only the admin UI's group editing would then be read-only for synced groups.

Exam mode (`internal/server/participant_sso.go`) reuses the OIDC relying party (`auth.(*OIDC).ParticipantExchange`) and the operator callback URL, routed by a separate signed state cookie; only `participant_sso` (presentation, pseudonym, admitted) is persisted.

## Request pipeline

`middleware` (every request) → optional per-IP API rate limit → `ServeMux` route (Go 1.22 patterns) → `requireAuth` / `requirePerm` (session cookie, CSRF, MFA state, role permission) → handler → ownership check (`auth.CanOnPresentation`) → domain call → JSON response or `fail()` error mapping.

The participant routes use `withParticipant`: join code → presentation → session, followed by verification of the participant token.

## Startup and shutdown

1. Load and validate the configuration file. Load or create `secret.key` and, if configured, the audit signing key.
2. Open the database and run migrations. Lay the [admin settings](#server-settings-admin--settings) stored there over the file and validate the result (an invalid set falls back to the file with an error in the log). Build the logger.
   Migrations run forward only, one transaction each, under a database lock on PostgreSQL and MySQL so cluster nodes that start together do not race; a schema newer than the binary is refused (see [UPGRADING.md](UPGRADING.md#database-migrations)). Load templates. Create the live manager and the HTTP server.
3. Create the bootstrap admin if the user table is empty.
4. Bind the listener and load TLS. With `server.tls`, `internal/certreload` serves the pair through `tls.Config.GetCertificate`: it looks at both files at most every 30 s (and on `SIGHUP`) and swaps in a renewed pair only when it loads completely; otherwise the previous pair stays and the `tls_cert` set-up check reports the reason.
5. **Apply the sandbox:** no_new_privs → drop capabilities → Landlock → seccomp. Nothing after this point needs new files outside the allowed paths, new privileges, or `execve`.
6. Serve. Notify systemd (`READY=1`). The maintenance job (retention, trash purge, approval expiry, audit anchor) runs every `purge_interval`; the settings watcher checks the admin settings version every `admin_settings.poll_interval` (2 s by default).
7. On SIGTERM: `STOPPING=1`; in cluster mode drain the live manager (see [Scale-out](#scale-out)); cancel the base context (this ends SSE streams), `http.Server.Shutdown`, close the live manager (flush), close the bus and the database.

## Server settings (Admin → Settings)

Administrators change the configuration at run time; the file stays the
base. `config.Source` keeps the file's bytes (with `${ENV}` expanded and
`*_file` secrets read once, before the sandbox), and the effective
configuration is always rebuilt the same way:

```
config.Default() ← file ← overlay (config_overlay rows) → finalize/validate
```

* **Schema.** `config.Schema()` lists every key with its kind (found by
  reflection), enum, unit, whether it is secret, needs a restart, is
  risky, or is read-only and why. `TestSchemaComplete` walks `Config` and
  fails for a key that is missing; `TestSchemaTranslated` checks the
  labels and help texts of every language.
* **Storage.** `config_overlay` holds one JSON value per key (secrets
  sealed); `config_overlay_version` is a single row incremented by every
  change in the same transaction, which gives optimistic concurrency
  (`UPDATE … WHERE version=?`) and a cheap change signal.
* **Applying.** The server keeps the parts built from the configuration
  (CSP, trusted proxies, OIDC and SAML clients, SCIM, rate limiters, AI
  client, integrations, LTI, compliance) in one immutable `dynamic` value
  behind an `atomic.Pointer`; handlers read it once per use. A change
  builds a new one, reusing every component whose settings did not change
  (so rate-limit buckets and LTI key caches survive unrelated edits), and
  swaps it in. Components outside it are told directly: the live engine's
  moderation filter and breakdown threshold, the mail sender. Keys marked
  *restart* keep the value the process started with and are reported as
  pending.
* **Cluster.** Each node polls the version every `admin_settings.poll_interval` (two seconds by default) and, when it
  changed, loads the overlay, validates it against its own file and
  applies it the same way. `plenum settings reset` writes the overlay
  without a version check; running nodes pick it up the same way.

## Deployment

Plenum is one static binary in a distroless image (`deploy/docker/Dockerfile`). On a host it runs under the hardened systemd unit with AppArmor or SELinux (`deploy/systemd`, `deploy/apparmor`, `deploy/selinux`). On Kubernetes the Helm chart (`deploy/helm/plenum`) or the kustomize manifests (`deploy/kubernetes`) run it as a Deployment with a read-only root filesystem, no capabilities, and a seccomp allow-list and AppArmor profile that match the systemd unit, so the in-process sandbox has the same outer layer everywhere. With more than one replica the chart turns on cluster mode and requires PostgreSQL or MariaDB and Redis or NATS. See [KUBERNETES.md](KUBERNETES.md).

## Scaling

A single node handles thousands of concurrent participants per presentation. The costs per tick are O(subscribers) channel sends of a shared byte slice, plus one tally per changed session. `cmd/plenum-loadtest` exercises this (see [TESTS.md](TESTS.md#load-testing)).

Beyond one node, see [Scale-out](#scale-out). Other limits:

* **SQLite** serialises writes. The batched writer makes this fine for a single node, but use PostgreSQL or MariaDB for larger installations (and for scale-out).
* **Rate limits are per node** unless `rate_limit.shared` is on (see [Shared rate limits](#shared-rate-limits)).

## Scale-out

With `cluster.enabled` ([CONFIG.md](CONFIG.md#cluster)), several nodes run behind any load balancer, with no sticky sessions. They share the database (PostgreSQL or MySQL/MariaDB), the master secret and a pub/sub bus (Redis or NATS). Each node serves everything on its one port; `advertise_url` tells the others how to reach it. With `cluster.enabled: false` none of this code runs: no lease queries, no bus, no proxying, no extra headers.

**Ownership.** Each loaded presentation is owned by exactly one node, which holds a lease row in `live_leases` (`presentation_id`, `node_id`, `addr`, `expires_at`, `epoch`). The first node that needs a session takes the lease with a conditional `UPDATE` (free or expired rows only) or an `INSERT`; it reads the row back instead of trusting "rows affected", so it behaves the same on all three dialects. Every take-over increments `epoch`. The owner renews all its leases in one statement every `lease_ttl/3`. Everything else is the single-node engine unchanged: the owner holds the session in memory, tallies, persists and serialises frames.

**Fencing.** A node only acts on a session while its local copy of the lease is valid: the time before the acquire or renew plus `lease_ttl` minus a margin of `lease_ttl/5`. A node that cannot renew (database down, long pause) stops using the session before any other node can take it: it drops the session without saving, closes its streams for a reconnect, and further requests get `503`. State saves check the lease too.

**Routing.** The middleware maps a request to its presentation (path id, join code, `POST /api/v1/join` body, remote or embed token) and looks up the lease (cached for at most a second):

* **No owner, or this node:** handled locally; the handler takes the lease if needed.
* **Owned elsewhere, not a stream:** proxied to the owner's `advertise_url` with a signed `X-Plenum-Forwarded` header (node, time, method, path and client IP under an HMAC key derived from the secret) and `X-Plenum-Client-Ip`. Every node strips both headers from incoming requests and trusts them only when the signature is valid and less than 30 s old. A forwarded request is never forwarded again; if its target is not the owner (any more), it gets `503` with `Retry-After: 1`. The per-IP API limit is applied by the first node only; other limits use the forwarded client IP. Editor presence streams are proxied too, so all editors of a presentation meet on one node.
* **Owned elsewhere, a stream** (participant, presenter, remote and embed SSE/WebSocket): authorised **locally** (participant tokens, operator sessions, remote/embed link keys from the persisted state), then served from a **relay**.

**Fan-out.** The owner publishes each serialised frame once per audience to `plenum.f.<presentation>` — only for audiences that some node has asked for, so a presentation with all clients on the owner costs nothing extra. A node's relay subscribes, caches the latest frame per audience and hands it to its local subscribers with the usual one-slot semantics. Relays report their subscriber counts (`interest`) to the owner on `plenum.n.<owner>` on every change and every `lease_ttl/3`; the owner adds them to the online count and drops counts that are not refreshed within `lease_ttl`. The owner sends a heartbeat (`alive`) to relays; a relay that hears nothing for `lease_ttl` re-reads the lease and follows the new owner or closes its streams.

**Bus messages** are `PB1 | kind | time | node | payload | HMAC-SHA256`, keyed by a key derived from the master secret, and the MAC covers the subject. Receivers drop messages with a bad MAC, older than 60 s, from the future, or from themselves. The bus is never trusted with authority: a forged message cannot change state, only nodes holding the secret can publish valid frames.

**Moves.** On SIGTERM a node drains before shutting down: `/readyz` returns `503`, new loads are refused, every session is saved and the write queue flushed, leases are released, relays are told `gone`, and all streams close **without `bye`** (SSE just ends, WebSocket closes with 1012 "service restart"). Clients reconnect through the load balancer and another node takes the session over at once from the database. After a crash, the lease expires after `lease_ttl`; relays notice the missing heartbeat, close their streams, and the next request takes over. As on a single node, presenter state since the last save (`persist_interval`) and, in `fast` mode, answers from the last write interval can be lost in a crash; in `durable` mode an answer whose receipt said *saved* is committed. A proxied answer request waits on the owner node for the commit, and the owner's receipt (`200` saved, `202`, `503 not_saved`) travels back through the proxy unchanged.

**Load testing.** [LOADTEST.md](LOADTEST.md) describes the cluster load test (`cmd/plenum-loadtest`, `scripts/loadtest-cluster.sh`, the Kubernetes Job in `deploy/kubernetes/loadtest`), the measured baselines and the 50 000-participant procedure.

**Operations.** `/healthz` is liveness; `/readyz` in cluster mode needs the database and the bus and reports the node id. Metrics: `plenum_cluster_leases`, `_relays`, `_relayed_subscribers`, `_frames_published_total`, `_frames_relayed_total`, `_proxied_requests_total{outcome}`, `_forward_rejected_total`, `_bus_up`, `_bus_publish_errors_total`, `_bus_receive_errors_total`, `_bus_bad_mac_total`, `_lease_renew_errors_total`, `_leases_lost_total`. The admin overview lists the leases of all nodes.

**Limits** (see also [SECURITY.md](SECURITY.md#inter-node-trust)):

* The admin "live sessions" list and the dashboard's live badges show this node's sessions; the cluster lease list in the overview shows all.
* Node clocks must be in sync (NTP); leases and message ages are wall-clock times.
* A frame must fit the bus (NATS `max_payload`, 1 MiB by default). Bus traffic is signed, not encrypted: use `rediss://`/`tls://` on untrusted networks.
* Editor presence follows the lease owner, so it is reset when a session moves.
* [Rehearsal and demo runs](#rehearsal-and-demo-runs-sandbox) are node-local and end when their node drains or fails.
* After a lease loss, a few queued answer writes of the old owner may still reach the database.
* Rate limits are per node unless `rate_limit.shared` is on ([Shared rate limits](#shared-rate-limits)); the per-IP WebSocket connection cap is always per node.

### Shared rate limits

With `rate_limit.shared` ([CONFIG.md](CONFIG.md#shared-rate-limits-rate_limitshared)) every limiter (login, join, code misses, respond, Q&A, upvotes, reactions, API, search, password reset, AI, DSAR and exports, SCIM, "Present in Plenum") keeps its token buckets in Redis, so all nodes share one budget per key. It does not need cluster mode, and it uses the bus's connection pool when `rate_limit.redis` is not set separately.

* **Keys:** `plenum:rl:<limiter>:<hash>`, where the hash is HMAC-SHA256 of the limiter name and the key (IP address, participant id, user id, e-mail address) under a key derived from `auth.secret_key`, truncated to 128 bits. Redis never sees the clear-text key.
* **Bucket:** a hash (`tokens`, `ts`) updated atomically by one Lua script (`EVALSHA`, falling back to `EVAL` after a Redis restart or `SCRIPT FLUSH`). It refills exactly like the in-memory limiter (rate per minute, burst, start full) and takes its time from the Redis server (`TIME`), so node clocks do not matter. The hash expires (`PEXPIRE`) when it would have refilled completely, so idle keys cost nothing. "Is this key exhausted" checks (the join-code miss budget) are read-only.
* **Failure policy: fail to local.** Each call has a 100 ms timeout. When Redis is unreachable, slow or returns an error, the limiter decides with its node-local in-memory bucket, so limits stay in force per node: never open (no limit), never closed (everything refused). After an error the node stays local for 1 s, so an outage adds no latency to requests, and then tries Redis again: recovery is automatic. One warning is logged per minute at most, and one line on recovery. `/readyz` does not depend on this Redis.
* **Metrics:** `plenum_ratelimit_shared_requests_total`, `plenum_ratelimit_shared_errors_total`, `plenum_ratelimit_shared_fallbacks_total` (decisions made locally) and `plenum_ratelimit_shared_up` (0 after an error until the next success). Alert on `rate(plenum_ratelimit_shared_fallbacks_total[5m]) > 0`. The same counters, a live `PING`, the fallback state and the last error (URL credentials redacted) are in **Admin → Overview** (`rate_limits` in `GET /api/v1/admin/overview`).
* **Not shared:** the per-IP WebSocket connection counter. It bounds the sockets a client holds on one node (memory, file descriptors), which is the right unit, and a shared counter would leak slots when a node dies with connections open. Account lockout is in the database and was always shared.
