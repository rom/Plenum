# SELinux policy module

Confines Plenum in its own domain `plenum_t` (Fedora, RHEL, Rocky, Alma).

| Type | Labels |
|---|---|
| `plenum_exec_t` | `/usr/local/bin/plenum`, `/usr/bin/plenum` |
| `plenum_etc_t` | `/etc/plenum(/.*)?` — read only |
| `plenum_var_lib_t` | `/var/lib/plenum(/.*)?` — database, `secret.key` |
| `plenum_tmp_t` | temporary files created in /tmp |
| `plenum_port_t` | the listen port (label with `semanage`) |

Allowed: bind its port, connect to PostgreSQL/MySQL/HTTPS (OIDC), DNS,
read TLS certificates and time zones, `sd_notify`, syslog. No capabilities,
no exec of other programs, no access to user homes.

## Build and install

```bash
sudo dnf install selinux-policy-devel policycoreutils-python-utils
make -C deploy/selinux            # builds plenum.pp
sudo make -C deploy/selinux install
```

`install` loads the module, relabels files and assigns port 8080:

```bash
sudo semodule -i plenum.pp
sudo restorecon -Rv /usr/local/bin/plenum /etc/plenum /var/lib/plenum
sudo semanage port -a -t plenum_port_t -p tcp 8080
ls -Z /usr/local/bin/plenum && ps -eZ | grep plenum
```

Using another port? `sudo semanage port -a -t plenum_port_t -p tcp 9090`.
Behind nginx: `sudo setsebool -P httpd_can_network_connect 1`, or use the
`plenum_tcp_connect(httpd_t)` interface from a local module.

## Built-in TLS

With `server.tls`, Plenum reads the certificate and key at start and again
whenever a renewal replaces them. The policy allows reading files labelled
`cert_t` (`miscfiles_read_generic_certs`), as `/etc/pki` is. Check the
label of your certificate directory with `ls -Zd`; if it is not `cert_t`,
label it, including certbot's `archive/` directory, which the `live/`
links point into:

```bash
sudo semanage fcontext -a -t cert_t '/srv/tls(/.*)?'
sudo restorecon -Rv /srv/tls
```

## When something is denied

```bash
sudo ausearch -m AVC,USER_AVC -c plenum -ts recent
sudo ausearch -m AVC -c plenum -ts recent | audit2allow -m plenumlocal
```

Review every suggested rule — never blindly load `audit2allow -M` output.
For temporary diagnosis run the domain permissive:
`sudo semanage permissive -a plenum_t` (remove with `-d`).
