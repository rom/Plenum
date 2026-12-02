# Plenum Threat Model (STRIDE)

This threat model covers the code and deployment files in this repository. The
mitigations it relies on are described in [SECURITY.md](SECURITY.md) and the
components in [ARCHITECTURE.md](ARCHITECTURE.md). Unmitigated items are
tracked in [ROADMAP.md](ROADMAP.md).

## Contents

1. [Scope and method](#1-scope-and-method)
2. [System description](#2-system-description)
3. [Data-flow diagram and trust boundaries](#3-data-flow-diagram-and-trust-boundaries)
4. [Assets](#4-assets)
5. [Actors and attackers](#5-actors-and-attackers)
6. [STRIDE analysis per component](#6-stride-analysis-per-component)
7. [Abuse cases specific to live polling](#7-abuse-cases-specific-to-live-polling)
8. [Risk register](#8-risk-register)
9. [Accepted risks and open items](#9-accepted-risks-and-open-items)

---

## 1. Scope and method

- **In scope:**
  - the `plenum` binary: Go server and the embedded Svelte SPA
  - its database (SQLite, PostgreSQL or MariaDB)
  - the data directory
  - the OIDC integration
  - the deploy artefacts in `deploy/`, `Dockerfile` and `config/`
- **Out of scope:**
  - the security of the IdP itself
  - the host OS and kernel
  - TLS certificate management
  - participants' own devices
  - physical access to the projector room
- **Method:** STRIDE per component (Spoofing, Tampering, Repudiation, Information disclosure, Denial of service, Elevation of privilege). Every threat lists its mitigation with a file reference and the residual risk.
- **Rating:** Likelihood (L/M/H) × Impact (L/M/H) gives the residual risk: **Low**, **Medium** or **High**.

## 2. System description

Plenum is a single Go process. It serves a single-page app, a JSON API and
Server-Sent Event (SSE) streams. There are two kinds of user:

- **Participants** join anonymously from phones with a numeric join code. They need no login (REQUIREMENTS **NH-1**, **DP-7**).
- **Staff** (presenters, admins, auditors) log in with a password plus TOTP, or through OIDC SSO. They edit decks, run sessions, read results and administer the instance.

Each running session lives in memory in a `live.Room`, which is the single
source of truth. Votes are written to the database in batches, and aggregated
snapshots are broadcast every `live.broadcast_interval` (default 250 ms).
Uploaded images and fonts are stored in `data_dir/assets`. An append-only,
hash-chained audit log is kept in the database. At start-up the process
sandboxes itself (Landlock, seccomp, capabilities), inside a systemd unit or a
container that may also have AppArmor or SELinux.

## 3. Data-flow diagram and trust boundaries

```mermaid
flowchart LR
  subgraph TB1["TB1 Internet (untrusted)"]
    AUD["Participants<br/>(phones, anonymous)"]
    SCR["Big screen browser"]
  end
  subgraph TB2["TB2 Staff clients (authenticated, semi-trusted)"]
    PRE["Presenter / admin / auditor<br/>browser"]
  end
  subgraph TB3["TB3 Edge"]
    RP["Reverse proxy<br/>TLS, XFF<br/>deploy/nginx"]
  end
  subgraph TB4["TB4 Plenum process sandbox<br/>(systemd/container + AppArmor/SELinux + Landlock + seccomp)"]
    MW["HTTP middleware<br/>headers, auth, CSRF, RBAC, rate limits"]
    API["Handlers<br/>auth / content / live / admin"]
    ENG["Live engine<br/>Rooms, batch writer, SSE fan-out"]
    AUDL["Audit logger<br/>hash chain"]
  end
  subgraph TB5["TB5 Database"]
    DB[("SQLite / PostgreSQL / MariaDB")]
  end
  subgraph TB6["TB6 Filesystem"]
    FS[("data_dir: assets/, secret.key, tmp/<br/>/etc/plenum: config, secrets")]
  end
  subgraph TB7["TB7 Identity provider (external)"]
    IDP["OIDC IdP"]
  end
  MON["Monitoring<br/>(bearer token)"]

  AUD -- "join, answers, Q&A (HTTPS JSON),<br/>SSE snapshots" --> RP
  SCR -- "presenter SSE (cookie)" --> RP
  PRE -- "login, CRUD, control, uploads,<br/>exports (cookie + CSRF)" --> RP
  RP -- "HTTP + X-Forwarded-For" --> MW
  MON -- "/metrics, overview" --> MW
  MW --> API --> ENG
  API --> AUDL
  ENG -- "batched writes / loads" --> DB
  API -- "SQL (parameterised)" --> DB
  AUDL --> DB
  API -- "assets read/write" --> FS
  PRE -. "redirect (PKCE, state, nonce)" .-> IDP
  API -- "code exchange, JWKS (HTTPS)" --> IDP
```

| ID | Boundary | What crosses it | Main controls |
|---|---|---|---|
| TB1 → TB3 | Internet → edge | Anonymous audience traffic | TLS, request size limits at the proxy |
| TB2 → TB3 | Staff → edge | Cookies, CSRF tokens, uploads | TLS, Secure, HttpOnly and SameSite cookies |
| TB3 → TB4 | Proxy → process | HTTP with `X-Forwarded-For` | `trusted_proxies` decides whether XFF is honoured (`middleware.go: clientIP`) |
| TB4 internal | Middleware → handlers | Principal, permission | `requireAuth`, `requireLogin`, `requireMonitoring` |
| TB4 → TB5 | Process → database | SQL, credentials | Parameterised SQL, `dsn_file`, DB-side TLS and least-privileged DB user (operator) |
| TB4 → TB6 | Process → filesystem | Assets, temp files, key | Landlock read/write set, systemd `ProtectSystem=strict`, AppArmor/SELinux file rules |
| TB4 ↔ TB7 | Process ↔ IdP | Auth code, ID token, JWKS | PKCE S256, state, nonce, signature/issuer/audience/expiry checks (`auth/oidc.go`) |
| Process ↔ kernel | Syscalls | — | seccomp deny-list (in-process) plus an allow-list (systemd or container); no capabilities |

## 4. Assets

| Asset | Where | Security property | Value |
|---|---|---|---|
| A1 Staff credentials (password hashes, TOTP secrets, recovery codes) | `users` | Confidentiality, integrity | High |
| A2 Login session tokens and CSRF tokens | Cookie; `user_sessions` (hash) | Confidentiality | High |
| A3 MFA sealing key | `encryption_key_file` or `data_dir/secret.key` | Confidentiality | High |
| A4 Audience answers, Q&A text, form data (can contain personal data) | Memory (`Room`), `responses`, `questions` | Confidentiality, integrity, availability | Medium–High |
| A5 Result integrity (vote tallies, quiz scores) | Room memory, DB | Integrity | Medium (high for formal votes) |
| A6 Big-screen content (what the room sees) | Snapshots | Integrity (no offensive content), availability | Medium (reputation) |
| A7 Presentations, themes, assets (intellectual property, unreleased material) | DB, `data_dir/assets` | Confidentiality, integrity | Medium |
| A8 Audit trail | `audit_log`, stdout | Integrity, availability | High (compliance) |
| A9 Participant tokens | Cookie, `localStorage`; `participants.token_hash` | Confidentiality | Low–Medium |
| A10 Secrets (DB DSN, OIDC client secret, monitoring token) | `/etc/plenum/*_file` | Confidentiality | High |
| A11 Service availability during a live event | Process | Availability | High (time-critical) |
| A12 Join codes of active sessions | Big screen, overview API | Semi-public | Low |

## 5. Actors and attackers

| # | Actor | Capability | Motivation |
|---|---|---|---|
| T1 | **Curious participant** | Browser dev tools; reads API responses | Seeing quiz answers early, other people's answers, hidden results or speaker notes |
| T2 | **Ballot-stuffing script** | Automated HTTP clients, token reset, possibly many IPs | Skewing a poll, winning a quiz |
| T3 | **Troll** | One phone, free text | Offensive words or questions on the big screen |
| T4 | **Malicious presenter** (legitimate account) | Authenticated `presenter` role, uploads, deck import, theme editing | Reading other presenters' data, injecting script or CSS into audiences, attacking the server through parsers, raising their own privileges |
| T5 | **Compromised presenter account** | Stolen password or session | Same as T4, plus impersonation |
| T6 | **Network attacker** | On-path (conference Wi-Fi) or off-path | Stealing sessions, CSRF, downgrade, spoofing client IPs |
| T7 | **Malicious IdP response** | A forged or replayed callback, or a mis-issued token | Logging in as someone else, linking accounts, gaining a higher role |
| T8 | **Insider DBA / backup reader** | Read or write access to the database or backups | Reading answers, tampering with results, erasing audit entries |
| T9 | **Supply chain** | A compromised Go module, npm package or base image | Code execution in the build or at runtime |
| T10 | **External scanner / DoS actor** | Floods, slow connections, code guessing | Disrupting a live event, finding active sessions |

---

## 6. STRIDE analysis per component

Residual risk is the risk after the listed mitigations.

### 6.1 Audience API (`/api/v1/join/{code}/*`, `handlers_live.go`, `live/room.go`)

| STRIDE | Threat | Mitigation | Residual |
|---|---|---|---|
| S | A participant impersonates another participant | 256-bit random token; only `SHA-256` stored; the participant must belong to this room (`Room.Participant` checks `SessionID`); `HttpOnly` cookie scoped to `/api/v1/join/<code>` | Low |
| S | A new identity is created per vote (token reset) | Per-IP join limit (`limits.join_per_minute`), submit limit per participant and per IP (`server.go`, `ratelimit.go`) | **Medium**: needs many IPs; see [§7.1](#71-vote-flooding--ballot-stuffing) |
| T | Forged payloads: unknown options, out-of-range ratings, extra fields | `slides.ValidatePayload`: allow-listed IDs, ranges and kinds, `DisallowUnknownFields` | Low |
| T | Voting on a slide that is not active, locked, or past the quiz deadline | `Room.Submit` checks the current slide (unless self-paced), `Locked`, and the deadline with 1.5 s grace | Low |
| T | A cross-site page makes a participant's browser vote | `SameSite=Lax` cookie; JSON content type required (preflight); token in `localStorage` is used as `Bearer` | Low |
| R | A participant denies having posted offensive text | By design there is **no** IP or identity logging for participants. The presenter can hide the question. | Accepted (privacy over attribution) |
| I | Quiz answers leak before reveal | `slides.PublicConfig` strips `correct` and notes; `redactUnrevealedQuiz` clears `correct`, `points` and `time_ms` in `/me` and in answer responses | Low |
| I | Hidden results, unmoderated questions or speaker notes leak | `audienceSnapshotLocked` includes results only if `show_results_to_audience` and the results are revealed (or a leaderboard or correct answer is shown), and only `approved`/`answered` questions; notes are never sent | Low |
| I | Self-paced deck fetched without joining | `/deck` requires a participant **and** `self_paced` | Low |
| D | Join, submit or stream flooding | Token-bucket limits, `max_streams_per_ip`, `max_participants`, bounded limiter maps (fail closed at 100k keys) | Medium (distributed sources) |
| E | A participant reaches presenter functions | The audience routes have no access to presenter routes; presenter routes require a cookie session, a permission and CSRF | Low |

### 6.2 Staff authentication and sessions (`handlers_auth.go`, `middleware.go`, `internal/auth`)

| STRIDE | Threat | Mitigation | Residual |
|---|---|---|---|
| S | Password guessing or credential stuffing | argon2id (`t=3, m=64 MiB, p=2`); limits per IP and per account; lockout after 10 failures; policy with minimum length 12 | Low–Medium |
| S | Account enumeration | Uniform `401`; dummy-hash timing equalisation for unknown, locked and SSO-only accounts | Low |
| S | Session theft | 256-bit token, stored hashed; `HttpOnly`; `Secure` and HSTS when TLS is on; idle and absolute TTL; revocation on password, role, disable and MFA reset | Low (Medium if deployed without TLS) |
| S | TOTP replay or brute force | Per-user last-step tracking; `mfa:<user>` rate limit (10/min) | Low. Replay state is in memory and is reset on restart. |
| T | CSRF on state-changing routes | `X-CSRF-Token` synchronizer token, constant-time comparison; `SameSite=Lax`; JSON-only bodies (`csrfSafe`, `decode`) | Low |
| R | A user denies a login or change | `auth.*` and `user.*` audit events with IP, request ID and outcome | Low |
| I | MFA secrets in a DB dump | AES-256-GCM sealed (`auth.Sealer`); key file kept separately | Low if the key is outside `data_dir`, otherwise Medium |
| D | Locking out a known admin by sending wrong passwords | Per-account rate limit (10/min) slows it but does not prevent it; lockout is time-boxed (15 min) | **Medium**: accepted; use SSO for admins and `plenum user` CLI recovery |
| E | Bypassing MFA enrollment for a required role | `needsMFA` blocks every `requireAuth` route until the user verifies or enrolls; MFA cannot be disabled for required roles | Low |

### 6.3 Authorisation and content API (`routes.go`, `handlers_content.go`, `handlers_admin.go`)

| STRIDE | Threat | Mitigation | Residual |
|---|---|---|---|
| E | A presenter calls admin routes | `requireAuth(perm)` with the `auth.Roles` table; denials audited (`TestSecurity_RBAC_*`) | Low |
| E | IDOR on presentations, slides, sessions, themes or assets | Owner checks with `404` for foreign objects; slide must belong to the presentation; 96-bit IDs (`TestSecurity_IDOR_CrossUserAccess`) | Low |
| E | An admin removes themselves or changes their own role by accident | Self-role change, self-disable and self-delete are refused | Low |
| T | Stored XSS through slide text | Svelte escapes text; CSP `script-src 'self'`; `CleanText` strips control and format characters | Low |
| T | CSS injection through themes | `ValidateTheme` allow-lists (colours, fonts, enums); `SafeURL` excludes quotes and parentheses | Low |
| T | `javascript:` or `data:` URLs in images or video | `SafeURL` accepts only asset paths or plain `https://`; video must be `https://` | Low |
| I | Theme or asset enumeration | Asset IDs are 96-bit random; `GET /assets/{id}` is public **by design**, because audiences need it | Low (unlisted, not secret) |
| D | Oversized bodies or decks | `max_body_bytes`, `MaxDeckBytes` 2 MiB, 300 slides, count limits per type | Low |

### 6.4 Imports and generators (`slides/deck.go`, `slides/generate.go`)

| STRIDE | Threat | Mitigation | Residual |
|---|---|---|---|
| D | YAML alias bomb or deep nesting | 2 MiB cap; `yaml.v3` excessive-aliasing guard; every slide normalised | Low |
| D | PPTX zip bomb | At most 2000 parts, 4 MiB per part, 64 MiB in total; `archive/zip` enforces declared sizes; strict XML with depth limit 256 | Low |
| T | A crafted deck injects unknown fields or invalid settings | `Normalize` and `NormalizeSettings` re-encode from typed structs | Low |
| E | XXE or entity expansion in PPTX XML | Go's `encoding/xml` does not resolve external entities | Low |

### 6.5 Uploads (`handleUploadAsset`, `handleGetAsset`)

| STRIDE | Threat | Mitigation | Residual |
|---|---|---|---|
| T | Polyglot or HTML uploaded as an "image" | Magic-byte sniffing; the MIME type must also be in `allowed_types`; served with the sniffed type, `nosniff`, and `CSP: default-src 'none'; sandbox` | Low |
| E | Malicious font or image exploits a browser parser | Not parsed on the server; browsers sanitise fonts (OTS) and sandbox image decoding; only staff can upload | **Medium** (client-side zero days are out of our control) |
| D | Disk filling | `max_upload_bytes` per file; **no per-user quota** | Medium (authenticated users only) |
| I | Path traversal | The storage name is a random ID; the original filename is kept for display only | Low |

### 6.6 Live engine and SSE (`internal/live`, `handlers_live.go: stream`)

| STRIDE | Threat | Mitigation | Residual |
|---|---|---|---|
| D | Many idle or slow SSE clients (slow loris) | `max_streams_per_ip` cap; 16-message buffer per subscriber, with messages **dropped** for slow clients (metric `plenum_dropped_messages_total`) so one client never blocks the room; 15 s write deadline per frame; heartbeat every 20 s; `ReadHeaderTimeout` 10 s, `ReadTimeout` 15 s, `MaxHeaderBytes` 64 KiB; `LimitNOFILE`/`TasksMax`/`MemoryMax` in systemd | Medium (distributed sources) |
| D | A vote storm overloads the database | Write-behind batch writer (one transaction per 200 ms or 2000 ops); coalesced broadcasts | Low (measured: see ARCHITECTURE) |
| T | Inconsistent results after a crash | Snapshots are full and idempotent; the room is rebuilt from the DB after a restart | **Medium**: votes still queued in the batch writer (≤ 200 ms) are lost on a hard crash |
| I | A presenter snapshot reaches the audience | Subscribers are tagged `presenter`; separate snapshot builders; the presenter stream requires a session that owns the session or holds `presentation:all` | Low |

### 6.7 OIDC (`auth/oidc.go`, `handleOIDCCallback`)

| STRIDE | Threat | Mitigation | Residual |
|---|---|---|---|
| S | Forged or replayed callback (login CSRF, code injection) | `state` bound to the `plenum_oidc` cookie; PKCE S256 verifier; nonce checked in the ID token; cookie cleared after use | Low |
| S | Forged ID token | Signature (JWKS), issuer, audience and expiry checked by `go-oidc` | Low |
| S | Account takeover through an unverified e-mail claim | Linking to an existing local account requires `email_verified=true` | Low |
| E | An IdP group claim escalates a role | Only configured `role_mapping` entries are used; highest rank wins; changes audited (`user.role_sync`) | Medium (trust in the IdP is inherent) |
| E | Someone outside the organisation signs in through a multi-tenant IdP | `allowed_domains`; `auto_provision: false` option | Low if configured, otherwise **Medium** |
| S | The IdP falsely asserts MFA (`amr`/`acr`) | `trust_idp_mfa: false` makes Plenum's own TOTP required as well | Operator choice |

### 6.8 Database and storage (`internal/store`)

| STRIDE | Threat | Mitigation | Residual |
|---|---|---|---|
| T | SQL injection | Only parameterised queries (dialect rewrite of `?`); MySQL `multiStatements=false` | Low |
| I | A DB dump reveals tokens or secrets | Session, participant and recovery tokens are stored as SHA-256 hashes; TOTP secrets are sealed; passwords use argon2id | Low |
| I | A DB dump reveals answers | **Not encrypted at the application level.** Rely on disk or DB encryption and retention. | Medium (T8) |
| T | An insider DBA alters results | No application-level integrity protection for responses | **Medium**: accepted; see [§9](#9-accepted-risks-and-open-items) |
| D | SQLite write contention | WAL, `busy_timeout` per connection, at most 4 connections, batch writer | Low |

### 6.9 Audit trail (`internal/audit`)

| STRIDE | Threat | Mitigation | Residual |
|---|---|---|---|
| T | An entry in the middle of the log is edited or deleted | SHA-256 hash chain; `plenum audit verify` and `/admin/audit/verify` | Low |
| T | The whole chain is rewritten, or the newest entries are truncated (insider) | Not detectable in-database (the chain has no key or anchor); mitigation is `log_to_stdout` shipped off-host | **Medium** |
| R | An admin denies an action | Actor, IP, request ID and change set recorded | Low |
| D | Audit write failure | Logged and returned to the caller; the operation is **not** blocked (availability over completeness) | Low–Medium |

### 6.10 Process, host and deployment (`internal/hardening`, `deploy/*`)

| STRIDE | Threat | Mitigation | Residual |
|---|---|---|---|
| E | A memory-safety bug or RCE leads to shell access | Pure Go (`CGO_ENABLED=0`); seccomp blocks `execve`, `ptrace`, `mount`, `bpf`, set-id calls and similar; `NoExecPaths`; AppArmor `deny /** x`; distroless image without a shell | Low |
| I | A compromised process reads other files | Landlock read set (config, TLS, CA bundles and similar); `ProtectSystem=strict`, `ProtectHome`; AppArmor/SELinux file rules | Low |
| E | Privilege escalation through capabilities or setuid | `no_new_privs`, empty capability sets, `RestrictSUIDSGID`, `SecureBits=noroot-locked`, irreversible privilege drop check | Low |
| D | Mis-layered sandbox: the in-process layers fail under the shipped systemd unit or container profile | The status is visible in the overview; `strict` mode refuses to start | **Medium** until the operator fixes it (see SECURITY §2.8) |
| T | Supply chain (T9) | Pinned `go.sum` and `package-lock.json`; `npm ci`; `make security` (govulncheck, gosec, npm audit); minimal runtime dependencies (the UI has two runtime npm packages) | Medium (industry-wide) |

### 6.11 Exports and monitoring

| STRIDE | Threat | Mitigation | Residual |
|---|---|---|---|
| T | Spreadsheet formula injection (CWE-1236) through answers | `export.SafeCell` prefixes `= + - @ \t \r` with `'` | Low |
| I | Export de-anonymises participants | Pseudonyms `P-xxxxxx` per session; no tokens or IPs | Low (free text may still identify people) |
| I | The monitoring token leaks join codes and titles of active rooms | The token holder is trusted by design; it must be at least 16 characters; constant-time comparison | Low–Medium |

---

## 7. Abuse cases specific to live polling

### 7.1 Vote flooding / ballot stuffing

- **Attack.** A script joins (`POST /join/{code}`), votes, discards its token and repeats.
- **Controls.**
  - Each new identity costs one join token per IP (30/min by default).
  - Each vote is limited per participant and per IP (120/min).
  - Multiple votes on one slide need `allow_change` or a word-cloud entry limit.
  - The presenter sees `participants` rise sharply on the presenter view.
  - `/metrics` exposes `plenum_joins_total` and `plenum_votes_total`.
- **Rate for a single IP.** With defaults, a single IP can add about 30 extra ballots per minute.
- **Residual: Medium.** An attacker with N addresses gets about 30·N ballots per minute. The per-IP limits must be generous because of classroom NAT. Formal or binding votes need authenticated participation, which is not implemented ([ROADMAP.md](ROADMAP.md)).

### 7.2 Q&A spam and offensive content on the big screen

- **Attack.** A troll posts slurs, or posts many questions.
- **Controls.**
  - At most 20 questions per participant, plus the submit rate limit.
  - Text is cleaned and capped at 280 characters.
  - The profanity filter masks listed words in Q&A, nicknames, word clouds and open text.
  - **Moderation mode** keeps questions `pending` and invisible until the presenter approves them.
  - The presenter can hide a question (audited), blank the screen (`B`), or lock the slide.
  - Results can be hidden until the presenter reveals them.
- **Residual: Medium** without moderation and **Low** with it. The default list is short and covers English and the four Nordic languages. Whole-word matching can be evaded with spacing, homoglyphs or leetspeak. Further words can be added with `extra_blocked_words`. For word clouds there is no pre-moderation queue (only reveal, reset and hide).

### 7.3 Join-code guessing

- **Code space.** Codes are drawn uniformly by `crypto/rand` (`live.Engine.NewCode`), and a code starting with `0` is redrawn. For the default 6 digits this gives **9 × 10⁵ = 900 000** possible codes. With *k* active sessions, one guess succeeds with probability *k* / 900 000.

  | `code_length` | Code space | Expected guesses to hit one of 10 active rooms |
  |---|---|---|
  | 6 (default) | 900 000 | 45 000 |
  | 8 | 90 000 000 | 4 500 000 |
  | 10 (maximum) | 9 000 000 000 | 450 000 000 |

- **Rate limits.** `GET /api/v1/join/{code}` is limited per IP by the join limiter (30/min). At that rate, 45 000 guesses take about **25 hours** from one IP. `/stream` and `/state` are limited to 120/min.
- **Guard on every audience route.** Every `/api/v1/join/{code}…` handler resolves the code through one function (`audienceRoom`) that charges each **miss** (unknown or malformed code) to a per-IP budget, `limits.code_misses_per_minute` (default 20). Once spent, all code lookups from that IP get `429` until the budget refills. From one IP, finding one of 10 active rooms then takes about 45 000 / 20 ≈ 2 250 minutes (≈ 37 hours) on average. A distributed attacker with many IPs still scales linearly; raise `code_length` for confidential meetings.
- **Impact.** The attacker becomes an ordinary participant in a meeting they were not invited to. They can see the audience view and post answers. They cannot see presenter data. Codes stop working when the session ends (only **active** sessions resolve).
- **Residual: Low–Medium** for confidential meetings (distributed guessing), **Low** otherwise. Further mitigations:
  - raise `live.code_length`
  - add a rate limit at the reverse proxy (for example nginx `limit_req` on `/api/v1/join/`)
  - end sessions promptly (`session_expiry` is a safety net)

### 7.4 Slow-loris and SSE exhaustion

- **Attack.** The attacker opens thousands of SSE streams, or reads them very slowly.
- **Controls.**
  - At most `max_streams_per_ip` (50) concurrent streams per IP, and 120 stream opens per minute per IP.
  - Each subscriber has a 16-frame buffer, and frames are dropped (not queued) for slow readers.
  - Each write has a 15 s deadline, after which the connection is closed.
  - The server sets `ReadHeaderTimeout` 10 s and `ReadTimeout` 15 s. `WriteTimeout` is 0 because SSE is long-lived; the deadline is set per frame instead.
  - systemd sets `LimitNOFILE=65536`, `TasksMax`, `MemoryMax` and `CPUQuota`.
  - nginx keeps a 1 h read timeout on stream locations only.
- **Residual: Medium.** There is no global cap on streams across IPs, so a distributed attack is bounded only by file descriptors and memory. Network-level DDoS protection is the operator's responsibility.

### 7.5 Zip bombs in PPTX import

- **Attack.** A presenter uploads a small `.pptx` that expands to gigabytes.
- **Controls.**
  - The upload is capped at `max_upload_bytes × 4`, and multipart data spills to `data_dir/tmp` above 8 MiB.
  - At most 2000 zip entries.
  - Each part's declared size is at most 4 MiB, the declared total is at most 64 MiB, and Go's `archive/zip` errors if a part decompresses beyond its declared size.
  - Only slide and notes XML parts are opened.
  - XML is parsed with a depth limit of 256 and a cap of 4000 characters per paragraph.
- **Residual: Low.** Only authenticated presenters can upload, and the work per request is bounded.

### 7.6 Malicious YAML deck

- **Attack.** A billion-laughs alias bomb, deep nesting, NaN or Inf values, non-string keys, unknown fields, CSS or `javascript:` payloads.
- **Controls.**
  - 2 MiB cap; `yaml.v3` aliasing guard.
  - Typed re-encoding via `toJSONCompatible`, then `Normalize`; `DisallowUnknownFields`.
  - Allow-lists for enumerated values and `SafeURL`.
  - At most 300 slides.
  - The corpus in `internal/slides/testdata/decks/invalid/` (`css_injection.yaml`, `javascript_image.yaml`, `nan.yaml`, `unknown_field.yaml` and others).
- **Residual: Low.**

### 7.7 Malicious fonts and images

- **Attack.** A presenter uploads a crafted font or image that targets the font or image decoder in audience browsers, or a polyglot file.
- **Controls.**
  - The file type comes from magic bytes and must be on the allow-list.
  - Files are never parsed on the server.
  - Files are served with `nosniff` and a `sandbox` CSP, so a polyglot is never rendered as HTML.
  - Browsers apply font sanitisation.
- **Residual: Medium.** A zero-day in a browser decoder reaches every participant. Server-side re-encoding or sanitisation is not implemented. Remote `https://` images and fonts are allowed by CSP, which also exposes participants' IP addresses to third-party hosts.

---

## 8. Risk register

| ID | Risk | L | I | Residual | Owner action |
|---|---|:-:|:-:|---|---|
| R1 | Ballot stuffing from many IPs | M | M | **Medium** | Accept for informal polls; do not use for binding votes |
| R2 | Offensive content on the big screen | H | M | **Medium** (Low with moderation) | Enable Q&A moderation and extend the word list |
| R3 | Join-code enumeration (distributed, many IPs) | L | L–M | **Low–Medium** | Per-IP miss budget is built in; raise `code_length` for confidential meetings |
| R4 | Distributed SSE / DoS during a live event | L–M | H | **Medium** | Edge DDoS protection; size `max_streams_per_ip` |
| R5 | In-process sandbox layers fail under a modified unit or profile | L | M | **Low** | The shipped unit, seccomp profile and SELinux policy allow the start-up calls; check the overview before enabling `strict` |
| R6 | Insider rewrites the audit chain or results | L | H | **Medium** | Ship audit logs off-host; separate DB admin duties |
| R7 | Admin lockout by wrong-password flooding | M | L | **Low–Medium** | SSO for admins; recover with the CLI |
| R8 | Votes lost on a hard crash (≤ 200 ms batch) | L | L | **Low** | Accept |
| R9 | Browser decoder exploit through an uploaded font or image | L | H | **Medium** | Restrict `allowed_types` (for example drop fonts) |
| R10 | Third-party media leaks participant IPs | M | L | **Low–Medium** | Prefer uploaded assets |
| R11 | TOTP replay window after a restart | L | M | **Low** | Accept |
| R12 | Supply-chain compromise | L | H | **Medium** | `make security` in CI; pin base images by digest |
| R13 | Disk filled by uploads (no quota) | L | M | **Low** | Monitor disk; staff-only |
| R14 | Deployment without TLS or `trusted_proxies` | M | H | **Medium** | Production checklist (SECURITY §5) |

## 9. Accepted risks and open items

**Accepted by design**

- No participant login (**DP-7**), which means stuffing is limited, not prevented (R1).
- No participant IP or identity logging, which means no attribution of abusive posts.
- The audit chain has no key, so in-database rewrites are not detected (R6). Off-host shipping is the control.
- Monitoring-token holders can see active join codes.
- Write-behind batching can lose up to about 200 ms of votes in a hard crash (R8).

**Open items** (fix or track in [ROADMAP.md](ROADMAP.md))

1. ~~Unthrottled join-code oracle~~ — fixed: per-IP miss budget on every audience route (R3).
2. ~~Shipped systemd unit / container seccomp profile / SELinux policy blocked the in-process sandbox~~ — fixed: they now allow `capset`, `seccomp`, `landlock_*` (and `execve` for the container entrypoint) (R5).
3. Exercise the container seccomp profile under a real runtime in CI.
4. A global stream cap and per-user upload quota (R4, R13).
5. Larger curated profanity lists and a pre-moderation queue for word clouds (R2).
6. Persistent TOTP replay state, for multi-instance use and across restarts (R11).
7. Horizontal scaling. The audit chain and TOTP replay state assume a single process.
8. WebAuthn, CAPTCHA or proof-of-work for audiences, a DPA template, and an audit anchor (for example periodic signed checkpoints).
9. ~~`monitoring.pprof_listen` not implemented~~ — implemented, loopback-only.
