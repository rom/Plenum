package live

import (
	"crypto/sha256"
	"encoding/base32"
	"strconv"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// DefaultIdempotencyKeys is how many client action keys each session
// remembers when Config.IdempotencyKeys is not set.
const DefaultIdempotencyKeys = 4096

// IdempotencyKeys returns the per-session key memory with a sane default.
func (c Config) IdempotencyKeys() int {
	if c.MaxIdempotencyKeys <= 0 {
		return DefaultIdempotencyKeys
	}
	return c.MaxIdempotencyKeys
}

// idemResult is what an accepted keyed action returned the first time.
type idemResult struct {
	receipt  *Receipt
	question *QuestionView
	slide    string // a follow-up slide inserted from the console
}

// idemCache is a bounded FIFO memory of recently accepted action keys.
// When it is full the oldest key is forgotten, so memory never grows past
// max entries per session. Entries and questions created with a key also
// get an id derived from it, so a retry is still recognised after the key
// was evicted or the server restarted (see derivedID).
type idemCache struct {
	max  int
	m    map[string]idemResult
	ring []string
	next int
}

func (c *idemCache) get(k string) (idemResult, bool) {
	r, ok := c.m[k]
	return r, ok
}

func (c *idemCache) put(k string, r idemResult) {
	if c.m == nil {
		c.m = map[string]idemResult{}
	}
	if _, ok := c.m[k]; ok {
		c.m[k] = r
		return
	}
	if len(c.ring) < c.max {
		c.ring = append(c.ring, k)
	} else {
		delete(c.m, c.ring[c.next])
		c.ring[c.next] = k
		c.next = (c.next + 1) % c.max
	}
	c.m[k] = r
}

func (c *idemCache) len() int { return len(c.m) }

var derivedEnc = base32.NewEncoding("abcdefghijkmnpqrstuvwxyz23456789").WithPadding(base32.NoPadding)

// derivedID returns a stable model id for a keyed action. The participant
// id is part of the input, so one participant's key can never collide with
// another participant's rows.
func derivedID(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return derivedEnc.EncodeToString(h.Sum(nil)[:10])
}

func (s *Session) entryID(pid, key string, i int) string {
	if key == "" {
		return model.NewID()
	}
	return derivedID("entry", s.pres.ID, pid, key, strconv.Itoa(i))
}

func (s *Session) questionID(pid, key string) string {
	if key == "" {
		return model.NewID()
	}
	return derivedID("question", s.pres.ID, pid, key)
}

// RespondKeyed is Respond with an optional client idempotency key. A
// repeated key from the same participant returns the first receipt with
// replayed set, and changes nothing: a retry after a lost response never
// counts twice. An empty key behaves like Respond. See RespondDurable for
// the commit of the answer's write.
func (s *Session) RespondKeyed(pid, key, slideID string, raw model.Answer) (rc *Receipt, replayed bool, err error) {
	rc, replayed, _, err = s.RespondDurable(pid, key, slideID, raw)
	return rc, replayed, err
}

// replayEntries recognises a keyed word-cloud or open-text submission whose
// key is no longer remembered, by the id derived from it. In durable mode
// the entries are written again (an idempotent upsert) so the retry can
// still wait for a commit. Caller holds s.mu.
func (s *Session) replayEntries(pid, key, slideID string) (*Receipt, *Commit, error) {
	sl, _ := s.pres.SlideByID(slideID)
	if sl == nil || (sl.Type != model.WordCloud && sl.Type != model.OpenText && sl.Type != model.QuadrantNotes && sl.Type != model.Prediction) {
		return nil, nil, nil
	}
	d, ok := s.slides[sl.ID]
	if !ok || d.round != s.state.Rounds[sl.ID] {
		return nil, nil, nil
	}
	e, ok := d.byID[s.entryID(pid, key, 0)]
	if !ok || e.ParticipantID != pid {
		return nil, nil, nil
	}
	rc := &Receipt{SlideID: sl.ID, Round: d.round, Remaining: max(0, sl.MaxEntries-d.perPart[pid]), Pending: e.Status == store.StatusPending}
	if s.durability() != DurabilityDurable {
		return rc, nil, nil
	}
	var ops []store.Op
	for i := 0; ; i++ {
		x, ok := d.byID[s.entryID(pid, key, i)]
		if !ok || x.ParticipantID != pid {
			break
		}
		ops = append(ops, store.PutEntry{E: *x})
	}
	_, c, ok := s.enqueueAnswer(pid, key, sl.ID, d.round, e.CreatedAt, ops...)
	if !ok {
		return nil, nil, ErrBusy
	}
	return rc, c, nil
}

// AskKeyed is Ask with an optional client idempotency key; see
// RespondKeyed.
func (s *Session) AskKeyed(pid, key, text string, anonymous bool) (q *QuestionView, replayed bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if key == "" {
		q, err = s.ask(pid, text, anonymous, "")
		return q, false, err
	}
	if _, ok := s.participants[pid]; !ok {
		return nil, false, ErrNotParticipant
	}
	ck := "ask\x00" + pid + "\x00" + key
	if r, ok := s.idem.get(ck); ok {
		cp := *r.question
		return &cp, true, nil
	}
	if old, ok := s.questions[s.questionID(pid, key)]; ok && old.q.ParticipantID == pid {
		q, replayed = &QuestionView{ID: old.q.ID, Body: old.q.Body, Nickname: old.q.Nickname, Status: old.q.Status,
			Votes: len(old.votes), CreatedAt: old.q.CreatedAt}, true
	} else if q, err = s.ask(pid, text, anonymous, key); err != nil {
		return nil, false, err
	}
	cp := *q
	s.idem.put(ck, idemResult{question: &cp})
	return q, replayed, nil
}
