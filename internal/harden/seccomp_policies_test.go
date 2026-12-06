//go:build linux && (amd64 || arm64)

package harden

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// The three syscall policies must agree with each other and with what
// Plenum was seen to do:
//
//   - deploy/systemd/plenum.service, SystemCallFilter= (an allow-list),
//   - deploy/kubernetes/seccomp/plenum.json (generated from the unit),
//   - the in-process deny-list (syscalls_amd64.go, syscalls_arm64.go),
//
// and deploy/kubernetes/seccomp/observed-syscalls.json, recorded by
// scripts/seccomp-verify.py --record from end-to-end runs on amd64 and
// arm64 (see docs/SECURITY.md#verifying-the-syscall-filters).

const (
	unitPath     = "../../deploy/systemd/plenum.service"
	groupsPath   = "../../deploy/kubernetes/seccomp/systemd-syscall-groups.json"
	observedPath = "../../deploy/kubernetes/seccomp/observed-syscalls.json"
)

// unitFilter returns the unit's SystemCallFilter= allow-list, expanded
// with the committed systemd group snapshot. With optIn, the commented
// "#SystemCallFilter=" lines count too (the unit's optional
// CAP_NET_BIND_SERVICE set-up).
func unitFilter(t *testing.T, optIn bool) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(groupsPath)
	if err != nil {
		t.Fatal(err)
	}
	var snap struct {
		Groups map[string][]string `json:"groups"`
	}
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	var expand func(string, map[string]bool)
	expand = func(name string, into map[string]bool) {
		if !strings.HasPrefix(name, "@") {
			into[name] = true
			return
		}
		members, ok := snap.Groups[name]
		if !ok {
			t.Fatalf("unknown syscall group %s", name)
		}
		for _, m := range members {
			expand(m, into)
		}
	}
	f, err := os.Open(unitPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	allow := map[string]bool{}
	first := true
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if optIn {
			line = strings.TrimPrefix(line, "#")
		}
		v, ok := strings.CutPrefix(line, "SystemCallFilter=")
		if !ok {
			continue
		}
		deny := strings.HasPrefix(v, "~")
		if first && deny {
			t.Fatal("the unit's first SystemCallFilter= must be an allow-list")
		}
		first = false
		items := map[string]bool{}
		for _, n := range strings.Fields(strings.TrimPrefix(v, "~")) {
			expand(n, items)
		}
		for n := range items {
			if deny {
				delete(allow, n)
			} else {
				allow[n] = true
			}
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if len(allow) < 100 {
		t.Fatalf("the unit's filter expands to only %d syscalls", len(allow))
	}
	return allow
}

// deniedBothArches reads the in-process deny-list of amd64 and arm64 from
// the source, so the check does not depend on the architecture running it.
func deniedBothArches(t *testing.T) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	re := regexp.MustCompile(`unix\.SYS_([A-Z0-9_]+)`)
	for _, f := range []string{"syscalls_amd64.go", "syscalls_arm64.go"} {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(raw), -1) {
			out[strings.ToLower(m[1])] = true
		}
	}
	for n := range deniedNames {
		if !out[n] {
			t.Fatalf("%s is in deniedNames but not found in syscalls_%s.go", n, runtime.GOARCH)
		}
	}
	return out
}

// nativeNames are the syscall names of x86_64 and aarch64, from the
// golang.org/x/sys version in go.mod.
func nativeNames(t *testing.T) map[string]bool {
	t.Helper()
	gobin := filepath.Join(runtime.GOROOT(), "bin", "go")
	dir, err := exec.Command(gobin, "list", "-m", "-f", "{{.Dir}}", "golang.org/x/sys").Output()
	if err != nil || strings.TrimSpace(string(dir)) == "" {
		t.Skipf("cannot locate golang.org/x/sys sources: %v", err)
	}
	out := map[string]bool{}
	re := regexp.MustCompile(`(?m)^\s*SYS_([A-Z0-9_]+)\s*=`)
	for _, arch := range []string{"amd64", "arm64"} {
		raw, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(dir)), "unix", "zsysnum_linux_"+arch+".go"))
		if err != nil {
			t.Skipf("golang.org/x/sys sources: %v", err)
		}
		for _, m := range re.FindAllStringSubmatch(string(raw), -1) {
			out[strings.ToLower(m[1])] = true
		}
	}
	return out
}

func profileActions(t *testing.T) (allow, enosys map[string]bool) {
	t.Helper()
	p, _ := loadProfile(t)
	allow, enosys = map[string]bool{}, map[string]bool{}
	for _, s := range p.Syscalls {
		for _, n := range s.Names {
			if s.Action == "SCMP_ACT_ALLOW" {
				allow[n] = true
			} else if s.ErrnoRet != nil && *s.ErrnoRet == 38 {
				enosys[n] = true
			}
		}
	}
	return allow, enosys
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// The Kubernetes profile is exactly the unit's filter minus the in-process
// deny-list, plus execve and capset, restricted to x86_64 and aarch64
// names, as deploy/kubernetes/seccomp/generate.py makes it. A change to the
// unit, the snapshot or syscalls_*.go without regenerating fails here (and
// in generate.py --check).
func TestSeccompPoliciesProfileMatchesUnit(t *testing.T) {
	unit := unitFilter(t, false)
	denied := deniedBothArches(t)
	native := nativeNames(t)
	allow, enosys := profileActions(t)
	want := map[string]bool{}
	for n := range unit {
		if !denied[n] && native[n] {
			want[n] = true
		}
	}
	// The two documented differences (generate.py, KUBERNETES.md).
	want["execve"], want["capset"] = true, true
	for n := range enosys {
		delete(want, n)
	}
	var missing, extra []string
	for n := range want {
		if !allow[n] {
			missing = append(missing, n)
		}
	}
	for n := range allow {
		if !want[n] {
			extra = append(extra, n)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing) > 0 || len(extra) > 0 {
		t.Fatalf("plenum.json is out of sync with the systemd unit: missing %v, extra %v; run make seccomp-profile",
			missing, extra)
	}
}

// Everything Plenum was seen to make is allowed by both outer policies, and
// nothing it makes once sandboxed is on the in-process deny-list.
func TestSeccompPoliciesAllowObservedSyscalls(t *testing.T) {
	raw, err := os.ReadFile(observedPath)
	if err != nil {
		t.Fatal(err)
	}
	var obs map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obs); err != nil {
		t.Fatal(err)
	}
	allow, enosys := profileActions(t)
	unit := unitFilter(t, true)
	denied := deniedBothArches(t)
	for _, arch := range []string{"amd64", "arm64"} {
		var v struct {
			All       []string `json:"all"`
			Sandboxed []string `json:"sandboxed"`
		}
		if err := json.Unmarshal(obs[arch], &v); err != nil || len(v.All) < 30 {
			t.Fatalf("observed-syscalls.json has no usable %s record (%v): run scripts/seccomp-verify.py --record", arch, err)
		}
		if len(v.Sandboxed) == 0 && arch == runtime.GOARCH {
			t.Errorf("%s: no syscalls recorded after the in-process filter", arch)
		}
		for _, n := range v.All {
			if !allow[n] && !enosys[n] {
				t.Errorf("%s: %s is used by Plenum but not allowed by plenum.json", arch, n)
			}
			if !unit[n] {
				t.Errorf("%s: %s is used by Plenum but not allowed by the systemd unit", arch, n)
			}
		}
		for _, n := range v.Sandboxed {
			if denied[n] {
				t.Errorf("%s: %s is used after sandboxing but the in-process filter denies it", arch, n)
			}
		}
	}
	// The unit's opt-in lines add only what the port-443 set-up needs.
	base := unitFilter(t, false)
	var optIn []string
	for n := range unit {
		if !base[n] {
			optIn = append(optIn, n)
		}
	}
	sort.Strings(optIn)
	if strings.Join(optIn, " ") != "capset" {
		t.Errorf("the unit's commented SystemCallFilter= lines add %v, want only capset", optIn)
	}
}

// Syscalls the Go runtime and Plenum's start-up need on each architecture,
// whether or not the recorded run happened to make them: arm64 has no
// open, stat, access, unlink, epoll_wait or pipe; amd64 code (modernc.org's
// SQLite) uses the old names, and Go's runtime and x/term use the rest.
func TestSeccompPoliciesAllowPerArchitectureEssentials(t *testing.T) {
	allow, _ := profileActions(t)
	unit := unitFilter(t, false)
	essentials := map[string][]string{
		"amd64": {"arch_prctl", "open", "stat", "lstat", "access", "unlink", "rename", "mkdir", "rmdir",
			"readlink", "pipe2", "epoll_pwait", "epoll_create1", "ioctl", "prlimit64", "sched_getaffinity",
			"faccessat2", "openat", "newfstatat", "statx", "getdents64", "fchmod", "fchmodat", "utimensat"},
		"arm64": {"openat", "newfstatat", "faccessat", "faccessat2", "unlinkat", "renameat", "renameat2", "mkdirat",
			"readlinkat", "pipe2", "epoll_pwait", "epoll_create1", "ppoll", "dup3", "ioctl", "prlimit64",
			"sched_getaffinity", "getdents64", "fchmodat", "utimensat", "statx"},
	}
	for arch, names := range essentials {
		for _, n := range names {
			if !allow[n] {
				t.Errorf("%s: %s must be allowed by plenum.json", arch, n)
			}
			if !unit[n] {
				t.Errorf("%s: %s must be allowed by the systemd unit", arch, n)
			}
		}
	}
}
