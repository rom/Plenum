# Examples

Ready-made presentations, deployment recipes and API scripts. The YAML files
in [`presentations/`](presentations) are also built into the binary as the
**templates** offered under **Templates** on the dashboard.

## Use cases

| Scenario | Presentation | What it shows |
|---|---|---|
| **All-hands meeting** (hundreds of people, one big screen) | [`all-hands-pulse.yaml`](presentations/all-hands-pulse.yaml) | Word cloud mood check, multiple choice priorities, scale statements, moderated anonymous Q&A for leadership, open "stop doing" answers |
| **Classroom** (Swedish UI, phones in class) | [`classroom-checkin.yaml`](presentations/classroom-checkin.yaml) | Lesson start check-in, results on phones, profanity *block* mode, Atkinson Hyperlegible font for readability |
| **Workshop / retrospective** | [`workshop-retro.yaml`](presentations/workshop-retro.yaml) | Open answers as cards with *pre-moderation* (nothing reaches the screen before approval), ranking of improvement areas, multi-select commitments |
| **Remote meeting next to Teams / Zoom / PowerPoint** | [`remote-icebreaker.yaml`](presentations/remote-icebreaker.yaml) | Short warm-up; share the *screen view* window in the call, keep the *presenter view* on your own monitor, participants answer in a browser tab or on their phone |
| **Quiz** | [`nordic-quiz.yaml`](presentations/nordic-quiz.yaml) | Timed questions, speed-based points, nicknames, automatic reveal and leaderboard |
| **Training evaluation (asynchronous)** | [`training-evaluation.yaml`](presentations/training-evaluation.yaml) | *Audience pace*: participants open the link whenever they like and answer all questions in their own time; results hidden from participants |
| **Town hall Q&A** | [`town-hall-qa.yaml`](presentations/town-hall-qa.yaml) | Anonymous questions with upvotes and moderation, high-contrast theme for large halls |
| **Planning workshop** | [`planning-workshop.yaml`](presentations/planning-workshop.yaml) | Check-in *form* (e-mail only in the export, moderated free text), *number guess* revealed by the presenter, *100 points* for priorities, *2×2 effort/impact matrix*, *pin* where people sit |
| **Decision workshop** | [`decision-workshop.yaml`](presentations/decision-workshop.yaml) | *Quadrant brainstorming* (SWOT), *prediction → reveal → reflection*, a *before/after* confidence check, *best–worst* and *pairwise* prioritisation, *two-axis positioning* with a preset and steps, and a quiz that asks how sure people are |
| **Multilingual** | [`nordic-languages.yaml`](presentations/nordic-languages.yaml) | Norwegian, Danish and Finnish questions; the audience language is Norwegian (`language: nb`), so phones and the big screen show Plenum's own texts in Norwegian whatever the presenter's interface language (any of en, sv, nb, da, fi can be chosen) |
| **Business review with numbers** | [`quarterly-review-charts.yaml`](presentations/quarterly-review-charts.yaml) | Content slides with presenter-authored data charts (columns, donut, line, funnel, KPI gauge, waterfall, radar, stacked bars, table) between audience questions |

### Style templates

One template per style theme. Each uses the theme of the same name with its suggested font and frame.

| Style | Presentation | Scenario |
|---|---|---|
| Professional | [`professional-client-kickoff.yaml`](presentations/professional-client-kickoff.yaml) | Client workshop kickoff: success word cloud, 90-day outcome, risk ranking, confidence scale, Q&A |
| Executive | [`executive-leadership-pulse.yaml`](presentations/executive-leadership-pulse.yaml) | Board/leadership briefing pulse with results hidden until revealed |
| Corporate | [`corporate-quarterly-all-hands.yaml`](presentations/corporate-quarterly-all-hands.yaml) | Quarterly all-hands with a numbers quiz, priorities, engagement statements and moderated Q&A |
| Minimal | [`minimal-daily-standup.yaml`](presentations/minimal-daily-standup.yaml) | Five-minute daily stand-up check-in, results on phones |
| Academic | [`academic-seminar.yaml`](presentations/academic-seminar.yaml) | University seminar: prior knowledge, concept quiz, muddiest point |
| Technical | [`technical-incident-review.yaml`](presentations/technical-incident-review.yaml) | Blameless incident review: detection, contributing factors, follow-ups |
| Artisan | [`artisan-workshop-feedback.yaml`](presentations/artisan-workshop-feedback.yaml) | Craft workshop feedback |
| Studio | [`studio-design-critique.yaml`](presentations/studio-design-critique.yaml) | Design critique with "I like / I wish" cards and a fix-first ranking |
| Gallery | [`gallery-exhibition-feedback.yaml`](presentations/gallery-exhibition-feedback.yaml) | Self-paced exhibition visitor feedback by the exit |
| Playful | [`playful-classroom-quiz.yaml`](presentations/playful-classroom-quiz.yaml) | Kids' animal quiz with nicknames, profanity blocked |
| Bold | [`bold-product-launch.yaml`](presentations/bold-product-launch.yaml) | Product launch hype: teaser quiz, excitement scale, Q&A |
| Elegant | [`elegant-gala-qa.yaml`](presentations/elegant-gala-qa.yaml) | Gala or wedding: wishes, couple trivia, moderated toasts |
| Classic | [`classic-board-meeting.yaml`](presentations/classic-board-meeting.yaml) | Formal annual board meeting with anonymous votes per agenda item |
| Retro | [`retro-80s-trivia.yaml`](presentations/retro-80s-trivia.yaml) | 80s team trivia night with leaderboard |
| Futuristic | [`futuristic-hackathon-ideation.yaml`](presentations/futuristic-hackathon-ideation.yaml) | Hackathon ideation: pitches, challenge vote, judging criteria, roles |
| Cinematic | [`cinematic-movie-night.yaml`](presentations/cinematic-movie-night.yaml) | Film club: vote on the film, rate it, favourite scene |
| Organic | [`organic-sustainability-workshop.yaml`](presentations/organic-sustainability-workshop.yaml) | Sustainability workshop: quiz, habits, ideas, commitments |

### Working side by side with PowerPoint, Teams or Zoom

1. Open the presentation in Plenum and choose **Present**. You get two windows:
   the **presenter view** (controls, speaker notes, what participants see,
   moderation queue) and the **screen view** (`Open screen` button).
2. Put the screen view on the projector or share *that window* in Teams/Zoom.
   Keep PowerPoint in another window; switch with Alt-Tab / Cmd-Tab.
3. Drive everything from the presenter view with its keyboard shortcuts
   (next/previous, show/hide results, lock voting — see docs/USAGE.md).
4. Remote participants scan the QR code from the shared screen or type the
   code at the join page — no app, no account.

## Running Plenum

| File | |
|---|---|
| [`docker-compose.sqlite.yml`](docker-compose.sqlite.yml) | One container, SQLite volume — simplest production-like setup |
| [`docker-compose.postgres.yml`](docker-compose.postgres.yml) | Plenum + PostgreSQL 16 |
| [`docker-compose.mariadb.yml`](docker-compose.mariadb.yml) | Plenum + MariaDB 11 |
| [`docker/`](docker) | Container configuration files used by the compose files |
| [`secrets/`](secrets) | How to create the secret files (never committed) |
| [`nginx/plenum.conf`](nginx/plenum.conf) | TLS reverse proxy with unbuffered Server-Sent Events |
| [`caddy/Caddyfile`](caddy/Caddyfile) | Caddy with automatic HTTPS, `flush_interval -1` for SSE |
| [`kubernetes/plenum.yaml`](kubernetes/plenum.yaml) | Deployment (non-root, read-only rootfs, RuntimeDefault seccomp), Service, Ingress with SSE annotations |
| [`loadtest/RESULTS.md`](loadtest/RESULTS.md) | Load test results (thousands of simultaneous participants) |
| [`loadtest/cluster-baseline-2026-12-03/`](loadtest/cluster-baseline-2026-12-03) | Cluster load test baselines (1 and 3 nodes, SSE and WebSocket; see [LOADTEST.md](../docs/LOADTEST.md)) and [`loadtest/cluster-deck.yaml`](loadtest/cluster-deck.yaml) |

All containers run as non-root with all capabilities dropped,
`no-new-privileges`, and a read-only root file system.

```bash
# quick start with SQLite
openssl rand -base64 24 > examples/secrets/admin_password
docker compose -f examples/docker-compose.sqlite.yml up -d --build
# sign in at http://localhost:8080/login as admin@example.org with that password
```

## API scripts

```bash
cd examples/api
. ./login.sh admin@example.org                      # exports BASE, COOKIES, CSRF
./create-from-yaml.sh ../presentations/nordic-quiz.yaml   # import + start, prints join code
./join-and-vote.sh 123456                           # act as a participant, stream live updates
./export-results.sh <presentation-id>               # download .xlsx and .csv
```

Write your own presentations in YAML using the same structure as the files in
`presentations/`; the format is documented in [docs/USAGE.md](../docs/USAGE.md)
and [docs/API.md](../docs/API.md).
