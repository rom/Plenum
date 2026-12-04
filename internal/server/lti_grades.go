package server

// Grade passback (LTI Assignment and Grade Services) and course rosters
// (Names and Role Provisioning Services).
//
// Grades are queued per learner and link (lti_learners: status pending,
// next_at) when the presenter ends the session or presses "Send grades to
// LMS", and a background worker sends them: it obtains an access token
// with a signed client assertion, finds or creates the link's line item
// and posts the score. Failures are retried with exponential backoff up
// to lti.grade_max_attempts; permanent errors (4xx other than 401/429)
// fail at once, and the presenter can queue failed grades again.
//
// Delivery survives restarts and crashes: the queue is the database. The
// worker runs once at start and then every few seconds. Before sending, a
// node claims the row (a compare-and-swap that moves next_at to the
// claim's expiry and counts the attempt), so in cluster mode only one node
// sends a grade, and a grade whose sender died is due again when the
// claim expires (ltiClaimFor), with that attempt counted towards the
// limit. A node that shuts down gives its claims back at once. The outcome
// is recorded only while the claim holds, so a grade queued again during
// a send (a newer score) is never marked sent with the old one.
//
// Repeating a send is harmless: an AGS score publication replaces the
// learner's result on the line item, it does not add to it (AGS 2.0,
// score publish service), so a score posted twice (sent just before a
// crash, then again after it) leaves the same grade. Each attempt carries
// its own timestamp: platforms ignore or refuse a score older than the
// result they hold (409 or 400), and some compare with the time they
// stored it, so an old timestamp on a retry could be refused.
//
// Scores measure correctness without the speed bonus (live.Gradebook).
// Learners with graded free-text answers that are not graded yet are sent
// with gradingProgress "PendingManual" and the score so far; sending again
// after grading replaces it with the final score.

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"slices"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/failpoint"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/lti"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// ltiGradeInterval is how often the worker sends due grades (a variable
// for tests).
var ltiGradeInterval = 5 * time.Second

const (
	ltiGradeBatch = 50
	// ltiSendTimeout bounds one attempt (token, line item, score: each
	// request has its own 15 s limit). It is well below ltiClaimFor, so a
	// claim does not expire while its sender is still at work.
	ltiSendTimeout = 75 * time.Second
	ltiClaimFor    = 2 * time.Minute
	ltiBackoffBase = 15 * time.Second
	ltiBackoffMax  = time.Hour
	ltiLineItemTag = "plenum"
)

var errNoQuiz = errors.New("no quiz questions")

// ltiQueueGrades computes the gradebook of a presentation and queues a
// grade for every learner with answers on the given links (all gradable
// links when linkID is ""). It returns the number queued.
func (s *Server) ltiQueueGrades(ctx context.Context, pres *model.Presentation, sess *live.Session, linkID string, onlyGradable bool) (int, error) {
	links, err := s.store.ListLTILinks(ctx, pres.ID)
	if err != nil {
		return 0, err
	}
	want := map[string]bool{}
	for _, l := range links {
		if (linkID == "" || l.ID == linkID) && (!onlyGradable || l.Gradable) && ltiCanGrade(&l) {
			want[l.ID] = true
		}
	}
	if len(want) == 0 {
		return 0, nil
	}
	gb := sess.Gradebook()
	if gb.Max <= 0 {
		return 0, errNoQuiz
	}
	learners, err := s.store.ListLTILearners(ctx, pres.ID)
	if err != nil {
		return 0, err
	}
	now := s.now().UnixMilli()
	n := 0
	for _, le := range learners {
		e, ok := gb.Entries[le.ParticipantID]
		if !want[le.LinkID] || !ok || e.Answered == 0 {
			continue
		}
		g := store.LTIGrade{ScoreGiven: e.Score, ScoreMaximum: gb.Max, ActivityProgress: lti.ActivityCompleted,
			GradingProgress: lti.GradingFullyGraded, QueuedAt: now}
		if e.PendingManual > 0 {
			g.ActivityProgress, g.GradingProgress = lti.ActivitySubmitted, lti.GradingPendingMan
		}
		if err := s.store.SetLTIGrade(ctx, le.LinkID, le.ParticipantID, store.LTIGradePending, now, g); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// ltiCanGrade reports whether the platform granted score publication
// (and either gave a line item or lets the tool manage line items).
func ltiCanGrade(l *store.LTILink) bool {
	can := func(sc string) bool { return slices.Contains(l.AGSScopes, sc) }
	return can(lti.ScopeScore) && (l.LineItemURL != "" || (l.LineItemsURL != "" && can(lti.ScopeLineItem)))
}

// ltiAutoGrades queues grades when a session ends (gradable links only).
// r is nil when the scheduler closes an occurrence.
func (s *Server) ltiAutoGrades(ctx context.Context, r *http.Request, pres *model.Presentation, sess *live.Session, trigger string) {
	if s.d().lti == nil {
		return
	}
	n, err := s.ltiQueueGrades(ctx, pres, sess, "", true)
	if err != nil && !errors.Is(err, errNoQuiz) {
		s.log.Error("lti: queueing grades failed", "presentation", pres.ID, "err", err)
		return
	}
	if n > 0 {
		s.audit(ctx, r, "", "lti.grades_queue", "presentation", pres.ID, "success", map[string]any{"learners": n, "trigger": trigger})
	}
}

// ---- presenter API ----

type ltiLinkView struct {
	ID           string `json:"id"`
	Platform     string `json:"platform"`
	Title        string `json:"title"`
	ContextTitle string `json:"context_title"`
	Gradable     bool   `json:"gradable"`
	CanGrade     bool   `json:"can_grade"`
	LineItem     bool   `json:"line_item"`
	Roster       bool   `json:"roster"`
}

type ltiLearnerView struct {
	LinkID        string         `json:"link_id"`
	Participant   string         `json:"participant"`
	Nickname      string         `json:"nickname"`
	Name          string         `json:"name,omitempty"`
	Email         string         `json:"email,omitempty"`
	Status        string         `json:"status"`
	Grade         store.LTIGrade `json:"grade"`
	Answered      int            `json:"answered"`
	PendingManual int            `json:"pending_manual"`
	Score         float64        `json:"score"`
	LastLaunch    int64          `json:"last_launch"`
	NextAt        int64          `json:"next_at,omitempty"`
}

type ltiStatus struct {
	Enabled   bool             `json:"enabled"`
	Links     []ltiLinkView    `json:"links"`
	Learners  []ltiLearnerView `json:"learners"`
	Max       float64          `json:"max"`
	Questions int              `json:"questions"`
	Counts    map[string]int   `json:"counts"`
	// MaxAttempts is lti.grade_max_attempts (for "attempt 2 of 8").
	MaxAttempts int `json:"max_attempts"`
}

// handleLTIStatus shows the LMS links of a presentation and the grade
// passback state per learner (sent, failed, pending, not sent).
func (s *Server) handleLTIStatus(w http.ResponseWriter, r *http.Request) {
	pres, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok {
		return
	}
	if s.d().lti == nil {
		writeJSON(w, http.StatusOK, ltiStatus{Links: []ltiLinkView{}, Learners: []ltiLearnerView{}, Counts: map[string]int{}})
		return
	}
	st, err := s.ltiStatusOf(r.Context(), pres)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) ltiStatusOf(ctx context.Context, pres *model.Presentation) (*ltiStatus, error) {
	st := &ltiStatus{Enabled: true, Links: []ltiLinkView{}, Learners: []ltiLearnerView{}, Counts: map[string]int{},
		MaxAttempts: s.cfg().LTI.GradeMaxAttempts}
	links, err := s.store.ListLTILinks(ctx, pres.ID)
	if err != nil {
		return nil, err
	}
	platforms := map[string]*store.LTIPlatform{}
	for _, l := range links {
		p, ok := platforms[l.PlatformID]
		if !ok {
			if p, err = s.store.GetLTIPlatform(ctx, l.PlatformID); err != nil {
				continue
			}
			platforms[l.PlatformID] = p
		}
		st.Links = append(st.Links, ltiLinkView{ID: l.ID, Platform: p.Name, Title: l.Title, ContextTitle: l.ContextTitle,
			Gradable: l.Gradable, CanGrade: ltiCanGrade(&l), LineItem: l.LineItemURL != "", Roster: p.NRPS && l.NRPSURL != ""})
	}
	if len(links) == 0 {
		return st, nil
	}
	sess, err := s.live.Get(ctx, pres.ID)
	if err != nil {
		return nil, err
	}
	gb := sess.Gradebook()
	st.Max, st.Questions = gb.Max, gb.Questions
	learners, err := s.store.ListLTILearners(ctx, pres.ID)
	if err != nil {
		return nil, err
	}
	names := sess.Nicknames()
	for _, le := range learners {
		e := gb.Entries[le.ParticipantID]
		status := le.Status
		if status == store.LTIGradeNone {
			status = "not_sent"
			if e.Answered == 0 {
				status = "no_answers"
			}
		}
		st.Counts[status]++
		nick, ok := names[le.ParticipantID]
		if !ok {
			nick = live.FunName(le.ParticipantID)
		}
		st.Learners = append(st.Learners, ltiLearnerView{LinkID: le.LinkID, Participant: le.ParticipantID, Nickname: nick,
			Name: le.Name, Email: le.Email, Status: status, Grade: le.Grade, Answered: e.Answered, PendingManual: e.PendingManual,
			Score: e.Score, LastLaunch: le.LastLaunch, NextAt: le.NextAt})
	}
	return st, nil
}

// handleLTISendGrades queues grades now ("Send grades to LMS"). With a
// link id only that link; with "gradable" it is marked for automatic
// passback at the end of later sessions too.
func (s *Server) handleLTISendGrades(w http.ResponseWriter, r *http.Request) {
	pres, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok || !s.ltiEnabled(w) {
		return
	}
	var in struct {
		LinkID   string `json:"link_id"`
		Gradable bool   `json:"gradable"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.LinkID != "" && in.Gradable {
		l, err := s.store.GetLTILink(r.Context(), in.LinkID)
		if err != nil || l.PresentationID != pres.ID {
			writeErr(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		if !l.Gradable {
			l.Gradable = true
			if err := s.store.PutLTILink(r.Context(), l); err != nil {
				s.fail(w, r, err)
				return
			}
		}
	}
	sess, err := s.live.Get(r.Context(), pres.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	n, err := s.ltiQueueGrades(r.Context(), pres, sess, in.LinkID, false)
	if errors.Is(err, errNoQuiz) {
		writeErr(w, http.StatusConflict, "no_quiz", "this presentation has no quiz questions to grade")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "lti.grades_queue", "presentation", pres.ID, "success",
		map[string]any{"learners": n, "trigger": "manual", "link": textutil.Line(in.LinkID, 64)})
	st, err := s.ltiStatusOf(r.Context(), pres)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, st)
}

// handleLTIRetryGrades queues the failed grades of a presentation again
// ("Retry failed"), with the scores they had: unlike "Send grades to LMS"
// it needs no live session and does not recompute anything. With a link
// id only that link.
func (s *Server) handleLTIRetryGrades(w http.ResponseWriter, r *http.Request) {
	pres, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok || !s.ltiEnabled(w) {
		return
	}
	var in struct {
		LinkID string `json:"link_id"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	n, err := s.store.RetryLTIGrades(r.Context(), pres.ID, in.LinkID, s.now().UnixMilli())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "lti.grades_retry", "presentation", pres.ID, "success",
		map[string]any{"learners": n, "link": textutil.Line(in.LinkID, 64)})
	st, err := s.ltiStatusOf(r.Context(), pres)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, st)
}

// ---- worker ----

// runLTIGrades sends queued grades until ctx ends: at once (grades left
// pending by the previous run of this node or the cluster) and then every
// ltiGradeInterval.
func (s *Server) runLTIGrades(ctx context.Context) {
	t := time.NewTicker(ltiGradeInterval)
	defer t.Stop()
	s.ltiGradeTick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.ltiGradeTick(ctx)
		}
	}
}

// ltiBackoff is the delay before attempt n+1 (n ≥ 1), with ±20 % jitter.
func ltiBackoff(n int) time.Duration {
	d := ltiBackoffBase << min(n-1, 12)
	if d > ltiBackoffMax || d <= 0 {
		d = ltiBackoffMax
	}
	j := time.Duration(float64(d) * (0.8 + 0.4*rand.Float64())) // #nosec G404 -- jitter, not security
	return j
}

// errLTISuperseded: the grade was queued again (or its claim taken over)
// while this attempt was under way; the newer state stands.
var errLTISuperseded = errors.New("lti: grade changed while sending")

// ltiGradeReason classifies a send error for the grades view.
func ltiGradeReason(err error) string {
	var se *lti.ServiceError
	switch {
	case errors.As(err, &se) && se.Status == http.StatusConflict:
		return store.LTIReasonNewer
	case errors.As(err, &se) && !se.Retry():
		return store.LTIReasonRejected
	case errors.As(err, &se):
		return store.LTIReasonUnavailable
	case errors.Is(err, errLTIPermanent):
		return store.LTIReasonLink
	}
	return store.LTIReasonUnavailable
}

// ltiGradeTick sends the grades that are due and returns how many it
// sent and how many failed for good.
func (s *Server) ltiGradeTick(ctx context.Context) (sent, failed int) {
	if s.d().lti == nil {
		return 0, 0
	}
	due, err := s.store.DueLTIGrades(ctx, s.now().UnixMilli(), ltiGradeBatch)
	if err != nil {
		s.log.Error("lti: reading due grades failed", "err", err)
		return 0, 0
	}
	type tally struct{ sent, failed int }
	perPres := map[string]*tally{}
	links := map[string]*store.LTILink{}
	platforms := map[string]*store.LTIPlatform{}
	maxAttempts := s.cfg().LTI.GradeMaxAttempts
	for _, le := range due {
		if ctx.Err() != nil {
			break
		}
		claimed := le.Grade
		claimed.Attempts++
		until := s.now().Add(ltiClaimFor).UnixMilli()
		ok, err := s.store.ClaimLTIGrade(ctx, &le, until, claimed)
		if err != nil {
			s.log.Error("lti: claiming a grade failed", "err", err)
			continue
		}
		if !ok {
			continue // another node has it, or it changed since it was read
		}
		g := claimed
		var status string
		var next int64
		if le.Grade.Attempts >= maxAttempts {
			// Earlier attempts were cut short (the node sending it
			// stopped) until the limit: give up rather than loop.
			err = errors.New("lti: sending was interrupted too often")
			g.Attempts, g.LastError, g.Reason, status = le.Grade.Attempts, err.Error(), store.LTIReasonInterrupted, store.LTIGradeFailed
		} else {
			sctx, cancel := context.WithTimeout(ctx, ltiSendTimeout)
			err = s.ltiSendGrade(sctx, &le, until, claimed, links, platforms)
			cancel()
			switch {
			case err == nil:
				failpoint.Hit(failpoint.LTIAfterScore)
				g.LastError, g.Reason, g.SentAt, status = "", "", s.now().UnixMilli(), store.LTIGradeSent
			case errors.Is(err, errLTISuperseded):
				continue
			case ctx.Err() != nil:
				// Shutting down: give the attempt back and make the
				// grade due at once for the next start or another node.
				g.Attempts, status, next = le.Grade.Attempts, store.LTIGradePending, s.now().UnixMilli()
			case ltiRetryable(err) && g.Attempts < maxAttempts:
				g.LastError, g.Reason = textutil.Line(err.Error(), 300), ltiGradeReason(err)
				status, next = store.LTIGradePending, s.now().Add(ltiBackoff(g.Attempts)).UnixMilli()
			default:
				g.LastError, g.Reason, status = textutil.Line(err.Error(), 300), ltiGradeReason(err), store.LTIGradeFailed
			}
		}
		// Recorded even while shutting down: the attempt is over.
		finishCtx, release := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		done, ferr := s.store.FinishLTIGrade(finishCtx, le.LinkID, le.ParticipantID, until, claimed, status, next, g)
		release()
		if ferr != nil {
			s.log.Error("lti: recording a grade outcome failed", "err", ferr)
		} else if !done {
			s.log.Debug("lti: grade changed while sending; the newer state stands", "link", le.LinkID)
		}
		tl := perPres[le.PresentationID]
		if tl == nil {
			tl = &tally{}
			perPres[le.PresentationID] = tl
		}
		switch status {
		case store.LTIGradeSent:
			tl.sent++
			sent++
		case store.LTIGradeFailed:
			tl.failed++
			failed++
		}
	}
	for pres, tl := range perPres {
		if tl.sent+tl.failed > 0 {
			outcome := "success"
			if tl.failed > 0 {
				outcome = "partial"
			}
			s.audit(ctx, nil, "lti", "lti.grades_send", "presentation", pres, outcome, map[string]any{"sent": tl.sent, "failed": tl.failed})
		}
	}
	return sent, failed
}

// errLTIPermanent marks grade errors that retrying cannot fix.
var errLTIPermanent = errors.New("lti: cannot send grades for this link")

// ltiSendGrade sends one claimed grade (until and claimed identify the
// claim).
func (s *Server) ltiSendGrade(ctx context.Context, le *store.LTILearner, until int64, claimed store.LTIGrade, links map[string]*store.LTILink, platforms map[string]*store.LTIPlatform) error {
	link, ok := links[le.LinkID]
	if !ok {
		var err error
		if link, err = s.store.GetLTILink(ctx, le.LinkID); err != nil {
			return errors.Join(errLTIPermanent, err)
		}
		links[le.LinkID] = link
	}
	p, ok := platforms[link.PlatformID]
	if !ok {
		var err error
		if p, err = s.store.GetLTIPlatform(ctx, link.PlatformID); err != nil {
			return errors.Join(errLTIPermanent, err)
		}
		platforms[link.PlatformID] = p
	}
	if !p.Enabled || p.TokenURL == "" || !ltiCanGrade(link) {
		return errLTIPermanent
	}
	sp := lti.ServicePlatform{ID: p.ID, ClientID: p.ClientID, TokenURL: p.TokenURL, Audience: p.TokenAudience}
	if link.LineItemURL == "" {
		title := link.Title
		if title == "" {
			title = "Plenum"
		}
		li, err := s.d().lti.services.FindOrCreateLineItem(ctx, sp, link.LineItemsURL, lti.LineItem{Label: title,
			ScoreMaximum: le.Grade.ScoreMaximum, ResourceID: link.PresentationID, ResourceLinkID: link.ResourceLinkID, Tag: ltiLineItemTag})
		if err != nil {
			return ltiPermanent(err)
		}
		link.LineItemURL = li.ID
		if err := s.store.PutLTILink(ctx, link); err != nil {
			return err
		}
	}
	failpoint.Hit(failpoint.LTIBeforeScore)
	// Still ours? A grade queued again meanwhile is sent by its own
	// attempt, with a later timestamp; posting this older score now
	// could land after it.
	cur, err := s.store.GetLTILearner(ctx, le.LinkID, le.ParticipantID)
	if err != nil {
		return err
	}
	if cur.Status != store.LTIGradePending || cur.NextAt != until || cur.Grade != claimed {
		return errLTISuperseded
	}
	given, max := le.Grade.ScoreGiven, le.Grade.ScoreMaximum
	return ltiPermanent(s.d().lti.services.PostScore(ctx, sp, link.LineItemURL, lti.Score{UserID: le.UserSub, ScoreGiven: &given,
		ScoreMaximum: &max, ActivityProgress: le.Grade.ActivityProgress, GradingProgress: le.Grade.GradingProgress}))
}

// ltiRetryable reports whether a later attempt may succeed: not for
// errLTIPermanent (a disabled registration or a link without grade
// access is not fixed by waiting), otherwise as lti.Retryable says.
func ltiRetryable(err error) bool {
	return !errors.Is(err, errLTIPermanent) && lti.Retryable(err)
}

// ltiPermanent keeps a service error retryable only when it is.
func ltiPermanent(err error) error {
	if err == nil || lti.Retryable(err) {
		return err
	}
	return errors.Join(errLTIPermanent, err)
}

// ---- roster (NRPS) ----

type ltiRosterEntry struct {
	Name         string `json:"name,omitempty"`
	Email        string `json:"email,omitempty"`
	Learner      bool   `json:"learner"`
	Status       string `json:"status,omitempty"`
	Participated bool   `json:"participated"`
}

// handleLTIRoster reads a course roster with NRPS and shows who has not
// taken part. Only for registrations with the roster option on; names are
// shown, never stored.
func (s *Server) handleLTIRoster(w http.ResponseWriter, r *http.Request) {
	pres, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok || !s.ltiEnabled(w) {
		return
	}
	link, err := s.store.GetLTILink(r.Context(), r.URL.Query().Get("link"))
	if err != nil || link.PresentationID != pres.ID {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	p, err := s.store.GetLTIPlatform(r.Context(), link.PlatformID)
	if err != nil || !p.Enabled || !p.NRPS || link.NRPSURL == "" || p.TokenURL == "" {
		writeErr(w, http.StatusForbidden, "roster_disabled", "course rosters are not enabled for this LMS")
		return
	}
	members, err := s.d().lti.services.Members(r.Context(), lti.ServicePlatform{ID: p.ID, ClientID: p.ClientID, TokenURL: p.TokenURL,
		Audience: p.TokenAudience}, link.NRPSURL)
	if err != nil {
		s.log.Warn("lti: roster failed", "err", err)
		writeErr(w, http.StatusBadGateway, "lms_unavailable", "the learning platform did not answer")
		return
	}
	learners, err := s.store.ListLTILearners(r.Context(), pres.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	launched := map[string]bool{}
	for _, le := range learners {
		if le.LinkID == link.ID {
			launched[le.UserSub] = true
		}
	}
	out := []ltiRosterEntry{}
	for _, m := range members {
		out = append(out, ltiRosterEntry{Name: textutil.Line(m.Name, 120), Email: textutil.Line(m.Email, 320), Learner: m.IsLearner(),
			Status: textutil.Line(m.Status, 20), Participated: launched[m.UserID]})
	}
	s.audit(r.Context(), r, "", "lti.roster", "presentation", pres.ID, "success", map[string]any{"members": len(out)})
	writeJSON(w, http.StatusOK, out)
}

// purgeLTI removes expired login states and one-time values, and tool
// keys retired longer ago than lti.key_overlap.
func (s *Server) purgeLTI(ctx context.Context) {
	if s.d().lti == nil {
		return
	}
	if _, err := s.store.PurgeLTI(ctx, s.now().UnixMilli()); err != nil {
		s.log.Error("lti: purge failed", "err", err)
	}
	if _, err := s.store.PurgeLTIKeys(ctx, s.now().Add(-s.cfg().LTI.KeyOverlap).UnixMilli()); err != nil {
		s.log.Error("lti: key purge failed", "err", err)
	}
}
