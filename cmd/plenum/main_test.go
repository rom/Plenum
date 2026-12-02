package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/store"
)

type env struct {
	dir, cfg, dsn string
}

func newEnv(t *testing.T, extra string) *env {
	t.Helper()
	dir := t.TempDir()
	dsn := "file:" + filepath.Join(dir, "plenum.db") + "?_pragma=foreign_keys(1)"
	cfg := filepath.Join(dir, "plenum.yaml")
	y := fmt.Sprintf(`database:
  driver: sqlite
  dsn: %q
storage:
  data_dir: %q
logging:
  level: error
%s`, dsn, filepath.Join(dir, "data"), extra)
	if err := os.WriteFile(cfg, []byte(y), 0o600); err != nil {
		t.Fatal(err)
	}
	return &env{dir: dir, cfg: cfg, dsn: dsn}
}

func (e *env) run(t *testing.T, stdin string, args ...string) (string, string, error) {
	t.Helper()
	var out, errb bytes.Buffer
	full := append([]string{}, args...)
	if len(args) > 0 && args[0] != "help" && args[0] != "version" {
		full = append(full, "-config", e.cfg)
	}
	// flags must precede positional args for import
	if len(args) > 0 && args[0] == "import" {
		full = append([]string{"import", "-config", e.cfg}, args[1:]...)
	}
	err := run(full, strings.NewReader(stdin), &out, &errb)
	return out.String(), errb.String(), err
}

func (e *env) store(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(context.Background(), config.Database{Driver: "sqlite", DSN: e.dsn})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestHelpAndVersion(t *testing.T) {
	for _, args := range [][]string{nil, {"help"}, {"-h"}, {"--help"}} {
		var out bytes.Buffer
		if err := run(args, strings.NewReader(""), &out, &out); err != nil || !strings.Contains(out.String(), "Usage:") {
			t.Fatalf("%v: %v %q", args, err, out.String())
		}
	}
	var out bytes.Buffer
	if err := run([]string{"version"}, nil, &out, &out); err != nil || !strings.HasPrefix(out.String(), "plenum ") {
		t.Fatal(err, out.String())
	}
}

func TestConfigCheck(t *testing.T) {
	e := newEnv(t, "")
	t.Run("logical/ok", func(t *testing.T) {
		out, _, err := e.run(t, "", "config", "check")
		if err != nil || !strings.Contains(out, "configuration OK (database: sqlite") {
			t.Fatal(err, out)
		}
	})
	t.Run("negative/missing-file", func(t *testing.T) {
		var out bytes.Buffer
		if err := run([]string{"config", "check", "-config", filepath.Join(e.dir, "nope.yaml")}, nil, &out, &out); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("malformed-input/bad-yaml", func(t *testing.T) {
		bad := filepath.Join(e.dir, "bad.yaml")
		_ = os.WriteFile(bad, []byte("database: [unclosed\n\tfoo"), 0o600)
		var out bytes.Buffer
		if err := run([]string{"config", "check", "-config", bad}, nil, &out, &out); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("negative/unknown-key", func(t *testing.T) {
		bad := newEnv(t, "typo_key: 1\n")
		if _, _, err := bad.run(t, "", "config", "check"); err == nil {
			t.Fatal("unknown keys must be rejected")
		}
	})
	t.Run("negative/bad-database", func(t *testing.T) {
		bad := newEnv(t, "")
		_ = os.WriteFile(bad.cfg, []byte("database:\n  driver: sqlite\n  dsn: \"file:"+filepath.Join(bad.dir, "no", "such", "dir", "x.db")+"?mode=rw\"\nlogging:\n  level: error\n"), 0o600)
		if _, _, err := bad.run(t, "", "migrate"); err == nil {
			t.Fatal("expected open error")
		}
	})
	t.Run("logical/env-default-config", func(t *testing.T) {
		t.Setenv("PLENUM_CONFIG", e.cfg)
		if defaultConfigPath() != e.cfg {
			t.Fatal()
		}
		var out bytes.Buffer
		if err := run([]string{"config", "check"}, nil, &out, &out); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("logical/cwd-default-config", func(t *testing.T) {
		t.Setenv("PLENUM_CONFIG", "")
		t.Chdir(e.dir)
		if got := defaultConfigPath(); got != "plenum.yaml" {
			t.Fatalf("got %q", got)
		}
		t.Chdir(t.TempDir())
		if got := defaultConfigPath(); got != "" {
			t.Fatalf("edge: no config anywhere, got %q", got)
		}
	})
}

func TestMigrateAndUsers(t *testing.T) {
	e := newEnv(t, "")
	if _, _, err := e.run(t, "", "migrate"); err != nil {
		t.Fatal(err)
	}
	t.Run("logical/migrate-idempotent", func(t *testing.T) {
		if _, _, err := e.run(t, "", "migrate"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("logical/create-with-password", func(t *testing.T) {
		out, _, err := e.run(t, "correct horse battery staple\n", "user", "create", "-email", "Admin@Example.com", "-name", "Åsa Ödegård 😀", "-role", "admin")
		if err != nil || !strings.Contains(out, "created admin@example.com (admin)") {
			t.Fatal(err, out)
		}
	})
	t.Run("logical/create-sso-only-crlf", func(t *testing.T) {
		out, _, err := e.run(t, "\r\n", "user", "create", "-email", "sso@example.com")
		if err != nil || !strings.Contains(out, "(presenter)") {
			t.Fatal(err, out)
		}
		u, _ := e.store(t).UserByEmail(context.Background(), "sso@example.com")
		if u.PasswordHash != "" {
			t.Fatal("whitespace: CRLF-only password must mean SSO only")
		}
	})
	t.Run("negative/create-errors", func(t *testing.T) {
		cases := map[string]struct {
			stdin string
			args  []string
		}{
			"missing-email": {"", []string{"user", "create"}},
			"bad-role":      {"", []string{"user", "create", "-email", "x@example.com", "-role", "root"}},
			"weak-password": {"short\n", []string{"user", "create", "-email", "y@example.com"}},
			"duplicate":     {"", []string{"user", "create", "-email", "admin@example.com"}},
		}
		for name, c := range cases {
			if _, _, err := e.run(t, c.stdin, c.args...); err == nil {
				t.Errorf("%s: expected error", name)
			}
		}
	})
	t.Run("boundary/password-stdin-limit", func(t *testing.T) {
		// 4096-byte read limit: a longer line is truncated, not read forever.
		long := strings.Repeat("a", 5000)
		_, _, err := e.run(t, long, "user", "create", "-email", "long@example.com")
		_ = err // policy may accept or reject the truncated password; it must not hang
	})
	t.Run("logical/list", func(t *testing.T) {
		out, _, err := e.run(t, "", "user", "list")
		if err != nil || !strings.Contains(out, "admin@example.com") || !strings.Contains(out, "sso@example.com") {
			t.Fatal(err, out)
		}
	})
	t.Run("logical/set-role", func(t *testing.T) {
		out, _, err := e.run(t, "", "user", "set-role", "-email", "sso@example.com", "-role", "auditor")
		if err != nil || !strings.Contains(out, "sso@example.com is now auditor") {
			t.Fatal(err, out)
		}
	})
	t.Run("negative/set-role", func(t *testing.T) {
		if _, _, err := e.run(t, "", "user", "set-role", "-email", "sso@example.com", "-role", "god"); err == nil {
			t.Fatal("bad role")
		}
		if _, _, err := e.run(t, "", "user", "set-role", "-email", "ghost@example.com", "-role", "admin"); err == nil {
			t.Fatal("unknown user")
		}
	})
	t.Run("logical/reset-mfa", func(t *testing.T) {
		st := e.store(t)
		u, _ := st.UserByEmail(context.Background(), "admin@example.com")
		u.TOTPEnabled, u.TOTPSecret = true, "x"
		_ = st.UpdateUser(context.Background(), u)
		out, _, err := e.run(t, "", "user", "reset-mfa", "-email", "  ADMIN@example.com ")
		if err != nil || !strings.Contains(out, "MFA reset for admin@example.com") {
			t.Fatal(err, out)
		}
		u, _ = st.UserByEmail(context.Background(), "admin@example.com")
		if u.TOTPEnabled || u.TOTPSecret != "" {
			t.Fatal("mfa not reset")
		}
		if _, _, err := e.run(t, "", "user", "reset-mfa", "-email", "ghost@example.com"); err == nil {
			t.Fatal("unknown user")
		}
	})
	t.Run("security/audit-verify-ok-then-tampered", func(t *testing.T) {
		out, _, err := e.run(t, "", "audit", "verify")
		if err != nil || !strings.Contains(out, "audit chain OK") {
			t.Fatal(err, out)
		}
		st := e.store(t)
		if _, err := st.DB.Exec(`UPDATE audit_log SET action='tampered' WHERE id=(SELECT MIN(id) FROM audit_log)`); err != nil {
			t.Fatal(err)
		}
		if _, _, err := e.run(t, "", "audit", "verify"); err == nil || !strings.Contains(err.Error(), "BROKEN") {
			t.Fatalf("tampering not detected: %v", err)
		}
	})
	t.Run("negative/audit-verify-db-error", func(t *testing.T) {
		st := e.store(t)
		if _, err := st.DB.Exec(`DROP TABLE audit_log`); err != nil {
			t.Fatal(err)
		}
		if _, _, err := e.run(t, "", "audit", "verify"); err == nil {
			t.Fatal("expected error")
		}
		if _, _, err := e.run(t, "", "migrate"); err != nil {
			t.Fatal(err) // migrations are recorded; dropped table is not recreated
		}
	})
	t.Run("negative/list-db-error", func(t *testing.T) {
		st := e.store(t)
		if _, err := st.DB.Exec(`ALTER TABLE users RENAME TO users_x`); err != nil {
			t.Fatal(err)
		}
		if _, _, err := e.run(t, "", "user", "list"); err == nil {
			t.Fatal("expected error")
		}
		if _, _, err := e.run(t, "", "user", "reset-mfa", "-email", "a@b"); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestMigrateFailure(t *testing.T) {
	e := newEnv(t, "")
	st := e.store(t)
	if _, err := st.DB.Exec(`CREATE TABLE users (x INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.run(t, "", "migrate"); err == nil {
		t.Fatal("expected migration error")
	}
}

func TestImport(t *testing.T) {
	e := newEnv(t, "")
	if _, _, err := e.run(t, "", "user", "create", "-email", "owner@example.com"); err != nil {
		t.Fatal(err)
	}
	tpls, _ := filepath.Glob("../../internal/slides/templates/*.yaml")
	if len(tpls) == 0 {
		t.Fatal("no templates found")
	}
	t.Run("corpus/templates", func(t *testing.T) {
		args := append([]string{"import", "-owner", "owner@example.com"}, tpls...)
		out, _, err := e.run(t, "", args...)
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(out, "imported "); n != len(tpls) {
			t.Fatalf("imported %d of %d:\n%s", n, len(tpls), out)
		}
		ps, _ := e.store(t).ListPresentations(context.Background(), "")
		if len(ps) != len(tpls) {
			t.Fatal(len(ps))
		}
	})
	t.Run("encoding/nordic-deck", func(t *testing.T) {
		f := filepath.Join(e.dir, "nordic.yaml")
		_ = os.WriteFile(f, []byte("title: \"Fråga för Ærø & Øresund 🎉\"\nslides:\n  - type: multiple_choice\n    title: \"Vilken älv? 🐟\"\n    options:\n      - label: Ångermanälven\n      - label: Torne älv\n"), 0o600)
		out, _, err := e.run(t, "", "import", "-owner", "owner@example.com", f)
		if err != nil || !strings.Contains(out, "Fråga för Ærø & Øresund 🎉") {
			t.Fatal(err, out)
		}
	})
	t.Run("negative/usage", func(t *testing.T) {
		if _, _, err := e.run(t, "", "import"); err == nil || !strings.Contains(err.Error(), "usage") {
			t.Fatal(err)
		}
		if _, _, err := e.run(t, "", "import", "-owner", "owner@example.com"); err == nil {
			t.Fatal("no files")
		}
	})
	t.Run("negative/unknown-owner", func(t *testing.T) {
		if _, _, err := e.run(t, "", "import", "-owner", "ghost@example.com", tpls[0]); err == nil {
			t.Fatal()
		}
	})
	t.Run("negative/missing-file", func(t *testing.T) {
		if _, _, err := e.run(t, "", "import", "-owner", "owner@example.com", filepath.Join(e.dir, "nope.yaml")); err == nil {
			t.Fatal()
		}
	})
	t.Run("malformed-input/bad-deck", func(t *testing.T) {
		for i, body := range []string{"{{{{", "title: x\nslides:\n  - type: nonsense\n", "", "\x00\xff"} {
			f := filepath.Join(e.dir, fmt.Sprintf("bad%d.yaml", i))
			_ = os.WriteFile(f, []byte(body), 0o600)
			if _, _, err := e.run(t, "", "import", "-owner", "owner@example.com", f); err == nil {
				t.Errorf("deck %q accepted", body)
			}
		}
	})
}

func TestUnknownCommandAndBadFlags(t *testing.T) {
	e := newEnv(t, "")
	t.Run("negative/unknown-command", func(t *testing.T) {
		_, errOut, err := e.run(t, "", "frobnicate")
		if err == nil || !strings.Contains(err.Error(), `unknown command "frobnicate"`) || !strings.Contains(errOut, "Usage:") {
			t.Fatal(err)
		}
		if _, _, err := e.run(t, "", "user", "explode"); err == nil {
			t.Fatal("unknown subcommand")
		}
	})
	t.Run("malformed-input/bad-flags", func(t *testing.T) {
		var out bytes.Buffer
		if err := run([]string{"migrate", "-nope"}, nil, &out, &out); err == nil {
			t.Fatal("unknown flag")
		}
		if err := run([]string{"user", "create", "-email"}, nil, &out, &out); err == nil {
			t.Fatal("flag missing value")
		}
		if err := run([]string{"version", "-h"}, nil, &out, &out); err != flag.ErrHelp {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("logical/current-user", func(t *testing.T) {
		t.Setenv("USER", "")
		if currentUser() == "" {
			t.Fatal()
		}
		t.Setenv("USER", "åke")
		if currentUser() != "åke" {
			t.Fatal()
		}
	})
}

// ---- serve, in a child process ----

const serveHelperEnv = "PLENUM_SERVE_HELPER_CONFIG"

func TestHelperServe(t *testing.T) {
	cfg := os.Getenv(serveHelperEnv)
	if cfg == "" {
		t.Skip("helper process only")
	}
	var out bytes.Buffer
	err := run([]string{"serve", "-config", cfg}, strings.NewReader(""), &out, &out)
	fmt.Printf("SERVE-RESULT err=%v\n", err)
}

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func startServe(t *testing.T, extra string) (*exec.Cmd, *bytes.Buffer, string) {
	t.Helper()
	port := freePort(t)
	e := newEnv(t, fmt.Sprintf("server:\n  listen: \"127.0.0.1:%d\"\n%s", port, extra))
	args := []string{"-test.run=^TestHelperServe$", "-test.count=1"}
	if f := flag.Lookup("test.gocoverdir"); f != nil && f.Value.String() != "" {
		args = append(args, "-test.gocoverdir="+f.Value.String())
	}
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), serveHelperEnv+"="+e.cfg)
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return cmd, &buf, fmt.Sprintf("http://127.0.0.1:%d", port)
}

func TestServe_GracefulShutdown(t *testing.T) {
	if testing.Short() {
		t.Skip("spawns a server process")
	}
	// Landlock is left off so the child can still write coverage counters;
	// seccomp, no_new_privs and capability dropping are exercised.
	cmd, buf, base := startServe(t, "hardening:\n  enabled: true\n  landlock: false\n  seccomp: true\n  drop_capabilities: true\n  no_new_privs: true\n")
	deadline := time.Now().Add(20 * time.Second)
	up := false
	for time.Now().Before(deadline) {
		resp, err := http.Get(base + "/healthz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				up = true
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !up {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("server did not come up:\n%s", buf.String())
	}
	t.Run("resilience/sigterm-graceful", func(t *testing.T) {
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case err := <-done:
			if err != nil || !strings.Contains(buf.String(), "SERVE-RESULT err=<nil>") {
				t.Fatalf("exit %v:\n%s", err, buf.String())
			}
		case <-time.After(30 * time.Second):
			_ = cmd.Process.Kill()
			t.Fatal("server did not stop after SIGTERM")
		}
	})
}

func TestServe_Errors(t *testing.T) {
	if testing.Short() {
		t.Skip("spawns a server process")
	}
	t.Run("negative/port-in-use", func(t *testing.T) {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		e := newEnv(t, fmt.Sprintf("server:\n  listen: %q\nhardening:\n  enabled: false\n", l.Addr().String()))
		t.Setenv("TMPDIR", os.Getenv("TMPDIR"))
		if _, _, err := e.run(t, "", "serve"); err == nil {
			t.Fatal("expected listen error")
		}
	})
	t.Run("negative/data-dir-is-file", func(t *testing.T) {
		e := newEnv(t, "")
		f := filepath.Join(e.dir, "afile")
		_ = os.WriteFile(f, nil, 0o600)
		_ = os.WriteFile(e.cfg, []byte(fmt.Sprintf("database:\n  driver: sqlite\n  dsn: %q\nstorage:\n  data_dir: %q\nlogging:\n  level: error\n", e.dsn, f)), 0o600)
		if _, _, err := e.run(t, "", "serve"); err == nil {
			t.Fatal("expected data dir error")
		}
	})
	t.Run("negative/tmp-dir-blocked", func(t *testing.T) {
		e := newEnv(t, "")
		data := filepath.Join(e.dir, "data")
		_ = os.MkdirAll(data, 0o750)
		_ = os.WriteFile(filepath.Join(data, "tmp"), nil, 0o600) // a file where the tmp dir should be
		t.Setenv("TMPDIR", os.Getenv("TMPDIR"))
		if _, _, err := e.run(t, "", "serve"); err == nil {
			t.Fatal("expected temp dir error")
		}
	})
	t.Run("negative/strict-hardening-failure", func(t *testing.T) {
		port := freePort(t)
		e := newEnv(t, fmt.Sprintf("server:\n  listen: \"127.0.0.1:%d\"\nhardening:\n  enabled: true\n  landlock: false\n  seccomp: false\n  drop_capabilities: false\n  no_new_privs: false\n  run_as_user: no-such-user-plenum\n  strict: true\n", port))
		t.Setenv("TMPDIR", os.Getenv("TMPDIR"))
		_, _, err := e.run(t, "", "serve")
		if os.Getuid() == 0 {
			if err == nil || !strings.Contains(err.Error(), "hardening (strict mode)") {
				t.Fatalf("got %v", err)
			}
		}
	})
}
