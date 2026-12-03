#!/bin/sh
# Build the release binaries of the commit checked out in the current
# directory, exactly as .github/workflows/release.yml does, and write
# SHA256SUMS. scripts/repro-check.sh runs this twice to prove the build is
# reproducible, and anyone can run it on a clone of a release tag to
# compare their binaries with the published ones.
#
#   scripts/release-build.sh OUTDIR [GOOS/GOARCH ...]
#
# VERSION defaults to `git describe --tags --always`; the build date is the
# commit time (SOURCE_DATE_EPOCH), never the clock. The embedded web app is
# the committed web/dist: it is not rebuilt here.
set -eu

out=${1:?usage: release-build.sh OUTDIR [GOOS/GOARCH ...]}
shift
targets=${*:-linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64}

if [ -n "$(git status --porcelain --untracked-files=no)" ]; then
	echo "release-build: the working tree has uncommitted changes; commit or use a clean clone" >&2
	exit 1
fi
commit=$(git rev-parse HEAD)
: "${SOURCE_DATE_EPOCH:=$(git log -1 --format=%ct)}"
: "${VERSION:=$(git describe --tags --always)}"
export SOURCE_DATE_EPOCH

bi=github.com/rom/plenum/internal/buildinfo
ldflags="-s -w -buildid= -X main.version=$VERSION -X $bi.Commit=$commit -X $bi.Date=$SOURCE_DATE_EPOCH"

mkdir -p "$out"
for t in $targets; do
	goos=${t%/*}
	goarch=${t#*/}
	ext=
	[ "$goos" = windows ] && ext=.exe
	name="plenum_${VERSION}_${goos}_${goarch}${ext}"
	echo "building $name"
	# -trimpath drops local paths; -buildvcs embeds the commit and its time
	# (identical in every clean clone); -buildid= drops the build ID, which
	# would otherwise vary with the toolchain's action cache.
	CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch \
		go build -trimpath -buildvcs=true -ldflags "$ldflags" -o "$out/$name" ./cmd/plenum
done

(
	cd "$out"
	# Sorted names and a fixed locale keep SHA256SUMS itself reproducible.
	LC_ALL=C ls plenum_* | LC_ALL=C sort | while read -r f; do
		if command -v sha256sum >/dev/null 2>&1; then sha256sum "$f"; else shasum -a 256 "$f"; fi
	done >SHA256SUMS
)
cat "$out/SHA256SUMS"
