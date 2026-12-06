# Kubernetes

Plenum ships a Helm chart ([`deploy/helm/plenum`](../deploy/helm/plenum)) and plain manifests with a kustomize base and overlay ([`deploy/kubernetes`](../deploy/kubernetes)). Both run the same distroless image as [`deploy/docker/Dockerfile`](../deploy/docker/Dockerfile), with the same defence in depth as the systemd unit: a seccomp allow-list and an AppArmor profile from outside, and Plenum's own Landlock and seccomp sandbox from inside.

* [Two ways to run it](#two-ways-to-run-it)
* [Install the node profiles](#install-the-node-profiles)
* [Install with Helm](#install-with-helm)
* [Install with kustomize](#install-with-kustomize)
* [Configuration and secrets](#configuration-and-secrets)
* [Security settings](#security-settings)
* [Networking](#networking)
* [Verify](#verify)
* [Troubleshooting](#troubleshooting)

Upgrades (backups, migrations, rolling upgrades in cluster mode and rollback) are described in [UPGRADING.md](UPGRADING.md#helm-and-kubernetes). Release images are published as `ghcr.io/rom/plenum` and signed with Sigstore; verify one and pin it with `image.digest` as shown in [RELEASES.md](RELEASES.md#verify-the-container-image).

## Two ways to run it

| | Single node | Cluster |
|---|---|---|
| Replicas | 1 | 2 or more, or a HorizontalPodAutoscaler |
| Database | SQLite on a PersistentVolumeClaim (or PostgreSQL/MariaDB) | PostgreSQL or MariaDB (required) |
| Bus | none | Redis or NATS (required) |
| Rollout | `Recreate` (one pod owns the volume) | `RollingUpdate`, `maxUnavailable: 0` |
| Plenum config | `cluster.enabled: false` | `cluster.enabled: true`, `node_id: ${POD_NAME}`, `advertise_url: http://${POD_IP}:8080` |

In cluster mode any pod can serve any request; no sticky sessions are needed. Each presentation's live session is owned by one pod through a lease, and the other pods forward to it over the same port 8080. When a pod stops it releases its leases, and its participants reconnect to another pod within about two seconds. The Helm chart switches to cluster mode by itself when `replicaCount > 1` or `autoscaling.enabled`, and refuses to render without a shared database and a bus.

## Install the node profiles

The pods ask for two profiles that must exist on **every node** that may run Plenum, before the pods start. Without them a pod stays in `CreateContainerError` (seccomp) or `Blocked` (AppArmor).

| Profile | File | On the node |
|---|---|---|
| seccomp | [`deploy/kubernetes/seccomp/plenum.json`](../deploy/kubernetes/seccomp/plenum.json) | `/var/lib/kubelet/seccomp/profiles/plenum.json` |
| AppArmor | [`deploy/kubernetes/apparmor/plenum`](../deploy/kubernetes/apparmor/plenum) | loaded as profile `plenum` (`apparmor_parser -r`) |

Choose one way to install them:

1. **Node image or configuration management** (recommended): copy the two files in your node bootstrap (cloud-init, Ansible, a custom AMI) and run `apparmor_parser -r -W /etc/apparmor.d/plenum`.
2. **The security-profiles-operator:** apply [`deploy/kubernetes/node-profiles/security-profiles-operator.yaml`](../deploy/kubernetes/node-profiles/security-profiles-operator.yaml) in Plenum's namespace (or set `securityProfilesOperator.enabled=true` in the chart). Then use `operator/<namespace>/plenum.json` as the seccomp profile path.
3. **The example DaemonSet** in [`deploy/kubernetes/node-profiles/daemonset.yaml`](../deploy/kubernetes/node-profiles/daemonset.yaml). It runs privileged in its own namespace; see [deploy/kubernetes/README.md](../deploy/kubernetes/README.md).

Nodes without AppArmor (for example SELinux distributions) skip the AppArmor profile: set `apparmor.enabled=false` in the chart, or remove `appArmorProfile` from the manifests. For a quick test on kind or minikube you can use the runtime's default profiles instead: `--set seccomp.type=RuntimeDefault --set apparmor.type=RuntimeDefault`. Plenum's in-process sandbox still applies.

## Install with Helm

Single node with SQLite:

```bash
helm install plenum deploy/helm/plenum -n plenum --create-namespace \
  --set publicURL=https://plenum.example.org \
  --set ingress.enabled=true --set 'ingress.hosts[0].host=plenum.example.org' \
  --set 'ingress.hosts[0].paths[0].path=/' \
  --set 'trustedProxies={10.244.0.0/16}'
```

Three pods with PostgreSQL and Redis, with secrets kept in an existing Secret:

```bash
kubectl -n plenum create secret generic plenum-secrets \
  --from-literal=secret-key="$(head -c 48 /dev/urandom | base64 | tr -d '\n')" \
  --from-literal=database-dsn='postgres://plenum:...@postgres:5432/plenum?sslmode=verify-full' \
  --from-literal=bus-password='...'

helm install plenum deploy/helm/plenum -n plenum -f my-values.yaml
```

```yaml
# my-values.yaml
replicaCount: 3
publicURL: https://plenum.example.org
trustedProxies: ["10.244.0.0/16"]
database:
  driver: postgres
cluster:
  bus:
    kind: redis
    url: redis://redis:6379/0
rateLimit:
  shared: true
secrets:
  existingSecret: plenum-secrets
  existingSecretKeys: [secret-key, database-dsn, bus-password]
ingress:
  enabled: true
  hosts:
    - host: plenum.example.org
      paths: [{path: /, pathType: Prefix}]
  tls:
    - secretName: plenum-tls
      hosts: [plenum.example.org]
```

Every value is described in [`values.yaml`](../deploy/helm/plenum/values.yaml) and checked by `values.schema.json`; the chart [README](../deploy/helm/plenum/README.md) summarises them.

## Install with kustomize

```bash
kubectl create namespace plenum
kubectl -n plenum create secret generic plenum \
  --from-literal=secret-key="$(head -c 48 /dev/urandom | base64 | tr -d '\n')"
kubectl apply -n plenum -k deploy/kubernetes/base                              # single node
# or
kubectl apply -n plenum -k deploy/kubernetes/overlays/cluster-postgres-redis   # 3 pods
```

Copy the base or the overlay and edit its `plenum.yaml` (the configuration), the image in `kustomization.yaml`, and the NetworkPolicy egress rules for your database, bus, SMTP server and identity provider.

## Configuration and secrets

The configuration is a ConfigMap mounted at `/etc/plenum/config/plenum.yaml` (`PLENUM_CONFIG` points there). It holds **no secrets**. Secrets live in a Secret mounted read-only at `/etc/plenum/secrets/` and are referenced through Plenum's `*_file` keys ([CONFIG.md](CONFIG.md#secrets-from-files-_file)):

| Secret key | Configuration key | Chart value |
|---|---|---|
| `secret-key` | `auth.secret_key_file` | `secrets.secretKey` (generated when empty) |
| `database-dsn` | `database.dsn_file` | `secrets.databaseDsn` |
| `bus-password` | `cluster.bus.password_file` | `secrets.busPassword` |
| `redis-password` | `rate_limit.redis.password_file` | `secrets.redisPassword` |
| `oidc-client-secret` | `auth.oidc.client_secret_file` | `secrets.oidcClientSecret` |
| `smtp-password` | `mail.password_file` | `secrets.smtpPassword` |
| `metrics-token` | `metrics.token_file` | `secrets.metricsToken` |
| `bootstrap-admin-password` | `auth.bootstrap_admin.password_file` | `secrets.bootstrapAdminPassword` |

The chart refuses to render when one of these secrets is written into `config:` (which would put it into the ConfigMap). Other files (SAML SP key and certificate, AI provider keys, an audit signing key) go in through `extraVolumes` and `extraVolumeMounts`, referenced by their `*_file` keys.

Plenum expands `${NAME}` from the environment when it reads the configuration. The pods get `POD_NAME` and `POD_IP` from the downward API, so the configuration says `node_id: ${POD_NAME}` and `advertise_url: http://${POD_IP}:8080` (`http://[${POD_IP}]:8080` on IPv6-only clusters).

Every pod of a cluster must use the same `auth.secret_key`, because any pod may verify a cookie that another pod signed. The chart therefore always mounts `secret-key`; with `existingSecret` it must be in `existingSecretKeys`.

## Security settings

The pod matches the systemd unit and the in-process sandbox ([SECURITY.md](SECURITY.md#in-process-sandbox)):

| Setting | Value | Matches |
|---|---|---|
| `runAsNonRoot`, `runAsUser`/`runAsGroup`/`fsGroup` | `true`, 65532 | the image's `nonroot` user |
| `readOnlyRootFilesystem` | `true`; `/tmp` and `/var/lib/plenum` are volumes | `ProtectSystem=strict`, Landlock read-write paths |
| `allowPrivilegeEscalation` | `false` (no_new_privs) | `NoNewPrivileges=yes` |
| `capabilities.drop` | `ALL` | `CapabilityBoundingSet=` |
| `seccompProfile` | `Localhost`, `profiles/plenum.json` | `SystemCallFilter=` |
| `appArmorProfile` | `Localhost`, `plenum` | `deploy/apparmor/` |
| `automountServiceAccountToken` | `false` | Plenum never calls the Kubernetes API |

**The seccomp profile** is an allow-list generated by [`generate.py`](../deploy/kubernetes/seccomp/generate.py) from exactly the unit's filter (it reads the unit's `SystemCallFilter=` lines): `@system-service` and `@sandbox`, minus `@privileged @resources @mount @debug @module @raw-io @reboot @swap @obsolete @clock @cpu-emulation`, minus everything Plenum's own filter denies. Two differences are deliberate:

* `execve` is allowed, because the container runtime applies the profile before it starts `/usr/local/bin/plenum`. Plenum's own filter blocks `execve` and `execveat` as soon as it is running.
* `capset` is allowed so the sandbox can drop leftover capabilities (the unit allows it only in its port-443 set-up, as a commented-out line).

`clone3` and `io_uring_setup` return `ENOSYS`, like Plenum's own filter, and everything else returns `EPERM`, like `SystemCallErrorNumber=EPERM`. Only native x86-64 and arm64 system calls are allowed (`SystemCallArchitectures=native`). The Go tests in `internal/harden` check that the profile allows what the sandbox and the Go runtime need and nothing on the sandbox's deny-list, that it is exactly the unit's filter minus the deny-list, and that it allows every syscall recorded in `observed-syscalls.json` by an end-to-end trace on amd64 and arm64; CI regenerates the profile to catch drift and repeats the trace with the profile enforced. How to repeat the trace: [SECURITY.md](SECURITY.md#verifying-the-syscall-filters). The expansion of the systemd groups is a committed snapshot (`deploy/kubernetes/seccomp/systemd-syscall-groups.json`), so the result does not depend on the systemd version of the machine that runs the check. Regenerate the profile with `make seccomp-profile` after changing the unit's filter or `internal/harden/syscalls_*.go`; refresh the snapshot with `generate.py --refresh-groups` when moving to a newer systemd, and review the diff.

**The AppArmor profile** is the host profile adapted to containers: it adds the Kubernetes volume paths and signals from the container runtime, and drops the systemd notify socket and local database sockets.

The pod-level and container-level `seccompProfile` are both set. The chart uses the `appArmorProfile` field on Kubernetes 1.30 and later, and the `container.apparmor.security.beta.kubernetes.io/plenum` annotation on older clusters (`apparmor.mode`).

## Networking

* **Ingress:** Server-Sent Events and WebSocket streams stay open for a long time. The chart's ingress (with `ingress.nginxStreaming: true`, the default) sets ingress-nginx to `proxy-buffering: off`, `proxy-read-timeout`/`proxy-send-timeout: 3600` and HTTP/1.1. For other controllers, configure the same: no response buffering and read timeouts of at least an hour.
* **Client addresses:** set `trustedProxies` (`server.trusted_proxies`) to the ingress controller's pod CIDR. Otherwise every participant appears to come from the controller, and they all share one per-IP rate limit.
* **NetworkPolicy** (on by default): ingress on port 8080 only from the ingress controller's namespace, from Prometheus' namespace and from other Plenum pods; egress only to DNS, other Plenum pods, and the database, bus, SMTP, identity provider and AI targets you list as CIDRs or pod selectors under `networkPolicy.egress`. A NetworkPolicy has no effect unless your CNI enforces it.
* **Probes:** `startupProbe` and `livenessProbe` use `/healthz`, `readinessProbe` uses `/readyz` (in cluster mode it also requires a connected bus and database).
* **Shutdown:** `terminationGracePeriodSeconds` = `shutdownTimeoutSeconds` + `preStopSleepSeconds` + 10. The `preStop` sleep (Kubernetes 1.30 and later) lets the endpoint disappear from the Service before Plenum stops.

## Verify

```bash
# Pods are running with the profiles.
kubectl -n plenum get pods -o jsonpath='{range .items[*]}{.metadata.name}{"\t"}{.spec.securityContext.seccompProfile}{"\t"}{.spec.containers[0].securityContext.appArmorProfile}{"\n"}{end}'

# The in-process sandbox started (landlock, seccomp, no_new_privs).
kubectl -n plenum logs deploy/plenum | grep '"msg":"sandbox"'

# The helm test calls /readyz through the Service.
helm test plenum -n plenum
```

On a node, `grep Seccomp /proc/<plenum pid>/status` shows `Seccomp: 2` and `Seccomp_filters: 2` (the runtime's profile and Plenum's own filter), and `cat /proc/<pid>/attr/current` shows `plenum (enforce)`.

## Troubleshooting

| Symptom | Cause |
|---|---|
| `CreateContainerError` … `seccomp profile not found` | The seccomp profile is not installed on that node. |
| Pod `Blocked` or `cannot enforce AppArmor` | The AppArmor profile is not loaded on that node, or the node has no AppArmor (`apparmor.enabled=false`). |
| `harden: landlock required but failed` | The kernel is older than 5.13 or Landlock is disabled; use `hardening.landlock: best_effort`. |
| `operation not permitted` in the log | A system call blocked by the seccomp profile. Check the node's audit log, and open an issue with the call. |
| Pods not ready in cluster mode | `/readyz` waits for the bus and the database; check the NetworkPolicy egress rules. |
| Everybody signed out after `helm upgrade` | `helm template`-based tools cannot read the generated `secret-key`; set `secrets.secretKey` or `existingSecret`. |
