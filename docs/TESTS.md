# Testing

Plenum treats tests as part of the product. A live session cannot be repeated, so the suite concentrates on bursts, broken input, hostile input and failure modes.

## Running the tests

```bash
make test               # go vet + go test -race ./... + coverage floor + frontend unit tests
go test ./...           # quick run
go test -race ./...     # with the race detector (needs cgo for -race only; the product is built without cgo)
scripts/coverage.sh     # coverage profile for internal/... and enforcement of the 90 % floor
cd web && npm test      # frontend unit tests (vitest) with coverage thresholds
node scripts/pwa-smoke.js ./plenum   # browser smoke test of the offline app shell (needs Playwright and a built binary)
PLENUM=./plenum scripts/tls-scripts-test.sh   # TLS certificate scripts (make test-tls-scripts)
```

`scripts/tls-scripts-test.sh` checks the certificate scripts: names, validity and key modes of self-signed certificates, a local CA that is made once and reused, rejected names and options, and, with a fake certbot, the arguments passed to certbot, the deploy hook (copies with the right modes, acts only on its own certificate, reloads) and the validation of domains. With `PLENUM=` it starts a server with a generated certificate and reaches it over HTTPS through the local CA. CI runs it on Linux and macOS (the Let's Encrypt part on Linux only).

`scripts/pwa-smoke.js` starts its own server, joins a poll in headless Chromium, stops the server, answers and reloads: the service worker must serve the participant page with the last question and the queued answer, operator pages must not be served from it, and the answer must arrive once the server is back. The realtime and remote features are covered by Go tests: WebSocket handshake, origin rejection, per-address and stream limits, read-only and size limits, keepalive and `bye` (`internal/server/ws_test.go`); remote link creation, allow-listed actions, forged/expired/revoked tokens, revocation across restarts and loss of rights (`remote_test.go`); projector settings validation and authorisation, PWA headers and CSP (`projector_test.go`); and contrast of every boosted theme (`internal/theme/projector_test.go`). Analytics over time are covered by `internal/analytics` (session assignment by time, every question type, rounds and cohorts, deltas, small-group suppression, formula-safe sheets, trend bounds), `internal/store/runsessions_test.go` (sequence numbers under concurrency, the migration backfill, erase and retention purge) and `internal/server/analytics_test.go` (the session lifecycle from start/stop/reset, compare/trend/export, RBAC with analysts and foreign presenters, CSRF, IDOR, malformed references and bodies, database failures).

### Coverage floor: 90 %

`scripts/coverage.sh` runs `go test -covermode=atomic -coverpkg=./internal/... -coverprofile=coverage.out ./...`, prints the per-function report and **fails if the total is below 90 %**. CI runs it on every push. `cmd/` and `web/` (the embed shim) are excluded because they only wire things together; their behaviour is covered through `internal/app`. The frontend's `web/src/lib` (pure logic: reconnect and backoff, the offline answer queue with its storage adapters, word-cloud layout, formatting, i18n, API client) has its own 90 % threshold in the vitest configuration.

### Database matrix

The store and integration suites always run on SQLite. Set these variables to run the same suites against real servers (CI does this with service containers):

```bash
export PLENUM_TEST_POSTGRES_DSN='postgres://plenum:plenum@localhost:5432/plenum_test?sslmode=disable'
export PLENUM_TEST_MYSQL_DSN='plenum:plenum@tcp(localhost:3306)/plenum_test'
go test ./internal/store/... ./internal/server/...
```

Each test creates and drops its own tables or database, so the suites can be run repeatedly.

## Test categories and naming

Tests are grouped by category in their names: `Test<Unit>_<Category><Case>`. For example `TestClean_WhitespaceCollapses`, `TestRespond_BoundaryMaxEntries`, `TestJoin_MalformedJSON`. Run one category across the codebase with `-run`:

```bash
go test ./... -run '_Boundary'
go test ./... -run '_Security'
go test -race ./... -run '_Concurrency'
```

| Category | Run with | What it covers | Examples |
|---|---|---|---|
| **Negative** | `_Negative` | Operations that must fail cleanly | Answering a locked or non-current slide; a presenter editing someone else's presentation; disabled users; wrong TOTP code; unknown template |
| **Logical** | `_Logic` | Business rules | Borda ranking scores; quiz scoring curve (100 % → 50 %); leaderboard ties share a rank; upvote ordering (unanswered first); rounds on reset; auto-reveal at the deadline |
| **Regression** | `_Regression` | Bugs once found, pinned forever (`internal/server/categories_test.go`) | ServeMux pattern conflict between `GET /` and `/api/`; slide ids lost on import/duplicate; invisible-character classification; stretched profanity ("fuuuuuck"); common password bases ("Password2024!"); XLSX leading zeros; quiz answers cannot be changed |
| **Boundary values** | `_Boundary` | Exact limits ± 1 | `max_entries`, `max_length`, scale 0/1 and 2/10, 30 vs 31 options, 200 vs 201 slides, code length 4 and 12, quiz time 5 and 300 s, body limits, password minimum length, 32-rune nickname |
| **Malformed input** | `_Malformed` | Broken syntax | Bad JSON, trailing data, unknown fields, wrong content type, invalid YAML config, corrupt PPTX/ZIP/XML, bad hex colours, malformed `X-Forwarded-For`, bad tokens |
| **Truncation** | `_Truncation` | Inputs cut off or shortened | Rune-safe truncation of titles and answers (never splits UTF-8), Excel 32767-character cells, truncated JSON bodies, truncated signed tokens, truncated PPTX archives, shortened decoder error messages |
| **Unexpected data** | `_Unexpected` | Well-formed but wrong | Answer fields for another slide type, numbers instead of strings, `null` arrays, out-of-range numbers, duplicate option/slide ids, unknown slide types and themes, quiz answers that are not options, `javascript:`/`http:` image URLs, CSS in colour fields |
| **Encoding** | `_Encoding` | Unicode and charsets | å ä ö æ ø, Finnish text, emoji and ZWJ sequences, combining marks, full-width forms, homoglyph folding, invalid UTF-8, CSV byte order mark, XML-illegal characters in XLSX |
| **Whitespace** | `_Whitespace` | Spaces of all kinds | Leading/trailing/inner whitespace, tabs, CR/LF, NBSP in join codes, blank answers, newline collapsing in open text |
| **Size / resource** | `_Size` | Bounded memory and CPU | The per-session idempotency-key memory stays at its bound; huge bodies → 413; zip-bomb and oversized PPTX; more distinct words than the cloud limit (top 120 sent) and the 300-answer feed cap; per-slide entry cap; rate-limiter key eviction; write queue full → `busy`; `max_streams` → 503; 200-slide decks and 5 MiB images on every database |
| **Concurrency** | `_Concurrency` (run with `-race`) | Parallel access | The same idempotency key sent in parallel is applied once; 2 000 goroutines joining and voting while 50 subscribers read and the ticker broadcasts (no lost votes, every write persisted); SSE connect/disconnect storms (no leaked streams or subscribers); 50 concurrent session loads (single flight); concurrent writers on all three databases; limiter under contention |
| **Determinism** | `_Determinism` | Same input → same output | Theme extraction, question suggestions, word ordering on ties, leaderboard order, `FunName`, the generated CSS, export row order |
| **Corpus** | `_Corpus` | Table-driven data sets in `testdata/` | Profanity true and false positives per language (including Scunthorpe cases such as "Dick Smith", "kukka", "fitting"); real-world-like outlines and transcripts; PPTX samples; a config corpus of valid and invalid files |
| **Edge** | `_Edge` | Unusual but legal | Empty presentation, presenting a content-only deck, last-slide "next", reset of a non-current slide, a participant who joined before a restart, audience pace with quizzes excluded |
| **Resilience / graceful degradation** | `_Resilience` | Failure handling | Database down → `/readyz` 503 while live sessions keep serving; failing batch → per-op retry; stream closed by the server (`bye`) → client re-joins; OIDC discovery outage → redirect with `sso_unavailable`; Landlock/seccomp unavailable in `best_effort` |
| **Security** | `_Security` | Attacks | CSRF (missing or wrong token, foreign Origin), IDOR across owners → 404, RBAC matrix for every route, token forgery and cross-presentation replay, TOTP replay, lockout, timing equaliser, CSP and security headers, SVG upload refused, formula injection, bidi override stripping, `X-Forwarded-For` spoofing from untrusted peers, query-string tokens never logged, no internal errors leaked on database faults, sandbox subprocess tests (`ptrace`/`execve` → EPERM, files outside the allow-list unreadable under Landlock) |

### Fuzzing

Go native fuzz targets cover parsers and sanitisers:

```bash
go test ./internal/textutil -fuzz=FuzzClean -fuzztime=30s
go test ./internal/moderation -fuzz=FuzzMask -fuzztime=30s
go test ./internal/convert -fuzz=FuzzParseOutline -fuzztime=30s
go test ./internal/convert -fuzz=FuzzParsePPTX -fuzztime=30s
go test ./internal/config -fuzz=FuzzConfigParse -fuzztime=30s
go test ./internal/model -fuzz=FuzzNormalizeAnswer -fuzztime=30s
go test ./internal/model -fuzz=FuzzNormalizeInteractiveAnswer -fuzztime=30s
go test ./internal/textutil -fuzz=FuzzFold -fuzztime=30s
go test ./internal/auth -fuzz=FuzzVerify -fuzztime=30s
go test ./internal/export -fuzz=FuzzSafeCell -fuzztime=30s
go test ./internal/export -fuzz=FuzzMDText -fuzztime=30s
go test ./internal/wordgroup -fuzz=FuzzKey -fuzztime=30s
go test ./internal/ai -fuzz=FuzzParseQuestions -fuzztime=30s
go test ./internal/ai -fuzz=FuzzParseSummary -fuzztime=30s
go test ./internal/ai -fuzz=FuzzParseFollowUps -fuzztime=30s
go test ./internal/ai -fuzz=FuzzRedact -fuzztime=30s
go test ./internal/server -fuzz=FuzzSniffVideo -fuzztime=30s
go test ./internal/auth -fuzz=FuzzSAMLResponse -fuzztime=30s
go test ./internal/scim -fuzz=FuzzSCIMFilter -fuzztime=30s
```

The invariants checked include: output is valid UTF-8, contains no invisible characters and respects the length limit; parsing never panics; normalisation is idempotent. Crashers are committed under `testdata/fuzz/` and become regression tests.

### SAML and SCIM

* **Test IdP:** `internal/auth/samltest` is an in-process SAML IdP. It makes RSA or ECDSA certificates, IdP metadata, assertions and responses, signs them (assertion, response or both, with any algorithm, including SHA-1 for negative tests), encrypts assertions (AES-GCM or AES-CBC with RSA-OAEP), and has `Mutate`/`MutateResponse` hooks to change the XML before or after signing.
* **Unit and security tests:** `internal/auth/saml_test.go` covers:
  * signature variants, unsigned responses, a wrong or expired certificate, certificate rollover, SHA-1, and tampering after signing;
  * XML signature wrapping (XSW), comment truncation, DTDs and entities, and malformed XML or base64;
  * every condition check (time, audience, recipient, destination, InResponseTo, issuer, status, subject confirmation, AuthnContext);
  * encrypted assertions, attribute and role mapping, AuthnRequest signatures, and the metadata URL (size limit, redirects, plain http, keeping the last good copy).
* **Flow tests:** `internal/server/saml_test.go` runs the full browser flow (start → IdP → ACS) against the test IdP. It covers state cookie binding, RelayState, single-use request IDs, assertion replay, account linking and MFA.
* **SCIM conformance:** `internal/server/scim_test.go` covers discovery, user and group CRUD, every supported PATCH form (including Entra ID's `"False"` strings and Okta's path-less replaces), filters, pagination, projections, error format and content type, token authentication and rate limits, deactivation ending sessions, delete modes, role mapping and the last-admin guard. Filter parsing is in `internal/scim/filter_test.go`.
* **Fault injection:** `internal/server/scim_faults_test.go` makes SCIM and SAML writes fail.

### Authorization matrix and e-mail

`TestAuthz_PresentationRoutesMatrix` (`internal/server/sharing_test.go`) calls every presentation route as the owner, an admin, an analyst, an unrelated presenter, a viewer, an editor, a co-owner and an analyst with an over-sized grant, and compares the status with the decision of `auth.Allowed`; denials must be `404`. `internal/auth/share_test.go` pins the decision table itself.

`TestOrg_SecurityRBACMatrix` (`internal/server/org_test.go`) runs every user-administration action (update, role change, MFA reset, invitation, unit change, delete) as a global admin, a school's unit admin, a district's unit admin, a plain presenter and a presenter of another school, against users in, above, beside and below each scope, administrators and other unit admins; out-of-scope targets must answer `404` and in-scope refusals `403`. `TestOrg_SecurityRoleCeiling`, `TestOrg_SecurityPresentationScope` and `TestShareGroups_Security` cover the role ceiling, unit admins' read-only presentation access and group sharing; `internal/auth/scope_test.go` pins `auth.CanAdminUser` itself.

Exam mode is tested against a fake OIDC provider (`httptest`, no network) in `internal/server/participant_sso_test.go`: open presentations never redirect (`TestParticipantSSO_OpenNeverRedirects`), joining without the signed cookie is refused, a foreign domain or group is refused, the pseudonym is stable within a presentation and different across presentations, and `TestParticipantSSO_Flow` scans every column of every table to assert that no e-mail address, name or IdP subject is stored.

LMS integration (LTI 1.3) is tested against a fake platform (`internal/lti/ltitest`: JWKS, OAuth token endpoint that verifies the tool's client assertion, line items, scores, paged memberships, all over `httptest` TLS). `internal/lti/lti_test.go` covers id_token validation, including bad signatures, a wrong audience or `azp`, expiry, future `iat`, a wrong nonce, unknown deployments, `alg: none`, HS256 signed with the public key, unknown `kid` refetching and its rate limit. `internal/server/lti_test.go` and `lti_more_test.go` run complete flows: deep linking and its signed response, learner launches, the quiz, the end of the session and grade delivery with `PendingManual` and regrading; teacher provisioning, binding, the new-window hand-off and access grants; account-linking rules; replayed form posts and nonces, another browser's state, forged and missing cookies (relogin); admin validation and authorisation, key rotation and the CSP of the LTI views; retries, permanent failures and the worker; the roster opt-in; erasure; dynamic registration. The store tests run the `lti_*` tables on every configured database.

E-mail is tested without a network: `internal/mail/smtp_test.go` runs a fake SMTP server (with a self-signed certificate for STARTTLS and implicit TLS, authentication and failure cases), and the server tests inject the in-memory `mail.Memory` sender to read the links that were sent. `internal/server/accountmail_test.go` covers token reuse, expiry, replacement by a newer link, parallel use of one link, enumeration (identical answers for known and unknown addresses), rate limits and disabled states.

### AI providers

The AI tests never touch the network. Every backend (Ollama, OpenAI-compatible, Anthropic) is exercised against an in-process `httptest` server (`internal/ai/backends_test.go`): request shape and headers, success, status codes (401/403 → auth, 429 → rate limit, 408/504 → timeout, 5xx), malformed and truncated envelopes, oversized responses, timeouts, refused connections, redirects (never followed) and keys that must only appear in headers. `client_test.go` covers failover, per-provider timeouts, input and output limits and the concurrency bound; `features_test.go` covers prompt redaction and wrapping, injection attempts that try to close the data marker, sanitising of generated text, quote verification and slide validation. The server tests (`internal/server/ai_test.go`) run the endpoints against a fake OpenAI-compatible server and check that prompts never contain nicknames, participant ids, e-mail answers or hidden entries, the per-presentation opt-out, the per-user rate limit, every fallback reason, CSRF, roles and IDOR (the routes are also in the authorization matrix), audit entries without content, and that nothing reaches the logs. The fuzz targets check that any model output either fails cleanly or yields bounded, valid, sanitised slides and themes. The accessibility run enables AI with an unreachable local provider so the AI buttons and their fallback results are checked too.

### Collaborative editing and the gallery

* `internal/collab/merge_test.go` pins the merge rules (`TestMerge_Logic…`: conflicts per reason, order merge, stamping, malformed patches) and `hub_test.go` presence: join, leave, heartbeat, member and lease expiry with an injected clock, room limits and the publish/subscribe semantics (`TestHub_Concurrency…` under `-race`).
* `internal/server/collab_test.go` covers revisions and `409 stale`, patch merge and conflict, two editors racing saves (`TestPatchPresentation_ConcurrencyRacingEditors`, run with `-race`: no edit is lost), RBAC and CSRF (a viewer cannot patch, a user without access gets `404` on every presence route), presence over SSE and WebSocket, revoked access ending the stream, expiry with `bye`, and stream limits.
* `internal/server/gallery_test.go` covers publish, list, filter and use (the copy has a new code and no answers, participants or Q&A), permissions including configured publishers, feature and unpublish, unexpected input (unknown category or language, missing images) and the template limit.
* `web/tests/collab.test.ts` tests the client side: building patches, rebasing local edits and undo history onto remote changes, conflict pins, *keep mine* / *take theirs*, and the presence helpers.
### Compliance

* **Hash chain** (`internal/auditchain`): verification of a valid chain. Every kind of tampering is detected and reported at the first broken link: an edited field, a deleted, inserted or reordered entry, a forged hash. The canonical encoding is unambiguous (`TestCanonical_EncodingUnambiguous`). A signed export round-trips; a changed byte in the JSONL, the manifest or the signature, or a wrong pinned key, fails.
* **Store** (`internal/store/compliance_test.go`, on every database in the matrix):
  * 16 goroutines writing 400 audit entries in parallel still form one linear chain (`TestAuditChain_Concurrency`).
  * Rows written before the upgrade are chained at startup.
  * The audit purge removes only a prefix and stops at entries about held objects.
  * Retention overrides and holds in `PurgeResults`.
  * Trash restore and purge.
  * A four-eyes request is decided exactly once, and never by its requester.
* **HTTP** (`internal/server/compliance_test.go`):
  * Defaults keep the old behaviour.
  * A legal hold makes delete, erase, trash purge and approval answer 409.
  * RBAC and CSRF on every compliance route; IDOR on someone else's trash and requests answers 404.
  * Retention bounds ± 1; soft delete and restore, including trashed presentations being invisible by ID, code and list.
  * Four-eyes approval: self-approval is 403, expiry is 410, and the last-admin and self rules are checked again.
  * DSAR exports never contain another user's e-mail or Q&A (`TestDSAR_SecurityExcludesOthersData`). DSAR and audit exports have size and rate limits.
  * A participant export holds only that participant's data.
  * A signed audit export verifies and ends with its own `audit.export` entry; anchors are logged once per interval.
  * Database faults give clean 5xx.
* **CLI** (`internal/app/audit_test.go`): `plenum audit verify` on valid, tampered and malformed exports, with and without `-pubkey`, and `audit keygen`.
* **Frontend** (`web/tests/compliance.test.ts`): retention validation and texts, delete outcomes (trashed, pending, held), approval permissions and download helpers. The a11y run also checks the four compliance tabs of the admin page.

### Fault injection

`internal/server/faults_test.go` makes specific database operations fail mid-flight (SQLite triggers that `RAISE(FAIL)` on chosen tables, or dropped tables) and checks that every affected endpoint answers with a clean `5xx` envelope, never leaks SQL details, and that audit-log failures never block the user's action.

### Crash tests

`internal/app/crash_test.go` checks that "your answer is saved" is true. The test binary starts itself as a real server process (SQLite, and PostgreSQL when `PLENUM_TEST_POSTGRES_DSN` is set, in a private schema), holds it at a failpoint (`internal/failpoint`, armed through a route that exists only in the test child) and kills it with `SIGKILL`:

* before the batch commit, after the commit but before the waiting requests are released, after the commit but before the receipt is written, and at random moments under load (6 participants answering multiple-choice, word-cloud and open-text slides);
* after each kill a new process starts on the same database, and every answer is resent with its key until it is saved.

It asserts that (a) every answer whose receipt said saved is in the database, (b) resends create no duplicates (word-cloud and open-text entries exactly once per key, one choice answer per participant), and (c) in fast mode a crash loses at most the answers from the last write interval and no receipt ever said saved. `TestCrash_*` takes about 20 s.

`internal/app/crash_lti_test.go` does the same for LMS grade passback against a fake LMS in the test process: it kills the server after it claimed a queued grade but before the score reached the platform (`server/lti/before-score`), and after the platform accepted the score but before the outcome was recorded (`server/lti/after-score`). It checks that the grade is left pending with the attempt counted, lets the claim run out, restarts the server and checks that the grade is sent and recorded as sent (a score posted twice is the same score), and that grades queued while the server was down are sent at start. Claims, shutdown, a newer grade queued during a send, failure reasons and two nodes sending at once are tested in `internal/server/lti_grades_test.go`.

### Sandbox tests

`internal/harden` tests apply real restrictions in a **subprocess** (the test binary re-executes itself), because Landlock and seccomp cannot be undone. The subprocess verifies that `execve` fails with `EPERM` and that files outside the allow-list are unreadable. If the kernel lacks support, the tests are skipped and `best_effort` degradation is verified instead. In-process tests cover filter construction, ABI masks and `/proc/self/status` parsing. The `TestSeccompPolicies…` tests compare the systemd unit's `SystemCallFilter=`, the Kubernetes seccomp profile and the in-process deny-list with each other and with the syscalls recorded by `scripts/seccomp-verify.py`, an end-to-end run under `strace` (amd64) and `qemu-aarch64 -strace` (arm64); see [SECURITY.md](SECURITY.md#verifying-the-syscall-filters).

### Frontend tests

`web/` uses **vitest**:

* unit tests for `src/lib`: the SSE client with backoff and jitter, the answer retry queue, word-cloud layout (determinism, no overlaps, bounds), chart scaling, i18n catalogue parity (all five languages have the same keys), formatting, the theme loader, the editor's undo/redo history (coalescing, bounds), voting-timer display and hidden-slide navigation, and tag normalisation and dashboard filtering, image choice and slider editor checks, slider maths, video address parsing (mirroring the server), embed URLs and player commands, and big screen playback sync (`tests/media.test.ts`);
* component tests for the participant flows ("vote registered", "waiting");
* coverage thresholds of 90 % on `src/lib`.

### Accessibility tests

`web/a11y/run.mjs` (`npm run a11y`) builds the web app and the server, starts the server on a free port with a throwaway SQLite database, and drives it with Playwright (Chromium). It runs [axe-core](https://github.com/dequelabs/axe-core) with the WCAG 2.0/2.1 A and AA rules on the join and login pages, the dashboard and its dialogs, the editor, the presenter console, the big screen, the results, account and admin pages, and the participant view for every slide type (unanswered and, for several types, answered). Violations with impact *serious* or *critical* fail the run; *moderate* and *minor* ones are warnings. The big screen in projector mode is checked with axe for the light theme (content, results, chart and quiz countdown), and every text on the stage, SVG chart labels and the countdown included, is measured against the colour behind it for every theme (axe cannot measure text in SVG and only flags a 1:1 ratio for review). On the big screen, tall content (a scale, an open-text wall, a Q&A wall and a data chart) is also measured at 1280×720 and 1920×1080, at 100 % and 175 % zoom: everything it draws must stay clear of the title, the join bar, the footer and the overlay controls in the bottom corners (full screen and zoom, sound), and the footer clear of those controls.

```bash
cd web
npx playwright install --with-deps chromium   # once
npm run a11y                                  # build + check (light theme)
A11Y_THEME=dark npm run a11y:only             # light and dark, reusing the last build
```

The deck includes an image choice slide, a slider with a target and a content slide with an uploaded video offered on phones, so the picture buttons, the slider, the video players and their editors are checked too.

Environment variables: `A11Y_THEME=dark`, `A11Y_FAIL_ON=moderate`, `A11Y_REPORT=<file.json>`, `A11Y_SCREENSHOTS=<dir>`, `PLENUM_BIN` (use an existing binary), and `PLENUM_URL` with `PLENUM_EMAIL`/`PLENUM_PASSWORD` to check a running server. What is covered and the manual checks that complement it are described in [ACCESSIBILITY.md](ACCESSIBILITY.md).

### Image choice, slider and video tests

* `internal/model/media_test.go`: image choice validation (2–12 pictures, image and alt text required, alt trimmed and capped), slider ranges, targets and tolerance bounds, video kinds and ids, caption references and language codes, address parsing for every provider and malformed or hostile URLs.
* `internal/live/media_test.go`: image choice tallies with alt-text labels, slider bins over the whole range, the target, MAE and within-tolerance share only after the reveal (and never in participant frames before it), answers closing at the reveal, video play/pause/restart/seek with a fake clock, reset on slide change, and phones receiving the video only when it is offered.
* `internal/server/video_test.go`: MP4 and WebM sniffing (QuickTime, M4A, HEIF, truncated and lying headers refused), WebVTT checks (BOM, NUL, non-UTF-8), uploads with CSRF, RBAC and audit, `403` when uploads are off, `Range` and `HEAD` serving, cache size bounds and concurrent access, the embed policy (off by default, allow-listed hosts, stored embeds kept), `frame-src` only when enabled, and video control through the console and the phone remote.
* `internal/export/media_test.go` and `internal/convert/media_test.go`: slider statistics in CSV/XLSX summaries and reports, and Markdown round trips of alt texts, slider targets and videos.

### Import and conversion tests

`internal/convert` has a corpus of sample files in `testdata/import/`: CSV files with commas, semicolons and tabs, a UTF-8 BOM, UTF-16 and Windows-1252 text, quoted fields with separators and line breaks, Nordic characters, row errors and malformed files, plus `.xlsx` files for the CSV columns, Kahoot's template layout and both Mentimeter tabs. The spreadsheets are generated by `PLENUM_WRITE_CORPUS=1 go test -run TestWriteImportCorpus ./internal/convert`. Limit tests build oversize inputs in memory (rows, columns, cells, slides, shared strings, sheets, zip parts, file size). PowerPoint tests cover speaker notes, the main picture, malicious relationship targets (`../../`, absolute paths, external URLs, backslashes), unclean archive entry names, oversize and lying zip headers, XML entity expansion (XXE, billion laughs) and picture re-encoding (metadata removal, SVG/EMF/WebP rejection, dimension limits). The Markdown format has a round-trip test with every slide type and field and a fuzz target (`FuzzParseMarkdown`) that checks every valid document survives export and re-import.

### v0.7 features

Each v0.7 feature has unit tests next to its code, HTTP tests with negative and security cases in `internal/server`, store tests that run on every database in the matrix, and frontend tests in `web/tests`:

| Feature | Go tests | Frontend tests |
|---|---|---|
| Durable answer receipts | `internal/server/durable_test.go`, `internal/live/durable_test.go`, `internal/store/answerkeys_test.go`, the [crash tests](#crash-tests) | `receipt.test.ts`, `outbox.test.ts` |
| Question, quiz and exercise types | `internal/model`, `internal/live/{questions,interactive,exercises}_test.go`, `internal/server/{questions,interactive,exercises}_test.go`, `internal/export/exercises_test.go` | `interactive.test.ts`, `exercises.test.ts` |
| Q&A moderation | `internal/server/qa_test.go`, `internal/live/qa_test.go`, `internal/store/qa_test.go` | `qa.test.ts` |
| Content catalogue | `internal/catalogue`, `internal/server/catalogue_test.go`, `internal/store/catalogue_test.go` | `catalogue.test.ts` |
| Breakdowns, insights and reports | `internal/server/{breakdown,report,analytics}_test.go`, `internal/export/report_test.go`, `internal/store/reports_test.go` | `breakdown.test.ts`, `analytics.test.ts` |
| Result sharing links | `internal/server/resultshare_test.go`, `internal/store/resultshares_test.go` | `resultshare.test.ts` |
| Export formats | `internal/server/docexport_test.go`, `internal/export/{doc,doc_parts,datatables}_test.go` | `exportformats.test.ts` |
| Follow-ups from the console | `internal/server/followup_test.go`, `internal/live/followup_test.go`, `internal/export/followup_test.go` | `followup.test.ts` |
| Rehearsal and demo mode | `internal/server/rehearsal_test.go`, `rehearsal_cluster_test.go`, `internal/live/rehearsal_test.go` | `rehearsal.test.ts` |
| Join codes and QR-only joining | `internal/server/joincode_test.go`, `joincode_cluster_test.go`, `internal/live/joincode_test.go`, `internal/store/joincodes_test.go` | `code.test.ts`, `joinqr.test.ts` |
| Zoom and projector | `internal/server/projector_test.go` | `zoom.test.ts`, `projector.test.ts`, `keys-projector.test.ts`, `overlays.test.ts` |
| Progress meter | `internal/live/progress_test.go` | `progress.test.ts` |
| Sound | `internal/server/audio_test.go`, `internal/live/sound_test.go`, `internal/config/audio_test.go` | `sound.test.ts` |
| Audience language | – | `audience.test.ts` (forbids the interface translator in audience components and checks all five languages), `i18n.test.ts` |
| LTI 1.3 | `internal/lti`, `internal/server/lti_test.go`, `lti_more_test.go`, `internal/live/gradebook_test.go`, `internal/store/lti_test.go` | `lti.test.ts` |
| Integrations, set-up checks and Google import | `internal/integrations`, `internal/server/{integrations,integration_checks,integration_status,googleimport}_test.go`, `internal/store/oauthstates_test.go` | `integrations.test.ts`, `addin-texts.test.ts` |
| Scheduled sessions | `internal/schedule` (recurrence and daylight saving), `internal/server/schedule_test.go`, `schedule_cluster_test.go` (two nodes), `internal/store/schedules_test.go` | `schedule.test.ts` |
| Confirmation dialog | – | `ask.test.ts`; the accessibility run fails if a browser dialog appears |

## Load testing

`cmd/plenum-loadtest` simulates a full audience against a running server:

```bash
go run ./cmd/plenum-loadtest -h    # all flags (URL, join code, participants, ramp-up, think time)
```

The tool:

1. joins N participants (ramped);
2. opens an SSE stream per participant;
3. waits for each new slide and answers it after a random human-like delay;
4. reports join, answer and frame latency percentiles and errors.

Run it while presenting from the console to watch the big screen under load, and watch `/metrics`:

* `plenum_live_dropped_frames_total`
* `plenum_live_write_queue_depth`
* `plenum_http_request_duration_seconds`

In addition, `internal/live` and `internal/server` include in-process concurrency tests with thousands of simulated participants, so the burst behaviour is covered on every CI run.

Raise the open-file limit before large runs: `ulimit -n 65536`.

For several nodes, WebSocket, sharded generators, the Kubernetes Job and the published cluster baselines see [LOADTEST.md](LOADTEST.md).

## Continuous integration

`.github/workflows/ci.yml` runs:

* `gofmt` and `go vet`
* `go test -race` with the coverage floor, on SQLite, PostgreSQL and MariaDB
* frontend lint, unit tests and build
* the accessibility check (`npm run a11y` with the dark theme too) in Chromium; the axe report is uploaded as an artifact
* builds for linux/amd64, linux/arm64 and darwin
* `govulncheck`
