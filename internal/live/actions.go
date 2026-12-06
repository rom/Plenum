package live

import (
	"maps"
	"slices"
	"strings"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/moderation"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// quizGraceMS tolerates network latency at the quiz deadline.
const quizGraceMS = 1500

// MaxReactionTotal caps one emoji's running total on a slide.
const MaxReactionTotal = 1_000_000_000

func (s *Session) filterMode() moderation.Mode {
	switch s.pres.Settings.Profanity {
	case "mask", "block", "off":
		return moderation.Mode(s.pres.Settings.Profanity)
	}
	return s.m.mod.Load().mode
}

// Join registers a participant. If pid is unknown (or empty) a new
// participant is created with newPID. It returns the effective id.
func (s *Session) Join(pid, newPID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.m.now().UnixMilli()
	if pid != "" {
		if p, ok := s.participants[pid]; ok {
			p.lastSeen = now
			s.autoTeam(pid)
			return pid, nil
		}
	} else {
		pid = newPID
	}
	if len(s.participants) >= s.m.cfg.MaxParticipants {
		return "", ErrFull
	}
	if !s.m.w.enqueue(store.PutParticipant{P: store.Participant{PresentationID: s.pres.ID, ID: pid, CreatedAt: now}}) {
		return "", ErrBusy
	}
	s.participants[pid] = &participant{joined: now, lastSeen: now}
	s.autoTeam(pid)
	s.touch(false)
	return pid, nil
}

// SetNickname sets a participant's display name (filtered).
func (s *Session) SetNickname(pid, name string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.participants[pid]
	if !ok {
		return "", ErrNotParticipant
	}
	name = textutil.Line(name, model.MaxNicknameRune)
	if s.m.mod.Load().filter.Contains(name) {
		return "", ErrRejected
	}
	if !s.m.w.enqueue(store.PutParticipant{P: store.Participant{PresentationID: s.pres.ID, ID: pid, Nickname: name, CreatedAt: p.joined, Avatar: p.avatar}}) {
		return "", ErrBusy
	}
	p.nickname = name
	s.touch(false)
	if name == "" {
		return FunName(pid), nil
	}
	return name, nil
}

// Receipt confirms an accepted answer.
type Receipt struct {
	SlideID   string `json:"slide_id"`
	Round     int    `json:"round"`
	Remaining int    `json:"remaining"`
	Pending   bool   `json:"pending,omitempty"`
	// Next is the slide the server sends the participant to after this
	// answer in a self-paced survey (model.EndSurvey at the end).
	Next string `json:"next,omitempty"`
	// Version is the session version once the answer is applied: the
	// first realtime frame whose version is at least this one includes it.
	Version uint64 `json:"version"`
	// Durability is the receipt mode ("durable" or "fast", see durable.go).
	Durability string `json:"durability,omitempty"`
	// Saved is set once the answer is committed to the database (durable
	// mode only; the answer handler sets it after waiting).
	Saved bool `json:"saved"`
	// Answer is the stored answer of a puzzle as the server decided it
	// (solved clues, an accepted or refused bingo claim).
	Answer *model.Answer `json:"answer,omitempty"`
}

// Respond records an answer from participant pid.
func (s *Session) Respond(pid, slideID string, raw model.Answer) (*Receipt, error) {
	rc, _, err := s.RespondKeyed(pid, "", slideID, raw)
	return rc, err
}

// respond records an answer. A non-empty key derives stable entry ids and
// is written with the answer. Caller holds s.mu.
func (s *Session) respond(pid, slideID string, raw model.Answer, key string) (*Receipt, answerWrite, error) {
	var w answerWrite
	if _, ok := s.participants[pid]; !ok {
		return nil, w, ErrNotParticipant
	}
	if !s.state.Active {
		return nil, w, ErrClosed
	}
	sl, _ := s.pres.SlideByID(slideID)
	if sl == nil || !sl.Type.Interactive() {
		return nil, w, ErrNotCurrent
	}
	audiencePace := s.pres.Settings.Pace == "audience" && sl.Type != model.Quiz
	if audiencePace && sl.Hidden {
		return nil, w, ErrNotCurrent
	}
	if !audiencePace {
		s.autoExpire()
		if cur := s.current(); cur == nil || cur.ID != slideID {
			return nil, w, ErrNotCurrent
		}
		if s.state.Locked || s.state.Interstitial != nil {
			return nil, w, ErrLocked
		}
	} else if err := s.checkPath(pid, sl.ID); err != nil {
		return nil, w, err
	} else if err := s.selfDeadline(pid, sl, s.m.now().UnixMilli()); err != nil {
		return nil, w, err
	}
	if sl.Type.IsPuzzle() {
		sl = s.puzzleSlide(sl)
	}
	if (sl.Type == model.Number || sl.Type == model.Slider) && s.revealedFor(sl) {
		// Once the correct value is shown, guesses are closed.
		return nil, w, ErrLocked
	}
	ans, err := model.NormalizeAnswer(sl, canonicalMatch(s.state.QuizSeed, sl, raw))
	if err != nil {
		return nil, w, err
	}
	if sl.Type == model.Form {
		if err := s.filterForm(sl, &ans); err != nil {
			return nil, w, err
		}
	}
	if err := s.filterText(sl, &ans); err != nil {
		return nil, w, err
	}
	now := s.m.now().UnixMilli()
	d := s.data(sl.ID)
	if err := s.checkExercise(sl, pid, &ans, d); err != nil {
		return nil, w, err
	}
	if sl.Type.IsPuzzle() {
		if err := s.checkPuzzle(sl, pid, &ans, d, now); err != nil {
			return nil, w, err
		}
	}
	rc := &Receipt{SlideID: sl.ID, Round: d.round}

	if bodies, tag, isEntry := entryAnswer(sl, ans); isEntry {
		used := d.perPart[pid]
		if used+len(bodies) > sl.MaxEntries {
			return nil, w, ErrLimit
		}
		if len(d.entries)+len(bodies) > s.m.cfg.MaxOpenTextPerSlide {
			return nil, w, ErrLimit
		}
		mode := s.filterMode()
		entries := make([]*store.Entry, 0, len(bodies))
		pending := s.pres.Settings.TextModeration
		for i, b := range bodies {
			status := store.StatusVisible
			if pending {
				status = store.StatusPending
			}
			out, rejected, modified := s.m.mod.Load().filter.Apply(mode, b)
			if rejected {
				return nil, w, ErrRejected
			}
			if modified && sl.Type == model.WordCloud {
				// A masked word is meaningless in a cloud: keep it for the
				// moderator but never show it.
				status = store.StatusHidden
			}
			entries = append(entries, &store.Entry{ID: s.entryID(pid, key, i), PresentationID: s.pres.ID, SlideID: sl.ID,
				Round: d.round, ParticipantID: pid, Body: out, Status: status, CreatedAt: now, Tag: tag})
		}
		ops := make([]store.Op, len(entries))
		for i, e := range entries {
			ops[i] = store.PutEntry{E: *e}
		}
		var ok bool
		if w.op, w.c, ok = s.enqueueAnswer(pid, key, sl.ID, d.round, now, ops...); !ok {
			return nil, w, ErrBusy
		}
		for _, e := range entries {
			d.addEntry(e)
		}
		rc.Remaining = sl.MaxEntries - d.perPart[pid]
		rc.Pending = pending
	} else {
		score := 0
		if sl.Type == model.Quiz {
			if _, done := d.responses[pid]; done {
				return nil, w, ErrAlreadyAnswered
			}
			if s.state.QuizSlide != sl.ID || s.state.Revealed {
				return nil, w, ErrTimeUp
			}
			elapsed := now - s.state.QuizStart
			if elapsed > int64(sl.TimeLimit)*1000+quizGraceMS {
				return nil, w, ErrTimeUp
			}
			score = quizScore(sl, ans, elapsed)
			// Time to answer feeds the catalogue statistics (aggregates only).
			ans.Elapsed = max(elapsed, 1)
			if sl.QuizKind == model.QuizGraded && score > 0 {
				// Matches an accepted answer: graded automatically.
				ans.Grade = &model.Grade{Status: model.GradeCorrect, Points: score, Auto: true}
			}
			s.ensureTeam(pid)
		}
		if sl.Type.IsPuzzle() {
			score = s.puzzleScore(sl, pid, ans, d)
		}
		r := &store.Response{PresentationID: s.pres.ID, SlideID: sl.ID, Round: d.round, ParticipantID: pid,
			Answer: ans, Score: score, CreatedAt: now}
		var ok bool
		if w.op, w.c, ok = s.enqueueAnswer(pid, key, sl.ID, d.round, now, store.PutResponse{R: *r}); !ok {
			return nil, w, ErrBusy
		}
		d.responses[pid] = r
		w.resp = r
		if sl.Type.IsPuzzle() {
			a := phoneAnswer(sl, ans)
			rc.Answer = &a
		}
	}
	if audiencePace {
		rc.Next = s.nextAfter(pid, sl.ID)
	}
	s.m.responses.Add(1)
	s.touch(false)
	return rc, w, nil
}

// MyAnswers returns pid's answers in the current rounds, keyed by slide id,
// so a reconnecting phone can restore "your vote is registered".
type MyAnswers struct {
	Nickname string `json:"nickname"`
	// Avatar is the participant's avatar (the one picked, or the default
	// one) when the presentation asks for avatars; AvatarPicked says
	// whether they picked it.
	Avatar       string                  `json:"avatar,omitempty"`
	AvatarPicked bool                    `json:"avatar_picked,omitempty"`
	Answers      map[string]model.Answer `json:"answers"`
	Entries      map[string]int          `json:"entries"`
	Votes        []string                `json:"votes"`
	Score        int                     `json:"score"`
	// Path is the participant's way through a self-paced survey, decided
	// by the server from their answers.
	Path []string `json:"path,omitempty"`
	// Team is the id of the participant's quiz team.
	Team string `json:"team,omitempty"`
	// Durability is the session's receipt mode; Unsaved lists slides whose
	// latest answer is accepted but not yet known to be committed.
	Durability Durability `json:"durability"`
	Unsaved    []string   `json:"unsaved,omitempty"`
	// Quiz is the outcome of each answered quiz question, once revealed.
	Quiz map[string]QuizOutcome `json:"quiz,omitempty"`
	// Countdowns are the participant's own countdowns in a self-paced
	// survey, by slide id.
	Countdowns map[string]*CountdownView `json:"countdowns,omitempty"`
}

// QuizOutcome is how a participant did on one quiz question: fully
// correct, partly correct (some points) or wrong, and the points earned.
type QuizOutcome struct {
	Score   int  `json:"score"`
	Correct bool `json:"correct,omitempty"`
	Partial bool `json:"partial,omitempty"`
}

// Mine returns the participant's own data.
func (s *Session) Mine(pid string) (*MyAnswers, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.participants[pid]; !ok {
		return nil, ErrNotParticipant
	}
	out := &MyAnswers{Answers: map[string]model.Answer{}, Entries: map[string]int{}, Votes: []string{}}
	out.Nickname = s.nickname(pid)
	if av := s.avatarFor(); av != nil {
		out.Avatar = av(pid)
		out.AvatarPicked = s.participants[pid].avatar != ""
	}
	for id, d := range s.slides {
		if d.round != s.state.Rounds[id] {
			continue
		}
		if r, ok := d.responses[pid]; ok {
			a := r.Answer
			hidden := id == s.state.QuizSlide && !s.state.Revealed
			if hidden {
				// A grade would tell whether the answer is right before
				// the reveal.
				a.Grade = nil
			}
			sl, _ := s.pres.SlideByID(id)
			out.Answers[id] = phoneAnswer(sl, a)
			if sl != nil && sl.Type == model.Quiz && !hidden {
				if out.Quiz == nil {
					out.Quiz = map[string]QuizOutcome{}
				}
				ok := model.QuizCorrect(sl, r.Answer)
				out.Quiz[id] = QuizOutcome{Score: r.Score, Correct: ok, Partial: !ok && r.Score > 0}
			}
		}
		if n := d.perPart[pid]; n > 0 {
			out.Entries[id] = n
		}
	}
	children := s.mergedChildren()
	for _, id := range s.qOrder {
		if q := s.questions[id]; q.q.MergedInto == "" && votedFor(pid, q, children[id]) {
			out.Votes = append(out.Votes, id)
		}
	}
	out.Score = s.scores()[pid]
	if s.audiencePaced() {
		out.Path = s.path(pid)
	}
	out.Team = s.teamOf(pid)
	if s.audiencePaced() {
		out.Countdowns = s.myCountdowns(s.participants[pid])
	}
	out.Durability = s.durability()
	if out.Durability == DurabilityDurable {
		out.Unsaved = s.unsaved(pid)
	}
	return out, nil
}

// Ask submits a Q&A question.
func (s *Session) Ask(pid, text string, anonymous bool) (*QuestionView, error) {
	q, _, err := s.AskKeyed(pid, "", text, anonymous)
	return q, err
}

// ask submits a question. A non-empty key derives a stable question id.
// Caller holds s.mu.
func (s *Session) ask(pid, text string, anonymous bool, key string) (*QuestionView, error) {
	p, ok := s.participants[pid]
	if !ok {
		return nil, ErrNotParticipant
	}
	if err := s.qaGate(); err != nil {
		return nil, err
	}
	if len(s.questions) >= s.m.cfg.MaxQuestionsSession() {
		return nil, ErrLimit
	}
	body := textutil.Block(text, model.MaxQuestionRune)
	if body == "" {
		return nil, &model.ValidationError{Field: "text", Message: "enter a question"}
	}
	out, rejected, _ := s.m.mod.Load().filter.Apply(s.filterMode(), body)
	if rejected {
		return nil, ErrRejected
	}
	status := store.StatusVisible
	if s.pres.Settings.QAModeration {
		status = store.StatusPending
	}
	nick := ""
	if !anonymous && p.nickname != "" {
		nick = p.nickname
	}
	q := store.Question{ID: s.questionID(pid, key), PresentationID: s.pres.ID, ParticipantID: pid, Nickname: nick,
		Body: out, Status: status, CreatedAt: s.m.now().UnixMilli()}
	if !s.m.w.enqueue(store.PutQuestion{Q: q}) {
		return nil, ErrBusy
	}
	s.questions[q.ID] = &question{q: q, votes: map[string]bool{}}
	s.qOrder = append(s.qOrder, q.ID)
	s.touch(false)
	return &QuestionView{ID: q.ID, Body: q.Body, Nickname: nick, Status: status, CreatedAt: q.CreatedAt}, nil
}

// MaxQuestionsSession returns the configured cap with a sane default.
func (c Config) MaxQuestionsSession() int {
	if c.MaxQuestionsPerSession <= 0 {
		return 2000
	}
	return c.MaxQuestionsPerSession
}

// Upvote toggles pid's vote on a question. Participants cannot vote for
// hidden, pending or merged questions. A vote on a primary question counts
// once even if the participant also voted on a question merged into it;
// removing it removes the participant's votes on the merged ones too.
func (s *Session) Upvote(pid, qid string, on bool) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.participants[pid]; !ok {
		return 0, ErrNotParticipant
	}
	if err := s.qaGate(); err != nil {
		return 0, err
	}
	q, ok := s.questions[qid]
	if !ok || !publicStatus(q.q.Status) || q.q.MergedInto != "" {
		return 0, ErrNotFound
	}
	kids := s.mergedChildren()[qid]
	if votedFor(pid, q, kids) == on {
		return voteCount(q, kids), nil
	}
	targets := []*question{q}
	if !on {
		targets = targets[:0]
		for _, x := range append([]*question{q}, kids...) {
			if x.votes[pid] {
				targets = append(targets, x)
			}
		}
	}
	for _, x := range targets {
		if !s.m.w.enqueue(store.SetVote{V: store.QAVote{QuestionID: x.q.ID, ParticipantID: pid, PresentationID: s.pres.ID}, On: on}) {
			return 0, ErrBusy
		}
		if on {
			x.votes[pid] = true
		} else {
			delete(x.votes, pid)
		}
	}
	s.touch(false)
	return voteCount(q, kids), nil
}

// React records an emoji reaction: it floats up the big screen with the
// next frame and adds to the current slide's running total. Only the
// emoji of the current slide's set are accepted (see model.ReactionSetFor;
// keys of the first version like "clap" still work).
func (s *Session) React(pid, kind string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.participants[pid]; !ok {
		return ErrNotParticipant
	}
	if !s.pres.Settings.Reactions || !s.state.Active {
		return ErrClosed
	}
	cur := s.reactionSlide()
	set := s.pres.Settings.ReactionSetFor(cur)
	if set == nil {
		return ErrClosed
	}
	key := model.ReactionKey(kind)
	if key == "" || !slices.Contains(set, key) {
		return ErrBadAction
	}
	s.reactions[key]++
	if cur != nil {
		if s.state.Reactions == nil {
			s.state.Reactions = map[string]map[string]int{}
		}
		m := s.state.Reactions[cur.ID]
		if m == nil {
			m = map[string]int{}
			s.state.Reactions[cur.ID] = m
		}
		if m[key] < MaxReactionTotal {
			m[key]++
		}
		s.stateDirty = true
	}
	s.version++
	return nil
}

// reactionSlide is the slide reactions count for: the current slide in
// presenter pace, none in audience pace (each phone is on its own slide;
// the presentation's set applies). Caller holds s.mu.
func (s *Session) reactionSlide() *model.Slide {
	if s.pres.Settings.Pace == "audience" {
		return nil
	}
	return s.current()
}

// reactionTotals is a copy of a slide's running totals. Caller holds s.mu.
func (s *Session) reactionTotals(id string) map[string]int {
	m := s.state.Reactions[id]
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]int, len(m))
	maps.Copy(out, m)
	return out
}

// Control is a presenter command.
type Control struct {
	Action string `json:"action"`
	Index  int    `json:"index,omitempty"`
	Target string `json:"target,omitempty"`
	Status string `json:"status,omitempty"`
	Word   string `json:"word,omitempty"`
	// Position is the video_seek target in seconds.
	Position float64 `json:"position,omitempty"`
	// Grading (action "grade"): the slide, the points of a partial grade
	// and an optional comment; Target is the answer key, Status the
	// verdict.
	Slide   string `json:"slide,omitempty"`
	Points  int    `json:"points,omitempty"`
	Comment string `json:"comment,omitempty"`
}

// enterSlide resets per-slide presenter state after navigation. Caller
// holds s.mu.
func (s *Session) enterSlide(idx int) {
	if idx < 0 || idx >= len(s.pres.Slides) {
		return
	}
	s.state.SlideIndex = idx
	s.state.Locked = false
	s.clearReplies()
	s.state.Revealed = false
	s.state.SlideAt, s.state.RevealAt = s.m.now().UnixMilli(), 0
	sl := &s.pres.Slides[idx]
	s.state.ResultsVisible = !s.pres.Settings.HideResults
	if sl.Type == model.Quiz {
		s.state.ResultsVisible = false
		s.state.QuizSlide = sl.ID
		s.state.QuizStart = s.m.now().UnixMilli()
		if len(s.data(sl.ID).responses) > 0 {
			// Re-entering an answered quiz question shows it as finished;
			// reset the slide to play it again.
			s.state.Revealed = true
			s.state.ResultsVisible = true
		}
	}
	s.openPuzzle(sl)
	s.armTimer()
	s.resetVideo()
	s.enterBreak(sl)
}

// Control applies a presenter command.
func (s *Session) Control(c Control) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.pres.Slides)
	switch c.Action {
	case "start":
		// Presenting this presentation again ends a hand-over.
		s.state.Forward = nil
		if !s.state.Active {
			s.state.Active = true
			s.state.StartedAt = s.m.now().UnixMilli()
			s.state.EffectsOff = s.pres.Settings.EffectsOff
			idx := s.state.SlideIndex
			if cur := s.current(); cur != nil && cur.Hidden {
				// Starting on a hidden slide begins at the next visible one.
				if j := s.visibleStep(idx, 1); j >= 0 {
					idx = j
				}
			}
			s.enterSlide(idx)
		}
	case "stop":
		s.state.Active = false
		s.state.Interstitial = nil
	case "goto":
		if c.Index < 0 || c.Index >= n {
			return ErrBadAction
		}
		s.state.Interstitial = nil
		s.enterSlide(c.Index)
	case "next", "prev":
		// Hidden slides are skipped; "goto" still reaches them.
		dir := 1
		if c.Action == "prev" {
			dir = -1
		}
		j := s.visibleStep(s.state.SlideIndex, dir)
		if j < 0 {
			return ErrBadAction
		}
		s.state.Interstitial = nil
		s.enterSlide(j)
	case "timer_start", "timer_pause", "timer_add", "timer_stop":
		if err := s.timerControl(c.Action); err != nil {
			return err
		}
	case "link_clear":
		// Forget the way back (the breadcrumb) and any hand-over.
		s.state.LinkStack, s.state.Forward = nil, nil
	case "show_results":
		s.state.ResultsVisible = true
	case "hide_results":
		s.state.ResultsVisible = false
	case "lock":
		s.state.Locked = true
	case "unlock":
		s.state.Locked = false
	case "special_show", "special_hide", "break_add":
		if err := s.specialControl(c); err != nil {
			return err
		}
	case "show_join_qr":
		s.state.JoinQR = true
	case "hide_join_qr":
		s.state.JoinQR = false
	case "show_spread", "hide_spread":
		s.state.SpreadScreen = c.Action == "show_spread"
	case "sound_mute", "sound_unmute":
		s.state.SoundMuted = c.Action == "sound_mute"
	case "phones_mute", "phones_unmute":
		s.state.PhonesMuted = c.Action == "phones_mute"
	case "effects_off", "effects_on":
		s.state.EffectsOff = c.Action == "effects_off"
	case "effect_play":
		if err := s.playEffect(c); err != nil {
			return err
		}
	case "reveal":
		cur := s.current()
		if cur != nil && cur.Type == model.Prediction {
			if err := s.setPhase(Control{Status: model.PhaseReflect}); err != nil {
				return err
			}
			break
		}
		if cur == nil || (cur.Type != model.Quiz && !cur.HasTarget()) {
			return ErrBadAction
		}
		if !s.state.Revealed {
			s.state.RevealAt = s.m.now().UnixMilli()
		}
		s.state.Revealed = true
		s.state.ResultsVisible = true
	case "phase":
		if err := s.setPhase(c); err != nil {
			return err
		}
	case "puzzle_reveal", "bingo_call", "bingo_uncall":
		if err := s.puzzleControl(c); err != nil {
			return err
		}
	case "restart_timer":
		cur := s.current()
		if cur == nil || cur.Type != model.Quiz {
			return ErrBadAction
		}
		s.state.QuizSlide = cur.ID
		s.state.QuizStart = s.m.now().UnixMilli()
		s.state.Revealed = false
		s.state.RevealAt = 0
		s.state.ResultsVisible = false
	case "reset":
		cur := s.current()
		if cur == nil {
			return ErrBadAction
		}
		id := cur.ID
		if c.Target != "" {
			if sl, _ := s.pres.SlideByID(c.Target); sl != nil {
				id = sl.ID
			} else {
				return ErrBadAction
			}
		}
		s.state.Rounds[id]++
		if s.state.RepliesSlide == id {
			s.clearReplies()
		}
		delete(s.state.Reactions, id)
		delete(s.state.Phases, id)
		delete(s.state.Puzzles, id)
		delete(s.state.HiddenWords, id)
		delete(s.state.Unmerged, id)
		delete(s.slides, id)
		if cur.ID == id {
			s.enterSlide(s.state.SlideIndex)
		}
	case "reset_all":
		for _, sl := range s.pres.Slides {
			s.state.Rounds[sl.ID]++
		}
		s.state.HiddenWords = map[string][]string{}
		s.state.Unmerged = map[string][]string{}
		s.clearReplies()
		s.state.Phases = map[string]string{}
		s.state.Puzzles = map[string]*PuzzleState{}
		s.state.Reactions = nil
		s.slides = map[string]*slideData{}
		s.enterSlide(s.state.SlideIndex)
	case "entry_status":
		return s.setEntryStatus(c.Target, c.Status)
	case "replies_scroll", "replies_zoom", "replies_unzoom":
		if err := s.repliesControl(c); err != nil {
			return err
		}
	case "hide_word", "show_word":
		cur := s.current()
		w := textutil.NormalizeWord(c.Word, 50)
		if cur == nil || cur.Type != model.WordCloud || w == "" {
			return ErrBadAction
		}
		list := s.state.HiddenWords[cur.ID]
		out := list[:0:0]
		for _, x := range list {
			if x != w {
				out = append(out, x)
			}
		}
		if c.Action == "hide_word" {
			out = append(out, w)
		}
		s.state.HiddenWords[cur.ID] = out
	case "merge_words", "split_word", "join_word":
		return s.controlMerge(c)
	case "video_play", "video_pause", "video_restart", "video_seek":
		if err := s.videoControl(c); err != nil {
			return err
		}
	case "question_status":
		return s.setQuestionStatus(c.Target, c.Status)
	case "grade":
		if err := s.grade(c); err != nil {
			return err
		}
	case "question_delete":
		if err := s.deleteQuestion(c.Target); err != nil {
			return err
		}
	default:
		return ErrBadAction
	}
	s.touch(true)
	return nil
}

func validStatus(st string, allowAnswered bool) bool {
	switch st {
	case store.StatusVisible, store.StatusHidden, store.StatusPending:
		return true
	case store.StatusAnswered:
		return allowAnswered
	}
	return false
}

// setEntryStatus moderates an open text or word cloud entry, or a group of
// identical replies (see replies.go). Caller holds s.mu.
func (s *Session) setEntryStatus(id, status string) error {
	if !validStatus(status, false) {
		return ErrBadAction
	}
	for _, d := range s.slides {
		if e, ok := d.byID[id]; ok {
			// Grouped replies are moderated together (replies.go).
			group := s.entryGroup(d, e)
			ops := make(store.Atomic, 0, len(group))
			for _, x := range group {
				upd := *x
				upd.Status = status
				ops = append(ops, store.PutEntry{E: upd})
			}
			var op store.Op = ops
			if len(ops) == 1 {
				op = ops[0]
			}
			if !s.m.w.enqueue(op) {
				return ErrBusy
			}
			for _, x := range group {
				x.Status = status
			}
			s.touch(false)
			return nil
		}
	}
	return ErrNotFound
}

func (s *Session) setQuestionStatus(id, status string) error {
	if !validStatus(status, true) {
		return ErrBadAction
	}
	q, ok := s.questions[id]
	if !ok {
		return ErrNotFound
	}
	err := s.updateQuestion(q, func(x *store.Question) {
		// Keep the follow-up status in step with "answered".
		if status == store.StatusAnswered {
			x.Followup = model.FollowAnswered
		} else if x.Status == store.StatusAnswered && x.Followup == model.FollowAnswered {
			x.Followup = model.FollowOpen
		}
		x.Status = status
	})
	if err != nil {
		return err
	}
	if status != store.StatusVisible && s.state.QAPinned == id {
		// Answered or hidden: no longer "now answering".
		s.state.QAPinned = ""
		s.touch(true)
	}
	s.touch(false)
	return nil
}

// ResultsFor returns presenter-view results for any slide (export, editor
// preview).
func (s *Session) ResultsFor(slideID string) (*Results, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sl, _ := s.pres.SlideByID(slideID)
	if sl == nil {
		return nil, ErrNotFound
	}
	return s.results(sl, false), nil
}

// Snapshot returns the presenter frame (used by the REST API).
func (s *Session) Snapshot() *PresenterFrame {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.presenterFrame()
}

// ParticipantSnapshot returns the participant frame (REST fallback for
// clients that cannot keep a stream open).
func (s *Session) ParticipantSnapshot() *ParticipantFrame {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.participantFrame()
}

// Transcript returns visible open text entries and Q&A questions, used to
// turn a conversation into slides.
func (s *Session) Transcript() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, sl := range s.pres.Slides {
		d, ok := s.slides[sl.ID]
		if !ok || d.round != s.state.Rounds[sl.ID] {
			continue
		}
		for _, e := range d.entries {
			if e.Status == store.StatusVisible {
				out = append(out, e.Body)
			}
		}
	}
	for _, id := range s.qOrder {
		q := s.questions[id]
		if q.q.MergedInto == "" && q.q.Status != store.StatusHidden && q.q.Status != store.StatusPending {
			out = append(out, strings.Repeat(q.q.Body+"\n", 1+min(len(q.votes), 3)))
		}
	}
	return out
}
