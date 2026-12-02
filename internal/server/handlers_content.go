package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/slides"
	"github.com/rom/plenum/internal/store"
)

// loadPresentation fetches a presentation and enforces ownership.
func (s *Server) loadPresentation(w http.ResponseWriter, r *http.Request) (*store.Presentation, bool) {
	p, err := s.store.PresentationByID(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "presentation not found")
		return nil, false
	}
	pr := principal(r)
	if p.OwnerID != pr.User.ID && !auth.Can(pr.User.Role, auth.PermPresentationAll) {
		// 404 rather than 403: do not reveal that the ID exists (IDOR hardening).
		s.audit(r, "authz.denied", "presentation", p.ID, "denied", nil)
		writeError(w, http.StatusNotFound, "presentation not found")
		return nil, false
	}
	return p, true
}

func (s *Server) handleSlideTypes(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, slides.Types)
}

func (s *Server) handleListPresentations(w http.ResponseWriter, r *http.Request) {
	pr := principal(r)
	owner := pr.User.ID
	if r.URL.Query().Get("all") == "1" && auth.Can(pr.User.Role, auth.PermPresentationAll) {
		owner = ""
	}
	list, err := s.store.ListPresentations(r.Context(), owner)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not list presentations")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

type presentationInput struct {
	Title    string          `json:"title"`
	ThemeID  string          `json:"theme_id"`
	Settings json.RawMessage `json:"settings"`
}

func (s *Server) validThemeFor(ctx context.Context, themeID, userID string) bool {
	if themeID == "" {
		return true
	}
	t, err := s.store.ThemeByID(ctx, themeID)
	return err == nil && (t.OwnerID == "" || t.OwnerID == userID)
}

func (s *Server) handleCreatePresentation(w http.ResponseWriter, r *http.Request) {
	var in presentationInput
	if err := s.decode(w, r, &in); err != nil {
		s.badRequest(w, err)
		return
	}
	pr := principal(r)
	in.Title = slides.CleanText(in.Title, 200)
	if in.Title == "" {
		in.Title = "Untitled presentation"
	}
	if in.ThemeID == "" {
		in.ThemeID = "builtin-aurora"
	}
	if !s.validThemeFor(r.Context(), in.ThemeID, pr.User.ID) {
		writeError(w, http.StatusBadRequest, "unknown theme")
		return
	}
	settings, err := slides.NormalizeSettings(in.Settings)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	p := &store.Presentation{OwnerID: pr.User.ID, Title: in.Title, ThemeID: in.ThemeID, Settings: settings}
	if err := s.store.CreatePresentation(r.Context(), p); err != nil {
		writeError(w, http.StatusInternalServerError, "could not create presentation")
		return
	}
	// Good defaults: start with a poll so the first question takes seconds (DP-5).
	cfg, _ := slides.Normalize(slides.TypeMultipleChoice, json.RawMessage(`{"title":"","options":[{"label":""},{"label":""},{"label":""}]}`))
	_ = s.store.CreateSlide(r.Context(), &store.Slide{PresentationID: p.ID, Position: -1, Type: slides.TypeMultipleChoice, Config: cfg})
	s.audit(r, "presentation.create", "presentation", p.ID, "success", nil)
	s.writePresentation(w, r, p, http.StatusCreated)
}

func (s *Server) writePresentation(w http.ResponseWriter, r *http.Request, p *store.Presentation, status int) {
	sl, err := s.store.Slides(r.Context(), p.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load slides")
		return
	}
	full, err := s.store.PresentationByID(r.Context(), p.ID)
	if err == nil {
		p = full
	}
	p.Slides = sl
	writeJSON(w, status, p)
}

func (s *Server) handleGetPresentation(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPresentation(w, r)
	if !ok {
		return
	}
	s.writePresentation(w, r, p, http.StatusOK)
}

func (s *Server) handleUpdatePresentation(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPresentation(w, r)
	if !ok {
		return
	}
	var in presentationInput
	if err := s.decode(w, r, &in); err != nil {
		s.badRequest(w, err)
		return
	}
	if t := slides.CleanText(in.Title, 200); t != "" {
		p.Title = t
	}
	if in.ThemeID != "" {
		if !s.validThemeFor(r.Context(), in.ThemeID, p.OwnerID) {
			writeError(w, http.StatusBadRequest, "unknown theme")
			return
		}
		p.ThemeID = in.ThemeID
	}
	if len(in.Settings) > 0 {
		st, err := slides.NormalizeSettings(in.Settings)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		p.Settings = st
	}
	if err := s.store.UpdatePresentation(r.Context(), p); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save presentation")
		return
	}
	s.engine.ReloadPresentation(r.Context(), p.ID)
	s.writePresentation(w, r, p, http.StatusOK)
}

func (s *Server) handleDeletePresentation(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPresentation(w, r)
	if !ok {
		return
	}
	sessions, _ := s.store.ListLiveSessions(r.Context(), p.ID, "", "active")
	for _, ls := range sessions {
		_ = s.engine.End(r.Context(), ls.ID)
	}
	if err := s.store.DeletePresentation(r.Context(), p.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not delete presentation")
		return
	}
	s.audit(r, "presentation.delete", "presentation", p.ID, "success", map[string]any{"title": p.Title})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// createFromDeck stores a parsed deck as a new presentation owned by the caller.
func (s *Server) createFromDeck(ctx context.Context, ownerID string, d *slides.Deck) (*store.Presentation, error) {
	theme := "builtin-aurora"
	if d.Theme != "" {
		if _, ok := slides.BuiltinThemes[d.Theme]; ok {
			theme = "builtin-" + d.Theme
		} else if s.validThemeFor(ctx, d.Theme, ownerID) {
			theme = d.Theme
		}
	}
	settings := d.Settings
	if len(settings) == 0 {
		settings = json.RawMessage(`{}`)
	}
	p := &store.Presentation{OwnerID: ownerID, Title: d.Title, ThemeID: theme, Settings: settings}
	if err := s.store.CreatePresentation(ctx, p); err != nil {
		return nil, err
	}
	for i, sl := range d.Slides {
		if err := s.store.CreateSlide(ctx, &store.Slide{PresentationID: p.ID, Position: i, Type: sl.Type, Config: sl.Config}); err != nil {
			return nil, err
		}
	}
	return p, nil
}

func (s *Server) handleImportPresentation(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, slides.MaxDeckBytes))
	if err != nil {
		s.badRequest(w, err)
		return
	}
	d, err := slides.ParseDeck(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, trimErr(err))
		return
	}
	p, err := s.createFromDeck(r.Context(), principal(r).User.ID, d)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not import presentation")
		return
	}
	s.audit(r, "presentation.import", "presentation", p.ID, "success", map[string]any{"slides": len(d.Slides)})
	s.writePresentation(w, r, p, http.StatusCreated)
}

// deckOf converts a stored presentation into the portable format.
func (s *Server) deckOf(ctx context.Context, p *store.Presentation) (*slides.Deck, error) {
	sl, err := s.store.Slides(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	d := &slides.Deck{Title: p.Title, Theme: strings.TrimPrefix(p.ThemeID, "builtin-"), Settings: p.Settings}
	for _, x := range sl {
		d.Slides = append(d.Slides, slides.DeckSlide{Type: x.Type, Config: x.Config})
	}
	return d, nil
}

func (s *Server) handleExportPresentation(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPresentation(w, r)
	if !ok {
		return
	}
	d, err := s.deckOf(r.Context(), p)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not export")
		return
	}
	y, err := d.MarshalYAML()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not export")
		return
	}
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.yaml"`, safeFilename(p.Title)))
	_, _ = w.Write(y)
}

func safeFilename(s string) string {
	s = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, s)
	s = strings.Trim(s, "-")
	if s == "" || len(s) > 80 {
		if len(s) > 80 {
			return s[:80]
		}
		return "plenum"
	}
	return s
}

func (s *Server) handleDuplicatePresentation(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPresentation(w, r)
	if !ok {
		return
	}
	d, err := s.deckOf(r.Context(), p)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not duplicate")
		return
	}
	d.Title = slides.CleanText(p.Title+" (copy)", 200)
	d.Theme = p.ThemeID
	np, err := s.createFromDeck(r.Context(), principal(r).User.ID, d)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not duplicate")
		return
	}
	s.audit(r, "presentation.duplicate", "presentation", np.ID, "success", map[string]any{"source": p.ID})
	s.writePresentation(w, r, np, http.StatusCreated)
}

type slideInput struct {
	Type     string          `json:"type"`
	Config   json.RawMessage `json:"config"`
	Position *int            `json:"position"`
}

func (s *Server) handleCreateSlide(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPresentation(w, r)
	if !ok {
		return
	}
	var in slideInput
	if err := s.decode(w, r, &in); err != nil {
		s.badRequest(w, err)
		return
	}
	if p.SlideCount >= slides.MaxDeckSlides {
		writeError(w, http.StatusBadRequest, "too many slides")
		return
	}
	cfg, err := slides.Normalize(in.Type, in.Config)
	if err != nil {
		writeError(w, http.StatusBadRequest, trimErr(err))
		return
	}
	pos := -1
	if in.Position != nil && *in.Position >= 0 && *in.Position <= p.SlideCount {
		pos = *in.Position
	}
	sl := &store.Slide{PresentationID: p.ID, Position: pos, Type: in.Type, Config: cfg}
	if err := s.store.CreateSlide(r.Context(), sl); err != nil {
		writeError(w, http.StatusInternalServerError, "could not create slide")
		return
	}
	s.engine.ReloadPresentation(r.Context(), p.ID)
	writeJSON(w, http.StatusCreated, sl)
}

func (s *Server) loadSlide(w http.ResponseWriter, r *http.Request, p *store.Presentation) (*store.Slide, bool) {
	sl, err := s.store.SlideByID(r.Context(), r.PathValue("sid"))
	if err != nil || sl.PresentationID != p.ID {
		writeError(w, http.StatusNotFound, "slide not found")
		return nil, false
	}
	return sl, true
}

func (s *Server) handleUpdateSlide(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPresentation(w, r)
	if !ok {
		return
	}
	sl, ok := s.loadSlide(w, r, p)
	if !ok {
		return
	}
	var in slideInput
	if err := s.decode(w, r, &in); err != nil {
		s.badRequest(w, err)
		return
	}
	if in.Type == "" {
		in.Type = sl.Type
	}
	cfg, err := slides.Normalize(in.Type, in.Config)
	if err != nil {
		writeError(w, http.StatusBadRequest, trimErr(err))
		return
	}
	sl.Type, sl.Config = in.Type, cfg
	if err := s.store.UpdateSlide(r.Context(), sl); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save slide")
		return
	}
	s.engine.ReloadPresentation(r.Context(), p.ID)
	writeJSON(w, http.StatusOK, sl)
}

func (s *Server) handleDeleteSlide(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPresentation(w, r)
	if !ok {
		return
	}
	sl, ok := s.loadSlide(w, r, p)
	if !ok {
		return
	}
	if err := s.store.DeleteSlide(r.Context(), sl); err != nil {
		writeError(w, http.StatusInternalServerError, "could not delete slide")
		return
	}
	s.engine.ReloadPresentation(r.Context(), p.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDuplicateSlide(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPresentation(w, r)
	if !ok {
		return
	}
	sl, ok := s.loadSlide(w, r, p)
	if !ok {
		return
	}
	if p.SlideCount >= slides.MaxDeckSlides {
		writeError(w, http.StatusBadRequest, "too many slides")
		return
	}
	cp := &store.Slide{PresentationID: p.ID, Position: sl.Position + 1, Type: sl.Type, Config: sl.Config}
	if err := s.store.CreateSlide(r.Context(), cp); err != nil {
		writeError(w, http.StatusInternalServerError, "could not duplicate slide")
		return
	}
	s.engine.ReloadPresentation(r.Context(), p.ID)
	writeJSON(w, http.StatusCreated, cp)
}

func (s *Server) handleReorderSlides(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPresentation(w, r)
	if !ok {
		return
	}
	var in struct {
		IDs []string `json:"ids"`
	}
	if err := s.decode(w, r, &in); err != nil {
		s.badRequest(w, err)
		return
	}
	current, err := s.store.Slides(r.Context(), p.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load slides")
		return
	}
	if len(in.IDs) != len(current) {
		writeError(w, http.StatusBadRequest, "ids must list every slide exactly once")
		return
	}
	have := map[string]bool{}
	for _, c := range current {
		have[c.ID] = true
	}
	seen := map[string]bool{}
	for _, id := range in.IDs {
		if !have[id] || seen[id] {
			writeError(w, http.StatusBadRequest, "ids must list every slide exactly once")
			return
		}
		seen[id] = true
	}
	if err := s.store.ReorderSlides(r.Context(), p.ID, in.IDs); err != nil {
		writeError(w, http.StatusInternalServerError, "could not reorder")
		return
	}
	s.engine.ReloadPresentation(r.Context(), p.ID)
	s.writePresentation(w, r, p, http.StatusOK)
}

// --- templates & generators ---

func (s *Server) handleTemplates(w http.ResponseWriter, r *http.Request) {
	ts, err := slides.Templates()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "templates unavailable")
		return
	}
	writeJSON(w, http.StatusOK, ts)
}

func (s *Server) handleUseTemplate(w http.ResponseWriter, r *http.Request) {
	t, err := slides.TemplateByKey(r.PathValue("key"))
	if err != nil {
		writeError(w, http.StatusNotFound, "template not found")
		return
	}
	p, err := s.createFromDeck(r.Context(), principal(r).User.ID, t.Deck())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create presentation")
		return
	}
	s.audit(r, "presentation.create", "presentation", p.ID, "success", map[string]any{"template": t.Key})
	s.writePresentation(w, r, p, http.StatusCreated)
}

func (s *Server) handleGenerateOutline(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title string `json:"title"`
		Text  string `json:"text"`
		Mode  string `json:"mode"`
	}
	if err := s.decode(w, r, &in); err != nil {
		s.badRequest(w, err)
		return
	}
	mode := slides.GenerateMode(in.Mode)
	switch mode {
	case "":
		mode = slides.ModeMixed
	case slides.ModeMixed, slides.ModeQuiz, slides.ModePoll:
	default:
		writeError(w, http.StatusBadRequest, "mode must be mixed, quiz or poll")
		return
	}
	d, err := slides.FromOutline(in.Title, slides.ParseOutline(in.Text), mode)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.saveGenerated(w, r, d, "outline")
}

func (s *Server) saveGenerated(w http.ResponseWriter, r *http.Request, d *slides.Deck, source string) {
	if r.URL.Query().Get("preview") == "1" {
		writeJSON(w, http.StatusOK, d)
		return
	}
	p, err := s.createFromDeck(r.Context(), principal(r).User.ID, d)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create presentation")
		return
	}
	s.audit(r, "presentation.generate", "presentation", p.ID, "success", map[string]any{"source": source, "slides": len(d.Slides)})
	s.writePresentation(w, r, p, http.StatusCreated)
}

func (s *Server) handleGeneratePPTX(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.Storage.MaxUploadBytes*4)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		s.badRequest(w, err)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	f, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "upload a .pptx file in field 'file'")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		s.badRequest(w, err)
		return
	}
	outline, err := slides.ParsePPTX(data)
	if err != nil {
		writeError(w, http.StatusBadRequest, trimErr(err))
		return
	}
	mode := slides.GenerateMode(r.FormValue("mode"))
	if mode != slides.ModeQuiz && mode != slides.ModePoll {
		mode = slides.ModeMixed
	}
	d, err := slides.FromOutline(r.FormValue("title"), outline, mode)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.saveGenerated(w, r, d, "pptx")
}

func (s *Server) handleGenerateConversation(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title string `json:"title"`
		Text  string `json:"text"`
	}
	if err := s.decode(w, r, &in); err != nil {
		s.badRequest(w, err)
		return
	}
	d, err := slides.FromConversation(in.Title, slides.ParseConversation(in.Text))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.saveGenerated(w, r, d, "conversation")
}

// --- themes ---

func (s *Server) handleListThemes(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListThemes(r.Context(), principal(r).User.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not list themes")
		return
	}
	order := map[string]int{}
	for i, k := range slides.BuiltinThemeOrder {
		order["builtin-"+k] = i + 1
	}
	for _, t := range list {
		t.Builtin = strings.HasPrefix(t.ID, "builtin-")
	}
	// Builtins first in curated order, then custom themes by name.
	sortThemes(list, order)
	writeJSON(w, http.StatusOK, list)
}

func sortThemes(list []*store.Theme, order map[string]int) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && themeLess(list[j], list[j-1], order); j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

func themeLess(a, b *store.Theme, order map[string]int) bool {
	oa, ob := order[a.ID], order[b.ID]
	switch {
	case oa > 0 && ob > 0:
		return oa < ob
	case oa > 0:
		return true
	case ob > 0:
		return false
	}
	return strings.ToLower(a.Name) < strings.ToLower(b.Name)
}

type themeInput struct {
	Name   string          `json:"name"`
	Config json.RawMessage `json:"config"`
	Shared bool            `json:"shared"`
}

func (s *Server) handleCreateTheme(w http.ResponseWriter, r *http.Request) {
	var in themeInput
	if err := s.decode(w, r, &in); err != nil {
		s.badRequest(w, err)
		return
	}
	pr := principal(r)
	cfg, err := slides.ValidateTheme(in.Config)
	if err != nil {
		writeError(w, http.StatusBadRequest, trimErr(err))
		return
	}
	name := slides.CleanText(in.Name, 80)
	if name == "" {
		name = "My theme"
	}
	owner := pr.User.ID
	if in.Shared {
		if !auth.Can(pr.User.Role, auth.PermThemeShared) {
			writeError(w, http.StatusForbidden, "only administrators can create shared themes")
			return
		}
		owner = ""
	}
	t := &store.Theme{OwnerID: owner, Name: name, Config: cfg}
	if err := s.store.CreateTheme(r.Context(), t); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save theme")
		return
	}
	s.audit(r, "theme.create", "theme", t.ID, "success", map[string]any{"shared": in.Shared})
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) loadEditableTheme(w http.ResponseWriter, r *http.Request) (*store.Theme, bool) {
	t, err := s.store.ThemeByID(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "theme not found")
		return nil, false
	}
	pr := principal(r)
	if strings.HasPrefix(t.ID, "builtin-") {
		writeError(w, http.StatusForbidden, "built-in themes cannot be changed; duplicate it instead")
		return nil, false
	}
	if t.OwnerID == "" && !auth.Can(pr.User.Role, auth.PermThemeShared) || t.OwnerID != "" && t.OwnerID != pr.User.ID {
		writeError(w, http.StatusNotFound, "theme not found")
		return nil, false
	}
	return t, true
}

func (s *Server) handleUpdateTheme(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadEditableTheme(w, r)
	if !ok {
		return
	}
	var in themeInput
	if err := s.decode(w, r, &in); err != nil {
		s.badRequest(w, err)
		return
	}
	cfg, err := slides.ValidateTheme(in.Config)
	if err != nil {
		writeError(w, http.StatusBadRequest, trimErr(err))
		return
	}
	if n := slides.CleanText(in.Name, 80); n != "" {
		t.Name = n
	}
	t.Config = cfg
	if err := s.store.UpdateTheme(r.Context(), t); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save theme")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) handleDeleteTheme(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadEditableTheme(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteTheme(r.Context(), t.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not delete theme")
		return
	}
	s.audit(r, "theme.delete", "theme", t.ID, "success", nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// --- assets ---

// sniffAsset detects the real content type from magic bytes; the
// client-supplied Content-Type is never trusted.
func sniffAsset(b []byte) (mime, kind string) {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png", "image"
	case bytes.HasPrefix(b, []byte("\xff\xd8\xff")):
		return "image/jpeg", "image"
	case bytes.HasPrefix(b, []byte("GIF87a")), bytes.HasPrefix(b, []byte("GIF89a")):
		return "image/gif", "image"
	case len(b) > 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp", "image"
	case bytes.HasPrefix(b, []byte("wOF2")):
		return "font/woff2", "font"
	case bytes.HasPrefix(b, []byte("wOFF")):
		return "font/woff", "font"
	case bytes.HasPrefix(b, []byte("\x00\x01\x00\x00")), bytes.HasPrefix(b, []byte("true")):
		return "font/ttf", "font"
	case bytes.HasPrefix(b, []byte("OTTO")):
		return "font/otf", "font"
	}
	return "", ""
}

func (s *Server) assetPath(id string) string {
	return filepath.Join(s.cfg.Storage.DataDir, "assets", id)
}

func (s *Server) handleUploadAsset(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.Storage.MaxUploadBytes+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		s.badRequest(w, err)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	f, hdr, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "missing file")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, s.cfg.Storage.MaxUploadBytes+1))
	if err != nil {
		s.badRequest(w, err)
		return
	}
	if int64(len(data)) > s.cfg.Storage.MaxUploadBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "file too large")
		return
	}
	mime, kind := sniffAsset(data)
	allowed := false
	for _, t := range s.cfg.Storage.AllowedTypes {
		if t == mime {
			allowed = true
		}
	}
	if mime == "" || !allowed {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported file type (PNG, JPEG, GIF, WebP, WOFF/WOFF2, TTF, OTF)")
		return
	}
	sum := sha256.Sum256(data)
	a := &store.Asset{ID: store.NewID(), OwnerID: principal(r).User.ID, Kind: kind, Filename: slides.CleanText(filepath.Base(hdr.Filename), 200),
		MIME: mime, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
	if err := os.MkdirAll(filepath.Join(s.cfg.Storage.DataDir, "assets"), 0o750); err != nil {
		writeError(w, http.StatusInternalServerError, "storage unavailable")
		return
	}
	tmp := s.assetPath(a.ID) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o640); err != nil {
		writeError(w, http.StatusInternalServerError, "could not store file")
		return
	}
	if err := os.Rename(tmp, s.assetPath(a.ID)); err != nil {
		_ = os.Remove(tmp)
		writeError(w, http.StatusInternalServerError, "could not store file")
		return
	}
	if err := s.store.CreateAsset(r.Context(), a); err != nil {
		_ = os.Remove(s.assetPath(a.ID))
		writeError(w, http.StatusInternalServerError, "could not record file")
		return
	}
	a.URL = "/api/v1/assets/" + a.ID
	s.audit(r, "asset.upload", "asset", a.ID, "success", map[string]any{"mime": mime, "size": a.Size})
	writeJSON(w, http.StatusCreated, a)
}

func (s *Server) handleListAssets(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListAssets(r.Context(), principal(r).User.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not list assets")
		return
	}
	for _, a := range list {
		a.URL = "/api/v1/assets/" + a.ID
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleGetAsset(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if len(id) != 24 || strings.Trim(id, "0123456789abcdef") != "" {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	a, err := s.store.AssetByID(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	f, err := os.Open(s.assetPath(a.ID))
	if err != nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	defer f.Close()
	h := w.Header()
	h.Set("Content-Type", a.MIME)
	h.Set("Cache-Control", "public, max-age=86400")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cross-Origin-Resource-Policy", "same-site")
	h.Set("Content-Disposition", "inline")
	h.Set("ETag", `"`+a.SHA256[:32]+`"`)
	if a.Kind == "font" {
		h.Set("Access-Control-Allow-Origin", "*")
	}
	fi, _ := f.Stat()
	http.ServeContent(w, r, "", fi.ModTime(), f)
}

func (s *Server) handleDeleteAsset(w http.ResponseWriter, r *http.Request) {
	a, err := s.store.AssetByID(r.Context(), r.PathValue("id"))
	pr := principal(r)
	if err != nil || (a.OwnerID != pr.User.ID && !auth.Can(pr.User.Role, auth.PermPresentationAll)) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if err := s.store.DeleteAsset(r.Context(), a.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not delete")
		return
	}
	if err := os.Remove(s.assetPath(a.ID)); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.log.Warn("remove asset file", "err", err)
	}
	s.audit(r, "asset.delete", "asset", a.ID, "success", nil)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ImportDeck stores a parsed deck for a user (used by the CLI importer).
func (s *Server) ImportDeck(ctx context.Context, ownerID string, d *slides.Deck) (*store.Presentation, error) {
	return s.createFromDeck(ctx, ownerID, d)
}
