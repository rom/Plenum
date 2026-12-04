// Package failpoint marks places in the code where tests can inject a
// fault (a delay, a hang, a crash) without changing behaviour in
// production. A failpoint is a named call to Hit; it does nothing unless a
// test enabled that name with Enable. There is no way to enable one from
// configuration, the environment or the network: only code in the same
// process can, and only tests do (the crash tests in internal/app).
package failpoint

import (
	"sync"
	"sync/atomic"
)

// Names of the failpoints in the answer write path.
const (
	// WriterBeforeApply: a batch is about to be written. Answers in it are
	// applied in memory (and, in fast mode, already confirmed as "sent")
	// but not stored.
	WriterBeforeApply = "live/writer/before-apply"
	// WriterAfterApply: a batch has been written, but its waiting
	// receipts have not been released yet.
	WriterAfterApply = "live/writer/after-apply"
	// ReceiptBeforeWrite: an answer's commit is known; its HTTP receipt
	// has not been written yet.
	ReceiptBeforeWrite = "server/receipt/before-write"
)

// Names of the failpoints in LMS grade passback.
const (
	// LTIBeforeScore: a grade is claimed and about to be posted to the
	// platform; nothing has reached it yet.
	LTIBeforeScore = "server/lti/before-score"
	// LTIAfterScore: the platform accepted a score, but the outcome is
	// not recorded yet (the grade still reads pending and claimed).
	LTIAfterScore = "server/lti/after-score"
)

var (
	armed atomic.Bool
	mu    sync.RWMutex
	fns   = map[string]func(){}
)

// Enable makes Hit(name) call fn.
func Enable(name string, fn func()) {
	mu.Lock()
	defer mu.Unlock()
	fns[name] = fn
	armed.Store(true)
}

// Disable removes the failpoint name.
func Disable(name string) {
	mu.Lock()
	defer mu.Unlock()
	delete(fns, name)
	armed.Store(len(fns) > 0)
}

// Hit runs the function enabled for name, if any. When no failpoint is
// enabled it costs one atomic load.
func Hit(name string) {
	if !armed.Load() {
		return
	}
	mu.RLock()
	fn := fns[name]
	mu.RUnlock()
	if fn != nil {
		fn()
	}
}
