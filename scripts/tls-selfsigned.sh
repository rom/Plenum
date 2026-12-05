#!/bin/sh
# Make a self-signed TLS certificate for Plenum's built-in TLS
# (server.tls.cert_file / key_file), for testing and closed networks.
#
#   scripts/tls-selfsigned.sh [options] [name ...]
#
# Each name becomes a subject alternative name: an IPv4 or IPv6 address
# becomes an IP entry, anything else a DNS entry. Without names the
# certificate covers localhost, 127.0.0.1, ::1 and this machine's host name.
#
# Options:
#   -o, --out DIR     where to write cert.pem and key.pem (default: ./tls)
#   -d, --days N      validity in days (default: 397; browsers refuse longer
#                     lifetimes for certificates signed by an installed CA)
#   --ca              sign with a local certificate authority instead of
#                     making a single self-signed certificate. The CA
#                     (ca.pem, ca-key.pem) is made once and reused, so devices
#                     that trust it keep trusting later certificates. Phones
#                     and tablets only accept a certificate whose CA you have
#                     installed and trusted on them.
#   --ca-days N       validity of a new CA in days (default: 3650)
#   --owner USER:GROUP  chown cert.pem and key.pem (needs root), e.g.
#                     root:plenum so the service can read the key
#   -f, --force       replace an existing cert.pem and key.pem
#   -h, --help        show this help
#
# Examples:
#   scripts/tls-selfsigned.sh
#   scripts/tls-selfsigned.sh --ca plenum.lan 192.168.1.20
#   sudo scripts/tls-selfsigned.sh -o /etc/plenum/tls --owner root:plenum plenum.example.org
#
# Needs openssl (OpenSSL 1.1.1 or later, or LibreSSL). Works on Linux and macOS.
set -eu

usage() {
	sed -n '2,/^set -eu/p' "$0" | sed '$d' | sed 's/^# \{0,1\}//'
}

die() {
	echo "tls-selfsigned: $*" >&2
	exit 1
}

need_arg() {
	[ "$#" -ge 2 ] && [ -n "$2" ] || die "$1 needs a value"
}

is_number() {
	case $1 in '' | *[!0-9]*) return 1 ;; esac
	[ "$1" -gt 0 ]
}

out=./tls
days=397
ca_days=3650
use_ca=0
owner=
force=0
names=

while [ "$#" -gt 0 ]; do
	case $1 in
	-o | --out) need_arg "$@"; out=$2; shift 2 ;;
	-d | --days) need_arg "$@"; days=$2; shift 2 ;;
	--ca) use_ca=1; shift ;;
	--ca-days) need_arg "$@"; ca_days=$2; shift 2 ;;
	--owner) need_arg "$@"; owner=$2; shift 2 ;;
	-f | --force) force=1; shift ;;
	-h | --help) usage; exit 0 ;;
	--) shift; break ;;
	-*) die "unknown option $1 (see --help)" ;;
	*) names="$names $1"; shift ;;
	esac
done
for n in "$@"; do names="$names $n"; done

is_number "$days" || die "--days must be a positive number"
is_number "$ca_days" || die "--ca-days must be a positive number"
command -v openssl >/dev/null 2>&1 || die "openssl is not installed"

if [ -z "$names" ]; then
	host=$(hostname 2>/dev/null || true)
	names="localhost 127.0.0.1 ::1"
	case $host in '' | localhost) ;; *) names="$names $host" ;; esac
fi

# Subject alternative names: IP entries for addresses, DNS entries for the rest.
san=
cn=
for n in $names; do
	case $n in
	*[!0-9A-Za-z.:*-]* | .* | -*) die "not a host name or address: $n" ;;
	esac
	if printf '%s' "$n" | grep -Eq '^[0-9]+(\.[0-9]+){3}$' || case $n in *:*) true ;; *) false ;; esac; then
		entry="IP:$n"
	else
		entry="DNS:$n"
	fi
	san="${san:+$san,}$entry"
	[ -n "$cn" ] || cn=$n
done

mkdir -p "$out"
cert="$out/cert.pem"
key="$out/key.pem"
if [ "$force" -eq 0 ] && { [ -e "$cert" ] || [ -e "$key" ]; }; then
	die "$cert or $key already exists (use --force to replace them)"
fi

tmp=$(mktemp -d "${TMPDIR:-/tmp}/plenum-tls.XXXXXX")
trap 'rm -rf "$tmp"' EXIT INT TERM
umask 077

# The extensions go through a config file rather than -addext, which older
# OpenSSL and LibreSSL releases lack.
cat >"$tmp/openssl.cnf" <<EOF
[req]
distinguished_name = dn
prompt = no
[dn]
CN = $cn
[leaf]
basicConstraints = critical, CA:FALSE
keyUsage = critical, digitalSignature, keyEncipherment
extendedKeyUsage = serverAuth
subjectAltName = $san
subjectKeyIdentifier = hash
[ca]
basicConstraints = critical, CA:TRUE, pathlen:0
keyUsage = critical, keyCertSign, cRLSign
subjectKeyIdentifier = hash
EOF

# ECDSA P-256: small, fast, and accepted by every current browser.
openssl ecparam -genkey -name prime256v1 -noout -out "$tmp/key.pem" 2>/dev/null ||
	die "could not make a key"

if [ "$use_ca" -eq 1 ]; then
	ca="$out/ca.pem"
	ca_key="$out/ca-key.pem"
	if [ ! -e "$ca" ] || [ ! -e "$ca_key" ]; then
		[ ! -e "$ca" ] && [ ! -e "$ca_key" ] || die "only one of $ca and $ca_key exists; move it away first"
		openssl ecparam -genkey -name prime256v1 -noout -out "$tmp/ca-key.pem" 2>/dev/null
		openssl req -new -x509 -config "$tmp/openssl.cnf" -extensions ca \
			-subj "/CN=Plenum local CA ($(hostname 2>/dev/null || echo local))" \
			-key "$tmp/ca-key.pem" -days "$ca_days" -sha256 -out "$tmp/ca.pem" ||
			die "could not make the CA"
		mv "$tmp/ca-key.pem" "$ca_key"
		chmod 600 "$ca_key"
		chmod 644 "$tmp/ca.pem"
		mv "$tmp/ca.pem" "$ca"
		echo "Made a new local CA: $ca (its key $ca_key stays private)"
	else
		echo "Reusing the local CA $ca"
	fi
	openssl req -new -config "$tmp/openssl.cnf" -key "$tmp/key.pem" -out "$tmp/req.csr" ||
		die "could not make the certificate request"
	openssl x509 -req -in "$tmp/req.csr" -CA "$ca" -CAkey "$ca_key" -CAcreateserial \
		-CAserial "$tmp/ca.srl" -extfile "$tmp/openssl.cnf" -extensions leaf \
		-days "$days" -sha256 -out "$tmp/cert.pem" 2>/dev/null ||
		die "could not sign the certificate"
else
	openssl req -new -x509 -config "$tmp/openssl.cnf" -extensions leaf \
		-key "$tmp/key.pem" -days "$days" -sha256 -out "$tmp/cert.pem" ||
		die "could not make the certificate"
fi

chmod 644 "$tmp/cert.pem"
chmod 600 "$tmp/key.pem"
if [ -n "$owner" ]; then
	chown "$owner" "$tmp/cert.pem" "$tmp/key.pem" || die "could not chown to $owner"
	# The group (for example plenum) needs to read the key.
	chmod 640 "$tmp/key.pem"
fi
# Plenum reloads a pair replaced by rename while it runs; move the key first
# so a check between the two moves at worst sees a mismatch, which it skips.
mv -f "$tmp/key.pem" "$key"
mv -f "$tmp/cert.pem" "$cert"

abs() { (cd "$(dirname "$1")" && printf '%s/%s\n' "$(pwd -P)" "$(basename "$1")"); }
echo "Wrote $(abs "$cert") and $(abs "$key"), valid for $days days, for: $(echo "$san" | sed 's/,/, /g')"
cat <<EOF

Use it in Plenum's configuration:

  server:
    listen: ":8443"
    public_url: https://$cn:8443
    tls:
      cert_file: $(abs "$cert")
      key_file: $(abs "$key")
  auth:
    cookie_secure: true

EOF
if [ "$use_ca" -eq 1 ]; then
	echo "Install and trust $(abs "$out/ca.pem") on each browser, phone or tablet that will connect."
else
	echo "Browsers will warn that the certificate is not trusted. Use --ca to make a CA you can install on devices."
fi
