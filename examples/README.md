# Examples

Ready-made presentations, deployment recipes and API scripts. The YAML files
in [`presentations/`](presentations) are also built into the binary as the
**templates** offered under *New → From template* in the editor.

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
| **Multilingual** | [`nordic-languages.yaml`](presentations/nordic-languages.yaml) | Norwegian, Danish and Finnish questions; participants' UI follows their browser language (en, sv, nb, da, fi) |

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
