package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/export"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/slides"
	"github.com/rom/plenum/internal/store"
)

// --- presenter ---

func (s *Server) handleStartSession(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPresentation(w, r)
	if !ok {
		return
	}
	if p.SlideCount == 0 {
		writeError(w, http.StatusBadRequest, "add at least one slide before presenting")
		return
	}
	// Reuse an already running session so a second click does not fork the audience.
	if active, err := s.store.ListLiveSessions(r.Context(), p.ID, "", "active"); err == nil && len(active) > 0 {
		writeJSON(w, http.StatusOK, active[0])
		return
	}
	ls, err := s.engine.Start(r.Context(), p, principal(r).User.ID)
	if err != nil {
		s.log.Error("start session", "err", err)
		writeError(w, http.StatusInternalServerError, "could not start session")
		return
	}
	s.audit(r, "session.start", "session", ls.ID, "success", map[string]any{"presentation": p.ID, "code": ls.Code})
	writeJSON(w, http.StatusCreated, ls)
}

// loadSession enforces that the caller owns the session or may see all results.
func (s *Server) loadSession(w http.ResponseWriter, r *http.Request, perm auth.Permission) (*store.LiveSession, bool) {
	ls, err := s.store.LiveSessionByID(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "session not found")
		return nil, false
	}
	pr := principal(r)
	if ls.OwnerID != pr.User.ID && !auth.Can(pr.User.Role, perm) {
		writeError(w, http.StatusNotFound, "session not found")
		return nil, false
	}
	return ls, true
}

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	pr := principal(r)
	owner := pr.User.ID
	if r.URL.Query().Get("all") == "1" && auth.Can(pr.User.Role, auth.PermResultsAll) {
		owner = ""
	}
	status := r.URL.Query().Get("status")
	if status != "" && status != "active" && status != "ended" {
		writeError(w, http.StatusBadRequest, "status must be active or ended")
		return
	}
	list, err := s.store.ListLiveSessions(r.Context(), r.URL.Query().Get("presentation"), owner, status)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not list sessions")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleGetSession(w http.ResponseWriter, r *http.Request) {
	ls, ok := s.loadSession(w, r, auth.PermResultsAll)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, ls)
}

func (s *Server) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	ls, ok := s.loadSession(w, r, auth.PermPresentationAll)
	if !ok {
		return
	}
	if ls.Status == "active" {
		_ = s.engine.End(r.Context(), ls.ID)
	}
	if err := s.store.DeleteLiveSession(r.Context(), ls.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not delete session")
		return
	}
	s.audit(r, "session.delete", "session", ls.ID, "success", nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func liveStatus(err error) int {
	switch {
	case errors.Is(err, live.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, live.ErrEnded):
		return http.StatusGone
	case errors.Is(err, live.ErrAlreadyVoted), errors.Is(err, live.ErrLimit):
		return http.StatusConflict
	case errors.Is(err, live.ErrLocked), errors.Is(err, live.ErrNotActive), errors.Is(err, live.ErrTooLate), errors.Is(err, live.ErrNotInteractive):
		return http.StatusConflict
	case errors.Is(err, live.ErrFull):
		return http.StatusServiceUnavailable
	case errors.Is(err, live.ErrBadControl), errors.Is(err, slides.ErrInvalidPayload):
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

func liveCode(err error) string {
	for code, e := range map[string]error{
		"not_found": live.ErrNotFound, "ended": live.ErrEnded, "already_answered": live.ErrAlreadyVoted,
		"limit": live.ErrLimit, "locked": live.ErrLocked, "not_active": live.ErrNotActive, "too_late": live.ErrTooLate,
		"not_interactive": live.ErrNotInteractive, "full": live.ErrFull, "bad_control": live.ErrBadControl,
		"invalid": slides.ErrInvalidPayload,
	} {
		if errors.Is(err, e) {
			return code
		}
	}
	return "error"
}

func (s *Server) liveError(w http.ResponseWriter, err error) {
	st := liveStatus(err)
	msg := err.Error()
	if st == http.StatusInternalServerError {
		s.log.Error("live error", "err", err)
		msg = "internal error"
	}
	writeErrorCode(w, st, liveCode(err), msg)
}

func (s *Server) presenterRoom(w http.ResponseWriter, r *http.Request) (*live.Room, bool) {
	ls, ok := s.loadSession(w, r, auth.PermPresentationAll)
	if !ok {
		return nil, false
	}
	room, err := s.engine.Room(r.Context(), ls.ID)
	if err != nil {
		s.liveError(w, err)
		return nil, false
	}
	return room, true
}

func (s *Server) handleControl(w http.ResponseWriter, r *http.Request) {
	room, ok := s.presenterRoom(w, r)
	if !ok {
		return
	}
	var c live.Control
	if err := s.decode(w, r, &c); err != nil {
		s.badRequest(w, err)
		return
	}
	if err := room.Apply(r.Context(), c); err != nil {
		s.liveError(w, err)
		return
	}
	if c.Action == "reset" || c.Action == "qa" {
		s.audit(r, "session.control", "session", room.ID, "success", map[string]any{"action": c.Action, "status": c.Status})
	}
	writeJSON(w, http.StatusOK, room.PresenterSnapshot())
}

func (s *Server) handleEndSession(w http.ResponseWriter, r *http.Request) {
	ls, ok := s.loadSession(w, r, auth.PermPresentationAll)
	if !ok {
		return
	}
	if err := s.engine.End(r.Context(), ls.ID); err != nil {
		s.liveError(w, err)
		return
	}
	s.audit(r, "session.end", "session", ls.ID, "success", nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// stream pumps snapshots to an SSE client until it disconnects.
func (s *Server) stream(w http.ResponseWriter, r *http.Request, room *live.Room, presenter bool, pid string) {
	ip := s.clientIP(r)
	if !s.engine.AcquireStream(ip) {
		writeError(w, http.StatusTooManyRequests, "too many open connections from your network")
		return
	}
	defer s.engine.ReleaseStream(ip)
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no") // disable nginx buffering
	w.WriteHeader(http.StatusOK)
	// Tell EventSource to retry quickly with jitter handled client-side.
	_, _ = w.Write([]byte("retry: 2000\n\n"))
	sub := room.Subscribe(presenter, pid)
	defer room.Unsubscribe(sub)
	for {
		select {
		case <-r.Context().Done():
			return
		case msg, ok := <-sub.C:
			if !ok {
				return
			}
			_ = rc.SetWriteDeadline(time.Now().Add(15 * time.Second))
			if _, err := w.Write(msg); err != nil {
				return
			}
			if err := rc.Flush(); err != nil {
				return
			}
		}
	}
}

func (s *Server) handlePresenterStream(w http.ResponseWriter, r *http.Request) {
	room, ok := s.presenterRoom(w, r)
	if !ok {
		return
	}
	s.stream(w, r, room, true, "")
}

// sessionData loads everything needed for results and exports.
func (s *Server) sessionData(ctx context.Context, ls *store.LiveSession) (*export.Data, error) {
	s.engine.Flush()
	sl, err := s.store.Slides(ctx, ls.PresentationID)
	if err != nil {
		return nil, err
	}
	cfgs := map[string]*slides.Config{}
	for _, x := range sl {
		c, err := slides.Parse(x.Type, x.Config)
		if err != nil {
			c = &slides.Config{Title: "(invalid slide)"}
		}
		cfgs[x.ID] = c
	}
	resps, err := s.store.Responses(ctx, ls.ID, "")
	if err != nil {
		return nil, err
	}
	qs, err := s.store.Questions(ctx, ls.ID)
	if err != nil {
		return nil, err
	}
	parts, err := s.store.Participants(ctx, ls.ID)
	if err != nil {
		return nil, err
	}
	nicks := map[string]string{}
	for _, p := range parts {
		nicks[p.ID] = p.Nickname
	}
	return &export.Data{Session: ls, Title: ls.Title, Slides: sl, Configs: cfgs, Responses: resps, Questions: qs, Nicknames: nicks}, nil
}

func (s *Server) handleSessionResults(w http.ResponseWriter, r *http.Request) {
	ls, ok := s.loadSession(w, r, auth.PermResultsAll)
	if !ok {
		return
	}
	d, err := s.sessionData(r.Context(), ls)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load results")
		return
	}
	bySlide := map[string][]slides.Entry{}
	var quiz []slides.Entry
	for _, x := range d.Responses {
		var p slides.Payload
		if json.Unmarshal(x.Payload, &p) == nil {
			e := slides.Entry{ParticipantID: x.ParticipantID, Nickname: d.Nicknames[x.ParticipantID], Payload: &p, CreatedAt: x.CreatedAt}
			bySlide[x.SlideID] = append(bySlide[x.SlideID], e)
		}
	}
	type slideResult struct {
		Slide     *store.Slide      `json:"slide"`
		Results   *slides.Results   `json:"results"`
		Questions []*store.Question `json:"questions,omitempty"`
	}
	for _, x := range d.Slides {
		if x.Type == slides.TypeQuiz {
			quiz = append(quiz, bySlide[x.ID]...)
		}
	}
	out := []slideResult{}
	for _, x := range d.Slides {
		var res *slides.Results
		if x.Type == slides.TypeLeaderboard {
			res = &slides.Results{SlideID: x.ID, Type: x.Type, Leaderboard: slides.Leaderboard(quiz, 50)}
		} else {
			res = slides.Aggregate(x.ID, x.Type, d.Configs[x.ID], bySlide[x.ID], true)
		}
		sr := slideResult{Slide: x, Results: res}
		if x.Type == slides.TypeQA {
			for _, q := range d.Questions {
				if q.SlideID == x.ID {
					sr.Questions = append(sr.Questions, q)
				}
			}
		}
		out = append(out, sr)
	}
	writeJSON(w, http.StatusOK, map[string]any{"session": ls, "participants": len(d.Nicknames), "slides": out})
}

func (s *Server) handleSessionExport(w http.ResponseWriter, r *http.Request) {
	ls, ok := s.loadSession(w, r, auth.PermResultsAll)
	if !ok {
		return
	}
	d, err := s.sessionData(r.Context(), ls)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load results")
		return
	}
	name := safeFilename(ls.Title) + "-" + time.UnixMilli(ls.StartedAt).UTC().Format("20060102-1504")
	var buf bytes.Buffer
	switch r.URL.Query().Get("format") {
	case "", "csv":
		summary := r.URL.Query().Get("kind") == "summary"
		if err := export.CSV(&buf, d, summary); err != nil {
			writeError(w, http.StatusInternalServerError, "export failed")
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.csv"`, name))
	case "xlsx":
		if err := export.XLSX(&buf, d); err != nil {
			writeError(w, http.StatusInternalServerError, "export failed")
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.xlsx"`, name))
	default:
		writeError(w, http.StatusBadRequest, "format must be csv or xlsx")
		return
	}
	s.audit(r, "session.export", "session", ls.ID, "success", map[string]any{"format": r.URL.Query().Get("format")})
	_, _ = w.Write(buf.Bytes())
}

// handleSessionToSlides turns the audience conversation of a session (Q&A,
// open answers, word clouds) into a new summary deck.
func (s *Server) handleSessionToSlides(w http.ResponseWriter, r *http.Request) {
	ls, ok := s.loadSession(w, r, auth.PermPresentationAll)
	if !ok {
		return
	}
	d, err := s.sessionData(r.Context(), ls)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load results")
		return
	}
	var utts []slides.Utterance
	for _, x := range d.Responses {
		var p slides.Payload
		if json.Unmarshal(x.Payload, &p) != nil {
			continue
		}
		if p.Text != "" {
			utts = append(utts, slides.Utterance{Speaker: export.Pseudonym(ls.ID, x.ParticipantID), Text: p.Text})
		}
		if len(p.Words) > 0 {
			utts = append(utts, slides.Utterance{Text: strings.Join(p.Words, ". ") + "."})
		}
	}
	for _, q := range d.Questions {
		if q.Status != "hidden" {
			t := q.Text
			if !strings.HasSuffix(t, "?") {
				t += "?"
			}
			utts = append(utts, slides.Utterance{Speaker: export.Pseudonym(ls.ID, q.ParticipantID), Text: t})
		}
	}
	deck, err := slides.FromConversation("Insights: "+ls.Title, utts)
	if err != nil {
		writeError(w, http.StatusBadRequest, "this session has no text answers or questions to summarise yet")
		return
	}
	s.saveGenerated(w, r, deck, "session")
}

// --- audience ---

var codeRe = regexp.MustCompile(`^[0-9]{6,10}$`)

func (s *Server) audienceRoom(w http.ResponseWriter, r *http.Request) (*live.Room, bool) {
	ip := s.clientIP(r)
	// Join-code enumeration guard: every miss costs a token from a small
	// per-IP budget; once it is spent, all code lookups from that IP get 429
	// until it refills. Valid codes are unaffected for well-behaved clients.
	if s.codeMissLimiter.exhausted("miss:" + ip) {
		writeError(w, http.StatusTooManyRequests, "too many wrong codes, please wait a moment")
		return nil, false
	}
	notFound := func() {
		s.codeMissLimiter.allow("miss:" + ip)
		writeErrorCode(w, http.StatusNotFound, "not_found", "no active session with that code")
	}
	code := strings.ReplaceAll(r.PathValue("code"), " ", "")
	if !codeRe.MatchString(code) {
		notFound()
		return nil, false
	}
	room, err := s.engine.RoomByCode(r.Context(), code)
	if err != nil {
		if errors.Is(err, live.ErrNotFound) || errors.Is(err, live.ErrEnded) {
			notFound()
			return nil, false
		}
		s.liveError(w, err)
		return nil, false
	}
	return room, true
}

func participantCookie(code string) string { return "plenum_p_" + code }

func participantToken(r *http.Request, code string) string {
	if b, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok && len(b) < 100 {
		return b
	}
	if c, err := r.Cookie(participantCookie(code)); err == nil && len(c.Value) < 100 {
		return c.Value
	}
	return ""
}

func (s *Server) audienceParticipant(w http.ResponseWriter, r *http.Request, room *live.Room) (*store.Participant, bool) {
	p, err := room.Participant(r.Context(), participantToken(r, room.Code))
	if err != nil {
		writeErrorCode(w, http.StatusUnauthorized, "join_required", "join the session first")
		return nil, false
	}
	return p, true
}

func (s *Server) handleJoinInfo(w http.ResponseWriter, r *http.Request) {
	if !s.joinLimiter.allow("info:" + s.clientIP(r)) {
		writeError(w, http.StatusTooManyRequests, "slow down")
		return
	}
	room, ok := s.audienceRoom(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, room.AudienceSnapshot())
}

func (s *Server) handleJoin(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	room, ok := s.audienceRoom(w, r)
	if !ok {
		return
	}
	var in struct {
		Nickname string `json:"nickname"`
	}
	if err := s.decode(w, r, &in); err != nil {
		s.badRequest(w, err)
		return
	}
	existing := participantToken(r, room.Code)
	// Re-joins with a valid token are free; new identities are rate limited
	// per IP to make scripted ballot stuffing expensive.
	if existing == "" && !s.joinLimiter.allow("join:"+ip) {
		writeError(w, http.StatusTooManyRequests, "too many joins from your network, please wait a moment")
		return
	}
	p, tok, err := room.Join(r.Context(), existing, in.Nickname)
	if err != nil {
		s.liveError(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: participantCookie(room.Code), Value: tok, Path: "/api/v1/join/" + room.Code, MaxAge: 7 * 24 * 3600,
		HttpOnly: true, Secure: s.cfg.SecureCookies(), SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]any{"token": tok, "participant_id": p.ID, "nickname": p.Nickname})
}

func (s *Server) handleAudienceStream(w http.ResponseWriter, r *http.Request) {
	if !s.streamLimiter.allow(s.clientIP(r)) {
		writeError(w, http.StatusTooManyRequests, "slow down")
		return
	}
	room, ok := s.audienceRoom(w, r)
	if !ok {
		return
	}
	s.stream(w, r, room, false, "")
}

// handleAudienceState is the polling fallback for networks that break SSE.
func (s *Server) handleAudienceState(w http.ResponseWriter, r *http.Request) {
	if !s.streamLimiter.allow(s.clientIP(r)) {
		writeError(w, http.StatusTooManyRequests, "slow down")
		return
	}
	room, ok := s.audienceRoom(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, room.AudienceSnapshot())
}

func (s *Server) handleAudienceMe(w http.ResponseWriter, r *http.Request) {
	room, ok := s.audienceRoom(w, r)
	if !ok {
		return
	}
	p, ok := s.audienceParticipant(w, r, room)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"participant_id": p.ID, "nickname": p.Nickname,
		"answers": redactUnrevealedQuiz(room, room.MyAnswers(p.ID)), "upvoted": room.VotedQuestions(r.Context(), p.ID),
	})
}

func (s *Server) handleAudienceDeck(w http.ResponseWriter, r *http.Request) {
	room, ok := s.audienceRoom(w, r)
	if !ok {
		return
	}
	if _, ok := s.audienceParticipant(w, r, room); !ok {
		return
	}
	snap := room.AudienceSnapshot()
	if !snap.Settings.SelfPaced {
		writeError(w, http.StatusForbidden, "this session is presenter-paced")
		return
	}
	deck := room.Deck()
	qs := map[string][]live.QuestionView{}
	for _, sl := range deck {
		if sl.Type == slides.TypeQA {
			qs[sl.ID] = room.SelfPacedQuestions(sl.ID)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"slides": deck, "questions": qs})
}

// redactUnrevealedQuiz removes quiz scoring (correct/points/time) from a
// participant's own answers while the quiz slide is on screen and its answer
// has not been revealed. Otherwise a throwaway identity could learn the right
// option before show_correct and pass it on.
func redactUnrevealedQuiz(room *live.Room, answers map[string]any) map[string]any {
	snap := room.AudienceSnapshot()
	if snap.Slide == nil || snap.Slide.Type != slides.TypeQuiz {
		return answers
	}
	for _, o := range snap.Slide.Config.Options {
		if o.Correct {
			return answers // revealed
		}
	}
	list, ok := answers[snap.Slide.ID].([]*slides.Payload)
	if !ok {
		return answers
	}
	out := make([]*slides.Payload, 0, len(list))
	for _, p := range list {
		cp := *p // never mutate the room's stored payload
		cp.Correct, cp.Points, cp.TimeMS = false, 0, 0
		out = append(out, &cp)
	}
	answers[snap.Slide.ID] = out
	return answers
}

func (s *Server) submitAllowed(w http.ResponseWriter, r *http.Request, pid string) bool {
	ip := s.clientIP(r)
	if !s.submitLimiter.allow("p:"+pid) || !s.submitLimiter.allow("ip:"+ip) {
		writeError(w, http.StatusTooManyRequests, "you're going too fast — try again in a moment")
		return false
	}
	return true
}

func (s *Server) handleAnswer(w http.ResponseWriter, r *http.Request) {
	room, ok := s.audienceRoom(w, r)
	if !ok {
		return
	}
	p, ok := s.audienceParticipant(w, r, room)
	if !ok || !s.submitAllowed(w, r, p.ID) {
		return
	}
	var in struct {
		SlideID string          `json:"slide_id"`
		Payload json.RawMessage `json:"payload"`
	}
	if err := s.decode(w, r, &in); err != nil {
		s.badRequest(w, err)
		return
	}
	if err := room.Submit(in.SlideID, p, in.Payload); err != nil {
		s.liveError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "answers": redactUnrevealedQuiz(room, room.MyAnswers(p.ID))[in.SlideID]})
}

func (s *Server) handleAsk(w http.ResponseWriter, r *http.Request) {
	room, ok := s.audienceRoom(w, r)
	if !ok {
		return
	}
	p, ok := s.audienceParticipant(w, r, room)
	if !ok || !s.submitAllowed(w, r, p.ID) {
		return
	}
	var in struct {
		SlideID string `json:"slide_id"`
		Text    string `json:"text"`
	}
	if err := s.decode(w, r, &in); err != nil {
		s.badRequest(w, err)
		return
	}
	q, err := room.AskQuestion(r.Context(), in.SlideID, p, in.Text)
	if err != nil {
		s.liveError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": q.ID, "status": q.Status, "text": q.Text})
}

func (s *Server) handleUpvote(w http.ResponseWriter, r *http.Request) {
	room, ok := s.audienceRoom(w, r)
	if !ok {
		return
	}
	p, ok := s.audienceParticipant(w, r, room)
	if !ok || !s.submitAllowed(w, r, p.ID) {
		return
	}
	if err := room.Upvote(r.Context(), r.PathValue("qid"), p); err != nil {
		s.liveError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleReact(w http.ResponseWriter, r *http.Request) {
	room, ok := s.audienceRoom(w, r)
	if !ok {
		return
	}
	p, ok := s.audienceParticipant(w, r, room)
	if !ok || !s.submitAllowed(w, r, p.ID) {
		return
	}
	var in struct {
		Emoji string `json:"emoji"`
	}
	if err := s.decode(w, r, &in); err != nil {
		s.badRequest(w, err)
		return
	}
	if err := room.React(in.Emoji); err != nil {
		s.liveError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleNickname(w http.ResponseWriter, r *http.Request) {
	room, ok := s.audienceRoom(w, r)
	if !ok {
		return
	}
	p, ok := s.audienceParticipant(w, r, room)
	if !ok || !s.submitAllowed(w, r, p.ID) {
		return
	}
	var in struct {
		Nickname string `json:"nickname"`
	}
	if err := s.decode(w, r, &in); err != nil {
		s.badRequest(w, err)
		return
	}
	if err := room.SetNickname(r.Context(), p, in.Nickname); err != nil {
		s.liveError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"nickname": p.Nickname})
}
