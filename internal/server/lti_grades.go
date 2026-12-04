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
// fail at once. In cluster mode every node runs the worker; a learner's
// row is claimed by moving next_at before sending, so only one node sends
// it.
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
	ltiGradeBatch  = 50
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
	st := &ltiStatus{Enabled: true, Links: []ltiLinkView{}, Learners: []ltiLearnerView{}, Counts: map[string]int{}}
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

// ---- worker ----

// runLTIGrades sends queued grades until ctx ends.
func (s *Server) runLTIGrades(ctx context.Context) {
	t := time.NewTicker(ltiGradeInterval)
	defer t.Stop()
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

// ltiGradeTick sends the grades that are due and returns how many it
// sent and how many failed for good.
func (s *Server) ltiGradeTick(ctx context.Context) (sent, failed int) {
	if s.d().lti == nil {
		return 0, 0
	}
	now := s.now()
	due, err := s.store.DueLTIGrades(ctx, now.UnixMilli(), ltiGradeBatch)
	if err != nil {
		s.log.Error("lti: reading due grades failed", "err", err)
		return 0, 0
	}
	type tally struct{ sent, failed int }
	perPres := map[string]*tally{}
	links := map[string]*store.LTILink{}
	platforms := map[string]*store.LTIPlatform{}
	for _, le := range due {
		ok, err := s.store.ClaimLTIGrade(ctx, le.LinkID, le.ParticipantID, le.NextAt, now.Add(ltiClaimFor).UnixMilli())
		if err != nil || !ok {
			continue
		}
		g := le.Grade
		g.Attempts++
		err = s.ltiSendGrade(ctx, &le, links, platforms)
		tl := perPres[le.PresentationID]
		if tl == nil {
			tl = &tally{}
			perPres[le.PresentationID] = tl
		}
		switch {
		case err == nil:
			g.LastError, g.SentAt = "", s.now().UnixMilli()
			_ = s.store.SetLTIGrade(ctx, le.LinkID, le.ParticipantID, store.LTIGradeSent, 0, g)
			tl.sent++
			sent++
		case lti.Retryable(err) && g.Attempts < s.cfg().LTI.GradeMaxAttempts:
			g.LastError = textutil.Line(err.Error(), 300)
			_ = s.store.SetLTIGrade(ctx, le.LinkID, le.ParticipantID, store.LTIGradePending, now.Add(ltiBackoff(g.Attempts)).UnixMilli(), g)
		default:
			g.LastError = textutil.Line(err.Error(), 300)
			_ = s.store.SetLTIGrade(ctx, le.LinkID, le.ParticipantID, store.LTIGradeFailed, 0, g)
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

func (s *Server) ltiSendGrade(ctx context.Context, le *store.LTILearner, links map[string]*store.LTILink, platforms map[string]*store.LTIPlatform) error {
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
	given, max := le.Grade.ScoreGiven, le.Grade.ScoreMaximum
	return ltiPermanent(s.d().lti.services.PostScore(ctx, sp, link.LineItemURL, lti.Score{UserID: le.UserSub, ScoreGiven: &given,
		ScoreMaximum: &max, ActivityProgress: le.Grade.ActivityProgress, GradingProgress: le.Grade.GradingProgress}))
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
