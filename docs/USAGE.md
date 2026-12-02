# Plenum user guide

Plenum is a self-hosted server for live polls, quizzes, word clouds and Q&A.
This guide has three parts:

- **[Participants](#2-participants)**: people answering on their phones.
- **[Presenters](#3-presenters)**: people who create and run presentations.
- **[Administrators](#4-administrators)**: people who install and operate
  Plenum.

[API.md](API.md) documents the HTTP API, and [CONFIG.md](CONFIG.md)
documents every configuration key.

## Contents

- [1. Quick start](#1-quick-start)
- [2. Participants](#2-participants)
- [3. Presenters](#3-presenters)
  - [3.1 Creating a presentation](#31-creating-a-presentation)
  - [3.2 Turn slides into questions](#32-turn-slides-into-questions)
  - [3.3 Turn a conversation into slides](#33-turn-a-conversation-into-slides)
  - [3.4 The editor and the 10 slide types](#34-the-editor-and-the-10-slide-types)
  - [3.5 Presentation settings](#35-presentation-settings)
  - [3.6 Themes and branding](#36-themes-and-branding)
  - [3.7 Presenting](#37-presenting)
  - [3.8 Keyboard shortcuts](#38-keyboard-shortcuts)
  - [3.9 Results, quiz answers and Q&A moderation](#39-results-quiz-answers-and-qa-moderation)
  - [3.10 Self-paced mode](#310-self-paced-mode)
  - [3.11 Results and export](#311-results-and-export)
- [4. Administrators](#4-administrators)
  - [4.1 First run and the bootstrap admin](#41-first-run-and-the-bootstrap-admin)
  - [4.2 Command-line reference](#42-command-line-reference)
  - [4.3 Users and roles](#43-users-and-roles)
  - [4.4 MFA and resetting it](#44-mfa-and-resetting-it)
  - [4.5 Audit trail](#45-audit-trail)
  - [4.6 Monitoring](#46-monitoring)
  - [4.7 Production checklist](#47-production-checklist)
- [5. Languages](#5-languages)

---

## 1. Quick start

1. Build the web UI and the server:

   ```sh
   make build
   ```

2. Start the server with the sample development configuration, using the
   binary that `make build` produced in `bin/` (the bootstrap admin
   `admin@example.org` gets the password from `PLENUM_ADMIN_PASSWORD`):

   ```sh
   PLENUM_ADMIN_PASSWORD='Choose-a-strong-one-42' ./bin/plenum serve -config config/plenum.yaml
   ```

3. Open **<http://localhost:8080>**.

You need a presenter or admin account before you can sign in. There are
two ways to get one:

- Set `auth.bootstrap.admin_email` and `auth.bootstrap.admin_password` in
  the config before the first start (see
  [4.1](#41-first-run-and-the-bootstrap-admin)).
- Create an account from the command line. The password is read from
  standard input:

  ```sh
  echo 'A-long-Passphrase-42' | plenum user create -config config/plenum.yaml \
    -email you@example.org -name "Your Name" -role presenter
  ```

Then sign in at <http://localhost:8080/login>. Open a template and press
**Present**. Then join from your phone, or from a second browser window, at
`http://localhost:8080/j/<code>`.

> **Admin accounts need MFA.** By default, admin accounts must set up an
> authenticator app (TOTP) at their first sign-in, because
> `auth.mfa.required_roles` is `[admin]`. Presenters can turn MFA on
> optionally under **Account**.

---

## 2. Participants

**Participants never log in, and never install an app.** All they need is
a browser.

### Joining

Use any one of these:

- **Scan the QR code** shown on the big screen.
- **Type the short link** shown on the screen. Two forms work:
  - `https://<host>/j/123456`
  - `https://<host>/123456`
- **Open the start page** `https://<host>/` and enter the 6-digit code.
  Spaces are ignored, so `123 456` works too. The administrator can make
  codes 6–10 digits long.

If the code is wrong, or the session has ended, the page says that the
session is not active.

If the presenter has turned on nicknames (common for quizzes), you are asked
for one. It is shown on the leaderboard. Otherwise you are anonymous.

### Answering

- You see one question at a time, and it follows the presenter's slide.
- When you have answered, you get a clear confirmation, such as **"Your
  vote is registered"** or **"Your answer is registered"**. Between
  questions you see **"Waiting for the next question…"**.
- Some questions let you change your answer (**Change answer**). Word
  clouds and open questions may accept several entries.
- Quiz questions have a countdown. When the presenter reveals the answer,
  you see **Correct!** or **Not quite**, and your points.
- On Q&A slides you can ask questions anonymously and upvote other
  people's questions. If the presenter moderates questions, yours appears
  after approval.
- If the presenter has enabled reactions, you can send emoji (👍 ❤️ 😂 😮
  👏 🎉 🤔). They float across the big screen.

### Poor connections and reconnecting

Plenum is built for weak conference wifi:

- **Your identity stays on the phone.** It is kept in the browser's local
  storage. When you reload the page or come back later, you are the same
  participant, and your earlier answers still show as registered. You
  cannot vote twice by reloading.
- **Live updates reconnect on their own.** If the connection drops, the
  phone retries with increasing pauses. After repeated failures it falls
  back to checking the server every few seconds, and it keeps trying to
  restore the live connection in the background.
- **Offline answers are queued.** If you answer while offline, the answer
  is saved on the phone and sent automatically when the connection
  returns. You see a notice that this is happening.
- **Rate limits.** Sending answers very fast may get **"Slow down a little
  and try again"**. This protects against scripted voting.

### Privacy

Answers are anonymous by default. Plenum does not ask for a name or an
email address. Exports identify participants only by a pseudonym such as
`P-3F9A1C`.

### Language

The participant page follows your browser language when it is English,
Swedish, Norwegian (Bokmål), Danish or Finnish. A presenter can set the
audience language for a presentation. You can always switch language with
the language picker.

---

## 3. Presenters

Sign in at `/login`, with email and password or with single sign-on if it
is configured. Your dashboard is at `/app`.

### 3.1 Creating a presentation

There are four ways to start a presentation:

| Option | What happens |
|--------|--------------|
| **New presentation** | Starts with an empty poll, so you can write your first question right away |
| **Templates** | Ready-made decks: All-hands pulse, Classroom quiz (the solar system), Icebreaker, Remote meeting energiser, Team retrospective, Training feedback, Workshop kickoff. Each one opens as your own copy. |
| **Generate** | Turn an outline, Markdown or PowerPoint file into questions ([3.2](#32-turn-slides-into-questions)), or a conversation into slides ([3.3](#33-turn-a-conversation-into-slides)) |
| **Import** | Paste or upload a YAML or JSON deck. Any presentation can be exported in this format and imported again, so the format works for sharing and versioning decks. [API.md § Deck format](API.md#43-deck-format-yamljson-import-and-export) describes it. |

You can also **duplicate** or **delete** a presentation from the dashboard.

### 3.2 Turn slides into questions

Choose **Generate**. Then either paste an outline (plain text or Markdown)
or upload a **.pptx** file. Plenum reads slide titles, bullet points and
speaker notes. The result is a deck with each slide as a content slide,
followed by an interactive question about it.

Pick a mode:

| Mode | What you get |
|------|--------------|
| **Mixed** (default) | Polls, rankings, word clouds and open questions, chosen from the bullets on each slide, plus a "How confident do you feel about each topic?" scale at the end |
| **Polls and word clouds** | Only polls ("Which matters most to you: …?") and word clouds |
| **Quiz** | A timed quiz question for every `Term: definition` bullet. The other definitions in the deck are used as wrong answers. A leaderboard is added at the end, and nicknames are turned on. |

These rules apply in every mode:

- A slide whose title ends in `?` becomes a poll if it has two or more
  bullets, and an open question otherwise.
- Each generated deck ends with a Q&A slide and a "Describe this session
  in one word" word cloud.

Outline format:

- New slides start at headings (`#`, `##`, …), at `---` lines, or at
  paragraphs that are not bullet lists.
- Bullets start with `-`, `*`, `+`, `•`, or a number followed by `.` or
  `)`.
- For quiz mode, write definitions as `Term: definition`. The separators
  `—`, `–`, ` - ` and `=` also work.

Generation runs entirely on your server. Nothing is sent to an external AI
service, and the same input always gives the same deck. Always review the
generated deck in the editor before you present it.

### 3.3 Turn a conversation into slides

Paste a meeting transcript, chat log or notes. Lines in the form
`Name: text` work best, but plain paragraphs are fine. Plenum builds a
summary deck with these slides:

- a title slide and a word cloud of the key terms;
- the main themes, and one slide per topic with its key points;
- decisions and action items, and open questions;
- a ranking ("Which theme should we prioritise?") and a poll on the open
  questions;
- "What did we miss?" and a Q&A slide.

**From a session.** On a finished session's results page, choose **Turn
answers into slides**. Plenum creates the same kind of summary deck, titled
*Insights: …*, from the session's open answers, word-cloud words and Q&A
questions. Participants appear only as pseudonyms.

### 3.4 The editor and the 10 slide types

The editor (`/app/edit/<id>`) has three areas:

- the slide strip, where you add, duplicate, reorder and delete slides;
- the editing panel for the selected slide;
- a live preview of the slide.

Changes are saved automatically. If the presentation is running, the
changes appear on the big screen and on phones immediately.

Every slide has these settings:

- **Title**, **description**, an **image** (upload or `https://` link) or
  a **video** (YouTube, Vimeo or a direct `.mp4`/`.webm` `https://` link).
- **Layout**: default, image left, image right or full-bleed image.
- **Speaker notes**: only you see them, in the presenter view.
- On interactive slides:
  - **Hide results until I reveal them**;
  - **Show results on participants' phones**;
  - **Allow participants to change their answer** (polls, scales,
    rankings and forms).

The slide types:

| Type | Use it for | Options |
|------|-----------|---------|
| **Poll** (multiple choice) | Votes and opinions | 1–30 options, each with an optional image. Single or multiple choice, with a maximum number of choices. Chart: bars, columns, donut, pie or dots. |
| **Word cloud** | Quick associations | Entries per participant (1–10, default 3). Words per entry (1–10, default 3). Display: cloud, tags or bubbles. Equal words are merged regardless of capitalisation. |
| **Open ended** | Free-text ideas and feedback | Answers per participant (1–10, default 1). Display: wall, list or ticker. |
| **Scales** | Rating statements | 1–20 statements. The range defaults to 1–5 and can span up to 20 steps (for example 0–10). Optional labels for the low and high ends. Results show a distribution and an average. |
| **Ranking** | Priorities | 2–20 items. Participants put them in order. The result is the group's priority, using Borda scores. |
| **Q&A** | Anonymous questions | **Moderation** (approve before showing) and **upvotes** |
| **Quiz question** | Knowledge checks | 2–10 options, at least one correct. Time limit (default 30 s). Points (default 1000). **Speed bonus**: faster correct answers score more, falling to half points at the buzzer. |
| **Leaderboard** | Quiz standings | Ranks participants by total quiz points. Ties are broken by speed. |
| **Form** | Sign-ups, checklists, structured feedback | 1–30 fields: text, long text, number, email, dropdown, radio buttons or checkboxes. Fields can be required and can have help text. |
| **Content** | Headings, text, bullets, images, static word clouds | Body text, up to 20 bullets, alignment (left or centre), size (normal, large or huge) |

Text is limited so that slides stay readable from the back row:

- titles: 300 characters;
- option labels: 200 characters;
- participants' open answers and questions: 280 characters (configurable).

### 3.5 Presentation settings

You find these settings in the editor:

| Setting | Effect |
|---------|--------|
| **Self-paced** | Participants move through the deck at their own pace ([3.10](#310-self-paced-mode)) |
| **Ask participants for a nickname** | Shows a nickname step when people join (for quiz leaderboards) |
| **Allow emoji reactions** | Participants can send floating reactions to the big screen |
| **Filter profanity** | Masks offensive words in word clouds, open answers and form text. On by default when the server filter is enabled. Q&A questions and nicknames are always filtered. |
| **Audience language** | Default language of the participant page, or automatic |

One more setting, `results_visibility: on_reveal`, hides the results of
every slide until you reveal them. It can be set in an imported deck or
through the API.

### 3.6 Themes and branding

Open **Themes & branding** (`/app/themes`). Choose a theme for each
presentation in the editor.

There are **25 built-in themes**:

| | | | | |
|---|---|---|---|---|
| Aurora | Light | Dark | Spring | Summer |
| Autumn | Winter | Sky | Rainbow | Camouflage |
| Ocean | Forest | Sunset | Desert | Nordic |
| Candy | Pastel | Lavender | Coffee | Retro |
| Neon | Classroom | Corporate | Monochrome | High contrast |

Every built-in theme keeps body text at WCAG 2.1 AA contrast or better.
**High contrast** uses black, white and yellow with the Atkinson
Hyperlegible font, for low-vision audiences.

You cannot edit a built-in theme directly. **Duplicate** it, or create a
**new theme**, and adjust:

- **Background**: solid colour, gradient (up to 4 colours, with an
  angle), mesh, or an uploaded **image** with a darkening overlay (0–90 %)
  and optional blur. Add a pattern: dots, grid, waves, confetti or noise.
- **Colours**: text, secondary text, primary, accent, card colour, and a
  2–12 colour chart palette. The editor warns you when text contrast falls
  below 4.5:1.
- **Fonts**: pick heading and body fonts, or **upload your own** (WOFF2,
  WOFF, TTF or OTF). You can upload a second custom font for body text.
- **Frame**: none, card, glass, outline, polaroid, neon or rounded. Also
  set the corner radius and the layout (centred, left or split).
- **Logo**: upload it and place it in any corner.
- **Animation style** (smooth, lively, calm or none) and the position of
  the join bar (top, bottom or hidden).

Uploaded images and fonts are checked by their actual file content.
Administrators can create **shared** themes that every presenter can use.

Instance-wide branding is set by the administrator in the `branding`
config section: product name, UI colours, logo, a custom join domain,
support link and footer.

### 3.7 Presenting

From the dashboard or the editor, press **Present**. This starts a live
session and gives it a join code. If a session for the presentation is
already running, you rejoin that session instead, so your audience is
never split.

Plenum has two windows for a live session:

| Window | URL | Purpose |
|--------|-----|---------|
| **Presenter view** | `/app/present/<session-id>` | Your control panel. It shows the current slide, participant and online counts, response counts per slide, results (even when hidden from the audience), speaker notes, the Q&A moderation queue, and all controls. |
| **Audience screen** | `/app/screen/<session-id>` | The big screen for the projector or for screen sharing. It shows only what the audience should see, with large type and the join code. Press **F** for fullscreen. The mouse cursor hides itself. |

In the presenter view, choose **Open audience screen** to open the second
window. Typical setups:

- **Projector or second monitor.** Drag the audience screen to the
  projector and make it fullscreen (**F**). Keep the presenter view on
  your laptop.
- **Teams, Zoom or Meet.** Share only the audience-screen window, not your
  whole desktop. Keep the presenter view private.
- **Next to PowerPoint.** Run your PowerPoint slides as usual. When it is
  time for a question, switch to the Plenum audience-screen window with
  Alt+Tab or Cmd+Tab, then switch back. Both Plenum windows accept the
  same keyboard shortcuts, and they work with most presentation clickers,
  because clickers send arrow or Page Up/Down keys.

Further controls:

- **Copy join link** copies the participant link.
- **Show join code** (**J**) puts a large join code and QR overlay on the
  big screen.
- **End session** stops answering and takes you to the results.

Sessions that are left running end automatically after
`live.session_expiry` (default 72 h).

If the presenter view loses its connection, it says so and reconnects on
its own. The session state is stored on the server, so you can reload, or
switch laptops, and continue on the same slide.

### 3.8 Keyboard shortcuts

These work in both the presenter view and the audience screen. They are
ignored while you type in a text field. Press **?** in the presenter view
to show the list.

| Key | Action |
|-----|--------|
| → / Space / Page Down / `n` | Next slide |
| ← / Page Up / `p` | Previous slide |
| `R` | Show or hide results |
| `L` | Close or open voting |
| `B` / `.` | Blank the screen, or show it again |
| `J` | Show or hide the join code overlay |
| `C` | Reveal the quiz answer (quiz slides only) |
| `F` | Fullscreen (audience screen) |
| `?` | Show keyboard shortcuts (presenter view) |

### 3.9 Results, quiz answers and Q&A moderation

| Control | What it does |
|---------|--------------|
| **Show / hide results** (`R`) | With **Hide results until I reveal them** on a slide, or `results_visibility: on_reveal`, the big screen shows only the response count until you press `R`. This avoids herd voting. The presenter view always shows you the live results. Participants' phones show results only if the slide has **Show results on participants' phones**. |
| **Close / open voting** (`L`) | Locks the current slide; late answers are refused with "Voting is closed for this question". Opening it again also restarts a quiz timer. |
| **Reset results** | Deletes every answer to the current slide, after a confirmation. Use it after a test run. Resets are recorded in the audit log. |
| **Reveal answer** (`C`) | Quiz slides: shows the correct option on the screen and on phones, where participants see whether they were right and their points. Revealing also locks the question. The correct answer is never sent to phones before this. |
| **Blank screen** (`B`) | Blanks the big screen, for example while you talk. Moving to another slide un-blanks it. |

**Q&A moderation.** With **Moderation** on, new questions wait in the
presenter view under *Waiting for approval*. Each question has these
actions:

- **Approve** shows it on the big screen and on phones.
- **Hide** removes it.
- **Mark answered** moves it to the bottom of the list.
- **Restore** brings back a hidden question.

Questions are sorted by upvotes. Profanity is masked automatically.

### 3.10 Self-paced mode

Turn on **Self-paced** in the editor for surveys, homework or feedback that
people answer in their own time.

- Participants get the whole deck on their phone and move through it with
  **Next** and **Previous**. They see "Question *n* of *total*", and a
  thank-you message when everything is answered.
- Answers and Q&A questions are accepted for any slide, in any order.
- Quiz questions have no time limit in this mode, and correct answers get
  full points.
- Leave the session running, without presenting, for as long as you
  collect answers. It ends automatically after `live.session_expiry`
  (default 72 h, set by the administrator), so end it yourself when you
  are done.

### 3.11 Results and export

The **Sessions** page (`/app/sessions`) lists your past and running
sessions. Open one to see the results (`/app/results/<session-id>`): every
slide's results, all Q&A questions, and the participant count.

Export options:

| Export | Contents |
|--------|----------|
| **Excel** (`.xlsx`) | Three sheets: *Session* (metadata), *Summary* (aggregated per slide) and *Responses* (every answer) |
| **CSV (all answers)** | One row per answer and per Q&A question: slide, title, type, participant pseudonym, UTC time, answer |
| **CSV (summary)** | Aggregated rows per slide: counts, averages, rankings |

Exports are safe to open in Excel. Cells that look like formulas are
neutralised, and CSV files are UTF-8 with a BOM, so characters such as
å, ä, ö and ø display correctly.

**Delete session data** removes a session and all of its answers.
Administrators can also have ended sessions deleted automatically after a
retention period. See `live.results_retention` in
[CONFIG.md](CONFIG.md#14-gdpr-and-data-retention).

---

## 4. Administrators

### 4.1 First run and the bootstrap admin

On first start with an empty database, Plenum does the following:

1. Applies database migrations, if `database.auto_migrate` is true (the
   default).
2. Seeds the 25 built-in themes. They are refreshed on every start, so
   upgrades bring theme fixes.
3. Creates the first administrator, if `auth.bootstrap.admin_email` and
   `auth.bootstrap.admin_password` (or `admin_password_file`) are set **and
   no users exist yet**. The password must meet the password policy.
4. Creates `<data_dir>/secret.key`, if `auth.mfa.encryption_key` is not
   set. This key encrypts TOTP secrets. **Back it up** together with the
   database.

```yaml
auth:
  bootstrap:
    admin_email: admin@example.org
    admin_password_file: /etc/plenum/admin-password   # chmod 600
```

After the first start, remove the bootstrap keys. They are ignored once
users exist. When the bootstrap admin signs in for the first time, they
must enrol MFA.

### 4.2 Command-line reference

Every command accepts `-config <file>`. Without it, Plenum uses
`$PLENUM_CONFIG`, or `./plenum.yaml` if present, or else the built-in
defaults. Commands that use the database apply migrations first when
`database.auto_migrate` is true.

| Command | Description |
|---------|-------------|
| `plenum serve` | Run the server. It opens the socket and the database, applies the sandbox (see `hardening`) and serves until SIGTERM or SIGINT, then shuts down gracefully and flushes pending answers. |
| `plenum migrate` | Apply database migrations and exit |
| `plenum user create -email <e> [-name <n>] [-role admin\|presenter\|auditor]` | Create a user. The default role is `presenter`. The password is read from **stdin** (first line). An empty password creates an SSO-only account. |
| `plenum user list` | List users: email, role, MFA status, disabled flag, ID |
| `plenum user set-role -email <e> -role <r>` | Change a user's role and sign them out everywhere |
| `plenum user reset-mfa -email <e>` | Turn off MFA for a user who lost their phone, and sign them out |
| `plenum import -owner <email> deck.yaml [more.yaml …]` | Import YAML or JSON decks as presentations owned by a user |
| `plenum audit verify` | Verify the audit trail hash chain. Exits non-zero and names the broken entry if the chain was tampered with. |
| `plenum config check` | Validate the configuration file and exit |
| `plenum version` | Print version, commit and build date |
| `plenum help` | Show usage |

Examples:

```sh
# Create an admin without the password ending up in shell history
read -rs PW && echo "$PW" | plenum user create -config /etc/plenum/plenum.yaml \
  -email alice@example.org -name "Alice" -role admin; unset PW

plenum user list -config /etc/plenum/plenum.yaml
plenum user set-role -config /etc/plenum/plenum.yaml -email bob@example.org -role auditor
plenum import -config /etc/plenum/plenum.yaml -owner alice@example.org examples/*.yaml
plenum audit verify -config /etc/plenum/plenum.yaml
# audit chain OK (1234 entries)
```

The `user set-role`, `user reset-mfa` and `user create` commands are
recorded in the audit trail with the actor `cli:<os-user>`.

### 4.3 Users and roles

Manage users in the web UI under **Administration → Users** (`/app/admin`),
with the CLI, or through the admin API.

| Role | Can do |
|------|--------|
| **Administrator** | Everything: own and others' presentations and sessions, shared themes, user management, audit trail, monitoring, all results |
| **Presenter** | Create, edit and present their own presentations; create their own themes; see and export results of their own sessions |
| **Auditor** | Read-only oversight: audit trail, system overview and metrics, and results and exports of **all** sessions. Cannot create or present. |

When you add a user, you can set an initial password. Leave it empty for
SSO-only accounts.

Changing someone's role, disabling the account or setting a new password
signs that user out of every session immediately. Some safety limits
apply:

- administrators cannot change their own role;
- administrators cannot disable or delete themselves;
- deleting a user also deletes that user's presentations.

With **OIDC single sign-on**, users can be created automatically on first
login. Their role can follow IdP groups through `auth.oidc.role_mapping`;
see [CONFIG.md § auth.oidc](CONFIG.md#62-authoidc). You can turn off
password login entirely with `auth.local_login: false`.

Accounts are locked temporarily after repeated failed logins (default: 10
failures lock the account for 15 minutes). Setting a new password for the
user clears the lock.

### 4.4 MFA and resetting it

Users set up TOTP under **Account**. Any authenticator app works (6 digits,
30 s). When MFA is enabled, the user gets 10 one-time **recovery codes**.
Each code can replace a TOTP code once.

Roles listed in `auth.mfa.required_roles` (default `admin`) must enrol
before they can do anything else. They cannot turn MFA off. With OIDC and
`trust_idp_mfa: true`, an MFA login at the identity provider counts.

If a user loses their authenticator and their recovery codes, reset MFA in
one of two ways:

- **Web UI:** **Administration → Users → Reset MFA**
- **CLI:** `plenum user reset-mfa -email user@example.org`

The user's sessions are revoked. If their role requires MFA, they enrol
again at the next sign-in.

### 4.5 Audit trail

Plenum records security-relevant events in an append-only, hash-chained
audit log:

- sign-ins and failures, lockouts and MFA events;
- permission denials;
- user and role changes;
- presentation creation, import, generation and deletion;
- session start, end, reset, Q&A moderation, export and deletion;
- retention runs.

You can view and check it in three ways:

- **Web UI:** **Administration → Audit trail**. Filter by action, and use
  **Verify integrity**.
- **CLI:** `plenum audit verify`
- **API:** `GET /api/v1/admin/audit` and `/api/v1/admin/audit/verify`

Each entry records:

- the time;
- the actor (user email, `system`, or `cli:<user>`);
- the action, target and outcome (`success`, `failure` or `denied`);
- the client IP;
- request details.

With `audit.log_to_stdout: true`, entries are also written to the server
log, so a SIEM can collect them. Entries older than `audit.retention`
(default 365 days) are purged. Verification starts from the oldest entry
still retained.

### 4.6 Monitoring

| Endpoint | Use |
|----------|-----|
| `GET /healthz` | Liveness probe: always `200` while the process runs |
| `GET /readyz` | Readiness probe: `503` if the database is unreachable or the server is shutting down |
| `GET /metrics` | Prometheus metrics: HTTP rates and latency, live rooms, participants, open streams, votes, joins, broadcasts, dropped messages, database write errors, memory |
| `GET /api/v1/admin/overview` | JSON overview: version, uptime, database status and schema version, counts, live rooms, runtime stats, and the **sandbox status** (which hardening steps were applied) |

`/metrics` and the overview need either a logged-in admin or auditor, or
`Authorization: Bearer <monitoring.token>`.

```yaml
# prometheus.yml
scrape_configs:
  - job_name: plenum
    scheme: https
    authorization:
      credentials_file: /etc/prometheus/plenum-token
    static_configs:
      - targets: ["plenum.example.org"]
```

**Administration → Overview** in the web UI shows the same overview data.

Metrics worth alerting on:

- `plenum_db_flush_errors_total` increasing: answers could not be written.
- `plenum_dropped_messages_total` rising quickly: clients are too slow, or
  the network is saturated.
- `/readyz` returning non-200.

### 4.7 Production checklist

- Start from `config/plenum.production.yaml`, and use PostgreSQL or
  MariaDB (`config/plenum.postgres.yaml`, `config/plenum.mariadb.yaml`)
  for larger installations. See [CONFIG.md](CONFIG.md).
- Set `server.public_url` to your `https://` URL. Configure TLS
  (`server.tls_cert` and `server.tls_key`) or a reverse proxy, and list
  the proxy in `server.trusted_proxies`.
- Keep secrets in `*_file` keys, with `chmod 600` files.
- Use the hardened systemd unit and the AppArmor, SELinux and seccomp
  profiles in `deploy/`. Keep `hardening.enabled: true`, and consider
  `hardening.strict: true`.
- Set retention to match your data-protection policy
  (`live.results_retention`, `audit.retention`).
- For large audiences behind one NAT (schools, conferences), raise
  `limits.join_per_minute` and `live.max_streams_per_ip`.
- Back up the database and `storage.data_dir`, including
  `secret.key` and `assets/`.

---

## 5. Languages

The whole web interface is available in five languages:

| Code | Language |
|------|----------|
| `en` | English |
| `sv` | Svenska (Swedish) |
| `nb` | Norsk bokmål (Norwegian) |
| `da` | Dansk (Danish) |
| `fi` | Suomi (Finnish) |

The language is detected from the browser, and anyone can change it with
the language picker. The choice is remembered on the device. Presenters can
set a default language for their audience per presentation
(**Audience language**).
