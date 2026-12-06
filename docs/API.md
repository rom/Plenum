# Plenum HTTP API (v1)

All endpoints are served by one binary. JSON bodies use UTF-8. Every API path starts with `/api/v1/`, except health, metrics, the theme stylesheet and media.

Contents

1. [Conventions](#conventions) — errors, auth, CSRF, limits, rate limits
2. [Health & monitoring](#health--monitoring)
3. [Participant API](#participant-api) — join, stream, respond, Q&A, reactions
4. [Realtime protocol (SSE)](#realtime-protocol-sse)
5. [Operator authentication](#operator-authentication) — login, MFA, OIDC, SAML
6. [Presentations](#presentations) — CRUD, import/export, templates, conversion
7. [Live control](#live-control)
8. [Results & export](#results--export)
9. [Media](#media)
10. [Administration](#administration) — users, audit, overview
11. [AI assistant](#ai-assistant) — optional question drafts, summaries, follow-ups
12. [SCIM 2.0 provisioning](#scim-20-provisioning)
13. [Compliance](#compliance) — data exports, retention, trash, approvals, legal holds, audit integrity
14. [Data model reference](#data-model-reference)

---

## Conventions

### Error envelope

Every error has the same shape:

```json
{ "error": { "code": "invalid", "message": "a question is required", "field": "slides[0].title" } }
```

`field` appears only on validation errors. `message` is safe to show to end users. Internal errors never leak details.

| HTTP | `code` | When |
|---|---|---|
| 400 | `invalid` | Validation failed (`field` is set). |
| 400 | `bad_request` | Malformed JSON, wrong `Content-Type`, unknown fields or trailing data. |
| 400 | `bad_action` | Unknown or impossible presenter action. |
| 400 | `password_policy` | The new password does not meet the policy. |
| 400 | `mfa_not_enrolled`, `mfa_setup_required` | MFA flow misuse. |
| 401 | `unauthenticated` | No or expired operator session. |
| 401 | `invalid_credentials`, `invalid_code` | Wrong password or wrong TOTP code. |
| 401 | `rejoin` | Participant token missing or invalid, or the participant is unknown. The client should call `POST /api/v1/join` again. |
| 403 | `csrf` | The `Origin` is not accepted or `X-CSRF-Token` is missing or wrong. |
| 403 | `mfa_required` | Logged in but MFA is not completed. |
| 403 | `mfa_policy` | Cannot disable MFA because your role requires it. |
| 403 | `forbidden` | Role lacks the permission (this is also audited). |
| 403 | `four_eyes` | You cannot approve or reject your own deletion request. |
| 404 | `not_found`, `disabled` | Unknown resource or route, or someone else's presentation; a disabled feature (OIDC, password login, metrics). |
| 405 | `method_not_allowed` | Non-GET request to a non-API path. |
| 409 | `closed` | The presentation is not running. |
| 409 | `not_current` | The answer is for a slide that is no longer active. |
| 409 | `locked` | Voting is locked by the presenter. |
| 409 | `time_up` | The quiz timer expired (1.5 s grace is allowed for network latency), or the participant's own [countdown](#countdowns) in a self-paced survey (3 s grace). |
| 409 | `already_answered` | A second answer to a quiz question. |
| 409 | `limit` | Maximum word-cloud/open-text entries per participant or per slide, or the Q&A cap. |
| 409 | `qa_disabled` | Q&A is not enabled for this presentation. |
| 409 | `qa_not_open`, `qa_closed` | Asking or voting before the Q&A opening hours begin (`qa_opens_at`) or after they end (`qa_closes_at`). |
| 409 | `not_on_path` | Self-paced survey with skip logic: the slide is not on this participant's path (decided from their own answers). |
| 409 | `teams_disabled` | Team play is not enabled for this presentation. |
| 409 | `teams_locked` | Teams are locked because the quiz has started, or teams are assigned automatically. |
| 409 | `stale` | Optimistic locking failed (`expect_updated_at` mismatch). |
| 409 | `conflict` | Unique constraint violated, for example a duplicate e-mail address. |
| 409 | `self`, `last_admin` | Cannot demote, disable or delete yourself or the last administrator. |
| 409 | `legal_hold` | The target is under legal hold and cannot be deleted, erased or purged. |
| 409 | `retention_locked` | Per-presentation retention is switched off. |
| 409 | `decided`, `released` | The deletion request was already decided, or the legal hold already released. |
| 410 | `expired` | The deletion request expired. |
| 413 | `too_large` | The body exceeds the endpoint limit. |
| 415 | `unsupported` | The upload is not PNG, JPEG, GIF or WebP, or its dimensions are too large. |
| 422 | `rejected` | Text blocked by the profanity filter (block mode) or an offensive nickname. |
| 422 | `unsupported`, `empty` | Conversion input could not be read. |
| 429 | `rate_limited` | Rate limit exceeded. A `Retry-After` header is set. |
| 500 | `internal` | Unexpected error, logged with the request ID. |
| 503 | `busy` | The write queue is full or there are too many streams. `Retry-After` is set; retry with backoff. |
| 503 | `full` | The presentation reached `live.max_participants`. |

Every response carries an `X-Request-Id` header. Use it to find the request in the server logs.

### Request bodies

* `Content-Type` must be `application/json` when it is set.
* Unknown fields are rejected, and so is any data after the JSON object.

### Operator authentication & CSRF

* Operators (admins, presenters, analysts) authenticate with the `plenum_session` cookie: `HttpOnly`, `SameSite=Strict`, and `Secure` when `auth.cookie_secure` is set.
* **Every non-GET operator request** must send `X-CSRF-Token: <csrf>`. The value comes from `GET /api/v1/auth/me` or from the login response.
* A browser `Origin` header, when present, must match the request host or `server.public_url`.

### Participant authentication

* Participants never log in. `POST /api/v1/join` returns a signed **participant token**: an HMAC-SHA256 over `presentationID:participantID`, bound to one presentation.
* Send the token as `X-Participant: <token>` on every participant request.
* The realtime stream (EventSource cannot set headers) and other `GET` endpoints also accept it as `?t=<token>`. Query strings are never logged.

### Idempotency keys

`POST …/respond` and `POST …/questions` accept an optional `Idempotency-Key` header. It is a client-generated id for one action: **16–64 characters of `A–Z a–z 0–9 - _`** (the web app sends 24 random characters). Use a new key for every new action, and the **same** key when you resend it.

* A key the server has already accepted from the same participant is **not applied again**. The response is the original one (`200` receipt or `201` question) with the header `Idempotency-Replayed: true`. This makes a retry after a lost response safe even where several entries are allowed (word cloud, open text, Q&A).
* Keys are scoped to the participant: the same key from another participant is a different action.
* A malformed key, or more than one `Idempotency-Key` header, is refused with `400 invalid` (`field: "Idempotency-Key"`). It is never silently ignored.
* Failed requests are not remembered, so a retry after `busy`, `locked` and so on is evaluated again.
* Answer keys are stored in the database together with the answer, in the same transaction. The server keeps each participant's 16 most recent answer keys in memory and reads them back after a restart, so a resent answer is recognised even after a crash. A resent answer whose write failed (`503 not_saved`) is written again; see [Answer receipts](#answer-receipts).
* For questions, each session remembers its most recent keys (4096 by default, oldest forgotten first), so memory stays bounded. Word-cloud and open-text entries and Q&A questions created with a key also get an id **derived from the key** (SHA-256 of presentation, participant and key). The server therefore still recognises their retries after the key has left memory, or after a restart.
* Without the header the endpoints behave as before. A reused key with a different body returns the original result.
* `nickname` and question votes set a value, so they are idempotent without a key.

### Limits

| Endpoint | Body limit |
|---|---|
| Participant answers | `server.max_body_bytes` (64 KiB) |
| Q&A question | 8 KiB (question text ≤ 500 characters) |
| Presentation save or import | 2 MiB |
| PPTX or outline conversion | 50 MiB / 512 KiB |
| Media upload | `media.max_bytes` (5 MiB) |

Content limits: ≤ 200 slides, ≤ 30 options, title ≤ 300 and label ≤ 200 characters, nickname ≤ 32 characters.

### Rate limits

The defaults are listed in [CONFIG.md](CONFIG.md#rate_limit).

| Limiter | Key | Applies to |
|---|---|---|
| `api` | IP | All `/api/*` except `/api/v1/live/*` |
| `join` | IP | `POST /api/v1/join` |
| `respond` | participant | answers |
| `qa` | participant | questions, nicknames |
| `upvote` | participant | votes on questions |
| `react` | participant | reactions (120/min) |
| `login` | IP / user | login, MFA verify |

---

## Health & monitoring

| Method & path | Auth | Description |
|---|---|---|
| `GET /healthz` | none | Liveness: `{"status":"ok"}` |
| `GET /readyz` | none | Readiness (database ping within 2 s): `{"status":"ready","database":"up"}`, or `503` with `{"status":"unavailable","database":"down"}` |
| `GET /metrics` | optional bearer (`metrics.token`) | Prometheus text format 0.0.4 |
| `GET /api/v1/info` | none | Branding and capabilities used by the login and join pages |
| `GET /api/v1/themes` | none | All themes with their colours, decoration and optional suggested `font`, `frame` and `layout` |
| `GET /theme.css` | none | Generated CSS custom properties per theme (`[data-theme="…"]`) |
| `GET /api/v1/admin/overview` | `system.overview` | See [Administration](#administration) |

`/api/v1/info` response:

```json
{
  "product_name": "Plenum", "logo_url": "", "primary_color": "#5B5BF7", "accent_color": "#FF7A59",
  "default_theme": "light", "default_font": "inter", "background_image": "",
  "support_url": "", "privacy_url": "", "public_url": "https://plenum.example.se",
  "local_login": true, "oidc": "Single sign-on", "version": "v0.1.0",
  "themes": ["light", "dark", "..."], "fonts": ["inter", "atkinson", "..."],
  "frames": ["none", "rounded", "card", "polaroid", "neon", "glass"], "layouts": ["classic", "split", "focus", "minimal"],
  "languages": ["en", "sv", "nb", "da", "fi"],
  "slide_types": ["multiple_choice", "word_cloud", "open_text", "scale", "ranking", "points", "number", "matrix", "pin", "form", "quiz", "leaderboard", "qa", "content"],
  "data_region": "EU", "mail": true, "password_reset": true,
  "answer_durability": "durable"
}
```

`answer_durability` is the server's default receipt mode (`durable` or `fast`).

`oidc` is the SSO button label, or `""` when OIDC is disabled. `mail` tells whether e-mail is configured (invitations, share notifications); `password_reset` whether "Forgot password?" is available (mail configured and password login on).

Metrics exported:

| Metric | Type |
|---|---|
| `plenum_http_requests_total{route,code}` | counter |
| `plenum_http_request_duration_seconds{route}` (excludes streams) | histogram |
| `plenum_live_sessions`, `plenum_live_active_sessions`, `plenum_live_participants`, `plenum_live_subscribers` | gauge |
| `plenum_live_responses_total`, `plenum_live_broadcasts_total`, `plenum_live_dropped_frames_total` | counter |
| `plenum_live_write_queue_depth` | gauge |
| `plenum_live_writes_total`, `plenum_live_writes_failed_total` | counter |
| `plenum_db_open_connections`, `plenum_db_in_use_connections` | gauge |
| `plenum_db_wait_count_total` | counter |
| `plenum_uptime_seconds` | gauge |
| `plenum_streams_open` (SSE and WebSocket connections on this node, relayed ones included), `plenum_goroutines` | gauge |

---

## Participant API

No login, ever. `{code}` is the numeric join code. Spaces, hyphens and non-breaking spaces are stripped, so `123 456` works.

### `POST /api/v1/join`

Request:

```json
{ "code": "123456", "token": "<previous token, optional>" }
```

If `token` is valid for this presentation, the same participant is resumed: earlier votes are kept and double voting is not possible.

Response `200`:

```json
{
  "token": "qx2g…:igp4….yNVp…",
  "participant": "igp478a3dxxhydjs",
  "code": "623934",
  "title": "Nordic quiz",
  "settings": { "theme": "midnight", "font": "space", "background": "", "frame": "none", "layout": "classic",
                "logo": "", "primary_color": "", "accent_color": "", "pace": "presenter",
                "results_on_phones": false, "qa_enabled": false, "language": "en",
                "nicknames": true, "reactions": true },
  "mine": { "nickname": "Brave Otter", "answers": {}, "entries": {}, "votes": [], "score": 0 }
}
```

Archived presentations and unknown codes return `404`. `code` is normalised before the lookup: case-insensitive, spaces, dashes and dots ignored, full-width digits accepted (`biology-7` is `BIOLOGY7`). A code a presentation gave up less than `live.code_quarantine` ago still resumes a participant whose `token` belongs to that presentation (nobody new is admitted with it). For the 12-digit code of a [rehearsal or demo run](#rehearsal-and-demo-runs) the response also has `"rehearsal": "rehearsal"` (or `"demo"`); phones then show that answers are not kept.

### QR-only join (`settings.join_qr_only`)

QR-only presentations do not admit anyone by code alone: `POST /join`, `GET /access/{code}` and `GET /participant/sso/start` answer exactly like an unknown code (`404`, counted against the code-miss budget) unless the request carries a join pass cookie, a valid participant `token` for the presentation, or the exam-mode participant cookie.

* The big screen's QR code encodes `<public_url>/q#<token>`: 16 characters of the pseudonym alphabet (80 bits), only its HMAC is stored. The token is in the fragment, so it is never sent in a request line, a log or a `Referer`; `/q` is served with `Referrer-Policy: no-referrer`.
* `POST /api/v1/join/qr` `{"token": "…"}` → `200 {"code"}` and sets the join pass cookie `plenum_jqr_<presentation id>` (signed, HttpOnly, `SameSite=Lax`, `Path=/api/v1`, 12 hours). The page then joins with the code as usual. Unknown, rotated or malformed tokens → `404 not_found`, under the join rate limit and the code-miss budget.

### `POST /api/v1/qr`

`{"url": "…"}` → `{"qr": "data:image/svg+xml;base64,…"}`: the QR code of a join link of this server, `<public_url>/q#<token>` or `<public_url>/j/<CODE>` (anything else → `400 invalid`). The link travels in the body so it never lands in an access log. Used by the big screen, the presenter console and the phone remote for QR-only links.

When the presentation has a [schedule](#scheduled-sessions) with a current or next start, the response also has `"schedule": {"status": "upcoming"|"open", "starts_at", "ends_at"?, "server_time"}` (Unix milliseconds); phones show a countdown before the start. `GET /api/v1/live/{code}/schedule` (participant token) returns `{"schedule": … | null}` to refresh it. Never set for rehearsal runs.

### Exam mode (`participant_access: sso`)

For presentations with `settings.participant_access: "sso"`, `POST /join` and every `/live/{code}/…` route answer `403 sso_required` (or `403 sso_unavailable` when OIDC is not configured) unless the request carries the signed participant cookie `plenum_psso_<presentation id>` and, after joining, the participant token belongs to the same pseudonym. Open presentations are unaffected.

* `GET /api/v1/access/{code}` → `{participant_access, title?, provider?, available, domains, groups_required, signed_in, privacy_url?}`: what the join page shows before sign-in (`participant_access` is `open`, `sso` or `lti`; title, provider and domains only for `sso`; for `lti`, `available` says whether the LMS integration is enabled).
* `GET /api/v1/participant/sso/start?code=` → `302` to the identity provider (or back to `/j/<code>` for open presentations, and to `/j/<code>?sso=failed` when sign-in is unavailable). The IdP returns to `/api/v1/auth/oidc/callback`, which sets the participant cookie and redirects to `/j/<code>?sso=ok`, `?sso=denied` (domain or group not allowed) or `?sso=failed`. Uses the join rate limit and the code-miss budget.

### LMS-only presentations (`participant_access: lti`)

For presentations with `settings.participant_access: "lti"`, `POST /join` and every `/live/{code}/…` route answer `403 lti_required` unless the participant token was issued by an LMS launch (see [LMS (LTI 1.3)](#lms-lti-13)): `POST /join` takes it in `token` and answers with a participant token that keeps the LTI binding; later requests send it in `X-Participant` as usual (or `?t=` for the stream). The participant id is a pseudonym of the platform's user id. Ordinary participant tokens for the same id are refused.

### `GET /api/v1/live/{code}/stream`

A Server-Sent Events stream of `ParticipantFrame` snapshots. See [Realtime protocol](#realtime-protocol-sse).

### `GET /api/v1/live/{code}/ws`

The same frames over WebSocket (see [Realtime protocol](#realtime-protocol-sse)). Token as `?t=`. `404` when `server.websocket.enabled` is false.

### `GET /api/v1/live/{code}/state`

The current `ParticipantFrame`, as a REST fallback for clients that cannot keep a stream open.

### `GET /api/v1/live/{code}/me`

The participant's own data (`MyAnswers`), used to restore the answer receipts ("saved" or "sent") after a reconnect:

```json
{ "nickname": "Brave Otter",
  "answers": { "<slide_id>": { "choices": ["b"] } },
  "entries": { "<slide_id>": 2 },
  "votes": ["<question_id>"],
  "score": 950 }
```

`answers` holds choice, scale, ranking, points, number, matrix, pin and form answers for the current round. `entries` counts word-cloud and open-text submissions. `votes` lists the Q&A questions this participant has upvoted.

Two optional fields:

* `path` (audience pace only): the slide ids this participant's skip logic leads through, in order, computed by the server from their answers. See [Skip logic](#skip-logic-branching).
* `team` (team play only): the id of the participant's team.
* `quiz`: per answered quiz slide, once revealed (or after moving on), `{score, correct?, partial?}`: the points earned and whether the answer was fully or partly correct. A graded free-text answer's `grade` (`{status, points, comment?, auto?}`) is likewise only included after the reveal.
* `countdowns` (audience pace only): the participant's own [countdowns](#countdowns) in the current rounds, by slide id (`CountdownView`, see [`POST /api/v1/live/{code}/countdown`](#post-apiv1livecodecountdown)), so a reloaded phone shows the same clock.

And two about receipts:

* `durability`: `durable` or `fast`, the receipt mode of this presentation.
* `unsaved`: slide ids whose current-round answer the server has accepted but not yet saved (durable mode only; omitted when empty).

### `POST /api/v1/live/{code}/respond`

```json
{ "slide_id": "dgawh7mft647vr5i", "answer": { "choices": ["b"] } }
```

Which `answer` field to send depends on the slide type (see [Answer](#answer)). Response `200` (`Receipt`):

```json
{ "slide_id": "dgawh7mft647vr5i", "round": 0, "remaining": 2, "pending": false, "version": 412, "durability": "durable", "saved": true }
```

* `saved: true`: the answer is stored in the database (see [Answer receipts](#answer-receipts)).
* `durability`: the receipt mode for this presentation, `durable` or `fast`.

* `remaining`: how many more word-cloud or open-text entries this participant may submit.
* `pending: true`: text moderation is on, so the entry waits for approval before it appears.
* `answer` (puzzle types only): the answer as the server stored it, so the phone can show it: a crossword's merged `clues` with the `solved` clue ids, a bingo's `marks` with `bingo: true` only when a claimed bingo was accepted (a refused claim is not an error: the receipt says `bingo` false), and the server's `start_at` / `done_at` times.
* `version`: the session version once the answer is applied; the first realtime frame with a `version` at least this high includes it (used by `plenum-loadtest` to measure the vote round trip).
* `next` (audience pace only): the slide the server sends this participant to after this answer, or `"@end"` when the survey is over.

Semantics:

* Multiple choice, image choice, scale, ranking, points, number, slider, matrix, pin and form answers **replace** the participant's earlier answer, so people can change their mind (a form can be edited and resubmitted).
* Number guesses and sliders with a target are closed (`locked`) once the presenter reveals the correct value.
* Form text answers go through the profanity filter (`rejected` in block mode, masked in mask mode).
* Quiz answers are accepted **once** and scored at answer time.
* Word-cloud and open-text submissions **append** until `max_entries` is reached.
* In audience pace, an answer to a slide whose [countdown](#countdowns) starts automatically and closes answers is refused with `time_up` once the participant's own countdown (plus 3 s) has passed. A resent answer that was accepted in time (same `Idempotency-Key`) is still confirmed.
* In audience pace with skip logic, an answer to a slide that is not on the participant's path is refused with `not_on_path`. Going back to earlier slides on the path is always allowed; a changed answer can change the rest of the path.
* With team play on, a participant without a team who answers a quiz question is put into the smallest team.
* Errors: `closed`, `not_current`, `locked`, `time_up`, `already_answered`, `limit`, `rejected`, `not_on_path`, `invalid`, `busy`, `rejoin`.
* Send an [`Idempotency-Key`](#idempotency-keys) so that a resent answer is counted once.

#### Answer receipts

The server's receipt mode is `live.durability` ([CONFIG.md](CONFIG.md#live)). Presentations in exam mode (`participant_access: sso`), LMS-only presentations (`participant_access: lti`) or with `settings.durable_answers: true` always use `durable`.

| Status | Body | Meaning | What a client should do |
|---|---|---|---|
| `200` | receipt, `saved: true` | Durable mode: the answer is committed to the database | Done; forget the answer |
| `202` | receipt, `saved: false` | Durable mode: the answer counts, but the write did not commit within `live.commit_timeout` | Keep it; resend with the same key later (it then waits for the same write) |
| `200` | receipt, `durability: "fast"`, `saved: false` | Fast mode: the server has the answer in memory; a crash can still lose it | Done (the receipt never claims more) |
| `503` | `not_saved`, `Retry-After` | The database write failed; the answer is not saved | Resend with the same key; it is written again |
| `409` | `superseded` | A resent answer whose write had failed was replaced by a newer answer from the same participant | Done; the newer answer counts |

Errors that are not about saving (`closed`, `locked` and so on) are as above.

### `POST /api/v1/live/{code}/countdown`

Audience pace only: tells the server that the participant opened a slide whose [countdown](#countdowns) starts automatically, and returns the participant's own countdown.

```json
{ "slide_id": "<slide id>" }
```

Response (`CountdownView`):

```json
{ "slide_id": "q1", "duration": 60, "started_at": 1796227116577, "deadline": 1796227176577, "server_time": 1796227116577, "lock": true }
```

* The first call in the slide's round starts the countdown on the server's clock; later calls (a reload, another tab) return the same deadline. The start is stored; in durable mode (`live.durability`) the response waits for that write, at most `live.commit_timeout`, and returns the deadline either way. The body has only `slide_id`: other fields, such as a start time, are refused with `400`. Count down with `deadline` and the offset between `server_time` and the device's clock.
* `lock` is true when answers close at zero; the server then refuses answers that arrive after `deadline` plus 3 s (`409 time_up`). Without an earlier call, the participant's first answer starts the countdown.
* Errors: `not_current` (not a self-paced slide with an automatic countdown, hidden, or unknown), `not_on_path`, `closed`, `rejoin`, `rate_limited` (shares the answer limit), `bad_request`.

### `POST /api/v1/live/{code}/ahead`

Audience pace only: the participant's read-ahead window. The [participant frame](#participantframe-type-state) is the same for everyone, so in audience pace it carries no questions, only their revision (`deck`); each phone asks for its own questions here.

```json
{ "at": "<slide id the phone is on, or empty>" }
```

Response (`AheadView`):

```json
{ "deck": "1x8k2v0q3s", "order": ["q1", "q2", "q3", "q4"], "path": ["q1", "q2", "q3", "q4"], "branching": false,
  "slides": [ { "...PublicSlide": "" } ] }
```

* `slides` are the questions handed out to this participant: the ones they have reached (so they can go back), the one they are on (`at`), and every question at most **2 steps** further along each branch their [skip logic](#skip-logic-branching) can take from there (all rule targets and the "otherwise" target). Moving on is instant and works briefly offline; past the window the phone asks again. Answers are never included before they are revealed (the same projection as `slide` in presenter pace); each slide carries its `branching`, `round`, `phase` and countdown options.
* `at` must be a question the participant was already given or has answered. Any other id (one the phone was not given, after a server restart when the grants kept in memory are gone, or unknown) moves the window on by one read-ahead from the last question before it on the participant's path that they were given, the same as tapping *Next*. Grants never shrink during a session; after a restart they are rebuilt from the first question and the participant's answers.
* `order` lists the ids (only) of every visible self-paced question in this participant's order: deck order, or with `shuffle_questions` (and no skip logic) an order of their own, stable for the session. Phones walk their skip logic over it and stop where they have no content yet.
* `path` is the server's view of the participant's path from their stored answers (ids); phones use it to estimate the total. `branching` is true when any slide has skip logic (the total is then an estimate).
* Ask again when the frame's `deck` changes (an edit, `reset`, a phase change or a reveal), spread over a couple of seconds.
* Errors: `not_current` (presenter pace), `closed`, `rejoin`, `rate_limited` (shares the answer limit), `bad_request` (unknown fields).

### `POST /api/v1/live/{code}/nickname`

```json
{ "nickname": "Swift Fox" }
```

Response: `{ "nickname": "Swift Fox" }`. An empty nickname resets to the generated pseudonym. Offensive nicknames return `422 rejected`.

### `POST /api/v1/live/{code}/avatar`

```json
{ "avatar": "person-hijab" }
```

Picks the participant's avatar when the presentation asks for one (`settings.avatars`): an avatar id of the picture library (or an `avatar:` reference without parameters); empty goes back to the default, an avatar derived from the participant id. Response: `{ "avatar": "person-hijab" }` (the avatar now shown). An unknown avatar is `400 bad_action`, a presentation without the setting `409 closed`. Same rate limit as nicknames. Stored with the participant (`participants.avatar`); `GET /me` returns `avatar` and `avatar_picked`. With the setting on, leaderboard rows (`results.leaderboard`, the end screen's `summary.top`, the rehearsal summary's `leaders`) and puzzle `finishers` carry `avatar`.

### `POST /api/v1/live/{code}/team`

Pick or switch the participant's quiz team (team play with `assign: choose`).

```json
{ "team": "<team id>" }
```

Response: `{ "team": "<team id>" }`. Picking one's own team again always succeeds. Errors: `invalid` (unknown team), `teams_disabled`, `teams_locked` (the quiz has started, or `assign` is `auto`), `rejoin`, `rate_limited`.

### `POST /api/v1/live/{code}/questions`

Ask a Q&A question.

```json
{ "text": "Will slides be shared?", "anonymous": true }
```

Response `201` (`QuestionView`):

```json
{ "id": "…", "body": "Will slides be shared?", "status": "visible", "votes": 0, "created_at": 1796227116577 }
```

`status` is `pending` when `qa_moderation` is on. Questions can be asked while the session is live or, when Q&A [opening hours](#qa-moderation) are set, at any time within them (live or not); otherwise `409 closed`, `409 qa_not_open` or `409 qa_closed`. The nickname is attached only when `anonymous` is false and the participant has set one. Send an [`Idempotency-Key`](#idempotency-keys) so that a resent question is posted once.

### `POST /api/v1/live/{code}/questions/{qid}/vote`

```json
{ "on": true }
```

Response: `{ "votes": 12, "on": true }`. Idempotent. Only `visible` or `answered` questions can be voted on, under the same opening rules as asking. A question that was merged into another returns `404`; `votes` of a question with merged duplicates counts each participant once.

### `POST /api/v1/live/{code}/react`

```json
{ "kind": "clap" }
```

`kind` is an emoji of the current slide's [reaction set](#reaction-sets), as its library id (`1f44f`) or `emoji:` reference; the keys of the first version (`like`, `love`, `laugh`, `wow`, `clap`) still mean the standard emoji. Response `204`. The presentation must have `reactions: true` and be running; an emoji outside the set is `400 bad_action`, a slide with reactions off `409 closed`. In audience pace the presentation's set applies. Rate limit unchanged (`react`, 120/min).

#### Reaction sets

`settings.reaction_set` is the presentation's set: 1–8 emoji ids of the picture library (`emoji.json`), no repeats; empty or absent is the standard set `1f44d` 👍, `2764-fe0f` ❤️, `1f602` 😂, `1f62e` 😮, `1f44f` 👏. A slide's `reaction_mode` is absent (inherit), `custom` (its own `reaction_set`, 1–8 emoji) or `off`. The server stores canonical ids: `emoji:` references and first-version keys are converted, unknown emoji, repeats or more than 8 are `400` (`settings.reaction_set`, `slides[i].reaction_set`, `slides[i].reaction_mode`). YAML and JSON export and import keep the fields; decks stored before keep the standard set.

### `GET /api/v1/qr/{code}` (also `/api/v1/qr/{code}.svg`)

An SVG QR code for `<public_url>/j/<code>`: black on white with a quiet zone, which scans best on projectors. Cached for one day. QR-only links are rendered with [`POST /api/v1/qr`](#post-apiv1qr) instead, so their token never appears in a URL.

`GET /api/v1/qr/{code}.png` returns the same code as a PNG, for tools that cannot insert SVG (the Google Slides add-on).

### Example: vote from the command line

```bash
B=https://plenum.example.se
TOK=$(curl -s -H 'Content-Type: application/json' -d '{"code":"623934"}' $B/api/v1/join | jq -r .token)
SLIDE=$(curl -s -H "X-Participant: $TOK" $B/api/v1/live/623934/state | jq -r .slide.id)
curl -s -H "X-Participant: $TOK" -H 'Content-Type: application/json' -H "Idempotency-Key: vote-$(date +%s%N)" \
     -d "{\"slide_id\":\"$SLIDE\",\"answer\":{\"choices\":[\"b\"]}}" $B/api/v1/live/623934/respond
```

---

## Realtime protocol (SSE)

* **Transport:** `text/event-stream` over plain HTTP/1.1 or HTTP/2. Headers: `Cache-Control: no-cache, no-transform` and `X-Accel-Buffering: no`, so nginx does not buffer.
* **First bytes:** `retry: 1500`, which tells EventSource to reconnect after 1.5 s. The client adds jitter.
* **Frames:** each event is `data: <JSON>\n\n` and is a **complete snapshot** of what that audience should see, never a delta. A client that reconnects, misses frames or joins late is correct after a single frame. The first frame is sent immediately on subscribe.
* **Pacing:** a frame is sent at most once per `live.broadcast_interval` (250 ms), and only when something changed. Thousands of votes in a second cost a handful of JSON encodes. A slow client skips intermediate frames and always receives the latest one (a one-slot "latest wins" buffer).
* **Heartbeat:** `data: {"type":"ping"}` every `live.heartbeat_interval` (20 s) when nothing else was sent.
* **End:** `event: bye` followed by `data: {}` when the session is unloaded or the presentation is deleted. The client should re-join.
* **Capacity:** at most `server.max_streams` concurrent streams. Beyond that the server answers `503 busy` with `Retry-After: 5`.

### WebSocket transport

For networks whose proxies buffer or cut SSE, every stream also exists as a WebSocket: `GET /api/v1/live/{code}/ws?t=<token>`, `GET /api/v1/presentations/{id}/live/ws` (session cookie) and `GET /api/v1/remote/ws?t=<remote token>`.

* **Frames:** one text message per frame, exactly the JSON of the SSE `data:` lines (including `{"type":"ping"}`). The end of a session is `{"type":"bye"}` followed by close code `1001`.
* **Read-only:** clients send nothing; answers still use the `POST` endpoints. Any data message, or one over 512 bytes, closes the socket (`1008` / `1009`).
* **Keepalive:** the server pings every `server.websocket.ping_interval` (25 s) and drops peers that do not answer.
* **Checks:** the `Origin` must be this host or `server.public_url` (otherwise `403 csrf`); at most `server.websocket.max_per_ip` sockets per client address (`429`); the sockets count towards `server.max_streams` (`503`). Refusals are counted in `plenum_ws_rejected_total{reason}`.
* **Discovery:** `GET /api/v1/info` contains `"realtime": {"websocket": true, "prefer": "sse" | "websocket"}`. The web app tries the preferred transport first, switches to the other after two failed attempts, sticks to whichever worked, and falls back to polling the REST snapshot when both fail.

### `ParticipantFrame` (`type: "state"`)

```json
{
  "type": "state", "version": 42, "server_time": 1796227116577,
  "title": "Nordic quiz", "code": "623934", "settings": { "...PublicSettings": "" },
  "active": true, "slide_index": 1, "slide_count": 5,
  "slide": { "...PublicSlide": "" },
  "deck": "1x8k2v0q3s",
  "locked": false, "results_visible": false,
  "results": { "...Results": "" },
  "quiz": { "started_at": 1796227110000, "deadline": 1796227130000, "revealed": false },
  "questions": [ { "...QuestionView": "" } ],
  "teams_locked": false
  "timer": { "duration": 60, "running": true, "deadline": 1796227170000, "remaining": 53423, "lock": true },
  "reaction_set": ["1f44d", "2764-fe0f", "1f602", "1f62e", "1f44f"]
}
```

* `reaction_set` lists the emoji phones offer now (the current slide's [set](#reaction-sets) in presenter pace, the presentation's in audience pace); absent while stopped or when reactions are off.

* When `active` is false, only the header fields are sent. Clients show "Waiting for the presenter".
* `slide` is sent in presenter pace. Content slides include their `data_chart` (see [Content slide charts](#content-slide-charts-data_chart)).
* `deck` is sent in audience pace instead of any question: the revision of the self-paced questions (all interactive slides except quizzes and [hidden slides](#hidden-slides)). Each phone fetches its own questions, the current one plus a short read-ahead, with [`POST /api/v1/live/{code}/ahead`](#post-apiv1livecodeahead) and asks again when `deck` changes. Slides there include their `branching`, so phones can follow the same path offline; the server still checks every answer.
* `teams_locked` is true with team play on once the quiz has started; phones then stop offering a team choice.
* `timer` is the [countdown](#countdowns) of the current slide (presenter pace only), unless it is shown on the big screen only (`timer_show: screen`). In audience pace each phone runs its own countdown (see [`/countdown`](#post-apiv1livecodecountdown)); slides carry `timer`, `timer_start`, `timer_end` and `timer_show`.
* `results` is included when `results_visible && (settings.results_on_phones || quiz or number revealed)`, and always for leaderboard slides.
* `questions` is included when Q&A is enabled: only `visible` and `answered` questions, at most 100, sorted with the pinned question first (`pinned: true`, see the Q&A `pin` command), then unanswered first, then by votes, then by age. Questions merged into another are left out. Each question carries its public `replies` (`{id, body, created_at}`), and its `followup` status only when `qa_publish_followup` is on and the session is not live. Labels, assignees, private notes and merged originals are never sent to participants or the big screen.
* When `active` is false but Q&A is offered outside the session (within the opening hours, or a published follow-up list), `questions` is sent too.
* Use `server_time` together with `quiz.deadline` (or `timer.deadline`) to show a countdown that does not depend on the phone's clock.
* `rehearsal` (`"rehearsal"` or `"demo"`) is set in a [rehearsal or demo run](#rehearsal-and-demo-runs).
* `progress` (`{current, total, counted}`) is sent in presenter pace while the session runs and the [progress meter](#settings) (`settings.progress.enabled`) is on. `total` counts the visible (not hidden) slides that the meter counts: questions only (every interactive type, quizzes included) or all slides (`settings.progress.count`). `current` is the 1-based number of the current slide among them; when the current slide is not counted (a content slide between questions, or a hidden slide reached with `goto`), it is the number of counted slides before it and `counted` is false. Only these numbers are sent, nothing about hidden slides. Self-paced phones compute their progress from their [read-ahead window](#post-apiv1livecodeahead) and their own answers, so `progress` is not sent in audience pace. Rehearsal runs, team quizzes, drawn catalogue questions and follow-ups inserted during the session are counted like any other slide.
* `follow` (`{code?, title, qr_only?}`) is sent while the session is not running because the presenter [followed a link](#links-between-presentations) to another presentation: phones move on to `code` (left out for a QR-only target, whose phones ask people to scan the big screen).
* `sound_muted` is true while the presenter has muted phones (`phones_mute`). `settings.sound` and `slide.sound` carry only the [sounds](#sound) that play on phones.
* `effects_off` is true while the presenter has turned [visual effects](#slide-effects) off; `slide.effect` is sent only when the slide's effect is marked for phones (`phones`) and is not a shake or zoom.

### `PresenterFrame` (`type: "presenter"`)

Sent on the presenter stream (presenter console and big screen):

```json
{
  "type": "presenter", "version": 42, "server_time": 1796227116577,
  "id": "qx2ghn4ijrax8mfq", "title": "Nordic quiz", "code": "623934",
  "settings": { "...Settings": "" },
  "state": { "active": true, "slide_index": 1, "results_visible": false, "locked": false, "revealed": false,
             "quiz_slide": "…", "quiz_start": 1796227110000, "started_at": 1796227100000 },
  "slide_count": 5, "slide": { "...Slide": "" }, "next": { "...Slide": "" },
  "results": { "...Results": "" },
  "respondents": { "<slide_id>": 37 },
  "online": 41, "participants": 45,
  "questions": [ { "...QuestionView": "" } ],
  "quiz": { "...QuizView": "" },
  "reactions": { "1f44f": 3 },
  "reaction_set": ["1f44d", "2764-fe0f", "1f602", "1f62e", "1f44f"],
  "reaction_totals": { "1f44f": 12, "2764-fe0f": 3 },
  "hidden_words": ["…"],
  "merge_words": true, "unmerged_words": ["…"],
  "team_sizes": { "<team id>": 12 }
  "timer": { "...TimerView": "" },
  "hidden_slides": [2, 5],
  "progress": { "current": 3, "total": 8, "counted": true }
}
```

* `slide` and `next` are full slides, including speaker `notes` and quiz `correct` answers. `next` is the next slide that is not hidden.
* `hidden_slides` lists the indexes of hidden slides, so consoles can dim them and disable *previous*/*next* when only hidden slides remain.
* `state` also carries the timer fields `timer_slide`, `timer_running`, `timer_deadline`, `timer_remaining` and `timer_expired`; `timer` is the ready-to-display view. The big screen of an [embed](#embed-links) does not get `timer` when the countdown is shown on phones only.
* `state.link_stack` (`[{id, slide?, title, via?}]`, newest last) is the [way back](#links-between-presentations) for the breadcrumb; `state.forward` (`{id, title, code?, qr_only?, at}`) is where the audience was handed over to. Screen frames for [embeds](#embed-links) leave both out, and slides' `links`.
* `results` are always included. The big screen decides whether to show them using `state.results_visible`.
* `join` (`{qr_only?, url?}`) says how people join: for QR-only presentations `qr_only: true` and `url` is the QR join link to show instead of the code. `state.join_qr` is true while the full-screen join QR is shown on the big screen.
* `questions` include `pending` and `hidden` items for moderation, with all replies (with `visibility`, `author_id`, `author_name`), `labels` (label ids), `assignee` (user id), `followup` and `merged` (the merged originals: `{id, body, nickname?, status, votes, created_at, merged_at, replies?}`). `labels` lists the presentation's labels as `LabelView` `{id, name, color, bg, fg}`. The big screen receives the participant projection instead.
* `reactions` count the reactions received since the previous frame, for the floating animation, keyed by emoji id (`1f44f`; before v1.1 the keys were `like`, `clap`, …).
* `reaction_set` is the current slide's [reaction set](#reaction-sets) and `reaction_totals` the running totals of this run's reactions on the current slide by emoji id (presenter pace). They are kept in the live state (`state.reactions`, never sent), survive a restart and are cleared by `reset` of the slide, `reset_all` and erasing the results.
* `online` is the number of connected participant streams. `participants` is everyone who has joined.
* `team_sizes` (team play only) counts the members of each team. Participant ids and team assignments are never sent.
* `rehearsal` is present in a [rehearsal or demo run](#rehearsal-and-demo-runs): `{mode, id, synthetic, joined, paused, speed, skill, allow_join, expires_at, presentation_id}` — the run id, the size of the simulated audience and how many of it have joined, the audience controls, whether real phones may join, when the run ends (ms), and the real presentation (console only; the big screen's copy leaves it out). `participants` then counts simulated and real participants together.
* `video` (`{playing, position, seq}`) is present when the current slide has a video: whether the big screen should be playing, the position in seconds as of `server_time` (add the time since `server_time` while playing), and a counter that changes on every restart or seek. Screens follow it; it starts paused on every slide. `state` carries the same as `video_slide`, `video_playing`, `video_pos`, `video_at`, `video_seq`.
* `replies` (`{top, zoom?}`) is present while the presenter has scrolled the reply list of the current slide (`top`, the first reply shown) or shows one reply large (`zoom`: `{kind: "entry"|"question", id, body, count?, area?, votes?, answered?}`); see [Long answer lists](USAGE.md#long-answer-lists-and-showing-one-answer-large). The server resolves `zoom` again for every frame from what the audience may see, so it disappears when the reply is hidden or the results are. Embed screen frames carry it too; participant frames never do, and the raw `state.replies_*` fields are not sent.

---

## Operator authentication

| Method & path | Auth | Body | Response |
|---|---|---|---|
| `POST /api/v1/auth/login` | none (same-origin) | `{email, password}` | `200 Me` and session cookie. `401 invalid_credentials`. `429` after `login_per_minute_per_ip`. |
| `GET /api/v1/auth/me` | session (MFA may be pending) | – | `Me` |
| `POST /api/v1/auth/logout` | session | – | `204` |
| `POST /api/v1/auth/mfa/verify` | session | `{code}` | `Me` (marks the session MFA-ok) |
| `POST /api/v1/auth/mfa/setup` | session | – | `{secret, uri, qr_svg}` (new, not yet active secret) |
| `POST /api/v1/auth/mfa/enable` | session | `{code}` | `Me` (activates MFA) |
| `POST /api/v1/auth/mfa/disable` | session + MFA | `{password}` | `Me`. `403 mfa_policy` if your role requires MFA. |
| `POST /api/v1/auth/password` | session + MFA | `{current, new}` | `204`. All other sessions are revoked. |
| `PUT /api/v1/auth/appearance` | session + MFA | `{theme}` | The signed-in user's appearance of the app: `system`, a theme name (`light`, `dark`, `contrast`, `autumn`, …) or `""` for the organisation default (`branding.app_theme`). `200 {"ui_theme", "app_theme"}`; `400 invalid_theme` for anything else. The choice is `user.ui_theme` in `GET /api/v1/auth/me`; the organisation default is `app_theme` in `GET /api/v1/info`. |
| `PUT /api/v1/auth/tour` | session + MFA | `{done}` | The signed-in user's welcome tour: `true` when they finish or skip it, `false` to show it again (Account → Show the welcome tour again). `200 {"tour_done"}` (Unix ms, `0` when not done); `400` for anything but a boolean. It is `user.tour_done` in `GET /api/v1/auth/me`. |
| `GET /api/v1/auth/signins` | session + MFA | – | The signed-in user's own sign-in history from the audit log: `200 {"previous", "failed_since", "recent"}`. `recent` lists the last 10 successful sign-ins, newest first, each `{at, ip, ua, method, current?}` (`at` Unix ms; `ua` one line of at most 200 characters; `method` `password`, `oidc`, `saml` or `lti`; `current` marks this session's sign-in). `previous` is the sign-in before this session's (`null` for the first), and `failed_since` counts failed password and two-step attempts for the account after it (or since the account was created). `GET /api/v1/auth/me` adds `signed_in_at` (when this session signed in) and `fresh_sign_in` (within the last hour) for the notice after signing in. |
| `POST /api/v1/auth/password/forgot` | none (same-origin) | `{email, language?}` | Always `202 {"status":"accepted"}` for a well-formed address, whether or not it has an account (see below). `400` for a malformed address, `404 disabled` when e-mail is not configured or password login is off, `429` per IP. |
| `POST /api/v1/auth/password/reset` | none (same-origin) | `{token, password}` | `204`: password set, **all** sessions and outstanding links of the user revoked, lockout cleared. `400 invalid_token` (unknown, tampered, used, expired, or the account was disabled/deleted), `400 password_policy` (the link stays valid), `404 disabled` when password login is off, `429` per IP. Also used to accept invitations. |
| `GET /api/v1/auth/oidc/start` | none | query `next?`: the page to return to (path and query on this site; anything else is ignored, see [SECURITY.md](SECURITY.md#return-address-after-sign-in)) | `302` to the IdP (PKCE S256, nonce, state); `next` is kept in the signed state cookie |
| `GET /api/v1/auth/oidc/callback` | none | – | `302` to the start's `next` (or `/dashboard`), or `302 /login?error=<reason>[&next=…]` |
| `GET /api/v1/auth/saml/metadata` | none | – | SP metadata (`application/samlmetadata+xml`): entity ID, ACS URL, NameID format, SP certificate if configured. `404` when SAML is off. |
| `GET /api/v1/auth/saml/start` | none | query `next?`, as for OIDC | `302` to the IdP with a deflated AuthnRequest (HTTP-Redirect binding, signed if `sign_requests`), and a signed state cookie |
| `POST /api/v1/auth/saml/acs` | none (the IdP posts it; no CSRF token) | form `SAMLResponse`, `RelayState` | `303` to the start's `next` (or `/dashboard`), or `303 /login?error=<reason>[&next=…]`. Login rate limit per IP. |

`Me`:

```json
{
  "user": { "id": "…", "email": "ada@example.se", "name": "Ada", "role": "presenter",
            "mfa_enabled": true, "disabled": false, "created_at": 0, "last_login": 0 },
  "permissions": ["presentation.create", "presentation.read.own", "…"],
  "csrf": "…",
  "mfa_required": true, "mfa_pending": false, "mfa_enrollment": false
}
```

* `mfa_pending`: complete `/mfa/verify` before other APIs work.
* `mfa_enrollment`: the role requires MFA but the user has not set it up yet. Run `/mfa/setup` and then `/mfa/enable`.

OIDC error reasons in `/login?error=`: `sso_unavailable`, `sso_state`, `sso_expired`, `sso_denied`, `sso_failed`, `sso_account`, `sso_disabled`. SAML uses the same reasons, plus `sso_replay` for a response or request ID that was already used. The precise SAML failure (for example `signature`, `audience`, `destination`, `authn_context`) is only in the audit log.

`GET /api/v1/info` has `saml` (the button label, or empty) next to `oidc`.

Lockout: 5 consecutive wrong passwords lock the account for 15 minutes (audited as `auth.lockout`).

**Forgotten password.** `forgot` answers immediately and identically for every well-formed address; looking up the account, creating the link and sending the e-mail happen afterwards in the background, so neither the response nor its timing shows whether the address exists. An e-mail is only sent to enabled accounts that can sign in with a password (not to SSO-only accounts), at most 3 per address per 15 minutes. The link is `<public_url>/reset-password#token=<selector>.<verifier>` (an invitation adds `invite=1`); the token is in the URL fragment, so it never reaches server logs or `Referer` headers. It is valid for `auth.password_reset_ttl` (invitations: `auth.invite_ttl`), works once, and requesting a new link invalidates the previous one.

```bash
curl -H 'Content-Type: application/json' -d '{"email":"ada@example.se","language":"sv"}' $B/api/v1/auth/password/forgot
curl -H 'Content-Type: application/json' -d '{"token":"…","password":"a long new passphrase"}' $B/api/v1/auth/password/reset
```

```bash
curl -c cj -H 'Content-Type: application/json' \
     -d '{"email":"admin@localhost","password":"…"}' https://plenum.example.se/api/v1/auth/login
CSRF=$(curl -s -b cj https://plenum.example.se/api/v1/auth/me | jq -r .csrf)
```

---

## Presentations

The *Permission* column refers to [RBAC](SECURITY.md#rbac). For per-presentation endpoints, ownership and [sharing](#sharing) are also checked: callers who may not perform the action get `404` (never `403`), so presentation IDs cannot be probed. *read*, *write*, *present*, *results*, *delete* and *share* are the presentation actions of [the central check](SECURITY.md#sharing-presentations).

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/presentations[?scope=all\|shared][&folder=][&tag=][&q=]` | `presentation.read.own` | Summaries of your presentations. `scope=all` needs `presentation.read.any`. `scope=shared` lists presentations other people shared with you; those items also carry `access` (`viewer`, `co-host`, `moderator`, `editor`, `co-owner`), `owner_email` and `owner_name`. Every item carries `runs`: the number of sessions (runs) in the presentation's session history (as in [analytics](#analytics-over-time); rehearsals never count). Lists of your own presentations (and `scope=all`) also carry `shared_users` and `shared_groups` (how many people and groups it is shared with, omitted when 0); `scope=shared` items never do, and carry your own `folder_id`. Scheduled presentations carry `next: {starts_at, ends_at?, status: "upcoming"|"open"}` with the current or next start. Optional filters: `folder` (one of your folder IDs, or `none` for unfiled), `tag` (normalised like stored tags; invalid → `400`), `q` (title, join code or tag substring). |
| `POST /api/v1/presentations` | `presentation.create` | `{title?, language?, template?}` → `201 Presentation`. Without a template, creates one starter multiple-choice question. |
| `POST /api/v1/presentations/import[?format=md]` | `presentation.create` | Body: a presentation document as JSON, YAML or [Plenum Markdown](USAGE.md#markdown) (≤ 2 MiB). Markdown is selected by `Content-Type: text/markdown` (or `text/x-markdown`) or `?format=md`; it must be UTF-8 (a BOM is fine). → `201` with the presentation and, when links point to presentations the importing user cannot open, `warnings: [{code: "unresolved_link", field, presentation, slide?, title?}]` (the links are kept and show as broken) |
| `GET /api/v1/presentations/{id}` | read | `Presentation` |
| `PUT /api/v1/presentations/{id}` | write | `Presentation` fields plus optional `revision` (or the older `expect_updated_at`): when it is not the stored revision, `409 stale` with the current document in `presentation`. Without either, the save overwrites. Fully normalised and validated. Live sessions pick up changes immediately. See [collaborative editing](#collaborative-editing). |
| `PATCH /api/v1/presentations/{id}` | write | A slide-level patch against a base revision; merges with other people's edits. → `200 {presentation, conflicts:[]}` or `409 conflict`. See [collaborative editing](#collaborative-editing). |
| `DELETE /api/v1/presentations/{id}` | delete | Deletes the presentation, all its results and its access list. `204`; with soft delete `200 {status:"trashed", purge_at}`; `409 legal_hold` (see [Compliance](#compliance)) |
| `POST /api/v1/presentations/{id}/duplicate` | `presentation.create` + read | `201` with a "Copy of …" title and a new code |
| `GET /api/v1/presentations/{id}/document[?format=json\|md\|pdf\|pptx\|docx\|rtf\|svg\|jpg]` | read | Download as YAML (default), JSON or Markdown (`format=md` or `markdown`, `text/markdown; charset=utf-8`). All three round-trip through import. The other formats are the slides' content (titles, text, options with correct answers, data charts, speaker notes) as a [document or pictures](#document-and-picture-formats); they cannot be imported. |
| `GET /api/v1/templates` | logged in | `[{id, presentation, meta, facets}]`: the built-in templates from `examples/presentations`. `meta` is the file's declared `{category, tags, minutes?}`; `facets` is derived from the slides (see [template facets](#template-facets)) |
| `GET /api/v1/gallery`, `POST /api/v1/presentations/{id}/publish`, … | | Organisation templates: see [template gallery](#organisation-template-gallery) |
| `GET /api/v1/presentations/{id}/versions`, … | read / write | Version history: list, view, compare, save, name, delete and restore versions; see [version history](#version-history) |
| `GET /api/v1/catalogue`, `POST /api/v1/presentations/{id}/catalogue`, … | | Reusable questions, slides, quiz sets and templates: see [content catalogue](#content-catalogue) |
| `POST /api/v1/convert/slides?language=&title=&include_content=1&qa=0&rating=0` | `presentation.create` | Body: a `.pptx` file (detected by its ZIP signature, ≤ 50 MiB) or a Markdown/plain-text outline. → `{source:[{title,bullets,notes,image}], presentation, images:{found,stored,skipped}}` (a draft; not saved). Speaker notes become slide notes. With `include_content=1`, each slide's main picture is validated, re-encoded and stored as your media (`media.upload`), then shown on the content slide; see [pictures from PowerPoint](#pictures-from-powerpoint). |
| `POST /api/v1/convert/questions?format=&language=&title=` | `presentation.create` | Preview an import of a question file (≤ 10 MiB). `format`: `csv`, `kahoot`, `mentimeter` or `markdown`. Body: the raw file (CSV text or `.xlsx`). → `{presentation, errors:[{row,sheet,column,message}], warnings:[…], encoding}` (a draft; nothing is stored). Save it with `POST /presentations/import`. `422 unsupported` when the file cannot be read or yields no questions; see [question files](#question-files). |
| `POST /api/v1/convert/transcript` | `presentation.create` | `{title, text, language}` → `{themes:[{term,count,example}], presentation}` (draft) |
| `POST /api/v1/presentations/{id}/recap` | results | Turns this presentation's open answers and Q&A into a recap draft: `{themes, presentation}` |
| `PUT /api/v1/presentations/{id}/folder` | read | `{folder_id}`: file the presentation in one of **your** folders (`""` unfiles it) → `{folder_id}`. A malformed, unknown or foreign folder is `400 invalid`. |
| `PUT /api/v1/presentations/{id}/tags` | write | `{tags:[…]}` replaces the tags → `{tags}` (normalised and sorted). |
| `GET /api/v1/folders` | `presentation.read.own` | Your folders `[{id, owner_id, name, color, created_at, count}]`, sorted by name |
| `POST /api/v1/folders` | `presentation.read.own` | `{name, color?}` → `201 Folder`. `color` is one of `red`, `orange`, `yellow`, `green`, `teal`, `blue`, `purple`, `pink`, `gray` or `""` (none); anything else → `400 invalid`. Same name (ignoring case) → `409 conflict`; more than 100 folders → `409 limit` |
| `PUT /api/v1/folders/{fid}` | owner of the folder | `{name, color?}` → `Folder` (rename and recolour; without `color` the colour is kept) |
| `DELETE /api/v1/folders/{fid}` | owner of the folder | Deletes the folder; its presentations become unfiled. `204` |
| `GET /api/v1/tags[?scope=all]` | `presentation.read.own` | Tags in use on the presentations you see: `[{tag, count}]` |

Presentation summary (list item):

```json
{ "id": "…", "title": "…", "code": "123456", "owner_id": "…", "slides": 5, "theme": "light",
  "updated_at": 0, "created_at": 0, "archived": false, "live": true, "online": 37,
  "folder_id": "…", "tags": ["hr", "workshop"] }
```

### Folders and tags

* **Folders** are flat (no nesting) and personal: every user sees and manages only their own, administrators included. Other users' folder IDs answer `404`. Names are 1–60 characters after cleaning (invisible characters removed, whitespace collapsed) and unique per user ignoring case; at most 100 folders per user.
* **Filing** is stored per user (`folder_id` in the list is *your* folder for that presentation), so anyone who may read a presentation can file it in their own folders without affecting anyone else. Deleting a folder unfiles its presentations; deleting a presentation removes its filings and tags; deleting a user removes their folders.
* **Tags** belong to the presentation and need write access. Each tag is cleaned, lower-cased and trimmed of surrounding punctuation; it may contain letters, digits, spaces, `-`, `_` and `.`, at most 32 characters; at most 10 distinct tags per presentation. `[" Workshop ", "HR", "hr"]` is stored as `["hr", "workshop"]`.
* **Duplicating** a presentation copies its tags and your filing.

Create from a template:

```bash
curl -b cj -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
     -d '{"template":"workshop-retro","title":"Sprint 42 retro"}' $B/api/v1/presentations
```

Import a YAML document:

```bash
curl -b cj -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/yaml' \
     --data-binary @examples/presentations/all-hands-pulse.yaml $B/api/v1/presentations/import
```

### Sharing

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/presentations/{id}/permissions` | read | What you may do: `{presentation_id, access, actions:{read,write,present,results,delete,share,moderate,share_results,moderate_replies,followup,navigate,cohost}, cohost:{replies,qa,followup,slides}}`. `access` is `owner`, a share role, or `role` (your global role grants access, e.g. admin or analyst). `cohost` is what the [co-host console](#co-hosts) offers you. |
| `GET /api/v1/presentations/{id}/access` | share | `{owner:{id,email,name}, grants:[Grant], groups:[GroupGrant], roles:["viewer","co-host","moderator","editor","co-owner"], group_roles:[…roles without "co-host"], caps:["replies","qa","followup","slides"], default_caps:["replies","qa","followup"], notify, user_search}`. A co-host's `Grant` carries `caps`. |
| `POST /api/v1/presentations/{id}/access` | share | `{email, role, caps?, notify?}` → `201` (new) or `200` (role changed) `{user_id, email, name, role, caps?, notified}`. `caps` only with `role: "co-host"` (see [Co-hosts](#co-hosts)); otherwise a non-empty `caps` is `422`. `404 no_user` when no enabled account has that address, `409 owner` / `409 self` / `409 limit` (200 grants), `422 role_not_allowed` (an analyst can only be a viewer). Rate-limited together with the user search. `notify` e-mails the person (new grants only, when mail is configured and `sharing.notify` is on). |
| `POST /api/v1/presentations/{id}/access/bulk` | share | `{tokens: ["@ada", "carl@example.com", …], role, caps?, notify?}`, 1–20 tokens → `200 {role, results:[{token, status, user?:{id,email,name}, candidates?:[{id,email,name}], notified?}]}` in the order given. A token is an e-mail address or `@` and a name (letters, digits, `.` `_` `'` `-`); `@` before an address is ignored. A name is resolved like the user search (same matches, never yourself or disabled accounts, at most 8 candidates); it means the only match, or the only one whose address before the `@`, full name (with `.`/`_` read as spaces) or first name equals it; two-letter names only match exactly. `status`: `shared` (new grant), `updated` (role or co-host capabilities changed), `unchanged`, `not_found`, `ambiguous` (with `candidates`; share with one through `POST …/access`), `too_short` (one letter), `email_required` (a name while `sharing.user_search: exact`), `invalid`, `duplicate` (same token or person earlier in the list), `owner`, `self`, `role_not_allowed`, `limit`. Each token costs one unit of the user search rate limit (`429` for the whole request when the budget is short); every grant is audited like a single one (`share.grant`/`share.update` with `"via": "bulk"`). `400` for an invalid role or token count. |
| `PUT /api/v1/presentations/{id}/access/{user_id}` | share | `{role, caps?}` → `200 {user_id, email, name, role, caps?}`. For a co-host, no `caps` keeps the current capabilities (or gives the defaults to someone who was not a co-host); `[]` takes them all away. `404` when that user has no grant. |
| `DELETE /api/v1/presentations/{id}/access/{user_id}` | share, or your own grant | `204`. Anyone may remove their own grant ("Remove from my list"). |
| `GET /api/v1/users/search?q=` | `presentation.write.own` | Colleague picker: up to 8 enabled accounts `[{id, email, name}]`, never yourself. With `sharing.user_search: prefix` the e-mail address, the name or a later word of the name must start with `q` (at least 3 characters); with `exact` only a full e-mail address matches. Shorter queries return `[]`. Rate-limited per user (60/min). |

Share roles: `viewer` (read the presentation, see and export results), `moderator` (viewer + [moderate Q&A](#qa-moderation); no editing, presenting or session control), `editor` (viewer + moderator + edit and present), `co-owner` (editor + share, delete the presentation and erase results). A grant never gives more than the grantee's global role allows on presentations of their own.

Group grants (the access list also returns `groups: [GroupGrant]`; members get the strongest of their own and their groups' grants, capped by their role; `access` in permissions and lists can also be `unit` for unit admins' read access):

| Method & path | Permission | Description |
|---|---|---|
| `POST /api/v1/presentations/{id}/access/groups` | share | `{group_id, role}` → `201` (new) or `200` (role changed) `GroupGrant`. `404` for an unknown group, `409 limit` (50 groups). `role` cannot be `co-host` (`422`): co-hosts are chosen per person. |
| `PUT /api/v1/presentations/{id}/access/groups/{gid}` | share | `{role}` → `200 {group_id, role}`; `404` without a grant. |
| `DELETE /api/v1/presentations/{id}/access/groups/{gid}` | share | `204` |
| `GET /api/v1/groups/search?q=` | `presentation.write.own` | Up to 10 groups whose name contains `q` (at least 2 characters) `[Group]`. Rate-limited with the user search. |

`GroupGrant`: `{presentation_id, group_id, role, created_at, granted_by, name, unit_id, members}`.

Grant:

```json
{ "presentation_id": "…", "user_id": "…", "role": "editor", "created_at": 0, "granted_by": "…",
  "email": "ann@example.se", "name": "Ann", "disabled": false }
```

```bash
curl -b cj -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
     -d '{"email":"ann@example.se","role":"editor","notify":true}' $B/api/v1/presentations/$ID/access
```

### Collaborative editing

Every presentation has a `revision`, bumped by every save (`PUT`, `PATCH`, settings changes and imports). The document also carries `collab`, which records for each slide, for the settings and for the slide order the revision and user of their last change (`{"slides":{"<id>":{"rev":7,"by":"<user id>"}},"settings":{…},"order":{…}}`); clients treat it as read-only.

**Patch** (`PATCH /api/v1/presentations/{id}`, write access):

```json
{ "revision": 7,
  "settings": { "base": 5, "title": "…", "settings": { "...Settings": "" }, "archived": false },
  "slides":   [ { "base": 6, "slide": { "...Slide": "" } }, { "base": 0, "slide": { "id": "new…" } } ],
  "deleted":  [ { "id": "…", "base": 4 } ],
  "order":    { "base": 3, "ids": ["…", "…"] } }
```

Each part says which revision of that part the client last saw (`base`; `0` for a new slide). A part merges when nobody else changed it after its base; otherwise it is a conflict. Slide order merges too: the client's order is kept, slides it did not know about are placed after their previous neighbour, and new slides go last. Skip-logic jumps that no longer point forward are removed. Limits: at most 200 changed and 200 deleted slides, ids unique, and the merged document must validate.

* `200 {presentation, conflicts: []}`: everything merged and was saved (nothing is written for an empty patch).
* `409 {error: {code: "conflict"}, presentation, conflicts}`: the parts that merged **are saved**; each conflict names the part, and `presentation` is the saved document (so "theirs" is in it):

```json
{ "kind": "slide", "slide_id": "…", "reason": "edited", "by": "<user id>", "by_name": "Ann", "rev": 8, "theirs": { "...Slide": "" } }
```

`reason` is `edited` (both changed it), `deleted` (you edited a slide someone deleted) or `edited_deleted` (you deleted a slide someone edited); `kind: "settings"` covers title, settings and the archived flag. To resolve, send a new patch with `base` set to the conflict's `rev` (keep mine) or adopt `theirs`.

**Presence** (read access; editors join in `edit` mode, everyone else in `view` mode):

| Method & path | Description |
|---|---|
| `GET /api/v1/presentations/{id}/presence/stream` | SSE. First frame `{"type":"hello","you":"<connection id>","mode":"edit"\|"view","colors":8}`, then a `PresenceFrame` whenever someone joins, leaves, moves, takes a lease or saves; `{"type":"ping"}` every 20 s. Access is re-checked at every ping: revoked access ends the stream. A connection that sent no heartbeat for 90 s is dropped with `event: bye`. At most 50 people per presentation (`503 full`); counts towards `server.max_streams`. |
| `GET /api/v1/presentations/{id}/presence/ws` | The same frames over a [WebSocket](#websocket-transport), with the same Origin and per-IP checks. |
| `GET /api/v1/presentations/{id}/presence` | The current `PresenceFrame` (polling fallback). |
| `POST /api/v1/presentations/{id}/presence` | Heartbeat (every ≤ 60 s): `{conn, slide, editing}` → `{lease}`. `editing: true` asks for, or renews, the soft lock on `slide` (edit mode only). `lease` is the lease on that slide (yours or someone else's) or `null`. `409 not_connected` when the connection is gone: reconnect. |

```json
{ "type": "presence", "revision": 9,
  "members": [ { "id": "<conn>", "user_id": "…", "name": "Ann", "initials": "A", "color": 3, "mode": "edit", "slide": "…", "since": 0 } ],
  "leases":  [ { "slide_id": "…", "conn_id": "…", "user_id": "…", "name": "Ann", "expires": 0 } ],
  "last":    { "revision": 9, "by": "…", "by_name": "Ann", "slides": ["…"], "deleted": [], "settings": false, "order": false, "at": 0, "followup": "…" } }
```

A lease lasts 20 s from the last heartbeat and is only advisory: saves are never refused because of one. The first editor on a slide keeps the lease until it expires; one person can hold one lease per connection. `last` describes the most recent save, so other editors can refresh the slides they have not changed. `followup` (optional) names a slide inserted from the presenter console with [Ask a follow-up](#ask-a-follow-up).

### Version history

Earlier versions of a presentation (see [USAGE](USAGE.md#version-history)). Read access lists, shows and compares versions; write access saves, names, deletes and restores them. Ids are checked against the presentation in the path: a version of another presentation is `404`.

| Method & path | Access | Description |
|---|---|---|
| `GET /api/v1/presentations/{id}/versions` | read | `{versions: [Version], revision, limits: {enabled, max_auto, max_named}}`, newest first, without documents |
| `POST /api/v1/presentations/{id}/versions` | write | `{name}` (1 to 120 characters, one line) saves the current document as a named version → `201 Version`. `409 limit` at `versions.max_named` named versions or when they would exceed `versions.max_bytes`; `409 disabled` when `versions.enabled` is off |
| `GET /api/v1/presentations/{id}/versions/{vid}` | read | `{version: Version, presentation: {title, settings, slides}}` |
| `PUT /api/v1/presentations/{id}/versions/{vid}` | write | `{name}` renames a version; an automatic one becomes named (`409 limit` as above) |
| `DELETE /api/v1/presentations/{id}/versions/{vid}` | write | Deletes a named version (`204`); automatic versions are pruned by the server (`409 automatic`) |
| `GET /api/v1/presentations/{id}/versions/{vid}/compare` | read | What changed from the version to the current document, or to another version with `?with=<vid>`: `Diff` |
| `GET /api/v1/presentations/{id}/slides/{sid}/history` | read | The history of one slide across the versions: `{slide_id, current, changes: [{version: Version, kind, slide, position, after}]}`, newest first. `kind` is `added` (first seen, or back after a removal), `changed` or `removed`; `slide` is its content in that version (for `removed`: just before); `position` is 1-based, `after` the id of the slide before it (`""` when first). `current` says whether the slide is in the presentation now. Restoring one slide is a normal save (`PATCH`) by the client |
| `POST /api/v1/presentations/{id}/versions/{vid}/restore` | write | `{revision, while_live}`. Keeps the current document as an automatic version (`before_restore`) and replaces title, settings and slides with the version's, as one save (new `revision`, editors are told through presence). `409 stale` with the current `presentation` when `revision` is given and older; `409 live` while a session runs unless `while_live` is `true`; `400` when the version no longer validates (for example a chain link that now loops). → `{presentation, version}` |

```json
{ "id": "…", "presentation_id": "…", "seq": 12, "kind": "auto", "reason": "edit", "name": "",
  "author": "Ann", "author_id": "…", "revision": 41, "title": "…", "slides": 9, "size": 18234,
  "summary": { "added": 1, "removed": 0, "changed": 2, "moved": 0, "settings": false, "title": false },
  "saved_at": 1767000000000, "created_at": 1767000060000 }
```

`kind` is `auto` or `named`; `reason` is `edit`, `session`, `import`, `before_restore`, `template` or `manual`. `summary` compares with the version before it (`{}` for the oldest kept). `saved_at` is when the copied state was saved, `created_at` when the copy was taken. `author` is empty when the account was deleted.

```json
{ "summary": { "added": 1, "removed": 1, "changed": 1, "moved": 1, "settings": true, "title": true },
  "slides": [ { "kind": "moved", "id": "…", "type": "content", "title": "…", "from": 4, "to": 1 },
              { "kind": "changed", "id": "…", "type": "multiple_choice", "title": "…", "from": 3, "to": 3, "moved": false } ],
  "setting_keys": ["theme"], "old_title": "…", "new_title": "…" }
```

Slides are matched by id; positions are 1-based (`0`: not in that version). Removed slides come last.

### Organisation template gallery

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/gallery[?q=][&category=][&language=]` | `presentation.create` | `{templates:[GalleryTemplate], categories, languages, can_publish, can_manage}`. Featured first, then newest. `q` matches title, description, publisher, first slide and tags (≤ 100 characters). |
| `POST /api/v1/presentations/{id}/publish` | `template.publish` + share | `{title?, description?, category, language?}` → `201 GalleryTemplate`. A snapshot of the slides and settings. `category` is one of `education`, `event`, `icebreaker`, `meeting`, `other`, `quiz`, `retrospective`, `survey`, `training`, `workshop`; `language` defaults to the presentation's. Description ≤ 1000 characters. `400` for an empty presentation or an image that no longer exists; `409 limit` at 500 templates; `403 forbidden` without the permission (audited as `access.denied`). |
| `POST /api/v1/gallery/{tid}/use` | `presentation.create` | `{title?}` → `201 Presentation`: a new presentation of yours with a new code. No results, participants or grants are copied; images are referenced. |
| `PUT /api/v1/gallery/{tid}` | `template.manage` | `{featured}` → `GalleryTemplate` |
| `DELETE /api/v1/gallery/{tid}` | `template.manage`, or `template.publish` for your own | `204`. Other people's templates answer `404`. |

GalleryTemplate:

```json
{ "id": "…", "title": "Sprint retro", "description": "…", "category": "retrospective", "language": "en",
  "featured": false, "publisher_name": "Ann", "mine": true, "created_at": 0,
  "slides": 6, "theme": "light", "font": "", "first_slide": "How did the sprint go?", "types": ["word_cloud", "rating"] }
```

`theme`, `font`, `first_slide` and `types` (at most five) are what the web app draws its preview card from. Each GalleryTemplate also has `tags` (its catalogue tags) and `facets`.

#### Template facets

Built-in and gallery templates carry `facets`, derived by the server from the template's settings and slides; the templates dialog filters on them:

```json
{ "types": ["content", "quiz", "leaderboard"], "slides": 8, "minutes": 12,
  "scored": true, "anonymous": false, "self_paced": false, "teams": false }
```

`types` lists every slide type once, in order of appearance. `minutes` is the estimated running time (a quiz question's time limit or a countdown plus 30 seconds, otherwise a typical time per kind of slide), or a built-in template's declared `minutes`. `scored`: has quiz questions. `anonymous`: no nicknames, teams, forms or quiz. `self_paced`: `pace: audience`. Categories (`category` in publishing, `meta.category`) are `education`, `event`, `icebreaker`, `meeting`, `other`, `quiz`, `retrospective`, `survey`, `training`, `workshop`.

The gallery is a view over the [content catalogue](#content-catalogue): published templates are catalogue items of kind `template`, scope `org` and status `approved`, and the ids are the same in both APIs.

### Content catalogue

Reusable questions, slides, quiz sets and templates with scopes, versions and review (see [USAGE.md](USAGE.md#content-catalogue)). Every endpoint needs `presentation.create`; access to each item is then decided by its scope:

* **See:** the people who manage it (below), reviewers while it is in review, and, once a version is approved and the item is not retired, everyone it is shared with (`org`: everyone signed in; `unit`: members of the unit or a sub-unit, and the unit's admins). Items you may not see answer `404`, exactly like unknown ids.
* **Manage** (edit, submit, withdraw, retire, delete): `personal` the owner; `unit` unit admins of the unit or an ancestor, and global administrators; `org` people with `template.manage`, and people with `template.publish` for their own items. Otherwise `403 forbidden`, audited as `access.denied`.
* **Publish to a scope** (create, import, move): `personal` anyone; `unit` unit admins of that unit and global administrators; `org` `template.publish`.
* **Review** (approve, send back): `catalogue.review` (administrators by default, grantable with `rbac.grants`), and unit admins for the items of their units.

| Method & path | Description |
|---|---|
| `GET /api/v1/catalogue` | Search. Query: `q` (≤ 200 characters; words match title, option texts, explanations, description, topic, objective and tags by prefix), `kind`, `slide_type`, `quiz_kind`, `language`, `topic`, `objective`, `difficulty` (1–5), `status`, `scope`, `unit`, `owner` (`me` or a user id), `tags` (comma separated, all must match), `featured=1`, `usable=1` (only approved items when the organisation requires it), `sort` (`relevance` default with `q`, otherwise `recent`; also `used`, `title`, `featured`), `limit` (1–50, default 20), `offset`. → `{items:[CatalogueItem], total, limit, offset, approved_only, kinds, statuses, scopes, slide_types, quiz_kinds, languages, categories, facets:{kinds, slide_types, languages}, can:{publish_org, review, units:[Unit], settings, starter}}`. `slide_types` and `languages` list only values that some item the caller can see has (plus the current filter value); `facets` counts those items by kind, slide type and language. Items that exist in other languages (the starter question bank) carry `translation_group` and `translations:[{id, language, title, can_use}]`: the other language versions the caller can see, with whether the caller may insert them. |
| `GET /api/v1/catalogue/{cid}` | `{item, doc?, versions:[Version], unit_name?}`. `doc` (`{title, settings, slides}`) is the version the caller reads: the latest for managers and reviewers, otherwise the approved one. `versions` only for managers and reviewers. `item.translations` lists the other language versions as in the search. |
| `GET /api/v1/catalogue/{cid}/versions/{v}` | `{version, doc}`; other than the approved version only for managers and reviewers (`404` otherwise). |
| `PUT /api/v1/catalogue/{cid}` | Manage. `{title, description?, language?, category?, topic?, objective?, difficulty?, tags?, scope?, unit_id?, slides?, submit?}`. Changing `scope`/`unit_id` needs publish rights for the new scope. With `slides`, new content: it replaces a draft or review version in place, or adds a new draft version when the latest is approved or retired. → `CatalogueItem` |
| `DELETE /api/v1/catalogue/{cid}` | Manage. `204`. Slides already inserted in presentations stay. |
| `POST /api/v1/catalogue/{cid}/status` | `{action, version?, note?}`. `action`: `submit` (draft → review) and `withdraw` (review → draft) need manage rights; `approve` (review → approved) and `reject` (review → draft, `note` required, ≤ 500 characters) need review rights; `retire` (any → retired) needs either. Only the latest version moves (`version` defaults to it; another value answers `409 status`, as does a status that changed meanwhile). Every change is audited as `catalogue.<action>`; approvals and rejections record whether the reviewer is the owner or author (`own`). → `CatalogueItem` |
| `GET /api/v1/catalogue/{cid}/stats[?index=]` | Aggregated statistics of slide `index` (default 0) over the presentations that used the item (newest 200): `{stats:{uses, responses, correct_share?, avg_time_ms?, discrimination?, upper_share?, lower_share?, options:[{id, label, count, share, correct?, upper}], flags, suppressed?, min_responses}, index, slides:[title]}`. `flags`: `small_sample` (< 30 answers), `too_easy` (> 90 % correct), `too_hard` (< 30 %), `ambiguous` (the top 27 % prefer a wrong option), `low_discrimination` (< 0.2). With fewer answers than `privacy.min_group_size` only counts are returned (`suppressed`). No individual answers or names. |
| `POST /api/v1/catalogue/{cid}/use` | Template items: `201 Presentation`, a new presentation of yours from the usable version, with provenance on every slide. `409 not_template` for other kinds. |
| `GET /api/v1/catalogue/export?ids=a,b[&format=json\|pdf\|docx\|rtf\|svg\|jpg]` | 1–500 items you can see, as a `plenum-catalogue` file (YAML by default) with the version you read, or their slides as a [document or pictures](#document-and-picture-formats). Audited (with `format` for documents). |
| `POST /api/v1/catalogue/starter` | Adds the starter content as approved organisation items tagged `starter`: the questions and quiz sets of the built-in examples, and the built-in question bank (every question and quiz set once per language, en, sv, nb, da and fi, linked by a `translation_group`). Skips items already there (same kind, language and title, or same translation group and language), so it is safe to run again: it only adds what is missing. Needs organisation publish and review rights (`403` otherwise). → `{added}`. Audited as `catalogue.starter`. |
| `DELETE /api/v1/catalogue/starter` | Deletes every organisation-scope item tagged `starter` (personal and unit items with the tag stay). Same rights as adding (`403` otherwise). Slides already inserted in presentations stay. → `{removed}`. Audited as `catalogue.starter_remove`. |
| `POST /api/v1/catalogue/import[?format=csv][&scope=][&unit=][&language=]` | Body (≤ 2 MiB): a catalogue file, a presentation document (one item per slide) or, with `format=csv`, a question CSV with the extra columns `tags`, `difficulty` (1–5 or easy/medium/hard in the five languages), `topic` and `objective`. Items are created as drafts in `scope` (default `personal`; publish rights needed, else `403`). ≤ 500 items. → `{created:[CatalogueItem], errors:[{row, message}], warnings}`. Audited. |
| `POST /api/v1/presentations/{id}/catalogue` | Read access to the presentation for a personal item, share access for the unit and organisation scopes (as for publishing to the gallery). Save to the catalogue: `{kind, slide_ids, title?, description?, language?, category?, topic?, objective?, difficulty?, tags?, scope?, unit_id?, submit?}` → `201 CatalogueItem`; or `{item_id, slide_ids, submit?}` → `200`: new content for an item you manage. `question` takes one interactive slide, `slide` one slide, `quiz` 1–50 quiz slides, `template` the whole presentation. Skip logic, hidden flags and provenance are dropped. |
| `POST /api/v1/presentations/{id}/catalogue/insert` | Write access. `{items:[{id, index?, slide_id?}]}` (1–50) → `{slides:[Slide]}`: the usable version's slides with new ids (or `slide_id`, to update a slide in place) and `source` set. The client inserts them and saves; the use is recorded for statistics. `403 not_approved` when the item has no usable version (retired, or a draft while insertion is restricted to approved items). |
| `GET /api/v1/presentations/{id}/catalogue/updates` | Read access. `{updates:[{slide_id, item_id, title, index, version, approved_version}]}`: slides whose item has a newer approved version. |
| `POST /api/v1/presentations/{id}/draw` | Write access. Draws the questions now (for the open session, if any) → `{draw, presentation}`. `400` when `settings.draw` is off or nothing matches. Draws also happen automatically when a session starts. |
| `GET /api/v1/presentations/{id}/draws` | Read access. `{draws:[{id, run_id, items:[{item_id, version, index, slide_id, title}], created_at}]}`, oldest first (the newest 200 are kept). |
| `GET`, `PUT /api/v1/admin/catalogue/settings` | `users.manage`. `{approved_only}`: only approved items can be inserted or drawn. Kept for compatibility: the value is the setting `catalogue.approved_only` ([server settings](#server-settings)); a PUT stores it as an admin setting (`409 locked` when the file locks it or switches editing off) and is audited as `catalogue.settings`. |

CatalogueItem:

```json
{ "id": "…", "kind": "question", "scope": "unit", "unit_id": "…", "owner_id": "…", "owner_name": "Ann",
  "status": "draft", "version": 3, "approved_version": 2, "title": "Capital of Norway?", "description": "",
  "slide_type": "quiz", "quiz_kind": "", "language": "en", "category": "", "topic": "Geography",
  "objective": "Name the Nordic capitals", "difficulty": 2, "tags": ["geography"], "featured": false,
  "uses": 14, "slides": 1, "created_at": 0, "updated_at": 0,
  "mine": true, "can_manage": true, "can_review": false, "can_use": true, "visible_version": 3 }
```

Limits: 50 000 items in total, 2 000 personal items per person, 10 000 versions per item, 50 slides per quiz set, 64-character topics, 200-character objectives, 1 000-character descriptions; tags as for presentations.

### Quiz generator

Builds a quiz from the question bank and the catalogue, or from pasted text or CSV (see [USAGE.md](USAGE.md#quiz-generator)). Every endpoint needs `presentation.create`; the presentation endpoints also need write access to the presentation (`404` otherwise). Bodies are at most 96 KiB (`413`), unknown fields are refused, and nothing is stored until `POST /api/v1/quizgen` or `POST /api/v1/presentations/{id}/quizgen`.

| Method & path | Description |
|---|---|
| `GET /api/v1/quizgen/topics[?language=]` | `{topics:[{name, count}], total, max_questions}`: the topics of the quiz questions the caller may use in that language (default `en`): the built-in question bank, catalogue question items and the questions of up to 20 quiz sets, each question counted once. |
| `POST /api/v1/quizgen/questions` | A draft of questions, not stored. `source` is `bank`, `text`, `csv` or `ai`. **bank:** `{source, language, topics?, tags?, min_difficulty?, max_difficulty?, count, kinds?, shuffle?, exclude?}`: `count` 1–50, ≤ 10 `topics` (exact, case-insensitive), ≤ 5 `tags` (all must match), difficulty 1–5 (unrated questions only with the full range), `kinds` of `choice`, `true_false`, `type_answer`, `order`, `number`, `match`, `categorize`, `graded`, `pin` (default: all), `exclude` ≤ 200 keys or titles already in the draft (for **Swap** and **Generate again**). The topics take turns and duplicates (same item, translation group or title) are dropped. **text** / **csv:** `{source, language, text}` with `text` ≤ 64 KiB in the [text format](USAGE.md#quiz-generator) or as a [question CSV](USAGE.md#csv-columns). **ai:** `{source, language, topic?, text?, count?, kinds?, difficulty?}`: a `topic` (≤ 200 characters) or a `text` (≤ 64 KiB) or both, `count` 1–50 (default 10), `kinds` of `choice`, `true_false`, `type_answer`, `order` (default: all), `difficulty` 0 (mixed) or 1–5; on the presentation endpoint the language is the presentation's. It goes through the [AI](#ai-assistant) gate (AI on, the presentation's `ai_opt_out`, the per-user rate limit) and is audited as `ai.quiz`; the response adds `ai` (as in the AI endpoints) and `dropped` (suggestions the sanitiser left out). There is no built-in fallback: on any failure `questions` is empty and `ai.reason` says why. → `{questions:[{key, slide, origin}], available?, issues:[{line?, code?, n?, message?}], dropped?, ai?}`. `origin` is `{kind:"catalogue", item, version, index?, topic?, difficulty?}`, `{kind:"bank", bank, topic?, difficulty?}`, `{kind:"text", line}` or `{kind:"ai"}`. Issue `code`s: `noQuestion`, `unknownLine`, `emptyQuestion`, `emptyField`, `noAnswers`, `noCorrect`, `tooFewOptions`, `tooManyOptions`, `tooFewItems`, `tooManyItems`, `tooManyAccepted`, `mixed`, `titleTooLong`, `optionTooLong`, `duplicateOption`, `tooMany`, `notQuiz`, `invalid` (`n` is the limit, CSV rows carry `message`). |
| `POST /api/v1/presentations/{id}/quizgen/questions` | The same, with write access to the presentation. |
| `POST /api/v1/quizgen` | Creates a presentation. `{title?, language, questions:[{slide, origin}], options:{time_limit?, points?, leaderboard_every?, teams?, title_slide?, podium?}}`: 1–50 questions, each a valid quiz slide; `time_limit` 5–300 (graded questions keep theirs), `points` 10–10 000, `leaderboard_every` 0–50, `teams` 0 or 2–12. The title defaults to "Quiz" in the language. Slides get new ids; skip logic, hidden flags and any `source` the client sent are dropped; a `catalogue` origin keeps its provenance (and counts a use) only when the caller may use that item version, otherwise the slide is kept as plain text. → `201 Presentation`. Audited as `quizgen.create` with the number of questions per origin. |
| `POST /api/v1/presentations/{id}/quizgen` | The same body; the language is the presentation's. → `{slides:[Slide], teams?}` to insert after the current slide (start screen, questions, leaderboards), with `teams` (TeamSettings) only when team play is not on yet. The client saves the presentation; the slide limit is checked here (`400`). Audited as `quizgen.insert`. |

### Content slide charts (`data_chart`)

A slide of type `content` may carry a presenter-authored chart. It is ignored (dropped) on other slide types, sent to big screens, presenter consoles and participant phones, and round-trips through YAML/JSON export and import.

```yaml
- type: content
  title: Revenue per quarter
  data_chart:
    type: grouped_column      # see the list below
    title: Revenue, MSEK      # optional, ≤ 200 characters
    unit: MSEK                # optional, ≤ 16 characters, shown with values
    labels: [Q1, Q2, Q3, Q4]  # 1–50 rows, each 1–80 characters
    series:                   # 1–8 series
      - name: "2025"          # 1–80 characters
        values: [10.5, 12, 11.2, 14]   # exactly one number per label
      - name: "2026"
        values: [12.1, 13.4, 15, 17.8]
    y_min: 0                  # optional axis start (gauge: ring start)
    y_max: 20                 # optional axis end (gauge: target); must be > y_min
    hide_values: false        # optional: hide value labels
    hide_legend: false        # optional: hide the legend
```

| `type` | Uses | Extra rules |
|---|---|---|
| `column`, `bar` | first series | – |
| `grouped_column`, `stacked_column`, `stacked_bar` | all series | – |
| `line`, `area`, `stacked_area` | all series | – |
| `pie`, `donut`, `funnel` | first series | first series values ≥ 0 with a total > 0 |
| `scatter` | each label is a point: series 1 = x, others = y | ≥ 2 series |
| `radar` | all series, labels are the axes | ≥ 3 labels |
| `gauge` | first value of the first series | – |
| `waterfall` | first series: start value, then changes; a total is appended | – |
| `table` | all series | – |
| `grouped_bar` | all series, horizontal | – |
| `percent_bar` | all series, each label stacked to 100 % of its total | no negative values |
| `lollipop` | first series | – |
| `dumbbell` | series 1 = from (before), series 2 = to (after) | ≥ 2 series |
| `bubble` | each label is a bubble: series 1 = x, series 2 = y, series 3 = size (area) | ≥ 3 series; sizes ≥ 0 |
| `heatmap` | all series: labels are rows, series are columns, the value shades each cell | – |
| `treemap` | first series, tiles sized by value | first series values ≥ 0 with a total > 0 |
| `histogram` | first series: raw observations (one per label), counted in bins — one per whole number when every value is whole and there are at most 21, otherwise ten equal bins over the observed range | – |
| `box_plot` | all series: each series is a group of raw observations (one per label); minimum, quartiles (linear interpolation), median, maximum and mean | – |

In the document exports (PDF, PPTX, DOCX, RTF) `lollipop` and `treemap` are drawn as bars, `histogram` as columns of its bins, `box_plot` as box plots plus a table of n, minimum, quartiles, median, maximum, mean and standard deviation; the other new types fall back to a table of the numbers.

Validation (`400 invalid` with `field` such as `slides[3].data_chart.series[0].values[2]`): unknown types (case-sensitive), empty labels or names, a values array whose length differs from `labels`, and values (or `y_min`/`y_max`) that are not finite or exceed ±1e15 are rejected. YAML `.nan`/`.inf` are rejected; JSON cannot express them. Text is cleaned like other slide text (control and invisible characters removed, whitespace collapsed, truncated to the limits) and `-0` becomes `0`.

#### Pictures from PowerPoint

A slide's main picture is the largest `p:pic` on the slide whose relationship points to a part under `ppt/media/`. Pictures are only stored when `include_content=1` (they appear on the generated content slides) and are processed like this:

1. read with a bounded reader (≤ 16 MiB per picture, ≤ 96 MiB per file; larger ones are skipped);
2. decoded only if the header says PNG, JPEG or GIF of at most 8192 px per side and 16.7 megapixels (SVG, EMF/WMF, TIFF and WebP are skipped);
3. re-encoded (JPEG stays JPEG, PNG and GIF become PNG), which removes EXIF and GPS data, comments and trailing bytes;
4. checked again by the upload validator and against `media.max_bytes`, then stored once per distinct picture and audited as `media.upload` with `source: pptx`.

Relationship targets that leave the package (`../../`, absolute paths outside `ppt/`, `TargetMode="External"`, URLs), archive entries with unclean names, more than 5000 parts, oversize XML parts and DTD entities are rejected or ignored.

#### Question files

`POST /api/v1/convert/questions` turns spreadsheets into draft slides. Rows that cannot be imported are skipped and listed in `errors` with their row number (CSV line or spreadsheet row), sheet and column; `warnings` describe changes (for example a clamped time limit). Formulas in `.xlsx` files are never evaluated: the value Excel saved is used. The formats are described in [USAGE.md](USAGE.md#importing-questions).

```bash
curl -b cj -H "X-CSRF-Token: $CSRF" -H 'Content-Type: text/csv' --data-binary @questions.csv \
     "$B/api/v1/convert/questions?format=csv&language=sv" | jq '{errors, slides: [.presentation.slides[].title]}'
```

Export and re-import as Markdown:

```bash
curl -b cj "$B/api/v1/presentations/$ID/document?format=md" -o deck.md
curl -b cj -H "X-CSRF-Token: $CSRF" -H 'Content-Type: text/markdown' --data-binary @deck.md $B/api/v1/presentations/import
```

Convert a PowerPoint file to questions:

```bash
curl -b cj -H "X-CSRF-Token: $CSRF" --data-binary @deck.pptx \
     "$B/api/v1/convert/slides?language=sv&include_content=1" | jq .presentation
```

---

## Live control

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/presentations/{id}/live` | present | Current `PresenterFrame` |
| `GET /api/v1/presentations/{id}/live/stream` | present | SSE stream of `PresenterFrame` |
| `POST /api/v1/presentations/{id}/live` | present | Send a `Control`. Returns the new `PresenterFrame`. |
| `GET /api/v1/presentations/{id}/live/ws` | present | WebSocket stream of `PresenterFrame` |
| `POST /api/v1/presentations/{id}/projector` | present | Big screen display: `{"enabled": bool?, "scale": 50–300?}` (projector mode and zoom in percent; omitted fields keep their value; at least one is required). Saved in `settings.projector_mode` / `settings.projector_scale`, audited as `live.projector`. Returns the new `PresenterFrame`. |
| `POST /api/v1/presentations/{id}/remote` | present | Create a phone remote link. `201` with `{"url", "token", "expires_at" (ms), "qr" (data: URI of an SVG QR code)}`, `Cache-Control: no-store`. Audited. |
| `DELETE /api/v1/presentations/{id}/remote` | present | Revoke every remote link of the presentation. `204`. Audited. |
| `POST /api/v1/presentations/{id}/live/followup` | write **and** present, or co-host `followup` | [Ask a follow-up](#ask-a-follow-up): insert a question after a slide and optionally show it. |
| `POST /api/v1/presentations/{id}/live/enter` | present | [Links between presentations](#links-between-presentations): start this presentation at a linked slide, with the way back. |
| `POST /api/v1/presentations/{id}/live/leave` | present (also on the target) | Hand this presentation's audience over to another presentation and stop it. |
| `POST /api/v1/links/chain` | `presentation.read.own` | Whether choosing `to` as the [next presentation](#next-presentation-chains) of `from` makes a loop: `{from, to}` → `{loop, path: [titles]}`. |
| `POST /api/v1/links/resolve` | `presentation.read.own` | Check link targets for the caller: `{refs: [{presentation, slide?}]}` (≤ 200) → `{links: [LinkInfo]}`. |
| `GET /api/v1/presentations/{id}/join` | present | How people join: `{code, code_url, qr_only, qr_rotate, qr_url?, custom_codes, code_length}` (`qr_url` only for QR-only presentations; `Cache-Control: no-store`) |
| `PUT /api/v1/presentations/{id}/join/code` | present | [Change the session code](#session-codes): `{"code": "BIOLOGY7"}` or `{"random": true}`. Returns the join info. |
| `POST /api/v1/presentations/{id}/join/qr` | present | Rotate the QR join link: the old link stops admitting new people at once. Returns the join info. Audited as `presentation.join_link_rotate`. |

### Links between presentations

A slide's `links` are buttons in the presenter console that move the live session to another presentation (see [USAGE](USAGE.md#links-between-presentations) and [ARCHITECTURE](ARCHITECTURE.md#links-between-presentations)). Every presentation keeps its own session, code, participants and results; following a link is two requests, each sent to (and in a cluster routed to the owner of) its own presentation:

1. `POST /api/v1/presentations/{target}/live/enter` `{"slide": "<slide id or empty>", "via": "link", "stack": [{"id": "<presentation>", "slide": "<slide id>", "via": "link"}]}` starts the target at the slide (or its first visible slide when the slide is empty or was removed) and stores the way back (`state.link_stack`). → `{frame: PresenterFrame, slide_found}`.
2. `POST /api/v1/presentations/{origin}/live/leave` `{"to": "<target id>", "via": "link"}` stops the origin and records where its audience went (`state.forward`); its participant frame then carries `follow`, and phones move on to the target's code. → `PresenterFrame`.

Going back is the same pair in the other direction with `via: "back"`: `enter` on the previous presentation with the remaining stack, then `leave` on the current one.

| Field | Rules |
|---|---|
| `via` | `link`, `chain`, `auto` or `back` (`400 bad_action` otherwise; stack entries take `link`, `chain` or `auto`). |
| `slide` | Empty or a slide id; an unknown id falls back to the first visible slide with `slide_found: false`. |
| `stack` | Newest last, at most 64 entries in the request. Every entry must be a presentation the caller may present now: others are dropped. Titles come from the database. The stored way back keeps the last 16. |
| `to` | A presentation the caller may present (`404 not_found` otherwise, audited as denied), not the presentation itself (`400 bad_action`). |

Both endpoints need the present permission on the presentation in the path; `leave` checks the target too. Archived presentations are `409 archived`; [rehearsal runs](#rehearsal-and-demo-runs) refuse links (`400 bad_action`). `enter` opens or resumes the target's analytics run, `leave` ends the origin's. Audited as `live.link_enter` (`via`, `from`, `slide`, `slide_found`, `depth`) and `live.link_leave` (`to`, `via`). A `start` control clears `state.forward`; the `link_clear` control clears the way back and `forward`.

`LinkInfo` (from `POST /api/v1/links/resolve`, which needs no present permission):

```json
{ "presentation": "…", "slide": "…", "status": "ok", "title": "Deep dive", "slide_title": "Which part?", "slide_index": 2, "slides": 9 }
```

`status` is `ok` (the caller may present it), `read_only` (the caller may open it but not present it), `archived`, `slide_missing` (the slide was removed) or `unavailable` (deleted, or not visible to the caller: the two are not told apart, and no title is sent). `slide_index` is −1 for the start of the presentation or a missing slide.

### Next presentation (chains)

`settings.next` names the presentation that follows this one. The console offers it when the presenter passes the last slide or ends the session, and follows it like a link (`enter` with `via: "chain"`, or `"auto"` when it started by itself after `delay` seconds; then `leave`). The countdown runs in the console, so nothing starts while no console is open.

* **Loops.** Saving (`PUT` and `PATCH`) walks the chain through the presentations the saving user can read (at most 50 steps). A chain that comes back to the presentation is refused (`400 invalid`, field `settings.next`) unless `allow_loop` is true; a presentation can never be its own next one. The walk runs only when `next` or `allow_loop` changes, so a change elsewhere in the chain never blocks saving. `POST /api/v1/links/chain` lets the editor ask before saving: `path` holds the titles from `to` to `from` (it stops at a presentation the caller cannot read, which tells nothing about what follows).
* **Automatic starts.** At most 10 presentations in a row start by themselves: `enter` with `via: "auto"` when the way back already ends with more than 10 automatic steps is `409 chain_limit`, and the console then offers the button instead. A presenter's own start (`via: "chain"`) always works and starts the count again.
* The next presentation is exported and imported with the settings; when the importing user cannot open it, the import keeps it and reports a warning with `field: "settings.next"`. Embed screen frames leave `settings.next` out.

### Session codes

`PUT /api/v1/presentations/{id}/join/code` sets the presentation's join code (people who may present: owner, co-owner, editor, presenter roles).

* A chosen code is 4–12 characters A–Z and 0–9 after normalisation (case-insensitive; spaces, dashes and dots are dropped; any other character → `400 invalid`). Reserved words (built in, plus `live.reserved_codes`) and offensive words → `400 invalid` with `field: "code"`. With `live.custom_codes: false` only `{"random": true}` is accepted (`403 custom_codes_disabled`).
* Codes are unique across the server, including codes given up less than `live.code_quarantine` ago (default 24 h): `409 code_taken` with `"suggestions": ["BIOLOGY72", …]` (up to five free codes). Two presentations racing for the same code cannot both get it.
* The old code stops admitting new participants at once; connected participants are unaffected, and people who joined before can still resume with it until the quarantine ends. Across a cluster every node finds the presentation by its new code at once and by the old one through the quarantine table.
* Rate limit: 10 changes a minute per user (`429 rate_limited`). Every change and every refused attempt is audited as `presentation.code_change` (`old`, `new`, `random`, or `reason: invalid|taken`).

### Ask a follow-up

`POST /api/v1/presentations/{id}/live/followup` inserts one new open-text or multiple choice question into the presentation and the running session, without saving the whole document (see [ARCHITECTURE](ARCHITECTURE.md#follow-up-inserts-from-the-console)). The caller needs both write and present access (owner, co-owner, editor, or an admin), or must be a [co-host](#co-hosts) with the `followup` capability (audited with `"via": "cohost"`); viewers, moderators and co-hosts without it get `404`, a caller who may edit but not present `403 forbidden`. CSRF token required. Body (at most 16 KiB, unknown fields refused):

```json
{ "request_id": "fu3k9…", "after": "<slide id>", "after_index": 2,
  "type": "multiple_choice", "title": "Which should we fix first?", "options": ["Docs", "Mentors"], "multi_select": false,
  "activate": true,
  "ai": { "source": "ai", "provider": "eu", "edited": true } }
```

| Field | Rules |
|---|---|
| `request_id` | Required, 1–32 characters `[A-Za-z0-9_-]`. The idempotency key: the same user sending the same id again gets the first result with `replayed: true` and nothing changes, also after a restart (the slide id is derived from presentation, user and request id). |
| `after` | The slide to insert after (normally the current slide). Empty: the session's current slide. |
| `after_index` | Optional: where the client last saw `after`; only used to report `anchor: "moved"`. |
| `type` | `multiple_choice` or `open_text` (`400 invalid` otherwise). |
| `title` | Required, at most 300 characters. |
| `options` | Multiple choice: 2–8 non-empty, distinct (case-insensitive) labels of at most 200 characters. Not allowed for open text. |
| `multi_select` | Multiple choice: participants may pick several options. |
| `max_entries` | Open text: answers per participant, 1–10 (default 3). |
| `activate` | Go to the new slide and open voting (starts the session when it is not running). |
| `ai` | Optional provenance when the question started as a suggestion: `source` `ai` or `fallback`, `provider`, `edited` (whether the presenter changed it). `source: "ai"` adds the "Suggested by AI" speaker note. |

`200`:

```json
{ "slide_id": "…", "index": 3, "anchor": "found", "replayed": false, "activated": true, "revision": 12,
  "slide": { "...Slide": "" }, "presentation": { "...Presentation": "" }, "live": { "...PresenterFrame": "" } }
```

`anchor` is `found`, `moved` (a co-editor moved `after`; the question follows it at its new position) or `missing` (`after` was deleted; the question went last). On a replay `anchor` is omitted and `index` is the slide's current position, or `-1` when it has been deleted since: the live session remembers recent request ids (the last 4096 keyed actions per session) and does not insert it again. Only after a restart, a retry of a request whose slide was deleted in the meantime would insert it once more. Errors: `400 invalid` (validation, or the presentation already has 200 slides), `413 too_large`, `503 moved`/`busy` as for other presenter actions. In cluster mode the request is routed to the node that owns the session like every presenter action.

Editors with the presentation open receive the change as a normal saved revision; the presence frame's `last` carries `"followup": "<slide id>"`. Every insert is audited as `presentation.followup` with `slide`, `type`, `index`, `anchor`, `revision`, `activated` and `via` (`console` or `remote`); AI-assisted inserts add `assisted_by: "ai"`, `ai_source`, `ai_provider` and `ai_edited`. Replays are not audited again.

`Control`:

```json
{ "action": "goto", "index": 3, "target": "", "status": "", "word": "" }
```

| `action` | Fields | Effect |
|---|---|---|
| `start` | – | Opens the presentation for participants and enters the current slide |
| `stop` | – | Closes it. Participants see "waiting". |
| `next` / `prev` | – | Navigate. Resets lock and reveal. Results start visible unless `settings.hide_results`. |
| `goto` | `index` | Jump to slide `index` (0-based) |
| `show_results` / `hide_results` | – | Toggle result visibility on the big screen (and on phones when `results_on_phones`) |
| `lock` / `unlock` | – | Stop or allow voting on the current slide |
| `reveal` | – | Quiz, or a number or slider slide with a `correct_value`: show the correct answer and results (guesses then close). On a prediction slide: the same as `phase` with `reflect` |
| `phase` | `status` | Prediction: `predict` or `reflect` (reveal the actual answer, close predictions, open reflections); before/after: `before` or `after`. Other values or slides: `400`. Allowed for phone remotes |
| `video_play` / `video_pause` | – | Play or pause the current slide's video on the big screens (`400 bad_action` without a video or when not started) |
| `video_restart` | – | Jump back to the start of the video |
| `video_seek` | `position` (seconds, 0–86400) | Jump to a position |
| `restart_timer` | – | Quiz: restart the countdown |
| `timer_start` | – | Start (or resume) the [countdown](#countdowns) of the current slide. After it ran out, restarts the full duration and, on a slide that closes answers at zero, reopens voting. Also from the phone remote |
| `timer_pause` | – | Pause a running countdown (`400 bad_action` when it is not running). Also from the phone remote |
| `timer_add` | – | Add 30 s (capped at 30 min). After it ran out, runs again for 30 s and, on a slide that closes answers at zero, reopens voting. Also from the phone remote |
| `timer_stop` | – | Cancel the countdown and reset it to the full duration. Voting stays as it is. Also from the phone remote |
| `show_join_qr` / `hide_join_qr` | – | Show or hide the full-screen join QR code on the big screens (also from the phone remote) |
| `special_show` | `status` (`start`/`pause`/`end`), `index?` (pause: minutes 1–240; 0 uses the slide's length or 10), `target?` (slide ID of that type) | Show a [start, pause or end screen](#start-pause-and-end-screens) over the deck without moving (also from the phone remote). The content comes from `target`, else the deck's first slide of that type, else defaults. Replaces a screen already shown. |
| `special_hide` | – | Hide it again; the deck is where it was. `next`, `prev`, `goto` and `stop` hide it too. |
| `break_add` | `index` (minutes, −60 to 120, not 0) | Lengthen or shorten the break shown, or that of the current pause slide; never ends before now (`400 bad_action` without a break). Also from the phone remote |
| `show_spread` / `hide_spread` | – | Also show the [spread of the answers](#spread-of-the-answers) on the big screens under the results (`state.spread_screen`); the console shows it on its own |
| `sound_mute` / `sound_unmute` | – | Silence every big screen ([sound](#sound)); `state.sound_muted`. Also from the phone remote |
| `phones_mute` / `phones_unmute` | – | Tell phones to stop playing sound; `state.phones_muted`, and `sound_muted` in the `ParticipantFrame`. Also from the phone remote |
| `effects_off` / `effects_on` | – | Turn the slides' [visual effects](#slide-effects) off or on on every big screen and phone; `state.effects_off` and `effects_off` in the `ParticipantFrame`. A session starts with `settings.effects_off` |
| `effect_play` | `target?` (an effect `kind`; empty: the current slide's effect), `status?` (`low`/`medium`/`high`) | **Play effect now:** plays an effect once on every big screen (`state.effect_play`: `{seq, slide, at, effect}`; `seq` grows with each play). The slide's own effect keeps its colours, wind and length. Phones get it as `effect_play` in the `ParticipantFrame` only when the current slide's effect is marked for `phones`, and never a shake, zoom, reveal or title effect. `400 bad_action` while the session is stopped or effects are off, for an unknown kind or intensity, or without a kind on a slide without an effect; `429 rate_limited` within 1.5 s of the previous play or beyond 20 plays a minute per user (burst 6, when rate limiting is on). Not available from the phone remote |
| `reset` | `target?` (slide ID) | Start a new round for the slide (current slide by default). Old answers are kept in the database but excluded from results and export. |
| `reset_all` | – | New round for every slide |
| `link_clear` | – | Forget the [way back](#links-between-presentations) (`state.link_stack`) and where the audience was handed over to (`state.forward`) |
| `entry_status` | `target` (entry ID), `status` (`visible`/`hidden`/`pending`) | Moderate an open-text or word-cloud entry. On open text, quadrant note and reflection slides the target stands for its group: every reply of the current round with the same text (as grouped in `entries`), area and status is changed in one write |
| `hide_word` / `show_word` | `word` | Remove a word from, or restore it to, the current word cloud. With merging on, hiding a word hides every spelling merged with it. |
| `merge_words` | `status` (`on`/`off`) | Merge similar words on the current word cloud (overrides the slide's `merge_words`) |
| `split_word` / `join_word` | `word` | Keep a spelling out of merging, or merge it again (at most 200 per slide; cleared by `reset`) |
| `question_status` | `target` (question ID), `status` (`visible`/`hidden`/`pending`/`answered`) | Moderate a Q&A question |
| `question_delete` | `target` | Delete a question and its votes |
| `replies_scroll` | `index` | Open text, reflection or Q&A slide: the first reply the big screen shows (0 is the top), counted in the list the audience sees (the grouped `entries`, or the public questions in screen order). `400 bad_action` outside that list, with no session running, or on another slide type |
| `replies_zoom` | `target` (entry or question ID) | Show one reply large on every big screen: open text, quadrant note or reflection (an entry id of the group, while the results are shown, a prediction only after the reveal) or a visible or answered question. `404 not_found` for a reply the audience cannot see |
| `replies_unzoom` | – | Close the reply shown large. Going to another slide, `reset` of the slide and `reset_all` also clear the scroll position and the large view |
| `puzzle_reveal` | `status` (`on`/`off`) | Crossword, word search, jigsaw, sudoku or nonogram: show the whole solution on the big screen and the phones (and results), or hide it again. Phones can no longer change answers while it is shown. `400 bad_action` on other slides |
| `bingo_call` | `target?` (term id) | Classic bingo: call a term (`target`), or a random term not called yet without one. Calling an unknown or already called term, or calling in a buzzword bingo, is `400 bad_action` |
| `bingo_uncall` | `target` (term id) | Classic bingo: take a call back (bingos already won stay won) |
| `grade` | `slide?` (slide ID, default the current slide), `target` (answer key from `results.quiz.grading[].key`), `status` (`correct`/`partial`/`incorrect`), `points` (partial: 1 to the slide's points − 1), `comment?` (longer than 500 characters is cut) | Grade a graded free-text quiz answer: correct earns the slide's points, incorrect 0, partial `points`; no speed bonus. Can be changed later and used after moving on. Audited as `live.grade` (slide, answer key, status and points; never the comment); not available to phone remotes. Errors: `bad_action` (not a graded quiz slide), `not_found` (unknown answer key, or the slide was reset), `invalid` (status, points or comment). |

Quiz timing:

* Entering a quiz slide starts its timer.
* Results are revealed automatically at the deadline.
* Re-entering an already answered quiz shows it as finished. Use `reset` to play it again.

### Countdowns

Any slide except a quiz question can have a `timer` of 10–1800 seconds: questions and content, leaderboard and Q&A slides. Quizzes keep their own `time_limit` and are not affected. Three options (stored only when they differ from the default, and dropped without a `timer`):

| Field | Values | Default |
|---|---|---|
| `timer_start` | `manual`, `auto` | `manual`: entering the slide arms the countdown, paused at its full duration, and the presenter starts it with `timer_start`. `auto`: it starts when the slide is entered (or when the session starts on it). |
| `timer_end` | `lock`, `show` | `lock` on questions: at zero the slide is **locked** exactly like `lock`. `show`: answers stay open. Content, leaderboard and Q&A slides only show the clock (the field is dropped). |
| `timer_show` | `both`, `screen`, `phones` | `both`. `screen`: not sent to phones; `phones`: not sent to embedded big screens (the console and `/screen` get it with `timer.show`, and the screen hides it). |

Presenter clock (presenter pace, and content slides in any pace):

* The **server is the source of truth**: the deadline is stored in the persisted live state (it survives a restart) and checked on every broadcast tick and before every answer. With `lock`, answers after the deadline get `409 locked` and phones show "voting is closed"; `unlock`, `timer_add` and `timer_start` reopen voting. With `show` (and on content slides) none of the timer actions changes `locked`.
* `TimerView`: `{duration (s), running, deadline? (Unix ms, while running), remaining (ms, as of server_time), expired?, auto?, lock?, show? ("screen" or "phones")}`.

Participant clock (audience pace): a question with `timer_start: auto` runs a countdown per participant, from the first [`/countdown`](#post-apiv1livecodecountdown) call or, without one, the participant's first answer, on the server's clock. With `lock` the server refuses answers more than 3 s after the participant's deadline (`409 time_up`), whatever the phone's clock says. A `manual` countdown is not used in audience pace. The participants' start times are stored in the database (first start wins), so a restart or a move to another node keeps every deadline; they are deleted with the presentation's results and by the retention purge. `reset` starts a new round and new countdowns.

### Start, pause and end screens

`start`, `pause` and `end` slides are not questions: they take no answers, have no results, and exports, reports and analytics skip them. A `start` slide may have a `timer` (the "starting in" countdown); `pause` and `end` slides may not.

Both frames carry `special` while such a screen is shown, either because the current slide (presenter pace) is one, or because the presenter showed one over the deck with `special_show` (any pace):

```json
"special": { "kind": "pause", "overlay": true, "slide_id": "br", "title": "", "body": "Coffee in the hall",
  "image": "icon:coffee", "until": 1796227716577, "minutes": 15, "break_sound": "library:chime" }
```

* `kind` is `start`, `pause` or `end`; `overlay` is true for a screen shown over the deck. `slide_id` names the slide the content comes from (empty for defaults).
* `start`: `agenda`. `pause`: `until` (server ms; compare with `server_time`), `minutes`, `break_sound`. `end`: `feedback_url`, `contact`, and with `show_summary` a `summary` of `{participants, top?}` (`top`: up to three `{rank, nickname, score}` when the deck has a quiz).
* An empty `title` means the client's default in the audience language.
* With `settings.hide_start_on_phones` or `settings.hide_end_on_phones`, the participant frame leaves `special` out for that kind (and sends no slide, quiz, timer, results or progress with it) and carries `"calm": "start"` or `"calm": "end"` instead: the phone shows its plain waiting or thank-you screen. The presenter and screen frames are unchanged. Breaks are always sent.
* The shown screen is part of the persisted live state (`state.interstitial` `{kind, slide?, since, until?}`; a pause slide's break is `state.break_slide` and `state.break_until`), so it survives reconnects, restarts and an owner change in a cluster. Answers are refused with `409 locked` while an overlay screen is shown.

### Hidden slides

A slide with `hidden: true` is skipped by `next` and `prev` (and by *Up next*), and is not offered to participants in audience pace (answers to it get `409 not_current`). It stays editable, and `goto` still shows it when the presenter jumps to it explicitly. `start` on a hidden slide begins at the next visible one.

`start`, `stop`, `reset`, `reset_all` and all moderation actions are written to the audit log.

```bash
curl -b cj -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
     -d '{"action":"next"}' $B/api/v1/presentations/$ID/live
```

---

### Phone remote API

A remote link is `<public_url>/remote#<token>`. The token is HMAC-signed (purpose `remote`) and names the presentation, the user who created it, its expiry (`auth.remote_ttl`, default 12 h) and the presentation's current remote generation. Revoking rotates the generation, which is stored with the live state, so revoked links stay dead after a restart. Every request re-checks that the user exists, is enabled and may present the presentation, and that it is not archived; any failure is `401 remote_invalid`.

Send the token in the `X-Remote-Token` header. It carries no ambient credentials, so no CSRF token is needed; cross-origin `POST`s are still refused (`403 csrf`). Only `GET` requests (the event stream) accept it as `?t=`.

| Method & path | Description |
|---|---|
| `GET /api/v1/remote` | Current `PresenterFrame` (`Cache-Control: no-store`) |
| `GET /api/v1/remote/stream?t=` | SSE stream of `PresenterFrame` |
| `GET /api/v1/remote/ws?t=` | The same over WebSocket |
| `GET /api/v1/remote/slides` | The slides in order without content, `[{index, id, type, title, hidden?}]`, for mapping PowerPoint slides to Plenum slides (`Cache-Control: no-store`) |
| `GET /api/v1/remote/followup` | `{"allowed": bool}`: whether the link may [ask a follow-up](#ask-a-follow-up) (the presenter behind it may edit the presentation as well as present it; re-checked on every request). |
| `POST /api/v1/remote/followup` | The same body and answer as `POST /presentations/{id}/live/followup`. `403 forbidden` (audited as `remote.denied`) when the presenter may not edit the presentation. Audited with `"via": "remote"`. |
| `POST /api/v1/remote/control` | A `Control`, limited to `start`, `stop`, `next`, `prev`, `goto`, `show_results`, `hide_results`, `lock`, `unlock`, `reveal`, `phase`, `restart_timer`, `timer_start`, `timer_pause`, `timer_add`, `timer_stop` and `question_status` with `visible`, `hidden` or `answered`. Other actions: `403 forbidden` (audited as `remote.denied`). Every action is audited as `live.<action>` with `"via": "remote"`. |
| `POST /api/v1/remote/projector` | The same body and answer as `POST /presentations/{id}/projector` (`{"enabled": bool?, "scale": 50–300?}`), for the zoom buttons of the phone remote. Audited as `live.projector` with `"via": "remote"`. |

### Embed links

An embed link is `<public_url>/embed#<token>`: the big screen of one presentation, read-only, for iframes (see [INTEGRATIONS.md](INTEGRATIONS.md#embed-links)). The token is HMAC-signed (purpose `embed`) and names the presentation, the user who created it, its expiry (`integrations.embed_ttl`, default 720 h) and the presentation's embed generation, which is separate from the remote generation. Every request re-checks the user and `auth.Allowed`, like remote links; any failure is `401 embed_invalid`. All embed endpoints answer `404` when `integrations.embed.enabled` is false.

| Method & path | Description |
|---|---|
| `POST /api/v1/presentations/{id}/embed` | Present permission, CSRF. `201 {url, token, expires_at, code, participant_url}` (`Cache-Control: no-store`). Audited as `embed.create`. |
| `DELETE /api/v1/presentations/{id}/embed` | Present permission, CSRF. Revokes every embed link of the presentation. `204`, audited as `embed.revoke`. |
| `GET /api/v1/embed` | The current screen frame (`X-Embed-Token` header) |
| `GET /api/v1/embed/stream?t=` | SSE stream of screen frames |
| `GET /api/v1/embed/ws?t=` | The same over WebSocket |

The screen frame is a `PresenterFrame` redacted for the big screen: speaker notes, the next slide, hidden and unmerged words, hidden slides, team sizes and the remote and embed generations are removed; results are included only while the presenter shows them (or on a leaderboard), correct answers only after they are revealed, and Q&A only visible or answered questions.

### Integrations

| Method & path | Permission | Description |
|---|---|---|
| `GET /integrations/{vendor}/{file}` | none | Add-in and app pages and manifests (`powerpoint`, `teams`, `zoom`, `google-slides`, `shared`), with the server's address filled in. `404` when the integration is disabled. Each vendor directory has its own CSP (see [SECURITY.md](SECURITY.md#content-security-policy-per-route)). `/integrations/teams/plenum-teams.zip` and `/integrations/google-slides/plenum-google-slides.zip` are the generated packages. |
| `POST /api/v1/present-from` | `presentation.create` | `{url, language?}` → `201 Presentation`. Downloads a Google Slides deck (exported as PowerPoint) or a `.pptx` link from `integrations.present_from.allowed_hosts` and imports it. Errors: `400 bad_url`, `403 host_not_allowed` (host not allowed, private address or not https), `413 too_large`, `422 unsupported` (not a PowerPoint file), `502 fetch_failed`, `429 rate_limited` (6 per minute per user), `404` when disabled. Audited as `present_from.fetch` (host and outcome) and `presentation.present_from`. |
| `GET /api/v1/admin/integrations` | `system.overview` | `{public_url, host, https, hsts, embed, embed_ttl_hours, frame_ancestors, present_from, allowed_hosts, integrations: [{id, enabled, valid, error?, app_id?, files: [{name, url}]}]}` |
| `GET /api/v1/admin/integrations/checks` | `system.overview` | Set-up checks, computed without network requests: `{checked_at, groups: [{id, enabled, checks: [{id, status: pass\|warn\|fail, detail?, doc, test?, fix?, params?}]}], summary: {pass, warn, fail}}`. Group ids: `general`, `powerpoint`, `google-slides`, `teams`, `zoom`, `lti` (when enabled). Check ids and fixes are listed in [INTEGRATIONS.md](INTEGRATIONS.md#troubleshooting); `doc` links to the matching section. `fix` names another message than the check's usual one (for `tls_cert`: `not_loaded`, a renewal on disk that could not be loaded, with the reason in `detail` and the served certificate's remaining days in `params.days`; `unreadable`). |
| `POST /api/v1/admin/integrations/checks/{check}/test` | `system.overview` | Runs the optional outbound test of a check whose `test` is true (`public_url`: `GET <public_url>/healthz` and clock comparison; `google_oauth`: a token request with a code that cannot work), 5 s timeout. `{status, detail?}` with detail `HTTP <n>`, `clock_skew`, `unreachable` or `invalid_client`. `404` for other checks. Audited as `integrations.check_test`. |
| `GET /api/v1/integrations/status` | none | Status probe for the add-ins and the Google Slides add-on: `{embed, powerpoint, google_slides, teams, zoom, present_from, google_import, product_name}` (booleans: integration on). With `?code=<join code>` also `code: live\|not_live\|unknown`; such lookups share the join rate limit per address (`429`) and count wrong codes like joins. Sends `Access-Control-Allow-Origin: *`; no cookies are read. `OPTIONS` answers the CORS preflight. The same flags are in `GET /api/v1/info` as `integrations`. |
| `POST /api/v1/integrations/google/start` | `presentation.create` | `{url, language?}` → `{auth_url, expires_at}`. `url` is a Google Slides or Drive link or a file id. Stores a single-use state bound to the user and the login session (10 minutes, at most 20 pending per user) and returns Google's consent URL with a PKCE S256 challenge. Errors: `400 bad_url`, `429 rate_limited` (the `present-from` limit, or 20 imports already waiting for Google), `404 not_configured` when `integrations.google` is not set up. Audited as `google_import.start`. |
| `POST /api/v1/integrations/google/finish` | `presentation.create` | `{state, code}` or `{state, error}` (consent refused) → `201 Presentation`. The state must have been started by the same user and login session. Exchanges the code, exports the deck as PowerPoint through the Drive API, imports it and revokes the token. Errors: `400 state_invalid` (unknown, expired, used, or another session), `400 google_denied`, `502 google_token`, `403 google_no_access`, `422 unsupported` (not Google Slides), `413 too_large`, `403 host_not_allowed`, `502 fetch_failed`. Audited as `google_import.finish` / `google_import.fetch` and `presentation.google_import`. |

### Rehearsal and demo runs

A run is a private, unsaved copy of a presentation with a simulated audience (see [USAGE.md](USAGE.md#rehearsal-and-demo-mode) and [ARCHITECTURE.md](ARCHITECTURE.md#rehearsal-and-demo-runs-sandbox)). It lives in memory on one server and is never written to the database. All endpoints need a signed-in user and CSRF on writes; a run is only visible to the person who started it, who must still be allowed to present the presentation (re-checked on every request). Anyone else, an ended run, or a run on a presentation that was deleted gets `404`.

| Method & path | Description |
|---|---|
| `GET /api/v1/rehearsal` | `{enabled, demo_enabled, max_participants, default_participants, default_skill, real_joiners}`: what the start dialog may offer. |
| `POST /api/v1/presentations/{id}/rehearsals` | Present permission (viewers and moderators get `404`). Body `{mode?: "rehearsal"\|"demo", participants?: 0…max (default 30), skill?: 0…1 (default 0.6), speed?: 0.5…8 (default 1), seed?: uint64, allow_join?: bool (default true)}`. `201 {id, presentation_id, title, code, mode, allow_join, participants, started_at, expires_at}`. The run id is `<presentation id>-<random>`; `code` is a 12-digit join code different from every real code. Errors: `403 rehearsal_disabled` (`rehearsal.enabled: false`), `403 demo_disabled` (turned off for the organisation), `400 validation`, `429 rate_limited` (`rehearsal.starts_per_hour` per user), `503 rehearsal_busy` (the server's synthetic-participant or run cap is reached; `Retry-After`). Audited as `rehearsal.start` (run id, mode, size, `allow_join`). |
| `GET /api/v1/rehearsals` | The caller's runs on this server, `[{id, …}]` as above. |
| `GET /api/v1/rehearsals/{rid}/live` | The run's `PresenterFrame` (with `rehearsal`). |
| `GET /api/v1/rehearsals/{rid}/live/stream`, `…/live/ws` | The same as SSE or WebSocket. |
| `POST /api/v1/rehearsals/{rid}/live` | A `Control`, as for `/presentations/{id}/live`; applied to the copy. Not audited per command. |
| `POST /api/v1/rehearsals/{rid}/projector` | `{enabled?, scale?}`: projector mode and zoom (50–300) of the copy (the real presentation is not changed). |
| `POST /api/v1/rehearsals/{rid}/qa` | Q&A moderation as for `/presentations/{id}/qa`, except `assign` (`400 bad_action`). |
| `POST /api/v1/rehearsals/{rid}/sim` | `{paused?: bool, speed?: 0.5…8}`: pause, resume or speed up the simulated audience. Returns the frame. |
| `DELETE /api/v1/rehearsals/{rid}` | Ends the run and discards everything. `200 {mode, seconds, synthetic, real_participants, stats: {joined, answers, changed, questions, upvotes, reactions, refused}, slides: [{index, id, title, type, seconds, responses, interactions, planned?, hidden?, mini?}], busiest: [slide id…], leaders?}`; `planned` is the slide's countdown or quiz time limit in seconds, `mini` the most chosen options or words (`[{label, count, correct?}]`, at most 4), `leaders` the top five of the quiz leaderboard (with `avatar` when the presentation asks for avatars); the summary is not stored. Audited as `rehearsal.end` (duration and counts only). A run that reaches `rehearsal.max_duration` ends by itself, audited as `rehearsal.end` with `"reason": "expired"` by `system`. |
| `GET /api/v1/admin/rehearsal/settings` | `users.manage`. `{demo_enabled}`. |
| `PUT /api/v1/admin/rehearsal/settings` | `users.manage`, CSRF. `{demo_enabled: bool}`. Kept for compatibility: stores the setting `rehearsal.demo_enabled` ([server settings](#server-settings)); `409 locked` as above. Audited as `rehearsal.settings`. |

Phones join a run with its code through the normal [participant API](#participant-api) when `allow_join` was set; their answers go to the run only. Participant data exports (`/api/v1/live/{code}/export`) answer `404 rehearsal` for a run. In a cluster, requests for `/api/v1/rehearsals/{rid}` and for a run's join code are forwarded to the node that holds the run (the owner of the presentation's lease).

### Scheduled sessions

Timed and recurring starts (see [USAGE.md](USAGE.md#scheduled-and-recurring-sessions) and [ARCHITECTURE.md](ARCHITECTURE.md#scheduled-sessions)). A presentation has at most one schedule. Reading needs *read*; every change needs *present* (others get `404`, viewers get `can_edit: false`). Writes need CSRF. Times in responses are Unix milliseconds; local times in the definition are `YYYY-MM-DDTHH:MM` in `timezone`.

**Definition** (`PUT` body, ≤ 8 KiB):

```json
{
  "timezone": "Europe/Stockholm",
  "start": { "kind": "absolute", "at": "2027-01-11T09:00" },
  "recurrence": { "freq": "weekly", "interval": 1, "weekdays": ["MO", "WE"], "count": 20 },
  "duration_minutes": 60,
  "auto_start": false,
  "reminder_minutes": 30,
  "catch_up": "late",
  "label": "Check-in"
}
```

| Field | Rules |
|---|---|
| `timezone` | Required IANA name (`UTC`, `Europe/Oslo`…); `Local` and unknown names are refused. |
| `start.kind` | `absolute` with `at`, or `relative` with `anchor`, `offset_minutes` and (for the last two anchors) `presentation`. |
| `start.anchor` | `saved`: `offset_minutes` (0–527 040) after saving, rounded up to the minute and stored as an absolute start. `occurrence`: `offset_minutes` (±10 080) after every start of `presentation`'s schedule, which must be absolute. `session_end`: `offset_minutes` (0–10 080) after the next session of `presentation` ends, once per saved version. The caller must be allowed to present `presentation`, which must be another presentation. Relative anchors other than `saved` cannot repeat or have `end_at`. |
| `recurrence` | `freq` `daily`, `weekly` or `monthly`; `interval` 1–99; `weekdays` (`MO`…`SU`, weekly only; default the start's weekday); `count` 1–1000 **or** `until` (`YYYY-MM-DD`, inclusive). Monthly starts on a day a month lacks are skipped. Times in a daylight-saving gap move forward by the gap; ambiguous times use the first one (RFC 5545). |
| `duration_minutes` / `end_at` | At most one. Answering closes this long (1–10 080 min) after each start, or at `end_at` (a single absolute start only; after the start). Without either, a start stays open until the presenter ends the session. |
| `auto_start` | Presenter-paced presentations start their first slide at the start (self-paced ones always open). |
| `reminder_minutes` | 0–10 080: e-mail recipients this long before each start. |
| `catch_up` | `skip` or `late`; empty uses `scheduler.catch_up`. |
| `label` | ≤ 80 characters, put before the date in each start's session label. |

A single absolute start more than a minute in the past and a recurrence with no future start are refused (`400 validation` with `field`).

**Response** (`GET`, `PUT`, `DELETE`, pause, resume, skip, restore):

```json
{
  "schedule": { "id": "…", "version": 3, "paused": false, "updated_at": 1767900000000, "spec": { … } },
  "occurrences": [ { "key": 1768118400000, "starts_at": 1768118400000, "ends_at": 1768122000000,
                     "status": "closed", "session_id": "…", "opened_at": …, "closed_at": … },
                   { "key": 1768291200000, "starts_at": 1768291200000, "status": "scheduled", "planned": true } ],
  "recipients": 12, "mail": true, "can_edit": true,
  "catch_up_default": "skip", "scheduler_enabled": true, "server_time": 1767900000000
}
```

`schedule` is `null` without a schedule. `occurrences` holds the latest past starts and the next ones; `planned` ones are expanded from the rule and not stored yet. Statuses: `scheduled`, `opening`, `open`, `closed`, `skipped`, `missed`. `session_id` is the start's [session](#analytics-over-time) (equal to the occurrence id). `key` identifies a start within the schedule: the nominal start time for absolute schedules, the parent's key for `occurrence` anchors.

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/presentations/{id}/schedule` | read | The response above. |
| `PUT /api/v1/presentations/{id}/schedule` | present | Creates or replaces the definition. Each save is a new `version`: planned starts of earlier versions are deleted, starts that opened are kept. Audited as `schedule.save` (version, kind, anchor, repeats, time zone). |
| `DELETE /api/v1/presentations/{id}/schedule` | present | Removes the schedule, its planned starts and its recipients; sessions that ran stay. Audited as `schedule.delete`. |
| `POST /api/v1/presentations/{id}/schedule/pause`, `…/resume` | present | Nothing opens while paused. Audited as `schedule.pause` / `schedule.resume`. |
| `POST /api/v1/presentations/{id}/schedule/occurrences/{key}/skip`, `…/restore` | present | Skips a planned start (stored or not yet stored) or restores a skipped future one. `404` for an unknown key, `409 status` for a start that already opened or passed. Audited as `schedule.skip` / `schedule.restore`. |
| `GET /api/v1/presentations/{id}/schedule/calendar.ics[?occurrence={key}]` | read | `text/calendar` for the series (the stored and planned starts) or one start; skipped and missed starts are `STATUS:CANCELLED`. |
| `GET /api/v1/presentations/{id}/schedule/recipients` | present | `{recipients: [{id, email, lang, created_at, invited_at?}], mail, max}`. |
| `POST /api/v1/presentations/{id}/schedule/recipients` | present | `{emails: [1–100 addresses], lang?}`. Addresses are checked and lower-cased; duplicates are ignored. New ones get an invitation when e-mail is configured (invitations are rate-limited per user; addresses over the limit are added without one). `409 limit` above 500 per schedule. Returns the list. Audited as `schedule.recipients_add` with the count only. |
| `DELETE /api/v1/presentations/{id}/schedule/recipients/{rid}` | present | Removes one address. Audited as `schedule.recipient_remove` without the address. |
| `GET /api/v1/schedule/calendar.ics?t=…` | none | The calendar link in recipients' e-mails (an HMAC-signed recipient id). `404` for removed recipients or a bad token; rate-limited per address; `Referrer-Policy: no-referrer`, `X-Robots-Tag: noindex`. |
| `POST /api/v1/schedule/unsubscribe` | none (same origin) | `{token}` from the `/unsubscribe#t=…` link: deletes the recipient. `200 {unsubscribed: true}`, `404` for an unknown or used link, `403 csrf` from another origin, `429` when rate-limited. Audited as `schedule.unsubscribe` without the address. |

The scheduler itself records `schedule.open`, `schedule.close` (reason `window_end`, `session_end` or `next_occurrence`) and `schedule.missed` in the audit log, with the actor `scheduler`.

---

## LMS (LTI 1.3)

Plenum as an LTI 1.3 tool: setup and flows are in [INTEGRATIONS.md](INTEGRATIONS.md#lms-lti-13). Every endpoint below answers `404 disabled` (JSON) or a plain `404` (platform-facing) when `lti.enabled` is false, except `GET /api/v1/admin/lti` (`{enabled: false}`) and `GET /api/v1/presentations/{id}/lti` (empty status). Platform-facing endpoints and the launch API share the rate limit `lti.launches_per_minute_per_ip` (`429 rate_limited`).

### Platform-facing endpoints

| Method & path | Description |
|---|---|
| `GET` or `POST /lti/login` | OIDC third-party login initiation: `iss`, `login_hint`, `target_link_uri` (must be on this server), optional `client_id`, `lti_message_hint`, `lti_deployment_id`. `302` to the platform's authorization URL with `state` and `nonce`; sets the state cookie `plenum_lti_state` (`SameSite=None; Secure; HttpOnly; Partitioned`, path `/lti/`, 10 minutes). Errors redirect to `/embed/lti#error=<code>` (`platform`, `deployment`, `login`). |
| `POST /lti/launch` | Form post of `id_token` and `state` from the platform. On success `303` to `/embed/lti#t=<ticket>`; when the state cookie did not come back (third-party cookies blocked) `303` to `/embed/lti#relogin=<ticket>`; on failure `303` to `/embed/lti#error=<code>`: `state` (unknown, expired, used or another browser's state), `token` (signature, algorithm, `iss`, `aud`, `azp`, `exp`, `iat`, nonce, deployment, version, message type or required claims), `replay` (nonce used before), `platform`, `denied` (the platform sent `error`), `launch` (malformed), `role`, `unsupported`, `return_origin`, `not_ready`, `account_exists`, `account_disabled`. Failed validations are audited as `lti.launch` with outcome `failure`. |
| `GET /lti/relogin?t=` | Restarts the login of a launch whose cookie was blocked, in a top-level window. The ticket is single-use. |
| `GET /lti/jwks`, `GET /.well-known/jwks.json` | The tool's public keys (active key and keys retired within `lti.key_overlap`), `Access-Control-Allow-Origin: *`. |
| `GET /lti/register?rt=&openid_configuration=&registration_token=` | LTI Dynamic Registration: reads the platform's OpenID configuration (it must be on the issuer's origin), registers the tool at its `registration_endpoint` and stores the platform. Answers an HTML page that may be framed by the platform and closes the dialog (`/lti/register.js` posts `org.imsglobal.lti.close`). The `rt` link is single-use and valid for 24 hours. |

### Launch API (used by `/embed/lti`)

The launch ticket is single-use and valid for 5 minutes. A teacher's context token (2 hours) goes in the `X-LTI-Context` header; it carries the account, platform, course link and (for deep linking) the return URL. No cookie or CSRF token is involved; the calls are made from the course iframe.

| Method & path | Description |
|---|---|
| `POST /api/v1/lti/session` | `{ticket}` → `{role, platform, presentation, participant_token?, participant?, context?, user?, accept_lineitem?}`. `role` is `learner`, `instructor` or `deeplink`; `presentation` is `{id, title, code, quiz, max_points}` or `null` for an unlinked activity. Learners get a participant token for the presentation; teachers a context token. `401 lti_expired`. |
| `GET /api/v1/lti/presentations` | Context. The teacher's presentations (own, shared with them and with their groups) as `[{id, title, code, quiz, max_points}]`. |
| `POST /api/v1/lti/bind` | Context (resource link). `{presentation_id, gradable}` links the course activity to a presentation the teacher may present → `{context, presentation}`. Audited as `lti.link`. |
| `POST /api/v1/lti/deeplink` | Context (deep linking). `{presentation_id, gradable, title?}` → `{return_url, jwt}`: the signed `LtiDeepLinkingResponse` with one `ltiResourceLink` (with a line item when `gradable` and the platform accepts one), to be form-posted as `JWT` to `return_url`. Audited as `lti.deeplink`. |
| `POST /api/v1/lti/handoff` | Context. `{url}`: `/embed/lti#h=<ticket>` (single-use, 2 minutes) for a new window. |
| `POST /api/v1/lti/signin` | `{ticket}` from a hand-off; same-origin check. Starts a normal session (cookie) and answers `{redirect}` (`/present/<id>` or `/dashboard`). `401 lti_expired`, `403 account_disabled`. Audited as `auth.login` with method `lti`. |

Context errors: `401 lti_expired` (missing, forged or expired token), `403 account_disabled`, `403 platform_disabled`, `403 forbidden` (wrong role or message type).

### Grades and roster (presenters)

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/presentations/{id}/lti` | present | `{enabled, links: [{id, platform, title, context_title, gradable, can_grade, line_item, roster}], learners: [{link_id, participant, nickname, name?, email?, status, grade, answered, pending_manual, score, last_launch, next_at?}], max, questions, counts, max_attempts}`. `status` is `not_sent`, `no_answers`, `pending`, `sent` or `failed`; `grade` is `{score_given, score_maximum, activity_progress, grading_progress, attempts, last_error?, reason?, sent_at?, queued_at?}`. `reason` says why the last attempt failed: `unavailable` (network error, 5xx, 429 or 401; retried), `rejected` (other 4xx), `newer` (409: the platform holds a newer score), `link` (registration switched off, link gone or no grade access) or `interrupted` (attempts cut short by restarts until `lti.grade_max_attempts`). For a pending grade with `attempts > 0`, `next_at` is when it is tried again. |
| `POST /api/v1/presentations/{id}/lti/grades` | present, CSRF | "Send grades to LMS". `{link_id?, gradable?}`: all gradable links, or one link (`gradable: true` marks it gradable first). `202` with the status above. `409 no_quiz` when the presentation has no quiz points. Audited as `lti.grades_queue`; every delivery as `lti.grades_send`. |
| `POST /api/v1/presentations/{id}/lti/grades/retry` | present, CSRF | "Retry failed grades". `{link_id?}`: queues the `failed` grades of the presentation (or of one link) again with the score they had, attempts reset; no live session needed and nothing recomputed (use "Send grades to LMS" for new scores). `202` with the status above. Audited as `lti.grades_retry`. |
| `GET /api/v1/presentations/{id}/lti/roster?link=` | present | Course roster from the platform (NRPS), not stored: `[{name?, email?, learner, status?, participated}]`. `403 roster_disabled` unless the platform registration has `nrps`, `502 lms_unavailable`. Audited as `lti.roster`. |

### Administration (`users.manage`)

| Method & path | Description |
|---|---|
| `GET /api/v1/admin/lti` | Tool configuration: `{enabled, public_url, https, domain, login_url, launch_url, redirect_uris, deep_link_url, jwks_url, jwks_well_known, register_url, keys: [{kid, status, created_at, retired_at?}], tool_configuration, canvas_configuration}`. |
| `GET /api/v1/admin/lti/platforms` | Registered platforms. |
| `POST /api/v1/admin/lti/platforms` | `{name, issuer, client_id, deployments, auth_url, jwks_url, token_url?, token_audience?, unit_id?, frame_origins?, store_pii?, link_by_email?, nrps?, instructor_access?, enabled?}` → `201` platform with `effective_origins`. URLs must be https (unless `lti.allow_insecure_urls`), without credentials or fragments; `frame_origins` are origins; at most 50 deployment ids of up to 255 characters; `instructor_access` is `editor` (default), `viewer` or `none`. `400 invalid` with `field`, `409 conflict` for a second registration of the same issuer and client id. Audited as `lti.platform_create`. |
| `PUT /api/v1/admin/lti/platforms/{pid}` | The same body; replaces the registration. Audited as `lti.platform_update`. |
| `DELETE /api/v1/admin/lti/platforms/{pid}` | `204`; removes its course links, learner records and account links. Audited as `lti.platform_delete`. |
| `POST /api/v1/admin/lti/keys/rotate` | New active signing key; the previous one is published for `lti.key_overlap`. Answers the tool configuration. Audited as `lti.key_rotate`. |
| `POST /api/v1/admin/lti/registrations` | `{unit_id?}` → `201 {url, expires_at}`: a dynamic registration link. Audited as `lti.registration_link`. |

---

## Co-hosts

A presentation can be shared with a person as **co-host** (`role: "co-host"`) with a set of capabilities (`caps`), each on or off per person:

| Capability | Action | What it allows |
|---|---|---|
| `replies` | `moderate_replies` | `entry_status` (approve or hide open replies, quadrant notes and reflections), `hide_word`, `show_word` |
| `qa` | `moderate` | Every [Q&A moderation](#qa-moderation) command and stream |
| `followup` | `followup` | [Ask a follow-up](#ask-a-follow-up) (`POST …/live/followup`) |
| `slides` | `navigate` | `next`, `prev`, `goto` (off by default) |

Without `caps` a new co-host gets `["replies","qa","followup"]`. Co-hosts can read the presentation and its results (like viewers) and never edit it, start, stop or reset the session, share it or delete it, whatever their capabilities. Only people can be co-hosts, not groups, and only accounts whose role may present (an analyst cannot). The capabilities are kept apart from the share role, so a stronger group grant (for example editor) adds to them and never takes one away. Owners, editors and co-owners have every capability; moderators have `qa`.

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/presentations/{id}/cohost` | `cohost` | `{presentation_id, access, can:{replies,qa,followup,slides}, can_present, can_edit, slides:[{id, type, title, hidden?}], live: PresenterFrame}`. `Cache-Control: no-store`. |
| `GET /api/v1/presentations/{id}/cohost/stream`, `…/cohost/ws` | `cohost` | The presenter stream over SSE or WebSocket (relayed by every node in cluster mode, like `…/live/stream`). |
| `POST /api/v1/presentations/{id}/cohost/presence` | `cohost` | The console's heartbeat (every 15 s): `{}` → `204`; `{"leave": true}` when it closes. Lists the caller in the presenter frame's `cohosts` for 45 s. |
| `POST /api/v1/presentations/{id}/cohost` | per control | A `Control` that a capability allows (table above) → the new `PresenterFrame`. Any other control, or one the caller's capabilities do not cover, is `403 forbidden` and audited as `cohost.denied`. Allowed controls are audited as `live.<action>` with `"via": "cohost"` and the actor. |

Every request checks the capability again, so changing or removing a grant takes effect at once. In cluster mode these requests are proxied to the node that owns the live session, like the presenter's.

**Presence and activity.** The presenter frame (never the big screen or participant frames) has `cohosts: [{id, name, since}]`, the people with the console open (longest present first), and `cohost_activity: [{user_id, name, kind, count, at}]`, the last 20 things co-hosts did, newest last. Repeated actions of one kind by one person within two minutes are merged (`count`). Kinds: `replies_approved`, `replies_hidden`, `words_hidden`, `words_shown`, `questions_approved`, `questions_answered`, `questions_hidden`, `questions_replied`, `questions_pinned`, `questions_merged` (`count` = questions merged), `questions_updated`, `followup`, `slide`. Actions count when they come through `POST …/cohost`, from someone who may not present, or with the header `X-Plenum-Console: cohost` on `POST …/qa` and `POST …/live/followup` (the console sends it, so an editor helping counts too; it only labels the caller's own, already authorised action). Label management and `unpin` are not listed.

---

## Q&A moderation

Moderation endpoints for the presentation owner, co-owners, editors, the **moderator** share role and [co-hosts](#co-hosts) with the `qa` capability (permission `moderate`: `presentation.present.own` on your own presentations, `presentation.present.any` on others'). They never control the session. All need a signed-in operator, and the `POST` needs the CSRF header. A presentation that is not running still has a session object, so moderation works before and after the event.

| Method & path | Description |
|---|---|
| `GET /api/v1/presentations/{id}/qa` | The [`PresenterFrame`](#presenterframe-type-presenter) for moderation (same as `GET …/live`, which needs `present`). |
| `GET /api/v1/presentations/{id}/qa/stream`, `…/qa/ws` | The presenter stream over SSE or WebSocket, like `…/live/stream` and `…/live/ws`. |
| `POST /api/v1/presentations/{id}/qa` | A moderation command (below) → `{id, frame}`: `id` is the new reply or label, `frame` the updated `PresenterFrame`. Body ≤ 32 KiB. Audited as `qa.<action>`. |
| `GET /api/v1/presentations/{id}/qa/assignees` | People questions can be assigned to: the owner and everyone with a direct grant that allows moderation, plus current assignees and yourself: `[{id, name, email}]`. |
| `GET /api/v1/presentations/{id}/qa/followup` | The follow-up list: `{items: [FollowupItem], statuses: ["open","in_progress","answered","wont_answer"]}`. Hidden and merged questions are left out. |
| `GET /api/v1/presentations/{id}/qa/followup/export/{csv,xlsx,pdf,docx,rtf,svg,jpg}` | The follow-up list as a file (columns: question, votes, labels, owner, status, moderation, answer, merged, asked). Audited as `qa.followup.export`. |

Commands (`action` plus the fields shown):

| `action` | Fields | Effect |
|---|---|---|
| `status` | `target`, `status` | `pending`, `visible`, `answered` or `hidden`. `answered` also sets the follow-up status to `answered`. |
| `delete` | `target` | Deletes the question; questions merged into it become separate again. |
| `reply` | `target`, `body` (≤ 2000), `visibility` (`public` or `private`), `mark_answered?` | Adds a reply (≤ 20 per question). `mark_answered` with a public reply also marks the question answered. |
| `reply_edit` | `target`, `reply`, `body?`, `visibility?` | Edits or re-publishes a reply. |
| `reply_delete` | `target`, `reply` | Deletes a reply. |
| `labels` | `target`, `labels` | Sets the question's labels (label ids, ≤ 5). |
| `assign` | `target`, `assignee` | Assigns to a user who may moderate this presentation (`""` unassigns); otherwise `400` with field `assignee`. |
| `followup` | `target`, `status` | `open`, `in_progress`, `answered` or `wont_answer`. |
| `merge` | `target`, `ids` | Merges up to 50 questions into `target`. Merging a question that has duplicates moves them to the new target, so merges are never nested. |
| `unmerge` | `target` | Restores a merged question. |
| `pin` | `target` | Pins a `visible` question to the top of every list ("now answering"; `pinned: true` in `QuestionView`, for participants and the big screen too). One question at a time; answering or hiding it unpins it. Other statuses, merged or unknown questions: `400 bad_action` / `404`. |
| `unpin` | | Unpins the pinned question. |
| `label_create` | `name` (≤ 40), `color` | Creates a label (≤ 30 per presentation). |
| `label_update` | `label`, `name?`, `color?` | Renames or recolours a label. |
| `label_delete` | `label` | Deletes a label and removes it from every question. |

Label colours: `blue`, `green`, `purple`, `orange`, `red`, `teal`, `pink`, `yellow`, `gray`; every `fg`/`bg` pair has at least 4.5:1 contrast.

Merged votes: a question's `votes` is the number of distinct participants who voted for it or for any question merged into it. Unmerging restores each question's own votes.

`FollowupItem`:

```json
{ "id": "…", "question": "Will slides be shared?", "nickname": "Ann", "votes": 7, "status": "answered",
  "moderation": "answered", "assignee": "<user id>", "owner": "Ann Andersson", "labels": ["Logistics"],
  "answer": "Yes, after the event.", "merged": 2, "created_at": 1796227116577 }
```

`answer` joins the public replies. The [PDF report](#results--export) has a *Follow-up* section when any question has an owner, a public answer or the status *in progress* or *won't answer*; the results CSV and Excel exports add a *Follow-up* sheet whenever there are questions.

```bash
curl -b cj -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
     -d '{"action":"reply","target":"'$QID'","body":"Yes, after the event.","visibility":"public","mark_answered":true}' \
     $B/api/v1/presentations/$ID/qa
```

---

## Results & export

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/presentations/{id}/results` | results | `{presentation, slides:[{slide, results}], questions, participants}` |
| `GET /api/v1/presentations/{id}/results/export/csv` | results | CSV (UTF-8 BOM). Sections: Summary, Responses, Text answers, Q&A. |
| `GET /api/v1/presentations/{id}/results/export/xlsx` | results | Excel workbook with the same four sheets |
| `GET /api/v1/presentations/{id}/results/export/pdf` | results | Results report as PDF (A4 landscape) |
| `GET /api/v1/presentations/{id}/results/export/pptx` | results | Results report as PowerPoint (16:9) |
| `GET /api/v1/presentations/{id}/results/export/md` | results | Results report as Markdown (`text/markdown`) |
| `GET /api/v1/presentations/{id}/results/export/{docx\|rtf\|svg\|jpg}` | results | Results report as Word, RTF, SVG or JPEG (see [Document and picture formats](#document-and-picture-formats)) |
| `GET /api/v1/sessions[?q=][&status=live\|ended\|open][&from=][&to=][&sort=newest\|oldest\|title\|longest][&page=][&limit=][&scope=all]` | `results.read.own` | The **Sessions** list: every session (run) of the presentations whose results you may see (your own and those shared with you; `scope=all` every presentation, for roles with `results.read.any`). `{items:[{id, seq, label, cohort, presentation_id, presentation_title, access, started_at, ended_at, duration_ms, status, participants, responses, can_present}], total, page, limit, scope_all}`. `q` matches title, label and cohort (at most 200 characters); `from`/`to` are start dates (`YYYY-MM-DD`, inclusive); `limit` 1–100 (25 by default). `participants` counts participants who answered, `responses` the answers and text entries in the session. Invalid parameters → `400 invalid` |

Add `?run=<session id>` to `GET /results` or any `results/export/{format}` URL to get the results of one [session](#analytics-over-time) instead of the live results: the stored answers between the session's start and the next session's start, in the latest round of each question within it, the participants who joined or answered then and the Q&A questions asked then. `GET /results` then also returns `run: {id, seq, label, started_at, ended_at}`; downloads are named `…-results-session-<seq>-<date>`, and `results.export` audit events record `session`. A malformed id is `400 invalid`, a session of another presentation `404 not_found`. Reading a session never changes the live session.

Add `?spread=1` to any `results/export/{format}` URL to include the [spread of the answers](#spread-of-the-answers): documents and pictures get a chart and a table per question, CSV and XLSX a *Spread* sheet (`#, Type, Question, Item, Axis, n, Min, Q1, Median, Q3, Max, Mean, SD, Consensus, Count, Percent, CI low, CI high, Agreement, Note, Answers per value`; suppressed questions and items have a note instead of figures; *Answers per value* lists the non-empty `bins` of numeric items as `value: count` pairs, such as `1: 3 · 2: 5`). Report tables add the same *Answers per value* table per numeric question, and the confidence interval chart shows each option's count next to its share. The audit event `results.export` records `spread`.

Additional sheets appear when they apply: *Paths* (audience pace with skip logic: the slide numbers each participant visited, slides on the path, how many were answered, whether the last one was answered) and *Teams* plus *Team members* (team play: rank, members, total, average and score per team; team and quiz points per participant).
| `GET /api/v1/presentations/{id}/results` | results | `{presentation, slides:[{slide, results}], questions, participants}`. Content slides are included with their `data_chart` (and `results: null`). |
| `GET /api/v1/presentations/{id}/results/export/csv` | results | CSV (UTF-8 BOM). Sections: Summary, Responses, Text answers, Q&A, one per form slide (`Form n`) and one per content slide with a chart (`Chart n`). |
| `GET /api/v1/presentations/{id}/results/export/xlsx` | results | Excel workbook with the same sheets |

A `Chart n` section/sheet (n is the slide number) starts with a description row (`#, Slide, Chart, Type, Unit`), an empty row, then the data table: `Label` plus one column per series, one row per label.
| `DELETE /api/v1/presentations/{id}/results[?reason=]` | delete | Erases all participant data of the presentation (GDPR). `204`; with four-eyes approval `202 {status:"pending_approval", request}`; `409 legal_hold` |

Exports have these properties:

* They cover the **current round** of each slide.
* Participants appear only as pseudonyms (`P-1a2b3c4d`, a hash of the presentation and participant IDs).
* Cells that start with `= + - @ | %`, tab or CR are prefixed with `'` to prevent formula injection. Plain numbers are left alone.
* Every export is audited (`results.export`).

The PDF, PowerPoint and Markdown **reports** contain a title page (title, date, participant count, theme colours and the logo when it is an uploaded PNG or JPEG; remote logos are never fetched) and a page per slide with results: bars for choice, quiz, points, ranking and scale slides, a histogram and statistics for number slides, the word cloud, themes and the newest visible answers for open text, matrix and pin plots, form field summaries, data charts of content slides, the leaderboard, and the top Q&A questions by votes. They are pseudonymous: no participant IDs, tokens, e-mail answers or Q&A author names, and hidden or pending answers are left out. Sizes are bounded: at most 200 slides, 30 bars, 60 words, 15 answers (280 characters each), 20 questions and 500 pins are drawn ("+ n more" marks the rest). PDF text uses the standard Helvetica fonts (Windows-1252: English and the Nordic languages); characters outside that set, such as emoji, print as `?`. PowerPoint and Markdown keep all characters. In Markdown, user text is escaped so it cannot create links, images, HTML or table cells, and URLs and e-mail addresses are defanged (`https[:]//`, `www[.]`, `[at]`). Labels follow the presentation language.

### Document and picture formats

Every export can also be downloaded as a document or as pictures, rendered on the server from the same report pages as the PDF.

| `format` | Content type | File |
|---|---|---|
| `pdf` | `application/pdf` | A4 landscape; tables longer than a page continue on the next pages |
| `pptx` | `application/vnd.openxmlformats-officedocument.presentationml.presentation` | 16:9 slides (results, report builder, presentation content) |
| `md` | `text/markdown; charset=utf-8` | Results and report builder |
| `docx` | `application/vnd.openxmlformats-officedocument.wordprocessingml.document` | A4 portrait Word document: headings, tables, bullet lists, charts as PNG pictures each followed by a table of their figures |
| `rtf` | `application/rtf` | The same content as `docx` in Rich Text Format (7-bit, `\uN?` escapes, `\pngblip` pictures) |
| `svg` | `image/svg+xml` | One 960 × 540 picture per page; sent with `Content-Security-Policy: default-src 'none'; img-src data:; style-src 'unsafe-inline'; sandbox` |
| `jpg` | `image/jpeg` | One 1920 × 1080 picture per page |

* **Pictures:** one per page (a slide, a Q&A or follow-up list, a table page); the title page is left out. One page is sent as the picture itself (`name.svg`); several are sent as `application/zip` named `name-svg.zip` with entries `01-slide-title.svg`, `02-…` (ASCII, at most 40 characters of the title). At most 60 pages; the rest is left out.
* **Tables** (CSV/XLSX exports in another format): each sheet becomes a page titled by the sheet name with its first row as the header; at most 2000 rows and 12 columns per sheet ("+ n more" marks the rest).
* **Endpoints and formats:**

| Endpoint | Formats |
|---|---|
| `results/export/{format}` | `csv`, `xlsx`, `pdf`, `pptx`, `md`, `docx`, `rtf`, `svg`, `jpg` |
| `reports/build`, `reports/{rid}/download` (`spec.format`) | `pdf`, `pptx`, `md`, `xlsx`, `csv`, `docx`, `rtf`, `svg`, `jpg` |
| `analytics/export/{format}`, `breakdown/export/{format}`, `insights/export/{format}`, `qa/followup/export/{format}`, `admin/usage/export/{format}` | `csv`, `xlsx`, `pdf`, `docx`, `rtf`, `svg`, `jpg` |
| `GET /api/v1/presentations/{id}/document?format=` | `yaml` (default), `json`, `md`, and the slides' content as `pdf`, `pptx`, `docx`, `rtf`, `svg`, `jpg` |
| `GET /api/v1/catalogue/export?ids=&format=` | `yaml` (default), `json`, and the items' slides as `pdf`, `docx`, `rtf`, `svg`, `jpg` |
| `GET /api/v1/live/{code}/export?format=` (participant) | `json` (default), and the same answers as `pdf`, `docx`, `rtf`, `svg`, `jpg` |

* Not available in other formats: `account/export` and `admin/users/{id}/export` (machine-readable ZIP), `admin/audit/export` (signed archive), integration packages.
* Authorisation, rate limits and audit entries are those of the endpoint's original formats, with `format` in the audit details. Unknown formats are `404` (`400` in a report spec).
* At most `max(1, CPUs / 2)` documents are rendered at once; a request waits up to 10 s for a slot, then gets `503 busy` with `Retry-After: 5`.
* All user text is escaped for the target format (XML escaping for DOCX and SVG, `\` `{` `}` escapes and Unicode escapes for RTF); control characters are dropped. Documents contain no fields, macros, links, scripts or external references; the logo is embedded only when it is an uploaded PNG or JPEG.

### Analytics over time

A **session** is one run of a presentation (see [USAGE](USAGE.md#analytics-over-time)). Answers are not tagged with a session: an answer belongs to the latest session that started at or before it (the first session also takes anything older). A session's result for a question is its **latest round** in that session; `round:<id>:<k>` selects the k-th round (1-based) of every question that was reset within the session. A **cohort** is the union of the sessions carrying the same cohort label.

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/presentations/{id}/analytics` | results | `{presentation, min_group, sessions:[SessionSummary], cohorts:[{label, sessions, participants, suppressed}], questions:[{slide_id, number, title, type}], can_edit, can_present}` |
| `GET /api/v1/presentations/{id}/analytics/compare?a=<ref>&b=<ref>` | results | Side by side: `{a: Group, b: Group, questions:[{slide_id, number, title, type, a: Question, b: Question, rows:[Row]}]}` |
| `GET /api/v1/presentations/{id}/analytics/trend?slide=<id>&by=session\|cohort` | results | One question across all sessions (default) or cohorts, oldest first: `{slide_id, by, min_group, points:[{group: Group, values:[Value]}]}` |
| `GET /api/v1/presentations/{id}/analytics/export/{csv\|xlsx\|pdf\|docx\|rtf\|svg\|jpg}?a=<ref>&b=<ref>` | results | The comparison as CSV or Excel (or a [document or pictures](#document-and-picture-formats)) with the sheets *Groups*, *Comparison* (#, question, type, item, metric, A, B, delta B − A), *Sessions* and *Trend* (every figure of every question, one column per session, at most the 200 latest). Formula-safe like all exports; audited (`analytics.export`). |
| `POST /api/v1/presentations/{id}/sessions` | present | **Start new session:** `{label?, cohort?}`. Resets all results (they stay in the history, as with *reset all*), closes the current session and opens a new one. `201` with the session; `409 limit` beyond 1000 sessions. Audited (`analytics.session_start`). |
| `PUT /api/v1/presentations/{id}/sessions/{sid}` | write | `{label?, cohort?}` (each ≤ 80 characters, cleaned like other text). `200` with the session; an id of another presentation is `404`. Audited (`analytics.session_update`). |

References (`ref`): `session:<id>`, `round:<id>:<k>` (1 ≤ k ≤ 1000) or `cohort:<label>` (URL-encoded); at most 200 characters. An unknown reference is `404`, a missing one `400`.

* **SessionSummary:** `{id, seq, label, cohort, started_at, ended_at, closed, created_at, open, participants, rounds, suppressed}`. `ended_at` is 0 while the session is current; `closed` is set once its results were reset; `participants` counts the distinct participants who answered at least once in the session; `rounds` is the highest number of rounds of any question in it.
* **Group:** `{ref, kind, label, sessions, started_at, participants, suppressed}`.
* **Question:** `{slide_id, number, title, type, respondents, participation, suppressed, options, statements, ranking, points, words, quiz, number_stat}`: choice and quiz options with `count` and `value` (share of respondents in %), scale statements with `mean`, `min` and `distribution` (counts from `min`), ranking items with their Borda `value`, points items with the mean points, the top 10 visible words, quiz `{correct, correct_share, mean_score}` and number `{count, mean}`. Open text, matrix, pin and form questions report participation only.
* **Value / Row:** figures are named by `key` (`respondents`, `participation`, `share:<option>`, `correct`, `score`, `mean:<statement>`, `dist:<statement>:<value>`, `rank:<option>`, `points:<option>`, `number`, `word:<word>`) with `item` (the option, statement or word) and `metric` (`respondents`, `participation`, `share`, `mean`, `score`, `correct`, `count`). A Value has `value`; a Row has `a`, `b` and `delta` (b − a). Percentages are 0–100, so deltas of percentages are percentage points. Missing or hidden figures are `null`.
* **Small-group suppression:** when a group has fewer than `privacy.min_group_size` participants (default 5), or a question in it fewer respondents, only `respondents` and `participation` are returned and `suppressed` is `true`; all other figures are `null` and no words are listed. Rounds and cohorts are suppressed the same way.
* No output contains participant ids, pseudonyms, nicknames or free-text answers.
* The Markdown report (`results/export/md`) ends with a **trend section** when a presentation has two or more sessions: the 8 latest sessions and up to 12 main figures per question (`–` marks hidden or missing figures).

### Breakdowns (crosstabs)

"Break down by…": the answers to a **target** question split by the answer to a single-choice **source** question, within one session. Answers are joined per participant on the server, each participant counting once with their final answer to each question; no participant identifier appears in any output.

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/presentations/{id}/breakdown/options` | results | `{sources:[Q], targets:[Q + {kind, statements?}], sessions:[{id, seq, label, started_at}], min_group, org_min_group, can_edit, can_present}`. Sources are multiple choice without multi-select, and yes/no. Targets are choice questions (multiple and image choice, yes/no, choice and true/false quizzes; `kind: "choice"`) and scale, slider, number and NPS (`kind: "scale"`, with `statements` for multi-statement scales). |
| `GET /api/v1/presentations/{id}/breakdown?source=&target=[&statement=][&session=]` | results | A **Breakdown** of the latest session (or `session`). `400` for malformed ids, `404 no_session` before any answers, `404` for an unknown session, `422 unsupported` for a source or target of the wrong type or the same question twice. |
| `GET /api/v1/presentations/{id}/breakdown/export/{csv\|xlsx\|pdf\|docx\|rtf\|svg\|jpg}?…` | results | The same table as CSV or Excel (one sheet), formula-safe, or as a [document or picture](#document-and-picture-formats). Audited (`results.export`, `kind: breakdown`). |
| `POST /api/v1/presentations/{id}/live/breakdown` | present | `{source, target, statement?}` (≤ 1 KiB): shows a snapshot of the latest session's breakdown on the big screen (and embeds) over the current slide, as `overlay` in the presenter frame, until it is hidden or the slide changes. `413 too_large` above 256 KiB. Not persisted. Audited (`live.breakdown_show`). |
| `DELETE /api/v1/presentations/{id}/live/breakdown` | present | Hides it. Audited (`live.breakdown_hide`). |

* **Breakdown:** `{session_id, session_label, source: Q, target: Q, statement?, statement_label?, kind, min_group, columns:[{id, label, correct?}], rows:[Row], total: Row, source_only, target_only, suppressed?}`. Columns are the target's options, or for scales its values (numbers and sliders with more than 11 steps: 10 equal ranges labelled `a–b`).
* **Row:** `{key, label, kind: group|no_answer|other|total, n, counts, row_pct, col_pct, mean?, median?, nps?, merged?}`. `row_pct` is the share of the row's participants (choice targets with several answers per participant can add up to more than 100), `col_pct` the share of the column's total. Scale rows add `mean`, `median` and, for NPS, `nps`. `no_answer` holds participants who answered the target but not the source; `source_only` counts those who answered only the source.
* **Small-group suppression:** `min_group` = max(`privacy.breakdown_min_group_size`, `settings.breakdown_min_group`); it is never taken from the request. Groups (including *No answer*) with fewer participants are merged into one `other` row whose `merged` lists their labels (`""` is *No answer*); if that row is still smaller than `min_group`, the smallest visible groups are moved into it until it is not. If fewer than `min_group` participants answered the target, `suppressed` is `true` and `rows` is empty, `total.n` is 0. Every output (JSON, exports, reports, big screen) uses the same suppressed table. See [THREATMODEL](THREATMODEL.md#breakdowns-and-differencing-attacks).

### Session insights

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/presentations/{id}/insights[?session=]` | results | `{session_id, session_label, min_group, participants, joined, questions:[QuestionQuality], bucket_ms, timeline:[{at, joins, answers}], qa: QAStats}` for the latest session or `session`. |
| `GET /api/v1/presentations/{id}/insights/export/{csv\|xlsx\|pdf\|docx\|rtf\|svg\|jpg}[?session=]` | results | The sheets *Question quality*, *Timeline* and *Q&A*. Audited (`analytics.export`, `kind: insights`). |

* **QuestionQuality:** `{slide_id, number, title, type, respondents, response_rate, retention, drop_off, median_seconds?, difficulty?, discrimination?}`. Rates are percentages of the session's answering participants (`participants`); `retention` is relative to the first question; `drop_off` is in percentage points against the previous question. `median_seconds` runs from the first answer to the question in a round to each participant's final answer. `difficulty` is the share of fully correct quiz answers; `discrimination` the corrected point-biserial correlation with the score on the other quiz questions (needs two quiz questions). The optional figures are omitted for fewer than `privacy.min_group_size` respondents.
* **Timeline:** joins (participants created) and answers per bucket of `bucket_ms` (1 minute to 1 week, at most 120 buckets).
* **QAStats:** `{questions, answered, answered_rate, pending, hidden, upvotes, mean_upvotes, askers, voters, top:[{body, votes, status}], per_bucket:[{at, questions}]}`. `top` holds at most 5 visible or answered questions, without authors. Q&A is assigned to sessions by time like answers.

### Report builder

| Method & path | Permission | Description |
|---|---|---|
| `POST /api/v1/presentations/{id}/reports/build` | results | Body: a **ReportSpec** (≤ 8 KiB). Returns the file (`Content-Disposition: attachment`). Audited (`results.export`, `kind: report`, with format and sections). |
| `GET /api/v1/presentations/{id}/reports` | results | `{reports:[SavedReport], can_edit, sections, ai}` |
| `POST /api/v1/presentations/{id}/reports` | write | `{name, spec: ReportSpec}` → `201 SavedReport`. At most 50 per presentation (`409`). Audited (`report.save`). |
| `PUT /api/v1/presentations/{id}/reports/{rid}` | write | `{name, spec}` → `200 SavedReport`. Audited (`report.save`). |
| `DELETE /api/v1/presentations/{id}/reports/{rid}` | write | `204`. Audited (`report.delete`). |
| `GET /api/v1/presentations/{id}/reports/{rid}/download` | results | Builds the saved report from the current data. |

* **ReportSpec:** `{format: pdf|pptx|docx|rtf|xlsx|csv|md|svg|jpg, sections:[summary|questions|breakdowns|quiz|qa|themes|insights|ai], sessions:["current" or session ids] (≤ 10, default current), breakdowns:[{source, target, statement?}] (≤ 10), data_tables}`. Unknown sections, formats or sessions and unsupported breakdowns are `400`. `ai` is skipped when AI is disabled or the presentation opted out; it falls back to the built-in summary like the AI panel.
* **SavedReport:** `{id, name, created_by, created_at, updated_at, spec}`. Names are cleaned single lines of at most 120 characters.
* PDF, PowerPoint and Markdown are built from the presentation's theme colours and logo; with `data_tables` every chart is followed by a table of its figures. The PDF sets `/Lang` and shows its title, but it is not a tagged PDF. XLSX and CSV contain the aggregate sheets only (no Responses or Text answers sheets with pseudonyms).

### Result sharing links

Read-only links to approved aggregate results for people without an account (see [USAGE.md](USAGE.md#sharing-results)). They are separate from embed links (the live big screen) and from sharing with colleagues. The permission `share_results` (in `GET …/permissions` → `actions`) is held by the owner, co-owners, editors, and accounts with `results.read.any` (analysts, admins); viewers and moderators do not have it and get `404` like any presentation they cannot reach.

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/presentations/{id}/result-links` | share_results | `{links:[ResultLink], embed_enabled, max_expiry_days, max_leaderboard, min_group}`, newest first, including revoked and expired links for 90 days. |
| `POST /api/v1/presentations/{id}/result-links` | share_results, CSRF | Body: **ShareInput** (≤ 8 KiB). → `201 {link: ResultLink, url, token}` with `Cache-Control: no-store`. The token is returned **only here**; the server keeps its SHA-256. At most 50 active links per presentation (`409 limit`); a frozen snapshot over 4 MiB is `413 too_large`; an unknown session is `404`. Audited (`result_share.create`, with mode, sessions and sections). |
| `DELETE /api/v1/presentations/{id}/result-links/{sid}` | share_results, CSRF | Revokes at once and drops the snapshot. `204`; audited (`result_share.revoke`). |
| `GET /api/v1/shared/results` | token | The recipients' document. Token in the `X-Share-Token` header (never in the query string). → **SharedResults**. The first view is audited (`result_share.first_view`, actor `result-link`); every view updates `last_viewed_at` and `view_count`. |
| `GET /api/v1/shared/results/pdf` | token | The same document as a PDF (the report builder's PDF writer with data tables), `Content-Disposition: attachment`. |
| `GET /s/{token}` | token | The recipients' page (the web app). Sent with `Referrer-Policy: no-referrer`, `X-Robots-Tag: noindex`, `Cache-Control: no-store`; the path is written as `/s/[redacted]` in the access log. |

* **ShareInput:** `{label (1–120 chars), mode: live|frozen, expires_in_days (0 = never, ≤ 365), sessions: ["latest" and/or session ids] (1–10), questions, open_text, qa, leaderboard: hidden|top|anonymous, leaderboard_size (1–10, required unless hidden), breakdowns: [{source, target}] (≤ 10, same rules as the report builder), show_code, embed}`. At least one of `questions`, `open_text`, `qa`, a leaderboard or a breakdown is required (`400`). The leaderboard is shown only for `latest`. `embed` is ignored unless `integrations.embed.enabled`.
* **ResultLink:** `{id, presentation_id, label, mode, spec, state: active|revoked|expired|erased, created_by, created_by_name, created_at, expires_at?, revoked_at?, revoked_by?, erased_at?, first_viewed_at?, last_viewed_at?, view_count}`.
* **SharedResults:** `{mode, created_at, expires_at?, embed, code?, join_url?, theme, font?, primary_color?, accent_color?, doc}` where `doc` is `{title, lang?, generated_at, min_group, sections:[{session, participants, slides:[{number?, type?, kind: question|leaderboard|chart|breakdown, title, respondents?, show_count?, suppressed?, blocks:[Block]}], qa?:[{body, votes, answered?, replies?}]}]}` and a Block is a report block (`bars`, `columns`, `words`, `list`, `plot`, `table`, `stats`). The label, presentation id, creator and session ids are not included. `code` and `join_url` only with `show_code`.
* **Errors of the token endpoints:** `404 share_invalid` (malformed or unknown token, or a token of a deleted presentation), `410 share_revoked`, `410 share_expired`, `410 share_erased` (a frozen snapshot whose results were erased), `410 share_unavailable` (the presentation is archived, or its creator is disabled, deleted or no longer has `share_results`), `429 rate_limited` (60 views a minute per address, burst 20, when rate limiting is on).
* **Framing:** the page's `frame-ancestors` is the embed policy (`integrations.frame_ancestors`) only for links created with `embed` while embedding is enabled; otherwise the server's normal `frame-ancestors` (default `'none'`), and the page refuses to render inside a frame.
* **Live links** are rebuilt at most every 5 seconds per link (an in-memory cache, dropped on revoke and erasure). In a cluster the token endpoints of a live link are served by the node that holds the presentation's live lease.

---

## Media

| Method & path | Permission | Description |
|---|---|---|
| `POST /api/v1/media` | `media.upload` | Raw image bytes as the body (PNG, JPEG, GIF or WebP; ≤ `media.max_bytes`; ≤ 12000 px per side and ≤ 60 megapixels). SVG is refused. → `201 {id, url, mime, size}` |
| `GET /api/v1/media[?scope=all]` | `media.upload` | Your uploads (an admin with `scope=all` sees everyone's) |
| `DELETE /api/v1/media/{id}` | `media.upload` + owner or admin | `204` |
| `GET /media/{id}` | none | Serves the image with `Content-Security-Policy: default-src 'none'; sandbox` and immutable caching |

| `POST /api/v1/media/video` | `media.upload` | Raw MP4 or WebM bytes (≤ `media.video.max_bytes`, default 50 MiB; `403 disabled` when 0). The container is sniffed: MP4 by its `ftyp` major brand (QuickTime, audio-only M4A and HEIF/AVIF images are refused), WebM by its EBML `DocType`. Nothing is transcoded. → `201 {id, url, mime, size}`; anything else is `415 unsupported` (audited as a rejected `media.upload`). |
| `POST /api/v1/media/captions` | `media.upload` | A WebVTT caption track (UTF-8 text starting with `WEBVTT`, ≤ 512 KiB). Stored as `text/vtt; charset=utf-8`. → `201 {id, url, mime, size}` |
| `POST /api/v1/media/audio` | `media.upload` | Raw audio bytes (≤ `media.audio.max_bytes`, default 20 MiB; `403 disabled` when 0). Sniffed from the content, never from the name or `Content-Type`: MP3 (an optional ID3v2 tag, then two consecutive valid MPEG layer III frames) → `audio/mpeg`, AAC in ADTS frames → `audio/aac`, MP4 with an audio brand and a movie header → `audio/mp4`, Ogg with an Opus or Vorbis first packet → `audio/ogg`, RIFF WAVE with PCM or float samples → `audio/wav`. The duration is read from the header without decoding; longer than `media.audio.max_seconds` → `413 too_long`. → `201 {id, url, mime, size, duration}` (seconds, one decimal); anything else is `415 unsupported` (audited as a rejected `media.upload`). |

Use the returned `url` (`/media/<id>`) in `slide.image`, `option.image`, `settings.background` or `settings.logo`; video and caption URLs go into `slide.video`; audio URLs go into `slide.sound` and `settings.sound` ([Sound](#sound)). `GET /api/v1/info` describes the limits as `audio: {upload, max_bytes, max_seconds, builtin}` (next to `video`).

Videos and audio files are served from a shared in-memory cache bounded by `media.video.cache_bytes` (least recently used first out) with `Accept-Ranges`, `Range`/`If-Range`, `HEAD`, an `ETag` and the same sandboxing headers as images, so players can seek and many viewers share one copy. All uploads are CSRF-protected and audited (`media.upload` with `kind`).

### Picture library references

`slide.image`, `option.image`, `option.match_image` and `settings.logo` also accept a picture from the built-in library instead of an upload; `settings.background` and `slide.background` accept a background picture (`bg:`) only. The grammar is strict and every reference has one canonical form:

```
icon:<id>[?color=<color>][&size=<size>]     clipart:<id>[?size=<size>]
anim:<id>[?size=<size>]                     avatar:<id>[?size=<size>]
emoji:<code points>[?size=<size>]          bg:<id>
```

* `id`: an existing library item (1–40 of `a–z`, `0–9` and single hyphens), such as `rocket`, `moose` or `team-highfive`; the ids are listed in `internal/art/icons.json`, `clipart.json`, `animations.json` and `avatars.json` and never change
* `id` of a background picture (`bg`): 1–60 of the same characters, listed in `internal/art/backgrounds.json`; a background has no parameters
* `code points` (emoji): the emoji's Unicode code points in lowercase hexadecimal joined by hyphens, such as `1f389` or `2764-fe0f`; only the emoji listed in `internal/art/emoji.json` are accepted
* `color` (icons only): `accent`, `text`, `muted` or six lowercase hex digits such as `0a7c86`; leave it out for the default, the theme's `primary` colour
* `size`: `s` or `l`; leave it out for the default, `m`
* parameters in this order, each once, at most 80 characters in all

Where a kind may be used:

| Kind | `slide.image` | `slide.image` of a pin slide, pin quiz or jigsaw | `option.image`, `option.match_image` | `settings.logo` | `settings.background`, `slide.background` |
|---|---|---|---|---|---|
| `icon`, `clipart`, `avatar` | yes | yes | yes | yes | no |
| `anim` | yes | no | no | no | no |
| `emoji` | yes | yes | yes | no | no |
| `bg` | yes | yes | yes | no | yes |

Anything else with a library prefix (an unknown id or emoji, `color=primary`, upper-case hex, a `#`, parameters in another order or a colour on anything but an icon, a kind where it may not be used) is `400 invalid` with the field's path. Phones and the big screen receive the reference unchanged and draw the picture in the presentation's theme: an animation plays a few seconds and then rests (as its still picture with reduced motion), an emoji is drawn by the device's emoji font. Result exports draw a library logo as a PNG.

#### Background pictures

The 200 background pictures (abstract and photographic, 15 categories) are WebP files built into the server, at most 1920 pixels wide, with 400-pixel thumbnails:

* `GET /art/bg/<id>.webp`: the picture
* `GET /art/bg/thumb/<id>.webp`: its thumbnail

Both are public (like `/static`), answer `GET` and `HEAD` with `Content-Type: image/webp`, `Cache-Control: public, max-age=604800`, an `ETag` (`If-None-Match` gives `304`), `Content-Security-Policy: default-src 'none'; sandbox` and `Cross-Origin-Resource-Policy: same-site`. Only ids of the manifest are served; anything else (other names, other folders, `..`) is not a picture. The manifest `internal/art/backgrounds.json` lists each picture's id, group (`abstract`, `photo`), category, size, average colour, tone (`light`, `dark`), the 5th and 95th percentile of its relative luminance (`lo`, `hi`) and a name and keywords in the five languages; the web app bundles it for the picture library.

#### Picture transforms

`settings.background_fx`, `slides[i].background_fx` and `slides[i].image_fx` hold a non-destructive transform of the picture; the picture itself is never changed. Every field is optional and its zero value is the default, so an untouched picture stores nothing:

| Field | Range | Meaning |
|---|---|---|
| `rotate` | −180–180 (−180 is stored as 180), 0.1° steps | clockwise degrees: quarter turns plus a fine rotation |
| `flip_h`, `flip_v` | boolean | mirror horizontally, vertically |
| `zoom` | 1–5 | 1 is stored as absent |
| `x`, `y` | −1–1 | which part of a zoomed picture shows: −1 the left (top) edge, 1 the right (bottom) edge |
| `crop` | `{x, y, w, h, aspect?}` | the part shown, in fractions of the picture: inside it and at least 0.05 each way; `aspect` (`16:9`, `4:3`, `1:1`) is the editor's shape |
| `brightness`, `contrast`, `saturate` | −100–100 (integers) | percent change (−100 saturation is grey) |
| `blur` | 0–20, 0.1 steps | pixels on a 1920-pixel-wide screen, scaled with the screen |
| `tint`, `tint_opacity` | `#rrggbb`, 0.05–0.9 | a colour laid over the picture; both or neither |
| `overlay` | 0–0.95 (backgrounds only) | the theme colour over the picture; absent is automatic (the lightest overlay giving the theme's text 4.5:1 on the picture's 5th to 95th luminance percentile, 0.72 when the picture is not from the library) |

Values outside a range, `NaN` or infinities (possible in YAML), a tint without its strength or an `overlay` on `image_fx` are `400 invalid` with the field's path (`slides[0].image_fx.crop`). Values are rounded (four decimals) so documents compare and round-trip exactly. A transform without its picture is dropped, and so is `image_fx` on pin slides, pin quizzes and jigsaws. The participant frame carries them as `settings.background_fx`, `slide.background_fx`, `slide.image_fx` and `special.image_fx`; viewers lay the picture out for their own size (`web/src/lib/imagefx.ts`). Results exports draw neither backgrounds nor slide pictures; document exports (YAML, JSON, Markdown) keep the transforms.

---

## Administration

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/admin/users` | `users.manage` | `[User]`, each with `unit_id` and `admin_units` |
| `POST /api/v1/admin/users` | `users.manage` | `{email, name, role, password?, disabled?, invite?, language?}` → `201 User`. Without a password, the user can only sign in with SSO, unless `invite: true`: then (password empty, account enabled) the user is e-mailed a one-time link to choose their own password, valid for `auth.invite_ttl`, in `language` (`en`, `sv`, `nb`, `da`, `fi`). `409 mail_disabled` when e-mail is not configured. |
| `POST /api/v1/admin/users/{id}/invite` | `users.manage` | `{language?}` → `202`. (Re)sends a set-password link; earlier invitation links stop working. `409 mail_disabled`, `409 disabled` for a disabled account, `503 busy` when the outbox is full. |
| `PUT /api/v1/admin/users/{id}` | `users.manage` | `{name?, role?, password?, disabled}`. Disabling the user or resetting the password revokes their sessions. You cannot demote, disable or delete yourself or the last admin. |
| `DELETE /api/v1/admin/users/{id}[?reason=]` | `users.manage` | `204`; with soft delete `200 {status:"trashed", purge_at}`; with four-eyes approval `202 {status:"pending_approval", request}`; `409 legal_hold` |
| `POST /api/v1/admin/users/{id}/reset-mfa` | `users.manage` | Clears the TOTP secret and revokes sessions |
| `PUT /api/v1/admin/users/{id}/unit` | `users.manage` or unit admin | `{unit_id}` (empty: none) → `200 User` |
| `GET /api/v1/admin/audit?actor=&action=&target=&before=&limit=` | `audit.read` | Newest first. `limit` defaults to 200 (max 1000). Paginate with `before=<ts>`. |
| `GET /api/v1/admin/overview` | `system.overview` | Version, Go version, uptime, goroutines, memory, streams, DB driver/schema/pool, table counts, operator sessions, live engine stats, loaded sessions, hardening report, selected configuration, `rate_limits` (shared rate-limit status, see below), and `sso`: SAML status (`entity_id`, `acs_url`, `metadata_url`, `idp_entity_id`, `metadata_refreshed`, `last_error`) and SCIM status (`base_url`, token names, `delete_mode`) |

Audit event:

```json
{ "id": "…", "ts": 1796227116577, "actor_id": "…", "actor": "ada@example.se",
  "action": "presentation.update", "target_type": "presentation", "target_id": "…",
  "ip": "203.0.113.7", "outcome": "success", "detail": "{\"slides\":5}" }
```

The audit actions are listed in [SECURITY.md](SECURITY.md#audit-trail).

The overview's `ai` object lists `enabled`, `rate_limit_per_hour`, `max_input_chars` and `providers` (`name`, `kind`, `model`, `residency`, `host`; never keys).

The overview's `rate_limits` object says how this node enforces rate limits. `mode` is `off` (`rate_limit.enabled` is false), `per_node` (each node keeps its own buckets; no shared limiter is configured) or `shared` (buckets in Redis, `rate_limit.shared`). Only in `shared` mode it also has:

| Field | Meaning |
|---|---|
| `reachable` | Redis answered a `PING` made for this request (1 s timeout) |
| `fallback` | the node currently decides with its own buckets because a Redis call failed; true until the next successful call |
| `requests` | limit checks since start |
| `errors` | failed Redis calls since start |
| `fallbacks` | checks decided with the node's own buckets since start |
| `last_error` | the most recent Redis error; credentials in URLs are replaced by `[redacted]` |
| `last_error_at` | when it happened (RFC 3339, UTC) |

Counters that are zero and an absent error are left out. The values are per node, like the `plenum_ratelimit_shared_*` metrics.

```json
"rate_limits": { "mode": "shared", "reachable": false, "fallback": true, "requests": 18234, "errors": 41, "fallbacks": 903,
  "last_error": "redis: dial: dial tcp 10.0.4.12:6379: connect: connection refused", "last_error_at": "2026-12-04T10:15:02.418Z" }
```

### Server settings

The configuration as edited in **Admin → Settings**
([CONFIG](CONFIG.md#settings-in-the-admin-interface-admin_settings)).
All endpoints need `system.settings`, which only the global `admin` role
has (it cannot be granted with `rbac.grants`, and unit admins do not have
it). Writes need the CSRF token, are rate limited (`429 rate_limited`)
and are audited as `settings.update` with every changed key's value
before and after (secrets as `(set)` / `(not set)`); refused attempts are
audited with outcome `denied`.

| Method & path | Description |
|---|---|
| `GET /api/v1/admin/settings` | `200 SettingsView`; `ETag: "<version>"`. |
| `PUT /api/v1/admin/settings` | `{version, set: {key: value}, reset: [key]}` → `200 SettingsView`. `version` (or `If-Match: "<version>"`) is the version the change is based on; without it `428 version_required`. At most 500 keys per change. |
| `DELETE /api/v1/admin/settings/{key}` | Resets one key to the file value. `If-Match: "<version>"` required (`428`). → `200 SettingsView`. |
| `GET /api/v1/admin/settings/export` | The admin settings as a YAML configuration fragment (`application/yaml`, attachment); secrets are listed by name in comments, never with their values. Audited as `settings.export`. |

`SettingsView`:

```json
{ "version": 3, "editable": true, "updated_by": "ada@example.se", "updated_at": 1796227116577,
  "sections": ["server", "database", "auth", "…"],
  "pending_restart": ["live.max_participants"],
  "fields": [
    { "key": "mail.host", "section": "mail", "kind": "string", "source": "admin",
      "value": "smtp.example.se", "default": "", "file": "smtp.old.example.se" },
    { "key": "mail.password", "section": "mail", "kind": "string", "secret": true, "source": "file",
      "set": true, "file_set": true },
    { "key": "live.max_participants", "section": "live", "kind": "int", "restart": true, "source": "admin",
      "value": 4000, "default": 2000, "file": 2000, "pending_restart": true },
    { "key": "database.dsn", "section": "database", "kind": "string", "secret": true, "read_only": "bootstrap",
      "source": "file", "set": true }
  ] }
```

* `kind`: `bool`, `int`, `float`, `duration` (Go syntax as text, `"90s"`, `"1h30m"`), `string`, `list` (of text), `map` (text → text), `grants` (role → permissions), `providers` (AI providers), `tokens` (SCIM tokens). `enum` lists the allowed values, `unit: "bytes"` marks sizes.
* `source`: where the current value comes from: `default`, `file` or `admin`.
* `read_only`: why only the file sets it: `bootstrap`, `file`, `node`, `sandbox`, `operator`. `locked`: `locked` (`admin_settings.locked`), `disabled` (`admin_settings.enabled: false`) or `file_secret` (the file names a key file for this secret). `risky`: the editor asks before changing it.
* Secrets never carry `value`, `default` or `file`; `set` and `file_set` say whether one is set. In `ai.providers` and `scim.tokens` each item has `api_key_set` / `token_set` (and `…_from_file`) instead of the key; send an item without `api_key` / `token` to keep the stored one, or with a new one to replace it. `*_file` keys cannot be set through the API.

Errors use the usual envelope plus `fields`, the messages per key:

```json
{ "error": { "code": "invalid", "message": "the settings are not valid together" },
  "fields": { "live.code_length": ["must be between 4 and 12"] } }
```

| Status / code | When |
|---|---|
| `400 invalid` | A value has the wrong type or the configuration would not be valid; nothing is saved. |
| `400 unknown` | No such key. |
| `409 locked` | The key is read-only, locked by the file, or editing is switched off. |
| `409 stale` | Someone else saved first: load the settings again. |
| `409 lockout` | No active administrator could sign in afterwards, or secure cookies without HTTPS. |
| `428 version_required` | No version or `If-Match`. |

---

## AI assistant

Optional and off by default ([CONFIG](CONFIG.md#ai)). Every AI endpoint also works when AI is off: it then answers with the deterministic built-in result. The `ai` object in each answer says which one the client got:

```json
{ "source": "ai", "provider": "eu", "residency": "EU" }
{ "source": "fallback", "reason": "opted_out" }
```

`reason` is one of `disabled`, `opted_out` (the presentation's `ai_opt_out`), `rate_limited` (the caller's `ai.rate_limit_per_hour`, or HTTP 429 from the provider), `busy` (`ai.max_concurrent`), `timeout`, `input_too_large`, `output_too_large`, `invalid_output` (not one JSON object of the expected shape, or no valid item in it), `auth` (the provider refused the key), `empty` (nothing to analyse) or `unavailable`.

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/ai` | signed in | `{enabled, providers:[{name, kind, residency}], residency:[…], features:["questions","summary","followups","quiz"], max_input_chars}`. Clients show the AI buttons only when `enabled` is true. |
| `POST /api/v1/ai/questions` | `presentation.create` | Same body and query parameters as `POST /api/v1/convert/slides` (a `.pptx` file or outline text; `title`, `language`, `include_content`, `qa`, `rating`). → `{ai, presentation, source}` where `source` is the parsed source slides. AI drafts replace the generated questions (the optional Q&A and rating slides are kept); on fallback the response equals `/convert/slides` (with `images`). Nothing is stored. |
| `POST /api/v1/presentations/{id}/ai/summary[?slide=<id>]` | results | Themes of the open answers, word-cloud words, free-text form answers and visible Q&A (one slide with `slide`; unknown slide `404`). → `{ai, overview, themes:[{title, summary, quotes:[…], count}], items}`. On fallback `themes` are the keyword themes with one example each. |
| `POST /api/v1/presentations/{id}/ai/followups[?slide=<id>[&qa=1]]` | results | → `{ai, suggestions:[{slide, rationale}]}`: up to 5 validated slide drafts (`multiple_choice`, `word_cloud`, `open_text`, `scale`, `ranking`). On fallback: the follow-up questions of the recap generator, without rationale. With `slide` (used by [Ask a follow-up](#ask-a-follow-up)) only that question, its aggregated results and its visible answers are sent, plus the visible Q&A questions with `qa=1`, and only `multiple_choice` and `open_text` drafts are returned; unknown slide `404`. Suggestions are never stored. |

All four need a signed-in operator; the `POST`s need the CSRF token. Presentation endpoints answer `404` for presentations the caller may not see results of. Each AI attempt (success or fallback, but not while AI is off) is audited as `ai.questions`, `ai.summary`, `ai.followups` or `ai.quiz` (the [quiz generator](#quiz-generator)'s AI source) with `provider`, `kind`, `model`, `residency`, `attempts`, `input_chars`, `output_chars`, `items`, `duration_ms` and `reason`; never content.

---

## SCIM 2.0 provisioning

Enabled with `scim.enabled` ([CONFIG.md](CONFIG.md#scim)). Base URL: `<public_url>/scim/v2`. This follows RFC 7643/7644 and is **not** under `/api/v1/`: it uses SCIM's own error format and content type, and no cookies or CSRF tokens.

* **Authentication:** `Authorization: Bearer <token>` with one of the `scim.tokens`. A missing or wrong token gets `401` with `WWW-Authenticate: Bearer realm="scim"`. More than 10 failures a minute from one IP get `429`.
* **Rate limit:** `scim.requests_per_minute` per token. Over the limit the answer is `429`.
* **Content type:** responses are `application/scim+json`. Requests may be `application/scim+json` or `application/json` (otherwise `415`); bodies are limited to 1 MiB (`413`).
* **Errors:** `{"schemas":["urn:ietf:params:scim:api:messages:2.0:Error"],"status":"409","scimType":"uniqueness","detail":"…"}`. The `scimType` values used are `invalidFilter`, `invalidPath`, `invalidSyntax`, `invalidValue`, `mutability`, `noTarget`, `uniqueness` and `tooLarge`.
* **Not supported:** `/Bulk`, `/Me` and `POST …/.search` answer `501`. Sorting and ETags are not offered (`sortBy` is ignored), and password changes are not supported.

| Method & path | Description |
|---|---|
| `GET /scim/v2/ServiceProviderConfig` | Capabilities: patch and filter yes (max 200 results); bulk, sort, etag and changePassword no. |
| `GET /scim/v2/ResourceTypes`, `/ResourceTypes/{User,Group}` | |
| `GET /scim/v2/Schemas`, `/Schemas/{urn}` | The User and Group schemas with the attributes Plenum supports. |
| `GET /scim/v2/Users?filter=&startIndex=&count=&attributes=&excludedAttributes=` | `ListResponse`. Lists every operator account, including ones not created through SCIM. `count` defaults to and is capped at 200. |
| `POST /scim/v2/Users` | `201` User plus `Location`. `409 uniqueness` for a `userName` or e-mail address that is already in use. |
| `GET /scim/v2/Users/{id}` | User |
| `PUT /scim/v2/Users/{id}` | Replaces `userName`, `externalId`, `name`, `displayName` and `emails`. If `active` is omitted it is left unchanged, and if `emails` is omitted the e-mail is left unchanged. |
| `PATCH /scim/v2/Users/{id}` | `PatchOp` with `add`, `replace` and `remove`, with or without `path`. Supports `active`, `userName`, `externalId`, `displayName`, `name.*` and `emails[type eq "work"].value`. The op name is case-insensitive, and `"True"`/`"False"` strings are accepted for `active` (Entra ID sends them). |
| `DELETE /scim/v2/Users/{id}` | `204`. With `delete_mode: deactivate` the account is disabled (a later `GET` shows `active: false`); with `delete` it is removed. |
| `GET /scim/v2/Groups?filter=&startIndex=&count=&excludedAttributes=members` | `ListResponse` |
| `POST /scim/v2/Groups` | `{displayName, externalId?, members?: [{value: userId}]}` → `201`. `409 uniqueness` for a duplicate `displayName` (case-insensitive). |
| `GET /scim/v2/Groups/{id}`, `PUT`, `DELETE` | `PUT` replaces the display name and members. |
| `PATCH /scim/v2/Groups/{id}` | `add`/`remove`/`replace` of `members` (also `members[value eq "id"]`), `displayName` and `externalId`. |

**Filters** (`filter=`): the operators `eq`, `ne`, `co`, `sw`, `ew`, `gt`, `ge`, `lt`, `le` and `pr`, combined with `and`, `or`, `not ( … )` and parentheses. Value paths such as `emails[type eq "work" and primary eq true]` and `emails[type eq "work"].value eq "a@b"` are supported, and so are attribute names qualified with the schema URN. String comparisons ignore case, except for `id`, `externalId` and `meta.version`. The filter that IdPs use most is `userName eq "ada@example.se"`.

**User mapping:**

| SCIM attribute | Plenum |
|---|---|
| `id` | User ID (read-only) |
| `userName` | Unique, case-insensitive. When a new user has no `emails`, `userName` is used as the e-mail and must then be a valid address. |
| `emails` | The `primary` entry is used, otherwise the `work` entry, otherwise the first one. This is the login e-mail and must be unique. |
| `name.givenName`, `name.familyName`, `name.formatted`, `displayName` | Display name (`displayName`, then `formatted`, then given name + family name). |
| `active` | `false` disables the account and ends its sessions at once. |
| `externalId` | Stored and returned. |
| `groups`, `roles` | Read-only. `roles` is the Plenum role, derived from `scim.group_role_mapping`. |
| Other core attributes (`password`, `phoneNumbers`, `locale`, …) | Accepted and ignored. |

```bash
T=$(cat /run/credentials/plenum.service/scim_entra)
curl -H "Authorization: Bearer $T" "$B/scim/v2/Users?filter=userName%20eq%20%22ada@example.se%22"
curl -H "Authorization: Bearer $T" -H 'Content-Type: application/scim+json' -X PATCH \
     -d '{"schemas":["urn:ietf:params:scim:api:messages:2.0:PatchOp"],"Operations":[{"op":"replace","path":"active","value":false}]}' \
     $B/scim/v2/Users/<id>
```
### Usage dashboard

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/admin/usage?from=YYYY-MM-DD&to=YYYY-MM-DD&interval=day\|week\|month[&unit=]` | `users.manage` or `users.manage.unit` | `{from, to, interval, periods, units:[{id, name}], rows:[{unit_id, unit, period, sessions, participants, presenters}], totals:[…per period]}`. Defaults: the last year by month; at most 731 days (`400` otherwise). Sessions are runs started in the range, attributed to the owner's unit; participants are joins per presentation by UTC day; presenters are distinct session owners. Unit admins see only their units (an out-of-scope `unit` is `404`); global admins also see owners without a unit (`unit_id: ""`). Periods are UTC dates, ISO weeks (`2026-W07`) or months. |
| `GET /api/v1/admin/usage/export/{csv\|xlsx\|pdf\|docx\|rtf\|svg\|jpg}?…` | same | The same figures as CSV or Excel, or as a [document or pictures](#document-and-picture-formats). Audited (`admin.usage_export` with the range and scope). |

### Units, groups and unit admins

The user routes above (all except `DELETE`) also accept **unit admins** (`users.manage.unit` in `/auth/me` permissions): they see and change only users of their units and sub-units, may give the roles `presenter` and `analyst` only (`403` otherwise), cannot set passwords, and must give new users a `unit_id` in their scope. Users, units and groups outside the caller's scope answer `404`. Callers who administer nothing get `403`.

| Method & path | Who | Description |
|---|---|---|
| `GET /api/v1/admin/units` | admin, unit admin | `{units:[Unit + {depth, users, admin}], global, admin_units, roles, max_depth}`: the whole tree for admins, the caller's subtrees (with their roots' `parent_id` empty) for unit admins. `roles` are the roles the caller may assign. |
| `POST /api/v1/admin/units` | admin | `{name, parent_id?}` → `201 Unit`. `422` beyond 5 levels, `409 limit` (2 000 units). |
| `PUT /api/v1/admin/units/{uid}` | admin | `{name, parent_id}` → `200 Unit`. Moving a unit under itself or deeper than 5 levels is `422`. |
| `DELETE /api/v1/admin/units/{uid}` | admin | `204`; `409 not_empty` while it has sub-units, members, groups or unit admins. |
| `GET /api/v1/admin/unit-admins` | admin, unit admin | `[{user_id, unit_id, created_at, granted_by, email, name}]` in scope |
| `POST /api/v1/admin/unit-admins` | admin | `{unit_id, email}` → `201`; `404 no_user` for an unknown address, `409 already_admin` for an administrator. |
| `DELETE /api/v1/admin/units/{uid}/admins/{user}` | admin | `204` |
| `GET /api/v1/admin/groups` | admin, unit admin | `[Group]` in scope (`{id, unit_id, name, created_at, members}`; `unit_id` empty for organisation-wide groups) |
| `POST /api/v1/admin/groups` | admin, unit admin | `{name, unit_id}` → `201 Group`. Organisation-wide groups (empty `unit_id`) are admin-only. |
| `PUT /api/v1/admin/groups/{gid}` | admin, unit admin | `{name, unit_id}` → `200 Group` |
| `DELETE /api/v1/admin/groups/{gid}` | admin, unit admin | `204`; also removes its members and grants |
| `GET /api/v1/admin/groups/{gid}/members` | admin, unit admin | `[{user_id, email, name, disabled}]` |
| `POST /api/v1/admin/groups/{gid}/members` | admin, unit admin | `{email}` → `201` member. Unit admins can only add users of their units. |
| `DELETE /api/v1/admin/groups/{gid}/members/{user}` | admin, unit admin | `204` |
| `GET /api/v1/admin/presentations?unit=` | admin, unit admin | Presentations owned by users in scope (optionally one unit and its sub-units), at most 500, with `access: "unit"`. Unit admins may read them and their results. |

---

## Compliance

Data exports, retention overrides, legal holds, the trash, four-eyes approvals and the signed audit export. Behaviour depends on `compliance` in the configuration ([CONFIG.md](CONFIG.md#compliance)); guarantees are in [SECURITY.md](SECURITY.md#compliance-gdpr-legal-hold-and-audit-integrity).

### Data subject access

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/account/export` | logged in | ZIP with your own data: `manifest.json`, `profile.json`, `sessions.json`, `presentations/<id>.json`, `grants.json`, `folders.json`, `media.json` (+ `media/…`), `audit.json`, `summary.md`, `summary.html`. Other people appear only as IDs and roles. `413 too_large` above `dsar.max_bytes`; `429` above `dsar.per_user_per_hour` (per requesting account). Audited as `dsar.export`. |
| `GET /api/v1/admin/users/{id}/export` | `users.manage` | The same ZIP for any account (also a trashed or disabled one). Audited as `dsar.export` on the subject with `self: false`. |
| `GET /api/v1/live/{code}/export` | participant token | JSON (`plenum-participant-export-v1`) with the caller's nickname, answers, text entries, Q&A questions and upvoted question IDs in this presentation. 6 per minute per IP. Works while the join code opens the presentation. `?format=pdf|docx|rtf|svg|jpg` returns the same answers, responses and questions as tables in a [document or pictures](#document-and-picture-formats) (same limit; `404` for other formats). |

### Retention

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/presentations/{id}/retention` | results | `{days, effective_days, global_days, min_days, max_days, allow_override, allow_forever, held}`. `days`: `0` organisation default, `-1` until deleted, otherwise days. `effective_days` `0` means never purged. |
| `PUT /api/v1/presentations/{id}/retention` | delete | `{days}` with the same meaning. Outside `min_days..max_days`, or `-1` when not allowed → `400 invalid` (`field: days`); overrides disabled → `409 retention_locked`. Audited as `retention.set`. Returns the new view. |

### Deleting with the trash and approvals

These change existing endpoints when enabled:

* **`DELETE /api/v1/presentations/{id}`** and **`DELETE /api/v1/admin/users/{id}`** with `deletion.soft_delete` → `200 {"status":"trashed","purge_at":<ms>}` instead of `204`.
* **`DELETE /api/v1/admin/users/{id}[?reason=]`** and **`DELETE /api/v1/presentations/{id}/results[?reason=]`** with the matching `deletion.four_eyes` switch → `202 {"status":"pending_approval","request":DeletionRequest}`. Repeating the call while a request is pending returns the same request.
* **Legal hold:** any delete, erase or purge of a held target (or a presentation of a held user) → `409 legal_hold`.

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/trash[?scope=all]` | logged in | Your trashed presentations; `scope=all` (with `users.manage`) lists everything. `[{target_id, target_type, owner_id, label, deleted_by, deleted_at, purge_at}]` |
| `POST /api/v1/trash/{target_id}/restore` | owner of the presentation or `users.manage` | `204`. A restored user gets back their previous enabled/disabled state (sessions stay revoked). Others' items → `404`. |
| `DELETE /api/v1/admin/trash/{target_id}` | `users.manage` | Delete for good now. `204`, or `409 legal_hold`. |
| `GET /api/v1/admin/approvals[?all=1]` | `users.manage` | Pending requests (`all=1`: also decided and expired). `DeletionRequest`: `{id, action ("user.delete"\|"results.erase"), target_type, target_id, label, reason, requested_by, requested_at, expires_at, status ("pending"\|"approved"\|"rejected"\|"cancelled"\|"expired"), decided_by?, decided_at?}` |
| `POST /api/v1/admin/approvals/{rid}/approve` | `users.manage`, not the requester | Approves and carries out the deletion → `DeletionRequest`. `403 four_eyes` for your own request, `409 decided`, `410 expired`, `409 legal_hold`, `409 self` / `last_admin`. |
| `POST /api/v1/admin/approvals/{rid}/reject` | `users.manage`, not the requester | → `DeletionRequest` |
| `POST /api/v1/approvals/{rid}/cancel` | the requester | Withdraws your own pending request → `DeletionRequest`; anyone else's → `404`. |

### Legal holds

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/admin/holds[?all=1]` | `legal.hold` | Active holds (`all=1`: also released). `[{id, target_type, target_id, label, reason, case_ref, created_by, created_at, released_by?, released_at?, release_reason?}]` |
| `POST /api/v1/admin/holds` | `legal.hold` | `{target_type: "presentation"\|"user", target_id, reason, case_ref?}` → `201 LegalHold`. Reason ≤ 500, case reference ≤ 120 characters. Unknown target → `404`. |
| `POST /api/v1/admin/holds/{hid}/release` | `legal.hold` | `{reason}` → `LegalHold`. `409 released` when already released. |

### Audit integrity

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/admin/audit/verify` | `audit.read` | Re-computes the hash chain: `{chain: {ok, entries, first_seq, head_seq, head_hash, purged, break?: {index, seq, reason}}, signing: {configured, key_id?, public_key?}}`. Audited as `audit.verify`. |
| `GET /api/v1/admin/audit/export[?from=&to=]` | `audit.read` | ZIP with `audit.jsonl` (one entry per line, oldest first, with `seq`, `prev_hash`, `hash`), `manifest.json` and, when a key is configured, `manifest.sig`. `from`/`to` are sequence numbers. 1 per minute (burst 5) per user; `413` above 512 MiB. Audited first, so the export ends with its own `audit.export` entry. |
| `GET /api/v1/admin/audit/pubkey` | `audit.read` | The Ed25519 public key (PEM) that verifies exports; `404 not_configured` without a key. |

`manifest.json`:

```json
{ "format": "plenum-audit-export-v1", "generated_at": 1796227116577, "generated_by": "…", "instance": "https://plenum.example.se",
  "count": 1250, "first_seq": 1, "last_seq": 1250, "anchor_hash": "000…000", "head_hash": "9f2c…",
  "entries_sha256": "…", "signed": true, "key_id": "…", "public_key": "-----BEGIN PUBLIC KEY-----…" }
```

`anchor_hash` is the `prev_hash` of the first exported entry. `manifest.sig` is the base64 Ed25519 signature over the exact bytes of `manifest.json`. The entry hash is SHA-256 over `plenum-audit-v1\n` followed by `len:value\n` for `seq, id, ts, actor_id, actor, action, target_type, target_id, ip, outcome, detail, prev_hash`.

---

## Data model reference

### Presentation

```json
{ "id": "…", "owner_id": "…", "title": "Team retrospective", "code": "482913",
  "settings": { "...Settings": "" }, "slides": [ { "...Slide": "" } ],
  "created_at": 0, "updated_at": 0, "archived": false }
```

Also `revision` (bumped by every save) and `collab` (per-part change stamps); see [collaborative editing](#collaborative-editing). Neither is part of YAML exports.

### Settings

| Field | Type | Values / default |
|---|---|---|
| `theme` | string | one of 39 themes, default `light` |
| `font` | string | `inter` (default), `atkinson`, `fraunces`, `space`, `system`, `mono`, `montserrat`, `nunito`, `raleway`, `plex`, `outfit`, `worksans`, `lora`, `playfair`, `sourceserif`, `garamond`, `oswald`, `orbitron`, `caveat`, `plexmono`, `lexend` |
| `background`, `logo` | media ref | `""`, `/media/<id>`, `/static/<path>` or an `https://` URL; `background` also takes a background picture `bg:<id>` and `logo` a [library reference](#picture-library-references) |
| `background_fx` | object | the [transform](#picture-transforms) of `background` (with `overlay`); dropped without a background |
| `frame` | string | `none` (default), `rounded`, `card`, `polaroid`, `neon`, `glass` |
| `layout` | string | `classic` (default), `split`, `focus`, `minimal` |
| `primary_color`, `accent_color` | `#RRGGBB` | optional brand override |
| `pace` | string | `presenter` (default) or `audience` (self-paced survey) |
| `results_on_phones` | bool | also show results on participants' phones |
| `hide_results` | bool | results start hidden on every slide |
| `qa_enabled`, `qa_moderation` | bool | Q&A on; pre-moderate questions |
| `qa_opens_at`, `qa_closes_at` | RFC 3339 | optional Q&A opening hours, stored in UTC; participants may ask and vote within them even when no session is running. `qa_closes_at` must be after `qa_opens_at`; years 2000–2200 |
| `qa_publish_followup` | bool | show follow-up statuses and public answers to participants once the session is not live |
| `text_moderation` | bool | pre-moderate word-cloud and open-text entries |
| `profanity` | string | `inherit` (default), `mask`, `block`, `off` |
| `show_join_bar`, `nicknames`, `reactions` | bool | |
| `avatars` | bool | "Ask for an avatar": quiz participants pick a library avatar when they join (see [`/avatar`](#post-apiv1livecodeavatar)); also in `PublicSettings` |
| `reaction_set` | []string | the presentation's [reaction set](#reaction-sets): 1–8 emoji ids; empty is the standard set |
| `language` | string | `en` (default), `sv`, `nb`, `da`, `fi` |
| `teams` | `TeamSettings` | optional quiz team play (below) |
| `projector_mode` | bool | big screen uses the high-contrast projector variant of the theme |
| `projector_scale` | int | big screen zoom in percent, 50–300, default 100 (the console offers 50, 67, 80, 90, 100, 110, 125, 150, 175, 200, 250 and 300) |
| `ai_opt_out` | bool | never send this presentation's answers to the AI assistant (the AI endpoints return the built-in result with reason `opted_out`) |
| `durable_answers` | bool | Binding vote: receipts say *saved* only after the database commit, even when the server runs `live.durability: fast`. Always on in exam mode |
| `participant_access` | string | `open` (default, stored as empty), `sso` (exam mode: participants sign in, see [USAGE.md](USAGE.md#exam-mode-participant-sign-in)) or `lti` (only learners launched from a course in a learning platform, see [INTEGRATIONS.md](INTEGRATIONS.md#lms-lti-13)); `lti` drops `access_domains` and `access_groups` |
| `access_domains` | []string | `sso` only: allowed e-mail domains, ≤ 20, lower-cased; cleared for `open` |
| `access_groups` | []string | `sso` only: allowed IdP group claim values, ≤ 20 of ≤ 200 characters; cleared for `open` |
| `join_qr_only` | bool | [QR-only joining](#qr-only-join-settingsjoin_qr_only): the screen shows a QR join link instead of the code, and the code alone admits nobody |
| `join_qr_rotate` | bool | QR-only: a new QR join link for every new session (`POST /presentations/{id}/sessions`) |
| `draw` | `Draw` | optional random questions from the [catalogue](#content-catalogue) for every session: `{enabled, source?, tags?, difficulty?, quiz_only?, count}`. `source` is a quiz set item id (draw from its questions); without it, question items matching all `tags` (≤ 5) and `difficulty` (0 = any). `count` 1–50, default 5. Drawn slides get the ids `dr_<item>_<index>` |
| `shuffle_questions` | bool | self-paced: each participant sees the questions in their own order, decided by the server (`order` in [`/ahead`](#post-apiv1livecodeahead)). Ignored when any slide has skip logic |
| `progress` | `ProgressSettings` | optional progress meter on participant screens (below) |

`PublicSettings` (sent to participants) is the subset `theme, font, background, frame, layout, logo, primary_color, accent_color, pace, results_on_phones, qa_enabled, qa_opens_at, qa_closes_at, qa_publish_followup, language, nicknames, reactions`, plus `teams` when team play is enabled `progress` when the progress meter is on, `sound` with only what plays on phones, and `logo_style` when there is a logo.

`ProgressSettings`: `{enabled, design, count, position, on_screen?, hide_countdown?}`. Unknown values are refused with `400 validation` (field `settings.progress.*`), also while the meter is off.

| Field | Rules |
|---|---|
| `enabled` | the meter is shown on phones (default off). A switched-off configuration is kept |
| `design` | `bar` (default, thin bar), `steps` (one segment per question), `numbers` ("Question 3 of 8"), `percent`, `dots`, `ring`, `road` (milestones along a road), `gauge` (fuel-style gauge). Steps and dots draw a bar above 20 items, milestones a road with one marker above 12 |
| `count` | `interactive` (default: questions only) or `all` (every visible slide). Self-paced surveys always count questions |
| `position` | `top` (default) or `bottom` on phones |
| `on_screen` | also show the meter on the big screen (bottom centre, presenter pace) |
| `hide_countdown` | hide the meter while a quiz countdown runs |
| `next` | `ChainNext` | The [next presentation](#next-presentation-chains): `{presentation, title?, start?: ""\|"auto", delay?: 3–600 (auto only, default 10), allow_loop?}` |
| `sound` | `SoundSettings` | `{background?, events?, effects?}`: a background `Sound` that continues across slides, event sounds and their chosen effects; see [Sound](#sound) |
| `effects_off` | bool | Live sessions start with the slides' [visual effects](#slide-effects) turned off (`effects_on` turns them on) |
| `logo_style` | `LogoStyle` | optional [place and look of the logo](#logo-placement-settingslogo_style) (below) |
| `hide_start_on_phones` | bool | Phones show a plain waiting screen instead of the start screen ([participant frame `calm`](#start-pause-and-end-screens)) |
| `hide_end_on_phones` | bool | Phones show a plain thank-you instead of the end screen |

### Logo placement (`settings.logo_style`)

`LogoStyle`: `{position, size, opacity, plate, plate_opacity?}`; a missing object is the default look. Missing fields take their defaults; anything else is refused with `400 validation` and the field `settings.logo_style.*`. `slide.hide_logo` (bool) hides the logo on one slide.

| Field | Rules |
|---|---|
| `position` | `top_left`, `top_center`, `top_right`, `middle_left`, `middle_right`, `bottom_left`, `bottom_center` or `bottom_right` (default) on the big screen |
| `size` | `small`, `medium` (default) or `large` |
| `opacity` | the logo's opacity, 10–100 % (0 or missing is 100) |
| `plate` | colour of the box behind the logo: `surface` (the theme's, default), `white` or `black` |
| `plate_opacity` | the box's opacity, 0 (no box, left out of the JSON) to 100 % |

The big screen, previews and embeds use all of it and keep a band free for the logo so it never overlaps the join bar, the countdown, the progress meter or the screen controls ([USAGE](USAGE.md#logo-placement)). `PublicSettings` carries `logo_style` only when there is a logo; phones use its `opacity`, `plate` and `plate_opacity` for the logo in their top bar. "Remove white background" in the editor is done in the browser and uploads the result through `POST /api/v1/media` like any picture (the server checks it is a PNG, JPEG, GIF or WebP within `media.max_bytes`).


### Slide effects

A slide's `effect` is drawn by the web app itself on the big screen (behind the slide content), and on phones when `phones` is set:

| Field | Rules |
|---|---|
| `kind` | `confetti`, `fireworks`, `rain`, `snow`, `bubbles`, `earthquake` (the slide shakes), `lava`, `spotlights`, `sunshine`, `leaves`, `zoom_in`, `zoom_out`, `hearts`, `balloons`, `streamers`, `sparkles`, `emoji` (the slide's reaction emoji fall), `lightning` (a storm with soft flashes), `fog`, `petals`, `aurora`, `bokeh`, `sweep` (beams from the corners), `drumroll` (a calm build-up), `typewriter` (the title is typed out), `reveal` (the content slides in) or `heartbeat` (the title beats); an empty kind removes the effect |
| `when` | `start` (default: once when the slide opens), `loop` (while the slide is shown), `results` (once when the results are shown or the answer is revealed) or `close` (once when voting closes: locked, the countdown or the quiz time is over). `results` and `close` need a slide that takes answers; `earthquake`, `typewriter` and `reveal` cannot loop |
| `intensity` | `low`, `medium` (default) or `high` |
| `duration` | seconds of a one-off effect, 0 (the effect's own length) to 20, an `earthquake` at most 3; dropped for a loop |
| `phones` | also on participants' phones (presenter pace); shakes, zooms, the reveal and the title effects never play on phones |
| `palette` | `theme` (the theme's chart colours), `brand` (the presentation's primary and accent colours), `warm` or `cool`; absent: the effect's own colours. Only for `confetti`, `fireworks`, `bubbles`, `leaves`, `hearts`, `balloons`, `streamers`, `sparkles`, `petals`, `aurora`, `bokeh` and `sweep`; dropped for the others |
| `wind` | `left` or `right` (where the wind blows); absent: calm. Only for `rain`, `snow`, `leaves`, `petals` and `fog`; dropped for the others |

Unknown values are refused with `400 invalid` and the field (`slides[i].effect.kind`, …). The presenter turns effects off and on live with the `effects_off` and `effects_on` controls; `settings.effects_off` is the default of a new session. With reduced motion a particle effect is a still picture and a shake, zoom, reveal or title effect is not shown; fireworks never burst more than three times a second and lightning strikes at most once a second. The presenter plays an effect on demand with the `effect_play` control.

### Sound

A `Sound` is `{src, target?, volume?, loop?, fade_in?, fade_out?, title?, transcript?, start?}`:

| Field | Rules |
|---|---|
| `src` | `/media/<id>` of an uploaded audio file, `builtin:<name>` with `name` one of `applause`, `chime`, `drumroll`, `fail`, `gong`, `pop`, `success`, `tick`, `whoosh`, or `library:<id>` with an id of the [sound library](#sound-library) (both synthesised by the web app). Any other address, including third-party URLs, → `400 invalid` |
| `target` | `screen` (default), `phones` or `both` |
| `volume` | 1–100, default 80 (relative to the device's own volume control) |
| `loop` | repeat while shown (tracks; always false for `slide.sound.open`) |
| `fade_in`, `fade_out` | milliseconds, 0–10000 |
| `title` | ≤ 300 characters, names the sound in the controls |
| `transcript` | ≤ 5000 characters (multi-line), the text of spoken audio, shown next to the sound controls |
| `start` | only on `slide.sound.open` and `slide.sound.track`: `{at, offset?}` starts the sound `offset` seconds (−600 to 600, rounded to 0.1) after `at`: `slide` (the slide opens; the default, so `{at: "slide"}` without an offset is dropped), `countdown_end` (the slide's countdown or quiz time limit reaches zero; needs one) or `reveal` (needs a quiz question or a number/slider with `correct_value`). A negative offset is only allowed with `countdown_end`. A `start` on the background track, an unknown anchor, a missing countdown or reveal, or an offset out of range → `400 invalid` with the field (`slides[0].sound.open.start.offset`) |

`SoundSettings.events` maps an event to where it plays; leaving an event out (or `"off"`) turns it off:

| Event | Targets | Plays |
|---|---|---|
| `countdown` | `screen`, `phones`, `both` | a tick in each of the last 5 seconds of a quiz countdown or a running slide [countdown](#countdowns) (on a self-paced phone, the participant's own) |
| `time_up` | `screen`, `phones`, `both` | a gong when the countdown reaches zero |
| `reveal` | `screen`, `phones`, `both` | the big screen plays *success* when a quiz or target is revealed; a phone plays *success*, *fail* or *chime* for its own correct, wrong or partly correct answer |
| `leaderboard` | `screen`, `phones`, `both` | a drumroll when a leaderboard slide opens |
| `qa_question` | `console` | a chime on the presenter console when a new question arrives |
| `answer` | `phones` | a soft pop when the phone's own answer is received |
| `reaction` | `screen` | a pop for reactions, at most one per 1.5 seconds |

`SoundSettings.effects` optionally maps an event to the source it plays instead of the default (`{"reveal": "library:fanfare"}`), with the same `src` rules as a `Sound`; an unknown event or source → `400 invalid`, an empty value is dropped. A phone plays a chosen `reveal` sound only for a right answer.

`SoundSettings.offsets` optionally moves an event's sound by seconds (−600 to 600, rounded to 0.1; 0 is dropped): `time_up` relative to the countdown's end (negative plays before it, `{"time_up": -3}`), `reveal` after the reveal and `leaderboard` after the leaderboard slide opens (both ≥ 0). Other events → `400 invalid`. Phones get the offsets of the events that play on phones.

Devices schedule start times on the server clock (`server_time` in every frame). Presenter and screen frames carry `state.slide_at` and `state.reveal_at`, the participant frame `slide_at` and `reveal_at` (server Unix ms; `reveal_at` only once revealed, 0 when the reveal time is unknown, for example on re-entering an answered quiz). A quiz revealed at its deadline counts from the deadline.

#### Sound library

The library ids are stable and never reused (`internal/model/sound.go` and `web/src/lib/soundlib/index.ts` list them; a test keeps both in step). Effects: `alarm`, `applause`, `bell`, `birds`, `boing`, `buzzer`, `cheer`, `chime`, `click`, `coin`, `correct`, `countdown`, `cymbal`, `ding`, `drumroll`, `fanfare`, `gameshow`, `gong`, `harp`, `heartbeat`, `levelup`, `notification`, `pageturn`, `pop`, `rain`, `riser`, `sadtrombone`, `shutter`, `sparkle`, `sting`, `tada`, `thunder`, `ticktock`, `typing`, `waves`, `whistle`, `whoosh`, `wrong`, `wind`, `fire`, `stream`, `breakchime`, `backtowork`, `singingbowl`, `kitchentimer`, `kettle`, `doorbell`, `dice`, `powerdown`, `blip`, `swipe`, `rewind`, `drop`. Music loops: `calm`, `chiptune`, `cinematic`, `energetic`, `festive`, `focus`, `folk`, `lofi`, `lounge`, `playful`, `sunny`, `tension`, `thinking`, `coffeebreak`, `meditation`.

#### Organisation sounds

| Method & path | Permission | Description |
|---|---|---|
| `GET /api/v1/sounds/org` | `media.upload` | `{sounds: [{id, title, kind, added_by, added_by_name, created_at, mime, size, mine, can_remove}], can_share, kinds}`, newest first. Use `/media/<id>` as the `src`. |
| `POST /api/v1/sounds/org` | `media.upload` + `template.publish` | `{id, title, kind}`: share one of your uploaded audio files (admins: any) as `effect` or `music` with a title (one line, ≤ 200 characters) → `201`. `404` for other people's or non-audio media, `409 conflict` when shared already, `409 limit` at 500 sounds, `403 forbidden` without `template.publish` (audited as `access.denied`). Audited as `sound.share`. |
| `DELETE /api/v1/sounds/org/{id}` | `template.manage`, or `template.publish` for your own | `204`; the upload stays. Other people's shares answer `404`. Audited as `sound.unshare`. |

The presenter frame carries everything; the participant frame only the background, slide sounds and events that play on phones. Cues are derived by each client from the frames it already receives (slide changes, `quiz`, `timer`, `state.revealed`, questions, reactions); there is no separate sound channel. Embed pages play sound only with `?sound=1` in the embed link.

`TeamSettings`: `{enabled, assign, scoring, teams: [{id, name, color}]}`.

| Field | Rules |
|---|---|
| `enabled` | team play on. When on, 2–12 teams are required; a disabled configuration is kept and may have fewer. |
| `assign` | `choose` (default: participants pick with `POST /live/{code}/team`) or `auto` (put in the smallest team on joining) |
| `scoring` | `average` (default: the members' average quiz points, rounded) or `sum` |
| `teams[].id` | `[A-Za-z0-9_-]{1,32}`, generated if empty, unique |
| `teams[].name` | required, ≤ 40 characters, unique ignoring case and width |
| `teams[].color` | `#RRGGBB`, upper-cased; empty picks a default colour with ≥ 3:1 contrast |

Teams lock when the quiz starts: a quiz slide is open in a running session, or any quiz slide has answers in its current round.

### Slide

| Field | Applies to | Rules |
|---|---|---|
| `id` | all | `[A-Za-z0-9_-]{1,32}`, generated if empty, unique |
| `type` | all | `multiple_choice`, `image_choice`, `yes_no`, `word_cloud`, `open_text`, `fill_blanks`, `scale`, `nps`, `ranking`, `points`, `number`, `slider`, `matrix`, `categorize`, `pin`, `form`, `quadrant_notes`, `prediction`, `before_after`, `best_worst`, `pairwise`, `crossword`, `bingo`, `word_search`, `jigsaw`, `sudoku`, `nonogram`, `quiz`, `leaderboard`, `qa`, `content`, `start`, `pause`, `end` |
| `title` | all | required for interactive types, ≤ 300 characters; may be empty on `start`, `pause` and `end` slides (the screens show a default in the audience language) |
| `agenda` | start | up to 12 items, each one line; empty items are dropped |
| `break_minutes` | pause | 1–240 (default 10) |
| `break_sound` | pause | a [sound](#sound) source (`library:<id>` or `/media/<id>`), played on the big screen when the break ends |
| `feedback_url` | end | absolute `http`/`https` link with a host, no user name or password, no spaces, `<`, `>` or `"`, ≤ 500 characters (`400 invalid` otherwise) |
| `contact` | end | ≤ 500 characters, multi-line |
| `show_summary` | end | show the number of participants and, when the deck has a quiz, the top three |
| `body` | all | ≤ 4000 characters, multi-line |
| `image` | all | media ref or a [picture library reference](#picture-library-references) |
| `background` | all | the slide's own background: a `bg:` reference, a media ref (`/media/<id>`, `/static/<path>`, `https://` URL) or `none` (the theme without a picture even when the presentation has a background); empty uses `settings.background`. Phones and the big screen receive it in `slide.background` |
| `background_fx` | all | the [transform](#picture-transforms) of the slide's own `background`; dropped without one or with `none` |
| `image_fx` | all but pin slides, pin quizzes and jigsaws | the [transform](#picture-transforms) of `image` (no `overlay`); dropped without a picture |
| `image_alt` | all | text alternative of `image`, one line ≤ 300 characters; empty marks the picture as decorative; dropped when there is no `image` |
| `notes` | all | speaker notes (presenter only), ≤ 8000 characters |
| `options` | multiple choice (1–30), image choice (2–12), quiz (2–8), ranking (2–20), scale statements (1–20), points (2–20), matrix items (1–20) | `[{id, label, image?, alt?}]` (`image`: media ref or library reference); image choice needs `image` and `alt` (≤ 300 characters) on every option, `label` is optional |
| `multi_select`, `max_choices` | multiple choice, image choice | `max_choices` defaults to the option count |
| `correct`, `time_limit`, `points` | quiz | choice and true/false: exactly 1 correct option ID; 5–300 s (default 20; graded free text 5–900 s, default 60); 10–10000 points (default 1000) |
| `quiz_kind` | quiz | empty (choice), `true_false`, `type_answer`, `order`, `number`, `match`, `categorize`, `graded`, `pin` |
| `explanation` | quiz | ≤ 1000 characters, shown after the reveal |
| `accepted`, `fuzzy` | quiz `type_answer` (1–20 required), `graded` (0–20) | accepted answers, each ≤ 200 characters, matched ignoring case, accents and punctuation; `fuzzy` also accepts small typos |
| `partial_credit` | quiz `order`, `match`, `pin` | points for partly correct answers (pin: full points at the edge of the nearest area, linearly fewer down to 0 at 0.25 of the image away) |
| `image`, `image_alt`, `areas` | quiz `pin` | `image` required; `image_alt` required, ≤ 300 characters; 1–10 `areas` `{shape, x, y, w, h}`: `shape` `circle` (default; an ellipse filling the `w` × `h` box) or `rect`, centre `x`, `y` and full width `w` and height `h` as shares of the image (0–1 from the top left, rounded to 4 decimals), `w` and `h` 0.01–1, wholly inside the image. A pin inside any area (edges included) is correct. `areas` are left out of `PublicSlide` until the reveal |
| `options[].match` | quiz `match` (2–8 pairs: the right-hand text, distinct), quiz `categorize` (2–20 items: the correct category id) | |
| `categories` | `categorize`, quiz `categorize` | 2–6 `{id, label}` |
| `min_value`, `max_value`, `step`, `unit`, `correct_value`, `tolerance` | quiz `number` | as for number; `correct_value` required; optional `tolerance` ≥ 0 |
| `dont_know` | yes/no | adds the `unsure` option; options are fixed to `yes`, `no` (and `unsure`) with editable labels, defaulting to the presentation's language |
| `min_label`, `max_label` | nps | end labels, default to the presentation's language |
| `cloze` | fill in the blanks | ≤ 4000 characters with 1–10 blanks, each three or more underscores (`___`); `max_length` 1–100 per blank (default 40) |
| `cloud_layout` | word cloud, fill in the blanks | `horizontal`, `mixed` (default; stored empty) or `vertical` |
| `shuffle` | multiple choice, image choice, choice quiz | shuffle the options per participant on the phone (answers keep the canonical ids) |
| `scale_min`, `scale_max`, `min_label`, `max_label` | scale | min 0 or 1, max 2–10 (default 1–5) |
| `max_entries`, `max_length` | word cloud (1–10 / 1–50, defaults 3 / 25), open text (1–10 / 1–1000, defaults 3 / 280) | |
| `chart` | multiple choice, image choice | `bars` (default), `columns`, `donut`, `pie`, `dots`; image choice only `bars` or `columns` |
| `budget` | points | 10–1000 (default 100), clamped |
| `min_value`, `max_value`, `step`, `unit`, `correct_value` | number | finite, \|v\| ≤ 10¹²; `min_value` < `max_value` (default 0–100); `step` > 0 and ≤ the range (default 1), at most 10⁷ steps; `unit` ≤ 32 characters; optional `correct_value` within the range |
| `min_value`, `max_value`, `step`, `unit`, `min_label`, `max_label`, `correct_value`, `tolerance` | slider | as for number; `correct_value` is the hidden target; `tolerance` 0..range (default 5 % of the range, only kept with a slider) |
| `video` | any | `{kind, src, host?, title?, captions?, captions_lang?, on_phones?}`, see below |
| `sound` | any | `{open?, track?, silence?}`: a `Sound` played once when the slide opens, a soundtrack that replaces the background track on this slide, or no background track on this slide; see [Sound](#sound) |
| `effect` | any | `{kind, when?, intensity?, duration?, phones?}`: a visual effect, see [Slide effects](#slide-effects) |
| `x_label`, `y_label`, `quadrants` | matrix | axis labels; `quadrants` is empty or exactly 4 labels: top left, top right, bottom left, bottom right |
| `preset`, `x_min_label`, `x_max_label`, `y_min_label`, `y_max_label`, `steps` | matrix (two-axis positioning) | `preset`: empty (custom) or one of `effort_impact`, `likelihood_consequence`, `urgency_importance`, `interest_influence`, `confidence_impact`, `readiness_criticality`, `feasibility_desirability`, `knowledge_confidence`, `value_risk`, `detection_impact`; empty axis names and end labels are filled from the preset in the presentation's language. End labels ≤ 300 characters. `steps` 0 (continuous) or 2–11. Items with an `image` need `alt` |
| `preset`, `categories`, `max_entries`, `max_length` | quadrant_notes | `preset` empty, `swot`, `start_stop` or `four_ls`; exactly 4 `categories` (`{id, label}`; filled from the preset when empty, ids `a1`–`a4`); notes per person 1–20 (default 5), note length 1–280 (default 140) |
| `format`, `options`, `correct`, `min_value`, `max_value`, `step`, `unit`, `correct_value`, `tolerance`, `explanation`, `max_entries`, `max_length` | prediction | `format` `choice` (2–30 options, exactly one `correct`) or `number` (as for a slider, `correct_value` required); `explanation` ≤ 1000; reflections per person 1–3 (default 1), length 1–1000 (default 280) |
| `format`, `scale_min`, `scale_max`, `min_label`, `max_label`, `options`, `correct` | before_after | `format` `scale` (as for scale, default 1–5), `confidence` (1–5 with confidence end labels) or `choice` (2–30 options, at most one `correct`) |
| `options`, `set_size`, `rounds`, `min_label`, `max_label` | best_worst | 3–20 items; `set_size` 3–min(items, 8) (default: all items up to 6, else 4); `rounds` 1–15 (default ⌈2 × items / set_size⌉, 1 when every round shows all items); `max_label` / `min_label` name *best* and *worst* (defaults in the presentation's language). Items with an `image` need `alt` |
| `options`, `rounds` | pairwise | 3–20 items; `rounds` 1–min(pairs, 40) (default min(pairs, 10)). Items with an `image` need `alt` |
| `options`, `fuzzy`, `solve_share` | crossword | 2–30 clues: `label` is the clue (≤ 200 characters), `match` the answer: 2–20 letters in any alphabet (å, ä, ö, æ, ø, …); spaces, hyphens and apostrophes are allowed and left out of the grid, anything else → `400`. `fuzzy` also accepts answers with missing accents or a small typo. `solve_share` 0–100: a word appears on the big screen when that percentage of the players solved it (0, the default: the first correct answer). The server lays out the grid (`crossword`, read-only: `{width, height, entries:[{id, number, down, row, col, length, answer}]}`); the layout is deterministic, interlocks words where it can and places words that cannot cross any other apart, at most 60 × 60 squares |
| `options`, `grid_size`, `backwards`, `solve_share`, `pool_from` | word_search | 1–20 words in `options` (`label`: letters in any alphabet, at least 2; spaces, hyphens and apostrophes left out; unique), or none with `pool_from`; `grid_size` 6–16 (default the larger of 10 and the longest word); `backwards` also places words backwards. The server generates the grid (`word_grid`, read-only: `{size, rows, words:[{id, row, col, row2, col2}]}`): words across, down and diagonally, each readable once where possible, filler letters from the presentation language's alphabet, deterministic for the same input. Words that do not fit → `400` naming the word. `pool_from` as for bingo: the most common one-word answers that fit (at most 12, topped up with `options`) are frozen into a grid when the slide is first shown; words that do not fit are left out |
| `options`, `card_size`, `free_center`, `bingo_mode`, `bingo_win`, `pool_from` | bingo | `card_size` 3, 4 (default) or 5; `free_center` (odd sizes only); `bingo_mode` `classic` (default: the presenter calls terms) or `buzzword` (bingos accepted as claimed); `bingo_win` `line` (default: a row, column or diagonal) or `full`. Terms in `options` (labels ≤ 60 characters, unique ignoring case and accents, at most 75); without `pool_from` there must be enough for a card (`card_size²`, minus one with a free centre). `pool_from` names an earlier `word_cloud` or `open_text` slide: its most common visible answers become the terms (topped up with `options`) when the bingo slide is first shown, and stay frozen until a `reset` |
| `image`, `image_alt`, `jigsaw_size`, `rotation`, `solve_share` | jigsaw | `image` (required) is the picture, `image_alt` (required, ≤ 300 characters) its description; `jigsaw_size` 3–6 pieces per side (default 4); `rotation`: pieces start turned by quarter turns; `solve_share` as for the crossword (a piece shows on the big screen once that share has it in place). `options` and `pool_from` are dropped |
| `sudoku_size`, `difficulty`, `sudoku_seed`, `sudoku_givens`, `solve_share` | sudoku | `sudoku_size` 4, 6 or 9 (default 9; boxes 2×2, 2×3, 3×3). Either `sudoku_givens`, the presenter's own puzzle (n² cells row by row: `1`–`n` for a given, `0`, `.` or `_` for empty; spaces, line breaks, `,`, `|`, `-`, `+` ignored; stored as n² digits), which must have exactly one solution (else `400` saying why: wrong cell count, a digit twice in a named row, column or box, no solution, more than one solution), or a generated puzzle: `difficulty` `easy`, `medium` (default) or `hard` and `sudoku_seed` (a 32-bit number; default from the slide id), cleared when `sudoku_givens` is set. The server builds `sudoku` (read-only: `{size, box_rows, box_cols, puzzle, solution, givens, technique}`, `technique` one of `naked_singles`, `hidden_singles`, `pairs`, `search`) on every save; the same size, level and seed always give the same puzzle, with exactly one solution. `options` and `pool_from` are dropped |
| `nono_rows`, `nono_cols`, `nono_cells`, `nono_picture`, `nono_colors`, `nono_image`, `nono_check`, `solve_share` | nonogram | `nono_rows`, `nono_cols` 5–15 (default 10). `nono_cells` the picture, rows × cols cells row by row: `1`, `#` or `x` filled, `0`, `.` or `_` empty (spaces, line breaks and `\|` ignored; stored as `1`/`0`; at least one filled cell). Or `nono_picture`, a built-in picture (`heart`, `star`, `house`, `tree`, `cat`, `smiley`, `boat`, `snowflake`) that sets the size and cells when `nono_cells` is empty; cleared when the cells differ from it. `nono_colors` (optional) one `#rrggbb` per cell for the reveal (empty for empty cells); `nono_image` the media reference of the source image (never sent to phones). `nono_check` lets players ask for up to 3 error checks. The server builds `nonogram` (read-only: `{rows, cols, row_clues, col_clues, cells, colors, line_solvable, solutions, stuck}`) on every save: `line_solvable` when a line solver alone solves it, else `solutions` (1 unique, 2 more than one, 0 unknown after a bounded search) and `stuck`, the cell indexes line logic cannot decide. Not line-solvable pictures are accepted. `options` and `pool_from` are dropped |
| `points` | crossword, word_search, bingo, jigsaw, sudoku, nonogram | 0–10000 (default 0: no points). Finishers (accepted bingos) score on the leaderboard: with a `timer`, points × (1 − 0.5 × time taken / timer); without, 5 % less for each earlier finisher; never below half, fixed when the player finishes. Not sent to LTI gradebooks |
| `confidence` | quiz (choice, `true_false`), multiple choice, image choice, yes/no | ask for an optional 1–4 confidence rating with the answer |
| `options[].match_image`, `options[].match_alt` | quiz `match` | a picture as the right-hand side of a pair (`match_alt` ≤ 300 characters required with it); `match` may then be empty |
| `max_pins` | pin | 1–10 (default 1); the pin image is `image` (optional: without one, participants pin on a blank grid) |
| `merge_words` | bool | word cloud: merge similar words by default (the presenter can toggle it live) |
| `fields` | form | 1–30 `FormField`s (below) |
| `layout` | any | free-form hint for the UI (for example `cards` for open text) |
| `branching` | self-paced types (all interactive types except quiz) | skip logic, see below |
| `links` | any | At most 6 [links to other presentations](#links-between-presentations): `[{id, label?, presentation, slide?, title?, slide_title?}]`. `id` is generated when empty; `presentation` and `slide` are ids (the slide is optional: empty links to the start); `label` ≤ 80 characters (the button text, the target's title when empty); `title` and `slide_title` remember what the target was called, for broken links. Targets are not checked when saving or importing, only when a link is followed. Left out of embed screen frames |
| `hidden` | any | `true` skips the slide when presenting (see [Hidden slides](#hidden-slides)) |
| `timer` | every type except quiz | countdown in seconds, 10–1800, or 0/absent for none; out of range → `400`; dropped on quiz slides (see [Countdowns](#countdowns)) |
| `timer_start` | with `timer` | `manual` (default) or `auto`; anything else → `400` |
| `timer_end` | with `timer` | `lock` (default on questions) or `show`; dropped on content, leaderboard and Q&A slides; anything else → `400` |
| `timer_show` | with `timer` | `both` (default), `screen` or `phones`; anything else → `400` |
| `reaction_mode`, `reaction_set` | any | reactions on this slide: absent inherits the presentation's [set](#reaction-sets), `custom` uses `reaction_set` (1–8 emoji ids), `off` none; anything else → `400` |
| `source` | any | catalogue provenance `{item, version, index?, draw?}`: set by the server when slides are inserted or drawn from the [content catalogue](#content-catalogue), kept on save; `item` a valid id, `version` 1–10000, `index` 0–199 |

Prediction slides send `correct`, `correct_value`, `tolerance` and `explanation` only in the `reflect` phase. `PublicSlide.phase` (and `PresenterFrame.phase`) is the live phase of the current prediction (`predict`, `reflect`) or before/after (`before`, `after`) slide.

`PublicSlide` omits `notes` and `hidden`, and includes `correct` only after a quiz is revealed and `correct_value` (and a slider's `tolerance`) only after a number or slider slide is revealed. It includes `video` only when `video.on_phones` is true. It adds `round`.

Before a quiz is revealed, `PublicSlide` (and the big screen's slide) also leaves out `accepted`, `fuzzy`, `explanation`, `tolerance`, the `match` of every option and, for an order quiz, the correct order: the options come in a per-session shuffled order. A matching quiz instead lists its right-hand items in `right` (`[{id, label}]`, shuffled, with ids derived per session from a secret, so ids reveal nothing). After the reveal the slide is sent complete.

Puzzle slides: a crossword's `PublicSlide` (and the big screen's slide) leaves out the answers (`match` of every option, `answer` of every grid entry, `fuzzy`) until `puzzle_reveal`; its `revealed` is then true. A word search's `PublicSlide` has the letter grid in `word_grid` without `words` until the reveal (a pooled one with the frozen words as options). A jigsaw's `PublicSlide` has `image`, `image_alt`, `jigsaw_size` and `rotation`. A sudoku's `PublicSlide` has `sudoku` without `solution` until `puzzle_reveal` (and never `sudoku_givens`, `difficulty` or `sudoku_seed`). A nonogram's `PublicSlide` has `nonogram` with the clues only (`cells` and `colors` after `puzzle_reveal`; never `stuck`) and `nono_check`; `nono_cells`, `nono_picture`, `nono_colors` and `nono_image` are never sent to phones or the big screen. A puzzle with points has `puzzle_points`, the most a finisher can score. A bingo's `PublicSlide` carries the terms as played (a frozen answer pool as options with ids `pool-1`, `pool-2`, …) and `called`, the called term ids in order.

`video`:

| `kind` | `src` | Other fields |
|---|---|---|
| `file` | `/media/<id>` of an uploaded video | `captions`: `/media/<id>` of an uploaded WebVTT file; `captions_lang`: a language code such as `en` or `sv-SE` |
| `youtube` | the 11-character video id | played with `www.youtube-nocookie.com` |
| `vimeo` | the numeric video id | played with `player.vimeo.com` (`dnt=1`) |
| `peertube` | the video id or UUID (8–64 of `[A-Za-z0-9-]`) | `host`: the instance host name |

`title` (≤ 300 characters) names the player for screen readers; `on_phones` offers the video on participants' phones. Saving a presentation with an embed from a provider that is not enabled in [`media.video.embeds`](CONFIG.md#video) is refused with `400 invalid` (`slides[i].video`); embeds already stored in the presentation stay valid when an operator later disables a provider, but are not shown while it is off.

`FormField`: `{id, label, kind, required?, help?, options?, max_length?, min?, max?}`.

| `kind` | Value | Rules |
|---|---|---|
| `short_text` | string | `max_length` 1–500 (default 200) |
| `long_text` | string | `max_length` 1–2000 (default 1000), multi-line |
| `number` | number | optional `min` / `max` |
| `email` | string | valid address, ≤ 254 characters; never shown in live results, only exported |
| `single_choice` | option id (string, or an array with one id) | 2–20 `options` |
| `multi_choice` | array of option ids | 2–20 `options` |
| `checkbox` | boolean | a `required` checkbox must be `true` (consent) |
| `date` | `"YYYY-MM-DD"` | a real calendar date |
| `rating` | integer 1–5 | |

`label` is required (≤ 200), `help` ≤ 300 characters. Blank optional fields are dropped.

#### Skip logic (`branching`)

Used only when `settings.pace` is `audience`; ignored otherwise.

```json
"branching": {
  "rules": [ { "option": "pm", "goto": "@end" }, { "option": "ops", "goto": "ops_question" } ],
  "otherwise": "rate"
}
```

* `rules` (at most 20) are checked in order and the first match decides; `otherwise` applies when none matches or the slide was not answered. Empty `otherwise` means the next self-paced slide.
* `goto` / `otherwise` is a slide id or `"@end"` (end of survey). Targets must exist, be self-paced and come **after** the slide: only forward jumps are allowed, so paths cannot loop and always end. Invalid targets are rejected with `invalid` and the field path (for example `slides[0].branching.rules[1].goto`). While a session runs, a target that became invalid (a deleted or [hidden](#hidden-slides) slide) leads to the next visible self-paced slide.
* Conditions per slide type (other self-paced types may only set `otherwise`):

| Slide type | Condition fields | Matches when |
|---|---|---|
| `multiple_choice`, `image_choice` | `option` | the option is among the chosen ones |
| `scale` | `option` (statement; optional with one statement), `min` and/or `max` (whole numbers within the scale) | the statement's rating is within the bounds |
| `number`, `slider` | `min` and/or `max` (`min` ≤ `max`) | the answer is within the bounds |
| `form` | `field` plus: `option` (choice fields), `min`/`max` (number, rating), `value` `"true"`/`"false"` (checkbox; an unsent box is unchecked), `value` (text, e-mail, date: equal ignoring case) | the field's value matches |

Unknown options, statements or fields are rejected, so deleting them requires removing their rules (the editor does this automatically). Fields that do not apply to the slide type are cleared.

### Answer

| Slide type | Field | Example |
|---|---|---|
| `multiple_choice`, `image_choice`, `yes_no`, `quiz` (choice, `true_false`) | `choices` | `{"choices":["a"]}` (1..`max_choices` unique option IDs; yes/no uses `yes`, `no`, `unsure`; true/false `true`, `false`) |
| `nps` | `number` | `{"number":9}` (a whole number 0–10) |
| `fill_blanks` | `blanks` | `{"blanks":["tea","biscuits"]}` (one string per blank, in order, each ≤ `max_length`; at least one filled; profanity filter applies) |
| `categorize`, `quiz` (`categorize`) | `buckets` | `{"buckets":{"apple":"fruit"}}` (item id → category id; at least one item) |
| `quiz` (`type_answer`, `graded`) | `text` | `{"text":"Oslo"}` (≤ `max_length`; profanity filter applies) |
| `quiz` (`order`) | `order` | `{"order":["c","a","b"]}` (every item exactly once) |
| `quiz` (`number`) | `number` | as for `number` |
| `quiz` (`pin`) | `pins` | `{"pins":[{"x":0.42,"y":0.17}]}` (exactly one point, 0–1 relative to the image, origin top left, rounded to 4 decimals) |
| `quiz` (`match`) | `buckets` | `{"buckets":{"sweden":"<right id>"}}` (left option id → the id of a right-hand item from `PublicSlide.right`; each right-hand item at most once) |

`grade` and `elapsed_ms` (milliseconds from the start of a quiz question to the answer, used for catalogue statistics) are set by the server only (an answer sent with them has them removed). Participants see their own grade in `GET …/me` after the reveal.
| `ranking` | `order` | `{"order":["c","a","b"]}` (1..n unique IDs, best first) |
| `scale` | `scores` | `{"scores":{"s1":4,"s2":2}}` (at least one statement, values within the scale range) |
| `word_cloud` | `words` | `{"words":["fika","focus"]}` (≤ `max_entries`, each ≤ `max_length`; normalised to lower case; duplicates dropped) |
| `open_text` | `text` | `{"text":"More breaks please"}` (≤ `max_length`) |
| `points` | `points` | `{"points":{"a":60,"b":40}}` (whole points ≥ 0 per option; total between 1 and `budget`: spending less than the budget is allowed; zeros are dropped) |
| `number`, `slider` | `number` | `{"number":1840}` (within `min_value`..`max_value`, on the `step` grid counted from `min_value`; NaN/Inf rejected) |
| `matrix` | `positions` | `{"positions":{"a":{"x":2.5,"y":9}}}` (at least one item; `x` and `y` 0–10, rounded to 0.1 or, with `steps`, snapped to the nearest of the `steps` evenly spaced values; y grows upwards; the UI shows 0–100) |
| `quadrant_notes` | `area`, `text` | `{"area":"a1","text":"Strong team"}` (one note per request, up to `max_entries` per person; `area` one of the slide's `categories`; text cut to `max_length`, more than 4 × `max_length` + 64 characters refused; profanity filter and moderation as for open text) |
| `prediction` | `choices` or `number`, then `text` | Predict phase: `{"choices":["b"]}` (one option) or `{"number":42}` (as for a slider). After the reveal predictions get `409 locked`; reflections `{"text":"I guessed low"}` are accepted only in the `reflect` phase (as for open text, up to `max_entries`). Never both in one request |
| `before_after` | `number` or `choices` | `{"number":4}` (a whole number on the scale) or `{"choices":["b"]}`. The server stores it as `before` or `after` according to the live phase and merges it with the other phase; `GET …/me` returns `{"before":{"number":2},"after":{"number":4}}` (`choice` instead of `number` for the choice format). Clients must not send `before`/`after` themselves (`400`) |
| `best_worst` | `picks` | `{"picks":[{"best":"o2","worst":"o5"},…]}`: exactly `rounds` picks in schedule order; `best` ≠ `worst`, both from that round's set (see [Schedules](#bestworst-and-pairwise-schedules)) |
| `pairwise` | `pairs` | `{"pairs":[{"a":"o4","b":"o2","winner":"o4"},…]}`: exactly the participant's scheduled pairs (`rounds`, or all pairs if fewer), each once; `winner` is `a` or `b` |
| `crossword` | `clues` | `{"clues":{"o3":"Stockholm"}}`: clue id → typed answer (≤ 80 characters, at most one per clue); merged with the earlier answer (an empty string clears a clue). Matching ignores case, spaces and hyphens (and, with `fuzzy`, accents and small typos). The server sets `solved`, `start_at` and, once every clue is solved, `done_at`; after `puzzle_reveal` answers get `409 locked` |
| `word_search` | `finds` | `{"finds":[{"r":0,"c":2,"r2":4,"c2":6}]}`: 1–5 words at a time, each by the cells (0-based row `r`, column `c`) of its two end letters in either order, or typed: `{"word":"<word id>","r":3,"c":3}` with the cell of its first or last letter. The server keeps the finds whose straight line spells a word on the list (either way round) and drops the rest; the stored answer lists the found words in `finds` (with `word` and both ends) and `solved`, merged with earlier answers; `done_at` once all are found. After `puzzle_reveal`: `409 locked` |
| `bingo` | `marks`, `bingo` | `{"marks":["o2","o7"],"bingo":true}`: the marked term ids, all on the participant's own card (else `400`), replacing the earlier marks; `bingo: true` claims a win, which the server checks (a line or the full card, in classic bingo with only called terms). Free squares count as marked. A win is kept once accepted |
| `jigsaw` | `pieces`, `turns` | `{"pieces":[4,2,6,1,0,8,7,3,5],"turns":[1,0,0,2,0,0,3,0,0]}`: the whole arrangement, `pieces[slot]` the piece in each slot row by row (a permutation of 0…n²−1), `turns` (only with `rotation`, else `400`) its quarter turns clockwise, 0–3. The participant's starting arrangement is a seeded shuffle of the participant id and slide id (`model.JigsawStart`, mirrored by the web app). The server stores the arrangement, lists the slots whose piece is in place and upright in `solved` and sets `done_at` when all are, but only at least 200 ms per piece after the participant's first answer (`start_at`); a finished jigsaw keeps its time. After `puzzle_reveal`: `409 locked` |
| `sudoku` | `cells` | `{"cells":[5,3,0,0,7,…]}`: the whole grid, n² digits row by row (0 for empty), with every given unchanged (else `400`). Pencil marks stay on the phone. The server stores the grid, counts the right digits for the shared board and sets `done_at` when the grid equals the solution, but only at least 250 ms per empty cell after the participant's first answer. The receipt's (and `/me`'s) `answer` leaves out `solved`, so a phone never learns which digits are right before it is complete. After `puzzle_reveal`: `409 locked` |
| `nonogram` | `cells`, `check` | `{"cells":[1,2,0,…]}`: the whole grid, rows × cols states row by row (0 unknown, 1 filled, 2 marked empty). The server stores it, lists the picture's filled cells the player has filled in `solved` (for the shared board) and sets `done_at` when the filled cells give the clues (any picture that fits counts), but only at least 150 ms per filled cell of the picture after the participant's first answer. With `"check":true` (only when the slide has `nono_check`, else `400`; at most 3, else `400`) the answer carries `wrong_rows` and `wrong_cols`, the 0-based rows and columns that hold a mistake (a filled cell that should be empty or an X on a filled cell), and `checks`, the checks used; each check takes a fifth off the puzzle points. The receipt's (and `/me`'s) `answer` leaves out `solved`. After `puzzle_reveal`: `409 locked` |
| any slide with `confidence` | `confidence` | added to the answer: `{"choices":["y"],"confidence":3}`, 1–4 (3 and 4 count as confident); omitted or 0 means not rated |

#### Bingo cards

Every participant's card is a shuffle of the terms (the slide's `options`, or the frozen answer pool sent in the public slide), computed the same way by the server (`model.BingoCard` in `internal/model/puzzles.go`) and the web app (`bingoCard` in `web/src/lib/puzzles.ts`): seed the generator below with `participant + "\0" + slide id + "\0bingo"`, shuffle the term ids with Fisher–Yates from the end (`j = next() mod (i + 1)`), take the first `card_size²` (minus one with a free centre) row by row, leave the centre square (index `⌊n²/2⌋`) free when `free_center` is set and fill missing squares with free squares.

#### Best–worst and pairwise schedules

Every participant gets their own best–worst sets and pairwise pairs, computed the same way by the server (`internal/model/exercises.go`) and the web app (`web/src/lib/exercises.ts`), so a client (or the rehearsal simulator) can reproduce them from the participant id (`participant` in the join response) and the public slide:

1. **Seed.** `key = participant + "\0" + slide.id + "\0" + ("bw" | "pairs")`. FNV-1a over the Unicode code points: `h = 0x811c9dc5; for each code point c: h = (h ^ c) × 0x01000193 (mod 2³²)`.
2. **Generator** (mulberry32, 32-bit unsigned): `h += 0x6d2b79f5; t = h; t = (t ^ (t >> 15)) × (t | 1); t ^= t + (t ^ (t >> 7)) × (t | 61); return t ^ (t >> 14)`.
3. **Best–worst** (`k = min(set_size, items)`): for each of `rounds` rounds draw one number per option (in option order), stable-sort the option indexes by (times shown so far, drawn number) ascending with an insertion sort, and take the first `k`; the set lists them in that order.
4. **Pairwise**: list all pairs `(i, j)`, `i < j`, in index order and draw one number per pair. For each of `min(rounds, pairs)` rounds pick the unused pair with the lowest (times its two items were shown, 1 if it shares an item with the previous pair else 0, drawn number); then draw one more number and swap the sides when it is odd.

A test pins the result: with six items `o1`…`o6`, `set_size` 3, 4 rounds, slide id `slide1` and participant `abc` the sets are `[o2 o3 o5] [o1 o6 o4] [o4 o6 o1] [o5 o3 o2]`; with four items, 4 rounds and slide id `slide2` the pairs are `[o4 o2] [o3 o1] [o2 o1] [o3 o4]`. Answers that do not follow the participant's schedule are refused with `400 invalid`.
| `pin` | `pins` | `{"pins":[{"x":0.25,"y":0.4}]}` (1..`max_pins` points, 0–1 relative to the image, origin top left, rounded to 4 decimals) |
| `form` | `fields` | `{"fields":{"name":"Åsa","team":"r","langs":["go"],"ok":true,"age":42}}` (values by field id, see `FormField`; required fields must be filled; unknown ids and wrong value types are rejected) |

### Results

```json
{
  "slide_id": "…", "type": "multiple_choice", "round": 0, "respondents": 37,
  "options":    [ { "id": "a", "label": "Yes", "image": "", "alt": "", "count": 20, "percent": 54.1, "correct": false } ],
  "words":      [ { "text": "fika", "count": 12, "variants": [ { "text": "fika", "count": 10 }, { "text": "fikat", "count": 2 } ] } ],
  "entries":    [ { "id": "…", "body": "…", "status": "visible", "created_at": 0, "count": 3 } ],
  "statements": [ { "id": "s1", "label": "Content", "count": 30, "average": 4.2, "histogram": [0, 1, 3, 10, 16] } ],
  "ranking":    [ { "id": "a", "label": "Planning", "score": 3.4, "avg_position": 1.8, "count": 25 } ],
  "leaderboard": [ { "rank": 1, "nickname": "Swift Fox", "score": 2875, "avatar": "fox" } ],
  "points":     [ { "id": "a", "label": "Mobile app", "average": 46.7, "total": 1400, "count": 25 } ],
  "number":     { "count": 26, "mean": 2706.9, "median": 2625, "min": 1100, "max": 4000,
                  "bins": [ { "from": 1000, "to": 1500, "count": 2 } ], "correct": 1840,
                  "tolerance": 50, "mae": 412.5, "within": 15.4 },
  "matrix":     [ { "id": "a", "label": "Dark mode", "x": 3.4, "y": 7.1, "count": 24 } ],
  "pins":       [ { "x": 0.25, "y": 0.4 } ],
  "heat":       [ 0, 0, 3, "… 400 cells, 20 × 20, row by row from the top" ],
  "fields":     [ { "id": "team", "label": "Team", "kind": "single_choice", "count": 22,
                    "options": [ … ], "stats": { "min": 1, "max": 5, "average": 3.8 }, "texts": [ "…" ], "hidden": false } ],
  "moderated":  false,
  "merged":     true,
  "themes":     [ { "label": "climate", "keywords": ["goals"], "count": 3, "ids": ["…"] } ],
  "nps":        { "count": 24, "score": 4, "promoters": 8, "passives": 9, "detractors": 7, "average": 7.1,
                  "histogram": [0, 1, 0, 1, 1, 2, 2, 4, 5, 5, 3] },
  "blanks":     [ { "index": 0, "count": 21, "words": [ { "text": "tea", "count": 9 } ] } ],
  "sorted":     [ { "id": "apple", "label": "Apple", "count": 20, "counts": [18, 2], "match": "fruit", "right": 18 } ],
  "quiz":       { "kind": "match", "correct": 12, "partial": 5,
                  "answers": [ { "text": "oslo", "count": 14, "correct": true } ],
                  "items": [ { "id": "se", "label": "Sweden", "match": "Stockholm", "right": 17, "avg_position": 1.4 } ],
                  "pending": 3,
                  "grading": [ { "key": "a1b2c3d4e5f6", "text": "…", "grade": { "status": "partial", "points": 400, "comment": "…" }, "at": 0 } ] }
}
```

* `percent` is relative to `respondents`, so it can sum to more than 100 % for multi-select.
* `words`: at most 120, most frequent first. Hidden, pending and masked words are excluded. With `merged` (merge similar words on), similar spellings are counted together under the most frequent one; presenters also get `variants`.
* `themes` (open text, presenter views only): answers grouped by a shared keyword, largest first, at most 8; see [Smarter word clouds](USAGE.md#smarter-word-clouds-and-themes).
* `entries`: at most 300. Identical replies (open text, quadrant notes in the same `area`, reflections) are grouped: `count` is the number of different participants who gave the reply, `id`, `body` and `area` are those of the group's first reply and `created_at` is the time of its latest one; sorted by `count`, then `created_at`, newest first (see [Identical answers](USAGE.md#identical-answers) for what counts as identical). In presenter views a group also has one `status`: replies with the same text but another status form their own group. Participants see `visible` entries only, and `status` is omitted for them. Theme `ids` point at the groups.
* Ranking `score` is the average Borda points per response (n points for first place).
* Points: `average` is total points / respondents (people who gave an option nothing count as 0), sorted by total.
* Number: `bins` cover the observed answers. When they span ≤ 20 step values every value gets a bar (`from` = `to`); otherwise the range is cut into about √n "nice" bins (`[from, to)`, the last one including `to`). `correct` is present for presenters, and for participants only after the presenter's **reveal** (the screen shows it once `state.revealed` is true, as for quizzes). Leaving the slide hides it again.
* Image choice: like multiple choice; `label` falls back to the option's `alt` text when it has no caption.
* Slider: `number` as for a number guess, but `bins` cover the slider's whole range (one bar per step for up to 21 positions, otherwise 20 equal bins) so they line up with the slider. After the reveal, `correct` is the target, `tolerance` the allowed distance, `mae` the mean absolute error and `within` the percentage of answers within the tolerance.
* Matrix: average position per item, in option order, with the quartiles of each axis (`x_q1`, `x_q3`, `y_q1`, `y_q3`), `image` and `alt`; items nobody placed have `count` 0. `plane` holds the individual placements (`dots: [{item, x, y}]`, the newest 2000; `more` counts the rest) and `quadrants`: placements per quadrant (top left, top right, bottom left, bottom right; the middle line counts to the right and the top).
* Quadrant notes: `areas: [{id, label, count}]` in area order, and the notes in `entries` with their `area`.
* Prediction: `prediction: {format, phase, count, options?, number?, right?, reflections}`: the distribution of predictions as `options` (as for multiple choice) or `number` (as for a slider); `right` (correct, or within the tolerance) and the options' `correct` only in the `reflect` phase. Reflections are in `entries`.
* Before/after: `shift: {format, phase, before, after, paired, min_group, suppressed?, changed?, up?, same?, down?, mean_shift?, transitions?}`. `before`/`after` are `{count, counts, mean?, correct?}` (counts per scale value from `scale_min`, or per option). `paired` counts participants with both answers; with fewer than `min_group` the per-person fields are left out and `suppressed` is true. `transitions[i][j]` counts before value *i* → after value *j*; cells below `min_group` are `-1`.
* Best–worst: `best_worst: [{id, label, image?, alt?, shown, best, worst, score}]`, `score = (best − worst) / shown` from −1 to 1, sorted by score.
* Pairwise: `pairwise: [{id, label, image?, alt?, wins, comparisons, win_rate, strength}]`, sorted by `strength`: the Bradley–Terry strength (Hunter's MM algorithm over all comparisons, with one virtual win and loss per item against a strength-1 item) as a percentage of the sum over all items. `win_rate` is wins / comparisons in percent.
* Puzzles: `puzzle: {players, need, revealed, completed, parts, finishers, crossword?, card_size?, free_center?, mode?, win?, called?, word_grid?, size?, sudoku?, nonogram?}`. `parts` has one entry per clue or term: `{id, label, count, shown?, called?, value?}`: for a crossword or word search `count` is how many solved the clue or found the word, `shown` whether it is on the big screen (`count` ≥ `need`, or after the reveal) and `value` its answer when shown; `crossword` is the grid with only the shown answers filled in, and `word_grid` the word search grid with only the shown words in `words`. For a bingo `count` is how many marked the term and `called` whether it was called. For a jigsaw `parts` are the slots row by row (`id` "0" to n²−1), `count` how many players have the slot's piece in place and `shown` whether it is on the big screen; `size` is the pieces per side. For a sudoku `parts` are the empty cells (`id` the cell index, `label` "row,column"), `count` how many players have the right digit there, and `sudoku` the puzzle with the digits of the shown cells filled in and no `solution`. For a nonogram `parts` are the picture's filled cells (`id` the cell index, `label` "row,column"), `count` how many players filled it, and `nonogram` the clues with `cells` holding only the shown cells (`colors` after the reveal). `completed` counts finished crosswords or bingos, and `finishers` (`{name, avatar?, at, ms}`) lists them in order with the time since the slide opened (presenter pace) or since the participant's first answer (self-paced).
* Confidence (slides with `confidence`): `confidence: {rated, levels, options?, grid?}`: `levels` counts ratings 1–4, `options` the mean rating of those who chose each option, `grid` (`confident_right`, `confident_wrong`, `unsure_right`, `unsure_wrong`) on quizzes, sent with the correct answer (presenters always, the audience after the reveal).
* Pin: the most recent 1000 pins and a 20 × 20 density grid over all pins.
* Form: per field, `options` for choice, checkbox (`true`/`false`) and rating fields, `stats` for number and rating fields, `texts` (newest first, at most 50 per field and 300 per form) for text and date fields. E-mail fields only report `count` (`hidden: true`). With text moderation on, `moderated` is true: participants never receive free-text answers and the big screen hides them; presenters see them in the results page and export.
* Quiz scoring: `points × credit × (1 − 0.5 × elapsed / time_limit)`, where `credit` is 1 for a correct answer and 0 for a wrong one; order and matching quizzes with `partial_credit` give the share of right positions or pairs, sort-into-groups quizzes the share of items in the right group, and closest-number quizzes 1 within the `tolerance`, then linearly down to 0 at a quarter of the range beyond it. Graded free text: an answer matching `accepted` is scored like a correct answer; a manual grade sets the score to the grade's points. The leaderboard shows the top 10, and ties share a rank.
* Yes/No: `options` as for multiple choice. NPS: `nps.score` is the percentage of promoters (9–10) minus detractors (0–6), from −100 to 100; `histogram` counts answers 0–10.
* Fill in the blanks: `blanks` per blank, words grouped like word-cloud entries, at most 60 per blank. With text moderation on, participants and the big screen get `moderated: true` and no words.
* Categorise: `sorted` per item, `counts` aligned with the slide's `categories`. For a sort-into-groups quiz `match` (the correct category) and `right` are sent to presenters, and to the audience after the reveal.
* Quiz kinds other than choice and true/false send `quiz` instead of `options`. `correct` and `partial` (counts) appear for presenters and, after the reveal, for everyone. Type-the-answer: `answers` groups typed answers by their matching key (at most 30; `correct` after the reveal; with text moderation on the audience only gets the correct ones). Order: `items` with how many put each item in its place (`right`, after the reveal) and its `avg_position`; before the reveal they are sorted by label. Matching: `items` with `match` and `right` after the reveal. Closest number: `number` as for a number guess, with `correct` and `tolerance` after the reveal. Sort into groups: `sorted` (above). Graded free text: `pending` (answers without a grade) for everyone; presenters also get `answers` and `grading` (newest first, at most 500; `key` is a pseudonymous handle, not the participant id). Graded texts never reach participants or the big screen.
* With team play on, leaderboard results add `teams`: `[{rank, id, name, color, score, total, members}]` for every team (empty ones too), ranked by `score` (the rounded average or the sum, per `scoring`); ties share a rank and keep the configured team order. `members` counts everyone assigned to the team, including members who scored 0.


### Spread of the answers

Presenter views of the results (`presenter` frames, `GET /results`, `ResultsFor` in exports) carry `spread` for the types that have one; participant frames, embeds and shared results never do. Analytics questions (`/analytics`, comparisons) carry the same object computed over the group, absent when the question is suppressed.

```json
"spread": {
  "kind": "numeric", "n": 24, "min_group": 5, "lo": 1, "hi": 5, "lower": false,
  "items": [
    { "id": "s1", "label": "Content", "stats": { "n": 24, "min": 1, "q1": 3, "median": 4, "q3": 5, "max": 5, "mean": 3.8, "sd": 1.1 },
      "bins": [ { "from": 1, "to": 1, "count": 1 } ], "consensus": 0.71 },
    { "id": "s2", "label": "Venue", "suppressed": true }
  ]
}
```

* `kind` is `numeric` (scale, NPS, ranking positions with `lower: true`, points per option, number, slider, number quiz, and matrix items twice with `axis` `x` and `y`) or `choice` (multiple choice, yes/no, image choice, choice and true/false quizzes: per option `count`, `share`, `low` and `high` in percent, a 95 % Wilson score interval, and `agreement` (0–1) for single-choice questions).
* Quartiles interpolate linearly between the closest ranks; `sd` is the sample standard deviation and is left out below two answers. `bins` has one bin per whole value when the range has at most 21, otherwise ten bins of equal width over `lo`–`hi`; each bin's `count` is shown over its bar and in the table's *Answers per value* column. `consensus` (scale and NPS) is the Tastle–Wierman consensus.
* `suppressed` on the object: fewer than `min_group` respondents, no figures at all; on an item: fewer than `min_group` answered that item. `min_group` is the live breakdown minimum (`privacy.breakdown_min_group_size`, raised by `settings.breakdown_min_group`, at least 2) and in analytics `privacy.min_group_size`.

### QuestionView

```json
{ "id": "…", "body": "…", "nickname": "", "status": "visible|pending|hidden|answered", "votes": 3, "created_at": 0 }
```
