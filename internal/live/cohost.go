package live

import (
	"cmp"
	"slices"
	"strings"

	"github.com/rom/plenum/internal/textutil"
)

// Co-host presence and activity (see internal/server/cohost.go). The
// co-host console sends a heartbeat while it is open; the presenter frame
// lists who is co-hosting now and what they did recently ("Anna approved
// 3 replies"). Both live only in memory on the node that owns the
// session, like the rest of the live state, and reach every node through
// the relayed presenter frames. The big screen and participants never
// see them.

// Limits of co-host presence and activity.
const (
	// CohostTTL is how long a co-host counts as present after their last
	// heartbeat (the console beats every 15 seconds).
	CohostTTL = 45_000
	// cohostMergeMS merges repeated actions of one kind by one person
	// into one activity entry ("approved 3 replies").
	cohostMergeMS = 120_000
	maxCohosts    = 50
	maxActivity   = 20
)

// CohostActivityKinds are the activity kinds the presenter is told about.
var CohostActivityKinds = []string{"replies_approved", "replies_hidden", "words_hidden", "words_shown",
	"questions_approved", "questions_answered", "questions_hidden", "questions_replied", "questions_pinned",
	"questions_merged", "questions_updated", "followup", "slide"}

// CohostPresence is a co-host who has the console open now.
type CohostPresence struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Since int64  `json:"since"`
}

// CohostActivity is a recent action of a co-host, newest last.
type CohostActivity struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Count  int    `json:"count"`
	At     int64  `json:"at"`
}

type cohostSeen struct {
	name        string
	since, seen int64
}

// CohostBeat records that user id (shown as name) has the co-host console
// open, or with leave that they closed it.
func (s *Session) CohostBeat(id, name string, leave bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.m.now().UnixMilli()
	c, ok := s.cohosts[id]
	switch {
	case leave:
		if ok {
			delete(s.cohosts, id)
			s.touch(false)
		}
		return
	case ok:
		c.seen = now
		if n := textutil.Line(name, 80); n != c.name {
			c.name = n
			s.touch(false)
		}
		return
	}
	if s.cohosts == nil {
		s.cohosts = map[string]*cohostSeen{}
	}
	if len(s.cohosts) >= maxCohosts {
		return
	}
	s.cohosts[id] = &cohostSeen{name: textutil.Line(name, 80), since: now, seen: now}
	s.touch(false)
}

// NoteCohost adds n actions of kind by user id to the activity line.
// Unknown kinds are ignored.
func (s *Session) NoteCohost(id, name, kind string, n int) {
	known := false
	for _, k := range CohostActivityKinds {
		known = known || k == kind
	}
	if !known || n <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.m.now().UnixMilli()
	if l := len(s.activity); l > 0 {
		last := &s.activity[l-1]
		if last.UserID == id && last.Kind == kind && now-last.At < cohostMergeMS {
			last.Count += n
			last.At = now
			s.touch(false)
			return
		}
	}
	s.activity = append(s.activity, CohostActivity{UserID: id, Name: textutil.Line(name, 80), Kind: kind, Count: n, At: now})
	if len(s.activity) > maxActivity {
		s.activity = append([]CohostActivity(nil), s.activity[len(s.activity)-maxActivity:]...)
	}
	s.touch(false)
}

// autoCohostExpire forgets co-hosts whose console stopped beating.
// Caller holds s.mu.
func (s *Session) autoCohostExpire() {
	now := s.m.now().UnixMilli()
	for id, c := range s.cohosts {
		if now-c.seen > CohostTTL {
			delete(s.cohosts, id)
			s.touch(false)
		}
	}
}

// cohostViews lists the present co-hosts, longest present first. Caller
// holds s.mu.
func (s *Session) cohostViews() []CohostPresence {
	if len(s.cohosts) == 0 {
		return nil
	}
	out := make([]CohostPresence, 0, len(s.cohosts))
	for id, c := range s.cohosts {
		out = append(out, CohostPresence{ID: id, Name: c.name, Since: c.since})
	}
	slices.SortFunc(out, func(a, b CohostPresence) int {
		return cmp.Or(cmp.Compare(a.Since, b.Since), strings.Compare(a.ID, b.ID))
	})
	return out
}
