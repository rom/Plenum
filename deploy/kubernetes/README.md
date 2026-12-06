# Kubernetes manifests

Plain manifests for Plenum, for people who do not use Helm (the chart is in [`../helm/plenum`](../helm/plenum)). The full guide is [docs/KUBERNETES.md](../../docs/KUBERNETES.md).

| Path | Contents |
|---|---|
| `base/` | kustomize base: one pod, SQLite on a PersistentVolumeClaim, NetworkPolicy, hardened security context |
| `overlays/cluster-postgres-redis/` | three pods with PostgreSQL and Redis (cluster mode), PodDisruptionBudget, ingress-nginx Ingress |
| `seccomp/plenum.json` | seccomp allow-list matching the systemd unit and the in-process sandbox |
| `seccomp/generate.py` | regenerates `plenum.json` (and its copies) from the systemd unit's `SystemCallFilter=` lines, the committed systemd group snapshot `systemd-syscall-groups.json` and the sandbox deny-list (`--refresh-groups` re-reads `systemd-analyze`; `--check` also fails when a syscall in `observed-syscalls.json` is not allowed) |
| `seccomp/observed-syscalls.json` | the syscalls Plenum was seen to make on amd64 and arm64, recorded by `scripts/seccomp-verify.py --record` ([SECURITY.md](../../docs/SECURITY.md#verifying-the-syscall-filters)) |
| `apparmor/plenum` | AppArmor profile for the container |
| `node-profiles/daemonset.yaml` | example DaemonSet that installs both profiles on every node |
| `node-profiles/security-profiles-operator.yaml` | the same profiles as security-profiles-operator objects (generated) |

## Install the node profiles

Plenum's pods request `seccompProfile: {type: Localhost, localhostProfile: profiles/plenum.json}` and `appArmorProfile: {type: Localhost, localhostProfile: plenum}`. Install both on every node first.

**By hand or with configuration management** (recommended, part of the node image):

```bash
sudo install -D -m 0644 seccomp/plenum.json /var/lib/kubelet/seccomp/profiles/plenum.json
sudo install -m 0644 apparmor/plenum /etc/apparmor.d/plenum
sudo apparmor_parser -r -W /etc/apparmor.d/plenum
```

**With the example DaemonSet** (privileged, in its own namespace; remove it once the profiles are in your node image):

```bash
kubectl create namespace plenum-node-setup
kubectl label namespace plenum-node-setup pod-security.kubernetes.io/enforce=privileged
kubectl -n plenum-node-setup create configmap plenum-node-profiles \
  --from-file=seccomp/plenum.json --from-file=apparmor/plenum
kubectl apply -f node-profiles/daemonset.yaml
kubectl -n plenum-node-setup logs ds/plenum-node-profiles -c install
```

It skips AppArmor on nodes without it. After changing a profile, recreate the ConfigMap and bump the `profiles-revision` annotation.

**With the [security-profiles-operator](https://github.com/kubernetes-sigs/security-profiles-operator):**

```bash
kubectl apply -n plenum -f node-profiles/security-profiles-operator.yaml
```

Then change the pod's seccomp `localhostProfile` to `operator/plenum/plenum.json` (`operator/<namespace>/<name>.json`). Check the AppArmorProfile API version against your operator release.

## Deploy

```bash
kubectl create namespace plenum
kubectl -n plenum create secret generic plenum \
  --from-literal=secret-key="$(head -c 48 /dev/urandom | base64 | tr -d '\n')"
kubectl apply -n plenum -k base
```

For three pods, also put `database-dsn` and `bus-password` in the Secret (see `overlays/cluster-postgres-redis/kustomization.yaml`) and apply the overlay instead. Edit `plenum.yaml` in your copy of the base or overlay: at least `server.public_url`, `server.trusted_proxies`, and for the overlay `cluster.bus.url`. Use your own image in `kustomization.yaml` (`images:`), built with `make docker`.

On Kubernetes older than 1.30, remove `appArmorProfile` and `lifecycle.preStop.sleep` from `base/deployment.yaml` and use the annotation shown in its comment.

## Verify

```bash
kubectl -n plenum rollout status deploy/plenum
kubectl -n plenum logs deploy/plenum | grep '"msg":"sandbox"'   # landlock, seccomp, no_new_privs: true
kubectl -n plenum port-forward svc/plenum 8080:8080 &
curl -fsS localhost:8080/readyz
```

On a node, for the Plenum process: `grep Seccomp /proc/<pid>/status` shows `Seccomp: 2` and `Seccomp_filters: 2` (the node profile and Plenum's own filter), and `cat /proc/<pid>/attr/current` shows `plenum (enforce)`.

## Validate the manifests

```bash
make k8s    # needs helm, kubeconform and kustomize in PATH
```

This lints and renders the chart, runs `kubeconform -strict` on the chart output and on `kustomize build` of the base and overlay, and checks every rendered `plenum.yaml` with `plenum config check`.
