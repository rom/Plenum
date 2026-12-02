# Examples

| Folder / file | What it shows |
|---|---|
| `decks/classroom-swedish-history.yaml` | Classroom quiz in Swedish with nicknames, speed bonus, leaderboard, moderated Q&A |
| `decks/all-hands-q4.yaml` | All-hands for 1,000+ people: word cloud, hidden-until-reveal poll, moderated anonymous Q&A, reactions |
| `decks/workshop-design-sprint.yaml` | Workshop: idea wall, tag cloud, ranking, sign-up form, image slide |
| `decks/remote-retro-self-paced.yaml` | Asynchronous (self-paced) retro to share in Teams/Slack |
| `decks/training-onboarding-video.yaml` | Training with video, knowledge-check quiz and evaluation scales |
| `generate/strategy-outline.md` | Outline to turn into questions (mixed, poll or quiz mode) |
| `generate/meeting-transcript.txt`, `generate/samtal-svenska.txt` | Conversations to turn into summary slides (English, Swedish) |
| `branding/` | Custom theme JSON, logo/font upload notes |
| `api/full-flow.sh` | Complete API walkthrough with curl + jq |
| `api/monitoring.sh`, `api/prometheus.yml` | Health, metrics and overview endpoints |

Import any deck:

```bash
plenum import -config config/plenum.yaml -owner admin@example.org examples/decks/*.yaml
```

or paste the YAML into **Dashboard → Import YAML/JSON**. Built-in templates
(icebreaker, retrospective, all-hands, classroom quiz, workshop kickoff,
training feedback, remote meeting) are available from the dashboard.

Load test a running session (see docs/TESTS.md):

```bash
make loadtest
./bin/plenum-loadtest -url http://127.0.0.1:8080 -code 123456 -clients 2000 -ramp 10s
```
