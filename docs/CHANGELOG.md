# Changelog

All notable changes to Plenum are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/). Pull request numbers refer to
`rom/Plenum`.

## [Unreleased]

Work towards v0.2. Items are added here as each pull request is merged.

### Added
- **Rehearsal and demo mode (v0.7):** **Rehearse** on the dashboard and in the editor starts a private, unsaved copy of a presentation with a simulated audience:
  - 5–500 simulated participants (default 30) that answer every question type, including all v0.7 types, ask and upvote Q&A questions, react, and write word-cloud and open-text answers in the presentation's language (all five UI languages); realistic join and answer timing, non-responders and changed answers; quiz correctness from an *audience skill* setting; reproducible with a seed
  - the presenter console, big screen and phones show a persistent **Rehearsal** or **Demo** banner; the console has *Pause audience*, *Speed* (0.5–8×) and **End rehearsal**, which discards everything and shows a summary (time per slide, busiest slides) to the presenter only
  - real phones can join with a separate 12-digit code and are told that answers are not kept
  - isolation by construction: runs live in a separate in-memory engine (`live.Sandbox`) whose store discards every write, so nothing reaches results, exports, analytics, insights, breakdowns, catalogue statistics, the usage dashboard or data exports (tested end to end, including a real session running at the same time); `rehearsal.start` / `rehearsal.end` are audited
  - only people who may present can start runs, and only the starter can see or drive one; administrators can turn demo runs off for the organisation (`/api/v1/admin/rehearsal/settings`)
  - new `rehearsal:` configuration (per-server and per-run caps on simulated participants, concurrent runs, maximum duration, real joiners, starts per hour); runs are node-local and routed to the presentation's owner node in cluster mode; endpoints under `/api/v1/rehearsals`; metric `plenum_rehearsals_started_total`; no migration
- **Result sharing links (v0.7):** read-only links to approved aggregate results for people without an account, separate from embed links and from sharing with colleagues:
  - created from the results page by owners, co-owners, editors, analysts and admins (new `share_results` action; not viewers or moderators), with a label, the latest and/or stored sessions (up to 10), live or frozen snapshot, an optional expiry, and what to include: question charts, approved open text and word clouds, visible and answered Q&A with published answers, a quiz leaderboard (hidden, top N or anonymised) and breakdowns, all with small-group suppression
  - a list with creator, creation time, expiry, last view, view count and status, and immediate revocation; revoked, expired and erased links show a friendly page
  - an accessible, printable recipients' page at `/s/<token>` in the presentation's theme and language, with a PDF download built by the report builder; `noindex`, `no-referrer`, not frameable unless the link allows embedding (embed `frame-ancestors`), rate-limited per address
  - 256-bit tokens stored only as a hash, sent in a header (never a query string) and redacted from the access log; every view re-checks the link, the presentation and the creator's access; create, revoke and first view are audited
  - frozen snapshots are erased with the results (erase results, approved erasures, retention, respecting legal holds); links are deleted with the presentation and the creator's account. Database migration 15 (`result_shares`)
  - API: `GET|POST /api/v1/presentations/{id}/result-links`, `DELETE …/result-links/{sid}`, `GET /api/v1/shared/results` and `/pdf`; all five languages; threat model AB45–AB52
- **Ask a follow-up from the presenter console (v0.7):** a small dialog creates an open-text or multiple choice question (2–8 options, several choices allowed or not, answers per participant), inserts it after the current slide and can show it at once with voting open, all without the editor:
  - an atomic server-side "insert slide after X" (`POST /api/v1/presentations/{id}/live/followup`) that merges with concurrent editor changes instead of saving the whole deck; co-editors see the slide appear live and keep their unsaved edits; a moved current slide is followed, a deleted one puts the question last with a message
  - idempotent per client request id (double clicks and retries insert once, also after a restart), routed to the owner node in cluster mode, and the running session takes the slide without restarting
  - needs edit *and* present rights; moderators and viewers cannot insert (negative tests); the phone remote has the same action (`/api/v1/remote/followup`) when its presenter may edit
  - **Suggest** proposes follow-ups from the current question's results (and Q&A if ticked) through the existing AI privacy rules (`ai/followups?slide=…&qa=1`); suggestions only prefill the form, and AI-assisted inserts are audited as such
  - the user's own insert is an undo step in their editor; keyboard and screen-reader support with announcements; all five languages
- **Learning platforms (LTI 1.3, v0.7):** Plenum is an LTI 1.3 tool for Moodle, Canvas, Brightspace, Blackboard and other platforms (not 1EdTech-certified):
  - **Admin → LMS (LTI)** and `/api/v1/admin/lti/*`: the tool's URLs and JSON configuration (also as a Canvas developer key), platform registration with presets, dynamic registration links, signing keys with rotation (`/lti/jwks`, `/.well-known/jwks.json`)
  - OIDC login and launch (`/lti/login`, `/lti/launch`) with signature, issuer, audience, `azp`, expiry, nonce, deployment, version and message-type checks, single-use state and nonce, a partitioned state cookie and a new-window relogin when it is blocked
  - teachers open Plenum from the course with a just-in-time presenter account in the platform's unit (linking by e-mail only when allowed), bind a presentation and open the presenter in a new window; learners join inside the course under a stable pseudonym; new `participant_access: lti`
  - deep linking returns a signed `ltiResourceLink` with a gradebook column
  - grade passback (AGS) at the end of a session or with **Send grades to LMS**: correctness scores without the speed bonus, `PendingManual` for ungraded free text, retries with backoff, a per-learner status in the results; optional course roster (NRPS)
  - minimal claims, names and e-mail addresses only with a per-platform opt-in, learner data erased with the results, audit of registrations, launches and grade delivery, rate limits; new `lti:` configuration keys
  - migration 14 adds `lti_platforms`, `lti_keys`, `lti_once`, `lti_states`, `lti_accounts`, `lti_links` and `lti_learners`
- **Q&A moderation (v0.7):** a complete moderator tool, during the event and after it:
  - written replies under questions: public answers participants see, or private notes for moderators
  - labels per presentation (fixed palette, each colour ≥ 4.5:1 contrast), assigning questions to a speaker or panelist, filters by label, assignee, status and follow-up, and a speaker view of "my questions" (`/speaker/{id}`)
  - merging duplicates: votes are combined as distinct voters (nobody counted twice), originals stay visible to moderators and can be unmerged, every merge is audited
  - a **moderator** share role that may only moderate Q&A and see results (no editing, slide changes or session control), enforced on every route with negative tests, and a moderator view at `/moderate/{id}`
  - Q&A opening hours (`qa_opens_at`, `qa_closes_at`) independent of the live session, with a status line in the participant's language and time zone
  - a follow-up list (owner, status open / in progress / answered / won't answer, published answer), exported as CSV and Excel, included in the PDF report and optionally shown to participants after the event (`qa_publish_followup`)
  - new endpoints under `/api/v1/presentations/{id}/qa`; migration 11 adds `qa_replies`, `qa_labels`, `qa_question_labels` and moderation columns on `qa_questions`
- **Scale-out (v0.6, cluster core):** several nodes behind any load balancer, sharing PostgreSQL or MySQL/MariaDB and a Redis or NATS bus (`cluster:` in the configuration, sample `config/cluster-postgres.yaml`):
  - one owner per live session through a database lease (`live_leases`) with fencing and take-over after a crash or a drain
  - the owner publishes each frame once to the bus; other nodes relay it to the SSE and WebSocket clients they hold and report online counts back
  - other requests are proxied to the owner with a signed forwarding header; streams are authorised locally
  - graceful hand-over on SIGTERM (streams close without "bye", WebSocket 1012), `/readyz` includes the bus, `plenum_cluster_*` metrics
  - stdlib Redis and NATS clients; no new dependencies. Nothing changes with `cluster.enabled: false`
  - cluster load testing (`docs/LOADTEST.md`): `plenum-loadtest` spreads participants over several nodes (`-urls`, `dns+` for headless Services), speaks SSE, WebSocket or both, runs as sharded processes or an Indexed Kubernetes Job (`-shard i/n`, `-start-at`, `merge`), measures vote round trips and per-node slide propagation, reads every node's `/metrics`, checks the results tally against accepted answers and evaluates pass/fail criteria; `scripts/loadtest-cluster.sh` runs a local N-node cluster test; the answer receipt carries the session `version`; new metrics `plenum_streams_open` and `plenum_goroutines`
  - faster participant requests under load: a loaded session is found by join code in memory instead of a database query per answer (the query made the connection pool the bottleneck in the cluster load test)
  - shared rate limits (`rate_limit.shared`, `rate_limit.redis`): token buckets in Redis shared by all nodes (also without cluster mode), keys stored as keyed hashes, Redis server time, and a fall-back to node-local buckets while Redis is unavailable (`plenum_ratelimit_shared_*` metrics)
- **SAML 2.0 single sign-on:**
  - a service provider with signed and optionally encrypted assertions
  - protection against replay, signature wrapping, comment truncation and XXE
  - IdP metadata from a file or an https URL
  - role mapping from groups, and an optional required authentication context
- **SCIM 2.0 provisioning** at `/scim/v2`: users and groups, filters, PATCH, deactivate or delete, and roles from groups. Deactivation signs the user out at once, and every change is audited as `scim:<token>`.
- **Units, groups and delegated administration:**
  - organisational units (for example schools or departments) in a tree up to 5 levels deep
  - groups per unit or for the whole organisation, and sharing with groups
  - unit admins who manage users and groups only within their units, up to the presenter or analyst role
- **Exam mode** (`participant_access: sso`), opt-in per presentation:
  - participants sign in through OIDC before joining, optionally limited to e-mail domains or IdP groups
  - only a per-presentation pseudonym is stored, never names, e-mail addresses or IdP subjects
  - open joining without login stays the default
- **Compliance:**
  - **data exports** for access requests: "my data" for operators, any account for admins, and "my answers" for participants
  - **retention per presentation**
  - **legal holds** on presentations and users
  - an optional **trash** (soft delete) and **four-eyes approval** for deleting users or erasing results
  - a **hash-chained audit log** with Ed25519-signed exports, verified with `plenum audit verify`
- **Integrations** ([INTEGRATIONS.md](INTEGRATIONS.md)):
  - signed, expiring, revocable **embed links** that show a redacted big screen
  - a **PowerPoint add-in** that advances Plenum together with the deck
  - a **Google Slides add-on** and a **"Present in Plenum"** link that imports a shared deck safely (allow-listed hosts, public addresses only)
  - a **Microsoft Teams** meeting app (side panel and shared stage) and a **Zoom App**
  - `make integrations` builds and validates the packages; publishing them in each vendor's store is a manual step
- **Collaborative editing:**
  - see who else has the presentation open and which slide they are on
  - "X is editing this slide" hints that never block
  - edits to different slides merge automatically
  - when two people change the same slide, you choose to keep yours or take theirs, as an undoable step
  - viewers see changes live, read-only
- **Organisation template gallery:** publish a presentation as a template for your organisation (admins by default, presenters if granted with `rbac.grants`), with search and filters by category and language, plus featuring and unpublishing.
- **Image choice** question: options are pictures with required alt text and optional captions, single or multiple choice, with thumbnails in the results and full keyboard and screen-reader support.
- **Slider with target** question: a slider over a configurable range with unit and end labels, and an optional hidden target revealed by the presenter. Results show a histogram with mean and median, and after the reveal the target, a tolerance band, the mean absolute error and the share within tolerance.
- **Video** in questions and content slides:
  - uploads of MP4 or WebM, detected from the file contents, with WebVTT captions and range requests
  - embeds from YouTube (no-cookie player), Vimeo and configured PeerTube hosts, all off by default and added to the CSP only when enabled
  - the presenter controls playback on every big screen, kept in sync by the server clock
  - nothing plays automatically, and phones get the video only when the presenter enables it
- **Analytics over time:**
  - each run of a presentation is recorded as a session, with a label and a cohort
  - compare rounds, sessions or cohorts side by side with the changes between them
  - trend charts across sessions, with an accessible data table
  - export the comparison as CSV or Excel, and a trend section in the Markdown report
  - breakdowns of groups smaller than `privacy.min_group_size` (default 5) are hidden on the server
- **AI assistant (optional, off by default):**
  - backends for local Ollama, any OpenAI-compatible endpoint (llama.cpp, vLLM, Mistral and other EU-hosted APIs) and the Anthropic API, tried in order
  - uses: question drafts from slides or documents, themes and quotes from open answers and Q&A, and follow-up question suggestions
  - falls back to the built-in non-AI code whenever AI is off, busy, rate-limited or fails
  - privacy: no participant IDs, nicknames, e-mail answers or hidden entries are ever sent, and e-mail addresses, phone numbers and personal ID numbers are masked
  - prompt-injection hardening: participant text is sent as marked, escaped data, output must match a strict JSON shape, and quoted answers must exist word for word
  - every result shows whether it came from AI and where the data was processed
  - opt-out per presentation, a per-user rate limit, and audit entries that record sizes but never content
  - DPIA notes in [SECURITY.md](SECURITY.md)
- **Projector mode:** a WCAG-checked high-contrast variant of every theme and a big-screen text size of 80–160 %, switchable live from the console or with `C`, `+` and `-`.
- **Installable app (PWA)** with an offline app shell, so a phone that loses the network still opens the join page and keeps its queued answers.
- **WebSocket transport** as an option (`server.websocket`), with the same snapshot frames as Server-Sent Events, for networks whose proxies break SSE.
- **Phone remote:** control a presentation from your phone (next/previous, reveal, lock, timer, Q&A moderation) via a signed, expiring link that you can revoke.
- **Better PowerPoint import:** speaker notes become slide notes, and each slide's main picture is kept, re-encoded without its metadata. There is also an export guide for Keynote, ODP and Google Slides.
- **More import formats:** questions from CSV, Excel, Kahoot templates and Mentimeter result files, with a preview and per-row errors before saving.
- **Markdown** import and export of whole presentations, round-tripping every slide type. `.md` files are accepted wherever files are imported.
- **Accessibility:** an automated axe-core check of every view (`npm run a11y`, also in CI), and accessibility statement templates in Swedish and English ([ACCESSIBILITY.md](ACCESSIBILITY.md)).
- **Undo and redo** in the editor (`Ctrl+Z`, `Ctrl+Shift+Z` or `Ctrl+Y`) for every change to slides, text, options, design and settings.
- **Voting timers** on every interactive question, not just quizzes: the presenter can start, pause, add 30 s or reset, and voting locks when time runs out. The timer survives a server restart.
- **Hide and skip slides:** hidden slides are skipped by next/previous and never offered in audience pace, but the presenter can still jump to them.
- **Folders and tags** on the dashboard, with filters and search. Filing is personal, so it also works for presentations shared with you.
- **Charts in results and exports:** the results page shows each question's chart, and CSV/Excel exports get a *Chart n* sheet with the chart data.
- **Sharing with colleagues:**
  - viewer, editor and co-owner access per presentation, capped by the colleague's own role
  - a share dialog with user search and an optional e-mail notification
  - a *Shared with me* tab
  - every grant, change and revoke is audited
  - all presentation routes go through one permission check, with IDOR tests
- **E-mail (optional SMTP):**
  - forgotten-password links
  - admin invitations with a set-password link
  - messages in all five languages
  - links are single-use, short-lived, stored only as hashes and kept out of server logs
  - a password reset signs the user out everywhere
- **Results reports** in PDF, PowerPoint and Markdown on the results page and `/results/export/{pdf,pptx,md}`:
  - a title page, then one page per slide with a visual of its results
  - pseudonymous: no participant IDs, e-mail answers or hidden answers
  - Markdown escapes participant text and defuses links
  - the PDF uses a built-in font: Nordic letters print, emoji print as "?"
- **Smarter word clouds:** similar entries are merged, ignoring case and accents, stripping plurals in en/sv/nb/da/fi and fixing small typos, with no AI. The presenter can see and undo each merge, and open-text answers are grouped into themes on the results page and in the presenter console.
- **Skip logic (branching)** in self-paced surveys:
  - rules like "if the answer is X, go to slide S or end"
  - forward jumps only, so no loops
  - the server enforces each participant's path
  - a sentence-style rule builder and a flow overview in the editor
  - a *Paths* sheet in the export
- **Team quizzes:**
  - 2–12 teams, chosen by participants or auto-balanced
  - team score is the average or the sum of member points
  - teams lock once the quiz starts
  - a team leaderboard on the big screen and a team badge on phones
  - *Teams* and *Team members* sheets in the export
- **Command-line listen options** (#5): `serve`, `config check` and `config print` accept `-listen HOST:PORT`, `-address HOST`, `-port N` and `-public-url URL`, which override `server.listen` and `server.public_url`. When only the port changes, a `localhost` public URL follows the new port. `healthcheck` accepts `-address` and `-port`.
- **Forms** (#8): a slide type with short and long text, number, e-mail, single and multiple choice, checkbox, date and 1–5 rating fields, with required fields, help text, per-field summaries and one export column per field. E-mail addresses never appear in live views.
- **New question types** (#8):
  - **100 points:** participants share a budget between options.
  - **Number guess:** the correct value is hidden until the presenter reveals it; results show a histogram.
  - **2×2 matrix:** with tap-to-place, keyboard and slider input.
  - **Pin on image:** results show as a heat map.
- **Offline answer queue** (#8): answers, questions, upvotes and nicknames are saved on the phone (IndexedDB, then localStorage, then memory) until the server confirms them. They survive reloads and sleep, and are sent automatically when the connection returns.
- **Idempotency keys** (#8): an `Idempotency-Key` header on answers and Q&A questions, so a resent request is never counted twice.
- **Charts on content slides** (#8): 16 presenter-authored chart types (column, bar, grouped, stacked, line, area, pie, donut, scatter, radar, funnel, gauge, waterfall, table and more), with a data grid and CSV/TSV paste from Excel or Google Sheets.
- **Fonts** (#8): 15 new self-hosted fonts, 21 in total, grouped by style and downloaded only when used.
- **Themes** (#8): 17 new style themes, 39 in total, all WCAG 2.1 AA checked: professional, executive, corporate, minimal, academic, technical, artisan, studio, gallery, playful, bold, elegant, classic, retro, futuristic, cinematic and organic. A theme can suggest a font, frame and layout, without overriding your own choices.
- **Templates** (#8): 19 new templates, 27 in total, including one per style theme, a charts showcase and a planning workshop. The template picker has search.
- **Translations** (#8): all new text is in English, Swedish, Norwegian, Danish and Finnish.
- **Helm chart** (v0.6) in `deploy/helm/plenum`:
  - one pod with SQLite, or cluster mode with PostgreSQL/MariaDB and Redis/NATS when `replicaCount > 1` or autoscaling is on; rendering fails with a clear message when the database or bus is missing
  - configuration in a ConfigMap, secrets only in a Secret mounted as files for the `*_file` keys (or `existingSecret`)
  - Ingress with SSE/WebSocket-friendly ingress-nginx settings, NetworkPolicy, PodDisruptionBudget, HorizontalPodAutoscaler, ServiceMonitor, `helm test`
  - non-root, read-only root filesystem, no capabilities, `Localhost` seccomp and AppArmor profiles (or `RuntimeDefault`)
- **New poll types** (v0.7), see [USAGE](USAGE.md#question-types):
  - **Yes/No**, with an optional *Don't know* and labels in the presentation's language; skip logic on the answer
  - **Net Promoter Score** (0–10) with the score, the promoter/passive/detractor split and a histogram; skip logic on a range
  - **Fill in the blanks**: a sentence with 1–10 blanks, one word cloud per blank
  - **Categorise**: participants put items into 2–6 groups; results as a table
- **New quiz types** (v0.7), all with the same timer, reveal, speed bonus, teams and leaderboard, and in the exports, reports and analytics, see [USAGE](USAGE.md#quiz-types):
  - **True or false**, **type the answer** (accepted answers matched without regard to case, accents and punctuation, optionally with small typos) and **closest number** (tolerance, then fewer points further away)
  - **Correct order** and **matching pairs** (keyboard accessible), with optional partial credit; **sort into groups**, scored per item
  - **Graded free text**: answers on an accepted list are graded automatically; the presenter grades the rest as correct, partly correct (with points) or incorrect, with an optional comment the participant sees after the reveal. Grades update the leaderboard and exports and are audited.
  - an optional **explanation** on every quiz question, shown after the reveal and included in exports
  - per-participant **option shuffling** on multiple choice, image choice and choice quizzes (deterministic per participant; results keep the original options)
  - answers stay secret until the reveal: correct orders, pairs, groups, accepted answers and explanations are held back by the server, and matching partners get per-session random ids
- **Vertical words in clouds** (v0.7): word clouds and fill-in-the-blanks clouds have a *Word direction* setting (horizontal, mixed — the default, about 30 % vertical — or mostly vertical). Vertical words read bottom to top; collision detection uses rotated boxes; the screen, PDF and PowerPoint place the same words vertically; the accessible table stays horizontal and reduced motion is respected.
- **CSV import** of the new types and settings (`categories`, `explanation`, `partial_credit`, `fuzzy`, `dont_know`), and Markdown round trips of all of them.
- **Kubernetes manifests** (v0.6) in `deploy/kubernetes`: a kustomize base and a three-replica PostgreSQL + Redis overlay, a seccomp allow-list generated from the systemd unit's `SystemCallFilter` and the sandbox deny-list, a container AppArmor profile, and a DaemonSet or security-profiles-operator objects to install them on nodes. CI lints and renders them and validates them with `kubeconform -strict`. See [KUBERNETES.md](KUBERNETES.md).
- **Durable answer receipts** (v0.7): "your answer is saved" now means the answer is in the database.
  - the phone keeps an answer until the server confirms the commit; it shows *waiting for connection*, *sent* and *saved*, announced to screen readers in all five languages; only *saved* has the green tick
  - each answer is stored with its idempotency key in one transaction (new table `answer_keys`, migration for SQLite, PostgreSQL and MySQL/MariaDB), so resends after a crash are counted once
  - group commit with a bounded wait (`live.commit_delay`, default 10 ms; `live.commit_timeout`, default 5 s, then `202` and the phone asks again); a failed write answers `503 not_saved`
  - `live.durability: durable|fast` (default `durable`); exam mode and the new per-presentation setting `durable_answers` (binding votes) always use `durable`. The mode is shown in the admin overview, `/api/v1/info` and `/metrics` (`plenum_answer_durability_mode`, `plenum_answer_commit_wait_seconds`, `plenum_answer_receipts_total`)
  - crash tests kill a real server process with SIGKILL around the commit, on SQLite and PostgreSQL
- **Signed, reproducible releases** (v0.7): a release workflow for `v*` tags ([RELEASES.md](RELEASES.md)):
  - static binaries for Linux, macOS (amd64, arm64) and Windows (amd64), rebuilt in a second directory on every release to prove they are byte-identical; `make repro-check` and a CI job do the same for linux/amd64
  - `SHA256SUMS` signed with Sigstore cosign (keyless, GitHub OIDC), SLSA build provenance and SBOM attestations
  - SBOMs in SPDX and CycloneDX JSON for the Go binary and the npm web build, plus an SPDX SBOM of the image
  - a signed multi-arch image `ghcr.io/rom/plenum` that contains the release binary itself (`deploy/docker/Dockerfile.release`)
  - verification steps, the versioning and deprecation policy and a proposed support/LTS policy in [RELEASES.md](RELEASES.md)
- **Upgrade and rollback guide** (v0.7): [UPGRADING.md](UPGRADING.md) covers backups (SQLite online and offline, `pg_dump`, `mysqldump`), how migrations behave, upgrades for systemd, Docker, Helm and cluster mode (mixed versions during a rolling upgrade), rollback and post-upgrade checks.
- **`plenum version`** (v0.7) also prints the source commit, the build date (the commit time, `SOURCE_DATE_EPOCH`) and the Go toolchain; `-json` for scripts. The first line is unchanged.
- **`plenum_build_info`** metric (v0.7) with `version`, `commit` and `goversion` labels, to see the versions of all nodes during a rolling upgrade.
- **Content catalogue** (v0.7): reusable questions, slides, quiz sets and templates, see [USAGE](USAGE.md#content-catalogue):
  - a **Catalogue** page (also from the dashboard) and an editor panel to search, preview, multi-select and insert items after the current slide; **Save to catalogue** on any slide, for a selection of quiz questions and for whole presentations
  - full-text search over titles, options, explanations and tags with filters for kind, slide type, quiz kind, language, topic, objective, difficulty, status, scope, owner and tags, sorted by relevance, recency or use; indexed and paged the same way on SQLite, PostgreSQL and MySQL/MariaDB
  - scopes **personal**, **unit** (unit admins publish) and **organisation** (`template.publish`), enforced on the server
  - versions with a **draft → review → approved → retired** flow; the new grantable permission `catalogue.review` approves (administrators by default, unit admins for their units); every status change is audited; editing approved content makes a new draft version
  - provenance on inserted slides and a one-click **update to the newer approved version** in the editor
  - an administrator switch to allow only approved items in presentations
  - per-question **statistics**: uses, answers, share correct, average time to answer (measured on the server), option distribution, discrimination index (top vs bottom 27 %) and flags (too easy, too hard, possibly ambiguous, low discrimination, small sample), aggregates only and withheld below `privacy.min_group_size`
  - **random questions** drawn from a quiz set or by tags and difficulty when a session starts, fixed and recorded per session; **shuffled question order** per participant in self-paced presentations
  - import and export as YAML or JSON (`plenum-catalogue` files, or one item per slide of any presentation), and CSV import with `tags`, `difficulty`, `topic` and `objective`
  - new tables `catalogue_items`, `catalogue_versions`, `catalogue_terms`, `catalogue_usage`, `catalogue_draws` and `app_settings` (migration 12 for SQLite, PostgreSQL and MySQL/MariaDB)
- **Break down by…** (v0.7), see [USAGE](USAGE.md#break-down-by):
  - crosstabs of a choice, scale, slider, number or NPS question by a single-choice or yes/no question, per session, using each participant's final answer; counts, row and column percentages, or distribution, mean, median and NPS per group; *No answer* and answered-only-one counts
  - results page (picker, table, grouped bar chart with legend and the table as its text alternative, CSV/XLSX), a compact version in the presenter console, and a snapshot on the big screen only after **Show on big screen** (audited)
  - small groups are merged into *Other (small groups)*, which is grown until it cannot be recovered by subtraction; new `privacy.breakdown_min_group_size` (default 5) and per-presentation `settings.breakdown_min_group`, which can only raise it; one suppressed table for every output, see [THREATMODEL](THREATMODEL.md#breakdowns-and-differencing-attacks)
- **Session insights** (v0.7) on the analytics page: response rate, funnel and drop-off per question, median time to answer, quiz difficulty and discrimination, a participation timeline and Q&A analytics, with CSV/XLSX export (audited)
- **Report builder** (v0.7) on the results page: choose sections (summary, per-question results, breakdowns, quiz, Q&A, open-text themes, session insights, AI insights), sessions and a format (PDF, PowerPoint, Excel, CSV, Markdown), with a data table after every chart; save the choice as a named report definition per presentation (new table `report_definitions`, migration 13)
- **Usage dashboard** (v0.7) under **Admin → Usage**: sessions, participants and active presenters per unit and day, week or month, aggregated only, scoped to a unit admin's units, with audited CSV/XLSX export
- **PDF reports** declare their language (`/Lang`) and display their title; they are still not tagged PDFs

### Changed
- **Builds** (v0.7): `make build`, the Dockerfile and the release builds clear the Go build ID and stamp the commit and its time, so a build no longer depends on when or where it ran. The Dockerfile takes `COMMIT` and `SOURCE_DATE_EPOCH` build arguments (`make docker` passes them).
- **Organisation templates** (v0.7) are now content catalogue items (kind `template`, organisation scope, approved). Migration 12 moves the existing templates and drops `org_templates`; the gallery API and UI are unchanged.
- **Framing** (v0.3): `server.frame_ancestors` now defaults to `'none'`. Only embed and integration pages can be framed, by `'self'` and the hosts in `integrations.frame_ancestors`. If you frame the whole app elsewhere, set `server.frame_ancestors` explicitly.
- **Go version** (#4): Go 1.26.11 is now required. It fixes standard-library vulnerabilities in `net/http` and `crypto/x509` that the code reaches (GO-2026-6859, GO-2026-6809, GO-2026-6617 and others).
- **Dependencies** (#7): `github.com/go-jose/go-jose/v4` updated (Dependabot).
- **Answer latency** (v0.7): with the default `live.durability: durable`, answer requests wait for the database commit, about 10–15 ms more per answer in the load test. Set `live.durability: fast` for the old behaviour, which now says *sent*, not *saved*. SQLite runs with `synchronous=FULL` in durable mode.

### Fixed
- **Confirmation questions use the app's own dialog** (v0.7): "Delete presentation?" and the other 21 confirmations, plus the legal-hold release reason, used the browser's built-in `confirm()`/`prompt()` boxes, which ignore the theme, dark mode and the chosen language of the buttons. They now open a themed dialog whose button names the action (**Delete**, **Revoke all embed links**, **Reset answers**…). Destructive actions have a red button and start with focus on **Cancel**; Escape, the close button and the backdrop cancel. The accessibility run fails if a browser dialog appears.
- **Content catalogue looked empty or broken** (v0.7): the list reloaded itself every 250 ms (its load effect read its own result), so results flickered and filter changes seemed to do nothing; it now loads once per change. Filters offer only the slide types and languages that exist, with item counts, and the empty states say whether filters hide everything or the catalogue is empty. A new installation gets **starter content**: the built-in examples' questions and quiz sets as approved organisation items tagged `starter`, added once (`catalogue.starter_content`, default on; **Add starter content** and `POST /api/v1/catalogue/starter` for administrators). The list response has a new `facets` object with counts by kind, slide type and language.
- **CSV import** (v0.7): the `explanation` column is now also read for plain choice quizzes, and tags may be separated by `;` or `,` as well as `|`.
- **CI checkout** (#3, #6): repository checkout works with SHA-256 object IDs, and jobs that start after a PR is merged no longer fail at checkout.
- **Lost answers after a crash** (v0.7): before, a crash could lose up to about 0.5 s of answers that phones had already shown as registered. After a restart, a session whose saved state is older than its stored answers now adopts the newer round instead of hiding them.
- **Concurrent migrations** (v0.7): cluster nodes that start together against a PostgreSQL or MySQL/MariaDB database that needs migrating no longer fail with duplicate-object errors and restart. Migrations now run under a database lock (`pg_advisory_lock`, `GET_LOCK`), so one node applies them and the others wait.
- **Newer schema** (v0.7): starting an older binary against a database migrated by a newer release still fails, now with an error that names both schema versions and the way out (run the newer release or restore the backup).

### Security
- **Join-code enumeration** (#3): unknown join codes on any audience endpoint now spend a per-IP miss budget (`rate_limit.code_misses_per_minute_per_ip`, default 30). Before this, all codes could be swept without throttling.
- **systemd unit** (#3): the unit now allows the `@sandbox` system-call group, so Plenum's in-process Landlock and seccomp sandbox can start. Previously these failed, and with `hardening: required` the server refused to start.

## [0.1.0] - 2026-12-02

The first release, the MVP (#2). See [MVP.md](MVP.md) for scope and acceptance criteria.

### Added
- Participants join with a code or QR code, in the browser, with no app and no login.
- Question types: multiple choice, word cloud, open text, scale and rating, ranking, quiz with timer, points and leaderboard, Q&A with upvotes and moderation, and content slides.
- Real-time results: server-side aggregation and Server-Sent Events snapshots every 250 ms.
- Presenter console separate from the big screen: next/previous, hide and reveal results, lock, reset rounds, keyboard shortcuts, speaker notes.
- Editor with live phone and big-screen preview, self-paced (audience pace) mode, emoji reactions, and nicknames for quizzes.
- Anonymous participation with double-vote protection, and a profanity filter for five languages.
- CSV and Excel export: pseudonymous, safe against formula injection.
- Slides to questions (PPTX or outline) and conversation to recap slides, both computed locally.
- Branding: logo, colours, backgrounds, frames, layouts, 22 themes, 6 fonts and 8 templates.
- UI in English, Swedish, Norwegian, Danish and Finnish.
- Operations:
  - RBAC (admin, presenter, analyst), Argon2id passwords, TOTP MFA, OIDC SSO with role mapping, and an audit trail.
  - `/healthz`, `/readyz` and `/metrics`, plus an admin overview.
  - YAML configuration with `${ENV}` and `*_file` secrets.
  - SQLite, PostgreSQL or MariaDB.
- Hardening: Landlock, seccomp, `no_new_privs`, capability drop, a hardened systemd unit, and AppArmor and SELinux policies.
- Tests: Go coverage at or above 90 %, category test suites, fuzzing, and a load-test tool.

[Unreleased]: https://github.com/rom/Plenum/commits/rom
[0.1.0]: https://github.com/rom/Plenum/pull/2
