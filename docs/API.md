# Plenum HTTP API

This is the reference for the Plenum HTTP API. Everything here is taken from
the server source: `internal/server/routes.go` and the `handlers_*.go`
files, the live engine in `internal/live/room.go`, and the slide, theme and
deck schemas in `internal/slides/`. The Svelte web app uses exactly this API.
Anything the web UI can do, you can script.

## Contents

- [1. Conventions](#1-conventions)
  - [1.1 Base path and versioning](#11-base-path-and-versioning)
  - [1.2 Authentication modes](#12-authentication-modes)
  - [1.3 CSRF protection](#13-csrf-protection)
  - [1.4 Content types and request bodies](#14-content-types-and-request-bodies)
  - [1.5 Limits](#15-limits)
  - [1.6 Errors](#16-errors)
  - [1.7 Rate limiting](#17-rate-limiting)
  - [1.8 Roles and permissions (RBAC)](#18-roles-and-permissions-rbac)
  - [1.9 Common response headers](#19-common-response-headers)
  - [1.10 Common objects](#110-common-objects)
- [2. Health and monitoring](#2-health-and-monitoring)
- [3. Authentication](#3-authentication)
- [4. Presentations and slides](#4-presentations-and-slides)
  - [4.1 Slide configuration schema](#41-slide-configuration-schema)
  - [4.2 Presentation settings](#42-presentation-settings)
  - [4.3 Deck format (YAML/JSON import and export)](#43-deck-format-yamljson-import-and-export)
- [5. Templates and generators](#5-templates-and-generators)
- [6. Themes and assets](#6-themes-and-assets)
  - [6.1 Theme schema](#61-theme-schema)
- [7. Live sessions (presenter)](#7-live-sessions-presenter)
  - [7.1 Control actions](#71-control-actions)
  - [7.2 Server-Sent Events stream format](#72-server-sent-events-stream-format)
  - [7.3 Snapshot shapes](#73-snapshot-shapes)
  - [7.4 Results object](#74-results-object)
- [8. Audience (no login)](#8-audience-no-login)
  - [8.1 Answer payloads per slide type](#81-answer-payloads-per-slide-type)
- [9. Results and export](#9-results-and-export)
- [10. Administration](#10-administration)
- [11. End-to-end example with curl](#11-end-to-end-example-with-curl)

---

## 1. Conventions

### 1.1 Base path and versioning

- All JSON endpoints live under **`/api/v1`**. The exceptions are the
  health and metrics endpoints (`/healthz`, `/readyz`, `/metrics`).
- Any other path under `/api/` returns `404 {"error":"no such endpoint"}`.
  This includes a known path called with an unsupported method.
- Paths outside `/api/` serve the embedded single-page app. Unknown paths
  fall back to `index.html`, so client-side routes such as `/j/123456`
  still work when the page is reloaded.
- All timestamps are **Unix milliseconds** (`int64`).
- IDs are random 24-character lowercase hex strings. Built-in themes are the
  exception: their IDs are `builtin-<key>`.

### 1.2 Authentication modes

| Mode | Used by | How it works |
|------|---------|--------------|
| **Session cookie** | Presenters, admins, auditors (`/api/v1/...` except audience) | `POST /api/v1/auth/login` or the OIDC callback sets an `HttpOnly`, `SameSite=Lax` cookie. Its name is `auth.cookie_name` (default `plenum_session`). It has the `Secure` flag when HTTPS is configured. The session expires after `auth.session_ttl`, or after `auth.session_idle_ttl` without activity. |
| **Participant token** | Audience endpoints under `/api/v1/join/{code}` | `POST /api/v1/join/{code}` returns a random `token` and also sets it in the `plenum_p_<code>` cookie (`HttpOnly`, path `/api/v1/join/<code>`, 7 days). Send it as `Authorization: Bearer <token>`, or let the cookie do it. If both are present, the header wins. Tokens longer than 99 characters are ignored. |
| **Monitoring token** | `/metrics`, `/api/v1/admin/overview` | `Authorization: Bearer <monitoring.token>`. Without a valid token, these endpoints fall back to a cookie session with the `system:read` permission. |

A cookie session goes through these checks, in order, on every protected
endpoint:

1. **Login.** No valid session gives `401 {"code":"unauthenticated"}`.
2. **MFA.** The session must have passed MFA if the user has TOTP enabled
   or the user's role is in `auth.mfa.required_roles`. Otherwise the result
   is `401 {"code":"mfa_required"}`.
3. **CSRF.** See [1.3](#13-csrf-protection). Failure gives
   `403 {"code":"csrf"}`.
4. **Permission.** If the route needs one and the role lacks it, the result
   is `403 {"code":"forbidden"}`. The denial is written to the audit log.
5. **Per-user API rate limit.** Exceeding it gives `429`.

The MFA endpoints (`/auth/mfa/verify`, `/auth/mfa/setup`, `/auth/mfa/enable`)
and `/auth/logout` run steps 1 and 3 only. That way an MFA-pending session
can finish MFA.

Resources you do not own (presentations, sessions, themes, assets) return
**404** instead of 403, so their IDs are not revealed. The exception is a
caller whose role has the matching `*:all` permission.

### 1.3 CSRF protection

Plenum uses the synchronizer-token pattern on top of `SameSite=Lax`
cookies.

- Each login session has a random CSRF token. It is returned as `csrf` by
  `POST /api/v1/auth/login`, `GET /api/v1/auth/me`, the MFA endpoints and
  `POST /api/v1/auth/password`.
- Every **state-changing** request (anything other than `GET`, `HEAD` or
  `OPTIONS`) from a cookie session must send the token in the
  **`X-CSRF-Token`** header.
- `POST /api/v1/auth/password` starts a **new** session with a **new** CSRF
  token. Use the `csrf` from its response from then on.
- Audience endpoints use bearer tokens and are not CSRF-checked. Their JSON
  bodies must still have `Content-Type: application/json`, which forces a
  CORS preflight for cross-site requests.

### 1.4 Content types and request bodies

- JSON request bodies **must** be sent with `Content-Type: application/json`.
  Anything else gives `415`.
- JSON is decoded strictly:
  - **unknown fields are rejected** (`400 invalid request: json: unknown field "..."`);
  - trailing data after the JSON value is rejected;
  - bodies larger than `server.max_body_bytes` (default 1 MiB) give `413`.
- Three endpoints take other formats:

  | Endpoint | Body |
  |----------|------|
  | `POST /api/v1/presentations/import` | Raw YAML or JSON deck, up to 2 MiB. Any content type is accepted. |
  | `POST /api/v1/generate/pptx` | `multipart/form-data` |
  | `POST /api/v1/assets` | `multipart/form-data` |

- Responses are JSON (`application/json; charset=utf-8`,
  `Cache-Control: no-store`) unless noted otherwise. The exceptions are CSV
  and XLSX exports, YAML deck exports, assets, SSE streams and `/metrics`.
- Text input is cleaned on the server: leading and trailing whitespace is
  trimmed, runs of whitespace are collapsed, control and format characters
  are removed, and the text is truncated to the field's limit.

### 1.5 Limits

| Item | Limit | Source |
|------|-------|--------|
| JSON body | `server.max_body_bytes` (default 1 MiB) | config |
| Deck import | 2 MiB, max 300 slides | `slides.MaxDeckBytes`, `MaxDeckSlides` |
| Slides per presentation | 300 | `MaxDeckSlides` |
| Asset upload | `storage.max_upload_bytes` (default 8 MiB) | config |
| PPTX upload | 4 × `storage.max_upload_bytes`. ZIP limits: 2000 entries, 4 MiB per slide XML, 64 MiB total | `generate.go` |
| Presentation title | 200 characters | handler |
| Slide title | 300 characters. Description 2000. Notes and body 10000. | `types.go` |
| Open-ended answer, Q&A question | `live.max_text_length` (default 280) | config |
| Form field value | 4 × `live.max_text_length` | `results.go` |
| Word-cloud entry | 40 characters, at most `max_words` words | `results.go` |
| Nickname | 24 characters | `room.go` |
| Q&A questions per participant | 20 | `room.go` |
| Participants per session | `live.max_participants` (default 10000) | config |
| Concurrent SSE streams per IP | `live.max_streams_per_ip` (default 50) | config |
| Audit list page | default 200, max 5000 | `store/audit.go` |

### 1.6 Errors

Every error is JSON:

```json
{ "error": "human-readable message", "code": "machine_code" }
```

`code` is omitted for generic errors. These codes exist:

| Code | HTTP | Meaning |
|------|------|---------|
| `unauthenticated` | 401 | No valid login session |
| `mfa_required` | 401 | Login OK, but MFA verification or enrolment is still pending |
| `csrf` | 403 | Missing or invalid `X-CSRF-Token` |
| `forbidden` | 403 | Role lacks the required permission |
| `join_required` | 401 | Audience call without a valid participant token |
| `not_found` | 404 | Session or question not found. Also used for an unknown or ended join code. |
| `ended` | 410 | Session has ended |
| `already_answered` | 409 | Already answered this slide, or already upvoted this question |
| `limit` | 409 | Entry limit reached (word cloud and open-ended `max_entries`, or 20 questions per participant) |
| `locked` | 409 | Voting is closed for this slide |
| `not_active` | 409 | The slide is not the current one (presenter-paced mode) |
| `too_late` | 409 | Quiz time limit passed (1.5 s grace) |
| `not_interactive` | 409 | The slide does not take this input, upvotes are disabled, or reactions are disabled |
| `full` | 503 | `live.max_participants` reached |
| `bad_control` | 400 | Unknown control action or invalid argument |
| `invalid` | 400 | The answer payload failed validation (the message says why) |
| `error` | 500 | Unexpected live-engine error (the message is `internal error`) |

Other common statuses:

| Status | Message |
|--------|---------|
| `400` | `invalid request: …` (JSON decode error) |
| `413` | `request body too large` |
| `415` | `content-type must be application/json` |
| `429` | Rate limited (no `code`) |
| `500` | Internal error. Details go only to the server log. |

### 1.7 Rate limiting

The limits are token buckets, kept in memory per process. The rates come
from the `limits` config section. A value of `0` disables that limiter.

| Limiter | Rate | Burst | Key | Applies to |
|---------|------|-------|-----|------------|
| login | `limits.login_per_minute` (10) | same | client IP **and** normalised email | `POST /auth/login` |
| login | same bucket set | | `mfa:<user>` | `/auth/mfa/verify`, `/auth/mfa/enable` |
| login | same bucket set | | `pw:<user>` | `/auth/password` |
| login | same bucket set | | client IP | `GET /auth/oidc/login` |
| join | `limits.join_per_minute` (30) | same | client IP | `GET /join/{code}` (key `info:`), and `POST /join/{code}` for **new** participants only. Re-joins with a valid token are free. |
| stream | 4 × `join_per_minute` | 2 × `join_per_minute` | client IP | `GET /join/{code}/stream`, `GET /join/{code}/state` |
| submit | `limits.submit_per_minute` (120) | `submit/4 + 10` | participant **and** client IP (both must pass) | answer, questions, upvote, react, nickname |
| api | `limits.api_per_minute` (600) | `api/2 + 20` | user ID | every endpoint that requires login and MFA |
| code miss | `limits.code_misses_per_minute` (20) | same | client IP | every `/join/{code}…` route: each unknown or malformed code costs a token; when spent, **all** code lookups from that IP return `429` until refilled |

Separately, the number of open SSE streams per IP is capped at
`live.max_streams_per_ip`. Above the cap, the server returns
`429 too many open connections from your network`.

The client IP is the TCP peer address. `X-Forwarded-For` is used only when
the peer is in `server.trusted_proxies`. In that case the right-most
address that is not trusted is used.

When the bucket table is full (100 000 keys), new keys are refused: the
limiter fails closed.

### 1.8 Roles and permissions (RBAC)

From `internal/auth/rbac.go`:

| Permission | Meaning | admin | presenter | auditor |
|------------|---------|:-----:|:---------:|:-------:|
| `presentation:own` | Create, edit and run your own presentations | ✔ | ✔ | |
| `presentation:all` | Manage anyone's presentations and sessions | ✔ | | |
| `theme:own` | Create your own themes | ✔ | ✔ | |
| `theme:shared` | Manage instance-wide (shared) themes | ✔ | | |
| `user:manage` | Create, update and delete users, reset MFA | ✔ | | |
| `audit:read` | Read and verify the audit trail | ✔ | | ✔ |
| `system:read` | Overview and metrics | ✔ | | ✔ |
| `results:all` | Read the results of any session | ✔ | | ✔ |

In the endpoint tables below, **Perm** is the permission the route requires.
`login` means any logged-in user who has passed MFA. `—` means public.

### 1.9 Common response headers

Every response carries `X-Request-ID` and these security headers:

- `Content-Security-Policy` (`default-src 'self'` and related directives)
- `X-Content-Type-Options: nosniff`
- `X-Frame-Options: SAMEORIGIN`
- `Referrer-Policy: strict-origin-when-cross-origin`
- `Permissions-Policy`
- `Cross-Origin-Opener-Policy: same-origin`
- `Cross-Origin-Resource-Policy: same-origin`

`Strict-Transport-Security` is added when secure cookies are in effect.

### 1.10 Common objects

**User**

```json
{ "id": "…", "email": "ada@example.org", "name": "Ada", "role": "presenter",
  "mfa_enabled": false, "oidc_issuer": "https://idp…", "disabled": false,
  "locked_until": 0, "created_at": 0, "updated_at": 0, "last_login_at": 0 }
```

Password hashes, TOTP secrets, recovery codes and the OIDC subject are never
serialised. `oidc_issuer` and `locked_until` are omitted when empty.

**Presentation**

```json
{ "id": "…", "owner_id": "…", "owner_email": "…", "title": "Team retro",
  "theme_id": "builtin-aurora", "settings": { }, "created_at": 0,
  "updated_at": 0, "slide_count": 7, "slides": [ /* Slide, single-presentation responses only */ ] }
```

**Slide**

```json
{ "id": "…", "presentation_id": "…", "position": 0, "type": "multiple_choice",
  "config": { /* see 4.1 */ }, "created_at": 0, "updated_at": 0 }
```

**LiveSession**

```json
{ "id": "…", "presentation_id": "…", "owner_id": "…", "code": "482913",
  "status": "active", "state": { /* State, see 7.3 */ }, "started_at": 0,
  "ended_at": 0, "participants": 0, "title": "Team retro" }
```

`status` is `active` or `ended`.

**Question** (Q&A)

```json
{ "id": "…", "session_id": "…", "slide_id": "…", "text": "…",
  "status": "pending", "upvotes": 3, "created_at": 0, "answered_at": 0 }
```

`status` is one of `pending`, `approved`, `answered` or `hidden`.

---

## 2. Health and monitoring

| Method & path | Perm | Description |
|---------------|------|-------------|
| `GET /healthz` | — | Liveness. Always `200 {"status":"ok"}`. |
| `GET /readyz` | — | Readiness (see below). |
| `GET /metrics` | monitoring token or `system:read` | Prometheus text format. Returns `404 metrics disabled` when `monitoring.metrics_enabled` is false. |
| `GET /api/v1/info` | — | Public instance info for the web app (see below). |
| `GET /api/v1/admin/overview` | monitoring token or `system:read` | JSON system overview (see below). |

### `GET /readyz`

`/readyz` pings the database with a 2-second timeout.

- When ready it returns `200`:

  ```json
  {"status":"ready","checks":{"database":"ok"}}
  ```

- When not ready it returns `503`:

  ```json
  {"status":"not ready","checks":{"database":"unavailable"}}
  ```

  During shutdown, `checks` also contains `"server":"shutting down"`.

### `GET /api/v1/info`

```json
{
  "product_name": "Plenum", "primary_color": "#5B3DF5", "accent_color": "#FF5C8A",
  "logo_url": "", "join_host": "plenum.example.org", "support_url": "", "footer_text": "",
  "local_login": true, "oidc": false, "oidc_name": "Single sign-on",
  "languages": ["en","sv","nb","da","fi"], "version": "…", "code_length": 6, "max_text": 280
}
```

`join_host` is chosen from the first of these that is set:
`branding.join_host`, the host of `server.public_url`, or the request
`Host`.

### `GET /metrics`

`/metrics` exposes these metrics:

| Metric | Type | Labels / meaning |
|--------|------|------------------|
| `plenum_http_requests_total` | counter | `method`, `route` (mux pattern, `api_unmatched` or `static`), `code` |
| `plenum_http_request_duration_seconds` | histogram | `route`. Buckets 5 ms to 5 s. |
| `plenum_live_rooms` | gauge | Live sessions loaded in memory |
| `plenum_live_participants` | gauge | Participants in loaded sessions |
| `plenum_live_subscribers` | gauge | Open live streams (rooms' subscribers) |
| `plenum_live_streams` | gauge | Open streams counted per IP |
| `plenum_votes_total` | counter | Accepted answers |
| `plenum_joins_total` | counter | Audience joins |
| `plenum_questions_total` | counter | Q&A questions asked |
| `plenum_broadcasts_total` | counter | Snapshot broadcasts |
| `plenum_dropped_messages_total` | counter | Snapshots dropped for slow clients |
| `plenum_db_flushed_writes_total` | counter | Batched response writes |
| `plenum_db_flush_errors_total` | counter | Failed response writes |
| `plenum_goroutines` | gauge | Goroutines |
| `plenum_heap_alloc_bytes` | gauge | Heap bytes allocated |
| `plenum_uptime_seconds` | gauge | Process uptime |

```sh
curl -H "Authorization: Bearer $PLENUM_MONITORING_TOKEN" https://plenum.example.org/metrics
```

### `GET /api/v1/admin/overview`

```json
{
  "version":   {"version":"…","commit":"…","date":"…"},
  "uptime_sec": 3600,
  "database":  {"driver":"postgres","ok":true,"schema":5,"latest_schema":5},
  "counts":    {"users":12,"presentations":40,"responses":5321,"login_sessions":3},
  "live":      {"rooms":[{"id":"…","code":"482913","title":"…","participants":120,
                 "subscribers":118,"slide_index":2,"slides":9,"started_at":0}],
                "streams":118,"votes":4200,"joins":130,"questions":12,
                "broadcasts":9000,"dropped":0,"flush_errors":0},
  "runtime":   {"goroutines":250,"heap_alloc":0,"heap_sys":0,"gc_cycles":10,
                "go_version":"go1.x","num_cpu":4},
  "hardening": {"platform":"linux/amd64","enabled":true,"privilege_drop":"disabled",
                "no_new_privs":"applied","capabilities":"…","landlock":{"abi":5,"…":"…"},
                "seccomp":"…"}
}
```

`hardening` reports what the sandbox actually applied at start-up. Each
step's value is either its result, `"disabled"`, or `"failed: <reason>"`.

---

## 3. Authentication

All paths are under `/api/v1/auth`.

| Method & path | Perm | Body | Response |
|---------------|------|------|----------|
| `POST /login` | — | `{"email","password"}` | `200 Me` + session cookie |
| `POST /logout` | login (MFA not required) + CSRF | — | `{"ok":true}`, clears the cookie |
| `GET /me` | session cookie | — | `200 Me`, or `401 unauthenticated` |
| `POST /mfa/verify` | login (MFA not required) + CSRF | `{"code"}` or `{"recovery_code"}` | `200 Me` |
| `POST /mfa/setup` | login (MFA not required) + CSRF | — | `{"secret","uri"}` |
| `POST /mfa/enable` | login (MFA not required) + CSRF | `{"code"}` | `{"recovery_codes":[…],"me":Me}` |
| `POST /mfa/disable` | login + CSRF | `{"password","code"}` | `200 Me` |
| `POST /password` | login + CSRF | `{"current","new"}` | `200 Me` (new session and CSRF token) |
| `GET /oidc/login` | — | — | `302` to the identity provider |
| `GET /oidc/callback` | — | IdP query params | `302 /app` or `302 /login?error=sso` |

The **Me** object:

```json
{
  "user": { /* User */ },
  "permissions": ["presentation:own", "theme:own"],
  "csrf": "…",
  "mfa_required": false,
  "mfa_enrollment_required": false
}
```

The two MFA flags work like this:

- `mfa_required` is true when the user has TOTP enabled and the session has
  not been verified yet. Call `/mfa/verify`.
- `mfa_enrollment_required` is true when the user's role is in
  `auth.mfa.required_roles` but TOTP is not set up yet. Call `/mfa/setup`,
  then `/mfa/enable`.

Until the pending step is done, every protected endpoint returns
`401 mfa_required`.

### `POST /login`

- Returns `403` when `auth.local_login` is false.
- Returns `429` when rate-limited (per IP and per account).
- Returns `400 invalid credentials` if the email is over 255 bytes or the
  password over 1024 bytes.
- Any wrong email, wrong password, disabled account or locked account gives
  the same `401 invalid email or password`. The response never reveals
  whether the account exists.
- After `auth.lockout_threshold` consecutive failures, the account is locked
  for `auth.lockout_duration`.
- Failures, successes and lockouts are audited (`auth.login`,
  `auth.lockout`).

### MFA (TOTP)

TOTP uses SHA-1, 6 digits and a 30-second period, with ±1 step of clock
drift allowed. A code can be used only once: a replayed step is rejected.

- **`/mfa/setup`** creates a new secret and stores it encrypted (AES-256-GCM
  with the `auth.mfa.encryption_key`). It returns `{"secret":"BASE32…","uri":"otpauth://totp/…"}`
  for QR display. Returns `409` if MFA is already enabled.
- **`/mfa/enable`** confirms the first code. It returns
  `auth.mfa.recovery_codes` one-time recovery codes (shown once) and marks
  the session as MFA-passed.
  - `409 start MFA setup first` if `/mfa/setup` was not called.
  - `401` for a wrong code.
- **`/mfa/verify`** takes either `code` or `recovery_code`. A used recovery
  code is consumed.
  - `400` if MFA is not enabled.
  - `401 invalid code`.
- **`/mfa/disable`** needs the password and a current code.
  - `403 MFA is mandatory for your role` when the role is in
    `required_roles`.
  - `401 invalid password or code`.

An administrator can reset a user's MFA with
`POST /api/v1/admin/users/{id}/reset-mfa` or `plenum user reset-mfa`.

### `POST /password`

- `current` is not checked for accounts without a local password (SSO-only
  users).
- The new password must satisfy the policy:
  - at least `auth.password_min_length` characters, at most 1024 bytes;
  - at least two of: lowercase, uppercase, digits, symbols;
  - not on a small deny list.

  A weak password gives `400` with the reason.
- All of the user's sessions are revoked. A fresh session cookie and CSRF
  token are issued.

### OIDC

1. `GET /api/v1/auth/oidc/login` redirects to the IdP using PKCE (S256),
   `state` and `nonce`. These are kept in the `plenum_oidc` cookie (path
   `/api/v1/auth/oidc/`, 10 minutes).
   - `404` when OIDC is disabled.
   - `503` when IdP discovery fails.
2. The IdP redirects back to **`/api/v1/auth/oidc/callback`**. Use this path
   in `auth.oidc.redirect_url`. The server then:
   1. checks `state`;
   2. exchanges the code;
   3. verifies the ID token and the nonce;
   4. enforces `allowed_domains`;
   5. requires an `email` claim.
3. It then finds or creates the user:
   - **Known subject** (issuer + `sub`): that user is used.
   - **Existing local account with the same email**: the subject is linked
     to it, but only if `email_verified` is true.
   - **No match**: with `auto_provision` enabled, a user is created. The
     role comes from `role_mapping` applied to the `role_claim` values
     (highest privilege wins), falling back to `auth.default_role`.
     Without `auto_provision`, the login fails.
   - When `role_mapping` is non-empty, the role is re-synchronised on every
     login.
4. If the ID token asserts MFA (`amr` contains `mfa`, `otp`, `hwk`, `swk` or
   `fido`, or `acr` contains `mfa`) and `auth.mfa.trust_idp_mfa` is true,
   the session counts as MFA-passed.
5. On success the callback redirects with `302` to `/app`. On any failure it
   redirects to `/login?error=sso`; the reason is logged and audited.

---

## 4. Presentations and slides

| Method & path | Perm | Body | Success |
|---------------|------|------|---------|
| `GET /api/v1/slide-types` | `presentation:own` | — | `200 [TypeInfo]` |
| `GET /api/v1/presentations[?all=1]` | `presentation:own` | — | `200 [Presentation]` (without `slides`) |
| `POST /api/v1/presentations` | `presentation:own` | `{"title","theme_id","settings"}` | `201 Presentation` |
| `POST /api/v1/presentations/import` | `presentation:own` | Raw YAML or JSON deck | `201 Presentation` |
| `GET /api/v1/presentations/{id}` | `presentation:own` (owner, or `presentation:all`) | — | `200 Presentation` (with `slides`) |
| `PUT /api/v1/presentations/{id}` | same | `{"title","theme_id","settings"}` (all optional) | `200 Presentation` |
| `DELETE /api/v1/presentations/{id}` | same | — | `{"ok":true}` |
| `POST /api/v1/presentations/{id}/duplicate` | same | — | `201 Presentation` |
| `GET /api/v1/presentations/{id}/export` | same | — | `200` YAML file |
| `POST /api/v1/presentations/{id}/slides` | same | `{"type","config","position"}` | `201 Slide` |
| `PUT /api/v1/presentations/{id}/slides/{sid}` | same | `{"type","config"}` | `200 Slide` |
| `DELETE /api/v1/presentations/{id}/slides/{sid}` | same | — | `{"ok":true}` |
| `POST /api/v1/presentations/{id}/slides/{sid}/duplicate` | same | — | `201 Slide` (inserted after the original) |
| `PUT /api/v1/presentations/{id}/order` | same | `{"ids":[…]}` | `200 Presentation` |

### Behaviour

- **Listing.** `?all=1` lists everyone's presentations, but only for callers
  with `presentation:all`. It is ignored otherwise.
- **Create.**
  - An empty `title` becomes `Untitled presentation`.
  - An empty `theme_id` becomes `builtin-aurora`.
  - The theme must be a built-in, a shared theme, or one of the caller's
    own themes. Otherwise the result is `400 unknown theme`.
  - The new presentation starts with one empty poll (three blank options).
- **Update.**
  - A non-empty `title` replaces the title.
  - `theme_id`, when non-empty, is validated as above.
  - `settings`, when present, **replaces** all settings.
  - Edits to a presentation with a running session are pushed to that
    session immediately.
- **Delete.** Any active sessions of the presentation are ended first.
- **Slides.**
  - `config` is validated and normalised: defaults are filled in and
    missing option IDs are generated. The stored, normalised config is
    returned.
  - On `PUT`, `config` **replaces** the old config. An empty `type` keeps
    the current type.
  - `position` is optional. Out-of-range values append the slide at the
    end.
  - More than 300 slides gives `400 too many slides`.
- **Order.** `ids` must list every slide of the presentation exactly once.
  Otherwise the result is `400 ids must list every slide exactly once`.
- **Export.** Returns `application/yaml` as
  `attachment; filename="<title>.yaml"`, in the [deck format](#43-deck-format-yamljson-import-and-export).

`TypeInfo` (from `GET /slide-types`):

```json
{ "type": "multiple_choice", "name": "Poll",
  "description": "Multiple choice with live bar, donut or dot charts",
  "interactive": true, "group": "Popular" }
```

### 4.1 Slide configuration schema

The ten slide types are listed below. **Interactive** types accept answers;
`qa` accepts questions through its own endpoint rather than `/answer`.

| `type` | Name | Interactive |
|--------|------|:-----------:|
| `multiple_choice` | Poll | ✔ |
| `word_cloud` | Word cloud | ✔ |
| `open_ended` | Open ended | ✔ |
| `scales` | Scales | ✔ |
| `ranking` | Ranking | ✔ |
| `qa` | Q&A | ✔ |
| `quiz` | Quiz question | ✔ |
| `leaderboard` | Leaderboard | |
| `form` | Form | ✔ |
| `content` | Content | |

Every type shares one `config` object. Unknown keys are rejected. Keys that
a type does not use are accepted but ignored.

**Common keys (all types)**

| Key | Type | Rules |
|-----|------|-------|
| `title` | string | ≤ 300 characters |
| `description` | string | ≤ 2000 |
| `image` | string | Uploaded asset URL (`/api/v1/assets/<24 hex>`) or an `https://` URL |
| `video` | string | `https://` URL (YouTube, Vimeo or a direct `.mp4`/`.webm`) |
| `layout` | string | `default`, `image-left`, `image-right` or `image-full` |
| `notes` | string | Speaker notes, ≤ 10000. Never sent to the audience. |
| `show_results_to_audience` | bool | Also show results on participants' phones |
| `hide_results_until_reveal` | bool | Hide results (big screen and phones) until the presenter reveals them |
| `allow_change` | bool | Participants may replace their answer. Not used by quiz, word cloud or open-ended. |
| `time_limit` | int | Seconds, 0 to 3600. 0 means no limit. Quiz default is 30. |

**Per-type keys**

| Type | Keys | Defaults and validation |
|------|------|-------------------------|
| `multiple_choice` | `options[]` (`id`, `label`, `image`), `multiple`, `max_choices`, `chart` | 1–30 options. `chart` is one of `bars` (default), `columns`, `donut`, `pie`, `dots`. When `multiple` is set and `max_choices` is 0, `max_choices` becomes the number of options. `max_choices` must be 0 to the number of options. |
| `quiz` | `options[]` (`id`, `label`, `image`, `correct`), `points`, `speed_bonus`, `time_limit` | 2–10 options, at least one marked `correct`. `points` 0–100000, default 1000. `time_limit` default 30. With `speed_bonus`, points fall linearly to 50 % at the buzzer. With several correct options, all of them must be chosen. |
| `word_cloud` | `max_entries`, `max_words`, `display` | `max_entries` 1–10 (default 3) entries per participant. `max_words` 1–10 (default 3) words per entry. `display` is `cloud` (default), `tags` or `bubbles`. |
| `open_ended` | `max_entries`, `display` | `max_entries` 1–10 (default 1). `display` is `wall` (default), `list` or `ticker`. |
| `scales` | `statements[]` (`id`, `label`), `min`, `max`, `min_label`, `max_label` | 1–20 statements. Range defaults to 1–5. `min < max`, `min ≥ -10`, `max ≤ 100`, span ≤ 20. Labels ≤ 60 characters. |
| `ranking` | `items[]` (`id`, `label`, `image`) | 2–20 items. Results use a Borda count. |
| `qa` | `moderation`, `allow_upvotes` | With `moderation`, new questions are `pending` until approved. Otherwise they are `approved` at once. |
| `leaderboard` | — | Shows quiz standings across all quiz slides. |
| `form` | `fields[]` (`id`, `label`, `kind`, `required`, `options[]`, `help`) | 1–30 fields. `kind` is `text` (default), `textarea`, `number`, `email`, `select`, `radio` or `checkbox`. `select` and `radio` need options. A `checkbox` without options is a single yes/no box. At most 50 options per field. Label ≤ 200, help ≤ 300. |
| `content` | `body`, `bullets[]`, `words[]` (`text`, `weight`), `align`, `size` | ≤ 20 bullets (each ≤ 500 characters). ≤ 200 static word-cloud words (text ≤ 60, weight 0–1000000). `align` is `left` or `center`. `size` is `normal`, `large` or `huge`. |

Option, statement, item and field IDs must match `^[a-zA-Z0-9_-]{1,32}$`
and be unique within the slide. Missing IDs are generated:

| Collection | Generated IDs |
|------------|---------------|
| Options | `o1`, `o2`, … |
| Statements | `s1`, `s2`, … |
| Items | `i1`, `i2`, … |
| Fields | `f1`, `f2`, … |

Option labels are limited to 200 characters.

Example:

```json
{
  "type": "multiple_choice",
  "config": {
    "title": "Where should we hold the offsite?",
    "options": [{"label": "Stockholm"}, {"label": "Oslo"}, {"label": "Helsinki"}],
    "chart": "donut",
    "hide_results_until_reveal": true
  }
}
```

### 4.2 Presentation settings

`settings` is an object. Unknown keys are rejected.

| Key | Type | Meaning |
|-----|------|---------|
| `self_paced` | bool | Asynchronous mode: participants move through the deck themselves (see [8](#8-audience-no-login)). |
| `language` | string | Language hint for the audience UI: `en`, `sv`, `nb`, `da`, `fi` or empty. |
| `collect_nicknames` | bool | Ask for a nickname on join (for quiz leaderboards). |
| `show_join_qr` | bool | Show the join QR code. |
| `reactions_enabled` | bool | Allow floating emoji reactions. |
| `profanity_filter` | bool or absent | `false` turns off masking of answers for this presentation. Absent means on, when `live.profanity_filter` is on. |
| `results_visibility` | string | `live` (default) or `on_reveal`. `on_reveal` hides results for every slide until revealed. |

### 4.3 Deck format (YAML/JSON import and export)

`POST /presentations/import` and `plenum import` accept this format.
`GET /presentations/{id}/export` produces it. Slide config keys go
**inline** next to `type`.

```yaml
title: Team retro
description: Optional text
theme: aurora            # built-in key, or a theme ID you can use
settings:
  collect_nicknames: false
slides:
  - type: word_cloud
    title: One word for this sprint?
    max_entries: 2
  - type: multiple_choice
    title: Ship on Friday?
    options:
      - label: Yes
      - label: No
```

Rules:

- The document must be a mapping, at most 2 MiB, with at most 300 slides.
- `slides` must be a list of mappings. Every slide is validated exactly as
  in [4.1](#41-slide-configuration-schema), so unknown slide keys are an
  error. The error names the slide number and type.
- Unknown **top-level** keys (for example `category` in templates) are
  ignored.
- An empty `title` becomes `Untitled presentation`.
- An unknown `theme` falls back to `aurora`.

---

## 5. Templates and generators

| Method & path | Perm | Body | Success |
|---------------|------|------|---------|
| `GET /api/v1/templates` | `presentation:own` | — | `200 [Template]` |
| `POST /api/v1/templates/{key}/use` | `presentation:own` | — | `201 Presentation` (`404` for an unknown key) |
| `POST /api/v1/generate/outline[?preview=1]` | `presentation:own` | `{"title","text","mode"}` | `201 Presentation`, or `200 Deck` with `preview=1` |
| `POST /api/v1/generate/pptx[?preview=1]` | `presentation:own` | multipart: `file`, `mode`, `title` | same |
| `POST /api/v1/generate/conversation[?preview=1]` | `presentation:own` | `{"title","text"}` | same |
| `POST /api/v1/sessions/{id}/to-slides[?preview=1]` | `presentation:own` (owner, or `presentation:all`) | — | same |

`Template`:

```json
{ "key": "retrospective", "title": "Team retrospective",
  "description": "…", "category": "Team", "slides": 8, "theme": "aurora" }
```

These templates are built in, listed by key:

| Key | Title | Category | Theme |
|-----|-------|----------|-------|
| `all-hands` | All-hands pulse | Company | corporate |
| `classroom-quiz` | Classroom quiz — the solar system | Education | classroom |
| `icebreaker` | Icebreaker | Workshop | sunset |
| `remote-meeting` | Remote meeting energiser | Team | sky |
| `retrospective` | Team retrospective | Team | aurora |
| `training-feedback` | Training feedback | Education | light |
| `workshop-kickoff` | Workshop kickoff | Workshop | spring |

### Generators

The generators are deterministic heuristics: the same input always produces
the same deck. No external service is called. `?preview=1` returns the
generated **Deck** (`{"title","description","theme","settings","slides":[{"type","config"}]}`)
without saving it.

**Outline → questions** (`/generate/outline`)

- `text` is Markdown or plain text. Slides are separated by headings, `---`
  lines, or blank-line-separated blocks whose first line is not a bullet.
- `mode` is `mixed` (default), `poll` or `quiz`. Any other value gives
  `400`.
- Each source slide becomes a `content` slide plus a question:

  | Source slide | Question added |
  |--------------|----------------|
  | Title ends with `?`, ≥ 2 bullets | Poll |
  | Title ends with `?`, fewer bullets | Open question |
  | `poll` mode, ≥ 2 bullets | Poll |
  | `poll` mode, otherwise | Word cloud |
  | `mixed` mode, otherwise | A ranking, poll or word cloud, depending on the bullets |
  | `quiz` mode, each `Term: definition` bullet | A quiz question. Separators `:`, `—`, `–`, ` - ` and ` = ` work. Distractors are taken from other definitions in the deck. |

- The deck ends with these slides:
  - `quiz` mode: a leaderboard, and `collect_nicknames` is enabled;
  - other modes: a confidence scale;
  - every mode: a Q&A slide and a one-word wrap-up cloud.
- Empty input gives `400 nothing to convert: no slides found`.

**PowerPoint → questions** (`/generate/pptx`)

- The `.pptx` file goes in the multipart field `file`. Slide titles,
  bullet text and speaker notes are extracted and then handled like an
  outline.
- `mode` works as above, but an invalid value falls back to `mixed`.
- A missing file gives `400 upload a .pptx file in field 'file'`.

**Conversation → slides** (`/generate/conversation`)

- `text` is a transcript: `Speaker: text` lines, a chat log, or plain
  paragraphs.
- Keywords, topics, questions and action items are extracted. The deck
  contains:
  - a title slide and a keyword word cloud;
  - the themes, and one slide per topic;
  - decisions and action items, and open questions;
  - a ranking of the themes and a poll on the open questions;
  - "What did we miss?" and a Q&A slide.

**Session → slides** (`/sessions/{id}/to-slides`) feeds a session's
open-ended answers, word-cloud words and non-hidden Q&A questions into the
conversation summariser. Speakers are replaced with pseudonyms. The new deck
is titled `Insights: <session title>`. A session with no text gives `400`.

---

## 6. Themes and assets

| Method & path | Perm | Body | Success |
|---------------|------|------|---------|
| `GET /api/v1/themes` | `theme:own` | — | `200 [Theme]` |
| `POST /api/v1/themes` | `theme:own` (`theme:shared` if `shared`) | `{"name","config","shared"}` | `201 Theme` |
| `PUT /api/v1/themes/{id}` | `theme:own` | `{"name","config"}` | `200 Theme` |
| `DELETE /api/v1/themes/{id}` | `theme:own` | — | `{"ok":true}` |
| `GET /api/v1/assets` | `presentation:own` | — | `200 [Asset]` (your own) |
| `POST /api/v1/assets` | `presentation:own` | multipart `file` | `201 Asset` |
| `DELETE /api/v1/assets/{id}` | `presentation:own` (owner, or `presentation:all`) | — | `{"ok":true}` |
| `GET /api/v1/assets/{id}` | — (public) | — | The file |

`Theme`:

```json
{ "id": "builtin-aurora", "owner_id": "", "name": "Aurora",
  "config": { /* ThemeConfig */ }, "builtin": true, "created_at": 0, "updated_at": 0 }
```

### Theme behaviour

- **Listing.** Built-in themes come first, in curated order. Then come the
  shared themes and the caller's own themes, sorted by name.
- **Shared themes** have an empty `owner_id`. Creating one needs
  `theme:shared`; without it the result is `403`.
- **Built-in themes** cannot be changed or deleted
  (`403 built-in themes cannot be changed; duplicate it instead`).
- **Other people's themes** return `404`.
- **Validation.** On both create and update, `config` is validated starting
  from the **Aurora** defaults. Keys you leave out take Aurora's values, so
  an update effectively replaces the whole config.
- **Name.** An empty name becomes `My theme` on create and is kept
  unchanged on update.

### Asset behaviour

- **Allowed types.** The real type is detected from the file's magic bytes
  (PNG, JPEG, GIF, WebP, WOFF2, WOFF, TTF, OTF). The client's
  `Content-Type` is ignored. The detected type must also be listed in
  `storage.allowed_types`.
  - Too large: `413 file too large`.
  - Other types: `415 unsupported file type …`.
- `Asset` looks like this:

  ```json
  { "id": "…", "owner_id": "…", "kind": "image", "filename": "logo.png",
    "mime": "image/png", "size": 1234, "sha256": "…", "created_at": 0,
    "url": "/api/v1/assets/<id>" }
  ```

  `kind` is `image` or `font`.
- **Serving.** Assets are public, because audiences need them. They are
  served with:
  - `Content-Security-Policy: default-src 'none'; sandbox`;
  - `Content-Disposition: inline`;
  - `Cache-Control: public, max-age=86400`;
  - an `ETag`;
  - for fonts only, `Access-Control-Allow-Origin: *`.

  An ID that is not 24 hex characters gives `404`.

### 6.1 Theme schema

`ThemeConfig` (`internal/slides/themes.go`). Every string goes into CSS
custom properties, so each value is checked against a strict allow-list.
Unknown keys are rejected.

| Key | Type | Allowed values |
|-----|------|----------------|
| `background.type` | string | `solid`, `gradient`, `image`, `mesh` |
| `background.color` | string | `#RRGGBB` or `#RRGGBBAA` |
| `background.gradient` | string[] | At most 4 colours |
| `background.angle` | int | 0–360 |
| `background.image` | string | Asset URL or `https://` URL |
| `background.overlay` | number | 0–0.9 (darkening for readability) |
| `background.pattern` | string | `none`, `dots`, `grid`, `waves`, `confetti`, `noise` (or empty) |
| `background.blur` | int | 0–40 |
| `text_color` | string | Colour, **required** |
| `muted_color` | string | Colour (optional) |
| `primary` | string | Colour, **required** |
| `accent` | string | Colour, **required** |
| `palette` | string[] | 2–12 colours (chart series) |
| `font_heading` | string | `^[A-Za-z0-9 -]{0,48}$` |
| `font_body` | string | `^[A-Za-z0-9 -]{0,48}$` |
| `font_url` | string | Custom font (uploaded asset or `https://`) |
| `font_url_body` | string | Optional second custom font |
| `frame` | string | `none`, `card`, `glass`, `outline`, `polaroid`, `neon`, `rounded` |
| `layout` | string | `center`, `left`, `split` |
| `radius` | int | 0–48 |
| `logo` | string | Asset URL or `https://` URL |
| `logo_position` | string | `top-left`, `top-right`, `bottom-left`, `bottom-right` (or empty) |
| `animation` | string | `smooth`, `lively`, `calm`, `none` |
| `join_bar` | string | `top`, `bottom`, `hidden` |
| `card_color` | string | Colour (optional) |
| `dark` | bool | Dark theme flag |

The 25 built-in theme keys are:

`aurora`, `light`, `dark`, `spring`, `summer`, `autumn`, `winter`, `sky`,
`rainbow`, `camouflage`, `ocean`, `forest`, `sunset`, `desert`, `nordic`,
`candy`, `pastel`, `lavender`, `coffee`, `retro`, `neon`, `classroom`,
`corporate`, `mono`, `contrast`.

Their IDs are `builtin-<key>`.

---

## 7. Live sessions (presenter)

| Method & path | Perm | Body | Success |
|---------------|------|------|---------|
| `POST /api/v1/presentations/{id}/sessions` | `presentation:own` (owner, or `presentation:all`) | — | `201 LiveSession`, or `200` with the already running session |
| `GET /api/v1/sessions[?presentation=&status=&all=1]` | login | — | `200 [LiveSession]`, newest first |
| `GET /api/v1/sessions/{id}` | login (owner, or `results:all`) | — | `200 LiveSession` |
| `DELETE /api/v1/sessions/{id}` | `presentation:own` (owner, or `presentation:all`) | — | `{"ok":true}`. Ends the session if it is active, then deletes it with all its answers. |
| `POST /api/v1/sessions/{id}/control` | `presentation:own` (owner, or `presentation:all`) | `Control` | `200 PresenterSnapshot` |
| `POST /api/v1/sessions/{id}/end` | same | — | `{"ok":true}` |
| `GET /api/v1/sessions/{id}/stream` | same | — | SSE stream of `PresenterSnapshot` |
| `GET /api/v1/sessions/{id}/results` | login (owner, or `results:all`) | — | see [9](#9-results-and-export) |
| `GET /api/v1/sessions/{id}/export` | login (owner, or `results:all`) | — | file, see [9](#9-results-and-export) |

### Starting a session

- A presentation without slides gives `400 add at least one slide before presenting`.
- If the presentation already has an active session, that session is
  returned with status `200`. A second click does not split the audience.
- The join code is numeric, `live.code_length` digits long (default 6),
  never starts with `0`, and is unique among active sessions.

### Listing sessions

- `status` must be `active` or `ended`; any other value gives `400`.
- `all=1` lists every owner's sessions, for `results:all` only.
- `presentation=<id>` filters by presentation.

### Ending sessions

- Sessions end when the presenter calls `/end`, when the presentation is
  deleted, or automatically once they are older than
  `live.session_expiry`.
- Ended sessions are purged after `live.results_retention`.
- Live-engine errors use the codes from [1.6](#16-errors): for example
  `410 ended`, or `404 not_found` for an unknown session.

### 7.1 Control actions

The control body is:

```json
{ "action": "next", "index": 0, "question_id": "", "status": "" }
```

| `action` | Arguments | Effect |
|----------|-----------|--------|
| `next` / `prev` | — | Move to the next or previous slide (no-op at the ends). Changing slide resets the quiz timer and un-blanks the screen. |
| `goto` | `index` (0-based) | Jump to a slide. Out of range gives `400 bad_control`. |
| `reveal` / `hide` | — | Show or hide results of the current slide |
| `lock` / `unlock` | — | Close or reopen voting on the current slide. `unlock` restarts the quiz timer. |
| `show_correct` | — | Quiz: reveal the correct answer. This also reveals and locks the slide. |
| `reset` | — | Delete all answers on the current slide, clear lock and correct-reveal, restart the timer. Audited. |
| `blank` | — | Toggle a blank big screen |
| `join` | — | Toggle the large join-code overlay |
| `qa` | `question_id`, `status` | Moderate a Q&A question. `status` is `approved`, `answered`, `hidden` or `pending`. An unknown question gives `404 not_found`; an unknown status gives `400 bad_control`. Audited. |

Every control is saved to the database right away, so a restart resumes
the same slide. It is also broadcast immediately, without waiting for the
next tick. The response is the new `PresenterSnapshot`, so the control
endpoint also works as a REST fallback for the presenter.

### 7.2 Server-Sent Events stream format

The presenter stream (`/api/v1/sessions/{id}/stream`) and the audience
stream (`/api/v1/join/{code}/stream`) use the same framing.

**Response headers:**

```text
Content-Type: text/event-stream
Cache-Control: no-store
X-Accel-Buffering: no
```

**Body:**

```text
retry: 2000

event: snapshot
data: {"status":"active","code":"482913", … }

: ping

event: snapshot
data: { … }
```

- **First frame.** The stream opens with `retry: 2000`, which tells
  `EventSource` to reconnect after 2 s.
- **Initial snapshot.** A full snapshot follows immediately, so a client
  that connects or reconnects shows the right slide at once.
- **Snapshot events.** Every message is a **full** snapshot
  (`event: snapshot`, one `data:` line of JSON), never a diff. Messages
  are idempotent: a dropped message is healed by the next one.
  - Changes from votes are coalesced and sent at most once per
    `live.broadcast_interval` (default 250 ms).
  - Presenter controls are sent immediately.
- **Heartbeats.** A comment line `: ping` is sent every
  `live.heartbeat_interval` (default 20 s) to keep proxies from closing the
  connection.
- **Slow clients.** Each subscriber has a 16-message buffer. When it is
  full, new messages are dropped for that client (counted in
  `plenum_dropped_messages_total`). Each write has a 15 s deadline.
- **End of session.** When the session ends, a last snapshot with
  `"status":"ended"` is sent and the stream closes. Connecting to an ended
  session gives `{"status":"ended"}` and an immediate close. An ended
  join code gives `404 not_found` before any stream opens.
- **Rate limits.** Before opening, the stream checks
  `live.max_streams_per_ip` and, for the audience stream only, the stream
  rate limiter.

### 7.3 Snapshot shapes

**State** is the presenter-controlled state. It is the single source of
truth, saved on every change.

```json
{
  "slide_index": 2,
  "revealed":     {"<slide_id>": true},
  "locked":       {"<slide_id>": true},
  "show_correct": {"<slide_id>": true},
  "slide_started_at": 1733140000000,
  "blank": false,
  "show_join": false,
  "version": 17
}
```

**AudienceSnapshot** is what phones receive, from both the stream and
`GET /join/{code}/state`.

```json
{
  "status": "active",
  "code": "482913",
  "title": "Team retro",
  "theme": { /* ThemeConfig */ },
  "settings": { /* Settings, see 4.2 */ },
  "slide": { "id": "…", "type": "quiz", "index": 2, "config": { /* public config */ } },
  "slide_count": 9,
  "locked": false,
  "results": { /* Results, only when visible to the audience */ },
  "questions": [ /* QuestionView, Q&A slides only: approved and answered */ ],
  "deadline": 1733140030000,
  "server_time": 1733140001234,
  "version": 17
}
```

The audience snapshot follows these rules:

- **Public config.** `slide.config` has speaker `notes` removed. On quiz
  slides, the `correct` flags are removed until `show_correct`.
- **Self-paced mode.** `slide` is omitted. Phones fetch the whole deck
  from `/join/{code}/deck` instead.
- **Results** are included in three cases:
  - the slide has `show_results_to_audience`, and results are visible
    (revealed, or neither `hide_results_until_reveal` nor
    `results_visibility: on_reveal` applies);
  - the quiz answer has been revealed (`show_correct`);
  - the slide is a leaderboard.
- **Deadline.** `deadline` (Unix ms) is set only for quiz slides with a
  time limit.
- **Clock.** Use `server_time` to correct the device clock for countdowns.
- **Ended.** `status` is `ended` when the session is over.

**PresenterSnapshot** is what the presenter view and the big-screen window
receive. It contains every AudienceSnapshot field, plus these:

```json
{
  "session_id": "…",
  "state": { /* State */ },
  "revealed": true,
  "results_all": { /* Results of the current slide, always present */ },
  "all_questions": [ /* QuestionView for every Q&A slide, including pending and hidden */ ],
  "participants": 120,
  "online": 117,
  "reactions": {"👍": 4, "🎉": 2},
  "slides": [ {"id":"…","type":"scales","title":"…","responses":42} ],
  "notes": "Speaker notes for the current slide",
  "leaderboard": [ {"nickname":"Ada","points":2850,"correct":3,"rank":1} ]
}
```

These fields need explanation:

- **`slide.config`** is the full config, including quiz `correct` flags.
- **`revealed`** says whether results are visible on the big screen.
- **`participants`** counts everyone who joined. **`online`** counts open
  audience streams.
- **`reactions`** holds the emoji counts since the last broadcast.
- **`leaderboard`** (top 10) is present on quiz and leaderboard slides.

**QuestionView**:

```json
{ "id": "…", "slide_id": "…", "text": "…", "status": "approved",
  "upvotes": 5, "created_at": 0, "answered_at": 0 }
```

Questions are sorted as follows: unanswered before answered, then by
upvotes (highest first), then oldest first.

### 7.4 Results object

`Results` (`internal/slides/results.go`). Fields that do not apply to the
slide type are omitted.

```json
{
  "slide_id": "…", "type": "multiple_choice",
  "respondents": 40, "responses": 40,
  "options":  [ {"id":"o1","label":"Yes","count":25,"correct":true} ],
  "words":    [ {"text":"Focus","count":12} ],
  "texts":    [ {"id":"0","text":"More pairing","ts":0} ],
  "scales":   [ {"id":"s1","label":"Delivery","n":30,"avg":3.87,"dist":[1,2,5,12,10]} ],
  "ranking":  [ {"id":"i2","label":"CI speed","score":3.4,"avg_pos":1.6,"firsts":14} ],
  "leaderboard": [ {"nickname":"Ada","points":2850,"correct":3,"rank":1} ],
  "rows":     [ {"ts":0,"fields":{"f1":"Ada","f2":"ada@example.org"}} ],
  "field_stats": { "f3": {"Yes": 10, "No": 4} },
  "correct_n": 18,
  "avg_time_ms": 7421
}
```

How each field is computed:

| Field | Computation |
|-------|-------------|
| `respondents` | Distinct participants |
| `responses` | Total submissions |
| `words` | Counted case-insensitively. The most common spelling is shown. Top 150. |
| `texts` | The last 300 open-ended answers |
| `rows` | The last 200 form submissions |
| `scales[].dist` | One count per value from `min` to `max` |
| `ranking[].score` | Average Borda points per respondent |
| `field_stats` | Counts for `select`, `radio` and `checkbox` fields. Multi-select checkbox values are split on `\|`. |
| Quiz `correct` flags and `correct_n` | Present only after `show_correct` (always present in the `/results` endpoint) |
| Leaderboard ties | Equal points share a rank. Within a tie, faster total time sorts first. Anonymous players are shown as `Anonymous XXXX`. |

---

## 8. Audience (no login)

Participants never log in. Every path here is under `/api/v1/join/{code}`.

- `{code}` is the numeric join code. Spaces are removed, and the code must
  be 6–10 digits.
- An unknown or ended code always returns
  `404 {"code":"not_found","error":"no active session with that code"}`.

| Method & path | Auth | Body | Success |
|---------------|------|------|---------|
| `GET /join/{code}` | — | — | `200 AudienceSnapshot` (join-info rate limit) |
| `POST /join/{code}` | optional existing token | `{"nickname"}` (may be `{}`) | `{"token","participant_id","nickname"}` + cookie |
| `GET /join/{code}/stream` | — | — | SSE stream of `AudienceSnapshot` |
| `GET /join/{code}/state` | — | — | `200 AudienceSnapshot` (polling fallback) |
| `GET /join/{code}/me` | token | — | `{"participant_id","nickname","answers","upvoted"}` |
| `GET /join/{code}/deck` | token | — | `{"slides":[SlideView],"questions":{slide_id:[QuestionView]}}` (self-paced only) |
| `POST /join/{code}/answer` | token | `{"slide_id","payload"}` | `{"ok":true,"answers":[Payload…]}` |
| `POST /join/{code}/questions` | token | `{"slide_id","text"}` | `201 {"id","status","text"}` |
| `POST /join/{code}/questions/{qid}/upvote` | token | — | `{"ok":true}` |
| `POST /join/{code}/react` | token | `{"emoji"}` | `{"ok":true}` |
| `POST /join/{code}/nickname` | token | `{"nickname"}` | `{"nickname"}` |

All endpoints marked "token" return `401 join_required` without a valid
token for **this** session.

### Join (`POST /join/{code}`)

- **New participant.** A new identity is created and a fresh `token` is
  returned. New joins are rate-limited per IP.
- **Re-join.** If the request carries a valid token for this session, the
  same participant is resumed and the same token is returned. This is not
  rate-limited. A different non-empty `nickname` updates the nickname.
- **Token storage.** The web app keeps the token in `localStorage`, so
  reconnecting phones keep their identity and votes.
- **Errors.** `410 ended` for an ended session, `503 full` when the
  session is full.
- **Nickname.** Cleaned to 24 characters and masked by the profanity
  filter.

### `GET /join/{code}/me`

This tells a reconnecting device what it has already done:

- `answers` maps slide ID to the list of the participant's `Payload`s.
- `upvoted` maps question ID to `true`.

While a quiz slide is on screen and its answer is not yet revealed, the
`correct`, `points` and `time_ms` fields are removed from your own quiz
answers. The same applies to the `answers` returned by `/answer`.

### `GET /join/{code}/deck` (self-paced)

- Returns `403 this session is presenter-paced` unless `settings.self_paced`
  is on.
- Returns every slide as a `SlideView`:
  `{"id","type","index","config"}`, with public configs (no notes, no quiz
  answers).
- Also returns the approved Q&A questions per Q&A slide.
- In self-paced mode, answers and questions are accepted for **any** slide.
  Quiz time limits are not enforced, and answers are scored as if they were
  instant, so a correct answer gets full points.

### `POST /join/{code}/answer`

The answer is checked against these rules:

| Check | Error |
|-------|-------|
| The slide must be the current slide (presenter-paced) | `409 not_active` |
| The slide must accept answers. Content, leaderboard and Q&A slides do not. | `409 not_interactive` |
| The slide must not be locked | `409 locked` |
| The payload must match the slide type ([8.1](#81-answer-payloads-per-slide-type)) | `400 invalid` |

Repeat answers are handled per type:

| Type | Rule |
|------|------|
| **Word cloud** | Up to `max_entries` entries in total, across submissions. More gives `409 limit`. |
| **Open ended** | Up to `max_entries` submissions. More gives `409 limit`. |
| **Quiz** | Exactly one answer; another gives `409 already_answered`. An answer after `time_limit` + 1.5 s gives `409 too_late`. The server computes `correct`, `points` and `time_ms`. |
| **Other types** | One answer. With `allow_change`, a new answer replaces the old one; otherwise `409 already_answered`. |

Text answers (word cloud, open ended, form text fields) are masked by the
profanity filter unless the presentation sets `profanity_filter: false`.

### Q&A (`POST /join/{code}/questions`)

- The slide must be a `qa` slide that is current, or any `qa` slide in
  self-paced mode. Otherwise the result is `409 not_active`.
- A locked slide gives `409 locked`.
- A participant can ask at most 20 questions (`409 limit`).
- An empty question gives `400 invalid`.
- The text is always masked by the profanity filter.
- The returned status is `pending` when the slide has `moderation`, and
  `approved` otherwise.

### Upvote (`POST /join/{code}/questions/{qid}/upvote`)

- One upvote per participant per question. A second gives
  `409 already_answered`.
- Only `approved` or `answered` questions can be upvoted. Others give
  `404 not_found`.
- The slide must have `allow_upvotes`, otherwise `409 not_interactive`.

### React (`POST /join/{code}/react`)

- `emoji` must be one of 👍 ❤️ 😂 😮 👏 🎉 🤔. Anything else gives
  `400 invalid`.
- The presentation must have `reactions_enabled`, otherwise
  `409 not_interactive`.
- Reactions are counted and appear in the next presenter snapshot. They
  are not stored.

### 8.1 Answer payloads per slide type

`payload` is an object. Unknown keys are rejected. Use the IDs from the
slide config (`options[].id`, `statements[].id`, `items[].id`,
`fields[].id`).

| Slide type | Payload | Validation |
|------------|---------|------------|
| `multiple_choice` | `{"choices":["o2"]}` | ≥ 1 choice, no duplicates, known IDs. At most 1, or `max_choices` when `multiple`. |
| `quiz` | `{"choices":["o1"]}` | Same rules. With several correct options, up to that many choices. |
| `word_cloud` | `{"words":["focus","coffee"]}` | 1 to `max_entries` entries. Each is trimmed to 40 characters and may have at most `max_words` words. |
| `open_ended` | `{"text":"More pair programming"}` | Non-empty, ≤ `live.max_text_length` characters |
| `scales` | `{"ratings":{"s1":4,"s2":5}}` | At least one known statement. Each value from `min` to `max`. |
| `ranking` | `{"order":["i3","i1","i2"]}` | Known item IDs, no duplicates. Most important first. |
| `form` | `{"fields":{"f1":"Ada","f2":"ada@example.org","f3":"Yes"}}` | See below |

Form field values are strings, checked by field kind:

| `kind` | Accepted value |
|--------|----------------|
| `number` | Parses as a number |
| `email` | A plain email address |
| `select`, `radio` | One of the field's options |
| `checkbox` with options | Options joined with `\|` |
| `checkbox` without options | `"true"` or `"false"` |
| Others | Free text, profanity-masked |

Fields marked `required` must be present. Unknown field IDs give `400`.

Examples:

```sh
# Poll
curl -s -X POST "$B/api/v1/join/$CODE/answer" -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"slide_id":"'"$SLIDE"'","payload":{"choices":["o2"]}}'

# Scales
-d '{"slide_id":"…","payload":{"ratings":{"s1":4,"s2":5,"s3":3}}}'

# Ranking
-d '{"slide_id":"…","payload":{"order":["i2","i1","i3"]}}'

# Word cloud (two entries)
-d '{"slide_id":"…","payload":{"words":["focus","flow"]}}'

# Q&A question
curl -s -X POST "$B/api/v1/join/$CODE/questions" -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"slide_id":"…","text":"When is the next release?"}'

# Upvote (no body)
curl -s -X POST "$B/api/v1/join/$CODE/questions/$QID/upvote" -H "Authorization: Bearer $TOKEN"

# Reaction
-d '{"emoji":"🎉"}'
```

---

## 9. Results and export

### `GET /api/v1/sessions/{id}/results`

Pending answers are flushed to the database before results are read.

```json
{
  "session": { /* LiveSession */ },
  "participants": 120,
  "slides": [
    { "slide": { /* Slide */ }, "results": { /* Results */ },
      "questions": [ /* Question, Q&A slides only, including pending/hidden */ ] }
  ]
}
```

In this endpoint:

- Quiz `correct` flags are always present.
- Leaderboard slides list up to 50 entries.

### `GET /api/v1/sessions/{id}/export`

| Query | Output |
|-------|--------|
| `format=csv` (default), no `kind` | **Raw CSV**: one row per answer and per Q&A question |
| `format=csv&kind=summary` | **Summary CSV**: aggregated rows per slide |
| `format=xlsx` | **Excel workbook** with sheets `Session`, `Summary`, `Responses` |
| other `format` | `400 format must be csv or xlsx` |

- **File name.** `<title>-<YYYYMMDD-HHMM>.csv` (or `.xlsx`), from the
  session start time in UTC.
- **Raw CSV columns:** `slide, slide_title, slide_type, participant, submitted_at_utc, answer`.
  - `slide` is 1-based.
  - `submitted_at_utc` is RFC 3339.
  - `answer` is human-readable, for example option labels joined with
    `; `, `Label=4`, `1. Item`, or `Field: value`.
  - Quiz answers include `(correct=…, points=…)`.
  - Q&A rows include `(status=…, upvotes=…)`.
- **Summary CSV columns:** `slide, slide_title, slide_type, item, value, detail`.
- **Encoding.** CSV files start with a UTF-8 BOM so Excel detects the
  encoding.
- **Formula injection.** Cells starting with `=`, `+`, `-`, `@`, tab or CR
  are prefixed with `'`.
- **Participants** appear only as stable pseudonyms (`P-` followed by 6
  hex characters, derived from the session and participant IDs). Tokens
  and IP addresses are never exported.
- **Audit.** Every export is audited (`session.export`).

```sh
curl -b jar -o results.xlsx "$B/api/v1/sessions/$SID/export?format=xlsx"
curl -b jar -o summary.csv  "$B/api/v1/sessions/$SID/export?format=csv&kind=summary"
```

---

## 10. Administration

| Method & path | Perm | Body | Success |
|---------------|------|------|---------|
| `GET /api/v1/admin/users` | `user:manage` | — | `200 [User]` |
| `POST /api/v1/admin/users` | `user:manage` | `{"email","name","role","password"}` | `201 User` |
| `PUT /api/v1/admin/users/{id}` | `user:manage` | `{"email","name","role","password","disabled"}` (all optional) | `200 User` |
| `DELETE /api/v1/admin/users/{id}` | `user:manage` | — | `{"ok":true}` |
| `POST /api/v1/admin/users/{id}/reset-mfa` | `user:manage` | — | `200 User` |
| `GET /api/v1/admin/audit` | `audit:read` | query, see below | `200 [AuditEntry]` |
| `GET /api/v1/admin/audit/verify` | `audit:read` | — | `200 VerifyResult` |
| `GET /api/v1/admin/overview` | monitoring token or `system:read` | — | see [2](#2-health-and-monitoring) |

### Users

**Create**

- `email` must be a plain address of at most 255 characters. It is
  normalised.
- `role` must be `admin`, `presenter` or `auditor`.
- `password` is optional. Leave it out for SSO-only accounts. If given, it
  must pass the password policy.
- A duplicate email gives `409`.

**Update**

- You cannot change your own role or disable yourself (`400`).
- Changing the role, disabling the account or setting a password revokes
  all of that user's sessions. Setting a password also clears the lockout.

**Delete**

- You cannot delete yourself.
- The user's presentations are deleted too.

**Reset MFA** clears the TOTP secret and recovery codes and revokes the
user's sessions.

All of these are audited (`user.create`, `user.update`, `user.delete`,
`user.mfa_reset`).

### Audit trail

`GET /api/v1/admin/audit` takes these query parameters, all optional:

| Parameter | Meaning |
|-----------|---------|
| `action` | Exact action, for example `auth.login` |
| `actor` | Actor user ID |
| `since`, `until` | Unix ms, inclusive |
| `limit` | Default 200, max 5000 |

Entries come newest first:

```json
{ "id": 812, "ts": 1733140000000, "actor_id": "…", "actor": "ada@example.org",
  "action": "session.export", "target_type": "session", "target_id": "…",
  "ip": "203.0.113.7", "outcome": "success",
  "details": {"format":"xlsx","request_id":"…"}, "prev_hash": "…", "hash": "…" }
```

`outcome` is `success`, `failure` or `denied`.

`GET /api/v1/admin/audit/verify` re-computes the SHA-256 hash chain,
starting from the oldest entry still retained:

```json
{ "checked": 812, "ok": true }
```

When the chain is broken, the response is
`{"checked": 500, "ok": false, "broken_at": 501, "reason": "…"}`. The
verification itself is audited (`audit.verify`).

These actions are recorded:

- **Authentication:** `auth.login`, `auth.logout`, `auth.lockout`,
  `auth.mfa`, `auth.mfa_enabled`, `auth.mfa_disabled`,
  `auth.password_change`, `authz.denied`.
- **Users:** `user.create`, `user.update`, `user.delete`,
  `user.mfa_reset`, `user.provisioned`, `user.role_sync`,
  `user.bootstrap`.
- **Presentations:** `presentation.create`, `presentation.import`,
  `presentation.generate`, `presentation.duplicate`,
  `presentation.delete`.
- **Themes and assets:** `theme.create`, `theme.delete`, `asset.upload`,
  `asset.delete`.
- **Sessions:** `session.start`, `session.control` (reset and Q&A
  moderation), `session.end`, `session.delete`, `session.export`.
- **System:** `audit.verify`, `retention.sessions`.

---

## 11. End-to-end example with curl

This example logs in, creates a presentation from a template, starts a
session, joins as a participant, answers, and exports the results. It uses
`curl` and `jq`.

It assumes a presenter account. By default, `admin` accounts must enrol
MFA before they can use the API (`auth.mfa.required_roles`). Create a
presenter with:

```sh
echo 'Correct-Horse-42' | plenum user create -config config/plenum.yaml \
  -email presenter@example.org -name "Pat Presenter" -role presenter
```

```sh
B=http://localhost:8080

# 1. Log in. Keep the cookie in a jar and read the CSRF token.
CSRF=$(curl -s -c jar -H 'Content-Type: application/json' \
  -d '{"email":"presenter@example.org","password":"Correct-Horse-42"}' \
  "$B/api/v1/auth/login" | jq -r .csrf)

# 2. Create a presentation from the "retrospective" template.
PID=$(curl -s -b jar -X POST -H "X-CSRF-Token: $CSRF" \
  "$B/api/v1/templates/retrospective/use" | jq -r .id)

# 3. Start a live session; note its ID and join code.
SESSION=$(curl -s -b jar -X POST -H "X-CSRF-Token: $CSRF" \
  "$B/api/v1/presentations/$PID/sessions")
SID=$(echo "$SESSION" | jq -r .id)
CODE=$(echo "$SESSION" | jq -r .code)
echo "Join at $B/j/$CODE"

# 4. Join as a participant (no login) and keep the bearer token.
TOKEN=$(curl -s -H 'Content-Type: application/json' -d '{}' \
  "$B/api/v1/join/$CODE" | jq -r .token)

# 5. Read the current slide. The template starts with a "scales" slide
#    whose statements have the generated IDs s1, s2, s3.
STATE=$(curl -s "$B/api/v1/join/$CODE/state")
SLIDE=$(echo "$STATE" | jq -r .slide.id)
echo "$STATE" | jq '.slide.type, .slide.config.statements'

# 6. Answer.
curl -s -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"slide_id":"'"$SLIDE"'","payload":{"ratings":{"s1":4,"s2":5,"s3":3}}}' \
  "$B/api/v1/join/$CODE/answer"

# 7. Presenter: reveal results, then move to the next slide.
curl -s -b jar -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"action":"reveal"}' "$B/api/v1/sessions/$SID/control" | jq '.results_all.scales'
curl -s -b jar -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"action":"next"}' "$B/api/v1/sessions/$SID/control" | jq '.slide.type'

# (Optional) Watch the audience stream in another terminal:
#   curl -N "$B/api/v1/join/$CODE/stream"

# 8. End the session and export the results.
curl -s -b jar -X POST -H "X-CSRF-Token: $CSRF" "$B/api/v1/sessions/$SID/end"
curl -s -b jar -o results.csv  "$B/api/v1/sessions/$SID/export?format=csv"
curl -s -b jar -o results.xlsx "$B/api/v1/sessions/$SID/export?format=xlsx"
```
