#!/bin/sh
# Tests for scripts/tls-selfsigned.sh and scripts/tls-letsencrypt.sh.
#
#   scripts/tls-scripts-test.sh            (make test-tls-scripts)
#
# The self-signed tests use the real openssl. The Let's Encrypt tests use a
# fake certbot that records its arguments and leaves a certificate where
# certbot would, so they need no network. With PLENUM=path/to/plenum, a
# server is also started with a generated certificate and reached over HTTPS.
set -eu
cd "$(dirname "$0")/.."
root=$(pwd)
self=$root/scripts/tls-selfsigned.sh
le=$root/scripts/tls-letsencrypt.sh

t=$(mktemp -d "${TMPDIR:-/tmp}/plenum-tls-test.XXXXXX")
pid=
cleanup() {
	[ -z "$pid" ] || kill "$pid" 2>/dev/null || true
	rm -rf "$t"
}
trap cleanup EXIT INT TERM

pass=0
fail() {
	echo "FAIL: $*" >&2
	exit 1
}
ok() {
	pass=$((pass + 1))
	echo "ok   $*"
}
mode() { stat -c %a "$1" 2>/dev/null || stat -f %Lp "$1"; }
# matches checks that a certificate and key belong together.
matches() {
	[ "$(openssl x509 -noout -pubkey -in "$1" | openssl sha256)" = "$(openssl pkey -pubout -in "$2" | openssl sha256)" ]
}
sans() { openssl x509 -noout -text -in "$1" | grep -A1 'Subject Alternative Name' | tail -1; }

# ---- tls-selfsigned.sh ----------------------------------------------------

"$self" -o "$t/a" >"$t/out" || fail "default run"
[ -f "$t/a/cert.pem" ] && [ -f "$t/a/key.pem" ] || fail "default run wrote no pair"
matches "$t/a/cert.pem" "$t/a/key.pem" || fail "key does not match the certificate"
sans "$t/a/cert.pem" | grep -q 'DNS:localhost' || fail "localhost missing"
sans "$t/a/cert.pem" | grep -q 'IP Address:127.0.0.1' || fail "127.0.0.1 missing"
[ "$(mode "$t/a/key.pem")" = 600 ] || fail "key mode $(mode "$t/a/key.pem"), want 600"
grep -q "cert_file: $t" "$t/out" || grep -q 'cert_file: /' "$t/out" || fail "no config snippet"
ok "self-signed: default names, matching key, private key mode, config snippet"

if "$self" -o "$t/a" >/dev/null 2>"$t/err"; then fail "overwrote without --force"; fi
grep -q 'already exists' "$t/err" || fail "unclear overwrite error"
old=$(openssl x509 -noout -fingerprint -in "$t/a/cert.pem")
"$self" -o "$t/a" --force -d 30 plenum.lan 10.1.2.3 fe80::1 >/dev/null || fail "--force"
[ "$old" != "$(openssl x509 -noout -fingerprint -in "$t/a/cert.pem")" ] || fail "--force kept the old certificate"
s=$(sans "$t/a/cert.pem")
case $(echo "$s" | tr '[:lower:]' '[:upper:]') in *DNS:PLENUM.LAN*'IP ADDRESS:10.1.2.3'*'IP ADDRESS:FE80'*) ;; *) fail "names: $s" ;; esac
openssl x509 -noout -subject -in "$t/a/cert.pem" | grep -q 'plenum.lan' || fail "CN is not the first name"
openssl x509 -noout -checkend $((31 * 86400)) -in "$t/a/cert.pem" >/dev/null && fail "--days 30 not applied"
openssl x509 -noout -text -in "$t/a/cert.pem" | grep -q 'TLS Web Server Authentication' || fail "no serverAuth"
ok "self-signed: refuses to overwrite, --force, DNS and IP names, --days"

for bad in 'a b;c' '-x' '.lead' 'semi;colon'; do
	if "$self" -o "$t/bad" -- "$bad" >/dev/null 2>&1; then fail "accepted name $bad"; fi
done
if "$self" -o "$t/bad" --days 0 >/dev/null 2>&1; then fail "accepted --days 0"; fi
if "$self" --nope >/dev/null 2>&1; then fail "accepted an unknown option"; fi
"$self" --help | grep -q 'self-signed' || fail "--help"
ok "self-signed: rejects bad names and options"

"$self" -o "$t/ca" --ca plenum.lan >"$t/out" || fail "--ca"
grep -q 'Made a new local CA' "$t/out" || fail "no CA made"
openssl verify -CAfile "$t/ca/ca.pem" "$t/ca/cert.pem" >/dev/null || fail "leaf does not verify against the CA"
[ "$(mode "$t/ca/ca-key.pem")" = 600 ] || fail "CA key mode"
openssl x509 -noout -text -in "$t/ca/cert.pem" | grep -q 'CA:FALSE' || fail "leaf is a CA"
ca1=$(openssl x509 -noout -fingerprint -in "$t/ca/ca.pem")
"$self" -o "$t/ca" --ca --force plenum.lan 192.168.1.20 >"$t/out" || fail "--ca again"
grep -q 'Reusing the local CA' "$t/out" || fail "CA not reused"
[ "$ca1" = "$(openssl x509 -noout -fingerprint -in "$t/ca/ca.pem")" ] || fail "CA changed"
openssl verify -CAfile "$t/ca/ca.pem" "$t/ca/cert.pem" >/dev/null || fail "new leaf does not verify"
ok "self-signed: --ca makes a CA once, reuses it, leaves verify"

if [ "$(id -u)" -eq 0 ]; then
	"$self" -o "$t/own" --owner "root:$(id -gn)" >/dev/null || fail "--owner"
	[ "$(mode "$t/own/key.pem")" = 640 ] || fail "--owner key mode $(mode "$t/own/key.pem"), want 640"
	ok "self-signed: --owner makes the key group-readable"
fi

# ---- tls-letsencrypt.sh (fake certbot) -------------------------------------

# The Let's Encrypt script is for Linux servers (certbot, install -g).
if [ "$(uname -s)" = Linux ]; then

le_dir=$t/le
mkdir -p "$t/bin" "$le_dir"
cat >"$t/bin/certbot" <<EOF
#!/bin/sh
# Fake certbot: record the arguments, leave a pair in live/NAME, run the hook.
printf '%s\n' "\$@" >"$t/certbot.args"
name= hook= dry=0
while [ "\$#" -gt 0 ]; do
	case \$1 in
	--cert-name) name=\$2; shift ;;
	--deploy-hook) hook=\$2; shift ;;
	--dry-run) dry=1 ;;
	esac
	shift
done
[ "\$dry" -eq 0 ] || exit 0
mkdir -p "$le_dir/live/\$name"
"$self" -o "$le_dir/live/\$name" --force "\$name" >/dev/null
cp "$le_dir/live/\$name/cert.pem" "$le_dir/live/\$name/fullchain.pem"
cp "$le_dir/live/\$name/key.pem" "$le_dir/live/\$name/privkey.pem"
[ -z "\$hook" ] || RENEWED_LINEAGE="$le_dir/live/\$name" "\$hook"
EOF
chmod +x "$t/bin/certbot"
grp=$(id -gn)
run_le() {
	PLENUM_TLS_NO_ROOT=1 CERTBOT="$t/bin/certbot" LETSENCRYPT_DIR="$le_dir" "$le" "$@"
}

for args in '' '-d 10.0.0.1 --no-email' '-d localhost --no-email' '-d *.example.org --no-email' \
	'-d plenum.example.org' '-d plenum.example.org --no-email --dir rel' \
	'-d plenum.example.org --no-email --webroot /nonexistent'; do
	# shellcheck disable=SC2086 # split on purpose
	if run_le $args --group "$grp" --dry-run >/dev/null 2>&1; then fail "accepted: $args"; fi
done
if run_le -d plenum.example.org --no-email --group no-such-group-xyz >/dev/null 2>&1; then fail "accepted a missing group"; fi
ok "letsencrypt: rejects missing, IP, local and wildcard names, no e-mail, bad paths and groups"

run_le -d plenum.example.org -m ops@example.org --dry-run --group "$grp" >/dev/null || fail "--dry-run"
grep -qx -- '--dry-run' "$t/certbot.args" || fail "--dry-run not passed to certbot"
[ ! -e "$le_dir/plenum-deploy-hook-plenum.example.org.sh" ] || fail "--dry-run installed a hook"
ok "letsencrypt: --dry-run passes through and changes nothing"

run_le -d plenum.example.org -d www.plenum.example.org -m ops@example.org --staging \
	--dir "$t/plenum-tls" --group "$grp" --reload-cmd "touch '$t/reloaded'" -- --rsa-key-size 4096 >"$t/out" ||
	fail "letsencrypt run"
a=$(tr '\n' ' ' <"$t/certbot.args")
for want in 'certonly' '--non-interactive' '--agree-tos' '--cert-name plenum.example.org' '-d plenum.example.org' \
	'-d www.plenum.example.org' '-m ops@example.org' '--standalone' '--test-cert' '--key-type ecdsa' '--rsa-key-size 4096' '--deploy-hook'; do
	case " $a " in *" $want "*) ;; *) fail "certbot args lack '$want': $a" ;; esac
done
[ -f "$t/plenum-tls/cert.pem" ] && [ -f "$t/plenum-tls/key.pem" ] || fail "pair not copied"
matches "$t/plenum-tls/cert.pem" "$t/plenum-tls/key.pem" || fail "copied pair does not match"
[ "$(mode "$t/plenum-tls/key.pem")" = 640 ] || fail "copied key mode $(mode "$t/plenum-tls/key.pem")"
[ "$(mode "$t/plenum-tls/cert.pem")" = 644 ] || fail "copied cert mode"
[ -e "$t/reloaded" ] || fail "reload command not run"
grep -q 'staging certificate' "$t/out" || fail "no staging note"
grep -q "cert_file: $t/plenum-tls/cert.pem" "$t/out" || fail "no config snippet"
ok "letsencrypt: certbot arguments, copied pair and modes, reload, config snippet"

hook=$le_dir/plenum-deploy-hook-plenum.example.org.sh
[ -x "$hook" ] || fail "hook not installed"
rm -f "$t/reloaded"
RENEWED_LINEAGE="$le_dir/live/other.example.org" "$hook" || fail "hook failed for another certificate"
[ ! -e "$t/reloaded" ] || fail "hook acted on another certificate"
old=$(openssl x509 -noout -fingerprint -in "$t/plenum-tls/cert.pem")
"$self" -o "$le_dir/live/plenum.example.org" --force plenum.example.org >/dev/null
cp "$le_dir/live/plenum.example.org/cert.pem" "$le_dir/live/plenum.example.org/fullchain.pem"
cp "$le_dir/live/plenum.example.org/key.pem" "$le_dir/live/plenum.example.org/privkey.pem"
RENEWED_LINEAGE="$le_dir/live/plenum.example.org" "$hook" || fail "hook failed on renewal"
[ "$old" != "$(openssl x509 -noout -fingerprint -in "$t/plenum-tls/cert.pem")" ] || fail "renewal not copied"
[ -e "$t/reloaded" ] || fail "no reload after renewal"
ok "letsencrypt: the hook copies renewals of its own certificate only"

run_le -d plenum.example.org --no-email --webroot "$t" --dir "$t/plenum-tls" --group "$grp" \
	--reload-cmd true >/dev/null || fail "webroot run"
a=$(tr '\n' ' ' <"$t/certbot.args")
case " $a " in *" --webroot -w $t "*) ;; *) fail "webroot args: $a" ;; esac
case " $a " in *" --register-unsafely-without-email "*) ;; *) fail "--no-email args: $a" ;; esac
case " $a " in *" --standalone "* | *" --test-cert "*) fail "webroot run used standalone or staging: $a" ;; esac
ok "letsencrypt: --webroot and --no-email"
fi

# ---- A real server with a generated certificate ----------------------------

if [ -n "${PLENUM:-}" ]; then
	command -v curl >/dev/null 2>&1 || fail "curl is needed for the server test"
	"$self" -o "$t/srv" --ca --force localhost 127.0.0.1 >/dev/null
	port=$((20000 + $$ % 20000))
	cat >"$t/plenum.yaml" <<EOF
server:
  listen: "127.0.0.1:$port"
  public_url: https://localhost:$port
  tls:
    cert_file: $t/srv/cert.pem
    key_file: $t/srv/key.pem
database:
  driver: sqlite
  dsn: file:$t/plenum.db
auth:
  cookie_secure: true
hardening:
  data_dir: $t/data
EOF
	"$PLENUM" serve -config "$t/plenum.yaml" >"$t/server.log" 2>&1 &
	pid=$!
	i=0
	until curl -fsS --cacert "$t/srv/ca.pem" "https://localhost:$port/healthz" >/dev/null 2>&1; do
		i=$((i + 1))
		[ "$i" -lt 60 ] || { cat "$t/server.log" >&2; fail "server did not answer over HTTPS"; }
		sleep 0.5
	done
	ok "server: serves the generated certificate, trusted through the local CA"
fi

echo "$pass passed"
