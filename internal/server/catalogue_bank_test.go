package server

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/questionbank"
	"github.com/rom/plenum/internal/store"
)

func loadBank(t *testing.T) *questionbank.Bank {
	t.Helper()
	b, err := questionbank.Load()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Every question of the bank, in every language, passes the validation
// that user content gets when it is saved to the catalogue, and no title
// collides with a question taken from the built-in examples (which would
// make the de-duplication skip it).
func TestCatalogueBank_ValidLikeUserContent(t *testing.T) {
	e := newEnv(t)
	useExamples(t, e)
	ctx := context.Background()
	example := map[string]bool{}
	for _, si := range e.srv.exampleItems() {
		example[si.in.Kind+"\x00"+si.in.Language+"\x00"+strings.ToLower(si.in.Title)] = true
	}
	items := e.srv.bankItems()
	b := loadBank(t)
	if want := (len(b.Questions) + len(b.Sets)) * len(questionbank.Langs); len(items) != want {
		t.Fatalf("%d bank items, want %d", len(items), want)
	}
	groups := map[string]map[string]bool{}
	for _, si := range items {
		if example[si.in.Kind+"\x00"+si.in.Language+"\x00"+strings.ToLower(si.in.Title)] {
			t.Errorf("bank title %q (%s) is also an example question", si.in.Title, si.in.Language)
		}
		if len(si.in.group) > 64 || !strings.HasPrefix(si.in.group, "starter") {
			t.Fatalf("group %q", si.in.group)
		}
		if groups[si.in.group] == nil {
			groups[si.in.group] = map[string]bool{}
		}
		if groups[si.in.group][si.in.Language] {
			t.Fatalf("group %s has two %s items", si.in.group, si.in.Language)
		}
		groups[si.in.group][si.in.Language] = true
		c, err := e.srv.catalogueCtx(ctx, e.adminUser())
		if err != nil {
			t.Fatal(err)
		}
		it := &store.CatalogueItem{Kind: si.in.Kind}
		in := si.in
		if err := e.srv.applyMeta(c, it, &in); err != nil {
			t.Fatalf("%s (%s): %v", si.in.Title, si.in.Language, err)
		}
		if err := e.srv.cleanDoc(ctx, si.in.Kind, si.in.Language, si.doc); err != nil {
			t.Fatalf("%s (%s): %v", si.in.Title, si.in.Language, err)
		}
	}
	for g, langs := range groups {
		if len(langs) != len(questionbank.Langs) {
			t.Fatalf("group %s: %v", g, langs)
		}
	}
}

func (e *env) adminUser() *store.User {
	e.t.Helper()
	users, err := e.st.ListUsers(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	for _, u := range users {
		if u.Role == auth.RoleAdmin {
			return u
		}
	}
	e.t.Fatal("no administrator")
	return nil
}

type bankItem struct {
	ID               string `json:"id"`
	Kind             string `json:"kind"`
	Title            string `json:"title"`
	Language         string `json:"language"`
	Topic            string `json:"topic"`
	Status           string `json:"status"`
	TranslationGroup string `json:"translation_group"`
	Translations     []struct {
		ID       string `json:"id"`
		Language string `json:"language"`
		Title    string `json:"title"`
		CanUse   bool   `json:"can_use"`
	} `json:"translations"`
}

func (c *client) bankList(query string) ([]bankItem, int) {
	c.e.t.Helper()
	var l struct {
		Items []bankItem `json:"items"`
		Total int        `json:"total"`
	}
	r := c.do("GET", "/api/v1/catalogue"+query, nil)
	if r.code != 200 {
		c.e.t.Fatalf("%s: %d %s", query, r.code, r.body)
	}
	r.json(c.e.t, &l)
	return l.Items, l.Total
}

func TestCatalogueBank_InstalledAsLinkedTranslations(t *testing.T) {
	e := newEnv(t)
	e.srv.templates = nil // the question bank only
	ctx := context.Background()
	b := loadBank(t)
	var out struct {
		Added int `json:"added"`
	}
	mustCode(t, e.admin.do("POST", "/api/v1/catalogue/starter", map[string]any{}), 200, "add")
	e.admin.do("POST", "/api/v1/catalogue/starter", map[string]any{}).json(t, &out)
	if out.Added != 0 {
		t.Fatalf("second run added %d", out.Added)
	}
	n, _ := e.st.CountCatalogueItems(ctx, "")
	if want := (len(b.Questions) + len(b.Sets)) * len(questionbank.Langs); n != want {
		t.Fatalf("%d items, want %d", n, want)
	}

	// Each language has every question once, approved, with its topic.
	icebreakers := 0
	for _, q := range b.Questions {
		if q.Category == "icebreakers" {
			icebreakers++
		}
	}
	for _, l := range questionbank.Langs {
		_, total := e.admin.bankList("?kind=question&language=" + l + "&tags=starter")
		if total != len(b.Questions) {
			t.Fatalf("%s: %d questions, want %d", l, total, len(b.Questions))
		}
		_, total = e.admin.bankList("?language=" + l + "&tags=icebreaker")
		if total != icebreakers {
			t.Fatalf("%s: %d icebreakers, want %d", l, total, icebreakers)
		}
	}

	// A question lists its other language versions; so does the detail.
	q := b.Questions[0]
	search := "?language=sv&kind=question&q=" + url.QueryEscape(q.Slides["sv"].Title)
	sv := findGroup(t, e.admin, search, "starter:"+q.ID)
	if sv.TranslationGroup != "starter:"+q.ID || sv.Topic != q.Topic["sv"] || sv.Status != model.StatusApproved || len(sv.Translations) != 4 {
		t.Fatalf("swedish item %+v", sv)
	}
	langs := map[string]string{}
	for _, tr := range sv.Translations {
		if !tr.CanUse || tr.Title != q.Slides[tr.Language].Title {
			t.Fatalf("translation %+v", tr)
		}
		langs[tr.Language] = tr.ID
	}
	if len(langs) != 4 || langs["sv"] != "" {
		t.Fatalf("languages %v", langs)
	}
	var detail struct {
		Item bankItem `json:"item"`
	}
	e.admin.do("GET", "/api/v1/catalogue/"+langs["fi"], nil).json(t, &detail)
	if detail.Item.Language != "fi" || len(detail.Item.Translations) != 4 {
		t.Fatalf("finnish detail %+v", detail.Item)
	}

	// Quiz sets come in every language too.
	_, sets := e.admin.bankList("?kind=quiz&language=nb")
	if sets != len(b.Sets) {
		t.Fatalf("%d norwegian quiz sets, want %d", sets, len(b.Sets))
	}

	// A presenter inserts the version in the presentation's language.
	pres := e.user("p@example.com", auth.RolePresenter)
	p := pres.createPres(&model.Presentation{Title: "Möte", Settings: model.Settings{Language: "fi"},
		Slides: []model.Slide{{Type: model.OpenText, Title: "Alku"}}})
	slides, r := pres.insert(p.ID, map[string]any{"id": langs["fi"]})
	mustCode(t, r, 200, "insert")
	if len(slides) != 1 || slides[0].Title != q.Slides["fi"].Title || slides[0].Source == nil || slides[0].Source.Item != langs["fi"] {
		t.Fatalf("inserted %+v", slides)
	}

	// A retired version disappears from the presenter's translations.
	mustCode(t, e.admin.catStatus(langs["da"], "retire"), 200, "retire")
	seen := findGroup(t, pres, search, "starter:"+q.ID)
	if len(seen.Translations) != 3 {
		t.Fatalf("presenter sees %+v", seen)
	}
	for _, tr := range seen.Translations {
		if tr.Language == "da" {
			t.Fatal("retired translation listed")
		}
	}

	// Re-adding is idempotent per translation group: a renamed copy is
	// not duplicated, a deleted one comes back and joins its group.
	it, err := e.st.GetCatalogueItem(ctx, langs["nb"])
	if err != nil {
		t.Fatal(err)
	}
	it.Title = "Omdøpt av en administrator"
	if err := e.st.UpdateCatalogueMeta(ctx, it); err != nil {
		t.Fatal(err)
	}
	if err := e.st.DeleteCatalogueItem(ctx, langs["fi"]); err != nil {
		t.Fatal(err)
	}
	e.admin.do("POST", "/api/v1/catalogue/starter", map[string]any{}).json(t, &out)
	if out.Added != 1 {
		t.Fatalf("re-adding added %d, want 1", out.Added)
	}
	e.admin.do("GET", "/api/v1/catalogue/"+sv.ID, nil).json(t, &detail)
	found := false
	for _, tr := range detail.Item.Translations {
		found = found || (tr.Language == "fi" && tr.ID != langs["fi"])
	}
	if !found {
		t.Fatalf("the re-added Finnish version is not linked: %+v", detail.Item.Translations)
	}
}

func findGroup(t *testing.T, c *client, query, group string) bankItem {
	t.Helper()
	items, _ := c.bankList(query)
	for _, it := range items {
		if it.TranslationGroup == group {
			return it
		}
	}
	t.Fatalf("%s: no item of group %s in %+v", query, group, items)
	return bankItem{}
}

func TestCatalogueBank_RemoveStarterContent(t *testing.T) {
	e := newEnv(t)
	e.srv.templates = nil // the question bank only, to keep the test fast
	ctx := context.Background()
	pres := e.user("p@example.com", auth.RolePresenter)
	mustCode(t, pres.do("DELETE", "/api/v1/catalogue/starter", nil), 403, "presenter")
	mustCode(t, e.admin.do("POST", "/api/v1/catalogue/starter", map[string]any{}), 200, "add")
	// A personal item that happens to carry the tag is not starter content.
	p := pres.createPres(quizDeck())
	own, r := pres.saveItem(p.ID, map[string]any{"slide_ids": []string{"mc"}, "tags": []string{"starter"}})
	mustCode(t, r, 201, "save")
	before, _ := e.st.CountCatalogueItems(ctx, "")
	var out struct {
		Removed int `json:"removed"`
	}
	r = e.admin.do("DELETE", "/api/v1/catalogue/starter", nil)
	mustCode(t, r, 200, "remove")
	r.json(t, &out)
	if out.Removed != before-1 {
		t.Fatalf("removed %d of %d", out.Removed, before-1)
	}
	if n, _ := e.st.CountCatalogueItems(ctx, ""); n != 1 {
		t.Fatalf("%d items left", n)
	}
	if _, err := e.st.GetCatalogueItem(ctx, own.ID); err != nil {
		t.Fatal("personal item removed:", err)
	}
	if !strings.Contains(e.logText(), "catalogue.starter_remove") {
		t.Fatal("not audited")
	}
	// Nothing left to remove; adding brings everything back.
	e.admin.do("DELETE", "/api/v1/catalogue/starter", nil).json(t, &out)
	if out.Removed != 0 {
		t.Fatalf("second removal %d", out.Removed)
	}
	var added struct {
		Added int `json:"added"`
	}
	e.admin.do("POST", "/api/v1/catalogue/starter", map[string]any{}).json(t, &added)
	if added.Added != before-1 {
		t.Fatalf("added back %d of %d", added.Added, before-1)
	}
}
