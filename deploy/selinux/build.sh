#!/bin/sh
# Build plenum.pp with the reference policy development Makefile.
# Requires: selinux-policy-devel (Fedora/RHEL) or selinux-policy-dev (Debian).
set -eu
cd "$(dirname "$0")"
DEVEL=${SELINUX_DEVEL:-/usr/share/selinux/devel/Makefile}
if [ ! -f "$DEVEL" ]; then
	DEVEL=/usr/share/selinux/default/include/Makefile
fi
[ -f "$DEVEL" ] || { echo "SELinux devel Makefile not found; install selinux-policy-devel" >&2; exit 1; }
make -f "$DEVEL" plenum.pp
echo "built $(pwd)/plenum.pp"
