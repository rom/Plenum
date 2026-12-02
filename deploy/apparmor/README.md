# AppArmor profile

`usr.local.bin.plenum` confines `/usr/local/bin/plenum` in enforce mode:

* network: TCP over IPv4/IPv6, UDP for DNS, Unix sockets for `sd_notify` and
  local database sockets; raw/packet sockets denied;
* files: read `/etc/plenum/**`, TLS roots, resolver and time-zone data;
  read/write/lock `/var/lib/plenum/**` and owned files in `/tmp`;
* denied: executing any program, `ptrace`, `mount`, every capability, shadow
  files and home directories.

```bash
sudo cp deploy/apparmor/usr.local.bin.plenum /etc/apparmor.d/
sudo apparmor_parser -r -W /etc/apparmor.d/usr.local.bin.plenum
sudo aa-status | grep plenum
sudo systemctl restart plenum
```

If you install the binary elsewhere, rename the file and change the
`profile plenum /usr/local/bin/plenum` line.

Troubleshooting: switch to complain mode with `sudo aa-complain plenum`,
reproduce, then inspect `journalctl -k | grep apparmor` (or `aa-logprof`) and
add the minimal rule. Return to enforce mode with `sudo aa-enforce plenum`.

Built-in TLS: add a read rule for your certificate directory, e.g.
`/etc/letsencrypt/{live,archive}/plenum.example.org/* r,`.
