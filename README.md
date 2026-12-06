<p align="center">
  <img src="assets/logo.svg" alt="Plenum logo" width="120">
</p>

<h1 align="center">Plenum</h1>

<p align="center"><b>Live polls, quizzes, workshop exercises and Q&A that you host yourself.</b><br>
For lectures, trainings, workshops, conferences, all-hands and remote meetings.</p>

---

People join from their own phone with a code or QR code, in the browser: no app, and no login by default. They answer in a few seconds, the results build up live on the big screen, and you run the session from a separate presenter console. Plenum is a single Go binary with an embedded Svelte app that runs on your own server, and by default it stores no personal data about participants.

![A big screen with the join address, code and QR code at the top, the question "Where should we hold the summer meetup?", a countdown and live results as bars, next to a phone that says "Your answer is saved" and shows the same results.](docs/screenshots/readme/hero.png)

*A multiple-choice question on the big screen, and a participant's phone after answering.*

**Contents:** [What you can do](#what-you-can-do) · [Question types](#question-types-and-variants) · [Highlights](#highlights) · [Quick start](#quick-start) · [Documentation](#documentation) · [Status](#status-and-roadmap) · [Tech stack](#tech-stack) · [Licence](#licence)

## What you can do

### 1. Create

Start from one of **48 built-in templates** in five languages (all-hands, classroom, retrospective, decision workshop, onboarding, sprint review, safety briefing, trivia night and more), from your organisation's templates and content catalogue, or from an empty presentation. Import slides from PowerPoint, an outline, Markdown, CSV or Excel. The editor shows a live preview of the phone and the big screen, and has undo and redo, hidden slides, speaker notes, timers and co-editing.

![The Templates dialog with Built-in and Organisation tabs, a search field and cards for templates such as "All-hands pulse", "Product launch" and "Annual board meeting", each with a preview in its own theme and its number of slides, language, theme, font and slide types.](docs/screenshots/readme/create-templates.png)

*Choose a template: each comes with slides, a matching theme and a font.*

![The editor for "Team day: planning the next quarter": the Add slide menu open over the slide list with types such as multiple choice, image choice, yes/no, word cloud, open answers, fill in the blanks and scales; the big-screen preview in the middle; and the question and its options on the right.](docs/screenshots/readme/create-editor.png)

*The editor with the Add slide menu open. Besides questions there are quiz questions, workshop exercises, Q&A and content slides.*

### 2. Present

Open the big screen on the projector and the presenter console on your laptop. The console shows the current slide, live results, speaker notes and what comes next; from there you reveal or hide results, lock voting, start countdowns, reset a round or ask a follow-up question. You can also present from inside PowerPoint, Google Slides, Teams or Zoom, or control the session from a phone.

![The big screen at the start of a session: the presentation title and the join bar with the address live.example.org, the session code and a QR code.](docs/screenshots/readme/present-big-screen.png)

*The big screen shows the address, the session code and a QR code throughout the session.*

![The presenter console: the session code and number of participants per team at the top, what participants see now (the question with its countdown and live results) in the middle, and on the right projector mode, big-screen zoom, the next slide, speaker notes and "Break down by".](docs/screenshots/readme/present-console.png)

*The presenter console: you control the session from here while the big screen shows only what the audience should see.*

![The "Use in PowerPoint, Google Slides, Teams or Zoom" dialog on the PowerPoint tab: four steps, the embed link and presenter console link with Copy buttons, the join QR code and a download of the add-in manifest.](docs/screenshots/readme/integrations-use-in.png)

*Use in… gives the steps and links for presenting from PowerPoint, Google Slides, Teams or Zoom.*

You can rehearse with 5 to 500 simulated participants before the real session, and schedule a presentation, quiz or survey to open at a set time, once or on a recurring schedule.

![The presenter console during a rehearsal: a bar saying "Simulated audience – nothing is saved" with 36 of 60 simulated participants, pause and speed controls and End rehearsal, above a ranking question with results from the simulated answers.](docs/screenshots/readme/rehearsal.png)

*A rehearsal: simulated participants answer so you can check timing and how the results look. Nothing is stored.*

![The lower part of the Schedule dialog for a weekly check-in: reminder minutes, what to do if the server was down at a start, a session label, and a table of the weekly starts with their answering windows, Skip buttons and calendar (ICS) downloads.](docs/screenshots/readme/schedule.png)

*A weekly schedule: each start opens for a day, and every start can be skipped or added to a calendar.*

### 3. Participate

Participants open the address or scan the QR code, enter the code and answer. They can pick a nickname if the presentation asks for one. The phone confirms when the answer is saved on the server; if the connection drops, the answer waits on the phone and is sent when it comes back.

![Three phones: the join page with the code 952 518 typed in, a multiple-choice question with a countdown and reaction buttons, and the confirmation "Your answer is saved" with the live results below.](docs/screenshots/readme/participate-phone.png)

*Join with the code, answer, and see the confirmation.*

Phones follow the presentation's language, not the presenter's, so a Finnish audience sees Finnish on the big screen and on their phones. Participants can turn on sound and make the text up to twice as large.

![The big screen and a phone in Finnish: the join bar, the question "Mikä päivä sopii seuraavalle työpajalle?" with its results, and the phone's confirmation and live results.](docs/screenshots/readme/audience-language.png)

*The audience language, here Finnish: the big screen and the phones follow the presentation, whatever language the presenter uses.*

![Three phones with a multiple-choice question: a "Turn on sound" button, the volume slider and "Turn sound off" after turning sound on, and the same view with the text at 200 %.](docs/screenshots/readme/phone-accessibility.png)

*On the phone: sound is off until the participant turns it on, and the text size goes from 80 to 200 %.*

Surveys can also run at the audience's own pace, with skip logic and a progress meter in one of several designs.

![Four phones: a self-paced survey with a steps meter ("1/~4") and Previous and Next buttons, then a yes/no question with the progress shown as a ring, as a road with milestones along the bottom and as a gauge.](docs/screenshots/readme/survey-progress.png)

*A self-paced survey, and three more designs of the progress meter.*

### 4. Analyse

After the session, the results page has every question with its chart, breakdowns ("break down by…") with small-group suppression, a report builder, and exports to CSV, Excel, PDF, PowerPoint, Word and more. Analytics over time compares rounds, sessions and cohorts, such as several runs of a course.

![The top of the results page: the number of participants, export buttons (PDF report, PowerPoint, Markdown, CSV, Excel and more formats), and "Break down by…" with a table of how the answers to one question split by the answer to another, small groups merged into "Other".](docs/screenshots/readme/analyse-breakdown.png)

*Results with exports and a breakdown; groups of fewer than five are merged to protect anonymity.*

![The results page further down: a bar chart for the multiple-choice question and a word cloud for "One word for the past quarter".](docs/screenshots/readme/analyse-results.png)

*Every question with its chart.*

![A trend chart of the mean rating of a course question across three course runs, Autumn 2025 to Autumn 2026, with the same values in a table.](docs/screenshots/usage/analytics-trend.png)

*Analytics over time: the same question across three runs of a course.*

### 5. Share and reuse

Share results with people who have no account through a result link, live or frozen, with an expiry date that you can revoke. Give colleagues viewer, Q&A moderator, editor or co-owner access. Questions, quiz sets and templates that work well go into the content catalogue, with review, versions and statistics on how each question has done.

![A shared result page: "Shared results", the presentation title, the snapshot time and expiry date, Download PDF and Print buttons, and the results of each question.](docs/screenshots/readme/share-result-link.png)

*A frozen result link, as the recipient sees it.*

![The share dialog: the owner, one colleague who can edit and present, one co-owner, and a field to give a group access.](docs/screenshots/usage/share-dialog.png)

*Share a presentation with colleagues and choose their role.*

![The content catalogue: filters and a list of 147 items (templates and questions, each approved and shared with the organisation) on the left, and on the right the selected "Friday quiz" template with its status, version, owner, uses and content.](docs/screenshots/readme/reuse-catalogue.png)

*The content catalogue: reusable questions, quiz sets and templates, with review and versions.*

### 6. Administer

Administrators manage the organisation in one place: settings, users and roles, units and groups with delegated administrators, single sign-on (OIDC, SAML) and SCIM provisioning, the audit log, legal holds and data requests, retention, integrations with their set-up checks, and the usage dashboard.

![Administration, Settings tab: the Moderation section with the profanity filter set to "mask", the lists of extra and allowed words, and for each setting its key, help text, default and value in the configuration file; below it the Privacy and retention section, and a bar with "Save changes" at the bottom.](docs/screenshots/readme/admin-settings.png)

*Admin → Settings: change the server's configuration without editing the file or restarting.*

![Administration, Integrations tab: the set-up checks with a summary "15 passed, 4 warnings, 4 failed", the failed check "Public address uses https" with a guide link, an HSTS warning and passed checks.](docs/screenshots/readme/admin-integrations.png)

*The integration set-up checks. Here some fail on purpose: the test server runs without HTTPS.*

![Administration, Units tab: a fictional municipality with districts and schools as a tree, and the selected district with its unit administrator.](docs/screenshots/usage/admin-units.png)

*Units and groups, each with its own administrators.*

![Administration, Audit log tab: a table of recent actions with time, user, action, target and outcome.](docs/screenshots/usage/admin-audit.png)

*The audit log is hash-chained and signed, so changes to it can be detected.*

## Question types and variants

Each picture shows the big screen with a participant's phone. All question types can have a countdown, and the results can be hidden until you reveal them.

| | | |
|---|---|---|
| ![A word cloud of answers to "One word for the past quarter", with the most frequent words largest and one word vertical, and the phone with a text field.](docs/screenshots/readme/type-word-cloud.png) | ![Six answers to "What should we start doing?" as cards on the big screen, and the phone with a text box and how many more answers can be sent.](docs/screenshots/readme/type-open-text.png) | ![Scale results for two statements, Workload and Team spirit, with the distribution and average of each, and the phone with buttons 1 to 5 per statement.](docs/screenshots/readme/type-scale.png) |
| *Word cloud: similar answers are merged, with undo.* | *Open text, shown as a wall of answers.* | *Scale with several statements.* |
| ![Ranking results with five priorities in order of their score, and the phone where items are tapped in order of importance.](docs/screenshots/readme/type-ranking.png) | ![An effort and impact grid with the average position of five ideas, and the phone with the ideas to place on a small grid.](docs/screenshots/readme/type-positioning.png) | ![A SWOT board with notes in strengths, weaknesses, opportunities and threats, and the phone where a participant picks a quadrant and writes a note.](docs/screenshots/readme/type-swot.png) |
| *Ranking.* | *Two-axis positioning, here effort and impact (one of ten presets).* | *Quadrant brainstorming, here SWOT.* |
| ![A quiz question on the largest ocean with a countdown and the number of answers, a phone with four coloured answer buttons, and a phone after the reveal saying "Correct!" with the score and the results.](docs/screenshots/readme/type-quiz.png) | ![A leaderboard with three teams and their scores beside a podium of the best individual players, and the phone with the participant's team marked.](docs/screenshots/readme/type-quiz-teams.png) | ![The Q&A wall with three questions ordered by upvotes, one marked answered, and the phone with a question box, an "Ask anonymously" option and upvote buttons.](docs/screenshots/readme/type-qa.png) |
| *Quiz: faster correct answers score more points.* | *Team quiz with team and individual leaderboards.* | *Q&A with upvotes, anonymous by default.* |
| ![A content slide reading "Break: 5 minutes" with a countdown at 4:57, and the phone showing the same slide and countdown.](docs/screenshots/readme/countdown-break.png) | ![Six big screens with the same question and results in the Light, Midnight, Sakura, Academic, Retro and Forest themes.](docs/screenshots/readme/themes.png) | |
| *A countdown on a content slide, on the screen and the phones.* | *Six of the 39 themes, each checked for WCAG 2.1 AA contrast.* | |

Also available:

* **Questions:** multiple choice (bars, columns, donut, pie, dots), image choice, yes/no, Net Promoter Score, fill in the blanks, 100 points, number, slider with a hidden target, pin on an image with a heat map, categorise and forms.
* **Workshop exercises:** prediction → reveal → reflection, before/after, best–worst choice, pairwise comparison and a confidence rating with any answer.
* **Puzzles:** a crossword that fills in on the big screen as words are solved, a word search, a jigsaw whose picture appears piece by piece, a sudoku (generated at three levels or typed in), a nonogram whose hidden picture (painted, built in or converted from an image) appears cell by cell, and bingo (classic with called terms, or buzzword) with a shuffled card per player; optional points for the fastest solvers.
* **Quiz kinds:** choice, true or false, type the answer, correct order, matching pairs, closest number, sort into groups and graded free text.
* **Content slides** with text, pictures, video with captions, sound and data charts (columns, bars, line, pie, scatter, radar, funnel, gauge, waterfall, table and more).
* **Picture library:** 354 icons and 101 clipart illustrations in 22 categories, including breaks and pauses, that take on the presentation's theme colours, plus 53 short animations that respect reduced motion, 112 inclusive avatars and 456 emoji, searchable in five languages ([USAGE](docs/USAGE.md#picture-library)).

[USAGE.md](docs/USAGE.md#question-types) describes each type and its options.

## Highlights

**Privacy.** By default participants have no account, and Plenum stores no names, e-mail addresses or IP addresses for them: each gets a random id and may choose a nickname. Two opt-in modes ask more: exam mode, where participants sign in through your identity provider and only a pseudonym is stored, and launches from a learning platform, where names and e-mail addresses are received only if an administrator allows it for that platform. Retention, erasure, data access exports and legal holds are built in. The optional AI assistant is off by default and can use local models. See [SECURITY.md](docs/SECURITY.md#privacy-and-gdpr).

**Security.** Operators sign in with a password and TOTP, or with OIDC or SAML single sign-on; roles and units limit what each person can do. The audit log is hash-chained and signed. On Linux the server restricts itself with Landlock, seccomp and dropped capabilities, and the repository has a hardened systemd unit and AppArmor and SELinux policies. Releases are reproducible and signed, with SBOMs. See [SECURITY.md](docs/SECURITY.md) and [THREATMODEL.md](docs/THREATMODEL.md).

**Accessibility.** Plenum aims for WCAG 2.1 AA in every view and is tested with axe-core in a real browser; the external audit is still to come, so the current status is partially compliant. It works with the keyboard and screen readers, has drag-free alternatives, contrast-checked themes and big-screen zoom from 50 to 300 %. The interface is in English, Swedish, Norwegian Bokmål, Danish and Finnish. See [ACCESSIBILITY.md](docs/ACCESSIBILITY.md).

**Scale.** The simplest set-up is one server with SQLite. For more participants, several nodes share PostgreSQL or MariaDB and a Redis or NATS bus behind a load balancer, with a Helm chart and Kubernetes manifests. By default an answer stays on the phone until the database has stored it. Measured baselines are in [LOADTEST.md](docs/LOADTEST.md).

**Integrations.** Present from PowerPoint (add-in) and Google Slides (add-on or import), run sessions inside Teams and Zoom meetings, and launch quizzes from Moodle, Canvas and other learning platforms over LTI 1.3 with grade passback. Each organisation registers the apps for its own tenant; they are not listed in the vendors' stores yet. See [INTEGRATIONS.md](docs/INTEGRATIONS.md).

## Quick start

From source, with Go and Make (the built web app is committed):

```bash
make build
./bin/plenum serve -dev      # SQLite in ./plenum.db; prints an admin login once
```

Open <http://localhost:8080/login> and sign in with the printed e-mail address (`admin@localhost`) and password. Create a presentation and click **Present**. `-port`, `-address`, `-listen` and `-public-url` set where it listens and the address it shows; see [USAGE.md](docs/USAGE.md#listen-address-and-port).

With Docker Compose and SQLite:

```bash
openssl rand -base64 24 > examples/secrets/admin_password
docker compose -f examples/docker-compose.sqlite.yml up -d --build
```

Then sign in at <http://localhost:8080/login> as `admin@example.org` with that password. Compose files for PostgreSQL and MariaDB are in [`examples/`](examples) (see [`examples/secrets/README.md`](examples/secrets/README.md)), sample configurations are in [`config/`](config), and the Helm chart and other deployment files are in [`deploy/`](deploy). To install a server for others to use (systemd, TLS, the first administrator), follow [INSTALLATION.md](docs/INSTALLATION.md).

## Documentation

| Document | Contents |
|---|---|
| [INSTALLATION.md](docs/INSTALLATION.md) | Step-by-step installation: release binary or source build, systemd, Docker, Kubernetes, database, TLS, first administrator, checks and troubleshooting |
| [USAGE.md](docs/USAGE.md) | User guide: presenting, scheduling, rehearsals, question types, results, sharing, administration and the command line |
| [TUTORIAL.md](docs/TUTORIAL.md) | A first presentation step by step; also in the app under Help, in five languages ([`docs/tutorial/`](docs/tutorial)) |
| [FAQ.md](docs/FAQ.md) | Over 200 short questions and answers; also in the app under Help, searchable, in five languages ([`docs/faq/`](docs/faq)) |
| [CONFIG.md](docs/CONFIG.md) | Every configuration key; sample files in [`config/`](config) |
| [INTEGRATIONS.md](docs/INTEGRATIONS.md) | PowerPoint, Google Slides, Teams, Zoom and learning platforms (LTI 1.3): set-up, checks and troubleshooting |
| [KUBERNETES.md](docs/KUBERNETES.md) | Helm chart, kustomize manifests, seccomp and AppArmor profiles |
| [UPGRADING.md](docs/UPGRADING.md) | Backups, migrations, upgrade and rollback |
| [RELEASES.md](docs/RELEASES.md) | Verifying signed releases, SBOMs, reproducible builds, versioning and support |
| [API.md](docs/API.md) | HTTP API and real-time protocol |
| [ARCHITECTURE.md](docs/ARCHITECTURE.md) | Components, data flow, persistence and scale-out |
| [ASR.md](docs/ASR.md) | Architecturally significant requirements |
| [DESIGN.md](docs/DESIGN.md) | UX principles, visual design and accessibility rules |
| [ACCESSIBILITY.md](docs/ACCESSIBILITY.md) | WCAG 2.1 AA target, testing, known limitations and statement templates |
| [SECURITY.md](docs/SECURITY.md) | Hardening, authentication, RBAC, privacy and GDPR |
| [THREATMODEL.md](docs/THREATMODEL.md) | STRIDE threat model and abuse cases |
| [TESTS.md](docs/TESTS.md) | Test strategy, categories and coverage |
| [LOADTEST.md](docs/LOADTEST.md) | Cluster load testing: method, measured baselines and the 50 000-participant procedure |
| [MVP.md](docs/MVP.md) | MVP scope and acceptance criteria |
| [ROADMAP.md](docs/ROADMAP.md) | What is done and what comes next |
| [CHANGELOG.md](docs/CHANGELOG.md) | What changed in each release |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Building, testing and regenerating the screenshots |
| [SECURITY.md](SECURITY.md) (root) | Reporting vulnerabilities |

Example presentations are in [`examples/presentations/`](examples/presentations), and deployment files (systemd, AppArmor, SELinux, Docker, Helm and Kubernetes) in [`deploy/`](deploy).

## Status and roadmap

Version 0.1.0 (the MVP) is released. The roadmap items of v0.2 to v0.7 and the first v0.8 items, such as countdowns on any slide, are implemented but not yet released under a version number. Still open are, among others, an external accessibility audit, store listings and vendor certification for the presentation and meeting apps, and the 50 000-participant load test on real infrastructure. See [CHANGELOG.md](docs/CHANGELOG.md) and [ROADMAP.md](docs/ROADMAP.md).

## Tech stack

* **Backend:** Go (standard library `net/http` and `log/slog`) with SQLite (pure Go), PostgreSQL or MariaDB/MySQL; one static binary built with `CGO_ENABLED=0`.
* **Frontend:** Svelte 5, TypeScript and Vite, with its own SVG charts and word-cloud layout and self-hosted fonts; no requests to third parties.
* **Real time:** results are aggregated on the server and sent as snapshots over Server-Sent Events or WebSocket; answers are idempotent requests, queued on the phone while it is offline.
* **Platforms:** runs on Linux (amd64 and arm64); development on Linux or macOS.

## Licence

[MIT](LICENSE) © Plenum contributors. The icons, clipart, avatars and animations of the picture library were drawn for Plenum and are under the same licence ([internal/art/NOTICE.md](internal/art/NOTICE.md)). To report a security issue, see [SECURITY.md](SECURITY.md).
