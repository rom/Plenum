package server

import (
	"context"
	"net/http"
	"strings"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/collab"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// The organisation's template gallery: presentations published as
// templates by people with the template.publish permission. A template is
// a snapshot of the presentation's title, settings and slides; it never
// contains participants, answers, Q&A or live state. Images are kept as
// references to the same uploaded media (served publicly by unguessable
// id), so nothing becomes readable that was not already.

// TemplateCategories are the gallery's categories (labels are translated
// by the web app).
var TemplateCategories = model.TemplateCategories

// Limits for gallery metadata.
const (
	MaxTemplateDescription = 1000
	MaxGalleryQuery        = 100
)

type gallerySummary struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Description   string   `json:"description"`
	Category      string   `json:"category"`
	Language      string   `json:"language"`
	Featured      bool     `json:"featured"`
	PublisherName string   `json:"publisher_name"`
	Mine          bool     `json:"mine"`
	CreatedAt     int64    `json:"created_at"`
	Slides        int      `json:"slides"`
	Theme         string   `json:"theme"`
	Font          string   `json:"font"`
	FirstSlide    string   `json:"first_slide"`
	Types         []string `json:"types"`
	// Tags and Facets feed the templates dialog's filters.
	Tags   []string             `json:"tags"`
	Facets model.TemplateFacets `json:"facets"`
}

func summarizeTemplate(t *store.OrgTemplate, me string) gallerySummary {
	p := t.Presentation
	g := gallerySummary{ID: t.ID, Title: t.Title, Description: t.Description, Category: t.Category, Language: t.Language,
		Featured: t.Featured, PublisherName: t.PublisherName, Mine: t.PublisherID == me, CreatedAt: t.CreatedAt,
		Slides: len(p.Slides), Theme: p.Settings.Theme, Font: p.Settings.Font, Types: []string{}, Tags: t.Tags, Facets: model.Facets(p, 0)}
	if g.Tags == nil {
		g.Tags = []string{}
	}
	if len(p.Slides) > 0 {
		g.FirstSlide = p.Slides[0].Title
	}
	seen := map[model.SlideType]bool{}
	for _, s := range p.Slides {
		if !seen[s.Type] && len(g.Types) < 5 {
			seen[s.Type] = true
			g.Types = append(g.Types, string(s.Type))
		}
	}
	return g
}

func validCategory(c string) bool { return model.ValidTemplateCategory(c) }

// matchesQuery is a case-insensitive search in title, description,
// publisher and the first slide.
func matchesQuery(g gallerySummary, q string) bool {
	if q == "" {
		return true
	}
	hay := strings.ToLower(g.Title + "\n" + g.Description + "\n" + g.PublisherName + "\n" + g.FirstSlide + "\n" + strings.Join(g.Tags, " "))
	for _, w := range strings.Fields(strings.ToLower(q)) {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}

func (s *Server) handleListGallery(w http.ResponseWriter, r *http.Request) {
	u := principalFrom(r.Context()).user
	q := r.URL.Query()
	query := textutil.Line(q.Get("q"), MaxGalleryQuery)
	cat, lang := q.Get("category"), q.Get("language")
	list, err := s.store.ListOrgTemplates(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]gallerySummary, 0, len(list))
	for _, t := range list {
		g := summarizeTemplate(t, u.ID)
		if (cat != "" && g.Category != cat) || (lang != "" && g.Language != lang) || !matchesQuery(g, query) {
			continue
		}
		out = append(out, g)
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": out, "categories": TemplateCategories, "languages": model.Langs,
		"can_publish": s.d().rbac.Can(u.Role, auth.PermTemplatePublish), "can_manage": s.d().rbac.Can(u.Role, auth.PermTemplateManage)})
}

// checkMedia makes sure every uploaded image a template refers to exists,
// so the gallery never offers broken templates.
func (s *Server) checkMedia(ctx context.Context, p *model.Presentation) error {
	refs := []string{p.Settings.Background, p.Settings.Logo}
	for _, sl := range p.Slides {
		refs = append(refs, sl.Image, sl.Background)
		for _, o := range sl.Options {
			refs = append(refs, o.Image)
		}
	}
	refs = append(refs, p.SoundRefs()...)
	for _, ref := range refs {
		id, ok := strings.CutPrefix(ref, "/media/")
		if !ok {
			continue
		}
		exists, err := s.store.MediaExists(ctx, id)
		if err != nil {
			return err
		}
		if !exists {
			return &model.ValidationError{Field: "media", Message: "an image in this presentation no longer exists; replace it first"}
		}
	}
	return nil
}

// handlePublishTemplate publishes a snapshot of a presentation to the
// gallery. It needs the template.publish permission and the right to share
// the presentation (owner, co-owner or administrator): publishing makes it
// visible to everybody in the organisation.
func (s *Server) handlePublishTemplate(w http.ResponseWriter, r *http.Request) {
	u := principalFrom(r.Context()).user
	if !s.d().rbac.Can(u.Role, auth.PermTemplatePublish) {
		s.audit(r.Context(), r, "", "access.denied", "permission", string(auth.PermTemplatePublish), "denied", nil)
		writeErr(w, http.StatusForbidden, "forbidden", "you do not have permission to do this")
		return
	}
	p, ok := s.loadPres(w, r, auth.ActShare)
	if !ok {
		return
	}
	var in struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Category    string `json:"category"`
		Language    string `json:"language"`
	}
	if err := decode(w, r, 8192, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	title := textutil.Line(in.Title, model.MaxPresTitle)
	if title == "" {
		title = p.Title
	}
	if in.Language == "" {
		in.Language = p.Settings.Language
	}
	switch {
	case !validCategory(in.Category):
		s.fail(w, r, &model.ValidationError{Field: "category", Message: "choose a category"})
		return
	case !validLang(in.Language):
		s.fail(w, r, &model.ValidationError{Field: "language", Message: "unknown language"})
		return
	case len(p.Slides) == 0:
		s.fail(w, r, &model.ValidationError{Field: "slides", Message: "add a slide first"})
		return
	}
	if err := s.checkMedia(r.Context(), p); err != nil {
		s.fail(w, r, err)
		return
	}
	if n, err := s.store.CountOrgTemplates(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	} else if n >= store.MaxOrgTemplates {
		writeErr(w, http.StatusConflict, "limit", "the gallery is full; unpublish old templates first")
		return
	}
	snap := collab.Clone(p)
	snap.Title = title
	t := &store.OrgTemplate{ID: model.NewID(), SourceID: p.ID, PublisherID: u.ID, PublisherName: displayName(u), Title: title,
		Description: textutil.Block(in.Description, MaxTemplateDescription), Category: in.Category, Language: in.Language,
		Presentation: &model.Presentation{Title: snap.Title, Settings: snap.Settings, Slides: snap.Slides}}
	if err := s.store.CreateOrgTemplate(r.Context(), t); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "template.publish", "template", t.ID, "success",
		map[string]any{"presentation_id": p.ID, "title": t.Title, "category": t.Category})
	// The deck as it was published is kept in its version history.
	s.snapshotQuietly(r.Context(), p, store.ReasonTemplate, u.ID)
	writeJSON(w, http.StatusCreated, summarizeTemplate(t, u.ID))
}

func (s *Server) loadTemplate(w http.ResponseWriter, r *http.Request) (*store.OrgTemplate, bool) {
	id := r.PathValue("tid")
	if !model.ValidID(id) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return nil, false
	}
	t, err := s.store.GetOrgTemplate(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	return t, true
}

// handleUseTemplate creates a new presentation of the caller from a
// gallery template.
func (s *Server) handleUseTemplate(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadTemplate(w, r)
	if !ok {
		return
	}
	var in struct {
		Title string `json:"title"`
	}
	if err := decode(w, r, 2048, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	p := collab.Clone(t.Presentation)
	if title := textutil.Line(in.Title, model.MaxPresTitle); title != "" {
		p.Title = title
	}
	p.Archived, p.Revision, p.Collab = false, 0, nil
	s.audit(r.Context(), r, "", "template.use", "template", t.ID, "success", map[string]any{"title": t.Title})
	s.createPresentation(w, r, p, "presentation.create")
}

// handleFeatureTemplate features or unfeatures a template (template.manage).
func (s *Server) handleFeatureTemplate(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadTemplate(w, r)
	if !ok {
		return
	}
	var in struct {
		Featured bool `json:"featured"`
	}
	if err := decode(w, r, 256, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.SetOrgTemplateFeatured(r.Context(), t.ID, in.Featured); err != nil {
		s.fail(w, r, err)
		return
	}
	t.Featured = in.Featured
	action := "template.feature"
	if !in.Featured {
		action = "template.unfeature"
	}
	s.audit(r.Context(), r, "", action, "template", t.ID, "success", map[string]any{"title": t.Title})
	writeJSON(w, http.StatusOK, summarizeTemplate(t, principalFrom(r.Context()).user.ID))
}

// handleUnpublishTemplate removes a template: managers may remove any,
// publishers their own (while they still may publish). For anybody else
// the template does not exist.
func (s *Server) handleUnpublishTemplate(w http.ResponseWriter, r *http.Request) {
	u := principalFrom(r.Context()).user
	t, ok := s.loadTemplate(w, r)
	if !ok {
		return
	}
	own := t.PublisherID == u.ID && s.d().rbac.Can(u.Role, auth.PermTemplatePublish)
	if !own && !s.d().rbac.Can(u.Role, auth.PermTemplateManage) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	if err := s.store.DeleteOrgTemplate(r.Context(), t.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "template.unpublish", "template", t.ID, "success", map[string]any{"title": t.Title, "own": own})
	w.WriteHeader(http.StatusNoContent)
}
