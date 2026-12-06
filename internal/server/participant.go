package server

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/rom/plenum/internal/failpoint"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/qrcode"
	"github.com/rom/plenum/internal/store"
)

const participantHeader = "X-Participant"

// Idempotency: participants may send a client-generated action key so a
// retried request (after a lost response or from the offline queue) is
// applied at most once.
const (
	idempotencyHeader = "Idempotency-Key"
	replayedHeader    = "Idempotency-Replayed"
)

var idemKeyRe = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)

// idempotencyKey returns the optional Idempotency-Key header. A present but
// malformed key is a validation error, never silently ignored.
func idempotencyKey(r *http.Request) (string, error) {
	vals := r.Header.Values(idempotencyHeader)
	if len(vals) == 0 {
		return "", nil
	}
	if len(vals) > 1 || !idemKeyRe.MatchString(vals[0]) {
		return "", &model.ValidationError{Field: idempotencyHeader, Message: "Idempotency-Key must be 16-64 characters of A-Z, a-z, 0-9, - or _"}
	}
	return vals[0], nil
}

// normalizeCode accepts "123 456", "123-456" or "math 101" as typed on a
// phone and returns the canonical code ("" when malformed); see
// model.NormalizeJoinCode.
func normalizeCode(c string) string { return model.NormalizeJoinCode(c) }

// presByCode finds the (not archived) presentation of a join code.
func (s *Server) presByCode(ctx context.Context, code string) (*model.Presentation, error) {
	code = normalizeCode(code)
	if code == "" {
		return nil, store.ErrNotFound
	}
	p, err := s.store.GetPresentationByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if p.Archived {
		return nil, store.ErrNotFound
	}
	return p, nil
}

// sessionByCode finds the live session for a join code.
//
// A session that is already loaded is found in memory: this runs on every
// participant request (answers, Q&A, reactions), and a database query
// there made the connection pool the bottleneck under load (see
// docs/LOADTEST.md).
func (s *Server) sessionByCode(ctx context.Context, code string) (*live.Session, error) {
	if sess := s.live.LoadedByCode(normalizeCode(code)); sess != nil {
		if sess.Archived() {
			return nil, store.ErrNotFound
		}
		return s.live.Get(ctx, sess.ID())
	}
	// A rehearsal or demo run (memory only; its codes never belong to a
	// real presentation).
	if sess := s.rehearsalByCode(code); sess != nil {
		return sess, nil
	}
	p, err := s.presByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	return s.live.Get(ctx, p.ID)
}

// withParticipantSource authenticates participant streams exactly like
// withParticipant, but serves them from a frame source: the local session,
// or in cluster mode a relay of the session that runs on another node.
func (s *Server) withParticipantSource(h func(http.ResponseWriter, *http.Request, live.FrameSource)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := s.clientIP(r)
		if s.d().lim.codeMiss.Exhausted(ip) {
			w.Header().Set("Retry-After", "30")
			writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many wrong codes, please wait a moment")
			return
		}
		miss := func(err error) {
			if errors.Is(err, store.ErrNotFound) || errors.Is(err, live.ErrNotFound) {
				s.d().lim.codeMiss.Allow(ip)
			}
			s.fail(w, r, err)
		}
		if sess := s.rehearsalByCode(r.PathValue("code")); sess != nil {
			if _, ok := s.participantID(r, sess.ID(), true); !ok {
				writeErr(w, http.StatusUnauthorized, "rejoin", "please join again")
				return
			}
			h(w, r, sess)
			return
		}
		p, err := s.presByCode(r.Context(), r.PathValue("code"))
		if errors.Is(err, store.ErrNotFound) {
			tok := r.Header.Get(participantHeader)
			if tok == "" {
				tok = r.URL.Query().Get("t")
			}
			p, err = s.heldPres(r.Context(), r.PathValue("code"), tok)
		}
		if err != nil {
			miss(err)
			return
		}
		src, err := s.live.Source(r.Context(), p.ID)
		if err != nil {
			miss(err)
			return
		}
		pres := *p
		if sess, ok := src.(*live.Session); ok {
			pres = sess.Presentation()
		}
		pid, ok := s.participantID(r, p.ID, true)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "rejoin", "please join again")
			return
		}
		if _, ok := s.ssoGate(w, r, pres, pid, true); !ok {
			return
		}
		h(w, r, src)
	}
}

// audienceSession resolves a join code for anonymous callers. Every unknown
// code costs one token from a per-IP miss budget; once that budget is spent,
// every code lookup from the IP gets 429 (hits and misses alike) until it
// refills, so the code space cannot be swept and 404-vs-401 answers stop
// being an oracle. Well-behaved participants never notice.
func (s *Server) audienceSession(w http.ResponseWriter, r *http.Request, code string) (*live.Session, bool) {
	return s.audienceSessionTok(w, r, code, "")
}

// audienceSessionTok is audienceSession for callers holding a participant
// token: a code the presentation gave up recently (see joincode.go) still
// finds its session when the token belongs to it.
func (s *Server) audienceSessionTok(w http.ResponseWriter, r *http.Request, code, tok string) (*live.Session, bool) {
	ip := s.clientIP(r)
	if s.d().lim.codeMiss.Exhausted(ip) {
		w.Header().Set("Retry-After", "30")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many wrong codes, please wait a moment")
		return nil, false
	}
	sess, err := s.sessionByCode(r.Context(), code)
	if (errors.Is(err, store.ErrNotFound) || errors.Is(err, live.ErrNotFound)) && tok != "" {
		if held, herr := s.heldSession(r.Context(), code, tok); !errors.Is(herr, live.ErrNotFound) {
			sess, err = held, herr
		}
	}
	if err != nil {
		if errors.Is(err, store.ErrNotFound) || errors.Is(err, live.ErrNotFound) {
			s.d().lim.codeMiss.Allow(ip)
		}
		s.fail(w, r, err)
		return nil, false
	}
	return sess, true
}

// participantID verifies the participant token (header, or query parameter
// for EventSource which cannot set headers).
func (s *Server) participantID(r *http.Request, presID string, allowQuery bool) (string, bool) {
	tok := r.Header.Get(participantHeader)
	if tok == "" && allowQuery {
		tok = r.URL.Query().Get("t")
	}
	if tok == "" {
		return "", false
	}
	return s.verifyParticipant(tok, presID)
}

// verifyParticipant checks a participant token: an ordinary one, or one
// issued to an LTI learner (see lti_launch.go).
func (s *Server) verifyParticipant(tok, presID string) (string, bool) {
	payload, err := s.partSigner.Verify(tok)
	if err != nil {
		return s.verifyLTIParticipant(tok, presID)
	}
	pres, pid, ok := strings.Cut(payload, ":")
	if !ok || pres != presID || !model.ValidID(pid) {
		return "", false
	}
	return pid, true
}

type joinResponse struct {
	Token       string              `json:"token"`
	Participant string              `json:"participant"`
	Code        string              `json:"code"`
	Title       string              `json:"title"`
	Settings    live.PublicSettings `json:"settings"`
	Mine        *live.MyAnswers     `json:"mine"`
	// Rehearsal is set when the code belongs to a rehearsal or demo run:
	// the phone says that answers are not kept.
	Rehearsal live.Mode `json:"rehearsal,omitempty"`
	// Schedule is the current or next scheduled start: before it the
	// phone shows a countdown (answers open only when it starts).
	Schedule *participantSchedule `json:"schedule,omitempty"`
}

func (s *Server) handleJoin(w http.ResponseWriter, r *http.Request) {
	if s.d().lim.join != nil && !s.d().lim.join.Allow(s.clientIP(r)) {
		w.Header().Set("Retry-After", "5")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many people joining from your network, retrying…")
		return
	}
	var in struct {
		Code  string `json:"code"`
		Token string `json:"token"`
	}
	if err := decode(w, r, 4096, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	sess, ok := s.audienceSessionTok(w, r, in.Code, in.Token)
	if !ok {
		return
	}
	pid := ""
	if in.Token != "" {
		pid, _ = s.verifyParticipant(in.Token, sess.ID())
	}
	// QR-only presentations: typing the code is not enough.
	if !s.codeAdmits(r, sess.Presentation(), pid) {
		s.codeRefused(w, r)
		return
	}
	// LTI learners keep their LMS-derived token (and must have one when
	// the presentation says participant_access "lti").
	_, fromLTI := s.verifyLTIParticipant(in.Token, sess.ID())
	if sess.Presentation().Settings.AccessLTIRequired() {
		if !s.ltiGate(w, in.Token, sess.ID(), "") {
			return
		}
	} else {
		// Exam mode (participant_access "sso"): the signed sign-in cookie
		// is required and its pseudonym is the participant id.
		pid, ok = s.ssoGate(w, r, sess.Presentation(), pid, false)
		if !ok {
			return
		}
	}
	pid, err := sess.Join(pid, model.NewID())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	mine, err := sess.Mine(pid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p := sess.Presentation()
	signer := s.partSigner
	if fromLTI {
		signer = s.ltiPart
	}
	writeJSON(w, http.StatusOK, joinResponse{
		Token: signer.Sign(p.ID + ":" + pid), Participant: pid, Code: p.Code, Title: p.Title,
		Settings: live.PublicSettingsOf(p.Settings), Mine: mine, Rehearsal: sess.Rehearsal(), Schedule: s.scheduleInfo(r, sess),
	})
}

// withParticipant resolves code + token for participant actions.
func (s *Server) withParticipant(h func(http.ResponseWriter, *http.Request, *live.Session, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get(participantHeader)
		if tok == "" && r.Method == http.MethodGet {
			tok = r.URL.Query().Get("t")
		}
		sess, ok := s.audienceSessionTok(w, r, r.PathValue("code"), tok)
		if !ok {
			return
		}
		pid, ok := s.participantID(r, sess.ID(), r.Method == http.MethodGet)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "rejoin", "please join again")
			return
		}
		if _, ok := s.ssoGate(w, r, sess.Presentation(), pid, true); !ok {
			return
		}
		h(w, r, sess, pid)
	}
}

func (s *Server) handleRespond(w http.ResponseWriter, r *http.Request, sess *live.Session, pid string) {
	if s.d().lim.respond != nil && !s.d().lim.respond.Allow(pid) {
		w.Header().Set("Retry-After", "2")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "slow down a little")
		return
	}
	key, err := idempotencyKey(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var in struct {
		SlideID string       `json:"slide_id"`
		Answer  model.Answer `json:"answer"`
	}
	if err := decode(w, r, s.cfg().Server.MaxBodyBytes, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	rc, replayed, c, err := sess.RespondDurable(pid, key, in.SlideID, in.Answer)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if replayed {
		w.Header().Set(replayedHeader, "true")
	}
	s.writeReceipt(w, r, rc, c)
}

// handleCountdown starts (once) the participant's own countdown on a
// self-paced slide and returns its server-side deadline. Calling it again
// returns the same deadline; the body carries only the slide id (unknown
// fields such as a client start time are refused). The start is stored
// so that a restart or another cluster node keeps the deadline; in durable
// mode the answer waits for that write, at most live.commit_timeout. The
// countdown runs either way: a write that did not finish in time or failed
// is sent again on the next open or answer.
func (s *Server) handleCountdown(w http.ResponseWriter, r *http.Request, sess *live.Session, pid string) {
	if lim := s.d().lim.respond; lim != nil && !lim.Allow(pid) {
		w.Header().Set("Retry-After", "2")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "slow down a little")
		return
	}
	var in struct {
		SlideID string `json:"slide_id"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	v, c, err := sess.OpenCountdownDurable(pid, in.SlideID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if c != nil {
		wait := s.cfg().Live.CommitTimeout
		if wait <= 0 {
			wait = live.DefaultCommitTimeout
		}
		_, _ = c.Wait(r.Context(), wait)
	}
	writeJSON(w, http.StatusOK, v)
}

// handleAhead returns the participant's read-ahead window in a self-paced
// session (see live/ahead.go): the questions they have reached, the one
// they are on (at) and the next few along every branch. The body carries
// only the slide id the phone is on.
func (s *Server) handleAhead(w http.ResponseWriter, r *http.Request, sess *live.Session, pid string) {
	if lim := s.d().lim.respond; lim != nil && !lim.Allow(pid) {
		w.Header().Set("Retry-After", "2")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "slow down a little")
		return
	}
	var in struct {
		At string `json:"at"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	v, err := sess.Ahead(pid, in.At)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// writeReceipt answers an accepted answer. In durable mode (c != nil) it
// waits for the answer's commit, at most live.commit_timeout: 200 with
// "saved": true once committed; 202 ("accepted, not saved yet") when the
// time ran out, so the phone keeps the answer and asks again with the same
// key; 503 when the write failed, so the phone retries (the retry writes
// the answer again). In fast mode it answers 200 at once, never "saved".
func (s *Server) writeReceipt(w http.ResponseWriter, r *http.Request, rc *live.Receipt, c *live.Commit) {
	const receipts = "plenum_answer_receipts_total"
	const receiptsHelp = "Answer receipts by state: saved (committed), accepted (durable mode, not committed within commit_timeout), failed (write failed), sent (fast mode)."
	if c == nil {
		s.metrics.Add(receipts, receiptsHelp, 1, "state", "sent")
		writeJSON(w, http.StatusOK, rc)
		return
	}
	wait := s.cfg().Live.CommitTimeout
	if wait <= 0 {
		wait = live.DefaultCommitTimeout
	}
	start := time.Now()
	done, err := c.Wait(r.Context(), wait)
	s.metrics.Observe("plenum_answer_commit_wait_seconds", "How long answer requests waited for their database commit (durable mode).", time.Since(start).Seconds())
	failpoint.Hit(failpoint.ReceiptBeforeWrite)
	switch {
	case done && err == nil:
		s.metrics.Add(receipts, receiptsHelp, 1, "state", "saved")
		rc.Saved = true
		writeJSON(w, http.StatusOK, rc)
	case done:
		s.metrics.Add(receipts, receiptsHelp, 1, "state", "failed")
		w.Header().Set("Retry-After", "1")
		writeErr(w, http.StatusServiceUnavailable, "not_saved", "your answer could not be saved yet, retrying")
	default:
		s.metrics.Add(receipts, receiptsHelp, 1, "state", "accepted")
		writeJSON(w, http.StatusAccepted, rc)
	}
}

func (s *Server) handleMine(w http.ResponseWriter, r *http.Request, sess *live.Session, pid string) {
	m, err := sess.Mine(pid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request, sess *live.Session, pid string) {
	writeJSON(w, http.StatusOK, sess.ParticipantSnapshot())
}

func (s *Server) handleNickname(w http.ResponseWriter, r *http.Request, sess *live.Session, pid string) {
	if s.d().lim.qa != nil && !s.d().lim.qa.Allow("nick:"+pid) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "slow down a little")
		return
	}
	var in struct {
		Nickname string `json:"nickname"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	name, err := sess.SetNickname(pid, in.Nickname)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"nickname": name})
}

// handleAvatar sets the participant's avatar ("Ask for an avatar"): a
// library avatar id, or empty for the default one.
func (s *Server) handleAvatar(w http.ResponseWriter, r *http.Request, sess *live.Session, pid string) {
	if s.d().lim.qa != nil && !s.d().lim.qa.Allow("nick:"+pid) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "slow down a little")
		return
	}
	var in struct {
		Avatar string `json:"avatar"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	av, err := sess.SetAvatar(pid, in.Avatar)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"avatar": av})
}

func (s *Server) handleAsk(w http.ResponseWriter, r *http.Request, sess *live.Session, pid string) {
	if s.d().lim.qa != nil && !s.d().lim.qa.Allow(pid) {
		w.Header().Set("Retry-After", "10")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "you are asking very quickly — wait a moment")
		return
	}
	key, err := idempotencyKey(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var in struct {
		Text      string `json:"text"`
		Anonymous bool   `json:"anonymous"`
	}
	if err := decode(w, r, 8192, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	q, replayed, err := sess.AskKeyed(pid, key, in.Text, in.Anonymous)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if replayed {
		w.Header().Set(replayedHeader, "true")
	}
	writeJSON(w, http.StatusCreated, q)
}

func (s *Server) handleUpvote(w http.ResponseWriter, r *http.Request, sess *live.Session, pid string) {
	if s.d().lim.upvote != nil && !s.d().lim.upvote.Allow(pid) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "slow down a little")
		return
	}
	var in struct {
		On bool `json:"on"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	n, err := sess.Upvote(pid, r.PathValue("qid"), in.On)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"votes": n, "on": in.On})
}

func (s *Server) handleReact(w http.ResponseWriter, r *http.Request, sess *live.Session, pid string) {
	if s.d().lim.react != nil && !s.d().lim.react.Allow(pid) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "slow down a little")
		return
	}
	var in struct {
		Kind string `json:"kind"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := sess.React(pid, in.Kind); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// stream serves Server-Sent Events from a subscriber until the client
// disconnects. Every frame is a complete snapshot, so a reconnecting client
// is immediately up to date.
//
// When the source closes the subscriber, the client is told "bye" (session
// ended) unless the session moves to another node (cluster mode), in which
// case the response just ends and the client reconnects.
func (s *Server) stream(w http.ResponseWriter, r *http.Request, sess live.FrameSource, a live.Audience) {
	if s.streams.Add(1) > int64(s.cfg().Server.MaxStreams) {
		s.streams.Add(-1)
		w.Header().Set("Retry-After", "5")
		writeErr(w, http.StatusServiceUnavailable, "busy", "server busy, retrying")
		return
	}
	defer s.streams.Add(-1)
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	sub := sess.Subscribe(a)
	defer sess.Unsubscribe(sub)
	if _, err := w.Write([]byte("retry: 1500\n\n")); err != nil {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case frame, ok := <-sub.C:
			if !ok {
				if sub.Reason() == live.CloseEnded {
					_, _ = w.Write([]byte("event: bye\ndata: {}\n\n"))
					_ = rc.Flush()
				}
				return
			}
			_ = rc.SetWriteDeadline(time.Now().Add(30 * time.Second))
			if _, err := w.Write([]byte("data: ")); err != nil {
				return
			}
			if _, err := w.Write(frame); err != nil {
				return
			}
			if _, err := w.Write([]byte("\n\n")); err != nil {
				return
			}
			if err := rc.Flush(); err != nil {
				return
			}
			_ = rc.SetWriteDeadline(time.Time{})
		}
	}
}

func (s *Server) handleParticipantStream(w http.ResponseWriter, r *http.Request, src live.FrameSource) {
	s.stream(w, r, src, live.AudienceParticipant)
}

// handleQR renders the join QR code for a presentation code.
func (s *Server) handleQR(w http.ResponseWriter, r *http.Request) {
	if raw, ok := strings.CutSuffix(r.PathValue("code"), ".png"); ok {
		s.handleQRPNG(w, r, raw)
		return
	}
	code := normalizeCode(strings.TrimSuffix(r.PathValue("code"), ".svg"))
	if code == "" {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	svg, err := qrcode.SVG(strings.TrimRight(s.cfg().Server.PublicURL, "/")+"/j/"+code, "", "")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	_, _ = w.Write(svg)
}
