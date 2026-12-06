# systemd deployment

```bash
sudo install -m 0755 bin/plenum /usr/local/bin/plenum
sudo install -m 0644 deploy/systemd/plenum.sysusers.conf /usr/lib/sysusers.d/plenum.conf
sudo install -m 0644 deploy/systemd/plenum.tmpfiles.conf /usr/lib/tmpfiles.d/plenum.conf
sudo systemd-sysusers && sudo systemd-tmpfiles --create
sudo install -m 0640 -g plenum config/production-postgres.yaml /etc/plenum/plenum.yaml
sudo install -m 0644 deploy/systemd/plenum.service /etc/systemd/system/plenum.service
sudo -u plenum plenum config check -config /etc/plenum/plenum.yaml
sudo systemctl daemon-reload && sudo systemctl enable --now plenum
journalctl -u plenum -f
```

Create the first administrator:

```bash
sudo -u plenum PLENUM_CONFIG=/etc/plenum/plenum.yaml plenum user add -email you@example.org -role admin -password
```

`-password` asks for the password without showing it; use `-genpw` instead to
have one generated and printed once. `plenum user list` shows the accounts, and
`plenum help` every command.

## Layers of protection

The unit is one of several independent layers:

1. **systemd sandbox** (this unit): read-only OS, private /tmp and /dev, no
   capabilities, syscall allow-list (`@system-service` minus privileged
   groups, plus `@sandbox` so the in-process Landlock and seccomp layers can
   be installed), only IPv4/IPv6/Unix sockets, `MemoryDenyWriteExecute` (Go does not
   need W+X memory).
2. **In-process hardening** (`hardening:` in the config): `no_new_privs`,
   capability drop, Landlock (file system limited to the state directory,
   TLS roots, resolver files) and a seccomp deny-list (no `execve`, `ptrace`,
   `mount`, `bpf`, …). These still apply when Plenum runs outside systemd.
3. **MAC**: AppArmor (`deploy/apparmor`) or SELinux (`deploy/selinux`).

`Type=notify` is used: Plenum signals `READY=1` only after it is listening
and sandboxed, so dependent units start against a ready server.

## Expected `systemd-analyze security plenum`

With this unit the exposure level should be about **1.5 – 2.0 "OK"** (green).
Remaining findings are expected and deliberate:

| Finding | Why |
|---|---|
| `RestrictAddressFamilies=` allows AF_INET/AF_INET6 | It is a network server |
| `IPAddressDeny=` not set | Depends on your network; see commented lines |
| `RootDirectory=`/`RootImage=` not set | Use `ProtectSystem=strict` instead |
| `PrivateNetwork=` off | It is a network server |
| `DeviceAllow=` | `PrivateDevices=yes` already gives a minimal /dev |

If you enable the `CAP_NET_BIND_SERVICE` alternative (with `SystemCallFilter=capset`), the score rises slightly.

## Port below 1024

Prefer a reverse proxy (examples/nginx, examples/caddy) on 443. If Plenum must
bind 443 itself, use the commented `CAP_NET_BIND_SERVICE` lines, uncomment
`SystemCallFilter=capset` (Plenum drops the capability once it listens, and
`capset` is otherwise filtered as part of `@privileged`), and set
`server.listen: ":443"` plus `server.tls`. The `sandbox` line in the journal
then shows `"capabilities_dropped":true` and no warnings. `scripts/tls-letsencrypt.sh` gets a
Let's Encrypt certificate that the `plenum` group can read and keeps it
renewed, and `scripts/tls-selfsigned.sh` makes a self-signed one for testing
(see [TLS certificates](../../docs/CONFIG.md#tls-certificates)).
