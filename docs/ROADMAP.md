# Roadmap

Principle: keep the niche of privacy-first, self-hosted interaction for the Nordic public sector, education and regulated organisations, while closing the gaps that matter most in everyday use. Each release keeps a single binary, the security posture and the ≥ 90 % test coverage floor.

## v0.1 — MVP (done)

See [MVP.md](MVP.md).

## v0.2 — Polish and pilot feedback

* Accessibility audit by an external party against WCAG 2.1 AA / EN 301 549. ~~Publish an accessibility statement template (*tillgänglighetsredogörelse*).~~ **Done:** statement templates in Swedish and English, automated axe-core checks of every view in CI (see [ACCESSIBILITY.md](ACCESSIBILITY.md)). Still open: the external audit.
* ~~Projector mode: automatic contrast boost and a font-size slider on the big screen.~~ **Done:** a WCAG-checked high-contrast variant of every theme and a 80–160 % text scale, switchable live (see [USAGE.md](USAGE.md#projector-mode-and-text-size)).
* ~~Everyday editing and presenting: undo/redo in the editor, voting timers on every interactive question type, hidden slides, dashboard folders and tags, charts in the results page and exports.~~ **Done** (see [USAGE](USAGE.md#undo-and-redo-in-the-editor) and [API](API.md#voting-timers)).
* ~~Offline answer queue for participants in IndexedDB, with a "will send when back online" state.~~ **Done:** a durable offline queue with server-side idempotency keys (see [ARCHITECTURE.md](ARCHITECTURE.md#offline-answer-queue)), and an installable PWA with an offline participant shell (see [ARCHITECTURE.md](ARCHITECTURE.md#installable-app-and-offline-shell)).
* ~~WebSocket transport as an option (same snapshot frames) for environments with SSE-hostile proxies.~~ **Done:** `server.websocket` (see [API.md](API.md#websocket-transport)).
* ~~Presenter remote control from a phone, with next/previous and moderation.~~ **Done:** signed, expiring, revocable remote links (see [USAGE.md](USAGE.md#phone-remote)).
* ~~Better slide conversion: speaker notes from PPTX, image extraction, Keynote and ODP via an export guide.~~ **Done** (see [USAGE.md](USAGE.md#slides--questions)).
* ~~More import formats: CSV of questions, and Mentimeter/Kahoot export files (data only).~~ **Done**, plus Markdown import and export of whole presentations (see [USAGE.md](USAGE.md#importing-questions)).
* ~~Skip logic for self-paced surveys.~~ **Done:** per-question rules evaluated and enforced on the server, forward-only jumps, a sentence-style editor and a flow overview (see [USAGE](USAGE.md#skip-logic-branching)).
* ~~Team play for quizzes.~~ **Done:** 2–12 teams, chosen or auto-balanced, average or sum scoring, a team leaderboard and team columns in exports (see [USAGE](USAGE.md#team-play)).

## v0.3 — Integrations and teams

* **PowerPoint add-in** (Office.js): embed the live big screen as a slide, and advance Plenum together with the deck.
* **Google Slides** add-on, plus a link-based "present in Plenum" flow.
* **Microsoft Teams** meeting app (side panel for participants, shared stage for results) and a **Zoom App**.
* **Team sharing:** ~~shared presentations, folders, co-owners, and view/edit/present roles per presentation~~ **Done:** viewer, editor and co-owner grants with a share dialog, a "Shared with me" list and optional e-mail notification (see [SECURITY.md](SECURITY.md#sharing-presentations)), plus personal folders and tags (filing is stored per user, so it carries over to shared presentations).
* ~~E-mail: forgotten password and invitations.~~ **Done:** optional SMTP, single-use reset and set-password links (see [CONFIG.md](CONFIG.md)).
* Collaborative editing with presence indicators.
* A presentation and template gallery per organisation.

## v0.4 — Insight and AI (privacy-preserving)

* ~~Results reports~~ **Done:** PDF, PowerPoint and Markdown reports of a session's results, generated in pure Go.
* ~~Smarter word clouds~~ **Done (without AI):** merging of similar words with presenter undo, and keyword themes for open-text answers.

* ~~**AI provider interface** with pluggable backends:~~
  * ~~local models (llama.cpp / Ollama)~~
  * ~~EU-hosted APIs~~
  * ~~explicitly configured commercial APIs~~

  ~~The AI is used for question generation from slides and documents, summarising open answers and Q&A into themes, and suggesting follow-up questions. AI is off by default; each provider is listed in the overview and the DPIA notes; prompts never include participant identifiers.~~ **Done:** `internal/ai` with Ollama, OpenAI-compatible and Anthropic backends (stdlib HTTP, failover), off by default, per-presentation opt-out, per-user limits, redaction and prompt-injection hardening, strict JSON output, audit per call, residency shown to users and in the admin overview (see [USAGE](USAGE.md#ai-assistant-optional), [CONFIG](CONFIG.md#ai) and the [DPIA notes](SECURITY.md#ai-features-and-dpia-notes)). Still open: adding AI-suggested follow-ups to the running deck with one click.
* ~~**Analytics over time:** compare rounds and sessions of the same presentation, trend charts, and cohort comparison (for example course runs).~~ **Done:** sessions (runs) with labels and cohorts, side-by-side comparison of sessions, rounds and cohorts with deltas, accessible trend charts with data tables, CSV/XLSX export and a trend section in the Markdown report, with small-group suppression (see [USAGE](USAGE.md#analytics-over-time) and [API](API.md#analytics-over-time)).
* ~~Video in questions~~ **Done:** MP4/WebM uploads with WebVTT captions served with range requests, presenter-controlled playback on the big screen, opt-in on phones, and allow-listed PeerTube/Vimeo/YouTube (nocookie) embeds that are off by default and only then added to `frame-src`.
* ~~New question types: image choice and a slider with target~~ **Done:** image choice (pictures with required alt text) and a slider with a hidden target, tolerance, mean absolute error and share within tolerance. (*Pin on image*, *2×2 matrix*, *100 points*, *number guess* and *forms* are done too; see [USAGE](USAGE.md#question-types).)

## v0.5 — Enterprise and public sector

* **SAML 2.0** SSO, and SCIM user provisioning.
* Fine-grained permissions with groups. Delegated administration per school or department.
* Per-presentation access policies: restricted to an organisation's domain via optional SSO for *participants* (opt-in, for exams); this never becomes the default.
* Data export for data subject access requests.
* Legal hold, configurable deletion workflows, and retention per presentation.
* Signed audit log export (hash chain) for tamper evidence.

## v0.6 — Scale out

* Session ownership with a lease per presentation, and NATS or Redis pub/sub fan-out of snapshot frames to edge nodes that hold the SSE and WebSocket connections.
* Shared rate limiting in Redis.
* Helm chart. Kubernetes manifests with seccomp and AppArmor annotations matching the in-process sandbox.
* Published load test baselines: 50 000 concurrent participants across nodes.

## v1.0 — Platform

* **Multi-tenancy:** tenant isolation, a **custom domain per tenant** with automatic TLS, and branding per tenant.
* A public API with personal access tokens and webhooks (results ready, session ended).
* Plugin system for custom question types (sandboxed web components).
* Long-term support releases, SBOM, reproducible builds and signed releases (Sigstore).

## Continuous

* Security reviews, fuzzing corpus growth, dependency updates (`govulncheck`, `npm audit`).
* New UI languages driven by the community (Icelandic, Northern Sami, German, Estonian).
* More themes, each checked for WCAG contrast.
