# Plenum Tests

How Plenum is tested, how to run the suites, what each required test category
covers, and the latest measured results.

## Contents

1. [Running the tests](#running-the-tests)
2. [Coverage](#coverage)
3. [Test categories](#test-categories)
4. [Security tests](#security-tests)
5. [Load and performance tests](#load-and-performance-tests)
6. [Frontend tests](#frontend-tests)
7. [Database matrix](#database-matrix)
8. [Bugs found by the test suite](#bugs-found-by-the-test-suite)
9. [Manual test checklist](#manual-test-checklist)

## Running the tests

| Command | What it does |
|---|---|
| `make test` | All Go tests (`go test ./...`) |
| `make test-race` | All Go tests with the race detector (needs cgo) |
| `make coverage` | All Go tests with coverage; fails below the floor (`COVERAGE_FLOOR`, default **90**); writes `coverage.html` |
| `make test-web` | Vitest unit tests + `svelte-check` type check |
| `make check` | Lint, race tests, coverage gate, frontend tests — what CI should run |
| `make security` | govulncheck, gosec, npm audit |
| `bin/plenum-loadtest …` | Load test against a running server |

Optional integration tests run against real databases when these are set:
`PLENUM_TEST_POSTGRES_DSN`, `PLENUM_TEST_MYSQL_DSN`.

## Coverage

Floor: **90 %** statement coverage (TS-1), enforced by `scripts/coverage.sh`.
Latest run (`make coverage`):

| Package | Coverage |
|---|---|
| `cmd/plenum` | 93.8 % |
| `cmd/plenum-loadtest` | tested (fake server) |
| `internal/audit` | 100.0 % |
| `internal/auth` | 96.2 % |
| `internal/config` | 100.0 % |
| `internal/export` | 97.8 % |
| `internal/hardening` | 89.5 % (sandbox applied in child processes; counters merged via `-test.gocoverdir`) |
| `internal/live` | 98.1 % |
| `internal/server` | 96.1 % |
| `internal/slides` | 99.0 % |
| `internal/store` | 96.9 % |
| **Total** | **96.0 %** |

Not covered by design: `main()` (calls `os.Exit`), syscall error branches that
cannot be triggered from tests, and the TLS serve path with a real certificate.

## Test categories

Every category requested in REQUIREMENTS.md (TS-2 … TS-16) is represented;
test and subtest names carry the category (e.g. `TestValidatePayload_Boundary`,
`TestParseDeck_Malformed`) so `go test -run 'Boundary'` selects a category.

| Category | Examples |
|---|---|
| Negative | Wrong passwords, unknown users, answers to non-current slides, invalid control actions, foreign session tokens, disabled accounts |
| Logical | Borda ranking scores, scale averages and distributions, quiz scoring with speed bonus, leaderboard tie-breaking, Q&A ordering, RBAC permission matrix |
| Regression | One test per fixed bug (see below), failing on the commit before the fix |
| Boundary-value | Code length 6/10, scale span 20, 300-slide limit, `max_body_bytes` ±1, word count limits, quiz time limit + grace, TOTP ±1 step window |
| Malformed input | Non-JSON, trailing data, unknown fields, wrong content type (415), broken YAML decks, corrupt PPTX/ZIP, invalid XML, bad argon2 hash strings |
| Truncation | UTF-8-safe truncation in the store and generators, `CleanText` rune limits, 32,767-char XLSX cells, sheet names |
| Unexpected data | Corrupt payload rows in the database (rooms still load), ratings outside an edited scale, empty decks, unknown slide types |
| Encoding | Nordic letters (åäöæøÅÄÖÆØ), emoji, ZWJ sequences, RTL text, invalid UTF-8, NUL, CSV UTF-8 BOM, XML escaping |
| Whitespace | Tabs/CR/LF normalisation, codes typed with spaces, padded emails, whitespace-only answers rejected |
| Size / resource | 64 MiB zip bombs and lying size headers in PPTX, deck size limits, upload limits, rate-limiter key flooding, per-IP stream caps |
| Concurrency | 2,000+ goroutines joining and voting on one room under `-race` with exact tallies after flush **and** after reloading from the database; controls during voting; subscribe/unsubscribe churn; concurrent audit chain writes then verification |
| Determinism | Generators, keyword extraction, aggregation and word-cloud layout produce identical output across runs and input orderings |
| Corpus | `testdata/` corpora: outlines, English and Swedish transcripts, valid/invalid decks, hostile strings, malformed JSON, formula-injection cells |
| Edge | First/last slide navigation, goto out of range, single-slide decks, empty word clouds, sessions with no answers |
| Resilience / graceful degradation | Engine restart rebuilds rooms without losing votes; batch writer retries individually when one op fails; slow subscribers are dropped but receive later snapshots; `/readyz` reports 503 when the DB is down; OIDC discovery failure keeps local login working; DB faults injected with SQLite triggers |

## Security tests

`internal/server/*security*_test.go`, `mfa_test.go`, `oidc_test.go` and package tests cover:

- **AuthN/AuthZ:** every presenter/admin route returns 401 without a session; RBAC matrix (presenter vs. admin vs. auditor); IDOR — another user's presentations, slides, sessions, exports and assets return 404.
- **CSRF:** state-changing requests without or with a wrong `X-CSRF-Token` → 403.
- **Login:** uniform errors for unknown user vs. wrong password, timing equalisation, lockout, rate limiting, disabled accounts, session revocation on password change.
- **MFA:** enrollment required for configured roles, TOTP replay rejected, recovery codes single-use, disable requires password + code.
- **OIDC:** in-process identity provider signing RS256 tokens; state/nonce/PKCE checks, unverified-email linking refused, domain allow-list, role mapping.
- **Headers:** CSP without `unsafe-eval`, `nosniff`, frame options, referrer policy, HSTS only with secure cookies; cookies HttpOnly + SameSite.
- **Uploads:** HTML/SVG/polyglots disguised as images rejected (415); assets served with a sandbox CSP and sniffed MIME.
- **Audience:** quiz answers never leak before reveal (snapshot, answer response and `/me`); pending Q&A invisible; profanity masked; join floods → 429; `X-Forwarded-For` ignored unless from a trusted proxy.
- **Exports:** no formula-leading cells from audience input; participants pseudonymised.
- **Themes:** CSS-injection payloads in colours, fonts and URLs rejected.
- **Audit:** security-relevant actions recorded; tampering (modify/delete a row) detected by verification.
- **Sandbox:** in child processes: `execve` denied by seccomp, Landlock blocks reads outside allowed paths, privilege drop is irreversible.

## Load and performance tests

`cmd/plenum-loadtest` simulates phones: join, hold an SSE stream, vote 0–2 s
after each new question (like a real room).

```bash
make server loadtest
./bin/plenum serve -config config/plenum.yaml          # server.trusted_proxies must include 127.0.0.1
./bin/plenum-loadtest -url http://127.0.0.1:8080 -code <code> -clients 2000 -ramp 8s -duration 40s
```

The tool sends a distinct `X-Forwarded-For` per client so per-IP limits apply
per simulated phone; configure `server.trusted_proxies: ["127.0.0.1/32"]` and
raise `limits.*` / `live.max_streams_per_ip` for the test.

**Latest result** (single process, SQLite WAL, container with 4 vCPU):

| Metric | Result |
|---|---|
| Clients joined | 2,000 (ramp 8 s) |
| Votes (3 questions) | 6,000 accepted, **0 errors** |
| Tallies | Exactly 2,000 respondents per question |
| Join latency | p50 1 ms · p99 13 ms · max 107 ms |
| First snapshot after connect | p99 1 ms |
| Vote request latency | p50 1 ms · p95 2 ms · p99 5 ms |
| Server memory (RSS) | ~135 MB |

## Frontend tests

`web/src/**/*.test.ts` (Vitest): WCAG contrast maths, theme backgrounds,
word-cloud layout (deterministic, order-independent, no overlaps, in bounds,
Unicode), and locale parity (identical keys and placeholders for en/sv/nb/da/fi,
no empty strings). `svelte-check` type-checks all components. End-to-end flows
(presenter + five phones + big screen) were exercised with Playwright during
development; a committed Playwright suite is on the roadmap.

## Database matrix

| Backend | Tested |
|---|---|
| SQLite (modernc, pure Go) | Always — the whole suite |
| PostgreSQL | `PLENUM_TEST_POSTGRES_DSN=postgres://… go test ./internal/store` |
| MariaDB / MySQL | `PLENUM_TEST_MYSQL_DSN=user:pass@tcp(host:3306)/db go test ./internal/store` |

Dialect-specific SQL (placeholder rebinding, DDL type tokens, DSN parameters)
is unit-tested for all three dialects without a server.

## Bugs found by the test suite

Each fix has a regression test.

| Area | Bug |
|---|---|
| slides/themes | Validating a user theme mutated the shared built-in palette slices (data race + corrupted built-ins) |
| slides/results | Panic in the leaderboard for very short participant IDs |
| slides/results | Panic when a stored rating was outside a scale edited after answers arrived |
| slides/results | Tabs/CR were removed instead of becoming spaces in `CleanText` |
| slides/results | Word-cloud display spelling depended on submission order |
| auth | `t=0` argon2 parameters in a stored hash caused a panic |
| live | Data race: presenter snapshot shared live state maps with the JSON encoder |
| live | Data race: Q&A upvote read status outside the lock |
| live | Concurrent presenter controls could persist an older state version |
| live | Streams did not receive a final "ended" snapshot |
| store | SQLite pragmas only applied to one pooled connection → SQLITE_BUSY and lost joins under a 2,400-client storm |
| server | Quiz correctness/points leaked in answer responses before reveal |
| server | 413 reported as 400 for oversized trailing data |
| server | Metrics recorded every request as unmatched |
| server | Live engine not closed when bootstrap failed |

## Manual test checklist

Before a release:

- [ ] Join with QR on iOS Safari and Android Chrome; vote in < 10 s.
- [ ] Airplane mode mid-vote → reconnect → vote registered once.
- [ ] Projector in a lit room: back-row readability for every built-in theme.
- [ ] Keyboard-only presenter session; clicker (PageUp/PageDown).
- [ ] Screen readers: VoiceOver (iOS), TalkBack, NVDA.
- [ ] All five languages on a phone.
- [ ] `systemd-analyze security plenum` exposure < 2.0; AppArmor/SELinux in enforcing mode.
- [ ] Excel opens the `.xlsx` and the CSV shows Nordic characters correctly.
