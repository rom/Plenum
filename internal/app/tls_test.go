package app

import (
	"context"
	"crypto/tls"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rom/plenum/internal/certreload"
	"github.com/rom/plenum/internal/testtls"
)

func pairUntil(t *testing.T, days int) *testtls.Cert {
	t.Helper()
	c, err := testtls.NewUntil(time.Now().Add(time.Duration(days) * 24 * time.Hour).Truncate(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// servedNotAfter makes a real TLS handshake and returns the expiry of the
// certificate the server presented.
func servedNotAfter(t *testing.T, addr string) time.Time {
	t.Helper()
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}, "tcp", addr,
		&tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}) // #nosec G402 -- the test inspects the served certificate
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	return conn.ConnectionState().PeerCertificates[0].NotAfter
}

// waitServed waits until a handshake presents the certificate expiring at want.
func waitServed(t *testing.T, addr string, want time.Time) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		got := servedNotAfter(t, addr)
		if got.Equal(want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("served %v, want %v", got, want)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Serving TLS from files: a renewal is picked up without a restart, a
// broken renewal keeps the served certificate, SIGHUP reloads at once.
func TestCmdServe_TLSRenewal(t *testing.T) {
	path, dir := writeConfig(t, "")
	cert, key := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	first := pairUntil(t, 20)
	if err := first.WriteFiles(cert, key); err != nil {
		t.Fatal(err)
	}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close()
	b, _ := os.ReadFile(path)
	s := strings.Replace(string(b), "server:\n  listen: 127.0.0.1:0\n",
		"server:\n  listen: "+addr+"\n  tls:\n    cert_file: "+cert+"\n    key_file: "+key+"\n", 1)
	if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	old := certReloadInterval
	certReloadInterval = 50 * time.Millisecond
	defer func() { certReloadInterval = old }()

	done := make(chan int, 1)
	var errs lockedBuffer
	go func() { done <- Main([]string{"serve", "-config", path}, "t", io.Discard, &errs) }()
	deadline := time.Now().Add(healthyWithin)
	for {
		c, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}) // #nosec G402 -- test
		if err == nil {
			c.Close()
			break
		}
		select {
		case code := <-done:
			t.Fatalf("serve exited %d: %s", code, errs.String())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("not serving TLS")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if got := servedNotAfter(t, addr); !got.Equal(first.Leaf.NotAfter) {
		t.Fatalf("first: %v", got)
	}

	// Renewal replaces the files (written aside, renamed in).
	second := pairUntil(t, 90)
	if err := second.WriteFiles(cert+".new", key+".new"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(key+".new", key); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(cert+".new", cert); err != nil {
		t.Fatal(err)
	}
	waitServed(t, addr, second.Leaf.NotAfter)

	// A broken renewal: the certificate without its key.
	third := pairUntil(t, 120)
	if err := os.WriteFile(cert, third.PEM, 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	for range 3 {
		if got := servedNotAfter(t, addr); !got.Equal(second.Leaf.NotAfter) {
			t.Fatalf("broken renewal served: %v", got)
		}
	}
	if !strings.Contains(errs.String(), "cannot be loaded") {
		t.Fatalf("no error logged: %s", errs.String())
	}
	// The key arrives: loaded on the next look.
	if err := os.WriteFile(key, third.KeyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	waitServed(t, addr, third.Leaf.NotAfter)

	// SIGHUP does not stop the server.
	syscall.Kill(os.Getpid(), syscall.SIGHUP)
	time.Sleep(100 * time.Millisecond)
	if got := servedNotAfter(t, addr); !got.Equal(third.Leaf.NotAfter) {
		t.Fatalf("after SIGHUP: %v", got)
	}

	syscall.Kill(os.Getpid(), syscall.SIGINT)
	select {
	case code := <-done:
		if code != 0 {
			t.Fatal(code, errs.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop")
	}
}

func TestReloadOnHUP(t *testing.T) {
	dir := t.TempDir()
	cert, key := filepath.Join(dir, "c.pem"), filepath.Join(dir, "k.pem")
	a := pairUntil(t, 10)
	if err := a.WriteFiles(cert, key); err != nil {
		t.Fatal(err)
	}
	rl, err := certreload.New(certreload.Options{CertFile: cert, KeyFile: key, Interval: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	var logs lockedBuffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stop := reloadOnHUP(ctx, rl, log)
	defer stop()
	next := pairUntil(t, 60)
	if err := next.WriteFiles(cert, key); err != nil {
		t.Fatal(err)
	}
	// Only the signal reloads (the interval is an hour).
	syscall.Kill(os.Getpid(), syscall.SIGHUP)
	deadline := time.Now().Add(5 * time.Second)
	for !rl.Current().Leaf.NotAfter.Equal(next.Leaf.NotAfter) {
		if time.Now().After(deadline) {
			t.Fatal("SIGHUP did not reload")
		}
		time.Sleep(10 * time.Millisecond)
	}
	for !strings.Contains(logs.String(), "reloaded on SIGHUP") {
		if time.Now().After(deadline) {
			t.Fatal(logs.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	stop() // idempotent

	// Without built-in TLS, SIGHUP is logged and does not stop the process.
	stopNil := reloadOnHUP(ctx, nil, log)
	syscall.Kill(os.Getpid(), syscall.SIGHUP)
	for !strings.Contains(logs.String(), "nothing to reload") {
		if time.Now().After(deadline) {
			t.Fatal(logs.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	stopNil()

	// Ending the context ends the watcher too.
	ctx2, cancel2 := context.WithCancel(context.Background())
	stop2 := reloadOnHUP(ctx2, rl, log)
	cancel2()
	stop2()
}

func TestTLSReadPaths(t *testing.T) {
	root := t.TempDir()
	live, archive := filepath.Join(root, "live", "site"), filepath.Join(root, "archive", "site")
	for _, d := range []string{live, archive} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(archive, "fullchain1.pem"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(live, "fullchain.pem")
	if err := os.Symlink("../../archive/site/fullchain1.pem", link); err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(root, "plain", "key.pem")
	got := tlsReadPaths(link, "", plain)
	realArchive, _ := filepath.EvalSymlinks(archive)
	for _, want := range []string{live, realArchive, filepath.Dir(plain)} {
		if !slices.Contains(got, want) {
			t.Errorf("%v lacks %s", got, want)
		}
	}
	if len(got) != 3 {
		t.Fatalf("%v", got)
	}
}
