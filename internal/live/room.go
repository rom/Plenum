package live

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/slides"
	"github.com/rom/plenum/internal/store"
)

// State is the presenter-controlled state: the single source of truth for
// what everybody sees. It is persisted on every change.
type State struct {
	SlideIndex     int             `json:"slide_index"`
	Revealed       map[string]bool `json:"revealed"`     // results shown on the big screen
	Locked         map[string]bool `json:"locked"`       // voting closed
	ShowCorrect    map[string]bool `json:"show_correct"` // quiz answer revealed
	SlideStartedAt int64           `json:"slide_started_at"`
	Blank          bool            `json:"blank"`     // screen blanked ("B" key)
	ShowJoin       bool            `json:"show_join"` // big join overlay
	Version        int64           `json:"version"`
}

type answer struct {
	p  *slides.Payload
	at int64
}

// Room is the in-memory state of one live session.
type Room struct {
	ID             string
	Code           string
	PresentationID string
	OwnerID        string
	e              *Engine

	mu        sync.RWMutex
	title     string
	theme     json.RawMessage
	settings  slides.Settings
	slides    []*store.Slide
	cfgs      map[string]*slides.Config
	state     State
	answers   map[string]map[string][]answer // slide -> participant -> answers
	nicks     map[string]string
	partCount int
	questions []*store.Question
	voted     map[string]map[string]bool // participant -> question ids upvoted
	reactions map[string]int
	ended     bool
	startedAt int64

	dirtyResults  bool
	dirtyAudience bool
	subs          map[*Subscriber]struct{}
	stopCh        chan struct{}
	stopOnce      sync.Once
	kick          chan struct{}
	resultsCache  map[string]*slides.Results

	// saveMu orders state persistence so a slower, older save can never
	// overwrite a newer one (which a restart would then resurrect).
	saveMu       sync.Mutex
	savedVersion int64
}

// Subscriber receives serialized snapshots.
type Subscriber struct {
	C         chan []byte
	presenter bool
}

func loadRoom(ctx context.Context, e *Engine, ls *store.LiveSession) (*Room, error) {
	r := &Room{
		ID: ls.ID, Code: ls.Code, PresentationID: ls.PresentationID, OwnerID: ls.OwnerID, e: e,
		answers: map[string]map[string][]answer{}, nicks: map[string]string{}, voted: map[string]map[string]bool{},
		reactions: map[string]int{}, subs: map[*Subscriber]struct{}{}, stopCh: make(chan struct{}),
		kick: make(chan struct{}, 1), startedAt: ls.StartedAt, resultsCache: map[string]*slides.Results{},
	}
	if err := json.Unmarshal(ls.State, &r.state); err != nil {
		return nil, err
	}
	r.state.ensureMaps()
	r.savedVersion = r.state.Version
	if err := r.reloadSlides(ctx); err != nil {
		return nil, err
	}
	parts, err := e.st.Participants(ctx, ls.ID)
	if err != nil {
		return nil, err
	}
	for _, p := range parts {
		r.nicks[p.ID] = p.Nickname
	}
	r.partCount = len(parts)
	resps, err := e.st.Responses(ctx, ls.ID, "")
	if err != nil {
		return nil, err
	}
	for _, x := range resps {
		var p slides.Payload
		if json.Unmarshal(x.Payload, &p) != nil {
			continue // corrupted row: skip, never crash the room
		}
		r.addAnswer(x.SlideID, x.ParticipantID, answer{&p, x.CreatedAt})
	}
	qs, err := e.st.Questions(ctx, ls.ID)
	if err != nil {
		return nil, err
	}
	r.questions = qs
	r.dirtyResults, r.dirtyAudience = true, true
	return r, nil
}

func (s *State) ensureMaps() {
	if s.Revealed == nil {
		s.Revealed = map[string]bool{}
	}
	if s.Locked == nil {
		s.Locked = map[string]bool{}
	}
	if s.ShowCorrect == nil {
		s.ShowCorrect = map[string]bool{}
	}
}

func copyBoolMap(m map[string]bool) map[string]bool {
	cp := make(map[string]bool, len(m))
	for k, v := range m {
		cp[k] = v
	}
	return cp
}

// clone returns a deep copy of the state (maps are not shared).
func (s State) clone() State {
	s.Revealed, s.Locked, s.ShowCorrect = copyBoolMap(s.Revealed), copyBoolMap(s.Locked), copyBoolMap(s.ShowCorrect)
	return s
}

func (r *Room) reloadSlides(ctx context.Context) error {
	p, err := r.e.st.PresentationByID(ctx, r.PresentationID)
	if err != nil {
		return err
	}
	sl, err := r.e.st.Slides(ctx, r.PresentationID)
	if err != nil {
		return err
	}
	cfgs := map[string]*slides.Config{}
	for _, s := range sl {
		c, err := slides.Parse(s.Type, s.Config)
		if err != nil {
			c = &slides.Config{Title: "(invalid slide)"}
		}
		cfgs[s.ID] = c
	}
	var theme json.RawMessage
	if p.ThemeID != "" {
		if t, err := r.e.st.ThemeByID(ctx, p.ThemeID); err == nil {
			theme = t.Config
		}
	}
	if theme == nil {
		theme, _ = json.Marshal(slides.BuiltinThemes["aurora"].Config)
	}
	r.mu.Lock()
	r.title, r.theme, r.settings = p.Title, theme, slides.ParseSettings(p.Settings)
	r.slides, r.cfgs = sl, cfgs
	if r.state.SlideIndex >= len(sl) {
		r.state.SlideIndex = max(0, len(sl)-1)
	}
	r.resultsCache = map[string]*slides.Results{}
	r.dirtyResults, r.dirtyAudience = true, true
	r.mu.Unlock()
	r.signal()
	return nil
}

func (r *Room) addAnswer(slideID, pid string, a answer) {
	m := r.answers[slideID]
	if m == nil {
		m = map[string][]answer{}
		r.answers[slideID] = m
	}
	m[pid] = append(m[pid], a)
}

func (r *Room) start() {
	go r.loop()
}

func (r *Room) stop() {
	r.stopOnce.Do(func() { close(r.stopCh) })
}

func (r *Room) signal() {
	select {
	case r.kick <- struct{}{}:
	default:
	}
}

// loop coalesces changes and broadcasts at most once per interval.
func (r *Room) loop() {
	t := time.NewTicker(r.e.cfg.BroadcastInterval)
	defer t.Stop()
	hb := time.NewTicker(r.e.cfg.HeartbeatInterval)
	defer hb.Stop()
	pending := false
	for {
		select {
		case <-r.stopCh:
			r.mu.Lock()
			for s := range r.subs {
				close(s.C)
			}
			r.subs = map[*Subscriber]struct{}{}
			r.mu.Unlock()
			return
		case <-r.kick:
			pending = true
		case <-t.C:
			if pending {
				r.broadcastNow()
				pending = false
			}
		case <-hb.C:
			r.send(nil, []byte(": ping\n\n"), true)
		}
	}
}

// broadcastNow sends fresh snapshots to subscribers that need them.
func (r *Room) broadcastNow() {
	r.mu.Lock()
	needAud, needPres := r.dirtyAudience, r.dirtyResults || r.dirtyAudience || len(r.reactions) > 0
	var aud, pres []byte
	if needAud {
		aud = sse("snapshot", r.audienceSnapshotLocked(""))
	}
	if needPres {
		pres = sse("snapshot", r.presenterSnapshotLocked())
		r.reactions = map[string]int{}
	}
	r.dirtyAudience, r.dirtyResults = false, false
	r.mu.Unlock()
	if aud != nil {
		r.send(func(s *Subscriber) bool { return !s.presenter }, aud, false)
	}
	if pres != nil {
		r.send(func(s *Subscriber) bool { return s.presenter }, pres, false)
	}
	r.e.M.Broadcasts.Add(1)
}

func (r *Room) send(filter func(*Subscriber) bool, msg []byte, all bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for s := range r.subs {
		if !all && filter != nil && !filter(s) {
			continue
		}
		select {
		case s.C <- msg:
		default:
			// Slow client: drop. The next full snapshot supersedes this one.
			r.e.M.Dropped.Add(1)
		}
	}
}

func sse(event string, v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		b = []byte(`{}`)
	}
	return append(append([]byte("event: "+event+"\ndata: "), b...), '\n', '\n')
}

// Subscribe registers a stream and immediately queues the current snapshot
// so a (re)connecting client sees the right slide at once.
func (r *Room) Subscribe(presenter bool, participantID string) *Subscriber {
	s := &Subscriber{C: make(chan []byte, 16), presenter: presenter}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		s.C <- sse("snapshot", map[string]any{"status": "ended"})
		close(s.C)
		return s
	}
	r.subs[s] = struct{}{}
	if presenter {
		s.C <- sse("snapshot", r.presenterSnapshotLocked())
	} else {
		s.C <- sse("snapshot", r.audienceSnapshotLocked(participantID))
	}
	r.dirtyResults = true // presenter sees the new online count
	r.signal()
	return s
}

// Unsubscribe removes a stream.
func (r *Room) Unsubscribe(s *Subscriber) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.subs[s]; ok {
		delete(r.subs, s)
		close(s.C)
		r.dirtyResults = true
		r.signal()
	}
}

func (r *Room) currentSlideLocked() *store.Slide {
	if len(r.slides) == 0 || r.state.SlideIndex < 0 || r.state.SlideIndex >= len(r.slides) {
		return nil
	}
	return r.slides[r.state.SlideIndex]
}

// Info summarises the room for monitoring.
func (r *Room) Info() RoomInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return RoomInfo{ID: r.ID, Code: r.Code, Title: r.title, Participants: r.partCount, Subscribers: len(r.subs),
		SlideIndex: r.state.SlideIndex, Slides: len(r.slides), StartedAt: r.startedAt}
}

// ---- audience actions ----

// Join registers a participant (or resumes one from an existing token).
// It returns the participant and the bearer token to store on the device.
func (r *Room) Join(ctx context.Context, existingToken, nickname string) (*store.Participant, string, error) {
	if existingToken != "" {
		if p, err := r.e.st.ParticipantByTokenHash(ctx, auth.HashToken(existingToken)); err == nil && p.SessionID == r.ID {
			if nickname != "" && nickname != p.Nickname {
				if err := r.SetNickname(ctx, p, nickname); err != nil {
					return nil, "", err
				}
			}
			return p, existingToken, nil
		}
	}
	r.mu.RLock()
	ended, n := r.ended, r.partCount
	r.mu.RUnlock()
	if ended {
		return nil, "", ErrEnded
	}
	if r.e.cfg.MaxParticipants > 0 && n >= r.e.cfg.MaxParticipants {
		return nil, "", ErrFull
	}
	tok := auth.RandomToken(32)
	p := &store.Participant{SessionID: r.ID, TokenHash: auth.HashToken(tok), Nickname: r.cleanNick(nickname)}
	if err := r.e.st.CreateParticipant(ctx, p); err != nil {
		return nil, "", err
	}
	r.mu.Lock()
	r.nicks[p.ID] = p.Nickname
	r.partCount++
	r.dirtyResults = true
	r.mu.Unlock()
	r.signal()
	r.e.M.Joins.Add(1)
	return p, tok, nil
}

func (r *Room) cleanNick(n string) string {
	n = slides.CleanText(n, 24)
	if f := r.e.filter; f != nil {
		n = f.Mask(n)
	}
	return n
}

// SetNickname updates a participant's display name (quizzes).
func (r *Room) SetNickname(ctx context.Context, p *store.Participant, nick string) error {
	nick = r.cleanNick(nick)
	if err := r.e.st.UpdateParticipantNickname(ctx, p.ID, nick); err != nil {
		return err
	}
	p.Nickname = nick
	r.mu.Lock()
	r.nicks[p.ID] = nick
	r.dirtyResults = true
	r.mu.Unlock()
	r.signal()
	return nil
}

// Participant resolves a bearer token to a participant of this room.
func (r *Room) Participant(ctx context.Context, token string) (*store.Participant, error) {
	if token == "" {
		return nil, ErrNotFound
	}
	p, err := r.e.st.ParticipantByTokenHash(ctx, auth.HashToken(token))
	if err != nil || p.SessionID != r.ID {
		return nil, ErrNotFound
	}
	return p, nil
}

// Submit validates and records an answer.
func (r *Room) Submit(slideID string, p *store.Participant, raw json.RawMessage) error {
	now := store.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		return ErrEnded
	}
	var sl *store.Slide
	for i, s := range r.slides {
		if s.ID == slideID {
			if !r.settings.SelfPaced && i != r.state.SlideIndex {
				return ErrNotActive
			}
			sl = s
		}
	}
	if sl == nil {
		return ErrNotActive
	}
	if sl.Type == slides.TypeQA || !slides.Interactive(sl.Type) {
		return ErrNotInteractive
	}
	if r.state.Locked[slideID] {
		return ErrLocked
	}
	cfg := r.cfgs[slideID]
	filter := r.e.filter
	if r.settings.ProfanityFilter != nil && !*r.settings.ProfanityFilter {
		filter = nil
	}
	pl, err := slides.ValidatePayload(sl.Type, cfg, raw, r.e.cfg.MaxTextLength, filter)
	if err != nil {
		return err
	}
	prev := r.answers[slideID][p.ID]
	switch sl.Type {
	case slides.TypeWordCloud, slides.TypeOpenEnded:
		used := 0
		for _, a := range prev {
			used += max(1, len(a.p.Words))
		}
		add := 1
		if sl.Type == slides.TypeWordCloud {
			add = len(pl.Words)
		}
		if used+add > cfg.MaxEntries {
			return errf(ErrLimit, "you can submit %d", cfg.MaxEntries)
		}
	case slides.TypeQuiz:
		if len(prev) > 0 {
			return ErrAlreadyVoted
		}
		elapsed := now - r.state.SlideStartedAt
		if r.settings.SelfPaced {
			elapsed = 0
		}
		if cfg.TimeLimit > 0 && !r.settings.SelfPaced && elapsed > int64(cfg.TimeLimit)*1000+1500 {
			return ErrTooLate
		}
		slides.ScoreQuiz(cfg, pl, elapsed)
	default:
		if len(prev) > 0 {
			if !cfg.AllowChange {
				return ErrAlreadyVoted
			}
			delete(r.answers[slideID], p.ID)
			r.e.writer.enqueue(op{del: &delKey{r.ID, slideID, p.ID}})
		}
	}
	b, _ := json.Marshal(pl)
	r.addAnswer(slideID, p.ID, answer{pl, now})
	r.e.writer.enqueue(op{insert: &store.Response{ID: store.NewID(), SessionID: r.ID, SlideID: slideID, ParticipantID: p.ID, Payload: b, CreatedAt: now}})
	delete(r.resultsCache, slideID)
	r.dirtyResults = true
	if cfg.ShowResultsToAudience {
		r.dirtyAudience = true
	}
	r.e.M.Votes.Add(1)
	r.signal()
	return nil
}

// MyAnswers reports what a participant has already answered (so a
// reconnecting phone shows "Your vote is registered" instead of the form).
func (r *Room) MyAnswers(pid string) map[string]any {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := map[string]any{}
	for sid, m := range r.answers {
		if as := m[pid]; len(as) > 0 {
			list := make([]*slides.Payload, 0, len(as))
			for _, a := range as {
				list = append(list, a.p)
			}
			out[sid] = list
		}
	}
	return out
}

// AskQuestion adds a Q&A question.
func (r *Room) AskQuestion(ctx context.Context, slideID string, p *store.Participant, text string) (*store.Question, error) {
	r.mu.RLock()
	var sl *store.Slide
	for i, s := range r.slides {
		if s.ID == slideID && s.Type == slides.TypeQA && (r.settings.SelfPaced || i == r.state.SlideIndex) {
			sl = s
		}
	}
	locked, ended := r.state.Locked[slideID], r.ended
	var cfg *slides.Config
	if sl != nil {
		cfg = r.cfgs[sl.ID]
	}
	own := 0
	for _, q := range r.questions {
		if q.ParticipantID == p.ID {
			own++
		}
	}
	r.mu.RUnlock()
	if ended {
		return nil, ErrEnded
	}
	if sl == nil {
		return nil, ErrNotActive
	}
	if locked {
		return nil, ErrLocked
	}
	if own >= 20 {
		return nil, errf(ErrLimit, "max 20 questions per participant")
	}
	text = slides.CleanText(text, r.e.cfg.MaxTextLength)
	if text == "" {
		return nil, errf(slides.ErrInvalidPayload, "empty question")
	}
	if f := r.e.filter; f != nil && (r.settings.ProfanityFilter == nil || *r.settings.ProfanityFilter) {
		text = f.Mask(text)
	}
	status := "approved"
	if cfg.Moderation {
		status = "pending"
	}
	q := &store.Question{SessionID: r.ID, SlideID: slideID, ParticipantID: p.ID, Text: text, Status: status}
	if err := r.e.st.InsertQuestion(ctx, q); err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.questions = append(r.questions, q)
	r.dirtyResults = true
	if status == "approved" {
		r.dirtyAudience = true
	}
	r.mu.Unlock()
	r.e.M.Questions.Add(1)
	r.signal()
	return q, nil
}

// Upvote adds one vote per participant per question.
func (r *Room) Upvote(ctx context.Context, qid string, p *store.Participant) error {
	r.mu.RLock()
	var q *store.Question
	for _, x := range r.questions {
		if x.ID == qid {
			q = x
		}
	}
	ended := r.ended
	allow := false
	status := ""
	if q != nil {
		status = q.Status // read under the lock: Apply("qa") mutates it
		if c := r.cfgs[q.SlideID]; c != nil {
			allow = c.AllowUpvotes
		}
	}
	r.mu.RUnlock()
	if ended {
		return ErrEnded
	}
	if q == nil || (status != "approved" && status != "answered") {
		return ErrNotFound
	}
	if !allow {
		return ErrNotInteractive
	}
	if err := r.e.st.UpvoteQuestion(ctx, qid, p.ID); err != nil {
		if errors.Is(err, store.ErrConflict) {
			return ErrAlreadyVoted
		}
		return err
	}
	r.mu.Lock()
	q.Upvotes++
	if r.voted[p.ID] == nil {
		r.voted[p.ID] = map[string]bool{}
	}
	r.voted[p.ID][qid] = true
	r.dirtyResults, r.dirtyAudience = true, true
	r.mu.Unlock()
	r.signal()
	return nil
}

// Reactions allowed from the audience.
var Reactions = map[string]bool{"👍": true, "❤️": true, "😂": true, "😮": true, "👏": true, "🎉": true, "🤔": true}

// React sends a floating emoji to the big screen.
func (r *Room) React(emoji string) error {
	if !Reactions[emoji] {
		return errf(slides.ErrInvalidPayload, "unknown reaction")
	}
	r.mu.Lock()
	if !r.settings.ReactionsEnabled {
		r.mu.Unlock()
		return ErrNotInteractive
	}
	r.reactions[emoji]++
	r.mu.Unlock()
	r.signal()
	return nil
}

// ---- presenter controls ----

// Control applies a presenter command.
type Control struct {
	Action     string `json:"action"` // next | prev | goto | reveal | hide | lock | unlock | reset | show_correct | blank | join | qa
	Index      int    `json:"index,omitempty"`
	QuestionID string `json:"question_id,omitempty"`
	Status     string `json:"status,omitempty"`
}

// ErrBadControl is returned for unknown or invalid commands.
var ErrBadControl = errors.New("invalid control command")

// Apply executes a presenter control and persists the new state.
func (r *Room) Apply(ctx context.Context, c Control) error {
	r.mu.Lock()
	if r.ended {
		r.mu.Unlock()
		return ErrEnded
	}
	cur := r.currentSlideLocked()
	curID := ""
	if cur != nil {
		curID = cur.ID
	}
	changeSlide := func(i int) {
		if i < 0 || i >= len(r.slides) || i == r.state.SlideIndex {
			return
		}
		r.state.SlideIndex = i
		r.state.SlideStartedAt = store.Now()
		r.state.Blank = false
	}
	switch c.Action {
	case "next":
		changeSlide(r.state.SlideIndex + 1)
	case "prev":
		changeSlide(r.state.SlideIndex - 1)
	case "goto":
		if c.Index < 0 || c.Index >= len(r.slides) {
			r.mu.Unlock()
			return errf(ErrBadControl, "index out of range")
		}
		changeSlide(c.Index)
	case "reveal":
		r.state.Revealed[curID] = true
	case "hide":
		delete(r.state.Revealed, curID)
	case "lock":
		r.state.Locked[curID] = true
	case "unlock":
		delete(r.state.Locked, curID)
		r.state.SlideStartedAt = store.Now() // restart the quiz timer
	case "show_correct":
		r.state.ShowCorrect[curID] = true
		r.state.Revealed[curID] = true
		r.state.Locked[curID] = true
	case "reset":
		delete(r.answers, curID)
		delete(r.state.ShowCorrect, curID)
		delete(r.state.Locked, curID)
		r.state.SlideStartedAt = store.Now()
		delete(r.resultsCache, curID)
		r.e.writer.enqueue(op{clear: &delKey{session: r.ID, slide: curID}})
	case "blank":
		r.state.Blank = !r.state.Blank
	case "join":
		r.state.ShowJoin = !r.state.ShowJoin
	case "qa":
		var q *store.Question
		for _, x := range r.questions {
			if x.ID == c.QuestionID {
				q = x
			}
		}
		if q == nil {
			r.mu.Unlock()
			return ErrNotFound
		}
		switch c.Status {
		case "approved", "answered", "hidden", "pending":
		default:
			r.mu.Unlock()
			return errf(ErrBadControl, "unknown question status")
		}
		r.mu.Unlock()
		if err := r.e.st.SetQuestionStatus(ctx, r.ID, q.ID, c.Status); err != nil {
			return err
		}
		r.mu.Lock()
		q.Status = c.Status
		if c.Status == "answered" {
			q.AnsweredAt = store.Now()
		}
	default:
		r.mu.Unlock()
		return errf(ErrBadControl, "unknown action %q", c.Action)
	}
	r.state.Version++
	raw, _ := json.Marshal(r.state)
	ver := r.state.Version
	r.dirtyAudience, r.dirtyResults = true, true
	r.mu.Unlock()
	r.saveMu.Lock()
	if ver > r.savedVersion {
		if err := r.e.st.SaveLiveState(ctx, r.ID, raw); err != nil {
			r.saveMu.Unlock()
			return err
		}
		r.savedVersion = ver
	}
	r.saveMu.Unlock()
	// State changes go out immediately; vote updates wait for the tick.
	r.broadcastNow()
	return nil
}

// ---- snapshots ----

// SlideView is a slide as shown to a client.
type SlideView struct {
	ID     string         `json:"id"`
	Type   string         `json:"type"`
	Index  int            `json:"index"`
	Config *slides.Config `json:"config"`
}

// QuestionView is a Q&A entry as shown to clients.
type QuestionView struct {
	ID         string `json:"id"`
	SlideID    string `json:"slide_id"`
	Text       string `json:"text"`
	Status     string `json:"status"`
	Upvotes    int    `json:"upvotes"`
	CreatedAt  int64  `json:"created_at"`
	AnsweredAt int64  `json:"answered_at,omitempty"`
}

func (r *Room) resultsLocked(sl *store.Slide) *slides.Results {
	if res, ok := r.resultsCache[sl.ID]; ok {
		return res
	}
	cfg := r.cfgs[sl.ID]
	var res *slides.Results
	if sl.Type == slides.TypeLeaderboard {
		res = &slides.Results{SlideID: sl.ID, Type: sl.Type, Leaderboard: slides.Leaderboard(r.quizEntriesLocked(), 10)}
	} else {
		var entries []slides.Entry
		for pid, as := range r.answers[sl.ID] {
			for _, a := range as {
				entries = append(entries, slides.Entry{ParticipantID: pid, Payload: a.p, CreatedAt: a.at})
			}
		}
		// Map iteration is random; sort for deterministic output.
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].CreatedAt != entries[j].CreatedAt {
				return entries[i].CreatedAt < entries[j].CreatedAt
			}
			return entries[i].ParticipantID < entries[j].ParticipantID
		})
		res = slides.Aggregate(sl.ID, sl.Type, cfg, entries, r.state.ShowCorrect[sl.ID])
	}
	r.resultsCache[sl.ID] = res
	return res
}

func (r *Room) quizEntriesLocked() []slides.Entry {
	var out []slides.Entry
	for _, s := range r.slides {
		if s.Type != slides.TypeQuiz {
			continue
		}
		for pid, as := range r.answers[s.ID] {
			for _, a := range as {
				out = append(out, slides.Entry{ParticipantID: pid, Nickname: r.nicks[pid], Payload: a.p, CreatedAt: a.at})
			}
		}
	}
	return out
}

func (r *Room) questionsLocked(presenter bool, slideID string) []QuestionView {
	out := []QuestionView{}
	for _, q := range r.questions {
		if slideID != "" && q.SlideID != slideID {
			continue
		}
		if !presenter && q.Status != "approved" && q.Status != "answered" {
			continue
		}
		out = append(out, QuestionView{ID: q.ID, SlideID: q.SlideID, Text: q.Text, Status: q.Status, Upvotes: q.Upvotes, CreatedAt: q.CreatedAt, AnsweredAt: q.AnsweredAt})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Status == "answered") != (out[j].Status == "answered") {
			return out[j].Status == "answered"
		}
		if out[i].Upvotes != out[j].Upvotes {
			return out[i].Upvotes > out[j].Upvotes
		}
		return out[i].CreatedAt < out[j].CreatedAt
	})
	return out
}

// AudienceSnapshot is what phones receive.
type AudienceSnapshot struct {
	Status     string          `json:"status"`
	Code       string          `json:"code"`
	Title      string          `json:"title"`
	Theme      json.RawMessage `json:"theme"`
	Settings   slides.Settings `json:"settings"`
	Slide      *SlideView      `json:"slide,omitempty"`
	SlideCount int             `json:"slide_count"`
	Locked     bool            `json:"locked"`
	Results    *slides.Results `json:"results,omitempty"`
	Questions  []QuestionView  `json:"questions,omitempty"`
	Deadline   int64           `json:"deadline,omitempty"`
	ServerTime int64           `json:"server_time"`
	Version    int64           `json:"version"`
}

func (r *Room) audienceSnapshotLocked(_ string) *AudienceSnapshot {
	s := &AudienceSnapshot{Status: "active", Code: r.Code, Title: r.title, Theme: r.theme, Settings: r.settings,
		SlideCount: len(r.slides), ServerTime: store.Now(), Version: r.state.Version}
	if r.ended {
		s.Status = "ended"
		return s
	}
	if r.settings.SelfPaced {
		return s // phones fetch the whole deck and navigate themselves
	}
	sl := r.currentSlideLocked()
	if sl == nil {
		return s
	}
	cfg := r.cfgs[sl.ID]
	reveal := r.state.ShowCorrect[sl.ID]
	s.Slide = &SlideView{ID: sl.ID, Type: sl.Type, Index: r.state.SlideIndex, Config: slides.PublicConfig(sl.Type, cfg, reveal)}
	s.Locked = r.state.Locked[sl.ID]
	if sl.Type == slides.TypeQuiz && cfg.TimeLimit > 0 {
		s.Deadline = r.state.SlideStartedAt + int64(cfg.TimeLimit)*1000
	}
	if sl.Type == slides.TypeQA {
		s.Questions = r.questionsLocked(false, sl.ID)
	}
	visible := r.state.Revealed[sl.ID] || (!cfg.HideResultsUntilReveal && r.settings.ResultsVisibility != "on_reveal")
	if (cfg.ShowResultsToAudience && visible) || reveal || sl.Type == slides.TypeLeaderboard {
		s.Results = r.resultsLocked(sl)
	}
	return s
}

// PresenterSnapshot is what presenter and big-screen views receive.
type PresenterSnapshot struct {
	AudienceSnapshot
	SessionID    string               `json:"session_id"`
	State        State                `json:"state"`
	Revealed     bool                 `json:"revealed"`
	ResultsAll   *slides.Results      `json:"results_all,omitempty"`
	AllQuestions []QuestionView       `json:"all_questions"`
	Participants int                  `json:"participants"`
	Online       int                  `json:"online"`
	Reactions    map[string]int       `json:"reactions,omitempty"`
	Slides       []SlideSummary       `json:"slides"`
	Notes        string               `json:"notes,omitempty"`
	Leaderboard  []slides.LeaderEntry `json:"leaderboard,omitempty"`
}

// SlideSummary is one entry in the presenter's slide strip.
type SlideSummary struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	Responses int    `json:"responses"`
}

func (r *Room) presenterSnapshotLocked() *PresenterSnapshot {
	// Copy the state maps: snapshots are marshalled after the lock is
	// released (REST fallback), so sharing them would race with Apply.
	ps := &PresenterSnapshot{SessionID: r.ID, State: r.state.clone(), Participants: r.partCount, AllQuestions: r.questionsLocked(true, "")}
	ps.AudienceSnapshot = AudienceSnapshot{Status: "active", Code: r.Code, Title: r.title, Theme: r.theme, Settings: r.settings,
		SlideCount: len(r.slides), ServerTime: store.Now(), Version: r.state.Version}
	if r.ended {
		ps.Status = "ended"
	}
	online := 0
	for s := range r.subs {
		if !s.presenter {
			online++
		}
	}
	ps.Online = online
	if len(r.reactions) > 0 {
		ps.Reactions = make(map[string]int, len(r.reactions))
		for k, v := range r.reactions {
			ps.Reactions[k] = v
		}
	}
	for _, s := range r.slides {
		n := 0
		for _, as := range r.answers[s.ID] {
			n += len(as)
		}
		if s.Type == slides.TypeQA {
			for _, q := range r.questions {
				if q.SlideID == s.ID {
					n++
				}
			}
		}
		ps.Slides = append(ps.Slides, SlideSummary{ID: s.ID, Type: s.Type, Title: r.cfgs[s.ID].Title, Responses: n})
	}
	sl := r.currentSlideLocked()
	if sl == nil {
		return ps
	}
	cfg := r.cfgs[sl.ID]
	ps.Slide = &SlideView{ID: sl.ID, Type: sl.Type, Index: r.state.SlideIndex, Config: cfg}
	ps.Notes = cfg.Notes
	ps.Locked = r.state.Locked[sl.ID]
	ps.Revealed = r.state.Revealed[sl.ID] || (!cfg.HideResultsUntilReveal && r.settings.ResultsVisibility != "on_reveal")
	if sl.Type == slides.TypeQuiz && cfg.TimeLimit > 0 {
		ps.Deadline = r.state.SlideStartedAt + int64(cfg.TimeLimit)*1000
	}
	if sl.Type == slides.TypeQA {
		ps.Questions = r.questionsLocked(true, sl.ID)
	}
	ps.ResultsAll = r.resultsLocked(sl)
	if sl.Type == slides.TypeLeaderboard || sl.Type == slides.TypeQuiz {
		ps.Leaderboard = slides.Leaderboard(r.quizEntriesLocked(), 10)
	}
	return ps
}

// PresenterSnapshot returns the current presenter snapshot (for REST polling fallback).
func (r *Room) PresenterSnapshot() *PresenterSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.presenterSnapshotLocked()
}

// AudienceSnapshot returns the current audience snapshot (for REST polling fallback).
func (r *Room) AudienceSnapshot() *AudienceSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.audienceSnapshotLocked("")
}

// Deck returns all slides with public configs (self-paced mode).
func (r *Room) Deck() []SlideView {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := []SlideView{}
	for i, s := range r.slides {
		out = append(out, SlideView{ID: s.ID, Type: s.Type, Index: i, Config: slides.PublicConfig(s.Type, r.cfgs[s.ID], false)})
	}
	return out
}

// SelfPacedQuestions returns approved questions of a Q&A slide (self-paced mode).
func (r *Room) SelfPacedQuestions(slideID string) []QuestionView {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.questionsLocked(false, slideID)
}

// VotedQuestions lists question IDs upvoted by a participant.
func (r *Room) VotedQuestions(ctx context.Context, pid string) map[string]bool {
	r.mu.RLock()
	m := r.voted[pid]
	r.mu.RUnlock()
	if m != nil {
		cp := map[string]bool{}
		for k, v := range m {
			cp[k] = v
		}
		return cp
	}
	v, err := r.e.st.VotedQuestions(ctx, r.ID, pid)
	if err != nil {
		return map[string]bool{}
	}
	r.mu.Lock()
	r.voted[pid] = v
	r.mu.Unlock()
	return v
}

// IsOwner reports whether userID owns the session.
func (r *Room) IsOwner(userID string) bool { return r.OwnerID == userID }
