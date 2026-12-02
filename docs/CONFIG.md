# Plenum configuration reference

Plenum reads one YAML file. This document lists every key defined in
`internal/config/config.go`. For each key it gives the type, the default
from `Default()`, the rules from `Validate()`, and what the key does.

## Contents

- [1. Loading the configuration](#1-loading-the-configuration)
  - [1.1 Strict parsing (KnownFields)](#11-strict-parsing-knownfields)
  - [1.2 Environment variable expansion](#12-environment-variable-expansion)
  - [1.3 Secrets from files (`*_file`)](#13-secrets-from-files-_file)
  - [1.4 Durations and sizes](#14-durations-and-sizes)
- [2. Sample configurations](#2-sample-configurations)
- [3. `server`](#3-server)
- [4. `database`](#4-database)
  - [4.1 DSN examples](#41-dsn-examples)
- [5. `storage`](#5-storage)
- [6. `auth`](#6-auth)
  - [6.1 `auth.mfa`](#61-authmfa)
  - [6.2 `auth.oidc`](#62-authoidc)
  - [6.3 `auth.bootstrap`](#63-authbootstrap)
- [7. `live`](#7-live)
- [8. `branding`](#8-branding)
- [9. `monitoring`](#9-monitoring)
- [10. `audit`](#10-audit)
- [11. `logging`](#11-logging)
- [12. `hardening`](#12-hardening)
- [13. `limits`](#13-limits)
- [14. GDPR and data retention](#14-gdpr-and-data-retention)
- [15. Validation errors at a glance](#15-validation-errors-at-a-glance)

---

## 1. Loading the configuration

Every command reads its configuration from the first of these that is set:

1. the `-config <file>` flag;
2. the `PLENUM_CONFIG` environment variable;
3. `./plenum.yaml`, if that file exists in the working directory.

If none of these gives a path, Plenum runs with the built-in defaults.
These are meant for development: they listen on `127.0.0.1:8080` and use
SQLite at `./plenum.db`.

To check a file without starting the server, run:

```sh
plenum config check -config /etc/plenum/plenum.yaml
# configuration OK (database: postgres, listen: 0.0.0.0:8080)
```

The loader works through these steps, in order:

1. Read the file. It may be at most 1 MiB.
2. Expand `${ENV}` references in the raw text.
3. Decode the YAML over the defaults, rejecting unknown keys.
4. Read `*_file` secrets.
5. Validate. **All** validation errors are reported together.

### 1.1 Strict parsing (KnownFields)

The YAML decoder runs with `KnownFields(true)`. A misspelt or unknown key,
at any depth, is an error, not a silent no-op:

```text
parse config plenum.yaml: yaml: unmarshal errors:
  line 12: field listne not found in type config.Server
```

A value of the wrong type is also an error, for example a string where an
integer is expected. Keys you leave out keep their default values.

### 1.2 Environment variable expansion

`${NAME}` anywhere in the file is replaced with the value of the
environment variable `NAME` before the YAML is parsed.

- **Braced form only.** `$NAME` is **not** expanded, so a literal `$` in a
  password stays as it is.
- **Allowed names.** `NAME` may contain only `A–Z`, `0–9` and `_`.
  Lowercase names are not expanded.
- **Unset variables** expand to an empty string. They are not an error,
  but validation may still fail, for example on a required DSN.
- **Plain text substitution.** Expansion is a text replacement and happens
  in comments too. Quote values that may contain YAML special characters,
  for example `dsn: "${PLENUM_DB_DSN}"`.

```yaml
database:
  driver: postgres
  dsn: "postgres://plenum:${PLENUM_DB_PASSWORD}@db.internal:5432/plenum?sslmode=verify-full"
```

### 1.3 Secrets from files (`*_file`)

Five secrets can be read from files. A file keeps the value out of both
the YAML and the environment.

| File key | Fills |
|----------|-------|
| `database.dsn_file` | `database.dsn` |
| `auth.oidc.client_secret_file` | `auth.oidc.client_secret` |
| `auth.bootstrap.admin_password_file` | `auth.bootstrap.admin_password` |
| `auth.mfa.encryption_key_file` | `auth.mfa.encryption_key` |
| `monitoring.token_file` | `monitoring.token` |

These rules apply:

- If the `*_file` key is set, the file's contents **override** the inline
  value.
- Leading and trailing whitespace, including the trailing newline, is
  trimmed.
- **Permission check.** The file must not be readable, writable or
  executable by group or others: `mode & 0o077` must be `0`, so use
  `chmod 600` or `chmod 400`. Otherwise Plenum refuses to start:

  ```text
  secret file /etc/plenum/db.dsn must not be group/world accessible (mode -rw-r--r--)
  ```

- Setting `PLENUM_ALLOW_INSECURE_SECRET_PERMS` to any non-empty value
  turns the permission check off. Use this only in containers whose secret
  mounts cannot be given strict modes.
- A missing file is an error.

With systemd, `LoadCredential=` together with `*_file:
/run/credentials/plenum.service/<name>` works well.

### 1.4 Durations and sizes

- **Durations** use Go syntax: `250ms`, `30s`, `15m`, `12h`. There is no
  `d` unit, so write 180 days as `4320h`.
- **Byte sizes** are plain integers, for example `1048576` for 1 MiB.

---

## 2. Sample configurations

These sample files live in the `config/` directory:

| File | Purpose |
|------|---------|
| `config/plenum.yaml` | Minimal local or development configuration (SQLite, `localhost:8080`). Used by the quick start in [USAGE.md](USAGE.md). |
| `config/plenum.sqlite.yaml` | Single-node SQLite deployment |
| `config/plenum.postgres.yaml` | PostgreSQL backend |
| `config/plenum.mariadb.yaml` | MariaDB / MySQL backend |
| `config/plenum.oidc.yaml` | Single sign-on with OIDC, role mapping and the MFA policy |
| `config/plenum.production.yaml` | Hardened production example: TLS or reverse proxy, secrets from files, strict hardening, short retention |

Copy the one that is closest to your setup, then adjust it. Any key that is
not in the file keeps the default listed below.

---

## 3. `server`

| Key | Type | Default | Validation | Description |
|-----|------|---------|------------|-------------|
| `listen` | string | `127.0.0.1:8080` | Must be `host:port` | Listen address. Use `0.0.0.0:8080` or `[::]:8080` to accept remote connections. The socket is opened **before** privileges are dropped, so ports below 1024 work when Plenum starts as root with `hardening.run_as_user`. |
| `public_url` | string | `""` | Absolute `http(s)://` URL if set | External base URL. If `https://`, cookies get the `Secure` flag and HSTS is sent. Its host is the join host shown to audiences, unless `branding.join_host` is set. |
| `tls_cert` | string (path) | `""` | Set together with `tls_key` | PEM certificate. When set, Plenum serves HTTPS itself (TLS 1.2+, X25519/P-256). Leave it empty behind a TLS-terminating reverse proxy. |
| `tls_key` | string (path) | `""` | Set together with `tls_cert` | PEM private key |
| `trusted_proxies` | list of CIDR | `[]` | Each entry must be a CIDR | Reverse proxies whose `X-Forwarded-For` is trusted when finding the client IP. This IP is used for rate limits, audit and stream caps. With an empty list, the header is ignored. |
| `read_timeout` | duration | `15s` | — | Maximum time to read a whole request. The header timeout is fixed at 10 s, and headers are capped at 64 KiB. |
| `write_timeout` | duration | `0` (none) | — | Keep this at `0`. Server-Sent Event streams are long-lived, and Plenum sets a 15 s deadline on each streamed message instead. |
| `idle_timeout` | duration | `120s` | — | Keep-alive idle timeout |
| `shutdown_timeout` | duration | `15s` | — | Grace period for in-flight requests on SIGTERM or SIGINT. Pending votes are flushed to the database afterwards. |
| `max_body_bytes` | int | `1048576` (1 MiB) | `0 < n ≤ 64 MiB` | Maximum size of a JSON request body. Larger bodies get `413`. |
| `dev_cors_origin` | string | `""` | — | **Development only.** Allows a Vite dev server origin (for example `http://localhost:5173`) through CORS and CSP `connect-src`. Never set this in production. |

---

## 4. `database`

| Key | Type | Default | Validation | Description |
|-----|------|---------|------------|-------------|
| `driver` | string | `sqlite` | `sqlite`, `postgres`, `mysql` or `mariadb` | `mariadb` is an alias and is turned into `mysql` during validation. |
| `dsn` | string | `file:plenum.db?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)` | Required, non-empty | Driver-specific connection string (see [4.1](#41-dsn-examples)). It usually contains a password, so prefer `dsn_file` or `${ENV}`. |
| `dsn_file` | string (path) | `""` | Secret file rules ([1.3](#13-secrets-from-files-_file)) | Reads the DSN from a file |
| `max_open_conns` | int | `10` | — | Connection pool size. For SQLite it is capped at 4: a value ≤ 0 or > 4 becomes 4. |
| `max_idle_conns` | int | `5` | — | Idle connections kept in the pool |
| `conn_max_lifetime` | duration | `30m` | — | Connections are recycled after this long |
| `auto_migrate` | bool | `true` | — | Apply schema migrations at start-up for every command. If `false`, run `plenum migrate` explicitly, for example in a deployment pipeline. |

### 4.1 DSN examples

**SQLite** uses the pure-Go `modernc.org/sqlite` driver, so no cgo is
needed.

```yaml
database:
  driver: sqlite
  dsn: "file:/var/lib/plenum/plenum.db?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
```

- If `_pragma=busy_timeout` or `_pragma=foreign_keys` is missing, Plenum
  adds `busy_timeout(5000)` and `foreign_keys(1)` to the DSN. These must
  apply to every pooled connection, or concurrent writes fail during a
  join storm.
- In-memory DSNs (`:memory:`, `mode=memory`) are left unchanged.
- WAL mode, foreign keys and the busy timeout are also set once at
  start-up.
- With hardening on, the directory of the database file is added to the
  Landlock read-write paths automatically.

**PostgreSQL** uses `pgx`. URL or keyword/value form both work.

```yaml
database:
  driver: postgres
  dsn: "postgres://plenum:${PLENUM_DB_PASSWORD}@db.internal:5432/plenum?sslmode=verify-full"
  # or: "host=db.internal port=5432 user=plenum dbname=plenum sslmode=verify-full"
  max_open_conns: 20
```

**MariaDB / MySQL** uses `go-sql-driver/mysql`.

```yaml
database:
  driver: mariadb            # stored as "mysql"
  dsn: "plenum:${PLENUM_DB_PASSWORD}@tcp(db.internal:3306)/plenum?tls=true"
```

Plenum rewrites MySQL DSNs in `internal/store/store.go`
(`ensureMySQLParams`):

- `charset=utf8mb4` is appended unless the DSN already has a `charset=`
  parameter. This gives full Unicode, including emoji in answers.
- `multiStatements=false` is appended unless the DSN already has a
  `multiStatements=` parameter. This keeps multi-statement execution off,
  which limits the impact of any SQL injection. Do not set it to `true`.
- `parseTime` is **not** needed. Plenum stores every timestamp as an
  integer of Unix milliseconds.
- The parameters are joined with `?` or `&` as needed. Parameters you set
  yourself (for example `tls=`, `timeout=`) are kept.

---

## 5. `storage`

| Key | Type | Default | Validation | Description |
|-----|------|---------|------------|-------------|
| `data_dir` | string (path) | `./data` | Required | Writable directory for uploaded assets (`assets/`), multipart temp files (`tmp/`, also exported as `TMPDIR`) and the generated MFA key (`secret.key`). Created with mode 0750 if missing. Landlock allows writes here. |
| `max_upload_bytes` | int | `8388608` (8 MiB) | `0 < n ≤ 256 MiB` | Maximum size of an image or font upload. PowerPoint uploads for "slides → questions" may be up to 4× this size. |
| `allowed_types` | list of MIME | `image/png`, `image/jpeg`, `image/gif`, `image/webp`, `font/woff2`, `font/woff`, `font/ttf`, `font/otf` | — | Upload allow-list. The type is detected from the file's magic bytes, never from the client. Removing an entry (for example fonts) blocks that type. Adding a type Plenum cannot detect has no effect. |

---

## 6. `auth`

| Key | Type | Default | Validation | Description |
|-----|------|---------|------------|-------------|
| `session_ttl` | duration | `12h` | ≥ `1m` | Absolute lifetime of a login session |
| `session_idle_ttl` | duration | `2h` | ≥ `1m` | A session expires after this long without requests |
| `cookie_name` | string | `plenum_session` | — | Session cookie name |
| `cookie_secure` | bool (optional) | unset | — | Forces the cookie `Secure` flag on or off. When unset, it is on if `server.tls_cert` is set or `server.public_url` starts with `https://`. HSTS follows the same value. Set it to `true` behind a TLS proxy if `public_url` is not set. |
| `password_min_length` | int | `12` | ≥ 8 | Minimum password length. Passwords must also use at least two of lowercase, uppercase, digits and symbols, must not be on a small deny list, and may be at most 1024 bytes. |
| `local_login` | bool | `true` | `local_login` or `oidc.enabled` must be true | Allow email and password login. Set it to `false` for SSO only; `/api/v1/auth/login` then returns 403. |
| `lockout_threshold` | int | `10` | — | Consecutive failed logins before the account is temporarily locked. `0` disables lockout. Per-IP and per-account rate limits apply either way. |
| `lockout_duration` | duration | `15m` | — | How long an account stays locked |
| `default_role` | string | `presenter` | `admin`, `presenter` or `auditor` | Role given to auto-provisioned OIDC users when no `role_mapping` entry matches |
| `mfa` | object | | | See [6.1](#61-authmfa) |
| `oidc` | object | | | See [6.2](#62-authoidc) |
| `bootstrap` | object | | | See [6.3](#63-authbootstrap) |

Roles and their permissions are described in
[API.md § Roles and permissions](API.md#18-roles-and-permissions-rbac).

### 6.1 `auth.mfa`

| Key | Type | Default | Validation | Description |
|-----|------|---------|------------|-------------|
| `issuer` | string | `Plenum` | — | Issuer label in authenticator apps (`otpauth://` URI) |
| `required_roles` | list of role | `[admin]` | Each must be a valid role | Users with these roles **must** use TOTP. Until they have enrolled and verified, every protected endpoint returns `mfa_required`, and the web app sends them to enrolment. They cannot disable MFA themselves. |
| `trust_idp_mfa` | bool | `true` | — | Treat an OIDC login as MFA-verified when the ID token says MFA was used: `amr` contains `mfa`, `otp`, `hwk`, `swk` or `fido`, or `acr` contains `mfa`. Users in `required_roles` then do not need a separate TOTP step. |
| `recovery_codes` | int | `10` | — | Number of one-time recovery codes issued when MFA is enabled |
| `encryption_key` | string | `""` | ≥ 32 characters if set (checked at start-up) | Key material for encrypting TOTP secrets at rest (AES-256-GCM, key derived with SHA-256). If empty, Plenum creates a random key in `<data_dir>/secret.key` (mode 0600) on first start and reuses it. |
| `encryption_key_file` | string (path) | `""` | Secret file rules | Reads `encryption_key` from a file |

> **Keep the encryption key.** If the key, or `<data_dir>/secret.key`, is
> lost or changed, stored TOTP secrets can no longer be decrypted, and
> users with MFA cannot log in. Recover with `plenum user reset-mfa`.
> Several instances that share one database must use the same key.

How the MFA policy plays out:

| Situation | Result |
|-----------|--------|
| User has TOTP enabled | A TOTP or recovery code is required after each password login |
| Role in `required_roles`, TOTP not yet enabled | The user must enrol (`/auth/mfa/setup` → `/auth/mfa/enable`) before doing anything else |
| OIDC login with MFA asserted by the IdP, and `trust_idp_mfa: true` | The session counts as MFA-verified |
| Role not in `required_roles` | MFA is optional and can be enabled under **Account** |

### 6.2 `auth.oidc`

| Key | Type | Default | Validation | Description |
|-----|------|---------|------------|-------------|
| `enabled` | bool | `false` | — | Enable single sign-on |
| `display_name` | string | `Single sign-on` | — | Label of the login button |
| `issuer` | string (URL) | `""` | Required when enabled | OIDC issuer. `/.well-known/openid-configuration` is discovered from it. If discovery fails at start-up, local login keeps working and discovery is retried on the first SSO login. |
| `client_id` | string | `""` | Required when enabled | OAuth client ID. The ID token audience is checked against it. |
| `client_secret` | string | `""` | — | Client secret (confidential client). Prefer `client_secret_file`. |
| `client_secret_file` | string (path) | `""` | Secret file rules | Reads the client secret from a file |
| `redirect_url` | string (URL) | `""` | Required when enabled | Must be `<public_url>/api/v1/auth/oidc/callback` and registered with the IdP |
| `scopes` | list | `[openid, profile, email]` | — | Requested scopes. `openid` is always added. Add `groups` or similar if your IdP needs it for the role claim. |
| `role_claim` | string | `groups` | — | ID token claim holding group or role names. It may be a string or a list of strings. |
| `role_mapping` | map string→role | `{}` | Each value must be a valid role | Maps claim values to Plenum roles (see below) |
| `auto_provision` | bool | `true` | — | Create a Plenum account on first SSO login. If `false`, only users who already exist (matched by verified email or earlier link) can log in. |
| `allowed_domains` | list | `[]` | — | If set, only emails in these domains may log in. The comparison is case-insensitive. |

The login flow uses the authorization code flow with PKCE (S256), `state`
and `nonce`. The ID token signature, audience, issuer and nonce are all
verified, and an `email` claim is required.

**Role mapping**

- Each value of `role_claim` is looked up in `role_mapping`. If several
  match, the **highest privilege wins**: `admin` > `presenter` > `auditor`.
- New users with no matching value get `auth.default_role`.
- When `role_mapping` is non-empty, the role is **re-synchronised on every
  SSO login**. Removing someone from the IdP group therefore demotes them
  at their next login, and the change is audited as `user.role_sync`.
  Users with no matching group keep their current role.

**Account linking.** An SSO login for an email that already has a local
account is linked to that account only if the IdP sets
`email_verified: true`. This prevents account takeover through an IdP that
does not verify email addresses.

```yaml
auth:
  local_login: false
  default_role: presenter
  mfa:
    required_roles: [admin]
    trust_idp_mfa: true
  oidc:
    enabled: true
    display_name: "Log in with Contoso ID"
    issuer: https://login.example.org/realms/staff
    client_id: plenum
    client_secret_file: /etc/plenum/oidc-client-secret
    redirect_url: https://plenum.example.org/api/v1/auth/oidc/callback
    scopes: [openid, profile, email, groups]
    role_claim: groups
    role_mapping:
      plenum-admins: admin
      teachers: presenter
      dpo: auditor
    allowed_domains: [example.org]
```

### 6.3 `auth.bootstrap`

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| `admin_email` | string | `""` | Email of the first administrator |
| `admin_password` | string | `""` | That administrator's password. It must meet the password policy, or start-up fails. |
| `admin_password_file` | string (path) | `""` | Reads the password from a file (secret file rules) |

The bootstrap admin is created only when **both** email and password are
set **and** the user table is empty. It is created with the role `admin`
and the event is audited as `user.bootstrap`. Once any user exists, the
keys have no effect, so you can remove them after the first start. The
alternative is `plenum user create … -role admin`.

---

## 7. `live`

| Key | Type | Default | Validation | Description |
|-----|------|---------|------------|-------------|
| `code_length` | int | `6` | 6–10 | Number of digits in join codes. Codes never start with `0`. |
| `broadcast_interval` | duration | `250ms` | ≥ `50ms` | How often vote changes are coalesced and broadcast. One snapshot per interval goes out, rather than one per vote. Presenter controls are always broadcast immediately. |
| `max_participants` | int | `10000` | — | Maximum participants per session. New joins then get `503 full`. `0` means no limit. |
| `max_streams_per_ip` | int | `50` | — | Concurrent SSE streams per client IP. Raise this when many participants share one NAT address, for example a school network. `0` means no limit. |
| `heartbeat_interval` | duration | `20s` | — | Interval between SSE `: ping` comments, which keep proxies from closing idle connections |
| `session_expiry` | duration | `72h` | — | Active sessions started longer ago than this are ended automatically. The check runs every 5 minutes. |
| `profanity_filter` | bool | `true` | — | Mask profanity in word clouds, open answers, form text, Q&A and nicknames. A presenter can turn masking of **answers** off per presentation. Q&A questions and nicknames are always masked while this is on. |
| `extra_blocked_words` | list | `[]` | — | Words added to the built-in blocklist |
| `max_text_length` | int | `280` | 10–4000 | Maximum characters in an open answer or Q&A question. Form fields allow 4× this. |
| `results_retention` | duration | `4320h` (180 days) | ≥ 0 | Ended sessions, with their participants, answers and questions, are deleted this long after they ended. `0` keeps them forever. See [§14](#14-gdpr-and-data-retention). |

---

## 8. `branding`

| Key | Type | Default | Validation | Description |
|-----|------|---------|------------|-------------|
| `product_name` | string | `Plenum` | — | Name shown in the UI |
| `primary_color` | string | `#5B3DF5` | `#RRGGBB` if set | Primary UI colour |
| `accent_color` | string | `#FF5C8A` | `#RRGGBB` if set | Accent UI colour |
| `logo_url` | string | `""` | — | Logo URL shown in the UI |
| `join_host` | string | `""` | — | Host shown to audiences in "go to … and enter the code" and in QR codes, for example a short custom domain `vote.example.org`. Falls back to the host of `public_url`, then to the request host. |
| `support_url` | string | `""` | — | Help or support link |
| `footer_text` | string | `""` | — | Footer text, for example an organisation or privacy notice |

These values are published to the web app through `GET /api/v1/info`.
Per-presentation branding (backgrounds, fonts, logos) is done with
**themes**, not with configuration; see [USAGE.md](USAGE.md).

---

## 9. `monitoring`

| Key | Type | Default | Validation | Description |
|-----|------|---------|------------|-------------|
| `metrics_enabled` | bool | `true` | — | Serve Prometheus metrics at `/metrics`. When `false`, `/metrics` returns 404. |
| `token` | string | `""` | ≥ 16 characters if set | Bearer token for `/metrics` and `/api/v1/admin/overview`, for Prometheus or other scrapers. Without a token, these endpoints need a logged-in user with `system:read` (admin or auditor). |
| `token_file` | string (path) | `""` | Secret file rules | Reads the token from a file |
| `pprof_listen` | string | `""` | Must be a loopback `host:port` (e.g. `127.0.0.1:6060`) | Serves Go pprof profiling handlers on a separate loopback-only listener. Empty disables it. |

`/healthz` and `/readyz` are always public. See
[API.md § Health and monitoring](API.md#2-health-and-monitoring) for the
metric names.

---

## 10. `audit`

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| `enabled` | bool | `true` | Record security-relevant events (logins, MFA, permission denials, user and role changes, presentation create and delete, session start, end and export, retention runs) in the `audit_log` table |
| `retention` | duration | `8760h` (365 days) | Audit entries older than this are deleted by the maintenance job. `0` keeps them forever. |
| `log_to_stdout` | bool | `false` | Also write each audit event to the server log, at info level, so a SIEM can collect it |
| `hash_chain` | bool | `true` | Chain the entries with SHA-256 (`prev_hash` → `hash`), so tampering is detected by `plenum audit verify` or `GET /api/v1/admin/audit/verify`. Verification starts at the oldest entry still retained, so retention does not break the chain. |

---

## 11. `logging`

| Key | Type | Default | Validation | Description |
|-----|------|---------|------------|-------------|
| `level` | string | `info` | `debug`, `info`, `warn` or `error` | Log level. `debug` adds per-request access logs (method, path, status, bytes, duration, client IP). |
| `format` | string | `json` | `json` or `text` | Log format. Logs go to stderr. |

---

## 12. `hardening`

In-process OS sandboxing. It is applied once at start-up, **after** the
socket, the database and the files are open. It works on Linux only; on
other platforms these settings do nothing. What was applied is reported
under `hardening` in `GET /api/v1/admin/overview` and in the start-up log.

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| `enabled` | bool | `true` | Master switch for every step below |
| `run_as_user` | string | `""` | If Plenum is started as root, drop to this user after binding the socket. This must not be `root`. If Plenum is not running as root, this step is reported as skipped. |
| `run_as_group` | string | `""` | Group to drop to. Defaults to the user's primary group. |
| `no_new_privs` | bool | `true` | Set `PR_SET_NO_NEW_PRIVS`, so setuid binaries and file capabilities can never raise privileges |
| `drop_capabilities` | bool | `true` | Clear all Linux capabilities on every thread |
| `landlock` | bool | `true` | Restrict filesystem access with Landlock (best effort, up to ABI v5) |
| `seccomp` | bool | `true` | Install a seccomp deny-list filter for dangerous syscalls |
| `strict` | bool | `false` | If `true`, Plenum refuses to start when any enabled step fails. If `false`, failures are logged and reported as `"failed: …"`, and Plenum continues. Use `true` in production on kernels you have tested. |

Landlock gives Plenum these paths:

| Access | Paths |
|--------|-------|
| Read-write | `storage.data_dir`, `<data_dir>/tmp`, and the SQLite database directory when the driver is SQLite |
| Read-only (files) | The config file, `server.tls_cert`, `server.tls_key` |
| Read-only (system) | CA bundles, zoneinfo and resolver files (`/etc/ssl`, `/etc/pki`, `/etc/ca-certificates`, `/usr/share/ca-certificates`, `/usr/local/share/ca-certificates`, `/usr/share/zoneinfo`, `/etc/localtime`, `/etc/resolv.conf`, `/etc/hosts`, `/etc/nsswitch.conf`, `/etc/host.conf`, `/etc/gai.conf`, `/etc/services`, `/etc/protocols`, `/proc/self`) |

Secret files are read before the sandbox is applied, so they need no
Landlock rule.

These in-process measures work together with the systemd unit, AppArmor,
SELinux and seccomp profiles in `deploy/`.

---

## 13. `limits`

These are per-client token-bucket rate limits. They are counted per
process and per minute. `0` disables that limiter.
[API.md § Rate limiting](API.md#17-rate-limiting) gives the exact keys and
burst sizes.

| Key | Type | Default | Applies to |
|-----|------|---------|------------|
| `login_per_minute` | int | `10` | Password login (per IP **and** per account), MFA verification and enrolment, password change, and the start of an OIDC login |
| `join_per_minute` | int | `30` | New participants joining, per IP. Re-joins with a valid token are free. Also join-info lookups. The audience stream and polling endpoints use 4× this rate (burst 2×). |
| `submit_per_minute` | int | `120` | Answers, questions, upvotes, reactions and nickname changes, per participant **and** per IP. Burst: `submit/4 + 10`. |
| `api_per_minute` | int | `600` | Every authenticated API call, per user. Burst: `api/2 + 20`. |
| `code_misses_per_minute` | int | `20` | Wrong or malformed join codes per IP on any `/api/v1/join/{code}` route (join-code enumeration guard). When spent, all code lookups from that IP get `429` until refilled. `0` disables; must be ≥ 0. |

> **Shared networks.** In a classroom or at a conference, hundreds of
> participants may share one public IP. The default `join_per_minute: 30`
> admits 30 new devices per minute per IP, after an initial burst of 30.
> Raise `join_per_minute`, `submit_per_minute` and
> `live.max_streams_per_ip` for such events, or set `trusted_proxies`
> correctly so that real client IPs are seen.

---

## 14. GDPR and data retention

Plenum is designed for data minimisation:

- **Participants** are anonymous. There is no account, email or name.
  Participants have only a random token, stored hashed, and an optional
  nickname.
- **IP addresses** of participants are used in memory for rate limiting
  only. They are not stored with answers.
- **Exports** identify participants only by a pseudonym (`P-XXXXXX`)
  derived from the session and participant IDs.
- **Self-hosting** means you control where the data lives. Use a database
  in your own EU or Swedish data centre.

Two settings control how long data is kept:

| Setting | Default | What is deleted |
|---------|---------|-----------------|
| `live.results_retention` | 180 days (`4320h`) | Ended live sessions with **all** their participants, answers and Q&A questions, counted from when the session ended. Each run is audited as `retention.sessions` with the number deleted. |
| `audit.retention` | 365 days (`8760h`) | Audit log entries. The entries contain user emails and IP addresses of logged-in users. |

Both run in the background maintenance job: at start-up and then every
5 minutes. Related settings:

- `live.session_expiry` (default 72 h) ends sessions that were left
  running, so that they become eligible for retention.
- Login sessions are purged when they expire.

Suggested values:

| Use | Settings |
|-----|----------|
| Schools or public sector with a "delete after the course" policy | `results_retention: 720h` (30 days) or shorter |
| Required audit period (for example one year) | `audit.retention: 8760h` |
| Shorter audit period | Set `audit.retention` shorter, and ship audit events to your SIEM with `audit.log_to_stdout: true` |
| Delete data now | Delete the session in the UI or with `DELETE /api/v1/sessions/{id}` (audited). Deleting a presentation or a user deletes their data too. |

Presentations, slides, themes and uploaded assets are presenter content.
They are kept until a presenter or an administrator deletes them.

---

## 15. Validation errors at a glance

`Validate()` reports every problem at once. These are the messages:

| Message | Fix |
|---------|-----|
| `server.listen: …` | Use `host:port` |
| `server.public_url must be an absolute http(s) URL` | Use, for example, `https://plenum.example.org` |
| `server.tls_cert and server.tls_key must be set together` | Set both or neither |
| `server.trusted_proxies: "…" is not a CIDR` | Use `10.0.0.0/8`, `192.0.2.10/32`, … |
| `server.max_body_bytes must be in (0, 64MiB]` | |
| `database.driver must be sqlite, postgres, mysql or mariadb` | |
| `database.dsn (or dsn_file) is required` | Check for an unset `${VAR}` |
| `storage.data_dir is required` | |
| `storage.max_upload_bytes must be in (0, 256MiB]` | |
| `auth.password_min_length must be >= 8` | |
| `auth.session_ttl and auth.session_idle_ttl must be >= 1m` | |
| `auth.default_role "…" is not a valid role` | Use `admin`, `presenter` or `auditor` |
| `auth.mfa.required_roles: unknown role "…"` | |
| `at least one of auth.local_login or auth.oidc.enabled must be true` | |
| `auth.oidc: issuer, client_id and redirect_url are required when enabled` | |
| `auth.oidc.role_mapping[…]: unknown role "…"` | |
| `live.code_length must be between 6 and 10` | |
| `live.broadcast_interval must be >= 50ms` | |
| `live.results_retention must be >= 0` | |
| `live.max_text_length must be between 10 and 4000` | |
| `branding.primary_color must be #RRGGBB` / `branding.accent_color must be #RRGGBB` | |
| `logging.level must be debug, info, warn or error` | |
| `logging.format must be json or text` | |
| `monitoring.token must be at least 16 characters` | |

Some errors are found at start-up rather than by `config check`:

- `encryption key must be at least 32 characters` (`auth.mfa.encryption_key`)
- `bootstrap admin password: …` (password policy)
- secret file errors
- database connection errors (`ping database: …`)
- with `hardening.strict: true`, hardening failures
