//go:build linux

package hardening

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/rom/plenum/internal/config"
)

// The sandbox is irreversible, so every Apply that changes the process runs
// in a re-executed copy of the test binary (helper-process pattern). When
// tests run with -cover, the child writes its counters into the parent's
// -test.gocoverdir so they are merged into the package coverage.

const helperEnv = "PLENUM_HARDENING_HELPER"

type helperResult struct {
	Status   map[string]any  `json:"status"`
	Err      string          `json:"err"`
	Checks   map[string]bool `json:"checks"`
	UID      int             `json:"uid"`
	NoNewPri bool            `json:"no_new_privs"`
}

func coverDir() string {
	if f := flag.Lookup("test.gocoverdir"); f != nil {
		return f.Value.String()
	}
	return ""
}

func runHelper(t *testing.T, scenario string, extraEnv ...string) helperResult {
	t.Helper()
	dir := t.TempDir()
	_ = os.Chmod(dir, 0o777)
	args := []string{"-test.run=^TestHelperProcess$", "-test.count=1"}
	cd := coverDir()
	if cd != "" && strings.HasPrefix(scenario, "privdrop") {
		// A child that dropped root cannot reach go test's private
		// coverage dir: give it a world-writable one and copy back.
		tmp, err := os.MkdirTemp("", "plenum-cover-")
		if err != nil {
			t.Fatal(err)
		}
		_ = os.Chmod(tmp, 0o777)
		defer func(real string) {
			ents, _ := os.ReadDir(tmp)
			for _, e := range ents {
				if b, err := os.ReadFile(filepath.Join(tmp, e.Name())); err == nil {
					_ = os.WriteFile(filepath.Join(real, e.Name()), b, 0o644)
				}
			}
			_ = os.RemoveAll(tmp)
		}(cd)
		cd = tmp
	}
	if cd != "" {
		args = append(args, "-test.gocoverdir="+cd)
	}
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), helperEnv+"="+scenario, "HELPER_DIR="+dir, "HELPER_OUTSIDE="+t.TempDir(), "HELPER_COVERDIR="+cd)
	cmd.Env = append(cmd.Env, extraEnv...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("helper %s failed: %v\n%s", scenario, err, out)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "RESULT ") {
			var r helperResult
			if err := json.Unmarshal([]byte(line[len("RESULT "):]), &r); err != nil {
				t.Fatal(err)
			}
			return r
		}
	}
	t.Fatalf("no result from helper:\n%s", out)
	return helperResult{}
}

// TestHelperProcess is not a real test: it is the body of the child process.
func TestHelperProcess(t *testing.T) {
	scenario := os.Getenv(helperEnv)
	if scenario == "" {
		t.Skip("helper process only")
	}
	dir := os.Getenv("HELPER_DIR")
	roFile := filepath.Join(dir, "config.yaml")
	_ = os.WriteFile(roFile, []byte("x: 1\n"), 0o644)
	rw := filepath.Join(dir, "data")
	_ = os.MkdirAll(rw, 0o777)
	outside := filepath.Join(os.Getenv("HELPER_OUTSIDE"), "outside.txt") // not granted to the sandbox
	_ = os.WriteFile(outside, []byte("secret"), 0o644)

	paths := Paths{ReadOnlyFiles: []string{roFile, filepath.Join(dir, "missing")}, ReadWriteDirs: []string{rw}, ReadOnlyDirs: []string{"/nonexistent-dir"}}
	if cd := os.Getenv("HELPER_COVERDIR"); cd != "" {
		paths.ReadWriteDirs = append(paths.ReadWriteDirs, cd)
	}
	var c config.Hardening
	switch scenario {
	case "full":
		c = config.Hardening{Enabled: true, Landlock: true, Seccomp: true, DropCaps: true, NoNewPrivs: true, StrictFailure: true}
	case "privdrop":
		c = config.Hardening{Enabled: true, RunAsUser: "nobody", RunAsGroup: "nogroup", NoNewPrivs: true, StrictFailure: true}
	case "privdrop-twice":
		c = config.Hardening{Enabled: true, RunAsUser: "nobody", StrictFailure: true}
	case "privdrop-default-group":
		c = config.Hardening{Enabled: true, RunAsUser: "nobody", StrictFailure: true}
	case "bad-user-strict":
		c = config.Hardening{Enabled: true, RunAsUser: "no-such-user-plenum", StrictFailure: true}
	case "bad-user-lenient":
		c = config.Hardening{Enabled: true, RunAsUser: "no-such-user-plenum", StrictFailure: false}
	case "bad-group":
		c = config.Hardening{Enabled: true, RunAsUser: "nobody", RunAsGroup: "no-such-group-plenum", StrictFailure: true}
	case "root-user":
		c = config.Hardening{Enabled: true, RunAsUser: "root", StrictFailure: true}
	case "seccomp-only":
		c = config.Hardening{Enabled: true, Seccomp: true}
	}
	st, err := Apply(c, paths)
	if scenario == "privdrop-twice" && err == nil {
		// Second Apply runs as the unprivileged user: the drop is skipped.
		st, err = Apply(c, paths)
	}
	res := helperResult{Status: st, Checks: map[string]bool{}, UID: os.Getuid()}
	if err != nil {
		res.Err = err.Error()
	}
	// Probe the sandbox.
	exe := exec.Command("/bin/true")
	res.Checks["exec_ok"] = exe.Run() == nil
	_, rerr := os.ReadFile(outside)
	res.Checks["read_outside_ok"] = rerr == nil
	_, rerr = os.ReadFile(roFile)
	res.Checks["read_config_ok"] = rerr == nil
	res.Checks["write_data_ok"] = os.WriteFile(filepath.Join(rw, "w"), []byte("x"), 0o600) == nil
	res.Checks["write_config_ok"] = os.WriteFile(roFile, []byte("y"), 0o600) == nil
	res.Checks["setuid0_ok"] = syscall.Setuid(0) == nil
	b, _ := json.Marshal(res)
	fmt.Println("RESULT " + string(b))
}

func TestApply_ChildFull(t *testing.T) {
	r := runHelper(t, "full")
	if r.Err != "" {
		t.Fatalf("strict hardening failed: %s (status %v)", r.Err, r.Status)
	}
	t.Run("security/seccomp-blocks-exec", func(t *testing.T) {
		if r.Checks["exec_ok"] {
			t.Fatal("execve must be denied after hardening")
		}
		sc, ok := r.Status["seccomp"].(map[string]any)
		if !ok || sc["mode"] != "denylist" {
			t.Fatalf("seccomp status %v", r.Status["seccomp"])
		}
	})
	t.Run("security/no-new-privs-and-caps", func(t *testing.T) {
		if r.Status["no_new_privs"] != "applied" {
			t.Fatalf("%v", r.Status["no_new_privs"])
		}
		if s, _ := r.Status["capabilities"].(string); !strings.HasPrefix(s, "cleared") {
			t.Fatalf("%v", r.Status["capabilities"])
		}
		if r.Status["privilege_drop"] != "disabled" {
			t.Fatal(r.Status["privilege_drop"])
		}
	})
	t.Run("security/landlock", func(t *testing.T) {
		ll, ok := r.Status["landlock"].(map[string]any)
		if !ok {
			t.Fatalf("landlock status %v", r.Status["landlock"])
		}
		if !r.Checks["read_config_ok"] || !r.Checks["write_data_ok"] {
			t.Fatalf("granted paths must stay usable: %v", r.Checks)
		}
		abi, _ := ll["abi"].(float64)
		if abi <= 0 || abi > 100 {
			t.Skipf("landlock not supported by this kernel (abi=%v); filesystem restriction not verifiable", ll["abi"])
		}
		if r.Checks["read_outside_ok"] {
			t.Fatal("landlock must block reading outside granted paths")
		}
		if r.Checks["write_config_ok"] {
			t.Fatal("config file must be read-only")
		}
	})
}

func TestApply_ChildPrivilegeDrop(t *testing.T) {
	if os.Getuid() != 0 {
		r := runHelper(t, "privdrop")
		if r.Status["privilege_drop"] != "skipped (not root)" {
			t.Fatalf("%v", r.Status)
		}
		return
	}
	t.Run("security/drop-to-nobody", func(t *testing.T) {
		r := runHelper(t, "privdrop")
		if r.Err != "" || r.UID == 0 || r.Status["privilege_drop"] != "uid=65534 gid=65534" {
			t.Fatalf("%+v", r)
		}
		if r.Checks["setuid0_ok"] {
			t.Fatal("privilege drop must be irreversible")
		}
	})
	t.Run("logical/default-group", func(t *testing.T) {
		r := runHelper(t, "privdrop-default-group")
		if r.Err != "" || r.UID == 0 {
			t.Fatalf("%+v", r)
		}
	})
	t.Run("edge/second-apply-skips-when-not-root", func(t *testing.T) {
		r := runHelper(t, "privdrop-twice")
		if r.Err != "" || r.Status["privilege_drop"] != "skipped (not root)" {
			t.Fatalf("%+v", r)
		}
	})
	t.Run("negative/unknown-user-strict", func(t *testing.T) {
		r := runHelper(t, "bad-user-strict")
		if r.Err == "" || !strings.HasPrefix(fmt.Sprint(r.Status["privilege_drop"]), "failed:") || r.UID != 0 {
			t.Fatalf("%+v", r)
		}
	})
	t.Run("resilience/unknown-user-lenient", func(t *testing.T) {
		r := runHelper(t, "bad-user-lenient")
		if r.Err != "" || !strings.HasPrefix(fmt.Sprint(r.Status["privilege_drop"]), "failed:") {
			t.Fatalf("best-effort must not error: %+v", r)
		}
	})
	t.Run("negative/unknown-group", func(t *testing.T) {
		r := runHelper(t, "bad-group")
		if r.Err == "" || r.UID != 0 {
			t.Fatalf("%+v", r)
		}
	})
	t.Run("security/refuse-root", func(t *testing.T) {
		r := runHelper(t, "root-user")
		if !strings.Contains(r.Err, "must not be root") {
			t.Fatalf("%+v", r)
		}
	})
}

func TestApply_ChildSeccompOnly(t *testing.T) {
	r := runHelper(t, "seccomp-only")
	if r.Checks["exec_ok"] || !r.Checks["read_outside_ok"] {
		t.Fatalf("seccomp only: %+v", r.Checks)
	}
	if r.Status["landlock"] != "disabled" {
		t.Fatal(r.Status)
	}
}

func TestSyscallExists(t *testing.T) {
	if !syscallExists("execve") {
		t.Fatal("execve exists everywhere")
	}
	if syscallExists("definitely_not_a_syscall") {
		t.Fatal("negative: unknown syscall reported as existing")
	}
	if syscallExists("") {
		t.Fatal("edge: empty name")
	}
	n := 0
	for _, s := range DeniedSyscalls {
		if syscallExists(s) {
			n++
		}
	}
	if n < len(DeniedSyscalls)-5 {
		t.Fatalf("only %d/%d denied syscalls resolvable", n, len(DeniedSyscalls))
	}
}
