# Contributing to Plenum

Thank you for helping! Plenum aims to be a privacy-first, accessible and hardened tool for live interaction. Contributions should keep those properties.

## Development setup

Requirements: Go (see `go.mod`; the toolchain is fetched automatically) and Node.js 20 or later. This works on Linux and macOS.

```bash
make dev        # Go server + Vite dev server with hot reload
make test       # vet, race tests, 90 % coverage floor, frontend tests
make build      # static binary in bin/ with the embedded web app
```

Run against PostgreSQL or MariaDB by setting `PLENUM_TEST_POSTGRES_DSN` or `PLENUM_TEST_MYSQL_DSN` (see [docs/TESTS.md](docs/TESTS.md)).

## Ground rules

* **Participants never log in.** Do not add features that require participant accounts by default.
* **No new outbound connections or third-party assets.** No CDNs, analytics, or hosted fonts.
* **Keep `CGO_ENABLED=0`.** The sandbox depends on it.
* **Tests:**
  * New code comes with tests in the relevant categories (see TESTS.md naming: `TestX_Boundary…`, `TestX_Security…`).
  * The total coverage of `internal/...` must stay ≥ 90 %.
  * Bugs get a `_Regression` test.
* **Accessibility:**
  * UI changes must meet WCAG 2.1 AA: keyboard operation, labels, contrast.
  * New themes must pass `internal/theme` contrast tests.
* **Translations:** add strings to **all** catalogues in `web/src/i18n/` (en, sv, nb, da, fi). The parity test fails otherwise.
* **Code style:** run `gofmt`; keep dependencies minimal and justify new ones in the PR.
* **Security:** see [SECURITY.md](SECURITY.md) for reporting. Changes to authentication, the sandbox or input handling need a note in `docs/SECURITY.md` or `docs/THREATMODEL.md`.

## Pull requests

* Keep PRs focused.
* Describe the user-visible change and how you tested it.
* Update the documentation in `docs/` when behaviour, the API or configuration changes. `docs/API.md` and `docs/CONFIG.md` must match the code.
* When a change alters a view shown in `docs/USAGE.md` or `README.md`, regenerate the screenshots (see below) and commit the ones that changed.

## Screenshots and diagrams

The screenshots in `docs/USAGE.md` live in `docs/screenshots/usage/`, those in `README.md` in `docs/screenshots/readme/`. Both sets are generated, never edited by hand:

```bash
cd web && npm ci            # once
make screenshots            # or: cd web && npm run screenshots
```

`web/docs-screenshots/run.mjs` builds the server, starts it on a free port with a throwaway SQLite database, seeds made-up content through the API (presentations, simulated participants, colleagues, units, a legal hold; only `example.org` addresses and fictional names), and drives the app with Playwright in Chromium: desktop views at 1440×900 with device scale factor 2, phone views with the Pixel 7 emulation. The browser reaches the server through it as an HTTP proxy so that join links and the join bar show `live.example.org`. Afterwards it scales the images down and converts them to 256-colour PNGs with `web/docs-screenshots/optimise.py` (Python with Pillow) or, if that is missing, `pngquant`. It always stops the server and removes its data directory.

* It uses the committed `web/dist`, so run `npm run build` first when you changed the web app.
* `PLENUM_BIN=…` reuses a built server, `SHOTS_ONLY=dashboard,results` writes only some screenshots, `SHOTS_OUT=dir` writes elsewhere, and `SHOTS_RAW=1` skips the optimisation.
* The README pictures are made last, from their own fictional team day: desktop views at 1280×800 and phones at 390×844, both with device scale factor 2, several of them combined into one picture. `README_ONLY=1` makes only these and `SHOTS_README_OUT=dir` writes them elsewhere. A picture of a view that does not exist yet (such as an administration tab from another branch) is skipped with a message.
* Use descriptive alt text and a short caption for every screenshot, and keep the total size small (each set is under 2 MB).

Diagrams are [Mermaid](https://mermaid.js.org/) blocks (```` ```mermaid ````), which GitHub draws. Keep them small, give each an `accTitle` and `accDescr`, and put a one-sentence summary in the text before it so the information is not only in the picture. Check that they parse and render:

```bash
cd web && npm i --no-save mermaid@11
node docs-screenshots/check-mermaid.mjs ../docs/USAGE.md ../docs/ARCHITECTURE.md
```

`MERMAID_SVG_DIR=dir` also writes every rendered diagram as SVG for review.
