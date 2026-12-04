package certreload

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rom/plenum/internal/testtls"
)

func newCert(t *testing.T, days int) *testtls.Cert {
	t.Helper()
	c, err := testtls.NewUntil(time.Now().Add(time.Duration(days) * 24 * time.Hour).Truncate(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// clock is a settable test clock.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// touch moves a file's modification time forward so a rewrite within the
// same clock tick is still seen as a change.
func touch(t *testing.T, files ...string) {
	t.Helper()
	for _, f := range files {
		fi, err := os.Stat(f)
		if err != nil {
			t.Fatal(err)
		}
		mt := fi.ModTime().Add(time.Second)
		if err := os.Chtimes(f, mt, mt); err != nil {
			t.Fatal(err)
		}
	}
}

type fixture struct {
	dir, cert, key string
	clk            *clock
	log            *bytes.Buffer
	r              *Reloader
}

func setup(t *testing.T, days int) *fixture {
	t.Helper()
	dir := t.TempDir()
	f := &fixture{dir: dir, cert: filepath.Join(dir, "cert.pem"), key: filepath.Join(dir, "key.pem"),
		clk: &clock{t: time.Now()}, log: &bytes.Buffer{}}
	if err := newCert(t, days).WriteFiles(f.cert, f.key); err != nil {
		t.Fatal(err)
	}
	r, err := New(Options{CertFile: f.cert, KeyFile: f.key, Interval: 30 * time.Second, Now: f.clk.now,
		Log: slog.New(slog.NewTextHandler(f.log, nil))})
	if err != nil {
		t.Fatal(err)
	}
	f.r = r
	return f
}

// served is the expiry of what a handshake gets after the interval.
func (f *fixture) served(t *testing.T) time.Time {
	t.Helper()
	f.clk.add(31 * time.Second)
	c, err := f.r.GetCertificate(nil)
	if err != nil || c == nil {
		t.Fatal(err)
	}
	return c.Leaf.NotAfter
}

func TestNew_BrokenPairFails(t *testing.T) {
	dir := t.TempDir()
	cert, key := filepath.Join(dir, "c.pem"), filepath.Join(dir, "k.pem")
	if _, err := New(Options{CertFile: cert, KeyFile: key}); err == nil {
		t.Fatal("missing files accepted")
	}
	a, b := newCert(t, 10), newCert(t, 20)
	_ = os.WriteFile(cert, a.PEM, 0o600)
	_ = os.WriteFile(key, b.KeyPEM, 0o600)
	if _, err := New(Options{CertFile: cert, KeyFile: key}); err == nil {
		t.Fatal("mismatched key accepted")
	}
	_ = os.WriteFile(key, a.KeyPEM, 0o600)
	r, err := New(Options{CertFile: cert, KeyFile: key})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Current().Leaf.NotAfter.Equal(a.Leaf.NotAfter) || r.Status().Pending != nil || r.Status().LoadedAt.IsZero() {
		t.Fatalf("%+v", r.Status())
	}
}

func TestReload_InPlaceRewrite(t *testing.T) {
	f := setup(t, 10)
	old := f.r.Current().Leaf.NotAfter
	// Within the interval nothing is looked at.
	next := newCert(t, 90)
	if err := next.WriteFiles(f.cert, f.key); err != nil {
		t.Fatal(err)
	}
	touch(t, f.cert, f.key)
	if c, _ := f.r.GetCertificate(nil); !c.Leaf.NotAfter.Equal(old) {
		t.Fatal("reloaded before the interval")
	}
	if got := f.served(t); !got.Equal(next.Leaf.NotAfter) {
		t.Fatalf("served %v, want %v", got, next.Leaf.NotAfter)
	}
	if st := f.r.Status(); st.Pending != nil || !st.Leaf.NotAfter.Equal(next.Leaf.NotAfter) {
		t.Fatalf("%+v", st)
	}
	if !strings.Contains(f.log.String(), "loaded certificate") {
		t.Fatal(f.log.String())
	}
}

func TestReload_RenameSwap(t *testing.T) {
	f := setup(t, 10)
	next := newCert(t, 90)
	tc, tk := filepath.Join(f.dir, "cert.new"), filepath.Join(f.dir, "key.new")
	if err := next.WriteFiles(tc, tk); err != nil {
		t.Fatal(err)
	}
	// A rename keeps the size and may keep the time: the file is another.
	if err := os.Rename(tk, f.key); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tc, f.cert); err != nil {
		t.Fatal(err)
	}
	if st := f.r.Check(); st.Pending != nil || !st.Leaf.NotAfter.Equal(next.Leaf.NotAfter) {
		t.Fatalf("%+v", st)
	}
}

// certbot: live/<name>/fullchain.pem -> ../../archive/<name>/fullchainN.pem,
// and a renewal points the links at the next N.
func TestReload_SymlinkSwapLikeCertbot(t *testing.T) {
	root := t.TempDir()
	live, archive := filepath.Join(root, "live", "site"), filepath.Join(root, "archive", "site")
	for _, d := range []string{live, archive} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(n string, c *testtls.Cert) {
		if err := c.WriteFiles(filepath.Join(archive, "fullchain"+n+".pem"), filepath.Join(archive, "privkey"+n+".pem")); err != nil {
			t.Fatal(err)
		}
		for _, l := range []struct{ link, target string }{{"fullchain", "fullchain" + n}, {"privkey", "privkey" + n}} {
			tmp := filepath.Join(live, l.link+".tmp")
			if err := os.Symlink(filepath.Join("..", "..", "archive", "site", l.target+".pem"), tmp); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(tmp, filepath.Join(live, l.link+".pem")); err != nil {
				t.Fatal(err)
			}
		}
	}
	first, second := newCert(t, 10), newCert(t, 90)
	write("1", first)
	r, err := New(Options{CertFile: filepath.Join(live, "fullchain.pem"), KeyFile: filepath.Join(live, "privkey.pem")})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Current().Leaf.NotAfter.Equal(first.Leaf.NotAfter) {
		t.Fatal("first")
	}
	write("2", second)
	if st := r.Check(); st.Pending != nil || !st.Leaf.NotAfter.Equal(second.Leaf.NotAfter) {
		t.Fatalf("%+v", st)
	}
}

func TestReload_BrokenKeepsOld(t *testing.T) {
	f := setup(t, 10)
	old := f.r.Current().Leaf.NotAfter
	a, b := newCert(t, 90), newCert(t, 120)
	// Certificate renewed, key not yet written: mismatched pair.
	if err := os.WriteFile(f.cert, a.PEM, 0o600); err != nil {
		t.Fatal(err)
	}
	touch(t, f.cert)
	if got := f.served(t); !got.Equal(old) {
		t.Fatal("broken pair replaced the served one")
	}
	st := f.r.Status()
	if st.Pending == nil || !strings.Contains(f.log.String(), "still serving the previous certificate") || st.PendingSince.IsZero() {
		t.Fatalf("%+v", st)
	}
	since := st.PendingSince
	if n := strings.Count(f.log.String(), "level=ERROR"); n != 1 {
		t.Fatalf("%d errors logged: %s", n, f.log.String())
	}
	// The same error again within the log interval is not logged again.
	f.served(t)
	if n := strings.Count(f.log.String(), "level=ERROR"); n != 1 {
		t.Fatalf("%d errors logged", n)
	}
	if st := f.r.Status(); !st.PendingSince.Equal(since) {
		t.Fatal("pending since moved")
	}
	// After the log interval it is.
	f.clk.add(logEvery)
	f.served(t)
	if n := strings.Count(f.log.String(), "level=ERROR"); n != 2 {
		t.Fatalf("%d errors logged", n)
	}
	// Garbage in the key file: still the old pair.
	if err := os.WriteFile(f.key, []byte("not a key"), 0o600); err != nil {
		t.Fatal(err)
	}
	touch(t, f.key)
	if got := f.served(t); !got.Equal(old) {
		t.Fatal("garbage replaced the served pair")
	}
	// Files gone (between a delete and a rename): still the old pair.
	if err := os.Remove(f.key); err != nil {
		t.Fatal(err)
	}
	if st := f.r.Check(); st.Pending == nil || !st.Leaf.NotAfter.Equal(old) {
		t.Fatalf("%+v", st)
	}
	if err := os.Remove(f.cert); err != nil {
		t.Fatal(err)
	}
	if st := f.r.Check(); st.Pending == nil {
		t.Fatalf("%+v", st)
	}
	// The whole renewal arrives: retried and loaded.
	if err := b.WriteFiles(f.cert, f.key); err != nil {
		t.Fatal(err)
	}
	if got := f.served(t); !got.Equal(b.Leaf.NotAfter) {
		t.Fatalf("served %v, want %v", got, b.Leaf.NotAfter)
	}
	if st := f.r.Status(); st.Pending != nil || !st.PendingSince.IsZero() {
		t.Fatalf("%+v", st)
	}
}

func TestReload_ForcedAndUnchanged(t *testing.T) {
	f := setup(t, 10)
	loaded := f.r.Status().LoadedAt
	f.clk.add(time.Minute)
	if st := f.r.Check(); !st.LoadedAt.Equal(loaded) || st.Pending != nil {
		t.Fatal("unchanged files reloaded")
	}
	if st := f.r.Reload(); !st.LoadedAt.After(loaded) || st.Pending != nil {
		t.Fatal("forced reload did not load")
	}
	// A forced reload of files that no longer load keeps the pair.
	if err := os.WriteFile(f.key, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if st := f.r.Reload(); st.Pending == nil || st.Leaf == nil {
		t.Fatalf("%+v", st)
	}
}

func TestStampEqual(t *testing.T) {
	f := setup(t, 10)
	a, err := f.r.stat()
	if err != nil {
		t.Fatal(err)
	}
	if !a.equal(a) || a.equal(stamp{}) || (stamp{}).equal(a) {
		t.Fatal("equal")
	}
	b := stamp{cert: a.key, key: a.key}
	if a.equal(b) {
		t.Fatal("different files equal")
	}
}

func TestGetCertificate_Concurrent(t *testing.T) {
	f := setup(t, 10)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				f.clk.add(time.Second)
				if c, _ := f.r.GetCertificate(nil); c == nil {
					t.Error("nil certificate")
				}
			}
		}()
	}
	wg.Wait()
}
