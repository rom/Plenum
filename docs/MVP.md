# Plenum MVP

This document defines what the first release (v0.1, "MVP") contains, how each
requirement in [REQUIREMENTS.md](REQUIREMENTS.md) is met, and what is
deliberately left for the [roadmap](ROADMAP.md).

## Contents

1. [Positioning](#positioning)
2. [MVP scope at a glance](#mvp-scope-at-a-glance)
3. [Need-to-have coverage](#need-to-have-coverage)
4. [Feature list](#feature-list)
5. [Non-functional requirements](#non-functional-requirements)
6. [Out of scope for the MVP](#out-of-scope-for-the-mvp)
7. [Definition of done](#definition-of-done)

## Positioning

Mentimeter is Swedish, well known and cheap at the entry level. Plenum does
not try to beat it on breadth (BU-1). The MVP targets the niche where a SaaS
tool is weakest:

> **Self-hosted, security-hardened, data-sovereign live interaction** for the
> public sector, schools, regulated enterprises and internal all-hands — data
> stays on your own servers in the EU/Sweden, login via your own SSO + MFA,
> every admin action in a tamper-evident audit trail, WCAG 2.1 AA, and a UI in
> English, Swedish, Norwegian, Danish and Finnish.

The audience experience is not compromised to get there: joining is still a
code or QR scan, no app and no login, ever (DP-7).

## MVP scope at a glance

| Area | In the MVP |
|---|---|
| Audience | Join by code, QR or short link (`/123456`), no login; one question per screen; big tap targets; "Your vote is registered"; "Waiting for the next question"; auto-reconnect; offline answer queue; 5 languages |
| Question types | Poll (bars, columns, donut, pie, dots), word cloud (cloud, tags, bubbles), open ended (wall, list, ticker), scales, ranking, Q&A, quiz, leaderboard, form, content (text, bullets, image, video, static cloud) |
| Presenter | Presenter view separate from the big screen; next/previous/goto; hide results until reveal; lock/unlock; reset; reveal quiz answer; blank screen; join overlay with QR; Q&A moderation; speaker notes; keyboard shortcuts and clicker support |
| Editor | Blank → first question in seconds (new decks start with a poll and focus the question field); live preview with sample results; autosave; drag/keyboard reordering; 7 templates; YAML/JSON import/export |
| Generators | Slides → questions (outline/Markdown/PowerPoint, modes mixed/poll/quiz); conversation → slides (transcripts, and a finished session's answers); deterministic and offline |
| Branding | 25 built-in themes; custom themes with backgrounds (solid, gradient, mesh, image + overlay, patterns), colours, palettes, frames, layouts, radius, animations, logo, custom fonts; live preview; WCAG contrast warning; instance branding and custom join host |
| Results | Live aggregation; results page; CSV (raw and summary) and Excel export; session history |
| Async | Self-paced mode: participants answer whenever they want |
| Platform | Go single binary with embedded UI; SQLite, PostgreSQL, MariaDB; YAML config; Linux (production) and macOS (development) |
| Security | RBAC (admin, presenter, auditor), OIDC SSO, TOTP MFA with recovery codes, hash-chained audit trail, Landlock, seccomp, capability dropping, privilege drop, systemd/AppArmor/SELinux policies, container seccomp profile, strict CSP |
| Operations | `/healthz`, `/readyz`, Prometheus `/metrics`, overview API, CLI for users/import/audit, retention jobs |
| Quality | ≥ 90 % Go statement coverage floor, all requested test categories, load test tool |

## Need-to-have coverage

| # | Requirement | How the MVP meets it |
|---|---|---|
| 1 | Join without login with code and QR, in the browser | `/j/<code>` and `/<code>`; QR on the big screen, presenter view and join overlay (`J`); anonymous participant token stored on the device |
| 2 | Multiple choice, word cloud, open answers, scale/rating, ranking | All five, plus quiz, Q&A, form, content and leaderboard |
| 3 | Live Q&A with upvotes and moderation | Q&A slide with optional pre-moderation, one upvote per participant, answered/hidden states, live ordering by votes |
| 4 | Real-time results on the big screen | Server-side aggregation, snapshots broadcast at most every 250 ms over SSE, animated charts |
| 5 | Next/previous, hide until reveal, lock, reset | Buttons and shortcuts (←/→, R, L, B, J, C); per-slide "hide results until I reveal them" |
| 6 | Edit view, presenter view, participant view | `/app/edit/<id>`, `/app/present/<session>`, `/j/<code>`, plus the big screen `/app/screen/<session>` |
| 7 | Anonymous by default, simple double-vote protection | No names unless the presenter asks for nicknames; per-device token (header + HttpOnly cookie); server enforces one answer per slide; per-IP join rate limits |
| 8 | Export to CSV or Excel | CSV (raw answers or summary, UTF-8 BOM for Excel) and native `.xlsx` |
| 9 | Works with other tools | The big screen is a normal browser window that can be shown next to PowerPoint or shared in Teams/Zoom; the presenter view keeps working in another window; PowerPoint files can be imported |

## Feature list

### Audience (phone, tablet, laptop)
- Numeric join code (6 digits by default, no leading zero), QR code, short link.
- Automatic join; optional nickname for quizzes.
- One question per screen; single tap votes on single-choice polls.
- Confirmation state with animation and haptic tick; never an empty screen.
- Countdown for quizzes, correct/incorrect feedback with points.
- Reconnect with exponential backoff and jitter; polling fallback when SSE is blocked; answers made offline are queued and sent when the connection returns; answers already given are restored after reconnects or reloads.
- Emoji reactions (optional), language picker, dark/light rendering that follows the theme.

### Presenter
- Dashboard with thumbnails, live badge, templates, generators, import.
- Editor with live preview, sample results, autosave, type switching, duplication and reordering.
- Presenter cockpit with "what the audience sees", controls, notes, Q&A moderation, participant/online counts, slide strip with response counters.
- Separate audience screen window with fullscreen, auto-hiding cursor and the same keyboard shortcuts (clickers send PageUp/PageDown).
- Results page and exports; "Turn answers into slides".

### Administration
- Users and roles, MFA reset, disabling accounts, audit trail browser with integrity check, live overview with sandbox status.
- CLI: `serve`, `migrate`, `user create|list|set-role|reset-mfa`, `import`, `audit verify`, `config check`, `version`.

## Non-functional requirements

| Requirement | MVP target | Evidence |
|---|---|---|
| Load peak (TE-7) | 2,000 participants voting within ~2 s on one modest server | `plenum-loadtest`: 6,000 votes, 0 errors, vote p99 5 ms (see [TESTS.md](TESTS.md)) |
| Unstable networks (TE-8) | No lost votes on reconnect; light client | Offline queue, `/me` restore, SSE + polling; participant bundle is code-split from presenter/admin pages |
| Single source of truth (TE-9) | New participants see the current question immediately | Room state on the server; full snapshot on subscribe |
| Accessibility (A11Y-1) | WCAG 2.1 AA | Semantic HTML, focus styles, 44 px targets, screen-reader text for charts, `prefers-reduced-motion`, contrast-checked themes (test enforces 4.5:1) |
| i18n (I18N-1) | en, sv, nb, da, fi | Locale files with a key-parity test |
| Coverage (TS-1) | ≥ 90 % | `make coverage` |

## Out of scope for the MVP

See [ROADMAP.md](ROADMAP.md). The main exclusions: horizontal scaling across
several instances, shared/team presentations, LLM-based generation and
summaries, PowerPoint/Teams/Zoom add-ins, uploaded video, analytics across
sessions, SCIM provisioning, WebAuthn, and a DPA template.

## Definition of done

- All need-to-have items above are implemented and demonstrable end-to-end.
- `make check` passes: gofmt/vet, race-enabled tests, coverage ≥ 90 %, frontend tests and type check.
- The server runs under the provided systemd unit with Landlock and seccomp active.
- Documentation in `docs/` is complete and matches the code.
