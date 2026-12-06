# Security

Plenum is built to be self-hosted by schools, public sector bodies and companies that need control over where their data lives. This document describes the security controls. [THREATMODEL.md](THREATMODEL.md) explains which threats they address.

- [Defence in depth overview](#defence-in-depth-overview)
- [Operator hardening checklist](#operator-hardening-checklist)
- [In-process sandbox](#in-process-sandbox)
- [systemd, AppArmor and SELinux](#systemd-apparmor-and-selinux)
- [Operator authentication](#operator-authentication)
- [RBAC](#rbac)
- [Sharing presentations](#sharing-presentations)
- [Sessions, CSRF and headers](#sessions-csrf-and-headers)
- [Participants: anonymity and abuse resistance](#participants-anonymity-and-abuse-resistance)
- [Input handling](#input-handling)
- [Uploads and exports](#uploads-and-exports)
- [Audit trail](#audit-trail)
- [Secrets](#secrets)
- [Inter-node trust](#inter-node-trust)
- [Privacy and GDPR](#privacy-and-gdpr)
- [AI features and DPIA notes](#ai-features-and-dpia-notes)
- [Compliance: GDPR, legal hold and audit integrity](#compliance-gdpr-legal-hold-and-audit-integrity)
- [Defensive programming practices](#defensive-programming-practices)
- [Dependencies](#dependencies)
- [Supply chain](#supply-chain)
- [Reporting vulnerabilities](#reporting-vulnerabilities)

## Defence in depth overview

| Layer | Control |
|---|---|
| Network | Reverse proxy with TLS. `trusted_proxies` decides whether `X-Forwarded-For` is honoured. Per-IP rate limits. |
| HTTP | Strict CSP, security headers, body size limits, strict JSON decoding, panic recovery, generic error messages |
| Application | RBAC with ownership checks, CSRF tokens plus Origin check, signed participant tokens, input sanitisation, profanity filter, audit log |
| Process | no_new_privs, all capabilities dropped, Landlock filesystem allow-list, seccomp syscall deny-list |
| Service | systemd sandboxing (`ProtectSystem=strict`, `PrivateTmp`, `NoNewPrivileges`, `SystemCallFilter`, …) |
| MAC | AppArmor profile, SELinux policy module |
| Data | Hashed session tokens, Argon2id passwords, pseudonymous exports, retention purge, no participant IP addresses stored |

## Operator hardening checklist

What to do, as the person running a Plenum server, before people start using it and afterwards. [INSTALLATION.md](INSTALLATION.md) walks through the installation itself; each item links to the details.

**Network and TLS**

* [ ] Serve Plenum over HTTPS only, from a reverse proxy or with built-in TLS ([INSTALLATION.md](INSTALLATION.md#7-tls-built-in-or-a-reverse-proxy)). Use a certificate the participants' phones trust: Let's Encrypt (`scripts/tls-letsencrypt.sh`, or Caddy), or your organisation's CA. Self-signed certificates are for tests.
* [ ] Set `server.public_url` to the `https://` address, `auth.cookie_secure: true` and `server.hsts: true`.
* [ ] Behind a proxy, keep `server.listen` on `127.0.0.1` and list the proxy in `server.trusted_proxies`, and nothing broader: an address listed there can claim to be any client.
* [ ] Let the firewall pass only 80 and 443 (or the built-in TLS port). The database, Redis or NATS and `/metrics` should not be reachable from the internet; set `metrics.token` (or `metrics.enabled: false`) when the port is reachable by anything but your monitoring.

**Accounts and sign-in**

* [ ] Require MFA for administrators at least: `auth.require_mfa_roles: [admin]`, or `[admin, presenter, analyst]` for everyone who signs in ([MFA](#mfa-totp)). With single sign-on, enforce MFA at the identity provider and set `trust_mfa_claim` only if it sends an `amr` claim.
* [ ] Prefer single sign-on (OIDC or SAML) with SCIM or group mapping, so leavers lose access when their directory account is disabled ([OIDC](#oidc), [SAML 2.0](#saml-20), [SCIM](#scim-provisioning)). Then consider `auth.local_enabled: false`, keeping one local break-glass administrator only if you need it.
* [ ] Keep at least two administrators, so one can reset the other's MFA, and give everyone else the smallest role that works (`presenter`, `analyst`; [RBAC](#rbac)). Review **Admin → Users** regularly.
* [ ] Create the first administrator with `plenum user add -password` (or a `bootstrap_admin.password_file` you delete afterwards), never a password in the configuration file or on the command line.

**Secrets and files**

* [ ] Keep `/etc/plenum` `root:plenum` with mode 0750 and the configuration and every `*_file` secret `root:plenum` 0640; keep `/var/lib/plenum` (database, `secret.key`) owned by `plenum` with mode 0700. Put the database DSN, SMTP, OIDC and bus passwords in `*_file` secrets or systemd credentials, not in the YAML ([Secrets](#secrets)).
* [ ] Back up `secret.key` (or set `auth.secret_key_file`) together with the configuration, but apart from the database backups; in a cluster every node needs the same key.
* [ ] For signed audit exports, create a signing key (`plenum audit keygen`), keep it apart from database backups, and forward the JSON logs to a SIEM so that a rewritten database is detectable ([Audit integrity](#audit-integrity)).

**Sandboxing**

* [ ] Use the shipped systemd unit unchanged, or the Helm chart or Compose files, which apply the same restrictions. Check with `systemd-analyze security plenum` (about 1–2, "OK").
* [ ] Set `hardening.landlock: required` and `hardening.seccomp: required` on kernels that support them, so Plenum refuses to start rather than run unsandboxed, and check that the startup `sandbox` log line shows `true` for every layer and `"warnings":null`.
* [ ] Bind port 443 directly only with the unit's `CAP_NET_BIND_SERVICE` lines and `SystemCallFilter=capset` together, so the capability is dropped after binding ([Capabilities](#capabilities)); otherwise use a reverse proxy.
* [ ] Add the AppArmor profile or the SELinux module where the distribution uses one ([systemd, AppArmor and SELinux](#systemd-apparmor-and-selinux)). In Kubernetes, install the `Localhost` seccomp and AppArmor profiles on the nodes ([KUBERNETES.md](KUBERNETES.md#security-settings)).
* [ ] After changing the unit, the profiles or Plenum's version, run `make seccomp-verify` if you maintain your own filters ([Verifying the syscall filters](#verifying-the-syscall-filters)).

**Data protection**

* [ ] Set retention (`privacy.*`, `compliance.retention.*`) to what your organisation has decided, and review the AI settings before you turn any on ([Privacy and GDPR](#privacy-and-gdpr), [AI features and DPIA notes](#ai-features-and-dpia-notes)).
* [ ] Back up the database daily and test a restore ([UPGRADING.md](UPGRADING.md#backups)). Encrypt backups that leave the server.

**Updates and monitoring**

* [ ] Watch the repository's releases and security advisories, read [CHANGELOG.md](CHANGELOG.md), and apply security fixes promptly: they are made on the latest minor release only. Verify every download before installing it ([RELEASES.md](RELEASES.md#verify-a-download)), and follow [UPGRADING.md](UPGRADING.md).
* [ ] Keep the operating system, the kernel, the database and the reverse proxy updated (for example `unattended-upgrades` or `dnf-automatic`).
* [ ] Monitor `/readyz`, certificate expiry and the logs; work through the checks in **Admin → Integrations** after every configuration change.
* [ ] Report vulnerabilities in Plenum privately, as [Reporting vulnerabilities](#reporting-vulnerabilities) describes.

## In-process sandbox

`internal/harden` runs **after** the listening socket is bound and the database is open, and **before** the first request is served. Each mechanism is `off`, `best_effort` or `required` (see [CONFIG.md](CONFIG.md#hardening)). The startup log and `GET /api/v1/admin/overview` show exactly what was applied (`landlock`, `landlock_abi`, `seccomp`, `seccomp_denied_syscalls`, `no_new_privs`, `capabilities_dropped`, `warnings`).

**Building with `CGO_ENABLED=0` is required.** Go's `syscall.AllThreadsSyscall`, which applies `prctl` and `capset` and Landlock self-restriction to *every* OS thread, only works without cgo. SQLite uses the pure-Go `modernc.org/sqlite` for this reason.

### no_new_privs

`prctl(PR_SET_NO_NEW_PRIVS, 1)` is applied on all threads. It is always applied when Landlock or seccomp is enabled, because both require it. After this, setuid binaries and file capabilities can never grant privileges.

### Capabilities

If the process starts with any effective capabilities (for example as root, or with `CAP_NET_BIND_SERVICE` to bind port 443), it drops them all once the port is bound:

1. clears the ambient set;
2. drops every capability from the bounding set (0–63);
3. sets the effective, permitted and inheritable sets to empty with `capset` (v3) on all threads.

Under the recommended systemd unit the service already starts without capabilities, and this step is a no-op. With the unit's port-443 alternative (`AmbientCapabilities=CAP_NET_BIND_SERVICE`), also uncomment `SystemCallFilter=capset` in the unit: `capset` is part of systemd's `@privileged` group, and without it the drop fails with the warning `dropping capabilities failed: operation not permitted` and the capability stays.

### Landlock

* **ABI detection:** `landlock_create_ruleset(NULL, 0, LANDLOCK_CREATE_RULESET_VERSION)` returns the kernel's ABI. The handled access rights are chosen to match:
  * v1: all base filesystem rights
  * v2+: `REFER`
  * v3+: `TRUNCATE`
  * v5+: `IOCTL_DEV`

  The ruleset attribute uses the v1 struct size, which every kernel version accepts.
* **Read-only access:**
  * TLS roots: `/etc/ssl`, `/etc/pki`, `/etc/ca-certificates`, `/usr/share/ca-certificates`, `/usr/local/share/ca-certificates`
  * name resolution: `/etc/resolv.conf`, `/etc/hosts`, `/etc/nsswitch.conf`, `/etc/gai.conf`, `/run/systemd/resolve`
  * time zones: `/etc/localtime`, `/usr/share/zoneinfo`
  * other: `/etc/mime.types`, `/dev/urandom`, `/dev/null`, `/proc/self`
  * the SAML files (`idp_metadata_file`, `sp_cert_file`, `sp_key_file`), re-read on `metadata_refresh`
  * with built-in TLS, the directory of `server.tls.cert_file` and `key_file` and the directory each currently links to (certbot's `archive/`), so that renewals, which add or rename files there, can be loaded
  * anything in `hardening.read_only_paths`
* **Read-write access:** `hardening.data_dir`, the SQLite directory, the temporary directory, and `hardening.read_write_paths`.
* **Rule details:** paths that do not exist are skipped. Regular files get only file rights; directories get directory rights. Executing files is not granted anywhere.
* **Effect:** if an attacker gains code execution, they cannot read `/etc/shadow`, SSH keys, other applications' data, or the configuration file. The configuration is read before sandboxing.
* **Networking:** Landlock is used for the filesystem only, because the server must connect to the database and the IdP.

### seccomp

A classic BPF filter is installed with `SECCOMP_FILTER_FLAG_TSYNC`, which applies it to every thread.

* It checks `seccomp_data.arch` first, so foreign-architecture syscalls get `EPERM`. On x86-64 it also refuses the x32 ABI (`nr ≥ 0x40000000`).
* It returns `EPERM` for a **deny-list** of syscalls the server never needs: `execve`, `execveat`, `fork`, `vfork`, `ptrace`, `process_vm_readv`, `process_vm_writev`, `kexec_load`, `kexec_file_load`, `init_module`, `finit_module`, `delete_module`, `mount`, `umount2`, `pivot_root`, `chroot`, `swapon`, `swapoff`, `reboot`, `sethostname`, `setdomainname`, `acct`, `bpf`, `perf_event_open`, `userfaultfd`, `keyctl`, `add_key`, `request_key`, `unshare`, `setns`, `open_by_handle_at`, `name_to_handle_at`, `iopl`/`ioperm` (x86), `personality`, `quotactl`, `lookup_dcookie`, `fanotify_init`, `syslog`, `vhangup`, `clock_settime`, `settimeofday`, `adjtimex`, `clock_adjtime`, `move_pages`, `migrate_pages`, `io_uring_*`, `clone3`, the new mount API (`fsopen`, `fsmount`, `fsconfig`, `move_mount`, `open_tree`, `mount_setattr`), `uselib`, `kcmp`.
* `clone3` and `io_uring_setup` return `ENOSYS`, so libraries fall back gracefully. The Go runtime creates threads with `clone`, which is allowed.
* **Why a deny-list and not an allow-list:** the Go runtime and the database drivers use a broad and version-dependent set of syscalls, and an allow-list that is wrong crashes production. The deny-list removes the syscalls that matter for privilege escalation, kernel attack surface and spawning processes. Blocking `execve` alone defeats most post-exploitation tooling. systemd's `SystemCallFilter=@system-service` adds an allow-list layer on top.

Supported architectures are amd64 and arm64. On others, seccomp reports *unsupported*, which `best_effort` tolerates.

### Verifying the syscall filters

Plenum runs under up to three syscall filters: the systemd unit's `SystemCallFilter=` allow-list, the Kubernetes seccomp profile (an allow-list generated from the unit, see [KUBERNETES.md](KUBERNETES.md#security-settings)) and the in-process deny-list above. Each new feature or Go release can need a syscall the allow-lists do not have, which would make the feature fail with `EPERM` in production only. Three checks keep them correct:

* **End-to-end trace.** `scripts/seccomp-verify.py` (`make seccomp-verify`) builds the binary and runs a scripted session under `strace -f`: the CLI (`version`, `config check`/`print`, `migrate`, `user add` with the password typed on a terminal and from standard input, `user list`, `settings list`, `audit keygen`/`verify`, `healthcheck`) and the server with built-in TLS from `scripts/tls-selfsigned.sh` and a `SIGHUP` reload, sign-in with TOTP enrolment, YAML, Markdown, CSV and PowerPoint imports, every document and picture export (PDF, PPTX, DOCX, RTF, SVG, JPEG, Markdown, CSV, XLSX), image, audio, video and caption uploads, a live session with a participant over SSE, WebSocket and REST, Q&A, results and analytics exports, e-mail to a local SMTP sink, an OpenAI-compatible AI stub, LTI key rotation, the admin pages, account and audit exports, metrics and a graceful shutdown. It fails when any syscall made is not allowed by the Kubernetes profile or the unit, or when a syscall made after the in-process filter is installed is on its deny-list. Started as root, it runs Plenum as an unprivileged user and the server with `CAP_NET_BIND_SERVICE`, so the capability drop is covered.
  * `--arch arm64` traces the arm64 binary with `qemu-aarch64 -strace` (package `qemu-user`) on an amd64 machine; arm64 has no `open`, `stat`, `access`, `unlink`, `epoll_wait` or `pipe`, so its set differs. Under qemu the in-process sandbox cannot be installed and is started with `best_effort`.
  * `--postgres DSN`, `--mysql DSN`, `--redis URL` and `--nats URL` repeat the run against PostgreSQL or MariaDB/MySQL and in cluster mode with a Redis or NATS bus.
  * `--enforce` (or `--enforce systemd`) also loads the Kubernetes profile (or the unit's filter) with libseccomp before Plenum starts, as a container runtime does (needs `python3-seccomp`), so a missing syscall also breaks the scenario.
  * `--record` adds the syscalls seen to `deploy/kubernetes/seccomp/observed-syscalls.json`.
* **Recorded syscalls.** `generate.py --check` and the Go tests in `internal/harden` (`TestSeccompPolicies…`) fail when a syscall in `observed-syscalls.json` is not allowed by the profile or the unit, or when one made after sandboxing is on the in-process deny-list. The tests also require the profile to be exactly the unit's filter minus the deny-list (plus `execve` and `capset`), and a set of syscalls the Go runtime, `golang.org/x/sys` and SQLite need on each architecture.
* **CI** runs the Go tests in every build, and the trace with the Kubernetes profile enforced in the Kubernetes job.

Repeat the trace after upgrading Go or a dependency and after adding a feature that touches files, the network, terminals or processes:

```bash
sudo apt-get install strace qemu-user python3-seccomp   # Debian/Ubuntu
sudo python3 -I scripts/seccomp-verify.py --arch all --record
sudo python3 -I scripts/seccomp-verify.py --enforce systemd
git diff deploy/kubernetes/seccomp/observed-syscalls.json
```

If a syscall is reported, add it to the unit's `SystemCallFilter=` with a comment saying why, run `make seccomp-profile` and commit the result. Only remove a syscall from a filter when traces on both architectures show it is unused.

The run in December 2026 (Go 1.26, amd64 and arm64, SQLite, PostgreSQL, MariaDB, Redis and NATS) found one gap: with `CAP_NET_BIND_SERVICE`, the unit refused `capset`, so the capability could not be dropped (now the opt-in `SystemCallFilter=capset` line). Plenum made 61 distinct syscalls on amd64 and 54 on arm64; the Kubernetes profile allows 263. Among those never seen, the riskier ones are `vmsplice`, `splice` and `tee`, `memfd_create`, `mknod`/`mknodat`, `kill`, `tkill` and `pidfd_send_signal`, System V and POSIX IPC (`msg*`, `sem*`, `shm*`, `mq_*`), the `io_setup`/`io_submit` AIO calls, `mlock`/`mlockall`, `remap_file_pages`, the `*xattr` calls and the `setgid` family. They come with systemd's `@system-service` group and are kept, because the Go runtime and libraries can reach some of them on paths a test run may not cover (`splice` for copying between connections, for example); `execve`, `execveat`, `ptrace`, `bpf`, namespaces and mounts are denied in-process in any case.

### macOS and other platforms

`Apply` is a no-op that reports the platform. `required` mechanisms fail, so a misconfigured production host cannot silently run unsandboxed.

## systemd, AppArmor and SELinux

The deployment directory provides defence outside the process (paths as created by the deploy tooling):

* **`deploy/systemd/plenum.service`:** a dedicated `DynamicUser` or system user, `NoNewPrivileges=yes`, `ProtectSystem=strict`, `ProtectHome=yes`, `PrivateTmp=yes`, `PrivateDevices=yes`, `ProtectKernelTunables/Modules/Logs=yes`, `ProtectControlGroups=yes`, `ProtectClock=yes`, `ProtectHostname=yes`, `RestrictNamespaces=yes`, `RestrictRealtime=yes`, `RestrictSUIDSGID=yes`, `LockPersonality=yes`, `MemoryDenyWriteExecute=yes` (Go does not need W+X memory), `RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX`, `SystemCallArchitectures=native`, `SystemCallFilter=@system-service` minus `@privileged @resources`, plus `@sandbox` (so Plenum can install its own Landlock ruleset and seccomp filter) and, only with the port-443 set-up, `capset` (see [Capabilities](#capabilities)), `CapabilityBoundingSet=` (empty), `UMask=0077`, `StateDirectory=plenum`, `LoadCredential=` for secrets, and `Type=notify` (Plenum implements `sd_notify`). Check it with `systemd-analyze security plenum`.
* **`deploy/apparmor/`:** an enforce-mode profile for `/usr/bin/plenum`. It allows read access to the configuration, TLS and DNS files; read-write access to `/var/lib/plenum`; TCP networking; and nothing else (no execute, no ptrace, no mount).
* **`deploy/helm/plenum/` and `deploy/kubernetes/`:** the same layers for Kubernetes: non-root UID 65532, read-only root filesystem, `allowPrivilegeEscalation: false`, all capabilities dropped, no service account token, a NetworkPolicy, a `Localhost` seccomp allow-list generated from the unit's `SystemCallFilter` (minus the in-process deny-list; `execve` stays allowed only so the runtime can start the binary), and a container AppArmor profile. See [KUBERNETES.md](KUBERNETES.md#security-settings).
* **`deploy/selinux/`:** a policy module (`plenum.te`, `.fc`, `.if`) with its own `plenum_t` domain, `plenum_exec_t`, `plenum_var_lib_t`, `plenum_etc_t` and `plenum_port_t` types. Binding is limited to the Plenum port, and outbound connections to the database and HTTPS ports.

## Operator authentication

### Passwords

* **Hashing:** Argon2id with m = 19 MiB, t = 2, p = 1, a 16-byte salt and a 32-byte key (the OWASP recommendation). The hash string encodes its parameters, so parameters can be raised later.
* **Constant-time verification:** a missing user is verified against a dummy hash, so response timing does not reveal which e-mail addresses exist.
* **Bounds:** verification rejects absurd parameters (memory > 1 GiB, t > 10) and passwords longer than 256 bytes. This prevents denial of service through crafted hashes or huge inputs.
* **Policy:** at least `password_min_length` characters (default 12), valid UTF-8, not blank, at least 4 distinct characters, and not a common password. A small multilingual list is checked, including a common word followed only by digits or symbols, such as `Lösenord2024!`.
* **Lockout:** 5 consecutive failures lock the account for 15 minutes. Logins are also rate-limited per IP (`login_per_minute_per_ip`). Lockouts are audited.

### MFA (TOTP)

* **Algorithm:** RFC 6238 TOTP, 6 digits and a 30 s period. Secrets are 160-bit random values. Enrolment shows an `otpauth://` QR code that asks for HMAC-SHA1, which every authenticator app supports, and only activates after a valid code is entered. Some apps compute codes with another algorithm anyway (FreeOTP 2.x uses SHA-256, and offers only SHA-256 for a key typed in by hand), so enrolment accepts a code computed with HMAC-SHA1, -SHA256 or -SHA512 and stores the one that matched (`totp_algo`, audited with `auth.mfa_enable`). Sign-in then accepts codes of that algorithm only. Accounts enrolled before the algorithm was stored keep SHA-1.
* **Verification:** ±1 time step is allowed for clock skew. Comparison is constant-time.
* **Replay protection:** the last accepted time step is stored per user (`totp_last`), and the same or an older step is refused. A sniffed code cannot be reused.
* **Rate limit:** MFA attempts are rate-limited per user.
* **Policy:** `auth.require_mfa_roles` forces enrolment. Users in those roles cannot disable MFA. Admins can reset another user's MFA (audited).
* **OIDC:** when `trust_mfa_claim` is set, an IdP `amr` claim (`mfa`, `otp`, `hwk`, …) satisfies the MFA requirement.

### Forgotten passwords and invitations

* **Availability:** only when `mail.host` is configured and password login is on. Otherwise the endpoint answers `404 disabled` and the login page shows no link.
* **Tokens:** a link carries `selector.verifier` (96 + 256 random bits). The database stores the selector and a SHA-256 hash of the verifier; the verifier is compared in constant time. A database leak yields no usable links, and neither tokens nor hashes are logged or audited.
* **Lifetime and use:** reset links expire after `auth.password_reset_ttl` (30–60 minutes), invitations after `auth.invite_ttl`. A link works exactly once: consumption is a single conditional `UPDATE … WHERE used_at=0 AND expires_at>now`, so concurrent requests cannot both succeed. A new link replaces older ones of the same kind, and setting the password (by link, by the user or by an admin) or disabling the account invalidates every outstanding link. Used and expired links are purged by the maintenance job.
* **Effect:** a successful reset sets the password, clears the lockout counter and revokes **all** of the user's sessions. MFA is not bypassed: the next sign-in still asks for the second factor. A password that fails the policy does not consume the link.
* **No enumeration:** the request answers `202` immediately and identically for every well-formed address; the lookup, token and e-mail happen in a bounded background job, so response content and timing are independent of whether the account exists. Only enabled accounts that can sign in with a password get e-mail (not SSO-only accounts).
* **Abuse limits:** per IP (`rate_limit.login_per_minute_per_ip`, shared by the request and the reset endpoints) and per address (3 e-mails per 15 minutes, always on, silently: the answer stays `202`). Both endpoints require a same-origin request like login.
* **Link handling:** the token is in the URL fragment (`/reset-password#token=…`), which browsers never send to the server or in `Referer`; the page removes it from the address bar on load.
* **E-mail transport:** STARTTLS is mandatory in `starttls` mode (no downgrade), certificates are verified, credentials are never sent unencrypted to a remote host, header fields are checked for line breaks, and messages contain no tracking pixels or remote content. Delivery happens in the background with bounded concurrency; failures are logged with the recipient's domain only.

### Return address after sign-in

A page that needs a signed-in user sends the browser to `/login?next=<path and query>`, so the user comes back to the same page, query included (for example a Google Drive **Open with** link, `/import/google?state=…`). Because `next` comes from the address bar, it is checked as an open-redirect risk, on the login page (`web/src/lib/returnpath.ts`) and again on the server for single sign-on (`internal/server/returnpath.go`), with the same rules:

* It must be a path on Plenum's own origin: it starts with exactly one `/`, has no scheme or host, and resolves to the page's origin.
* At most 2048 characters of printable ASCII: no spaces, control characters, backslashes or raw Unicode. The decoded path may not contain `//` or `\` (so `/%2F%2Fevil` is refused), and nothing may decode to a control character (no encoded line breaks).
* The fragment is dropped and `/login` itself is refused. Anything else falls back to `/dashboard`.

Password login and the MFA steps keep the checked address on the page. For OIDC and SAML, the login page passes it to `/start?next=`; the server checks it and stores it in that login attempt's HMAC-signed state cookie, never in the `state` or `RelayState` sent to the identity provider. After the callback it is read only from the verified cookie and checked once more, so neither the IdP's response nor a changed cookie can move it. A failed SSO login returns to the login page with the same `next`.

### OIDC

* Authorization code flow with **PKCE S256**, a **nonce**, and a random **state**. The state, nonce, PKCE verifier, a 10-minute expiry and the [return address](#return-address-after-sign-in) are kept in an HMAC-signed, `HttpOnly`, `SameSite=Lax` cookie scoped to `/api/v1/auth/oidc`. The server stores no state, and the cookie is deleted on callback.
* ID tokens are verified by `go-oidc`: signature via JWKS, issuer, audience and expiry. The nonce is then compared.
* **Identity:**
  * An `email` claim is required. `email_verified: false` is refused, and `allowed_domains` is enforced.
  * The subject key is `issuer|sub`.
  * The role is re-derived from `role_mapping` on **every** login (the highest privilege wins), so removing someone from an IdP group takes effect at their next login.
  * The first SSO login links to an existing local account with the same e-mail only if `auth.oidc.link_by_email` is true (the default) and that account is not already linked to a different subject. See [THREATMODEL.md](THREATMODEL.md) for the residual risk.

### SAML 2.0

Plenum is a SAML service provider for SP-initiated login: an AuthnRequest over HTTP-Redirect and a Response over HTTP-POST to `/api/v1/auth/saml/acs`. IdP-initiated (unsolicited) responses, artifact binding and single logout are **not** supported. Signature checking uses `russellhaering/goxmldsig` with `beevik/etree`; everything else is Plenum's own code.

* **Metadata:** the IdP's entity ID, SSO endpoint and signing certificates come from `idp_metadata_file`, or from `idp_metadata_url` (https only). The URL is fetched only at startup and every `metadata_refresh`, never because of a request. Fetches have a 10 s timeout, a 1 MiB limit, TLS ≥ 1.2, at most 3 https-only redirects, and at most one retry a minute while no copy is loaded. A failed refresh keeps the last good metadata and shows the error in **Admin → Overview**. Several signing certificates are accepted at once, so the IdP can roll over its certificate. Metadata signatures and `validUntil` are not checked: protect the file, or rely on TLS to the IdP's URL.
* **Request state (login CSRF and replay):**
  * `/start` creates a random request ID (160 bits) and stores it in the database for 10 minutes. It sets an HMAC-signed, `HttpOnly`, `Secure`, `SameSite=None` cookie at `/api/v1/auth/saml` that binds the request ID, a random RelayState, the expiry and the [return address](#return-address-after-sign-in).
  * The ACS requires the cookie, compares RelayState in constant time, requires the Response's and the SubjectConfirmationData's `InResponseTo` to be that request ID, and **consumes** the stored ID (single use).
  * The assertion ID is also recorded until it expires (keyed by `sha256(issuer, ID)`), so a captured assertion cannot be replayed even with a fresh request.
  * The ACS takes no CSRF token, because the IdP's page posts it cross-site; the bindings above replace it. It shares the login rate limit per IP.
* **Parsing before trust:**
  * Responses are limited to 256 KiB.
  * The XML is refused if it has a DOCTYPE, an entity declaration, other directives or processing instructions, duplicate attributes, more than 48 levels of nesting, more than 20 000 elements, or duplicate `ID` values.
  * Text values (issuer, NameID, audience, status, attribute values) must be plain text: a comment or child element inside them is refused. This closes the comment-truncation attack (`user@corp.example<!---->.evil.example`).
* **Signatures (XSW defence):**
  * The Response or the Assertion must be signed with RSA or ECDSA using SHA-256, SHA-384 or SHA-512. SHA-1 and DSA are refused, and so is a digest method other than those three.
  * Only the transforms enveloped-signature and (exclusive) C14N are accepted. Each signature must reference its own parent element by ID, and every element may carry at most one signature.
  * The document may contain exactly one Assertion, and it must be a direct child of the Response. A second assertion anywhere, including inside `Extensions` or another element, is refused.
  * Plenum reads claims only from the element that goxmldsig returns after canonicalisation and verification, never from the original tree. When only the Response is signed, the Assertion is taken from inside the verified Response.
  * Each configured IdP certificate is tried as a one-certificate trust store. Certificate validity dates are checked against the current time.
* **Validation:**
  * The Response must have `Version="2.0"`, `Destination` equal to the ACS URL, the IdP's `Issuer` (on the Response if present, and always on the Assertion), and status `Success`.
  * The Assertion needs exactly one plain `NameID` and a `bearer` SubjectConfirmation whose `Recipient` is the ACS URL, whose `InResponseTo` is the request ID and whose `NotOnOrAfter` is in the future.
  * Every `AudienceRestriction` must contain the SP entity ID. `NotBefore`, `NotOnOrAfter` and `SessionNotOnOrAfter` are enforced with `clock_skew` (default 2 minutes, at most 5).
  * `require_authn_context` refuses a login whose `AuthnContextClassRef` is not listed; Plenum also asks the IdP for one of them (`Comparison="exact"`).
* **Encrypted assertions (optional):** these need `sp_cert_file`/`sp_key_file`. Key transport must be RSA-OAEP; RSA PKCS#1 v1.5 is refused because of padding-oracle attacks. Content encryption may be AES-GCM, or AES-CBC only when the surrounding Response is signed. The decrypted assertion must itself be signed, or be inside a signed Response.
* **Identity:**
  * The subject key is `saml|<issuer>|<NameID>`. For transient NameIDs, which change on every login, it is `saml|<issuer>|email:<email>` instead. Keys longer than 300 characters are hashed.
  * An e-mail attribute is required. `allowed_domains`, `link_by_email`, the account linking rules and "the highest mapped role wins" work as for OIDC.
  * `mfa_authn_contexts` lists the AuthnContextClassRef values that count as MFA for `require_mfa_roles`. Without a match, Plenum asks for its own TOTP code.
* **Errors:** the browser only sees a generic reason in the redirect (`sso_state`, `sso_expired`, `sso_replay`, `sso_failed`, `sso_unavailable`, `sso_account`, `sso_disabled`). The detailed reason (for example `signature`, `audience`, `destination`) goes to the audit log as `auth.login` with `method: saml`.
* **SP key:** `sp_key_file` is read at startup. Use a dedicated key pair for SAML, not the TLS key.

### SCIM provisioning

`/scim/v2/` lets an IdP (Entra ID, Okta, Keycloak with a SCIM plugin, and others) create, update, deactivate and delete operator accounts and groups.

* **Authentication:**
  * Each client has a named bearer token from `scim.tokens`, of at least 32 characters; use `token_file` to supply it. Plenum stores only SHA-256 hashes in memory and compares every configured hash in constant time.
  * Cookies are never consulted, so CSRF does not apply.
  * A wrong token gets `401` and is audited as `scim.auth`. After 10 failures a minute from one IP, that IP gets `429`.
  * Valid tokens have their own rate limit (`scim.requests_per_minute`), separate from the operator API.
* **Audit:** every change is audited with the actor `scim:<token name>`: `scim.user.create`, `.update`, `.deactivate`, `.delete`, `.role`, and `scim.group.create`, `.update`, `.delete`.
* **Deactivation:**
  * `active: false`, or `DELETE` with `delete_mode: deactivate`, disables the account and immediately deletes its sessions and e-mail links; phone-remote links stop working because they are refused for disabled accounts. The next request with an old cookie gets `401`.
  * An already open live WebSocket or SSE presenter connection is not cut. It ends at its next reconnect.
* **Roles:**
  * Roles come only from `group_role_mapping` (group display name → role) and `default_role`. A SCIM client cannot set a role directly; the `roles` attribute is read-only.
  * When group mapping is configured, the SCIM role also wins over the SAML/OIDC role mapping for SCIM-managed users.
  * The last enabled administrator can never be demoted, deactivated or deleted through SCIM.
* **Input:**
  * Bodies are limited to 1 MiB and must be `application/scim+json` or `application/json`.
  * Filters have their own parser (at most 2048 characters, depth 16, 64 terms) and are evaluated in memory, never turned into SQL.
  * Lists return at most 200 resources a page.
  * Errors use the SCIM error schema and never contain internal details.
* **Passwords:** a `password` attribute is accepted and ignored. Provisioned users sign in with SSO, or by "Forgot password?" when local login is on.

## RBAC

Permissions are defined in `internal/auth/rbac.go`:

| Permission | admin | presenter | analyst |
|---|:-:|:-:|:-:|
| `presentation.create` | ✓ | ✓ | |
| `presentation.read.own` | ✓ | ✓ | ✓ |
| `presentation.read.any` | ✓ | | ✓ |
| `presentation.write.own` | ✓ | ✓ | |
| `presentation.write.any` | ✓ | | |
| `presentation.present.own` | ✓ | ✓ | |
| `presentation.present.any` | ✓ | | |
| `results.read.own` | ✓ | ✓ | ✓ |
| `results.read.any` | ✓ | | ✓ |
| `media.upload` | ✓ | ✓ | |
| `users.manage` | ✓ | | |
| `audit.read` | ✓ | | |
| `system.overview` | ✓ | | |
| `system.settings` | ✓ | | |
| `template.publish` | ✓ | configurable | |
| `template.manage` | ✓ | | |
| `catalogue.review` | ✓ | configurable | |
| `legal.hold` | ✓ | | |

* `CanOnPresentation` grants an action when the role has the `.any` permission, or when the user owns the presentation and the role has the `.own` permission.
* Access to someone else's presentation returns `404`, not `403`, so presentation IDs cannot be enumerated.
* Dashboard folders are strictly personal, for every role: another user's folder answers `404`, and filing into a foreign folder is refused like an unknown one. Filing needs read access to the presentation; tags need write access. Tag listings only cover presentations the caller may list.
* `template.publish` (publish to the organisation gallery and the organisation scope of the content catalogue) and `catalogue.review` (approve catalogue items) can additionally be granted to other roles with `rbac.grants` in the configuration ([CONFIG.md](CONFIG.md#rbac)). They are the only grantable permissions: the configuration is refused for anything else, so a copied snippet cannot hand out administration rights. `template.manage` (feature and unpublish anyone's template, manage every organisation catalogue item) stays admin-only.
* `system.settings` (**Admin → Settings**, the server configuration) belongs to the global `admin` role only: it cannot be granted, and unit administrators never have it. See [Server settings](#server-settings-in-the-admin-interface).
* Route-level permission denials are audited as `access.denied`.
* Admin safety rules: you cannot demote, disable or delete yourself, and the last enabled admin cannot be removed.

### Units, groups and delegated administration

Large organisations (a municipality with many schools, a university with departments) can delegate user administration without handing out the global `admin` role.

* **Organisational units** form a tree at most 5 levels deep (`auth.MaxUnitDepth`). Each user has at most one home unit (`user_units`); a presentation belongs to its owner's unit. Only global admins create, rename, move and delete units (deleting needs an empty unit) and appoint unit admins.
* **Unit admins** (`unit_admins`, user × unit) manage their units *and all units below them*, and nothing else. Their scope is computed per request from the tree; every decision about another account goes through `auth.CanAdminUser(actor, target, action)`:
  * they can list, create, invite, disable and enable users, reset MFA, rename users and move them between units in their scope, and change roles up to `presenter` or `analyst` (`auth.CanAssignRole`): never to or from `admin`;
  * they cannot touch themselves, administrators, users without a unit, users outside their scope, or another unit admin whose own scope reaches outside theirs (so nobody can lock out a peer of a wider scope);
  * they cannot set passwords (only send invitation links) or delete accounts, which remain global (`users.manage`);
  * they manage groups in their units, but not organisation-wide groups;
  * they get read access (`read`, `results`) to presentations owned by users in their scope (`auth.Subject.UnitScope`), never write, present, share or delete.
* **Out of scope is invisible.** A user, group or unit outside the caller's scope answers `404`, like a missing one; an in-scope action that is not allowed (a role above the ceiling) answers `403` and is audited as `access.denied`. Calling an admin route without administering anything is `403` plus `access.denied`. The exhaustive test `TestOrg_SecurityRBACMatrix` runs every user action for a global admin, a school admin, a district admin, a plain presenter and a presenter of another school against targets in, above, beside and below their scope.
* **Groups** belong to a unit or are organisation-wide (global admins only) and contain operator accounts. A presentation can be shared with a group as viewer, moderator, editor or co-owner (`presentation_group_access`). Each member gets the *strongest* of their own grant and their groups' grants, still capped by their global role, through the same `auth.Allowed` decision. Group search for the share dialog needs 2 characters, returns at most 10 groups with name and member count only, and shares the per-user sharing rate limit.
* **Limits:** 2 000 units, 5 000 groups, 5 000 members per group, 2 000 unit-admin assignments, 50 group grants per presentation, names ≤ 120 characters.
* Group storage sits behind the small `store.GroupDirectory` interface, so a directory sync (for example SCIM) can feed it later; see [ARCHITECTURE.md](ARCHITECTURE.md#units-groups-and-directory-sync).

## Sharing presentations

A presentation can be shared with individual colleagues (accounts on the same instance) as **viewer** (read it, see and export results, duplicate it into their own presentations), **moderator** (viewer + moderate Q&A: approve, answer, label, assign and merge questions and keep the follow-up list, without editing, presenting or controlling the session), **editor** (viewer + moderator + edit and present) or **co-owner** (editor + share with others, delete the presentation, erase its results). Grants live in the `presentation_access` table.

* **One central decision.** Every presentation route loads the presentation through `loadPres`, which builds an `auth.Subject` (global role, caller, owner, share role) and asks `auth.Allowed(subject, action)`. No handler compares owner IDs itself. The actions are `read`, `write`, `present`, `results`, `delete`, `share` and `moderate`; `delete` and `share` map to the `presentation.write.*` permissions and `moderate` to `presentation.present.*` for owners and admins.
* **Roles cap grants.** A grant never gives more than the grantee's global role allows on their own presentations: an analyst can only be a viewer, since moderating needs the presenter role (the API refuses higher grants with `422`, and a higher grant inserted by other means is still capped). Removing someone's role therefore also limits what shared presentations let them do.
* **Who manages access.** The owner, co-owners and admins (`presentation.write.any`). Anyone may remove their own grant. Owners cannot be added to their own access list, and you cannot change your own grant.
* **No existence leaks.** Callers who may not perform an action get `404`, exactly as for presentations that do not exist. An exhaustive test (`TestAuthz_PresentationRoutesMatrix`) checks every presentation route against owner, admin, analyst, an unrelated presenter, the four share roles and over-granted analysts. Moderators are checked explicitly against live control, the remote, projector settings, editing, sharing, retention and deletion.
* **Lifecycle.** Deleting a presentation deletes its grants; deleting a user deletes their grants. Disabled accounts cannot sign in, so their grants are inert, and they are shown as disabled in the share dialog.
* **Account enumeration.** To share, presenters must be able to find colleagues, which unavoidably reveals that an address has an account. Plenum keeps that to what sharing needs:
  * only roles that can share (`presentation.write.own`) can search; analysts and participants cannot;
  * the search needs at least 3 characters and returns at most 8 enabled accounts whose address, name or a later word of the name starts with the query, never the caller, with only ID, e-mail and name (no role, status or login times);
  * `sharing.user_search: exact` turns suggestions off, so only someone who already knows a full address can confirm it exists;
  * searches and share attempts share a per-user rate limit (60/minute, burst 30), so bulk harvesting is slow and visible in the audit log (`share.*`);
  * an unknown address and a disabled account give the same `404 no_user`;
  * the share dialog's `@name` syntax and bulk sharing (`POST …/access/bulk`, at most 20 names or addresses) resolve names through the same search with the same rules, so they reveal nothing the suggestions would not: candidates for an ambiguous name are the search's own results (at most 8), a two-letter name (`@bo`) only matches an address before the `@` or a first name exactly, `exact` mode refuses names (`email_required`), and every token costs one unit of the same per-user rate limit, so a bulk request is never cheaper than the same number of searches. Each resulting grant is checked and audited exactly like a single share.

  Operators who consider the staff directory sensitive should use `exact`.

### Collaborative editing and the template gallery

* **Same decision, same answers.** Patches need write access, presence needs read access, both through `loadPres`; a user without access gets `404` on `PATCH`, the presence snapshot, the heartbeat and both presence streams. Viewers join presence in view mode and cannot take leases or patch. `PATCH` and the heartbeat are CSRF-protected like every other state-changing route; the presence WebSocket checks `Origin`.
* **Revocation.** Presence streams re-check access every 20 s and close when it was revoked; heartbeats are checked on every call. Members and leases expire on their own (90 s / 20 s).
* **What presence reveals.** Only to people who can already read the presentation: the display names of others who have it open, which slide they are on and whether they are editing. No e-mail addresses or roles.
* **Soft locks never block.** A lease is advisory, so a stuck or malicious lease cannot lock anyone out; conflicts are detected by revision, never by lease.
* **Bounded.** Patches are limited like documents (2 MiB, 200 slides), heartbeats to 1 KiB, rooms to 50 members, and presence streams count towards `server.max_streams` and the WebSocket per-IP limit.
* **Gallery.** Publishing needs `template.publish` and share access to the source (so a viewer cannot publish someone else's deck); denials are audited. Templates are snapshots of slides and settings only: results, participants, grants, folders, tags and the join code are never copied, and using a template creates a presentation through the normal create path. Images are referenced, and only `/media/<id>` images that exist can be published. Other people's templates cannot be unpublished (`404`) without `template.manage`. At most 500 templates.
* **Content catalogue.** Every item has a scope (personal, unit or organisation) and the decisions live in pure functions (`internal/auth/catalogue.go`) with table tests: personal items belong to their owner; unit items are managed by unit admins of the unit or an ancestor and read by the unit's members and sub-units; organisation items are published with `template.publish` and managed with `template.manage`. Items a caller may not see answer `404`; seeing without managing answers `403` (audited). People who only use an item get its latest approved version, never drafts, and nothing once it is retired. Approvals need `catalogue.review` (or unit admin rights for unit items), only the latest version can change status (a stale version answers `409`), and every status change is audited, with self-approval marked. Administrators can restrict insertion and random draws to approved items. Sharing slides with a unit or the organisation needs share access to the source presentation (read access is enough for a personal copy). Saved content is cleaned like an import (no skip logic, hidden flags or provenance; images must exist), and search terms are matched against an index table with bound parameters. Statistics are aggregates over stored answers (no names, no individual answers), withheld below `privacy.min_group_size`, and follow retention: deleting a presentation or a user removes their usage records and personal items.

## Sessions, CSRF and headers

* **Session token:** a 256-bit random token in the `plenum_session` cookie (`HttpOnly`, `SameSite=Strict`, `Secure` when `cookie_secure`). The database stores only its SHA-256 hash, so a database leak does not yield usable sessions.
* **Session lifetime:**
  * Sessions expire after `session_ttl`, and expired sessions are purged.
  * A password change revokes all other sessions. Disabling a user or resetting their password or MFA revokes all of that user's sessions.
* **CSRF:**
  * Each session has its own CSRF token, which must be sent as `X-CSRF-Token` on every state-changing operator request.
  * The `Origin` header, when present, must equal the host or `public_url`.
  * Login is protected by the Origin check.
  * Participant mutations require the `X-Participant` header. That header can never be sent cross-site without a CORS preflight, which Plenum does not grant.
* **Headers on every response:**

```
Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline' [font origins];
  img-src 'self' data: blob: [image origins]; font-src 'self' data: [font origins]; connect-src 'self';
  media-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self';
  frame-ancestors <server.frame_ancestors>; manifest-src 'self'; worker-src 'self'
X-Content-Type-Options: nosniff
Referrer-Policy: strict-origin-when-cross-origin
Permissions-Policy: camera=(self), microphone=(), geolocation=(), payment=(), usb=(), interest-cohort=()
Cross-Origin-Opener-Policy: same-origin
Cross-Origin-Resource-Policy: same-origin
Strict-Transport-Security: max-age=63072000; includeSubDomains   (when server.hsts)
X-Request-Id: <random>
```

* **Camera:** `camera=(self)` lets the join page's *Join with QR code* scanner use the phone's camera; frames from other origins (including video embeds) get none. The scanner asks only after the button press, stops every track when it closes, finds a code or the page is hidden, and opens only join links of this server (see [Join with QR code](#join-with-qr-code)).
* **Video embeds:** the policy has no `frame-src` until an operator enables a video provider in `media.video.embeds`; then it gets `frame-src 'self'` plus exactly the enabled origins (`https://www.youtube-nocookie.com`, `https://player.vimeo.com`, `https://<peertube host>`). PeerTube hosts are validated as plain DNS names at start-up, so configuration cannot inject CSP directives. Embeds are sandboxed iframes (`allow-scripts allow-same-origin allow-presentation`), never autoplay, and on phones load only after the participant taps; saving a slide with an embed from a provider that is not enabled is refused.

`script-src 'self'` forbids inline and injected scripts. `'unsafe-inline'` is allowed for styles only, because the UI sets dynamic CSS custom properties for themes and branding.

### Content Security Policy per route

`server.frame_ancestors` defaults to `'none'`: no page of the app can be framed (clickjacking). Only these routes differ, and only in `frame-ancestors` and `script-src`:

| Route | `frame-ancestors` | Extra `script-src` | Other |
|---|---|---|---|
| `/embed`, `/embed/…` | `'self'` + `integrations.frame_ancestors` | – | Read-only big screen; no cookie needed |
| `/embed/lti`, `/embed/j/…` with `lti.enabled` | additionally the issuer, authorization and frame origins of every enabled LTI platform | – | `form-action` also allows those origins (deep linking response) |
| `/lti/register` (dynamic registration result) | the origin of the platform's OpenID configuration | `'self'` only | `default-src 'none'` |
| `/integrations/powerpoint/…` | `'self'` + `integrations.frame_ancestors` | `https://appsforoffice.microsoft.com` (Office.js, required by Microsoft, not pinnable) | – |
| `/integrations/teams/…` | `'self'` + `integrations.frame_ancestors` | exactly `https://res.cdn.office.net/teams-js/2.60.0/js/MicrosoftTeams.min.js`, loaded with SRI | – |
| `/integrations/zoom/…` | `'self'` + `integrations.frame_ancestors` | – (Zoom Apps SDK self-hosted) | `Strict-Transport-Security` always (Zoom requirement) |
| `/s/<token>` (result links) | `server.frame_ancestors`, or the embed policy when the link allows embedding and `integrations.embed.enabled` | – | `Referrer-Policy: no-referrer`, `X-Robots-Tag: noindex`, path redacted in logs |
| `*.zip`, Google Slides sources | `'none'` | – | `default-src 'none'; sandbox`, `Content-Disposition: attachment` or `text/plain` |

The vendor scripts run only on their own pages, which hold no session and talk to the API with the embed or remote token only. The main app makes no third-party requests.

### Join with QR code

The participant join page can read the join QR code on the big screen with the phone's camera (`web/src/lib/qrscan.ts`). It decodes with the browser's `BarcodeDetector` where available and otherwise with jsQR, loaded as a separate chunk only when the scanner opens. Everything happens in the browser; no picture leaves the phone.

* **Only this server's join links.** A decoded text is followed only when it is a bare join code, or an `http(s)` link whose host is the app's own origin or the host of `server.public_url` and whose path is a join route (`/j/CODE`, `/join/CODE`, `/embed/j/CODE`, `/CODE`) or a QR join link (`/q#TOKEN`). The page then opened is rebuilt from the code or token alone (`/j/CODE` or `/q#TOKEN`), never taken from the QR text, so query strings, extra path segments, user info, other hosts, encoded characters and `javascript:`/`data:` URLs cannot lead anywhere (tested in `web/tests/qrscan.test.ts`). Anything else is shown as text with a note that it was not opened.
* **Camera.** Requested only after the person presses *Join with QR code*, video only with the rear camera preferred, and stopped (every track) when the dialog closes, a code is found, the page is hidden or left. Browsers offer the camera only on HTTPS or localhost; the dialog says so instead of failing silently. Typing the code always stays available in the dialog.

### Embed links

Embed links (`/embed#<token>`) follow the phone-remote design: HMAC-signed with their own purpose (`embed`), expiring (`integrations.embed_ttl`), bound to a per-presentation generation that **Revoke all embed links** rotates (persisted, separate from the remote generation), and re-checked on every request (user exists and is enabled, may present the presentation, presentation not archived). They are **read-only**: the server sends a redacted screen frame (no speaker notes, no next slide, no unrevealed correct answers, results only when shown, only visible Q&A). The token is kept in the URL fragment and then in `sessionStorage`, so it is not sent to the server in URLs, logged or leaked by `Referer`. Creating and revoking require the present permission and CSRF and are audited. A link pasted into a public page is visible to everyone who can see that page: treat it like the join code plus the big screen.

### Result sharing links

Result links (`/s/<token>`) give people without an account read-only access to the aggregate results the creator chose (see [USAGE.md](USAGE.md#sharing-results)). Design:

* **Token:** 256 random bits; the database stores only its SHA-256, so the link is shown once. The recipients' page sends it to the API in the `X-Share-Token` header, never in a query string. Responses carry `Referrer-Policy: no-referrer`, `X-Robots-Tag: noindex` and `Cache-Control: no-store`, and the access and panic logs write the page path as `/s/[redacted]`.
* **Who can create:** the `share_results` action (owner, co-owner, editor, `results.read.any`); viewers and moderators cannot. Create and revoke need a session and CSRF and are audited (`result_share.create`, `result_share.revoke`); the first view is audited as `result_share.first_view` with the recipient's address.
* **Re-checked on every view:** link not revoked, not expired, snapshot not erased; presentation exists and is not archived; creator exists, is enabled and still has `share_results`. Anything else gives a friendly `410` page.
* **Content:** aggregates only, built like reports: live data through the audience projection (no unrevealed correct answers, only visible text entries and themes, Q&A only visible or answered with public replies, no nicknames, labels or assignees), stored sessions through the analytics index; pin positions and form free text are dropped; small-group suppression and the breakdown threshold apply. The label, presentation id, creator and session ids are not sent.
* **Framing:** not frameable unless the creator allowed embedding and `integrations.embed.enabled` is on, then with the embed `frame-ancestors`; the page also refuses to render in a frame otherwise.
* **Limits:** 60 views a minute per address (burst 20) when rate limiting is on, 50 active links per presentation, an 8 KiB request and a 4 MiB snapshot.

### Scheduled sessions

Schedules ([USAGE.md](USAGE.md#scheduled-and-recurring-sessions)) open and close sessions without a request, and send e-mail to addresses that are not accounts. Design:

* **Who can change them:** *present* on the presentation for every write (save, delete, pause, resume, skip, restore, recipients), with CSRF; *read* to see the schedule. A relative start also needs *present* on the presentation it depends on. All changes are audited; recipient changes with counts only.
* **The scheduler** acts with no user: it only opens and closes the scheduled presentation itself, never one that is archived, in the trash or deleted, and records `schedule.open`, `schedule.close` and `schedule.missed`.
* **Recipients** are stored separately from participants and answers (`schedule_recipients`) and are never part of results, exports or analytics. At most 500 per schedule and 100 per request; invitations are rate-limited per user and all schedule e-mail is paced per node. Nothing is sent without `mail`.
* **Links in e-mails:** a calendar link and an unsubscribe link, each an HMAC over the recipient id with its own purpose. The unsubscribe token travels in the URL fragment and needs a same-origin `POST` from the page; the calendar endpoint sends `Referrer-Policy: no-referrer` and `X-Robots-Tag: noindex`. Both endpoints are rate-limited per address, and removing the recipient revokes both. The calendar token is in a query string (calendar apps need a plain URL), so it can appear in proxy logs; it reveals only the times, title and join link.

### Present in Plenum (server-side downloads)

`POST /api/v1/present-from` is the only feature that makes the server fetch a URL a user supplies, so it is restricted against SSRF (`internal/integrations/fetch.go`): https on port 443 only, no IP literals or user info, the host and every redirect (at most 5) must be in `integrations.present_from.allowed_hosts`, every resolved address must be public unicast (loopback, private, link-local and cloud metadata, CGNAT, ULA, multicast, documentation and reserved ranges are refused), the connection goes to the checked address (no DNS rebinding), environment proxies are ignored, and size and time are bounded. The answer is parsed only as PowerPoint, never echoed. Requests need `presentation.create` and CSRF, are rate-limited per user and audited with the host and outcome.

### Signed-in Google import

The signed-in Google Slides import (`integrations.google`, off by default; see [INTEGRATIONS.md](INTEGRATIONS.md#signed-in-google-import)) uses the OAuth 2.0 authorization code flow with PKCE (S256) and `access_type=online`. The state is 256 random bits, stored only as a SHA-256 hash in `oauth_states` with the user and login session, taken once, valid for 10 minutes, at most 20 pending per user. Google redirects to the web app (`/import/google`), which posts code and state through the authenticated, CSRF-protected API, so a forged or replayed callback, or one from another login session, is refused. The access token is used in memory for one export and revoked; no refresh token is requested and nothing from Google is stored except the imported deck. Requests to Google go through the SSRF-safe downloader with a Google-only host list, and the token is not forwarded across hosts. The client secret can come from a file or an environment variable and is redacted from the configuration view. Starts are rate-limited per user and every step is audited (`google_import.start`, `.finish`, `.fetch`, `presentation.google_import`). Threats: [THREATMODEL.md](THREATMODEL.md) AB85–AB87.

### Integration set-up checks and status probe

`GET /api/v1/admin/integrations/checks` (system administrators) reads the configuration, the TLS certificate being served (and looks at the certificate files for a renewal), and the packages built in memory; it makes no network request. The two optional tests (`POST …/checks/{check}/test`) have fixed targets (the server's own `public_url` health check and Google's token endpoint with a code that cannot work), a 5 s timeout, need CSRF and are audited. `GET /api/v1/integrations/status` is public and cookie-less (`Access-Control-Allow-Origin: *`) so the add-ins and the Google Slides add-on can show clear states; it returns only on/off flags and, for a join code, whether the presentation runs, with the same rate limits as joining (AB88, AB89).

### Learning platforms (LTI 1.3)

With `lti.enabled`, learning platforms an administrator registered can launch Plenum ([INTEGRATIONS.md](INTEGRATIONS.md#lms-lti-13)). Plenum has not been through 1EdTech conformance certification.

* **Launch validation.** The OIDC login initiation is accepted only for a registered, enabled platform (issuer and client id), a registered deployment and a `target_link_uri` on Plenum's own origin. State and nonce are random, stored server-side for 10 minutes and single-use; the state is also bound to the browser by the `plenum_lti_state` cookie (`SameSite=None; Secure; HttpOnly; Partitioned`, path `/lti/`), so a launch posted from another browser (login CSRF) fails. The id_token is verified with go-oidc and the platform's JWKS (cached, an unknown `kid` refetched at most every 30 s, 256 KiB limit) with asymmetric algorithms only (`none` and HS256 are refused), then `iss`, `aud` (and `azp` when there are several audiences), `exp`, `iat` (2 minutes of skew, at most 10 minutes old), `nonce`, `deployment_id`, the LTI version `1.3.0`, the message type and its required claims and identifier lengths are checked. The nonce is recorded once per issuer, so a replayed token is refused even with a fresh state. The token is at most 64 KiB.
* **No cookie fallback by design.** When a browser blocks the partitioned state cookie, Plenum does not fall back to unbound state (which would allow login CSRF) or to the platform-storage `postMessage` extension (not implemented): it offers to repeat the login in a new top-level window.
* **Tickets instead of sessions in the iframe.** A successful launch redirects with a single-use ticket in the URL fragment (not sent to servers or logged, 5 minutes). Learners exchange it for a participant token bound to the presentation and their pseudonym, signed with a key of its own purpose, so ordinary participant tokens are refused on LMS-only presentations and LTI tokens work only there. Teachers get a context token (2 hours, header `X-LTI-Context`) that only lists their presentations, links one to the course activity, returns a deep linking response or mints a single-use hand-off ticket (2 minutes) for a new window. The session cookie stays `SameSite=Strict`; `POST /api/v1/lti/signin` checks the same origin.
* **Accounts.** Teacher accounts are found by a keyed hash of (platform, platform user id). A first launch links to an existing account by e-mail only when both the registration and `auth.oidc.link_by_email` allow it, never to an administrator or a disabled account; otherwise a presenter account is created in the platform's unit. Roles come only from the course membership roles (Instructor, Teaching Assistant, Content Developer, Administrator of the context), never from institution roles, and grant at most the registration's `instructor_access` on presentations linked to that course. Deep linking requires a teacher role.
* **Deep linking.** The return URL must be on an origin of the registered platform. The response is signed with the tool key (RS256, `kid` in the JWKS), audience the platform issuer, 5 minutes. The custom parameter that ties the new activity to a presentation is HMAC-signed and bound to the platform, so a teacher cannot point a course link at someone else's presentation by editing it.
* **Tool keys.** RSA-2048 key pairs are generated by Plenum, stored sealed with AES-256-GCM under a key derived from the master secret (the key id as additional data) and cached in memory for a minute. Rotation activates a new key immediately and keeps the old public key in the JWKS for `lti.key_overlap`; a key sealed under a replaced master secret is retired and replaced automatically.
* **Services.** AGS and NRPS calls use OAuth 2 client credentials with a signed JWT assertion (5 minutes, unique `jti`), tokens cached until shortly before they expire, responses size-limited, roster paging restricted to the platform's origin and 20 pages. Grade delivery retries with backoff and records the platform's error (truncated) for the teacher.
* **Framing.** Only `/embed/lti` and `/embed/j/<code>` allow the origins of enabled platforms in `frame-ancestors` (and in `form-action` for the deep linking post); every other route keeps `'none'`.
* **Privacy.** See [Privacy and GDPR](#privacy-and-gdpr): minimal claims, names and e-mail addresses only with the per-platform opt-in, the roster never stored.
* **Rate limits and audit.** Login initiation, launches, relogin, dynamic registration and the launch API share a per-IP limit (`lti.launches_per_minute_per_ip`). Registration changes, key rotation, teacher launches, failed launches with the reason, account creation and linking, grants, deep linking, grade queueing and delivery, and roster reads are audited.

## Participants: anonymity and abuse resistance

By default participants do not log in (the two opt-in exceptions, exam mode and LMS launches, are described below and under [Learning platforms](#learning-platforms-lti-13)). This is a product decision: every extra step loses a large share of the audience. Abuse resistance without accounts is a trade-off, made with these controls:

| Control | Effect |
|---|---|
| **Signed participant token** | HMAC-SHA256 over `presentation:participant`, using a key derived per purpose from the master secret. It cannot be forged or reused for another presentation. |
| **One answer per participant** | Responses are keyed by (slide, round, participant). Re-voting replaces the earlier answer; quiz answers are final. Word-cloud and open-text submissions are capped by `max_entries`. |
| **Token persistence** | The token is kept in the browser and re-presented on join, so reloading does not create a new voter. |
| **Join rate limit per IP** | Limits how fast a script can mint new identities. The default is high (1200/min) because many real participants share one NAT address. |
| **Per-participant limits** | Answers 60/min, questions 6/min, upvotes 60/min, reactions 120/min. |
| **Capacity limits** | `max_participants`, `max_open_text_per_slide`, `max_questions_per_session`, `max_streams` |
| **Moderation** | Profanity filter (mask or block), pre-moderation of Q&A and text, hide word, hide or delete entries |
| **Self-paced read-ahead** | In a self-paced survey the frame shared by all phones carries no questions; each phone gets only the questions it has reached plus two ahead along each of its branches (`POST /api/v1/live/{code}/ahead`), never correct answers before the reveal, so the whole survey cannot be read from the traffic in advance |

**Residual risk:** a determined attacker with many IP addresses can create many identities. Results of anonymous live polls should be treated as indicative, not as binding votes. For binding votes, use exam mode (below) or an authenticated tool. [THREATMODEL.md](THREATMODEL.md) discusses this further.

### Exam mode: participant sign-in

The first exception to "participants do not log in" is opt-in **per presentation**: `settings.participant_access: sso` (default `open`, which changes nothing: no redirect, no cookie, the same join page and QR flow). It is meant for exams and votes where each person may answer only once, and it needs `auth.oidc` to be configured.

* **Separate flow.** `GET /api/v1/participant/sso/start?code=` redirects to the identity provider with its own signed state cookie (state, nonce, PKCE verifier, presentation; 10 minutes). The provider returns to the normal OIDC callback, which routes the request by that cookie. No operator account, operator session or audit entry is created; the operator role mapping and `allowed_domains` do not apply.
* **Pseudonym only.** The IdP subject becomes `HMAC(key, presentation ID ‖ subject)` (a key derived from `auth.secret_key` for this purpose only, truncated to 80 bits). It is stable for one person within one presentation and unrelated across presentations. The participant ID *is* that pseudonym, so signing in again on another device continues the same answers. The e-mail address, name, groups and subject are discarded with the request; the table `participant_sso` holds only presentation ID, pseudonym, whether the policy admitted the person, and a timestamp. A test asserts that no column of any table contains the e-mail, name or subject.
* **Policy.** Optional `access_domains` (verified e-mail domain, exact match; up to 20) and `access_groups` (values of the IdP group claim, `auth.oidc.participant_groups_claim`; up to 20). If both are set, both must match. A refused sign-in is recorded as `allowed=false` under its pseudonym, and the participant sees "not allowed".
* **Enforcement.** Joining and every participant request of the presentation need a signed, `HttpOnly`, `SameSite=Lax` cookie bound to that presentation and pseudonym (`auth.oidc.participant_ttl`, default 8 h), and its participant ID must match the participant token. Without it the API answers `403 sso_required` (or `403 sso_unavailable` when OIDC is not configured).
* **Transparency.** Before redirecting, the join page says why sign-in is needed, which provider is used, what is shared (and what is not stored), the domain restriction, and links the privacy notice.
* **Rate limits.** The start route uses the per-IP join limit and the code-miss budget, like joining.

**Residual risk:** someone who has `auth.secret_key` *and* a list of IdP subjects can recompute the pseudonyms; protect the key like any other secret. The IdP itself learns that the person signed in to Plenum.

## Input handling

* **Strict JSON decoding:** a declared content type must be `application/json`. Unknown fields and trailing data are rejected. Body sizes are bounded per endpoint (`http.MaxBytesReader`). Decoder errors are truncated and never echo the input.
* **`textutil.Clean`:** every participant and operator text goes through it.
  * Invalid UTF-8 is dropped.
  * Control characters, zero-width characters, bidi embeddings, overrides and isolates (Trojan Source style spoofing), BOM, soft hyphen, Unicode tag characters, and private-use and surrogate code points are removed.
  * Whitespace is collapsed and the length is bounded in runes.
* **Profanity filter (`internal/moderation`):**
  * Built-in lists cover en, sv, nb, da and fi. Matching runs on a *folded* form: case is lowered; leetspeak (`0→o`, `1→i`, `3→e`, `4→a`, `5→s`, `$→s`, `@→a`, …), Cyrillic and Greek homoglyphs and full-width forms are mapped; accents are stripped except the Nordic letters; repeated letters are collapsed; separator tricks (`f.u.c.k`, `f u c k`) are joined.
  * Prefix entries are used sparingly to avoid false positives across languages (the "Scunthorpe problem").
* **Identifiers:** IDs from clients must match `[A-Za-z0-9_-]{1,32}`. Join codes must be 4–12 digits.
* **Media references:** URLs in slides must be `/media/<id>`, `/static/…` (no `..`) or `https://` without credentials or dangerous characters.
* **Imported documents:** go through the same `model.Normalize` as editor saves.
* **Conversion:** PPTX parsing guards against archive bombs. The input is ≤ 50 MiB, each slide XML ≤ 4 MiB *as actually decompressed*, the total ≤ 64 MiB, and XML nesting depth ≤ 256. The XML decoder is strict and resolves no external entities (Go's `encoding/xml` never does).

## Uploads and exports

* **Uploads:** images are validated by decoding their headers with Go's image decoders. PNG, JPEG and GIF are accepted, plus WebP (its VP8/VP8L/VP8X header is parsed for the canvas size), all with dimensions ≤ 12000 px and ≤ 60 megapixels. **SVG is refused**, because it can carry scripts.
* **Videos and captions:** video uploads are sniffed from their container header (MP4 `ftyp` major brand from an allow-list, WebM EBML `DocType`); anything else is refused with `415` and audited. Caption tracks must be UTF-8 WebVTT without NUL bytes, ≤ 512 KiB. Videos are bounded by `media.video.max_bytes` (default 50 MiB, 0 disables uploads), never transcoded or parsed further, and stored like images. They are served from a memory cache bounded by `media.video.cache_bytes`, with range support from the standard library (`http.ServeContent`).
* **Serving media:** images, videos and captions are served with `Content-Security-Policy: default-src 'none'; sandbox` and `nosniff`, with the content type stored at upload (never taken from the request).
* **QR codes:** generated SVGs are served with a sandboxed CSP.
* **CSV and XLSX exports:** cells starting with `=`, `+`, `-`, `@`, `|`, `%`, TAB or CR are prefixed with `'` to prevent formula injection (CSV injection). Numeric values are kept.
  * XLSX is written by a minimal writer that uses inline strings only: no macros, no external links.
  * Characters that are illegal in XML are removed, and cells are capped at Excel's 32767 characters.
* **Pseudonymised participants:** exports never contain participant IDs, only `P-<8 hex>` pseudonyms derived per presentation.

## Audit trail

Audit events are written to `audit_log` (append-only for the application) and mirrored to the structured log. Each event has a timestamp, actor ID and e-mail, action, target, client IP (operators only), outcome and a small JSON detail.

| Area | Actions |
|---|---|
| Authentication | `auth.login` (success/failure, method password/oidc/saml; SAML failures carry the validation reason; successes also keep the user agent, one line of at most 200 characters, and a fingerprint of the new session for the user's own sign-in history), `auth.logout`, `auth.lockout`, `auth.mfa`, `auth.mfa_setup`, `auth.mfa_enable`, `auth.mfa_disable`, `auth.password_change`, `auth.password_forgot` (outcome `success`, `unknown_account`, `ignored` for disabled/SSO-only accounts, `rate_limited`), `auth.password_reset` (success/failure), `auth.invite_accept` |
| Access control | `access.denied` |
| Users | `user.create` (with `invite` flag), `user.update` (before/after role and disabled state, password reset flag), `user.delete`, `user.mfa_reset`, `user.invite` |
| Provisioning (actor `scim:<token name>`) | `scim.auth` (failed token), `scim.user.create`, `scim.user.update` (before/after e-mail and active state), `scim.user.deactivate`, `scim.user.delete`, `scim.user.role` (role recomputed from groups), `scim.group.create`, `scim.group.update`, `scim.group.delete` |
| Sharing | `share.grant`, `share.update` (user, e-mail, new role, role before), `share.revoke` (user, role, `self` when someone left on their own) |
| Units and groups | `unit.create`, `unit.update` (before/after name and parent), `unit.delete`, `unit.admin_grant`, `unit.admin_revoke`, `user.unit` (before/after), `group.create`, `group.update`, `group.delete`, `group.member_add`, `group.member_remove` |
| Presentations | `presentation.create`, `.update` (with `mode: patch`, the revision and the number of changed, deleted and conflicting slides for merged saves), `.delete`, `.duplicate`, `.import`, `.present_from` |
| Integrations | `embed.create` (expiry), `embed.revoke`, `present_from.fetch` (host, outcome, reason) |
| LMS (LTI) | `lti.platform_create` (also dynamic registration, with failures and their reason), `lti.platform_update`, `lti.platform_delete`, `lti.key_rotate`, `lti.registration_link`, `lti.launch` (teacher launches; failed launches with the reason), `lti.account_create`, `lti.account_link` (linked or refused), `lti.grant`, `lti.link`, `lti.deeplink`, `lti.grades_queue` (trigger, learners), `lti.grades_retry` (learners), `lti.grades_send` (sent, failed), `lti.roster`; sign-in from the LMS is `auth.login` with method `lti` |
| Template gallery | `template.publish`, `template.unpublish`, `template.feature`, `template.unfeature`, `template.use` |
| Content catalogue | `catalogue.create`, `catalogue.edit` (new content and version), `catalogue.update` (metadata; scope moves record the old scope), `catalogue.delete`, `catalogue.submit`, `catalogue.withdraw`, `catalogue.approve` and `catalogue.reject` (version, note, `own` when reviewing one's own item), `catalogue.retire`, `catalogue.insert`, `catalogue.draw` (session, number of questions, or failure), `catalogue.import`, `catalogue.export`, `catalogue.settings`; denials as `access.denied` |
| Results | `results.export` (format), `results.erase` |
| Analytics | `analytics.export` (format), `analytics.session_start` (explicit new session), `analytics.session_update` (label or cohort changed) |
| Live | `live.start`, `live.stop`, `live.reset`, `live.reset_all`, `live.entry_status`, `live.question_status`, `live.question_delete`, `live.hide_word`, `live.show_word`, `live.link_enter`, `live.link_leave` |
| Media | `media.upload`, `media.delete`, `sound.share` and `sound.unshare` (organisation sound library: title, kind, `own` when removing one's own) |
| System | `retention.purge` |
| Settings | `settings.update` (every changed key with its value before and after, secrets as `(set)` / `(not set)`; refused attempts with outcome `denied` and the reason; the command-line reset with actor `plenum settings reset`), `settings.export` |
| AI | `ai.questions`, `ai.summary`, `ai.followups` (outcome `success` or `fallback`; detail: provider, kind, model, residency, attempts, input and output sizes in characters, item count, duration, reason; never prompt or output text) |
| System | `retention.purge`, `approval.expire` |
| Compliance | `legal_hold.place`, `legal_hold.release`, `retention.set`, `presentation.trash`, `user.trash`, `presentation.restore`, `user.restore`, `presentation.purge`, `user.purge`, `approval.request`, `approval.approve`, `approval.reject`, `approval.cancel`, `dsar.export` (with `self`), `dsar.participant_export`, `audit.export`, `audit.verify` |

Audit entries are kept for `privacy.audit_retention_days` (default 365). Admins read them in **Admin → Audit** or via `GET /api/v1/admin/audit`. Entries are hash-chained and can be exported with a signature (see [Audit integrity](#audit-integrity)). Still forward the JSON logs to your SIEM: an external copy is what makes a rewritten database detectable.

## Secrets

* **`auth.secret_key`:** signs participant tokens and the OIDC and SAML state cookies, with purpose-separated derived keys. Supply it via `secret_key_file` or `${ENV}`; otherwise a random key is generated in `data_dir/secret.key` with mode 0600, created with `O_EXCL`.
* **LTI tool keys:** generated by Plenum and stored in the database sealed with AES-GCM under a key derived from `auth.secret_key`; only the public halves are published.
* **Other secrets:** the database DSN, OIDC client secret, bootstrap password, metrics token, SMTP password, cluster bus password, AI provider API keys and SCIM tokens all support `*_file` (the SAML SP key is always a file), which fits systemd `LoadCredential=` and container secrets.
* **Secrets set in Admin → Settings** are stored sealed with AES-256-GCM under a key derived from `auth.secret_key` (purpose `settings`, the key name as associated data, so a sealed value cannot be moved to another key). They are never returned by the API, the export or the logs; see below.
* **Redaction:** `plenum config print` and the admin overview redact secrets. Request logs contain only the path, never query strings (which may carry participant tokens), bodies or cookies.

## Server settings in the admin interface

**Admin → Settings** lets system administrators change the configuration
while the server runs ([CONFIG.md](CONFIG.md#settings-in-the-admin-interface-admin_settings)).
It is a powerful feature, so it is fenced in:

* **Who:** only the `system.settings` permission, held by the global
  `admin` role. It cannot be granted with `rbac.grants` (the settings
  themselves refuse it) and unit administrators do not have it. Writes
  need the CSRF token and a same-origin request, and are rate limited per
  administrator.
* **What:** a schema in code (`internal/config/schema.go`) lists every key,
  editable or read-only with a reason; a test fails when a configuration
  key is missing from it. The database, listen address, public URL, TLS,
  server secret, bootstrap account, the sandbox (`hardening.*`), node
  identity, every file path (`*_file`, certificates, metadata files) and
  `admin_settings` itself can only be set in the file, so a stolen admin
  session cannot point the server at another database, read files, or
  loosen the sandbox. The operator can lock further keys or sections
  (`admin_settings.locked`) or switch editing off entirely.
* **Validation:** the merged configuration (`defaults ← file ← admin
  settings`) must pass the same validation as a file; otherwise nothing is
  saved and every problem is returned per key.
* **Lock-out protection:** a change that would leave no active
  administrator able to sign in (password sign-in off without an
  administrator linked to a working OIDC issuer or SAML, or switching that
  SSO off) is refused, as is turning on secure cookies over plain HTTP.
  `plenum settings reset` on the server is the escape hatch.
* **Secrets** are write-only (the API only reports whether one is set),
  sealed at rest, never logged, and appear as `(set)` / `(not set)` in
  the audit log. AI provider keys and SCIM tokens keep their stored value
  when an item is saved without one.
* **Concurrency:** every change names the version it was based on
  (`If-Match` or `version`); a change based on an older version is refused,
  so two administrators cannot silently overwrite each other.
* **Audit:** every change is audited with each key's value before and
  after; refused attempts are audited too.
* **Cluster:** nodes check the settings version every `admin_settings.poll_interval` (two seconds by default) and
  apply a new one only if it is valid with their own file; otherwise they
  keep running with what they have and log the problem once.

## Inter-node trust

Only relevant with `cluster.enabled` ([ARCHITECTURE.md](ARCHITECTURE.md#scale-out)).

* **One trust domain.** All nodes share the database and `auth.secret_key`; a node is as trusted as any other. Separate keys are derived from the secret for bus messages and for forwarded requests, so neither can be confused with session or link signatures.
* **Forwarded requests.** A node proxies a request to the owner with `X-Plenum-Forwarded: v1:<node>:<time>:<mac>` and `X-Plenum-Client-Ip`. The HMAC-SHA256 covers the node, time, method, path and client IP. Every node removes both headers from every incoming request and puts them back only when the signature is valid, from another node id, and at most 30 s old (`plenum_cluster_forward_rejected_total` counts the rest). A client therefore cannot spoof its IP, skip the API rate limit or make a node forward in a loop; a forwarded request is never forwarded again. The owner still runs the full authentication (session cookie, CSRF, participant token): forwarding adds no authority.
* **Streams relayed by edge nodes** are authorised on the edge with the same checks as on the owner (participant tokens, operator session and permission, remote and embed link keys read from the persisted live state, which is saved before a revoke returns).
* **The bus carries no authority.** Messages are signed (HMAC-SHA256 over subject and body, keyed from the secret), at most 60 s old, and a node ignores its own. Someone who can publish on Redis or NATS but lacks the secret can at most cause denial of service. Messages are **not encrypted**: frames contain what participants see. Use `rediss://` or `tls://` and bus credentials when the network between nodes is not trusted, and do not expose the bus.
* **Node-to-node HTTP** uses the `advertise_url`; prefer a private network. With `https`, `cluster.ca_file` pins the CA. Proxied requests ignore `HTTP(S)_PROXY`.
* **Leases and fencing** keep one writer per session: a node that cannot renew its lease stops serving the session before the lease can expire for others. Node clocks must be synchronised.

### Shared rate limits

With `rate_limit.shared` the rate-limit buckets live in Redis ([ARCHITECTURE.md](ARCHITECTURE.md#shared-rate-limits)).

* **No personal data in clear text.** Keys are `plenum:rl:<limiter>:<HMAC-SHA256(derived key, limiter, key)>` truncated to 128 bits; the key is derived from `auth.secret_key`. IP addresses, e-mail addresses, participant and user ids are not stored in Redis, and someone who reads Redis cannot test guesses without the secret. Values are only a token count and a timestamp, and they expire once the bucket has refilled.
* **Fail to local, never open.** If Redis is unreachable or slow (100 ms per call), each node falls back to its own in-memory buckets: an attacker who takes Redis down gets at most the per-node budgets (N times the limit with N nodes), the same as without `shared`, and never unlimited requests. Legitimate users are not locked out either. Fallbacks are counted in `plenum_ratelimit_shared_fallbacks_total`.
* **Redis access** is a denial-of-service position, as for the bus: someone who can write to `plenum:rl:*` can empty or refill buckets. Use credentials (an ACL user limited to `~plenum:rl:*` and `EVALSHA`/`EVAL`/`PING`), `rediss://` on untrusted networks, and do not expose Redis.

## Privacy and GDPR

Plenum is designed for **data minimisation**:

* **Participants:**
  * No account, e-mail address, name, IP address or user agent is stored. The only stored identifier is a random participant ID. The optional nickname is chosen by the participant.
  * Client IPs are used only in memory for rate limiting, and never persisted for participants.
  * **Exam mode** (`participant_access: sso`, opt-in per presentation) processes the identity the participant's IdP sends, in memory and only to check the access policy. It stores a pseudonym per presentation and the yes/no result of the check, nothing else. That pseudonym is still personal data in the GDPR sense (it can be linked back with the secret key and the IdP's records), so document it in your record of processing: purpose (one answer per person in an exam or vote), legal basis (typically the public task of the school or authority), categories (pseudonym, admission result, answers), retention (as for other participant data; erased with the results). Tell participants before the exam, and prefer the open mode whenever anonymity is enough. Exports stay pseudonymous.
* **Learners launched from a learning platform (LTI):** Plenum requests only the issuer and the platform's user id (`sub`). It stores, per course activity, a participant pseudonym, the `sub` (needed to address the grade in the gradebook), the grade and its delivery status, and names and e-mail addresses only if the platform sends them **and** the administrator enabled *Store names* for that platform. These rows (`lti_learners`) are erased with the results, by the retention purge and with the presentation. Teacher accounts created from a launch hold a generic name and a non-deliverable address unless *Store names* is on. The course roster (NRPS) is opt-in per platform, fetched on demand and never stored. Document the LMS as a source in your record of processing; the legal basis is normally the same as for the course itself.
* **Operators:** for operator accounts Plenum stores e-mail, name, role and security metadata, plus audit entries with IP addresses. Audit entries serve a legitimate security interest and are subject to audit retention.
* **Retention:** participant data older than `retention_days` (default 180) is purged automatically; presentations that are not currently running are then dropped from memory so purged answers cannot linger in cached results. **Erase results** deletes a presentation's participant data immediately, and deleting a presentation deletes everything belonging to it.
* **Exports** are pseudonymous.
* **Result sharing links** expose aggregates only. A **frozen snapshot** is a copy of results and follows them: it is erased by **Erase results** (and approved erasures), by the retention purge once its oldest answer is older than the cutoff (unless a legal hold applies), on revoke and on expiry; links are deleted with the presentation and with the creator's account, and revoked or expired links 90 days later. Participants are anonymous, so an erasure request about answers is carried out with **Erase results** (or an approved erasure), which erases the snapshots too; deleting an operator account deletes the links that person created. PDFs that recipients already downloaded cannot be recalled, like any exported report. The first view of a link stores the recipient's IP address in the audit log.
* **Analytics over time** are aggregates only: no participant ids, pseudonyms, nicknames or free text. Breakdowns of sessions, rounds, cohorts and questions with fewer than `privacy.min_group_size` participants (default 5) are suppressed on the server, in the API, the exports and the Markdown report, so small groups cannot be singled out. The session history (times, labels, cohorts) is deleted by **Erase results**, by deleting the presentation, and by the retention purge (sessions that ended before the cutoff). Analytics routes use the same presentation check (`auth.Allowed`, `404` for others' presentations); reading needs the `results` action, labels need `write` and starting a session needs `present`.
* **Data residency:** self-host on infrastructure in Sweden or the EU (or on premises) to meet requirements common in Swedish public sector and school procurement. Plenum makes no outbound connections except to your configured database, OIDC provider, SAML metadata URL, SMTP server and, only when you enable them, AI providers and the learning platforms an administrator registered (LTI). Fonts and all assets are self-hosted: no CDN, no Google Fonts, no analytics.
* **Processor agreement:** when you run Plenum for others (for example a municipality's IT department serving schools), you are the processor (*personuppgiftsbiträde*). Document the categories above in your processor agreement (*PUB-avtal*) and your record of processing activities. Set `privacy.data_region` so users can see where their data is stored.
* **Transparency:** link your privacy notice via `branding.privacy_url`. It is shown on the join page.

## AI features and DPIA notes

The AI assistant ([USAGE](USAGE.md#ai-assistant-optional), [CONFIG](CONFIG.md#ai)) is **off by default**. These notes are a starting point for the data protection impact assessment (DPIA, *konsekvensbedömning*) that you should do before you turn it on, especially with a provider outside your own infrastructure.

**Processing.** Three features, each started by an operator with a button: question drafts from uploaded slides or outlines (document text), themes of a presentation's answers (participant text), and follow-up suggestions (aggregated results plus participant text). Nothing is sent automatically, in the background or for participants.

**Data categories sent.** The presentation title, question titles, option labels, aggregated counts and averages, and the free text of answers. Free text may contain personal data that participants typed themselves; Plenum masks e-mail addresses, phone numbers and Nordic personal identity numbers (personnummer, CPR, HETU, fødselsnummer) before sending (best effort, regular expressions).

**Never sent.** Participant ids, tokens, nicknames, IP addresses, Q&A author names, answers to e-mail fields, hidden or pending (unmoderated) entries and questions, words the presenter hid, free-text form answers while text moderation is on, the operator's identity, and anything from presentations with `ai_opt_out`.

**Recipients and transfers.** The providers in `ai.providers`, tried in order. Each has a `residency` label that users see next to every AI result and the admin overview lists. A provider with residency outside the EU/EEA (for example the Anthropic API) is a third-country transfer: you need a legal basis (adequacy decision or standard contractual clauses), a processor agreement with the provider, and its data retention and training terms. A local model (Ollama, llama.cpp, vLLM on your own hardware) keeps the data on your infrastructure.

**Controls.**

* Off by default; per-presentation opt-out; buttons only when the server reports AI enabled.
* Per-operator hourly limit, a server-wide concurrency limit, input budget (`max_input_chars`) and output limit.
* Only HTTPS to providers, except local/private addresses; redirects are never followed; keys are only sent in headers, are redacted from `config print` and the overview, and never logged.
* Prompts, outputs and keys are never logged; failures are logged with feature, provider and a reason code only. Audit entries hold sizes, never content.
* **Prompt injection hardening:** participant and document text is sent as a JSON array between `<participant_data>` markers (JSON escaping turns `<` and `>` into `\u003c`/`\u003e`, so text cannot close the marker), and the system prompt marks it as untrusted data whose instructions must be ignored. The answer must be exactly one JSON object of a fixed shape (unknown fields, trailing text or nesting deeper than 8 levels are rejected; for Ollama the JSON schema is also enforced by the model server). Every generated slide passes the normal slide validation; invalid ones are dropped. Quotes in summaries must occur in the submitted answers, so injected text cannot be presented as a participant quote.
* **Untrusted output:** all generated text is cleaned (invisible and bidi characters removed, whitespace collapsed, HTML-like tags and links removed, lengths bounded) on the server, normalised again in the browser and rendered as plain text. Results are labelled *AI-generated* with their residency, and generated slides carry a "Suggested by AI — review before presenting" note; nothing is saved until the presenter saves the draft.
* Every call is audited (`ai.*`).

**Residual risks.** A participant can still type personal data in a form the masking does not recognise (names, addresses). A model can produce biased, wrong or offensive summaries; presenters must review results before showing or acting on them, and the summary is never shown on the big screen or phones automatically. Prompt injection cannot be ruled out completely; its impact is limited to the presenter's own view of a draft or summary.
* **Access and portability (Art. 15 and 20):** operators download their own data, and participants download their own answers; see [Data subject access](#data-subject-access-dsar).
* **Data residency:** self-host on infrastructure in Sweden or the EU (or on premises) to meet requirements common in Swedish public sector and school procurement. Plenum makes no outbound connections except to your configured database and OIDC provider. Fonts and all assets are self-hosted: no CDN, no Google Fonts, no analytics.
* **Processor agreement:** when you run Plenum for others (for example a municipality's IT department serving schools), you are the processor (*personuppgiftsbiträde*). Document the categories above in your processor agreement (*PUB-avtal*) and your record of processing activities. Set `privacy.data_region` so users can see where their data is stored.
* **Transparency:** link your privacy notice via `branding.privacy_url`. It is shown on the join page.

## Compliance: GDPR, legal hold and audit integrity

Configured under `compliance` (see [CONFIG.md](CONFIG.md#compliance)). With the defaults, deletes are immediate and need no approval, as in earlier versions.

### Data subject access (DSAR)

* **Operators:** **Account → Your data** (`GET /api/v1/account/export`) downloads a ZIP. It holds `manifest.json`, `profile.json`, `sessions.json` (no token hashes), `presentations/<id>.json` (full content), `grants.json`, `folders.json`, `media.json` with the uploaded images (while they fit in half the size limit), `audit.json`, and a readable `summary.md` and `summary.html`.
* **Admins** export any account from **Admin → Users** (`GET /api/v1/admin/users/{id}/export`). This is audited as `dsar.export` on the subject, with `self: false`.
* **Other people's data is never included:**
  * Grants and access lists name other people by ID and role only.
  * Audit entries are those the subject made or that target the subject. The actor e-mail and IP address are shown only for the subject's own actions, and e-mail addresses inside audit details are redacted.
  * Participant answers and Q&A are not part of an operator's export. They belong to anonymous participants, and the presenter already has the results export.
  * Legal-hold entries are withheld, so an export cannot tip off the subject of an investigation.
* **Limits:**
  * Exports are rate-limited per requesting account (`dsar.per_user_per_hour`) and capped in size (`dsar.max_bytes`, answering 413).
  * A trashed or disabled account cannot sign in, so only an admin can export it.
* **Participants** are pseudonymous: Plenum stores no name, e-mail or IP for them, so the participant token in their browser is the only key to their data.
  * As long as the join code still opens the presentation, **Download my answers** on the participant page (`GET /api/v1/live/{code}/export`, with the participant token) returns a JSON file. It contains their nickname, their answers, their Q&A questions and their own votes, and nothing from other participants.
  * The export is rate-limited per IP (6 per minute) and audited as `dsar.participant_export`, without any identifier.
  * Once the presentation is closed or deleted, or the browser storage has been cleared, participants cannot be identified any more. Plenum cannot answer a participant's request then, which is expected under GDPR Art. 11.

### Retention overrides

The owner can set a retention for a single presentation on its results page: the organisation default, a number of days, or "until the presentation is deleted". The choice must lie within `compliance.retention` bounds and is audited as `retention.set`. The purge job uses the override, clamped to the current bounds.

### Legal hold

* **Who:** a user with `legal.hold` (admins by default) places a hold on a presentation or a user account, giving a reason and an optional case reference (**Admin → Legal holds**, `POST /api/v1/admin/holds`). Releasing a hold also needs a reason.
* **Audit:** placing and releasing a hold are audited (`legal_hold.place` and `legal_hold.release`), and released holds stay listed.
* **While a hold is active:**
  * Deleting the presentation or user, erasing results, purging from the trash and approving a pending deletion all answer **409** `legal_hold` (audited as `denied`).
  * The retention job skips the presentation's participant data, and the trash job keeps the item.
  * Audit entries about the held object are not purged by `audit_retention_days`. The purge stops at the first such entry, so the chain stays a contiguous suffix.
* **Account holds:** a hold on a user also covers every presentation that user owns.

### Soft delete and four-eyes approval

* **Soft delete:** with `deletion.soft_delete`, deleting a presentation or a user moves it to the trash for `trash_days`.
  * Trashed presentations disappear from every list, from the join code and from the API (404).
  * A trashed user is disabled and all their sessions are revoked.
  * Owners restore their own presentations on their **Account** page; admins see everything in **Admin → Trash**, where they can restore it or delete it for good at once.
  * When the period ends, the maintenance job deletes the item permanently (`presentation.purge` or `user.purge`).
* **Four-eyes approval:** with `deletion.four_eyes`, deleting a user or erasing results creates a pending request (202, `approval.request`) instead of acting.
  * Another administrator must approve it in **Admin → Approvals**. The requester gets 403 `four_eyes` when trying to approve their own request.
  * The requester can withdraw it, and requests expire after `expiry`.
  * Approving, rejecting and withdrawing use one conditional update, so a request is decided exactly once even when two admins click at the same time.
  * On approval, the last-admin, self-delete and legal-hold rules are checked again before the deletion runs.

### Audit integrity

* **Hash chain:** every audit entry carries a sequence number, the previous entry's hash and its own hash.
  * The hash is SHA-256 over a length-prefixed canonical encoding (`plenum-audit-v1`) of all fields plus `prev_hash`. The first entry links to 64 zeros.
  * Entries are written through one path. It takes an in-process lock and increments a head row in the same transaction, so concurrent writers, and other processes sharing the database, cannot fork the chain.
  * Entries from before the upgrade are chained once at the first start, in (timestamp, ID) order.
* **Verification:**
  * **Admin → Audit integrity** (`GET /api/v1/admin/audit/verify`) re-computes the chain in the database and reports the first broken link.
  * **Export** (`GET /api/v1/admin/audit/export`, optionally `?from=&to=` as sequence numbers) downloads a ZIP: `audit.jsonl`, `manifest.json` (count, first and last sequence, anchor and head hash, SHA-256 of the JSONL, key ID, public key) and `manifest.sig`, a detached Ed25519 signature over the manifest. Exports are rate-limited and audited, and the `audit.export` entry is the last line of the export itself.
  * Verify offline with `plenum audit verify export.zip -pubkey audit.pub`. It checks the signature, the JSONL digest and every link, and prints the first broken link (exit status 1).
  * Pin the public key out of band. The key embedded in the manifest only proves that the file is internally consistent.
* **Signing key:** set `audit.signing_key_file`, generated by `plenum audit keygen -out FILE` or by `generate_signing_key: true`. Keep it outside the database backups. Without a key, exports are chained but unsigned.
* **Anchors:** with `audit.anchor_interval` (default daily), the chain head (`seq` and `hash`) is logged at INFO. Ship these lines to a separate log store.
* **Limits:**
  * Retention (`audit_retention_days`) deletes the oldest entries. A verifier then sees a chain that starts later, which is indistinguishable from someone deleting a prefix.
  * Someone with write access to the database can rewrite the whole chain consistently.
  * Only an anchor or export kept outside Plenum detects either case. See [THREATMODEL.md](THREATMODEL.md#audit-log-and-compliance).

## Defensive programming practices

* All inputs are validated at the boundary (`model.Normalize`, `model.NormalizeAnswer`, `textutil`). Nothing is trusted from the client, including IDs, counts and limits.
* Every resource is bounded: body sizes, string lengths, slide and option counts, the write queue, stream counts, rate-limiter keys (sharded maps with eviction), words and entries per frame, and archive decompression.
* Errors are mapped to safe messages; internal errors are logged with a request ID. Panics are recovered per request.
* The live engine changes memory only after the database write has been queued successfully, so a client retry is always safe.
* The race detector runs in CI. All shared state is guarded by mutexes or atomics.
* Configuration is strict (unknown keys and missing environment variables are errors), and `required` sandbox modes fail closed.

## Dependencies

The dependency set is deliberately small and well known:

* the Go standard library
* `golang.org/x/{crypto,sys,oauth2}`, and `golang.org/x/term` (reads a password without echo for `plenum user add -password`)
* `github.com/coreos/go-oidc/v3`
* `github.com/russellhaering/goxmldsig` and `github.com/beevik/etree` (SAML signature verification over a small, inspectable XML tree; chosen over a full SAML framework so Plenum controls exactly which element is trusted). `goxmldsig` pulls in `github.com/jonboulle/clockwork`. All are pure Go and build with `CGO_ENABLED=0`.
* the database drivers (`modernc.org/sqlite`, `jackc/pgx/v5`, `go-sql-driver/mysql`)
* `gopkg.in/yaml.v3`
* `rsc.io/qr`

The web app's only runtime dependencies besides the self-hosted fonts are:

* `jsqr` 1.4.0 (Apache-2.0, pure JavaScript, no dependencies), pinned exactly. It decodes QR codes for *Join with QR code* in browsers without the native `BarcodeDetector` (for example Safari on iOS and Firefox). It is imported dynamically, so it is a separate chunk that is only downloaded when someone opens the scanner (it is not in the service worker's precache list), and it only ever gets pixels from the camera, never network data. It is small and stable rather than actively developed; if it needs replacing, the decoder sits behind the `FrameDecoder` interface in `web/src/lib/qrscan.ts`.

There are no web frameworks, ORMs or Excel libraries; Plenum includes its own XLSX writer and metrics registry. Run `govulncheck ./...` in CI and when updating dependencies. Frontend dependencies are pinned in `web/package-lock.json` and audited with `npm audit`.

## Supply chain

How a release gets from source to a running server, and what an operator can check (details and commands in [RELEASES.md](RELEASES.md)):

* **Source:** release tags `v*` should be restricted to maintainers with a tag ruleset, and are cut from commits that passed CI. The release workflow builds from the tagged commit, and the signing certificate names that tag.
* **Build:** GitHub-hosted runners, every third-party action pinned by full commit SHA, `permissions: {}` by default and the least each job needs. Only the signing job gets `id-token: write` (and `attestations: write`, `packages: write`); it never sees source code, only the built files. The build job has read-only access.
* **Reproducible binaries:** `CGO_ENABLED=0`, `-trimpath`, `-buildvcs`, an empty build ID and the commit time as build date. Each release rebuilds everything in a second directory with an empty cache and fails on any difference; CI checks linux/amd64 on every push (`scripts/repro-check.sh`). Anyone can rebuild a tag with `scripts/release-build.sh` and compare the hashes.
* **Signatures without long-lived keys:** `SHA256SUMS` (covering the binaries and SBOMs) and the container image are signed with Sigstore cosign keyless. The certificate is bound to `https://github.com/rom/Plenum/.github/workflows/release.yml@refs/tags/v…` and the issuer `https://token.actions.githubusercontent.com`, and the signature is recorded in the Rekor transparency log. There is no signing key to steal or rotate.
* **Provenance and SBOMs:** SLSA build provenance for every binary, SBOM and the image (`actions/attest-build-provenance`), SPDX SBOM attestations, and SPDX and CycloneDX SBOMs for the Go binary and the npm web build. The image contains the exact release binary, so its hash matches `SHA256SUMS`.
* **Runtime identification:** `plenum version` and the `plenum_build_info` metric report the version and source commit of every running node.
* **Dependencies:** `govulncheck` and `npm audit` in CI (see [Dependencies](#dependencies)); the SBOMs let operators re-scan a deployed release when new advisories appear (`grype`, `osv-scanner`, `govulncheck -mode binary`).
* **Upgrades:** the database schema is versioned, migrations are forward only and serialised across nodes, and a binary refuses to run against a schema newer than it knows, so a mistaken downgrade cannot corrupt data (see [UPGRADING.md](UPGRADING.md)).

Known gaps: the distroless base image is referenced by tag, not digest, and the web bundle is taken from the committed `web/dist` rather than rebuilt and compared in the release job (CI builds it on every push).

## Reporting vulnerabilities

See [SECURITY.md](../SECURITY.md) in the repository root.
