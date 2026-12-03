{{/* Chart name. */}}
{{- define "plenum.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/* Fully qualified name, used as the resource name prefix. */}}
{{- define "plenum.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{- define "plenum.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "plenum.selectorLabels" -}}
app.kubernetes.io/name: {{ include "plenum.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "plenum.labels" -}}
helm.sh/chart: {{ include "plenum.chart" . }}
{{ include "plenum.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/part-of: plenum
{{- end }}

{{/* Label that lets other pods (e.g. the helm test) through the NetworkPolicy. */}}
{{- define "plenum.clientLabel" -}}
{{ include "plenum.fullname" . }}-client
{{- end }}

{{- define "plenum.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "plenum.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{- define "plenum.image" -}}
{{- if .Values.image.digest -}}
{{ .Values.image.repository }}@{{ .Values.image.digest }}
{{- else -}}
{{ .Values.image.repository }}:{{ .Values.image.tag | default .Chart.AppVersion }}
{{- end -}}
{{- end }}

{{- define "plenum.secretName" -}}
{{- default (include "plenum.fullname" .) .Values.secrets.existingSecret }}
{{- end }}

{{/* "true" when cluster mode is on. */}}
{{- define "plenum.clusterMode" -}}
{{- if or .Values.cluster.enabled (gt (int .Values.replicaCount) 1) .Values.autoscaling.enabled -}}
true
{{- end -}}
{{- end }}

{{/* Normalised database driver. */}}
{{- define "plenum.dbDriver" -}}
{{- $d := lower .Values.database.driver -}}
{{- if eq $d "mariadb" }}mysql{{ else if or (eq $d "postgresql") (eq $d "pgx") }}postgres{{ else }}{{ $d }}{{ end -}}
{{- end }}

{{/*
Secret files: key in the Secret -> Plenum *_file configuration key. The
values key is used when the chart creates the Secret.
*/}}
{{- define "plenum.secretFiles" -}}
secret-key: {path: auth.secret_key_file, value: secretKey}
database-dsn: {path: database.dsn_file, value: databaseDsn}
bus-password: {path: cluster.bus.password_file, value: busPassword}
redis-password: {path: rate_limit.redis.password_file, value: redisPassword}
oidc-client-secret: {path: auth.oidc.client_secret_file, value: oidcClientSecret}
smtp-password: {path: mail.password_file, value: smtpPassword}
metrics-token: {path: metrics.token_file, value: metricsToken}
bootstrap-admin-password: {path: auth.bootstrap_admin.password_file, value: bootstrapAdminPassword}
{{- end }}

{{/* JSON list of the secret keys that exist (and are mounted). */}}
{{- define "plenum.secretKeys" -}}
{{- $files := include "plenum.secretFiles" . | fromYaml -}}
{{- $keys := list -}}
{{- if .Values.secrets.existingSecret -}}
{{- range .Values.secrets.existingSecretKeys -}}
{{- if not (hasKey $files .) -}}
{{- fail (printf "secrets.existingSecretKeys: unknown key %q (known: %s)" . (keys $files | sortAlpha | join ", ")) -}}
{{- end -}}
{{- $keys = append $keys . -}}
{{- end -}}
{{- else -}}
{{- $keys = append $keys "secret-key" -}}
{{- range $k, $f := $files -}}
{{- if and (ne $k "secret-key") (index $.Values.secrets $f.value) -}}
{{- $keys = append $keys $k -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- $keys | uniq | sortAlpha | toJson -}}
{{- end }}

{{/* Set a dotted path ("a.b.c") in a dict to a value. */}}
{{- define "plenum.setPath" -}}
{{- $cur := .dict -}}
{{- $parts := splitList "." .path -}}
{{- $last := last $parts -}}
{{- range initial $parts -}}
{{- if not (hasKey $cur .) -}}
{{- $_ := set $cur . dict -}}
{{- end -}}
{{- $cur = index $cur . -}}
{{- end -}}
{{- $_ := set $cur $last .value -}}
{{- end }}

{{/* Read a dotted path from a dict; empty when absent. */}}
{{- define "plenum.getPath" -}}
{{- $cur := .dict -}}
{{- $ok := true -}}
{{- range splitList "." .path -}}
{{- if and $ok (kindIs "map" $cur) (hasKey $cur .) -}}
{{- $cur = index $cur . -}}
{{- else -}}
{{- $ok = false -}}
{{- end -}}
{{- end -}}
{{- if and $ok (not (kindIs "map" $cur)) -}}{{ $cur }}{{- end -}}
{{- end }}

{{/* Validate values; fails rendering with a clear message. */}}
{{- define "plenum.validate" -}}
{{- $keys := include "plenum.secretKeys" . | fromJsonArray -}}
{{- $driver := include "plenum.dbDriver" . -}}
{{- if not (has $driver (list "sqlite" "postgres" "mysql")) -}}
{{- fail (printf "database.driver %q: use sqlite, postgres or mysql (MariaDB)" .Values.database.driver) -}}
{{- end -}}
{{- if and (ne $driver "sqlite") (not (has "database-dsn" $keys)) -}}
{{- fail (printf "database.driver is %s but no DSN is configured: set secrets.databaseDsn, or add database-dsn to secrets.existingSecretKeys" $driver) -}}
{{- end -}}
{{- if include "plenum.clusterMode" . -}}
{{- if eq $driver "sqlite" -}}
{{- fail "Cluster mode (replicaCount > 1, autoscaling.enabled or cluster.enabled) needs a shared database: set database.driver to postgres or mysql and secrets.databaseDsn (SQLite cannot be shared between pods)" -}}
{{- end -}}
{{- if not (has .Values.cluster.bus.kind (list "redis" "nats")) -}}
{{- fail (printf "cluster.bus.kind %q: use redis or nats" .Values.cluster.bus.kind) -}}
{{- end -}}
{{- if not .Values.cluster.bus.url -}}
{{- fail "Cluster mode needs a Redis or NATS bus: set cluster.bus.kind and cluster.bus.url (e.g. redis://plenum-redis:6379/0 or nats://nats:4222)" -}}
{{- end -}}
{{- $u := .Values.cluster.bus.url -}}
{{- if and (eq .Values.cluster.bus.kind "redis") (not (or (hasPrefix "redis://" $u) (hasPrefix "rediss://" $u))) -}}
{{- fail (printf "cluster.bus.url %q does not match cluster.bus.kind redis (redis:// or rediss://)" $u) -}}
{{- end -}}
{{- if and (eq .Values.cluster.bus.kind "nats") (not (or (hasPrefix "nats://" $u) (hasPrefix "tls://" $u))) -}}
{{- fail (printf "cluster.bus.url %q does not match cluster.bus.kind nats (nats:// or tls://)" $u) -}}
{{- end -}}
{{- if not (has "secret-key" $keys) -}}
{{- fail "Cluster mode needs one auth secret key shared by every pod: add secret-key to secrets.existingSecretKeys" -}}
{{- end -}}
{{- end -}}
{{- if and .Values.rateLimit.shared (not .Values.rateLimit.redis.url) (ne .Values.cluster.bus.kind "redis") -}}
{{- fail "rateLimit.shared needs Redis: set rateLimit.redis.url, or use a Redis cluster.bus" -}}
{{- end -}}
{{- if and .Values.rateLimit.shared (not .Values.rateLimit.redis.url) (not .Values.cluster.bus.url) -}}
{{- fail "rateLimit.shared needs Redis: set rateLimit.redis.url or cluster.bus.url" -}}
{{- end -}}
{{- if and .Values.autoscaling.enabled (lt (int .Values.autoscaling.maxReplicas) (int .Values.autoscaling.minReplicas)) -}}
{{- fail "autoscaling.maxReplicas must be >= autoscaling.minReplicas" -}}
{{- end -}}
{{- if not (has .Values.seccomp.type (list "Localhost" "RuntimeDefault")) -}}
{{- fail "seccomp.type: use Localhost or RuntimeDefault (Unconfined is not supported by this chart)" -}}
{{- end -}}
{{- $secretPaths := list "database.dsn" "auth.secret_key" "auth.bootstrap_admin.password" "auth.oidc.client_secret" "metrics.token" "mail.password" "cluster.bus.password" "rate_limit.redis.password" -}}
{{- range $secretPaths -}}
{{- $v := include "plenum.getPath" (dict "dict" $.Values.config "path" .) -}}
{{- if and $v (not (hasPrefix "${" $v)) -}}
{{- fail (printf "config.%s is a secret and would be written to the ConfigMap: use the secrets.* values or secrets.existingSecret instead" .) -}}
{{- end -}}
{{- end -}}
{{- end }}

{{/* The generated Plenum configuration (YAML), before user overrides. */}}
{{- define "plenum.baseConfig" -}}
{{- $driver := include "plenum.dbDriver" . -}}
{{- $cfg := dict -}}
{{- $_ := set $cfg "server" (dict
      "listen" ":8080"
      "public_url" .Values.publicURL
      "shutdown_timeout" (printf "%ds" (int .Values.shutdownTimeoutSeconds))
      "hsts" (hasPrefix "https://" .Values.publicURL)) -}}
{{- if .Values.trustedProxies -}}
{{- $_ := set $cfg.server "trusted_proxies" .Values.trustedProxies -}}
{{- end -}}
{{- $db := dict "driver" $driver "max_open_conns" (int .Values.database.maxOpenConns) "max_idle_conns" (int .Values.database.maxIdleConns) -}}
{{- if eq $driver "sqlite" -}}
{{- $_ := set $db "dsn" .Values.database.sqliteDSN -}}
{{- end -}}
{{- $_ := set $cfg "database" $db -}}
{{- $_ := set $cfg "auth" (dict "cookie_secure" (hasPrefix "https://" .Values.publicURL)) -}}
{{- $_ := set $cfg "hardening" (dict
      "landlock" .Values.hardening.landlock
      "seccomp" .Values.hardening.seccomp
      "no_new_privs" true
      "drop_capabilities" true
      "data_dir" "/var/lib/plenum") -}}
{{- $_ := set $cfg "logging" (dict "format" "json") -}}
{{- $_ := set $cfg "metrics" (dict "enabled" .Values.metrics.enabled) -}}
{{- if include "plenum.clusterMode" . -}}
{{- $bus := dict "kind" .Values.cluster.bus.kind "url" .Values.cluster.bus.url -}}
{{- with .Values.cluster.bus.username }}{{ $_ := set $bus "username" . }}{{ end -}}
{{- with .Values.cluster.bus.caFile }}{{ $_ := set $bus "ca_file" . }}{{ end -}}
{{- $cl := dict "enabled" true "node_id" "${POD_NAME}" "advertise_url" .Values.cluster.advertiseURL "lease_ttl" .Values.cluster.leaseTTL "bus" $bus -}}
{{- with .Values.cluster.caFile }}{{ $_ := set $cl "ca_file" . }}{{ end -}}
{{- $_ := set $cfg "cluster" $cl -}}
{{- end -}}
{{- $rl := dict -}}
{{- if .Values.rateLimit.shared -}}
{{- $_ := set $rl "shared" true -}}
{{- end -}}
{{- if .Values.rateLimit.redis.url -}}
{{- $r := dict "url" .Values.rateLimit.redis.url -}}
{{- with .Values.rateLimit.redis.username }}{{ $_ := set $r "username" . }}{{ end -}}
{{- with .Values.rateLimit.redis.caFile }}{{ $_ := set $r "ca_file" . }}{{ end -}}
{{- $_ := set $rl "redis" $r -}}
{{- end -}}
{{- if $rl -}}
{{- $_ := set $cfg "rate_limit" $rl -}}
{{- end -}}
{{- $files := include "plenum.secretFiles" . | fromYaml -}}
{{- range include "plenum.secretKeys" . | fromJsonArray -}}
{{- $f := index $files . -}}
{{- include "plenum.setPath" (dict "dict" $cfg "path" $f.path "value" (printf "/etc/plenum/secrets/%s" .)) -}}
{{- end -}}
{{- $cfg | toYaml -}}
{{- end }}

{{/* The final configuration: generated base, overridden by .Values.config. */}}
{{- define "plenum.config" -}}
{{- $base := include "plenum.baseConfig" . | fromYaml -}}
{{- $user := deepCopy (.Values.config | default dict) -}}
{{- mustMergeOverwrite $base $user | toYaml -}}
{{- end }}

{{/* AppArmor: whether to use the securityContext field and/or the annotation. */}}
{{- define "plenum.apparmorField" -}}
{{- if .Values.apparmor.enabled -}}
{{- $m := .Values.apparmor.mode -}}
{{- if or (eq $m "field") (eq $m "both") (and (eq $m "auto") (semverCompare ">=1.30-0" .Capabilities.KubeVersion.Version)) -}}
true
{{- end -}}
{{- end -}}
{{- end }}

{{- define "plenum.apparmorAnnotation" -}}
{{- if .Values.apparmor.enabled -}}
{{- $m := .Values.apparmor.mode -}}
{{- if or (eq $m "annotation") (eq $m "both") (and (eq $m "auto") (semverCompare "<1.30-0" .Capabilities.KubeVersion.Version)) -}}
true
{{- end -}}
{{- end -}}
{{- end }}

{{- define "plenum.apparmorAnnotationValue" -}}
{{- if eq .Values.apparmor.type "Localhost" -}}
localhost/{{ .Values.apparmor.localhostProfile }}
{{- else if eq .Values.apparmor.type "RuntimeDefault" -}}
runtime/default
{{- else -}}
unconfined
{{- end -}}
{{- end }}

{{- define "plenum.seccompProfile" -}}
type: {{ .Values.seccomp.type }}
{{- if eq .Values.seccomp.type "Localhost" }}
localhostProfile: {{ .Values.seccomp.localhostProfile }}
{{- end }}
{{- end }}

{{- define "plenum.terminationGrace" -}}
{{- add (int .Values.shutdownTimeoutSeconds) (int .Values.preStopSleepSeconds) 10 -}}
{{- end }}
