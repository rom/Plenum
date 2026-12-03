package server

// Report builder: choose sections, one or more sessions, breakdowns and a
// format (PDF, PowerPoint, Markdown, Excel or CSV), and optionally save the
// choice as a named report definition of the presentation. A saved
// definition is self-contained JSON, so a later scheduler can build it
// without a browser (scheduling itself is not part of this).
//
// Reports are aggregate-only: no participant pseudonyms, nicknames, e-mail
// answers or hidden and pending entries; per-session figures follow the
// small-group suppression of the analytics and breakdowns that of
// "Break down by…".

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/rom/plenum/internal/ai"
	"github.com/rom/plenum/internal/analytics"
	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/convert"
	"github.com/rom/plenum/internal/export"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// Report builder limits.
const (
	MaxReportSessions   = 10
	MaxReportBreakdowns = 10
	MaxReportName       = 120
	maxReportSpecBytes  = 8 << 10
	// SessionCurrent names the current (live) results in a report spec.
	SessionCurrent = "current"
)

// Report sections.
var reportSections = []string{"summary", "questions", "breakdowns", "quiz", "qa", "themes", "insights", "ai"}

var reportBuildFormats = map[string]bool{"pdf": true, "pptx": true, "md": true, "xlsx": true, "csv": true}

// reportSpec is a report definition.
type reportSpec struct {
	Format     string                    `json:"format"`
	Sections   []string                  `json:"sections"`
	Sessions   []string                  `json:"sessions"`
	Breakdowns []analytics.BreakdownSpec `json:"breakdowns"`
	DataTables bool                      `json:"data_tables"`
}

func (sp *reportSpec) has(section string) bool { return contains(sp.Sections, section) }

// validate checks and normalises a spec against p.
func (sp *reportSpec) validate(p *model.Presentation) error {
	if !reportBuildFormats[sp.Format] {
		return &model.ValidationError{Field: "format", Message: "must be pdf, pptx, md, xlsx or csv"}
	}
	seen := map[string]bool{}
	var secs []string
	for _, s := range sp.Sections {
		if !contains(reportSections, s) {
			return &model.ValidationError{Field: "sections", Message: "unknown section " + strconv.Quote(textutil.Line(s, 32))}
		}
		if !seen[s] {
			seen[s] = true
			secs = append(secs, s)
		}
	}
	if len(secs) == 0 {
		return &model.ValidationError{Field: "sections", Message: "choose at least one section"}
	}
	sp.Sections = secs
	if len(sp.Sessions) == 0 {
		sp.Sessions = []string{SessionCurrent}
	}
	if len(sp.Sessions) > MaxReportSessions {
		return &model.ValidationError{Field: "sessions", Message: fmt.Sprintf("at most %d sessions", MaxReportSessions)}
	}
	for _, id := range sp.Sessions {
		if id != SessionCurrent && !model.ValidID(id) {
			return &model.ValidationError{Field: "sessions", Message: "unknown session"}
		}
	}
	if len(sp.Breakdowns) > MaxReportBreakdowns {
		return &model.ValidationError{Field: "breakdowns", Message: fmt.Sprintf("at most %d breakdowns", MaxReportBreakdowns)}
	}
	for _, b := range sp.Breakdowns {
		src, _ := p.SlideByID(b.Source)
		tgt, _ := p.SlideByID(b.Target)
		if src == nil || tgt == nil || !analytics.BreakdownSource(src) || analytics.BreakdownTarget(tgt) == "" || b.Source == b.Target ||
			(b.Statement != "" && !model.ValidID(b.Statement)) {
			return &model.ValidationError{Field: "breakdowns", Message: "each breakdown needs a single-choice source and a different supported target"}
		}
	}
	return nil
}

// ---- saved definitions ----

type reportDefView struct {
	store.ReportDefinition
	Spec reportSpec `json:"spec"`
}

func defView(d store.ReportDefinition) reportDefView {
	v := reportDefView{ReportDefinition: d}
	_ = json.Unmarshal([]byte(d.Spec), &v.Spec)
	return v
}

func (s *Server) handleListReports(w http.ResponseWriter, r *http.Request) {
	p, sub, ok := s.loadPresAccess(w, r, auth.ActResults)
	if !ok {
		return
	}
	list, err := s.store.ListReportDefinitions(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]reportDefView, 0, len(list))
	for _, d := range list {
		out = append(out, defView(d))
	}
	writeJSON(w, http.StatusOK, map[string]any{"reports": out, "can_edit": auth.Allowed(sub, auth.ActWrite),
		"sections": reportSections, "ai": s.ai.Enabled() && !p.Settings.AIOptOut})
}

type reportInput struct {
	Name string     `json:"name"`
	Spec reportSpec `json:"spec"`
}

func (s *Server) reportInput(w http.ResponseWriter, r *http.Request, p *model.Presentation) (*reportInput, string, bool) {
	var in reportInput
	if err := decode(w, r, maxReportSpecBytes, &in); err != nil {
		s.fail(w, r, err)
		return nil, "", false
	}
	in.Name = textutil.Line(in.Name, MaxReportName)
	if in.Name == "" {
		s.fail(w, r, &model.ValidationError{Field: "name", Message: "enter a name"})
		return nil, "", false
	}
	if err := in.Spec.validate(p); err != nil {
		s.fail(w, r, err)
		return nil, "", false
	}
	b, _ := json.Marshal(in.Spec)
	return &in, string(b), true
}

func (s *Server) handleCreateReport(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActWrite)
	if !ok {
		return
	}
	in, spec, ok := s.reportInput(w, r, p)
	if !ok {
		return
	}
	d := &store.ReportDefinition{PresentationID: p.ID, Name: in.Name, Spec: spec, CreatedBy: principalFrom(r.Context()).user.ID}
	if err := s.store.CreateReportDefinition(r.Context(), d); err != nil {
		if errors.Is(err, store.ErrTooManyReports) {
			writeErr(w, http.StatusConflict, "limit", "this presentation has too many saved reports")
			return
		}
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "report.save", "presentation", p.ID, "success", map[string]any{"report": d.ID})
	writeJSON(w, http.StatusCreated, defView(*d))
}

func (s *Server) handleUpdateReport(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActWrite)
	if !ok {
		return
	}
	rid := r.PathValue("rid")
	if !model.ValidID(rid) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	in, spec, ok := s.reportInput(w, r, p)
	if !ok {
		return
	}
	d, err := s.store.GetReportDefinition(r.Context(), p.ID, rid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d.Name, d.Spec = in.Name, spec
	if err := s.store.UpdateReportDefinition(r.Context(), d); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "report.save", "presentation", p.ID, "success", map[string]any{"report": d.ID})
	writeJSON(w, http.StatusOK, defView(*d))
}

func (s *Server) handleDeleteReport(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActWrite)
	if !ok {
		return
	}
	rid := r.PathValue("rid")
	if !model.ValidID(rid) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	if err := s.store.DeleteReportDefinition(r.Context(), p.ID, rid); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "report.delete", "presentation", p.ID, "success", map[string]any{"report": rid})
	w.WriteHeader(http.StatusNoContent)
}

// ---- building ----

func (s *Server) handleBuildReport(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActResults)
	if !ok {
		return
	}
	var sp reportSpec
	if err := decode(w, r, maxReportSpecBytes, &sp); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := sp.validate(p); err != nil {
		s.fail(w, r, err)
		return
	}
	s.buildReport(w, r, p, &sp, "")
}

func (s *Server) handleDownloadReport(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActResults)
	if !ok {
		return
	}
	rid := r.PathValue("rid")
	if !model.ValidID(rid) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	d, err := s.store.GetReportDefinition(r.Context(), p.ID, rid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	sp := defView(*d).Spec
	// The presentation may have changed since the report was saved.
	if err := sp.validate(p); err != nil {
		s.fail(w, r, err)
		return
	}
	s.buildReport(w, r, p, &sp, d.ID)
}

// reportParts are the data a report is built from.
type reportParts struct {
	p     *model.Presentation
	sess  *live.Session
	byID  map[string]*live.Results
	ix    *analytics.Index // analytics threshold
	bx    *analytics.Index // breakdown threshold
	res   *store.Results
	lang  string
	spec  *reportSpec
	label map[string]string
}

// sessionIndex resolves a spec session to an index position ("current" is
// the latest session), or -1.
func (rp *reportParts) sessionIndex(id string) int {
	if id == SessionCurrent {
		return len(rp.ix.Sessions) - 1
	}
	return rp.ix.SessionIndex(id)
}

func (s *Server) buildReport(w http.ResponseWriter, r *http.Request, p *model.Presentation, sp *reportSpec, saved string) {
	sess, byID, _, err := s.collectResults(r, p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ix, res, err := s.analyticsData(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for _, id := range sp.Sessions {
		if id != SessionCurrent && ix.SessionIndex(id) < 0 {
			writeErr(w, http.StatusNotFound, "not_found", "unknown session")
			return
		}
	}
	rp := &reportParts{p: p, sess: sess, byID: byID, ix: ix, res: res, spec: sp, lang: p.Settings.Language,
		bx: analytics.NewIndex(p, ix.Sessions, res, s.breakdownMin(p))}
	var buf bytes.Buffer
	ctype := reportTypes[sp.Format]
	switch sp.Format {
	case "xlsx", "csv":
		sheets := s.reportSheets(r, rp)
		if sp.Format == "csv" {
			err = export.WriteCSV(&buf, sheets)
			ctype = "text/csv; charset=utf-8"
		} else {
			err = export.WriteXLSX(&buf, sheets)
			ctype = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
		}
	default:
		rep := s.reportDocument(r, rp)
		switch sp.Format {
		case "pdf":
			err = export.WritePDF(&buf, rep)
		case "pptx":
			err = export.WritePPTX(&buf, rep)
		default:
			err = export.WriteMarkdown(&buf, rep)
		}
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	name := safeFilename(p.Title) + "-report-" + s.now().UTC().Format("20060102") + "." + sp.Format
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	s.audit(r.Context(), r, "", "results.export", "presentation", p.ID, "success", map[string]any{"format": sp.Format,
		"kind": "report", "sections": sp.Sections, "sessions": len(sp.Sessions), "breakdowns": len(sp.Breakdowns), "report": saved})
	_, _ = w.Write(buf.Bytes())
}

// sessionTitle labels a spec session in headings.
func (rp *reportParts) sessionTitle(id string) string {
	if i := rp.sessionIndex(id); i >= 0 {
		return rp.ix.SessionLabel(i)
	}
	return ""
}

// reportDocument assembles a PDF, PowerPoint or Markdown report.
func (s *Server) reportDocument(r *http.Request, rp *reportParts) *export.Report {
	p, sp := rp.p, rp.spec
	snap := rp.sess.Snapshot()
	base := export.BuildReport(export.ReportInput{Presentation: p, Results: rp.byID, Questions: snap.Questions,
		Participants: snap.Participants, Now: s.now()})
	rep := *base
	rep.Slides, rep.Questions = nil, nil
	if sp.Format != "md" {
		rep.Logo = s.reportLogo(r, p)
	}
	l := analytics.OutLabels(rp.lang)
	add := func(list ...export.ReportSlide) {
		for _, rs := range list {
			if len(rep.Slides) < export.MaxReportSlides {
				rep.Slides = append(rep.Slides, rs)
			}
		}
	}
	if sp.has("summary") {
		add(s.summarySlide(rp))
	}
	multi := len(sp.Sessions) > 1
	for _, id := range sp.Sessions {
		i := rp.sessionIndex(id)
		suffix := ""
		if multi {
			suffix = " · " + rp.sessionTitle(id)
		}
		retitle := func(list []export.ReportSlide) []export.ReportSlide {
			for k := range list {
				list[k].Title += suffix
			}
			return list
		}
		if id == SessionCurrent {
			for _, rs := range base.Slides {
				isQuiz := rs.Type == model.Quiz || rs.Type == model.Leaderboard
				if (isQuiz && sp.has("quiz")) || (!isQuiz && sp.has("questions")) {
					add(retitle([]export.ReportSlide{rs})...)
				}
			}
			if sp.has("themes") {
				add(retitle(currentThemeSlides(p, rp.byID, l))...)
			}
		} else if i >= 0 {
			g := rp.ix.Session(i)
			if sp.has("questions") {
				add(retitle(rp.ix.QuestionSlides(g, rp.lang, false))...)
			}
			if sp.has("quiz") {
				add(retitle(rp.ix.QuestionSlides(g, rp.lang, true))...)
			}
			if sp.has("themes") {
				add(retitle(storedThemeSlides(rp, i, l))...)
			}
		}
		if i >= 0 && sp.has("breakdowns") {
			for _, b := range sp.Breakdowns {
				if bd, err := rp.bx.Breakdown(i, b); err == nil {
					add(retitle([]export.ReportSlide{bd.ReportSlide(rp.lang, 0)})...)
				}
			}
		}
		if i >= 0 && sp.has("insights") {
			add(retitle(rp.ix.Insights(i, rp.res).ReportSlides(rp.lang, false))...)
		}
		if sp.has("qa") {
			if id == SessionCurrent {
				rep.Questions = base.Questions
			} else if i >= 0 {
				in := rp.ix.Insights(i, rp.res)
				qs := in.ReportSlides(rp.lang, true)
				if len(qs) > 0 && in.QA.Questions > 0 {
					add(retitle(qs[len(qs)-1:])...)
				}
			}
		}
	}
	if sp.has("ai") {
		if rs, ok := s.aiSlide(r, rp, l); ok {
			add(rs)
		}
	}
	if sp.DataTables {
		export.AddDataTables(&rep)
	}
	return &rep
}

// summarySlide is the overview page: participants and sessions.
func (s *Server) summarySlide(rp *reportParts) export.ReportSlide {
	l := analytics.OutLabels(rp.lang)
	rows := [][]string{{l.Participants, strconv.Itoa(rp.sess.Snapshot().Participants)}, {l.Sessions, strconv.Itoa(len(rp.ix.Sessions))}}
	tb := export.Block{Kind: export.KindTable, Head: []string{l.Session, l.Participants}}
	for _, ss := range rp.ix.Summaries() {
		tb.Rows = append(tb.Rows, []string{"#" + strconv.Itoa(ss.Seq) + " " + ss.Label, strconv.Itoa(ss.Participants)})
	}
	if len(tb.Rows) > export.MaxReportRows {
		tb.More = len(tb.Rows) - export.MaxReportRows
		tb.Rows = tb.Rows[len(tb.Rows)-export.MaxReportRows:]
	}
	blocks := []export.Block{{Kind: export.KindStats, Rows: rows}}
	if len(tb.Rows) > 0 {
		blocks = append(blocks, tb)
	}
	return export.ReportSlide{Title: l.Summary, Blocks: blocks}
}

func currentThemeSlides(p *model.Presentation, byID map[string]*live.Results, l analytics.Labels) []export.ReportSlide {
	var out []export.ReportSlide
	for n, sl := range p.Slides {
		r := byID[sl.ID]
		if sl.Type != model.OpenText || r == nil || len(r.Themes) == 0 {
			continue
		}
		b := export.Block{Kind: export.KindBars, Title: l.Themes}
		for _, t := range r.Themes {
			b.Bars = append(b.Bars, export.Bar{Label: t.Label, Value: float64(t.Count), Display: strconv.Itoa(t.Count)})
			b.Max = max(b.Max, float64(t.Count))
		}
		if len(b.Bars) > export.MaxReportBars {
			b.Bars = b.Bars[:export.MaxReportBars]
		}
		out = append(out, export.ReportSlide{Number: n + 1, Type: sl.Type, Title: textutil.Line(sl.Title, model.MaxTitleRunes), Blocks: []export.Block{b}})
	}
	return out
}

func storedThemeSlides(rp *reportParts, i int, l analytics.Labels) []export.ReportSlide {
	var out []export.ReportSlide
	for n, sl := range rp.p.Slides {
		if sl.Type != model.OpenText {
			continue
		}
		texts := rp.ix.Texts(i, sl.ID)
		if len(texts) < rp.ix.MinGroup {
			continue
		}
		b := export.Block{Kind: export.KindBars, Title: l.Themes}
		for _, t := range convert.Themes(texts, 10) {
			b.Bars = append(b.Bars, export.Bar{Label: t.Term, Value: float64(t.Count), Display: strconv.Itoa(t.Count)})
			b.Max = max(b.Max, float64(t.Count))
		}
		if len(b.Bars) > 0 {
			out = append(out, export.ReportSlide{Number: n + 1, Type: sl.Type, Title: textutil.Line(sl.Title, model.MaxTitleRunes), Blocks: []export.Block{b}})
		}
	}
	return out
}

// aiSummary summarises the current open answers and Q&A with the AI
// provider (when enabled and not opted out; audited like the AI insights
// panel) or the keyword themes.
func (s *Server) aiSummary(r *http.Request, rp *reportParts) (*ai.Summary, bool) {
	items, _ := aiCollect(rp.sess, rp.p, "")
	if len(items) == 0 {
		return nil, false
	}
	var sum *ai.Summary
	var m ai.Meta
	err := s.aiGate(r, rp.p)
	if err == nil {
		sum, m, err = s.ai.Summarize(r.Context(), ai.SummaryInput{Title: rp.p.Title, Items: items, Language: rp.lang})
	}
	meta := s.aiDone(r, "summary", "presentation", rp.p.ID, m, len(items), err)
	if err != nil {
		sum = fallbackSummary(itemTexts(items))
	}
	return sum, meta.Source == "ai"
}

func (s *Server) aiSlide(r *http.Request, rp *reportParts, l analytics.Labels) (export.ReportSlide, bool) {
	sum, fromAI := s.aiSummary(r, rp)
	if sum == nil {
		return export.ReportSlide{}, false
	}
	title := l.Themes
	if fromAI {
		title = l.AIInsights
	}
	var items []string
	if sum.Overview != "" {
		items = append(items, sum.Overview)
	}
	for _, t := range sum.Themes {
		line := t.Title
		if t.Summary != "" {
			line += ": " + t.Summary
		}
		if t.Count > 0 {
			line += " (" + strconv.Itoa(t.Count) + ")"
		}
		items = append(items, line)
	}
	if len(items) > export.MaxReportTexts {
		items = items[:export.MaxReportTexts]
	}
	return export.ReportSlide{Title: title, Blocks: []export.Block{{Kind: export.KindList, Items: items}}}, true
}

// reportSheets assembles an Excel or CSV report: aggregates only.
func (s *Server) reportSheets(r *http.Request, rp *reportParts) []export.Sheet {
	sp, p := rp.spec, rp.p
	l := analytics.OutLabels(rp.lang)
	var out []export.Sheet
	if sp.has("summary") {
		sh := export.Sheet{Name: l.Summary, Rows: [][]string{{l.Session, "Label", "Cohort", l.Participants}}}
		for _, ss := range rp.ix.Summaries() {
			sh.Rows = append(sh.Rows, []string{strconv.Itoa(ss.Seq), ss.Label, ss.Cohort, strconv.Itoa(ss.Participants)})
		}
		out = append(out, sh)
	}
	for _, id := range sp.Sessions {
		i := rp.sessionIndex(id)
		if id == SessionCurrent && (sp.has("questions") || sp.has("quiz")) {
			stored, err := s.store.LoadResults(r.Context(), p.ID)
			if err == nil {
				for _, sh := range export.Build(p, stored, rp.sess.State().Rounds, rp.byID) {
					if sh.Name == "Summary" { // aggregates only, no per-participant sheets
						sh.Name = "Results"
						out = append(out, sh)
					}
				}
			}
		} else if i >= 0 && (sp.has("questions") || sp.has("quiz")) {
			out = append(out, rp.ix.ValueSheet(rp.ix.Session(i), rp.lang))
		}
		if i >= 0 && sp.has("breakdowns") {
			for _, b := range sp.Breakdowns {
				if bd, err := rp.bx.Breakdown(i, b); err == nil {
					out = append(out, bd.Sheet(rp.lang))
				}
			}
		}
		if i >= 0 && (sp.has("insights") || sp.has("qa")) {
			in := rp.ix.Insights(i, rp.res).Sheets(rp.lang)
			if sp.has("insights") {
				out = append(out, in[0], in[1])
			}
			if sp.has("qa") {
				out = append(out, in[2])
			}
		}
	}
	if sp.has("ai") {
		if sum, fromAI := s.aiSummary(r, rp); sum != nil {
			title := l.Themes
			if fromAI {
				title = l.AIInsights
			}
			sh := export.Sheet{Name: title, Rows: [][]string{{l.Themes, l.Count}}}
			if sum.Overview != "" {
				sh.Rows = append(sh.Rows, []string{sum.Overview, ""})
			}
			for _, t := range sum.Themes {
				sh.Rows = append(sh.Rows, []string{t.Title, strconv.Itoa(t.Count)})
			}
			out = append(out, sh)
		}
	}
	// Sheet names must be unique in a workbook.
	seen := map[string]int{}
	for k := range out {
		name := out[k].Name
		if seen[name] > 0 {
			out[k].Name = textutil.Line(name, 27) + " (" + strconv.Itoa(seen[name]+1) + ")"
		}
		seen[name]++
	}
	if len(out) == 0 {
		out = append(out, export.Sheet{Name: l.Summary, Rows: [][]string{{l.Participants, strconv.Itoa(rp.sess.Snapshot().Participants)}}})
	}
	return out
}
