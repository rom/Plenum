#!/bin/sh
# Get a Let's Encrypt certificate for Plenum's built-in TLS
# (server.tls.cert_file / key_file) with certbot, and keep it renewed.
#
#   sudo scripts/tls-letsencrypt.sh -d plenum.example.org -m admin@example.org
#
# certbot proves that you control the name over HTTP on port 80, so the name
# must point at this machine and port 80 must be reachable from the internet.
# By default certbot answers on port 80 itself (Plenum must not use port 80);
# with --webroot a web server you already run on port 80 answers instead.
#
# certbot keeps its files under /etc/letsencrypt, readable by root only. This
# script installs a deploy hook that copies the certificate and key to a
# directory of their own (default /etc/plenum/tls) that the plenum group can
# read, and reloads Plenum. certbot runs the hook after every renewal; its
# systemd timer or cron job renews certificates 30 days before they expire.
# Plenum also notices renewed files by itself within 30 seconds.
#
# Options:
#   -d, --domain NAME     a name to cover; repeat for more (the first one names
#                         the certificate)
#   -m, --email ADDRESS   for expiry and account notices from Let's Encrypt
#   --no-email            register without an e-mail address
#   --webroot DIR         answer the challenge from DIR, served on port 80 by a
#                         web server you run (DIR/.well-known/acme-challenge/)
#   --http-port N         port certbot listens on in standalone mode (default
#                         80; use another only when port 80 is forwarded to it)
#   --dir DIR             where to put cert.pem and key.pem (default:
#                         /etc/plenum/tls)
#   --group GROUP         group that may read the key (default: plenum)
#   --reload-cmd CMD      command run after each copy (default: reload the
#                         plenum systemd service when it is running)
#   --staging             use Let's Encrypt's test service (untrusted
#                         certificates, generous rate limits): try this first
#   --dry-run             check that a certificate could be issued; changes
#                         nothing
#   -h, --help            show this help
#   -- ARGS               pass the remaining arguments to certbot
#
# Needs certbot (for example `apt install certbot` or `dnf install certbot`)
# and root. Linux only.
set -eu

usage() {
	sed -n '2,/^set -eu/p' "$0" | sed '$d' | sed 's/^# \{0,1\}//'
}

die() {
	echo "tls-letsencrypt: $*" >&2
	exit 1
}

need_arg() {
	[ "$#" -ge 2 ] && [ -n "$2" ] || die "$1 needs a value"
}

# sq quotes a value for a POSIX shell script.
sq() {
	printf "'%s'" "$(printf '%s' "$1" | sed "s/'/'\\\\''/g")"
}

certbot=${CERTBOT:-certbot}
le_dir=${LETSENCRYPT_DIR:-/etc/letsencrypt}
domains=
email=
no_email=0
webroot=
http_port=
dest=/etc/plenum/tls
group=plenum
reload_cmd='if command -v systemctl >/dev/null 2>&1 && systemctl is-active --quiet plenum; then systemctl reload plenum; fi'
staging=0
dry_run=0

while [ "$#" -gt 0 ]; do
	case $1 in
	-d | --domain) need_arg "$@"; domains="$domains $2"; shift 2 ;;
	-m | --email) need_arg "$@"; email=$2; shift 2 ;;
	--no-email) no_email=1; shift ;;
	--webroot) need_arg "$@"; webroot=$2; shift 2 ;;
	--http-port) need_arg "$@"; http_port=$2; shift 2 ;;
	--dir) need_arg "$@"; dest=$2; shift 2 ;;
	--group) need_arg "$@"; group=$2; shift 2 ;;
	--reload-cmd) need_arg "$@"; reload_cmd=$2; shift 2 ;;
	--staging) staging=1; shift ;;
	--dry-run) dry_run=1; shift ;;
	-h | --help) usage; exit 0 ;;
	--) shift; break ;;
	*) die "unknown argument $1 (see --help)" ;;
	esac
done

[ -n "$domains" ] || die "name the certificate's domain with -d (see --help)"
for d in $domains; do
	printf '%s' "$d" | grep -Eq '^(\*\.)?([A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+[A-Za-z]{2,63}$' ||
		die "not a public domain name: $d (Let's Encrypt does not issue for IP addresses, localhost or single-label names; use scripts/tls-selfsigned.sh for those)"
	case $d in '*.'*) die "wildcard names need a DNS challenge: pass a certbot DNS plugin after -- and leave out --webroot" ;; esac
done
if [ -z "$email" ] && [ "$no_email" -eq 0 ]; then
	die "give an e-mail address with -m for expiry notices, or --no-email"
fi
if [ -n "$http_port" ]; then
	case $http_port in '' | *[!0-9]*) die "--http-port must be a number" ;; esac
	[ -z "$webroot" ] || die "--http-port is for standalone mode, not --webroot"
fi
case $dest in /*) ;; *) die "--dir must be an absolute path" ;; esac
[ -z "$webroot" ] || [ -d "$webroot" ] || die "--webroot $webroot is not a directory"
if [ "$(id -u)" -ne 0 ] && [ "${PLENUM_TLS_NO_ROOT:-}" != 1 ]; then
	die "run as root (for example with sudo): certbot and the copied key need it"
fi
command -v "$certbot" >/dev/null 2>&1 || die "certbot is not installed (for example: apt install certbot, or dnf install certbot)"
getent group "$group" >/dev/null 2>&1 || grep -q "^$group:" /etc/group 2>/dev/null ||
	die "group $group does not exist (create it, or pick another with --group)"

name=$(echo "$domains" | awk '{print $1}')
lineage="$le_dir/live/$name"
hook="$le_dir/plenum-deploy-hook-$name.sh"

# The arguments for certbot, built up in "$@" after any pass-through ones.
set -- certonly --non-interactive --agree-tos --keep-until-expiring \
	--cert-name "$name" --key-type ecdsa "$@"
for d in $domains; do set -- "$@" -d "$d"; done
if [ "$no_email" -eq 1 ]; then
	set -- "$@" --register-unsafely-without-email
else
	set -- "$@" -m "$email"
fi
if [ -n "$webroot" ]; then
	set -- "$@" --webroot -w "$webroot"
else
	set -- "$@" --standalone
	[ -z "$http_port" ] || set -- "$@" --http-01-port "$http_port"
fi
if [ "$staging" -eq 1 ]; then
	set -- "$@" --test-cert
elif [ -f "$lineage/cert.pem" ] && command -v openssl >/dev/null 2>&1 &&
	openssl x509 -noout -issuer -in "$lineage/cert.pem" 2>/dev/null | grep -q STAGING; then
	# A staging certificate from an earlier try is still valid: replace it
	# with a real one now instead of when it is due for renewal.
	set -- "$@" --force-renewal
fi

if [ "$dry_run" -eq 1 ]; then
	echo "Checking that Let's Encrypt would issue a certificate for:$domains"
	"$certbot" "$@" --dry-run
	echo "The dry run worked. Run again without --dry-run to get the certificate."
	exit 0
fi

# The deploy hook: copy the pair next to each other, readable by the group,
# each replaced by rename so Plenum never reads a half-written file.
mkdir -p "$le_dir"
umask 022
cat >"$hook.tmp" <<EOF
#!/bin/sh
# Made by Plenum's scripts/tls-letsencrypt.sh. certbot runs it after each
# renewal of the certificate $(sq "$name"): it copies the certificate and key
# to $(sq "$dest") for Plenum and reloads Plenum.
set -eu
lineage=\${RENEWED_LINEAGE:-$(sq "$lineage")}
[ "\$lineage" = $(sq "$lineage") ] || exit 0
dest=$(sq "$dest")
group=$(sq "$group")
mkdir -p "\$dest"
owner=
if [ "\$(id -u)" -eq 0 ]; then
	chown root:"\$group" "\$dest"
	owner="-o root"
fi
chmod 750 "\$dest"
install -m 644 \$owner -g "\$group" "\$lineage/fullchain.pem" "\$dest/.cert.pem.new"
install -m 640 \$owner -g "\$group" "\$lineage/privkey.pem" "\$dest/.key.pem.new"
mv -f "\$dest/.key.pem.new" "\$dest/key.pem"
mv -f "\$dest/.cert.pem.new" "\$dest/cert.pem"
$reload_cmd
EOF
chmod 755 "$hook.tmp"
mv -f "$hook.tmp" "$hook"

echo "Asking Let's Encrypt$( [ "$staging" -eq 0 ] || echo "'s staging service") for a certificate for:$domains"
"$certbot" "$@" --deploy-hook "$hook"

# certbot runs the hook only when it issued a new certificate; run it once
# more so the copies exist when the certificate was already there.
[ -f "$lineage/fullchain.pem" ] || die "certbot did not leave a certificate in $lineage"
RENEWED_LINEAGE=$lineage "$hook"

cat <<EOF

The certificate and key are in $dest (key readable by group $group).
certbot renews them automatically and runs $hook after each renewal.
Check that renewal is scheduled with:  systemctl list-timers 'certbot*'
(or look for certbot in /etc/cron.d), and test it with:  certbot renew --dry-run

Use them in Plenum's configuration:

  server:
    listen: ":443"
    public_url: https://$name
    tls:
      cert_file: $dest/cert.pem
      key_file: $dest/key.pem
    hsts: true
  auth:
    cookie_secure: true

Port 443 needs CAP_NET_BIND_SERVICE: see the comments in
deploy/systemd/plenum.service, or listen on 8443 behind a port forward.
EOF
[ "$staging" -eq 0 ] || echo "This is a staging certificate, which browsers do not trust. Run again without --staging for a real one."
