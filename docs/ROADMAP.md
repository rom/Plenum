# Plenum Roadmap

The [MVP](MVP.md) delivers the core: join without login, the core question
types, live Q&A, real-time results, presenter controls, three views, export,
branding, SSO/MFA/RBAC/audit and OS-level hardening. This roadmap continues
from there. It is ordered by value for the chosen niche — **self-hosted,
security-hardened, data-sovereign interaction for public sector, schools and
regulated enterprises** — not by breadth.

Status legend: 🟢 next up · 🟡 planned · ⚪ exploring.

## Contents

1. [Guiding principles](#guiding-principles)
2. [Release 0.2 — Teams and trust](#release-02--teams-and-trust)
3. [Release 0.3 — Scale and resilience](#release-03--scale-and-resilience)
4. [Release 0.4 — Integrations](#release-04--integrations)
5. [Release 0.5 — Assisted authoring (AI, opt-in)](#release-05--assisted-authoring-ai-opt-in)
6. [Release 0.6 — Insights over time](#release-06--insights-over-time)
7. [Release 1.0 — Certifiable](#release-10--certifiable)
8. [Backlog by area](#backlog-by-area)
9. [Explicit non-goals](#explicit-non-goals)

## Guiding principles

1. **The participant never logs in** and is done in under ten seconds.
2. **Data stays where the customer puts it.** Every new feature must work fully offline/on-premises; anything calling out (LLMs, integrations) is opt-in, configurable per instance and audited.
3. **Security and accessibility are features**, with tests, not afterthoughts.
4. **Good defaults over settings.**

## Release 0.2 — Teams and trust

| Status | Item | Notes |
|---|---|---|
| 🟢 | Shared presentations & folders | Owner, editor and viewer roles per presentation; team spaces; transfer ownership when people leave |
| 🟢 | Co-presenting | Several presenters controlling one session (moderator for Q&A, presenter for slides) |
| 🟢 | Screen links without login | Signed, expiring big-screen URL for a room PC that is not logged in |
| 🟢 | WebAuthn / passkeys | Phishing-resistant MFA in addition to TOTP |
| 🟡 | SCIM 2.0 provisioning | Automatic user lifecycle from Entra ID/Okta |
| 🟡 | DPA template and records of processing | Personuppgiftsbiträdesavtal template, Article 30 export, data map per instance |
| 🟡 | Per-session data controls | "Delete all answers now", automatic deletion after N days per presentation, export-then-delete |
| 🟡 | Profanity lists for sv/nb/da/fi | Curated lists and per-organisation lists in the admin UI |

## Release 0.3 — Scale and resilience

| Status | Item | Notes |
|---|---|---|
| 🟢 | Horizontal scaling | Room ownership via PostgreSQL advisory locks or NATS; broadcast fan-out through a pub/sub bus; sticky routing by join code |
| 🟢 | Load test in CI | Nightly `plenum-loadtest` run with 5,000 clients and latency budgets that fail the build |
| 🟡 | WebSocket transport | Optional alongside SSE for environments that prefer it; same snapshot protocol |
| 🟡 | Delta snapshots | Send only changed result fields to very large audiences (10,000+) |
| 🟡 | Proof-of-work join challenge | Optional, invisible cost on joins to make scripted ballot stuffing expensive without login |
| 🟡 | Read replicas | Results and exports from a replica |
| ⚪ | Edge/offline classroom mode | A Raspberry Pi/laptop hotspot mode for venues without internet |

## Release 0.4 — Integrations

| Status | Item | Notes |
|---|---|---|
| 🟢 | PowerPoint add-in | Plenum slide inside PowerPoint (Office web add-in), present without switching windows |
| 🟢 | Microsoft Teams meeting app | Side panel for presenters, stage view for the big screen |
| 🟡 | Google Slides add-on | Same model as the PowerPoint add-in |
| 🟡 | Zoom app | In-meeting panel |
| 🟡 | LMS integration (LTI 1.3) | Moodle, Canvas, itslearning — common in Nordic schools |
| 🟡 | Webhooks & outbound events | Signed webhooks for session started/ended, export ready |
| 🟡 | Public API tokens | Scoped personal access tokens for automation |
| ⚪ | Calendar invites with join codes | Outlook/Google add-ins |

## Release 0.5 — Assisted authoring (AI, opt-in)

The MVP ships deterministic, offline generators. Next:

| Status | Item | Notes |
|---|---|---|
| 🟢 | Pluggable LLM provider | Interface behind the existing generators; providers configured in YAML (self-hosted models first, cloud APIs optional); disabled by default; every call audited |
| 🟢 | Summarise open answers and Q&A | Clustered themes with representative quotes, live on the presenter view |
| 🟡 | Question suggestions while editing | Better distractors for quizzes, neutral wording checks for surveys |
| 🟡 | Moderation assistance | Flag toxic or personal data in Q&A before it reaches the big screen |
| 🟡 | Speech → slides | Turn a recorded meeting (on-prem Whisper) into a summary deck |

## Release 0.6 — Insights over time

| Status | Item | Notes |
|---|---|---|
| 🟢 | Compare sessions | Same deck run several times (e.g. each class or each quarter) side by side |
| 🟡 | Trends | Pulse questions tracked over time with significance hints |
| 🟡 | Organisation dashboards | Aggregated, anonymised metrics for HR/teachers with k-anonymity thresholds |
| 🟡 | Report builder | PDF/PowerPoint export of results with branding |

## Release 1.0 — Certifiable

| Status | Item | Notes |
|---|---|---|
| 🟡 | External accessibility audit (WCAG 2.1 AA → 2.2 AA) | Published accessibility statement (tillgänglighetsredogörelse) |
| 🟡 | Penetration test and SBOM | CycloneDX SBOM per release, signed binaries and images (cosign), SLSA provenance |
| 🟡 | Hardened packages | RPM/DEB with SELinux module and AppArmor profile preinstalled |
| 🟡 | FIPS-capable build | Go BoringCrypto build tag for regulated customers |
| ⚪ | ISO 27001 / SOC 2 support pack | Control mapping for self-hosting customers |

## Backlog by area

**Question types:** 100-point allocation, image choice, pin on image, 2×2 matrix, numeric guess with distribution, "who said what" quiz, team quiz mode, survey branching.

**Presenter experience:** timer slides, confetti/celebration moments, music for quizzes, presenter mobile remote, rehearsal mode with simulated audience, undo/redo in the editor, slide templates per question type, Markdown in content slides.

**Branding:** theme marketplace inside the organisation, per-slide background override, video backgrounds, custom CSS (sandboxed) for enterprise.

**Uploaded media:** video upload with transcoding, image cropping, alt-text editor (required for WCAG on content slides).

**Languages:** UI in German, French, Icelandic, Northern Sami; right-to-left support; per-slide translations for bilingual events.

**Operations:** Helm chart, Terraform examples, backup/restore command, online schema migrations for PostgreSQL, OpenTelemetry tracing.

## Explicit non-goals

- A participant app or participant accounts.
- Selling or sharing participant data; tracking pixels; third-party analytics in the participant view.
- Competing with Mentimeter on the number of question types for its own sake.
