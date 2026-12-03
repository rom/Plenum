# Plenum Helm chart

Runs [Plenum](../../../README.md) on Kubernetes: one pod with SQLite, or several pods with PostgreSQL or MariaDB and Redis or NATS. The full guide, including how to install the node security profiles, is [docs/KUBERNETES.md](../../../docs/KUBERNETES.md).

```bash
helm install plenum deploy/helm/plenum -n plenum --create-namespace \
  --set publicURL=https://plenum.example.org
```

**Before installing**, put the seccomp and AppArmor profiles on every node ([how](../../kubernetes/README.md#install-the-node-profiles)), or set `seccomp.type=RuntimeDefault` and `apparmor.type=RuntimeDefault` (or `apparmor.enabled=false`) for a test cluster.

The image is built from `deploy/docker/Dockerfile` (`make docker IMAGE=registry.example.org/plenum:0.1.0`); set `image.repository` to your registry.

## What it creates

| Object | When |
|---|---|
| Deployment, Service, ConfigMap (`plenum.yaml`), ServiceAccount (no token mounted) | always |
| Secret | unless `secrets.existingSecret` is set |
| PersistentVolumeClaim (kept on uninstall) | single node with `persistence.enabled` |
| Ingress with SSE/WebSocket-friendly ingress-nginx annotations | `ingress.enabled` |
| NetworkPolicy | `networkPolicy.enabled` (default) |
| PodDisruptionBudget | more than one pod |
| HorizontalPodAutoscaler | `autoscaling.enabled` |
| ServiceMonitor | `serviceMonitor.enabled` |
| SeccompProfile and AppArmorProfile (security-profiles-operator) | `securityProfilesOperator.enabled` |
| Test pod (`helm test`) | always |

## Main values

| Value | Default | Meaning |
|---|---|---|
| `replicaCount` | `1` | More than 1 turns on cluster mode. |
| `publicURL` | `https://plenum.example.org` | `server.public_url`; https also turns on secure cookies and HSTS. |
| `trustedProxies` | `[]` | `server.trusted_proxies`: the ingress controller's pod CIDR. |
| `database.driver` | `sqlite` | `sqlite`, `postgres` or `mysql`/`mariadb`. |
| `cluster.bus.kind`, `cluster.bus.url` | `redis`, `""` | Required in cluster mode. |
| `cluster.advertiseURL` | `http://${POD_IP}:8080` | `cluster.advertise_url`. |
| `rateLimit.shared` | `false` | Share rate limits through Redis. |
| `hardening.landlock`, `hardening.seccomp` | `best_effort` | Plenum's in-process sandbox; `required` refuses to start without it. |
| `config` | `{}` | Any other Plenum configuration ([CONFIG.md](../../../docs/CONFIG.md)), merged over the generated one. No secrets. |
| `secrets.*` | `""` | Secret values, mounted as files and wired to the `*_file` keys. |
| `secrets.existingSecret`, `secrets.existingSecretKeys` | `""`, `[secret-key]` | Use your own Secret and say which keys it holds. |
| `seccomp.type`, `seccomp.localhostProfile` | `Localhost`, `profiles/plenum.json` | Pod and container seccomp profile. |
| `apparmor.enabled`, `apparmor.type`, `apparmor.localhostProfile`, `apparmor.mode` | `true`, `Localhost`, `plenum`, `auto` | AppArmor via the 1.30+ field or the beta annotation. |
| `shutdownTimeoutSeconds`, `preStopSleepSeconds` | `15`, `5` | Grace period is their sum + 10 s. |
| `networkPolicy.egress.{database,bus,smtp,idp,ai}` | empty | Allowed egress targets as `cidrs` or `to` peers. |

`values.yaml` documents every value; `values.schema.json` rejects unknown keys and unsafe settings (for example `allowPrivilegeEscalation: true`).

## Rendering checks

The chart fails with a clear message when:

* cluster mode is on (`replicaCount > 1`, `autoscaling.enabled` or `cluster.enabled`) with SQLite, without a DSN, without a bus URL, with a bus URL that does not match `cluster.bus.kind`, or with an `existingSecret` that has no `secret-key`;
* `database.driver` is PostgreSQL/MariaDB without a DSN;
* a secret (`database.dsn`, `auth.secret_key`, `mail.password`, …) is set under `config:`, where it would end up in the ConfigMap;
* `rateLimit.shared` is on without Redis.

## Development

```bash
make k8s     # helm lint, helm template, kubeconform -strict, kustomize, plenum config check
```

`ci/*-values.yaml` are the values CI renders. The seccomp and AppArmor files under `files/` are copies made by `deploy/kubernetes/seccomp/generate.py`; edit the originals in `deploy/kubernetes/`.
