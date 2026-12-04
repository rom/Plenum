<p align="center">
  <img src="assets/logo.svg" alt="Plenum" width="120">
</p>

<h1 align="center">Plenum</h1>

<p align="center"><b>Live polls, word clouds, quizzes and anonymous Q&A — self-hosted, private, hardened.</b><br>
An interactive cooperation tool for courses, trainings, exercises, conferences, workshops, all-hands and remote meetings.</p>

---

People join with a **code or QR code, directly in the browser, with no app and no login** (sign-in is only asked for in the opt-in exam mode and when a quiz is opened from a learning platform). They vote in under ten seconds, and results animate live on the big screen while you keep full control from a separate presenter console.

Plenum is a single Go binary with an embedded Svelte app. It runs on your own server, in Sweden, the EU or on premises. By default it stores no personal data about participants: no accounts, e-mail addresses or IP addresses; each participant gets a random id and may choose a nickname.

| Participant (phone) | Big screen | Presenter console |
|---|---|---|
| ![Participant](docs/screenshots/participant-vote-registered.png) | ![Big screen](docs/screenshots/screen-word-cloud.png) | ![Presenter](docs/screenshots/presenter-console.png) |

## Features

* **Question types:**
  * multiple choice (bars, columns, donut, pie, dots), image choice (pictures with alt text), yes/no and Net Promoter Score
  * word cloud (it grows live, with horizontal or vertical words), fill in the blanks (a cloud per blank) and open text
  * scale and rating, ranking, 100 points, slider with a hidden target, number guess with a revealed answer, categorise
  * pin on image with a heat map, and forms (text, number, e-mail, choices, checkbox, date, rating)
  * **workshop exercises:** two-axis positioning (effort/impact and nine other presets), quadrant brainstorming (SWOT, start/stop/continue, 4Ls), prediction → reveal → reflection, before/after, best–worst and pairwise comparison, and an optional confidence rating
  * **quiz** with timer, points, teams and leaderboard: choice, true or false, type the answer, correct order, matching pairs (also with pictures), closest number, sort into groups and graded free text, with an explanation after the reveal
  * Q&A
  * content slides, optionally with your own **data charts**: columns, bars, grouped and stacked, line, area, pie, donut, scatter, radar, funnel, KPI gauge, waterfall and table – paste the numbers straight from Excel or Google Sheets
* **Video and sound** on slides: your own MP4/WebM files with captions, or opt-in YouTube, Vimeo and PeerTube embeds; soundtracks and sound effects on the big screen and, for people who turn sound on, on phones, with mute everywhere.
* **Analytics over time:** compare rounds, sessions and cohorts (for example course runs), with trend charts and small-group suppression.
* **Live Q&A** with upvotes, anonymous by default, pre-moderation, and a moderator role with replies, labels, speaker assignment, merging of duplicates and a follow-up list.
* **Presenter control:** next/previous, hide results until you reveal them, lock voting, reset rounds, keyboard shortcuts, speaker notes, next-slide preview, **ask a follow-up** question from the console, big-screen zoom from 50 to 300 %, and an optional **progress meter** on phones.
* **Joining:** choose your own session code (4–12 letters or digits) or use QR-only joining with a rotating link; a full-screen join QR code on the big screen.
* **Rehearsal and demo mode:** run a presentation with 5–500 simulated participants; nothing is stored.
* **Scheduled and recurring sessions:** open a presentation, quiz or survey at a set time, daily, weekly or monthly, with answering windows, invitations and calendar files.
* **Editing:** undo and redo, voting timers on every question, hidden slides that next/previous skips, personal folders and tags.
* **Sharing:** give colleagues viewer, Q&A moderator, editor or co-owner access, and share read-only **result links** (live or frozen, with expiry and revocation) with people who have no account. Optional e-mail for forgotten passwords, invitations and share notifications.
* **Projector mode** (high contrast, larger text), a **phone remote** for the presenter, an installable participant app (PWA), and an optional WebSocket transport.
* **Integrations:** embed links, a PowerPoint add-in, a Google Slides add-on and a signed-in Google Slides import, Microsoft Teams and Zoom meeting apps, set-up checks for administrators, and learning platforms (Moodle, Canvas and others) over LTI 1.3 with deep linking and grade passback. Each organisation registers the apps for its own tenant; they are not listed in the vendors' stores.
* **Co-editing** with presence and merging of edits to different slides, a **content catalogue** of reusable questions, quiz sets and templates with review, versions and question statistics, and an **organisation template gallery**.
* **Three views:** an editor with live phone and big-screen preview, the presenter console, and the participant view.
* **Real-time engine:** votes are aggregated on the server and broadcast as snapshots every 250 ms over Server-Sent Events (or WebSocket). It is built for thousands of people voting at once ([measured baselines](docs/LOADTEST.md)) and reconnects automatically on bad Wi-Fi. By default answers are kept on the phone until the server confirms that they are stored in the database, so a dropped connection or a server crash does not lose them; only then does the phone say "saved" (an optional fast mode confirms sooner and says "sent"; see [CONFIG.md](docs/CONFIG.md#live)).
* **Anonymous, with double-vote protection:** a signed participant token, one answer per person, and rate limits.
* **Moderation:** profanity filter for English, Swedish, Norwegian, Danish and Finnish (handles leetspeak and look-alike characters), hide words, pre-moderate text.
* **Export and reports:** CSV and Excel with chart data; results, a report builder, breakdowns ("Break down by…" with small-group suppression) and session insights as PDF, PowerPoint, Word, RTF, Markdown, SVG or JPG. Exports are pseudonymous and neutralise spreadsheet formulas.
* **Optional AI assistant**, off by default: local models (Ollama, llama.cpp), EU-hosted or other configured APIs draft questions, summarise answers into themes and suggest follow-ups. Participant identifiers are not included in prompts, and every feature has a non-AI fallback.
* **Slides → questions:** import PowerPoint (.pptx, with speaker notes and pictures), an outline, Markdown, CSV, Excel, Kahoot or Mentimeter files. **Conversations → slides:** recap decks from Q&A, open answers or transcripts. Both run locally, with no AI service.
* **Branding:** logo, colours, backgrounds, frames, layouts, previews, **39 themes** (light, dark, seasonal and nature themes, plus 17 style themes from *professional* and *executive* to *retro*, *futuristic* and *cinematic*), all checked for WCAG 2.1 AA contrast, and **21 self-hosted fonts** (sans, serif, display, handwriting, monospace and extra-legible).
* **28 built-in templates:** ready-made decks for all-hands, classrooms, retros, board votes, design crits, incident reviews, trivia nights, galas, hackathons, data-driven reviews, planning and decision workshops and more, each with a matching theme and font.
* **Languages:** English, svenska, norsk, dansk, suomi. Everything the audience sees follows the presentation's language, whatever the presenter's interface language.
* **Self-paced surveys:** audience pace with skip logic, for asynchronous use.
* **Team quizzes** and **smarter word clouds** that merge similar answers (with presenter undo).
* **Operators:**
  * RBAC (admin, presenter, analyst), groups, and delegated administration per school or department
  * TOTP MFA
  * OIDC and SAML 2.0 SSO (Entra ID, Google, Okta, Keycloak, …) and SCIM 2.0 provisioning
  * hash-chained, signed audit trail
* **Exam mode** (opt-in): participants sign in through your identity provider, and only a pseudonym is stored. Learners launched from an LMS are pseudonymous too; names and e-mail addresses are only received when an administrator allows it per platform.
* **Compliance:** data exports for access requests, legal holds, retention per presentation, trash and four-eyes approval for deletions.
* **Operations:**
  * `/healthz`, `/readyz` and Prometheus `/metrics`
  * admin overview API
  * YAML configuration
  * SQLite, PostgreSQL or MariaDB
  * scale-out over several nodes with a Redis or NATS bus, a Helm chart and Kubernetes manifests
  * signed, reproducible releases with SBOMs, and an upgrade and rollback guide
* **Hardened:**
  * Landlock, seccomp and dropped capabilities in-process
  * a hardened systemd unit
  * AppArmor and SELinux policies
  * strict CSP and defensive input handling
* **GDPR:** no participant personal data by default (see exam mode and LMS above), retention purge, erase results, data residency through self-hosting.

## Quick start

```bash
make build
./bin/plenum serve -dev      # prints an admin login, then open http://localhost:8080
```

Choose the address and port on the command line (they override the config file):

```bash
./bin/plenum serve -dev -port 9000                       # http://localhost:9000
./bin/plenum serve -config plenum.yaml -address 0.0.0.0  # all interfaces, configured port
./bin/plenum serve -config plenum.yaml -listen [::]:8443 -public-url https://live.example.org
```

Or with Docker:

```bash
docker build -f deploy/docker/Dockerfile -t plenum .
docker run --rm -p 8080:8080 -v plenum-data:/var/lib/plenum plenum
```

Create a presentation (it starts with a question ready to edit) and click **Present**. Show the big-screen window on the projector, and ask people to scan the QR code.

## Documentation

| Document | Contents |
|---|---|
| [USAGE.md](docs/USAGE.md) | Getting started, presenting, scheduling, rehearsals, question types, export and sharing, admin, CLI |
| [CONFIG.md](docs/CONFIG.md) | Every configuration key; sample files in [`config/`](config) |
| [KUBERNETES.md](docs/KUBERNETES.md) | Helm chart, kustomize manifests, seccomp and AppArmor profiles for Kubernetes |
| [UPGRADING.md](docs/UPGRADING.md) | Backups, database migrations, upgrade and rollback for systemd, Docker, Helm and cluster mode |
| [RELEASES.md](docs/RELEASES.md) | Verifying signed releases (cosign, checksums, provenance), SBOMs, reproducible builds, versioning and support |
| [API.md](docs/API.md) | HTTP API and realtime protocol |
| [ARCHITECTURE.md](docs/ARCHITECTURE.md) | Components, data flow, persistence, scaling |
| [ASR.md](docs/ASR.md) | Architecturally significant requirements |
| [DESIGN.md](docs/DESIGN.md) | UX principles, visual design, accessibility, positioning |
| [ACCESSIBILITY.md](docs/ACCESSIBILITY.md) | WCAG 2.1 AA testing and accessibility statement templates |
| [SECURITY.md](docs/SECURITY.md) | Hardening, authentication, RBAC, privacy and GDPR |
| [THREATMODEL.md](docs/THREATMODEL.md) | STRIDE threat model and abuse cases |
| [TESTS.md](docs/TESTS.md) | Test strategy, categories, coverage, load testing |
| [LOADTEST.md](docs/LOADTEST.md) | Cluster load testing: method, measured baselines, the 50 000-participant procedure |
| [MVP.md](docs/MVP.md) | MVP scope and acceptance criteria |
| [ROADMAP.md](docs/ROADMAP.md) | What comes next |
| [INTEGRATIONS.md](docs/INTEGRATIONS.md) | PowerPoint, Google Slides (add-on and signed-in import), Teams, Zoom and LMS (LTI 1.3) setup, set-up checks and troubleshooting |
| [CHANGELOG.md](docs/CHANGELOG.md) | What changed in each release |

Examples of use (all-hands, classroom, workshop, decision workshop, remote meeting, quiz, survey, town hall and 17 style templates) are in [`examples/`](examples). Deployment files (systemd, AppArmor, SELinux, Docker, Helm chart and Kubernetes manifests) are in [`deploy/`](deploy).

## Status

Version 0.1.0 (the MVP) is released. The roadmap items of v0.2 to v0.7 are implemented and not yet released under a version number; a few are still open, among them an external accessibility audit, store listings and vendor certification for the presentation and meeting apps, and the 50 000-participant load test on real infrastructure. See [CHANGELOG.md](docs/CHANGELOG.md) for what has changed and [ROADMAP.md](docs/ROADMAP.md) for what is done and what comes next.

## Tech stack

* **Backend:** Go (standard library `net/http`, `log/slog`), with SQLite (`modernc.org/sqlite`, pure Go), PostgreSQL (`pgx`) or MariaDB/MySQL. Static binary, `CGO_ENABLED=0`.
* **Frontend:** Svelte 5, TypeScript and Vite. Custom SVG charts and word-cloud layout, self-hosted fonts, no third-party requests.
* **Realtime:** Server-Sent Events with server-side aggregation; answers are idempotent `POST`s with an `Idempotency-Key`, queued on the phone while offline.
* **Platforms:** runs on Linux (amd64 and arm64); develop on Linux or macOS.

## License

[MIT](LICENSE) © Plenum contributors. Security issues: see [SECURITY.md](SECURITY.md).
