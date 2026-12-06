#!/usr/bin/env python3
"""Generate (or check) the Kubernetes seccomp profile for Plenum.

The profile is an allow-list derived from the systemd unit
(deploy/systemd/plenum.service), whose SystemCallFilter= lines are read in
order (the first sets up an allow-list, later ones add to it, and "~" lines
remove from it); at present:

    SystemCallFilter=@system-service
    SystemCallFilter=~@privileged @resources @mount @debug @module @raw-io
                      @reboot @swap @obsolete @clock @cpu-emulation
    SystemCallFilter=@sandbox

minus the syscalls Plenum's in-process seccomp filter denies anyway
(internal/harden/syscalls_*.go), restricted to names that exist on x86_64
or aarch64. Two deliberate differences from the unit:

  * execve stays allowed: the container runtime applies this profile before
    it execs /usr/local/bin/plenum. Plenum's own filter denies execve and
    execveat as soon as it has started, so the process still cannot run
    other programs.
  * capset is allowed (systemd puts it in @privileged; the unit allows it
    only together with its opt-in CAP_NET_BIND_SERVICE lines): the sandbox
    drops any capabilities it still holds with capset, and some runtimes set
    capabilities after loading the profile. Under no_new_privs and with
    every capability dropped, capset can only lower privileges.

clone3 and io_uring_setup return ENOSYS (like Plenum's own filter) so that
libraries fall back to clone/epoll; everything else not listed fails with
EPERM, like SystemCallErrorNumber=EPERM.

--check also fails when a syscall recorded in observed-syscalls.json (what
scripts/seccomp-verify.py saw Plenum make on amd64 and arm64) is not
allowed by the profile.

The expansion of the systemd groups comes from the committed snapshot
systemd-syscall-groups.json, so the result does not depend on the systemd
or libseccomp version of the machine that runs this script.

Usage (needs the golang.org/x/sys module from go.mod):

    python3 -I deploy/kubernetes/seccomp/generate.py                   # rewrite generated files
    python3 -I deploy/kubernetes/seccomp/generate.py --check           # fail on drift (CI)
    python3 -I deploy/kubernetes/seccomp/generate.py --refresh-groups  # re-read systemd-analyze
                                                                       # into the snapshot, then
                                                                       # rewrite (review the diff)
"""

import json
import os
import re
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.abspath(os.path.join(HERE, "..", "..", ".."))
GROUPS = os.path.join(HERE, "systemd-syscall-groups.json")
OBSERVED = os.path.join(HERE, "observed-syscalls.json")
UNIT = os.path.join(ROOT, "deploy", "systemd", "plenum.service")
OUT = os.path.join(HERE, "plenum.json")
CHART_COPY = os.path.join(ROOT, "deploy", "helm", "plenum", "files", "seccomp", "plenum.json")
# The AppArmor profile is written by hand; it is only copied into the chart
# and the security-profiles-operator manifest.
APPARMOR = os.path.join(ROOT, "deploy", "kubernetes", "apparmor", "plenum")
CHART_APPARMOR = os.path.join(ROOT, "deploy", "helm", "plenum", "files", "apparmor", "plenum")
SPO = os.path.join(ROOT, "deploy", "kubernetes", "node-profiles", "security-profiles-operator.yaml")


def unit_filter():
    """The unit's active SystemCallFilter= lines as (deny, [names]) pairs."""
    out = []
    with open(UNIT, encoding="utf-8") as f:
        for line in f:
            line = line.strip()
            if line.startswith("SystemCallFilter="):
                v = line.split("=", 1)[1].strip()
                out.append((v.startswith("~"), v.lstrip("~").split()))
    if not out or out[0][0]:
        raise SystemExit("%s: the first SystemCallFilter= must be an allow-list" % UNIT)
    return out


# internal/harden/syscalls_amd64.go and syscalls_arm64.go (union). The Go
# test internal/harden/seccomp_profile_test.go checks this profile against
# the real lists, so drift between this copy and the Go code fails CI.
PLENUM_DENIED = """
execve execveat fork vfork ptrace process_vm_readv process_vm_writev kexec_load kexec_file_load
init_module finit_module delete_module mount umount2 pivot_root chroot swapon swapoff reboot
sethostname setdomainname acct bpf perf_event_open userfaultfd keyctl add_key request_key unshare
setns open_by_handle_at name_to_handle_at iopl ioperm personality quotactl lookup_dcookie
fanotify_init syslog vhangup clock_settime settimeofday adjtimex clock_adjtime move_pages
migrate_pages io_uring_setup io_uring_enter io_uring_register clone3 mount_setattr fsopen fsmount
fsconfig move_mount open_tree uselib kcmp
""".split()

EXTRA_ALLOW = ["execve", "capset"]
ENOSYS = ["clone3", "io_uring_setup"]


def systemd_groups_live():
    """Reads the syscall groups from this machine's systemd-analyze."""
    out = subprocess.run(["systemd-analyze", "syscall-filter", "--no-pager"], check=True,
                         capture_output=True, text=True).stdout
    out = re.sub(r"\x1b\[[0-9;]*m", "", out)
    groups, cur = {}, None
    for line in out.splitlines():
        s = line.strip()
        if not s or s.startswith("#"):
            continue
        if not line.startswith(" ") and s.startswith("@"):
            cur = s
            groups[cur] = []
        elif cur:
            groups[cur].append(s.split()[0])
    return groups


def systemd_version():
    out = subprocess.run(["systemd-analyze", "--version"], check=True, capture_output=True,
                         text=True).stdout
    return out.splitlines()[0].strip() if out else "unknown"


def systemd_groups():
    """Returns the committed snapshot of the systemd syscall groups.

    The expansion of groups such as @system-service depends on the systemd
    and libseccomp versions of the machine that runs systemd-analyze, so the
    profile is generated from a committed snapshot rather than from whatever
    machine happens to run the check. Refresh it deliberately with
    --refresh-groups and review the diff.
    """
    with open(GROUPS, encoding="utf-8") as f:
        return json.load(f)["groups"]


def expand(groups, name):
    out = set()
    for x in groups.get(name, []):
        out |= expand(groups, x) if x.startswith("@") else {x}
    return out


def arch_names():
    gomodcache = subprocess.run(["go", "env", "GOMODCACHE"], check=True, capture_output=True,
                                text=True, cwd=ROOT).stdout.strip()
    ver = subprocess.run(["go", "list", "-m", "-f", "{{.Version}}", "golang.org/x/sys"], check=True,
                         capture_output=True, text=True, cwd=ROOT).stdout.strip()
    names = set()
    for arch in ("amd64", "arm64"):
        path = os.path.join(gomodcache, "golang.org", "x", "sys@" + ver, "unix", "zsysnum_linux_%s.go" % arch)
        with open(path, encoding="utf-8") as f:
            for m in re.finditer(r"^\s*SYS_([A-Z0-9_]+)\s*=", f.read(), re.M):
                names.add(m.group(1).lower())
    return names


def build():
    groups = systemd_groups()
    allow = set()
    for deny, names in unit_filter():
        items = set()
        for n in names:
            items |= expand(groups, n) if n.startswith("@") else {n}
        allow = allow - items if deny else allow | items
    allow -= set(PLENUM_DENIED)
    allow |= set(EXTRA_ALLOW)
    allow &= arch_names()
    allow -= set(ENOSYS)
    return {
        "defaultAction": "SCMP_ACT_ERRNO",
        "defaultErrnoRet": 1,
        "architectures": ["SCMP_ARCH_X86_64", "SCMP_ARCH_AARCH64"],
        "syscalls": [
            {"names": sorted(allow), "action": "SCMP_ACT_ALLOW"},
            {"names": ENOSYS, "action": "SCMP_ACT_ERRNO", "errnoRet": 38},
        ],
    }


def render(profile):
    return json.dumps(profile, indent=2) + "\n"


def render_spo(profile, apparmor):
    """security-profiles-operator objects carrying the same two profiles."""
    lines = [
        "# Generated by deploy/kubernetes/seccomp/generate.py from seccomp/plenum.json",
        "# and apparmor/plenum. Do not edit by hand.",
        "#",
        "# For clusters running the security-profiles-operator",
        "# (https://github.com/kubernetes-sigs/security-profiles-operator), which",
        "# installs the profiles on every node. Apply into Plenum's namespace, then",
        "# point the pod at them:",
        "#   seccompProfile:   {type: Localhost, localhostProfile: operator/<namespace>/plenum.json}",
        "#   appArmorProfile:  {type: Localhost, localhostProfile: plenum}",
        "apiVersion: security-profiles-operator.x-k8s.io/v1beta1",
        "kind: SeccompProfile",
        "metadata:",
        "  name: plenum",
        "  labels:",
        "    app.kubernetes.io/part-of: plenum",
        "spec:",
        "  # Syscalls not listed fail with EPERM (the runtime's default errno).",
        "  defaultAction: %s" % profile["defaultAction"],
        "  architectures: [%s]" % ", ".join(profile["architectures"]),
        "  syscalls:",
    ]
    for s in profile["syscalls"]:
        lines.append("    - action: %s" % s["action"])
        if "errnoRet" in s:
            lines.append("      errnoRet: %d" % s["errnoRet"])
        lines.append("      names:")
        lines.extend("        - %s" % n for n in s["names"])
    lines += [
        "---",
        "apiVersion: security-profiles-operator.x-k8s.io/v1alpha1",
        "kind: AppArmorProfile",
        "metadata:",
        "  name: plenum",
        "  labels:",
        "    app.kubernetes.io/part-of: plenum",
        "spec:",
        "  policy: |",
    ]
    lines.extend(("    " + l).rstrip() for l in apparmor.splitlines())
    return "\n".join(lines) + "\n"


def outputs():
    profile = build()
    with open(APPARMOR, encoding="utf-8") as f:
        apparmor = f.read()
    return profile, {
        OUT: render(profile),
        CHART_COPY: render(profile),
        CHART_APPARMOR: apparmor,
        SPO: render_spo(profile, apparmor),
    }


def refresh_groups():
    groups = systemd_groups_live()
    data = {"generated_with": systemd_version(),
            "groups": {k: sorted(v) for k, v in sorted(groups.items())}}
    with open(GROUPS, "w", encoding="utf-8") as f:
        f.write(json.dumps(data, indent=2) + "\n")
    print("wrote %d syscall groups from %s" % (len(groups), data["generated_with"]))


def main():
    if "--refresh-groups" in sys.argv[1:]:
        refresh_groups()
    profile, files = outputs()
    if "--check" in sys.argv[1:]:
        bad = False
        allowed = set(profile["syscalls"][0]["names"]) | set(ENOSYS)
        try:
            with open(OBSERVED, encoding="utf-8") as f:
                observed = json.load(f)
        except FileNotFoundError:
            observed = {}
        for arch, v in sorted(observed.items()):
            if arch.startswith("_"):
                continue
            for n in sorted(set(v["all"]) - allowed):
                print("%s: %s was seen in use (observed-syscalls.json) but is not allowed" % (arch, n),
                      file=sys.stderr)
                bad = True
        for path, text in files.items():
            try:
                with open(path, encoding="utf-8") as f:
                    current = f.read()
            except FileNotFoundError:
                current = None
            if current != text:
                print("%s is out of date: run python3 -I deploy/kubernetes/seccomp/generate.py"
                      % os.path.relpath(path, ROOT), file=sys.stderr)
                bad = True
        return 1 if bad else 0
    for path, text in files.items():
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w", encoding="utf-8") as f:
            f.write(text)
    print("wrote %d allowed syscalls" % len(profile["syscalls"][0]["names"]))
    return 0


if __name__ == "__main__":
    sys.exit(main())
