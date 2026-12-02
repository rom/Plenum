# MVP (v0.1)

## Goal

A self-hosted tool that a teacher, trainer or meeting host can start with in minutes. Participants join with a code or QR code on any phone, without logging in, and answer live. Results animate on the big screen. Everything stays on the organisation's own server.

## In scope

### The brief's "Need to have" — all included

| # | Capability | Acceptance criteria |
|---|---|---|
| 1 | Join without login, by code and QR code, no app | A participant on a phone reaches the answer screen by scanning the QR code or typing the 6-digit code (spaces and hyphens allowed) without any other input. |
| 2 | Multiple choice, word cloud, open text, scale/rating, ranking | Each type can be created in the editor, answered on a phone, shown live on the big screen, and exported. |
| 3 | Live Q&A with upvotes and moderation | Participants ask and upvote. With moderation on, questions appear only after approval. The presenter can mark questions answered, hide them or delete them. |
| 4 | Real-time results | A vote shows up on the big screen within about 0.5 s on a LAN, at a 250 ms broadcast interval. |
| 5 | Presenter controls | Next/previous, hide/show results, lock/unlock, reset (new round). Keyboard shortcuts. |
| 6 | Three views | The editor with live preview, the presenter console separate from the big screen, and the mobile participant view. |
| 7 | Anonymous with double-vote protection | Reloading or reconnecting keeps the identity. A second vote replaces the first (multiple choice, scale, ranking) or is refused (quiz). |
| 8 | CSV and Excel export | The XLSX opens in Excel and LibreOffice with four sheets. CSV shows Nordic characters correctly. Formula injection is neutralised. |
| 9 | Works next to PowerPoint and Teams | The big screen runs in its own window. Clickers and keyboard work. The join bar is always visible on a shared screen. |

### Also included

* Quiz with timer, speed-based points and a leaderboard
* 100 points, number guess (with a revealed correct value), 2×2 matrix, pin on image and forms
* 9 templates, which are also the [examples](../examples)
* Import and export of presentations as YAML or JSON
* Slides (PPTX or outline) → question drafts. Conversation (Q&A, answers, transcript) → recap slides. Both run locally with no AI service.
* Branding: logo, colours, background, 6 fonts, 6 frames, 4 layouts, 22 WCAG-checked themes
* Images in questions and options (validated uploads)
* Self-paced survey mode (audience pace)
* UI in English, Swedish, Norwegian, Danish and Finnish
* Emoji reactions on the big screen
* Profanity filter in five languages, plus text pre-moderation
* Operators:
  * local accounts with Argon2id passwords and TOTP MFA (MFA can be required per role)
  * OIDC SSO with role mapping
  * RBAC (admin, presenter, analyst)
  * audit trail
* Operations:
  * `/healthz`, `/readyz` and `/metrics`, plus the admin overview
  * YAML configuration with `${ENV}` and `*_file` secrets
  * SQLite, PostgreSQL and MariaDB
* Hardening: Landlock, seccomp, no_new_privs, capability drop, systemd unit, AppArmor, SELinux
* GDPR: no participant personal data, retention purge, erase results, pseudonymous exports
* Tests:
  * Go coverage ≥ 90 %
  * category suites (negative, boundary, malformed input, encoding, concurrency, security, …)
  * fuzzing
  * a load-test tool

### Definition of done

* `make test` passes, with `-race` and the coverage floor.
* `make build` produces a static Linux binary with the embedded web app.
* A fresh install with `plenum serve -dev` reaches a first question in under a minute.
* `systemd-analyze security plenum` reports a high level of exposure reduction ("OK" or better).
* Documentation is complete (`docs/`).

## Deliberately out of scope for the MVP

| Out | Why | Planned |
|---|---|---|
| PowerPoint, Google Slides, Teams and Zoom add-ins | Window switching covers the need at first (brief item 9) | [ROADMAP](ROADMAP.md) v0.3 |
| AI generation and summaries with LLMs | Privacy: needs a pluggable local or EU model. Deterministic heuristics already cover the basic need. | v0.4 |
| Team sharing, folders, co-editing | Single-owner model first; admins can access everything | v0.3 |
| SAML | OIDC covers Entra ID, Google, Keycloak and Okta | v0.5 |
| Analytics over time and cross-session comparison | Needs stable history semantics (rounds already exist) | v0.4 |
| Video in questions | Bandwidth on venue Wi-Fi; CSP and hosting decisions | v0.4 |
| Multi-node horizontal scaling | A single node handles thousands per session | v0.6 |
| Multi-tenancy and custom domains per tenant | One deployment per organisation for now | v1.0 |
| Native apps | Against the core idea: browser only | Never |
