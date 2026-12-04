# Architecturally significant requirements

Each requirement lists its rationale, the decision taken, and how it is verified.

## ASR-1 Burst load on slide change

* **Requirement:** when the presenter moves to the next question, every participant (thousands of them) receives it and votes within a few seconds. The server must stay responsive, and the big screen must keep updating smoothly.
* **Rationale:** this is the defining load pattern of live polling. Load is spiky, not steady.
* **Decisions:**
  * Votes are aggregated in memory in the server's single live session.
  * Snapshots are broadcast on a fixed tick (`live.broadcast_interval`, 250 ms) rather than once per vote, and each frame is encoded once per audience and shared by all subscribers.
  * Database writes are batched (one transaction per 500 ms or 1000 operations).
  * Subscriber buffers hold one frame with "latest wins" semantics.
* **Verification:**
  * concurrency tests with thousands of simulated voters in `internal/live` and `internal/server`;
  * `cmd/plenum-loadtest` (thousands of SSE clients plus voters);
  * metrics `plenum_live_broadcasts_total`, `plenum_live_dropped_frames_total`, `plenum_live_write_queue_depth` and `plenum_http_request_duration_seconds`.

## ASR-2 Unreliable networks

* **Requirement:** conference Wi-Fi drops connections. Participants must reconnect automatically without losing their vote, and the client must stay light.
* **Decisions:**
  * Server-Sent Events, which reconnect natively (`retry: 1500` plus client jitter).
  * Every frame is a full snapshot, so there is no state to resynchronise.
  * The participant token is persisted in the browser and re-presented on join, which restores identity and `MyAnswers`.
  * Answers are idempotent upserts keyed by participant, so retries are safe. The server answers `busy` with `Retry-After` instead of failing silently.
  * The web app is small, with self-hosted fonts and no third-party requests.
* **Verification:** resilience tests (stream closed mid-session, re-join with an old token, retried answers); frontend unit tests of the reconnect and retry logic.

## ASR-3 Single source of truth

* **Requirement:** the presentation's current state has exactly one authoritative copy, so a newly joined participant immediately sees the right question.
* **Decision:** one `live.Session` per presentation in the server process. Presenter commands mutate it, and its state is persisted (`live_state`) for restart recovery.
* **Verification:** a late-join test asserts that the first frame shows the current slide; a restart test reloads state and results from the database.

## ASR-4 Latency budget

| Path | Target (p95, single node) |
|---|---|
| Answer → acknowledged | < 50 ms |
| Answer → visible on the big screen | ≤ 1 broadcast interval + network (≈ 300–500 ms) |
| Presenter "next" → phones updated | ≤ 1 interval |

* **Verification:** HTTP latency histogram; load test report.

## ASR-5 Availability during a session

* **Requirement:** a database hiccup must not end a live session.
* **Decision:** the session is served from memory, and writes queue up to 65 536 operations. When the queue is full, Plenum refuses answers explicitly (`busy`). `/readyz` reflects the database state. Shutdown is graceful: streams end, then the queue is flushed and state saved.
* **Verification:** resilience tests with a failing store (writes fail and are counted, the session keeps serving); shutdown flush test.

## ASR-6 Security by default

* **Requirement:** safe to expose on the Internet. Hardening as required by the brief: SELinux, AppArmor, seccomp, Landlock, capabilities, systemd, defensive programming.
* **Decision:** layered controls (see [SECURITY.md](SECURITY.md)): in-process sandbox after bind, a hardened systemd unit, MAC profiles, RBAC, MFA, OIDC, audit, strict CSP, strict input handling.
* **Verification:**
  * security test cases (CSRF, IDOR, authz matrix, CSP headers, injection, upload validation, formula injection, token forgery, replay);
  * sandbox subprocess tests asserting that `execve` and out-of-policy file access fail;
  * `systemd-analyze security`.

## ASR-7 Privacy and GDPR

* **Requirement:** data minimisation, retention, a processor agreement, data residency (EU/Sweden).
* **Decision:** by default no participant personal data (not even IP addresses) is persisted, and the opt-in exam and LMS modes store pseudonyms; pseudonymous exports; configurable retention purge; erase-results; fully self-hostable, with outbound calls only to services the operator configures (database, IdP, mail, cluster bus, AI providers, learning platforms, Google for the signed-in import).
* **Verification:** tests that participants' tables hold no IP or user-agent columns, that the purge deletes old rows, and that exports contain pseudonyms only.

## ASR-8 Accessibility

* **Requirement:** WCAG 2.1 AA, which public procurement in Sweden often requires (DOS-lagen / EN 301 549).
* **Decisions:**
  * All 39 themes are machine-checked for contrast: text 4.5:1 and non-text 3:1.
  * Semantic HTML, keyboard operation, focus visibility and ARIA live regions for results and confirmations.
  * `prefers-reduced-motion` is respected, and touch targets are at least 44 px.
  * A high-contrast theme and the Atkinson Hyperlegible font are available.
* **Verification:** `internal/theme` contrast tests; frontend a11y checks; manual audit (see the [roadmap](ROADMAP.md)).

## ASR-9 Internationalisation

* **Requirement:** English, Swedish, Norwegian, Danish and Finnish.
* **Decision:** UI strings live in per-language JSON catalogues with identical keys. Generated questions are phrased per language. The profanity filter and stop-word lists cover all five languages. Nordic characters are kept when folding text, and CSV exports carry a byte order mark so Excel shows them correctly.
* **Verification:** a key-parity test across catalogues; encoding tests (å ä ö æ ø, emoji, combining marks).

## ASR-10 Portability

* **Requirement:** the target is Linux; development must work on macOS.
* **Decision:** pure Go with `CGO_ENABLED=0` (including the SQLite driver). Linux-specific hardening sits behind build tags with a no-op on other platforms, where `required` fails closed.
* **Verification:** CI builds for linux/amd64, linux/arm64 and darwin.

## ASR-11 Database portability

* **Requirement:** SQLite, MariaDB and PostgreSQL.
* **Decision:** one schema with dialect type tokens, `?` placeholders rebound for PostgreSQL, dialect-specific upserts, timestamps as Unix milliseconds, documents as JSON text.
* **Verification:** the store test suite runs on SQLite always, and on PostgreSQL and MariaDB when `PLENUM_TEST_POSTGRES_DSN` / `PLENUM_TEST_MYSQL_DSN` are set (in CI they are).

## ASR-12 Operability

* **Requirement:** health, monitoring and overview APIs; audit trails; simple configuration.
* **Decision:**
  * `/healthz`, `/readyz` and `/metrics` (Prometheus), plus the admin overview API.
  * Structured JSON logs with request IDs.
  * A single YAML file that rejects unknown keys and supports secrets from files.
  * `plenum config check`, `plenum healthcheck` and systemd notify.
* **Verification:** tests for config validation, health endpoints and the metrics format.

## ASR-13 Ease of use (product quality attribute)

* **Requirement:** a participant can vote in under 10 seconds, and a presenter can go from an empty presentation to the first question in under a minute.
* **Decisions:**
  * no participant login by default (exam mode and LMS launches are opt-in);
  * numeric codes that tolerate spaces and hyphens, plus a QR code;
  * a starter question in every new presentation;
  * templates;
  * sensible defaults.
* **Verification:** end-to-end UI tests of the join → vote flow; usability sessions.
