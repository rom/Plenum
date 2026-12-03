# Sample configurations

| File | For |
|---|---|
| `plenum.example.yaml` | Reference: every key, its default and meaning |
| `dev.yaml` | Local development on Linux/macOS (SQLite, text logs, relaxed limits) |
| `production-postgres.yaml` | Production with PostgreSQL behind a TLS reverse proxy |
| `production-mariadb.yaml` | Same with MariaDB / MySQL 8 |
| `cluster-postgres.yaml` | Several nodes behind a load balancer: PostgreSQL, Redis bus, shared secret ([Scale-out](../docs/ARCHITECTURE.md#scale-out)) |
| `oidc-entra.yaml` | SSO with Microsoft Entra ID, group → role mapping, MFA via `amr` |
| `oidc-keycloak.yaml` | SSO with Keycloak, local login disabled |
| `hardened.yaml` | Landlock + seccomp required, MFA for admins and presenters, metrics token |
| `school-eu.yaml` | Schools / public sector: data in Sweden, 30-day retention, strict filter |

Validate any file before deploying:

```bash
plenum config check -config config/production-postgres.yaml
plenum config print -config config/production-postgres.yaml   # effective config, secrets redacted
```

All files pass `config check` as shipped: secrets are written as
`${VAR:-fallback}` so they can be supplied by the environment (systemd
`Environment=`/`EnvironmentFile=`, Docker/Kubernetes secrets) without editing
the file. In production prefer the `*_file` keys (`dsn_file`,
`secret_key_file`, `client_secret_file`, `password_file`, `token_file`) which
read a secret from a file — they are shown commented out because the files do
not exist on a development machine and `config check` reads them.

Note: `${...}` references are expanded everywhere in the file, including
comments; a reference without a `:-` fallback that is not set aborts startup.

The full reference is in [docs/CONFIG.md](../docs/CONFIG.md).
