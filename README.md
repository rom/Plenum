<p align="center">
  <img src="assets/logo.svg" alt="Plenum" width="120">
</p>

<h1 align="center">Plenum</h1>

<p align="center"><b>Live polls, word clouds, quizzes and anonymous Q&A — self-hosted, private, hardened.</b><br>
An interactive cooperation tool for courses, trainings, exercises, conferences, workshops, all-hands and remote meetings.</p>

---

People join with a **code or QR code, directly in the browser. No app, no login, ever.** They vote in under ten seconds, and results animate live on the big screen while you keep full control from a separate presenter console.

Plenum is a single Go binary with an embedded Svelte app. It runs on your own server, in Sweden, the EU or on premises, and stores no personal data about participants.

| Participant (phone) | Big screen | Presenter console |
|---|---|---|
| ![Participant](docs/screenshots/participant-vote-registered.png) | ![Big screen](docs/screenshots/screen-word-cloud.png) | ![Presenter](docs/screenshots/presenter-console.png) |

## Features

* **Question types:**
  * multiple choice (bars, columns, donut, pie, dots)
  * word cloud (it grows live)
  * open text
  * scale and rating
  * ranking
  * 100 points (share a budget between options)
  * number guess with a revealed correct answer
  * 2×2 matrix (for example effort/impact)
  * pin on image, with a heat map
  * image choice (pictures with alt text)
  * slider with a hidden target
  * forms (text, number, e-mail, choices, checkbox, date, rating)
  * quiz with timer, points and leaderboard
  * Q&A
  * content slides, optionally with your own **data charts**: columns, bars, grouped and stacked, line, area, pie, donut, scatter, radar, funnel, KPI gauge, waterfall and table – paste the numbers straight from Excel or Google Sheets
* **Video** on slides: your own MP4/WebM files with captions, or opt-in YouTube, Vimeo and PeerTube embeds, with playback controlled from the presenter console.
* **Analytics over time:** compare rounds, sessions and cohorts (for example course runs), with trend charts and small-group suppression.
* **Live Q&A** with upvotes, anonymous by default, and pre-moderation.
* **Presenter control:** next/previous, hide results until you reveal them, lock voting, reset rounds, keyboard shortcuts, speaker notes, next-slide preview.
* **Editing:** undo and redo, voting timers on every question, hidden slides that next/previous skips, personal folders and tags.
* **Sharing:** give colleagues viewer, Q&A moderator, editor or co-owner access. Optional e-mail for forgotten passwords, invitations and share notifications.
* **Projector mode** (high contrast, larger text), a **phone remote** for the presenter, an installable participant app (PWA), and an optional WebSocket transport.
* **Integrations:** embed links, a PowerPoint add-in, a Google Slides add-on, Microsoft Teams and Zoom meeting apps, and learning platforms (Moodle, Canvas and others) over LTI 1.3 with deep linking and grade passback.
* **Co-editing** with presence and conflict-free merging of edits to different slides, and an **organisation template gallery**.
* **Three views:** an editor with live phone and big-screen preview, the presenter console, and the participant view.
* **Real-time engine:** votes are aggregated on the server and broadcast as snapshots every 250 ms over Server-Sent Events. It handles thousands of people voting at once and reconnects automatically on bad Wi-Fi; answers are kept on the phone until the server confirms that they are stored in the database, so a dropped connection or a server crash does not lose them. Only then does the phone say "saved" (an optional fast mode confirms sooner and says "sent"; see [CONFIG.md](docs/CONFIG.md#live)).
* **Anonymous, with double-vote protection:** a signed participant token, one answer per person, and rate limits.
* **Moderation:** profanity filter for English, Swedish, Norwegian, Danish and Finnish (handles leetspeak and look-alike characters), hide words, pre-moderate text.
* **Export** to CSV or Excel with chart data, and results reports as PDF, PowerPoint or Markdown (all pseudonymous, safe against formula injection).
* **Optional AI assistant**, off by default: local models (Ollama, llama.cpp), EU-hosted or other configured APIs draft questions, summarise answers into themes and suggest follow-ups. Participant identifiers are never sent, and there is always a non-AI fallback.
* **Slides → questions:** import PowerPoint (.pptx, with speaker notes and pictures), an outline, Markdown, CSV, Excel, Kahoot or Mentimeter files. **Conversations → slides:** recap decks from Q&A, open answers or transcripts. Both run locally, with no AI service.
* **Branding:** logo, colours, backgrounds, frames, layouts, previews, **39 themes** (light, dark, seasonal and nature themes, plus 17 style themes from *professional* and *executive* to *retro*, *futuristic* and *cinematic*), all checked for WCAG 2.1 AA contrast, and **21 self-hosted fonts** (sans, serif, display, handwriting, monospace and extra-legible).
* **27 built-in templates:** ready-made decks for all-hands, classrooms, retros, board votes, design crits, incident reviews, trivia nights, galas, hackathons, data-driven reviews, planning workshops and more, each with a matching theme and font.
* **Languages:** English, svenska, norsk, dansk, suomi.
* **Self-paced surveys:** audience pace with skip logic, for asynchronous use.
* **Team quizzes** and **smarter word clouds** that merge similar answers (with presenter undo).
* **Operators:**
  * RBAC (admin, presenter, analyst), groups, and delegated administration per school or department
  * TOTP MFA
  * OIDC and SAML 2.0 SSO (Entra ID, Google, Okta, Keycloak, …) and SCIM 2.0 provisioning
  * hash-chained, signed audit trail
* **Exam mode** (opt-in): participants sign in through your identity provider, and only a pseudonym is stored.
* **Compliance:** data exports for access requests, legal holds, retention per presentation, trash and four-eyes approval for deletions.
* **Operations:**
  * `/healthz`, `/readyz` and Prometheus `/metrics`
  * admin overview API
  * YAML configuration
  * SQLite, PostgreSQL or MariaDB
* **Hardened:**
  * Landlock, seccomp and dropped capabilities in-process
  * a hardened systemd unit
  * AppArmor and SELinux policies
  * strict CSP and defensive input handling
* **GDPR:** no participant personal data, retention purge, erase results, data residency through self-hosting.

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
| [USAGE.md](docs/USAGE.md) | Getting started, presenting, question types, export, admin, CLI |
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
| [INTEGRATIONS.md](docs/INTEGRATIONS.md) | PowerPoint, Google Slides, Teams, Zoom and LMS (LTI 1.3) setup |
| [CHANGELOG.md](docs/CHANGELOG.md) | What changed in each release |

Examples of use (all-hands, classroom, workshop, remote meeting, quiz, survey, town hall and 17 style templates) are in [`examples/`](examples). Deployment files (systemd, AppArmor, SELinux, Docker, Helm chart and Kubernetes manifests) are in [`deploy/`](deploy).

## Status

Version 0.1.0 (the MVP) is complete. Work on v0.2 is in progress. See [CHANGELOG.md](docs/CHANGELOG.md) for what has changed since, and [ROADMAP.md](docs/ROADMAP.md) for what comes next.

## Tech stack

* **Backend:** Go (standard library `net/http`, `log/slog`), with SQLite (`modernc.org/sqlite`, pure Go), PostgreSQL (`pgx`) or MariaDB/MySQL. Static binary, `CGO_ENABLED=0`.
* **Frontend:** Svelte 5, TypeScript and Vite. Custom SVG charts and word-cloud layout, self-hosted fonts, no third-party requests.
* **Realtime:** Server-Sent Events with server-side aggregation; answers are idempotent `POST`s with an `Idempotency-Key`, queued on the phone while offline.
* **Platforms:** runs on Linux (amd64 and arm64); develop on Linux or macOS.

## License

[MIT](LICENSE) © Plenum contributors. Security issues: see [SECURITY.md](SECURITY.md).
