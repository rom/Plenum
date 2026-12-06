var e=`# Using Plenum

Plenum lets you run live polls, word clouds, quizzes, scales, rankings, surveys and anonymous Q&A. It works in classrooms, trainings, workshops, all-hands meetings and remote meetings. Participants join from any browser with a code or QR code. There is no app to install, and participants do not sign in unless you turn on [exam mode](#exam-mode-participant-sign-in) or run the presentation from a [learning platform](#from-a-course-in-moodle-canvas-or-another-lms).

- [Quick start](#quick-start)
- [Your first presentation in under a minute](#your-first-presentation-in-under-a-minute)
- [The three views](#the-three-views)
- [Presenting](#presenting)
- [Scheduled and recurring sessions](#scheduled-and-recurring-sessions)
- [Rehearsal and demo mode](#rehearsal-and-demo-mode)
- [Participating](#participating)
- [Question types](#question-types)
- [Charts on content slides](#charts-on-content-slides)
- [Quiz](#quiz)
- [Q&A and moderation](#qa-and-moderation)
- [Self-paced surveys](#self-paced-surveys-audience-pace)
- [Results and export](#results-and-export)
- [Analytics over time](#analytics-over-time)
- [Turning slides into questions, and conversations into slides](#turning-slides-into-questions-and-conversations-into-slides)
- [AI assistant (optional)](#ai-assistant-optional)
- [Importing questions](#importing-questions) (CSV, Excel, Kahoot, Mentimeter, Markdown)
- [Templates](#templates)
- [Content catalogue](#content-catalogue)
- [Branding, themes and layouts](#branding-themes-and-layouts)
- [Languages](#languages)
- [Sharing with colleagues](#sharing-with-colleagues)
- [Co-hosts](#co-hosts)
- [Administration](#administration)
- [Command line reference](#command-line-reference)

The screenshots in this guide show made-up example content. They are generated with \`make screenshots\`, and the diagrams are Mermaid text that GitHub draws; see [CONTRIBUTING.md](../CONTRIBUTING.md#screenshots-and-diagrams) for how to update them. Each diagram is also summarised in the text right before it.

---

## Quick start

### From a binary

\`\`\`bash
make build                       # builds bin/plenum (static, CGO_ENABLED=0) with the web app in web/dist
./bin/plenum serve -dev          # SQLite in ./plenum.db, http://localhost:8080
\`\`\`

The built web app is committed in \`web/dist\` and embedded in the binary, so \`make build\` needs only Go. After changing the web app, run \`make all\` instead: it rebuilds \`web/dist\` (needs Node.js) and then the binaries.

With \`-dev\`, if no users exist yet, Plenum creates an administrator account and prints its credentials once:

\`\`\`
  Development admin created:
    e-mail:   admin@localhost
    password: xKaROEF9UdU99g_h
\`\`\`

Open <http://localhost:8080/login> and sign in.

### With Docker

The image reads its configuration from \`/etc/plenum/plenum.yaml\`, which you mount into the container. The quickest start is the SQLite Compose file, which mounts \`examples/docker/plenum-sqlite.yaml\` and passes the first administrator's password as a secret:

\`\`\`bash
openssl rand -base64 24 > examples/secrets/admin_password
docker compose -f examples/docker-compose.sqlite.yml up -d --build
\`\`\`

Sign in at <http://localhost:8080/login> as \`admin@example.org\` (set \`PLENUM_ADMIN_EMAIL\` to choose another address) with the password in \`examples/secrets/admin_password\`. Set \`PLENUM_PUBLIC_URL\` to the address participants use.

The same with \`docker run\`:

\`\`\`bash
docker build -f deploy/docker/Dockerfile -t plenum .
docker run --rm -p 8080:8080 -v plenum-data:/var/lib/plenum \\
  -v "$PWD/examples/docker/plenum-sqlite.yaml:/etc/plenum/plenum.yaml:ro" \\
  -v "$PWD/examples/secrets/admin_password:/run/secrets/admin_password:ro" \\
  plenum
\`\`\`

The container runs as user 65532, which must be able to read the mounted files.

Docker Compose files for PostgreSQL and MariaDB are in \`examples/\`, and sample configurations are in \`config/\`. See [CONFIG.md](CONFIG.md) for every setting.

### On macOS (development)

Everything builds and runs natively on macOS. Linux sandboxing (Landlock and seccomp) is skipped automatically: leave \`hardening.landlock\` and \`hardening.seccomp\` at \`best_effort\`.

\`\`\`bash
make dev    # Go server on :8080 + Vite dev server with hot reload
\`\`\`

### Production

[INSTALLATION.md](INSTALLATION.md) describes the whole installation step by step, and the [operator hardening checklist](SECURITY.md#operator-hardening-checklist) what to check before going live. Run behind a TLS-terminating reverse proxy (nginx, Caddy, HAProxy) with the hardened systemd unit in \`deploy/systemd/\`. Set at least:

* \`server.public_url\` to your HTTPS address
* \`auth.cookie_secure: true\`
* \`server.trusted_proxies\`

On Kubernetes, use the Helm chart or the kustomize manifests instead; see [KUBERNETES.md](KUBERNETES.md).

If your reverse proxy buffers responses, disable buffering for every \`/api/v1/…/stream\` route (\`proxy_buffering off;\` in nginx), and pass WebSocket upgrades on the \`/api/v1/…/ws\` routes; [\`examples/nginx/plenum.conf\`](../examples/nginx/plenum.conf) does both. Plenum already sends \`X-Accel-Buffering: no\`.

For more participants than one server handles, several Plenum nodes can share one database and a message bus behind a load balancer: any node accepts any request, and the node that owns a presentation's live session answers for it. [ARCHITECTURE.md](ARCHITECTURE.md#scale-out) has the details.

\`\`\`mermaid
flowchart LR
  accTitle: Cluster overview
  accDescr: A load balancer spreads requests over several Plenum nodes, which share a database and a Redis or NATS bus.
  LB["Load balancer"] --> N1["Plenum node 1"]
  LB --> N2["Plenum node 2"]
  LB --> N3["Plenum node 3"]
  N1 & N2 & N3 --- DB[("PostgreSQL or MariaDB")]
  N1 & N2 & N3 --- BUS(["Redis or NATS"])
\`\`\`

---

## Your first presentation in under a minute

1. Open the **dashboard** and click **New presentation**. You get one multiple-choice question that is ready to edit.
2. Type your question, edit the three options (Enter adds another), and pick a chart.
3. Click **Present**. The presenter console opens, and the big-screen view opens in a second window or tab.
4. Participants scan the QR code, or go to your Plenum address and type the six-digit code.

The defaults are designed so you rarely need to touch the settings.

### Welcome tour

The first time you sign in, the dashboard opens with a short **welcome tour**. Each step outlines one part of the page and explains it: starting a presentation and the other ways to create one, templates, folders and tags, the editor (**Add slide**, the slide types and **Settings**), presenting (the presenter view, the audience screen with the join code and QR code), **Results** and **Analytics over time**, **Administration** (only if you can open it) and your **Account**. Analysts get a shorter tour about the presentations they can see and analytics.

* **Next** and **Back**, or the right and left arrow keys, move between the steps; a screen reader reads each step.
* **Skip tour**, or **Finish** on the last step, ends it for good, on every device you use.
* **Escape** or the close button puts it off: it comes back the next time you open Plenum, unless you tick **Don't show again**.
* On a phone, or zoomed in a lot, the step card sits at the bottom of the screen and the outlined part is scrolled into view above it.

To take the tour again, open **Account** (the button with your initials) and choose **Welcome tour → Show the welcome tour again**. People who had already signed in before the tour was added do not see it on their own, but can start it the same way.

### Last sign-in and recent sign-ins

After you sign in, Plenum shows a small notice in the corner of the dashboard (and of your other own pages: editor, results, analytics, catalogue, account, admin) with your previous sign-in: *Last signed in: 6 Dec 2026, 09:12 from 192.0.2.10 (Firefox on Windows)*, in your language and your device's time zone. The first time it says *This is your first sign-in*. If someone tried to sign in to your account with a wrong password or two-step code since then, the notice says how many times, so you can change your password if that was not you.

* The notice stays until you choose **Dismiss** or press Escape in it, and it comes once per sign-in on each device. It never appears on the presenter console, the big screen, the phone remote or embedded views, which others may see.
* **Recent sign-ins** in the notice opens **Account → Recent sign-ins**: your last ten sign-ins with time, IP address, browser and system, and how you signed in (password, single sign-on or your learning platform). Your current session is marked.
* The place is the IP address the server saw (behind a reverse proxy, the client's address when the proxy is listed in \`server.trusted_proxies\`). Plenum does not look addresses up in a location database or online service.
* Only you see your own sign-ins. They come from the audit log and are kept as long as it is (\`privacy.audit_retention_days\`, one year by default).

### Help inside Plenum

Press \`?\` on any page you see when signed in, or choose **Help** (the question-mark button in the header, or the menu behind your initials). In the presenter console \`?\` and the question-mark button open it too. The help is one dialog with five tabs:

| Tab | What it holds | Languages |
|---|---|---|
| **Keyboard shortcuts** | The keys of the page you are on first (the presenter console's, or the ones that work everywhere: \`?\`, \`Esc\`, undo and redo, the arrow keys in tabs), then the rest | All five |
| **Tutorial** | A step-by-step first presentation, from **New presentation** to the exported results | All five |
| **Usage guide** | This guide | English |
| **FAQ** | Over 200 short questions and answers in 18 categories, with a search box and a category filter | All five |
| **What's new** | The list of changes of each version | English |

* The tabs follow the interface language; the usage guide and the list of changes say *available in English* and are marked as English for screen readers. Each document has a table of contents, and links between them (for example from an FAQ answer to a section of this guide) open the right tab at the right heading.
* The FAQ search filters as you type, ignoring case and accents (*losenord* finds *lösenord*); every word must match, and questions that match come before answers that do. The number of matches is shown and read out politely by screen readers.
* \`?\` does nothing while you type in a field, so you can still type a question mark. \`Esc\` closes the help and the focus returns to where you were.
* **Account → Help** has buttons that open the tutorial and the FAQ directly.
* The documents come with your Plenum version and load only when you open their tab. The help shows them as plain text, lists, tables and links: pictures, diagrams and any HTML in them are left out, and links to other sites open in a new tab.

---

## The three views

| View | Who | What |
|---|---|---|
| **Editor** | presenter | Slide list, question editor with a live preview of both the phone view and the big-screen view, plus settings, theme and branding. Changes save automatically. |
| **Presenter console** | presenter (laptop) | Exactly what participants see right now, the next slide, speaker notes, response counts, online count, moderation queues and all controls with keyboard shortcuts. |
| **Big screen** | projector / shared screen | Very large text, high contrast, the join bar with code and QR, and animated results. Never shows notes or moderation queues. |
| **Participant** | everyone (phone) | One thing per screen, large tap targets, clear confirmation. |

The presenter console and the big screen are separate windows. You keep control on your laptop while the projector shows only what the audience should see.

A live session in short: the presenter starts the presentation, participants join with the code or QR code shown on the big screen and answer on their phones, the server counts the answers and sends the new results to the console and the big screen within a second, and the presenter moves on, reveals answers or stops. The server holds the state, so a phone that joins late or reconnects sees the current question at once.

\`\`\`mermaid
sequenceDiagram
  accTitle: The life of a live session
  accDescr: The presenter starts, participants join by code and answer, the server sends results to the console and the big screen, the presenter moves on or reveals, and finally stops.
  actor P as Presenter (console)
  participant S as Plenum server
  participant B as Big screen
  actor A as Participants (phones)
  P->>S: Start
  S-->>B: Current slide, join code and QR code
  A->>S: Join with the code or QR code
  S-->>A: Current question
  A->>S: Answer
  S-->>A: "Your answer is saved" (once it is in the database)
  S-->>P: Live results and response count
  S-->>B: Live results (unless hidden)
  P->>S: Next, lock voting or reveal
  S-->>A: Next question
  S-->>B: Next slide
  P->>S: Stop
  S-->>A: "Waiting for the presenter"
\`\`\`

![The editor: on the left the numbered slide list with each slide's type, in the middle live previews of the big screen and the phone, on the right the Content tab with the question text, three options (Monday, Wednesday, Friday) and the chart choice. The top bar shows All changes saved, undo and redo buttons, Publish as template, YAML, Results, Share and Present.](screenshots/usage/editor-multiple-choice.png)

*The editor with the big-screen and phone previews. The ↶ and ↷ buttons next to "All changes saved" are undo and redo.*

### Presentation settings and slide settings

The editor's **Settings** tab has two clearly titled sections, each with a heading, an icon and a short explanation:

* **This slide (slide N: title)** (a page icon, dashed border) holds what applies to the selected slide only: its **Sound**, its **Reactions on this slide** and its **Effect** (see [Visual effects](#visual-effects)). A setting that also exists for the whole presentation says **Uses the presentation setting: …** (for example the presentation's emoji or its background track) with an **Override for this slide** button. Once overridden it says *Overridden for this slide*, shows the slide's own value and has **Use presentation setting** to go back. Each also says on how many slides it is overridden. The slide's **Countdown** and **Hide this slide** stay on the **Content** tab with the slide's text; **Slide settings (sound, reactions, effects)** on the Content tab jumps to this section.
* **This presentation (all slides)** (a globe icon) holds everything that applies to every slide: pace, progress, results on phones, joining, Q&A, the presentation's emoji set, sound and event sounds, nicknames and avatars, language and export. Under the emoji set and the sound settings it says **Overridden on N slides** when some slides have their own.

Theme, fonts and logo are on the **Design** tab and are always presentation-wide; where the logo sits and how it looks is under **This presentation → Logo** (see [Logo placement](#logo-placement)), and **This slide → Logo** can hide it on one slide. The countdown is always per slide. The **background picture** is presentation-wide on the **Design** tab (and under **This presentation**), and a slide can override it under **This slide → Background** (see [Background pictures](#background-pictures)).

### Logo placement

After a logo is uploaded or picked on the **Design** tab, **Settings → This presentation → Logo** controls how it appears, with a small preview of the selected slide:

* **Place on the big screen:** top left, top centre, top right, middle left, middle right, bottom left, bottom centre or bottom right (the default, where the logo has always been). The places are radio buttons laid out as a 3 × 3 grid around the word "Slide"; the chosen place is also written below the grid.
* **Size:** small, medium (the default, the old size) or large: about 4.5 %, 7 % or 11 % of the screen's height, and at most 11 %, 16 % or 24 % of its width (7 %, 10 % or 14 % in the middle places, where tall logos fit best). They grow and shrink with the big screen's zoom like the join bar.
* **Logo opacity:** 10 to 100 %.
* **Background behind the logo:** a box (plate) behind the logo in the theme's colour, white or black, with an opacity from 0 % (no box, the default) to 100 %, so a dark logo stays visible on a dark theme and the other way round.
* **Remove white background** (uploaded pictures only): makes a plain white background that touches the edges of the logo transparent, for example the white box around a JPEG logo, while white inside the logo stays. It works in the browser on a canvas (large pictures are first scaled to at most 2048 pixels on their longest side), softens the white fringe along the cut, and uploads the result as a new PNG like any other upload; the old picture is kept and **Undo** brings it back. When no plain white background is found along the edges, nothing changes. Library drawings already have transparent backgrounds and links elsewhere cannot be processed, so the button is only shown for uploads.

**No collisions.** The logo never covers anything else on the big screen: the slide keeps a band free for it on its side, as wide as the logo's largest size plus its plate and a small gap, and moves its title, countdown, results and footer out of that band. At the top the logo sits below the join bar (or at the top edge on start screens and without a join bar); at the bottom it sits above the band kept free for the screen controls and the progress meter (bottom left zoom, bottom centre progress, bottom right sound); in the middle places the slide gets narrower on that side. Reactions float over everything as before.

**Where it applies:** the big screen, the presenter console's previews, the editor's previews, embeds and the version history previews use the place, size, opacity and plate. On phones the logo stays in the top bar at its usual size, with the same opacity and plate. The PDF and PowerPoint results show the logo on their title page as before (a processed logo is a PNG, which they embed). YAML and JSON exports and imports keep the settings (\`settings.logo_style\`, \`slide.hide_logo\`).

**Hide on one slide:** **Settings → This slide → Logo** says **Uses the presentation setting: shown (place)**; **Override for this slide** hides the logo on that slide (for example a full-screen picture), and the presentation's Logo section says on how many slides it is hidden. A start, pause or end screen shown over the deck always shows the logo.

### Undo and redo in the editor

Every change in the editor can be undone: adding, deleting, moving, duplicating and hiding slides, changing a question type, editing text and options, and changing design or settings.

* **Undo:** \`Ctrl+Z\` (\`Cmd+Z\` on a Mac) or the ↶ button next to the save status.
* **Redo:** \`Ctrl+Shift+Z\` (\`Cmd+Shift+Z\`), \`Ctrl+Y\`, or the ↷ button.
* Typing in one field is undone in chunks: keystrokes in the same field without a pause of more than about a second form one step. Slide operations are always their own step.
* The last 100 steps are kept while the editor is open. Undo and redo save automatically like any other change, and screen readers announce what was undone ("Undone: delete slide").
* The shortcuts also work while the cursor is in a text field; they undo the whole step rather than single characters.

### Version history

**Versions** in the editor's top bar opens the version history of the presentation. Plenum keeps earlier versions of the whole deck (title, settings and every slide), so you can look at an older state, see what changed since, and go back to it.

* **Automatic versions** are kept without you doing anything: while people edit (the state before a new burst of editing, at most one every 10 minutes by default), when a session starts, when you import a file, before every restore and when you publish the deck as a template. The oldest automatic versions are removed when there are more than 50 (your administrator can change the numbers).
* **Named versions:** **Save version…** asks for a name ("Before the review", "Spring term") and keeps the presentation as it is now until you delete it. **Name and keep** on an automatic version turns it into a named one. A presentation can have up to 30 named versions.
* Each version shows when it was saved, by whom, its name or why it was kept, the number of slides and what changed since the version before it.
* **View** shows the version read-only: one slide at a time as on the big screen (use the arrow buttons), and below it every slide as text, which screen readers read in full.
* **Compare** lists what changed from that version to the presentation as it is now: added, removed, changed and moved slides with their positions ("from slide 4 to 1"), a changed title and the settings that differ. The kinds of change are written out, not shown by colour alone.
* **Restore** replaces the presentation with the version, after you confirm. The current state is saved as a version first ("Before a restore"), and **Undo** (\`Ctrl+Z\`) in the editor brings it back. If a session is running, Plenum warns that the audience will see the change and restores only if you choose **Restore anyway**. If a colleague saved in the meantime, nothing is restored: their changes are shown and you can try again.
* **History of one slide:** **History** below the selected slide's properties lists the versions in which that slide was added, changed or removed, newest first, with **View** to preview it. **Restore this slide** puts back just that slide as it was in the version and leaves the rest of the presentation alone. It is one step in undo history, saved like any edit, so colleagues editing other slides are not disturbed.
* **Bring back a deleted slide:** in **Versions**, **Compare** lists removed slides with **Restore this slide**; so does **View** for the slide shown. A deleted slide goes back after the slide that came before it in that version (or to its old position if that slide is gone too).
* **Who can do what:** everyone who can open the presentation (viewers too) can see, view and compare versions and slide histories. Saving, naming, deleting and restoring need edit rights (editor, co-owner or owner).
* Versions belong to the presentation: a presentation in the trash keeps them, and deleting it for good deletes them. They are not part of exported files (YAML, JSON, Markdown); save a named version or export the file if you want to keep a copy elsewhere.

### Hiding slides

Tick **Hide this slide** in the editor to keep a slide in the deck without showing it, for example a backup question or an answer slide you only need sometimes. Hidden slides are dimmed and marked with a crossed-out eye in the editor and the presenter console.

* *Next* and *Previous* (and the clicker) skip hidden slides, and *Up next* shows the next visible slide.
* In audience pace, hidden slides are not offered to participants.
* You can still click a hidden slide in the presenter console's slide list to show it on purpose.
* Hidden slides are exported and imported with the presentation (\`hidden: true\` in YAML).

### Folders and tags on the dashboard

* **Folders:** click **New folder** above your presentations, then use the folder button on a presentation card to file it. Folders are flat (no folders inside folders) and personal: nobody else sees them, and administrators who view everyone's presentations still see only their own folders. Deleting a folder keeps its presentations; they become unfiled.
* **Tags:** in the same dialog, enter up to 10 comma-separated tags (letters, digits, spaces, \`-\`, \`_\` and \`.\`, at most 32 characters each). Tags are stored in lower case and belong to the presentation.
* **Filter and search:** click a folder (or *No folder*) and a tag to narrow the list; the search box matches titles, join codes and tags. Duplicating a presentation keeps its tags and folder.
* **Folder colours:** in **New folder**, or with the edit button next to a selected folder, pick one of nine colours (red, orange, yellow, green, teal, blue, purple, pink, grey) or *No colour*. The folder symbol then has that colour in the folder buttons and on every card filed in the folder. The name of the folder is always shown next to it, so the colour is only a quick visual cue. Each app theme has its own shade of every colour, readable in light, dark and high-contrast themes.
* **Shared marker:** a presentation you own that is shared with colleagues or groups says so on its card, for example *Shared with 3 people and 1 group*. Presentations other people shared with you are under **Shared with me** and say *Shared by* and your role.
* **Usage counter:** every card says how many times the presentation was used, for example *Used 4 times*. This counts the live sessions (runs) of the presentation, the same sessions as in [Analytics over time](#analytics-over-time) and in **Admin → Usage**: the first start begins session 1, stopping and starting again continues the same session, and a new session begins after **Reset all** or **Start new session**. Rehearsals and demo runs are never counted. Erasing the results also erases the session history, so the counter starts again from zero.

![The dashboard Your presentations: tiles for Blank, Templates, Slides to questions, Conversation to slides and Import file; a search box; folder buttons (All 7, No folder, Courses, Open day, Staff meetings, New folder); tag buttons such as all-hands, feedback and planning; and presentation cards with their folder, tags, join code and Present, Edit and Results buttons.](screenshots/usage/dashboard.png)

*The dashboard with folders and tags. Each card shows its folder and tags; the buttons above the cards filter the list.*

### Editing together

Several people can have the same presentation open in the editor at once: the owner, editors and co-owners edit, viewers follow along read-only.

* **Who is here:** the round initials next to the title show everyone else who has the presentation open. Click them for a list with each person's name and the slide they are on; editing and view-only people are marked in words, not only by colour. Screen readers announce politely when someone joins or leaves.
* **Saving merges:** every save sends only what you changed (slides, their order, and settings) together with the version you started from. Changes to different slides are combined automatically, and slides you have not touched are refreshed with your colleagues' edits as soon as they save.
* **Conflicts:** only when you and someone else changed *the same slide* (or both changed the presentation settings) does a dialog appear: *"Ann changed this slide"*, showing both versions. Choose **Keep mine** or **Take theirs** per slide. Either choice is one step in undo history, so you can undo it.
* **"X is editing this slide":** while you work on a slide, others see a pencil badge on it in the slide list and a note in its properties. This is a *soft lock*: a reminder, never a block. It lasts while the editor is open and active, and expires on its own about 20 seconds after the person moves on, closes the tab or loses their connection.
* **Viewers** see the editor read-only, with live updates as others save, and can switch slides to read them.

### Side by side with PowerPoint, Teams or Zoom

* **In the room:** put the big-screen window on the projector (press \`F\` for full screen). Switch between it and PowerPoint with Alt-Tab or Cmd-Tab. Keep the presenter console on your laptop screen.
* **Remote (Teams, Zoom, Meet):** share only the big-screen *window*. Participants answer on their phones or in another browser tab. The join code and QR code are always visible on the shared screen.
* **Embedding:** **Embed link** in the presenter console gives a read-only big screen for iframes, and Plenum has a PowerPoint add-in, a Google Slides add-on and Teams and Zoom meeting apps; see [INTEGRATIONS.md](INTEGRATIONS.md).
* **Use in…** (presenter console and editor) has a tab for each of PowerPoint, Google Slides, Teams and Zoom with numbered steps, copy buttons for the links you paste there, the join QR code and the packages your administrator installs. The status line says whether the embed link is ready, expires soon or was revoked, and whether your administrator turned an integration off. Use the arrow keys to move between the tabs.

### From a course in Moodle, Canvas or another LMS

If your administrator has connected your learning platform (LTI 1.3, see [INTEGRATIONS.md](INTEGRATIONS.md#lms-lti-13)), you can put a presentation into a course:

1. In the course, add an activity (Moodle: **Add an activity or resource → External tool → Plenum**; Canvas: a module item or an assignment with **External Tool → Plenum**). Plenum opens inside the course and lists your presentations.
2. Choose one and keep **Send quiz scores to the course gradebook** on if the quiz should count. The activity is added to the course with a gradebook column worth the presentation's quiz points.
3. When you open the activity yourself, **Open the presenter** starts Plenum in a new window, signed in. Students who open the activity join directly, without a code, under a pseudonym that stays the same for them; if you set **Who can take part** to *Only learners who open it from a course*, the join code does not work at all.
4. When you stop the session, the scores are sent to the gradebook. **Results → Grades in the learning platform** shows every learner's status; **Send grades to LMS** sends them again, for example after you have graded free-text answers (until then those learners show as *needs grading* in the gradebook).

Scores count correct answers and partial credit, without the speed bonus of the live leaderboard. Your first launch from a course creates a Plenum account for you (or uses your existing one if your administrator allowed linking); colleagues teaching the same course get the access the administrator chose.

---

## Presenting

Presenter controls:

* **Next / previous question:** the server holds the presentation state. A phone that joins late or reconnects immediately sees the current question.
* **Hide results until you reveal them:** set *hide results* for the whole presentation, or toggle results per slide.
* **Lock voting:** freezes results while you discuss them.
* **Countdown:** put a clock on any slide except a quiz question, from 10 seconds to 30 minutes, to close voting or to time a break or a discussion (see [Countdown](#countdown)).
* **Reset:** starts a new round for the current slide. Earlier answers are archived, not shown.
* **Start / stop:** before you start, and after you stop, participants see "Waiting for the presenter".

![The presenter console during a multiple-choice question: the header shows the join code, 24 joined with the team sizes, and the buttons Edit slides, Open audience screen, Phone remote and Embed link. The main area shows the live bar chart (Wednesday 50 percent) with a voting timer at 56 seconds, and the buttons Previous, Hide results, Close voting and Reset answers. On the right: the Big screen card with Projector mode and text size, Up next, Speaker notes and the slide list with response counts.](screenshots/usage/presenter-live-results.png)

*The presenter console with live results, a running voting timer, speaker notes and what comes next.*

### Countdown

Any slide except a quiz question can have a countdown: a question ("one minute to vote") as well as a content slide ("Break: 5 minutes", "Discuss with your neighbour"). Set it under **Countdown** in the editor, in seconds (10 seconds to 30 minutes; presets of 15 s to 5 min on questions and 1 to 15 min on content slides). Quiz questions keep their own [time limit](#quiz). Once a slide has a countdown, three options appear:

| Option | Choices (default first) | What it does |
|---|---|---|
| **Starts** (\`timer_start\`) | *When I start it* (\`manual\`), *When the slide opens* (\`auto\`) | Manual: the countdown waits, paused at its full time, until you start it. Automatic: it starts when you open the slide (or start the session on it). |
| **At zero** (\`timer_end\`) | *Close answers* (\`lock\`), *Only show the clock* (\`show\`) | Close answers: the server closes voting at zero, exactly like **Close voting**, even if your laptop is offline. Only show the clock: answers stay open. A content slide always only shows the clock. |
| **Shown on** (\`timer_show\`) | *Big screen and phones* (\`both\`), *Big screen only* (\`screen\`), *Phones only* (\`phones\`) | Where the audience sees the clock. The presenter console always shows it (with *Shown on phones only* next to it when the big screen does not). |

**While presenting**, the console and the [phone remote](#phone-remote) have **Start timer** / **Pause timer**, **+30 s** and **Reset timer** for every slide with a countdown, and \`T\` starts or pauses it. **+30 s** or **Restart timer** after zero reopens voting on a slide that closed it; on a slide that only shows the clock they never unlock voting you closed by hand. The countdown is corrected for each device's clock, so the big screen and all phones show the same time. Countdown ticks and the time-up sound follow **Settings → Sound** ([Sound](#sound)), and the [progress meter](#progress-on-participant-screens) can hide while a countdown runs.

**In a self-paced survey** ([audience pace](#self-paced-surveys-audience-pace)) a countdown on a question that starts *when the slide opens* runs for each participant on their own phone, from when they open the question. A countdown you start yourself is not used there, and *Shown on* does not apply (the phone is the only place). With *Close answers*:

* the server measures the time on its own clock from when it first hears that the phone opened the question; it refuses answers that arrive later than the countdown plus 3 seconds for network latency (\`409 time_up\`). The phone's clock is never trusted;
* the phone shows **Time's up!** with *Your time for this question is over. You can continue with the next one.*, and the participant goes on with **Next**. An answer sent in time stays, also when its receipt is confirmed later;
* **offline**: the phone starts its own clock when it cannot reach the server, and tells the server once it can. An answer saved on the phone while offline counts when it reaches the server within the participant's time as the server measures it; if it arrives later, the phone says *Not sent: time ran out*. If the server never heard that the question was opened, the answer itself starts the clock and is accepted;
* opening the question again, in another tab or after a reload, never restarts the clock; [resetting the slide](#presenting) starts a new round with a new countdown for everyone. The server stores when each participant's clock started, so a server restart, or another node taking over the session in a [cluster](CONFIG.md#cluster), keeps every participant's deadline. These start times are deleted with the presentation's other results: by **Erase results**, an approved erasure request and the retention purge (not under a legal hold).
* a longer countdown, *Only show the clock* or no countdown, saved in the editor while the survey runs, applies at once to everyone, also to participants whose time had already run out.

Content slides are not part of a self-paced survey on phones; a countdown on one runs on the big screen, from the console, as in presenter pace.

**Accessibility:** the clock has a text alternative ("2:05 left", "Time is up – voting is closed"), screen readers hear it every five minutes on long countdowns, each minute in the last five, and at 30, 10 and 5 seconds and zero, never every second; the last-seconds pulse stops with *reduce motion*. Some participants need more time: choose a generous time, use **+30 s** or **Reset timer** when someone asks, or choose *Only show the clock* (see [ACCESSIBILITY](ACCESSIBILITY.md#known-limitations)).

### Ask a follow-up

When an answer surprises you, ask about it straight away without leaving the console. Click **Ask follow-up** (next to the slide controls) and fill in the small dialog:

* **Question type:** *Multiple choice* (2–8 options, optionally **Allow several choices**) or *Open answers* (1–10 answers per participant).
* **Show it now and open voting** (on by default): the console goes to the new question and voting opens at once. If the session was not started yet, starting it is part of this. Untick it to insert the question for later.
* The question is inserted **after the slide you are on** and becomes part of the running session immediately: participants keep their place, nobody has to rejoin, and the results, exports and analytics include it like any other slide.

The dialog is fully keyboard operable: focus starts in the question field, \`Enter\` inserts, \`Esc\` cancels, and errors are announced next to the field they concern. After inserting, the console announces where the question went (for example "Follow-up question inserted as slide 4. It is showing now and voting is open.").

**Suggestions.** When the [AI assistant](#ai-assistant-optional) is on and the presentation has not opted out, the dialog has a **Suggest** button. It proposes up to five open-text or multiple-choice follow-ups based on the current question and its results so far (vote counts, averages, visible answers); tick **Also use Q&A questions** to include the visible audience questions. A suggestion only fills in the form: you review and edit it, and nothing is inserted until you click **Insert**. The same privacy rules as for the other AI features apply (nothing is sent for opted-out presentations, never names, participant ids, e-mail answers or hidden entries). Questions that started as a suggestion get the speaker note "Suggested by AI — review before presenting." and are marked as AI-assisted in the audit log.

**Editing at the same time.** The insert is a single "insert this slide after that one" change on the server, not a save of the whole presentation, so it never overwrites what co-editors do:

* Someone who has the presentation open in the editor sees the new slide appear at once (with an announcement), and their own unsaved changes are kept and saved as usual.
* If a co-editor **moved** the slide you are on, the question goes after it at its new position. If they **deleted** it, the question is added at the end and the console tells you so.
* Clicking twice, or a retry after a network hiccup, inserts the question only once.
* If you have the editor open yourself, the inserted question is one step in your undo history: **Undo** removes it again. Other people's follow-ups are never undone by your undo.

You need the right to edit the presentation *and* to present it (owner, co-owner or editor). Viewers and Q&A moderators do not see the button. The **phone remote** offers **Ask follow-up** too (without the Suggest button) when the presenter who created the link may edit the presentation.

![The big screen: a join bar at the top says Join at live.example.org and use the code, followed by the six-digit code and a QR code. Below, the question Which day suits the next workshop? with a countdown ring and large bars for Monday 21 percent, Wednesday 50 percent and Friday 29 percent, and 24 votes.](screenshots/usage/screen-results.png)

*The big screen for the projector: the join bar with code and QR code, the question, the timer and the results.*

### Long answer lists and showing one answer large

Open text answers, prediction reflections and Q&A questions fill the big screen from the top; what does not fit is counted under the list (*+6 more*). You can scroll the list and show a single answer large, and every big screen follows (also an [embed link](INTEGRATIONS.md#embed-links)):

* **In the console:** under the slide controls, **Answers on the big screen** lists what the audience sees, in the big screen's order (identical answers once, with their count). Scroll that list with the mouse or touch, use **Scroll up**, **Scroll down** and **Back to the top**, or focus it and use \`↑\`/\`↓\` (one answer), \`PageUp\`/\`PageDown\` (five), \`Home\` and \`End\`. The answer marked *The big screen starts here* is the first one the big screen shows, which then says how many are above (*5 more above*). Scrolling the list in the preview of the slide works the same way.
* **In the big screen window** (when you run it from your own computer): scroll the answers with the mouse wheel, or move the focus to the list with \`Tab\` and use \`↑\`/\`↓\`, \`Home\` and \`End\`. \`PageUp\` and \`PageDown\` still change slides there, so presentation clickers keep working.
* **Show one answer large:** click an answer (or focus it and press \`Enter\` or \`Space\`) in the console's list, in the preview or on the big screen. It covers the slide on every big screen with its count, or its votes for a question. **Close the large view**, \`Esc\`, clicking the answer again or going to another slide closes it. Quadrant notes can be shown large too (with their area); their board does not scroll.
* Only what the audience may see can be scrolled to or shown large: visible answers, after the results are shown (for a prediction, once the answer is revealed) and public questions. Hiding an answer that is shown large removes it from the big screen at once. Participants' phones are not affected.
* **Accessibility:** every answer is a button named by its text, with a hint that it shows the answer large; the large view is a labelled region whose close button gets the focus when you opened it in that window, and the focus goes back to the answer when it closes. The list is a labelled region that can be scrolled with the keyboard. With *reduce motion* the large view appears without animation.

### Keyboard shortcuts (presenter console and big screen)

| Key | Action |
|---|---|
| \`→\`, \`Space\`, \`PageDown\` | Next slide |
| \`←\`, \`PageUp\` | Previous slide |
| \`R\` | Show / hide results |
| \`L\` | Lock / unlock voting |
| \`H\` | Hide / show the join bar (code and QR) |
| \`F\` | Full screen |
| \`Q\` | Open the Q&A panel |
| \`T\` | Start / pause the countdown |
| \`C\` | Projector mode on / off (high contrast on the big screen) |
| \`J\` | Show / hide the full-screen join QR code on the big screen |
| \`W\` | Show / hide the start screen over the deck |
| \`B\` | Start a break (asks for its length) / end it |
| \`E\` | Show / hide the end screen over the deck |
| \`+\` / \`-\` / \`0\` | Zoom the big screen in / out in steps (50–300 %), \`0\` resets |
| \`Esc\` | Close the answer shown large (see [Long answer lists](#long-answer-lists-and-showing-one-answer-large)) |
| \`?\` | Open the [help](#help-inside-plenum), with these shortcuts first |

Press \`?\` in the presenter console to see the bindings for your version: the help opens on its **Keyboard shortcuts** tab with the console's keys first, followed by the keys that work on every page.

Presentation clickers that send PageUp and PageDown work out of the box.

### Start, pause and end screens

Three slide types frame a session. Add them from the editor's **Add slide** menu like any other slide; they are not questions, so exports, reports and analytics skip them.

* **Start screen:** a welcome title and text, the join code and QR code (always shown, so the separate join bar is hidden), an optional agenda of up to 12 items, and a "starting in" countdown when the slide has a timer (set it to start automatically to count down from the moment the slide opens). Give the slide a sound for music while people arrive. Phones show a calm "you are in" screen with the agenda.
* **Break:** a large countdown, the local time the break ends ("back at 10:45", in each viewer's own time zone), a message and an optional picture. The break length is 1–240 minutes (default 10) and starts when the slide opens; going back to the slide starts it again. Pick a sound for when the break is over (played on the big screen if its sound is on). Phones show the same countdown.
* **End screen:** thanks, an optional summary (the number of participants and, when the presentation has a quiz, the top three), a feedback link (\`http\` or \`https\` only; phones get a button, the big screen shows the address) and contact details.

Empty titles use a default in the audience language ("Welcome!", "Break", "Thank you!").

**Start and end screens on phones:** by default phones show the start and end screens too. Turn off **Show the start screen on phones too** or **Show the end screen on phones too** (**Settings → This presentation → Start and end screens on phones**) and phones show the plain "you are in" waiting screen before the start, or a plain thank-you at the end, instead; the big screen, previews and the presenter console are unchanged. The server leaves the screen's title, agenda, text, feedback link, contact and summary out of what it sends to phones, also when the screen is shown over the deck. Break screens always reach phones.

**At any time:** the presenter console's **Screens** buttons (and \`W\`, \`B\`, \`E\` in the console and on the big screen, and the phone remote) show a start, break or end screen over whatever slide is current, using the content of the deck's first slide of that type, or defaults without one. **Break** asks for the length first (\`15\`, \`15 min\`, \`1:30\` or \`1 h\`; the shortcut on the big screen uses the deck's length). While a break shows, **−5 min** and **+5 min** shorten or extend it. Pressing the button or key again, or moving to another slide, hides the screen and returns to where you were. While a screen is shown over the deck, phones show it too and answers are paused. The screen is part of the session's saved state, so it stays after a reconnect, a restart or a move to another server in a cluster.

### Projector mode and zoom

Projectors in bright rooms wash out colours, and rooms differ in size. The **Big screen** card in the presenter console has:

* **Projector mode:** the big screen switches to a high-contrast variant of the current theme: a solid white (or, for dark themes, black) background with no gradient, pattern or background image, black (or white) text, muted text and every chart colour darkened or lightened until they meet at least 7:1 (text) and 4.5:1 (charts, buttons) contrast, thicker chart lines and outlined bars. Custom brand colours are ignored while it is on, because they are not contrast-checked.
* **Zoom:** − / + and reset buttons that zoom the slide content on the big screen in steps: 50, 67, 80, 90, 100, 110, 125, 150, 175, 200, 250 and 300 %. Zoom scales the text, charts, lists and word clouds (zoomed in, a word cloud shows fewer, bigger words; the rest stay in its screen-reader table). The join bar, logo and vote counter grow and shrink less, so a zoomed-in slide keeps its space and a zoomed-out one keeps a readable join code. The new zoom is announced to screen readers.

Both are saved with the presentation and reach every open big screen at once, so a laptop driving a projector, or the [phone remote](#phone-remote), can adjust the projector from the console. In the console press \`C\` to toggle projector mode and \`+\` / \`-\` / \`0\` to zoom in, out and back to 100 %. The starting zoom is the presentation setting **Screen zoom** (editor, **Design** tab).

**Zooming one screen only:** on the big screen window (or an [embedded](INTEGRATIONS.md) big screen), move the mouse or press \`Tab\` to show the zoom controls in the bottom left corner, or press \`+\` / \`-\` there. This zooms only that window, and the browser remembers it for this presentation on this device, for example for a projector in a large hall. \`0\` or **Use the presenter's zoom** returns to the presenter's zoom, and so does the next zoom change from the console or the remote. Browser zoom (\`Ctrl\`/\`Cmd\` \`+\` / \`-\`) is left to the browser and still works.

![The same big-screen results in projector mode: a solid black background instead of the gradient, white text and outlined bars.](screenshots/usage/screen-projector-mode.png)

*Projector mode on a dark theme: a solid background, maximum text contrast and outlined bars.*

### Phone remote

Click **Phone remote** in the presenter console and scan the QR code with your phone. The phone shows big **Previous / Next** buttons, start/stop, show/hide results, close voting, reveal and restart timer for quizzes, the countdown with **Start timer** / **Pause timer**, **+30 s** and **Reset timer**, big screen zoom (− / + / reset), the slide title, your speaker notes, the next slide, the number of participants online, and the audience questions with **Approve**, **Mark answered** and **Hide**. Destructive actions (reset, delete) stay in the console. If you may also edit the presentation, the phone has **Ask follow-up** as well ([without suggestions](#ask-a-follow-up)).

* The link is personal: it acts as you, for this one presentation only, and is valid for 12 hours (\`auth.remote_ttl\`). If your account is disabled or loses the right to present, the link stops working at once.
* **Revoke all remote links** in the same dialog invalidates every remote link of the presentation immediately (also after a server restart). Create a new one afterwards.
* The secret part of the link is after \`#\`, so it never reaches server logs; the phone removes it from the address bar after opening. Every action from the phone is written to the audit log with \`"via": "remote"\`.

The phone remote and the [PowerPoint add-in](INTEGRATIONS.md#powerpoint-add-in) use the same kind of personal remote link. Each press on the phone, or each slide change in a PowerPoint slide show with the add-in, sends one allowed command; the server checks the link and your rights, applies the command as the console would, and updates every screen.

\`\`\`mermaid
sequenceDiagram
  accTitle: Phone remote and PowerPoint add-in
  accDescr: The presenter creates a remote link in the console. The phone or the PowerPoint add-in sends commands with it; the server checks the link, applies and audits the command, and updates all screens. Revoking stops every link.
  actor P as Presenter
  participant C as Presenter console
  participant S as Plenum server
  participant R as Phone remote or PowerPoint add-in
  participant B as Big screens and phones
  P->>C: Phone remote
  C->>S: Create a remote link
  S-->>C: Link and QR code (valid 12 hours)
  P->>R: Scan the QR code, or paste the link into the add-in
  R->>S: next, goto, show results … with the link
  S->>S: Check link, account and right to present, write the audit log
  S-->>B: New slide or results
  S-->>R: Current slide, notes, audience questions
  P->>C: Revoke all remote links
  C->>S: Revoke
  S--xR: Link no longer accepted
\`\`\`

<p>
<img src="screenshots/usage/phone-remote.png" width="240" alt="The phone remote: the slide title Which day suits the next workshop? with slide 2 of 11, 1 online and 24 responses; large Previous and Next buttons; Stop, Hide results and Close voting; the speaker notes with Up next; and audience questions waiting for approval, each with Approve and Hide buttons.">
</p>

*The phone remote: slide controls, speaker notes and Q&A moderation on the presenter's phone.*

### Session code and QR-only joining

Every presentation has a **session code**. By default it is random (\`live.code_length\` digits), but you can choose your own, such as \`BIOLOGY7\` or \`2026\`, so it is easy to say out loud and to print on a handout.

* **Where:** **Change code** next to the code in the presenter console header, or **Joining → Change code** on the editor's **Settings** tab. Owners, co-owners, editors and presenter roles may change it; viewers and pure Q&A moderators may not.
* **Rules:** 4–12 letters (A–Z) or digits. Codes are not case-sensitive (\`biology7\` is \`BIOLOGY7\`) and spaces and dashes are ignored. A few words that would be confusing (\`ADMIN\`, \`LOGIN\`, \`JOIN\`, \`PLENUM\`, …, plus anything an administrator adds in \`live.reserved_codes\`) and anything offensive are refused.
* **Unique on the whole server:** if the code is taken you get "already in use" and a few free variations to pick with one click. **Generate random code** draws a new random code.
* **During a live session:** people who already joined stay connected. The old code stops letting new people in at once and stays reserved for your presentation for \`live.code_quarantine\` (24 hours by default), so nobody else can take it and catch latecomers; people who joined before can still reconnect with it in that time.
* Code changes are rate-limited and written to the audit log (\`presentation.code_change\`, with old and new code).

**QR-only joining.** Tick **Join only via QR code or link** in **Settings → Joining** when the code must not be shared further (an exam, a closed workshop, a hybrid meeting where the code would leak into the chat). Then:

* The big screen shows a large QR code and the short link (for example \`live.example.org/q#k3m9…\`) instead of the code. The link contains a long random token instead of the code; typing the code on the join page does not work (people see the same "no session with that code" as for any wrong code).
* **New QR link** in the change-code dialog makes a new token: the old QR code and link stop working for anyone who has not joined yet. Tick **New QR link for every session** to get a new one automatically each time you start a new session (**Start new session** in the analytics).
* Names, [exam mode](#exam-mode-participant-sign-in) and participant limits work as usual. The token never reaches server logs (it is after \`#\`) and the phone removes it from the address bar right away.

**Show QR (\`J\`).** **Show QR** in the console header (or \`J\` in the console and on the big screen) puts a full-screen QR code over the big screen, so people at the back can scan it; press again to hide it. It works with codes too (it then shows the code's QR code and the code). On the **phone remote**, **Show QR** does the same, and **Show join QR here** shows the QR code on your phone, to walk it over to someone.

**The code in the console header.** Click the join code (or press Enter or Space on it) to show it on the big screen: it toggles the same full-screen join QR and code as **Show QR**, and **Shown on screen** appears next to the code while it is up. The link button beside the code copies the bare code (without grouping spaces) and the copy button copies the join link; for presentations joined by QR code only, the link button copies the QR link. A message confirms the copy. If the browser blocks the clipboard (for example on a plain \`http://\` address), the text appears selected in a read-only field under the header instead: press Ctrl+C (⌘C on a Mac) to copy it. In a rehearsal the code cannot be put on the big screen, but copying works.

**Enlarge a QR code.** Click any join QR code you see as presenter or administrator, or press Enter or Space on it: on the big screen, in the console, in the change-code dialog, in **Use in…** or on the phone remote. It then fills the window, with the join link and code in large text underneath, so you can hold a laptop or phone up to people. Close it with Esc, the close button or a click beside the QR code. It only changes the window you clicked in (on the big screen, only the projector shows it); the phones, the console and other windows stay as they are. Presenter shortcuts are paused until you close it.

### Links between presentations

A slide can carry buttons that take the live session to **another presentation**: to its start, or straight to one of its slides. Use it for a "deep dive" deck you open only when the audience asks, a shared quiz several courses use, or a menu slide ("Which topic first?") that branches into separate decks.

**Adding a link.** In the editor, open the slide and choose **Links to other presentations → Add link**. Search your own presentations and those shared with you, pick one, then choose **The start of the presentation** or one of its slides. A link remembers the slide itself, not its position, so reordering the target deck keeps it working. **Button text** is optional (the button shows the target's title otherwise). A slide can have up to six links.

The editor checks every link for you and marks it:

* **Broken** (dashed red, with the reason) when the target presentation was deleted or is no longer shared with you, is archived, or the linked slide was removed. Choose **Choose another target** or **Remove link**.
* **Note: you can open this presentation but not present it** when it is shared with you as a viewer: the button stays disabled in the console until someone gives you editor rights.

**Following a link while presenting.** The console shows the current slide's links under the slide controls (*Go to another presentation*). Pressing one:

* starts the target presentation (at the linked slide) and stops the one you leave, which keeps its slide position;
* moves the **big screen** to the target and opens the target's console in your window;
* moves every **phone** on by itself, with a short "The session continues in …" message and the participant's nickname. Nobody types a new code: the code people used keeps working and leads latecomers to where the session is now. A QR-only target cannot be joined with a code, so phones ask people to scan the QR code on the screen; an exam-mode target asks them to sign in as usual.

**Back and the breadcrumb.** The target's console shows the way back above the slide (*Intro › Deep dive*), with **Back to "Intro"**, which returns to the slide you left and brings the screen and phones along again. You can follow links several levels deep and step back one level at a time, like a call stack (the last 16 steps are kept). **Forget the way back** clears the breadcrumb.

**Who may follow a link.** Only someone who may present **both** presentations: the link in the slide is a suggestion, the server checks your rights on the target every time. Participants can never move a session; they only follow the presenter.

**Results stay with their presentation.** Each presentation keeps its own participants, answers, sessions and reports: answers given after the switch belong to the target, earlier ones to the presentation they were given in. Leaving a presentation pauses its session in the analytics; going back resumes it. Because the phones join the target as its participants, a participant who goes back and forth counts once in each presentation.

**Good to know.**

* **Self-paced surveys:** links are presenter buttons only. Participants never see them, so a self-paced survey cannot send one person somewhere else; when you follow a link, everyone moves on.
* **Rehearsals:** the buttons are shown but disabled, because a rehearsal is a private copy without a real audience.
* **Scheduled sessions:** a scheduled occurrence opens and closes its own presentation only. If you follow a link during an occurrence, the target keeps running until you stop it.
* **Phone remote and embed links** belong to one presentation: they stay with the presentation you left.
* **Export and import:** links are part of the YAML, JSON and Markdown exports (\`links\` on each slide). Importing into another account or server keeps every link, even when its target does not exist there: the import reports how many links could not be found, and the editor marks them as broken so you can choose new targets.
* Every link followed and every hand-over is in the audit log (\`live.link_enter\`, \`live.link_leave\`).

#### Next presentation

A presentation can name the presentation that **follows it**: a course in several parts, a welcome deck followed by the day's quiz, or a loop of decks on a screen in the lobby. In the editor choose **Settings → Next presentation → Choose the next presentation**, then how it starts:

* **Offer a button to start it** (the default): when you are on the last slide, **Next** becomes **Next presentation**, and the console shows *Start "…" now*. After you end the session, the console offers it as well.
* **Start it automatically after a countdown** (3 to 600 seconds, 10 by default): pressing **Next** on the last slide, or ending the session, starts the countdown in the console. **Start now** skips it and **Stay here** cancels it; going back to an earlier slide cancels it too. The countdown runs in your console only: closing the console stops it.

Starting the next presentation works exactly like following a link: the big screen and the phones move along, the breadcrumb lets you go back, and each presentation keeps its own results. You need to be allowed to present the next presentation, and rehearsals never continue to another presentation.

**Loops.** If the chain of next presentations comes back to the one you are editing (A → B → C → A), the editor shows the whole way and asks you to confirm the loop; without your confirmation it is not saved. Even in a confirmed loop, at most 10 presentations start automatically in a row: then the console waits for you to start the next one, so a forgotten screen never cycles forever.


---

## Scheduled and recurring sessions

A presentation, quiz or survey can open by itself at a set time, once or repeatedly. Press **Schedule** in the editor toolbar or on a presentation card on the dashboard (you need the right to present it).

**When it starts.** Choose one of:

* **At a date and time**, in a time zone you pick (the browser's zone is preselected). Times are local: a weekly 09:00 start stays at 09:00 across daylight saving changes.
* **In a number of minutes** after you save. The start is fixed when you save; saving again later does not move it.
* **Relative to another schedule:** a number of minutes after (or, with a negative number, before) *each* start of another presentation's schedule, for example a feedback survey 50 minutes after every lecture. The other schedule must itself start at a date and time (no chains).
* **After another presentation ends:** a number of minutes after the next session of another presentation ends, once. Use it for "open the evaluation 5 minutes after the workshop".

You can only choose presentations you may present yourself.

**Repeating.** A start at a date and time (or in a number of minutes) can repeat every day, every week on chosen weekdays, or every month on the same day, with an interval ("every 2 weeks") and an end: never, after a number of times (up to 1000), or on a last date. A monthly start on the 31st skips months without one.

**Answering window.** By default a session stays open until you stop it. Choose **Close after a duration** (1 minute to 7 days after each start) or, for a single start, **Close at a date and time**. At the end, answering closes and the session ends, as if you had pressed **End**.

**What happens at the start.** Each start becomes a new session of the presentation (see [Analytics over time](#analytics-over-time)): earlier answers move to the history, as when you press **New session**, and the presentation goes back to its first slide.

* A **self-paced** presentation (audience pace) opens at once: participants can answer until the window ends.
* A **presenter-paced** presentation opens its waiting room and the owner gets an e-mail (when e-mail is configured), so it can be started from the presenter view. Tick **Start the first slide automatically** to show the first slide by itself instead.
* A presentation in the trash or archived does not open; the start is recorded as *missed*.

**Before the start**, participants who open the join link see the title, the start time and a countdown in the presentation's language, and cannot answer yet. Screen readers hear the countdown at a few points (a day, an hour, 30, 10, 5, 2 and 1 minutes, 30 and 10 seconds, and at the start), not every second. The same join code and link work for every start of a series: they always lead to the current or next one.

**Upcoming starts.** The dialog lists the next starts (the latest past starts and the next ones) with their status: *Planned*, *Opening*, *Open*, *Closed*, *Skipped* or *Missed*. You can:

* **Skip** a single planned start, and **Restore** it while it is still in the future;
* **Pause** the whole schedule (nothing opens while it is paused; starts that pass meanwhile are handled like starts missed while the server was down, below) and **Resume** it;
* download a calendar file (ICS) for one start or for the whole series;
* open **Analyse** for a start that ran, which shows that session in the analytics page, compared with the one before.

Editing a schedule replaces the planned starts; sessions that already ran are kept. **Remove schedule** stops all future starts. The dashboard lists the next starts under **Upcoming starts** and shows *Next start* on each card.

**If the server was down.** A start missed by more than a few minutes (\`scheduler.grace\`) is recorded as *missed* by default. With **If the server was down at a start → open late**, the latest missed start still opens if its window has not ended. Administrators set the default (\`scheduler.catch_up\`, see [CONFIG.md](CONFIG.md#scheduler)).

**Invitations and reminders.** Under **Invitations and reminders** you can add e-mail addresses (up to 100 at a time, 500 per schedule). Each new address gets an invitation with the next start and a calendar link, in your interface language; with **Reminder (minutes before)** set, everyone gets a reminder before each start. Every e-mail has an unsubscribe link; unsubscribing needs a click on a button on the page, so mail scanners that open links do not unsubscribe anyone. Nothing is sent when e-mail is not configured on the server, and the dialog says so.

The addresses are stored with the schedule only, **separately from answers**: they are not participants, are not linked to anything a participant sends, and do not appear in results, exports or analytics. Participants still join anonymously with the code. Removing an address, unsubscribing, removing the schedule or deleting the presentation deletes it.

**Analysing occurrences.** Every start is its own session, labelled with the date and time (and the schedule's **Session label**, if set). Results, reports, breakdowns and result sharing links can pick it like any session, and the trend view in analytics compares starts with each other.

**Notes.**

* Rehearsals are never scheduled: a rehearsal is always started by hand and does not affect the schedule.
* A presentation linked to a course (LTI) can be scheduled; grades are sent to the learning platform when each start closes, as when you end a session.
* A scheduled start takes over the presentation: if you are presenting it by hand at that moment, your session ends and the scheduled one starts. Pause the schedule or skip the start first if you need it.

---

## Rehearsal and demo mode

Try a presentation before the real audience is there. **Rehearse** on the dashboard card, or in the editor header, starts a private copy of the presentation with a *simulated audience*. The presenter console opens (and the big screen too, unless you untick it), and the simulated participants join over the first seconds and answer like a room would.

In the dialog you choose:

| Setting | What it does |
|---|---|
| **Kind of run** | *Rehearsal* (practise on your own) or *Demo* (show the product to others). Both work the same; a demo is labelled **Demo** everywhere instead of **Rehearsal**. The choice only appears when your organisation allows demos. |
| **Simulated participants** | 5 to 500 (default 30; the administrator can lower the maximum). |
| **Audience skill** | Low, medium or high: how many quiz answers a typical participant gets right. Individual participants vary around it. |
| **Let real phones join** | Gives the run its own 12-digit join code, so you can check the phone view with a real phone. Real joiners see a banner: *This is a rehearsal. Your answers are not kept.* Untick it for a run nobody else can join. |

What the simulated audience does:

* It answers **every interactive type** — multiple and image choice, word clouds, open text, scales, rankings, points, numbers, sliders, matrices, pins, forms, yes/no, NPS, fill in the blanks, categorise, and quizzes of every kind (including type-answer, order, number, matching and categorise) — with words and sentences in the presentation's language (English, Swedish, Norwegian, Danish or Finnish).
* It asks Q&A questions (more on Q&A slides), upvotes them and sends reactions.
* Timing looks real: people join over the first seconds, some answer quickly and some slowly, 5–20 % of them skip a question, and a few change their answer.
* Runs are reproducible: the same presentation and seed give the same audience (the seed can be set through the [API](API.md#rehearsal-and-demo-runs)).

The console works as usual — next and previous, results, lock, reveal, timers, Q&A moderation, projector mode — on the copy. A coloured **Rehearsal** (or **Demo**) bar sits under the header with the number of simulated participants who have joined, real phones, and the controls **Pause audience** / **Resume audience** and **Speed** (0.5× to 8×). The big screen shows a **Rehearsal** badge in the corner; the join bar is hidden if phones may not join.

**End rehearsal** discards everything and shows a summary only to you:

* how long the run took against an estimate from the plan (each slide's countdown or quiz time limit, otherwise a typical time for its kind: 30 s for content, a minute for a question, 15 s for a quiz reveal), and whether it ran over;
* a table per slide: time spent, the planned time (marked *over time* or *much shorter*), answers, and a small result with the most chosen options or words (correct quiz answers marked);
* slides that were skipped or hidden, the busiest slides, a sample of the quiz leaderboard (top five, with avatars when the presentation asks for them), and how many answers, questions and reactions there were;
* problems found in the deck: what the editor would flag (empty options, a missing correct answer, …), pictures without a text alternative, questions without a timer in a deck where most questions have one, and texts too long to read on the big screen or on phones;
* tips drawn from all this.

**Download as CSV** saves the table. The summary itself is not saved. A run you forget ends by itself after \`rehearsal.max_duration\` (4 hours by default).

Nothing from a rehearsal or demo reaches results, exports (CSV, Excel, PDF, PowerPoint), analytics, insights, breakdowns, catalogue statistics, the usage dashboard, data-subject exports, webhooks, e-mails or LMS grade passback, and it does not count against quotas. The audit log records that the run started and ended (who, which presentation, mode, size and duration) — but nothing the audience did. A rehearsal can run at the same time as the real session of the same presentation.

Who can use it: anyone who may present the presentation (owners, editors and people it is shared with as presenter). Viewers and Q&A moderators cannot. Only the person who started a run can see or drive it. An administrator can turn **demo** runs off for the organisation under **Admin → Settings → Rehearsal and demo** (\`rehearsal.demo_enabled\`); rehearsals stay available. The server operator can turn the feature off entirely and set its limits in the [configuration](CONFIG.md#rehearsal).

---

## Participating

1. Scan the QR code, or open the address and type the code. \`123 456\` and \`123-456\` both work, and codes with letters are not case-sensitive (tap **Code has letters** on a phone to get the full keyboard). In [QR-only](#session-code-and-qr-only-joining) presentations only the QR code or its link works.

   If the phone's own camera app does not open QR codes, tap **Join with QR code** on the join page: Plenum asks for the camera (the rear one where there is one), reads the QR code on the screen and opens that session. It only opens join links of this Plenum server (a QR code that leads anywhere else is shown as text and not opened), and the camera is turned off as soon as a code is found, the dialog is closed or you switch away. The camera needs a secure connection (HTTPS, or \`localhost\` when testing); without one, or when camera access is blocked or there is no camera, the dialog says why. You can always type the code in the same dialog.
2. Answer with one tap.
3. You see **"Your answer is saved"** with a green tick, and then **"Waiting for the next question"**. You never see an empty screen.

<p>
<img src="screenshots/usage/phone-join.png" width="240" alt="The join page on a phone: Join a live session, no app, no account, just the code on the screen; a large code field with a six-digit code typed in, and a Join button.">
<img src="screenshots/usage/phone-multiple-choice.png" width="240" alt="A multiple-choice question on a phone: Which day suits the next workshop? with a one-minute countdown and three large buttons, Monday, Wednesday and Friday; tabs for Vote and Q&A at the top and reaction emoji at the bottom.">
<img src="screenshots/usage/phone-vote-registered.png" width="240" alt="After voting: a large check mark, Your vote is registered, You can change your answer until voting closes, a Change answer button and Waiting for the next question.">
</p>

*Joining with the code, answering with one tap, and the confirmation.*

Participant details:

* **Text size:** the text size button (a **T**) at the top right opens a text size control (− / + / reset, 80–200 % in steps). It is independent of the browser's zoom, remembered on the device for every presentation, and the page reflows without sideways scrolling, also at 200 % on a 320 px wide phone. Pinch zoom and browser zoom keep working.
* **Large screens:** on a tablet, a laptop or a maximised browser window the participant page uses the space: the column widens with the window, text and touch targets grow, choices and quiz answers are laid out in columns, pictures to choose from in as many columns as fit, word clouds and charts get more room, and when results are shown on phones the question and its results sit side by side. Zooming the browser in narrows the layout again, down to the phone layout.
* **Anonymity:** participants are anonymous by default (presentations in [exam mode](#exam-mode-participant-sign-in) ask you to sign in first and then use a pseudonym). A random identifier is stored in the browser so that a reload or a flaky connection does not lose your vote, and so you cannot vote twice.
* **Changing your answer:** you can change multiple-choice, image choice, scale, ranking, points, number, slider, matrix, pin and form answers until the presenter locks voting (number guesses and sliders with a target also close when the answer is revealed). Quiz answers are final.
* **Bad connections:** on poor Wi-Fi the page reconnects automatically, and **no answer is lost**. Every answer, question, upvote and nickname is first saved on the phone (in the browser's IndexedDB) and then sent.
  In short: the phone stores each answer first and then sends it. Without a connection it keeps the answer and tries again until the server confirms it is saved or refuses it. The server recognises a resent answer by its key, so nothing is counted twice.

  \`\`\`mermaid
  flowchart TD
    accTitle: Answering on an unreliable connection
    accDescr: An answer is stored on the phone, then sent. If sending fails it is retried later. When the server has it the phone shows Sent; when the database has stored it the phone shows Your answer is saved. If the server refuses it the phone says why and drops it.
    A["Tap an answer"] --> B["Stored on the phone"]
    B --> C{"Online?"}
    C -- No --> W["Waiting for connection: retry when back online, on reload or wake-up, and every 1–30 s"]
    W --> C
    C -- Yes --> D["Send with an idempotency key"]
    D --> E{"Server reply"}
    E -- "Accepted, not yet stored" --> S["Sent: ask again until saved"]
    S --> D
    E -- "Stored in the database, or already counted" --> OK["Your answer is saved"]
    E -- "No network or server busy" --> W
    E -- "Refused: voting closed, moved on, time up" --> X["Short message, answer dropped"]
  \`\`\`

  * The phone shows one of three states for each answer, and a screen reader announces each change:
    * **Waiting for connection**: the answer is stored on this phone and will be sent automatically. A small counter next to the connection indicator shows how many answers are waiting.
    * **Sent**: the server has the answer and is saving it. On servers set to fast receipts this is the last state: the server has the answer, but it is not confirmed as stored.
    * **Your answer is saved** (green tick): the answer is stored in the database. Only this state has the green tick. The phone keeps an answer until it is saved, and asks again if the server is slow.
  * Saved answers are sent in order as soon as the connection returns, when the page is opened or reloaded, when the phone wakes up, and otherwise with growing pauses (1 s up to 30 s). Closing the tab or restarting the phone does not lose them: they are sent the next time the page is opened.
  * The server recognises a resent answer, so a word-cloud entry or a question is never counted twice.
  * An answer that can no longer be accepted is discarded with a short message such as "Your answer was not sent: the question is no longer open." This happens when the presenter has moved on, locked voting or stopped the presentation, when the quiz time ran out, or when the answer was rejected. Saved answers older than 12 hours are discarded too.
  * In private browsing, or when the phone's storage is full, the queue lives only in the open page, and the phone says "Keep this page open until it has been sent."
  * Emoji reactions are best-effort and are not queued.

  <p>
  <img src="screenshots/usage/phone-offline-queued.png" width="240" alt="The phone while offline: a banner You're offline, we'll send your answer when you're back; an upload counter showing 1 next to the connection indicator; and the open-text question showing Saved on your phone, it will be sent when you're back online.">
  </p>

  *An answer given offline waits on the phone; the counter at the top shows how many answers are waiting.*

* **Install and offline:** Plenum can be installed as an app ("Add to home screen"). After the first visit the phone keeps the participant page itself, so a participant who loses the connection and reloads still sees the last question and the answers waiting on the phone, and can keep answering into the queue. Presenter and admin pages are never served from this offline copy. Without any saved copy the phone shows a short "You are offline" page.

### Emoji reactions

With **Settings → Emoji reactions** on, phones show a row of emoji under the question; a tap floats it up the big screen.

* **The set:** the standard set is 👍 ❤️ 😂 😮 👏. Under the setting you can make the presentation's own set of 1 to 8 emoji from the [picture library](#picture-library)'s emoji: **Add emoji** opens the library on its Emoji tab, the arrow buttons change the order phones show them in, and the cross removes one. **Use the standard set** goes back.
* **Per slide:** under **Settings → This slide**, **Reactions on this slide** uses the presentation's set until you press **Override for this slide**; then choose *Own emoji for this slide* (its own set of 1 to 8) or *No reactions on this slide*, and **Use presentation setting** goes back (see [Presentation settings and slide settings](#presentation-settings-and-slide-settings)). Phones show the current slide's set and the server accepts only those emoji. In audience pace (self-paced) phones use the presentation's set.
* **Names:** every emoji button has a name in the audience language for screen readers (the library's names, own names for the standard set).
* **In the console:** *Reactions on this slide* keeps every emoji sent on the current slide with a running count (👏 12, ❤️ 3), not only the latest ones. Going back to a slide shows its totals again; they survive a reload or a server restart and are cleared when you reset the slide, reset all results or erase the results. A screen reader hears at most one short summary every 30 seconds ("5 new reactions, 17 on this slide"). The big screen keeps its floating emoji.
* Decks made before keep the standard set; the sets are part of the YAML and JSON export. Rate limits are unchanged.

### Progress on participant screens

Phones can show how far the audience is through the presentation. Turn it on in the editor under **Settings → Progress on participant screens → Show a progress meter on phones** (it is off by default; a new presentation opens straight in the editor, so this is where you set it when you create one). Choose a design; each choice has a small preview, and a larger preview below uses the presentation's theme and audience language:

| Design | What the phone shows |
|---|---|
| **Bar** | a thin bar that fills up, with "3/8" next to it |
| **Steps** | one segment per question: filled for done, outlined thickly for the current one, thin outline for the rest (a bar above 20 questions) |
| **Numbers** | the words "Question 3 of 8" |
| **Percent** | "38 %" (formatted for the language) and a thin bar |
| **Dots** | one dot per question, filled for done and ringed for the current one (a bar above 20 questions) |
| **Ring** | a circle that closes as the audience progresses, with "3/8" |
| **Milestones** | markers along a dashed road with a flag at the end (one moving marker above 12 questions) |
| **Gauge** | a fuel-style half-circle gauge with a needle, with "3/8" |

Options:

* **Count:** *Questions only* (default; every interactive slide, quizzes included, whatever its type) or *All slides*. Hidden slides are never counted, and nothing about them is sent to phones.
* **Position on phones:** *Top* (under the header) or *Bottom* (after the question, above the reactions). Before the session starts, including the countdown to a [scheduled start](#scheduled-and-recurring-sessions), no meter is shown.
* **Show on the big screen too:** a compact meter at the bottom centre of the big screen, away from the join bar (presenter pace).
* **Hide while a countdown runs:** while a quiz countdown or a slide [countdown](#countdown) runs (in a self-paced survey, the participant's own), where the meter would distract.

How progress is counted:

* **Presenter pace** (including team quizzes, rehearsal runs, drawn catalogue questions and follow-ups added during the session): the current slide's place among the counted slides, "Question 3 of 8". On a content slide between questions the meter says "2 of 8 questions done".
* **Self-paced surveys and forms:** each participant's own progress, "Question 3 of 6, 1 answered"; the fill shows the answered questions. With [skip logic](#skip-logic-branching) the path depends on the answers, so the total is the length of the path from the answers so far (unanswered questions taking their "otherwise" route) and is shown as an estimate: "Question 3 of about 6" (and "1/~6").

Accessibility: every design is a progress bar for screen readers with its value and the full sentence (for example "Question 3 of 8"), always shows a number or words next to the graphic so the information is not in colour alone, uses the theme's colours (also in dark, projector and high-contrast themes, and Windows high-contrast mode), does not animate with reduced motion, never takes the focus, and is announced politely once per slide change. All texts are in the presentation's audience language.

---

## Question types

| Type | Participant does | Big screen shows | Options |
|---|---|---|---|
| **Multiple choice** | Picks one option (or several with *multi-select*) | Animated bars, columns, donut, pie or dots | 1–30 options, optional images, \`max_choices\` |
| **Image choice** | Taps a picture (or several with *multi-select*); each picture is a button named by its alt text, so it works with a keyboard and screen readers | Bars or columns with a thumbnail of each picture | 2–12 pictures, each with required alt text and an optional caption; \`max_choices\` |
| **Word cloud** | Types up to N short words | A word cloud that grows as words arrive; repeated words get bigger | \`max_entries\` 1–10 (default 3), \`max_length\` 1–50 (default 25) |
| **Open text** | Writes free text answers | Live cards or a list; identical answers are shown once with a count (×3), the most given first, then the newest (see [Identical answers](#identical-answers)) | \`max_entries\` 1–10, \`max_length\` up to 1000 |
| **Scale** | Rates one or more statements on a slider | Average and distribution per statement | Range 0/1 to 2–10, end labels ("Not at all" / "Completely") |
| **Ranking** | Orders items by preference | Items sorted by score (Borda count) with average position | 2–20 items |
| **100 points** | Shares a budget of points between options with −/+ buttons or by typing; any total from 1 up to the budget is accepted | Options sorted by average points per person | 2–20 options, budget 10–1000 (default 100) |
| **Number guess** | Types a number or uses a slider | Answers, mean, median, range and a histogram; after **Reveal answer**, the correct value with its bar highlighted | \`min_value\`/\`max_value\`/\`step\` (default 0–100, step 1), unit, optional \`correct_value\` (hidden until revealed; guesses close at the reveal) |
| **Slider with target** | Drags a slider (or uses the arrow keys) between labelled ends and sends the value | Answers, mean and median over a histogram of the whole range with mean/median markers; after **Reveal answer**, the target, a band for the tolerance, the mean absolute error and the share of answers within the tolerance | \`min_value\`/\`max_value\`/\`step\`, unit, end labels, optional hidden \`correct_value\` (the target) and \`tolerance\` (default 5 % of the range); answers close at the reveal |
| **Two-axis positioning** | Places each item on a board (tap, drag, arrow keys, or a pair of 0–100 sliders per item) | The average position of each item with a cross for the middle half of the answers, optional individual dots, shaded quadrants with counts, and a data table | 1–20 items (text or pictures with alt text), a preset or custom axes, axis end labels, continuous or 2–11 steps, four quadrant labels (see [Exercises and positioning](#exercises-and-positioning)) |
| **Quadrant brainstorming** | Picks one of four named areas and writes short notes | A 2×2 board of notes per area, with counts | SWOT, start/stop/continue, 4Ls or four custom areas; notes per person and length |
| **Prediction → reveal → reflection** | Predicts an answer (an option or a number); after the reveal, writes a reflection | Predictions while open; after **Reveal the answer**, the actual answer against the predictions and the reflections | Options with the actual answer marked, or a number range with the actual value; an explanation |
| **Before/after** | Answers the same question before and after (a scale, a choice or a confidence rating) | Before against after, and how many people moved up, stayed or moved down | Scale range and labels, options (optionally a correct one), or the confidence format |
| **Best–worst** | Picks the most and least important item in each of a few rounds of 3–8 items | Items ranked by best − worst score | 3–20 items, items per round, rounds, the two labels |
| **Pairwise comparison** | Picks the better of two items, pair after pair | A ranked list with win rates and Bradley–Terry strength | 3–20 items, number of rounds |
| **Pin on image** | Taps a spot on the slide image (or a blank grid); arrow keys move a pin | Heat map and dots over the image | \`max_pins\` 1–10, the slide image |
| **Form** | Fills in 1–30 fields: short/long text, number, e-mail, single/multiple choice, yes/no checkbox, date, rating 1–5; required fields are marked | Per field: bars for choices, yes/no and ratings, min/average/max for numbers, a scrollable list for text. E-mail addresses only appear in the export | Field label, kind, required, help text, options, limits |
| **Yes/No** | Taps *Yes* or *No* (or *Don't know*, when offered) | Columns or bars like multiple choice | \`dont_know\`, editable labels (defaults in the presentation's language), skip logic on the answer |
| **Net Promoter Score** | Picks 0–10 on a row of radio buttons ("How likely are you to recommend…") | The score (% promoters 9–10 minus % detractors 0–6, from −100 to +100), the split into detractors, passives and promoters, the mean and a 0–10 histogram | End labels; skip logic on a range such as 0–6 |
| **Fill in the blanks** | Completes a sentence: one labelled text box per blank, inline in the sentence | One word cloud per blank (horizontal, mixed or vertical words), with an accessible table each | \`cloze\`: the sentence, with \`___\` (three or more underscores) for each of 1–10 blanks; \`max_length\` per blank 1–100 (default 40) |
| **Categorise** | Puts each item into one of the groups (a radio group per item: works with arrow keys, screen readers and touch) | A table: for each item, the share of people who put it in each group | 2–6 groups (\`categories\`), 2–20 items (\`options\`) |
| **Crossword** | Types an answer per numbered clue (a small grid shows their letters when it fits); solved clues get a tick | A grid that fills in as words are solved, solved counts per clue and the fastest solvers | 2–30 clues with answers of 2–20 letters, typo tolerance, share of players needed to show a word (see [Puzzles](#puzzles)) |
| **Word search** | Drags (or taps, or uses the arrow keys) from the first to the last letter of a word; found words are struck through | The grid with each word marked once found (by the first player or a share), counts per word and the players who found them all | 1–20 words, grid 6–16 letters, backwards words, words typed in or taken from an earlier word cloud or open text slide (see [Puzzles](#puzzles)) |
| **Sudoku** | Fills in digits with a number pad or the keyboard, with pencil marks, conflict highlighting and undo | The givens and the digits most players have right (by share), finishers and the fastest solvers, and the solution on reveal | 4 × 4, 6 × 6 or 9 × 9; generated (easy, medium, hard; re-rolled with *New puzzle*) or typed in and checked; optional points (see [Sudoku](#sudoku)) |
| **Jigsaw** | Swaps pieces of the picture by tapping, dragging or with the keyboard (and turns them, with rotation) until it is whole | The picture appearing piece by piece (by the first player or a share), finishers and the fastest solvers, and the whole picture on reveal | Picture with alt text, 3 × 3 to 6 × 6 pieces, optional rotation, optional points (see [Jigsaw](#jigsaw)) |
| **Nonogram** | Fills cells from the row and column clues by tapping, dragging or with the keyboard, marks empty cells with X, with undo, zoom and optional error checks | The hidden picture appearing cell by cell (by the first player or a share), finishers and the fastest solvers, and the picture (in colour if from an image) on reveal | 5–15 rows and columns; painted, one of eight built-in pictures, or converted from an image; optional error checks and points (see [Nonogram](#nonogram)) |
| **Bingo** | Taps squares on their own shuffled card and presses *Bingo!* | All terms with how many marked each (heat), the called terms and the winners in order | Classic (the presenter calls terms) or buzzword, 3 × 3 to 5 × 5, free centre, line or full card, terms typed in or taken from an earlier word cloud or open text slide (see [Puzzles](#puzzles)) |
| **Quiz** | Answers against a timer: picks an option, says true or false, types the answer, puts items in order, guesses a number, matches pairs, sorts items into groups, places a pin on an image or writes a graded answer (see [Quiz](#quiz)) | Countdown, then the correct answer, the distribution and the explanation | 5–300 s (graded: up to 900 s), points, \`quiz_kind\`, \`explanation\` |
| **Leaderboard** | – | Top 10 by quiz score | – |
| **Q&A** | Asks and upvotes questions | The most upvoted questions | moderation |
| **Content** | Reads (and sees the chart, if any) | Heading, text, image and an optional data chart | \`data_chart\` (see below) |

Image choice and the slider are not quiz questions (the quiz already supports images on its options).

Multiple choice, image choice, Yes/No and choice quizzes can also **ask how sure participants are** with the answer (see [Confidence with the answer](#confidence-with-the-answer)).

<p>
<img src="screenshots/usage/phone-image-choice.png" width="240" alt="An image-choice question on a phone: When should we hold the team day? with four picture buttons in a grid: a blossoming tree (Spring), a sailing boat (Summer), autumn trees (Autumn) and snowy hills (Winter).">
</p>

*Image choice on a phone: every picture is a button named by its alt text.*

![The editor for an image-choice slide: the big-screen preview with a thumbnail next to each bar, a phone preview with the four pictures, and on the right the Pictures list where each picture has a required alt text field and an optional caption.](screenshots/usage/editor-image-choice.png)

*Editing image choice: every picture needs an alt text, which screen readers announce.*

![The editor for a slider slide: the big-screen preview shows a histogram with mean and target markers and the figures answers, mean, median, target, average error and share within tolerance; the phone preview shows 100 cups above a slider and a Submit button. On the right: lowest value 0, highest 200, step 5, unit cups, end labels None and Rivers of it, and the optional target value 120 with tolerance 15.](screenshots/usage/editor-slider.png)

*A slider with a hidden target: set the target and tolerance under *Target (optional)*.*

![The big screen after Reveal answer on the slider question: tiles for 23 answers, mean 128.9 cups, median 130 cups, target 120 cups, average error 36.7 cups and 21.7 percent within plus or minus 15 cups; a badge Target: 120 cups; and a histogram with a highlighted tolerance band and markers for the mean and the target.](screenshots/usage/screen-slider-revealed.png)

*After **Reveal answer** the big screen shows the target, the tolerance band and how close the audience came.*

Points, number, slider, matrix, pin and form answers can be changed (a form can be edited and resubmitted) until voting is locked. Form text answers go through the profanity filter; with *Approve open answers* on, they are kept off the big screen and phones and shown only on the results page and in the export. The export has an extra sheet per form with one column per field.

Word-cloud entries are normalised: case is lowered, punctuation is trimmed, and invisible characters are removed. "Fika!" and "fika" therefore count as the same word.

**Word direction in clouds.** Word clouds and the per-blank clouds of *Fill in the blanks* have a **Word direction** setting (\`cloud_layout\`): *Horizontal*, *Mixed* (the default, about 30 % of the words vertical) or *Mostly vertical* (about 60 %). Vertical words are always turned 90° the same way and read from bottom to top; the most frequent word always stays horizontal. Which words are vertical depends only on the word and the slide, so the big screen, the phones and the PDF and PowerPoint exports agree, and words keep their direction as the cloud grows. Words never overlap (the layout tests the rotated box of every word); a word that does not fit is counted under "+ N more" in the exports. The table for screen readers under every cloud stays horizontal, and with *reduce motion* turned on in the operating system words appear without animation.

**Shuffled options.** Turn on **Shuffle options for each participant** (\`shuffle\`) on multiple choice, image choice and choice quiz slides to show every participant the options in their own order. The order is fixed per participant and slide (it does not change on reload), the big screen keeps the order from the editor, and answers and results always use the original options, so exports and analytics are unaffected. Quiz options keep their colour and shape when shuffled.

Yes/No and NPS answers can be changed until voting is locked, like multiple choice. Fill-in-the-blanks answers go through the profanity filter; with *Approve open answers* on, the blank clouds are kept off the big screen and phones and shown only to the presenter, on the results page and in the export.

### Exercises and positioning

These types are made for workshops, retrospectives, teaching and decision-making. They all work live and in self-paced surveys, export to Excel, CSV, PDF and PowerPoint, appear in analytics and the content catalogue, and survive the Markdown and CSV round trip.

#### Two-axis positioning

*Useful for:* prioritising ideas and backlog items, risk assessment, stakeholder mapping, Eisenhower-style triage, self-assessment of knowledge against confidence.

Pick a **preset** (the axis names come in the presentation's language and stay editable) or **Custom**:

| Preset | Horizontal axis | Vertical axis |
|---|---|---|
| \`effort_impact\` | Effort | Expected impact |
| \`likelihood_consequence\` | Likelihood | Consequence |
| \`urgency_importance\` | Urgency | Importance |
| \`interest_influence\` | Interest | Influence |
| \`confidence_impact\` | Confidence | Impact |
| \`readiness_criticality\` | Readiness | Criticality |
| \`feasibility_desirability\` | Feasibility | Desirability |
| \`knowledge_confidence\` | Knowledge | Confidence |
| \`value_risk\` | Business value | Implementation risk |
| \`detection_impact\` | Detection capability | Potential impact |

Each axis has **end labels** (*Low* / *High* by default with a preset). **Steps** makes the board discrete: with 5 steps an item snaps to 0, 25, 50, 75 or 100; with *Continuous* any whole value from 0 to 100 works. Items can be pictures (an alt text is required).

On the phone, items are placed by tapping or dragging, with the arrow keys on a placed item (Shift for bigger moves), or with **Use sliders instead**: two 0–100 sliders per item, which screen readers announce with the value and the nearest end label. The big screen and results show the **mean** of each item with a cross over its **middle half** (the interquartile range), the four quadrants **shaded** with how many placements fell in each, a **Show each placement** toggle for the dots (the newest 2000), and a table with the same figures. Exports contain the means, the quartiles and the quadrant counts; analytics tracks the mean of each axis, and items can be broken down by a participant group. The middle line belongs to the right and upper quadrants.

#### Quadrant brainstorming

*Useful for:* SWOT analyses, retrospectives (start/stop/continue/more-less, the 4Ls: liked, learned, lacked, longed for), any brainstorm with four named areas.

Choose a preset or name four areas yourself. Participants pick an area and write notes (default up to 5 notes of 140 characters each). The big screen shows a 2×2 board; with *Approve open answers* on, notes wait for approval like open text. The presenter moderates notes from the **Notes** tab (hide, show, approve). Exports list every note with its area.

#### Prediction → reveal → reflection

*Useful for:* activating prior knowledge, surfacing misconceptions, estimating before data is shown ("how many of our customers…?").

1. **Predict** – participants choose an option or type a number. The actual answer is never sent to phones or the big screen before the reveal.
2. **Reveal** – the presenter presses **Reveal the answer**. Predictions close; the big screen shows the distribution of predictions against the actual answer, how many were right (numbers: within the tolerance), and the explanation.
3. **Reflect** – phones ask for a short reflection (default one, 280 characters). Reflections are moderated like open text and shown under the result.

**Back to predicting** reopens predictions if you revealed too early.

#### Before/after assessment

*Useful for:* measuring learning or attitude change in a session, pre/post confidence, checking whether a discussion changed minds.

Choose the format: a **scale** (0/1 to 2–10 with end labels), a **choice** (optionally with a correct option) or **confidence** (a 1–5 scale with confidence labels). The presenter collects the *before* answers, later presses **Ask again (after)** (**Back to “before”** undoes it), and participants answer again; each person's two answers are joined by their participant id. Results show before and after side by side and, per participant, how many moved up, stayed or moved down (for a choice with a correct answer: became right, unchanged, became wrong), the mean shift and a before → after table.

**Small groups are protected:** per-person changes are only shown when at least *k* people answered both, where *k* is \`privacy.breakdown_min_group_size\` (default 5, never below 2); below that only the two separate distributions are shown, and cells of the before → after table under *k* are hidden.

#### Best–worst choice

*Useful for:* prioritising many items when everything feels important (MaxDiff), feature and value ranking, needs assessment.

Each participant sees a few **rounds** of 3–8 items and marks the most and the least important item in each (the labels are editable). Every participant gets their own rounds; each item is shown about equally often. The score of an item is *(times best − times worst) / times shown*, from −100 to +100, and the results show a diverging bar per item.

#### Pairwise comparison

*Useful for:* ranking options by many small, easy decisions ("this or that"), comparing designs or priorities.

Each participant compares a number of **rounds** of two items (up to 40, never the same pair twice). Pairs are balanced: items that have been shown least come first, and consecutive pairs avoid repeating an item. Results show each item's wins, comparisons, **win rate** and **strength**: a Bradley–Terry estimate of how likely an item is to be preferred, fitted over all comparisons (every item gets one virtual win and loss so that an item that never lost or never won still has a finite score), shown as a share of the total strength in percent. The list is sorted by strength.

#### Confidence with the answer

*Useful for:* spotting confident misunderstandings, formative assessment.

Tick **Ask how sure participants are** on a quiz with options, multiple choice, image choice or Yes/No slide. Phones show an optional four-level rating (*Guessing*, *Unsure*, *Fairly sure*, *Certain*; 3 and 4 count as confident) above the options. Results show the average confidence per option and, when the slide has a correct answer, a 2×2 grid of confident/unsure against right/wrong. The confident wrong answers are highlighted.

#### What the existing question types already cover

* **Scored short answer** – the *Type the answer* quiz, with up to 20 accepted alternatives, accent and case folding and optional typo tolerance, plus the *Graded free text* quiz for manual scoring.
* **Matching pairs** – the *Matching pairs* quiz; either side of a pair can now be a **picture** (with required alt text).
* **Correct sequence** – the *Correct order* quiz, with partial credit.
* **Categorisation** – the *Categorise* question and the *Sort into groups* quiz; items can be pictures.

### Puzzles

Puzzle slides are played together: everyone works on their phone at the same time, and the big screen shows the shared progress. The slide [countdown](#countdown) can limit the time, and the results list the fastest players with their times.

**Points.** A puzzle gives no points unless **Points** is set (0–10 000). Then each player who finishes it (or wins an accepted bingo) scores on the [leaderboard](#quiz), and faster is more: with a countdown, the points shrink with the time taken, to half at the end of the countdown; without one, each player who finished earlier takes 5 % off, again down to half. The score is fixed when the player finishes. Puzzle points are not sent to an LMS gradebook, which only receives quiz questions. Rehearsals fill them with synthetic players, and they work in self-paced surveys too (participants move on with *Next* when they like).

#### Crossword

*Useful for:* revising terms and facts, a warm-up after a break.

Write each **clue** with its **answer**. Answers are letters only, in any alphabet (å, ä, ö, æ, ø, …); spaces, hyphens and apostrophes are allowed and simply left out of the grid, so *New York* fills seven squares. The server lays out the grid when the slide is saved: the longest word first, then each word where it crosses the most letters in the smallest grid, numbered like a printed crossword. Words that cannot cross any other are placed apart below the grid. The layout depends only on the clues, so it stays the same until they change; the editor shows a preview.

On the phone each clue has its own answer box, across clues first, then down. Answers are checked by the server (they never reach the phones before the reveal): capital letters, spaces and hyphens do not matter, and with **Accept small typos and missing accents** *Kopenhamn* or *Kobenhavn* also counts for *København*. A solved clue gets a tick and is locked; a wrong one says *Not right yet*. When the grid is at most 15 × 15 it is shown above the clues with the participant's own letters.

The big screen starts with an empty grid. A word appears as soon as one player solves it, or when the share set under **Show a word on the big screen when solved by (%)** has (50 waits for half of the players). Next to the grid every clue shows how many solved it, and below are the players who finished first. **Reveal solution** in the presenter console shows the whole grid on the big screen and the phones and stops answers; **Hide solution** takes it back.

#### Word search

*Useful for:* vocabulary, a warm-up, a quiet task while people arrive.

List the **words**, one per line (1–20; letters only, spaces and hyphens are left out). The server builds a square grid of **6–16 letters per side** (10 by default, or the longest word) when the slide is saved: words run across, down and diagonally, and with **Words may also run backwards** also the other way. Each word is placed so it can be read only once, and the other squares are filled with letters of the presentation's language (å, ä, ö in Swedish and Finnish, æ, ø, å in Norwegian and Danish). The same words always give the same grid; if they do not fit, the editor says which word and suggests a larger grid or fewer words. The words can also come from an **earlier word cloud or open text slide**: the most common one-word answers that fit the grid (at most 12) are frozen into a grid when the slide is first shown.

On the phone, a participant marks a word by **dragging** from its first to its last letter, or by **tapping** both ends. With a keyboard, the arrow keys move around the grid, Enter or Space marks the first and then the last letter, and Escape starts over; screen readers announce each letter with its row and column. *Type a word you found* is a third way: type the word and the row and column of its first or last letter. The phone checks that the line spells a word on the list; the server checks it against the grid (the positions never reach the phones before the reveal) and found words are struck through.

The big screen shows the grid and marks a word once one player found it, or the share set under **Show a word on the big screen when solved by (%)**. Next to it are the words with how many found each, and the players who found them all, fastest first. **Reveal solution** marks every word on the big screen and the phones.

#### Jigsaw

*Useful for:* a quick race after a break, revealing a picture together, a calm task for small groups.

Upload a **picture** and describe it in the **alt text** (required: screen reader users hear it). Choose **3 × 3 to 6 × 6 pieces** (4 × 4 by default). Every participant starts from their own shuffle of the pieces (the same every time they open it; never already solved). With **Pieces start turned** every piece also starts turned by a random number of quarter turns, and players turn them upright. Rotation works best with square pictures.

On the phone, **tap** a piece and then the slot to swap it with, or **drag** it there. With a keyboard, the arrow keys move between slots, Enter or Space picks a piece and then swaps it with the one in focus, R turns it and Escape lets it go; **Undo** takes back the last move. Screen readers announce every slot as *Row 2, column 3: correct* or *incorrect* (with the piece number and its turn when shown), and each move is announced the same way. **Show piece numbers and pieces in place** numbers every piece (piece 1 belongs top left, then row by row) and outlines the pieces in place, for anyone who finds the picture hard to tell apart. The phone sends the arrangement after each move; the server decides which pieces are in place and when the picture is complete. A completion counts only after at least 0.2 seconds per piece from the participant's first arrangement, so an instant "solve" does not count.

The big screen starts with an empty frame. A piece appears once one player has it in place, or the share set under **Show a piece on the big screen when placed by (%)**; empty slots show how many players have their piece in place. Next to it are how many finished and the fastest solvers, with confetti for each new one (unless reduced motion is on). **Reveal solution** shows the whole picture on the big screen and the phones and stops moves. With **Points** set, faster solvers score more (see [Points](#puzzles) above). Exports and reports list the picture's alt text, the players and finishers, how many players had each piece in place and the fastest times; the picture itself is not embedded in the files.

#### Sudoku

*Useful for:* a calm logic task in a break, warming up in a maths class.

Choose the **size**: 4 × 4 (boxes of 2 × 2), 6 × 6 (boxes of 2 × 3) or 9 × 9 (boxes of 3 × 3). Everyone gets the same puzzle. It is either **generated** or **your own**:

* **Generated:** pick **Easy**, **Medium** or **Hard**; **New puzzle** draws another one. The server builds the puzzle from a stored random seed when the slide is saved, so the same slide always shows the same puzzle, and every generated puzzle has exactly one solution. The levels are defined by the number of givens and by the techniques a solver needs, measured with a logic solver that always uses the simplest step that works:

  | Level | Techniques needed | Givens (9 × 9 / 6 × 6 / 4 × 4) |
  |---|---|---|
  | Easy | singles only: a cell with one possible digit, or a digit with one possible cell in a row, column or box | about 38 / 20 / 10 |
  | Medium | hidden singles (finding the one place for a digit in a row, column or box) | about 30 / 14 / 7 |
  | Hard | pairs and pointing: two cells of a unit that share the same two candidates, and a digit locked to one row or column of a box (pencil marks help) | 22–30 / about 10 / 4–6 |

  A 9 × 9 medium puzzle always needs hidden singles and a 9 × 9 hard one always needs pairs or pointing. Small grids rarely need more than singles, so on 4 × 4 and 6 × 6 the levels differ mainly in givens; the editor shows each puzzle's givens and the hardest technique it needs.
* **Your own:** type the puzzle, one row per line: a digit for a given and a dot (or 0) for an empty cell; spaces and \`|\` are ignored, so a printed layout can be pasted. The editor checks it as you type and says what is wrong: a wrong number of cells, a digit twice in a row, column or box, no solution, or more than one solution (then add givens).

On the phone, tap a cell and then a digit on the **number pad** (the pad's buttons are at least 44 pixels). **Pencil marks** switches the pad to small candidate digits; placing a digit removes the same pencil marks around it. **Highlight conflicts** (on by default) marks digits that appear twice in a row, column or box, from the rules only: the phone never knows the solution. **Undo** takes back the last change. With a keyboard, the grid is one tab stop: arrow keys move, Home and End jump along the row, 1–9 fill in, Backspace or Delete clears, P switches pencil marks and Ctrl+Z undoes; screen readers announce each cell as *Row 2, column 3: 5* (or *given*, *empty*, its pencil marks and *conflict*). The 9 × 9 grid fits a 320-pixel phone; with large text or zoom the grid scrolls sideways. The phone sends its grid a moment after each change, and the server checks it against the solution, which it never sends before the reveal. The phone only learns when the grid is complete; it is never told which digits are right.

The big screen shows the givens. A cell's digit appears once one player has it right, or the share set under **Show a digit on the big screen when right for (%)**. Below are how many finished and the fastest solvers, with confetti for each new one (unless reduced motion is on). **Reveal solution** fills in the whole grid on the big screen and the phones and stops changes. With **Points** set, faster solvers score more.

#### Nonogram

*Useful for:* a quiet logic puzzle with a surprise picture at the end, a theme reveal (the picture is the answer).

A nonogram (also called picross or griddler) hides a picture in a grid. The numbers next to each row and above each column are the runs of filled cells in that line, in order: *3 1* means three filled cells, at least one empty cell, then one filled cell. Players work out which cells are filled from the clues alone. Make the picture in one of three ways:

* **Paint:** tap or drag on the grid; the clues are worked out as you paint. Choose **Rows** and **Columns** (5 to 15 each, rectangles allowed) or a preset: 5 × 5, 10 × 10 or 15 × 15. **Empty the grid** and **Swap filled and empty** help when starting over.
* **Ready-made:** pick one of eight pictures drawn for Plenum: heart, star, house, fir tree, cat, smiley, sailing boat and snowflake. Painting over one turns it into your own picture.
* **From an image:** upload a picture; it is shrunk to the grid and every cell darker than the **darkness threshold** is filled (**Fill the light parts instead** inverts this). **Match the image's shape** picks rows and columns with the image's proportions. With **Reveal in the image's colours** the reveal shows each filled cell in the image's colour there. Simple shapes with strong contrast work best; you can paint over the result. The image itself is never shown to players.

When the slide is saved, the server checks the picture with a line solver, which solves one row or column at a time as a person would. A green note says the picture can be solved that way and has one solution. Otherwise the cells line logic cannot decide are hatched and the note says whether the picture still has one solution, has more than one (then any picture that fits the clues counts as solved), or is too hard to check fully; the slide can still be used, but players may have to guess, so consider changing the hatched cells.

On the phone, players see the clues and an empty grid: **tap** a cell to fill it, use **Mark empty** (or a **long press**) to put an X in cells they know are empty, and **drag** to paint several cells along a row or column. **Undo** takes back the last change, and the clues of finished rows and columns are struck through. Grids larger than 10 × 10 have **zoom** buttons and a **Move around** mode to scroll the grid with a finger. With a keyboard, the grid is one tab stop: arrow keys move, Home and End jump along the row, Space or Enter fills, X marks empty, Backspace clears and Ctrl+Z undoes; screen readers announce each cell as *Row 2 (clue 3 1), column 4 (clue 2): filled*. With **Let players check for mistakes** each player may ask up to three times which rows and columns hold a mistake (never which cells); each check costs a fifth of their points. The phone sends its grid a moment after each change, and the server compares it with the picture, which it never sends before the reveal. A completion counts only after at least 0.15 seconds per filled cell from the participant's first answer.

The big screen shows the clues around an empty grid. A cell of the picture appears once one player has filled it, or the share set under **Show a cell on the big screen when filled by (%)**. Next to it are how many finished and the fastest solvers, with confetti for each new one (unless reduced motion is on). **Reveal solution** shows the whole picture on the big screen and the phones (in the image's colours, if chosen) and stops changes. With **Points** set, faster solvers score more. Exports and reports have the picture as a table with its clues and how many players filled each cell.

#### Bingo

*Useful for:* keeping attention in a long talk (buzzword bingo), a playful round at a party or in class.

Every participant gets their own card, 3 × 3, 4 × 4 or 5 × 5, shuffled from the terms (the same card every time they open it). Odd sizes can have a **free square in the centre**. A player wins with a full **line** (row, column or diagonal) or the **full card**.

* **Classic:** the presenter calls the terms in the console: pick one, or press **Call** with *Random term*; **Undo call** takes the last one back. Called terms are marked with a dot on the phones and outlined on the big screen. Players mark squares themselves, and a bingo counts only when all its squares were called; otherwise the phone says which squares are missing.
* **Buzzword:** nothing is called. Players mark the terms they hear and every *Bingo!* is accepted as claimed.

The terms are typed in the editor, one per line, or come from the answers to an **earlier word cloud or open text slide** (*Terms → Answers to …*): its most common visible answers become the terms when the bingo slide is first shown, topped up with the terms typed in, and stay the same until the slide is reset. A card with too few terms gets extra free squares.

The big screen shows every term with how many players marked it (darker is more), the called terms and the last call, and the winners in order with their nicknames. A short confetti celebration greets every new winner, except with *reduce motion* on.

Players can use the card with a keyboard: Tab or the arrow keys move between squares, Enter or Space marks one, and screen readers announce each term, whether it is marked and whether it was called.

### Picture library

Instead of uploading a file you can pick a picture from Plenum's built-in **picture library**: 354 line **icons** and 101 colourful **clipart** illustrations in 22 categories (people, communication, business, education, science, nature, weather, food and drink, travel, sports, celebration, technology, health, arrows and shapes, faces and feelings, Nordic and seasons, breaks and pauses, animals, office and tools, music and arts, games and play, home and everyday). **Breaks and pauses** has pictures for a pause slide: a coffee or tea break, a pause sign, an hourglass, a "back soon" sign with a clock, stretching, a walk outside, fruit, water, lunch and a power nap. All of them were drawn for Plenum (see \`internal/art/NOTICE.md\`), so there is nothing to license or credit.

Four more tabs sit next to **Icons** and **Clipart**:

* **Animations:** 53 short animations in 7 categories (waiting and breaks, celebration, attention, thinking and ideas, weather, arrows and direction, nature and animals), such as a turning hourglass, a steaming coffee cup, a countdown ring, typing dots, confetti or a ringing bell. An animation plays for a few seconds and then rests on its still picture, and never flashes. When the device asks for reduced motion (an operating system setting) it is shown as the still picture everywhere, and PDF and PowerPoint results use the still picture too. The preview has **Play again**. Animations can be a slide's picture only, not a pin board, a jigsaw, an option or the logo.
* **Avatars:** 112 avatars in 4 categories: people of many skin tones, hair types and ages, from a baby to older people, with head coverings (hijab, headscarf, turban, patka, kippah, kufi, cap, beanie), glasses, a beard, headphones, a hearing aid or cochlear implant, a wheelchair or a white cane, and in professions (doctor, chef, firefighter, scientist, builder, artist, farmer, pilot, graduate); animals, including a moose and a hedgehog; characters such as a robot, an astronaut, a unicorn, a dragon, a wizard or a troll; patterns and shapes. Use them for introductions, roles or a quiz host. Teams keep their name and colour.
* **Backgrounds:** 200 full-screen pictures, 50 abstract and 150 photographs, in 15 categories (calm abstract, vivid abstract, landscapes, water, plants, animals, food, home, city, technology, industry, transport, space, minerals, sports), searchable in all five languages. The **Category** list also has *All abstract* and *All photographs*. Thumbnails load only when they scroll into view. A background picture can also be a slide picture, a pin board or an option (as clipart); it cannot be the logo.
* **Emoji:** 456 emoji in 8 categories (smileys and feelings, people and gestures, animals and nature, food and drink, activities, travel and places, objects, symbols), searchable by their own names and keywords in all five languages. Emoji are characters drawn by each viewer's device, so they look a little different on phones and computers and need an emoji font (all common phones and computers have one). They can be a slide picture, a pin board or an option, but not the logo, because PDF and PowerPoint results cannot draw them.

**From library** sits next to **Upload image** wherever a picture goes: the slide picture of every slide type, the pictures of an image choice slide, picture items (matching pairs, positioning, best–worst, pairwise, sorting), the pin quiz picture and the **logo** (Design). Backgrounds have their own **Choose a background** button (see [Background pictures](#background-pictures)).

* **Find a picture:** switch between **Icons**, **Clipart**, **Animations**, **Avatars** and **Emoji** (only the kinds the place takes are offered), type in **Search pictures** (names and keywords in English, Swedish, Norwegian, Danish and Finnish; accents and case are ignored, so \`alg\` finds the moose) or choose a **Category**. In the grid, the arrow keys move between pictures, Home and End jump to the first and last one, Page Up and Page Down move three rows, and the focused picture is selected.
* **Size:** *Small*, *Medium* or *Large* (half, three quarters or all of the picture's place on the slide).
* **Colour (icons):** the theme's *Main colour*, *Accent colour*, *Text colour* or *Subdued*, or a *Custom* colour. When the colour has less than 3:1 contrast against the slide background, the picker warns you (WCAG 1.4.11).
* **Alt text:** filled in with the picture's name in the presentation's language; change it to say what the picture means here. A slide picture that only decorates can be marked **Decorative picture (no alt text)**; screen readers then skip it. Image choice options and picture items always need alt text.

#### Background pictures

A background picture fills the big screen behind the slide, with the theme's background colour laid over it (72 %) so text stays readable; [projector mode](#projector-mode-and-zoom) leaves the picture out.

* **For the whole presentation:** **Design → Background image** or **Settings → This presentation → Background image**: **Choose a background** opens the picture library on its **Backgrounds** tab, **Upload image** takes your own picture, **Remove** goes back to the theme.
* **For one slide:** **Settings → This slide → Background**, **Override for this slide**, then choose a picture, upload one, or **No picture on this slide** (the plain theme even when the presentation has a picture). **Use presentation setting** goes back. The presentation's setting says **Overridden on N slides**.
* **Preview:** while you choose, the picker shows the selected slide with the picture at big-screen size (16:9) and at phone size, with its title, text and join bar, so you see how readable the slide stays before you use it. A picture chosen as a slide picture is previewed in place on the slide in the same way.

The pictures are stored as \`bg:<id>\` (see [API](API.md#background-pictures)) and kept by YAML, JSON and Markdown export and import, copies and templates. Results exports (PDF, PowerPoint, Word and so on) do not draw slide backgrounds.

#### Picture tools

**Edit picture** next to a background (the presentation's or a slide's own) and next to a slide picture opens the picture tools. They never change the picture: the edits are stored with the presentation and the picture is drawn edited wherever it is shown, so the same picture can be used cropped on one slide and whole on another. **Apply** keeps the edits, **Cancel** (or Escape) drops them, **Undo all edits** goes back to the picture as it is. Choosing another picture drops the edits. The picker shows *edited* next to an edited background.

* **Turn and mirror:** **Rotate left 90°**, **Rotate right 90°**, **Fine rotation** (−45° to 45° in half degrees), **Mirror horizontally** and **Mirror vertically** (pressed buttons show which are on).
* **Zoom and position:** **Zoom** from 100 % to 500 %; **Horizontal position** and **Vertical position** choose which part of the zoomed (or turned) picture shows, from −100 % (left or top edge) to 100 % (right or bottom edge).
* **Crop:** a **Shape** (*Free*, 16:9, 4:3 or 1:1) and the crop area on the whole picture: drag it, or drag its corners; with the keyboard, focus the area, then the arrow keys move it by 1 % (Page Up and Page Down by 10 %) and Shift with the arrow keys changes its size. **Left**, **Top**, **Width** and **Height** set it in percent. **Show the whole picture** removes the crop.
* **Colours and blur:** **Brightness**, **Contrast** and **Saturation** (−100 % to 100 %; −100 % saturation is black and white), **Blur** (0 to 20 pixels on a full HD screen, scaled to every screen) and a **Colour tint** with its colour and strength (5 % to 90 %).
* **Readability** (backgrounds): the theme's background colour lies over the picture so text stays readable. **Automatic** chooses the lightest overlay that keeps the theme's text at 4.5:1 or more on most of the picture (from its brightness, measured when the library was built; uploads and web addresses get 72 %, as before). **Choose the strength** sets it from 0 to 95 %.

Every slider has a number field next to it. The preview shows the selected slide with the edited picture on the big screen and on a phone and, for a background, the lowest text contrast that results (*Text contrast at least 6.2:1: readable* or a warning below 4.5:1); for a picture from another site the contrast cannot be measured. Background edits work on uploads and web addresses as well as on library pictures. Pin board and jigsaw pictures cannot be edited, because their areas and pieces sit on the picture as it is.

The big screen, the presenter's previews, phones, start, pause and end screens and embeds draw the edited picture the same way, laid out for their own size. Results exports (PDF, PowerPoint, Word, pictures) draw neither backgrounds nor slide pictures, edited or not; YAML, JSON and Markdown documents keep the edits (\`background_fx\`, \`image_fx\`).

The previews, the editor, the big screen and phones draw library pictures in the presentation's theme: change the theme or the brand colours and every icon and illustration follows (clipart uses the main and accent colours and the third and fourth chart colours; skin, leaves, the sun and outlines keep their own colours so they stay readable on dark themes).

A library picture is stored as a short reference instead of a file, such as \`icon:rocket?color=accent&size=l\`, \`clipart:team-highfive\`, \`anim:hourglass-flip\` or \`emoji:1f389\` (see [API](API.md#picture-library-references)), so it is kept by YAML, JSON and Markdown export and import, copies and templates. In the PDF and PowerPoint results a library **logo** is drawn on the title page like an uploaded one; slide and option pictures are not part of the document exports (uploaded ones neither), and options are listed by their alt text.

Slide pictures (uploaded or from the library) now have an **Alt text** field in the slide editor; leave it empty when the picture is only decoration.

### Video on slides

Any slide except the leaderboard can have a video (**Video** in the slide editor):

* **Upload** an MP4 or WebM file (up to \`media.video.max_bytes\`, 50 MB by default). Plenum stores it as is and does not convert it, so use a format browsers play, such as H.264/AAC MP4. Add **captions** as a WebVTT (\`.vtt\`) file and give their language code (\`en\`, \`sv\`, …).
* Or **paste an address** from YouTube, Vimeo or a PeerTube instance. Embeds are **off until an administrator enables** each provider (see [CONFIG](CONFIG.md#video)); the editor says when a provider is not enabled. YouTube videos use the privacy-enhanced \`youtube-nocookie.com\` player, Vimeo the "do not track" player.
* Give the video a **title**: it names the player for screen-reader users.

On the big screen the video sits next to the question (or fills a content slide). The presenter starts it with **Play video**, and **Pause video** / **Restart** keep every open big screen in step; screens follow the server clock and correct drift of more than two seconds. Nothing ever plays on its own. If the screen's browser refuses sound before anyone has clicked the page, the video plays muted with a **Turn sound on** button.

Phones do **not** get the video unless you tick **Also offer the video on phones**. Even then a phone downloads nothing until the participant presses play (\`preload="none"\`), and an embed is loaded only after the participant taps *Load video from …*, which says it connects to that provider.

### Sound

A presentation can play sound on the big screen, on participants' phones, or both. Sound always goes with something people can see (a new slide, the countdown, the reveal); it never carries information on its own.

**What can play**

* **The sound library:** **Browse the sound library** next to every sound opens 52 sound effects and 15 music loops in tabs, like the picture library: **Sound effects**, **Music** and **Organisation** (the left and right arrow keys move between the tabs). Sound effects are sorted into crowd, quiz, musical, game, transition, office, nature and breaks; music into relaxed, quiz, energetic, themed and breaks. **Breaks** has sounds for a pause: a break chime, a "back from the break" figure, a singing bowl, a kitchen timer and a kettle, and two loops to play during the break (a light bossa and a calm drone). Pick a category or search (in your language or in English), press the play button to hear a sound (pressing it again stops it, and only one sound plays at a time) and **Use** to choose it. The list shows each sound's length and whether it repeats seamlessly (all music, and ambiences such as rain and waves). The browser synthesises every library sound itself, so there are no audio files to license or download; they all have a similar loudness.
* **Your organisation's sounds:** the **Organisation** tab of the library lists audio that colleagues shared. If you may publish templates to the organisation, **Share with my organisation** under one of your uploaded sounds adds it with a title, as an effect or as music. The person who shared a sound, and template managers, can remove it from the list (the upload itself stays). Deleting the upload removes it from the list as well.
* **Older built-in effects** (chime, success, fail, countdown tick, drumroll, applause, whoosh, gong and pop) in existing presentations keep playing; the event sounds below use them unless you choose others.
* **Your own audio:** **Upload audio** accepts MP3, M4A/AAC, Ogg (Opus or Vorbis) and WAV files up to \`media.audio.max_bytes\` (20 MB) and \`media.audio.max_seconds\` (30 minutes) by default (see [CONFIG](CONFIG.md#audio)). Plenum checks the file's content, not its name, and stores it as is. **My audio files** offers your earlier uploads. Audio from other websites cannot be used.

**Where sounds are set**

* **Settings → This slide → Sound** (press **Override for this slide** first): a **Sound when the slide opens** (once) and a **Soundtrack for this slide**, which replaces the background track while the slide is shown. Each has **Plays on** (*Big screen*, *Phones*, *Big screen and phones*) and a **Volume**; soundtracks can **repeat** and **fade in/out** (0–10 seconds). With a background track, **No background track on this slide** makes the slide silent.
* **Settings → Sound:** a **Background track** that continues across slide changes (unless a slide has its own soundtrack or silence), and **Sounds for live events**, each off or on per target: countdown ticks in the last five seconds of a quiz or a slide [countdown](#countdown), time up, the correct answer revealed (phones play a different sound for a right and a wrong answer), the leaderboard, a new Q&A question (presenter console only), the phone's own answer received (a subtle pop, phones only) and reactions (big screen only, at most one sound every 1.5 seconds). The **Sound** column chooses another library effect for an event, with a preview, and the search button next to it opens the sound library for that event (organisation sounds included); on phones a chosen sound for the reveal replaces only the sound for a right answer, so wrong answers still sound different.
* **Start** (slide sounds): the opening sound and the soundtrack can start later than the slide: *[12] s after the slide opens*, *[3] s before the countdown reaches zero* (slides with a [countdown](#countdown) and quiz questions) or *[2] s after the answer is revealed* (quiz questions, number guesses and sliders with a correct value). Offsets go up to 600 seconds in 0.1-second steps; only the countdown's end can have a sound before it, because it is the only moment known in advance. Until a soundtrack starts, the slide plays the background track (unless silenced). In **Settings → Sound** the **Start** column moves the *Time up* sound (before or after the countdown reaches zero, for example 3 seconds before so a sting ends on zero), the *Correct answer revealed* sound and the *Leaderboard reveal* sound (after).
  * The big screen and the phones start these sounds together: the times are counted on Plenum's server clock, like the countdown. Pausing the countdown cancels a sound that is waiting for its end, resuming or adding time moves it, and resetting the countdown, restarting a quiz or leaving the slide starts over. A sound that already started keeps playing. Phones only know a countdown they show: with the countdown **Shown on** *Big screen only*, sounds tied to its end play on the big screen but not on phones.
  * A device that joins after a start time (a phone that joins late, a big screen that is reloaded) does not play a short sound late; a soundtrack starts at the point the others have reached. Clock times of day are not offered: a presentation does not run at a fixed time.
* Give uploaded sounds a **title**, and a **transcript** when they contain speech: it is shown next to the sound controls on phones, the big screen and the presenter console.

Nothing plays in the editor unless you press **Preview**.

**While presenting**

* **Big screen:** sound plays unless the browser blocks audio until someone clicks the page; then a **This presentation has sound** overlay asks for one click (**Enable sound**, or **Continue without sound**). The sound controls (mute, volume, transcript) appear with the mouse, next to the full-screen button. Volume is independent of the computer's volume.
* **Presenter console → Sound:** **Mute the big screen** silences every open big screen; **Mute phones** tells phones to stop playing. Neither changes what is shown. The console itself only plays the new-question sound, with its own mute and volume.
* **Phones** stay silent until the participant taps **Turn on sound** (the tap also satisfies the phone's autoplay rules); they can mute, change the volume or **Turn sound off** at any time, and see when the presenter muted phones. The choice is remembered on the device.
* Muting stops soundtracks (WCAG 1.4.2): every sound longer than three seconds can be stopped and its volume set on the device that plays it.
* Rehearsal runs play the same sounds. Embed links are silent unless **Play sound in the embed** is ticked in the embed dialog, which adds \`?sound=1\` to the link and \`allow="autoplay"\` to the HTML snippet.

### Visual effects

A slide can have one visual effect. Plenum draws them itself behind the slide content, so the text stays readable and nothing can be clicked by mistake. The editor groups them:

* **Celebration:** confetti, fireworks, rising hearts, balloons, streamers, sparkles and an **emoji rain** with the slide's reaction emoji (or the presentation's).
* **Weather:** rain, snow, a **thunderstorm** (rain under a darker sky with soft lightning at most once a second), drifting fog and sunshine rays.
* **Nature:** falling leaves, cherry blossom petals, bubbles and a lava glow along the bottom.
* **Light:** searching spotlights, spotlights sweeping from the corners, northern lights, soft bokeh lights and a **drumroll**: the edges darken slowly and a faint ring pulses as suspense builds, without any shaking. Choose it *once when the slide opens* with a length, and show the results when it ends.
* **Motion:** an **earthquake** (the slide shakes briefly), **zoom in**, **zoom out** and a **slide-in reveal** of the content.
* **Title:** a **typewriter** that types out the title and a **beating title** that pulses gently like a heartbeat. Screen readers always get the whole title.

**Slide editor → Visual effect:**

* **Effect:** a tile with a small picture for each effect, or *None*. The tiles are one group of choices: Tab moves into it and the arrow keys move between the effects.
* **Colours** (for effects drawn in colour): the effect's own colours (autumn leaves, pink petals, red hearts, green northern lights; the theme's chart colours for the others), the **theme colours**, the **presentation colours** (its primary and accent colour), **warm** or **cool**.
* **Wind** (rain, snow, leaves, petals and fog): calm, or blowing to the left or to the right.
* **When it plays:** *once when the slide opens*, *continuously while the slide is shown*, *when the results are shown or the answer is revealed*, or *when voting closes* (you lock the slide, the [countdown](#countdown) reaches zero or the quiz time is over). The last two are offered on questions only. Results that are visible from the start are not "shown" again, so for them choose *when voting closes*. An earthquake cannot repeat.
* **Intensity:** *low*, *medium* or *high* (how much falls, how far the slide shakes or zooms), and a **length in seconds** for a one-off effect (empty: the effect's own length; at most 20 seconds, an earthquake at most 3).
* **Also show on participants' phones** (off by default; presenter pace). Shakes, zooms, the reveal and the title effects only change the big screen, never a phone. The typewriter and the reveal cannot repeat.
* **Play preview** shows the effect on a small slide in the presentation's theme; nothing moves until you press it.

**Settings → Start live sessions with visual effects turned off** makes effects opt-in for each session. While presenting, **Presenter console → Big screen → Effects off** stops and starts the effects on every big screen and phone. **Play effect now** under it plays the slide's own effect, or any effect you pick from the list, once right away, for example to celebrate a winner. Phones play it only when the slide's effect is set to show on phones. A play replaces an effect that is running (a repeating one comes back afterwards); you can play one every 1.5 seconds, and none while effects are off. Embedded big screens and the console's slide preview show no effects.

Effects respect the people watching: with *reduce motion* turned on in the device settings a particle effect is a still picture (a storm without any flash) and shakes, zooms, reveals and title effects are not shown at all (on the big screen this follows the computer that shows it); nothing flashes more than three times a second; the shake moves the slide a few pixels for at most three seconds; and effects pause while the browser tab is hidden and stop when the slide changes. The particles are capped, so effects run on modest laptops and phones.

---

## Charts on content slides

Content slides can show **your own numbers** as a chart – a sales trend, a budget split, a KPI – between the audience questions. In the editor, select a content slide and choose **Chart → Add chart**, then pick a type. The chart starts with sample data so you immediately see it in the preview; replace it with yours.

| Type | Best for | Data used |
|---|---|---|
| Columns / Bars | Comparing a few categories | first series |
| Grouped | Comparing series side by side per category | all series |
| Stacked / Stacked bars | Parts of a total per category (negatives stack downwards) | all series |
| Line | Trends over time (axis does not have to start at zero) | all series |
| Area / Stacked area | Volume over time | all series |
| Pie / Donut | Shares of one whole (values must be ≥ 0) | first series |
| Scatter | Relation between two measures; each row is a point | first series = X, the others = Y |
| Radar | Profiles across 3 or more dimensions | all series |
| Funnel | Conversion steps; shows each step's share of the first | first series |
| KPI gauge | One big number; with a *target* it gets a progress ring | first value |
| Waterfall | How a start value changes step by step; a total bar is added | first series (first value = start) |
| Grouped bars | Series side by side per category, with long category names | all series |
| 100 % bars | Each category's mix: every bar is split into the series' shares of its total (values must be ≥ 0) | all series |
| Lollipop | Many categories with less ink than columns | first series |
| Dumbbell | Before and after per category; the right-hand column shows "before → after" | first series = before, second = after |
| Bubble | Three measures at once; each row is a bubble whose area shows the size | first = X, second = Y, third = size (≥ 0) |
| Heat map | A grid of rows × series (weekday × time of day); darker means higher, values are written in the cells | all series |
| Treemap | Shares of one whole as tiles, for more parts than a pie can show (values must be ≥ 0) | first series |
| Histogram | How raw observations are distributed: enter one observation per row; they are counted in bins (one per whole number when there are at most 21, otherwise ten equal bins) | first series |
| Box plot | Comparing the spread of groups: each series is a group of raw observations (one per row); each gets a box from the lower to the upper quartile, a median line, a mean dot and whiskers to the lowest and highest value | all series |
| Table | The exact numbers | all series |

**Editing data.** The grid works like a small spreadsheet: rows are labels (categories, months, slices, funnel steps), columns are series. *Enter* moves down and adds a row at the end; *Add row* / *Add series* grow the table (up to 50 rows and 8 series). Set a *unit* (\`%\`, \`kr\`, \`$\`, \`MSEK\`…) to show it with every value, fix the axis with *Axis from / to*, and hide value labels or the legend when a slide gets crowded.

**Pasting from Excel, Numbers or Google Sheets.** Copy a block of cells and paste it into any grid cell (or into *Paste from Excel or Google Sheets*). The first column becomes the labels and, if the first row is text, it becomes the series names. Tab, comma and semicolon separated text and "quoted" cells are understood. *Copy data* puts the table on the clipboard as tab-separated text for the way back.

Numbers are read with this rule, so both Nordic and English spreadsheets work:

* spaces (also no-break and thin spaces), \`'\` and \`_\` group digits and are ignored: \`1 234,5\` → 1234.5;
* a trailing \`%\`, a currency sign (\`$ € £ ¥\`, \`kr\`) and accounting brackets \`(120)\` → −120 are understood;
* if both \`.\` and \`,\` occur, the **last** one is the decimal separator: \`1,234.5\` and \`1.234,5\` → 1234.5;
* a single \`,\` is a **decimal comma** (\`1,5\`, \`0,125\`, \`12,50\`) – except when exactly three digits follow a 1–3 digit integer part, which is read as a thousands separator: \`1,500\` → 1500;
* several \`,\` or several \`.\` are thousands separators: \`1,234,567\`, \`1.234.567\`;
* a single \`.\` is always a decimal point: \`1.500\` → 1.5.

Cells that are empty or not numbers become 0.

**On the big screen** charts are drawn as SVG in the theme's chart colours and font, with large labels, nice round axis ticks and short animations (none when the viewer prefers reduced motion). Participants see the same chart on their phones. Every chart carries a hidden data table for screen readers; lines and legends use different marker shapes, slices are labelled with percentages, and colours beyond the sixth series are hatched so colour is never the only cue. Heat-map cells and treemap tiles carry their values as text, dumbbells use two marker shapes, and histograms and box plots also get a hidden table of their bins or figures (n, minimum, quartiles, median, maximum, mean).

**In exports** (PDF, PowerPoint, Word, RTF) single-series charts such as lollipops and treemaps are drawn as bars, histograms as columns of their bins and box plots as box plots with a table of their figures; the other types are exported as a table of the numbers. Markdown, YAML and JSON keep every type unchanged (\`data_chart.type\`).

---

## Quiz

* Entering a quiz slide starts the timer on the server. Phones show the same countdown, corrected for clock skew.
* **Scoring:** a correct answer earns between 100 % (instant) and 50 % (at the deadline) of the slide's points. A wrong answer earns 0. Each participant can answer once. Partly correct answers (below) earn the same share of the speed-weighted points: *points × credit × (1 − 0.5 × time used / time limit)*.
* **Reveal:** results are revealed automatically when time is up. You can also reveal early (\`reveal\`) or restart the timer. Until the reveal, nothing on the phones or the big screen gives the answer away (correct options, accepted answers, the correct order, pairs, groups, numbers and explanations are all held back by the server).
* **Explanation:** every quiz question can have an optional **Explanation** (\`explanation\`, up to 1000 characters). It appears on the big screen and the phones after the reveal, and in the Excel, CSV, PDF and PowerPoint exports.
* **Leaderboard:** add a *Leaderboard* slide. Enable *nicknames* so participants can pick a name. Otherwise they get friendly pseudonyms such as "Brave Otter".

### Quiz types

Choose the **Quiz type** (\`quiz_kind\`) in the editor. Every type uses the same timer, reveal, speed bonus, teams and leaderboard.

| Type | \`quiz_kind\` | Participant does | Correct when | Partial credit |
|---|---|---|---|---|
| **Multiple choice** | *(empty)* | Picks one of 2–8 options | The option is marked correct | – |
| **True or false** | \`true_false\` | Picks *True* or *False* (labels in the presentation's language) | It matches \`correct\` (\`true\` or \`false\`) | – |
| **Type the answer** | \`type_answer\` | Types a short answer | It matches one of up to 20 \`accepted\` answers, ignoring case, accents (é = e, ø = o, æ = ae), punctuation and extra spaces. With \`fuzzy\` on, small typos count too: one wrong letter from four letters, two from eight | – |
| **Correct order** | \`order\` | Moves 2–10 items up and down (buttons; every move is announced to screen readers). Phones get the items shuffled | All items are in the order of the editor | With \`partial_credit\`: the share of items in the right place |
| **Closest number** | \`number\` | Types a number or uses a slider | It is within \`tolerance\` of \`correct_value\` (default: exactly) | Always: full points within the tolerance, then linearly fewer down to 0 at a quarter of the range further away |
| **Matching pairs** | \`match\` | Chooses the partner of each of 2–8 items from a radio group (keyboard, screen reader and touch); a partner used twice moves to the newer choice | Every pair is right | With \`partial_credit\`: the share of right pairs |
| **Sort into groups** | \`categorize\` | Puts each of 2–20 items into one of 2–6 groups | Every item is in its group | Always, per item |
| **Graded free text** | \`graded\` | Writes a longer answer (up to \`max_length\`, default 500 characters) | You grade it (below) | You choose the points |
| **Pin on the image** | \`pin\` | Places one pin on the slide's image by tapping, or with **Add pin** and the arrow keys (Shift for bigger steps); the position is announced (for example *Pin at 20% from the left, 15% from the top (top left)*) and **Send my pin** sends it | The pin lies inside any of the 1–10 correct \`areas\` (circles or rectangles; a pin on the edge counts) | With \`partial_credit\`: full points at the edge of the nearest area, then linearly fewer down to 0 a quarter of the image away |

Phones never see which partner belongs to which item in a matching quiz (the partners have random ids for each session) or the correct order before the reveal.

**Pin on the image.** Upload the image under *Image to pin on* and describe it in the required alt text (up to 300 characters): phones and the big screen read it out. Then add circles or rectangles with **Add circle** and **Add rectangle** and place them three ways: drag an area (or its corner handle) on the image; focus it and use the arrow keys to move it, Ctrl or Alt with an arrow (or + and −) to resize it and Delete to remove it, with Shift for bigger steps; or type its position and size in percent of the image in the fields below. Circles stay round on the image. While the question runs, phones and the big screen show only the image: the server sends the areas and the pins after the reveal. Then the big screen shows the areas (numbered, dashed) and every pin as a round tick (inside an area), a diamond (close, with partial credit) or a square cross (outside), so the verdicts differ in shape and symbol, not only colour, with the counts in a legend and in a table for screen readers. Reports draw the pins with the area counts; exports list each pin as \`x 42 %, y 17 %\` and the areas as text.

**Grading free-text answers.** Answers that match one of the optional \`accepted\` answers (same matching as *Type the answer*, including \`fuzzy\`) are graded *correct* automatically and earn the speed bonus. All other answers wait in the presenter console's **Grading** tab, newest first, without names. For each answer choose **Correct** (the slide's points), **Partly** (1 to points − 1) or **Incorrect** (0), add an optional comment and save; you can change a grade at any time, also after moving on. Manual grades do not include a speed bonus. The leaderboard, team scores, the results page and the exports update as you grade. After the reveal each participant sees their verdict, points and your comment on the phone. Graded answers never appear on the big screen. Every grade is written to the audit log.

### Avatars for quiz players

Turn on **Ask for an avatar (quiz)** under *Settings*. When people join, the phone asks for an avatar from the [picture library](#picture-library)'s avatars (people, animals, characters and patterns) together with the nickname. The avatars are a grid of choices: tap one, or use the arrow keys, Home/End and Page Up/Down; each has a name in the audience language and the chosen one is announced. **Cancel** skips it, and the player gets an avatar picked at random from their id. The avatar shows next to the name on the leaderboard and the podium, on the end screen's top three and in the list of puzzle finishers. It works with team play too.

### Team play

Turn on **Play quizzes in teams** under *Settings* (shown when the deck has a quiz slide).

* **Teams:** 2–12 teams, each with a name and a colour. New teams get distinct default colours with at least 3:1 contrast.
* **Team choice:**
  * *Participants pick a team when they join* (default): phones show a team picker. Participants can switch until the quiz starts.
  * *Assign automatically*: everyone is put in the smallest team when they join (the first team in your list on a tie).
  * Anyone who answers a quiz question without a team is balanced into the smallest team, so every point counts for a team.
* **Teams lock when the quiz starts:** as soon as a quiz question is open in a running session, or any quiz question has answers. *Reset all* (on a slide that is not a quiz) unlocks them for a new game.
* **Team score:** the *average* of the members' points (default, so a big team does not win on size alone) or the *sum*. Every member counts, including those who scored 0. Empty teams score 0. Teams with the same score share a rank.
* **Leaderboard:** with team play on, the leaderboard slide shows the team standings with animated bars next to the individual podium. Phones show the participant's team at the top and highlight it on the leaderboard.
* Removing a team in the editor removes its members from team scoring. Turning team play off hides all team data.

![The leaderboard on the big screen with team play: on the left the team standings, Otters first with 1,984 points, Herons second with 990 and Foxes third with 619, each with 8 members and a coloured bar; on the right the individual podium and the next places with pseudonyms such as Brave Otter and Quiet Lynx.](screenshots/usage/screen-team-leaderboard.png)

*The leaderboard with team play: team standings next to the individual podium.*

### Quiz generator

**Quiz generator** on the dashboard (the last tile under *New*) builds a whole quiz in four steps; **Generate quiz** in the editor's toolbar uses the same steps and adds the questions after the selected slide, as one undo step. The steps are listed at the top of the dialog, the current one is announced, and the heading of each step gets the focus.

1. **Source.** Where the questions come from:
   * **Question bank and catalogue:** questions from the built-in question bank, your organisation's [catalogue](#content-catalogue) (question items and the questions inside quiz sets that you may use) and starter content. The bank is always available, even when the starter content is not installed; a question that is both in the bank and in the catalogue is offered once.
   * **Your own text:** paste questions as text or CSV.
   * **Ask the AI** (only when [AI](#ai-assistant-optional) is on): the configured AI provider drafts questions about a topic or a text you paste. The option is shown but disabled, with the reason, when AI is switched off on the server or when the presentation has *AI* turned off under *Settings* (\`ai_opt_out\`).

   On the dashboard you also choose the **language** of the questions; in the editor the presentation's language is used.
2. **Questions.**
   * *Question bank:* tick up to 10 **topics** (none means all), set the **number of questions** (1–50), a **difficulty** range (1–5; questions without a difficulty are only used with the full range), optional **tags** (all must match), the **quiz types** to use and **Mix the topics**. Without mixing, the questions come grouped by topic. Either way the topics take turns, so each chosen topic gets about the same number of questions, and no question appears twice.
   * *Your own text:* the format is shown next to the text box with an example (**Use the example** copies it into the box). While you type, the dialog counts the questions it understands and lists each problem with its line number, for example *Line 5: mark at least one answer as correct.*

     \`\`\`text
     Q: What is the capital of Norway?
     * Oslo
     - Bergen
     > Oslo has been the capital since 1814.

     Q: Name the largest planet.
     = Jupiter

     Q: Put these in order, smallest first.
     1. Mouse
     2. Cat
     3. Horse

     Which ocean is the largest? | Pacific | Atlantic | Indian
     Capital of Finland | Helsinki
     \`\`\`

     A question starts with \`Q:\` (also \`F:\`, \`S:\` or \`K:\`). \`*\` (or \`+\`) marks a correct option and \`-\` a wrong one; two options *True* and *False* make a true-or-false question. \`=\` lines are accepted answers for a *Type the answer* question, numbered lines (\`1.\` or \`1)\`) are items in the correct order, \`>\` adds an explanation and \`#\` starts a comment. A blank line ends a question. One line \`question | right answer | wrong | wrong\` is a multiple-choice question with the first answer correct; \`question | answer\` is a type-the-answer question; write \`\\|\` for a pipe inside the text. **CSV** uses the same columns as the [CSV question import](#csv-columns), with the same per-row errors.
   * *Ask the AI:* a **topic** (up to 200 characters) and/or a **text** to base the questions on (with a text, the questions only ask about what it says), the **number of questions** (1–50, default 10), the **difficulty** (mixed or 1–5) and the **quiz types** (multiple choice, true or false, type the answer, correct order). The topic and text are sent to the provider after e-mail addresses, phone and identity numbers are masked, with the same limits, per-user rate limit and audit as the other AI features. The server checks every suggestion strictly and leaves out any that does not pass: an unknown type or fields of another type, 2–6 options with exactly one correct, 1–5 accepted answers, 3–6 items to order, no repeated options, no question longer than 200 characters (options 120, explanations 400) and no HTML. The preview says how many were left out; if none passed, or the provider cannot be reached, it says why.
3. **Preview.** The questions with their type and origin (*Question bank*, *Catalogue: …*, *Line 12*). Change the wording, the options and which are correct, the accepted answers, or move and remove questions; problems such as a missing correct answer are shown at the question. With the question bank, **Swap** replaces one question by another that matches your choices and is not in the quiz, and **Generate again** draws a new set (with the AI, it asks again). AI suggestions are marked **AI generated**, keep the note *Suggested by AI — review before presenting* in their speaker notes, and the preview reminds you to check every question and answer.
4. **Finish.** The common options for every question: **time limit** (5–300 seconds; graded questions keep 60), **points** per question (10–10,000; a fast answer earns more, see [Quiz](#quiz)), a **leaderboard** after every *N* questions (0 for none), **teams** (2–12, see [Team play](#team-play)), a **title slide** (the [start screen](#start-pause-and-end-screens)) and a **final podium** (a leaderboard slide at the end). **Create quiz** opens the new presentation in the editor; **Add after this slide** inserts the questions (and leaderboards) into the open one and turns on team play only if it is not on yet.

The server checks everything again: at most 50 questions, valid quiz slides only, catalogue items only when you may use them (their use is counted, as with **From catalogue**), and the editor's rights on the presentation. Questions from the catalogue keep their link to the catalogue item. See [API](API.md#quiz-generator).

---

## Q&A and moderation

* Turn on **Q&A** in the settings. Participants can ask questions on any slide. A *Q&A* slide shows the questions on the big screen.
* Participants upvote questions. The list is sorted with unanswered questions first, then by votes. **Pin to top** on a visible question (in the console's Q&A tab, the moderator view and the co-host console) keeps it first for everyone with a *Now answering* label, until you answer, hide or unpin it.
* **Q&A moderation:** new questions wait in the presenter's queue until approved. You can mark questions *answered*, *hide* them, or delete them.
* **Text moderation:** word-cloud and open-text entries are held in the same way.

### Identical answers

When several participants send the same open text answer, quadrant note (in the same area) or reflection, the presenter console, the big screen, phones, result links and reports show it once with a count badge (**×3**; screen readers hear "3 people gave this answer"). The list is ordered by count, most given first, and then by the latest answer, newest first, so a list without repeats is still newest first.

* **What counts as the same answer:** the text after Unicode normalisation (NFC), with invisible characters removed, upper and lower case ignored (full case folding, so "Straße" and "STRASSE" match), every run of spaces and line breaks counted as one space, leading and trailing spaces ignored, and sentence marks at the end ignored (\`. ! ? … , ; :\` and their full-width forms). "Yes", "yes!" and " YES " are one answer; "café" and "cafe", "a-b" and "ab", or words in a different order are not. A reply made only of punctuation ("?") is kept as it is.
* **Who counts:** the count is the number of different participants. Someone who sends the same answer twice counts once.
* **Text shown:** the first answer of the group as it was written.
* **Moderation:** approving or hiding a grouped answer in the console acts on every identical answer in it at once (they share their status). With *Approve open answers* on, a new identical answer waits as its own group until you approve it; then it joins the visible group and the count goes up. Hiding a group hides every answer in it; an identical answer sent later appears again (pending, or visible without pre-moderation).
* **Not grouped:** word clouds (they count words already, and can also merge similar words), Q&A (merge duplicate questions by hand; votes add up), and the free text fields of forms. CSV and Excel exports still list every single answer.
* **Profanity filter:** covers English, Swedish, Norwegian, Danish and Finnish, and handles leetspeak, look-alike characters and spaced-out letters.
  * \`mask\` (the default) replaces offensive words with \`f***\`. In word clouds, offensive words are hidden entirely.
  * \`block\` asks the participant to rephrase.
  * The administrator can add or allow words in the configuration.
* **Hide a word:** hide a single word from a live word cloud with one click.

![The Audience questions panel of the presenter console on the Q&A slide: approved questions with their upvote counts and Mark answered, Hide and delete buttons, and below them questions marked Waiting for approval with an extra Approve button. Above, the big-screen preview shows an answered question greyed out.](screenshots/usage/presenter-qa-moderation.png)

*Q&A moderation in the presenter console: new questions wait for **Approve**; answered ones are greyed out on the big screen.*

### Smarter word clouds and themes

* **Merge similar words** (per word cloud slide in the editor, or live in the presenter console's *Word cloud* tab) counts "Climate", "climates" and "climte" as one word. It runs locally, without any AI service, and always gives the same result:
  * capital letters, accents (é → e, å → a, ö → o, æ → ae, ø → o), hyphens and apostrophes are ignored; emoji are kept;
  * a few plural endings are removed in the presentation's language, only from words of four or more letters and always leaving three: English *-s, -es, -ies*; Swedish *-ar, -or, -er, -arna, -orna, -erna*; Norwegian *-e, -er, -ene*; Danish *-e, -er, -ene, -erne*; Finnish plural *-t*;
  * small typos are merged into a more frequent word with the same first letter: one edit from seven letters, two from eleven.
* The console lists every merge ("climate ← climates, climte"). Select a spelling to keep it separate, and select it again under *Kept separate* to undo. Hiding a merged word hides all its spellings.
* **Themes** group open-text answers by shared keywords (common words such as "the" or "och" are ignored). They appear on the results page and in the presenter console, never on the big screen or phones.

Questions are anonymous unless the participant has set a nickname and chooses to show it.

### Moderating Q&A as a team

Q&A can be run by people other than the presenter, during the event and long after it.

* **Moderator view.** Open \`/moderate/<presentation id>\` (the presenter console's *Q&A* tab links to it, and the dashboard shows a *Moderate Q&A* button to moderators). It has three tabs: *Questions*, *Follow-up list* and *Labels*. The presenter console's *Q&A* tab offers the same tools in a compact form.
* **Moderator role.** Share a presentation with the role **Can moderate Q&A and see results**. Moderators can approve, hide, answer, label, assign and merge questions, edit the follow-up list and see results. They cannot edit the presentation, change slides, start or stop the session, or share it. Accounts with the *analyst* role can only be given the viewer role.
* **Replies.** *Reply* under a question writes either a **public answer**, which participants see under the question, or a **private note**, which only moderators and presenters see. A public answer can mark the question as answered in the same step. Replies can be edited, made public or private, and deleted.
* **Labels.** Create up to 30 labels per presentation in the *Labels* tab (for example "Logistics" or "For the panel"). Each label has a colour from a fixed palette in which every colour has at least 4.5:1 text contrast. A question can carry up to 5 labels. Labels are kept when results are erased.
* **Assigning.** Under *Follow-up, assignment and labels*, assign a question to the owner or anyone the presentation is shared with who may moderate. Filter by label, assignee, status or follow-up status, or search the text.
* **Speaker view.** \`/speaker/<presentation id>\` ("My questions") lists only the questions assigned to you: a panelist can keep it open on a laptop or phone and answer in writing.
* **Merging duplicates.** Tick two or more questions, choose which one to keep and select *Merge*. The kept question's votes become the number of *different* participants who voted for any of them, so nobody is counted twice. The merged questions disappear for participants but stay listed under *Merged questions* for moderators, where *Undo merge* restores them with their own votes.
* **Opening hours.** In the editor's Q&A settings, *Questions open* and *Questions close* set a window (in your time zone) in which participants can ask and vote, even when no session is running. This is useful for collecting questions before a webinar or for answering them afterwards. Participants see "Questions open until …" in their own language and time zone. Outside the window, and when no window is set and the session is not live, asking is closed. Pre-moderation, rate limits and the profanity filter apply as usual.
* **Follow-up list.** Every question has a follow-up status: *open*, *in progress*, *answered* or *won't answer*. The *Follow-up list* tab shows each question with its owner, status and published answer, and exports it as CSV or Excel. The PDF report has a *Follow-up* section. With **Show the follow-up list to participants after the event**, participants see the statuses and public answers once the session has ended.

Participants never receive pending or hidden questions, private notes, labels, assignees or merged originals; the server leaves them out of every participant and big-screen frame.

\`\`\`mermaid
flowchart LR
    A[Participant asks] --> B{Pre-moderation on?}
    B -- yes --> C[Pending queue]
    B -- no --> D[Visible]
    C -- approve --> D
    C -- hide --> H[Hidden]
    D -- duplicate --> M[Merge into another question]
    M -- undo --> D
    D --> L[Label and assign]
    L --> R{Reply}
    R -- private note --> L
    R -- public answer --> P[Answered: participants see the answer]
    L -- set follow-up --> F[Follow-up list: open, in progress, answered, won't answer]
    P --> F
    F --> X[CSV, Excel and PDF report]
    F -- published after the event --> Z[Participants see statuses and answers]
\`\`\`

A typical workflow:

1. Before the event, set opening hours and share the presentation with your moderators as *Can moderate Q&A and see results*.
2. Moderators open the moderator view, approve or hide incoming questions, merge duplicates and label them.
3. They assign questions to speakers, who follow them in the speaker view.
4. During the session, mark questions answered as they are discussed. Questions you cannot reach get a private note or an *in progress* status.
5. After the event, answer the rest in writing, set their follow-up status, export the list or the PDF report and, if you like, publish the list to participants.

---

## Self-paced surveys (audience pace)

Set **pace: audience** in the presentation settings. Participants can then answer all questions (except quizzes) in their own order and at their own time, which works well for course evaluations. Start the presentation, share the link, and stop it when the survey closes. See \`examples/presentations/training-evaluation.yaml\`.

Each phone holds only the questions the participant has reached and the next two (along every path skip logic can take from there), not the whole survey: moving on is instant and works for a short while without network, and later questions are not visible in advance. Past those, a phone that is offline says *The next question loads when you are back online*; answers already given wait on the phone and are sent when the connection is back.

### Skip logic (branching)

Self-paced surveys can send participants down different paths. In the editor, the **Skip logic** box under each question reads as a sentence: *If the answer is "Product" go to slide 5*, *Else if … go to …*, *Otherwise go to the next question*.

* **Conditions:**
  * *multiple choice*, *image choice* and *yes/no*: an option is chosen;
  * *scale*: a statement is rated at least / at most a value;
  * *number*, *slider* and *NPS*: the answer is in a range (for NPS, for example 0–6 for detractors);
  * *form*: a field has a value (an option, a number range, checked or not, or a text that matches, ignoring case).
* Rules are checked **top to bottom**; the first that matches decides. When none matches (or the question was skipped) the *otherwise* target applies. Every other self-paced question type can have an *after this question, go to* target.
* **Targets** are a later question or *the end of the survey*. Jumps can only go **forward**, so no path can loop; participants can still go back to earlier questions on their path and change answers, which may change the path.
* **The server decides.** Each participant's path is computed on the server from their own answers. Answers to questions that are not on their path are refused, so required paths cannot be bypassed. The phone runs the same logic so it keeps working offline.
* **Flow overview:** *Settings → Pace* shows the whole flow as a list, with a warning on questions no answer leads to.
* Deleting or moving a question, option or form field removes the rules that no longer fit, and the editor says how many. The server refuses rules with unknown or backward targets.
* Skip logic is ignored when the presenter controls the pace.
* Skip logic and **Shuffle the question order for each participant** exclude each other (see [Random questions and shuffling](#random-questions-and-shuffling)).

For example, the open-day survey in the screenshots below sends parents to their own question, people who are just looking around straight to the rating, and everyone else to the course ranking first. Only visitors who rate their visit 2 or lower are asked what to improve.

\`\`\`mermaid
flowchart TD
  accTitle: Skip logic example
  accDescr: Question 1 asks why the visitor came. Parents go to question 3, people just looking go to question 4, everyone else goes to question 2 and then 4. A rating of 2 or lower in question 4 leads to question 5; otherwise the survey ends.
  Q1["1. What brings you to the open day?"]
  Q1 -- "I want to study here (otherwise)" --> Q2["2. Which courses interest you most?"]
  Q1 -- "I am a parent or guardian" --> Q3["3. What would you like to know as a parent?"]
  Q1 -- "Just looking around" --> Q4["4. How was your visit?"]
  Q2 -- "then" --> Q4
  Q3 -- "next question" --> Q4
  Q4 -- "Overall at most 2" --> Q5["5. What should we improve?"]
  Q4 -- "otherwise" --> DONE(["End of the survey"])
  Q5 --> DONE
\`\`\`

![The Skip logic box under the first question of the open-day survey: If the answer is I am a parent or guardian, go to slide 3; Else if the answer is Just looking around, go to slide 4; each with a plain-language summary, an Add rule button and Otherwise go to slide 2.](screenshots/usage/editor-skip-logic.png)

*Skip logic reads as a sentence: *If the answer is … go to …*.*

![Settings with Audience answers at own pace (survey) selected and the Survey flow list: every question with its rules, for example question 1 with its two rules and Otherwise: slide 2, question 2 Then: slide 4, and question 4 If Overall is at most 2: slide 5, otherwise the end of the survey.](screenshots/usage/editor-flow-overview.png)

*The flow overview under *Settings → Pace* lists every path through the survey.*

In YAML, give slides an \`id\` and refer to it:

\`\`\`yaml
- id: role
  type: multiple_choice
  title: What is your role?
  options: [{id: dev, label: Developer}, {id: pm, label: Product}]
  branching:
    rules:
      - {option: pm, goto: "@end"}       # "@end" ends the survey
    otherwise: rate                       # default: the next question
- id: rate
  type: scale
  title: How do you rate the course?
  options: [{id: overall, label: Overall}]
  branching:
    rules:
      - {option: overall, min: 4, goto: thanks}
\`\`\`

---

## Results and export

* The **results page** shows every slide's results, the charts of content slides, and the full Q&A list. Choose an earlier [session](#sessions) to see, download or report its results instead.
* **Export CSV** has a UTF-8 byte order mark, so Excel shows å, ä, ö, æ and ø correctly.
* **Export Excel (XLSX)** contains four sheets: Summary, Responses, Text answers and Q&A. Participants appear only as pseudonyms such as \`P-1a2b3c4d\`.
* **PDF report**, **PowerPoint** and **Markdown** give a ready-to-share summary: a title page with the date, participant count, theme colours and logo, then a page per slide with a chart of its results (bars, histograms, the word cloud, open-text themes and answers, matrix and pin plots, form summaries, data charts), and the top Q&A questions. Reports contain no participant identities, e-mail answers or Q&A names, and leave out hidden and pending answers. The PDF prints Nordic characters correctly but shows emoji as \`?\`; PowerPoint and Markdown keep them. See [API](API.md#results--export) for limits.
* **New question and quiz types:** the Summary shows the NPS and its split, the answers per blank, how often each item went into each group, and for quizzes the correct answer, the number of correct and partly correct answers and the explanation. Graded free-text quizzes add a *Grading* sheet (pseudonym, answer, grade, points, comment); the Responses sheet shows each graded answer's grade. Reports show the same per slide, with clouds per blank in the chosen word direction.
* **Paths and teams:** self-paced surveys with skip logic add a *Paths* sheet (the slide numbers each participant visited). Team play adds *Teams* (rank, members, total, average and score per team) and *Team members* (team and points per participant). Participants are pseudonyms here too.
* **Export Excel (XLSX)** contains four sheets: Summary, Responses, Text answers and Q&A, plus one sheet per form slide and one sheet per content slide with a chart (\`Chart 3\` holds the data table of slide 3). The CSV export has the same sections. Participants appear only as pseudonyms such as \`P-1a2b3c4d\`.
* **Erase results** permanently deletes all participant data of a presentation.
* The presentation itself (not its results) can be downloaded from the editor's settings as YAML, JSON or [Markdown](#markdown), and imported again with **Import file**. **More formats** there gives the slides' content (titles, text, options with the correct answers, data charts and speaker notes) as PDF, PowerPoint, Word, RTF, SVG or JPG; these cannot be imported again.
* Participant data is also deleted automatically after \`privacy.retention_days\` (default 180).
* **Data retention** on the results page sets how long this presentation's results are kept: the organisation default, a number of days, or until the presentation is deleted. Your administrator decides whether you may change it and within which range (\`compliance.retention\`). A presentation under legal hold shows that nothing is deleted.

![The results page Results: Spring planning day with 24 participants: buttons PDF report, PowerPoint, Markdown, Download CSV, Download Excel, More formats and Analytics over time; a Conversation to recap slides card; the bar chart of the first question; and the word cloud One word for this term with focus, growth, fika, balance and teamwork largest.](screenshots/usage/results.png)

*The results page with exports, a chart per question and the word cloud.*

### Spread of the answers

A bar or a mean says what most people answered; **Show spread** adds how much they agreed. It is off by default.

* **Where:** in the presenter console under the current slide (**Show spread**, remembered in this browser; the audience does not see it), on the results page (the **Show spread** box, which also adds the spread to every download) and in an analytics comparison (each group side by side). The big screen shows it only when you also press **Spread on the big screen** in the console; press it again to hide it.
* **Numbers, scales, sliders, NPS, rankings, points and two-axis positioning:** for each statement, option, ranked item or axis the table lists *n* (how many answered), the lowest and highest answer, the lower quartile (Q1), the median, the upper quartile (Q3), the mean and the standard deviation (SD). The chart is a box plot: the box is the middle half of the answers, the thick line the median, the ring the mean and the whiskers reach from the lowest to the highest answer; the small bars above show how many gave each value, with the number over each bar, and the table's last column lists the same counts (*Answers per value*, "1: 3 · 2: 5 · 4: 1"; values nobody gave are left out). For rankings the values are positions, so 1 is the top. Scales and NPS also show the **consensus**: 1 when everyone gave the same value, 0 when the answers are split between both ends.
* **Choices (multiple choice, yes/no, image choice, choice and true/false quizzes):** the bar chart already is the distribution, so the spread adds each option's share with its **95 % confidence interval** (how sure you can be of the share with this many answers), how many chose the option (under the interval, and in the table's *Count* column) and, for single-choice questions, the **agreement**: 1 when everyone chose the same option, 0 when the answers are spread evenly over all options.
* Other question types (open text, word clouds, forms, puzzles, other quiz variants) have no spread.
* **Small groups:** with fewer answers than the minimum group size (5 unless your administrator or the presentation's *Break down* setting raised it; analytics use \`privacy.min_group_size\`) the spread is not shown, and neither is the spread of a single item that fewer people answered, so a minimum and maximum never give away one person's answer.
* Every chart has a table with the same figures, read by screen readers on the big screen and shown in the console, the results page and the downloads (PDF, PowerPoint, Word, RTF, Markdown, SVG and JPG add a *Spread of the answers* chart and table per question; CSV and Excel add a *Spread* sheet).

### Export formats

Every download offers a document and a picture version next to its original formats, under **More formats**. All of them are drawn from the same report pages, so a chart, word cloud, quiz leaderboard or Q&A list looks the same in every format.

| Format | What you get |
|---|---|
| **PDF** | A4 landscape pages: a title page, then a page per slide or table (long tables continue on the next page) |
| **Word (DOCX)** | An editable A4 document: headings, tables and bullet lists; each chart and word cloud is a picture followed by its numbers as a table |
| **Rich text (RTF)** | The same as Word, for any word processor |
| **SVG** | One vector picture per slide or table page (16:9). Several pages download as a ZIP file named \`01-first-slide.svg\`, \`02-…\`; a single page downloads as the picture itself |
| **JPG** | The same pictures as SVG, 1920 × 1080 pixels |

Which formats each download has:

| Download | Original formats | Added |
|---|---|---|
| Results page | PDF, PowerPoint, Markdown, CSV, Excel | Word, RTF, SVG, JPG |
| Report builder (saved reports too) | PDF, PowerPoint, Markdown, CSV, Excel | Word, RTF, SVG, JPG |
| Break down by…, session insights, analytics comparison | CSV, Excel | PDF, Word, RTF, SVG, JPG (the tables) |
| Q&A follow-up list (moderator view) | CSV, Excel | PDF, Word, RTF, SVG, JPG |
| Admin → Usage | CSV, Excel | PDF, Word, RTF, SVG, JPG |
| Presentation (editor settings) | YAML, JSON, Markdown | PDF, PowerPoint, Word, RTF, SVG, JPG (the slides' content) |
| Content catalogue items | YAML, JSON | PDF, Word, RTF, SVG, JPG (the items' slides) |
| Participant: **Download my answers** | JSON | PDF, Word, RTF, SVG, JPG |

Not offered, on purpose: **Your data** and the admin's **Export data** (a ZIP of machine-readable JSON, as data protection law asks for), the **signed audit export** (its signature covers the exact entries; a picture or document of it could not be verified), and the integration add-in packages (they are installed, not read).

Good to know:

* Documents and pictures follow the same rules as the PDF report: no participant identities, no hidden or pending answers, and small groups are merged.
* Tables in documents show up to 2,000 rows and 12 columns per sheet; picture downloads stop after 60 pages. CSV and Excel always have everything.
* Pictures use the Helvetica/Arial family (SVG falls back to Liberation Sans or DejaVu Sans); JPG uses the built-in Go fonts, so Nordic letters always render. Emoji show as boxes in JPG and as \`?\` in PDF.
* A dark theme's charts keep their colours; Word and RTF text is printed dark on white.

### Break down by…

**Break down by…** on the results page shows how different groups answered: pick a single-choice question to split participants by (multiple choice with one answer, or yes/no, for example *Which department are you in?*) and a question to compare (for example *Which option do you prefer?*).

* **Choice questions** (multiple choice, image choice, yes/no, choice and true/false quizzes) give a table with one row per group and one column per option. Switch between **Count**, **Row %** (how each group split) and **Column %** (where each option's votes came from). A grouped bar chart shows the row percentages; the table above it lists the same figures, and the legend names the colours.
* **Scale questions** (scale, slider, number and NPS) give each group's distribution, **mean** and **median**, and the NPS per group. Pick the **statement** of a scale with several statements. Numbers and sliders with more than 11 steps are put into 10 equal ranges.
* Each participant counts once, with their **final answer** to each question. Answers are joined per participant on the server; participant ids never leave it.
* **No answer** is the group of participants who answered the compared question but not the breakdown question. Below the table you see how many answered only the breakdown question.
* By default you see the latest session; pick an earlier **session** in the list. Breakdowns are never computed across several sessions at once.
* **Download CSV** and **Download Excel** export exactly the table you see.

**Small groups are protected.** A group with fewer than 5 participants (\`privacy.breakdown_min_group_size\`; a presentation may raise it under **Settings → Minimum group size for breakdowns**, never lower it) is not shown on its own: it is merged into **Other (small groups)**, which lists the groups it contains. If *Other* would itself be smaller than the minimum, the smallest visible groups are added to it until it is large enough, so a small group can never be worked out as "the total minus the others". When fewer participants than the minimum answered at all, the whole table is hidden. The same rule applies on the big screen, in exports, in reports and in the API. See [THREATMODEL](THREATMODEL.md#breakdowns-and-differencing-attacks) for what this protects against and what it does not.

**In the presenter console**, the side panel has a compact **Break down by…** with the latest answers (press **Refresh** for new ones). Nothing appears on the big screen until you press **Show on big screen**; the screen then shows a snapshot of the table over the current slide until you press **Hide from big screen** or change slides. Showing and hiding are audited.

### Report builder

The **Report builder** on the results page puts together a report from the parts you choose:

* **Sections:** summary, results per question, breakdowns (choose up to 10 pairs), quiz and leaderboard, Q&A, open-text themes, session insights and, when AI is enabled for the presentation, AI insights (labelled as AI-generated, or as the built-in summary when the AI service is unavailable).
* **Sessions:** the current results and/or up to 10 earlier sessions; each stored session gets its own part.
* **Format:** PDF, PowerPoint, Excel, CSV or Markdown. PDF and PowerPoint use the presentation's theme colours and logo. **Add a data table after every chart** (on by default) puts the figures of each chart in a table next to it.
* **Save report** stores the choices as a named report definition on the presentation (up to 50) for anyone who may edit it; everyone who may see the results can download a saved report, which is built from the current data every time. Scheduled reports are not supported.

Reports contain only aggregates: no participant ids, pseudonyms, names or e-mail answers, and small groups are suppressed as above. Every report download is audited.

**Accessibility of the PDF:** the PDF declares its language and title and, with data tables on, has every chart's figures as text. It is **not a tagged PDF**, so screen readers get no structure. Use Markdown, Excel or PowerPoint when you need fully accessible output.

### Sharing results

**Share results** on the results page creates a read-only link to the approved, aggregate results for people **without a Plenum account**, for example a board, a parents' newsletter or the participants afterwards. It is one of three different ways to show things to others:

| | Who it is for | What they see | Account needed |
|---|---|---|---|
| **Result link** (this section) | Anyone you send the link to | Approved aggregates you choose, read-only, with a PDF download | No |
| **Embed link** (presenter console) | A web page or meeting app that frames the live big screen | Exactly what the big screen shows, while you present | No |
| **Sharing with colleagues** (Share dialog) | Named colleagues and groups | The presentation itself and all its results, with a role | Yes |

Who can create links: the owner, co-owners, editors, analysts and administrators (everyone who may read the results and is not only a viewer). Viewers and moderators cannot create or see result links.

When you create a link you choose:

* **Label:** your own name for the link, shown in the list and as nothing else to recipients.
* **Live** or **frozen snapshot.** A live link always shows the current approved aggregates (moderation you do later is reflected within a few seconds). A frozen snapshot is taken when you create the link and never changes.
* **Sessions:** the latest session (the live results), stored sessions, or several (up to 10); each gets its own part.
* **What to include:** charts of the questions, open text and word clouds (approved or visible entries only), Q&A (visible and answered questions only, with their published answers, never who asked), the **quiz leaderboard** (hidden, top places with nicknames or top places anonymised, 1–10 places; latest session only) and up to 10 **breakdowns**.
* **Expiry:** never, or after 1, 7, 30, 90 or 365 days.
* **Show the join code** (off by default) and, when your administrator has enabled embedding, **Allow embedding in other sites** (uses the same allowed sites as embed links).

The link is shown **once** after you create it (Plenum stores only a fingerprint of it), so copy it then.

**What recipients never see:** individual answers, participant ids, pseudonyms or nicknames (except on a leaderboard you chose to show with nicknames), pending, hidden or merged Q&A questions, private notes, assignees, labels, pending open text, form answers and pin positions, presentation controls, editor access, other sessions, and the join code unless you allowed it. Questions answered by fewer people than the small-group limit show "Hidden: fewer than N participants answered", as in reports.

**Revoking and the list:** the results page lists every link with who created it, when, its expiry, when it was last viewed, its view count and its status. **Revoke** stops a link immediately. Recipients of a revoked, expired or erased link see a short explanation instead of results; a link also stops working when the person who created it loses access to the results, is disabled or is deleted. Revoked and expired links stay in the list for 90 days and are then deleted.

**Erasure and retention:** a frozen snapshot is a copy of results, so it is **erased together with them**: when you erase the results, when an approved erasure runs, and when the retention period removes the answers it was built from (a legal hold on the presentation keeps it, like the answers). An erased link shows "These results were erased". Live links always show what is left.

**The recipients' page** is read-only and accessible, follows the presentation's theme and language, can be printed, and has **Download PDF** (the same report builder, restricted to the parts you chose). It is not indexed by search engines and sends no referrer. Creating, revoking and the first view of a link are recorded in the audit log.

---

## Sessions

Every time you present a presentation from the start of a new session, Plenum keeps that run's answers as a **session** (the same sessions as in [Analytics over time](#analytics-over-time)). Earlier sessions are never overwritten.

* **Run it again:** **New session** on a presentation card (shown once the presentation has been used) or in the presenter console asks for confirmation and then starts a session without any answers. Phones that are still connected stay connected. The answers of the earlier sessions stay stored; the dashboard's usage counter goes up by one. **Start new session** on the analytics page does the same.
* **The Sessions tab** at the top lists every session of the presentations whose results you may see: your own and those shared with you (viewers, moderators, editors and co-owners). Administrators and analysts can tick **All presentations in the organisation**. Each row shows the presentation, the session (its label or number, and its cohort), when it started, how long it lasted (from the first start to the last stop, pauses included), how many participants answered, how many answers they gave, and whether it is *live now*, *ended* or *not ended* (a new session that has not been started yet). Search matches titles, labels and cohorts; you can filter by status and start date and sort by newest, oldest, presentation or longest. Rehearsals and demo runs are never listed.
* **Select sessions** with the check boxes (also across pages), then:
  * **Open results** (one session): the results page of that session;
  * **Download results** (up to 20): pick a format (PDF, PowerPoint, Word, RTF, Markdown, CSV, Excel, SVG or JPG) and download each session's results as its own file;
  * **Create report** (up to 10 sessions of one presentation): the report builder on the results page, with these sessions chosen;
  * **Statistics** (one session, or two of one presentation): [Analytics over time](#analytics-over-time) comparing the session with the one before it, or the two sessions with each other.
* **On the results page,** the **Session** list shows the current (live) results or any earlier session. Everything below it, the charts, Q&A questions and every download, uses the chosen session, and the report builder starts with it. The AI summary, the recap and learning platform grades work on the current session only and are hidden while an earlier session is shown.

What belongs to a session: the answers given between its start and the start of the next session (in the latest round of each question within it), the participants who joined or answered then, and the Q&A questions asked then. Results of an earlier session are shown to the same people, with the same rules, as the current results: the retention period, legal holds and erasure apply to every session, and statistics, reports and shared result links keep hiding groups smaller than \`privacy.min_group_size\`. **Erase results** deletes all sessions.

## Analytics over time

Open **Results → Analytics over time** to see how the answers to the same presentation change between runs, for example a course given every term.

* **Sessions, rounds and cohorts.** Every run of a presentation is a **session**. The first time you start presenting, session 1 begins. Stopping and starting again continues the same session. A new session begins when you start presenting after **Reset all** (or immediately, if you reset all while presenting), or when you press **Start new session** on the analytics page, which resets the current results for the new run. Resetting a *single* question within a session starts a new **round** of that question in the same session, exactly as before. Give sessions a **label** ("Course run spring 2027") and a **cohort**; sessions with the same cohort are combined when you compare cohorts. Results from before this feature existed form session 1 of each presentation.
* **Compare** two sessions, two rounds of a session, two cohorts, or any mix. Each question shows its figures side by side with the change (B − A): choice shares, quiz correctness and mean score, scale means with their distribution, ranking scores, mean points and numbers, the top words of a word cloud, and participation. Changes are shown with an arrow and a sign, so they do not depend on colour. **Download CSV** or **Download Excel** exports the comparison together with all sessions and the trend of every figure.
* **Session insights** shows, for one session at a time, how well each question worked:
  * **response rate** (share of the session's participants who answered), **of first question** (the funnel: share of the first question's respondents still answering) and **drop-off** (percentage points lost against the previous question);
  * **median time** to answer, counted from the first answer to the question in the session (the moment a slide was shown is not stored, so this slightly understates the time);
  * for quizzes, **correct** (the share of fully correct answers, the item difficulty) and **discrimination**: the correlation, from −1 to 1, between getting the question right and the score on the other quiz questions. Low values mean the question does not separate strong from weak participants; a negative value usually means the answer key is wrong. It needs at least two quiz questions;
  * a **participation timeline** of joins and answers (its figures are also listed in a table);
  * **Q&A analytics:** the number of questions, how many were answered, waiting for moderation or hidden, upvotes per question, how many people asked and voted, and the most upvoted visible questions (without authors). The time to answer a question is not available because Plenum does not record when a question was marked answered.

  Figures for fewer than \`privacy.min_group_size\` participants are shown as "–". **Download CSV** or **Download Excel** exports the three tables.
* **Trend** plots one figure of one question (for example the share of an option, a mean, participation or the quiz score) across all sessions or cohorts as columns. The same values are listed in a table below the chart, and every control is a normal, keyboard-accessible select.
* **Privacy.** Analytics never show who answered. Sessions, rounds and cohorts with fewer than \`privacy.min_group_size\` participants (default 5) only show how many took part; their breakdowns are hidden and marked *small group*. The Markdown report adds a short trend section when there are two or more sessions.
* **Who can do what.** Everyone who may see a presentation's results (owner, viewer/editor/co-owner, analysts and admins) can open the analytics. Labels and cohorts are set by people who may edit; **Start new session** needs the right to present. **Erase results** and the retention purge also delete the session history.

How the pieces fit together: a presentation has one or more sessions (runs), each question has one or more rounds within a session, and sessions with the same cohort are combined when you compare cohorts.

\`\`\`mermaid
flowchart LR
  accTitle: Sessions, rounds and cohorts
  accDescr: A presentation has three sessions. Each session holds rounds of each question. Two sessions share the cohort Evening group and one has the cohort Day group.
  P["Presentation: course feedback"] --> S1["Session 1: Autumn 2025"]
  P --> S2["Session 2: Spring 2026"]
  P --> S3["Session 3: Autumn 2026"]
  S1 --> R1["Round 1 of each question"]
  S2 --> R2["Round 1 of each question"]
  S3 --> R3["Rounds 1 and 2: one question was reset"]
  S1 -. "cohort" .-> C1(["Evening group"])
  S3 -. "cohort" .-> C1
  S2 -. "cohort" .-> C2(["Day group"])
\`\`\`

![The page Analytics: Beekeeping for beginners: course feedback: an explanation of sessions and rounds, the privacy note about groups smaller than 5, a Sessions table with three sessions labelled Autumn 2025, Spring 2026 and Autumn 2026, their cohorts Evening group or Day group and 9, 12 and 11 participants, a Start new session button, the Cohorts summary and the start of the Compare section.](screenshots/usage/analytics-sessions.png)

*Sessions with labels and cohorts, and the start of the comparison.*

![The Trend section: selects for Question (1. Rate the course), Figure to plot (Content, mean) and Across (Sessions); a column chart rising from 3.7 in Autumn 2025 to 4 in Spring 2026 and 4.3 in Autumn 2026; and a table listing the same values with start time and participants.](screenshots/usage/analytics-trend.png)

*The trend of one figure across sessions, with the same values as a table.*

## Turning slides into questions, and conversations into slides

### Slides → questions

Upload a PowerPoint \`.pptx\` file or a Markdown/plain-text outline (\`.md\`, \`.txt\`), or paste an outline, in **Slides → questions** on the dashboard. Plenum reads each slide's title and bullet points and proposes a question for each:

| Slide looks like | Becomes |
|---|---|
| Title ends with "?" and has 2–8 bullets | Multiple choice with the bullets as options |
| Title ends with "?" and has no or too many bullets | Open text |
| 3–8 bullets | Ranking ("Rank: …") or multiple choice ("Which matters most: …?") |
| More than 8 bullets | Open text ("What are your thoughts on …?") |
| No bullets | Word cloud ("One word that comes to mind…") or a confidence scale |

You can also include the original slides as content slides, add a Q&A slide, and add a closing "How useful was this session?" rating. Generated questions are phrased in the presentation's language. You review and edit the draft before saving.

From PowerPoint files Plenum also takes:

* **Speaker notes.** They become the notes of the content slide (or of the generated question when you do not keep the original slides), and are shown in the presenter console.
* **The main picture** of each slide (the largest one). With *Keep the original slides as content slides* it is placed on the content slide and added to your media library. Pictures are checked and re-encoded first: only PNG, JPEG and GIF up to 8192 px per side and 16.7 megapixels are used, metadata such as GPS positions is removed, and vector graphics (SVG, EMF, WMF) are skipped. The preview tells you how many pictures were added and skipped.

Charts, tables, SmartArt, animations and layouts are not converted.

#### Keynote, LibreOffice Impress (ODP) and Google Slides

Plenum reads PowerPoint files only. Export to PowerPoint first; titles, bullet points, speaker notes and pictures come along:

| From | How to export |
|---|---|
| **Keynote** (Mac, iPad) | *File → Export To → PowerPoint…* and choose \`.pptx\`. On iPad: *Share → Export and Send → PowerPoint*. |
| **LibreOffice Impress** (\`.odp\`) | *File → Save As…* and choose *PowerPoint 2007–365 (.pptx)*. Or from a terminal: \`soffice --headless --convert-to pptx deck.odp\`. |
| **Google Slides** | *File → Download → Microsoft PowerPoint (.pptx)*. |
| **PDF** | Not supported: a PDF has no slide structure. Paste an outline instead. |

Keynote puts presenter notes into the PowerPoint speaker notes. Use real title placeholders in your slides (not free text boxes) so Plenum can tell titles from bullets.

Outline format:

\`\`\`markdown
# Our strategy for 2027
- Customer satisfaction
- Growth in the Nordics
- Product quality
---
# What worries you most?
\`\`\`

### Conversations → slides

* **Recap** on a presentation analyses its open-text answers and Q&A (questions with more votes weigh more) and drafts a recap deck with these slides:
  * "What we heard": recurring themes, each with a representative quote
  * "Top questions"
  * A multiple-choice follow-up: "Which theme should we prioritise?"
  * An open question: "What did we miss?"
* **From a conversation** does the same with a pasted meeting transcript. Speaker names (\`Anna: …\`) and timestamps (\`[00:12:31]\`) are ignored.

You can also upload the transcript as a text file (\`.txt\`, \`.md\`, \`.vtt\`, \`.srt\`).

All of the above runs locally on your server with deterministic heuristics. No text is sent to external AI services. The optional AI assistant below only runs when an administrator has configured it.

## AI assistant (optional)

Administrators can connect Plenum to an AI model ([CONFIG](CONFIG.md#ai)): a local model (Ollama, llama.cpp, vLLM), an EU-hosted API, or an explicitly configured commercial API. **It is off by default.** When it is on, these buttons appear; when it is off they are not shown and everything above works as before.

| Where | Button | What it does |
|---|---|---|
| Dashboard → **Slides → questions** | **Suggest with AI** | Drafts 3–12 varied questions (multiple choice, word cloud, open text, scale, ranking, quiz) from the slides, speaker notes or outline, in the chosen language. Every draft is validated like a hand-made slide; invalid ones are dropped. Each generated slide gets the speaker note "Suggested by AI — review before presenting." The optional Q&A and rating slides are added as usual. Pictures and content slides are only produced by **Suggest questions**. |
| Results page and presenter console → **AI assistant** | **Summarise answers** | Groups open-text answers, word-cloud words, free-text form answers and visible Q&A questions into up to 8 themes, each with a short summary, a count and up to 3 quotes. Quotes are checked against the actual answers: anything the model did not copy word for word is dropped. |
| Results page and presenter console → **AI assistant** | **Suggest follow-up questions** | Suggests up to 5 next questions from the results so far (vote counts, averages, words and answers), each with a one-line rationale. |
| Presenter console → **Ask follow-up** | **Suggest** | Suggests open-text and multiple choice follow-ups to the current question from its results (and the visible Q&A questions if you tick it). A suggestion only fills in the dialog; you review it and insert it yourself ([Ask a follow-up](#ask-a-follow-up)). |
| Dashboard → **Quiz generator**, editor → **Generate quiz** | **Ask the AI** | Drafts 1–50 quiz questions (multiple choice, true or false, type the answer, correct order) about a topic or a pasted text, in the quiz language. Every suggestion is checked strictly and the rest left out; you review and edit them in the preview, see [Quiz generator](#quiz-generator) |

Every result is labelled **AI-generated** together with where it was processed (the provider's *residency*, for example \`local\` or \`EU\`). If AI is not available (switched off, the presentation opted out, the hourly limit reached, a timeout, an unusable answer) you get the built-in result instead, with a short explanation.

**What is sent:** the presentation title, question titles and the text of answers, with e-mail addresses, phone numbers and personal identity numbers masked. **What is never sent:** participant ids, nicknames, answers to e-mail fields, hidden or pending (unmoderated) entries and questions, and free-text form answers while text moderation is on.

**Opting out:** in the editor's settings, tick **Never send this presentation's answers to AI** (shown when the server has AI enabled). The summary and follow-up buttons are then replaced by a note for that presentation, and the server refuses to send its data even if asked directly.

Each AI call is recorded in the audit log (who, which feature, which provider, sizes and duration; never content).

---

## Importing questions

**Import file** on the dashboard reads four kinds of files. For spreadsheets you first see a preview: the slides that will be created, the rows that were skipped (with row number and reason) and any changes made. Nothing is saved until you click **Create presentation**. Only questions, options and correct answers are imported, never results or participants' answers.

| Format | Files | What becomes what |
|---|---|---|
| Plenum document | \`.yaml\`, \`.json\`, \`.md\` | The whole presentation, exactly as exported (see [Markdown](#markdown)) |
| Questions in CSV or Excel | \`.csv\`, \`.tsv\`, \`.txt\`, \`.xlsx\` | One row per slide, see [CSV columns](#csv-columns) |
| Kahoot quiz spreadsheet | \`.xlsx\`, \`.csv\` | One quiz question per row, see [Kahoot](#kahoot) |
| Mentimeter results export | \`.xlsx\`, \`.csv\` | Question titles, types and options, see [Mentimeter](#mentimeter) |

Limits: 10 MB per file, 2000 rows, 64 columns, 200 slides and 32 worksheets. Formulas in \`.xlsx\` files are never run; Plenum uses the value Excel saved with the file.

**Google Slides.** Choose **Google Slides** in the same dialog and paste the deck's link. If your administrator has set up the signed-in import, **Continue with Google** asks Google for read access once; after you agree, Plenum exports the deck, creates a presentation (with suggested polls, like a PowerPoint import) and opens it in the editor. The deck does not need to be shared publicly, Plenum gives the access back straight away and reads nothing else. If you cancel at Google, nothing is imported. When your administrator has also added Plenum to Google Drive's **Open with** menu, you can open a deck from Drive with **Open with → Plenum**; if you are not signed in to Plenum yet, sign in (with your password or single sign-on) and the import continues. Without the signed-in import, **Import from link** uses [Present in Plenum](INTEGRATIONS.md#google-slides-add-on-and-present-in-plenum), which needs a deck shared with anyone who has the link.

### CSV columns

The first non-empty row is a header that names the columns. Column names are case-insensitive and may come in any order; unknown columns are reported and ignored. Only \`title\` is required.

| Column | Aliases | Meaning |
|---|---|---|
| \`type\` | \`slide_type\`, \`question_type\`, \`kind\` | \`multiple_choice\` (or \`poll\`, \`mc\`), \`quiz\`, \`word_cloud\`, \`open_text\` (or \`open\`), \`scale\` (or \`rating\`), \`ranking\`, \`points\`, \`number\`, \`qa\` (or \`q&a\`), \`content\`, \`leaderboard\`, \`start\` (or \`welcome\`), \`pause\` (or \`break\`, \`paus\`, \`tauko\`), \`end\` (or \`thanks\`); for a start slide \`options\` is the agenda. When empty: options with a correct answer make a quiz, options alone a poll, otherwise an open question. |
| \`title\` | \`question\`, \`heading\` | The question or slide title |
| \`options\` | \`answers\`, \`choices\`, \`alternatives\`, \`items\`, \`statements\` | Options separated by \`\\|\` (a backslash before a bar keeps it in the text). For a scale: the statements to rate. |
| \`correct\` | \`correct_answer(s)\`, \`right_answer\` | Quiz: the correct options by text or number (\`1\` = first), separated by \`\\|\`. Number questions: the correct value. |
| \`time_limit\` | \`time\`, \`seconds\`, \`timer\` | Quiz time limit in seconds (5–300, default 20) |
| \`points\` | \`score\` | Quiz points (default 1000); for \`points\` slides, the budget to distribute |
| \`body\` | \`text\`, \`description\` | Text of a content slide, or extra text under a question |
| \`notes\` | \`speaker_notes\` | Presenter notes |
| \`image\` | \`image_url\`, \`picture\` | An \`https://\` image link, \`/media/<id>\` or a picture library reference such as \`icon:rocket\` |
| \`multi_select\` | \`multiple\` | \`yes\`, \`true\`, \`1\`, \`x\` or \`ja\` allows several choices |
| \`min_label\`, \`max_label\`, \`scale_min\`, \`scale_max\` | | Scale labels and range |
| \`min\`, \`max\`, \`unit\` | | Number questions and closest-number quizzes: range and unit |
| \`categories\` | \`buckets\` | Categorise and sort-into-groups quizzes: the groups, separated by \`\\|\` |
| \`explanation\` | | Quiz: shown after the reveal |
| \`break_minutes\` | \`minutes\`, \`duration\` | Break slides: the length in minutes (1–240, \`15 min\` works too) |
| \`break_sound\` | | Break slides: the sound when the break ends, such as \`library:chime\` |
| \`feedback_url\` | \`feedback\`, \`feedback_link\` | End slides: an \`http(s)\` feedback link |
| \`contact\` | | End slides: contact details |
| \`show_summary\` | \`summary\` | End slides: \`yes\` shows participants and the top three |
| \`partial_credit\` | | Order, matching and pin quizzes: \`yes\` gives points for partly correct answers |
| \`areas\` | \`correct_areas\`, \`hotspots\` | Pin quizzes: the correct areas separated by \`\\|\`, each \`circle X Y DIAMETER\` or \`rect X Y WIDTH HEIGHT\` in percent of the image (centre, from the top left), for example \`circle 40 60 10 \\| rect 80 20 10 15\` |
| \`image_alt\` | \`alt\`, \`alt_text\`, \`image_description\` | Pin quizzes: the required description of the image |
| \`fuzzy\` | \`typo_tolerance\` | Type-the-answer and graded quizzes: \`yes\` accepts small typos |
| \`dont_know\` | \`don't_know\` | Yes/No: \`yes\` adds *Don't know* |
| \`tags\` | \`tag\` | [Catalogue](#content-catalogue) import: tags separated by \`\\|\`, \`;\` or \`,\` |
| \`difficulty\` | \`level\` | Catalogue import: \`1\`–\`5\`, or *easy*, *medium*, *hard* (also in Swedish, Norwegian, Danish and Finnish) |
| \`preset\` | | Positioning (\`effort_impact\`, …) or quadrant brainstorming (\`swot\`, \`start_stop\`, \`four_ls\`) preset |
| \`format\` | | Prediction: \`choice\` or \`number\`; before/after: \`scale\`, \`choice\` or \`confidence\` |
| \`steps\` | | Positioning: \`0\` (continuous) or 2–11 |
| \`x_label\`, \`y_label\` | | Positioning axis names |
| \`rounds\`, \`set_size\` | | Best–worst and pairwise rounds; best–worst items per round |
| \`confidence\` | | \`yes\` asks for confidence on quiz and choice questions |
| \`card_size\`, \`free_center\`, \`bingo_mode\`, \`bingo_win\` | | Bingo: card size (\`3\`–\`5\`, also \`4x4\`), \`yes\` for a free centre, \`classic\` or \`buzzword\`, \`line\` or \`full\` |
| \`grid_size\`, \`backwards\` | | Word search: letters per side (\`6\`–\`16\`, also \`10x10\`) and \`yes\` for backwards words |
| \`sudoku_size\`, \`sudoku_givens\` | | Sudoku: \`4\`, \`6\` or \`9\` (also \`9x9\`), and your own puzzle (81 characters for 9 × 9, digits and \`.\`/\`0\`; spaces and \`|\` ignored); without it the puzzle is generated at the level in \`difficulty\` (\`easy\`/\`medium\`/\`hard\`, or 1–5) |
| \`nono_picture\`, \`nono_cells\`, \`nono_check\` | \`error_check\` | Nonogram: a built-in picture (\`heart\`, \`star\`, \`house\`, \`tree\`, \`cat\`, \`smiley\`, \`boat\`, \`snowflake\`), or your own picture with \`#\` for filled and \`.\` for empty cells, rows separated by \`\\|\` (5–15 rows of 5–15 cells, the size is taken from them); \`yes\` lets players check for mistakes |
| \`jigsaw_size\`, \`rotation\` | | Jigsaw: pieces per side (\`3\`–\`6\`, also \`4x4\`) and \`yes\` for pieces that start turned; the picture is the \`image\` column, with \`image_alt\` |
| \`solve_share\` | | Crossword, word search, jigsaw, sudoku and nonogram: percentage of players that must solve a word before it shows on the big screen (\`0\`–\`100\`, \`%\` allowed) |
| \`topic\` | \`subject\` | Catalogue import: the topic |
| \`objective\` | \`learning_objective\`, \`goal\` | Catalogue import: the learning objective |

**New types in CSV.** Use these \`type\` values (other spellings in brackets):

* \`yes_no\` (\`yesno\`, \`yes/no\`): \`options\` may rename *Yes*, *No* and (third) *Don't know*.
* \`nps\` (\`net_promoter_score\`).
* \`fill_blanks\` (\`fill_in_the_blanks\`, \`cloze\`): the sentence with \`___\` blanks goes in \`body\`, or in \`title\` when the body is empty.
* \`categorize\` (\`categorise\`, \`buckets\`): items in \`options\`, groups in \`categories\`.
* \`true_false\` (\`truefalse\`): \`correct\` is \`true\` (also \`yes\`, \`1\`, \`ja\`, \`sant\`, \`sandt\`, \`tosi\`, \`kyllä\`) or anything else for false.
* \`type_answer\` (\`typed_answer\`): accepted answers in \`correct\`, separated by \`|\`.
* \`order\` (\`put_in_order\`, \`correct_order\`, \`sequence\`): items in \`options\`, in the correct order.
* \`closest_wins\` (\`number_quiz\`, \`numeric_guess\`): \`correct\` is the value; \`min\`, \`max\`, \`unit\` as for number questions.
* \`matching_pairs\` (\`match\`, \`matching\`, \`pairs\`): \`options\` are pairs written \`Sweden = Stockholm\` (or \`->\`, \`→\`).
* \`categorize_quiz\` (\`categorise_quiz\`, \`sort_quiz\`): \`options\` are \`Item = Group\`, groups in \`categories\`.
* \`graded\` (\`graded_text\`, \`essay\`): optional auto-accepted answers in \`correct\`.
* \`pin_quiz\` (\`pin_on_image_quiz\`, \`hotspot\`, \`hotspot_quiz\`): the picture in \`image\`, its description in \`image_alt\`, the correct areas in \`areas\` (or \`correct\`).
* \`matrix\` (\`positioning\`, \`two_axis\`, \`2x2\`): items in \`options\`; \`preset\`, \`x_label\`, \`y_label\`, \`steps\`.
* \`quadrant_notes\` (\`quadrants\`, \`swot\`, \`retro\`, \`quadrant_brainstorm\`): a \`preset\` or four areas in \`categories\`.
* \`prediction\` (\`predict\`): options with the actual answer in \`correct\`, or \`format\` \`number\` with \`min\`, \`max\` and the actual value in \`correct\`; the reveal text in \`explanation\`.
* \`before_after\` (\`pre_post\`, \`before/after\`): \`format\`; scale range in \`scale_min\`/\`scale_max\`, or options.
* \`best_worst\` (\`maxdiff\`): items in \`options\`, \`set_size\`, \`rounds\`.
* \`pairwise\` (\`this_or_that\`, \`pairwise_comparison\`): items in \`options\`, \`rounds\`.
* \`crossword\` (\`korsord\`, \`kryssord\`, \`krydsord\`, \`ristikko\`): \`options\` are clues written \`Clue = Answer\` (or \`->\`, \`→\`); \`fuzzy\`, \`solve_share\`.
* \`word_search\` (\`wordsearch\`, \`ordjakt\`, \`ordsök\`, \`ordleting\`, \`ordjagt\`, \`sanahaku\`): words in \`options\`; \`grid_size\`, \`backwards\`, \`solve_share\`.
* \`sudoku\`: \`sudoku_size\`, \`difficulty\` or \`sudoku_givens\`, \`solve_share\`.
* \`nonogram\` (\`picross\`, \`griddler\`, \`paint_by_numbers\`, \`bildkryss\`, \`kuvaristikko\`): \`nono_picture\` or \`nono_cells\`, \`nono_check\`, \`solve_share\`.
* \`jigsaw\` (\`jigsaw_puzzle\`, \`pussel\`, \`puslespill\`, \`puslespil\`, \`palapeli\`): \`image\`, \`image_alt\`, \`jigsaw_size\`, \`rotation\`, \`solve_share\`. Every puzzle type also takes \`points\`.
* \`bingo\` (\`buzzword_bingo\`, \`bullshit_bingo\`): terms in \`options\`; \`card_size\` (\`4\` or \`4x4\`), \`free_center\`, \`bingo_mode\` (\`classic\` or \`buzzword\`; a type spelled with *buzzword* means buzzword), \`bingo_win\` (\`line\` or \`full\`).

Plenum accepts what spreadsheet programs write: comma, semicolon or tab as separator (detected from the header row), quoted fields with separators, quotes (\`""\`) and line breaks inside, a UTF-8 byte order mark, UTF-16 ("Unicode text") and Windows-1252 (Excel's "CSV (semicolon delimited)" on Nordic Windows). Decimal commas (\`12,5\`) work in number columns. An \`.xlsx\` file with the same columns in its first worksheet works too.

\`\`\`csv
type;title;options;correct;time_limit
quiz;Vilken är Sveriges största sjö?;Vänern|Vättern|Mälaren;Vänern;30
poll;Vilken dag passar bäst?;Måndag|Onsdag|Fredag;;
word_cloud;Ett ord om hösten;;;
open_text;Vad ska vi förbättra?;;;
\`\`\`

Rows that fail (an unknown type, a correct answer that is not an option, a quiz without a correct answer, a ranking with one item…) are listed with their line number and skipped; the other rows are imported.

### Kahoot

Use Kahoot's public **quiz spreadsheet template** (\`KahootQuizTemplate.xlsx\`, linked from Kahoot's *Import spreadsheet* dialog). Plenum finds the header row by its texts (*Question*, *Answer 1* … *Answer 4*, *Time limit*, *Correct answer(s)*), so the instruction rows above it, extra answer columns (up to *Answer 8*) and the column order do not matter. Each filled row becomes a quiz question:

* answers keep their numbers, so *Correct answer(s)* \`1,3\` marks the first and third answers even if *Answer 2* is empty;
* time limits are kept (Plenum allows 5–300 seconds; other values are adjusted with a warning);
* an *Image link* column with \`https://\` links is used as the question image.

The same layout saved as CSV is accepted.

### Mentimeter

Mentimeter does not export a presentation's questions; its **results export** (*Results → Export → Spreadsheet (XLSX)*, paid plans) is the closest thing, and Plenum reads the question data from it. Mentimeter documents the file's tabs (*Participants* and *By Question*) but not the exact cell layout, so this import is **best effort**:

* In the *By Question* tab, Plenum looks for a header row with a *Question title* (or *Question*/*Title*) column and, if present, *Question type* and *Question number* columns. Each row with a title is a question; the text cells to its right are its options (percentages and counts are ignored). Rows without a title continue the previous question, so options listed one per row work too. A question repeated for later sessions is imported once, with the options of all sessions.
* Without such a tab, only the column headers of the *Participants* tab are used (one open question per column). Participants' answers are never read.
* Types: multiple choice, word cloud, open ended, scales, ranking, Q&A, 100 points, 2 × 2 grid, guess the number, leaderboard and content slides (heading, paragraph, bullets, quote, image) map to their Plenum counterparts. **Quiz questions become multiple choice** because the export has no correct answers; mark them in the editor. *Pin on image* is skipped because the image is not in the export.

Check the preview and the warnings, and report layouts that do not import well.

### Markdown

Plenum Markdown is a readable text form of a whole presentation. **Export Markdown** in the editor's settings downloads it, and **Import file → Plenum document** reads it back, so you can write or review presentations in any text editor and keep them in version control. Every slide type and every setting survives the round trip.

\`\`\`markdown
---
settings:
  theme: ocean
  language: sv
---

# Kickoff 2027

## Vilken dag passar bäst?
<!-- type: multiple_choice -->
<!-- config: {"chart":"donut","id":"s1","option_ids":["a","b","c"]} -->

- Måndag
- Onsdag
- Fredag

> Notes: Läs upp alternativen högt.

## Vad är 2 + 2?
<!-- type: quiz -->
<!-- config: {"time_limit":20} -->

- [ ] 3
- [x] 4

## Försäljning
<!-- type: content -->

Siffror per kvartal.

| | 2026 |
|---|---|
| Q1 | 12 |
| Q2 | 17,5 |
\`\`\`

* \`# \` is the presentation title; every \`## \` heading starts a slide (\`##\` alone is a slide without a title).
* The optional front matter between \`---\` lines holds the presentation [settings](#branding-themes-and-layouts) as YAML (and optionally \`title:\`); unknown keys are ignored.
* \`<!-- type: … -->\` names the slide type. \`<!-- config: {…} -->\` holds every other field as JSON (ids, time limits, scale ranges, form fields, number and matrix settings, chart type…); it can be left out, and unknown keys are ignored.
* List items (\`-\`, \`*\`, \`+\` or \`1.\`) are the options. In a quiz, \`[x]\` marks correct answers and \`[ ]\` the others. \`- ![label](https://…)\` is an option with a picture. On slides without options (content, open text, …) list items become bullet points of the text.
* A picture alone on a line before the text, \`![](https://…)\` or \`![](/media/…)\`, is the slide image.
* Other lines are the slide text. Start a line with \`\\\` to keep it as text when it would otherwise look like Markdown syntax (the export does this for you).
* \`> \` quote lines are the speaker notes (\`Notes:\` at the start is optional).
* A table on a content slide is its [chart](#charts-on-content-slides) data: the header row names the series, each row is a label and its values.

Without a type comment the type is inferred: options with a checked box make a quiz, options under a title ending in "?" a poll, a title ending in "?" alone an open question, anything else a content slide. A document without any \`## \` heading is read as a plain outline, like in [Slides → questions](#slides--questions): each \`# \` heading (or \`---\` separator) is a slide, a question with bullets becomes a poll and other slides content.

---

## Templates

New presentations can start from these built-in templates (from \`examples/presentations/\`):

| Template | Use |
|---|---|
| \`all-hands-pulse\` | Company meeting: mood word cloud, priorities, understanding scale, moderated Q&A |
| \`classroom-checkin\` | Swedish lesson start (*Lektionsstart*): mood, recall word cloud, confidence, slider with a target |
| \`workshop-retro\` | Retrospective: went well / improve, rank, commit to actions |
| \`remote-icebreaker\` | Warm-up for Teams or Zoom meetings, with an image choice of seasons |
| \`nordic-quiz\` | Timed quiz with leaderboard |
| \`training-evaluation\` | Self-paced course evaluation |
| \`town-hall-qa\` | Moderated anonymous Q&A |
| \`nordic-languages\` | Questions in Norwegian, Danish and Finnish |
| \`professional-client-kickoff\` | Client workshop kickoff: success, risks, confidence, Q&A |
| \`executive-leadership-pulse\` | Board or leadership briefing pulse with hidden results |
| \`corporate-quarterly-all-hands\` | Quarterly all-hands: mood, numbers quiz, priorities, Q&A |
| \`minimal-daily-standup\` | Five-minute daily stand-up check-in |
| \`academic-seminar\` | University seminar with a concept quiz and muddiest point |
| \`technical-incident-review\` | Blameless incident review or engineering retro |
| \`artisan-workshop-feedback\` | Feedback after a hands-on craft workshop |
| \`studio-design-critique\` | Structured design critique ("I like / I wish") |
| \`gallery-exhibition-feedback\` | Self-paced exhibition visitor feedback |
| \`playful-classroom-quiz\` | Kids' classroom quiz with nicknames and a leaderboard |
| \`bold-product-launch\` | Product launch hype: teaser quiz, reactions, Q&A |
| \`elegant-gala-qa\` | Gala or wedding: wishes, couple trivia, moderated toasts |
| \`classic-board-meeting\` | Formal board meeting with anonymous votes per agenda item |
| \`retro-80s-trivia\` | 80s-themed team trivia night |
| \`futuristic-hackathon-ideation\` | Hackathon ideation: pitches, challenge vote, roles |
| \`cinematic-movie-night\` | Film club: pick the film, rate it, favourite scene |
| \`organic-sustainability-workshop\` | Sustainability workshop: habits, ideas, commitments |
| \`quarterly-review-charts\` | Business review with data charts: columns, donut, line, funnel, KPI gauge, waterfall, radar, stacked bars, table |
| \`planning-workshop\` | Check-in form, number guess with reveal, 100 points, effort/impact matrix, pin where you sit |
| \`puzzle-break\` | A crossword that fills in on the big screen, a word search, a jigsaw race for points, a sudoku, a nonogram with a hidden snowflake, a classic bingo, and a buzzword bingo with terms from the audience's own word cloud |
| \`decision-workshop\` | Every exercise type: SWOT board, prediction → reveal → reflection, before/after confidence, best–worst, pairwise and two-axis positioning, and a quiz with a confidence rating |
| \`new-starter-onboarding\` | New starter onboarding with a start screen: introductions, learning preferences, what is unclear, Q&A |
| \`conference-keynote-qa\` | Conference keynote with start and end screens: warm-up, before/after readiness, moderated Q&A, rating |
| \`university-lecture-recap\` | University lecture with a recap quiz of several quiz kinds and the unclear points |
| \`team-health-check\` | Team health check: red-to-green areas, what to improve, four Ls |
| \`sprint-review\` | Sprint review: burndown chart, demo feedback, backlog on value and risk, Q&A |
| \`customer-feedback-session\` | Customer feedback: NPS, roadmap points, desirability/feasibility, follow-up form |
| \`safety-briefing-check\` | Safety briefing with a fire safety knowledge check and an end screen |
| \`party-quiz-game\` | Wedding or party quiz with two teams and sounds |
| \`brainstorm-idea-voting\` | Brainstorming: timed ideas, a five-minute break, dot voting, best–worst, effort/impact |
| \`event-feedback-survey\` | Self-paced event feedback survey with a progress meter |
| \`sales-kickoff\` | Sales kickoff with start and end screens: regional teams, fundamentals quiz, investment points, Q&A |
| \`sports-trivia-night\` | Sports trivia night with automatic teams and two leaderboards |
| \`foraldramote-skola\` | Swedish parent–teacher evening (*Föräldramöte*) |
| \`exit-ticket-lektion\` | Swedish end-of-lesson exit ticket, self-paced |
| \`bokklubb\` | Norwegian book club (*Bokklubb*) with a 1–6 dice score |
| \`valgvake-debattkveld\` | Norwegian election or debate night (*Valgvake og debattkveld*) with a Storting quiz |
| \`faellesmode-forandring\` | Danish change-management town hall (*Fællesmøde om forandring*) |
| \`trivselstjek\` | Danish wellbeing check-in (*Trivselstjek*) with a breathing countdown |
| \`kurssin-aloitus\` | Finnish course kickoff and expectations (*Kurssin aloitus*) with a start screen |
| \`tiedemessut\` | Finnish science fair (*Tiedemessut*): prediction, science quiz, visitor vote |

Each style template uses the theme of the same name and its suggested font and frame; together the templates use every theme, and each of the five audience languages has templates of its own.

### Finding a template

**Templates** on the dashboard lists the built-in templates and your [organisation's templates](#organisation-templates) together. **All**, **Built-in** and **Organisation** choose the source. Type in the search box to search titles, descriptions, tags, publishers, categories, languages and question types (in your own language, accents ignored). Under **Filters** (open on wide screens, folded on phones) you can narrow the list down:

* **Purpose:** education, event, icebreaker, meeting, quiz, retrospective, survey, training, workshop or other. Pick several to see any of them.
* **Contains:** quiz, polls, word cloud, Q&A, open text, scales and ratings, ranking and priorities, estimates, forms, puzzles, content slides. A template must contain *every* kind you pick, so "Quiz" and "Puzzles" finds templates with both.
* **Length:** up to 10 minutes, 10–30 minutes or over 30 minutes.
* **Language:** the template's audience language.
* **Audience:** quiz points, anonymous (nobody gives a name: no nicknames, teams, forms or scored quiz), self-paced, teams. Every one you pick must apply.

Only filters that match at least one template are offered. The number of matching templates is announced to screen readers as it changes, and **Clear all** removes the search and the filters. **Sort by** orders the list: recommended (featured organisation templates first, then the others, then the built-in ones), title, shortest or longest first, or newest first. Each card shows the purpose, language, number of slides and the estimated running time. The filters are not saved; they are gone when the dialog closes.

What a template contains, its length and its audience are worked out from its slides, so they are always right. The running time is an estimate (a quiz question's time limit or a countdown plus discussion, otherwise a typical time for the kind of slide) unless the template states its own. A built-in template states its purpose and search tags in a \`template:\` block at the top of its file:

\`\`\`yaml
template:
  category: quiz              # one of the purposes above
  tags: [trivia, quiz-night]  # up to 8 lower-case words, hyphens allowed
  minutes: 45                 # optional; otherwise estimated
title: Sports trivia night
\`\`\`

Importing such a file (**Import file**) ignores the block. An organisation template's purpose is the category chosen when it was published, and its tags are its [catalogue](#content-catalogue) tags.

You can import any YAML or JSON presentation document, and export a presentation as YAML to version it or share it.

### Organisation templates

Besides the built-in templates, your organisation can share its own. Open **Templates** on the dashboard and choose **Organisation** (or keep **All** to see them next to the built-in ones): search and filter as described in [Finding a template](#finding-a-template). Featured templates are listed first. **Use** creates a new presentation of your own from the template.

* **Publishing:** in the editor, **Publish as template** (shown when you may publish and may share the presentation) asks for a title, description, category and language. The gallery stores a snapshot: later edits to your presentation do not change the template, and you can publish again. Each template gets a generated preview card from its theme, first slide and question types.
* **Who may publish:** administrators by default. An administrator can let presenters publish with \`rbac.grants\` in the configuration (see [CONFIG.md](CONFIG.md#rbac)).
* **Managing:** administrators can feature, unfeature and unpublish any template; publishers can unpublish their own.
* **What is copied:** a template contains only the slides and settings. No results, answers, participants, sharing or join code are copied; a new presentation gets its own code. Images are referenced, not duplicated, so a template whose images have been deleted cannot be published.

![The Templates dialog on the Organisation tab: a search box, category and language filters, and four template cards with generated previews (Open day visitor survey marked Featured, Friday quiz, Team retrospective and Course feedback), each with category, language, number of slides, theme, publisher, and Feature or Remove from featured and Unpublish buttons.](screenshots/usage/templates-organisation.png)

*The organisation template gallery. Administrators see Feature and Unpublish on every card.*

The gallery shows the organisation's approved templates from the [content catalogue](#content-catalogue); the Organisation tab links to the catalogue for review, versions and the other kinds of items.

---

## Content catalogue

The content catalogue keeps questions, slides, quiz sets and templates that you and your colleagues reuse. Open **Catalogue** in the top navigation or the **Content catalogue** tile on the dashboard. In the editor, **From catalogue** in the slide list inserts items, and **Save to catalogue** under each slide saves it.

* **Starter content:** a new installation fills the empty catalogue once with ready-made content, approved, shared with the organisation and tagged \`#starter\`:
  * the **question bank**: about 320 general questions in every supported language (English, Swedish, Norwegian, Danish and Finnish), written for each language rather than translated word for word. Topics: icebreakers, meeting and workshop feedback, workshops and brainstorming, retrospectives, team health, wellbeing, people and culture, onboarding, training evaluation, lectures and seminars, classroom check-ins and exit tickets, customer and event feedback, events and conferences, decision making, safety at work, IT security awareness, sustainability, and quizzes (general knowledge, geography, the Nordic countries, science, biology and nature, history, language, maths, art and culture, sport and food) with correct answers and short explanations. They use most question and quiz types, from word clouds, scales and NPS to matching, ordering and sorting quizzes, hand-graded answers, crosswords and word searches. Each topic is a *topic* on the item and a tag (such as \`#icebreaker\`, \`#retro\`, \`#security\` or \`#geography\`), and every quiz topic, as well as safety, IT security and sustainability, is also a quiz set, ready for the [random draw](#random-questions-and-shuffling);
  * the **Swedish standard questions**, tagged \`#svensk-standard\` (about 100 questions in 14 topics, in every language like the rest of the bank): questions that Swedish workplaces, schools and public services commonly ask, such as an employee survey built like the HME index (motivation, leadership, goals), the organisational and social work environment and systematic work environment management, workplace meetings (APT), course evaluations in higher education, the school wellbeing survey, a customer satisfaction index (NKI), exercise and health benefits (friskvård), equal treatment and the Discrimination Act, GDPR, emergency preparedness, and quizzes on the right of public access (allemansrätten), Sweden and Swedish proverbs. Filter on the tag, or search for a topic such as *Arbetsmiljö*. The questions follow the structure and themes of public Swedish sources (SKR's HME and Insikt, SCB's NKI, the Work Environment Authority, the Discrimination Act, IMY, the brochure *Om krisen eller kriget kommer*, the Environmental Protection Agency), which each topic file in \`internal/questionbank/data\` names, but the wording is Plenum's own: an organisation that reports an official HME, NKI or Insikt index must use the questionnaire of SKR or SCB;
  * the questions and quiz sets of the built-in example presentations.

  The language versions of a bank question are linked: the list and the details say *Also in: …*, and the details have buttons that open the other versions. When you insert from the editor, the panel starts filtered to the presentation's language and, with **Insert the version in the presentation's language** ticked (the default), inserts that version of every item you chose, even one you found in another language; the same question chosen in two languages is inserted once.

  Administrators who may publish to and review the organisation find **Starter content** at the top of the catalogue page: **Add starter content** adds whatever is missing (items already there, also renamed ones, are not duplicated, so existing installations can add the question bank this way), and **Remove starter content** deletes all organisation items tagged \`#starter\` after a confirmation (slides already inserted in presentations stay). The built-in presentation templates are under **New presentation**, not in the catalogue. Turn the automatic first fill off with \`catalogue.starter_content\` ([CONFIG](CONFIG.md#catalogue)).
* **Kinds:** a *question* is one interactive slide (any question or quiz type), a *slide* is any single slide (content slides too), a *quiz set* is up to 50 quiz questions, and a *template* is a whole presentation. Organisation templates (above) are templates in the catalogue: what the gallery shows is the catalogue's approved organisation templates.
* **Who sees an item (scope):**
  * *Only me* (personal): your own items. Anyone who may create presentations can save personal items.
  * *A unit*: shared with a unit and its sub-units. Unit admins publish to the units they administer, and global administrators to any unit.
  * *The organisation*: shared with everyone signed in. People with the \`template.publish\` permission (administrators by default) publish here.

  The server checks the scope on every request: people who may not see an item get *not found*, and people who may see but not change it get *forbidden*.
* **Search and filters:** the search box looks in titles, option texts, explanations, descriptions, tags, topics and learning objectives (word prefixes match, so *capi* finds *capital*). Filter by kind, slide type, language, difficulty (1–5), status, scope, tags and *only mine*, and sort by relevance, recently changed, most used or title. Results are paged, 20 at a time.
* **Preview and multi-select:** in the editor's panel, choose an item to preview its content (option texts with the correct ones marked, accepted answers and explanations), tick several items and press **Insert … after slide N**. The slides are copies with their own ids; editing them does not change the catalogue.
* **Saving:** **Save to catalogue** saves the current slide as a question (or as a slide), **Save quiz set** saves the quiz questions you tick, and **Save as template in the catalogue** (in *Settings*) saves the whole presentation. Add a title, description, tags, difficulty, topic and learning objective, and choose the scope. Items start as drafts; tick *Submit for review now* to send them for review at once.

### Review and versions

Every item has numbered versions. The latest version moves through *draft → review → approved*, and an item can be *retired* at any time.

\`\`\`mermaid
stateDiagram-v2
  accTitle: Review flow of a catalogue item
  accDescr: A new item starts as a draft. The author submits it for review. A reviewer approves it, or sends it back to draft with a note. The author can withdraw it from review back to draft. Editing an approved item creates a new draft version while the approved version stays in use. Any status can be retired, which hides the item from people who only use it.
  [*] --> Draft: save to catalogue
  Draft --> Review: submit
  Review --> Draft: withdraw, or send back with a note
  Review --> Approved: approve (logged)
  Approved --> Draft: edit (new version)
  Draft --> Retired: retire
  Review --> Retired: retire
  Approved --> Retired: retire
  Retired --> [*]
\`\`\`

* **Reviewers** have the \`catalogue.review\` permission (administrators by default; grant it to other roles with \`rbac.grants\`, see [CONFIG.md](CONFIG.md#rbac)). Unit admins also review the items of their units. Sending a version back needs a note that says what to change. Approvals and every other status change are written to the audit log; an approval of one's own item is marked as such.
* **New versions:** editing the content of an approved item creates a new draft version. Presentations and people who only use the item keep getting the approved version until the new one is approved. Metadata (title, tags, scope …) is not versioned.
* **Who sees what:** the people who manage an item (the owner of a personal item, unit admins for unit items, publishers of their own organisation items, administrators with \`template.manage\` for all organisation items) see every version; reviewers see items in review. Everyone else sees only the latest approved version of items shared with them, and nothing once an item is retired.
* **Only approved items:** an administrator can turn on **Only approved items can be inserted into presentations** on the Catalogue page. Then nobody, not even the author of a draft, can insert or draw an unapproved item. The change is logged.

### Provenance and updates

Slides inserted from the catalogue remember the item and the version they came from (shown under the slide in the editor). When a newer version of the item is approved, the editor shows **Newer catalogue versions** with an **Update** button per slide: the slide is replaced in place, keeping its id, so earlier results stay with it.

### Question statistics

Open an item on the Catalogue page and press **Show statistics** (pick the question of a quiz set first). The numbers aggregate every presentation that used the item (the most recent 200 uses) and contain no names or individual answers:

* times used and number of answers;
* for quizzes, the share of correct answers and the average time to answer (measured by the server);
* the distribution of answers over the options, with the correct options marked;
* the **discrimination index**: the share correct among the top 27 % of the quiz's scorers minus that among the bottom 27 % (from −1 to 1; only presentations with at least 10 quiz participants count, and both groups must reach the privacy minimum);
* flags: *too easy* (more than 90 % correct), *too hard* (fewer than 30 % correct), *possibly ambiguous* (the top scorers prefer a wrong option), *low discrimination* (index below 0.2).

With fewer than 30 answers a *small sample* warning is shown. When fewer people answered than the privacy minimum (\`privacy.min_group_size\`), only the counts are shown. Results that have been deleted or expired under the retention rules are not counted, and deleting a presentation removes its uses.

### Random questions and shuffling

* **Random questions:** in the editor's *Settings*, **Random questions** draws questions from the catalogue for every session: from one quiz set, or from question items with given tags and difficulty (optionally only quiz questions). When a session starts, the server draws the number of questions you chose, puts them into the presentation where the previous draw was (or at the start), and records the draw with the session, so the questions stay the same for that session and results and exports refer to the questions that were asked. The same catalogue question always gets the same slide id, so results of different sessions line up. Questions from an earlier draw that were not drawn again are hidden, not deleted. The draw uses only what the person starting the session may use (only approved items when the organisation requires it). If nothing matches, the session starts anyway and the failed draw is logged.
* **Shuffled question order:** in a self-paced presentation, **Shuffle the question order for each participant** gives every participant their own order of the questions; content slides stay where they are. The server derives the order from the participant and the session, so it survives a reload. It is not available together with skip logic, which depends on the order.
* **Shuffled options** (per question, see [Quiz](#quiz)) give each participant their own option order; answers are always stored with the original option ids.

### Import and export

* **Export:** tick items on the Catalogue page and press **Export** (YAML, or JSON), or use the YAML link of one item. **More formats** gives the items' slides as PDF, Word, RTF, SVG or JPG for reading or printing. A catalogue file has \`format: plenum-catalogue\` and a list of items with their metadata and slides.
* **Import:** **Import** on the Catalogue page reads a catalogue file, or any presentation document (each slide becomes one item), or a CSV question file (the columns of [Importing questions](#csv-columns), plus \`tags\`, \`difficulty\`, \`topic\` and \`objective\`). Imported items are drafts in the scope you choose; you need the right to publish to that scope. Up to 500 items per file; rows that fail are listed and skipped.

\`\`\`csv
type,title,options,correct,explanation,tags,difficulty,topic,objective
quiz,Capital of Norway?,Oslo | Bergen,Oslo,Oslo has been the capital since 1814.,geography; capitals,easy,Geography,Name the Nordic capitals
\`\`\`

---

## Branding, themes and layouts

Per presentation you can set:

* **Theme:** one of 39 themes, all checked for WCAG 2.1 AA contrast:
  * colour and nature themes: \`light\`, \`dark\`, \`spring\`, \`summer\`, \`autumn\`, \`winter\`, \`sky\`, \`ocean\`, \`forest\`, \`rainbow\`, \`camouflage\`, \`sunset\`, \`midnight\`, \`nordic\`, \`sakura\`, \`desert\`, \`aurora\`, \`candy\`, \`coffee\`, \`contrast\` (high contrast), \`mono\`, \`lavender\`;
  * style themes, each with a matching template: \`professional\`, \`executive\`, \`corporate\`, \`minimal\`, \`academic\`, \`technical\`, \`artisan\`, \`studio\`, \`gallery\`, \`playful\`, \`bold\`, \`elegant\`, \`classic\`, \`retro\`, \`futuristic\`, \`cinematic\`, \`organic\`.

  A style theme suggests a font, frame and layout (for example \`futuristic\` → Orbitron in a glass frame, \`cinematic\` → Oswald with the focus layout). Picking the theme applies them, but a font, frame or layout you chose yourself is kept.
* **Font:** one of 21 fonts, previewed in the editor in their own typeface:

  | Style | Fonts (id) |
  |---|---|
  | Sans serif | Inter (\`inter\`, default), Space Grotesk (\`space\`), Montserrat (\`montserrat\`), Nunito (\`nunito\`), Raleway (\`raleway\`), IBM Plex Sans (\`plex\`), Outfit (\`outfit\`), Work Sans (\`worksans\`), system font (\`system\`) |
  | Serif | Fraunces (\`fraunces\`), Lora (\`lora\`), Playfair Display (\`playfair\`), Source Serif 4 (\`sourceserif\`), EB Garamond (\`garamond\`) |
  | Display | Oswald (\`oswald\`), Orbitron (\`orbitron\`) |
  | Handwriting | Caveat (\`caveat\`) |
  | Monospace | JetBrains Mono (\`mono\`), IBM Plex Mono (\`plexmono\`) |
  | Extra legible | Atkinson Hyperlegible (\`atkinson\`, designed for low vision), Lexend (\`lexend\`) |

  All fonts are self-hosted (Latin and Latin Extended), so no requests go to Google Fonts, and a font file is only downloaded when text in that font is shown.
* **Frame:** none, rounded, card, polaroid, neon or glass.
* **Layout:** classic, split (image beside the question), focus (results only) or minimal.
* **Background image and logo:** choose one of the [background pictures](#background-pictures), upload an image, or reference an \`https://\` URL that is allowed by \`branding.image_origins\`. **Overridden on N slides** says how many slides have their own background.
* **Brand colours:** a primary and accent colour that override the theme.

Organisation-wide defaults (product name, logo, colours, default theme and font, support and privacy links) are set in the \`branding\` configuration section.

The editor previews the phone view and the big-screen view side by side while you edit.

### Appearance of the app

The themes above are for presentations. Plenum itself (the dashboard, editor, presenter console, catalogue, account, admin and sign-in pages) has its own appearance, which each person chooses in **Account → Appearance**:

* **Match system** (the default): light or dark, as your device is set, and it changes when your device does.
* **Light**, **Dark** or **High contrast** (white and yellow on black).
* Any other theme (Autumn, Spring, Summer, Winter, Nordic, …), shown as small previews in the theme's own colours with their names.

The choice is saved to your account, so it follows you to every computer, and it is remembered on the device, so pages open in it right away without flashing light first. The sign-in page shows the choice of the last person who signed in on the device (its light and dark versions are the sign-in page's own lavender and midnight). The sun/moon button in the header still switches quickly between light, dark and match system. Every theme passes the same WCAG 2.1 AA contrast checks as for presentations.

The slide previews, the big screen, embeds and the participants' phones always use the presentation's theme, whatever you choose here.

Administrators set the default for everyone who has not chosen yet under **Admin → Settings → Branding → Default appearance of the app** (\`branding.app_theme\`, see [CONFIG](CONFIG.md#branding)).

---

## Languages

The user interface is available in **English, Swedish (svenska), Norwegian Bokmål (norsk), Danish (dansk) and Finnish (suomi)**. The join page starts in the browser's language and has a language menu; once a participant has joined, the phone shows the presentation's [audience language](#the-audience-language). The presentation language also controls the phrasing of generated questions.

### The audience language

Every presentation has an **audience language** (editor → **Settings → Language**). It is independent of your own interface language: you can present a Finnish session from a Swedish or English interface. The rule is simple: **what the audience sees is in the audience language; what only you use is in yours.**

In the audience language:

* **The big screen** (\`/screen\`, the console's slide preview and the editor's previews): the vote and response counter at the bottom, "starting soon", "waiting for answers", "results will be shown soon" and "the session has ended", the join bar and the full-screen join QR ("Join at …", "Use code", "Scan to join"), chart labels and accessible tables, correct-answer marks and explanations, the quiz countdown, the timer, leaderboards and teams, the Q&A wall, word clouds, breakdown overlays, the progress meter and the rehearsal or demo banner.
* **Phones**: the whole participant view, from joining to the last slide, including the scheduled-start countdown, offline, queued and receipt states, quiz feedback and explanations, Q&A, forms, the text size control and the rehearsal or demo banner. If you change the language during a session, phones follow at once. Before a phone knows the presentation (the QR-join and LMS launch pages), it uses the device's language.
* **Embeds** and the recipients' page of a **result sharing link**.
* **Texts Plenum generates for you** that the audience can see: the default labels of yes/no, NPS, confidence and best–worst questions and of the quadrant presets, the starter question, title and options of a new presentation, the simulated audience of a rehearsal, AI summaries and themes, and the PDF of a result sharing link.
* **Reports** (PDF, PowerPoint, Word, Markdown, RTF, images and the other report formats) use the audience language for their headings and chart labels, since they show the audience's results, often to the audience.

In your own interface language: the presenter console and its buttons, the zoom and full-screen controls that appear on the big screen when you move the mouse (they are yours, not the room's), the phone remote, the moderation view, the editor, dialogs and error messages from the server. **Spreadsheet and data exports** (CSV, Excel, JSON) keep English sheet names and column headings in every language, so formulas and scripts that read them keep working; the answers in them are, of course, as given.

New presentations start with your interface language as their audience language; change it under **Settings** before you share the code.

---

## Sharing with colleagues

Open **Share** on a presentation (dashboard or editor) to give colleagues with a Plenum account access. Start typing a name or e-mail address and pick the person from the suggestions (or type the full address if your administrator has set \`sharing.user_search: exact\`), then choose a role:

| Role | Can |
|---|---|
| **Viewer** | See the presentation and its results, export them, and duplicate the presentation if their role can create presentations |
| **Co-host** | Viewer, plus the tasks you choose to help during live sessions (see [Co-hosts](#co-hosts)) |
| **Moderator** | Viewer, plus moderate the Q&A |
| **Editor** | Viewer, plus edit and present |
| **Co-owner** | Editor, plus share with others, erase results and delete the presentation |

**Several people at once with @:** type \`@\` and the start of a name or address (\`@ada\`, \`@lovelace\`, \`@ada.lovelace\`) to get suggestions; use the arrow keys and **Enter** or **Tab**, or click, to pick one, and that person gets the chosen access right away. You can also type or paste several names and addresses in one go, separated by spaces, commas or new lines, for example \`@ada @bo carl@example.com\` (addresses copied from a mail program as \`Ada Lovelace <ada@example.com>\` work too), and press **Share**. Below the field Plenum then lists what happened to each one: shared, access changed, already had it, nobody found, or *several people match* with a button for each of them to choose the right one. What could not be shared stays in the field so you can correct it. A name after \`@\` finds the same people as the suggestions: an address or name, or a later word of the name, that starts with it (and with two letters only an exact address before the \`@\` or first name, as in \`@bo\`). On servers set to \`sharing.user_search: exact\`, use full addresses; up to 20 at a time.

You can also share with a **group** (for example "Maths teachers"): type at least two letters of its name under **Groups with access**, pick it and choose a role. Every member then has that role; if someone has both a personal and a group grant, the stronger one applies.

Tick **Let them know by e-mail** to send them a short message with a link (when e-mail is configured). You can change a role or remove someone at any time; people can also leave a presentation that was shared with them (**Remove from my list**). Presentations shared with you are under **Shared with me** on the dashboard, with the owner's name and your role.

A grant never gives more than your colleague's own role: analysts can only be viewers. Administrators can manage access to every presentation.

Each role includes everything the role before it can do. A colleague gets access personally or through a group; the stronger grant applies, and never more than their own account role allows.

\`\`\`mermaid
flowchart LR
  accTitle: Sharing roles
  accDescr: A colleague gets a personal grant or a group grant. The strongest grant applies, capped by their account role, and is one of viewer, editor or co-owner. Viewer sees results and exports; editor also edits and presents; co-owner also shares, erases results and deletes.
  U(["Colleague"]) -- "personal grant" --> G{{"Strongest grant, capped by the account role"}}
  GR(["Group, e.g. Maths teachers"]) -- "group grant" --> G
  G -- "viewer" --> V["Viewer: see, results, export"]
  G -- "editor" --> E["Editor: everything a viewer can, + edit and present"]
  G -- "co-owner" --> CO["Co-owner: everything an editor can, + share, erase results, delete"]
\`\`\`

![The Share dialog for Spring planning day: a field for a colleague's e-mail or name, an Access select set to Can edit and present and a Share button; under People with access, Robin Admin as owner, Alex Teacher with Can edit and present, and Sam Coordinator with Co-owner: edit, present, share and delete, each with a remove button.](screenshots/usage/share-dialog.png)

*Sharing a presentation with colleagues and choosing their role.*

## Co-hosts

A co-host is a colleague who helps you run a live session: one person approves the open answers while another handles the Q&A and a third asks follow-up questions, and you keep your eyes on the room.

**Inviting.** Open **Share**, find the person and choose **Co-host: helps during live sessions**. Tick what they may do:

| Task | What the co-host can do |
|---|---|
| **Approve or hide open replies and notes** | Approve or hide open text answers, quadrant notes and reflections, and hide or show word cloud words |
| **Manage Q&A** | Approve, answer, mark answered, pin, merge, label, assign and hide questions |
| **Ask follow-up questions during the session** | Insert a follow-up question after the current slide, with AI suggestions when they are on ([Ask a follow-up](#ask-a-follow-up)) |
| **Move between slides** | Next, previous and go to a slide. Off unless you tick it |

You can invite several co-hosts, each with their own tasks, and change the ticks under **People with access** at any time; the change applies at once, even during a session. Co-hosts are chosen per person, not per group, and need an account that may present (an analyst cannot be a co-host).

**The co-host console.** A co-host opens **Presentations → Shared with me** and chooses **Co-host** on the presentation, or follows the link in the invitation e-mail (\`/cohost/…\`). The console shows the current slide as the audience sees it, what they may do, and only the panels for their tasks:

* **Replies**: the open answers, quadrant notes or reflections of the current slide with **Show** and **Hide** (with *Approve open answers before they are shown* on, new answers wait here), or the word cloud's words to hide and show again;
* **Audience questions**: the same Q&A moderation as the console's Q&A tab, including **Pin to top**;
* **Ask follow-up**: the follow-up dialog, inserting after the current slide;
* **Slides**: **Previous**, **Next** and the slide list, when you allowed slide control.

The console follows the session live and works on a laptop or a tablet (the panels move below the slide on narrow screens). Editors and co-owners can open it too, to help in someone else's session.

**Who is helping, and what they did.** While a co-host has the console open, the presenter console shows a line under the top bar: **Co-hosting now:** with their names, then the latest thing a co-host did, for example *Anna approved 3 replies* or *Bo marked 2 questions answered*. Repeated actions within two minutes are counted together; **Earlier** lists the previous few. Screen readers announce each new entry politely. A co-host who closes the console disappears from the line within a minute. Only you and your co-hosts see this; it is never on the big screen or on phones.

**What co-hosts cannot do.** Whatever you tick, a co-host cannot edit the presentation, start, stop or reset the session, show results, run timers, change the big screen, share the presentation or delete it, unless they are also an editor (for example through a group). A follow-up question is the only change to the deck they can make. The server checks the task on every request, and every action is in the audit log with the co-host's name.

## Administration

Administrators manage users in **Admin → Users**.

### Roles

| Role | Can |
|---|---|
| \`admin\` | Everything: all presentations, users, audit log, system overview, legal holds |
| \`presenter\` | Create, edit and present their own presentations; upload images; see and export their own results |
| \`analyst\` | Read and export results of all presentations; cannot edit or present |

Administrators can also publish, feature and unpublish organisation templates. Presenters can be allowed to publish with \`rbac.grants\` (see [CONFIG.md](CONFIG.md#rbac)).

### Users and security settings

* **Users:** create, disable, change role, reset password, reset MFA. The last administrator cannot be removed or demoted.
* **Invitations:** when e-mail is configured ([CONFIG.md](CONFIG.md#mail)), tick **Send an invitation e-mail** instead of typing a password. The new user gets a link to choose their own password (valid for \`auth.invite_ttl\`, 72 hours by default). **E-mail password link** sends a fresh link and invalidates the old one.
* **Forgotten passwords:** with e-mail configured and password login on, the login page offers **Forgot password?**. The user enters their address and receives a link that works once within 30 minutes (\`auth.password_reset_ttl\`). Setting a new password signs them out everywhere; MFA still applies at the next sign-in. The page always says the same thing, whether or not the address has an account.
* **Coming back after signing in:** a link to a page that needs an account (a presentation, the editor, a Drive **Open with** link) opens the login page first and, after signing in with a password, MFA or single sign-on, returns to that page. Only addresses on Plenum's own site are followed; any other return address leads to the dashboard.
* **MFA:** each user can enable TOTP (any authenticator app) under **Account → Security**. Roles listed in \`auth.require_mfa_roles\` must enrol at their next login.
* **Single sign-on (OIDC):** for Entra ID, Google Workspace, Keycloak, Okta and others. Roles are mapped from a group claim. See [CONFIG.md](CONFIG.md#authoidc).
* **Single sign-on (SAML 2.0) and SCIM provisioning:** see [below](#saml-single-sign-on).
* **Audit log:** **Admin → Audit** lists logins, MFA events, user changes, presentation changes, exports, erasures, live control and moderation actions.

![The Audit log tab under Administration: a filter field and a table with time, who, action (for example live.stop, remote.create, live.question_status, live.projector, live.start), the target presentation, outcome success, IP address and details.](screenshots/usage/admin-audit.png)

*The audit log with live control and moderation actions.*

### Server settings

**Admin → Settings** (global administrators only; unit admins do not see
it) shows the whole server configuration, grouped in sections (sign-in,
moderation, privacy, branding, media, e-mail, sharing, catalogue, AI,
integrations, roles and permissions, SCIM, compliance, cluster, …), with
a search box.

* Every setting shows its **default** and the value of the
  **configuration file**; a setting changed here is marked **Changed
  here** and can be **reset to the file value**.
* Change as many settings as you like, then **Save changes**. Changes to
  sign-in, permissions, privacy, SCIM or the cluster ask for confirmation
  first. If the server refuses the change, the reason appears next to
  each setting concerned and nothing is saved.
* Most changes apply at once on every server. Settings marked
  **Restart** are saved and listed in a banner until the server restarts.
* Settings with a lock show why only the configuration file can change
  them (database, listen address, TLS, the sandbox, file paths, or keys
  the operator locked with \`admin_settings.locked\`).
* **Secrets** (passwords, client secrets, tokens, API keys) can be
  replaced or removed but are never shown again.
* **Export as YAML** downloads the changes made here as a configuration
  file fragment (secrets are listed by name only) — to move them into the
  file, or to review them.
* A change that would leave no administrator able to sign in is refused.
  If you lock yourself out anyway, the server operator runs
  \`plenum settings reset\` ([command line](#command-line-reference)).

The approved-only catalogue switch on the catalogue page and the demo
switch are ordinary settings too (\`catalogue.approved_only\`,
\`rehearsal.demo_enabled\`). See [CONFIG.md](CONFIG.md#settings-in-the-admin-interface-admin_settings)
for what can and cannot be changed here.

### SAML single sign-on

Plenum can act as a SAML 2.0 service provider ([CONFIG.md](CONFIG.md#authsaml)). Users click the SAML button on the login page and are sent to the IdP; IdP-initiated login from an app portal tile is not supported (configure the tile to open \`<public_url>/api/v1/auth/saml/start\`). Every IdP needs these values:

| IdP field | Value |
|---|---|
| Identifier / Entity ID / Audience | \`<public_url>/api/v1/auth/saml/metadata\` (or your \`auth.saml.entity_id\`) |
| Reply URL / ACS URL / Single sign-on URL | \`<public_url>/api/v1/auth/saml/acs\` (HTTP-POST) |
| Sign-on URL / Start URL | \`<public_url>/api/v1/auth/saml/start\` |
| Signing | Sign the assertion or the response (or both) with SHA-256 |

Many IdPs can import \`<public_url>/api/v1/auth/saml/metadata\` directly. After setup, **Admin → Overview → SAML single sign-on** shows the IdP that was loaded, when its metadata was refreshed, and the last error. Failed logins are in **Admin → Audit** (\`auth.login\`, method \`saml\`) with the precise reason.

**Microsoft Entra ID.** **Enterprise applications → New application → Create your own application** (non-gallery) → **Single sign-on → SAML**:

1. *Basic SAML Configuration*: set Identifier, Reply URL and Sign-on URL as above.
2. *Attributes & Claims*: keep \`emailaddress\` and the name claims. **Add a group claim** (security groups, "Group ID") to map roles by group object ID. The default NameID (\`user.userprincipalname\`, emailAddress format) works; for stable keys choose *Persistent*.
3. *SAML Certificates*: the signing option "Sign SAML assertion" with SHA-256 (the default) works. Copy the **App Federation Metadata Url**.
4. Assign users or groups under *Users and groups*.

\`\`\`yaml
auth:
  saml:
    enabled: true
    name: Sign in with Microsoft
    idp_metadata_url: https://login.microsoftonline.com/<tenant-id>/federationmetadata/2007-06/federationmetadata.xml?appid=<app-id>
    role_mapping: {"<admins-group-object-id>": admin, "<analysts-group-object-id>": analyst}
    mfa_authn_contexts: [http://schemas.microsoft.com/claims/multipleauthn]
\`\`\`

**Okta.** **Applications → Create App Integration → SAML 2.0**:

1. *Single sign-on URL*: the ACS URL ("Use this for Recipient URL and Destination URL" checked). *Audience URI*: the entity ID. *Name ID format*: \`EmailAddress\` or \`Persistent\`.
2. *Attribute statements*: \`email\` → \`user.email\`, \`displayName\` → \`user.displayName\`. *Group attribute statements*: \`groups\`, filter "Matches regex" \`Plenum.*\`.
3. Copy the **Metadata URL** from the *Sign On* tab.

\`\`\`yaml
auth:
  saml:
    enabled: true
    name: Sign in with Okta
    idp_metadata_url: https://<org>.okta.com/app/<app-id>/sso/saml/metadata
    role_mapping: {Plenum Admins: admin, Plenum Analysts: analyst}
\`\`\`

**Keycloak.** **Clients → Create client → SAML**:

1. *Client ID*: the entity ID. *Valid redirect URIs* and *Assertion Consumer Service POST Binding URL*: the ACS URL. *Name ID format*: \`email\` or \`persistent\`.
2. *Keys*: turn **Client signature required** off unless you set \`sp_cert_file\`/\`sp_key_file\` with \`sign_requests: true\` and import the SP certificate. Keep **Sign assertions** or **Sign documents** on, with RSA_SHA256.
3. *Client scopes → dedicated scope → Add mapper*: "User Property" \`email\` → SAML attribute \`email\`; "Group list" → \`groups\` (turn **Full group path** off to map by plain name).

\`\`\`yaml
auth:
  saml:
    enabled: true
    name: Sign in with Keycloak
    idp_metadata_url: https://sso.example.se/realms/<realm>/protocol/saml/descriptor
    role_mapping: {plenum-admins: admin}
\`\`\`

For an IdP that is not reachable from the server, save its metadata XML and use \`idp_metadata_file\`. When the IdP rolls over its signing certificate, Plenum picks up the new metadata (with both certificates) at the next \`metadata_refresh\`, from the URL or the file; restart Plenum to load it at once. The metadata file is added to the Landlock read-only paths automatically.

### User provisioning (SCIM)

With \`scim.enabled\` ([CONFIG.md](CONFIG.md#scim)), the IdP creates and updates operator accounts before their first login, and disables them as soon as people leave. A disabled user is signed out at once. Generate a token with \`openssl rand -hex 32\`, store it in a file, list it in \`scim.tokens\`, and restart.

* **Entra ID:** in the same enterprise application, **Provisioning → Automatic**. *Tenant URL*: \`<public_url>/scim/v2\`; *Secret Token*: the token. **Test Connection**, then keep the default mappings (\`userPrincipalName\` → \`userName\`, \`mail\` → \`emails[type eq "work"].value\`, \`Switch([IsSoftDeleted]…)\` → \`active\`) and provision the groups that appear in \`scim.group_role_mapping\`.
* **Okta:** in the app's *General* tab enable **SCIM provisioning**, then *Provisioning → Integration*: *SCIM connector base URL* \`<public_url>/scim/v2\`, *Unique identifier field* \`userName\`, actions **Push New Users**, **Push Profile Updates** and **Push Groups**, *Authentication Mode* **HTTP Header** with the token. Enable *Create*, *Update* and *Deactivate Users* under *To App*.
* **Keycloak** has no built-in SCIM client; use a SCIM extension and point it at the same base URL and token.

Group names in \`scim.group_role_mapping\` decide roles (\`Plenum Admins: admin\`); users in no mapped group get \`scim.default_role\`. Users provisioned by SCIM can sign in with SAML or OIDC: their account is linked by e-mail at the first login. If you configure group mapping, SCIM stays in charge of their role.
### Units, groups and unit admins

For organisations with many schools or departments, administrators can delegate user administration.

* **Units:** **Admin → Units** shows the organisation as a tree (for example *Municipality → District North → Oak School*), at most 5 levels deep. Use the arrow keys, Home and End to move through it, and Enter or Space to select. Administrators add top-level units and sub-units, rename and move them, and delete empty ones. Every user can belong to one unit (the **Unit** column under **Users**); their presentations belong to that unit.
* **Unit admins:** select a unit and add a colleague under **Unit admins**. A unit admin manages that unit and all units below it:
  * sees only the users of those units under **Admin → Users**, and can add and invite users, disable them, reset MFA, move them between those units and make them presenter or analyst (never admin);
  * cannot set passwords (use invitations), delete accounts, change the unit tree or appoint other unit admins;
  * manages groups in those units;
  * sees the presentations of those units read-only (**Presentations (read only)** in the Units tab), including their results.
* **Groups:** **Admin → Groups** lists groups with their unit and member count. Add members by e-mail address. A group belongs to a unit, or (administrators only) to the whole organisation. Deleting a group removes its access to everything shared with it.

![The Units tab: a tree with Harbour Valley (example municipality), North District expanded with Birch Hill School and Oak Lane School, and South District. North District is selected; the panel on the right shows its name, parent unit, Save and Delete unit buttons, a New sub-unit field, the unit admin Kim Principal and the unit's presentations (read only).](screenshots/usage/admin-units.png)

*The unit tree with a selected unit and its unit admin.*

### Usage dashboard

**Admin → Usage** shows how much Plenum is used: the number of **sessions** (runs of presentations), **participants** who joined and **active presenters** (people who started at least one session) per unit and per day, week or month, with a column chart, a table per period, a table per unit and a detailed table per unit and period. Pick the dates (at most two years), the interval and a unit (the unit includes all units below it).

* Global administrators see every unit, including presentations whose owner has no unit (*No unit*). **Unit admins** see only their own units.
* Only totals are shown: no names, presentations or answers. Participants are counted per presentation they joined, so someone joining two presentations counts twice, and only for as long as results are kept (\`privacy.retention_days\`, retention per presentation).
* **Download CSV** or **Download Excel** exports the same figures; each export is audited (\`admin.usage_export\`) with the date range and scope.

### Exam mode (participant sign-in)

By default nobody needs an account to take part. For an exam or a binding vote where each person may answer only once, a presentation can require participants to sign in with the organisation's single sign-on (it needs OIDC to be configured, see [CONFIG.md](CONFIG.md#authoidc)).

1. In the editor, under **Who can take part**, choose **Only people who sign in with the organisation's account (exam mode)**.
2. Optionally list **allowed e-mail domains** (for example \`elev.school.se\`) and/or **identity provider groups** (one per line, for example a class group ID). If you set both, both must match.
3. Participants scan the QR code as usual. The join page tells them why they must sign in, what is shared and what is not stored, and offers **Continue with …**. After signing in they come back to the presentation and answer as usual.

Exam mode always uses durable receipts: a participant sees **"Your answer is saved"** only after the answer is stored in the database, even if the server is set to fast receipts. For a binding vote without sign-in, tick **Confirm answers only once they are saved** under **Who can take part**. If you run the server yourself, keep \`live.durability: durable\` (the default) and, for PostgreSQL or MySQL, the default commit settings; see [CONFIG.md](CONFIG.md#live).

Plenum stores neither their name nor their e-mail address, only a pseudonym that is the same for one person in this presentation and different in every other one. Signing in on another phone continues the same answers. Results and exports look like any other poll. People outside the allowed domains or groups see "Your account is not allowed to take part". Switching back to **Anyone with the code** removes all restrictions. See [SECURITY.md](SECURITY.md#exam-mode-participant-sign-in) for the privacy details to put in your record of processing.

The sign-in step in short: the phone sends the participant to the organisation's identity provider, which sends them back to Plenum. Plenum checks the domain and groups, keeps only a pseudonym for this presentation, and lets the phone join.

\`\`\`mermaid
sequenceDiagram
  accTitle: Exam-mode sign-in
  accDescr: The participant opens the join link, is sent to the identity provider to sign in and comes back to Plenum, which checks the domain and groups and keeps only a pseudonym; then the participant joins and answers as usual.
  actor A as Participant (phone)
  participant S as Plenum server
  participant I as Organisation sign-in (OIDC)
  A->>S: Open the join link or scan the QR code
  S-->>A: "Sign in to take part" and what is shared
  A->>S: Continue with …
  S-->>A: Redirect to the identity provider
  A->>I: Sign in
  I-->>A: Redirect back with a one-time code
  A->>S: Return from sign-in
  S->>I: Exchange the code, read e-mail and groups
  S->>S: Check domain and groups, derive the pseudonym, store nothing else
  S-->>A: Signed participant cookie, back to the presentation
  A->>S: Join and answer as usual
\`\`\`

<p>
<img src="screenshots/usage/phone-exam-sign-in.png" width="240" alt="The sign-in page of an exam-mode presentation on a phone: a lock icon, Sign in to take part, the title Chemistry 2: end-of-term test, why sign-in is needed, a box What is shared explaining that only accounts in students.example.org are admitted and that name and e-mail address are not stored, and a button Continue with Example SSO.">
</p>

*What participants see before they sign in to an exam-mode presentation.*

### Learning platforms (LTI 1.3)

With \`lti.enabled: true\`, **Admin → LMS (LTI)** connects Moodle, Canvas, Brightspace, Blackboard and other LTI 1.3 platforms: it shows the URLs and JSON to paste into the platform, creates one-time dynamic registration links, rotates the signing key and lists the registered platforms. For each platform you choose the unit for new teacher accounts, what the course's teachers may do with linked presentations, whether names and e-mail addresses are stored, whether teachers may be linked to existing accounts by e-mail and whether teachers may see the course roster. Step-by-step instructions for Moodle and Canvas are in [INTEGRATIONS.md](INTEGRATIONS.md#lms-lti-13). Plenum is not 1EdTech-certified.

### Compliance

Configured under \`compliance\` ([CONFIG.md](CONFIG.md#compliance)); see [SECURITY.md](SECURITY.md#compliance-gdpr-legal-hold-and-audit-integrity) for the guarantees.

* **Your data:** **Account → Your data** downloads a ZIP with everything Plenum stores about your account: profile, sessions, presentations, sharing, folders, images and the audit entries about you, as JSON plus a readable summary. Administrators export any account with **Export data** in **Admin → Users**; that export is audited. Participants can tap **Download my answers** on the participant page to get what they answered, as long as the join code still works; **More formats** next to it gives the same answers as a PDF, Word, RTF, SVG or JPG file.
* **Legal holds (Admin → Legal holds):** place a hold on a presentation (by its ID, the last part of the editor address) or on an account, with a reason and a case reference. While the hold is active, nothing it covers can be deleted, erased or purged by retention, and attempts are refused. A hold on an account also covers that person's presentations. Release it with a reason; released holds stay listed.

  ![The Legal holds tab: a form to place a hold on a presentation or an account with its id, a reason and a case reference; below, an active hold on All-staff meeting, December with the reason Records request about the December staff meeting, case reference CASE-2026-041, the date and a Release button.](screenshots/usage/admin-legal-holds.png)

  *An active legal hold. Tick “Show released holds” to see earlier ones.*

* **Trash (Admin → Trash):** with \`deletion.soft_delete\`, deleted presentations and accounts wait here for \`trash_days\` before they are removed for good. **Restore** brings them back; **Delete now** removes them at once. Presenters see their own deleted presentations on their **Account** page and can restore them.
* **Approvals (Admin → Approvals):** with \`deletion.four_eyes\`, deleting an account or erasing results is sent for approval instead of happening at once. Another administrator approves or rejects it; you can withdraw your own request. Unanswered requests expire.
* **Audit integrity (Admin → Audit integrity):** checks that the hash chain of the audit log is intact, and shows the first broken link if not. **Export signed audit log** downloads the log with a signed manifest; check it offline with \`plenum audit verify\`.

### Monitoring

* **System overview:** **Admin → Overview** shows version, uptime, database, live sessions and participants, the write queue, memory, the sandbox status (Landlock and seccomp), and the SAML and SCIM status. The **Rate limits** tile says whether limits are off, *per-node only*, *shared through Redis*, or on *per-node fallback* because Redis is unreachable, with the number of checks, Redis errors and per-node decisions on this node and the last Redis error with its time.
* **Health and metrics endpoints:** \`/healthz\` (liveness), \`/readyz\` (database), \`/metrics\` (Prometheus).

---

## Command line reference

\`\`\`
plenum [serve] [-config FILE] [-dev] [LISTEN FLAGS]
                                       run the server (default command)
plenum user add -email E [-role R] [-name N] [-password | -password-file F | -generatepassword]
                                       create an operator account
plenum user list [-role R] [-json]     list operator accounts
plenum migrate                         apply database migrations and exit
plenum audit verify FILE [-pubkey KEY] verify a signed audit export (hash chain + Ed25519 signature)
plenum audit keygen -out FILE          create an Ed25519 audit signing key (FILE.pub holds the public key)
plenum config check [LISTEN FLAGS]     validate the configuration and exit
plenum config print [LISTEN FLAGS]     print the effective configuration (secrets redacted)
plenum settings list                   list the settings changed in Admin → Settings
plenum settings reset [KEY...]         drop changes made in Admin → Settings (all, or the keys or sections named)
plenum healthcheck [-url URL] [-address HOST] [-port N]
                                       exit 0 if /healthz answers (for container health checks)
plenum version [-json]                 version, source commit, build date and Go toolchain
plenum help [COMMAND [SUBCOMMAND]]     help for every command and its flags
\`\`\`

* **Help:** \`plenum help\`, \`plenum -h\` or \`plenum --help\` lists the commands. \`plenum help user add\`, \`plenum user add -h\`, \`-help\`, \`--help\` or \`plenum user add help\` shows one command with its flags; \`plenum user -h\` lists the subcommands of \`user\`. Help goes to standard output and exits with 0. A wrong flag prints one line with the error and a pointer to the help, and exits with 1; an unknown command exits with 2.
* **\`user add\`:** the role defaults to \`presenter\` (\`admin\`, \`presenter\` or \`analyst\`). Use at most one password option:
  * \`-password\` asks for the password on the terminal, twice and without showing it, and asks again (up to three times) if it is too short, too common or the two do not match. When standard input is not a terminal, it reads the first line instead: \`printf '%s\\n' "$PW" | plenum user add -email ada@example.org -password\`.
  * \`-password-file FILE\` reads the first line of FILE.
  * \`-generatepassword\` (also \`-genpw\` or \`-genpwd\`) generates a random 20-character password and prints it once as \`password: …\`.
  * Without one, the password comes from the \`PLENUM_PASSWORD\` environment variable, or is generated and printed as with \`-generatepassword\`.

  A password is never accepted as a command-line value (\`-password secret\` is refused), because other users of the machine could see it in the process list and it would stay in the shell history.
* **\`user list\`:** one line per account with e-mail, name, role, whether multi-factor authentication is on, status (\`active\`, \`disabled\`, or \`locked\` after too many failed sign-ins) and the last sign-in in UTC. \`-role\` lists one role only; \`-json\` prints a JSON array (\`email\`, \`name\`, \`role\`, \`mfa\`, \`status\`, \`sso\`, \`created_at\`, \`last_login\`) for scripts. Password hashes and MFA secrets are never shown.
* **\`-config\`:** every command except \`audit\`, \`healthcheck\` and \`version\` accepts \`-config\`, and otherwise uses \`$PLENUM_CONFIG\` or \`./plenum.yaml\`.
* **\`audit verify\`:** prints the number of entries, the sequence range and whether the signature is valid, or the first broken link (exit status 1). Without \`-pubkey\`, the key in the manifest is used and the output says the key is not pinned. It also accepts a bare \`audit.jsonl\` (chain only). \`audit keygen\` refuses to overwrite an existing file.
* **\`version\`:** the first line is \`plenum <version>\`; then the source commit (with \`(modified)\` for a build from a dirty tree), the build date (the commit time) and the Go version and platform. Compare the commit with the release tag after an upgrade; see [RELEASES.md](RELEASES.md#verify-a-download) and [UPGRADING.md](UPGRADING.md).
* **\`migrate\`:** applies pending migrations and prints the schema version. A binary refuses to run against a schema newer than it knows (after a downgrade); see [UPGRADING.md](UPGRADING.md#database-migrations).
* **\`settings reset\`:** the escape hatch when a change in **Admin → Settings** locked administrators out or keeps the server from working. Without keys it drops every change; with keys (\`auth.oidc\`, \`mail.host\`) only those. Running servers apply it within a few seconds (restart-only keys at their next restart); it is audited as \`settings.update\`. \`settings list\` shows what was changed (secrets as \`(secret)\`).
* **\`healthcheck\`:** the \`-url\` default is \`http://127.0.0.1:8080/healthz\`. \`-address\` and \`-port\` replace the host and port in that URL, e.g. \`plenum healthcheck -port 9000\`.

### Listen address and port

\`serve\`, \`config check\` and \`config print\` accept these flags. They override \`server.listen\` and \`server.public_url\` from the configuration file:

| Flag | Example | Effect |
|---|---|---|
| \`-listen HOST:PORT\` | \`-listen 0.0.0.0:8080\`, \`-listen [::]:8443\`, \`-listen :9000\` | Replaces \`server.listen\`. An empty host means all interfaces. |
| \`-address HOST\` | \`-address 0.0.0.0\`, \`-address ::\`, \`-address 192.0.2.10\` | Changes only the address and keeps the configured port. |
| \`-port N\` | \`-port 9000\` | Changes only the port and keeps the configured address. \`0\` picks a free port; the chosen address is logged. |
| \`-public-url URL\` | \`-public-url https://live.example.org\` | Replaces \`server.public_url\`, which is used for join links and QR codes. |

\`-listen\` can't be combined with \`-address\` or \`-port\`. If only the port changes and \`server.public_url\` points at \`localhost\` or \`127.0.0.1\` on the old port (the development default), the public URL follows the new port so QR codes keep working. Any other public URL is left as is.

\`\`\`bash
./bin/plenum serve -dev -port 9000                      # http://localhost:9000
./bin/plenum serve -config plenum.yaml -address 0.0.0.0 # all interfaces, configured port
./bin/plenum config print -listen 0.0.0.0:443 -public-url https://live.example.org
\`\`\`

Load testing is covered in [TESTS.md](TESTS.md#load-testing).
`;export{e as default};