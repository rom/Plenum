package store

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func catDoc(title string, opts ...string) *CatalogueDoc {
	sl := model.Slide{ID: model.NewID(), Type: model.Quiz, Title: title, Explanation: "Because Oslo is the capital."}
	for _, o := range opts {
		sl.Options = append(sl.Options, model.Option{ID: model.NewID(), Label: o})
	}
	return &CatalogueDoc{Slides: []model.Slide{sl}}
}

func mkItem(t *testing.T, s *Store, it *CatalogueItem, d *CatalogueDoc) *CatalogueItem {
	t.Helper()
	if it.ID == "" {
		it.ID = model.NewID()
	}
	if it.Kind == "" {
		it.Kind = model.KindQuestion
	}
	if it.Scope == "" {
		it.Scope = model.ScopePersonal
	}
	if err := s.CreateCatalogueItem(ctx, it, d, it.OwnerID); err != nil {
		t.Fatal(err)
	}
	return it
}

func ids(list []*CatalogueItem) []string {
	out := []string{}
	for _, it := range list {
		out = append(out, it.Title)
	}
	return out
}

func TestCatalogue_LogicItemsVersionsAndStatus(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		u := newUser("cat@x.se", "presenter")
		u.Name = "Cat Owner"
		if err := s.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		it := mkItem(t, s, &CatalogueItem{OwnerID: u.ID, Title: "Capital of Norway", Tags: []string{"geography"}, Difficulty: 2,
			Language: "en", Topic: "europe", Objective: "Name Nordic capitals"}, catDoc("Capital of Norway?", "Oslo", "Bergen"))
		got, err := s.GetCatalogueItem(ctx, it.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != model.StatusDraft || got.Version != 1 || got.ApprovedVersion != 0 || got.OwnerName != "Cat Owner" ||
			got.SlideType != "quiz" || got.QuizKind != "choice" || got.Slides != 1 || len(got.Tags) != 1 {
			t.Fatalf("%+v", got)
		}
		// Editing a draft replaces it in place.
		v, err := s.SaveCatalogueContent(ctx, got, catDoc("Capital of Norway? (edited)", "Oslo", "Bergen", "Trondheim"), u.ID)
		if err != nil || v != 1 {
			t.Fatalf("%d %v", v, err)
		}
		// Submit, approve.
		if err := s.SetCatalogueStatus(ctx, it.ID, 1, []string{model.StatusDraft}, model.StatusReview, u.ID, ""); err != nil {
			t.Fatal(err)
		}
		if err := s.SetCatalogueStatus(ctx, it.ID, 1, []string{model.StatusDraft}, model.StatusReview, u.ID, ""); !errors.Is(err, ErrStatus) {
			t.Fatalf("double submit: %v", err)
		}
		if err := s.SetCatalogueStatus(ctx, it.ID, 1, nil, model.StatusApproved, u.ID, ""); !errors.Is(err, ErrStatus) {
			t.Fatalf("no from: %v", err)
		}
		if err := s.SetCatalogueStatus(ctx, it.ID, 1, []string{model.StatusReview}, model.StatusApproved, "rev", "fine"); err != nil {
			t.Fatal(err)
		}
		got, _ = s.GetCatalogueItem(ctx, it.ID)
		if got.Status != model.StatusApproved || got.ApprovedVersion != 1 {
			t.Fatalf("%+v", got)
		}
		// Editing an approved item creates a new draft version; the
		// approved one stays.
		v, err = s.SaveCatalogueContent(ctx, got, catDoc("v2", "Oslo"), u.ID)
		if err != nil || v != 2 {
			t.Fatalf("%d %v", v, err)
		}
		got, _ = s.GetCatalogueItem(ctx, it.ID)
		if got.Status != model.StatusDraft || got.Version != 2 || got.ApprovedVersion != 1 {
			t.Fatalf("%+v", got)
		}
		v1, err := s.GetCatalogueVersion(ctx, it.ID, 1)
		if err != nil || v1.Status != model.StatusApproved || v1.ReviewedBy != "rev" || v1.Note != "fine" || len(v1.Doc.Slides[0].Options) != 3 {
			t.Fatalf("%+v %v", v1, err)
		}
		// Reject in review back to draft with a note.
		_ = s.SetCatalogueStatus(ctx, it.ID, 2, []string{model.StatusDraft}, model.StatusReview, u.ID, "")
		if err := s.SetCatalogueStatus(ctx, it.ID, 2, []string{model.StatusReview}, model.StatusDraft, "rev", "unclear"); err != nil {
			t.Fatal(err)
		}
		vs, err := s.ListCatalogueVersions(ctx, it.ID)
		if err != nil || len(vs) != 2 || vs[0].Version != 2 || vs[0].Note != "unclear" || vs[0].ReviewedBy != "rev" {
			t.Fatalf("%+v %v", vs, err)
		}
		// Retire.
		if err := s.SetCatalogueStatus(ctx, it.ID, 2, []string{model.StatusDraft, model.StatusReview, model.StatusApproved}, model.StatusRetired, u.ID, ""); err != nil {
			t.Fatal(err)
		}
		got, _ = s.GetCatalogueItem(ctx, it.ID)
		if got.Status != model.StatusRetired {
			t.Fatal(got.Status)
		}
		// Editing a retired item starts a new draft.
		if v, err := s.SaveCatalogueContent(ctx, got, catDoc("v3"), u.ID); err != nil || v != 3 {
			t.Fatalf("%d %v", v, err)
		}
		// Metadata.
		got, _ = s.GetCatalogueItem(ctx, it.ID)
		got.Title, got.Tags, got.Scope, got.UnitID = "Renamed", []string{"maps", "capitals"}, model.ScopeUnit, "unit1"
		if err := s.UpdateCatalogueMeta(ctx, got); err != nil {
			t.Fatal(err)
		}
		again, _ := s.GetCatalogueItem(ctx, it.ID)
		if again.Title != "Renamed" || again.Scope != "unit" || len(again.Tags) != 2 {
			t.Fatalf("%+v", again)
		}
		missing := &CatalogueItem{ID: "nope", Version: 1}
		if err := s.UpdateCatalogueMeta(ctx, missing); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if _, err := s.SaveCatalogueContent(ctx, missing, catDoc("x"), u.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if _, err := s.GetCatalogueVersion(ctx, it.ID, 99); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if n, _ := s.CountCatalogueItems(ctx, ""); n != 1 {
			t.Fatal(n)
		}
		if n, _ := s.CountCatalogueItems(ctx, u.ID); n != 0 { // now unit scope
			t.Fatal(n)
		}
		if err := s.DeleteCatalogueItem(ctx, it.ID); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteCatalogueItem(ctx, it.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if _, err := s.GetCatalogueItem(ctx, it.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	})
}

func TestCatalogue_LogicSearch(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		me, other := "me", "other"
		a := mkItem(t, s, &CatalogueItem{OwnerID: me, Title: "Capital of Norway", Tags: []string{"geography", "nordic countries"}, Difficulty: 1,
			Language: "en", Topic: "europe"}, catDoc("Capital of Norway?", "Oslo", "Bergen"))
		b := mkItem(t, s, &CatalogueItem{OwnerID: me, Title: "Ångström and Malmö", Difficulty: 3, Language: "sv"},
			&CatalogueDoc{Slides: []model.Slide{{ID: "s", Type: model.WordCloud, Title: "Words"}}})
		c := mkItem(t, s, &CatalogueItem{OwnerID: other, Title: "Org approved", Scope: model.ScopeOrg, Status: model.StatusApproved,
			Tags: []string{"geography"}}, catDoc("Where is Oslo?", "Norway"))
		mkItem(t, s, &CatalogueItem{OwnerID: other, Title: "Org draft", Scope: model.ScopeOrg}, catDoc("Secret Oslo draft"))
		mkItem(t, s, &CatalogueItem{OwnerID: other, Title: "Other personal Oslo"}, catDoc("Oslo"))
		u1 := mkItem(t, s, &CatalogueItem{OwnerID: other, Title: "Unit approved Oslo", Scope: model.ScopeUnit, UnitID: "school", Status: model.StatusApproved}, catDoc("Oslo"))
		u2 := mkItem(t, s, &CatalogueItem{OwnerID: other, Title: "Unit draft Oslo", Scope: model.ScopeUnit, UnitID: "school"}, catDoc("Oslo"))
		rev := mkItem(t, s, &CatalogueItem{OwnerID: other, Title: "Personal in review Oslo"}, catDoc("Oslo"))
		if err := s.SetCatalogueStatus(ctx, rev.ID, 1, []string{model.StatusDraft}, model.StatusReview, other, ""); err != nil {
			t.Fatal(err)
		}
		tpl := &OrgTemplate{ID: model.NewID(), PublisherID: other, Title: "Gallery template Oslo", Category: "quiz", Language: "en",
			Presentation: &model.Presentation{Title: "T", Slides: []model.Slide{{ID: "x", Type: model.Content, Title: "Welcome"}}}}
		if err := s.CreateOrgTemplate(ctx, tpl); err != nil {
			t.Fatal(err)
		}

		search := func(q CatalogueQuery) []string {
			t.Helper()
			if q.Viewer == "" {
				q.Viewer = me
			}
			list, total, err := s.SearchCatalogue(ctx, q)
			if err != nil {
				t.Fatal(err)
			}
			if total < len(list) {
				t.Fatalf("total %d < %d", total, len(list))
			}
			return ids(list)
		}
		same := func(got []string, want ...string) {
			t.Helper()
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("got %q want %q", got, want)
			}
		}
		// A plain reader sees own personal items and approved org items.
		same(search(CatalogueQuery{Sort: "title"}), "Capital of Norway", "Gallery template Oslo", "Org approved", "Ångström and Malmö")
		// Prefix search on title, options, tags; accents folded.
		same(search(CatalogueQuery{Text: "osl"}), "Gallery template Oslo", "Org approved", "Capital of Norway")
		same(search(CatalogueQuery{Text: "angstr malm"}), "Ångström and Malmö")
		same(search(CatalogueQuery{Text: "bergen"}), "Capital of Norway")
		same(search(CatalogueQuery{Text: "nordic"}), "Capital of Norway")
		same(search(CatalogueQuery{Text: "oslo capital"}), "Capital of Norway", "Org approved")
		same(search(CatalogueQuery{Text: "zzzz"}))
		same(search(CatalogueQuery{Text: "because"}), "Org approved", "Capital of Norway") // explanation is searchable
		// Filters.
		same(search(CatalogueQuery{Tags: []string{"geography"}, Sort: "title"}), "Capital of Norway", "Org approved")
		same(search(CatalogueQuery{Tags: []string{"nordic countries"}}), "Capital of Norway")
		same(search(CatalogueQuery{Difficulty: 3}), "Ångström and Malmö")
		same(search(CatalogueQuery{Language: "sv"}), "Ångström and Malmö")
		same(search(CatalogueQuery{SlideType: "word_cloud"}), "Ångström and Malmö")
		same(search(CatalogueQuery{QuizKind: "choice", Sort: "title"}), "Capital of Norway", "Org approved")
		same(search(CatalogueQuery{Kind: "template"}), "Gallery template Oslo")
		same(search(CatalogueQuery{Topic: "europe"}), "Capital of Norway")
		same(search(CatalogueQuery{Owner: me, Sort: "title"}), "Capital of Norway", "Ångström and Malmö")
		same(search(CatalogueQuery{Scope: "org", Sort: "title"}), "Gallery template Oslo", "Org approved")
		same(search(CatalogueQuery{Status: "approved", Sort: "title"}), "Gallery template Oslo", "Org approved")
		same(search(CatalogueQuery{Status: "draft", Sort: "title"}), "Capital of Norway", "Ångström and Malmö")
		// Unit readers see approved unit items; unit admins drafts too.
		same(search(CatalogueQuery{Text: "unit", ReadUnits: []string{"root", "school"}}), "Unit approved Oslo")
		same(search(CatalogueQuery{Text: "unit", ReadUnits: []string{"root", "elsewhere"}}))
		same(search(CatalogueQuery{Text: "unit", ManageUnits: []string{"school"}, Sort: "title"}), "Unit approved Oslo", "Unit draft Oslo")
		same(search(CatalogueQuery{Text: "unit", AllUnits: true, Sort: "title"}), "Unit approved Oslo", "Unit draft Oslo")
		// Org publishers see their own org drafts, managers all; reviewers
		// see items in review.
		same(search(CatalogueQuery{Viewer: other, Text: "org", PublishOrg: true, Sort: "title"}), "Org approved", "Org draft")
		same(search(CatalogueQuery{Text: "org", PublishOrg: true}), "Org approved")
		same(search(CatalogueQuery{Text: "org", ManageOrg: true, Sort: "title"}), "Org approved", "Org draft")
		same(search(CatalogueQuery{Text: "review", Reviewer: true}), "Personal in review Oslo")
		same(search(CatalogueQuery{Text: "review"}))
		// Retired items vanish for readers.
		if err := s.SetCatalogueStatus(ctx, c.ID, 1, []string{model.StatusApproved}, model.StatusRetired, other, ""); err != nil {
			t.Fatal(err)
		}
		same(search(CatalogueQuery{Text: "org"}))
		// Sorting by use and pagination.
		if err := s.RecordCatalogueUse(ctx, []CatalogueUse{{PresentationID: "p1", SlideID: "s1", ItemID: b.ID, Version: 1},
			{PresentationID: "p1", SlideID: "s2", ItemID: b.ID, Version: 1}, {PresentationID: "p2", SlideID: "s1", ItemID: b.ID, Version: 1}}); err != nil {
			t.Fatal(err)
		}
		same(search(CatalogueQuery{Sort: "used", Limit: 1}), "Ångström and Malmö")
		same(search(CatalogueQuery{Sort: "title", Limit: 1, Offset: 1}), "Gallery template Oslo")
		same(search(CatalogueQuery{Sort: "featured", Limit: 1, Offset: 99999}), "Gallery template Oslo")
		same(search(CatalogueQuery{Sort: "bogus", Limit: 999, Featured: true}))
		got, _ := s.GetCatalogueItem(ctx, b.ID)
		if got.Uses != 2 {
			t.Fatalf("uses %d", got.Uses)
		}
		uses, err := s.ListCatalogueUse(ctx, b.ID, 10)
		if err != nil || len(uses) != 3 {
			t.Fatalf("%v %v", uses, err)
		}
		_, _, _ = a, u1, u2
	})
}

func TestCatalogue_LogicTerms(t *testing.T) {
	got := CatalogueTerms("Ångström, Ærø — naïve 42 Ωmega")
	want := []string{"angstrom", "aero", "naive", "42", "q3c9mega"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("%q", got)
	}
	if termOf("abcdefghijklmnopqrstuvwxyzabcdefghijkl") != "abcdefghijklmnopqrstuvwxyzabcdef" {
		t.Fatal("term not truncated")
	}
	if termOf("ωωωωωωωωωωωω") == "" || len(termOf("ωωωωωωωωωωωω")) > MaxCatalogueTermBytes {
		t.Fatal("wide term")
	}
	for w, hi := range map[string]string{"abc": "abd", "az": "b", "a9": "aa", "zz": "", "": ""} {
		if termUpper(w) != hi {
			t.Errorf("upper(%q)=%q", w, termUpper(w))
		}
	}
	if TagTerm("Nordic  Countries") != "#nordic countries" {
		t.Fatal(TagTerm("Nordic Countries"))
	}
	if len(SearchWords("a b c d e f g h i j k")) != MaxSearchWords {
		t.Fatal("search words not bounded")
	}
	// Terms per item are bounded.
	it := &CatalogueItem{Title: "x"}
	d := &CatalogueDoc{}
	for i := 0; i < 400; i++ {
		d.Slides = append(d.Slides, model.Slide{Title: fmt.Sprintf("word%d", i)})
	}
	if n := len(itemTerms(it, d)); n != MaxCatalogueTerms {
		t.Fatalf("terms %d", n)
	}
}

func TestCatalogue_LogicDrawsSettingsAndErasure(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		for i := 0; i < MaxDrawsKept+2; i++ {
			if err := s.RecordDraw(ctx, &CatalogueDraw{PresentationID: "p", RunID: "r", Items: []DrawnItem{{ItemID: "i", Version: 1, SlideID: "s", Title: "Q"}}}); err != nil {
				t.Fatal(err)
			}
		}
		draws, err := s.ListDraws(ctx, "p")
		if err != nil || len(draws) != MaxDrawsKept || draws[0].Items[0].Title != "Q" {
			t.Fatalf("%d %v", len(draws), err)
		}
		if v, err := s.GetSetting(ctx, SettingCatalogueApprovedOnly); err != nil || v != "" {
			t.Fatal(v, err)
		}
		for _, v := range []string{"1", "0"} {
			if err := s.PutSetting(ctx, SettingCatalogueApprovedOnly, v, "adm"); err != nil {
				t.Fatal(err)
			}
			if got, _ := s.GetSetting(ctx, SettingCatalogueApprovedOnly); got != v {
				t.Fatal(got)
			}
		}
		// Deleting a presentation forgets its usage and draws; deleting an
		// account removes its personal items but keeps shared ones.
		u := newUser("gone@x.se", "presenter")
		if err := s.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		p := &model.Presentation{ID: model.NewID(), OwnerID: u.ID, Title: "P", Code: "123456", Slides: []model.Slide{}}
		if err := s.CreatePresentation(ctx, p, 6); err != nil {
			t.Fatal(err)
		}
		mine := mkItem(t, s, &CatalogueItem{OwnerID: u.ID, Title: "mine"}, catDoc("q"))
		shared := mkItem(t, s, &CatalogueItem{OwnerID: u.ID, Title: "shared", Scope: model.ScopeOrg}, catDoc("q"))
		_ = s.RecordCatalogueUse(ctx, []CatalogueUse{{PresentationID: p.ID, SlideID: "s", ItemID: shared.ID, Version: 1}})
		_ = s.RecordDraw(ctx, &CatalogueDraw{PresentationID: p.ID, Items: []DrawnItem{}})
		if err := s.DeletePresentation(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
		if l, _ := s.ListCatalogueUse(ctx, shared.ID, 10); len(l) != 0 {
			t.Fatal("usage kept")
		}
		if l, _ := s.ListDraws(ctx, p.ID); len(l) != 0 {
			t.Fatal("draws kept")
		}
		if err := s.DeleteUser(ctx, u.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.GetCatalogueItem(ctx, mine.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal("personal item kept")
		}
		if got, err := s.GetCatalogueItem(ctx, shared.ID); err != nil || got.OwnerName != "" {
			t.Fatal("shared item lost", err)
		}
	})
}

func TestCatalogue_CorruptDraw(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		if _, err := s.exec(ctx, `INSERT INTO catalogue_draws (id,presentation_id,run_id,items,created_at) VALUES (?,?,?,?,?)`, "d", "p", "", "{", 1); err != nil {
			t.Fatal(err)
		}
		if _, err := s.ListDraws(ctx, "p"); err == nil {
			t.Fatal("corrupt draw accepted")
		}
	})
}

// TestCatalogue_RegressionMigrationMovesTemplates opens a database at the
// schema before the catalogue with a gallery template, then upgrades it:
// the template is an approved organisation item, indexed for search.
func TestCatalogue_RegressionMigrationMovesTemplates(t *testing.T) {
	old := migrations
	defer func() { migrations = old }()
	dsn := "file:" + filepath.Join(t.TempDir(), "m.db")
	at := -1
	for i, m := range old {
		if len(m) > 0 && &m[0] == &catalogueMigration[0] {
			at = i
		}
	}
	if at < 0 {
		t.Fatal("catalogueMigration not registered")
	}
	migrations = old[:at]
	s, err := Open(ctx, "sqlite", dsn, Options{})
	if err != nil {
		t.Fatal(err)
	}
	doc := `{"title":"Deck","settings":{"theme":"dark"},"slides":[{"id":"a","type":"quiz","title":"Fjord trivia"}]}`
	if _, err := s.exec(ctx, `INSERT INTO org_templates (id,source_id,publisher_id,title,description,category,language,doc,featured,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`, "tpl1", "src", "pub", "Fjords", "Old template", "quiz", "nb", doc, 1, 10, 20); err != nil {
		t.Fatal(err)
	}
	s.Close()
	migrations = old
	s, err = Open(ctx, "sqlite", dsn, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	tpl, err := s.GetOrgTemplate(ctx, "tpl1")
	if err != nil || tpl.Title != "Fjords" || !tpl.Featured || tpl.Presentation.Settings.Theme != "dark" || tpl.SourceID != "src" || tpl.CreatedAt != 10 {
		t.Fatalf("%+v %v", tpl, err)
	}
	list, _, err := s.SearchCatalogue(ctx, CatalogueQuery{Viewer: "x", Text: "fjord"})
	if err != nil || len(list) != 1 || list[0].Kind != "template" || list[0].Slides != 1 {
		t.Fatalf("%v %v", list, err)
	}
}
