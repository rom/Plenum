# Plenum Security Architecture and Operator Guide

Plenum is meant for public-sector, school and regulated-enterprise
deployments (REQUIREMENTS **BU-1**, **SE-1 … SE-11**, **LT-1**). This document
explains how each protective layer is built, how to configure it, and what it
does **not** protect against. It describes the code as it is now. Items that
are not implemented point to [ROADMAP.md](ROADMAP.md). The threat analysis is in
[THREATMODEL.md](THREATMODEL.md) and the component design is in
[ARCHITECTURE.md](ARCHITECTURE.md).

## Contents

1. [Security principles](#1-security-principles)
2. [Defence in depth: the OS layers](#2-defence-in-depth-the-os-layers)
   1. [In-process hardening (`internal/hardening`)](#21-in-process-hardening-internalhardening)
   2. [systemd unit](#22-systemd-unit)
   3. [AppArmor](#23-apparmor)
   4. [SELinux](#24-selinux)
   5. [Container seccomp allow-list](#25-container-seccomp-allow-list)
   6. [Docker and Kubernetes](#26-docker-and-kubernetes)
   7. [nginx reverse proxy](#27-nginx-reverse-proxy)
   8. [Known interactions between layers](#28-known-interactions-between-layers)
3. [Application security](#3-application-security)
   1. [Authentication](#31-authentication)
   2. [Login sessions](#32-login-sessions)
   3. [CSRF](#33-csrf)
   4. [Multi-factor authentication](#34-multi-factor-authentication-totp)
   5. [OIDC single sign-on](#35-oidc-single-sign-on)
   6. [RBAC](#36-rbac)
   7. [IDOR protection](#37-idor-protection)
   8. [Input validation](#38-input-validation)
   9. [Uploads](#39-uploads)
   10. [Imports (YAML/JSON decks, PPTX)](#310-imports-yamljson-decks-pptx)
   11. [Exports](#311-exports)
   12. [HTTP security headers](#312-http-security-headers)
   13. [Trusted proxies and client IPs](#313-trusted-proxies-and-client-ips)
   14. [Audience anti-abuse (no-login voting)](#314-audience-anti-abuse-no-login-voting)
   15. [Audit trail](#315-audit-trail)
   16. [Secrets handling](#316-secrets-handling)
   17. [Monitoring endpoints](#317-monitoring-endpoints)
4. [Privacy and GDPR](#4-privacy-and-gdpr)
5. [Production checklist](#5-production-checklist)
6. [Security testing and `make security`](#6-security-testing-and-make-security)
7. [Reporting a vulnerability](#7-reporting-a-vulnerability)

---

## 1. Security principles

| Principle | How Plenum applies it |
|---|---|
| Secure defaults | `config.Default()` turns on hardening, MFA for `admin`, the profanity filter, audit with a hash chain and 180-day result retention. Unknown YAML keys are errors (`KnownFields(true)`). |
| Least privilege | Plenum is a single static binary (`CGO_ENABLED=0`) and needs no capabilities. It runs as a dedicated user and never executes other programs. seccomp blocks `execve`. |
| Defence in depth | The same goal is enforced several times: in-process Landlock and seccomp, plus systemd, plus AppArmor or SELinux, plus the container runtime. |
| Fail closed | The rate limiter refuses new keys when its table is full. `strict: true` refuses to start if a sandbox layer fails. CSRF and permission checks run before every handler. |
| Data minimisation | Participants are identified only by a random token, whose hash is stored. No participant IP, user agent or e-mail is stored. Retention jobs delete old data. |
| Honest trade-offs | Voting needs no login (**DP-7**), so ballot stuffing can be made expensive but not impossible. See [§3.14](#314-audience-anti-abuse-no-login-voting). |

---

## 2. Defence in depth: the OS layers

```mermaid
flowchart TB
  subgraph Host["Linux host"]
    subgraph MAC["AppArmor profile or SELinux domain plenum_t"]
      subgraph Unit["systemd unit / container runtime<br/>(namespaces, cgroups, seccomp allow-list, cap_drop ALL)"]
        subgraph Proc["plenum process"]
          P1["1. privilege drop (optional)"] --> P2["2. no_new_privs"] --> P3["3. capabilities cleared"] --> P4["4. Landlock (filesystem)"] --> P5["5. seccomp deny-list"]
        end
      end
    end
  end
```

### 2.1 In-process hardening (`internal/hardening`)

`cmd/plenum serve` runs the steps below in this order (`cmd/plenum/main.go: serve`):

1. It loads the config and reads every `*_file` secret (`config.Load`).
2. It opens the database, runs migrations, creates `data_dir` and `data_dir/tmp`, and sets `TMPDIR` to that directory (`hardening.PrepareTempDir`, mode `0700`).
3. It builds the server and **binds the listener** (`srv.Listen()`). Ports below 1024 can therefore be bound before privileges are dropped.
4. It calls `hardening.Apply(cfg.Hardening, paths)`.
5. It stores the resulting status, logs it as `hardening applied` and shows it in `GET /api/v1/admin/overview` → `hardening`.

`Apply` (`hardening_linux.go`) runs these steps in a fixed order. Each one can be switched off in the config:

| # | Step (status key) | Config key (default) | Implementation |
|---|---|---|---|
| 1 | `privilege_drop` | `run_as_user` / `run_as_group` (empty = skipped) | This step runs only when the process is root; otherwise it reports `skipped (not root)`. It looks up the user and group, refuses uid 0, calls `setgroups([gid])`, `setgid` and `setuid`, and then **checks that `setuid(0)` fails**. If `setuid(0)` succeeds, the drop is reversible and the server refuses to continue. |
| 2 | `no_new_privs` | `no_new_privs` (`true`) | `prctl(PR_SET_NO_NEW_PRIVS, 1)`. After this, setuid binaries and file capabilities cannot raise privileges. |
| 3 | `capabilities` | `drop_capabilities` (`true`) | `PR_CAPBSET_DROP` for every capability `0..CAP_LAST_CAP` empties the **bounding set**. Errors are ignored because this needs `CAP_SETPCAP`. `PR_CAP_AMBIENT_CLEAR_ALL` empties the **ambient set**. `capset` with all-zero permitted, effective and inheritable sets is applied to **every OS thread** through `syscall.AllThreadsSyscall`; if that returns `ENOTSUP` (cgo builds), it falls back to the current thread only. |
| 4 | `landlock` | `landlock` (`true`) | `landlock.V5.BestEffort().RestrictPaths(...)` from `go-landlock`. On older kernels it falls back to the highest ABI available, and it does nothing if Landlock is unavailable. The rules cover the **filesystem only**; there are no Landlock network rules. The ABI actually in use is reported as `abi`. |
| 5 | `seccomp` | `seccomp` (`true`) | A **deny-list** BPF filter (`go-seccomp-bpf`): the default action is allow, and the syscalls in `DeniedSyscalls` return `EPERM`. It is loaded with `FilterFlagTSync` so every thread gets it, and with `NoNewPrivs`. Names the architecture does not know are skipped (`syscallExists`). Status: `{"mode":"denylist","denied":N}`. |

**Landlock paths** (`hardening.Paths` plus `DefaultPaths()`; paths that do not exist are skipped):

| Access | Paths |
|---|---|
| Read-only files | the config file, `server.tls_cert`, `server.tls_key` |
| Read-only dirs (defaults) | `/etc/ssl`, `/etc/pki`, `/etc/ca-certificates`, `/usr/share/ca-certificates`, `/usr/local/share/ca-certificates`, `/usr/share/zoneinfo`, `/etc/localtime`, `/etc/resolv.conf`, `/etc/hosts`, `/etc/nsswitch.conf`, `/etc/host.conf`, `/etc/gai.conf`, `/etc/services`, `/etc/protocols`, `/proc/self` |
| Read-write dirs | `storage.data_dir`, `data_dir/tmp`, and the directory of the SQLite database (`hardening.SQLiteDir(dsn)`; none for in-memory) |

`*_file` secrets are read **before** the sandbox is applied, so the secret
directory does not need to be granted. Every other path, including `/home`,
`/root` and the rest of `/etc`, cannot be opened after start-up. The web UI is
embedded in the binary and needs no filesystem access.

**Seccomp deny-list** (`hardening.DeniedSyscalls`):

```
execve execveat ptrace process_vm_readv process_vm_writev mount umount2 pivot_root
chroot swapon swapoff reboot kexec_load kexec_file_load init_module finit_module
delete_module bpf perf_event_open keyctl add_key request_key unshare setns acct
settimeofday clock_settime adjtimex open_by_handle_at name_to_handle_at userfaultfd
quotactl syslog vhangup kcmp sethostname setdomainname fanotify_init setuid setgid
setreuid setregid setresuid setresgid setgroups capset personality iopl ioperm
uselib lookup_dcookie
```

After start-up, Plenum cannot execute anything, debug other processes, change
uid or gid, change capabilities, load kernel code or create namespaces. A
deny-list does not protect as strongly as an allow-list, so the stricter
allow-list is applied by the container runtime ([§2.5](#25-container-seccomp-allow-list))
or by systemd ([§2.2](#22-systemd-unit)).

**Strict mode.** With `hardening.strict: true`, a failure in **any** enabled
step makes `serve` exit with `hardening (strict mode): …`. With the default
`false`, the failure is recorded as `"failed: …"` in the status and the server
keeps running. Use strict mode in production once you have checked that every
layer works in your environment (see [§2.8](#28-known-interactions-between-layers)).

**macOS and other operating systems.** `hardening_other.go` is a no-op. Every
key reports `unsupported on <goos>` and `Apply` never returns an error, even in
strict mode. macOS is supported for development only (**TE-2**).

Example configuration (`config/plenum.production.yaml`):

```yaml
hardening:
  enabled: true
  landlock: true
  seccomp: true
  drop_capabilities: true
  no_new_privs: true
  strict: true
  # run_as_user: plenum      # only when started as root (not needed with systemd User=)
  # run_as_group: plenum
```

### 2.2 systemd unit

`deploy/systemd/plenum.service` runs the binary as `User=plenum` with
`/etc/plenum/plenum.yaml`. The important directives are:

| Area | Directives | Effect |
|---|---|---|
| Filesystem | `ProtectSystem=strict`, `ReadWritePaths=/var/lib/plenum`, `ReadOnlyPaths=/etc/plenum`, `ProtectHome=true`, `PrivateTmp=true`, `PrivateDevices=true`, `InaccessiblePaths=-/root -/home -/boot -/media -/mnt`, `UMask=0027` | The whole OS is read-only. Only the state directory is writable. |
| No exec | `NoExecPaths=/`, `ExecPaths=/usr/local/bin/plenum /usr/lib /lib /lib64` | Only the binary and libraries can be executed. |
| Managed dirs | `StateDirectory=plenum` (0750), `ConfigurationDirectory=plenum` (0750), `LogsDirectory`, `RuntimeDirectory`, `WorkingDirectory=/var/lib/plenum` | systemd creates the directories with the right owner. Plenum itself logs to stderr, which goes to journald. |
| Privileges | `NoNewPrivileges=true`, empty `CapabilityBoundingSet=` and `AmbientCapabilities=`, `SecureBits=noroot-locked`, `RestrictSUIDSGID`, `LockPersonality`, `MemoryDenyWriteExecute`, `RemoveIPC`, `PrivateUsers=true` | The process has no capabilities. For a direct bind to 80/443, uncomment the two `CAP_NET_BIND_SERVICE` lines; the recommended setup is a proxy in front of `:8080`. |
| Kernel | `ProtectKernelTunables/Modules/Logs`, `ProtectControlGroups`, `ProtectClock`, `ProtectHostname`, `ProtectProc=invisible`, `ProcSubset=pid`, `RestrictNamespaces`, `RestrictRealtime` | Hides kernel interfaces and other processes. |
| Network | `RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX`; `IPAddressAllow=` is provided as a comment | Restrict outbound traffic to the networks of your database and IdP. |
| Syscalls | `SystemCallArchitectures=native`, `SystemCallFilter=@system-service`, `SystemCallFilter=~@privileged @resources @mount @debug @cpu-emulation @obsolete @raw-io @reboot @swap @module @clock`, then `SystemCallFilter=capset seccomp landlock_create_ruleset landlock_add_rule landlock_restrict_self`, `SystemCallErrorNumber=EPERM` | An allow-list applied by systemd, on top of Plenum's own deny-list. The last line re-allows exactly the calls Plenum's in-process sandbox needs at start-up; Plenum's own filter then denies `capset` and the set-id calls for the rest of the process lifetime. |
| DoS containment | `LimitNOFILE=65536`, `TasksMax=4096`, `MemoryMax=2G`, `CPUQuota=400%`, `GOMAXPROCS=4` | Puts a ceiling on resources during load peaks and abuse. Every SSE stream uses one file descriptor. |

Install and check:

```sh
install -m 0755 bin/plenum /usr/local/bin/plenum
useradd --system --home /var/lib/plenum --shell /usr/sbin/nologin plenum
cp deploy/systemd/plenum.service /etc/systemd/system/
systemctl daemon-reload && systemctl enable --now plenum
systemd-analyze security plenum        # the unit's stated target: exposure < 2.0 ("OK")
journalctl -u plenum | grep 'hardening applied'
```

`systemd-analyze security` scores the sandbox directives. Each line shows the
setting that would reduce exposure further. Read
[§2.8](#28-known-interactions-between-layers) before you enable `strict: true`
under this unit.

### 2.3 AppArmor

`deploy/apparmor/usr.local.bin.plenum` (`profile plenum /usr/local/bin/plenum flags=(enforce)`):

- Network: `inet`/`inet6` stream and datagram, `unix stream`, `netlink raw`.
- Files: `/etc/plenum/** r`, `/var/lib/plenum/** rwk`, `owner /var/log/plenum/** rw`, zoneinfo, and the `/proc` and `/sys` entries that the Go runtime reads.
- Capabilities: `net_bind_service`, `setuid`, `setgid`, `setpcap`. These are needed only for a low port or `run_as_user`.
- Explicit denies: `deny /** x` (no exec), `deny ptrace`, `deny mount/umount/pivot_root`, `deny capability sys_admin, sys_ptrace, sys_module, dac_override`, and no writes under `/proc/sys/kernel`.

```sh
cp deploy/apparmor/usr.local.bin.plenum /etc/apparmor.d/
apparmor_parser -r /etc/apparmor.d/usr.local.bin.plenum
aa-complain /usr/local/bin/plenum    # first run: learn without blocking, check the logs
aa-enforce  /usr/local/bin/plenum
```

If the data, config or binary live somewhere else, change the paths in the
profile. For containers, load the profile on the host and set
`security_opt: apparmor=plenum` (Compose) or the pod annotation (Kubernetes).

### 2.4 SELinux

`deploy/selinux/plenum.te`, `.fc` and `.if` define the domain `plenum_t` (entered
from `plenum_exec_t` through `init_daemon_domain`) and these types:

| Type | Labels (`plenum.fc`) | Access granted |
|---|---|---|
| `plenum_exec_t` | `/usr/local/bin/plenum`, `/usr/bin/plenum` | entrypoint |
| `plenum_conf_t` | `/etc/plenum(/.*)?` | read and list only |
| `plenum_var_lib_t` | `/var/lib/plenum(/.*)?` | manage files and directories |
| `plenum_log_t` | `/var/log/plenum(/.*)?` | manage files |
| `plenum_port_t` | (labelled with `semanage`) | `name_bind` |

The policy also allows binding HTTP ports; connecting to PostgreSQL, MySQL and
HTTP(S) ports (for the IdP); DNS; reading certificates, locale data,
`/dev/urandom` and sysfs; and syslog. Capabilities `setuid setgid setpcap
net_bind_service` are allowed; `sys_admin sys_ptrace dac_override` are only
`dontaudit`ed, not allowed. `plenum.if` exports `plenum_read_config` and
`plenum_tcp_connect`, so that a reverse proxy domain can be allowed to connect.

```sh
make selinux       # = make -f /usr/share/selinux/devel/Makefile plenum.pp in deploy/selinux
semodule -i deploy/selinux/plenum.pp
restorecon -Rv /usr/local/bin/plenum /etc/plenum /var/lib/plenum
semanage port -a -t plenum_port_t -p tcp 8080        # or -m if 8080 is already labelled
# let an httpd_t reverse proxy connect: write a local module that calls plenum_tcp_connect(httpd_t)
```

### 2.5 Container seccomp allow-list

`deploy/seccomp/plenum-seccomp.json` uses `defaultAction: SCMP_ACT_ERRNO`
(errno 1, `EPERM`) on x86-64 (+x86/x32) and aarch64 (+arm). It allows **174
syscalls**: networking, files, epoll, futex and threads, timers, signals,
`prctl`, `seccomp` and `landlock_*` (so the in-process layers can still be
applied inside the container), `getrandom`, `memfd_create` and similar. It does
**not** allow `execveat`, `ptrace`, `mount`, `bpf`, keyring calls or module
calls. It **does** allow `execve` (the runtime needs it to start the
entrypoint) and `capset`/`setuid`/`setgid`/`setgroups` (for the in-process
capability and privilege drop); Plenum's own seccomp filter denies all of
these for the rest of the process lifetime.

```sh
docker run --security-opt seccomp=deploy/seccomp/plenum-seccomp.json ...
# Kubernetes: copy to <kubelet-root>/seccomp/plenum-seccomp.json on every node
```

> **Note:** OCI runtimes install the profile before they exec the container
> entrypoint, which is why `execve` is allowed. The profile has not yet been
> exercised under a real container runtime in CI; check `/api/v1/admin/overview`
> after the first deployment.

### 2.6 Docker and Kubernetes

**Image (`Dockerfile`).** The image is built in three stages: Node 22 builds the
UI, Go 1.26 builds a static `CGO_ENABLED=0 -trimpath` binary with `-s -w`, and
the runtime image is `gcr.io/distroless/static-debian12:nonroot`. That image has
no shell and no package manager, and runs as `USER 65532:65532`.
`HEALTHCHECK NONE` is set because there is no shell to run a probe; the
orchestrator should probe `/readyz` instead. `config/plenum.docker.yaml` takes
the DSN and bootstrap credentials from environment variables.

**Compose (`deploy/docker/docker-compose.yml`).** The Plenum service runs with
`read_only: true`, a `tmpfs /tmp` (64 MiB), `user: 65532:65532`,
`cap_drop: [ALL]`, `no-new-privileges:true`, the seccomp profile above, and an
optional `apparmor=plenum`. It is limited to `pids_limit: 512`, `mem_limit: 1g`
and `cpus: 2`. The bundled PostgreSQL uses `sslmode=disable`, which is only
acceptable on the private Compose network. `PLENUM_ADMIN_PASSWORD` is required
(`${…:?}`), and `POSTGRES_PASSWORD` falls back to `change-me-please`. **Always
override it.**

**Kubernetes (`deploy/kubernetes/plenum.yaml`).** The Deployment has a single
replica with `Recreate` strategy (see [§2.8](#28-known-interactions-between-layers)
and ARCHITECTURE "Limitations"). Its settings:

- `automountServiceAccountToken: false`
- `runAsNonRoot`, uid and gid 65532, `fsGroup: 65532`
- `seccompProfile: Localhost plenum-seccomp.json`
- the AppArmor annotation `localhost/plenum`; newer clusters use `securityContext.appArmorProfile` instead
- `allowPrivilegeEscalation: false`, `readOnlyRootFilesystem: true`, `capabilities.drop: [ALL]`
- readiness probe on `/readyz` and liveness probe on `/healthz`
- CPU and memory limits
- the config from a Secret mounted read-only with `defaultMode: 0400`
- an in-memory `emptyDir` for `/tmp`

### 2.7 nginx reverse proxy

`deploy/nginx/plenum.conf` terminates TLS (TLS 1.2 and 1.3, HTTP/2) and
redirects port 80 to HTTPS. It sends `Host` and appends `X-Forwarded-For`. For
the SSE locations (`/api/v1/join/<digits>/stream` and
`/api/v1/sessions/<hex>/stream`) it sets `proxy_buffering off`,
`proxy_cache off` and `proxy_read_timeout 1h`. Plenum also sends
`X-Accel-Buffering: no`. `client_max_body_size 40m` leaves room for a PPTX
upload of up to `max_upload_bytes × 4`.

You must set `server.trusted_proxies` to the proxy's address
(for example `["127.0.0.1/32", "::1/128"]`). Otherwise every participant
appears to come from the proxy's IP and shares one rate-limit bucket
([§3.13](#313-trusted-proxies-and-client-ips)). Plenum sets the security
headers itself, so nginx does not need to add any.

### 2.8 Known interactions between layers

Check the `hardening` object in `/api/v1/admin/overview` after you deploy. These
interactions follow from the shipped files:

| Combination | What happens | What to do |
|---|---|---|
| systemd unit + in-process layers | The unit's `SystemCallFilter` re-allows `capset`, `seccomp` and `landlock_*`, so all in-process steps apply. (Without that line — e.g. an older copy of the unit — `capset` falls in `~@privileged` and `@system-service` lacks `@sandbox`, and `strict: true` refuses to start.) | Keep the unit's last `SystemCallFilter=` line. Check that the overview reports `seccomp`, `landlock` and `capabilities` as applied. |
| Container seccomp profile + in-process layers | The profile allows `capset`, set-id calls, `seccomp` and `landlock_*`. `cap_drop: [ALL]` already removes every capability, so the capability step is a no-op. | — |
| SELinux policy + `capabilities` | The policy grants `process setcap`, which the `capset` hook checks. | — |
| Kubernetes Secret volume + `*_file` | With `fsGroup`, the kubelet may add group-read bits. `readSecret` then refuses the file because it is group or world accessible. | Mount the secrets without group bits, or, after you have assessed the risk, set `PLENUM_ALLOW_INSECURE_SECRET_PERMS=1`. |

---

## 3. Application security

### 3.1 Authentication

Password logic is in `internal/auth/password.go`; the login handler is in
`internal/server/handlers_auth.go: handleLogin`.

| Control | Implementation |
|---|---|
| Hashing | **argon2id**, `t=3`, `m=64 MiB`, `p=2`, 32-byte key, 16-byte random salt, PHC-style encoding `$argon2id$v=19$m=65536,t=3,p=2$…`. This is above the OWASP minimum of `m=19 MiB, t=2, p=1`. Comparison is constant-time (`subtle.ConstantTimeCompare`). |
| Hostile hashes | `verify` rejects encoded parameters with `m > 1 GiB`, `t == 0` or `t > 20`, `p == 0` or `p > 16`, or key length outside `1..64`. A tampered row therefore cannot cause a denial of service or a panic. |
| Timing equalisation | For an unknown, locked or SSO-only account, the handler verifies against a precomputed `dummyHash`, so the response time does not reveal whether the account exists. Every failure returns `401 invalid email or password`. |
| Password policy | `auth.password_min_length` (default 12, at least 8), at most 1024 bytes, a small deny-list of common passwords, and at least two character classes (`CheckPasswordPolicy`). |
| Lockout | After `auth.lockout_threshold` consecutive failures (default 10), the account is locked for `auth.lockout_duration` (default 15 min). The lock is audited as `auth.lockout`. A disabled account counts as a failure. Setting a new password through the admin API clears the lock. |
| Rate limits | `limits.login_per_minute` (default 10, burst 10) is a token bucket **per client IP** (`ip:`) and **per normalised e-mail** (`acct:`). The MFA endpoints use the same limiter with an `mfa:<user>` key, and password change uses `pw:<user>`. |
| Local login switch | Setting `auth.local_login: false` disables passwords (SSO only). Validation requires that at least one login method stays enabled. |

### 3.2 Login sessions

The code is in `startSession` and `authenticate` (`middleware.go`).

- The token is 32 random bytes encoded as base64url. Only `SHA-256(token)` is stored, in `user_sessions.id_hash`, so a database dump contains no usable session tokens.
- The cookie `auth.cookie_name` (default `plenum_session`) is set with `HttpOnly`, `SameSite=Lax`, `Path=/`, `Max-Age=session_ttl`, and `Secure` when `auth.cookie_secure` is true or the server uses TLS or an `https://` `public_url` (`Config.SecureCookies`).
- The absolute TTL is `auth.session_ttl` (default 12 h) and the idle TTL is `auth.session_idle_ttl` (default 2 h). A session that has expired or been idle too long is deleted when it is next used. `last_seen` is updated at most once a minute. A background job runs every 5 min and purges expired sessions.
- The user row is loaded on **every** request. Disabling an account takes effect immediately, and a role change takes effect on the next request.
- **Revocation**: all of a user's sessions are deleted when
  - the user changes their password (a fresh session is then issued to the caller),
  - an admin changes their role, password or disabled flag,
  - MFA is reset through the API or with `plenum user reset-mfa`,
  - the role is changed with `plenum user set-role`.
- Logout deletes the session row and clears the cookie.
- Each session stores its IP and user agent. This applies to **staff** sessions only.

### 3.3 CSRF

There are three independent defences:

1. **Synchronizer token.** Every login session has a random `csrf` value (24 bytes), returned by `GET /api/v1/auth/me`. Every non-GET/HEAD/OPTIONS request from a cookie session must send it in `X-CSRF-Token`; it is compared in constant time (`csrfSafe`). This is enforced by `requireAuth` and `requireLogin` on every authenticated route, including YAML import and multipart uploads.
2. **SameSite=Lax cookies.** Browsers do not send them on cross-site POST requests.
3. **JSON-only bodies.** `decode` rejects any `Content-Type` other than `application/json` with 415. A cross-site `fetch` with a JSON content type must pass a CORS preflight, and Plenum never answers a preflight unless `server.dev_cors_origin` is set. Do not set it in production.

The audience endpoints use a participant token instead of a login session. They
are protected by layers 2 and 3.

### 3.4 Multi-factor authentication (TOTP)

| Aspect | Implementation (`internal/auth/totp.go`, `handlers_auth.go`) |
|---|---|
| Algorithm | RFC 6238 TOTP: HMAC-SHA1 (which authenticator apps require), 6 digits, 30-second period, ±1 step allowed for clock drift. The secret is 160 random bits, base32, delivered as an `otpauth://` URI for the QR code. |
| Replay protection | `acceptTOTP` remembers the last accepted time-step for each user and rejects a step that is the same or older. This state is **held in memory per process** and is lost on restart. |
| Secrets at rest | Secrets are sealed with **AES-256-GCM**. The key is `SHA-256("plenum-totp-v1:" + key material)`, the nonce is 12 random bytes, the additional data is `"plenum-totp"`, and the stored format is `v1:base64(nonce‖ciphertext)`. |
| Key material | `auth.mfa.encryption_key` or `encryption_key_file` (at least 32 characters). If neither is set, Plenum creates `data_dir/secret.key` (48 random bytes, mode `0600`, created with `O_EXCL`). **In production, use a key file outside `data_dir`**, so that a backup of the data directory does not contain the key. |
| Recovery codes | `auth.mfa.recovery_codes` codes (default 10), each 10 characters from a 31-symbol alphabet that avoids look-alike characters (`xxxxx-xxxxx`). Only their SHA-256 hashes are stored. Each code can be used once (`ConsumeRecoveryCode`) and is shown once, at enrollment. |
| Required roles | `auth.mfa.required_roles` (default `[admin]`). A session for such a user is restricted to the MFA endpoints (`401 mfa_required`) until the user verifies a code or **enrolls**. The user cannot disable MFA (`403`). |
| Disabling | The user must supply both their password and a valid code, and the action is audited. |
| IdP MFA | With `auth.mfa.trust_idp_mfa: true` (default), an OIDC login whose ID token has `amr` containing `mfa`, `otp`, `hwk`, `swk` or `fido`, or whose `acr` contains `mfa`, counts as MFA. Set it to `false` to require Plenum's own TOTP as well. |
| Lost device | An admin uses `POST /api/v1/admin/users/{id}/reset-mfa` or `plenum user reset-mfa -email …`. Both revoke the user's sessions and are audited. |

WebAuthn and passkeys are not implemented. See [ROADMAP.md](ROADMAP.md).

### 3.5 OIDC single sign-on

The code is in `internal/auth/oidc.go` and in `handleOIDCLogin` and `handleOIDCCallback`.

- Discovery runs at start-up and has a 15 s timeout. If it fails, local login keeps working and discovery is retried at the first SSO attempt.
- The authorization code flow uses **PKCE S256** (a 48-byte verifier), a random **state** (24 bytes) and a random **nonce** (24 bytes). All three are stored in an `HttpOnly`, `SameSite=Lax` cookie `plenum_oidc`, scoped to `/api/v1/auth/oidc/` with a 10-minute lifetime. The cookie is cleared on callback, and a state mismatch is rejected.
- The ID token is verified by `go-oidc`: signature checked against the JWKS, issuer, audience equal to `client_id`, and expiry. The nonce is compared explicitly. The `openid` scope is always added.
- **Account linking** follows this order:
  1. Look up the user by `(issuer, subject)`.
  2. If none is found and a local user with the same e-mail exists, link them **only if `email_verified` is true**.
  3. Otherwise, auto-provision the user if `auth.oidc.auto_provision` is set (default `true`), or reject the login.
- **Domain allow-list**: if `auth.oidc.allowed_domains` is set, e-mails from other domains are rejected. Write the domains in lower case; the e-mail domain is lower-cased before comparison. An `email` claim is required.
- **Role mapping**: values in the `role_claim` (default `groups`; a string or a list) are mapped through `role_mapping`, and the highest-ranked role wins (`admin` > `presenter` > `auditor`). If a mapping is configured, the role is re-synchronised at every login and audited as `user.role_sync`. New users without a matching group get `auth.default_role`.
- Every failure redirects to `/login?error=sso`, is logged with a reason code and is audited.
- The client secret can come from `client_secret_file`.

### 3.6 RBAC

Permissions are checked in `requireAuth` against `internal/auth/rbac.go`. A
denied request returns `403` and is audited as `authz.denied`.

| Permission | Meaning | admin | presenter | auditor |
|---|---|:-:|:-:|:-:|
| `presentation:own` | create, edit and run own presentations | ✓ | ✓ | |
| `presentation:all` | manage anyone's presentations, sessions and assets | ✓ | | |
| `theme:own` | create own themes | ✓ | ✓ | |
| `theme:shared` | manage instance-wide themes | ✓ | | |
| `user:manage` | create, update and delete users; reset MFA | ✓ | | |
| `audit:read` | read and verify the audit trail | ✓ | | ✓ |
| `system:read` | overview and metrics | ✓ | | ✓ |
| `results:all` | read and export results of any session | ✓ | | ✓ |

Other rules enforced in the handlers: an admin cannot change their own role,
disable themselves or delete themselves. Built-in themes cannot be modified.
An auditor can read results but cannot run or control sessions.

### 3.7 IDOR protection

Every object loaded by ID is checked against the caller:

- `loadPresentation`: owner or `presentation:all`
- `loadSession`: owner, or `results:all` for reads and `presentation:all` for control
- `loadEditableTheme`
- the asset delete handler
- `loadSlide`, which also requires that the slide belongs to the presentation

A foreign object gets **`404 Not Found`**, the same answer as a missing one, so
IDs cannot be probed. Denied access to a presentation is audited. All IDs are
96-bit random hex values (`store.NewID`). Covered by
`TestSecurity_IDOR_CrossUserAccess`.

### 3.8 Input validation

- **Strict JSON.** `decode` checks the content type, applies `http.MaxBytesReader(server.max_body_bytes)` (default 1 MiB, maximum 64 MiB, `413` when exceeded), uses `DisallowUnknownFields`, and rejects trailing data after the JSON value. Slide configs, presentation settings, themes and audience payloads are each decoded again with `DisallowUnknownFields`.
- **Text.** `slides.CleanText` drops invalid UTF-8, control characters and format characters (`Cf`, except ZWJ for emoji), collapses whitespace and truncates by rune. The limits include: title 300 runes, description 2000, notes and body 10 000, labels 200, nicknames 24, and audience text `live.max_text_length` (default 280, allowed range 10..4000).
- **Slides** (`slides.Parse`/`validate`). Only known types are accepted. Layout, chart, display, align, size and form-field kinds come from **allow-lists**. IDs must match `^[a-zA-Z0-9_-]{1,32}$` and be unique. Counts are bounded (options 1–30, quiz options 2–10, scales range ≤ 20, form fields 1–30, at most 300 slides per deck). Quizzes must have at least one correct option.
- **Themes** (`slides.ValidateTheme`). Every value ends up in a CSS custom property, so each one is checked against an allow-list: colours must match `^#RRGGBB(AA)?$`, font names `^[A-Za-z0-9 \-]{0,48}$`, and enumerated values must come from fixed sets. Numbers are range-checked. This prevents **CSS injection** (`internal/slides/testdata/decks/invalid/css_injection.yaml`).
- **URLs** (`slides.SafeURL`). An image, logo, background or font URL must be either an uploaded asset (`^/api/v1/assets/[a-f0-9]{24}$`) or a plain `https://` URL from a strict character class with no quotes, parentheses or whitespace (≤ 1024 characters). Such a URL is safe inside CSS `url()` and cannot be `javascript:` (`javascript_image.yaml`). Video links must be `https://`.
- **Audience payloads** (`slides.ValidatePayload`). Choices must be known option IDs without duplicates and within `max_choices`. Ratings must be within `min..max`. A ranking must use known items. Form fields are checked by kind (number, e-mail, and select, radio or checkbox values from the listed options); unknown fields are rejected.
- **Config.** `KnownFields(true)` makes YAML typos errors. The config file may be at most 1 MiB. Only the `${VAR}` form of environment expansion is supported, so a literal `$` in a value is not mangled.
- **SQL.** Every query is parameterised (`?`, rewritten for each dialect). MySQL DSNs get `multiStatements=false` and `charset=utf8mb4` appended unless the DSN already sets them.
- **Rendering.** Svelte escapes text by default. The UI build sets `assetsInlineLimit: 0`, so no `data:` script URLs are produced.

### 3.9 Uploads

`POST /api/v1/assets` (`handleUploadAsset`):

- The body is capped at `storage.max_upload_bytes` (default 8 MiB, maximum 256 MiB) plus 64 KiB for multipart overhead. Larger files get `413`.
- The type comes from **magic bytes** (`sniffAsset`): PNG, JPEG, GIF, WebP, WOFF2, WOFF, TTF and OTF. The client's `Content-Type` and file extension are **never trusted**. The detected MIME type must also be in `storage.allowed_types`.
- The file is written atomically to `data_dir/assets/<random id>` (`.tmp` then rename, mode `0640`). The stored filename is cleaned and used only for display.
- When served (`GET /api/v1/assets/{id}`, which is public because audiences need it), the ID must be 24 hex characters, and the response carries `Content-Type` set to the sniffed type, `Content-Security-Policy: default-src 'none'; sandbox`, `Content-Disposition: inline`, `Cross-Origin-Resource-Policy: same-site` and `X-Content-Type-Options: nosniff`. Fonts also get `Access-Control-Allow-Origin: *`.
- Images and fonts are **not decoded or re-encoded** on the server. Parsing happens in the browser, which has its own sandboxed decoders and font sanitiser. Virus scanning is not implemented.

### 3.10 Imports (YAML/JSON decks, PPTX)

- **Decks** (`slides.ParseDeck`). The size limit is `MaxDeckBytes` = 2 MiB and at most 300 slides. Parsing uses `yaml.v3`, which rejects documents with excessive aliasing ("billion laughs"). The document must be a mapping. Every slide goes through `Normalize`, which validates it and re-encodes it, dropping unknown data. Settings go through `NormalizeSettings`. A theme is accepted only if it is built in or one the importer may use.
- **PPTX** (`slides.ParsePPTX`). The upload is limited to `max_upload_bytes × 4`. Zip-bomb limits: at most 2000 parts, at most 4 MiB per slide or notes part (declared size, plus an `io.LimitReader`), and at most 64 MiB uncompressed in total. Go's `archive/zip` also fails a part that decompresses to more than its declared size. Only `ppt/slides/slideN.xml` and `ppt/notesSlides/notesSlideN.xml` are read, with `encoding/xml` in strict mode, a nesting depth limit of 256, at most 4000 characters per paragraph and 20 bullets per slide. `encoding/xml` does not expand external entities.

### 3.11 Exports

`internal/export` writes CSV and XLSX files.

- **Formula injection (CWE-1236).** `SafeCell` prefixes cells that start with `= + - @`, tab or CR with `'`. It also strips characters that are invalid in XML 1.0, and it is applied to every cell.
- **Pseudonymised participants.** Each participant is shown as `P-` followed by 6 hex digits of `SHA-256(session_id:participant_id)`. The label is stable within a session and different across sessions. Tokens and IPs are never exported (Plenum never stores participant IPs).
- Every export is audited as `session.export`. The filename is restricted to `[A-Za-z0-9_-]`.

### 3.12 HTTP security headers

`securityHeaders` in `internal/server/middleware.go` sets these on every response:

| Header | Value |
|---|---|
| `Content-Security-Policy` | `default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https:; font-src 'self' data: https:; media-src 'self' https:; connect-src 'self'; frame-src https://www.youtube-nocookie.com https://player.vimeo.com; frame-ancestors 'self'; form-action 'self'; base-uri 'none'; object-src 'none'` |
| `X-Content-Type-Options` | `nosniff` |
| `X-Frame-Options` | `SAMEORIGIN` |
| `Referrer-Policy` | `strict-origin-when-cross-origin` |
| `Permissions-Policy` | `camera=(), microphone=(), geolocation=(), payment=(), usb=()` |
| `Cross-Origin-Opener-Policy` | `same-origin` |
| `Cross-Origin-Resource-Policy` | `same-origin` (assets override it with `same-site`) |
| `Strict-Transport-Security` | `max-age=63072000; includeSubDomains`, only when cookies are secure |
| `Cache-Control` | `no-store` on every JSON response; hashed `/assets/*` are immutable; `index.html` is `no-cache` |

Every response also has an `X-Request-ID`. Panics are recovered and returned as
`500 internal error`; the stack trace is logged and never sent to the client.

Trade-offs in this policy:

- `style-src 'unsafe-inline'` is needed for Svelte transitions.
- `img-src`, `font-src` and `media-src` allow `https:` so presenters can use remote media. A remote image is loaded by every participant's browser, which reveals participants' IP addresses to that host. Prefer uploaded assets for privacy-sensitive audiences.

`server.dev_cors_origin` adds CORS for one origin. It is for development only.

### 3.13 Trusted proxies and client IPs

`clientIP` uses `RemoteAddr` unless that address is inside one of the
`server.trusted_proxies` CIDRs. In that case it walks `X-Forwarded-For` **from
the right**, skips trusted hops, and returns the first untrusted address. If
there is no proxy, or the proxy is not configured as trusted,
`X-Forwarded-For` is **ignored**, so clients cannot spoof their IP. The client
IP is used for rate limiting, the per-IP stream cap, staff session records and
audit entries. It is never used for participants' data.

> Behind a proxy you **must** configure `trusted_proxies`. Otherwise every
> participant shares the proxy's rate-limit bucket. The reverse also matters:
> do not trust networks that clients can send from directly.

### 3.14 Audience anti-abuse (no-login voting)

Participants never log in (**NH-1**, **DP-7**). The controls are:

| Control | Implementation | Default |
|---|---|---|
| Participant identity | `POST /api/v1/join/{code}` returns a 32-byte random token. Only its SHA-256 hash is stored (`participants.token_hash`). The browser keeps the token in an `HttpOnly`, `SameSite=Lax` cookie `plenum_p_<code>` (path `/api/v1/join/<code>`, 7 days) **and** in `localStorage`; the client sends it as `Authorization: Bearer`. Joining again with a valid token returns the same identity, so reconnecting does not lose earlier votes (**TE-8**). | — |
| Double-vote protection | The answer rules are enforced in the room: one answer per slide unless `allow_change` is set, `max_entries` for word clouds and open-ended slides, one quiz answer, a quiz deadline with 1.5 s grace, locked slides, and only the current slide (unless the presentation is self-paced). Upvotes are unique per question and participant (primary key). | — |
| Join rate limit | New identities per IP: `limits.join_per_minute` (token bucket, burst equal to the rate). Re-joins with a valid token are free. `GET /join/{code}` (`info:` key) uses the same limiter. | 30/min |
| Submit rate limit | Answer, ask, upvote, react and nickname requests: `limits.submit_per_minute` **per participant and per IP** (burst = rate/4 + 10). | 120/min |
| Stream limits | SSE connect and `/state` polling: `join_per_minute × 4` per minute per IP. A concurrent cap of `live.max_streams_per_ip` open streams per IP. | 120/min, 50 streams |
| Join-code guard | Every lookup of an unknown or malformed join code on any `/api/v1/join/{code}…` route costs one token from a per-IP budget (`limits.code_misses_per_minute`, default 20/min). When it is spent, every code lookup from that IP returns `429` until it refills, so codes cannot be swept. `0` disables the guard. | 20/min |
| Room size | `live.max_participants`; further joins get `503 full`. | 10 000 |
| Q&A | At most 20 questions per participant. Text is cleaned and capped at `max_text_length`. With `moderation: true`, questions stay `pending` and are invisible to the audience until the presenter approves them. The presenter can hide any question (`qa` control, audited). | — |
| Profanity filter | `live.profanity_filter` applies a whole-word, case-insensitive mask (`slides.Filter`, which keeps the first letter and replaces the rest with `*`) to word clouds, open-ended answers, free-text form fields, nicknames and Q&A. Extend it with `live.extra_blocked_words`. The built-in list covers English, Swedish, Norwegian, Danish and Finnish (deliberately short to avoid false positives). A presentation can turn the filter off (`settings.profanity_filter: false`) for answers and Q&A; nicknames are always filtered while the instance filter is on. | on |
| Presenter safety switches | Hide results until reveal (`hide_results_until_reveal` / `results_visibility: on_reveal`), lock voting, reset the slide (audited), blank the screen (`B`). | — |
| Limiter memory | Each limiter keeps at most 100 000 keys. Fully refilled buckets are garbage-collected; if the table is still full, new keys are **refused** (fail closed). | — |

**The honest trade-off.** Without logins, a determined attacker who **clears
their token** or **uses many IP addresses** (botnet, IPv6 range, mobile
carrier) can cast more votes than one person should. The controls above make
scripted ballot stuffing slow and visible, but they do not make it impossible.

- The per-IP limits must also allow a whole classroom behind one NAT. `plenum.production.yaml` raises them to `join_per_minute: 60` and `max_streams_per_ip: 200`.
- For votes with consequences, do not rely on anonymous polling. CAPTCHA, proof-of-work and authenticated participation are **not implemented** (see [ROADMAP.md](ROADMAP.md)).
- The default profanity list is short and English. Add words for your languages. A whole-word filter can be evaded (`f.u.c.k`, leetspeak), so **use Q&A moderation in sensitive rooms**.

### 3.15 Audit trail

The code is in `internal/audit`, and entries are stored in the `audit_log` table.

- **What is audited.** Authentication: `auth.login` (success, failure, rate-limited), `auth.lockout`, `auth.logout`, `auth.mfa`, `auth.mfa_enabled`, `auth.mfa_disabled`, `auth.password_change`. Authorisation: `authz.denied`. Users: `user.create`, `user.update` (with a change set), `user.delete`, `user.mfa_reset`, `user.bootstrap`, `user.provisioned`, `user.role_sync`. Content: `presentation.create`, `presentation.import`, `presentation.generate`, `presentation.duplicate`, `presentation.delete`, `theme.create`, `theme.delete`, `asset.upload`, `asset.delete`. Sessions: `session.start`, `session.end`, `session.delete`, `session.export`, `session.control` (only the `reset` and `qa` moderation actions). Other: `audit.verify`, `retention.sessions`. CLI changes are recorded with the actor `cli:<user>`.
- **Not audited.** Slide and theme edits, presentation setting updates, and audience actions. Audience actions are deliberately excluded for privacy.
- **Fields.** Each entry stores the timestamp, actor ID and e-mail, action, target, client IP (for staff actions), outcome (`success`, `failure` or `denied`), JSON details (under 16 KiB, including the request ID), `prev_hash` and `hash`. Writes are detached from request cancellation, so an aborted request is still audited.
- **Hash chain** (`audit.hash_chain: true`). Each entry stores `hash = SHA-256(prev_hash ‖ length-prefixed fields)`. Editing or deleting an entry in the middle of the chain breaks it.
- **Verify** with `GET /api/v1/admin/audit/verify` (requires `audit:read`) or `plenum audit verify -config …`, which exits non-zero and reports `BROKEN at entry N`.
- **Retention.** `audit.retention` (default 365 days) is purged every 5 min. Verification starts from the oldest retained entry and trusts its `prev_hash`.
- **SIEM.** `audit.log_to_stdout: true` also writes every entry as a structured `audit` log line. Ship journald or stdout to a write-once store.
- **Limits.** The chain has no key. Someone with write access to the database can rewrite the **whole** chain, or delete its newest entries, without detection. Off-host log shipping is the control against an insider DBA. The chain is serialised by a mutex **within one process**; two Plenum processes writing to the same database would fork it. Multi-instance deployments are not supported yet (see [ROADMAP.md](ROADMAP.md)); until then, run a single writer.

### 3.16 Secrets handling

- These secret fields each have a `*_file` variant: `database.dsn_file`, `auth.oidc.client_secret_file`, `auth.bootstrap.admin_password_file`, `auth.mfa.encryption_key_file` and `monitoring.token_file`. The file is read once at start-up and trimmed.
- `readSecret` **refuses files that are group- or world-accessible** (`mode & 0o077 != 0`). The override is the environment variable `PLENUM_ALLOW_INSECURE_SECRET_PERMS`.
- `${ENV}` expansion lets containers pass secrets as environment variables. Prefer files, because environment variables can leak through `/proc` and crash dumps.
- The bootstrap admin is created only when the database has **no users**, and the password must pass the policy.
- `monitoring.token` must be at least 16 characters and is compared in constant time.
- Plenum never logs passwords, tokens or secrets. In the database, session, participant and recovery tokens are stored as SHA-256 hashes and TOTP secrets are sealed.

### 3.17 Monitoring endpoints

| Endpoint | Access |
|---|---|
| `/healthz`, `/readyz`, `/api/v1/info` | public; they contain no secrets |
| `/metrics` (Prometheus) and `/api/v1/admin/overview` | `Authorization: Bearer <monitoring.token>` **or** a user with `system:read` |

The overview lists active rooms **including their join codes and titles**, and
the hardening status. Treat the monitoring token as sensitive. The
`monitoring.pprof_listen` starts Go's pprof handlers on a separate listener.
The config validator only accepts loopback addresses (for example
`127.0.0.1:6060`), so profiling is never reachable from the network or on the
public mux; reach it over SSH port forwarding.

---

## 4. Privacy and GDPR

| Topic | What Plenum does |
|---|---|
| Data minimisation | A participant row holds only an ID, a token hash, an optional nickname (24 characters, filtered) and `created_at`. **No IP address, user agent, e-mail or device fingerprint is stored** for participants. Responses and questions reference the participant ID only. |
| Anonymity | Participants are anonymous by default (**NH-7**). Nicknames are optional (`collect_nicknames`). Exports use pseudonyms. |
| Personal data you may still collect | Form slides can ask for names and e-mail addresses, and participants can type anything into free text. Treat results as personal data. Staff accounts, staff sessions (IP and user agent) and audit entries (IP) are personal data about employees. |
| Retention | `live.results_retention` (default 180 days, `0` keeps data forever) deletes **ended** sessions together with their participants, responses, questions and votes. Sessions left active are ended after `live.session_expiry` (default 72 h). Login sessions are purged on expiry. Audit entries are kept for `audit.retention`. A purge job runs every 5 minutes and audits `retention.sessions`. Erasure on request: delete the session (`DELETE /api/v1/sessions/{id}`) or the presentation. |
| Logs | At `logging.level: debug`, the access log includes the client IP of **every** request, including participants. Keep production at `info` or higher, and set a journald retention that matches your policy. |
| Third parties | Plenum makes no outbound calls except to the configured database and OIDC IdP. A remote `https://` image, font or video added by a presenter is fetched by participants' browsers ([§3.12](#312-http-security-headers)). |
| Data residency | Plenum is **self-hosted**. Data stays on the servers and database you choose (EU or Sweden), and no telemetry is sent. This is the main answer to public-sector and school residency requirements (**LT-1**). |
| DPA | When you host Plenum for others, you are the processor or controller, and you need a data processing agreement (personuppgiftsbiträdesavtal) and records of processing. Plenum does not ship a DPA template yet; see [ROADMAP.md](ROADMAP.md). |

---

## 5. Production checklist

- [ ] Run behind TLS. Either set `server.tls_cert`/`tls_key` (TLS ≥ 1.2, X25519 and P-256) or terminate TLS at the proxy and set `server.public_url: https://…`, so that cookies get `Secure` and HSTS is sent.
- [ ] Set `server.trusted_proxies` to exactly your proxy addresses.
- [ ] Use PostgreSQL or MariaDB with TLS (`sslmode=verify-full` / `tls=true`) or SQLite on local disk. Put the DSN in `database.dsn_file` with mode `0600`.
- [ ] Bootstrap the admin through `admin_password_file`, then remove the bootstrap settings, or use `plenum user create`.
- [ ] Put `auth.mfa.encryption_key_file` **outside** `data_dir` and back it up separately.
- [ ] Set `auth.mfa.required_roles` to at least `[admin, auditor]`, and also `presenter` where policy requires it.
- [ ] For SSO, use an HTTPS issuer, `client_secret_file`, `allowed_domains` and `role_mapping`. Decide on `trust_idp_mfa`. Consider `local_login: false`.
- [ ] Tighten `auth.session_ttl`/`session_idle_ttl` (the production sample uses 8 h and 1 h) and `lockout_*`.
- [ ] Size `limits.*`, `live.max_streams_per_ip` and `live.max_participants` for your largest NAT'd audience.
- [ ] Set `live.results_retention` and `audit.retention` according to your records policy. Extend `live.extra_blocked_words` with terms specific to your audience.
- [ ] Keep `audit.enabled` and `hash_chain` on, set `log_to_stdout: true`, ship the logs off-host, and schedule `plenum audit verify`.
- [ ] Set `monitoring.token_file`. Scrape `/metrics` from the internal network only.
- [ ] Set `logging.level: info`.
- [ ] Install the systemd unit **with the drop-in from [§2.8](#28-known-interactions-between-layers)**, or the container profile. Then load AppArmor **or** SELinux.
- [ ] Check `GET /api/v1/admin/overview` → `hardening`: every enabled step must say `applied`, `cleared`, a Landlock object with `abi > 0`, or a seccomp object. Only then set `hardening.strict: true`.
- [ ] Run `systemd-analyze security plenum`, and `plenum config check -config …` before every restart.
- [ ] Back up the database and `data_dir/assets` with encryption at rest. Test a restore.
- [ ] Run `make security` in CI. Keep the Go toolchain and base images patched.

---

## 6. Security testing and `make security`

```sh
make security
#  go run golang.org/x/vuln/cmd/govulncheck@latest ./...        known CVEs in reachable code (Go deps + stdlib)
#  go run github.com/securego/gosec/v2/cmd/gosec@latest -quiet -exclude-generated ./...   static analysis
#  cd web && npm audit --omit=dev                                 advisories in runtime npm dependencies
```

The tools are fetched on demand, so you need network access to the Go module
proxy and the npm registry. `make check` runs lint, race tests, the 90 %
coverage floor and the web tests.

Security tests live in the regular test suite:

| Area | Examples |
|---|---|
| Authentication, CSRF, RBAC, IDOR, headers, cookies, lockout, rate limits, metrics | `internal/server/security_test.go` (`TestSecurity_*`) |
| MFA, OIDC | `internal/server/mfa_test.go`, `oidc_test.go`, `internal/auth/*_test.go` |
| Malformed, hostile, oversized, encoding and whitespace input | `internal/server/input_test.go` (`testdata/hostile_strings.txt`, `malformed_json.txt`) |
| Hostile decks (CSS injection, `javascript:` images, NaN, unknown fields) | `internal/slides/testdata/decks/invalid/` |
| Sandbox: exec blocked, Landlock read and write limits, irreversible privilege drop | `internal/hardening/hardening_linux_test.go`. Runs in a child process; tests are skipped where the kernel lacks Landlock. |
| Concurrency, slow clients, races | `internal/live/concurrency_test.go` (run with `make test-race`) |

---

## 7. Reporting a vulnerability

Please **do not open a public issue** for a security problem.

1. Report it privately through the repository's private vulnerability reporting (security advisories), or contact the maintainers privately through the channel listed on the project page.
2. Include the affected version (`plenum version`), the configuration (with secrets redacted), reproduction steps and the impact.
3. We aim to acknowledge reports promptly, agree on a disclosure date with you, and credit you unless you prefer not to be named.

Operators: subscribe to release notifications and run `make security` (or
`govulncheck`) against the version you deploy.
