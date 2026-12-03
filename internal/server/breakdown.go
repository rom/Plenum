package server

// "Break down by…" (crosstabs), session insights and their exports, and
// showing a breakdown on the big screen. All computation and small-group
// suppression happens in internal/analytics; participant identifiers never
// leave the server.

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/rom/plenum/internal/analytics"
	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/export"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// breakdownMin is the effective breakdown threshold of p: the organisation
// minimum, raised (never lowered) by the presentation setting.
func (s *Server) breakdownMin(p *model.Presentation) int {
	return max(s.cfg.Privacy.BreakdownMinGroupSize, p.Settings.BreakdownMinGroup, 2)
}

// breakdownIndex loads only the answers of the given slides.
func (s *Server) breakdownIndex(r *http.Request, p *model.Presentation, slides ...string) (*analytics.Index, error) {
	s.live.Flush()
	resp, err := s.store.LoadSlideResponses(r.Context(), p.ID, slides...)
	if err != nil {
		return nil, err
	}
	res := &store.Results{Responses: resp}
	list, err := s.runSessions(r.Context(), p, res)
	if err != nil {
		return nil, err
	}
	return analytics.NewIndex(p, list, res, s.breakdownMin(p)), nil
}

// sessionParam resolves ?session= (default: the latest session).
func sessionParam(r *http.Request, ix *analytics.Index) (int, bool) {
	id := r.URL.Query().Get("session")
	if id == "" {
		return len(ix.Sessions) - 1, len(ix.Sessions) > 0
	}
	if !model.ValidID(id) {
		return -1, false
	}
	i := ix.SessionIndex(id)
	return i, i >= 0
}

type sessionRef struct {
	ID        string `json:"id"`
	Seq       int    `json:"seq"`
	Label     string `json:"label"`
	StartedAt int64  `json:"started_at"`
}

func sessionRefs(list []store.RunSession) []sessionRef {
	out := make([]sessionRef, 0, len(list))
	for _, rs := range list {
		out = append(out, sessionRef{ID: rs.ID, Seq: rs.Seq, Label: rs.Label, StartedAt: rs.StartedAt})
	}
	return out
}

// handleBreakdownOptions lists the possible sources and targets, the
// sessions and the effective threshold.
func (s *Server) handleBreakdownOptions(w http.ResponseWriter, r *http.Request) {
	p, sub, ok := s.loadPresAccess(w, r, auth.ActResults)
	if !ok {
		return
	}
	list, err := s.store.ListRunSessions(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	opts := analytics.BreakdownChoices(p)
	writeJSON(w, http.StatusOK, map[string]any{"sources": opts.Sources, "targets": opts.Targets, "sessions": sessionRefs(list),
		"min_group": s.breakdownMin(p), "org_min_group": s.cfg.Privacy.BreakdownMinGroupSize,
		"can_edit": auth.Allowed(sub, auth.ActWrite), "can_present": auth.Allowed(sub, auth.ActPresent)})
}

// breakdown computes the breakdown named by the query (source, target,
// statement, session) and writes an error otherwise.
func (s *Server) breakdown(w http.ResponseWriter, r *http.Request, p *model.Presentation, spec analytics.BreakdownSpec, session string) (*analytics.Breakdown, bool) {
	if !model.ValidID(spec.Source) || !model.ValidID(spec.Target) || (spec.Statement != "" && !model.ValidID(spec.Statement)) ||
		(session != "" && !model.ValidID(session)) {
		writeErr(w, http.StatusBadRequest, "invalid", "source and target must be question ids")
		return nil, false
	}
	ix, err := s.breakdownIndex(r, p, spec.Source, spec.Target)
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	i := len(ix.Sessions) - 1
	if session != "" {
		i = ix.SessionIndex(session)
	}
	if i < 0 {
		if session == "" {
			writeErr(w, http.StatusNotFound, "no_session", "there are no answers yet")
		} else {
			writeErr(w, http.StatusNotFound, "not_found", "unknown session")
		}
		return nil, false
	}
	b, err := ix.Breakdown(i, spec)
	switch {
	case errors.Is(err, analytics.ErrBreakdownSource), errors.Is(err, analytics.ErrBreakdownTarget), errors.Is(err, analytics.ErrBreakdownSame):
		writeErr(w, http.StatusUnprocessableEntity, "unsupported", err.Error())
		return nil, false
	case err != nil:
		s.fail(w, r, err)
		return nil, false
	}
	return b, true
}

func specFromQuery(r *http.Request) (analytics.BreakdownSpec, string) {
	q := r.URL.Query()
	return analytics.BreakdownSpec{Source: q.Get("source"), Target: q.Get("target"), Statement: q.Get("statement")}, q.Get("session")
}

func (s *Server) handleBreakdown(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActResults)
	if !ok {
		return
	}
	spec, session := specFromQuery(r)
	if b, ok := s.breakdown(w, r, p, spec, session); ok {
		writeJSON(w, http.StatusOK, b)
	}
}

// writeSheets sends sheets as CSV or XLSX and audits the export.
func (s *Server) writeSheets(w http.ResponseWriter, r *http.Request, format, name, action, targetType, targetID string, sheets []export.Sheet, detail map[string]any) {
	var buf bytes.Buffer
	var err error
	if format == "csv" {
		err = export.WriteCSV(&buf, sheets)
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	} else {
		err = export.WriteXLSX(&buf, sheets)
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+"."+format+`"`)
	w.Header().Set("Cache-Control", "no-store")
	if detail == nil {
		detail = map[string]any{}
	}
	detail["format"] = format
	s.audit(r.Context(), r, "", action, targetType, targetID, "success", detail)
	_, _ = w.Write(buf.Bytes())
}

func sheetFormat(w http.ResponseWriter, r *http.Request) (string, bool) {
	f := r.PathValue("format")
	if f != "csv" && f != "xlsx" {
		writeErr(w, http.StatusNotFound, "not_found", "unknown format")
		return "", false
	}
	return f, true
}

func (s *Server) handleBreakdownExport(w http.ResponseWriter, r *http.Request) {
	format, ok := sheetFormat(w, r)
	if !ok {
		return
	}
	p, ok := s.loadPres(w, r, auth.ActResults)
	if !ok {
		return
	}
	spec, session := specFromQuery(r)
	b, ok := s.breakdown(w, r, p, spec, session)
	if !ok {
		return
	}
	name := safeFilename(p.Title) + "-breakdown-" + s.now().UTC().Format("20060102")
	s.writeSheets(w, r, format, name, "results.export", "presentation", p.ID, []export.Sheet{b.Sheet(p.Settings.Language)},
		map[string]any{"kind": "breakdown", "source": b.Source.SlideID, "target": b.Target.SlideID})
}

// handleScreenBreakdown shows a breakdown of the latest session on the big
// screen (POST) or removes it (DELETE). Only people who may present can
// do this; the table is the same suppressed one the results page shows.
func (s *Server) handleScreenBreakdown(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok {
		return
	}
	sess, err := s.live.Get(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if r.Method == http.MethodDelete {
		sess.ClearOverlay()
		s.audit(r.Context(), r, "", "live.breakdown_hide", "presentation", p.ID, "success", nil)
		writeJSON(w, http.StatusOK, sess.Snapshot())
		return
	}
	var spec analytics.BreakdownSpec
	if err := decode(w, r, 1024, &spec); err != nil {
		s.fail(w, r, err)
		return
	}
	b, ok := s.breakdown(w, r, p, spec, "")
	if !ok {
		return
	}
	data, err := json.Marshal(b)
	if err == nil {
		err = sess.SetOverlay("breakdown", data)
	}
	if errors.Is(err, live.ErrOverlayTooLarge) {
		writeErr(w, http.StatusRequestEntityTooLarge, "too_large", "this breakdown is too large for the big screen")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "live.breakdown_show", "presentation", p.ID, "success", map[string]any{"source": b.Source.SlideID, "target": b.Target.SlideID})
	writeJSON(w, http.StatusOK, sess.Snapshot())
}

// insights loads the insights of the session named by ?session.
func (s *Server) insights(w http.ResponseWriter, r *http.Request, p *model.Presentation) (*analytics.Insights, bool) {
	ix, res, err := s.analyticsData(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	i, ok := sessionParam(r, ix)
	if !ok {
		if r.URL.Query().Get("session") == "" {
			writeErr(w, http.StatusNotFound, "no_session", "there are no answers yet")
		} else {
			writeErr(w, http.StatusNotFound, "not_found", "unknown session")
		}
		return nil, false
	}
	return ix.Insights(i, res), true
}

func (s *Server) handleInsights(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActResults)
	if !ok {
		return
	}
	if in, ok := s.insights(w, r, p); ok {
		writeJSON(w, http.StatusOK, in)
	}
}

func (s *Server) handleInsightsExport(w http.ResponseWriter, r *http.Request) {
	format, ok := sheetFormat(w, r)
	if !ok {
		return
	}
	p, ok := s.loadPres(w, r, auth.ActResults)
	if !ok {
		return
	}
	in, ok := s.insights(w, r, p)
	if !ok {
		return
	}
	name := safeFilename(p.Title) + "-insights-" + s.now().UTC().Format("20060102")
	s.writeSheets(w, r, format, name, "analytics.export", "presentation", p.ID, in.Sheets(p.Settings.Language),
		map[string]any{"kind": "insights", "session": in.SessionID})
}
