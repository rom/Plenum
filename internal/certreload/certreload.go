// Package certreload serves a TLS key pair from files and picks up renewed
// files without a restart. A renewal (certbot, an ACME client, a
// Kubernetes secret update) replaces the files in place or through a
// rename or symlink swap; the reloader notices a change of either file and
// loads the new pair. A new pair that cannot be loaded (unreadable, a key
// that does not match, a write still in progress) never replaces the one
// being served: the old pair stays, the error is logged and the load is
// retried at the next check.
package certreload

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// DefaultInterval is how often the files are looked at, at most.
const DefaultInterval = 30 * time.Second

// logEvery limits how often the same load error is logged again.
const logEvery = 10 * time.Minute

// Options configure a Reloader.
type Options struct {
	CertFile, KeyFile string
	// Interval between looks at the files (DefaultInterval when zero).
	Interval time.Duration
	Log      *slog.Logger
	// Now is the clock (time.Now when nil); tests set it.
	Now func() time.Time
}

// stamp identifies the files a pair was loaded from: the file each path
// leads to (after symlinks), its size and modification time.
type stamp struct {
	cert, key os.FileInfo
}

func (a stamp) equal(b stamp) bool {
	same := func(x, y os.FileInfo) bool {
		return x != nil && y != nil && os.SameFile(x, y) && x.Size() == y.Size() && x.ModTime().Equal(y.ModTime())
	}
	return same(a.cert, b.cert) && same(a.key, b.key)
}

// Status describes the pair being served and the files on disk.
type Status struct {
	// Leaf is the certificate being served.
	Leaf *x509.Certificate
	// LoadedAt is when the served pair was loaded.
	LoadedAt time.Time
	// Pending is why the files on disk, which differ from the served
	// pair, could not be loaded; nil when the files are the served pair.
	Pending error
	// PendingSince is when the files were first seen not to load.
	PendingSince time.Time
}

// Reloader holds the current key pair.
type Reloader struct {
	o   Options
	cur atomic.Pointer[tls.Certificate]

	mu           sync.Mutex
	loaded       stamp
	loadedAt     time.Time
	checked      time.Time
	pending      error
	pendingSince time.Time
	logged       time.Time
	loggedErr    string
}

// New loads the pair; it fails when the pair cannot be loaded, as a server
// must not start without a certificate.
func New(o Options) (*Reloader, error) {
	if o.Interval <= 0 {
		o.Interval = DefaultInterval
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	r := &Reloader{o: o}
	c, st, err := r.load()
	if err != nil {
		return nil, err
	}
	now := o.Now()
	r.cur.Store(c)
	r.loaded, r.loadedAt, r.checked = st, now, now
	return r, nil
}

// load reads both files. The files are looked at before and after reading
// so that a pair caught in the middle of being written is not taken.
func (r *Reloader) load() (*tls.Certificate, stamp, error) {
	before, err := r.stat()
	if err != nil {
		return nil, stamp{}, err
	}
	c, err := tls.LoadX509KeyPair(r.o.CertFile, r.o.KeyFile)
	if err != nil {
		return nil, before, err
	}
	after, err := r.stat()
	if err != nil {
		return nil, before, err
	}
	if !before.equal(after) {
		return nil, after, errors.New("the files changed while they were read")
	}
	if c.Leaf == nil {
		if c.Leaf, err = x509.ParseCertificate(c.Certificate[0]); err != nil {
			return nil, after, err
		}
	}
	return &c, after, nil
}

func (r *Reloader) stat() (stamp, error) {
	c, err := os.Stat(r.o.CertFile)
	if err != nil {
		return stamp{}, err
	}
	k, err := os.Stat(r.o.KeyFile)
	if err != nil {
		return stamp{}, err
	}
	return stamp{cert: c, key: k}, nil
}

// GetCertificate serves the current pair (tls.Config.GetCertificate). At
// most once per interval it looks at the files first; a handshake never
// waits for another handshake's look.
func (r *Reloader) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	if r.mu.TryLock() {
		if r.o.Now().Sub(r.checked) >= r.o.Interval {
			r.checkLocked(false)
		}
		r.mu.Unlock()
	}
	return r.cur.Load(), nil
}

// Current is the pair being served.
func (r *Reloader) Current() *tls.Certificate { return r.cur.Load() }

// Check looks at the files now, loads them when they changed and returns
// the resulting status (the set-up check calls it).
func (r *Reloader) Check() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.checkLocked(false)
	return r.statusLocked()
}

// Reload loads the files now even when they look unchanged (SIGHUP).
func (r *Reloader) Reload() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.checkLocked(true)
	return r.statusLocked()
}

// Status reports the served pair without looking at the files.
func (r *Reloader) Status() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.statusLocked()
}

func (r *Reloader) statusLocked() Status {
	return Status{Leaf: r.cur.Load().Leaf, LoadedAt: r.loadedAt, Pending: r.pending, PendingSince: r.pendingSince}
}

func (r *Reloader) checkLocked(force bool) {
	now := r.o.Now()
	r.checked = now
	st, err := r.stat()
	if err == nil && !force && st.equal(r.loaded) {
		r.pending = nil
		return
	}
	var c *tls.Certificate
	if err == nil {
		c, st, err = r.load()
	}
	if err != nil {
		if r.pending == nil {
			r.pendingSince = now
		}
		r.pending = err
		if err.Error() != r.loggedErr || now.Sub(r.logged) >= logEvery {
			r.logged, r.loggedErr = now, err.Error()
			r.o.Log.Error("tls: the certificate files changed but cannot be loaded; still serving the previous certificate",
				"err", err, "cert_file", r.o.CertFile, "key_file", r.o.KeyFile, "served_not_after", r.cur.Load().Leaf.NotAfter)
		}
		return
	}
	r.cur.Store(c)
	r.loaded, r.loadedAt = st, now
	r.pending, r.pendingSince, r.loggedErr = nil, time.Time{}, ""
	r.o.Log.Info("tls: loaded certificate", "cert_file", r.o.CertFile,
		"subject", c.Leaf.Subject.String(), "not_after", c.Leaf.NotAfter)
}
