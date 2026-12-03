#!/bin/sh
# Validate the Helm chart and the plain Kubernetes manifests.
#
#   HELM=helm KUBECONFORM=kubeconform KUSTOMIZE=kustomize PLENUM=bin/plenum scripts/k8s-validate.sh
#
# Runs: the seccomp generator drift check, helm lint, helm template for
# single-node, 3-replica and autoscaling values (and an old cluster
# version), the chart's expected rendering failures, kubeconform -strict
# on every rendered manifest and kustomize build, and - when PLENUM points
# at a built binary - `plenum config check` on every rendered plenum.yaml.
set -eu
cd "$(dirname "$0")/.."

HELM=${HELM:-helm}
KUBECONFORM=${KUBECONFORM:-kubeconform}
KUSTOMIZE=${KUSTOMIZE:-kustomize}
KUBE_VERSION=${KUBE_VERSION:-1.31.0}
CHART=deploy/helm/plenum
K8S=deploy/kubernetes
OUT=$(mktemp -d)
trap 'rm -rf "$OUT"' EXIT

# CRDs (Prometheus Operator, security-profiles-operator) have no schema in
# kubeconform's default location; everything else is validated strictly.
CRDS=ServiceMonitor,SeccompProfile,AppArmorProfile
conform() {
	"$KUBECONFORM" -strict -summary -kubernetes-version "$1" -skip "$CRDS" "$2"
}

step() { printf '\n== %s\n' "$*"; }

step "seccomp profile is up to date with the systemd unit and the sandbox"
# Uses the committed systemd group snapshot, so the result does not depend
# on this machine's systemd version.
python3 -I $K8S/seccomp/generate.py --check

step "helm lint"
"$HELM" lint --strict $CHART
for v in $CHART/ci/*-values.yaml; do
	"$HELM" lint --strict $CHART -f "$v"
done

step "helm template + kubeconform"
for v in $CHART/ci/*-values.yaml; do
	name=$(basename "$v" -values.yaml)
	"$HELM" template plenum $CHART -n plenum -f "$v" --kube-version "$KUBE_VERSION" >"$OUT/$name.yaml"
	conform "$KUBE_VERSION" "$OUT/$name.yaml"
done
# Autoscaling with MariaDB, NATS and an existing Secret.
"$HELM" template plenum $CHART -n plenum --kube-version "$KUBE_VERSION" \
	--set autoscaling.enabled=true --set database.driver=mariadb \
	--set secrets.existingSecret=plenum-secrets \
	--set 'secrets.existingSecretKeys={secret-key,database-dsn,bus-password}' \
	--set cluster.bus.kind=nats --set cluster.bus.url=nats://nats:4222 \
	--set securityProfilesOperator.enabled=true >"$OUT/hpa.yaml"
conform "$KUBE_VERSION" "$OUT/hpa.yaml"
grep -q 'kind: HorizontalPodAutoscaler' "$OUT/hpa.yaml"
# Kubernetes 1.28: AppArmor through the beta annotation, no preStop sleep.
"$HELM" template plenum $CHART -n plenum -f $CHART/ci/single-values.yaml --kube-version 1.28.0 >"$OUT/old.yaml"
conform 1.28.0 "$OUT/old.yaml"
grep -q 'container.apparmor.security.beta.kubernetes.io/plenum: localhost/plenum' "$OUT/old.yaml"
if grep -q 'appArmorProfile:' "$OUT/old.yaml"; then echo "appArmorProfile field rendered for 1.28" >&2; exit 1; fi

step "security settings in the rendered Deployment"
for f in "$OUT/single.yaml" "$OUT/cluster.yaml"; do
	for want in 'runAsNonRoot: true' 'runAsUser: 65532' 'readOnlyRootFilesystem: true' \
		'allowPrivilegeEscalation: false' '- ALL' 'localhostProfile: profiles/plenum.json' \
		'localhostProfile: plenum' 'automountServiceAccountToken: false'; do
		grep -q -- "$want" "$f" || { echo "$f: missing '$want'" >&2; exit 1; }
	done
done
grep -q 'enabled: true' "$OUT/cluster.yaml"
grep -q 'advertise_url: http://${POD_IP}:8080' "$OUT/cluster.yaml"
# No secret value may reach a ConfigMap.
for s in ci-only-secret-key ci-redis-password ci-oidc-secret ci-smtp-password ci-metrics-token 'postgres://plenum:ci@'; do
	if "$HELM" template plenum $CHART -f $CHART/ci/cluster-values.yaml --show-only templates/configmap.yaml | grep -q -- "$s"; then
		echo "secret $s rendered into the ConfigMap" >&2
		exit 1
	fi
done

step "expected rendering failures"
expect_fail() {
	msg=$1
	shift
	if "$HELM" template plenum $CHART "$@" >"$OUT/fail.txt" 2>&1; then
		echo "rendering succeeded but should fail ($msg): $*" >&2
		exit 1
	fi
	grep -q -- "$msg" "$OUT/fail.txt" || { echo "expected '$msg', got:" >&2; cat "$OUT/fail.txt" >&2; exit 1; }
	echo "ok: $msg"
}
expect_fail "needs a shared database" --set replicaCount=3
expect_fail "needs a Redis or NATS bus" --set replicaCount=3 --set database.driver=postgres --set secrets.databaseDsn=postgres://x
expect_fail "does not match cluster.bus.kind" --set replicaCount=2 --set database.driver=postgres --set secrets.databaseDsn=postgres://x --set cluster.bus.url=nats://n:4222
expect_fail "no DSN is configured" --set database.driver=postgres
expect_fail "would be written to the ConfigMap" --set config.database.dsn=postgres://u:p@h/db
expect_fail "must be one of the following" --set secrets.existingSecret=s --set 'secrets.existingSecretKeys={bogus}'
expect_fail "shared by every pod" --set autoscaling.enabled=true --set database.driver=postgres \
	--set secrets.existingSecret=s --set 'secrets.existingSecretKeys={database-dsn}' --set cluster.bus.url=redis://r:6379
expect_fail "allowPrivilegeEscalation" --set securityContext.allowPrivilegeEscalation=true

step "kustomize + kubeconform"
"$KUSTOMIZE" build $K8S/base >"$OUT/base.yaml"
conform "$KUBE_VERSION" "$OUT/base.yaml"
"$KUSTOMIZE" build $K8S/overlays/cluster-postgres-redis >"$OUT/overlay.yaml"
conform "$KUBE_VERSION" "$OUT/overlay.yaml"
grep -q 'replicas: 3' "$OUT/overlay.yaml"
if grep -q 'kind: PersistentVolumeClaim' "$OUT/overlay.yaml"; then echo "overlay still has the SQLite PVC" >&2; exit 1; fi
conform "$KUBE_VERSION" $K8S/node-profiles/daemonset.yaml
conform "$KUBE_VERSION" $K8S/node-profiles/security-profiles-operator.yaml

step "load test Job and the 50k values"
conform "$KUBE_VERSION" $K8S/loadtest/job.yaml
"$HELM" template plenum $CHART -n plenum -f $CHART/ci/cluster-values.yaml -f $K8S/loadtest/values-50k.yaml \
	--kube-version "$KUBE_VERSION" >"$OUT/loadtest.yaml"
conform "$KUBE_VERSION" "$OUT/loadtest.yaml"
grep -q 'max_participants: 60000' "$OUT/loadtest.yaml"
grep -q 'replicas: 5' "$OUT/loadtest.yaml"

if [ -n "${PLENUM:-}" ]; then
	step "plenum config check on the rendered configurations"
	mkdir -p "$OUT/secrets" "$OUT/data"
	for k in secret-key database-dsn bus-password redis-password oidc-client-secret smtp-password metrics-token bootstrap-admin-password; do
		echo "ci-only-placeholder-value-0123456789abcdefghijklmnop" >"$OUT/secrets/$k"
	done
	echo "postgres://plenum:ci@localhost:5432/plenum?sslmode=disable" >"$OUT/secrets/database-dsn"
	# Extract the plenum.yaml block from a rendered ConfigMap.
	extract() {
		awk '/^  plenum.yaml: \|/{on=1; next} on && /^    /{sub(/^    /, ""); print; next} on{exit}' "$1" |
			sed -e "s#/etc/plenum/secrets/#$OUT/secrets/#g" -e "s#/var/lib/plenum#$OUT/data#g"
	}
	# Binaries built before the v0.6 cluster keys (cluster.*, and
	# rate_limit.shared for the shared rate limits) existed cannot read
	# cluster mode configurations: skip those instead of failing.
	printf 'cluster:\n  enabled: false\nrate_limit:\n  shared: false\n' >"$OUT/probe.yaml"
	has_cluster=yes
	"$PLENUM" config check -config "$OUT/probe.yaml" >/dev/null 2>&1 || has_cluster=no
	check() {
		if [ $has_cluster = no ] && grep -q '^cluster:' "$1"; then
			echo "skipped (this plenum binary has no cluster.* or rate_limit.shared keys yet)"
			return 0
		fi
		POD_NAME=plenum-0 POD_IP=10.0.0.7 "$PLENUM" config check -config "$1"
	}
	for v in $CHART/ci/*-values.yaml; do
		name=$(basename "$v" -values.yaml)
		"$HELM" template plenum $CHART -f "$v" --show-only templates/configmap.yaml >"$OUT/cm-$name.yaml"
		extract "$OUT/cm-$name.yaml" >"$OUT/plenum-$name.yaml"
		printf 'chart %-10s ' "$name"
		check "$OUT/plenum-$name.yaml"
	done
	"$HELM" template plenum $CHART -f $CHART/ci/cluster-values.yaml -f $K8S/loadtest/values-50k.yaml \
		--show-only templates/configmap.yaml >"$OUT/cm-loadtest.yaml"
	extract "$OUT/cm-loadtest.yaml" >"$OUT/plenum-loadtest.yaml"
	printf 'chart %-10s ' loadtest-50k
	check "$OUT/plenum-loadtest.yaml"
	for f in $K8S/base/plenum.yaml $K8S/overlays/cluster-postgres-redis/plenum.yaml; do
		sed -e "s#/etc/plenum/secrets/#$OUT/secrets/#g" -e "s#/var/lib/plenum#$OUT/data#g" "$f" >"$OUT/k.yaml"
		printf '%-58s ' "$f"
		check "$OUT/k.yaml"
	done
fi

echo
echo "Kubernetes manifests OK"
