package server

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/questionbank"
	"github.com/rom/plenum/internal/store"
)

// StarterTag marks the starter content, so it can be found and removed.
const StarterTag = "starter"

// maxStarterQuizSet is the largest quiz set made from one example.
const maxStarterQuizSet = 20

// Translation groups of the question bank: one per question and one per
// quiz set, the same in every installation, so a language version added
// later joins the versions already there.
const (
	starterGroupPrefix    = "starter:"
	starterSetGroupPrefix = "starter-set:"
)

// starterItem is one piece of starter content before it is stored.
type starterItem struct {
	in  itemInput
	doc *store.CatalogueDoc
}

// starterItems is the starter content: the questions and quiz sets of
// the built-in examples (exampleItems) followed by the question bank
// (bankItems).
func (s *Server) starterItems() []starterItem {
	return append(s.exampleItems(), s.bankItems()...)
}

// bankItems turns the curated question bank into catalogue items: every
// question once per language, and every quiz set of the bank once per
// language, each language version linked to the others by a translation
// group.
func (s *Server) bankItems() []starterItem {
	bank, err := questionbank.Load()
	if err != nil {
		// The bank is embedded and tested; this only happens in a broken build.
		s.log.Error("question bank not loaded", "err", err)
		return nil
	}
	var out []starterItem
	byID := map[string]questionbank.Question{}
	for _, q := range bank.Questions {
		byID[q.ID] = q
		for _, l := range questionbank.Langs {
			sl := q.Slides[l]
			out = append(out, starterItem{
				in: itemInput{Kind: model.KindQuestion, Scope: model.ScopeOrg, Title: sl.Title, Language: l, Topic: q.Topic[l],
					Difficulty: q.Difficulty, Tags: append([]string{StarterTag}, q.Tags...), group: starterGroupPrefix + q.ID},
				doc: &store.CatalogueDoc{Slides: []model.Slide{sl}},
			})
		}
	}
	for _, set := range bank.Sets {
		for _, l := range questionbank.Langs {
			doc := &store.CatalogueDoc{}
			for _, id := range set.Questions {
				doc.Slides = append(doc.Slides, byID[id].Slides[l])
			}
			out = append(out, starterItem{
				in: itemInput{Kind: model.KindQuiz, Scope: model.ScopeOrg, Title: set.Title[l], Language: l, Topic: set.Topic[l],
					Tags: append([]string{StarterTag}, set.Tags...), group: starterSetGroupPrefix + set.Category},
				doc: doc,
			})
		}
	}
	return out
}

// exampleItems turns the built-in example presentations into catalogue
// items: every interactive slide becomes a question, and every example
// with two or more quiz questions also becomes a quiz set. Templates are
// not added: the built-in templates are already in the gallery.
func (s *Server) exampleItems() []starterItem {
	var out []starterItem
	seen := map[string]bool{}
	for _, t := range s.templates {
		p := t.Presentation
		if p == nil {
			continue
		}
		lang := p.Settings.Language
		if lang == "" {
			lang = "en"
		}
		topic := p.Title
		var quiz []model.Slide
		for _, sl := range p.Slides {
			// A slide that takes its content from another slide of its
			// presentation (a bingo pooling an earlier word cloud) means
			// nothing on its own in the catalogue.
			if !sl.Type.Interactive() || sl.Title == "" || sl.PoolFrom != "" {
				continue
			}
			if sl.Type == model.Quiz && len(quiz) < maxStarterQuizSet {
				quiz = append(quiz, sl)
			}
			key := lang + "\x00" + strings.ToLower(sl.Title) + "\x00" + string(sl.Type)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, starterItem{
				in:  itemInput{Kind: model.KindQuestion, Scope: model.ScopeOrg, Title: sl.Title, Language: lang, Topic: topic, Tags: []string{StarterTag}},
				doc: &store.CatalogueDoc{Slides: []model.Slide{sl}},
			})
		}
		if len(quiz) >= 2 {
			out = append(out, starterItem{
				in:  itemInput{Kind: model.KindQuiz, Scope: model.ScopeOrg, Title: p.Title, Language: lang, Topic: topic, Tags: []string{StarterTag}},
				doc: &store.CatalogueDoc{Slides: quiz},
			})
		}
	}
	return out
}

// addStarterContent stores the starter content as approved organisation
// items owned by u (an administrator), skipping items that already exist
// with the starter tag and the same kind, language and title, or the same
// translation group and language (a renamed copy). It returns
// how many items were added. Items that fail validation are skipped: the
// examples are validated at build time, so this only guards against media
// the server cannot serve.
func (s *Server) addStarterContent(ctx context.Context, u *store.User) (int, error) {
	c, err := s.catalogueCtx(ctx, u)
	if err != nil {
		return 0, err
	}
	have := map[string]bool{}
	err = s.eachStarterItem(ctx, u, func(it *store.CatalogueItem) error {
		have[it.Kind+"\x00"+it.Language+"\x00"+strings.ToLower(it.Title)] = true
		if it.TranslationGroup != "" {
			have["\x01"+it.TranslationGroup+"\x00"+it.Language] = true
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, si := range s.starterItems() {
		if have[si.in.Kind+"\x00"+si.in.Language+"\x00"+strings.ToLower(si.in.Title)] ||
			(si.in.group != "" && have["\x01"+si.in.group+"\x00"+si.in.Language]) {
			continue
		}
		in := si.in
		it, err := s.newItem(ctx, c, &in, si.doc, false, "")
		if err != nil {
			var ve *model.ValidationError
			if errors.As(err, &ve) {
				s.log.Warn("starter catalogue item skipped", "title", si.in.Title, "err", err)
				continue
			}
			return n, err
		}
		if err := s.store.SetCatalogueStatus(ctx, it.ID, 1, []string{model.StatusDraft}, model.StatusApproved, u.ID, "starter content"); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// eachStarterItem calls f for every item tagged as starter content, as
// seen by the administrator u.
func (s *Server) eachStarterItem(ctx context.Context, u *store.User, f func(*store.CatalogueItem) error) error {
	for off := 0; off <= store.MaxCatalogueOffset; off += store.MaxCataloguePage {
		list, total, err := s.store.SearchCatalogue(ctx, store.CatalogueQuery{Tags: []string{StarterTag}, Sort: "title",
			Limit: store.MaxCataloguePage, Offset: off, Viewer: u.ID, AllUnits: true, PublishOrg: true, ManageOrg: true, Reviewer: true})
		if err != nil {
			return err
		}
		for _, it := range list {
			if err := f(it); err != nil {
				return err
			}
		}
		if off+len(list) >= total || len(list) == 0 {
			break
		}
	}
	return nil
}

// SeedStarterCatalogue adds the starter content once, on the first start
// with an empty catalogue (catalogue.starter_content, default on). The
// claim in app_settings makes it happen on one node only, and never again
// after an administrator removed the items.
func (s *Server) SeedStarterCatalogue(ctx context.Context) error {
	if !s.cfg().Catalogue.StarterContent {
		return nil
	}
	if v, err := s.store.GetSetting(ctx, store.SettingCatalogueStarter); err != nil || v != "" {
		return err
	}
	var admin *store.User
	users, err := s.store.ListUsers(ctx)
	if err != nil {
		return err
	}
	for _, u := range users {
		if u.Role == auth.RoleAdmin && !u.Disabled {
			admin = u
			break
		}
	}
	if admin == nil {
		return nil // no administrator yet: try again on the next start
	}
	n, err := s.store.CountCatalogueItems(ctx, "")
	if err != nil {
		return err
	}
	value := "skipped"
	if n == 0 {
		value = "added"
	}
	if ok, err := s.store.ClaimSetting(ctx, store.SettingCatalogueStarter, value, admin.ID); err != nil || !ok {
		return err
	}
	if n > 0 {
		return nil
	}
	added, err := s.addStarterContent(ctx, admin)
	if err != nil {
		return err
	}
	s.log.Info("added starter content to the catalogue", "items", added)
	s.audit(ctx, nil, "system", "catalogue.starter", "catalogue", "", "success", map[string]any{"items": added})
	return nil
}

// handleAddStarterContent (POST /api/v1/catalogue/starter) adds the
// starter content on demand, for administrators who may publish to the
// whole organisation. Items that are already there are not duplicated.
func (s *Server) handleAddStarterContent(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := principalFrom(ctx).user
	c, err := s.catalogueCtx(ctx, u)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !c.actor.PublishOrg || !c.actor.Reviewer {
		s.failCatalogue(w, r, errForbidden)
		return
	}
	n, err := s.addStarterContent(ctx, u)
	if err != nil {
		s.failCatalogue(w, r, err)
		return
	}
	s.audit(ctx, r, "", "catalogue.starter", "catalogue", "", "success", map[string]any{"items": n})
	writeJSON(w, http.StatusOK, map[string]any{"added": n})
}

// handleRemoveStarterContent (DELETE /api/v1/catalogue/starter) deletes
// the organisation items tagged as starter content, for the same people
// who may add it. Personal and unit items with the tag are left alone.
func (s *Server) handleRemoveStarterContent(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := principalFrom(ctx).user
	c, err := s.catalogueCtx(ctx, u)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !c.actor.PublishOrg || !c.actor.Reviewer {
		s.failCatalogue(w, r, errForbidden)
		return
	}
	var ids []string
	err = s.eachStarterItem(ctx, u, func(it *store.CatalogueItem) error {
		if it.Scope == model.ScopeOrg {
			ids = append(ids, it.ID)
		}
		return nil
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	n := 0
	for _, id := range ids {
		if err := s.store.DeleteCatalogueItem(ctx, id); err != nil && !errors.Is(err, store.ErrNotFound) {
			s.fail(w, r, err)
			return
		}
		n++
	}
	s.audit(ctx, r, "", "catalogue.starter_remove", "catalogue", "", "success", map[string]any{"items": n})
	writeJSON(w, http.StatusOK, map[string]any{"removed": n})
}
