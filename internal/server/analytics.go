package server

// Analytics over time: sessions (runs) of a presentation, comparisons of
// rounds, sessions and cohorts, trends and their export.

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"

	"github.com/rom/plenum/internal/analytics"
	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/export"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// runMu serialises session bookkeeping so concurrent starts cannot open
// two sessions.
var runMu sync.Mutex

// maxRefLen bounds a comparison reference in a query string.
const maxRefLen = 200

// trackRun keeps the session history in step with presenter commands:
// "start" opens a new session when there is none or the latest one was
// closed by a reset of all results (otherwise it resumes the latest one),
// "stop" records the end time, and "reset_all" closes the current session
// and, while presenting, opens the next one at once. Failures are logged;
// they never block the presenter.
func (s *Server) trackRun(ctx context.Context, r *http.Request, p *model.Presentation, sess *live.Session, action string) {
	if action != "start" && action != "stop" && action != "reset_all" {
		return
	}
	runMu.Lock()
	defer runMu.Unlock()
	ctx = context.WithoutCancel(ctx)
	list, err := s.store.ListRunSessions(ctx, p.ID)
	if err != nil {
		s.log.Error("session tracking failed", "presentation", p.ID, "err", err)
		return
	}
	now := s.now().UnixMilli()
	var last *store.RunSession
	if len(list) > 0 {
		last = &list[len(list)-1]
	}
	var created *store.RunSession
	switch action {
	case "start":
		switch {
		case last == nil || last.Closed:
			created = &store.RunSession{PresentationID: p.ID, StartedAt: now}
			err = s.store.CreateRunSession(ctx, created)
		case last.EndedAt != 0:
			last.EndedAt = 0
			err = s.store.UpdateRunSession(ctx, last)
		}
	case "stop":
		if last != nil && !last.Closed && last.EndedAt == 0 {
			last.EndedAt = now
			err = s.store.UpdateRunSession(ctx, last)
		}
	case "reset_all":
		err = s.closeRun(ctx, last, now)
		if err == nil && sess.State().Active {
			created = &store.RunSession{PresentationID: p.ID, StartedAt: now}
			err = s.store.CreateRunSession(ctx, created)
		}
	}
	if err != nil {
		s.log.Error("session tracking failed", "presentation", p.ID, "action", action, "err", err)
		return
	}
	if created != nil && p.Settings.Draw != nil && p.Settings.Draw.Enabled {
		// A new session draws its random catalogue questions.
		s.drawForRun(ctx, r, p, created.ID)
	}
}

func (s *Server) closeRun(ctx context.Context, last *store.RunSession, now int64) error {
	if last == nil || last.Closed {
		return nil
	}
	last.Closed = true
	if last.EndedAt == 0 {
		last.EndedAt = now
	}
	return s.store.UpdateRunSession(ctx, last)
}

// analyticsIndex loads the answers and sessions of p. A presentation with
// answers but no session yet (answers given before sessions were tracked,
// or after its results were erased while presenting) gets one.
func (s *Server) analyticsIndex(ctx context.Context, p *model.Presentation) (*analytics.Index, error) {
	ix, _, err := s.analyticsData(ctx, p)
	return ix, err
}

// analyticsData is analyticsIndex that also returns the loaded results.
func (s *Server) analyticsData(ctx context.Context, p *model.Presentation) (*analytics.Index, *store.Results, error) {
	s.live.Flush()
	res, err := s.store.LoadResults(ctx, p.ID)
	if err != nil {
		return nil, nil, err
	}
	list, err := s.runSessions(ctx, p, res)
	if err != nil {
		return nil, nil, err
	}
	return analytics.NewIndex(p, list, res, s.cfg.Privacy.MinGroupSize), res, nil
}

// runSessions lists the sessions of p, creating the first one when there
// are answers in res but no session yet.
func (s *Server) runSessions(ctx context.Context, p *model.Presentation, res *store.Results) ([]store.RunSession, error) {
	runMu.Lock()
	defer runMu.Unlock()
	list, err := s.store.ListRunSessions(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 && (len(res.Responses) > 0 || len(res.Entries) > 0) {
		first, last := int64(0), int64(0)
		see := func(ms int64) {
			if first == 0 || ms < first {
				first = ms
			}
			last = max(last, ms)
		}
		for _, r := range res.Responses {
			see(r.CreatedAt)
		}
		for _, e := range res.Entries {
			see(e.CreatedAt)
		}
		rs := store.RunSession{PresentationID: p.ID, StartedAt: first, EndedAt: last}
		if sess := s.live.Loaded(p.ID); sess != nil && sess.State().Active {
			rs.EndedAt = 0
		}
		if err := s.store.CreateRunSession(ctx, &rs); err != nil {
			return nil, err
		}
		list = []store.RunSession{rs}
	}
	return list, nil
}

type analyticsQuestion struct {
	SlideID string          `json:"slide_id"`
	Number  int             `json:"number"`
	Title   string          `json:"title"`
	Type    model.SlideType `json:"type"`
}

func (s *Server) handleAnalytics(w http.ResponseWriter, r *http.Request) {
	p, sub, ok := s.loadPresAccess(w, r, auth.ActResults)
	if !ok {
		return
	}
	ix, err := s.analyticsIndex(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	qs := []analyticsQuestion{}
	for i, sl := range p.Slides {
		if analytics.Analyzable(sl.Type) {
			qs = append(qs, analyticsQuestion{SlideID: sl.ID, Number: i + 1, Title: sl.Title, Type: sl.Type})
		}
	}
	cohorts := ix.Cohorts()
	if cohorts == nil {
		cohorts = []analytics.CohortSummary{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"presentation": map[string]string{"id": p.ID, "title": p.Title},
		"min_group":    ix.MinGroup,
		"sessions":     ix.Summaries(),
		"cohorts":      cohorts,
		"questions":    qs,
		"can_edit":     auth.Allowed(sub, auth.ActWrite),
		"can_present":  auth.Allowed(sub, auth.ActPresent),
	})
}

// comparison resolves the a and b query parameters of r.
func (s *Server) comparison(w http.ResponseWriter, r *http.Request) (*analytics.Index, *analytics.Comparison, *model.Presentation, bool) {
	p, ok := s.loadPres(w, r, auth.ActResults)
	if !ok {
		return nil, nil, nil, false
	}
	q := r.URL.Query()
	ra, rb := q.Get("a"), q.Get("b")
	if ra == "" || rb == "" || len(ra) > maxRefLen || len(rb) > maxRefLen {
		writeErr(w, http.StatusBadRequest, "invalid", "a and b must name a session, round or cohort")
		return nil, nil, nil, false
	}
	ix, err := s.analyticsIndex(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return nil, nil, nil, false
	}
	ga, err := ix.Resolve(ra)
	if err == nil {
		var gb *analytics.Group
		if gb, err = ix.Resolve(rb); err == nil {
			return ix, ix.Compare(ga, gb), p, true
		}
	}
	writeErr(w, http.StatusNotFound, "not_found", "unknown session, round or cohort")
	return nil, nil, nil, false
}

func (s *Server) handleAnalyticsCompare(w http.ResponseWriter, r *http.Request) {
	if _, c, _, ok := s.comparison(w, r); ok {
		writeJSON(w, http.StatusOK, c)
	}
}

func (s *Server) handleAnalyticsTrend(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActResults)
	if !ok {
		return
	}
	q := r.URL.Query()
	slide, by := q.Get("slide"), q.Get("by")
	if !model.ValidID(slide) || (by != "" && by != "session" && by != "cohort") {
		writeErr(w, http.StatusBadRequest, "invalid", "slide must be a question id and by session or cohort")
		return
	}
	ix, err := s.analyticsIndex(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	points, err := ix.Trend(slide, by)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "unknown question")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"slide_id": slide, "by": cmpOr(by, "session"), "min_group": ix.MinGroup, "points": points})
}

func cmpOr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func (s *Server) handleAnalyticsExport(w http.ResponseWriter, r *http.Request) {
	format := r.PathValue("format")
	if format != "csv" && format != "xlsx" {
		writeErr(w, http.StatusNotFound, "not_found", "unknown format")
		return
	}
	ix, c, p, ok := s.comparison(w, r)
	if !ok {
		return
	}
	var buf bytes.Buffer
	var err error
	if format == "csv" {
		err = export.WriteCSV(&buf, ix.Sheets(c))
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	} else {
		err = export.WriteXLSX(&buf, ix.Sheets(c))
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	name := safeFilename(p.Title) + "-comparison-" + s.now().UTC().Format("20060102") + "." + format
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	s.audit(r.Context(), r, "", "analytics.export", "presentation", p.ID, "success", map[string]any{"format": format})
	_, _ = w.Write(buf.Bytes())
}

type runInput struct {
	Label  *string `json:"label"`
	Cohort *string `json:"cohort"`
}

func (in *runInput) apply(rs *store.RunSession) {
	if in.Label != nil {
		rs.Label = textutil.Line(*in.Label, analytics.MaxLabel)
	}
	if in.Cohort != nil {
		rs.Cohort = textutil.Line(*in.Cohort, analytics.MaxLabel)
	}
}

// handleNewRun is "Start new session": it resets all results (they stay in
// the history), closes the current session and opens a new one.
func (s *Server) handleNewRun(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok {
		return
	}
	var in runInput
	if err := decode(w, r, 4096, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	sess, err := s.live.Get(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	runMu.Lock()
	defer runMu.Unlock()
	ctx := r.Context()
	list, err := s.store.ListRunSessions(ctx, p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if len(list) >= store.MaxRunSessions {
		writeErr(w, http.StatusConflict, "limit", "this presentation has too many sessions")
		return
	}
	if err := sess.Control(live.Control{Action: "reset_all"}); err != nil {
		s.fail(w, r, err)
		return
	}
	now := s.now().UnixMilli()
	if len(list) > 0 {
		if err := s.closeRun(ctx, &list[len(list)-1], now); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	rs := store.RunSession{PresentationID: p.ID, StartedAt: now}
	in.apply(&rs)
	if err := s.store.CreateRunSession(ctx, &rs); err != nil {
		if errors.Is(err, store.ErrTooManySessions) {
			writeErr(w, http.StatusConflict, "limit", "this presentation has too many sessions")
			return
		}
		s.fail(w, r, err)
		return
	}
	s.audit(ctx, r, "", "analytics.session_start", "presentation", p.ID, "success", map[string]any{"session": rs.ID, "seq": rs.Seq})
	if p.Settings.Draw != nil && p.Settings.Draw.Enabled {
		s.drawForRun(ctx, r, p, rs.ID)
	}
	if p.Settings.JoinQROnly && p.Settings.JoinQRRotate {
		// A new QR join link for every session: last session's photo of
		// the screen does not let anyone in.
		if _, err := s.rotateQR(ctx, p.ID); err != nil {
			s.log.Error("join link rotation failed", "presentation", p.ID, "err", err)
		} else {
			s.refreshJoin(ctx, p.ID)
			s.audit(ctx, r, "", "presentation.join_link_rotate", "presentation", p.ID, "success", map[string]any{"session": rs.ID})
		}
	}
	writeJSON(w, http.StatusCreated, rs)
}

// handleUpdateRun sets the label and cohort of a session.
func (s *Server) handleUpdateRun(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActWrite)
	if !ok {
		return
	}
	sid := r.PathValue("sid")
	var in runInput
	if err := decode(w, r, 4096, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !model.ValidID(sid) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	runMu.Lock()
	defer runMu.Unlock()
	list, err := s.store.ListRunSessions(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for i := range list {
		if list[i].ID != sid {
			continue
		}
		rs := &list[i]
		in.apply(rs)
		if err := s.store.UpdateRunSession(r.Context(), rs); err != nil {
			s.fail(w, r, err)
			return
		}
		s.audit(r.Context(), r, "", "analytics.session_update", "presentation", p.ID, "success",
			map[string]any{"session": rs.ID, "cohort": strings.TrimSpace(rs.Cohort) != ""})
		writeJSON(w, http.StatusOK, rs)
		return
	}
	writeErr(w, http.StatusNotFound, "not_found", "not found")
}

// reportTrend is the trend section of the Markdown report (nil with fewer
// than two sessions or when the history cannot be loaded).
func (s *Server) reportTrend(ctx context.Context, p *model.Presentation) *export.TrendSection {
	ix, err := s.analyticsIndex(ctx, p)
	if err != nil {
		return nil
	}
	return ix.ReportTrend()
}
