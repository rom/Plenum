# Installing Plenum

This guide takes you from nothing to a Plenum server that people can use: get the program, write the configuration, create the first administrator, put TLS in front, and check that it works. Each step names the files in this repository it uses.

For a quick look on your own computer, the [quick start in the README](../README.md#quick-start) is enough (`make build && ./bin/plenum serve -dev`). This guide is for a server that others use.

- [1. Choose how to run it](#1-choose-how-to-run-it)
- [2. Requirements](#2-requirements)
- [3. Get the program](#3-get-the-program)
- [4. Install as a systemd service](#4-install-as-a-systemd-service)
- [5. Write the configuration](#5-write-the-configuration)
- [6. Create the database and the first administrator](#6-create-the-database-and-the-first-administrator)
- [7. TLS: built-in or a reverse proxy](#7-tls-built-in-or-a-reverse-proxy)
- [8. E-mail](#8-e-mail)
- [9. Start it and check it](#9-start-it-and-check-it)
- [10. First sign-in and MFA](#10-first-sign-in-and-mfa)
- [11. Docker and Docker Compose](#11-docker-and-docker-compose)
- [12. Kubernetes and Helm](#12-kubernetes-and-helm)
- [13. Extra hardening](#13-extra-hardening)
- [14. Backups and upgrades](#14-backups-and-upgrades)
- [15. Troubleshooting](#15-troubleshooting)

## 1. Choose how to run it

| Set-up | Use it for | Sections |
|---|---|---|
| One Linux server, systemd, SQLite | Most installations: one school, department or company | 2–10 |
| One Linux server, systemd, PostgreSQL or MariaDB | When you already run one of these databases and back it up | 2–10, with the DSN from [section 5](#database) |
| Docker or Docker Compose | Hosts that run everything in containers | [11](#11-docker-and-docker-compose), then 7–10 |
| Kubernetes with the Helm chart | Several nodes sharing PostgreSQL or MariaDB and Redis or NATS | [12](#12-kubernetes-and-helm) |

Plenum is one static binary with the web app built in. It needs no runtime, interpreter or web server of its own. There are no distribution packages (`.deb`, `.rpm`) yet: use the release binary, build from source, or use the container image.

## 2. Requirements

**Server**

* Linux on amd64 (x86-64) or arm64 (aarch64). macOS and Windows binaries exist for development and testing; the sandbox (Landlock, seccomp) is Linux only.
* For the in-process sandbox: Landlock (Linux 5.13 or later, enabled in the kernel) and seccomp, which every current distribution kernel has. Without Landlock, use `hardening.landlock: best_effort`.
* systemd for the shipped service unit (any current distribution: Debian 12, Ubuntu 22.04 and 24.04, RHEL/Rocky/Alma 9, Fedora).
* A database: nothing extra for SQLite (built in); or PostgreSQL (tested with 16), or MariaDB (tested with 10.11 and 11) or MySQL.
* A DNS name for the server (for example `plenum.example.org`), and for a public server a TLS certificate, which the scripts below or your reverse proxy can get from Let's Encrypt.
* Optional: an SMTP server for password resets and invitations, an OIDC or SAML identity provider for single sign-on.

Memory and CPU depend on how many people join at once; [LOADTEST.md](LOADTEST.md) has measured numbers.

**To build from source** (not needed for the release binary or the container image)

* Go, the version in `go.mod` (1.26.11 or later). With `GOTOOLCHAIN=auto` (the default) an older Go downloads the right one.
* GNU Make and Git.
* Node.js 22 and npm, only if you rebuild the web app (`make web`). The built web app is committed in `web/dist`, so `make build` alone works.

**Participants** need only a browser. Presenters need a current desktop browser.

## 3. Get the program

### Release binary

Each release on the [GitHub releases page](https://github.com/rom/Plenum/releases) has static binaries named `plenum_vX.Y.Z_linux_amd64` and `plenum_vX.Y.Z_linux_arm64`, a `SHA256SUMS` file and its Sigstore signature. Download the binary for your architecture (`uname -m` prints `x86_64` or `aarch64`) and the two checksum files, then verify them as [RELEASES.md](RELEASES.md#verify-a-download) describes:

```bash
V=vX.Y.Z; ARCH=amd64          # or arm64
base=https://github.com/rom/Plenum/releases/download/$V
curl -fLO "$base/plenum_${V}_linux_${ARCH}"
curl -fLO "$base/SHA256SUMS"
curl -fLO "$base/SHA256SUMS.sigstore.json"
cosign verify-blob SHA256SUMS --bundle SHA256SUMS.sigstore.json \
  --certificate-identity "https://github.com/rom/Plenum/.github/workflows/release.yml@refs/tags/$V" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum --ignore-missing -c SHA256SUMS
mkdir -p bin && install -m 0755 "plenum_${V}_linux_${ARCH}" bin/plenum
bin/plenum version
```

### Build from source

```bash
git clone https://github.com/rom/Plenum.git
cd Plenum
make web        # optional: rebuild web/dist (npm ci and vite build, about 30 s)
make build      # bin/plenum and bin/plenum-loadtest, static (CGO_ENABLED=0)
bin/plenum version
```

`make build` cross-compiles too: `GOOS=linux GOARCH=arm64 make build`. The build is reproducible; see [RELEASES.md](RELEASES.md#rebuild-it-yourself-reproducible-builds).

The rest of this guide expects the binary in `bin/plenum` of a checkout of this repository, because it also installs files from `deploy/`, `config/`, `examples/` and `scripts/`. With a release binary, clone the repository at the same tag (`git clone --branch vX.Y.Z …`) for those files.

## 4. Install as a systemd service

These commands install the binary, create the `plenum` system user, and create `/etc/plenum` (configuration, `root:plenum`, mode 0750) and `/var/lib/plenum` (data, `plenum`, mode 0700):

```bash
sudo install -m 0755 bin/plenum /usr/local/bin/plenum
sudo install -m 0644 deploy/systemd/plenum.sysusers.conf /usr/lib/sysusers.d/plenum.conf
sudo install -m 0644 deploy/systemd/plenum.tmpfiles.conf /usr/lib/tmpfiles.d/plenum.conf
sudo systemd-sysusers /usr/lib/sysusers.d/plenum.conf
sudo systemd-tmpfiles --create /usr/lib/tmpfiles.d/plenum.conf
sudo install -m 0644 deploy/systemd/plenum.service /etc/systemd/system/plenum.service
```

The unit, [`deploy/systemd/plenum.service`](../deploy/systemd/plenum.service), runs Plenum as `plenum` with a read-only operating system, no capabilities, a system call filter and private `/tmp` and `/dev`; [deploy/systemd/README.md](../deploy/systemd/README.md) explains each setting. Do not enable it yet: it needs a configuration first.

## 5. Write the configuration

The configuration is one YAML file, `/etc/plenum/plenum.yaml`. Every key is described in [CONFIG.md](CONFIG.md); [`config/plenum.example.yaml`](../config/plenum.example.yaml) lists them all with their defaults, and [`config/`](../config) has complete examples (`production-postgres.yaml`, `production-mariadb.yaml`, `hardened.yaml`, `school-eu.yaml`, OIDC with Entra ID or Keycloak). Unknown keys are errors, so a typing mistake is reported instead of ignored.

A complete configuration for one server with SQLite behind a reverse proxy on the same host:

```yaml
server:
  listen: 127.0.0.1:8080
  public_url: https://plenum.example.org
  trusted_proxies: ["127.0.0.1/32", "::1/128"]
  hsts: true
database:
  driver: sqlite
  dsn: file:/var/lib/plenum/plenum.db
auth:
  cookie_secure: true
  require_mfa_roles: [admin]
hardening:
  data_dir: /var/lib/plenum
  landlock: required
  seccomp: required
logging:
  level: info
  format: json
```

* `server.public_url` is the address people type and the one the join QR code and e-mails show. Use the HTTPS address the reverse proxy serves.
* `server.trusted_proxies` lists the proxies whose `X-Forwarded-For` header is believed. Without it, every request seems to come from the proxy, and the per-address rate limits treat everyone as one client.
* `auth.cookie_secure: true` because the browser reaches Plenum over HTTPS; `server.hsts: true` tells browsers to always use HTTPS.
* `auth.require_mfa_roles: [admin]` makes administrators set up a one-time code app at their first sign-in ([section 10](#10-first-sign-in-and-mfa)).
* `hardening.landlock` and `seccomp: required` refuse to start if the kernel cannot sandbox the process, instead of only logging it. Use `best_effort` on kernels without Landlock.
* `hardening.data_dir` holds `secret.key`, the key that signs participant tokens. Plenum creates it on first start; back it up ([section 14](#14-backups-and-upgrades)).

Install it so that root owns it and the `plenum` group can read it, then check it as the service user:

```bash
sudo install -m 0640 -o root -g plenum plenum.yaml /etc/plenum/plenum.yaml
sudo -u plenum plenum config check -config /etc/plenum/plenum.yaml   # prints "configuration OK"
sudo -u plenum plenum config print -config /etc/plenum/plenum.yaml   # the effective values, secrets redacted
```

Secrets (database password, SMTP password, OIDC client secret) can come from files (`dsn_file`, `password_file`, …) or environment variables (`${NAME}`); see [CONFIG.md](CONFIG.md#secrets-from-files-_file). Keep such files `root:plenum` with mode 0640.

### Database

**SQLite** needs nothing else. The DSN must be an absolute path in a directory the `plenum` user can write to, because SQLite creates `-wal` and `-shm` files next to the database:

```yaml
database:
  driver: sqlite
  dsn: file:/var/lib/plenum/plenum.db
```

**PostgreSQL:** create a role and a database it owns, then point Plenum at it:

```bash
sudo -u postgres psql -c "CREATE ROLE plenum LOGIN PASSWORD 'a-long-random-password'" \
                      -c "CREATE DATABASE plenum OWNER plenum"
```

```yaml
database:
  driver: postgres
  dsn_file: /etc/plenum/database-dsn
```

with `/etc/plenum/database-dsn` (`root:plenum`, mode 0640) holding one line, for example `postgres://plenum:a-long-random-password@127.0.0.1:5432/plenum?sslmode=disable` for a database on the same host, or `…@db.example.org:5432/plenum?sslmode=verify-full` across a network.

**MariaDB or MySQL:**

```bash
sudo mariadb -e "CREATE DATABASE plenum CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;
  CREATE USER 'plenum'@'localhost' IDENTIFIED BY 'a-long-random-password';
  GRANT ALL PRIVILEGES ON plenum.* TO 'plenum'@'localhost';"
```

```yaml
database:
  driver: mariadb
  dsn_file: /etc/plenum/database-dsn
```

with the DSN `plenum:a-long-random-password@tcp(127.0.0.1:3306)/plenum?charset=utf8mb4` (add `&tls=true` across a network). For a database on the same host, also uncomment `After=postgresql.service mariadb.service` in the unit.

More DSN forms are in [CONFIG.md](CONFIG.md#dsn-examples).

## 6. Create the database and the first administrator

Create the tables, then the first administrator account. Both run as the `plenum` user so that SQLite files get the right owner:

```bash
sudo -u plenum plenum migrate -config /etc/plenum/plenum.yaml
# database schema is at version N

sudo -u plenum plenum user add -config /etc/plenum/plenum.yaml \
  -email admin@example.org -role admin -name 'Ada Admin' -password
```

`-password` asks for the password twice without showing it. It must have at least 12 characters (`auth.password_min_length`) and must not be a common password. Alternatives:

* `-generatepassword` creates a random password and prints it once;
* `-password-file FILE` reads it from the first line of a file;
* in a script, pipe one line to `-password`: `printf '%s\n' "$PW" | sudo -u plenum plenum user add … -password`.

A password is never accepted as a command-line value, because other users could see it in the process list. `plenum user list` shows the accounts. `PLENUM_CONFIG=/etc/plenum/plenum.yaml` can replace `-config` on every command:

```bash
sudo -u plenum PLENUM_CONFIG=/etc/plenum/plenum.yaml plenum user list
```

The other roles are `presenter` (the default) and `analyst`; administrators add more people later under **Admin → Users**, by invitation (needs e-mail) or through single sign-on. Instead of `user add`, `auth.bootstrap_admin` in the configuration creates the first administrator at the first start (the container examples do this).

## 7. TLS: built-in or a reverse proxy

People must reach Plenum over HTTPS: passwords and session cookies must not cross the network in clear text, and browsers keep some features (such as copying to the clipboard) to secure pages. Choose one:

* **A reverse proxy** (nginx, Caddy, Apache, HAProxy or a load balancer) holds the certificate and forwards to Plenum on `127.0.0.1:8080`. Use this when the server already runs a web server, or for several sites on one address. This is the configuration in [section 5](#5-write-the-configuration).
* **Built-in TLS:** Plenum serves HTTPS itself. Fewer moving parts on a dedicated server.

### Reverse proxy: nginx

[`examples/nginx/plenum.conf`](../examples/nginx/plenum.conf) is a complete server block: HTTP to HTTPS redirect, TLS, WebSocket upgrade and unbuffered Server-Sent Events for the live views, and an upload limit large enough for videos. Replace `plenum.example.org` and the certificate paths, then:

```bash
sudo cp examples/nginx/plenum.conf /etc/nginx/conf.d/plenum.conf
sudo nginx -t
sudo systemctl reload nginx
```

The file was tested with nginx 1.24; nginx 1.25.1 and later prefer `http2 on;`, as the comment in it says. With certbot's nginx plugin (`sudo certbot --nginx -d plenum.example.org`) certbot fills in the certificate lines.

What any other proxy must do too:

* forward `Host`, `X-Forwarded-For` and `X-Forwarded-Proto`;
* pass WebSocket upgrades on `/api/v1/…/ws` and not buffer the Server-Sent Events on `/api/v1/…/stream`; allow these connections to stay open for an hour;
* accept request bodies of at least 70 MB (videos up to 50 MiB, PowerPoint files up to 50 MiB).

### Reverse proxy: Caddy

[`examples/caddy/Caddyfile`](../examples/caddy/Caddyfile) does the same, and Caddy gets and renews a Let's Encrypt certificate by itself. Replace the name, copy it to `/etc/caddy/Caddyfile` and run `sudo systemctl reload caddy`.

### Reverse proxy: Apache

[`examples/apache/plenum.conf`](../examples/apache/plenum.conf) does the same for Apache 2.4 (tested with Apache 2.4.58 on Ubuntu 24.04, event MPM): an HTTP to HTTPS redirect that leaves `/.well-known/acme-challenge/` to certbot, TLS 1.2 and 1.3, `X-Forwarded-Proto: https` and `X-Forwarded-For` (mod_proxy adds it), unbuffered Server-Sent Events (`flushpackets=on`) and WebSocket (`upgrade=websocket`, Apache 2.4.47 or later) with a one-hour timeout, and the 70 MB upload limit. Debian and Ubuntu:

```bash
sudo apt install apache2 certbot python3-certbot-apache
sudo a2enmod proxy proxy_http proxy_wstunnel headers ssl rewrite
sudo cp examples/apache/plenum.conf /etc/apache2/sites-available/plenum.conf
sudo a2ensite plenum
sudo apachectl configtest
sudo systemctl reload apache2
```

On RHEL, Rocky, Alma and Fedora, install `httpd mod_ssl` (the proxy, headers and rewrite modules are loaded by default), copy the file to `/etc/httpd/conf.d/plenum.conf`, replace `${APACHE_LOG_DIR}` with `/var/log/httpd`, and allow the proxy to connect: `sudo setsebool -P httpd_can_network_connect 1`.

How it handles the realtime routes:

* every Server-Sent Events route ends in `/stream` (`/api/v1/live/{code}/stream`, `/api/v1/presentations/{id}/live/stream`, `…/qa/stream`, `…/presence/stream`, `/api/v1/rehearsals/{rid}/live/stream`, `/api/v1/remote/stream`, `/api/v1/embed/stream`) and every WebSocket route ends in `/ws` at the same places. Two `ProxyPassMatch` lines catch all of them, the same pattern as the nginx example (`^/api/v1/.+/(stream|ws)$`), before the general `ProxyPass /`. The query string (the participant token `?t=`) is passed on;
* `flushpackets=on` sends each event at once, and `no-gzip` keeps mod_deflate away from the streams;
* `timeout=3600` lets a quiet stream stay open for an hour (the general `ProxyPass /` keeps 60 seconds); Plenum pings WebSocket connections, and browsers reconnect a stream that was closed;
* the streams are left out of the access log, because the participant token is in the query string.

**Certificate with certbot.** Before the first certificate exists, comment out the `<IfModule mod_ssl.c>` block (Apache will not start with a missing certificate file), reload, then let certbot fetch the certificate through the port 80 site:

```bash
sudo certbot certonly --apache -d plenum.example.org
# then uncomment the TLS block again and reload
sudo systemctl reload apache2
sudo certbot renew --dry-run
```

`certbot --apache` without `certonly` can also edit the site itself, but it then writes its own copy of the TLS virtual host; `certonly` keeps the example's settings. The certbot package installs a timer that renews the certificate; with the Apache plugin it reloads Apache after a renewal.

**Upload limit.** `LimitRequestBody 73400320` (70 MiB) is set, but Apache 2.4.58 did not apply it to requests passed on by mod_proxy in our test. The `RewriteCond %{HTTP:Content-Length} -gt73400320` rule therefore answers `413` for any larger declared body before it reaches Plenum. Plenum checks every upload against its own limits anyway.

**Many participants.** Each open stream uses one of the event MPM's connection slots: raise `ServerLimit`, `ThreadsPerChild` and `MaxRequestWorkers` in `/etc/apache2/mods-available/mpm_event.conf` for large audiences, as the comment at the end of the file says. Do not use the prefork MPM (it needs one process per stream).

### Built-in TLS with a self-signed certificate

For testing and closed networks. [`scripts/tls-selfsigned.sh`](../scripts/tls-selfsigned.sh) needs `openssl`:

```bash
sudo scripts/tls-selfsigned.sh -o /etc/plenum/tls --owner root:plenum plenum.lan 192.168.1.20
```

It writes `/etc/plenum/tls/cert.pem` and `key.pem` (the key readable by the `plenum` group) for the names and addresses given, and prints the configuration to add:

```yaml
server:
  listen: ":8443"
  public_url: https://plenum.lan:8443
  tls:
    cert_file: /etc/plenum/tls/cert.pem
    key_file: /etc/plenum/tls/key.pem
auth:
  cookie_secure: true
```

Phones often refuse a self-signed certificate. With `--ca` the script also makes a small certificate authority (`ca.pem`) and signs the certificate with it; install and trust `ca.pem` on each device once. Remove `trusted_proxies` when nothing sits in front.

### Built-in TLS with Let's Encrypt

For a public server whose name points at it, with port 80 reachable from the internet. [`scripts/tls-letsencrypt.sh`](../scripts/tls-letsencrypt.sh) needs `certbot` (`apt install certbot` or `dnf install certbot`). Try Let's Encrypt's test service first:

```bash
sudo scripts/tls-letsencrypt.sh -d plenum.example.org -m admin@example.org --staging
sudo scripts/tls-letsencrypt.sh -d plenum.example.org -m admin@example.org
```

It copies the certificate to `/etc/plenum/tls` after every renewal and reloads Plenum; [CONFIG.md](CONFIG.md#tls-certificates) has the details. To listen on port 443 itself, Plenum needs `CAP_NET_BIND_SERVICE` for a moment: in the unit, replace the empty `CapabilityBoundingSet=` and `AmbientCapabilities=` lines with the commented `CAP_NET_BIND_SERVICE` lines, uncomment `SystemCallFilter=capset`, and set `server.listen: ":443"`. Plenum drops the capability as soon as it listens ([deploy/systemd/README.md](../deploy/systemd/README.md#port-below-1024)).

`systemctl reload plenum` (SIGHUP) re-reads the certificate; Plenum also notices renewed files by itself within 30 seconds.

## 8. E-mail

E-mail is optional. Without it, everything works except "Forgot password?", invitations, share notifications and reminders of scheduled sessions. To turn it on, add your SMTP server:

```yaml
mail:
  host: smtp.example.org
  port: 587
  username: plenum@example.org
  password_file: /etc/plenum/smtp-password
  from: "Plenum <plenum@example.org>"
  security: starttls        # tls for port 465; none only for a relay on the same host
```

`starttls` refuses a server that does not offer STARTTLS rather than sending in clear text, and certificates are always verified. Links in e-mails use `server.public_url`. To test it, use **Forgot password?** on the sign-in page; delivery failures are logged with the recipient's domain only ([CONFIG.md](CONFIG.md#mail)).

## 9. Start it and check it

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now plenum
systemctl status plenum
journalctl -u plenum -f
```

The unit is `Type=notify`: `systemctl start` returns once Plenum listens and is sandboxed. Check:

```bash
curl -s http://127.0.0.1:8080/healthz          # {"status":"ok"}: the process answers
curl -s http://127.0.0.1:8080/readyz           # {"database":"up","status":"ready"}
plenum healthcheck                             # prints "ok", exit status 0 (-url for another address)
curl -sI https://plenum.example.org/login      # through the proxy: HTTP/2 200
```

With built-in TLS, use `https://` and the configured port. For a self-signed certificate, pass `--cacert /etc/plenum/tls/cert.pem` (or `ca.pem` with `--ca`) to curl, and `SSL_CERT_FILE=/etc/plenum/tls/cert.pem plenum healthcheck -url https://localhost:8443/healthz` for the health check.

At startup Plenum logs one `sandbox` line. Everything should be `true`, with no warnings:

```text
{"level":"INFO","msg":"sandbox","landlock":true,"landlock_abi":7,"seccomp":true,"no_new_privs":true,"capabilities_dropped":true,"warnings":null}
{"level":"INFO","msg":"plenum listening","addr":"127.0.0.1:8080","public_url":"https://plenum.example.org",…}
```

`sudo systemd-analyze security plenum` rates the unit; expect an exposure level of about 1–2, "OK". In **Admin → Integrations** the set-up checks report what is still missing for a public installation (an HTTPS address, HSTS and more).

## 10. First sign-in and MFA

1. Open `https://plenum.example.org/login` and sign in with the administrator's e-mail address and password.
2. With `require_mfa_roles: [admin]`, Plenum then asks you to set up a one-time code: scan the QR code with an authenticator app (for example Aegis, FreeOTP, Google Authenticator, Microsoft Authenticator or a password manager) and type the 6-digit code it shows. From then on every sign-in asks for a code.
3. Open **Admin → Overview** and **Admin → Integrations** and work through what they report.
4. Add people under **Admin → Users**, or connect single sign-on ([CONFIG.md](CONFIG.md#authoidc), [SECURITY.md](SECURITY.md#oidc)).
5. Create a presentation and click **Present**; join from a phone with the code or the QR code.

If an administrator loses their phone, another administrator resets their MFA under **Admin → Users**. Keep at least two administrator accounts for that reason.

The [operator hardening checklist](SECURITY.md#operator-hardening-checklist) lists what else to check before people start using the server.

## 11. Docker and Docker Compose

The image (`ghcr.io/rom/plenum:X.Y.Z` for releases, or built from [`deploy/docker/Dockerfile`](../deploy/docker/Dockerfile)) is distroless, runs as user 65532, and reads `/etc/plenum/plenum.yaml`. Data lives in the volume `/var/lib/plenum`.

**SQLite, one container:**

```bash
openssl rand -base64 24 > examples/secrets/admin_password
docker compose -f examples/docker-compose.sqlite.yml up -d --build
docker compose -f examples/docker-compose.sqlite.yml ps          # STATUS: Up … (healthy)
```

This uses [`examples/docker/plenum-sqlite.yaml`](../examples/docker/plenum-sqlite.yaml) and creates `admin@example.org` with the password in `examples/secrets/admin_password` (`auth.bootstrap_admin`). Set `PLENUM_PUBLIC_URL` to the address people use.

**PostgreSQL or MariaDB:** create the secrets as [`examples/secrets/README.md`](../examples/secrets/README.md) shows, including the `chown` for user 65532, then start `examples/docker-compose.postgres.yml` or `examples/docker-compose.mariadb.yml` the same way.

**Commands inside the container:** the image's entry point is `plenum`, so for example:

```bash
docker compose -f examples/docker-compose.sqlite.yml exec plenum plenum user list
docker compose -f examples/docker-compose.sqlite.yml exec plenum plenum user add -email you@example.org -role admin -password
```

The Compose files already use a read-only root filesystem, `cap_drop: [ALL]` and `no-new-privileges`. With `docker run`, add `--read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges:true` and, for Plenum's own system call allow-list instead of Docker's default, `--security-opt seccomp=deploy/kubernetes/seccomp/plenum.json`. Put a reverse proxy with TLS in front ([section 7](#7-tls-built-in-or-a-reverse-proxy)) and set `server.trusted_proxies` to its address.

## 12. Kubernetes and Helm

The Helm chart in [`deploy/helm/plenum`](../deploy/helm/plenum) and the kustomize manifests in [`deploy/kubernetes`](../deploy/kubernetes) run one pod with SQLite or several with PostgreSQL or MariaDB and Redis or NATS, with an ingress, a NetworkPolicy, and Plenum's seccomp and AppArmor profiles. A single node with SQLite:

```bash
helm install plenum deploy/helm/plenum -n plenum --create-namespace \
  --set publicURL=https://plenum.example.org \
  --set ingress.enabled=true --set 'ingress.hosts[0].host=plenum.example.org' \
  --set 'ingress.hosts[0].paths[0].path=/' \
  --set 'trustedProxies={10.244.0.0/16}'
```

The seccomp and AppArmor profiles must be on the nodes first. [KUBERNETES.md](KUBERNETES.md) covers that, the cluster set-up, secrets, the first administrator and troubleshooting.

## 13. Extra hardening

The systemd unit and the in-process sandbox are on by default. On top of them:

* **AppArmor** (Debian, Ubuntu, SUSE): [`deploy/apparmor/README.md`](../deploy/apparmor/README.md).
* **SELinux** (Fedora, RHEL and derivatives): [`deploy/selinux/README.md`](../deploy/selinux/README.md).
* **Firewall:** only 80 and 443 (or the built-in TLS port) need to be reachable from outside; keep 8080 on `127.0.0.1` behind a proxy. The unit's commented `IPAddressAllow=` and `SocketBindAllow=` lines restrict it further.
* The [operator hardening checklist](SECURITY.md#operator-hardening-checklist) in SECURITY.md has the rest: secrets, MFA, single sign-on, updates, logs and audit.

## 14. Backups and upgrades

Back up the database and, separately, `/etc/plenum` and `/var/lib/plenum/secret.key`: without `secret.key`, participant tokens and pending sign-ins stop working. For SQLite while Plenum runs (needs the `sqlite3` tool):

```bash
sudo mkdir -p -m 0700 /var/backups/plenum
sudo sqlite3 /var/lib/plenum/plenum.db ".backup '/var/backups/plenum/plenum-$(date +%F-%H%M).db'"
sudo cp -a /var/lib/plenum/secret.key /etc/plenum/plenum.yaml /var/backups/plenum/
```

[UPGRADING.md](UPGRADING.md#backups) has the commands for PostgreSQL and MariaDB, restores, and the upgrade and rollback procedure. In short, to upgrade: read the release notes, verify the new binary, run `plenum-new config check`, back up, replace `/usr/local/bin/plenum` and `systemctl restart plenum`. Migrations run at startup.

## 15. Troubleshooting

`journalctl -u plenum -e` shows why the service stopped. `plenum config check` reports every configuration problem it finds, by key.

| Message or symptom | Cause and fix |
|---|---|
| `store: ping: unable to open database file (14)` | The `plenum` user cannot create the SQLite file: the directory in the DSN does not exist or is not writable by it, or the DSN is relative (`file:plenum.db`) and the working directory is not writable. Use an absolute path in `/var/lib/plenum` and `sudo chown -R plenum:plenum /var/lib/plenum`. Run `plenum` commands with `sudo -u plenum`. |
| `attempt to write a readonly database (8)` or `(1544)` | The database or its directory belongs to another user, usually because a command ran as root and created it. `sudo chown -R plenum:plenum /var/lib/plenum`. |
| `config: …: open …: permission denied` | A configuration or `*_file` secret is not readable by `plenum`: `sudo chown root:plenum FILE && sudo chmod 0640 FILE`. In containers the files must be readable by user 65532. |
| `config: decode: yaml: unmarshal errors: line N: field X not found in type …` | A misspelt key, a key at the wrong indentation, or a key from another version; compare with [CONFIG.md](CONFIG.md). |
| `listen tcp :443: bind: permission denied` | Ports below 1024 need the `CAP_NET_BIND_SERVICE` set-up in [section 7](#built-in-tls-with-lets-encrypt), or a reverse proxy. |
| `sandbox` line shows `"capabilities_dropped":false` and `dropping capabilities failed: operation not permitted` | The unit has the `CAP_NET_BIND_SERVICE` lines but not `SystemCallFilter=capset`. Uncomment it. |
| Startup fails with `landlock` or `seccomp` "required" | The kernel lacks Landlock (before 5.13, or disabled at boot) or seccomp. Update the kernel, or set `hardening.landlock: best_effort`. |
| Signing in succeeds but you are back on the login page | The browser dropped the session cookie: `auth.cookie_secure: true` while the browser uses `http://`. Use HTTPS, or `cookie_secure: false` only for a test on a closed network. |
| Everyone has the same address in the audit log; rate limits hit all participants at once | `server.trusted_proxies` does not include the reverse proxy's address. |
| Live views do not update, or update only every few seconds | The proxy buffers Server-Sent Events or does not pass WebSocket upgrades; use the nginx, Caddy or Apache example. |
| `413 Request Entity Too Large` when uploading a video | The proxy's body size limit: `client_max_body_size 70m;` in nginx, the `Content-Length` rule in the Apache example. |
| Phones refuse the address | A self-signed certificate: use `--ca` and trust `ca.pem` on the devices, or a Let's Encrypt certificate. |
| No e-mails arrive | `journalctl -u plenum | grep -i mail`. A `starttls` error means the server does not offer STARTTLS: use `security: tls` with port 465 if it supports that. |

The command-line reference is in [USAGE.md](USAGE.md#command-line-reference), and `plenum help COMMAND` prints the flags of each command.
