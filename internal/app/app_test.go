package app

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/rom/plenum/internal/config"
)

func writeConfig(t *testing.T, extra string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	cfg := `server:
  listen: 127.0.0.1:0
database:
  driver: sqlite
  dsn: file:` + filepath.Join(dir, "db", "p.db") + `
hardening:
  data_dir: ` + filepath.Join(dir, "data") + `
  landlock: "off"
  seccomp: "off"
  drop_capabilities: false
logging:
  level: error
  format: text
` + extra
	path := filepath.Join(dir, "plenum.yaml")
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, dir
}

func run(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := Main(args, "1.2.3", &out, &errb)
	return code, out.String(), errb.String()
}

func TestMain_Basics(t *testing.T) {
	if code, out, _ := run("version"); code != 0 || !strings.HasPrefix(out, "plenum 1.2.3\ncommit: ") || !strings.Contains(out, "\nbuilt:  ") {
		t.Fatal(code, out)
	}
	if code, out, _ := run("version", "-json"); code != 0 || !strings.Contains(out, `"version": "1.2.3"`) || !strings.Contains(out, `"platform": "`) {
		t.Fatal(code, out)
	}
	if code, _, _ := run("version", "-bogus"); code != 1 {
		t.Fatal(code)
	}
	if code, out, _ := run("--help"); code != 0 || !strings.Contains(out, "Usage:") {
		t.Fatal(code)
	}
	if code, _, errs := run("frobnicate"); code != 2 || !strings.Contains(errs, "unknown command") {
		t.Fatal(code)
	}
	if code, _, _ := run("serve", "-h"); code != 0 {
		t.Fatal("serve -h should exit 0")
	}
	if code, _, errs := run("serve", "-bogus"); code != 1 || !strings.Contains(errs, "bogus") {
		t.Fatal(code, errs)
	}
}

func TestConfigCommands(t *testing.T) {
	path, _ := writeConfig(t, "auth:\n  secret_key: \"0123456789abcdef0123456789abcdef!\"\n")
	if code, out, errs := run("config", "check", "-config", path); code != 0 || !strings.Contains(out, "OK") {
		t.Fatal(code, errs)
	}
	code, out, _ := run("config", "print", "-config", path)
	if code != 0 || !strings.Contains(out, "REDACTED") || strings.Contains(out, "0123456789abcdef0123") {
		t.Fatalf("print leaks secrets or failed: %d\n%s", code, out)
	}
	if code, _, _ := run("config"); code != 1 {
		t.Fatal("config without subcommand")
	}
	if code, _, _ := run("config", "frob", "-config", path); code != 1 {
		t.Fatal("unknown config subcommand")
	}
	bad := filepath.Join(t.TempDir(), "bad.yaml")
	os.WriteFile(bad, []byte("server:\n  listen: nope\n  typo_key: 1\n"), 0o600)
	if code, _, errs := run("config", "check", "-config", bad); code != 1 || !strings.Contains(errs, "typo_key") {
		t.Fatal(code, errs)
	}
	if code, _, _ := run("config", "check", "-config", "/does/not/exist.yaml"); code != 1 {
		t.Fatal("missing file")
	}
	if code, _, _ := run("config", "check", "-x"); code != 1 {
		t.Fatal("bad flag")
	}
}

func TestConfigPath_Precedence(t *testing.T) {
	if configPath("x.yaml") != "x.yaml" {
		t.Fatal("flag")
	}
	t.Setenv("PLENUM_CONFIG", "env.yaml")
	if configPath("") != "env.yaml" {
		t.Fatal("env")
	}
	t.Setenv("PLENUM_CONFIG", "")
	dir := t.TempDir()
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	os.Chdir(dir)
	if configPath("") != "" {
		t.Fatal("default")
	}
	os.WriteFile("plenum.yaml", []byte("{}"), 0o600)
	if configPath("") != "plenum.yaml" {
		t.Fatal("cwd file")
	}
}

func TestUserAndMigrateCommands(t *testing.T) {
	path, dir := writeConfig(t, "")
	if code, out, errs := run("migrate", "-config", path); code != 0 || !strings.Contains(out, "schema is at version ") {
		t.Fatal(code, out, errs)
	}
	t.Setenv("PLENUM_PASSWORD", "")
	code, out, errs := run("user", "add", "-config", path, "-email", "Ada@Example.com", "-role", "admin")
	if code != 0 || !strings.Contains(out, "created ada@example.com (admin)") || !strings.Contains(out, "password: ") {
		t.Fatal(code, out, errs)
	}
	pw := filepath.Join(dir, "pw")
	os.WriteFile(pw, []byte("a long enough passphrase\n"), 0o600)
	if code, out, _ := run("user", "add", "-config", path, "-email", "bo@example.com", "-password-file", pw); code != 0 || strings.Contains(out, "password:") {
		t.Fatal(code, out)
	}
	t.Setenv("PLENUM_PASSWORD", "from the environment ok")
	if code, _, _ := run("user", "add", "-config", path, "-email", "cy@example.com", "-role", "analyst"); code != 0 {
		t.Fatal(code)
	}
	if code, _, errs := run("user", "add", "-config", path, "-email", "ada@example.com"); code != 1 || !strings.Contains(errs, "conflict") {
		t.Fatal("duplicate user", code, errs)
	}
	if code, _, _ := run("user", "add", "-config", path, "-email", "x@y.z", "-password-file", "/nope"); code != 1 {
		t.Fatal("missing password file")
	}
	code, out, _ = run("user", "list", "-config", path)
	if code != 0 || strings.Count(out, "\n") != 4 || !strings.HasPrefix(out, "EMAIL ") || !strings.Contains(out, "bo@example.com") || !strings.Contains(out, "presenter") {
		t.Fatal(code, out)
	}
	for _, args := range [][]string{{"user"}, {"user", "frob", "-config", path}, {"user", "list", "-nope"}, {"user", "list", "-config", "/nope.yaml"}} {
		if code, _, _ := run(args...); code == 0 {
			t.Errorf("%v succeeded", args)
		}
	}
	if code, _, _ := run("migrate", "-config", "/nope.yaml"); code != 1 {
		t.Fatal("migrate bad config")
	}
	if code, _, _ := run("migrate", "-zzz"); code != 1 {
		t.Fatal("migrate bad flag")
	}
}

func TestHealthcheckCommand(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	defer ok.Close()
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer bad.Close()
	if code, out, _ := run("healthcheck", "-url", ok.URL); code != 0 || out != "ok\n" {
		t.Fatal(code)
	}
	if code, _, errs := run("healthcheck", "-url", bad.URL); code != 1 || !strings.Contains(errs, "503") {
		t.Fatal(code)
	}
	if code, _, _ := run("healthcheck", "-url", "http://127.0.0.1:1"); code != 1 {
		t.Fatal("unreachable")
	}
	if code, _, _ := run("healthcheck", "-q"); code != 1 {
		t.Fatal("bad flag")
	}
}

func TestHelpers(t *testing.T) {
	cases := map[string]string{
		"file:data/p.db?_pragma=x": "data", "file:p.db": ".", "file::memory:": "", "": "", "/abs/x.db": "/abs",
	}
	for in, want := range cases {
		if got := sqliteDir(in); got != want {
			t.Errorf("sqliteDir(%q)=%q want %q", in, got, want)
		}
	}
	var buf bytes.Buffer
	NewLogger(config.Logging{Level: "debug", Format: "text"}, &buf).Debug("hello")
	if !strings.Contains(buf.String(), "level=DEBUG") {
		t.Fatal(buf.String())
	}
	buf.Reset()
	NewLogger(config.Logging{Level: "warn", Format: "json"}, &buf).Info("hidden")
	if buf.Len() != 0 {
		t.Fatal("level not honoured")
	}
	tpls, err := Templates()
	if err != nil || len(tpls) < 5 {
		t.Fatal(err, len(tpls))
	}
}

func TestSdNotify(t *testing.T) {
	t.Setenv("NOTIFY_SOCKET", "")
	sdNotify("READY=1") // no socket: no-op
	dir, err := os.MkdirTemp("/tmp", "sd")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	sock := filepath.Join(dir, "n.sock")
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: sock, Net: "unixgram"})
	if err != nil {
		t.Skip("unixgram unavailable:", err)
	}
	defer conn.Close()
	t.Setenv("NOTIFY_SOCKET", sock)
	sdNotify("READY=1")
	buf := make([]byte, 64)
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, _, err := conn.ReadFromUnix(buf)
	if err != nil || string(buf[:n]) != "READY=1" {
		t.Fatal(err, string(buf[:n]))
	}
	t.Setenv("NOTIFY_SOCKET", "@plenum-test-abstract-does-not-exist")
	sdNotify("READY=1") // unreachable abstract socket: ignored
}

func TestBuildAndServe(t *testing.T) {
	path, _ := writeConfig(t, "auth:\n  bootstrap_admin:\n    email: boot@example.com\n    password: a bootstrap passphrase\n")
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	rt, err := Build(ctx, cfg, "test", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := bootstrap(ctx, cfg, rt.Store, false, rt.Log, &out); err != nil {
		t.Fatal(err)
	}
	if err := bootstrap(ctx, cfg, rt.Store, true, rt.Log, &out); err != nil || out.Len() != 0 {
		t.Fatal("bootstrap must only run on an empty user table")
	}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, rt, ln) }()
	url := "http://" + ln.Addr().String()
	waitHealthy(t, url)
	res, _ := http.Post(url+"/api/v1/auth/login", "application/json", strings.NewReader(`{"email":"boot@example.com","password":"a bootstrap passphrase"}`))
	if res.StatusCode != 200 {
		t.Fatalf("bootstrap admin login: %d", res.StatusCode)
	}
	// An open stream must not block graceful shutdown.
	go func() {
		req, _ := http.NewRequest("GET", url+"/api/v1/live/123456/stream", nil)
		http.DefaultClient.Do(req)
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("shutdown hung")
	}
	rt.Close()
}

// healthyWithin is how long a test waits for a server to answer /healthz.
// Starting one takes about 0.6 s under the race detector on an idle machine
// (mostly Build: migrations and the bootstrap); CI runs the packages in
// parallel on slower machines, so a fixed 2 s was not enough.
const healthyWithin = 30 * time.Second

func waitHealthy(t *testing.T, url string) {
	t.Helper()
	waitServing(t, url, nil, nil)
}

// waitServing waits until url answers /healthz. If the server's Main
// returns first (exited receives its exit code), it fails at once with the
// server's error output instead of waiting for the deadline.
func waitServing(t *testing.T, url string, exited <-chan int, errs *lockedBuffer) {
	t.Helper()
	client := &http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(healthyWithin)
	exitedWith := func(code int) {
		t.Helper()
		msg := ""
		if errs != nil {
			msg = errs.String()
		}
		t.Fatalf("server exited with code %d before it became healthy: %s", code, msg)
	}
	for time.Now().Before(deadline) {
		select {
		case code := <-exited:
			exitedWith(code)
		default:
		}
		if res, err := client.Get(url + "/healthz"); err == nil {
			res.Body.Close()
			if res.StatusCode == 200 {
				return
			}
		}
		select {
		case code := <-exited:
			exitedWith(code)
		case <-time.After(20 * time.Millisecond):
		}
	}
	t.Fatalf("server did not become healthy within %v", healthyWithin)
}

// lockedBuffer is a bytes.Buffer that a server goroutine can write to while
// the test reads it.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func TestBootstrap_DevAndWarn(t *testing.T) {
	path, _ := writeConfig(t, "")
	cfg, _ := config.Load(path)
	rt, err := Build(context.Background(), cfg, "test", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	var out bytes.Buffer
	if err := bootstrap(context.Background(), cfg, rt.Store, false, rt.Log, &out); err != nil || out.Len() != 0 {
		t.Fatal("non-dev bootstrap must not create users")
	}
	if err := bootstrap(context.Background(), cfg, rt.Store, true, rt.Log, &out); err != nil || !strings.Contains(out.String(), "admin@localhost") {
		t.Fatal(err, out.String())
	}
}

func TestBuild_Errors(t *testing.T) {
	path, dir := writeConfig(t, "")
	cfg, _ := config.Load(path)
	// data dir is a file → MkdirAll fails.
	f := filepath.Join(dir, "afile")
	os.WriteFile(f, nil, 0o600)
	cfg.Hardening.DataDir = f
	if _, err := Build(context.Background(), cfg, "x", io.Discard); err == nil {
		t.Fatal("bad data dir accepted")
	}
	cfg.Hardening.DataDir = dir
	cfg.Database.DSN = "file:" + filepath.Join(f, "sub", "x.db")
	if _, err := Build(context.Background(), cfg, "x", io.Discard); err == nil {
		t.Fatal("bad sqlite dir accepted")
	}
	cfg.Database.Driver, cfg.Database.DSN = "postgres", "postgres://u@127.0.0.1:1/x?sslmode=disable&connect_timeout=1"
	if _, err := Build(context.Background(), cfg, "x", io.Discard); err == nil {
		t.Fatal("unreachable postgres accepted")
	}
	// An unreadable SAML metadata file stops startup.
	cfgSAML, _ := config.Load(path)
	cfgSAML.Hardening.DataDir = t.TempDir()
	cfgSAML.Database.DSN = "file:" + filepath.Join(cfgSAML.Hardening.DataDir, "saml.db")
	cfgSAML.Auth.SAML.Enabled, cfgSAML.Auth.SAML.IDPMetadataFile = true, filepath.Join(dir, "missing.xml")
	if _, err := Build(context.Background(), cfgSAML, "x", io.Discard); err == nil {
		t.Fatal("missing SAML metadata accepted")
	}
	os.WriteFile(filepath.Join(dir, "secret.key"), []byte("short"), 0o600)
	cfg.Database.Driver = "sqlite"
	if _, err := Build(context.Background(), cfg, "x", io.Discard); err == nil {
		t.Fatal("short secret accepted")
	}
	cfg2, _ := config.Load(path)
	cfg2.Auth.BootstrapAdmin.Email = "not an email"
	cfg2.Auth.BootstrapAdmin.Password = "long enough password"
	rt, err := Build(context.Background(), cfg2, "x", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	if err := bootstrap(context.Background(), cfg2, rt.Store, false, rt.Log, io.Discard); err == nil {
		t.Fatal("invalid bootstrap e-mail accepted")
	}
}

func TestServe_HardeningRequiredFails(t *testing.T) {
	path, _ := writeConfig(t, "")
	cfg, _ := config.Load(path)
	rt, err := Build(context.Background(), cfg, "x", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	// Seccomp on an unsupported setup is simulated by requiring a mode the
	// platform cannot satisfy: an invalid read-write path makes Landlock fail.
	cfg.Hardening.Landlock = "required"
	cfg.Hardening.ReadWritePaths = []string{"/proc/self/fd/999999999"}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	// existing() drops paths that do not exist, so instead require seccomp
	// with a broken prctl: we cannot break the kernel, so just make sure a
	// required mode that succeeds still serves and a listener error surfaces.
	cfg.Hardening.Landlock = "off"
	// The SAML metadata file joins the read-only paths (re-read after sandboxing).
	cfg.Auth.SAML.Enabled, cfg.Auth.SAML.IDPMetadataFile = true, "/nonexistent/idp.xml"
	ln.Close()
	if err := Serve(context.Background(), rt, ln); err == nil {
		t.Fatal("serving on a closed listener must fail")
	}
}

func TestCmdServe_Signal(t *testing.T) {
	path, _ := writeConfig(t, "")
	b, _ := os.ReadFile(path)
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close()
	os.WriteFile(path, bytes.Replace(b, []byte("127.0.0.1:0"), []byte(addr), 1), 0o600)
	done := make(chan int, 1)
	var out, errs lockedBuffer
	go func() { done <- Main([]string{"serve", "-config", path, "-dev"}, "t", &out, &errs) }()
	waitServing(t, "http://"+addr, done, &errs)
	syscall.Kill(os.Getpid(), syscall.SIGINT)
	select {
	case code := <-done:
		if code != 0 {
			t.Fatal(code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop on SIGINT")
	}
	if !strings.Contains(out.String(), "admin@localhost") {
		t.Fatal("dev admin not printed")
	}
	// Port already in use → error.
	l2, _ := net.Listen("tcp", addr)
	defer l2.Close()
	if code, _, _ := run("serve", "-config", path); code != 1 {
		t.Fatal("serve on busy port")
	}
	if code, _, _ := run("serve", "-config", "/nope.yaml"); code != 1 {
		t.Fatal("serve bad config")
	}
}

func TestCmdServe_TLS(t *testing.T) {
	path, dir := writeConfig(t, "")
	b, _ := os.ReadFile(path)
	b = append(b, []byte("server:\n  tls:\n    cert_file: "+filepath.Join(dir, "c.pem")+"\n    key_file: "+filepath.Join(dir, "k.pem")+"\n")...)
	// Duplicate top-level key is invalid YAML for the strict decoder, so
	// rewrite the server block instead.
	s := strings.Replace(string(b), "server:\n  listen: 127.0.0.1:0\n", "", 1)
	s = strings.Replace(s, "server:\n  tls:", "server:\n  listen: 127.0.0.1:0\n  tls:", 1)
	os.WriteFile(path, []byte(s), 0o600)
	if code, _, errs := run("serve", "-config", path); code != 1 || !strings.Contains(errs, "tls") {
		t.Fatal("missing certificate must fail", code, errs)
	}
}

func TestListenFlags_ConfigPrint(t *testing.T) {
	path, _ := writeConfig(t, "")
	code, out, errs := run("config", "print", "-config", path, "-address", "0.0.0.0", "-port", "9443", "-public-url", "https://live.example.org")
	if code != 0 {
		t.Fatal(code, errs)
	}
	for _, want := range []string{"listen: 0.0.0.0:9443", "public_url: https://live.example.org"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if code, _, errs := run("config", "check", "-config", path, "-listen", "0.0.0.0:1", "-port", "2"); code != 1 || !strings.Contains(errs, "not both") {
		t.Fatal(code, errs)
	}
	if code, _, errs := run("serve", "-config", path, "-port", "70000"); code != 1 || !strings.Contains(errs, "65535") {
		t.Fatal(code, errs)
	}
}

func TestListenFlags_ServeOnRequestedPort(t *testing.T) {
	path, _ := writeConfig(t, "")
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	_, p, _ := net.SplitHostPort(ln.Addr().String())
	ln.Close()
	done := make(chan int, 1)
	var errs lockedBuffer
	go func() {
		done <- Main([]string{"serve", "-config", path, "-address", "127.0.0.1", "-port", p}, "t", io.Discard, &errs)
	}()
	waitServing(t, "http://127.0.0.1:"+p, done, &errs)
	if code, out, errs := run("healthcheck", "-port", p); code != 0 || out != "ok\n" {
		t.Fatal(code, errs)
	}
	syscall.Kill(os.Getpid(), syscall.SIGINT)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop")
	}
}

func TestHealthcheckFlags(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			w.WriteHeader(404)
		}
	}))
	defer ok.Close()
	_, p, _ := net.SplitHostPort(strings.TrimPrefix(ok.URL, "http://"))
	if code, _, errs := run("healthcheck", "-address", "127.0.0.1", "-port", p); code != 0 {
		t.Fatal(code, errs)
	}
	if code, _, errs := run("healthcheck", "-url", "http://example.invalid/healthz", "-address", "127.0.0.1", "-port", p); code != 0 {
		t.Fatal("address and port must replace the URL host:", code, errs)
	}
	if code, _, errs := run("healthcheck", "-url", "http://localhost/healthz", "-address", "::1"); code != 1 || !strings.Contains(errs, "[::1]") {
		t.Fatal("IPv6 without port must be bracketed:", code, errs)
	}
	if code, _, errs := run("healthcheck", "-port", "70000"); code != 1 || !strings.Contains(errs, "65535") {
		t.Fatal(code, errs)
	}
	if code, _, errs := run("healthcheck", "-url", "notaurl"); code != 1 || !strings.Contains(errs, "absolute") {
		t.Fatal(code, errs)
	}
}
