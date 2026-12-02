//go:build linux

package harden

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func TestBuildFilter(t *testing.T) {
	prog := buildFilter(0xc000003e, []uintptr{1, 2}, map[uintptr]bool{2: true}, true)
	// load arch, check, ret, load nr, x32 check (2), 2 syscalls (4), allow
	if len(prog) != 4+2+4+1 {
		t.Fatalf("len %d", len(prog))
	}
	if prog[0].Code != bpfLdWAbs || prog[0].K != 4 || prog[1].K != 0xc000003e || prog[3].K != 0 {
		t.Fatal("arch check")
	}
	if prog[4].Code != bpfJgeK || prog[4].K != 0x40000000 {
		t.Fatal("x32 check")
	}
	if prog[7].K != unix.SECCOMP_RET_ERRNO|uint32(unix.EPERM) || prog[9].K != unix.SECCOMP_RET_ERRNO|uint32(unix.ENOSYS) {
		t.Fatalf("errno returns %x %x", prog[7].K, prog[9].K)
	}
	if last := prog[len(prog)-1]; last.Code != bpfRetK || last.K != unix.SECCOMP_RET_ALLOW {
		t.Fatal("default allow")
	}
	if p := buildFilter(1, nil, nil, false); len(p) != 5 {
		t.Fatal("no x32")
	}
	// Every jump stays within the program.
	for i, ins := range prog {
		if ins.Code == bpfJeqK || ins.Code == bpfJgeK {
			if i+1+int(ins.Jt) >= len(prog) || i+1+int(ins.Jf) >= len(prog) {
				t.Fatalf("jump out of range at %d", i)
			}
		}
	}
}

func TestDeniedSyscalls(t *testing.T) {
	d := deniedSyscalls()
	if _, _, ok := auditArch(); ok && len(d) < 40 {
		t.Fatalf("deny list too short: %d", len(d))
	}
	seen := map[uintptr]bool{}
	for _, nr := range d {
		if seen[nr] {
			t.Fatalf("duplicate syscall %d", nr)
		}
		seen[nr] = true
	}
	for _, must := range []uintptr{unix.SYS_EXECVE, unix.SYS_PTRACE, unix.SYS_BPF, unix.SYS_MOUNT} {
		if !seen[must] {
			t.Errorf("syscall %d not denied", must)
		}
	}
	for _, must := range []uintptr{unix.SYS_READ, unix.SYS_WRITE, unix.SYS_FUTEX, unix.SYS_MMAP, unix.SYS_CLONE} {
		if seen[must] {
			t.Errorf("syscall %d needed by Go runtime is denied", must)
		}
	}
	for nr := range enosysSyscalls() {
		if !seen[nr] {
			t.Errorf("enosys syscall %d not in deny list", nr)
		}
	}
}

func TestHandledForAndRuleAccess(t *testing.T) {
	v1, v2, v3, v5 := handledFor(1), handledFor(2), handledFor(3), handledFor(5)
	if v1&unix.LANDLOCK_ACCESS_FS_REFER != 0 || v2&unix.LANDLOCK_ACCESS_FS_REFER == 0 || v2&unix.LANDLOCK_ACCESS_FS_TRUNCATE != 0 ||
		v3&unix.LANDLOCK_ACCESS_FS_TRUNCATE == 0 || v3&unix.LANDLOCK_ACCESS_FS_IOCTL_DEV != 0 || v5&unix.LANDLOCK_ACCESS_FS_IOCTL_DEV == 0 {
		t.Fatal("handledFor")
	}
	fileRights := uint64(llFileRead | llFileWrite | unix.LANDLOCK_ACCESS_FS_TRUNCATE | unix.LANDLOCK_ACCESS_FS_EXECUTE | unix.LANDLOCK_ACCESS_FS_IOCTL_DEV)
	for _, abi := range []int{1, 2, 3, 5} {
		h := handledFor(abi)
		for _, dir := range []bool{true, false} {
			for _, w := range []bool{true, false} {
				a := ruleAccess(dir, w, h)
				if a&^h != 0 {
					t.Errorf("abi %d: rights beyond handled", abi)
				}
				if !dir && a&^fileRights != 0 {
					t.Errorf("abi %d: directory-only rights on a file (EINVAL)", abi)
				}
				if a&unix.LANDLOCK_ACCESS_FS_EXECUTE != 0 {
					t.Error("execute granted")
				}
				if !w && a&(llFileWrite|unix.LANDLOCK_ACCESS_FS_REMOVE_FILE) != 0 {
					t.Error("write on read-only path")
				}
			}
		}
	}
}

// withFakeAllThreads replaces the all-threads syscall for the duration of
// a test so process-wide state is not changed.
func withFakeAllThreads(t *testing.T, fail map[uintptr]syscall.Errno) *[]uintptr {
	var calls []uintptr
	old := allThreads
	allThreads = func(trap, a1, a2, a3 uintptr) (uintptr, uintptr, syscall.Errno) {
		calls = append(calls, trap)
		return 0, 0, fail[trap]
	}
	oldS := seccompCall
	seccompCall = func(a1, a2, a3 uintptr) (uintptr, uintptr, syscall.Errno) {
		calls = append(calls, unix.SYS_SECCOMP)
		return 0, 0, fail[unix.SYS_SECCOMP]
	}
	t.Cleanup(func() { allThreads, seccompCall = old, oldS })
	return &calls
}

func landlockAvailable() bool {
	_, err := landlockABI()
	return err == nil
}

func TestApply_InProcessFake(t *testing.T) {
	calls := withFakeAllThreads(t, nil)
	dir := t.TempDir()
	r, err := Apply(Options{NoNewPrivs: true, DropCapabilities: true, Landlock: BestEffort, Seccomp: BestEffort,
		ReadOnly: []string{"/etc/hostname", "/missing"}, ReadWrite: []string{dir}})
	if err != nil {
		t.Fatal(err)
	}
	if !r.NoNewPrivs || !r.CapabilitiesDrop {
		t.Fatalf("%+v", r)
	}
	if landlockAvailable() && (!r.Landlock || r.LandlockABI < 1) {
		t.Fatalf("landlock not reported: %+v", r)
	}
	if _, _, ok := auditArch(); ok && (!r.Seccomp || r.SeccompDenied == 0) {
		t.Fatalf("seccomp not reported: %+v", r)
	}
	if len(*calls) == 0 {
		t.Fatal("fake not used")
	}
}

func TestApply_Off(t *testing.T) {
	calls := withFakeAllThreads(t, nil)
	r, err := Apply(Options{Landlock: Off, Seccomp: Off})
	if err != nil || r.NoNewPrivs || r.Landlock || r.Seccomp || len(*calls) != 0 {
		t.Fatalf("%+v %v %v", r, err, *calls)
	}
}

func TestApply_Failures(t *testing.T) {
	// no_new_privs failure: fatal when something is required, warning otherwise.
	withFakeAllThreads(t, map[uintptr]syscall.Errno{unix.SYS_PRCTL: unix.EPERM})
	if _, err := Apply(Options{NoNewPrivs: true, Landlock: Required, Seccomp: Off}); err == nil {
		t.Fatal("required with failing nnp accepted")
	}
	r, err := Apply(Options{NoNewPrivs: true, Landlock: Off, Seccomp: Off})
	if err != nil || r.NoNewPrivs || len(r.Warnings) != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	// capset failure is a warning.
	withFakeAllThreads(t, map[uintptr]syscall.Errno{unix.SYS_CAPSET: unix.EPERM})
	r, _ = Apply(Options{DropCapabilities: true, Landlock: Off, Seccomp: Off})
	if eff := capEff(t); eff != 0 && (r.CapabilitiesDrop || len(r.Warnings) == 0) {
		t.Fatalf("capset failure not reported: %+v", r)
	}
	// landlock restrict failure.
	if landlockAvailable() {
		withFakeAllThreads(t, map[uintptr]syscall.Errno{unix.SYS_LANDLOCK_RESTRICT_SELF: unix.EPERM})
		if _, err := Apply(Options{Landlock: Required, Seccomp: Off}); err == nil {
			t.Fatal("landlock failure not fatal when required")
		}
		r, err = Apply(Options{Landlock: BestEffort, Seccomp: Off})
		if err != nil || r.Landlock {
			t.Fatal("best effort landlock")
		}
	}
	// seccomp install failure.
	if _, _, ok := auditArch(); ok {
		withFakeAllThreads(t, map[uintptr]syscall.Errno{unix.SYS_SECCOMP: unix.EINVAL})
		if _, err := Apply(Options{Landlock: Off, Seccomp: Required}); err == nil {
			t.Fatal("seccomp failure not fatal when required")
		}
		r, err = Apply(Options{Landlock: Off, Seccomp: BestEffort})
		if err != nil || r.Seccomp {
			t.Fatal("best effort seccomp")
		}
	}
}

func TestApplyLandlock_BadPath(t *testing.T) {
	if !landlockAvailable() {
		t.Skip("landlock unavailable")
	}
	withFakeAllThreads(t, nil)
	if _, err := applyLandlock([]string{"/definitely/missing"}, nil); err == nil {
		t.Fatal("missing ro path accepted")
	}
	if _, err := applyLandlock(nil, []string{"/definitely/missing"}); err == nil {
		t.Fatal("missing rw path accepted")
	}
}

func capEff(t *testing.T) uint64 {
	f, err := os.Open("/proc/self/status")
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	v, err := parseCapEff(f)
	if err != nil {
		t.Skip(err)
	}
	return v
}

// childArgs re-runs this test binary for a single test, keeping the
// coverage directory flag so the child's coverage is merged.
func childArgs(test string) (args []string, coverDir string) {
	for _, a := range os.Args[1:] {
		if strings.HasPrefix(a, "-test.gocoverdir=") {
			args = append(args, a)
			coverDir = strings.TrimPrefix(a, "-test.gocoverdir=")
		}
	}
	return append(args, "-test.run=^"+test+"$", "-test.v"), coverDir
}

func runChild(t *testing.T, mode string, env ...string) string {
	t.Helper()
	args, coverDir := childArgs("TestHardenChild")
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), append(env, "PLENUM_HARDEN_CHILD="+mode, "PLENUM_COVERDIR="+coverDir)...)
	out, err := cmd.CombinedOutput()
	if strings.Contains(string(out), "SKIP-CHILD") {
		t.Skip(strings.TrimSpace(string(out)))
	}
	if err != nil {
		t.Fatalf("child %s failed: %v\n%s", mode, err, out)
	}
	return string(out)
}

// TestHardenChild runs only inside a re-executed child process and applies
// real, irreversible sandboxing there.
func TestHardenChild(t *testing.T) {
	mode := os.Getenv("PLENUM_HARDEN_CHILD")
	if mode == "" {
		t.Skip("child helper")
	}
	rw := []string{os.Getenv("PLENUM_ALLOWED")}
	if d := os.Getenv("PLENUM_COVERDIR"); d != "" {
		rw = append(rw, d)
	}
	// Coverage builds read their meta-data next to the test binary and may
	// write a profile into the working directory at exit.
	rw = append(rw, filepath.Dir(filepath.Dir(os.Args[0])))
	if wd, err := os.Getwd(); err == nil {
		rw = append(rw, wd)
	}
	if _, _, e := allThreads(unix.SYS_GETPID, 0, 0, 0); e == unix.ENOTSUP {
		// AllThreadsSyscall is unavailable in cgo builds (e.g. -race);
		// Plenum is built with CGO_ENABLED=0.
		t.Log("SKIP-CHILD all-threads syscalls unsupported in cgo builds")
		return
	}
	switch mode {
	case "landlock":
		if !landlockAvailable() {
			t.Log("SKIP-CHILD landlock unavailable")
			return
		}
		r, err := Apply(Options{NoNewPrivs: true, Landlock: Required, Seccomp: Off, ReadWrite: rw})
		if err != nil || !r.Landlock {
			t.Fatalf("apply: %+v %v", r, err)
		}
		allowed := filepath.Join(os.Getenv("PLENUM_ALLOWED"), "ok.txt")
		if err := os.WriteFile(allowed, []byte("ok"), 0o600); err != nil {
			t.Fatalf("write in allowed dir denied: %v", err)
		}
		if _, err := os.ReadFile(allowed); err != nil {
			t.Fatalf("read in allowed dir denied: %v", err)
		}
		if _, err := os.ReadFile(os.Getenv("PLENUM_SECRET")); !os.IsPermission(err) {
			t.Fatalf("reading a non-allowed file: want EACCES, got %v", err)
		}
		if err := os.WriteFile("/etc/hosts.plenum-test", []byte("x"), 0o600); err == nil {
			t.Fatal("write outside sandbox allowed")
		}
		if _, err := os.ReadFile("/etc/resolv.conf"); err != nil && !os.IsNotExist(err) {
			t.Fatalf("default read-only path denied: %v", err)
		}
		t.Log("LANDLOCK-ENFORCED")
	case "seccomp":
		if _, _, ok := auditArch(); !ok {
			t.Log("SKIP-CHILD seccomp arch unsupported")
			return
		}
		r, err := Apply(Options{NoNewPrivs: true, DropCapabilities: true, Landlock: Off, Seccomp: Required})
		if err != nil || !r.Seccomp {
			t.Fatalf("apply: %+v %v", r, err)
		}
		if _, _, e := syscall.Syscall(unix.SYS_PTRACE, unix.PTRACE_TRACEME, 0, 0); e != unix.EPERM {
			t.Fatalf("ptrace: want EPERM, got %v", e)
		}
		if err := syscall.Exec("/bin/true", []string{"true"}, nil); err != unix.EPERM {
			t.Fatalf("execve: want EPERM, got %v", err)
		}
		if _, _, e := syscall.Syscall(unix.SYS_CLONE3, 0, 0, 0); e != unix.ENOSYS {
			t.Fatalf("clone3: want ENOSYS, got %v", e)
		}
		if _, err := os.ReadFile("/proc/self/status"); err != nil {
			t.Fatalf("normal syscalls broken: %v", err)
		}
		f, _ := os.Open("/proc/self/status")
		eff, _ := parseCapEff(f)
		f.Close()
		if eff != 0 {
			t.Fatalf("capabilities still effective: %x", eff)
		}
		t.Log("SECCOMP-ENFORCED")
	}
}

func TestLandlock_EnforcedInChild(t *testing.T) {
	allowed, secretDir := t.TempDir(), t.TempDir()
	secret := filepath.Join(secretDir, "secret.txt")
	os.WriteFile(secret, []byte("top secret"), 0o600)
	out := runChild(t, "landlock", "PLENUM_ALLOWED="+allowed, "PLENUM_SECRET="+secret)
	if !strings.Contains(out, "LANDLOCK-ENFORCED") {
		t.Fatalf("child output:\n%s", out)
	}
}

func TestSeccomp_EnforcedInChild(t *testing.T) {
	out := runChild(t, "seccomp", "PLENUM_ALLOWED="+t.TempDir())
	if !strings.Contains(out, "SECCOMP-ENFORCED") {
		t.Fatalf("child output:\n%s", out)
	}
}
