package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/convert"
	"github.com/rom/plenum/internal/export"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// MaxDocumentBytes bounds an imported or saved presentation document.
const MaxDocumentBytes = 2 << 20

// loadPres loads a presentation and checks the caller may perform a.
func (s *Server) loadPres(w http.ResponseWriter, r *http.Request, a auth.Action) (*model.Presentation, bool) {
	p, _, ok := s.loadPresAccess(w, r, a)
	return p, ok
}

// loadPresAccess is loadPres that also returns the access subject, for
// handlers that make further decisions (always through auth.Allowed).
func (s *Server) loadPresAccess(w http.ResponseWriter, r *http.Request, a auth.Action) (*model.Presentation, auth.Subject, bool) {
	id := r.PathValue("id")
	if !model.ValidID(id) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return nil, auth.Subject{}, false
	}
	p, err := s.store.GetPresentation(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return nil, auth.Subject{}, false
	}
	sub, err := s.subjectFor(r.Context(), principalFrom(r.Context()).user, p)
	if err != nil {
		s.fail(w, r, err)
		return nil, auth.Subject{}, false
	}
	if !auth.Allowed(sub, a) {
		// Do not reveal existence of other users' presentations.
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return nil, auth.Subject{}, false
	}
	return p, sub, true
}

type presSummary struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Code      string `json:"code"`
	OwnerID   string `json:"owner_id"`
	Slides    int    `json:"slides"`
	Theme     string `json:"theme"`
	UpdatedAt int64  `json:"updated_at"`
	CreatedAt int64  `json:"created_at"`
	Archived  bool   `json:"archived"`
	Live      bool   `json:"live"`
	Online    int    `json:"online"`
	// FolderID is the caller's folder for the presentation ("" = unfiled).
	FolderID string   `json:"folder_id,omitempty"`
	Tags     []string `json:"tags"`
	// Set for presentations shared with the caller (scope=shared).
	Access     string `json:"access,omitempty"`
	OwnerEmail string `json:"owner_email,omitempty"`
	OwnerName  string `json:"owner_name,omitempty"`
	// Next is the presentation's open or next scheduled occurrence.
	Next *nextStart `json:"next,omitempty"`
	// Runs is how many times the presentation was run: the number of
	// sessions in its session history (live runs; rehearsals and demos
	// never count). See store.PresentationCounts.
	Runs int `json:"runs"`
	// SharedUsers and SharedGroups are set on lists of presentations the
	// caller owns (or, for scope=all, may manage): how many people and
	// groups each is shared with.
	SharedUsers  int `json:"shared_users,omitempty"`
	SharedGroups int `json:"shared_groups,omitempty"`
}

// addCounts fills in the run counts of a list and, with shares, how many
// people and groups each presentation is shared with (best effort: the
// list is still useful without them).
func (s *Server) addCounts(ctx context.Context, out []presSummary, shares bool) {
	ids := make([]string, len(out))
	for i := range out {
		ids[i] = out[i].ID
	}
	counts, err := s.store.PresentationCounts(ctx, ids)
	if err != nil {
		s.log.Warn("listing presentation counts failed", "err", err)
		return
	}
	for i := range out {
		c := counts[out[i].ID]
		out[i].Runs = c.Runs
		if shares {
			out[i].SharedUsers, out[i].SharedGroups = c.SharedUsers, c.SharedGroups
		}
	}
}

// nextStart is a scheduled start shown on the dashboard.
type nextStart struct {
	StartsAt int64  `json:"starts_at"`
	EndsAt   int64  `json:"ends_at,omitempty"`
	Status   string `json:"status"`
}

// addNextStarts fills in the scheduled starts of a list (best effort: the
// list is still useful without them).
func (s *Server) addNextStarts(ctx context.Context, out []presSummary) {
	ids := make([]string, len(out))
	for i := range out {
		ids[i] = out[i].ID
	}
	cur, err := s.store.CurrentOccurrences(ctx, ids)
	if err != nil {
		s.log.Warn("listing scheduled starts failed", "err", err)
		return
	}
	for i := range out {
		if o, ok := cur[out[i].ID]; ok {
			st := "upcoming"
			if o.Status != store.OccScheduled {
				st = "open"
			}
			out[i].Next = &nextStart{StartsAt: o.StartsAt, EndsAt: o.EndsAt, Status: st}
		}
	}
}

func (s *Server) handleListPresentations(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("scope") == "shared" {
		s.handleListShared(w, r)
		return
	}
	u := principalFrom(r.Context()).user
	owner := listOwner(r)
	filter, err := parseListFilter(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	list, err := s.store.ListPresentations(r.Context(), owner)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	live := map[string]live.ActiveSummary{}
	for _, a := range s.live.Sessions() {
		live[a.PresentationID] = a
	}
	out := make([]presSummary, 0, len(list))
	for _, p := range list {
		a := live[p.ID]
		out = append(out, presSummary{ID: p.ID, Title: p.Title, Code: p.Code, OwnerID: p.OwnerID, Slides: len(p.Slides),
			Theme: p.Settings.Theme, UpdatedAt: p.UpdatedAt, CreatedAt: p.CreatedAt, Archived: p.Archived, Live: a.Active, Online: a.Online})
	}
	if out, err = s.organise(r.Context(), u.ID, owner, out, filter); err != nil {
		s.fail(w, r, err)
		return
	}
	s.addNextStarts(r.Context(), out)
	s.addCounts(r.Context(), out, true)
	writeJSON(w, http.StatusOK, out)
}

// defaultPresentation is what "New presentation" creates: one multiple
// choice question ready to edit, so a presenter reaches a first question in
// seconds.
func (s *Server) defaultPresentation(title, lang string) *model.Presentation {
	p := &model.Presentation{Title: title}
	p.Settings = model.Settings{Theme: s.cfg().Branding.DefaultTheme, Font: s.cfg().Branding.DefaultFont, Language: lang,
		QAEnabled: true, ShowJoinBar: true, Reactions: true}
	return p
}

func (s *Server) createPresentation(w http.ResponseWriter, r *http.Request, p *model.Presentation, action string, after ...func(*model.Presentation) error) {
	if s.insertPresentation(w, r, p, action, after...) {
		writeJSON(w, http.StatusCreated, p)
	}
}

// insertPresentation validates and stores a new presentation for the
// caller; on failure it has answered the request and returns false.
func (s *Server) insertPresentation(w http.ResponseWriter, r *http.Request, p *model.Presentation, action string, after ...func(*model.Presentation) error) bool {
	u := principalFrom(r.Context()).user
	p.ID, p.OwnerID = model.NewID(), u.ID
	if !model.ValidBackgroundRef(p.Settings.Background) {
		p.Settings.Background = ""
	}
	if err := model.Normalize(p); err != nil {
		s.fail(w, r, err)
		return false
	}
	if err := s.checkVideoPolicy(p, nil); err != nil {
		s.fail(w, r, err)
		return false
	}
	if err := s.store.CreatePresentation(r.Context(), p, s.cfg().Live.CodeLength); err != nil {
		s.fail(w, r, err)
		return false
	}
	for _, fn := range after {
		if err := fn(p); err != nil {
			s.fail(w, r, err)
			return false
		}
	}
	s.audit(r.Context(), r, "", action, "presentation", p.ID, "success", map[string]any{"title": p.Title})
	return true
}

func (s *Server) handleCreatePresentation(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title    string `json:"title"`
		Language string `json:"language"`
		Template string `json:"template"`
	}
	if err := decode(w, r, 8192, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Template != "" {
		for _, t := range s.templates {
			if t.ID == in.Template {
				p := clonePres(t.Presentation)
				if in.Title != "" {
					p.Title = in.Title
				}
				s.createPresentation(w, r, p, "presentation.create")
				return
			}
		}
		writeErr(w, http.StatusNotFound, "not_found", "unknown template")
		return
	}
	lang := in.Language
	if lang == "" {
		lang = "en"
	}
	// The starter texts reach the audience if the presenter keeps them, so
	// they are in the presentation's (audience) language.
	title := textutil.Line(in.Title, model.MaxPresTitle)
	if title == "" {
		title = inLang(untitledPresentation, lang)
	}
	p := s.defaultPresentation(title, lang)
	opt := inLang(starterOption, lang)
	p.Slides = []model.Slide{{Type: model.MultipleChoice, Title: "",
		Options: []model.Option{{Label: fmt.Sprintf(opt, 1)}, {Label: fmt.Sprintf(opt, 2)}, {Label: fmt.Sprintf(opt, 3)}}}}
	// Normalize requires a title on questions; give the starter one a
	// localised placeholder the presenter overwrites.
	p.Slides[0].Title = inLang(starterQuestion, lang)
	s.createPresentation(w, r, p, "presentation.create")
}

// inLang returns a server-generated text in a language, or in English.
func inLang(m map[string]string, lang string) string {
	if v, ok := m[lang]; ok {
		return v
	}
	return m["en"]
}

var untitledPresentation = map[string]string{
	"en": "Untitled presentation",
	"sv": "Namnlös presentation",
	"nb": "Presentasjon uten tittel",
	"da": "Unavngiven præsentation",
	"fi": "Nimetön esitys",
}

var starterOption = map[string]string{
	"en": "Option %d",
	"sv": "Alternativ %d",
	"nb": "Alternativ %d",
	"da": "Mulighed %d",
	"fi": "Vaihtoehto %d",
}

var starterQuestion = map[string]string{
	"en": "What would you like to ask your audience?",
	"sv": "Vad vill du fråga din publik?",
	"nb": "Hva vil du spørre publikum om?",
	"da": "Hvad vil du spørge dit publikum om?",
	"fi": "Mitä haluat kysyä yleisöltäsi?",
}

func clonePres(p *model.Presentation) *model.Presentation {
	b, _ := json.Marshal(p)
	var c model.Presentation
	_ = json.Unmarshal(b, &c)
	// Slide ids only need to be unique within a presentation (all stored
	// results are keyed by presentation id too), so copies keep them; this
	// makes exported documents round-trip exactly.
	return &c
}

func (s *Server) handleGetPresentation(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActRead)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleDeletePresentation(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActDelete)
	if !ok || s.interceptPresentationDelete(w, r, p) {
		return
	}
	s.live.Flush()
	s.live.Discard(p.ID)
	if err := s.store.DeletePresentation(r.Context(), p.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "presentation.delete", "presentation", p.ID, "success", map[string]any{"title": p.Title})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDuplicate(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActRead)
	if !ok {
		return
	}
	c := clonePres(p)
	c.Title = textutil.Line("Copy of "+p.Title, model.MaxPresTitle)
	c.Archived = false
	uid := principalFrom(r.Context()).user.ID
	s.createPresentation(w, r, c, "presentation.duplicate", func(np *model.Presentation) error {
		return s.copyOrganisation(r.Context(), uid, p.ID, np.ID)
	})
}

// parseDocument accepts a presentation as JSON or YAML.
func parseDocument(ct string, body []byte) (*model.Presentation, error) {
	var p model.Presentation
	mt, _, _ := mime.ParseMediaType(ct)
	if mt == "application/json" || (mt == "" && bytes.HasPrefix(bytes.TrimSpace(body), []byte("{"))) {
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&p); err != nil {
			return nil, fmt.Errorf("%w: %s", errBadJSON, sanitizeJSONErr(err))
		}
		return &p, nil
	}
	// A built-in template's file carries a `template:` block (its
	// category and tags for the templates dialog); it is accepted and
	// ignored so the example files can be imported as they are.
	var doc struct {
		model.Presentation `yaml:",inline"`
		Template           map[string]any `yaml:"template"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(body))
	dec.KnownFields(true)
	if err := dec.Decode(&doc); err != nil {
		msg := err.Error()
		if len(msg) > 160 {
			msg = msg[:160]
		}
		return nil, fmt.Errorf("%w: %s", errBadJSON, msg)
	}
	p = doc.Presentation
	if err := model.CheckFxNumbers(&p); err != nil {
		return nil, err
	}
	return &p, nil
}

func readBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, error) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) {
		return nil, errBodyTooLarge
	}
	return b, err
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	body, err := readBody(w, r, MaxDocumentBytes)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var p *model.Presentation
	if isMarkdown(r) {
		p, err = parseMarkdownDocument(body)
	} else {
		p, err = parseDocument(r.Header.Get("Content-Type"), body)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p = clonePres(p)
	// References to other presentations that cannot be found here (an
	// export from another server or account) are kept as broken links,
	// with a warning, never dropped.
	warnings, err := s.linkWarnings(r.Context(), principalFrom(r.Context()).user, p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	imported := func(p *model.Presentation) error {
		s.snapshotQuietly(r.Context(), p, store.ReasonImport, p.OwnerID)
		return nil
	}
	if !s.insertPresentation(w, r, p, "presentation.import", imported) {
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		*model.Presentation
		Warnings []linkWarning `json:"warnings,omitempty"`
	}{p, warnings})
}

func (s *Server) handleExportDocument(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActRead)
	if !ok {
		return
	}
	name := safeFilename(p.Title)
	if f := r.URL.Query().Get("format"); export.IsDocumentFormat(f) && f != "md" {
		// The slides' content as a document or pictures.
		meta := export.TableMeta{Title: p.Title, Subtitle: export.TableSubtitle(p.Settings.Language, "content"), Settings: p.Settings, Now: s.now()}
		out, ok := s.renderDocument(w, r, export.ContentReport(meta, []*model.Presentation{p}, true), f)
		if ok {
			sendRendered(w, out, name)
		}
		return
	}
	if f := r.URL.Query().Get("format"); f == "md" || f == "markdown" {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.md"`)
		_, _ = w.Write(convert.MarshalMarkdown(p))
		return
	}
	if r.URL.Query().Get("format") == "json" {
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.json"`)
		writeJSON(w, http.StatusOK, p)
		return
	}
	b, err := yaml.Marshal(p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.yaml"`)
	_, _ = w.Write(b)
}

// safeFilename returns an ASCII file name for Content-Disposition.
func safeFilename(title string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(title) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == 'å' || r == 'ä' || r == 'æ':
			b.WriteRune('a')
		case r == 'ö' || r == 'ø':
			b.WriteRune('o')
		default:
			if b.Len() > 0 && !strings.HasSuffix(b.String(), "-") {
				b.WriteByte('-')
			}
		}
		if b.Len() >= 60 {
			break
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "presentation"
	}
	return out
}

// ---- live control ----

func (s *Server) handlePresenterStream(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok {
		return
	}
	src, err := s.live.Source(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.stream(w, r, src, live.AudiencePresenter)
}

func (s *Server) handleLiveSnapshot(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok {
		return
	}
	sess, err := s.live.Get(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, sess.Snapshot())
}

// allowEffectPlay rate-limits "Play effect now" per user on top of the
// session's own spacing (live.EffectPlayGapMs), and answers 429 when the
// user played too many.
func (s *Server) allowEffectPlay(w http.ResponseWriter, r *http.Request, c live.Control) bool {
	if c.Action != "effect_play" || s.d().lim.effectPlay.Allow(principalFrom(r.Context()).user.ID) {
		return true
	}
	writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many effects, wait a moment")
	return false
}

// auditedControls are presenter actions worth an audit record.
var auditedControls = map[string]bool{"start": true, "stop": true, "reset": true, "reset_all": true,
	"entry_status": true, "question_status": true, "question_delete": true, "hide_word": true, "show_word": true, "grade": true}

func (s *Server) handleControl(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok {
		return
	}
	var c live.Control
	if err := decode(w, r, 4096, &c); err != nil {
		s.fail(w, r, err)
		return
	}
	if !s.allowEffectPlay(w, r, c) {
		return
	}
	sess, err := s.live.Get(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := sess.Control(c); err != nil {
		s.fail(w, r, err)
		return
	}
	s.trackRun(r.Context(), r, p, sess, c.Action)
	if c.Action == "start" {
		// The deck as it was presented is kept in the version history.
		s.snapshotQuietly(r.Context(), p, store.ReasonSession, principalFrom(r.Context()).user.ID)
	}
	if c.Action == "stop" {
		// Ending the session sends quiz grades to linked LMS courses.
		s.ltiAutoGrades(r.Context(), r, p, sess, "session_end")
	}
	if auditedControls[c.Action] {
		details := map[string]any{"target": textutil.Line(c.Target, 64), "status": textutil.Line(c.Status, 16)}
		if c.Action == "grade" {
			// The comment is not logged: it may be personal feedback.
			details["slide"] = textutil.Line(c.Slide, 64)
			details["points"] = c.Points
		}
		s.audit(r.Context(), r, "", "live."+c.Action, "presentation", p.ID, "success", details)
	}
	writeJSON(w, http.StatusOK, sess.Snapshot())
}

// ---- results ----

type slideResults struct {
	Slide   model.Slide   `json:"slide"`
	Results *live.Results `json:"results"`
}

func (s *Server) collectResults(r *http.Request, p *model.Presentation) (*live.Session, map[string]*live.Results, []slideResults, error) {
	sess, err := s.live.Get(r.Context(), p.ID)
	if err != nil {
		return nil, nil, nil, err
	}
	byID, list := slideResultsOf(sess, p)
	return sess, byID, list, nil
}

// slideResultsOf returns the presenter-view results of every slide of p.
func slideResultsOf(sess *live.Session, p *model.Presentation) (map[string]*live.Results, []slideResults) {
	byID := map[string]*live.Results{}
	var list []slideResults
	for _, sl := range p.Slides {
		res, err := sess.ResultsFor(sl.ID)
		if err != nil {
			continue
		}
		byID[sl.ID] = res
		list = append(list, slideResults{Slide: sl, Results: res})
	}
	return byID, list
}

func (s *Server) handleResults(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActResults)
	if !ok {
		return
	}
	src, ok := s.resultsSource(w, r, p)
	if !ok {
		return
	}
	_, list := slideResultsOf(src.sess, p)
	snap := src.sess.Snapshot()
	out := map[string]any{"presentation": p, "slides": list, "questions": snap.Questions, "participants": snap.Participants}
	if ref := src.ref(); ref != nil {
		out["run"] = ref
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleExportResults(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActResults)
	if !ok {
		return
	}
	format := r.PathValue("format")
	if format != "csv" && format != "xlsx" && !export.IsDocumentFormat(format) {
		writeErr(w, http.StatusNotFound, "not_found", "unknown format")
		return
	}
	src, ok := s.resultsSource(w, r, p)
	if !ok {
		return
	}
	sess := src.sess
	byID, _ := slideResultsOf(sess, p)
	withSpread := r.URL.Query().Get("spread") == "1"
	if export.IsDocumentFormat(format) {
		s.writeReport(w, r, p, src, byID, format, withSpread)
		return
	}
	stored := src.stored
	if stored == nil {
		s.live.Flush()
		var err error
		if stored, err = s.store.LoadResults(r.Context(), p.ID); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	rounds := sess.State().Rounds
	sheets := export.Build(p, stored, rounds, byID)
	if paths, ok := export.PathSheet(p, stored, rounds); ok {
		sheets = append(sheets, paths)
	}
	members, standings := sess.TeamData()
	sheets = append(sheets, export.TeamSheets(p, stored, rounds, members, standings)...)
	if items := sess.Followup(); len(items) > 0 {
		sheets = append(sheets, export.FollowupSheet(s.followupRows(r.Context(), items)))
	}
	if withSpread {
		sheets = append(sheets, export.SpreadSheet(p, byID))
	}
	name := safeFilename(p.Title) + "-results" + src.fileSuffix() + "-" + s.now().UTC().Format("20060102")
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
	s.audit(r.Context(), r, "", "results.export", "presentation", p.ID, "success", src.auditDetail(map[string]any{"format": format, "spread": withSpread}))
	_, _ = w.Write(buf.Bytes())
}

func (s *Server) handleEraseResults(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActDelete)
	if !ok || s.interceptErase(w, r, p) {
		return
	}
	s.live.Flush()
	s.live.Discard(p.ID)
	if err := s.store.DeleteResults(r.Context(), p.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.shares.drop(p.ID)
	s.audit(r.Context(), r, "", "results.erase", "presentation", p.ID, "success", nil)
	w.WriteHeader(http.StatusNoContent)
}

// ---- conversion ----

func (s *Server) handleConvertSlides(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	opts := convert.SuggestOptions{Language: q.Get("language"), IncludeContent: q.Get("include_content") == "1",
		AddQA: q.Get("qa") != "0", AddRating: q.Get("rating") != "0"}
	if !validLang(opts.Language) {
		opts.Language = "en"
	}
	body, err := readBody(w, r, convert.MaxPPTXBytes)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	title := textutil.Line(q.Get("title"), 120)
	var src []convert.SourceSlide
	if bytes.HasPrefix(body, []byte("PK\x03\x04")) {
		src, err = convert.ParsePPTX(body)
	} else {
		src, err = convert.ParseOutline(string(body))
	}
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "unsupported", err.Error())
		return
	}
	if title == "" {
		title = src[0].Title
	}
	images := s.storeSlideImages(r, src, opts.IncludeContent)
	p := convert.Suggest(title, src, opts)
	if err := model.Normalize(p); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"source": src, "presentation": p, "images": images})
}

func validLang(l string) bool {
	for _, x := range model.Langs {
		if x == l {
			return true
		}
	}
	return false
}

func (s *Server) handleConvertTranscript(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title    string `json:"title"`
		Text     string `json:"text"`
		Language string `json:"language"`
	}
	if err := decode(w, r, convert.MaxOutlineBytes, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !validLang(in.Language) {
		in.Language = "en"
	}
	lines := convert.SplitTranscript(in.Text)
	if len(lines) == 0 {
		writeErr(w, http.StatusUnprocessableEntity, "empty", "paste a conversation first")
		return
	}
	title := textutil.Line(in.Title, 120)
	if title == "" {
		title = time.Now().Format("2006-01-02")
	}
	p := convert.Summarize(title, lines, nil, in.Language)
	if err := model.Normalize(p); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"themes": convert.Themes(lines, 8), "presentation": p})
}

// handleRecap turns a presentation's open answers and Q&A into a recap
// presentation draft.
func (s *Server) handleRecap(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActResults)
	if !ok {
		return
	}
	sess, err := s.live.Get(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var top []string
	for _, q := range sess.Snapshot().Questions {
		if q.Status != store.StatusHidden && q.Status != store.StatusPending {
			top = append(top, q.Body)
		}
	}
	texts := sess.Transcript()
	rp := convert.Summarize(p.Title, texts, top, p.Settings.Language)
	rp.Settings.Theme = p.Settings.Theme
	if err := model.Normalize(rp); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"themes": convert.Themes(texts, 8), "presentation": rp})
}

// templateOut is a built-in template as the templates dialog gets it: the
// presentation, its declared metadata and the facets derived from it.
type templateOut struct {
	Template
	Facets model.TemplateFacets `json:"facets"`
}

func (s *Server) handleTemplates(w http.ResponseWriter, r *http.Request) {
	out := make([]templateOut, 0, len(s.templates))
	for _, t := range s.templates {
		if t.Presentation == nil {
			continue
		}
		m := t.Meta
		if m.Tags == nil {
			m.Tags = []string{}
		}
		if m.Category == "" {
			m.Category = "other"
		}
		t.Meta = m
		out = append(out, templateOut{Template: t, Facets: model.Facets(t.Presentation, m.Minutes)})
	}
	writeJSON(w, http.StatusOK, out)
}
