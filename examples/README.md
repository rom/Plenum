# Examples

Ready-made presentations, deployment recipes and API scripts. The YAML files
in [`presentations/`](presentations) are also built into the binary as the
**templates** offered under **Templates** on the dashboard.

Each file starts with a `template:` block (`category`, `tags`, optional
`minutes`) that the templates dialog filters by; it is checked when Plenum
starts and ignored when the file is imported as a presentation.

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

### More templates

Templates for further occasions, in all five audience languages (the presentation's `language` setting).

| Scenario | Presentation | Language | What it shows |
|---|---|---|---|
| **New starter onboarding** | [`new-starter-onboarding.yaml`](presentations/new-starter-onboarding.yaml) | English | Welcome, an introduction form, learning preferences, where to find answers, what is still unclear, Q&A; progress meter |
| **Conference keynote** | [`conference-keynote-qa.yaml`](presentations/conference-keynote-qa.yaml) | English | Large-audience warm-up, prior-knowledge slider, before/after readiness, moderated Q&A with upvotes, keynote rating |
| **University lecture** | [`university-lecture-recap.yaml`](presentations/university-lecture-recap.yaml) | English | Descriptive statistics recap quiz (choice, true/false, type the answer, number, matching) with leaderboard and the unclear points |
| **Team health check** | [`team-health-check.yaml`](presentations/team-health-check.yaml) | English | Red-to-green ratings on nine areas, trend, best–worst choice of what to improve, four Ls board, psychological safety |
| **Sprint review** | [`sprint-review.yaml`](presentations/sprint-review.yaml) | English | Burndown chart, demo feedback, backlog on value/risk positioning, pairwise comparison, stakeholder Q&A |
| **Customer feedback session** | [`customer-feedback-session.yaml`](presentations/customer-feedback-session.yaml) | English | NPS, 100 points for the roadmap, desirability/feasibility positioning, frustrations ranking, optional follow-up form |
| **Safety briefing** | [`safety-briefing-check.yaml`](presentations/safety-briefing-check.yaml) | English | Fire safety essentials with a knowledge check (choice, true/false, PASS in order, emergency number), confidence before/after, hazards |
| **Wedding or party quiz** | [`party-quiz-game.yaml`](presentations/party-quiz-game.yaml) | English | Two teams, love and wedding trivia, sounds for countdown, reveal and leaderboard, wishes for the hosts |
| **Brainstorming** | [`brainstorm-idea-voting.yaml`](presentations/brainstorm-idea-voting.yaml) | English | Timed silent brainstorm, break countdown, dot voting, best–worst, effort/impact positioning |
| **Event feedback survey** | [`event-feedback-survey.yaml`](presentations/event-feedback-survey.yaml) | English | Self-paced survey with a road progress meter: NPS, sessions attended, ratings, keep and change |
| **Sales kickoff** | [`sales-kickoff.yaml`](presentations/sales-kickoff.yaml) | English | Regional teams, target guess, sales fundamentals quiz with team leaderboard and sounds, investment points, leadership Q&A |
| **Sports trivia** | [`sports-trivia-night.yaml`](presentations/sports-trivia-night.yaml) | English | Automatic teams, every kind of quiz question (order, match, categorise, number), two leaderboards |
| **Puzzle break** | [`puzzle-break.yaml`](presentations/puzzle-break.yaml) | English | A crossword that fills in on the big screen as words are solved, a classic bingo the presenter calls, and a buzzword bingo built from the audience's own word cloud |
| **Parent–teacher evening** | [`foraldramote-skola.yaml`](presentations/foraldramote-skola.yaml) | Swedish | How the children are doing, term priorities, how parents want information, moderated questions to the teachers |
| **Lesson exit ticket** | [`exit-ticket-lektion.yaml`](presentations/exit-ticket-lektion.yaml) | Swedish | Self-paced end-of-lesson check: understanding, fill in the blank, pace, the question still open |
| **Book club** | [`bokklubb.yaml`](presentations/bokklubb.yaml) | Norwegian | How far everyone got, the book in one word, characters on two axes, a 1–6 dice score, discussion questions with votes |
| **Election or debate night** | [`valgvake-debattkveld.yaml`](presentations/valgvake-debattkveld.yaml) | Norwegian | Key issues, for/against before and after the debate, questions to the panel, a quiz about the Storting with leaderboard |
| **Change-management town hall** | [`faellesmode-forandring.yaml`](presentations/faellesmode-forandring.yaml) | Danish | Feelings and confidence before/after, why we change, needs, start/stop/continue, questions to leadership with a public follow-up list |
| **Wellbeing check-in** | [`trivselstjek.yaml`](presentations/trivselstjek.yaml) | Danish | Anonymous mood and energy check with a one-minute breathing countdown and where to find help |
| **Course kickoff** | [`kurssin-aloitus.yaml`](presentations/kurssin-aloitus.yaml) | Finnish | Expectations, prior knowledge before/after, how people learn, study hours, topic points, questions about the course |
| **Science fair** | [`tiedemessut.yaml`](presentations/tiedemessut.yaml) | Finnish | Feather-and-hammer prediction, science quiz of several kinds with sounds and leaderboard, visitor vote for favourite projects |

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
| [`nginx/plenum.conf`](nginx/plenum.conf) | TLS reverse proxy with unbuffered Server-Sent Events, WebSocket upgrades and a 70 MB upload limit |
| [`caddy/Caddyfile`](caddy/Caddyfile) | Caddy with automatic HTTPS, `flush_interval -1` for SSE |
| [`apache/plenum.conf`](apache/plenum.conf) | Apache 2.4 with TLS from certbot, unbuffered Server-Sent Events (`flushpackets=on`), WebSocket (`upgrade=websocket`), one-hour stream timeouts and a 70 MB upload limit |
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
