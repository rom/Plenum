package server

// The content catalogue: reusable questions, slides, quiz sets and
// templates with versions, review, search, statistics and provenance.
// Access decisions are made by internal/auth/catalogue.go; the handlers
// gather unit paths and permissions and answer 404 for items the caller
// may not see, exactly like presentations.

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/catalogue"
	"github.com/rom/plenum/internal/collab"
	"github.com/rom/plenum/internal/convert"
	"github.com/rom/plenum/internal/export"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// Limits of catalogue requests.
const (
	MaxCatalogueQuery  = 200
	MaxInsertItems     = 50
	MaxCatalogueImport = 2 << 20
	maxCatalogueMeta   = 16 << 10
)

// catalogueCtx is what the handlers know about the caller.
type catalogueCtx struct {
	user  *store.User
	actor auth.CatalogueActor
	tree  *unitTree
}

func (s *Server) catalogueCtx(ctx context.Context, u *store.User) (*catalogueCtx, error) {
	a := auth.CatalogueActor{Actor: auth.Actor{UserID: u.ID, Role: u.Role},
		PublishOrg: s.d().rbac.Can(u.Role, auth.PermTemplatePublish), ManageOrg: s.d().rbac.Can(u.Role, auth.PermTemplateManage),
		Reviewer: s.d().rbac.Can(u.Role, auth.PermCatalogueReview)}
	var err error
	if a.AdminUnits, err = s.store.AdminUnitsOf(ctx, u.ID); err != nil {
		return nil, err
	}
	tree, err := s.loadUnits(ctx)
	if err != nil {
		return nil, err
	}
	home, err := s.store.UserUnit(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	a.HomePath = tree.path(home)
	return &catalogueCtx{user: u, actor: a, tree: tree}, nil
}

func (c *catalogueCtx) ref(it *store.CatalogueItem) auth.CatalogueItem {
	ref := auth.CatalogueItem{Scope: it.Scope, OwnerID: it.OwnerID, Status: it.Status, Approved: it.ApprovedVersion > 0}
	if it.Scope == model.ScopeUnit {
		ref.UnitPath = c.tree.path(it.UnitID)
	}
	return ref
}

// visibleVersion is the version the caller reads: every version for
// those who see all, otherwise the approved one (0: none).
func (c *catalogueCtx) visibleVersion(it *store.CatalogueItem) int {
	if auth.CatalogueSeesAll(c.actor, c.ref(it)) {
		return it.Version
	}
	return it.ApprovedVersion
}

// manageUnits lists the units whose items the caller manages.
func (c *catalogueCtx) manageUnits() []string {
	if c.actor.Global() || len(c.actor.AdminUnits) == 0 {
		return nil
	}
	var out []string
	for _, u := range c.tree.list {
		if c.actor.InScope(c.tree.path(u.ID)) {
			out = append(out, u.ID)
		}
	}
	return out
}

// publishUnits lists the units the caller may publish to.
func (c *catalogueCtx) publishUnits() []store.Unit {
	out := []store.Unit{}
	for _, u := range c.tree.list {
		if auth.CanPublishCatalogue(c.actor, model.ScopeUnit, c.tree.path(u.ID)) {
			out = append(out, u)
		}
	}
	return out
}

func (s *Server) approvedOnly(context.Context) bool { return s.cfg().Catalogue.ApprovedOnly }

// catalogueSummary is an item as listed, with what the caller may do.
type catalogueSummary struct {
	*store.CatalogueItem
	Mine      bool `json:"mine"`
	CanManage bool `json:"can_manage"`
	CanReview bool `json:"can_review"`
	CanUse    bool `json:"can_use"`
	// Visible is the version the caller reads (and inserts).
	Visible int `json:"visible_version"`
	// Translations are the other language versions of the item that the
	// caller can see (items in the same translation group).
	Translations []translationRef `json:"translations,omitempty"`
}

// translationRef is another language version of an item.
type translationRef struct {
	ID       string `json:"id"`
	Language string `json:"language"`
	Title    string `json:"title"`
	CanUse   bool   `json:"can_use"`
}

// viewerQuery is a catalogue query with only the caller's access rules.
func (c *catalogueCtx) viewerQuery() store.CatalogueQuery {
	return store.CatalogueQuery{Viewer: c.user.ID, ReadUnits: c.actor.HomePath, ManageUnits: c.manageUnits(), AllUnits: c.actor.Global(),
		PublishOrg: c.actor.PublishOrg, ManageOrg: c.actor.ManageOrg, Reviewer: c.actor.Reviewer}
}

// addTranslations fills in the other language versions of the listed
// items, in one query.
func (s *Server) addTranslations(ctx context.Context, c *catalogueCtx, sums []catalogueSummary, approvedOnly bool) error {
	var groups []string
	for _, sum := range sums {
		if sum.TranslationGroup != "" {
			groups = append(groups, sum.TranslationGroup)
		}
	}
	if len(groups) == 0 {
		return nil
	}
	byGroup, err := s.store.Translations(ctx, c.viewerQuery(), groups)
	if err != nil {
		return err
	}
	for i := range sums {
		for _, t := range byGroup[sums[i].TranslationGroup] {
			if t.ID == sums[i].ID {
				continue
			}
			sums[i].Translations = append(sums[i].Translations, translationRef{ID: t.ID, Language: t.Language, Title: t.Title,
				CanUse: auth.CanUseCatalogue(c.actor, c.ref(t), approvedOnly) && c.usableVersion(t, approvedOnly) > 0})
		}
	}
	return nil
}

func (s *Server) summarize(c *catalogueCtx, it *store.CatalogueItem, approvedOnly bool) catalogueSummary {
	ref := c.ref(it)
	sum := catalogueSummary{CatalogueItem: it, Mine: it.OwnerID == c.user.ID, CanManage: auth.CanManageCatalogue(c.actor, ref),
		CanReview: auth.CanReviewCatalogue(c.actor, ref) && it.Status == model.StatusReview,
		CanUse:    auth.CanUseCatalogue(c.actor, ref, approvedOnly), Visible: c.visibleVersion(it)}
	if approvedOnly {
		sum.Visible = it.ApprovedVersion
	}
	return sum
}

// loadItem loads the item {cid} if the caller can see it.
func (s *Server) loadItem(w http.ResponseWriter, r *http.Request) (*catalogueCtx, *store.CatalogueItem, bool) {
	id := r.PathValue("cid")
	if !model.ValidID(id) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return nil, nil, false
	}
	c, err := s.catalogueCtx(r.Context(), principalFrom(r.Context()).user)
	if err != nil {
		s.fail(w, r, err)
		return nil, nil, false
	}
	it, err := s.store.GetCatalogueItem(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return nil, nil, false
	}
	if !auth.CanSeeCatalogue(c.actor, c.ref(it)) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return nil, nil, false
	}
	return c, it, true
}

// ---- search ----

func atoiDefault(s string, def int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

func (s *Server) handleSearchCatalogue(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, err := s.catalogueCtx(ctx, principalFrom(ctx).user)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	v := r.URL.Query()
	q := c.viewerQuery()
	q.Text, q.Kind, q.SlideType = textutil.Line(v.Get("q"), MaxCatalogueQuery), v.Get("kind"), v.Get("slide_type")
	q.QuizKind, q.Language, q.Topic = v.Get("quiz_kind"), v.Get("language"), textutil.Line(v.Get("topic"), model.MaxCatalogueTopic)
	q.Objective, q.Difficulty = textutil.Line(v.Get("objective"), model.MaxObjectiveRunes), atoiDefault(v.Get("difficulty"), 0)
	q.Status, q.Scope, q.UnitID, q.Sort, q.Featured = v.Get("status"), v.Get("scope"), v.Get("unit"), v.Get("sort"), v.Get("featured") == "1"
	q.Limit, q.Offset = atoiDefault(v.Get("limit"), 20), atoiDefault(v.Get("offset"), 0)
	switch owner := v.Get("owner"); owner {
	case "":
	case "me":
		q.Owner = c.user.ID
	default:
		if !model.ValidID(owner) {
			s.fail(w, r, &model.ValidationError{Field: "owner", Message: "invalid owner"})
			return
		}
		q.Owner = owner
	}
	if t := v.Get("tags"); t != "" {
		tags, err := model.NormalizeTags(strings.Split(t, ","))
		if err != nil {
			s.fail(w, r, err)
			return
		}
		q.Tags = tags
	}
	approvedOnly := s.approvedOnly(ctx)
	if v.Get("usable") == "1" && approvedOnly {
		q.Status = model.StatusApproved
	}
	list, total, err := s.store.SearchCatalogue(ctx, q)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	facets, err := s.store.Facets(ctx, q)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]catalogueSummary, 0, len(list))
	for _, it := range list {
		out = append(out, s.summarize(c, it, approvedOnly))
	}
	if err := s.addTranslations(ctx, c, out, approvedOnly); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": out, "total": total, "limit": q.Limit, "offset": q.Offset, "approved_only": approvedOnly,
		"kinds": model.CatalogueKinds, "statuses": model.CatalogueStatuses, "scopes": model.CatalogueScopes,
		"slide_types": present(model.SlideTypes, facets.SlideTypes, q.SlideType), "quiz_kinds": model.QuizKinds,
		"languages": present(model.Langs, facets.Languages, q.Language), "categories": TemplateCategories, "facets": facets,
		"can": map[string]any{"publish_org": c.actor.PublishOrg, "review": c.actor.Reviewer, "units": c.publishUnits(),
			"starter":  c.actor.PublishOrg && c.actor.Reviewer,
			"settings": s.d().rbac.Can(c.user.Role, auth.PermUsersManage)},
	})
}

// present keeps the values of all (in its order) that some visible item
// has, plus the current filter value so a selection never disappears.
func present[T ~string](all []T, counts map[string]int, current string) []T {
	out := []T{}
	for _, v := range all {
		if counts[string(v)] > 0 || string(v) == current {
			out = append(out, v)
		}
	}
	return out
}

// ---- input ----

// itemInput is the editable metadata of an item.
type itemInput struct {
	Kind        string   `json:"kind"`
	Scope       string   `json:"scope"`
	UnitID      string   `json:"unit_id"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Language    string   `json:"language"`
	Category    string   `json:"category"`
	Topic       string   `json:"topic"`
	Objective   string   `json:"objective"`
	Difficulty  int      `json:"difficulty"`
	Tags        []string `json:"tags"`
	// group links the starter question bank's language versions; it is
	// never read from requests.
	group string
}

// apply validates in and writes it to it (Kind only when creating).
func (s *Server) applyMeta(c *catalogueCtx, it *store.CatalogueItem, in *itemInput) error {
	if in.Scope == "" {
		in.Scope = model.ScopePersonal
	}
	switch {
	case !contains(model.CatalogueScopes, in.Scope):
		return &model.ValidationError{Field: "scope", Message: "must be personal, unit or org"}
	case in.Scope != model.ScopeUnit && in.UnitID != "":
		in.UnitID = ""
	case in.Scope == model.ScopeUnit && (in.UnitID == "" || len(c.tree.path(in.UnitID)) == 0):
		return &model.ValidationError{Field: "unit_id", Message: "choose a unit"}
	}
	var path []string
	if in.Scope == model.ScopeUnit {
		path = c.tree.path(in.UnitID)
	}
	if (in.Scope != it.Scope || in.UnitID != it.UnitID) && !auth.CanPublishCatalogue(c.actor, in.Scope, path) {
		return errForbidden
	}
	in.Title = textutil.Line(in.Title, model.MaxPresTitle)
	if in.Title == "" {
		return &model.ValidationError{Field: "title", Message: "is required"}
	}
	if in.Language != "" && !validLang(in.Language) {
		return &model.ValidationError{Field: "language", Message: "unknown language"}
	}
	if in.Category != "" && !validCategory(in.Category) {
		return &model.ValidationError{Field: "category", Message: "unknown category"}
	}
	if in.Difficulty < 0 || in.Difficulty > model.MaxDifficulty {
		return &model.ValidationError{Field: "difficulty", Message: "must be between 0 and 5"}
	}
	tags, err := model.NormalizeTags(in.Tags)
	if err != nil {
		return err
	}
	it.Scope, it.UnitID, it.Title, it.Language, it.Category = in.Scope, in.UnitID, in.Title, in.Language, in.Category
	it.Description = textutil.Block(in.Description, model.MaxDescriptionRune)
	it.Topic = textutil.Line(in.Topic, model.MaxCatalogueTopic)
	it.Objective = textutil.Line(in.Objective, model.MaxObjectiveRunes)
	it.Difficulty, it.Tags = in.Difficulty, tags
	if it.Kind == model.KindTemplate && it.Category == "" {
		it.Category = "other"
	}
	return nil
}

var errForbidden = errors.New("forbidden")

func (s *Server) failCatalogue(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, errForbidden):
		s.audit(r.Context(), r, "", "access.denied", "catalogue", r.PathValue("cid"), "denied", nil)
		writeErr(w, http.StatusForbidden, "forbidden", "you do not have permission to do this")
	case errors.Is(err, store.ErrStatus):
		writeErr(w, http.StatusConflict, "status", "the item's status changed; reload it")
	default:
		s.fail(w, r, err)
	}
}

// cleanDoc validates the content of an item of kind and returns it ready
// to store: normalised slides, no skip logic, nothing hidden, no source.
func (s *Server) cleanDoc(ctx context.Context, kind, lang string, d *store.CatalogueDoc) error {
	n := len(d.Slides)
	switch kind {
	case model.KindQuestion:
		if n != 1 || !d.Slides[0].Type.Interactive() {
			return &model.ValidationError{Field: "slides", Message: "a question is one interactive slide"}
		}
	case model.KindSlide:
		if n != 1 {
			return &model.ValidationError{Field: "slides", Message: "a slide item is one slide"}
		}
	case model.KindQuiz:
		if n < 1 || n > model.MaxQuizSetSlides {
			return &model.ValidationError{Field: "slides", Message: "a quiz has 1 to 50 quiz questions"}
		}
		for _, sl := range d.Slides {
			if sl.Type != model.Quiz {
				return &model.ValidationError{Field: "slides", Message: "a quiz holds only quiz questions"}
			}
		}
	case model.KindTemplate:
		if n < 1 {
			return &model.ValidationError{Field: "slides", Message: "add a slide first"}
		}
	default:
		return &model.ValidationError{Field: "kind", Message: "must be question, slide, quiz or template"}
	}
	for i := range d.Slides {
		d.Slides[i].Branching, d.Slides[i].Hidden, d.Slides[i].Source = nil, false, nil
	}
	if kind != model.KindTemplate {
		d.Settings, d.Title = model.Settings{Language: lang}, ""
	}
	p := &model.Presentation{Title: d.Title, Settings: d.Settings, Slides: d.Slides}
	if p.Title == "" {
		p.Title = "catalogue"
	}
	if err := model.Normalize(p); err != nil {
		return err
	}
	if kind != model.KindTemplate {
		d.Settings = model.Settings{}
	}
	d.Slides = p.Slides
	if kind == model.KindTemplate {
		d.Settings = p.Settings
	}
	return s.checkMedia(ctx, p)
}

// docFromPresentation copies the chosen slides (all for templates).
func docFromPresentation(p *model.Presentation, kind string, ids []string) (*store.CatalogueDoc, error) {
	c := collab.Clone(p)
	d := &store.CatalogueDoc{Slides: []model.Slide{}}
	if kind == model.KindTemplate {
		d.Title, d.Settings, d.Slides = c.Title, c.Settings, c.Slides
		return d, nil
	}
	if len(ids) == 0 || len(ids) > model.MaxQuizSetSlides {
		return nil, &model.ValidationError{Field: "slide_ids", Message: "choose 1 to 50 slides"}
	}
	for _, id := range ids {
		sl, _ := c.SlideByID(id)
		if sl == nil {
			return nil, &model.ValidationError{Field: "slide_ids", Message: "unknown slide"}
		}
		d.Slides = append(d.Slides, *sl)
	}
	return d, nil
}

// ---- create, update, delete ----

type saveInput struct {
	itemInput
	SlideIDs []string `json:"slide_ids"`
	// ItemID saves the slides as a new version of an existing item.
	ItemID string `json:"item_id"`
	Submit bool   `json:"submit"`
}

// handleSaveToCatalogue stores slides of a presentation (or the whole
// presentation as a template) as a new item, or as a new version of an
// item the caller manages. Saving a personal copy needs read access (like
// duplicating); sharing content with a unit or the organisation needs
// share access to the source, as publishing to the gallery does.
func (s *Server) handleSaveToCatalogue(w http.ResponseWriter, r *http.Request) {
	p, sub, ok := s.loadPresAccess(w, r, auth.ActRead)
	if !ok {
		return
	}
	shareable := func(scope string) bool {
		if scope == "" || scope == model.ScopePersonal || auth.Allowed(sub, auth.ActShare) {
			return true
		}
		s.failCatalogue(w, r, errForbidden)
		return false
	}
	var in saveInput
	if err := decode(w, r, maxCatalogueMeta, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	ctx := r.Context()
	c, err := s.catalogueCtx(ctx, principalFrom(ctx).user)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if in.ItemID != "" {
		var it *store.CatalogueItem
		if model.ValidID(in.ItemID) {
			it, err = s.store.GetCatalogueItem(ctx, in.ItemID)
		}
		if it == nil || err != nil || !auth.CanSeeCatalogue(c.actor, c.ref(it)) {
			writeErr(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		if !auth.CanManageCatalogue(c.actor, c.ref(it)) {
			s.failCatalogue(w, r, errForbidden)
			return
		}
		if !shareable(it.Scope) {
			return
		}
		d, err := docFromPresentation(p, it.Kind, in.SlideIDs)
		if err == nil {
			err = s.cleanDoc(ctx, it.Kind, it.Language, d)
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		s.saveContent(w, r, c, it, d, in.Submit)
		return
	}
	if in.Kind == "" {
		in.Kind = model.KindQuestion
	}
	if !shareable(in.Scope) {
		return
	}
	if in.Language == "" {
		in.Language = p.Settings.Language
	}
	d, err := docFromPresentation(p, in.Kind, in.SlideIDs)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Title == "" {
		in.Title = p.Title
		if in.Kind != model.KindTemplate && len(d.Slides) > 0 && d.Slides[0].Title != "" {
			in.Title = d.Slides[0].Title
		}
	}
	s.createItem(w, r, c, &in.itemInput, d, in.Submit, p.ID)
}

// createItem validates and stores a new item (shared by save and import).
func (s *Server) createItem(w http.ResponseWriter, r *http.Request, c *catalogueCtx, in *itemInput, d *store.CatalogueDoc, submit bool, source string) {
	it, err := s.newItem(r.Context(), c, in, d, submit, source)
	if err != nil {
		s.failCatalogue(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "catalogue.create", "catalogue", it.ID, "success",
		map[string]any{"kind": it.Kind, "scope": it.Scope, "title": it.Title, "status": it.Status})
	writeJSON(w, http.StatusCreated, s.summarize(c, it, s.approvedOnly(r.Context())))
}

func (s *Server) newItem(ctx context.Context, c *catalogueCtx, in *itemInput, d *store.CatalogueDoc, submit bool, source string) (*store.CatalogueItem, error) {
	it := &store.CatalogueItem{ID: model.NewID(), Kind: in.Kind, OwnerID: c.user.ID, SourceID: source, OwnerName: displayName(c.user),
		TranslationGroup: in.group}
	if !contains(model.CatalogueKinds, it.Kind) {
		return nil, &model.ValidationError{Field: "kind", Message: "must be question, slide, quiz or template"}
	}
	if err := s.applyMeta(c, it, in); err != nil {
		return nil, err
	}
	if !auth.CanPublishCatalogue(c.actor, it.Scope, c.tree.path(it.UnitID)) {
		return nil, errForbidden
	}
	if err := s.cleanDoc(ctx, it.Kind, it.Language, d); err != nil {
		return nil, err
	}
	if n, err := s.store.CountCatalogueItems(ctx, ""); err != nil {
		return nil, err
	} else if n >= store.MaxCatalogueItems {
		return nil, &model.ValidationError{Field: "catalogue", Message: "the catalogue is full"}
	}
	if it.Scope == model.ScopePersonal {
		if n, err := s.store.CountCatalogueItems(ctx, c.user.ID); err != nil {
			return nil, err
		} else if n >= store.MaxPersonalItems {
			return nil, &model.ValidationError{Field: "catalogue", Message: "you have too many personal items; delete some first"}
		}
	}
	if err := s.store.CreateCatalogueItem(ctx, it, d, c.user.ID); err != nil {
		return nil, err
	}
	if submit {
		if err := s.store.SetCatalogueStatus(ctx, it.ID, 1, []string{model.StatusDraft}, model.StatusReview, c.user.ID, ""); err != nil {
			return nil, err
		}
		it.Status = model.StatusReview
	}
	return it, nil
}

// saveContent stores new content for an item (a new draft version when
// the latest is approved or retired).
func (s *Server) saveContent(w http.ResponseWriter, r *http.Request, c *catalogueCtx, it *store.CatalogueItem, d *store.CatalogueDoc, submit bool) {
	ctx := r.Context()
	v, err := s.store.SaveCatalogueContent(ctx, it, d, c.user.ID)
	if err == nil && submit {
		err = s.store.SetCatalogueStatus(ctx, it.ID, v, []string{model.StatusDraft}, model.StatusReview, c.user.ID, "")
		it.Status = model.StatusReview
	}
	if err != nil {
		s.failCatalogue(w, r, err)
		return
	}
	s.audit(ctx, r, "", "catalogue.edit", "catalogue", it.ID, "success", map[string]any{"version": v, "title": it.Title})
	writeJSON(w, http.StatusOK, s.summarize(c, it, s.approvedOnly(ctx)))
}

// handleUpdateCatalogue changes the metadata and scope of an item.
func (s *Server) handleUpdateCatalogue(w http.ResponseWriter, r *http.Request) {
	c, it, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	if !auth.CanManageCatalogue(c.actor, c.ref(it)) {
		s.failCatalogue(w, r, errForbidden)
		return
	}
	var in struct {
		itemInput
		Slides *[]model.Slide `json:"slides"`
		Submit bool           `json:"submit"`
	}
	if err := decode(w, r, MaxDocumentBytes, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	before := *it
	if err := s.applyMeta(c, it, &in.itemInput); err != nil {
		s.failCatalogue(w, r, err)
		return
	}
	ctx := r.Context()
	if err := s.store.UpdateCatalogueMeta(ctx, it); err != nil {
		s.fail(w, r, err)
		return
	}
	detail := map[string]any{"title": it.Title, "scope": it.Scope}
	if before.Scope != it.Scope || before.UnitID != it.UnitID {
		detail["from_scope"], detail["unit"] = before.Scope, it.UnitID
	}
	s.audit(ctx, r, "", "catalogue.update", "catalogue", it.ID, "success", detail)
	if in.Slides != nil {
		cur, err := s.store.GetCatalogueVersion(ctx, it.ID, it.Version)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		d := &store.CatalogueDoc{Title: cur.Doc.Title, Settings: cur.Doc.Settings, Slides: *in.Slides}
		if err := s.cleanDoc(ctx, it.Kind, it.Language, d); err != nil {
			s.fail(w, r, err)
			return
		}
		s.saveContent(w, r, c, it, d, in.Submit)
		return
	}
	writeJSON(w, http.StatusOK, s.summarize(c, it, s.approvedOnly(ctx)))
}

func (s *Server) handleDeleteCatalogue(w http.ResponseWriter, r *http.Request) {
	c, it, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	if !auth.CanManageCatalogue(c.actor, c.ref(it)) {
		s.failCatalogue(w, r, errForbidden)
		return
	}
	if err := s.store.DeleteCatalogueItem(r.Context(), it.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "catalogue.delete", "catalogue", it.ID, "success", map[string]any{"title": it.Title, "kind": it.Kind})
	w.WriteHeader(http.StatusNoContent)
}

// ---- detail and versions ----

type versionView struct {
	store.CatalogueVersion
	CreatedByName  string `json:"created_by_name"`
	ReviewedByName string `json:"reviewed_by_name"`
}

func (s *Server) userName(ctx context.Context, cache map[string]string, id string) string {
	if id == "" {
		return ""
	}
	if n, ok := cache[id]; ok {
		return n
	}
	n := ""
	if u, err := s.store.GetUser(ctx, id); err == nil {
		n = displayName(u)
	}
	cache[id] = n
	return n
}

func (s *Server) handleGetCatalogue(w http.ResponseWriter, r *http.Request) {
	c, it, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	all := auth.CatalogueSeesAll(c.actor, c.ref(it))
	sums := []catalogueSummary{s.summarize(c, it, s.approvedOnly(ctx))}
	if err := s.addTranslations(ctx, c, sums, s.approvedOnly(ctx)); err != nil {
		s.fail(w, r, err)
		return
	}
	out := map[string]any{"item": sums[0], "versions": []versionView{}}
	if v := c.visibleVersion(it); v > 0 {
		ver, err := s.store.GetCatalogueVersion(ctx, it.ID, v)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		out["doc"] = ver.Doc
	}
	if all {
		list, err := s.store.ListCatalogueVersions(ctx, it.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		names := map[string]string{}
		views := make([]versionView, 0, len(list))
		for _, v := range list {
			views = append(views, versionView{CatalogueVersion: v, CreatedByName: s.userName(ctx, names, v.CreatedBy),
				ReviewedByName: s.userName(ctx, names, v.ReviewedBy)})
		}
		out["versions"] = views
	}
	if it.Scope == model.ScopeUnit {
		if u, ok := c.tree.byID[it.UnitID]; ok {
			out["unit_name"] = u.Name
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// handleGetCatalogueVersion returns the content of one version: any for
// those who see all versions, otherwise only the approved one.
func (s *Server) handleGetCatalogueVersion(w http.ResponseWriter, r *http.Request) {
	c, it, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	v, err := strconv.Atoi(r.PathValue("v"))
	if err != nil || v < 1 || (!auth.CatalogueSeesAll(c.actor, c.ref(it)) && v != it.ApprovedVersion) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	ver, err := s.store.GetCatalogueVersion(r.Context(), it.ID, v)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": ver, "doc": ver.Doc})
}

// ---- review workflow ----

// handleCatalogueStatus moves an item through draft → review → approved
// → retired. Submitting and retiring need management rights; approving
// and rejecting need review rights. Every change is audited.
func (s *Server) handleCatalogueStatus(w http.ResponseWriter, r *http.Request) {
	c, it, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	var in struct {
		Action  string `json:"action"`
		Version int    `json:"version"`
		Note    string `json:"note"`
	}
	if err := decode(w, r, 4096, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Version == 0 {
		in.Version = it.Version
	}
	ref := c.ref(it)
	note := textutil.Block(in.Note, 500)
	var from []string
	var to string
	allowed := false
	switch in.Action {
	case "submit":
		from, to, allowed = []string{model.StatusDraft}, model.StatusReview, auth.CanManageCatalogue(c.actor, ref)
	case "withdraw":
		from, to, allowed = []string{model.StatusReview}, model.StatusDraft, auth.CanManageCatalogue(c.actor, ref)
	case "approve":
		from, to, allowed = []string{model.StatusReview}, model.StatusApproved, auth.CanReviewCatalogue(c.actor, ref)
	case "reject":
		from, to, allowed = []string{model.StatusReview}, model.StatusDraft, auth.CanReviewCatalogue(c.actor, ref)
		if note == "" {
			s.fail(w, r, &model.ValidationError{Field: "note", Message: "say what needs to change"})
			return
		}
	case "retire":
		from, to = []string{model.StatusDraft, model.StatusReview, model.StatusApproved}, model.StatusRetired
		allowed = auth.CanManageCatalogue(c.actor, ref) || auth.CanReviewCatalogue(c.actor, ref)
	default:
		s.fail(w, r, &model.ValidationError{Field: "action", Message: "must be submit, withdraw, approve, reject or retire"})
		return
	}
	if in.Version != it.Version {
		// Only the latest version moves through the workflow.
		writeErr(w, http.StatusConflict, "status", "only the latest version can change status; reload the item")
		return
	}
	if !allowed {
		s.failCatalogue(w, r, errForbidden)
		return
	}
	ctx := r.Context()
	if err := s.store.SetCatalogueStatus(ctx, it.ID, in.Version, from, to, c.user.ID, note); err != nil {
		s.failCatalogue(w, r, err)
		return
	}
	detail := map[string]any{"version": in.Version, "title": it.Title, "scope": it.Scope}
	if in.Action == "approve" || in.Action == "reject" {
		ver, _ := s.store.GetCatalogueVersion(ctx, it.ID, in.Version)
		detail["own"] = it.OwnerID == c.user.ID || (ver != nil && ver.CreatedBy == c.user.ID)
	}
	s.audit(ctx, r, "", "catalogue."+in.Action, "catalogue", it.ID, "success", detail)
	it, err := s.store.GetCatalogueItem(ctx, it.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s.summarize(c, it, s.approvedOnly(ctx)))
}

// ---- use in presentations ----

type insertRef struct {
	ID string `json:"id"`
	// Index picks one slide of a multi-slide item (-1 or absent: all).
	Index *int `json:"index"`
	// SlideID keeps this slide id (updating a slide in place).
	SlideID string `json:"slide_id"`
}

// usableVersion is the version the caller inserts: the approved one, or
// the latest for people who see all versions while insertion is not
// restricted to approved items (0: none).
func (c *catalogueCtx) usableVersion(it *store.CatalogueItem, approvedOnly bool) int {
	if it.Status == model.StatusRetired {
		return 0
	}
	if it.ApprovedVersion > 0 {
		return it.ApprovedVersion
	}
	if approvedOnly || !auth.CatalogueSeesAll(c.actor, c.ref(it)) {
		return 0
	}
	return it.Version
}

// handleInsertCatalogue returns slides of catalogue items ready to insert
// into the presentation (new ids, provenance set) and records their use.
// The editor inserts them and saves as usual.
func (s *Server) handleInsertCatalogue(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActWrite)
	if !ok {
		return
	}
	var in struct {
		Items []insertRef `json:"items"`
	}
	if err := decode(w, r, 16<<10, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if len(in.Items) == 0 || len(in.Items) > MaxInsertItems {
		s.fail(w, r, &model.ValidationError{Field: "items", Message: "choose 1 to 50 items"})
		return
	}
	ctx := r.Context()
	c, err := s.catalogueCtx(ctx, principalFrom(ctx).user)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	approvedOnly := s.approvedOnly(ctx)
	slides := []model.Slide{}
	var uses []store.CatalogueUse
	for _, ref := range in.Items {
		if !model.ValidID(ref.ID) || (ref.SlideID != "" && !model.ValidID(ref.SlideID)) {
			writeErr(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		it, err := s.store.GetCatalogueItem(ctx, ref.ID)
		if err != nil || !auth.CanSeeCatalogue(c.actor, c.ref(it)) {
			writeErr(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		v := c.usableVersion(it, approvedOnly)
		if v == 0 || !auth.CanUseCatalogue(c.actor, c.ref(it), approvedOnly) {
			s.audit(ctx, r, "", "access.denied", "catalogue", it.ID, "denied", map[string]any{"reason": "not approved"})
			writeErr(w, http.StatusForbidden, "not_approved", "only approved catalogue items can be inserted")
			return
		}
		ver, err := s.store.GetCatalogueVersion(ctx, it.ID, v)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		for i, sl := range ver.Doc.Slides {
			if ref.Index != nil && *ref.Index >= 0 && *ref.Index != i {
				continue
			}
			out := catalogue.PrepareSlide(sl, it.ID, v, i, ref.SlideID)
			slides = append(slides, out)
			uses = append(uses, store.CatalogueUse{PresentationID: p.ID, SlideID: out.ID, ItemID: it.ID, Version: v})
		}
	}
	if len(slides) == 0 {
		s.fail(w, r, &model.ValidationError{Field: "items", Message: "nothing to insert"})
		return
	}
	added := 0
	for _, ref := range in.Items {
		if ref.SlideID == "" {
			added++
		}
	}
	if added > 0 && len(p.Slides)+len(slides) > model.MaxSlides {
		s.fail(w, r, &model.ValidationError{Field: "slides", Message: "a presentation has at most 200 slides"})
		return
	}
	if err := s.store.RecordCatalogueUse(ctx, uses); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(ctx, r, "", "catalogue.insert", "presentation", p.ID, "success", map[string]any{"items": len(in.Items), "slides": len(slides)})
	writeJSON(w, http.StatusOK, map[string]any{"slides": slides})
}

type slideUpdate struct {
	SlideID         string `json:"slide_id"`
	ItemID          string `json:"item_id"`
	Title           string `json:"title"`
	Index           int    `json:"index"`
	Version         int    `json:"version"`
	ApprovedVersion int    `json:"approved_version"`
}

// handleCatalogueUpdates lists slides of a presentation that came from
// the catalogue and have a newer approved version.
func (s *Server) handleCatalogueUpdates(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActRead)
	if !ok {
		return
	}
	ctx := r.Context()
	c, err := s.catalogueCtx(ctx, principalFrom(ctx).user)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	items := map[string]*store.CatalogueItem{}
	out := []slideUpdate{}
	for _, sl := range p.Slides {
		src := sl.Source
		if src == nil || src.Draw {
			continue
		}
		it, seen := items[src.Item]
		if !seen {
			it, err = s.store.GetCatalogueItem(ctx, src.Item)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				s.fail(w, r, err)
				return
			}
			if err != nil || !auth.CanSeeCatalogue(c.actor, c.ref(it)) {
				it = nil
			}
			items[src.Item] = it
		}
		if it == nil || it.Status == model.StatusRetired || it.ApprovedVersion <= src.Version {
			continue
		}
		out = append(out, slideUpdate{SlideID: sl.ID, ItemID: it.ID, Title: it.Title, Index: src.Index, Version: src.Version, ApprovedVersion: it.ApprovedVersion})
	}
	writeJSON(w, http.StatusOK, map[string]any{"updates": out})
}

// handleUseCatalogueTemplate creates a presentation from a template item.
func (s *Server) handleUseCatalogueTemplate(w http.ResponseWriter, r *http.Request) {
	c, it, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	v := c.usableVersion(it, s.approvedOnly(ctx))
	if it.Kind != model.KindTemplate || v == 0 {
		writeErr(w, http.StatusConflict, "not_template", "this item cannot be used as a template")
		return
	}
	ver, err := s.store.GetCatalogueVersion(ctx, it.ID, v)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p := &model.Presentation{Title: ver.Doc.Title, Settings: ver.Doc.Settings, Slides: ver.Doc.Slides}
	if p.Title == "" {
		p.Title = it.Title
	}
	for i := range p.Slides {
		p.Slides[i].Source = &model.SlideSource{Item: it.ID, Version: v, Index: i}
	}
	s.audit(ctx, r, "", "template.use", "catalogue", it.ID, "success", map[string]any{"title": it.Title})
	s.createPresentation(w, r, p, "presentation.create", func(np *model.Presentation) error {
		uses := make([]store.CatalogueUse, 0, len(np.Slides))
		for _, sl := range np.Slides {
			uses = append(uses, store.CatalogueUse{PresentationID: np.ID, SlideID: sl.ID, ItemID: it.ID, Version: v})
		}
		return s.store.RecordCatalogueUse(ctx, uses)
	})
}

// ---- statistics ----

// handleCatalogueStats aggregates the results of a question over the
// presentations that used it (the most recent MaxUsageForStats). Only
// counts and shares are returned.
func (s *Server) handleCatalogueStats(w http.ResponseWriter, r *http.Request) {
	c, it, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	index := atoiDefault(r.URL.Query().Get("index"), 0)
	var ref *model.Slide
	titles := []string{}
	if v := c.visibleVersion(it); v > 0 {
		ver, err := s.store.GetCatalogueVersion(ctx, it.ID, v)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		for i := range ver.Doc.Slides {
			titles = append(titles, ver.Doc.Slides[i].Title)
			if i == index {
				ref = &ver.Doc.Slides[i]
			}
		}
	}
	s.live.Flush()
	uses, err := s.store.ListCatalogueUse(ctx, it.ID, store.MaxUsageForStats)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	byPres := map[string][]string{}
	var order []string
	for _, u := range uses {
		if _, ok := byPres[u.PresentationID]; !ok {
			order = append(order, u.PresentationID)
		}
		byPres[u.PresentationID] = append(byPres[u.PresentationID], u.SlideID)
	}
	var in []catalogue.Use
	for _, pid := range order {
		p, err := s.store.GetPresentation(ctx, pid)
		if err != nil {
			continue // deleted
		}
		var resp []store.Response
		for _, sid := range byPres[pid] {
			sl, _ := p.SlideByID(sid)
			if sl == nil || sl.Source == nil || sl.Source.Item != it.ID || sl.Source.Index != index {
				continue
			}
			if resp == nil {
				if resp, err = s.store.LoadResponses(ctx, pid); err != nil {
					s.fail(w, r, err)
					return
				}
			}
			in = append(in, catalogue.Use{Slide: sl, Slides: p.Slides, Responses: resp})
		}
	}
	st := catalogue.Compute(ref, in, s.cfg().Privacy.MinGroupSize)
	writeJSON(w, http.StatusOK, map[string]any{"stats": st, "index": index, "slides": titles})
}

// ---- import and export ----

func (s *Server) handleExportCatalogue(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, err := s.catalogueCtx(ctx, principalFrom(ctx).user)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	idList := strings.Split(r.URL.Query().Get("ids"), ",")
	if len(idList) == 0 || len(idList) > catalogue.MaxImportItems || idList[0] == "" {
		s.fail(w, r, &model.ValidationError{Field: "ids", Message: "choose 1 to 500 items"})
		return
	}
	f := &catalogue.File{Items: []catalogue.Item{}}
	for _, id := range idList {
		if !model.ValidID(id) {
			writeErr(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		it, err := s.store.GetCatalogueItem(ctx, id)
		if err != nil || !auth.CanSeeCatalogue(c.actor, c.ref(it)) {
			writeErr(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		v := c.visibleVersion(it)
		if v == 0 {
			writeErr(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		ver, err := s.store.GetCatalogueVersion(ctx, it.ID, v)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		x := catalogue.Item{Kind: it.Kind, Title: it.Title, Description: it.Description, Language: it.Language, Topic: it.Topic,
			Objective: it.Objective, Difficulty: it.Difficulty, Tags: it.Tags, Category: it.Category, Version: v, Status: ver.Status,
			Slides: ver.Doc.Slides}
		if it.Kind == model.KindTemplate {
			st := ver.Doc.Settings
			x.Settings = &st
		}
		f.Items = append(f.Items, x)
	}
	name := "catalogue"
	if len(f.Items) == 1 {
		name = safeFilename(f.Items[0].Title)
	}
	if format := r.URL.Query().Get("format"); export.IsExtraFormat(format) {
		// The items' slides as a document or pictures.
		decks := make([]*model.Presentation, len(f.Items))
		lang := ""
		for i, it := range f.Items {
			decks[i] = &model.Presentation{Title: it.Title, Slides: it.Slides}
			if lang == "" {
				lang = it.Language
			}
		}
		set := model.Settings{Language: lang}
		title := export.TableSubtitle(lang, "catalogue")
		if len(f.Items) == 1 {
			title = f.Items[0].Title
		}
		meta := export.TableMeta{Title: title, Subtitle: export.TableSubtitle(lang, "content"), Settings: set, Now: s.now()}
		out, ok := s.renderDocument(w, r, export.ContentReport(meta, decks, true), format)
		if !ok {
			return
		}
		s.audit(ctx, r, "", "catalogue.export", "catalogue", "", "success", map[string]any{"items": len(f.Items), "format": format})
		sendRendered(w, out, name)
		return
	}
	asJSON := r.URL.Query().Get("format") == "json"
	b, err := catalogue.Marshal(f, asJSON)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if asJSON {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.json"`)
	} else {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.yaml"`)
	}
	s.audit(ctx, r, "", "catalogue.export", "catalogue", "", "success", map[string]any{"items": len(f.Items)})
	_, _ = w.Write(b)
}

type importReport struct {
	Created  []catalogueSummary    `json:"created"`
	Errors   []convert.ImportIssue `json:"errors"`
	Warnings []convert.ImportIssue `json:"warnings"`
}

// handleImportCatalogue creates items from a catalogue export (YAML or
// JSON), a presentation document (one item per slide) or a CSV/XLSX
// question file (format=csv; columns tags, difficulty, topic and
// objective fill the metadata, explanation the quiz explanation). Items
// are created as personal drafts unless scope is given.
func (s *Server) handleImportCatalogue(w http.ResponseWriter, r *http.Request) {
	body, err := readBody(w, r, MaxCatalogueImport)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ctx := r.Context()
	c, err := s.catalogueCtx(ctx, principalFrom(ctx).user)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	q := r.URL.Query()
	scope, unit, lang := q.Get("scope"), q.Get("unit"), q.Get("language")
	if lang == "" || !validLang(lang) {
		lang = "en"
	}
	rep := importReport{Created: []catalogueSummary{}, Errors: []convert.ImportIssue{}, Warnings: []convert.ImportIssue{}}
	var items []catalogue.Item
	if q.Get("format") == "csv" {
		res, err := convert.ImportQuestions(convert.FormatCSV, body, "", lang)
		if errors.Is(err, convert.ErrInvalid) {
			writeErr(w, http.StatusUnprocessableEntity, "unsupported", err.Error())
			return
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		rep.Errors, rep.Warnings = res.Errors, res.Warnings
		for _, sl := range res.Presentation.Slides {
			meta := res.Meta[sl.ID]
			kind := model.KindSlide
			if sl.Type.Interactive() {
				kind = model.KindQuestion
			}
			items = append(items, catalogue.Item{Kind: kind, Title: sl.Title, Language: lang, Tags: meta.Tags, Difficulty: meta.Difficulty,
				Topic: meta.Topic, Objective: meta.Objective, Slides: []model.Slide{sl}})
		}
	} else {
		f, err := catalogue.Parse(body)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		items = f.Items
	}
	if len(items) > catalogue.MaxImportItems {
		s.fail(w, r, &model.ValidationError{Field: "items", Message: "at most 500 items per import"})
		return
	}
	for i, x := range items {
		in := itemInput{Kind: x.Kind, Scope: scope, UnitID: unit, Title: x.Title, Description: x.Description, Language: x.Language,
			Category: x.Category, Topic: x.Topic, Objective: x.Objective, Difficulty: x.Difficulty, Tags: x.Tags}
		if in.Title == "" && len(x.Slides) > 0 {
			in.Title = x.Slides[0].Title
		}
		if in.Language == "" {
			in.Language = lang
		}
		d := &store.CatalogueDoc{Slides: x.Slides}
		if x.Settings != nil {
			d.Settings, d.Title = *x.Settings, x.Title
		}
		it, err := s.newItem(ctx, c, &in, d, false, "")
		if errors.Is(err, errForbidden) {
			s.failCatalogue(w, r, err)
			return
		}
		if err != nil {
			msg := err.Error()
			var ve *model.ValidationError
			if errors.As(err, &ve) {
				msg = ve.Field + ": " + ve.Message
			}
			if len(rep.Errors) < convert.MaxImportIssues {
				rep.Errors = append(rep.Errors, convert.ImportIssue{Row: i + 1, Message: msg})
			}
			continue
		}
		rep.Created = append(rep.Created, s.summarize(c, it, false))
	}
	s.audit(ctx, r, "", "catalogue.import", "catalogue", "", "success", map[string]any{"created": len(rep.Created), "errors": len(rep.Errors)})
	writeJSON(w, http.StatusOK, rep)
}

// ---- settings ----

func (s *Server) handleGetCatalogueSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"approved_only": s.approvedOnly(r.Context())})
}

func (s *Server) handlePutCatalogueSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ApprovedOnly bool `json:"approved_only"`
	}
	if err := decode(w, r, 256, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !s.putSetting(w, r, "catalogue.approved_only", in.ApprovedOnly) {
		return
	}
	s.audit(r.Context(), r, "", "catalogue.settings", "setting", "catalogue.approved_only", "success", map[string]any{"approved_only": in.ApprovedOnly})
	writeJSON(w, http.StatusOK, map[string]any{"approved_only": in.ApprovedOnly})
}
