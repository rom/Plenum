package live

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// Durable answer receipts.
//
// Answers are applied to the in-memory session at once and written to the
// database by the batching writer (writer.go). In durable mode a receipt is
// only reported as "saved" once the transaction holding the answer has
// committed: the answer handler waits for the answer's Commit (group
// commit: the writer flushes shortly after the first waiting answer, with
// everything that arrived meanwhile in the same transaction). In fast mode
// the receipt means "accepted" and nothing waits.
//
// Every keyed answer is written together with its idempotency key
// (store.PutAnswerKey in one store.Atomic), so a retry after a crash finds
// the key in the database and is confirmed instead of applied twice.

// Durability is the receipt mode of answers.
type Durability string

// Durability modes.
const (
	// DurabilityDurable: a receipt says "saved" only after the commit.
	DurabilityDurable Durability = "durable"
	// DurabilityFast: a receipt says "accepted"; up to one write interval
	// of answers can be lost if the process crashes.
	DurabilityFast Durability = "fast"
)

// Defaults of the durable receipt path.
const (
	DefaultCommitDelay   = 10 * time.Millisecond
	DefaultCommitTimeout = 5 * time.Second
	// keysPerParticipant is how many recent answer keys each participant's
	// record keeps. The phone's queue sends strictly in order and keeps an
	// answer until it is confirmed, so only its most recent keys can ever
	// be retried; a few more cover several tabs.
	keysPerParticipant = 16
)

// ErrSuperseded is returned for a retried answer whose write failed and
// that the participant has since replaced with a newer answer: the newer
// answer is the one that counts (and is confirmed on its own).
var ErrSuperseded = errors.New("this answer was replaced by a newer one")

// DurabilityMode returns the server-wide receipt mode (default durable).
func (c Config) DurabilityMode() Durability {
	if c.Durability == DurabilityFast {
		return DurabilityFast
	}
	return DurabilityDurable
}

func (c Config) commitDelay() time.Duration {
	if c.CommitDelay < 0 {
		return 0
	}
	if c.CommitDelay == 0 {
		return DefaultCommitDelay
	}
	return c.CommitDelay
}

// CommitWait is how long an answer request waits for its commit.
func (c Config) CommitWait() time.Duration {
	if c.CommitTimeout <= 0 {
		return DefaultCommitTimeout
	}
	return c.CommitTimeout
}

// DurabilityOf returns the receipt mode of a presentation on a server
// whose default is def. Exam mode (participant sign-in), LMS launches
// (graded answers go to the gradebook) and presentations that ask for it
// (Settings.DurableAnswers, e.g. binding votes) are always durable;
// nothing can make them fast.
func DurabilityOf(def Durability, st model.Settings) Durability {
	if st.AccessSSORequired() || st.AccessLTIRequired() || st.DurableAnswers {
		return DurabilityDurable
	}
	if def == DurabilityFast {
		return DurabilityFast
	}
	return DurabilityDurable
}

// Commit tracks the database write of one answer.
type Commit struct {
	done chan struct{}
	err  error
	at   time.Time
}

func newCommit() *Commit { return &Commit{done: make(chan struct{}), at: time.Now()} }

// stored is the Commit of answers that were read back from the database.
var stored = func() *Commit {
	c := &Commit{done: make(chan struct{})}
	close(c.done)
	return c
}()

func (c *Commit) resolve(err error) {
	c.err = err
	close(c.done)
}

// Done reports whether the write has finished (committed or failed).
func (c *Commit) Done() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

// failed reports whether the write finished with an error.
func (c *Commit) failed() bool { return c.Done() && c.err != nil }

// Wait waits up to d for the write. done is false when the time ran out
// (or ctx ended) first; err is the write error once done.
func (c *Commit) Wait(ctx context.Context, d time.Duration) (done bool, err error) {
	select {
	case <-c.done:
		return true, c.err
	default:
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-c.done:
		return true, c.err
	case <-t.C:
		return false, nil
	case <-ctx.Done():
		return false, nil
	}
}

// keyRec is a participant's recent answer key.
type keyRec struct {
	key   string
	slide string
	round int
	rc    *Receipt // the first receipt; nil for keys read from the database
	c     *Commit  // nil when accepted in fast mode; stored when read back
	op    store.Op // the write, sent again if it failed
	resp  *store.Response
}

// findKey returns pid's record of key. Caller holds s.mu.
func (p *participant) findKey(key string) *keyRec {
	for i := len(p.keys) - 1; i >= 0; i-- {
		if p.keys[i].key == key {
			return p.keys[i]
		}
	}
	return nil
}

// addKey remembers a key, forgetting the oldest beyond the bound.
func (p *participant) addKey(k *keyRec) {
	if len(p.keys) >= keysPerParticipant {
		copy(p.keys, p.keys[1:])
		p.keys = p.keys[:len(p.keys)-1]
	}
	p.keys = append(p.keys, k)
}

// durability is the receipt mode of this session. Caller holds s.mu.
func (s *Session) durability() Durability {
	return DurabilityOf(s.m.cfg.DurabilityMode(), s.pres.Settings)
}

// Durability returns the server-wide receipt mode.
func (m *Manager) Durability() Durability { return m.cfg.DurabilityMode() }

// Durability returns the session's current receipt mode.
func (s *Session) Durability() Durability {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.durability()
}

// enqueueAnswer queues the write of an answer: its ops and, for a keyed
// answer, its idempotency key, as one atomic unit. In durable mode it
// returns the Commit to wait for. Caller holds s.mu.
func (s *Session) enqueueAnswer(pid, key, slideID string, round int, now int64, ops ...store.Op) (store.Op, *Commit, bool) {
	if key != "" {
		ops = append(ops, store.PutAnswerKey{K: store.AnswerKey{PresentationID: s.pres.ID, ParticipantID: pid, Key: key,
			SlideID: slideID, Round: round, CreatedAt: now}})
	}
	var op store.Op = store.Atomic(ops)
	if len(ops) == 1 {
		op = ops[0]
	}
	var c *Commit
	if s.durability() == DurabilityDurable {
		c = newCommit()
	}
	return op, c, s.m.w.enqueueCommit(op, c)
}

// RespondDurable is RespondKeyed that also returns the Commit of the
// answer's write in durable mode (nil in fast mode). A replayed key returns
// the Commit of the first write; if that write failed it is queued again.
func (s *Session) RespondDurable(pid, key, slideID string, raw model.Answer) (rc *Receipt, replayed bool, c *Commit, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer func() {
		if rc != nil {
			rc.Version = s.version
		}
	}()
	p, ok := s.participants[pid]
	if !ok {
		return nil, false, nil, ErrNotParticipant
	}
	mode := s.durability()
	if key != "" {
		if k := p.findKey(key); k != nil {
			return s.replayKey(pid, k, mode)
		}
		if rc, c, err = s.replayEntries(pid, key, slideID); err != nil {
			return nil, false, nil, err
		}
		if rc != nil {
			rc.Durability = string(mode)
			return rc, true, c, nil
		}
	}
	var w answerWrite
	if rc, w, err = s.respond(pid, slideID, raw, key); err != nil {
		return nil, false, nil, err
	}
	rc.Durability = string(mode)
	if key != "" {
		cp := *rc
		p.addKey(&keyRec{key: key, slide: rc.SlideID, round: rc.Round, rc: &cp, c: w.c, op: w.op, resp: w.resp})
	}
	return rc, false, w.c, nil
}

// replayKey answers a repeated key. Caller holds s.mu.
func (s *Session) replayKey(pid string, k *keyRec, mode Durability) (*Receipt, bool, *Commit, error) {
	var rc Receipt
	if k.rc != nil {
		rc = *k.rc
	} else {
		rc = s.storedReceipt(pid, k)
	}
	rc.Durability = string(mode)
	if mode == DurabilityFast {
		return &rc, true, nil, nil
	}
	if k.c == nil || k.c.failed() {
		// Accepted in fast mode, or the write failed: write it (again).
		// The ops are upserts, so writing twice is harmless, but an older
		// choice answer must not overwrite a newer one.
		if k.resp != nil {
			if d, ok := s.slides[k.slide]; !ok || d.round != k.round || d.responses[pid] != k.resp {
				return nil, false, nil, ErrSuperseded
			}
		}
		c := newCommit()
		if !s.m.w.enqueueCommit(k.op, c) {
			return nil, false, nil, ErrBusy
		}
		k.c = c
	}
	return &rc, true, k.c, nil
}

// storedReceipt rebuilds the receipt of a key read from the database.
// Caller holds s.mu.
func (s *Session) storedReceipt(pid string, k *keyRec) Receipt {
	rc := Receipt{SlideID: k.slide, Round: k.round}
	if sl, _ := s.pres.SlideByID(k.slide); sl != nil {
		if d, ok := s.slides[sl.ID]; ok && d.round == k.round && (sl.Type == model.WordCloud || sl.Type == model.OpenText) {
			rc.Remaining = max(0, sl.MaxEntries-d.perPart[pid])
		}
		if s.audiencePaced() && sl.Type != model.Quiz {
			rc.Next = s.nextAfter(pid, sl.ID)
		}
	}
	return rc
}

// restoreKeys remembers the stored answer keys of each participant (the
// most recent ones, see keysPerParticipant). Caller holds s.mu.
func (s *Session) restoreKeys(keys []store.AnswerKey) {
	for _, k := range keys {
		if p, ok := s.participants[k.ParticipantID]; ok && p.findKey(k.Key) == nil {
			p.addKey(&keyRec{key: k.Key, slide: k.SlideID, round: k.Round, c: stored})
		}
	}
}

// unsaved lists the slides (current round) whose latest answer by pid is
// not known to be committed. Caller holds s.mu.
func (s *Session) unsaved(pid string) []string {
	p, ok := s.participants[pid]
	if !ok {
		return nil
	}
	latest := map[string]*keyRec{}
	for _, k := range p.keys {
		if k.round == s.state.Rounds[k.slide] {
			latest[k.slide] = k
		}
	}
	var out []string
	for id, k := range latest {
		if k.c == nil || !k.c.Done() || k.c.err != nil {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// answerWrite is the queued write of an accepted answer.
type answerWrite struct {
	op   store.Op
	c    *Commit
	resp *store.Response // choice-like answers: the response written
}
