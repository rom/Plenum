# Configuration reference

Plenum reads a single YAML file. The location is resolved in this order:

1. `-config FILE` on the command line
2. the `PLENUM_CONFIG` environment variable
3. `./plenum.yaml` if it exists
4. otherwise the built-in development defaults (see `config.Default()` in `internal/config/config.go`)

Validate a file without starting the server:

```bash
plenum config check -config /etc/plenum/plenum.yaml
```

Print the effective configuration with secrets redacted:

```bash
plenum config print -config /etc/plenum/plenum.yaml
```

Sample files for common setups live in the [`config/`](../config) directory.

Administrators can change most keys in the admin interface as well
(**Admin → Settings**); see [Settings in the admin interface](#settings-in-the-admin-interface-admin_settings).
The effective configuration is `defaults ← file ← admin settings`.

## General rules

* **Unknown keys are rejected.** A typo such as `listn:` stops the server at startup with an error that names the key.
* **Values you leave out keep their defaults.** The file is decoded on top of `Default()`, so a file only needs the keys you want to change.
* **The file may be at most 1 MiB.**
* **Durations** use Go syntax: `250ms`, `15s`, `2h`, `30m`.
* **All errors are reported together.** If several keys are invalid, startup reports all of them at once rather than stopping at the first.

### Environment variable expansion

Anywhere in the file:

| Syntax | Meaning |
|---|---|
| `${NAME}` | Replaced by the value of `NAME`. If `NAME` is not set, the configuration is rejected, so a missing secret is never silently empty. |
| `${NAME:-default}` | Replaced by `NAME`, or `default` if `NAME` is unset. |

Expansion runs on the raw file text before YAML parsing, so a `${NAME}` written inside a **comment** is expanded (and rejected if unset) too. Write examples in comments as `${NAME:-example}` or without the braces.

Names must match `[A-Za-z_][A-Za-z0-9_]*`. Expansion happens before the YAML is parsed.

### Secrets from files (`*_file`)

Each of these keys reads its value from a file. The file content is trimmed, may be at most 64 KiB, and **overrides** the inline key:

| File key | Overrides |
|---|---|
| `database.dsn_file` | `database.dsn` |
| `auth.secret_key_file` | `auth.secret_key` |
| `auth.bootstrap_admin.password_file` | `auth.bootstrap_admin.password` |
| `auth.oidc.client_secret_file` | `auth.oidc.client_secret` |
| `metrics.token_file` | `metrics.token` |
| `ai.providers[].api_key_file` | `ai.providers[].api_key` |

`compliance.audit.signing_key_file` is also a file, but it holds an Ed25519 key, not text that overrides another key.

This works well with systemd `LoadCredential=`, Docker/Kubernetes secrets and Vault agent templates.

---

## `server`

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `listen` | string | `127.0.0.1:8080` | Must be `host:port`. Use `0.0.0.0:8080` (or `:8080`) to listen on all interfaces. Can be overridden with `-listen`, `-address` and `-port` ([USAGE.md](USAGE.md#listen-address-and-port)). |
| `public_url` | string | `http://localhost:8080` | Can be overridden with `-public-url`. Absolute `http(s)` URL with a host. The QR code and join links are built from it (`<public_url>/j/<code>`). It is also an accepted `Origin` for CSRF checks. |
| `read_timeout` | duration | `15s` | > 0 |
| `write_timeout` | duration | `30s` | > 0. Realtime streams lift the deadline per connection, so this does not cut off SSE. |
| `idle_timeout` | duration | `120s` | > 0 |
| `shutdown_timeout` | duration | `15s` | > 0. How long a graceful shutdown waits. |
| `max_body_bytes` | int | `65536` | 1 KiB – 16 MiB. The limit for participant answers. Other endpoints have their own fixed limits (see [API.md](API.md#limits)). The v0.7 question and quiz types add no settings; their per-slide limits (blanks, pairs, groups, accepted answers, explanation and grade comment lengths) are fixed and listed in [API.md](API.md#slide). |
| `trusted_proxies` | []CIDR | `[]` | Each entry must parse as a CIDR. `X-Forwarded-For` is honoured only when the connection comes from one of these, and the right-most untrusted hop becomes the client IP. |
| `frame_ancestors` | []string | `["'none'"]` | CSP `frame-ancestors` sources for every route except the embed and integration pages (those use `integrations.frame_ancestors`). Entries must be non-empty and contain no `;`, `,` or newlines. Before v0.3 the default was `'self'`; to put the whole app in a frame of your own, add `'self'` or your intranet's origin. |
| `tls.cert_file` / `tls.key_file` | string | empty | Optional built-in TLS (minimum TLS 1.2, h2). Both or neither. Usually TLS is terminated at a reverse proxy instead. A pair that cannot be loaded stops the start. Renewals are picked up without a restart: Plenum looks at both files at most every 30 s (and at once on `SIGHUP`, e.g. `systemctl reload plenum` or a certbot `--deploy-hook`; without built-in TLS, `SIGHUP` is logged and ignored) and loads them when either changed, also when a renewal replaces them by rename or by pointing a symlink elsewhere (certbot's `live/` links). A new pair that cannot be loaded (unreadable, a key that does not match, a write still in progress) does not replace the one being served: Plenum keeps serving the previous certificate, logs an error (the same error at most every 10 minutes), tries again at the next look, and the `tls_cert` set-up check says so ([INTEGRATIONS.md](INTEGRATIONS.md#tls-certificate)). After sandboxing, the directory of each file and the directory it currently links to stay readable, so keep the pair in a directory of its own. To make a pair, see [TLS certificates](#tls-certificates). |
| `hsts` | bool | `false` | Sends `Strict-Transport-Security: max-age=63072000; includeSubDomains`. Enable only behind HTTPS. |
| `max_streams` | int | `20000` | ≥ 1. Maximum concurrent realtime streams (SSE and WebSocket together). Beyond it, clients get `503` with `Retry-After: 5`. |
| `websocket.enabled` | bool | `true` | Offer the WebSocket transport (same frames as SSE) for networks whose proxies break SSE. When false, the `/ws` endpoints answer `404` and clients use SSE and polling. |
| `websocket.prefer` | bool | `false` | Make clients try WebSocket before SSE. |
| `websocket.max_per_ip` | int | `2000` | ≥ 1. Concurrent WebSocket connections per client address (`429` beyond). A school or company often shares one address: keep it generous. |
| `websocket.ping_interval` | duration | `25s` | 1s–5m. Keepalive ping; peers that do not answer within the interval are dropped. |

### TLS certificates

Two scripts make a certificate and key for `server.tls`. Both print the configuration to use.

**Self-signed, for testing and closed networks:** [`scripts/tls-selfsigned.sh`](../scripts/tls-selfsigned.sh) (Linux and macOS, needs `openssl`).

```bash
scripts/tls-selfsigned.sh plenum.lan 192.168.1.20
```

- It writes `tls/cert.pem` and `tls/key.pem` (ECDSA P-256, valid 397 days; `-o DIR`, `--days N`).
- Each name becomes a subject alternative name: addresses as IP entries, everything else as DNS entries. Without names it covers `localhost`, `127.0.0.1`, `::1` and the host name.
- Browsers warn about a self-signed certificate, and phones often refuse it. With `--ca` the script makes a local certificate authority once (`tls/ca.pem`, kept and reused) and signs the certificate with it. Install and trust `ca.pem` on each device, and later certificates from the same CA are trusted too.
- `--owner root:plenum` lets the service's group read the key (needs root). It refuses to replace an existing pair without `--force`.
- `make tls-selfsigned NAMES="plenum.lan" CA=1` runs it too.

**Let's Encrypt, for a public server:** [`scripts/tls-letsencrypt.sh`](../scripts/tls-letsencrypt.sh) (Linux, root, needs `certbot`).

```bash
sudo scripts/tls-letsencrypt.sh -d plenum.example.org -m admin@example.org --staging
```

```bash
sudo scripts/tls-letsencrypt.sh -d plenum.example.org -m admin@example.org
```

- The name must point at the server, and port 80 must be reachable from the internet: certbot answers the HTTP challenge on port 80 itself (Plenum must not use port 80), or, with `--webroot DIR`, a web server you already run there does. Let's Encrypt does not issue certificates for IP addresses, `localhost` or wildcard names; a wildcard needs a certbot DNS plugin, passed after `--`.
- Try `--staging` (untrusted test certificates, generous rate limits) or `--dry-run` first. A later run without `--staging` replaces a staging certificate.
- certbot keeps its files readable by root only. The script installs a deploy hook (`/etc/letsencrypt/plenum-deploy-hook-NAME.sh`) that copies the certificate and key to `/etc/plenum/tls` (`--dir`), with the key readable by the `plenum` group (`--group`), and runs `systemctl reload plenum` (`--reload-cmd`). certbot runs the hook after every renewal, and Plenum also picks up the new files by itself within 30 seconds.
- Renewal is certbot's own systemd timer or cron job; check it with `systemctl list-timers 'certbot*'` and `certbot renew --dry-run`.
- Binding port 443 needs `CAP_NET_BIND_SERVICE`; see [deploy/systemd](../deploy/systemd/README.md#port-below-1024).

Behind a reverse proxy, the proxy holds the certificate instead (for example Caddy gets one from Let's Encrypt by itself).

## `database`

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `driver` | string | `sqlite` | `sqlite`, `postgres` or `mysql`. The aliases `mariadb` → `mysql` and `postgresql`/`pgx` → `postgres` are accepted. |
| `dsn` | string | `file:plenum.db` | Required. |
| `dsn_file` | string | empty | Reads the DSN from a file (see above). |
| `max_open_conns` | int | `10` | ≥ 1 |
| `max_idle_conns` | int | `5` | ≥ 0 |
| `conn_max_lifetime` | duration | `30m` | > 0 |

The schema is created and migrated automatically at startup (or with `plenum migrate`). Migrations are forward only, and a binary refuses to start against a schema newer than it knows. Back up before upgrading: see [UPGRADING.md](UPGRADING.md#database-migrations).

### DSN examples

**SQLite** ([modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite), pure Go, no cgo). Plenum adds `journal_mode(WAL)`, `busy_timeout(10000)`, `foreign_keys(1)` and `synchronous(NORMAL)` pragmas unless you set them yourself. The database directory is created if it is missing.

```yaml
database:
  driver: sqlite
  dsn: file:/var/lib/plenum/plenum.db
```

**PostgreSQL** ([pgx](https://github.com/jackc/pgx)):

```yaml
database:
  driver: postgres
  dsn: postgres://plenum:${PLENUM_DB_PASSWORD}@db.internal:5432/plenum?sslmode=verify-full
  max_open_conns: 20
```

**MariaDB / MySQL** ([go-sql-driver/mysql](https://github.com/go-sql-driver/mysql)). Tables are created with `utf8mb4` / `utf8mb4_bin`.

```yaml
database:
  driver: mariadb
  dsn: plenum:${PLENUM_DB_PASSWORD}@tcp(db.internal:3306)/plenum?tls=true&charset=utf8mb4
```

Migrations run automatically at startup, and can also be run explicitly with `plenum migrate`.

## `auth`

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `session_ttl` | duration | `12h` | > 0. Lifetime of an operator session. |
| `remote_ttl` | duration | `12h` | 5m–168h. Lifetime of a phone remote-control link. |
| `cookie_secure` | bool | `false` | Set to `true` in production (HTTPS) so cookies get the `Secure` flag. |
| `local_enabled` | bool | `true` | E-mail and password login. At least one of `local_enabled`, `oidc.enabled` and `saml.enabled` must be true. |
| `password_min_length` | int | `12` | 8–128 (counted in characters/runes). |
| `require_mfa_roles` | []string | `[]` | Roles that must use TOTP MFA (`admin`, `presenter`, `analyst`). Users in these roles are forced to enrol at their next login. |
| `mfa_issuer` | string | `Plenum` | The issuer name shown in authenticator apps. |
| `secret_key` | string | empty | Master key for signing participant tokens and OIDC state. At least 32 characters if set. If empty, a random key is created in `<hardening.data_dir>/secret.key` (mode 0600) and reused across restarts. |
| `secret_key_file` | string | empty | Reads `secret_key` from a file. |
| `bootstrap_admin.email` | string | empty | When the user table is empty at startup, creates an administrator with this e-mail address. |
| `bootstrap_admin.password` / `password_file` | string | empty | Must be at least `password_min_length` characters when `email` is set. |
| `password_reset_ttl` | duration | `30m` | 30m–1h. How long a "Forgot password?" link stays valid. Links work once. |
| `invite_ttl` | duration | `72h` | 1h–720h. How long an invitation (set-password) link from an administrator stays valid. |

### `auth.oidc`

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `enabled` | bool | `false` | |
| `name` | string | `Single sign-on` | The label on the login button. |
| `issuer` | URL | empty | Required when enabled. Discovery (`/.well-known/openid-configuration`) runs lazily, on the first login. |
| `client_id` | string | empty | Required when enabled. |
| `client_secret` / `client_secret_file` | string | empty | |
| `redirect_url` | string | empty | Required when enabled. Set it to `<public_url>/api/v1/auth/oidc/callback`. |
| `scopes` | []string | `[openid, email, profile]` | |
| `role_claim` | string | `groups` | The claim (string or array) that is matched against `role_mapping`. |
| `role_mapping` | map[string]role | `{}` | Maps a claim value to a role, for example `plenum-admins: admin`. Values must be valid roles. If several values match, the most privileged role wins. |
| `default_role` | role | `presenter` | Used when nothing maps. If empty and nothing maps, the login is refused. |
| `allowed_domains` | []string | `[]` | If set, only e-mail addresses in these domains may sign in. |
| `link_by_email` | bool | `true` | Link a first-time SSO login to an existing account with the same e-mail (for example one an administrator pre-created). Set to `false` when the IdP does not guarantee verified e-mail addresses; such logins are then refused instead of linked. |
| `trust_mfa_claim` | bool | `false` | If true, an `amr` claim containing `mfa`, `otp`, `hwk`, `swk`, `fido`, `sms` or `totp` satisfies Plenum's MFA requirement. |
| `participant_groups_claim` | string | empty | Exam mode only: the claim matched against a presentation's `access_groups`. Empty uses `role_claim`, then `groups`. |
| `participant_ttl` | duration | `8h` | Exam mode only: how long a participant sign-in stays valid for one presentation. `0` (use the default of 8 h) or 5m–168h. |

Exam mode (`participant_access: sso` on a presentation, see [USAGE.md](USAGE.md#exam-mode-participant-sign-in)) uses the same client and `redirect_url`; no extra registration at the IdP is needed. `role_mapping`, `default_role` and `allowed_domains` apply to operators only, never to participants.

```yaml
auth:
  cookie_secure: true
  require_mfa_roles: [admin]
  oidc:
    enabled: true
    name: Sign in with Entra ID
    issuer: https://login.microsoftonline.com/<tenant-id>/v2.0
    client_id: 00000000-0000-0000-0000-000000000000
    client_secret_file: /run/credentials/plenum.service/oidc_secret
    redirect_url: https://plenum.example.se/api/v1/auth/oidc/callback
    role_claim: groups
    role_mapping:
      "a1b2c3-admins-group-id": admin
      "d4e5f6-teachers-group-id": presenter
    default_role: analyst
    allowed_domains: [example.se]
    trust_mfa_claim: true
```

### `auth.saml`

SAML 2.0 single sign-on as a service provider (SP-initiated; HTTP-Redirect request, HTTP-POST response). Requires an `https` `server.public_url` (plain `http` is allowed only for `localhost`). The endpoints are `<public_url>/api/v1/auth/saml/metadata` (SP metadata, also the default entity ID), `/start` and `/acs`. Recipes for Entra ID, Okta and Keycloak: [USAGE.md](USAGE.md#saml-single-sign-on). Security details: [SECURITY.md](SECURITY.md#saml-20).

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `enabled` | bool | `false` | Satisfies "at least one login method" on its own. |
| `name` | string | `Single sign-on (SAML)` | The label on the login button. |
| `entity_id` | string | empty | SP entity ID. Empty means `<public_url>/api/v1/auth/saml/metadata`. |
| `idp_metadata_file` | path | empty | IdP metadata XML (max 1 MiB). Exactly one of `idp_metadata_file` and `idp_metadata_url` is required. A missing or invalid file stops startup. Re-read every `metadata_refresh`; the file is added to the Landlock read-only paths. |
| `idp_metadata_url` | URL | empty | `https` only. Fetched at startup and every `metadata_refresh` (10 s timeout, 1 MiB, ≤ 3 https redirects). If it fails, login answers `sso_unavailable` and retries at most once a minute; a later failed refresh keeps the last good copy. |
| `metadata_refresh` | duration | `24h` | 1h–168h. |
| `sp_cert_file` / `sp_key_file` | path | empty | Optional PEM certificate and matching RSA key (PKCS#1 or PKCS#8, at least 2048 bits). Both or neither. Needed for `sign_requests` and for encrypted assertions. The certificate is published in the SP metadata. |
| `sign_requests` | bool | `false` | Sign AuthnRequests (RSA-SHA256 redirect-binding signature) and set `AuthnRequestsSigned` in the metadata. |
| `name_id_format` | string | empty | `persistent`, `emailAddress`, `unspecified`, `transient`, or empty (IdP default). Prefer `persistent`; with `transient` users are keyed by e-mail. |
| `email_attribute` | string | empty | Attribute holding the e-mail (matched against `Name` and `FriendlyName`, case-insensitive). Empty tries `email`, `mail`, `emailaddress`, the Microsoft claim URI and `urn:oid:0.9.2342.19200300.100.1.3`, then an e-mail-shaped NameID. Required at login. |
| `name_attribute` | string | empty | Display name. Empty tries `displayName`, `name`, `cn`, the Microsoft claim URIs, then given name + surname. |
| `groups_attribute` | string | empty | Values matched against `role_mapping`. Empty tries `groups`, `memberOf`, `role`, `roles`, the Microsoft group and role claim URIs and `eduPersonEntitlement`. |
| `role_mapping` | map[string]role | `{}` | Group value → role; the most privileged match wins. Re-evaluated on every login. |
| `default_role` | role | `presenter` | Used when nothing maps. Empty refuses such logins. |
| `allowed_domains` | []string | `[]` | Only e-mail addresses in these domains may sign in. |
| `link_by_email` | bool | `true` | As for `auth.oidc`. |
| `require_authn_context` | []string | `[]` | Refuse logins whose `AuthnContextClassRef` is not listed, and ask the IdP for one of them. |
| `mfa_authn_contexts` | []string | `[]` | `AuthnContextClassRef` values that satisfy `require_mfa_roles` (for example `http://schemas.microsoft.com/claims/multipleauthn`). Otherwise Plenum asks for its own TOTP code. |
| `clock_skew` | duration | `2m` | 0–5m. Tolerance for `NotBefore`/`NotOnOrAfter`. |

```yaml
server:
  public_url: https://plenum.example.se
auth:
  cookie_secure: true
  saml:
    enabled: true
    name: Sign in with Entra ID
    idp_metadata_url: https://login.microsoftonline.com/<tenant-id>/federationmetadata/2007-06/federationmetadata.xml?appid=<app-id>
    name_id_format: persistent
    groups_attribute: http://schemas.microsoft.com/ws/2008/06/identity/claims/groups
    role_mapping:
      "a1b2c3-admins-group-id": admin
    default_role: presenter
    allowed_domains: [example.se]
    mfa_authn_contexts: [http://schemas.microsoft.com/claims/multipleauthn]
```

## `live`

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `broadcast_interval` | duration | `250ms` | 50 ms – 5 s. How often changed sessions push a new snapshot. |
| `max_participants` | int | `10000` | ≥ 1, per presentation. Above the limit, joins get `503 full`. |
| `code_length` | int | `6` | 4–12 digits. The first digit is never 0. Length of *random* codes; presenters may choose [their own](USAGE.md#session-code-and-qr-only-joining) of 4–12 letters or digits. |
| `custom_codes` | bool | `true` | Let people who may present a presentation choose its join code. `false`: only **Generate random code** (the API answers `403 custom_codes_disabled`). |
| `reserved_codes` | []string | `[]` | ≤ 1000. Extra codes nobody may choose (for example your organisation's name or `HELPDESK`), on top of the built-in list (`ADMIN`, `LOGIN`, `JOIN`, `PLENUM`, `SUPPORT`, …). Compared case-insensitively, separators ignored. Does not affect existing codes. |
| `code_quarantine` | duration | `24h` | 1 min – 30 days. After a presentation changes its code, the old code stays reserved for it this long: nobody else can take it (so latecomers cannot be caught by an impostor), and participants who joined with it can still reconnect. |
| `heartbeat_interval` | duration | `20s` | > 0. A `ping` frame keeps proxies from closing idle streams. |
| `persist_interval` | duration | `2s` | > 0. How often presenter state is saved. The answer write queue flushes every `min(persist_interval, 500ms)`. |
| `durability` | string | `durable` | `durable` or `fast`. The answer receipt mode, see below. |
| `commit_delay` | duration | `10ms` | 0–500 ms. Durable mode: how long the writer waits for more answers before it commits a group. `0` commits at once. |
| `commit_timeout` | duration | `5s` | 100 ms – 30 s, and shorter than `server.write_timeout`. Durable mode: how long an answer request waits for its commit before it answers `202` (accepted, not yet saved). |
| `idle_unload_after` | duration | `6h` | > 0. Sessions with no subscribers are unloaded from memory after this long. |
| `max_open_text_per_slide` | int | `5000` | ≥ 1. Total word-cloud and open-text entries per slide and round. |
| `max_questions_per_session` | int | `2000` | ≥ 1. Q&A questions per presentation. |

**Answer receipts (`durability`).**

* `durable` (default): a phone shows **saved** (with the green tick) only after the answer is committed to the database. Answers that arrive together are committed together (group commit, at most `commit_delay` apart), so the cost is latency, not throughput: in the bundled load test the median answer took about 10–14 ms instead of under 1 ms. SQLite then runs with `synchronous=FULL`, so saved answers also survive a power cut. PostgreSQL and MySQL/MariaDB are durable at commit with their default settings (`synchronous_commit=on`, `innodb_flush_log_at_trx_commit=1`); if you relax those, a power cut can lose saved answers.
* `fast`: a phone shows **sent** as soon as the server has the answer in memory, and never *saved*. If the process crashes, answers from the last write interval (`min(persist_interval, 500ms)`) can be lost. Use it only for informal polls where speed matters more.

Exam mode (`participant_access: sso`) and presentations with **Confirm answers only once they are saved** (`settings.durable_answers`) always use `durable`. The mode is shown in the admin overview and in `/metrics` (`plenum_answer_durability_mode`, `plenum_answer_commit_wait_seconds`, `plenum_answer_receipts_total{state}`). In a cluster the receipt comes from the node that owns the session and is passed back through the proxying node unchanged.

## `rehearsal`

[Rehearsal and demo runs](USAGE.md#rehearsal-and-demo-mode): a private, unsaved copy of a presentation with a simulated audience, kept in memory on one node ([how it is isolated](ARCHITECTURE.md#rehearsal-and-demo-runs-sandbox)). The limits protect the server from being used as a load generator.

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `enabled` | bool | `true` | `false` turns rehearsals and demos off on this server (`403 rehearsal_disabled`). |
| `max_synthetic_per_server` | int | `2000` | ≥ `max_synthetic_per_run`, ≤ 100000. Simulated participants of all runs on **one node** together. A start that would exceed it gets `503 rehearsal_busy`. In a cluster every node has its own cap, so the cluster-wide maximum is this times the number of nodes. |
| `max_synthetic_per_run` | int | `500` | 1–10000. The largest audience one run may ask for (the dialog offers 5 up to this). |
| `max_runs` | int | `20` | 1–1000. Concurrent runs on one node. |
| `max_duration` | duration | `4h` | 5 min – 24 h. A run ends by itself after this long (audited as `rehearsal.end`, reason `expired`). |
| `real_joiners` | int | `50` | 0–10000. Real phones that may join one run in addition to the simulated audience; `0` keeps every run closed to real phones. |
| `starts_per_hour` | int | `30` | ≥ 0. Runs one user may start per hour (`429 rate_limited`); `0` means no limit. Applies even when `rate_limit.enabled` is false; uses the shared rate limiter when `rate_limit.shared` is configured. |
| `demo_enabled` | bool | `true` | `false` turns off only **demo** runs (a simulated audience shown to others); private rehearsals stay available. Until v0.8 this was a database toggle; migration 20 carries an existing "off" over as an admin setting. |

```yaml
rehearsal:
  enabled: true
  max_synthetic_per_server: 2000
  max_synthetic_per_run: 500
  max_runs: 20
  max_duration: 4h
  real_joiners: 50
  starts_per_hour: 30
  demo_enabled: true
```

## `scheduler`

[Scheduled and recurring sessions](USAGE.md#scheduled-and-recurring-sessions). Every node runs the scheduler, with no leader: starts are created with a unique key and opened and closed with conditional updates in the database, so any number of nodes and restarts open each start exactly once ([how](ARCHITECTURE.md#scheduled-sessions)).

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `enabled` | bool | `true` | `false` stops this node's scheduler. Schedules can still be edited; with every node off, nothing opens or closes by itself and the schedule dialog says so. |
| `interval` | duration | `15s` | 1s – 5m. How often the scheduler looks for starts, ends and reminders; a start opens up to this late (a save runs it at once). In a cluster, every node polls, so the load on the database is one small indexed query per node and interval. |
| `catch_up` | string | `skip` | `skip` or `late`. What happens to a start that passed by more than `grace` while no node was running (or the schedule was paused): `skip` records it as *missed*; `late` opens the latest such start of each schedule if its answering window has not ended (older ones are missed). A schedule can override it. |
| `grace` | duration | `5m` | 0 – 1h. How late a start may still open as normal. |
| `catch_up_window` | duration | `24h` | 1m – 720h. How far back missed starts are looked for after downtime; starts further back are not created at all. |
| `lookahead` | duration | `192h` (8 days) | 1h – 2160h. How far ahead starts are created in the database (so they can be listed, skipped and reminded of). Reminders set further ahead than this are sent when the start is created. |
| `mails_per_minute` | int | `120` | 1 – 10000. Invitation, reminder and presenter e-mails per node and minute, queued (at most 5000 waiting) and handed to the normal mail outbox. Nothing is sent unless [`mail`](#mail) is configured. |

```yaml
scheduler:
  enabled: true
  interval: 15s
  catch_up: skip
  grace: 5m
  catch_up_window: 24h
  lookahead: 192h
  mails_per_minute: 120
```

Time zones come from the operating system's database, with a copy built into the binary as a fallback, so schedules work on minimal container images without `/usr/share/zoneinfo`.

## `versions`

The [version history](USAGE.md#version-history) of presentations.

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `enabled` | bool | `true` | Keep automatic versions and allow named ones. `false` adds no new versions; stored ones can still be listed, compared and restored. |
| `auto_interval` | duration | `10m` | 1m to 24h. While people edit, at most one automatic version per interval (the state before a new burst of editing). |
| `max_auto` | int | `50` | 1 to 500. Automatic versions kept per presentation; the oldest are pruned first. |
| `max_named` | int | `30` | 0 to 500. Named versions per presentation; saving or naming more is refused (`409 limit`) until some are deleted. `0` turns named versions off. |
| `max_bytes` | int | `67108864` | 4 MiB to 1 GiB. All stored versions of one presentation together: automatic versions are pruned to stay under it, and a named version that does not fit next to the other named ones is refused. |

## `rate_limit`

Token buckets, keyed by client IP (`*_per_ip`) or by participant ID (the others). The burst sizes are derived from the rates (see `server.New`).

| Key | Type | Default | Notes |
|---|---|---|---|
| `enabled` | bool | `true` | |
| `join_per_minute_per_ip` | float | `1200` | Deliberately high: a whole school or conference can sit behind one NAT address. |
| `respond_per_minute` | float | `60` | Per participant. Covers every answer type, including the v0.7 question and quiz types (a fill-in-the-blanks or matching answer is one request). Grading is a presenter control and is not limited by it. |
| `qa_per_minute` | float | `6` | Per participant (also limits nickname changes). |
| `upvote_per_minute` | float | `60` | Per participant. |
| `login_per_minute_per_ip` | float | `10` | Also used for MFA attempts, keyed per user. |
| `api_per_minute_per_ip` | float | `1200` | All `/api/` routes except `/api/v1/live/…`. |
| `code_misses_per_minute_per_ip` | float | `30` | Join-code enumeration guard. Each unknown code on `POST /api/v1/join` or any `/api/v1/live/{code}/…` route costs one token per IP. When the budget is spent, **all** code lookups from that IP return `429` (valid codes too) until it refills, so the code space cannot be swept. Valid codes never cost anything. `0` disables it; must be ≥ 0. |

All values must be > 0. Reactions have a fixed limit of 120 per minute per participant.

### Shared rate limits (`rate_limit.shared`)

By default every node keeps its own token buckets, so with N nodes behind a
load balancer a client gets up to N times each budget. With
`shared: true` the buckets live in Redis and all nodes share them. This
works with or without `cluster.enabled` (any set of nodes behind any load
balancer). How it works and what happens when Redis is down:
[ARCHITECTURE.md](ARCHITECTURE.md#shared-rate-limits).

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `shared` | bool | `false` | Needs Redis: `rate_limit.redis.url`, or `cluster.bus` with `kind: redis`. Needs `auth.secret_key` / `secret_key_file`, identical on every node (the Redis keys are keyed hashes). Ignored when `enabled` is false. |
| `redis.url` | URL | empty | `redis://host[:port][/db]` or `rediss://` (TLS). Empty: the `cluster.bus` connection (URL, user, password, CA) is used when its kind is `redis`, and the nodes reuse the bus's connection pool. |
| `redis.username` | string | empty | Redis ACL user. Only with `redis.url`. |
| `redis.password` / `password_file` | string | empty | Redis `AUTH` password. Only with `redis.url`. Redacted by `config print`. |
| `redis.ca_file` | path | empty | CA bundle for `rediss://`. Only with `redis.url`. |

An ACL user for the rate limits needs `EVALSHA`, `EVAL` and `PING` and the
key pattern `plenum:rl:*` (for example `+evalsha +eval +ping ~plenum:rl:*`).

```yaml
auth:
  secret_key_file: /run/credentials/plenum.service/secret_key
rate_limit:
  shared: true
  redis:
    url: rediss://redis.internal:6380/1
    username: plenum-rl
    password_file: /run/credentials/plenum.service/redis_rl_password
```

The per-IP WebSocket connection cap (`server.websocket.max_per_ip`) always
counts per node: it bounds the sockets one client holds on that node.

## `moderation`

| Key | Type | Default | Notes |
|---|---|---|---|
| `profanity_filter` | string | `mask` | `mask` (replace with `f***`), `block` (reject the answer with "please rephrase") or `off`. Each presentation can override this (`settings.profanity`). |
| `extra_words` | []string | `[]` | Extra words to filter. A trailing `*` makes the entry match as a prefix. |
| `allow_words` | []string | `[]` | Words that are never flagged, for example a surname that collides with the list. |

## `privacy`

| Key | Type | Default | Notes |
|---|---|---|---|
| `retention_days` | int | `180` | ≥ 0. Participant data (responses, entries, Q&A, votes, participants) older than this is deleted, together with the analytics sessions that ended before the cutoff. `0` disables the purge. |
| `audit_retention_days` | int | `365` | ≥ 0. `0` keeps the audit log forever. |
| `purge_interval` | duration | `1h` | > 0. How often the retention job and expired-session cleanup run. |
| `data_region` | string | `EU` | Informational. Shown in `/api/v1/info` and the admin overview so users can see where data is stored. |
| `min_group_size` | int | `5` | 1–1000. Analytics over time hide the breakdowns (shares, means, distributions, words, quiz figures) of sessions, rounds, cohorts and questions with fewer participants than this, to protect anonymity; only participation counts are shown. `1` switches the suppression off. |
| `breakdown_min_group_size` | int | `5` | 2–1000. The organisation minimum group size of **Break down by…** tables (results page, presenter console, big screen, CSV/XLSX, reports and the API). Groups with fewer participants are merged into *Other (small groups)*, and that merged row is grown until it has at least this many participants, so it cannot be recovered as the total minus the visible groups (the rule is in [THREATMODEL](THREATMODEL.md#breakdowns-and-differencing-attacks)). A presentation may raise it with `settings.breakdown_min_group` but never lower it. It cannot be switched off. The same minimum protects the per-person shifts of [before/after](USAGE.md#beforeafter-assessment) slides. |

## `media`

| Key | Type | Default | Notes |
|---|---|---|---|
| `max_bytes` | int | `5242880` (5 MiB) | 1 KiB – 64 MiB per upload. Only PNG, JPEG, GIF and WebP are accepted. |

### Video

Videos on slides (see [USAGE](USAGE.md#video-on-slides)). Uploads are on, embeds are **off** by default.

```yaml
media:
  video:
    max_bytes: 52428800     # 50 MiB per video; 0 turns video uploads off
    cache_bytes: 268435456  # memory shared by all viewers for range requests
    embeds:
      youtube: false        # youtube-nocookie.com player
      vimeo: false          # player.vimeo.com (do not track)
      peertube: []          # instance host names, e.g. [video.example.org]
```

| Key | Type | Default | Notes |
|---|---|---|---|
| `video.max_bytes` | int | `52428800` (50 MiB) | 0 (uploads off) or 1 MiB – 1 GiB. MP4 and WebM only, sniffed from the file; never transcoded. Videos are stored in the database like images, so size the database accordingly. Uploads may take up to 15 minutes. |
| `video.cache_bytes` | int | `268435456` (256 MiB) | 0 – 8 GiB. Videos being watched are kept in memory (least recently used out) so that range requests and many viewers do not reload them from the database. A video larger than the cache is read from the database per request. |
| `video.embeds.youtube` | bool | `false` | Allow YouTube videos (played with `https://www.youtube-nocookie.com`) |
| `video.embeds.vimeo` | bool | `false` | Allow Vimeo videos (`https://player.vimeo.com`) |
| `video.embeds.peertube` | list | `[]` | PeerTube instances allowed, as plain host names (no scheme, port, path, IP address or wildcard), at most 50 |

Only the enabled providers are added to the `frame-src` directive of the Content-Security-Policy; with none enabled the policy has no `frame-src` (frames fall back to `default-src 'self'`). Turning a provider off later keeps stored slides editable, but their embeds are not shown.

### Audio

Uploaded soundtracks and sound effects (see [USAGE](USAGE.md#sound)). Built-in effects are synthesised in the browser and need no upload or setting. Audio from other websites is never accepted, so nothing is added to the Content-Security-Policy: audio is served by Plenum itself under `media-src 'self'`.

```yaml
media:
  audio:
    max_bytes: 20971520   # 20 MiB per file; 0 turns audio uploads off
    max_seconds: 1800     # longest accepted file (30 minutes); 0 = no limit
```

| Key | Type | Default | Notes |
|---|---|---|---|
| `audio.max_bytes` | int | `20971520` (20 MiB) | 0 (uploads off) or 64 KiB – 512 MiB. MP3, AAC (ADTS), M4A, Ogg (Opus or Vorbis) and WAV, sniffed from the file; never transcoded. Stored in the database like images and videos, served with range requests from the video cache (`video.cache_bytes`). |
| `audio.max_seconds` | int | `1800` | 0 (no limit) – 14400. The duration is read from the file's header (WAV data size, Ogg granule position, MP4 movie header, MP3 Xing/Info header or bit rate, ADTS frames) without decoding; longer files are refused with `413 too_long`. |

## `branding`

| Key | Type | Default | Notes |
|---|---|---|---|
| `product_name` | string | `Plenum` | |
| `logo_url` | string | empty | |
| `primary_color` / `accent_color` | `#RRGGBB` | `#5B5BF7` / `#FF7A59` | Validated as 6-digit hex. |
| `default_theme` | string | `light` | One of the 39 themes (see [USAGE.md](USAGE.md#branding-themes-and-layouts)). |
| `default_font` | string | `inter` | `inter`, `atkinson`, `fraunces`, `space`, `system`, `mono`, `montserrat`, `nunito`, `raleway`, `plex`, `outfit`, `worksans`, `lora`, `playfair`, `sourceserif`, `garamond`, `oswald`, `orbitron`, `caveat`, `plexmono`, `lexend` |
| `app_theme` | string | `system` | Default appearance of the app itself (dashboard, editor, presenter console, catalogue, account, admin, sign-in) for people who have not chosen one in **Account → Appearance**: `system` (light or dark, as each device prefers) or one of the 39 theme names (`light`, `dark`, `contrast`, `autumn`, `nordic`, …). Presentations, the big screen and phones keep the presentation's theme. Also in **Admin → Settings**. See [USAGE.md](USAGE.md#appearance-of-the-app). |
| `background_image` | string | empty | |
| `font_origins` | []origin | `[]` | Extra origins allowed in the CSP `font-src` and `style-src` (for example `https://fonts.example.com`). Must be `https://host` with no path. |
| `image_origins` | []origin | `[]` | Extra origins allowed in the CSP `img-src`, for slide images hosted elsewhere. |
| `support_url`, `privacy_url` | string | empty | Linked from the UI. |

## `hardening`

Linux only. On macOS everything is skipped, and `required` fails (see [SECURITY.md](SECURITY.md#in-process-sandbox)).

| Key | Type | Default | Notes |
|---|---|---|---|
| `landlock` | string | `best_effort` | `off`, `best_effort` (log and continue if the kernel lacks support) or `required` (refuse to start). |
| `seccomp` | string | `best_effort` | Same modes. |
| `no_new_privs` | bool | `true` | Always applied when Landlock or seccomp is enabled. |
| `drop_capabilities` | bool | `true` | Drops all capabilities (ambient, bounding, effective, permitted, inheritable) after binding the port. |
| `data_dir` | string | `.` | Holds `secret.key`. Created if missing and always writable under Landlock. |
| `read_only_paths` | []string | `[]` | Extra paths readable after sandboxing (in addition to the TLS, DNS and timezone defaults, the SAML files and the directories of `server.tls.cert_file` and `key_file`). |
| `read_write_paths` | []string | `[]` | Extra writable paths. The SQLite directory, `data_dir` and the temporary directory are always added. |

## `logging`

| Key | Type | Default | Notes |
|---|---|---|---|
| `level` | string | `info` | `debug`, `info`, `warn`, `error`. Access logs are written at `debug`, and requests that fail with a 5xx status at `error`. |
| `format` | string | `json` | `json` or `text`. Logs go to stderr. |

## `metrics`

| Key | Type | Default | Notes |
|---|---|---|---|
| `enabled` | bool | `true` | Exposes `/metrics` in Prometheus text format. |
| `token` / `token_file` | string | empty | If set, `/metrics` requires `Authorization: Bearer <token>`. |

## `mail`

Outgoing e-mail is optional. Without `host`, nothing is sent and the features that need e-mail are switched off: "Forgot password?" on the login page, invitations from the admin page, notifications when a presentation is shared with you, and invitations and reminders of [scheduled sessions](USAGE.md#scheduled-and-recurring-sessions) (schedules still open and close). Everything else works the same.

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `host` | string | empty | SMTP server host name or IP address, without a port. Empty disables e-mail. |
| `port` | int | `587` | 1–65535. Usually 587 for `starttls` and 465 for `tls`. |
| `username` | string | empty | SMTP AUTH PLAIN user name. Leave empty for a relay that does not need it. |
| `password` / `password_file` | string | empty | SMTP password. Prefer `password_file`. Redacted in logs and the admin overview. |
| `from` | string | — | Required when `host` is set. Sender address, for example `"Plenum <plenum@example.se>"`. |
| `security` | string | `starttls` | `starttls`: plain connection upgraded with STARTTLS, which is **required** (a server that does not offer it is refused, never silently downgraded). `tls`: implicit TLS from the first byte. `none`: unencrypted, only for a relay on the same host; with a `username` it is only accepted for `localhost`/`127.0.0.1`/`::1`. TLS certificates are always verified against the system trust store, with TLS 1.2 or newer. |
| `timeout` | duration | `15s` | 1s–2m. Covers connecting and the whole SMTP conversation. Sending never blocks a request: e-mails are delivered in the background with up to 3 attempts. |

E-mails are plain text with a simple HTML alternative, in the user's language (English, Swedish, Norwegian, Danish or Finnish). They contain no images, tracking pixels or remote resources; links point only to `server.public_url`, so set that to the address people use. Delivery failures are logged with the recipient's domain only, never the address or the link.

## `sharing`

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `user_search` | string | `prefix` | How the share dialog finds colleagues. `prefix`: suggestions for e-mail addresses or names that start with what was typed (at least 3 characters, at most 8 suggestions). `exact`: only a complete e-mail address finds a colleague. See [SECURITY.md](SECURITY.md#sharing-presentations) for the enumeration trade-off. |
| `notify` | bool | `true` | Offer to e-mail people when a presentation is shared with them (needs `mail`). The sharer can untick it per share. |

## `catalogue`

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `starter_content` | bool | `true` | The first time the server starts with an empty [content catalogue](USAGE.md#content-catalogue) and an administrator account, it adds the built-in question bank (every question and quiz set in English, Swedish, Norwegian, Danish and Finnish, linked as translations) and the questions and quiz sets of the built-in example presentations as approved organisation items tagged `starter` (owned by the first administrator, audited as `catalogue.starter`). It runs once, on one node only: deleted starter items do not come back, and a catalogue that already has items is left alone. Administrators can add the starter content later, or add what is missing to an existing catalogue, with **Add starter content** on the catalogue page (`POST /api/v1/catalogue/starter`, which skips items already there), and remove it with **Remove starter content** (`DELETE /api/v1/catalogue/starter`). `false` never adds it automatically. |
| `approved_only` | bool | `false` | Presenters may only add **approved organisation items** from the catalogue (not their own drafts or unreviewed shares). Until v0.8 this was a database toggle; migration 20 carries an existing "on" over as an admin setting. |

## `ai`

The optional AI assistant drafts questions from slides or outlines, groups open answers and Q&A into themes with representative quotes, and suggests follow-up questions ([USAGE](USAGE.md#ai-assistant-optional)). **It is off by default.** When it is off, when a presentation opts out, when the caller is over the limit or when every provider fails, Plenum answers with its deterministic built-in features instead and says so. Read the [DPIA notes](SECURITY.md#ai-features-and-dpia-notes) before you enable it.

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `enabled` | bool | `false` | Turns the AI features on. Requires at least one provider. |
| `providers` | list | `[]` | AI backends, tried in order: the next one is used when one fails (timeout, error, unusable answer). At most 8. Providers are validated even while `enabled` is false. |
| `timeout` | duration | `60s` | 1s–5m. Limit for one call to one provider. |
| `max_input_chars` | int | `24000` | 8000–400000. Prompt budget. Participant text is cut per answer and then dropped from the end until the prompt fits. |
| `max_output_chars` | int | `16000` | 1000–200000. Longer answers are rejected (and the next provider or the built-in result is used). |
| `max_output_tokens` | int | `2048` | 64–32768. Sent to the provider as its generation limit. |
| `rate_limit_per_hour` | int | `30` | 1–100000. AI calls per operator account (token bucket, burst of a quarter of the hourly value). Over the limit, the built-in result is returned with reason `rate_limited`. |
| `max_concurrent` | int | `4` | 1–256. Simultaneous AI calls on this server; beyond it, reason `busy`. |

Each entry of `providers`:

| Key | Type | Validation / notes |
|---|---|---|
| `name` | string | Required, unique, 1–32 of `a-z 0-9 - _`. Shown in the admin overview and audit log. |
| `kind` | string | `ollama` (Ollama's `/api/chat`), `openai` (any OpenAI-compatible `/chat/completions` endpoint: llama.cpp server, vLLM, LocalAI, Mistral and most EU-hosted APIs) or `anthropic` (Anthropic Messages API, `/v1/messages`). |
| `base_url` | string | API root without a trailing path for Ollama (`http://localhost:11434`); including the version for OpenAI-compatible APIs (`https://llm.example.eu/v1`, `http://localhost:8080/v1`); defaults to `https://api.anthropic.com` for `anthropic`. **HTTPS is required**, except for local model servers: `localhost`, loopback, private and link-local addresses, single-label host names (`ollama` in Docker Compose) and `.local`, `.internal`, `.lan`, `.home.arpa` names. No credentials, query or fragment. Redirects are never followed. |
| `model` | string | Required. The provider's model name; there are no built-in defaults (for example `llama3.1:8b` for a local Ollama; for a hosted API, the model name from the provider's documentation). |
| `api_key` / `api_key_file` | string | Sent as `Authorization: Bearer` (Ollama behind a proxy, OpenAI-compatible) or `x-api-key` (Anthropic, where it is required). Prefer `api_key_file` or `${ENV}`. Redacted in `config print` and the admin overview; never logged. |
| `residency` | string | Required, ≤ 32 characters. Where the data is processed, shown to users next to every AI feature: for example `local`, `EU`, `SE`, `US`. |
| `timeout` | duration | Optional per-provider override of `ai.timeout` (1s–5m). |

```yaml
ai:
  enabled: true
  providers:
    - name: local
      kind: ollama
      base_url: http://ollama:11434
      model: llama3.1:8b
      residency: local
    - name: eu
      kind: openai
      base_url: https://llm.example.eu/v1   # your provider's API root
      model: your-model-name                # the provider's model name
      api_key_file: /run/credentials/plenum.service/llm_key
      residency: EU
```

The sandbox does not restrict outbound connections, so no hardening change is needed; allow the provider's host in your egress firewall.

## `integrations`

Embed links, the PowerPoint add-in, the Google Slides add-on, the Teams and Zoom meeting apps and "Present in Plenum". See [INTEGRATIONS.md](INTEGRATIONS.md) for how to register each one.

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `frame_ancestors` | []string | Office, Teams, Google and Zoom hosts (see [INTEGRATIONS.md](INTEGRATIONS.md#who-may-frame-plenum)) | Who may frame the embed routes (`/embed`, `/embed/…`) and the integration pages (`/integrations/…`), in addition to `'self'`. Each entry is `'self'` or `https://host[:port]`, optionally `https://*.host`. An empty list allows only `'self'`. |
| `embed_ttl` | duration | `720h` | Lifetime of embed links, 1h–8784h. Revoking is always possible before that. |
| `embed.enabled` | bool | `true` | Embed links. When off, `/embed` and the embed API answer `404` and existing links stop working. |
| `powerpoint.enabled` | bool | `true` | Serve the PowerPoint add-in under `/integrations/powerpoint/`. |
| `powerpoint.addin_id` | string | derived from `server.public_url` | GUID of the add-in manifest. Pin it if the address may change. |
| `google_slides.enabled` | bool | `true` | Serve the Google Slides add-on package. |
| `teams.enabled` | bool | `true` | Serve the Teams meeting app. |
| `teams.app_id` | string | derived from `server.public_url` | GUID of the Teams app manifest. |
| `teams.entra_app_id` | string | empty | Client id of a Microsoft Entra app registration; adds `webApplicationInfo` to the Teams manifest (needed by some tenants for "Share to stage"). |
| `zoom.enabled` | bool | `true` | Serve the Zoom App under `/integrations/zoom/`. |
| `present_from.enabled` | bool | `true` | `/present-from` and `POST /api/v1/present-from`. |
| `present_from.allowed_hosts` | []string | `[docs.google.com, "*.googleusercontent.com"]` | Hosts Plenum may download decks from, including every redirect target. DNS names only (no IP addresses); `*.name` matches sub-domains of `name`. Addresses that resolve to private, loopback, link-local or other reserved ranges are always refused. |
| `present_from.max_bytes` | int | `52428800` (50 MiB) | 1 MiB–200 MiB; never more than the PowerPoint import limit (50 MiB). |
| `present_from.timeout` | duration | `30s` | 1s–5m, for the whole download including redirects. |
| `google.client_id` | string | empty (off) | OAuth client id ("Web application") of a Google Cloud project; turns on the signed-in Google Slides import (see [INTEGRATIONS.md](INTEGRATIONS.md#signed-in-google-import)). At most 200 characters, no spaces or `/?#&`. Register `<public_url>/import/google` as the redirect URI. |
| `google.client_secret` | string | empty | Required with `client_id`. Prefer `google.client_secret_file` or `${NAME}` expansion; never shown in the redacted configuration. |
| `google.client_secret_file` | path | empty | File holding the client secret (see [Secrets from files](#secrets-from-files-_file)). |
| `google.scope` | string | `drive.readonly` | `drive.readonly` (any deck the user can open; restricted scope, use an Internal consent screen) or `drive.file` (only decks opened with Plenum from Google Drive's "Open with"). |

```yaml
integrations:
  frame_ancestors: ["https://*.teams.microsoft.com", "https://teams.microsoft.com", "https://intranet.example.se"]
  embed_ttl: 168h
  google_slides: { enabled: false }
  present_from:
    allowed_hosts: [docs.google.com, "*.googleusercontent.com", contoso.sharepoint.com]
  google:
    client_id: 123456789012-abc.apps.googleusercontent.com
    client_secret_file: /run/credentials/plenum.service/google_client_secret
```

## `lti`

Plenum as an LTI 1.3 tool for learning platforms (Moodle, Canvas, Brightspace, Blackboard). The platforms themselves are registered by an administrator in **Admin → LMS (LTI)** or with the admin API, not in the configuration file. See [INTEGRATIONS.md](INTEGRATIONS.md#lms-lti-13).

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `enabled` | bool | `false` | Serves `/lti/login`, `/lti/launch`, `/lti/jwks`, `/.well-known/jwks.json`, `/lti/register` and the LTI API. When off they answer `404`, and presentations with `participant_access: lti` cannot be joined. |
| `key_overlap` | duration | `168h` | 1h–2160h. How long a rotated-out tool signing key stays in the JWKS so that platforms that cache keys can still verify messages signed before the rotation. |
| `grade_max_attempts` | int | `8` | 1–30. Attempts per score before it is marked *not delivered* (exponential backoff from 15 s up to 1 h between attempts). |
| `launches_per_minute_per_ip` | float | `120` | 1–100000. Login initiations, launches and LTI API calls per client address (when `rate_limit.enabled`). |
| `allow_insecure_urls` | bool | `false` | Accepts `http://` platform URLs. **For local testing only.** |

The tool's signing key is generated on first use and stored in the database sealed with a key derived from the master secret (`hardening` secret file); it needs no configuration. Changing the master secret makes the stored keys unreadable: rotate the key in the admin view afterwards and let the platforms refetch the JWKS.

```yaml
lti:
  enabled: true
  key_overlap: 336h
```

## `rbac`

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `grants` | map role → list | `{}` | Extra permissions per role on top of the built-in table ([SECURITY.md](SECURITY.md#rbac)). Only `template.publish` and `catalogue.review` (approve items in the [content catalogue](USAGE.md#content-catalogue)) can be granted; roles must be `admin`, `presenter` or `analyst`. Anything else is a configuration error. |

```yaml
rbac:
  grants:
    presenter: [template.publish, catalogue.review]   # presenters may publish templates and approve catalogue items
```
## `compliance`

Retention overrides, deletion workflows, audit-log integrity and data exports (see [SECURITY.md](SECURITY.md#compliance-gdpr-legal-hold-and-audit-integrity)). The defaults keep the behaviour of earlier versions: deletes are immediate and need no approval. Audit entries are always hash-chained.

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `retention.allow_override` | bool | `true` | Lets owners set a retention for one presentation on its results page. When `false`, every presentation uses `privacy.retention_days` and stored overrides are ignored. |
| `retention.min_days` / `retention.max_days` | int | `0` / `0` | ≥ 0, `min_days` ≤ `max_days`. `0` means no bound. An override outside the bounds is refused with 400. If the bounds change later, stored overrides are clamped into them. `privacy.retention_days` must lie within the bounds when they are set. |
| `retention.allow_keep_forever` | bool | `true` | Allows "keep until the presentation is deleted". When `false`, a stored "forever" counts as `max_days` (or the global value if there is no maximum). |
| `deletion.soft_delete` | bool | `false` | Deleting a presentation or a user moves it to the **trash**, where it can be restored for `trash_days`. After that the maintenance job deletes it for good. A trashed user is signed out and cannot sign in. |
| `deletion.trash_days` | int | `30` | 1–3650 when `soft_delete` is on. |
| `deletion.four_eyes.user_delete` | bool | `false` | Deleting a user account creates a request that a **second** administrator must approve. The request answers 202. |
| `deletion.four_eyes.results_erase` | bool | `false` | The same for erasing a presentation's results. |
| `deletion.four_eyes.expiry` | duration | `72h` | 1h–720h. Requests that are not approved in time expire. |
| `audit.signing_key_file` | path | empty | Ed25519 private key (PEM PKCS#8 or a base64 32-byte seed) that signs audit exports. Without it, exports are still hash-chained but unsigned. |
| `audit.generate_signing_key` | bool | `false` | Creates `signing_key_file` (mode 0600) and `<file>.pub` on the first start if the file does not exist. Needs `signing_key_file`. |
| `audit.anchor_interval` | duration | `24h` | `0` (off) or ≥ 1m. Logs the audit chain head (`audit anchor`, with `seq` and `head_hash`) at INFO this often. Ship these lines to an external log store so a truncated or rewritten chain can be detected. |
| `dsar.max_bytes` | int | `52428800` (50 MiB) | 1 MiB – 1 GiB. Largest "my data" export. A larger export fails with 413. |
| `dsar.per_user_per_hour` | int | `5` | 1–1000. Data exports each account may request per hour (its own export, or an admin exporting other accounts). |

Legal holds have no settings: anyone with the `legal.hold` permission (the `admin` role by default) can place them.

---

## `cluster`

Scale-out: several Plenum nodes behind one load balancer share the database
and a pub/sub bus. Off by default; a single node needs nothing here. How it
works: [ARCHITECTURE.md](ARCHITECTURE.md#scale-out). Security model:
[SECURITY.md](SECURITY.md#inter-node-trust).

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `enabled` | bool | `false` | When true, `database.driver` must be `postgres` or `mysql` (a SQLite file cannot be shared) and `auth.secret_key` / `secret_key_file` must be set, with the same value on every node. |
| `node_id` | string | host name | 1–63 characters of `a-z`, `0-9` and `-`. Must be unique per node. Logged at startup and shown in `/readyz`. |
| `advertise_url` | URL | empty | Required. How the **other nodes** reach this node directly (not through the load balancer), e.g. `http://10.0.3.7:8080`: absolute `http`/`https`, no path, query or credentials. Served on the normal listener. |
| `ca_file` | path | empty | CA bundle for `https` advertise URLs (otherwise the system roots). |
| `lease_ttl` | duration | `15s` | 3s–5m. Session ownership lease, renewed every third of it. After a crash, another node takes a session over within about this time. |
| `bus.kind` | string | empty | `redis` or `nats`. |
| `bus.url` | URL | empty | `redis://` / `rediss://` (TLS) for Redis, `nats://` / `tls://` for NATS. Must match `kind`. A password may be given in the URL, but prefer `password_file`. |
| `bus.username` | string | empty | Redis ACL user or NATS user. |
| `bus.password` / `password_file` | string | empty | Redis `AUTH` password, NATS password (or token without a username). Redacted by `config print`. |
| `bus.ca_file` | path | empty | CA bundle for a TLS bus. |

```yaml
auth:
  secret_key_file: /run/credentials/plenum.service/secret_key
cluster:
  enabled: true
  node_id: plenum-2
  advertise_url: http://10.0.3.8:8080
  bus:
    kind: redis
    url: rediss://redis.internal:6380/0
    password_file: /run/credentials/plenum.service/redis_password
```

## `scim`

SCIM 2.0 provisioning at `<public_url>/scim/v2`. See [API.md](API.md#scim-20-provisioning) for the endpoints and [SECURITY.md](SECURITY.md#scim-provisioning) for the security model.

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `enabled` | bool | `false` | |
| `tokens` | list | `[]` | At least one when enabled. Each entry has `name` (unique; no spaces or `:`; used in the audit actor `scim:<name>`) and `token` or `token_file` (at least 32 characters; surrounding whitespace in the file is trimmed). Rotate by adding a second token, switching the IdP, then removing the old one. |
| `delete_mode` | string | `deactivate` | `deactivate`: `DELETE /Users/{id}` disables the account (it stays visible with `active: false`). `delete`: the account is removed exactly like **Admin → Users → Delete** (sessions, links, folders and SCIM data go with it). |
| `default_role` | role | `presenter` | Role of new users, and of users in no mapped group. |
| `group_role_mapping` | map[string]role | `{}` | SCIM group `displayName` (case-insensitive) → role; the most privileged wins. When set, SCIM is authoritative for the roles of the users it provisioned, and SSO logins keep that role. |
| `requests_per_minute` | float | `600` | > 0. Per token. |

```yaml
scim:
  enabled: true
  tokens:
    - name: entra
      token_file: /run/credentials/plenum.service/scim_entra
  group_role_mapping:
    Plenum Admins: admin
    Plenum Analysts: analyst
```

## Settings in the admin interface (`admin_settings`)

System administrators (the global `admin` role; never unit administrators)
can change the configuration in **Admin → Settings**. Their changes are
stored in the database (`config_overlay`, migration 20) and laid over the
file:

```
built-in defaults ← configuration file ← admin settings
```

The result is validated as a whole by the same rules as the file; a
change that makes it invalid is refused with an error per key and nothing
is saved.

* **Applies at once** on every node for most keys: the node that saved the
  change rebuilds the affected components (rate limiters, moderation word
  lists, SSO clients, mail sender, CSP, …) and other nodes notice the new
  version within `poll_interval` (two seconds by default). Keys marked *Restart* in the editor
  (listen timeouts, live engine sizes, cluster, logging, …) are saved and
  shown as pending until the next restart.
* **Read-only keys.** Some keys can only be set in the file, each with a
  reason shown in the editor: needed to start (`database.*`,
  `server.listen`, `server.public_url`, `auth.secret_key`,
  `auth.bootstrap_admin.*`), names a file (every `*_file` and TLS key),
  differs per node (`cluster.node_id`, `cluster.advertise_url`), the
  sandbox (`hardening.*`) and this section itself.
* **Secrets** (passwords, client secrets, tokens, API keys) are
  write-only: the API and the editor only say whether one is set. They are
  stored sealed (AES-256-GCM with a key derived from the server secret)
  and shown as `(set)` / `(not set)` in the audit log. A secret whose file
  key (`*_file`) is set in the file cannot be changed in the editor.
* **Concurrency.** Every save sends the version it was based on; a save
  based on an older version is refused (`409 stale`).
* **Lock-out protection.** A change that would leave no active
  administrator able to sign in (turning off password sign-in without an
  administrator linked to a working SSO, or switching that SSO off) is
  refused, as is `auth.cookie_secure: true` when you are not on HTTPS.

| Key | Type | Default | Validation / notes |
|---|---|---|---|
| `enabled` | bool | `true` | `false` shows the settings read-only and ignores any stored admin settings (the file alone applies). |
| `locked` | list | `[]` | Keys or whole sections only the file may set, e.g. `[auth, rbac, cluster, mail.host]`. Stored values for them are ignored. Unknown names are a configuration error. |
| `poll_interval` | duration | `2s` | How often each node checks whether the stored settings changed (saved on another node, or `plenum settings reset`). `500ms`–`5m`. Each check is one small query; raise it for many nodes or a busy database, lower it if changes must reach every node faster. The node that saves a change applies it at once either way. |

```yaml
admin_settings:
  enabled: true
  locked: [auth, cluster]
```

If a change locks you out or keeps the server from working, drop it from
the command line; running servers pick the reset up within `poll_interval`:

```bash
plenum settings list  -config /etc/plenum/plenum.yaml          # what was changed in the admin interface
plenum settings reset -config /etc/plenum/plenum.yaml auth.oidc # one key or section
plenum settings reset -config /etc/plenum/plenum.yaml           # everything
```

A stored set that is not valid with the file (for example after the file
changed) does not stop the server: it starts with the file's values and
logs an error until the set is fixed.

## Complete production example

```yaml
server:
  listen: 127.0.0.1:8080
  public_url: https://plenum.example.se
  trusted_proxies: [127.0.0.1/32, ::1/128]
  hsts: true
  frame_ancestors: ["'none'"]
database:
  driver: postgres
  dsn_file: /run/credentials/plenum.service/db_dsn
auth:
  cookie_secure: true
  secret_key_file: /run/credentials/plenum.service/secret_key
  require_mfa_roles: [admin]
  bootstrap_admin:
    email: it@example.se
    password_file: /run/credentials/plenum.service/admin_password
live:
  max_participants: 5000
moderation:
  profanity_filter: mask
privacy:
  retention_days: 90
  data_region: SE (Stockholm)
branding:
  product_name: Kommunens Plenum
  primary_color: "#00507A"
  default_theme: nordic
hardening:
  data_dir: /var/lib/plenum
  landlock: required
  seccomp: required
logging:
  level: info
  format: json
metrics:
  token_file: /run/credentials/plenum.service/metrics_token
mail:
  host: smtp.example.se
  port: 587
  username: plenum
  password_file: /run/credentials/plenum.service/smtp_password
  from: "Kommunens Plenum <plenum@example.se>"
  security: starttls
```
