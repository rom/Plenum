# Using Plenum

Plenum lets you run live polls, word clouds, quizzes, scales, rankings, surveys and anonymous Q&A. It works in classrooms, trainings, workshops, all-hands meetings and remote meetings. Participants join from any browser with a code or QR code. There is no app to install and no login, ever.

- [Quick start](#quick-start)
- [Your first presentation in under a minute](#your-first-presentation-in-under-a-minute)
- [The three views](#the-three-views)
- [Presenting](#presenting)
- [Participating](#participating)
- [Question types](#question-types)
- [Quiz](#quiz)
- [Q&A and moderation](#qa-and-moderation)
- [Self-paced surveys](#self-paced-surveys-audience-pace)
- [Results and export](#results-and-export)
- [Turning slides into questions, and conversations into slides](#turning-slides-into-questions-and-conversations-into-slides)
- [AI assistant (optional)](#ai-assistant-optional)
- [Importing questions](#importing-questions) (CSV, Excel, Kahoot, Mentimeter, Markdown)
- [Templates](#templates)
- [Branding, themes and layouts](#branding-themes-and-layouts)
- [Languages](#languages)
- [Administration](#administration)
- [Command line reference](#command-line-reference)

---

## Quick start

### From a binary

```bash
make build                       # builds web/ and bin/plenum (static, CGO_ENABLED=0)
./bin/plenum serve -dev          # SQLite in ./plenum.db, http://localhost:8080
```

With `-dev`, if no users exist yet, Plenum creates an administrator account and prints its credentials once:

```
  Development admin created:
    e-mail:   admin@localhost
    password: xKaROEF9UdU99g_h
```

Open <http://localhost:8080/login> and sign in.

### With Docker

```bash
docker build -f deploy/docker/Dockerfile -t plenum .
docker run --rm -p 8080:8080 -v plenum-data:/var/lib/plenum \
  -e PLENUM_CONFIG=/etc/plenum/plenum.yaml plenum
```

Docker Compose files for PostgreSQL and MariaDB are in `examples/`, and sample configurations are in `config/`. See [CONFIG.md](CONFIG.md) for every setting.

### On macOS (development)

Everything builds and runs natively on macOS. Linux sandboxing (Landlock and seccomp) is skipped automatically: leave `hardening.landlock` and `hardening.seccomp` at `best_effort`.

```bash
make dev    # Go server on :8080 + Vite dev server with hot reload
```

### Production

Run behind a TLS-terminating reverse proxy (nginx, Caddy, HAProxy) with the hardened systemd unit in `deploy/systemd/`. Set at least:

* `server.public_url` to your HTTPS address
* `auth.cookie_secure: true`
* `server.trusted_proxies`

On Kubernetes, use the Helm chart or the kustomize manifests instead; see [KUBERNETES.md](KUBERNETES.md).

If your reverse proxy buffers responses, disable buffering for `/api/v1/live/` and `/api/v1/presentations/*/live/stream` (`proxy_buffering off;` in nginx). Plenum already sends `X-Accel-Buffering: no`.

---

## Your first presentation in under a minute

1. Open the **dashboard** and click **New presentation**. You get one multiple-choice question that is ready to edit.
2. Type your question, edit the three options (Enter adds another), and pick a chart.
3. Click **Present**. The presenter console opens, and the big-screen view opens in a second window or tab.
4. Participants scan the QR code, or go to your Plenum address and type the six-digit code.

The defaults are designed so you rarely need to touch the settings.

---

## The three views

| View | Who | What |
|---|---|---|
| **Editor** | presenter | Slide list, question editor with a live preview of both the phone view and the big-screen view, plus settings, theme and branding. Changes save automatically. |
| **Presenter console** | presenter (laptop) | Exactly what participants see right now, the next slide, speaker notes, response counts, online count, moderation queues and all controls with keyboard shortcuts. |
| **Big screen** | projector / shared screen | Very large text, high contrast, the join bar with code and QR, and animated results. Never shows notes or moderation queues. |
| **Participant** | everyone (phone) | One thing per screen, large tap targets, clear confirmation. |

The presenter console and the big screen are separate windows. You keep control on your laptop while the projector shows only what the audience should see.

### Undo and redo in the editor

Every change in the editor can be undone: adding, deleting, moving, duplicating and hiding slides, changing a question type, editing text and options, and changing design or settings.

* **Undo:** `Ctrl+Z` (`Cmd+Z` on a Mac) or the ↶ button next to the save status.
* **Redo:** `Ctrl+Shift+Z` (`Cmd+Shift+Z`), `Ctrl+Y`, or the ↷ button.
* Typing in one field is undone in chunks: keystrokes in the same field without a pause of more than about a second form one step. Slide operations are always their own step.
* The last 100 steps are kept while the editor is open. Undo and redo save automatically like any other change, and screen readers announce what was undone ("Undone: delete slide").
* The shortcuts also work while the cursor is in a text field; they undo the whole step rather than single characters.

### Hiding slides

Tick **Hide this slide** in the editor to keep a slide in the deck without showing it, for example a backup question or an answer slide you only need sometimes. Hidden slides are dimmed and marked with a crossed-out eye in the editor and the presenter console.

* *Next* and *Previous* (and the clicker) skip hidden slides, and *Up next* shows the next visible slide.
* In audience pace, hidden slides are not offered to participants.
* You can still click a hidden slide in the presenter console's slide list to show it on purpose.
* Hidden slides are exported and imported with the presentation (`hidden: true` in YAML).

### Folders and tags on the dashboard

* **Folders:** click **New folder** above your presentations, then use the folder button on a presentation card to file it. Folders are flat (no folders inside folders) and personal: nobody else sees them, and administrators who view everyone's presentations still see only their own folders. Deleting a folder keeps its presentations; they become unfiled.
* **Tags:** in the same dialog, enter up to 10 comma-separated tags (letters, digits, spaces, `-`, `_` and `.`, at most 32 characters each). Tags are stored in lower case and belong to the presentation.
* **Filter and search:** click a folder (or *No folder*) and a tag to narrow the list; the search box matches titles, join codes and tags. Duplicating a presentation keeps its tags and folder.

### Editing together

Several people can have the same presentation open in the editor at once: the owner, editors and co-owners edit, viewers follow along read-only.

* **Who is here:** the round initials next to the title show everyone else who has the presentation open. Click them for a list with each person's name and the slide they are on; editing and view-only people are marked in words, not only by colour. Screen readers announce politely when someone joins or leaves.
* **Saving merges:** every save sends only what you changed (slides, their order, and settings) together with the version you started from. Changes to different slides are combined automatically, and slides you have not touched are refreshed with your colleagues' edits as soon as they save.
* **Conflicts:** only when you and someone else changed *the same slide* (or both changed the presentation settings) does a dialog appear: *"Ann changed this slide"*, showing both versions. Choose **Keep mine** or **Take theirs** per slide. Either choice is one step in undo history, so you can undo it.
* **"X is editing this slide":** while you work on a slide, others see a pencil badge on it in the slide list and a note in its properties. This is a *soft lock*: a reminder, never a block. It lasts while the editor is open and active, and expires on its own about 20 seconds after the person moves on, closes the tab or loses their connection.
* **Viewers** see the editor read-only, with live updates as others save, and can switch slides to read them.

### Side by side with PowerPoint, Teams or Zoom

* **In the room:** put the big-screen window on the projector (press `F` for full screen). Switch between it and PowerPoint with Alt-Tab or Cmd-Tab. Keep the presenter console on your laptop screen.
* **Remote (Teams, Zoom, Meet):** share only the big-screen *window*. Participants answer on their phones or in another browser tab. The join code and QR code are always visible on the shared screen.
* **Embedding:** **Embed link** in the presenter console gives a read-only big screen for iframes, and Plenum has a PowerPoint add-in, a Google Slides add-on and Teams and Zoom meeting apps; see [INTEGRATIONS.md](INTEGRATIONS.md).

---

## Presenting

Presenter controls:

* **Next / previous question:** the server holds the presentation state. A phone that joins late or reconnects immediately sees the current question.
* **Hide results until you reveal them:** set *hide results* for the whole presentation, or toggle results per slide.
* **Lock voting:** freezes results while you discuss them.
* **Voting timer:** give any interactive question except a quiz a timer (10 seconds to 30 minutes) in the editor. In the console, **Start timer**, **Pause timer**, **+30 s** and **Reset timer** control it; the countdown is shown on the big screen, in the console and on every phone. When it reaches zero the server closes voting automatically, even if your laptop is offline. **+30 s** or **Restart timer** afterwards reopens voting. Timers apply in presenter pace only; quiz time limits work as before.
* **Reset:** starts a new round for the current slide. Earlier answers are archived, not shown.
* **Start / stop:** before you start, and after you stop, participants see "Waiting for the presenter".

### Keyboard shortcuts (presenter console and big screen)

| Key | Action |
|---|---|
| `→`, `Space`, `PageDown` | Next slide |
| `←`, `PageUp` | Previous slide |
| `R` | Show / hide results |
| `L` | Lock / unlock voting |
| `H` | Hide / show the join bar (code and QR) |
| `F` | Full screen |
| `Q` | Open the Q&A panel |
| `T` | Start / pause the voting timer |
| `C` | Projector mode on / off (high contrast on the big screen) |
| `+` / `-` | Larger / smaller text on the big screen (80–160 %) |
| `?` | Show all shortcuts |

Press `?` in the presenter console to see the bindings for your version.

Presentation clickers that send PageUp and PageDown work out of the box.

### Projector mode and text size

Projectors in bright rooms wash out colours. The **Big screen** card in the presenter console has:

* **Projector mode:** the big screen switches to a high-contrast variant of the current theme: a solid white (or, for dark themes, black) background with no gradient, pattern or background image, black (or white) text, muted text and every chart colour darkened or lightened until they meet at least 7:1 (text) and 4.5:1 (charts, buttons) contrast, thicker chart lines and outlined bars. Custom brand colours are ignored while it is on, because they are not contrast-checked.
* **Text size:** 80–160 % in steps of 10 for all text on the big screen.

Both are saved with the presentation and reach every open big screen at once. On the big screen itself press `C` to toggle projector mode and `+` / `-` to change the text size.

### Phone remote

Click **Phone remote** in the presenter console and scan the QR code with your phone. The phone shows big **Previous / Next** buttons, start/stop, show/hide results, close voting, reveal and restart timer for quizzes, the slide title, your speaker notes, the next slide, the number of participants online, and the audience questions with **Approve**, **Mark answered** and **Hide**. Destructive actions (reset, delete) stay in the console.

* The link is personal: it acts as you, for this one presentation only, and is valid for 12 hours (`auth.remote_ttl`). If your account is disabled or loses the right to present, the link stops working at once.
* **Revoke all remote links** in the same dialog invalidates every remote link of the presentation immediately (also after a server restart). Create a new one afterwards.
* The secret part of the link is after `#`, so it never reaches server logs; the phone removes it from the address bar after opening. Every action from the phone is written to the audit log with `"via": "remote"`.

---

## Participating

1. Scan the QR code, or open the address and type the code. `123 456` and `123-456` both work.
2. Answer with one tap.
3. You see **"Your vote is registered"**, and then **"Waiting for the next question"**. You never see an empty screen.

Participant details:

* **Anonymity:** participants are anonymous by default (presentations in [exam mode](#exam-mode-participant-sign-in) ask you to sign in first and then use a pseudonym). A random identifier is stored in the browser so that a reload or a flaky connection does not lose your vote, and so you cannot vote twice.
* **Changing your answer:** you can change multiple-choice, image choice, scale, ranking, points, number, slider, matrix, pin and form answers until the presenter locks voting (number guesses and sliders with a target also close when the answer is revealed). Quiz answers are final.
* **Bad connections:** on poor Wi-Fi the page reconnects automatically, and **no answer is lost**. Every answer, question, upvote and nickname is first saved on the phone (in the browser's IndexedDB) and then sent.
  * While an answer waits, the phone shows **"Saved on your phone"** and "It will be sent when you're back online". A small counter next to the connection indicator shows how many answers are waiting. When the server confirms, the screen changes to **"Your vote is registered"**.
  * Saved answers are sent in order as soon as the connection returns, when the page is opened or reloaded, when the phone wakes up, and otherwise with growing pauses (1 s up to 30 s). Closing the tab or restarting the phone does not lose them: they are sent the next time the page is opened.
  * The server recognises a resent answer, so a word-cloud entry or a question is never counted twice.
  * An answer that can no longer be accepted is discarded with a short message such as "Your answer was not sent: the question is no longer open." This happens when the presenter has moved on, locked voting or stopped the presentation, when the quiz time ran out, or when the answer was rejected. Saved answers older than 12 hours are discarded too.
  * In private browsing, or when the phone's storage is full, the queue lives only in the open page, and the phone says "Keep this page open until it has been sent."
  * Emoji reactions are best-effort and are not queued.
* **Install and offline:** Plenum can be installed as an app ("Add to home screen"). After the first visit the phone keeps the participant page itself, so a participant who loses the connection and reloads still sees the last question and the answers waiting on the phone, and can keep answering into the queue. Presenter and admin pages are never served from this offline copy. Without any saved copy the phone shows a short "You are offline" page.

---

## Question types

| Type | Participant does | Big screen shows | Options |
|---|---|---|---|
| **Multiple choice** | Picks one option (or several with *multi-select*) | Animated bars, columns, donut, pie or dots | 1–30 options, optional images, `max_choices` |
| **Image choice** | Taps a picture (or several with *multi-select*); each picture is a button named by its alt text, so it works with a keyboard and screen readers | Bars or columns with a thumbnail of each picture | 2–12 pictures, each with required alt text and an optional caption; `max_choices` |
| **Word cloud** | Types up to N short words | A word cloud that grows as words arrive; repeated words get bigger | `max_entries` 1–10 (default 3), `max_length` 1–50 (default 25) |
| **Open text** | Writes free text answers | Live cards or a list, newest first | `max_entries` 1–10, `max_length` up to 1000 |
| **Scale** | Rates one or more statements on a slider | Average and distribution per statement | Range 0/1 to 2–10, end labels ("Not at all" / "Completely") |
| **Ranking** | Orders items by preference | Items sorted by score (Borda count) with average position | 2–20 items |
| **100 points** | Shares a budget of points between options with −/+ buttons or by typing; any total from 1 up to the budget is accepted | Options sorted by average points per person | 2–20 options, budget 10–1000 (default 100) |
| **Number guess** | Types a number or uses a slider | Answers, mean, median, range and a histogram; after **Reveal answer**, the correct value with its bar highlighted | `min_value`/`max_value`/`step` (default 0–100, step 1), unit, optional `correct_value` (hidden until revealed; guesses close at the reveal) |
| **Slider with target** | Drags a slider (or uses the arrow keys) between labelled ends and sends the value | Answers, mean and median over a histogram of the whole range with mean/median markers; after **Reveal answer**, the target, a band for the tolerance, the mean absolute error and the share of answers within the tolerance | `min_value`/`max_value`/`step`, unit, end labels, optional hidden `correct_value` (the target) and `tolerance` (default 5 % of the range); answers close at the reveal |
| **2×2 matrix** | Places each item on a board (tap, drag, arrow keys, or a pair of sliders) | Average position of each item on the four quadrants | 1–20 items, axis labels, four quadrant labels |
| **Pin on image** | Taps a spot on the slide image (or a blank grid); arrow keys move a pin | Heat map and dots over the image | `max_pins` 1–10, the slide image |
| **Form** | Fills in 1–30 fields: short/long text, number, e-mail, single/multiple choice, yes/no checkbox, date, rating 1–5; required fields are marked | Per field: bars for choices, yes/no and ratings, min/average/max for numbers, a scrollable list for text. E-mail addresses only appear in the export | Field label, kind, required, help text, options, limits |
| **Yes/No** | Taps *Yes* or *No* (or *Don't know*, when offered) | Columns or bars like multiple choice | `dont_know`, editable labels (defaults in the presentation's language), skip logic on the answer |
| **Net Promoter Score** | Picks 0–10 on a row of radio buttons ("How likely are you to recommend…") | The score (% promoters 9–10 minus % detractors 0–6, from −100 to +100), the split into detractors, passives and promoters, the mean and a 0–10 histogram | End labels; skip logic on a range such as 0–6 |
| **Fill in the blanks** | Completes a sentence: one labelled text box per blank, inline in the sentence | One word cloud per blank (horizontal, mixed or vertical words), with an accessible table each | `cloze`: the sentence, with `___` (three or more underscores) for each of 1–10 blanks; `max_length` per blank 1–100 (default 40) |
| **Categorise** | Puts each item into one of the groups (a radio group per item: works with arrow keys, screen readers and touch) | A table: for each item, the share of people who put it in each group | 2–6 groups (`categories`), 2–20 items (`options`) |
| **Quiz** | Answers against a timer: picks an option, says true or false, types the answer, puts items in order, guesses a number, matches pairs, sorts items into groups or writes a graded answer (see [Quiz](#quiz)) | Countdown, then the correct answer, the distribution and the explanation | 5–300 s (graded: up to 900 s), points, `quiz_kind`, `explanation` |
| **Leaderboard** | – | Top 10 by quiz score | – |
| **Q&A** | Asks and upvotes questions | The most upvoted questions | moderation |
| **Content** | Reads (and sees the chart, if any) | Heading, text, image and an optional data chart | `data_chart` (see below) |

Image choice and the slider are not quiz questions (the quiz already supports images on its options).

Points, number, slider, matrix, pin and form answers can be changed (a form can be edited and resubmitted) until voting is locked. Form text answers go through the profanity filter; with *Approve open answers* on, they are kept off the big screen and phones and shown only on the results page and in the export. The export has an extra sheet per form with one column per field.

Word-cloud entries are normalised: case is lowered, punctuation is trimmed, and invisible characters are removed. "Fika!" and "fika" therefore count as the same word.

**Word direction in clouds.** Word clouds and the per-blank clouds of *Fill in the blanks* have a **Word direction** setting (`cloud_layout`): *Horizontal*, *Mixed* (the default, about 30 % of the words vertical) or *Mostly vertical* (about 60 %). Vertical words are always turned 90° the same way and read from bottom to top; the most frequent word always stays horizontal. Which words are vertical depends only on the word and the slide, so the big screen, the phones and the PDF and PowerPoint exports agree, and words keep their direction as the cloud grows. Words never overlap (the layout tests the rotated box of every word); a word that does not fit is counted under "+ N more" in the exports. The table for screen readers under every cloud stays horizontal, and with *reduce motion* turned on in the operating system words appear without animation.

**Shuffled options.** Turn on **Shuffle options for each participant** (`shuffle`) on multiple choice, image choice and choice quiz slides to show every participant the options in their own order. The order is fixed per participant and slide (it does not change on reload), the big screen keeps the order from the editor, and answers and results always use the original options, so exports and analytics are unaffected. Quiz options keep their colour and shape when shuffled.

Yes/No and NPS answers can be changed until voting is locked, like multiple choice. Fill-in-the-blanks answers go through the profanity filter; with *Approve open answers* on, the blank clouds are kept off the big screen and phones and shown only to the presenter, on the results page and in the export.

### Video on slides

Any slide except the leaderboard can have a video (**Video** in the slide editor):

* **Upload** an MP4 or WebM file (up to `media.video.max_bytes`, 50 MB by default). Plenum stores it as is and does not convert it, so use a format browsers play, such as H.264/AAC MP4. Add **captions** as a WebVTT (`.vtt`) file and give their language code (`en`, `sv`, …).
* Or **paste an address** from YouTube, Vimeo or a PeerTube instance. Embeds are **off until an administrator enables** each provider (see [CONFIG](CONFIG.md#video)); the editor says when a provider is not enabled. YouTube videos use the privacy-enhanced `youtube-nocookie.com` player, Vimeo the "do not track" player.
* Give the video a **title**: it names the player for screen-reader users.

On the big screen the video sits next to the question (or fills a content slide). The presenter starts it with **Play video**, and **Pause video** / **Restart** keep every open big screen in step; screens follow the server clock and correct drift of more than two seconds. Nothing ever plays on its own. If the screen's browser refuses sound before anyone has clicked the page, the video plays muted with a **Turn sound on** button.

Phones do **not** get the video unless you tick **Also offer the video on phones**. Even then a phone downloads nothing until the participant presses play (`preload="none"`), and an embed is loaded only after the participant taps *Load video from …*, which says it connects to that provider.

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
| Table | The exact numbers | all series |

**Editing data.** The grid works like a small spreadsheet: rows are labels (categories, months, slices, funnel steps), columns are series. *Enter* moves down and adds a row at the end; *Add row* / *Add series* grow the table (up to 50 rows and 8 series). Set a *unit* (`%`, `kr`, `$`, `MSEK`…) to show it with every value, fix the axis with *Axis from / to*, and hide value labels or the legend when a slide gets crowded.

**Pasting from Excel, Numbers or Google Sheets.** Copy a block of cells and paste it into any grid cell (or into *Paste from Excel or Google Sheets*). The first column becomes the labels and, if the first row is text, it becomes the series names. Tab, comma and semicolon separated text and "quoted" cells are understood. *Copy data* puts the table on the clipboard as tab-separated text for the way back.

Numbers are read with this rule, so both Nordic and English spreadsheets work:

* spaces (also no-break and thin spaces), `'` and `_` group digits and are ignored: `1 234,5` → 1234.5;
* a trailing `%`, a currency sign (`$ € £ ¥`, `kr`) and accounting brackets `(120)` → −120 are understood;
* if both `.` and `,` occur, the **last** one is the decimal separator: `1,234.5` and `1.234,5` → 1234.5;
* a single `,` is a **decimal comma** (`1,5`, `0,125`, `12,50`) – except when exactly three digits follow a 1–3 digit integer part, which is read as a thousands separator: `1,500` → 1500;
* several `,` or several `.` are thousands separators: `1,234,567`, `1.234.567`;
* a single `.` is always a decimal point: `1.500` → 1.5.

Cells that are empty or not numbers become 0.

**On the big screen** charts are drawn as SVG in the theme's chart colours and font, with large labels, nice round axis ticks and short animations (none when the viewer prefers reduced motion). Participants see the same chart on their phones. Every chart carries a hidden data table for screen readers; lines and legends use different marker shapes, slices are labelled with percentages, and colours beyond the sixth series are hatched so colour is never the only cue.

---

## Quiz

* Entering a quiz slide starts the timer on the server. Phones show the same countdown, corrected for clock skew.
* **Scoring:** a correct answer earns between 100 % (instant) and 50 % (at the deadline) of the slide's points. A wrong answer earns 0. Each participant can answer once. Partly correct answers (below) earn the same share of the speed-weighted points: *points × credit × (1 − 0.5 × time used / time limit)*.
* **Reveal:** results are revealed automatically when time is up. You can also reveal early (`reveal`) or restart the timer. Until the reveal, nothing on the phones or the big screen gives the answer away (correct options, accepted answers, the correct order, pairs, groups, numbers and explanations are all held back by the server).
* **Explanation:** every quiz question can have an optional **Explanation** (`explanation`, up to 1000 characters). It appears on the big screen and the phones after the reveal, and in the Excel, CSV, PDF and PowerPoint exports.
* **Leaderboard:** add a *Leaderboard* slide. Enable *nicknames* so participants can pick a name. Otherwise they get friendly pseudonyms such as "Brave Otter".

### Quiz types

Choose the **Quiz type** (`quiz_kind`) in the editor. Every type uses the same timer, reveal, speed bonus, teams and leaderboard.

| Type | `quiz_kind` | Participant does | Correct when | Partial credit |
|---|---|---|---|---|
| **Multiple choice** | *(empty)* | Picks one of 2–8 options | The option is marked correct | – |
| **True or false** | `true_false` | Picks *True* or *False* (labels in the presentation's language) | It matches `correct` (`true` or `false`) | – |
| **Type the answer** | `type_answer` | Types a short answer | It matches one of up to 20 `accepted` answers, ignoring case, accents (é = e, ø = o, æ = ae), punctuation and extra spaces. With `fuzzy` on, small typos count too: one wrong letter from four letters, two from eight | – |
| **Correct order** | `order` | Moves 2–10 items up and down (buttons; every move is announced to screen readers). Phones get the items shuffled | All items are in the order of the editor | With `partial_credit`: the share of items in the right place |
| **Closest number** | `number` | Types a number or uses a slider | It is within `tolerance` of `correct_value` (default: exactly) | Always: full points within the tolerance, then linearly fewer down to 0 at a quarter of the range further away |
| **Matching pairs** | `match` | Chooses the partner of each of 2–8 items from a radio group (keyboard, screen reader and touch); a partner used twice moves to the newer choice | Every pair is right | With `partial_credit`: the share of right pairs |
| **Sort into groups** | `categorize` | Puts each of 2–20 items into one of 2–6 groups | Every item is in its group | Always, per item |
| **Graded free text** | `graded` | Writes a longer answer (up to `max_length`, default 500 characters) | You grade it (below) | You choose the points |

Phones never see which partner belongs to which item in a matching quiz (the partners have random ids for each session) or the correct order before the reveal.

**Grading free-text answers.** Answers that match one of the optional `accepted` answers (same matching as *Type the answer*, including `fuzzy`) are graded *correct* automatically and earn the speed bonus. All other answers wait in the presenter console's **Grading** tab, newest first, without names. For each answer choose **Correct** (the slide's points), **Partly** (1 to points − 1) or **Incorrect** (0), add an optional comment and save; you can change a grade at any time, also after moving on. Manual grades do not include a speed bonus. The leaderboard, team scores, the results page and the exports update as you grade. After the reveal each participant sees their verdict, points and your comment on the phone. Graded answers never appear on the big screen. Every grade is written to the audit log.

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

---

## Q&A and moderation

* Turn on **Q&A** in the settings. Participants can ask questions on any slide. A *Q&A* slide shows the questions on the big screen.
* Participants upvote questions. The list is sorted with unanswered questions first, then by votes.
* **Q&A moderation:** new questions wait in the presenter's queue until approved. You can mark questions *answered*, *hide* them, or delete them.
* **Text moderation:** word-cloud and open-text entries are held in the same way.
* **Profanity filter:** covers English, Swedish, Norwegian, Danish and Finnish, and handles leetspeak, look-alike characters and spaced-out letters.
  * `mask` (the default) replaces offensive words with `f***`. In word clouds, offensive words are hidden entirely.
  * `block` asks the participant to rephrase.
  * The administrator can add or allow words in the configuration.
* **Hide a word:** hide a single word from a live word cloud with one click.

### Smarter word clouds and themes

* **Merge similar words** (per word cloud slide in the editor, or live in the presenter console's *Word cloud* tab) counts "Climate", "climates" and "climte" as one word. It runs locally, without any AI service, and always gives the same result:
  * capital letters, accents (é → e, å → a, ö → o, æ → ae, ø → o), hyphens and apostrophes are ignored; emoji are kept;
  * a few plural endings are removed in the presentation's language, only from words of four or more letters and always leaving three: English *-s, -es, -ies*; Swedish *-ar, -or, -er, -arna, -orna, -erna*; Norwegian *-e, -er, -ene*; Danish *-e, -er, -ene, -erne*; Finnish plural *-t*;
  * small typos are merged into a more frequent word with the same first letter: one edit from seven letters, two from eleven.
* The console lists every merge ("climate ← climates, climte"). Select a spelling to keep it separate, and select it again under *Kept separate* to undo. Hiding a merged word hides all its spellings.
* **Themes** group open-text answers by shared keywords (common words such as "the" or "och" are ignored). They appear on the results page and in the presenter console, never on the big screen or phones.

Questions are anonymous unless the participant has set a nickname and chooses to show it.

---

## Self-paced surveys (audience pace)

Set **pace: audience** in the presentation settings. Participants can then answer all questions (except quizzes) in their own order and at their own time, which works well for course evaluations. Start the presentation, share the link, and stop it when the survey closes. See `examples/presentations/training-evaluation.yaml`.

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

In YAML, give slides an `id` and refer to it:

```yaml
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
```

---

## Results and export

* The **results page** shows every slide's results, the charts of content slides, and the full Q&A list.
* **Export CSV** has a UTF-8 byte order mark, so Excel shows å, ä, ö, æ and ø correctly.
* **Export Excel (XLSX)** contains four sheets: Summary, Responses, Text answers and Q&A. Participants appear only as pseudonyms such as `P-1a2b3c4d`.
* **PDF report**, **PowerPoint** and **Markdown** give a ready-to-share summary: a title page with the date, participant count, theme colours and logo, then a page per slide with a chart of its results (bars, histograms, the word cloud, open-text themes and answers, matrix and pin plots, form summaries, data charts), and the top Q&A questions. Reports contain no participant identities, e-mail answers or Q&A names, and leave out hidden and pending answers. The PDF prints Nordic characters correctly but shows emoji as `?`; PowerPoint and Markdown keep them. See [API](API.md#results--export) for limits.
* **New question and quiz types:** the Summary shows the NPS and its split, the answers per blank, how often each item went into each group, and for quizzes the correct answer, the number of correct and partly correct answers and the explanation. Graded free-text quizzes add a *Grading* sheet (pseudonym, answer, grade, points, comment); the Responses sheet shows each graded answer's grade. Reports show the same per slide, with clouds per blank in the chosen word direction.
* **Paths and teams:** self-paced surveys with skip logic add a *Paths* sheet (the slide numbers each participant visited). Team play adds *Teams* (rank, members, total, average and score per team) and *Team members* (team and points per participant). Participants are pseudonyms here too.
* **Export Excel (XLSX)** contains four sheets: Summary, Responses, Text answers and Q&A, plus one sheet per form slide and one sheet per content slide with a chart (`Chart 3` holds the data table of slide 3). The CSV export has the same sections. Participants appear only as pseudonyms such as `P-1a2b3c4d`.
* **Erase results** permanently deletes all participant data of a presentation.
* The presentation itself (not its results) can be downloaded from the editor's settings as YAML, JSON or [Markdown](#markdown), and imported again with **Import file**.
* Participant data is also deleted automatically after `privacy.retention_days` (default 180).
* **Data retention** on the results page sets how long this presentation's results are kept: the organisation default, a number of days, or until the presentation is deleted. Your administrator decides whether you may change it and within which range (`compliance.retention`). A presentation under legal hold shows that nothing is deleted.

---

## Analytics over time

Open **Results → Analytics over time** to see how the answers to the same presentation change between runs, for example a course given every term.

* **Sessions, rounds and cohorts.** Every run of a presentation is a **session**. The first time you start presenting, session 1 begins. Stopping and starting again continues the same session. A new session begins when you start presenting after **Reset all** (or immediately, if you reset all while presenting), or when you press **Start new session** on the analytics page, which resets the current results for the new run. Resetting a *single* question within a session starts a new **round** of that question in the same session, exactly as before. Give sessions a **label** ("Course run spring 2027") and a **cohort**; sessions with the same cohort are combined when you compare cohorts. Results from before this feature existed form session 1 of each presentation.
* **Compare** two sessions, two rounds of a session, two cohorts, or any mix. Each question shows its figures side by side with the change (B − A): choice shares, quiz correctness and mean score, scale means with their distribution, ranking scores, mean points and numbers, the top words of a word cloud, and participation. Changes are shown with an arrow and a sign, so they do not depend on colour. **Download CSV** or **Download Excel** exports the comparison together with all sessions and the trend of every figure.
* **Trend** plots one figure of one question (for example the share of an option, a mean, participation or the quiz score) across all sessions or cohorts as columns. The same values are listed in a table below the chart, and every control is a normal, keyboard-accessible select.
* **Privacy.** Analytics never show who answered. Sessions, rounds and cohorts with fewer than `privacy.min_group_size` participants (default 5) only show how many took part; their breakdowns are hidden and marked *small group*. The Markdown report adds a short trend section when there are two or more sessions.
* **Who can do what.** Everyone who may see a presentation's results (owner, viewer/editor/co-owner, analysts and admins) can open the analytics. Labels and cohorts are set by people who may edit; **Start new session** needs the right to present. **Erase results** and the retention purge also delete the session history.

## Turning slides into questions, and conversations into slides

### Slides → questions

Upload a PowerPoint `.pptx` file or a Markdown/plain-text outline (`.md`, `.txt`), or paste an outline, in **Slides → questions** on the dashboard. Plenum reads each slide's title and bullet points and proposes a question for each:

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
| **Keynote** (Mac, iPad) | *File → Export To → PowerPoint…* and choose `.pptx`. On iPad: *Share → Export and Send → PowerPoint*. |
| **LibreOffice Impress** (`.odp`) | *File → Save As…* and choose *PowerPoint 2007–365 (.pptx)*. Or from a terminal: `soffice --headless --convert-to pptx deck.odp`. |
| **Google Slides** | *File → Download → Microsoft PowerPoint (.pptx)*. |
| **PDF** | Not supported: a PDF has no slide structure. Paste an outline instead. |

Keynote puts presenter notes into the PowerPoint speaker notes. Use real title placeholders in your slides (not free text boxes) so Plenum can tell titles from bullets.

Outline format:

```markdown
# Our strategy for 2027
- Customer satisfaction
- Growth in the Nordics
- Product quality
---
# What worries you most?
```

### Conversations → slides

* **Recap** on a presentation analyses its open-text answers and Q&A (questions with more votes weigh more) and drafts a recap deck with these slides:
  * "What we heard": recurring themes, each with a representative quote
  * "Top questions"
  * A multiple-choice follow-up: "Which theme should we prioritise?"
  * An open question: "What did we miss?"
* **From a conversation** does the same with a pasted meeting transcript. Speaker names (`Anna: …`) and timestamps (`[00:12:31]`) are ignored.

You can also upload the transcript as a text file (`.txt`, `.md`, `.vtt`, `.srt`).

All of the above runs locally on your server with deterministic heuristics. No text is sent to external AI services. The optional AI assistant below only runs when an administrator has configured it.

## AI assistant (optional)

Administrators can connect Plenum to an AI model ([CONFIG](CONFIG.md#ai)): a local model (Ollama, llama.cpp, vLLM), an EU-hosted API, or an explicitly configured commercial API. **It is off by default.** When it is on, three buttons appear; when it is off they are not shown and everything above works as before.

| Where | Button | What it does |
|---|---|---|
| Dashboard → **Slides → questions** | **Suggest with AI** | Drafts 3–12 varied questions (multiple choice, word cloud, open text, scale, ranking, quiz) from the slides, speaker notes or outline, in the chosen language. Every draft is validated like a hand-made slide; invalid ones are dropped. Each generated slide gets the speaker note "Suggested by AI — review before presenting." The optional Q&A and rating slides are added as usual. Pictures and content slides are only produced by **Suggest questions**. |
| Results page and presenter console → **AI assistant** | **Summarise answers** | Groups open-text answers, word-cloud words, free-text form answers and visible Q&A questions into up to 8 themes, each with a short summary, a count and up to 3 quotes. Quotes are checked against the actual answers: anything the model did not copy word for word is dropped. |
| Results page and presenter console → **AI assistant** | **Suggest follow-up questions** | Suggests up to 5 next questions from the results so far (vote counts, averages, words and answers), each with a one-line rationale. |

Every result is labelled **AI-generated** together with where it was processed (the provider's *residency*, for example `local` or `EU`). If AI is not available (switched off, the presentation opted out, the hourly limit reached, a timeout, an unusable answer) you get the built-in result instead, with a short explanation.

**What is sent:** the presentation title, question titles and the text of answers, with e-mail addresses, phone numbers and personal identity numbers masked. **What is never sent:** participant ids, nicknames, answers to e-mail fields, hidden or pending (unmoderated) entries and questions, and free-text form answers while text moderation is on.

**Opting out:** in the editor's settings, tick **Never send this presentation's answers to AI** (shown when the server has AI enabled). The summary and follow-up buttons are then replaced by a note for that presentation, and the server refuses to send its data even if asked directly.

Each AI call is recorded in the audit log (who, which feature, which provider, sizes and duration; never content).

---

## Importing questions

**Import file** on the dashboard reads four kinds of files. For spreadsheets you first see a preview: the slides that will be created, the rows that were skipped (with row number and reason) and any changes made. Nothing is saved until you click **Create presentation**. Only questions, options and correct answers are imported, never results or participants' answers.

| Format | Files | What becomes what |
|---|---|---|
| Plenum document | `.yaml`, `.json`, `.md` | The whole presentation, exactly as exported (see [Markdown](#markdown)) |
| Questions in CSV or Excel | `.csv`, `.tsv`, `.txt`, `.xlsx` | One row per slide, see [CSV columns](#csv-columns) |
| Kahoot quiz spreadsheet | `.xlsx`, `.csv` | One quiz question per row, see [Kahoot](#kahoot) |
| Mentimeter results export | `.xlsx`, `.csv` | Question titles, types and options, see [Mentimeter](#mentimeter) |

Limits: 10 MB per file, 2000 rows, 64 columns, 200 slides and 32 worksheets. Formulas in `.xlsx` files are never run; Plenum uses the value Excel saved with the file.

### CSV columns

The first non-empty row is a header that names the columns. Column names are case-insensitive and may come in any order; unknown columns are reported and ignored. Only `title` is required.

| Column | Aliases | Meaning |
|---|---|---|
| `type` | `slide_type`, `question_type`, `kind` | `multiple_choice` (or `poll`, `mc`), `quiz`, `word_cloud`, `open_text` (or `open`), `scale` (or `rating`), `ranking`, `points`, `number`, `qa` (or `q&a`), `content`, `leaderboard`. When empty: options with a correct answer make a quiz, options alone a poll, otherwise an open question. |
| `title` | `question`, `heading` | The question or slide title |
| `options` | `answers`, `choices`, `alternatives`, `items`, `statements` | Options separated by `\|` (a backslash before a bar keeps it in the text). For a scale: the statements to rate. |
| `correct` | `correct_answer(s)`, `right_answer` | Quiz: the correct options by text or number (`1` = first), separated by `\|`. Number questions: the correct value. |
| `time_limit` | `time`, `seconds`, `timer` | Quiz time limit in seconds (5–300, default 20) |
| `points` | `score` | Quiz points (default 1000); for `points` slides, the budget to distribute |
| `body` | `text`, `description` | Text of a content slide, or extra text under a question |
| `notes` | `speaker_notes` | Presenter notes |
| `image` | `image_url`, `picture` | An `https://` image link or `/media/<id>` |
| `multi_select` | `multiple` | `yes`, `true`, `1`, `x` or `ja` allows several choices |
| `min_label`, `max_label`, `scale_min`, `scale_max` | | Scale labels and range |
| `min`, `max`, `unit` | | Number questions and closest-number quizzes: range and unit |
| `categories` | `buckets` | Categorise and sort-into-groups quizzes: the groups, separated by `\|` |
| `explanation` | | Quiz: shown after the reveal |
| `partial_credit` | | Order and matching quizzes: `yes` gives points for partly correct answers |
| `fuzzy` | `typo_tolerance` | Type-the-answer and graded quizzes: `yes` accepts small typos |
| `dont_know` | `don't_know` | Yes/No: `yes` adds *Don't know* |

**New types in CSV.** Use these `type` values (other spellings in brackets):

* `yes_no` (`yesno`, `yes/no`): `options` may rename *Yes*, *No* and (third) *Don't know*.
* `nps` (`net_promoter_score`).
* `fill_blanks` (`fill_in_the_blanks`, `cloze`): the sentence with `___` blanks goes in `body`, or in `title` when the body is empty.
* `categorize` (`categorise`, `buckets`): items in `options`, groups in `categories`.
* `true_false` (`truefalse`): `correct` is `true` (also `yes`, `1`, `ja`, `sant`, `sandt`, `tosi`, `kyllä`) or anything else for false.
* `type_answer` (`typed_answer`): accepted answers in `correct`, separated by `|`.
* `order` (`put_in_order`, `correct_order`, `sequence`): items in `options`, in the correct order.
* `closest_wins` (`number_quiz`, `numeric_guess`): `correct` is the value; `min`, `max`, `unit` as for number questions.
* `matching_pairs` (`match`, `matching`, `pairs`): `options` are pairs written `Sweden = Stockholm` (or `->`, `→`).
* `categorize_quiz` (`categorise_quiz`, `sort_quiz`): `options` are `Item = Group`, groups in `categories`.
* `graded` (`graded_text`, `essay`): optional auto-accepted answers in `correct`.

Plenum accepts what spreadsheet programs write: comma, semicolon or tab as separator (detected from the header row), quoted fields with separators, quotes (`""`) and line breaks inside, a UTF-8 byte order mark, UTF-16 ("Unicode text") and Windows-1252 (Excel's "CSV (semicolon delimited)" on Nordic Windows). Decimal commas (`12,5`) work in number columns. An `.xlsx` file with the same columns in its first worksheet works too.

```csv
type;title;options;correct;time_limit
quiz;Vilken är Sveriges största sjö?;Vänern|Vättern|Mälaren;Vänern;30
poll;Vilken dag passar bäst?;Måndag|Onsdag|Fredag;;
word_cloud;Ett ord om hösten;;;
open_text;Vad ska vi förbättra?;;;
```

Rows that fail (an unknown type, a correct answer that is not an option, a quiz without a correct answer, a ranking with one item…) are listed with their line number and skipped; the other rows are imported.

### Kahoot

Use Kahoot's public **quiz spreadsheet template** (`KahootQuizTemplate.xlsx`, linked from Kahoot's *Import spreadsheet* dialog). Plenum finds the header row by its texts (*Question*, *Answer 1* … *Answer 4*, *Time limit*, *Correct answer(s)*), so the instruction rows above it, extra answer columns (up to *Answer 8*) and the column order do not matter. Each filled row becomes a quiz question:

* answers keep their numbers, so *Correct answer(s)* `1,3` marks the first and third answers even if *Answer 2* is empty;
* time limits are kept (Plenum allows 5–300 seconds; other values are adjusted with a warning);
* an *Image link* column with `https://` links is used as the question image.

The same layout saved as CSV is accepted.

### Mentimeter

Mentimeter does not export a presentation's questions; its **results export** (*Results → Export → Spreadsheet (XLSX)*, paid plans) is the closest thing, and Plenum reads the question data from it. Mentimeter documents the file's tabs (*Participants* and *By Question*) but not the exact cell layout, so this import is **best effort**:

* In the *By Question* tab, Plenum looks for a header row with a *Question title* (or *Question*/*Title*) column and, if present, *Question type* and *Question number* columns. Each row with a title is a question; the text cells to its right are its options (percentages and counts are ignored). Rows without a title continue the previous question, so options listed one per row work too. A question repeated for later sessions is imported once, with the options of all sessions.
* Without such a tab, only the column headers of the *Participants* tab are used (one open question per column). Participants' answers are never read.
* Types: multiple choice, word cloud, open ended, scales, ranking, Q&A, 100 points, 2 × 2 grid, guess the number, leaderboard and content slides (heading, paragraph, bullets, quote, image) map to their Plenum counterparts. **Quiz questions become multiple choice** because the export has no correct answers; mark them in the editor. *Pin on image* is skipped because the image is not in the export.

Check the preview and the warnings, and report layouts that do not import well.

### Markdown

Plenum Markdown is a readable text form of a whole presentation. **Export Markdown** in the editor's settings downloads it, and **Import file → Plenum document** reads it back, so you can write or review presentations in any text editor and keep them in version control. Every slide type and every setting survives the round trip.

```markdown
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
```

* `# ` is the presentation title; every `## ` heading starts a slide (`##` alone is a slide without a title).
* The optional front matter between `---` lines holds the presentation [settings](#branding-themes-and-layouts) as YAML (and optionally `title:`); unknown keys are ignored.
* `<!-- type: … -->` names the slide type. `<!-- config: {…} -->` holds every other field as JSON (ids, time limits, scale ranges, form fields, number and matrix settings, chart type…); it can be left out, and unknown keys are ignored.
* List items (`-`, `*`, `+` or `1.`) are the options. In a quiz, `[x]` marks correct answers and `[ ]` the others. `- ![label](https://…)` is an option with a picture. On slides without options (content, open text, …) list items become bullet points of the text.
* A picture alone on a line before the text, `![](https://…)` or `![](/media/…)`, is the slide image.
* Other lines are the slide text. Start a line with `\` to keep it as text when it would otherwise look like Markdown syntax (the export does this for you).
* `> ` quote lines are the speaker notes (`Notes:` at the start is optional).
* A table on a content slide is its [chart](#charts-on-content-slides) data: the header row names the series, each row is a label and its values.

Without a type comment the type is inferred: options with a checked box make a quiz, options under a title ending in "?" a poll, a title ending in "?" alone an open question, anything else a content slide. A document without any `## ` heading is read as a plain outline, like in [Slides → questions](#slides--questions): each `# ` heading (or `---` separator) is a slide, a question with bullets becomes a poll and other slides content.

---

## Templates

New presentations can start from these built-in templates (from `examples/presentations/`):

| Template | Use |
|---|---|
| `all-hands-pulse` | Company meeting: mood word cloud, priorities, understanding scale, moderated Q&A |
| `classroom-checkin` | Swedish lesson start (*Lektionsstart*): mood, recall word cloud, confidence, slider with a target |
| `workshop-retro` | Retrospective: went well / improve, rank, commit to actions |
| `remote-icebreaker` | Warm-up for Teams or Zoom meetings, with an image choice of seasons |
| `nordic-quiz` | Timed quiz with leaderboard |
| `training-evaluation` | Self-paced course evaluation |
| `town-hall-qa` | Moderated anonymous Q&A |
| `nordic-languages` | Questions in Norwegian, Danish and Finnish |
| `professional-client-kickoff` | Client workshop kickoff: success, risks, confidence, Q&A |
| `executive-leadership-pulse` | Board or leadership briefing pulse with hidden results |
| `corporate-quarterly-all-hands` | Quarterly all-hands: mood, numbers quiz, priorities, Q&A |
| `minimal-daily-standup` | Five-minute daily stand-up check-in |
| `academic-seminar` | University seminar with a concept quiz and muddiest point |
| `technical-incident-review` | Blameless incident review or engineering retro |
| `artisan-workshop-feedback` | Feedback after a hands-on craft workshop |
| `studio-design-critique` | Structured design critique ("I like / I wish") |
| `gallery-exhibition-feedback` | Self-paced exhibition visitor feedback |
| `playful-classroom-quiz` | Kids' classroom quiz with nicknames and a leaderboard |
| `bold-product-launch` | Product launch hype: teaser quiz, reactions, Q&A |
| `elegant-gala-qa` | Gala or wedding: wishes, couple trivia, moderated toasts |
| `classic-board-meeting` | Formal board meeting with anonymous votes per agenda item |
| `retro-80s-trivia` | 80s-themed team trivia night |
| `futuristic-hackathon-ideation` | Hackathon ideation: pitches, challenge vote, roles |
| `cinematic-movie-night` | Film club: pick the film, rate it, favourite scene |
| `organic-sustainability-workshop` | Sustainability workshop: habits, ideas, commitments |
| `quarterly-review-charts` | Business review with data charts: columns, donut, line, funnel, KPI gauge, waterfall, radar, stacked bars, table |
| `planning-workshop` | Check-in form, number guess with reveal, 100 points, effort/impact matrix, pin where you sit |

Each style template uses the theme of the same name and its suggested font and frame. In the template picker you can search by title, theme, font, language or question type.

You can import any YAML or JSON presentation document, and export a presentation as YAML to version it or share it.

### Organisation templates

Besides the built-in templates, your organisation can share its own. Open **Templates** on the dashboard and switch to the **Organisation** tab: search by title, description or publisher, and filter by category and language. Featured templates are listed first. **Use** creates a new presentation of your own from the template.

* **Publishing:** in the editor, **Publish as template** (shown when you may publish and may share the presentation) asks for a title, description, category and language. The gallery stores a snapshot: later edits to your presentation do not change the template, and you can publish again. Each template gets a generated preview card from its theme, first slide and question types.
* **Who may publish:** administrators by default. An administrator can let presenters publish with `rbac.grants` in the configuration (see [CONFIG.md](CONFIG.md#rbac)).
* **Managing:** administrators can feature, unfeature and unpublish any template; publishers can unpublish their own.
* **What is copied:** a template contains only the slides and settings. No results, answers, participants, sharing or join code are copied; a new presentation gets its own code. Images are referenced, not duplicated, so a template whose images have been deleted cannot be published.

---

## Branding, themes and layouts

Per presentation you can set:

* **Theme:** one of 39 themes, all checked for WCAG 2.1 AA contrast:
  * colour and nature themes: `light`, `dark`, `spring`, `summer`, `autumn`, `winter`, `sky`, `ocean`, `forest`, `rainbow`, `camouflage`, `sunset`, `midnight`, `nordic`, `sakura`, `desert`, `aurora`, `candy`, `coffee`, `contrast` (high contrast), `mono`, `lavender`;
  * style themes, each with a matching template: `professional`, `executive`, `corporate`, `minimal`, `academic`, `technical`, `artisan`, `studio`, `gallery`, `playful`, `bold`, `elegant`, `classic`, `retro`, `futuristic`, `cinematic`, `organic`.

  A style theme suggests a font, frame and layout (for example `futuristic` → Orbitron in a glass frame, `cinematic` → Oswald with the focus layout). Picking the theme applies them, but a font, frame or layout you chose yourself is kept.
* **Font:** one of 21 fonts, previewed in the editor in their own typeface:

  | Style | Fonts (id) |
  |---|---|
  | Sans serif | Inter (`inter`, default), Space Grotesk (`space`), Montserrat (`montserrat`), Nunito (`nunito`), Raleway (`raleway`), IBM Plex Sans (`plex`), Outfit (`outfit`), Work Sans (`worksans`), system font (`system`) |
  | Serif | Fraunces (`fraunces`), Lora (`lora`), Playfair Display (`playfair`), Source Serif 4 (`sourceserif`), EB Garamond (`garamond`) |
  | Display | Oswald (`oswald`), Orbitron (`orbitron`) |
  | Handwriting | Caveat (`caveat`) |
  | Monospace | JetBrains Mono (`mono`), IBM Plex Mono (`plexmono`) |
  | Extra legible | Atkinson Hyperlegible (`atkinson`, designed for low vision), Lexend (`lexend`) |

  All fonts are self-hosted (Latin and Latin Extended), so no requests go to Google Fonts, and a font file is only downloaded when text in that font is shown.
* **Frame:** none, rounded, card, polaroid, neon or glass.
* **Layout:** classic, split (image beside the question), focus (results only) or minimal.
* **Background image and logo:** upload an image, or reference an `https://` URL that is allowed by `branding.image_origins`.
* **Brand colours:** a primary and accent colour that override the theme.

Organisation-wide defaults (product name, logo, colours, default theme and font, support and privacy links) are set in the `branding` configuration section.

The editor previews the phone view and the big-screen view side by side while you edit.

---

## Languages

The user interface is available in **English, Swedish (svenska), Norwegian Bokmål (norsk), Danish (dansk) and Finnish (suomi)**. Participants get the language of their browser, or the presentation's language, and can switch at any time. The presentation language also controls the phrasing of generated questions.

---

## Sharing with colleagues

Open **Share** on a presentation (dashboard or editor) to give colleagues with a Plenum account access. Start typing a name or e-mail address and pick the person from the suggestions (or type the full address if your administrator has set `sharing.user_search: exact`), then choose a role:

| Role | Can |
|---|---|
| **Viewer** | See the presentation and its results, export them, and duplicate the presentation if their role can create presentations |
| **Editor** | Viewer, plus edit and present |
| **Co-owner** | Editor, plus share with others, erase results and delete the presentation |

You can also share with a **group** (for example "Maths teachers"): type at least two letters of its name under **Groups with access**, pick it and choose a role. Every member then has that role; if someone has both a personal and a group grant, the stronger one applies.

Tick **Let them know by e-mail** to send them a short message with a link (when e-mail is configured). You can change a role or remove someone at any time; people can also leave a presentation that was shared with them (**Remove from my list**). Presentations shared with you are under **Shared with me** on the dashboard, with the owner's name and your role.

A grant never gives more than your colleague's own role: analysts can only be viewers. Administrators can manage access to every presentation.

## Administration

Administrators manage users in **Admin → Users**.

### Roles

| Role | Can |
|---|---|
| `admin` | Everything: all presentations, users, audit log, system overview, legal holds |
| `presenter` | Create, edit and present their own presentations; upload images; see and export their own results |
| `analyst` | Read and export results of all presentations; cannot edit or present |

Administrators can also publish, feature and unpublish organisation templates. Presenters can be allowed to publish with `rbac.grants` (see [CONFIG.md](CONFIG.md#rbac)).

### Users and security settings

* **Users:** create, disable, change role, reset password, reset MFA. The last administrator cannot be removed or demoted.
* **Invitations:** when e-mail is configured ([CONFIG.md](CONFIG.md#mail)), tick **Send an invitation e-mail** instead of typing a password. The new user gets a link to choose their own password (valid for `auth.invite_ttl`, 72 hours by default). **E-mail password link** sends a fresh link and invalidates the old one.
* **Forgotten passwords:** with e-mail configured and password login on, the login page offers **Forgot password?**. The user enters their address and receives a link that works once within 30 minutes (`auth.password_reset_ttl`). Setting a new password signs them out everywhere; MFA still applies at the next sign-in. The page always says the same thing, whether or not the address has an account.
* **MFA:** each user can enable TOTP (any authenticator app) under **Account → Security**. Roles listed in `auth.require_mfa_roles` must enrol at their next login.
* **Single sign-on (OIDC):** for Entra ID, Google Workspace, Keycloak, Okta and others. Roles are mapped from a group claim. See [CONFIG.md](CONFIG.md#authoidc).
* **Single sign-on (SAML 2.0) and SCIM provisioning:** see [below](#saml-single-sign-on).
* **Audit log:** **Admin → Audit** lists logins, MFA events, user changes, presentation changes, exports, erasures, live control and moderation actions.

### SAML single sign-on

Plenum can act as a SAML 2.0 service provider ([CONFIG.md](CONFIG.md#authsaml)). Users click the SAML button on the login page and are sent to the IdP; IdP-initiated login from an app portal tile is not supported (configure the tile to open `<public_url>/api/v1/auth/saml/start`). Every IdP needs these values:

| IdP field | Value |
|---|---|
| Identifier / Entity ID / Audience | `<public_url>/api/v1/auth/saml/metadata` (or your `auth.saml.entity_id`) |
| Reply URL / ACS URL / Single sign-on URL | `<public_url>/api/v1/auth/saml/acs` (HTTP-POST) |
| Sign-on URL / Start URL | `<public_url>/api/v1/auth/saml/start` |
| Signing | Sign the assertion or the response (or both) with SHA-256 |

Many IdPs can import `<public_url>/api/v1/auth/saml/metadata` directly. After setup, **Admin → Overview → SAML single sign-on** shows the IdP that was loaded, when its metadata was refreshed, and the last error. Failed logins are in **Admin → Audit** (`auth.login`, method `saml`) with the precise reason.

**Microsoft Entra ID.** **Enterprise applications → New application → Create your own application** (non-gallery) → **Single sign-on → SAML**:

1. *Basic SAML Configuration*: set Identifier, Reply URL and Sign-on URL as above.
2. *Attributes & Claims*: keep `emailaddress` and the name claims. **Add a group claim** (security groups, "Group ID") to map roles by group object ID. The default NameID (`user.userprincipalname`, emailAddress format) works; for stable keys choose *Persistent*.
3. *SAML Certificates*: the signing option "Sign SAML assertion" with SHA-256 (the default) works. Copy the **App Federation Metadata Url**.
4. Assign users or groups under *Users and groups*.

```yaml
auth:
  saml:
    enabled: true
    name: Sign in with Microsoft
    idp_metadata_url: https://login.microsoftonline.com/<tenant-id>/federationmetadata/2007-06/federationmetadata.xml?appid=<app-id>
    role_mapping: {"<admins-group-object-id>": admin, "<analysts-group-object-id>": analyst}
    mfa_authn_contexts: [http://schemas.microsoft.com/claims/multipleauthn]
```

**Okta.** **Applications → Create App Integration → SAML 2.0**:

1. *Single sign-on URL*: the ACS URL ("Use this for Recipient URL and Destination URL" checked). *Audience URI*: the entity ID. *Name ID format*: `EmailAddress` or `Persistent`.
2. *Attribute statements*: `email` → `user.email`, `displayName` → `user.displayName`. *Group attribute statements*: `groups`, filter "Matches regex" `Plenum.*`.
3. Copy the **Metadata URL** from the *Sign On* tab.

```yaml
auth:
  saml:
    enabled: true
    name: Sign in with Okta
    idp_metadata_url: https://<org>.okta.com/app/<app-id>/sso/saml/metadata
    role_mapping: {Plenum Admins: admin, Plenum Analysts: analyst}
```

**Keycloak.** **Clients → Create client → SAML**:

1. *Client ID*: the entity ID. *Valid redirect URIs* and *Assertion Consumer Service POST Binding URL*: the ACS URL. *Name ID format*: `email` or `persistent`.
2. *Keys*: turn **Client signature required** off unless you set `sp_cert_file`/`sp_key_file` with `sign_requests: true` and import the SP certificate. Keep **Sign assertions** or **Sign documents** on, with RSA_SHA256.
3. *Client scopes → dedicated scope → Add mapper*: "User Property" `email` → SAML attribute `email`; "Group list" → `groups` (turn **Full group path** off to map by plain name).

```yaml
auth:
  saml:
    enabled: true
    name: Sign in with Keycloak
    idp_metadata_url: https://sso.example.se/realms/<realm>/protocol/saml/descriptor
    role_mapping: {plenum-admins: admin}
```

For an IdP that is not reachable from the server, save its metadata XML and use `idp_metadata_file`. When the IdP rolls over its signing certificate, Plenum picks up the new metadata (with both certificates) at the next `metadata_refresh`, from the URL or the file; restart Plenum to load it at once. The metadata file is added to the Landlock read-only paths automatically.

### User provisioning (SCIM)

With `scim.enabled` ([CONFIG.md](CONFIG.md#scim)), the IdP creates and updates operator accounts before their first login, and disables them as soon as people leave. A disabled user is signed out at once. Generate a token with `openssl rand -hex 32`, store it in a file, list it in `scim.tokens`, and restart.

* **Entra ID:** in the same enterprise application, **Provisioning → Automatic**. *Tenant URL*: `<public_url>/scim/v2`; *Secret Token*: the token. **Test Connection**, then keep the default mappings (`userPrincipalName` → `userName`, `mail` → `emails[type eq "work"].value`, `Switch([IsSoftDeleted]…)` → `active`) and provision the groups that appear in `scim.group_role_mapping`.
* **Okta:** in the app's *General* tab enable **SCIM provisioning**, then *Provisioning → Integration*: *SCIM connector base URL* `<public_url>/scim/v2`, *Unique identifier field* `userName`, actions **Push New Users**, **Push Profile Updates** and **Push Groups**, *Authentication Mode* **HTTP Header** with the token. Enable *Create*, *Update* and *Deactivate Users* under *To App*.
* **Keycloak** has no built-in SCIM client; use a SCIM extension and point it at the same base URL and token.

Group names in `scim.group_role_mapping` decide roles (`Plenum Admins: admin`); users in no mapped group get `scim.default_role`. Users provisioned by SCIM can sign in with SAML or OIDC: their account is linked by e-mail at the first login. If you configure group mapping, SCIM stays in charge of their role.
### Units, groups and unit admins

For organisations with many schools or departments, administrators can delegate user administration.

* **Units:** **Admin → Units** shows the organisation as a tree (for example *Municipality → District North → Oak School*), at most 5 levels deep. Use the arrow keys, Home and End to move through it, and Enter or Space to select. Administrators add top-level units and sub-units, rename and move them, and delete empty ones. Every user can belong to one unit (the **Unit** column under **Users**); their presentations belong to that unit.
* **Unit admins:** select a unit and add a colleague under **Unit admins**. A unit admin manages that unit and all units below it:
  * sees only the users of those units under **Admin → Users**, and can add and invite users, disable them, reset MFA, move them between those units and make them presenter or analyst (never admin);
  * cannot set passwords (use invitations), delete accounts, change the unit tree or appoint other unit admins;
  * manages groups in those units;
  * sees the presentations of those units read-only (**Presentations (read only)** in the Units tab), including their results.
* **Groups:** **Admin → Groups** lists groups with their unit and member count. Add members by e-mail address. A group belongs to a unit, or (administrators only) to the whole organisation. Deleting a group removes its access to everything shared with it.

### Exam mode (participant sign-in)

By default nobody needs an account to take part. For an exam or a binding vote where each person may answer only once, a presentation can require participants to sign in with the organisation's single sign-on (it needs OIDC to be configured, see [CONFIG.md](CONFIG.md#authoidc)).

1. In the editor, under **Who can take part**, choose **Only people who sign in with the organisation's account (exam mode)**.
2. Optionally list **allowed e-mail domains** (for example `elev.school.se`) and/or **identity provider groups** (one per line, for example a class group ID). If you set both, both must match.
3. Participants scan the QR code as usual. The join page tells them why they must sign in, what is shared and what is not stored, and offers **Continue with …**. After signing in they come back to the presentation and answer as usual.

Plenum stores neither their name nor their e-mail address, only a pseudonym that is the same for one person in this presentation and different in every other one. Signing in on another phone continues the same answers. Results and exports look like any other poll. People outside the allowed domains or groups see "Your account is not allowed to take part". Switching back to **Anyone with the code** removes all restrictions. See [SECURITY.md](SECURITY.md#exam-mode-participant-sign-in) for the privacy details to put in your record of processing.
### Compliance

Configured under `compliance` ([CONFIG.md](CONFIG.md#compliance)); see [SECURITY.md](SECURITY.md#compliance-gdpr-legal-hold-and-audit-integrity) for the guarantees.

* **Your data:** **Account → Your data** downloads a ZIP with everything Plenum stores about your account: profile, sessions, presentations, sharing, folders, images and the audit entries about you, as JSON plus a readable summary. Administrators export any account with **Export data** in **Admin → Users**; that export is audited. Participants can tap **Download my answers** on the participant page to get what they answered, as long as the join code still works.
* **Legal holds (Admin → Legal holds):** place a hold on a presentation (by its ID, the last part of the editor address) or on an account, with a reason and a case reference. While the hold is active, nothing it covers can be deleted, erased or purged by retention, and attempts are refused. A hold on an account also covers that person's presentations. Release it with a reason; released holds stay listed.
* **Trash (Admin → Trash):** with `deletion.soft_delete`, deleted presentations and accounts wait here for `trash_days` before they are removed for good. **Restore** brings them back; **Delete now** removes them at once. Presenters see their own deleted presentations on their **Account** page and can restore them.
* **Approvals (Admin → Approvals):** with `deletion.four_eyes`, deleting an account or erasing results is sent for approval instead of happening at once. Another administrator approves or rejects it; you can withdraw your own request. Unanswered requests expire.
* **Audit integrity (Admin → Audit integrity):** checks that the hash chain of the audit log is intact, and shows the first broken link if not. **Export signed audit log** downloads the log with a signed manifest; check it offline with `plenum audit verify`.

### Monitoring

* **System overview:** **Admin → Overview** shows version, uptime, database, live sessions and participants, the write queue, memory, the sandbox status (Landlock and seccomp), and the SAML and SCIM status.
* **Health and metrics endpoints:** `/healthz` (liveness), `/readyz` (database), `/metrics` (Prometheus).

---

## Command line reference

```
plenum [serve] [-config FILE] [-dev] [LISTEN FLAGS]
                                       run the server (default command)
plenum user add -email E -role R [-name N] [-password-file F]
plenum user list
plenum migrate                         apply database migrations and exit
plenum audit verify FILE [-pubkey KEY] verify a signed audit export (hash chain + Ed25519 signature)
plenum audit keygen -out FILE          create an Ed25519 audit signing key (FILE.pub holds the public key)
plenum config check [LISTEN FLAGS]     validate the configuration and exit
plenum config print [LISTEN FLAGS]     print the effective configuration (secrets redacted)
plenum healthcheck [-url URL] [-address HOST] [-port N]
                                       exit 0 if /healthz answers (for container health checks)
plenum version
```

* **`user add`:** reads the password from `-password-file`, or from the `PLENUM_PASSWORD` environment variable. If neither is given, it generates a password and prints it once.
* **`-config`:** every command except `audit`, `healthcheck` and `version` accepts `-config`, and otherwise uses `$PLENUM_CONFIG` or `./plenum.yaml`.
* **`audit verify`:** prints the number of entries, the sequence range and whether the signature is valid, or the first broken link (exit status 1). Without `-pubkey`, the key in the manifest is used and the output says the key is not pinned. It also accepts a bare `audit.jsonl` (chain only). `audit keygen` refuses to overwrite an existing file.
* **`healthcheck`:** the `-url` default is `http://127.0.0.1:8080/healthz`. `-address` and `-port` replace the host and port in that URL, e.g. `plenum healthcheck -port 9000`.

### Listen address and port

`serve`, `config check` and `config print` accept these flags. They override `server.listen` and `server.public_url` from the configuration file:

| Flag | Example | Effect |
|---|---|---|
| `-listen HOST:PORT` | `-listen 0.0.0.0:8080`, `-listen [::]:8443`, `-listen :9000` | Replaces `server.listen`. An empty host means all interfaces. |
| `-address HOST` | `-address 0.0.0.0`, `-address ::`, `-address 192.0.2.10` | Changes only the address and keeps the configured port. |
| `-port N` | `-port 9000` | Changes only the port and keeps the configured address. `0` picks a free port; the chosen address is logged. |
| `-public-url URL` | `-public-url https://live.example.org` | Replaces `server.public_url`, which is used for join links and QR codes. |

`-listen` can't be combined with `-address` or `-port`. If only the port changes and `server.public_url` points at `localhost` or `127.0.0.1` on the old port (the development default), the public URL follows the new port so QR codes keep working. Any other public URL is left as is.

```bash
./bin/plenum serve -dev -port 9000                      # http://localhost:9000
./bin/plenum serve -config plenum.yaml -address 0.0.0.0 # all interfaces, configured port
./bin/plenum config print -listen 0.0.0.0:443 -public-url https://live.example.org
```

Load testing is covered in [TESTS.md](TESTS.md#load-testing).
