package hardening

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/config"
)

func TestSQLiteDir(t *testing.T) {
	wd, _ := os.Getwd()
	cases := []struct{ name, dsn, want string }{
		{"logical/file-uri-with-params", "file:/var/lib/plenum/plenum.db?_pragma=foreign_keys(1)", "/var/lib/plenum"},
		{"logical/plain-path", "/data/x.db", "/data"},
		{"logical/relative", "file:plenum.db", wd},
		{"edge/memory", ":memory:", ""},
		{"edge/file-memory", "file::memory:?cache=shared", ""},
		{"edge/mode-memory", "file:foo?mode=memory", ""},
		{"edge/empty", "", ""},
		{"edge/only-query", "file:?x=1", ""},
		{"encoding/nordic-path", "file:/srv/möte/åäö.db", "/srv/möte"},
		{"whitespace/space-in-path", "file:/srv/my dir/p.db?x", "/srv/my dir"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := SQLiteDir(c.dsn); got != c.want {
				t.Fatalf("SQLiteDir(%q)=%q want %q", c.dsn, got, c.want)
			}
		})
	}
}

func TestPrepareTempDir(t *testing.T) {
	t.Setenv("TMPDIR", os.Getenv("TMPDIR")) // restored after the test
	dir := t.TempDir()
	got, err := PrepareTempDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(dir, "tmp") || os.Getenv("TMPDIR") != got {
		t.Fatalf("got %q TMPDIR=%q", got, os.Getenv("TMPDIR"))
	}
	fi, err := os.Stat(got)
	if err != nil || !fi.IsDir() || fi.Mode().Perm() != 0o700 {
		t.Fatalf("security: temp dir perms %v %v", fi.Mode(), err)
	}
	t.Run("logical/idempotent", func(t *testing.T) {
		if _, err := PrepareTempDir(dir); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("negative/data-dir-is-a-file", func(t *testing.T) {
		f := filepath.Join(t.TempDir(), "file")
		_ = os.WriteFile(f, nil, 0o600)
		if _, err := PrepareTempDir(f); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("negative/env-setenv-fails", func(t *testing.T) {
		// A NUL byte is invalid in an environment value.
		if _, err := PrepareTempDir(filepath.Join(t.TempDir(), "a\x00b")); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestSplitExisting(t *testing.T) {
	d := t.TempDir()
	f := filepath.Join(d, "f.txt")
	_ = os.WriteFile(f, []byte("x"), 0o600)
	files, dirs := splitExisting([]string{f, d, filepath.Join(d, "missing"), ""})
	if len(files) != 1 || files[0] != f || len(dirs) != 1 || dirs[0] != d {
		t.Fatalf("files %v dirs %v", files, dirs)
	}
	files, dirs = splitExisting(nil)
	if files != nil || dirs != nil {
		t.Fatal("edge/nil input")
	}
}

func TestDeniedSyscallsList(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range DeniedSyscalls {
		if seen[s] {
			t.Fatalf("regression: duplicate %s", s)
		}
		seen[s] = true
	}
	for _, must := range []string{"execve", "execveat", "ptrace", "mount", "bpf", "setuid", "capset", "unshare"} {
		if !seen[must] {
			t.Fatalf("security: %s must be denied", must)
		}
	}
	if len(DefaultPaths()) == 0 {
		t.Fatal()
	}
	for _, p := range DefaultPaths() {
		if !filepath.IsAbs(p) || strings.HasPrefix(p, "/home") || p == "/" {
			t.Fatalf("security: suspicious default path %q", p)
		}
	}
}

func TestApply_Disabled(t *testing.T) {
	st, err := Apply(config.Hardening{Enabled: false, Seccomp: true, Landlock: true}, Paths{})
	if err != nil {
		t.Fatal(err)
	}
	if st["enabled"] != false || st["platform"] != runtime.GOOS+"/"+runtime.GOARCH {
		t.Fatalf("%v", st)
	}
	if _, ok := st["seccomp"]; ok && runtime.GOOS == "linux" {
		t.Fatal("disabled hardening must not run steps")
	}
}

func TestApply_EnabledAllStepsOff(t *testing.T) {
	// Enabled but every step off: safe to run in-process.
	st, err := Apply(config.Hardening{Enabled: true, StrictFailure: true}, Paths{})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "linux" {
		for _, k := range []string{"privilege_drop", "no_new_privs", "capabilities", "landlock", "seccomp"} {
			if st[k] != "disabled" {
				t.Fatalf("%s=%v", k, st[k])
			}
		}
	}
}
