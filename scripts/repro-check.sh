#!/bin/sh
# Reproducible build check: clone the current commit into two different
# directories, build the release binaries in each (at different times, with
# separate Go build caches and different umasks), and compare the SHA256SUMS.
#
#   scripts/repro-check.sh                 # linux/amd64 only (fast)
#   scripts/repro-check.sh all             # every release platform
#   scripts/repro-check.sh linux/arm64 ... # chosen platforms
#
# Only committed changes are checked: the clones are of HEAD.
set -eu
cd "$(dirname "$0")/.."

case "${1:-}" in
"") targets=linux/amd64 ;;
all) targets= ;;
*) targets=$* ;;
esac

root=$(git rev-parse --show-toplevel)
work=$(mktemp -d "${TMPDIR:-/tmp}/plenum-repro.XXXXXX")
trap 'chmod -R u+w "$work" 2>/dev/null; rm -rf "$work"' EXIT INT TERM

build() { # n umask
	dir="$work/src-$1-$(date +%s)"
	git clone --quiet --no-hardlinks "$root" "$dir"
	git -C "$dir" checkout --quiet --detach "$(git rev-parse HEAD)"
	(
		cd "$dir"
		umask "$2"
		# shellcheck disable=SC2086 # $targets is a word list
		GOCACHE="$work/cache-$1" \
			scripts/release-build.sh "$work/out-$1" $targets >/dev/null
	)
}

echo "repro-check: commit $(git rev-parse --short HEAD), targets: ${targets:-all}"
build 1 022
sleep 2 # a different wall clock: nothing may depend on it
build 2 077

if cmp -s "$work/out-1/SHA256SUMS" "$work/out-2/SHA256SUMS"; then
	cat "$work/out-1/SHA256SUMS"
	echo "repro-check: OK, both builds are byte-identical"
else
	echo "repro-check: FAILED, the builds differ:" >&2
	diff "$work/out-1/SHA256SUMS" "$work/out-2/SHA256SUMS" >&2 || true
	exit 1
fi
