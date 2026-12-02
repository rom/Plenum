<p align="center"><img src="assets/logo.svg" alt="Plenum" width="300"></p>

# Plenum

Interactive cooperation tool for courses, trainings, exercises, conferences, etc.

Live polls, word clouds, quizzes, scales, rankings, forms and anonymous Q&A —
participants join with a code or QR in the browser, **no app and no login**,
while results animate live on the big screen. Self-hosted, security-hardened
and data-sovereign: your data stays on your servers.

* **Participants:** scan → tap → "Your vote is registered", in under ten seconds; auto-reconnect and offline answer queue for bad conference wifi.
* **Presenters:** editor with live preview and templates, presenter view separate from the audience screen, hide results until reveal, lock, reset, quiz answer reveal, Q&A moderation, keyboard/clicker shortcuts; works next to PowerPoint or in Teams/Zoom.
* **Turn slides into questions** (outline, Markdown, PowerPoint) and **conversations into slides** (transcripts, session answers).
* **Results:** live charts, CSV and Excel export.
* **Branding:** 25 built-in themes, custom backgrounds, frames, fonts, logos, layouts.
* **Enterprise:** RBAC, OIDC SSO, TOTP MFA, hash-chained audit trail, health/metrics APIs, SQLite/PostgreSQL/MariaDB.
* **Hardening:** Landlock, seccomp, capability dropping, privilege drop, systemd, AppArmor and SELinux policies.
* **Languages:** English, Svenska, Norsk, Dansk, Suomi. WCAG 2.1 AA.

## Quick start

Requirements: Go 1.26+ and Node 22+ (Linux or macOS).

```bash
make build
```

```bash
PLENUM_ADMIN_PASSWORD='Choose-a-strong-one-42' ./bin/plenum serve -config config/plenum.yaml
```

Open <http://localhost:8080/login>, sign in as `admin@example.org`, create a
presentation and press **Present**. Participants go to
`http://<host>:8080/<code>`.

## Documentation

| Document | Contents |
|---|---|
| [docs/REQUIREMENTS.md](docs/REQUIREMENTS.md) | Initial requirements |
| [docs/MVP.md](docs/MVP.md) | MVP scope and how requirements are met |
| [docs/ROADMAP.md](docs/ROADMAP.md) | What comes next |
| [docs/USAGE.md](docs/USAGE.md) | Guide for participants, presenters and administrators |
| [docs/API.md](docs/API.md) | HTTP API reference |
| [docs/CONFIG.md](docs/CONFIG.md) | Every configuration key |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | System architecture |
| [docs/ASR.md](docs/ASR.md) | Architecturally significant requirements and decisions |
| [docs/DESIGN.md](docs/DESIGN.md) | Interaction and visual design, accessibility, i18n |
| [docs/SECURITY.md](docs/SECURITY.md) | Security architecture and operator guide |
| [docs/THREATMODEL.md](docs/THREATMODEL.md) | STRIDE threat model |
| [docs/TESTS.md](docs/TESTS.md) | Test strategy, coverage, load test results |

## Repository layout

```
cmd/plenum            server + admin CLI
cmd/plenum-loadtest   load generator (thousands of simulated phones)
internal/             config, store, auth, audit, live engine, slides, export, server, hardening, webui
web/                  Svelte 5 + TypeScript UI (built into internal/webui/dist)
config/               sample YAML configurations
deploy/               systemd, AppArmor, SELinux, seccomp, Docker, Kubernetes, nginx
examples/             example decks, generator inputs, branding, API scripts
assets/               logotype and icons
docs/                 documentation
```

## Development

```bash
make dev        # Go backend + Vite dev server with hot reload
make check      # lint, race tests, coverage gate (≥ 90 %), frontend tests
```
