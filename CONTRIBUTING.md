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
