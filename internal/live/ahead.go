package live

// Self-paced read-ahead.
//
// In a self-paced session (settings.pace "audience") every participant
// moves through the questions on their own phone. The broadcast frame is
// the same for everyone, so it carries no questions at all, only a
// revision of them (Deck). Each phone asks for its own window with
// Session.Ahead: the questions it has reached (so it can go back), the one
// it is on, and the questions at most ReadAhead steps further along every
// branch its skip logic can take from there (so moving on is instant and
// works for a while without network). The server remembers per participant
// which questions it has handed out ("granted"); a phone can only move the
// window forward from a question it was already given or has answered.
//
// The window is not a secret boundary for questions the participant may
// legitimately skip to (self-paced surveys let people move on without
// answering), but it keeps the whole deck, and every branch the
// participant is not on, out of the payload and the network traffic.
// Answers are never part of it: slides are projected with publicSlide,
// which strips correct answers until they are revealed.

import (
	"encoding/json"
	"hash/fnv"
	"sort"
	"strconv"

	"github.com/rom/plenum/internal/model"
)

// ReadAhead is how many questions past the participant's current one a
// self-paced phone receives, along every branch.
const ReadAhead = 2

// AheadView is a participant's window onto a self-paced session.
type AheadView struct {
	// Deck is the revision of the self-paced questions; the broadcast
	// frame carries the same value, and a phone asks again when it changes.
	Deck string `json:"deck"`
	// Order lists the ids of all self-paced questions in this
	// participant's order (deck order, or their own shuffled order). Ids
	// only: content comes in Slides. Skip logic is walked over it.
	Order []string `json:"order"`
	// Path is the server's view of this participant's path (ids), from
	// their stored answers; phones use it to estimate the total.
	Path []string `json:"path"`
	// Branching is set when any slide carries skip logic (the total is an
	// estimate then).
	Branching bool `json:"branching,omitempty"`
	// Slides are the questions handed out to this participant, in Order.
	Slides []PublicSlide `json:"slides"`
}

// selfPacedPublic projects a self-paced slide for phones. Caller holds s.mu.
func (s *Session) selfPacedPublic(sl *model.Slide) PublicSlide {
	ps := publicSlide(sl, s.state.Rounds[sl.ID], s.revealedState(sl), s.state.QuizSeed)
	ps.Branching = sl.Branching
	ps.Phase = s.phase(sl)
	s.publicPuzzle(sl, &ps)
	return ps
}

// paceOrder returns the deck indexes of the visible self-paced slides in
// participant pid's order: deck order, or with shuffle_questions (and no
// skip logic, which depends on the order) an order of their own, stable
// for the session. Caller holds s.mu.
func (s *Session) paceOrder(pid string) []int {
	var out []int
	for i := range s.pres.Slides {
		if sl := &s.pres.Slides[i]; sl.Type.SelfPaced() && !sl.Hidden {
			out = append(out, i)
		}
	}
	if s.pres.Settings.ShuffleQuestions && pid != "" && !s.pres.HasBranching() {
		keys := make(map[int]string, len(out))
		for _, i := range out {
			keys[i] = token(s.state.QuizSeed, pid, "qorder/"+s.pres.Slides[i].ID)
		}
		sort.SliceStable(out, func(a, b int) bool { return keys[out[a]] < keys[out[b]] })
	}
	return out
}

// paceSteps returns the positions in order that can follow position k:
// every rule target and the "otherwise" target (the next question when it
// is empty). Targets that are invalid at run time fall back to the next
// question, as in the walk. Caller holds s.mu.
func (s *Session) paceSteps(order []int, pos map[string]int, k int) []int {
	sl := &s.pres.Slides[order[k]]
	targets := []string{""}
	if b := sl.Branching; b != nil {
		targets = []string{b.Otherwise}
		for _, r := range b.Rules {
			targets = append(targets, r.Goto)
		}
	}
	var out []int
	for _, t := range targets {
		if t == model.EndSurvey {
			continue
		}
		j, ok := pos[t]
		if !ok || j <= k {
			j = k + 1
		}
		if j < len(order) {
			out = append(out, j)
		}
	}
	return out
}

// pacePath walks participant pid's path over order from their answers: the
// same walk as model.SurveyPath and the phone's, over the slides phones
// are offered. Caller holds s.mu.
func (s *Session) pacePath(pid string, order []int, pos map[string]int) []string {
	var path []string
	for k := 0; k < len(order); {
		sl := &s.pres.Slides[order[k]]
		path = append(path, sl.ID)
		t := model.BranchTarget(sl, s.answerOf(pid, sl.ID))
		if t == model.EndSurvey {
			break
		}
		next := k + 1
		if j, ok := pos[t]; ok && j > k {
			next = j
		}
		k = next
	}
	return path
}

func positions(s *Session, order []int) map[string]int {
	pos := make(map[string]int, len(order))
	for k, i := range order {
		pos[s.pres.Slides[i].ID] = k
	}
	return pos
}

// grantFrom hands out the question at position k and every question at
// most ReadAhead steps after it. Caller holds s.mu.
func (s *Session) grantFrom(p *participant, order []int, pos map[string]int, k int) {
	frontier := []int{k}
	seen := map[int]bool{}
	for depth := 0; depth <= ReadAhead && len(frontier) > 0; depth++ {
		var next []int
		for _, j := range frontier {
			if seen[j] {
				continue
			}
			seen[j] = true
			p.ahead[s.pres.Slides[order[j]].ID] = true
			if depth < ReadAhead {
				next = append(next, s.paceSteps(order, pos, j)...)
			}
		}
		frontier = next
	}
}

// seedAhead starts a participant's window: the first question and those
// they answered (after a restart the in-memory grants are gone, and a
// phone may come back at any answered question). Caller holds s.mu.
func (s *Session) seedAhead(p *participant, pid string, order []int, pos map[string]int) {
	if p.ahead != nil {
		return
	}
	p.ahead = map[string]bool{}
	if len(order) > 0 {
		s.grantFrom(p, order, pos, 0)
	}
	for k, i := range order {
		if s.answerOf(pid, s.pres.Slides[i].ID) != nil {
			s.grantFrom(p, order, pos, k)
		}
	}
}

// Ahead returns participant pid's window onto a self-paced session, moving
// it forward from at: the question the phone is on. at must be a question
// the participant was already given or has answered; otherwise (for
// example after a restart, when the grants kept in memory are gone) the
// window moves on from the last question before at on their path that they
// were given, one read-ahead at a time, the same as tapping Next.
func (s *Session) Ahead(pid, at string) (*AheadView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.participants[pid]
	if !ok {
		return nil, ErrNotParticipant
	}
	if !s.state.Active {
		return nil, ErrClosed
	}
	if !s.audiencePaced() {
		return nil, ErrNotCurrent
	}
	order := s.paceOrder(pid)
	pos := positions(s, order)
	s.seedAhead(p, pid, order, pos)
	path := s.pacePath(pid, order, pos)
	if k, ok := pos[at]; ok && (p.ahead[at] || s.answerOf(pid, at) != nil) {
		s.grantFrom(p, order, pos, k)
	} else if ok {
		last := -1
		for _, id := range path {
			if id == at {
				break
			}
			if p.ahead[id] {
				last = pos[id]
			}
		}
		if last >= 0 {
			s.grantFrom(p, order, pos, last)
		}
	}
	v := &AheadView{Deck: s.deckRev(), Order: make([]string, 0, len(order)), Path: path, Branching: s.pres.HasBranching(), Slides: []PublicSlide{}}
	for _, i := range order {
		sl := &s.pres.Slides[i]
		v.Order = append(v.Order, sl.ID)
		if p.ahead[sl.ID] {
			v.Slides = append(v.Slides, s.selfPacedPublic(sl))
		}
	}
	return v, nil
}

// deckRev is the revision of what phones are shown of the self-paced
// questions: a hash of their projection (content, rounds, phases, revealed
// answers, skip logic) and of the order setting. The same for every
// participant, so the broadcast frame can carry it. Caller holds s.mu.
func (s *Session) deckRev() string {
	h := fnv.New64a()
	enc := json.NewEncoder(h)
	_ = enc.Encode(s.pres.Settings.ShuffleQuestions)
	for i := range s.pres.Slides {
		if sl := &s.pres.Slides[i]; sl.Type.SelfPaced() && !sl.Hidden {
			_ = enc.Encode(s.selfPacedPublic(sl))
		}
	}
	return strconv.FormatUint(h.Sum64(), 36)
}
