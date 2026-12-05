package server

import (
	"context"
	"strings"
	"testing"

	"github.com/rom/plenum/examples"
	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/store"
)

// useExamples gives the server the real built-in templates.
func useExamples(t *testing.T, e *env) {
	t.Helper()
	ex, err := examples.Load()
	if err != nil {
		t.Fatal(err)
	}
	e.srv.templates = nil
	for _, x := range ex {
		e.srv.templates = append(e.srv.templates, Template{ID: x.ID, Presentation: x.Presentation})
	}
}

type starterList struct {
	Items []struct {
		Kind     string   `json:"kind"`
		Status   string   `json:"status"`
		Scope    string   `json:"scope"`
		Language string   `json:"language"`
		Tags     []string `json:"tags"`
	} `json:"items"`
	Total      int      `json:"total"`
	SlideTypes []string `json:"slide_types"`
	Languages  []string `json:"languages"`
	Facets     struct {
		Kinds      map[string]int `json:"kinds"`
		SlideTypes map[string]int `json:"slide_types"`
		Languages  map[string]int `json:"languages"`
	} `json:"facets"`
	Can struct {
		Starter bool `json:"starter"`
	} `json:"can"`
}

func TestCatalogueStarter_SeededOnceOnEmptyCatalogue(t *testing.T) {
	e := newEnv(t)
	useExamples(t, e)
	ctx := context.Background()
	if err := e.srv.SeedStarterCatalogue(ctx); err != nil {
		t.Fatal(err)
	}
	var l starterList
	e.admin.do("GET", "/api/v1/catalogue?limit=100", nil).json(t, &l)
	if l.Total < 20 || l.Facets.Kinds["quiz"] == 0 || l.Facets.Kinds["question"] == 0 || l.Facets.Kinds["template"] != 0 {
		t.Fatalf("starter content: total %d kinds %v", l.Total, l.Facets.Kinds)
	}
	for _, it := range l.Items {
		if it.Status != "approved" || it.Scope != "org" || !strings.Contains(strings.Join(it.Tags, ","), StarterTag) {
			t.Fatalf("starter item %+v", it)
		}
	}
	if l.Facets.Languages["sv"] == 0 || l.Facets.Languages["nb"] == 0 {
		t.Fatalf("languages %v", l.Facets.Languages)
	}
	// Filters offer only what exists, with counts that match a search.
	for _, st := range l.SlideTypes {
		var f starterList
		e.admin.do("GET", "/api/v1/catalogue?slide_type="+st, nil).json(t, &f)
		if f.Total == 0 || f.Total != l.Facets.SlideTypes[st] {
			t.Fatalf("slide type %s: %d, facet %d", st, f.Total, l.Facets.SlideTypes[st])
		}
	}
	if len(l.Languages) != len(l.Facets.Languages) {
		t.Fatalf("languages %v vs %v", l.Languages, l.Facets.Languages)
	}
	// A presenter sees the organisation's starter content too.
	pres := e.user("p@example.com", auth.RolePresenter)
	var pl starterList
	pres.do("GET", "/api/v1/catalogue", nil).json(t, &pl)
	if pl.Total != l.Total || pl.Can.Starter {
		t.Fatalf("presenter sees %d of %d, can.starter %v", pl.Total, l.Total, pl.Can.Starter)
	}
	// Once only: a second start adds nothing, even after deleting items.
	if err := e.st.DeleteCatalogueItem(ctx, firstID(t, e)); err != nil {
		t.Fatal(err)
	}
	if err := e.srv.SeedStarterCatalogue(ctx); err != nil {
		t.Fatal(err)
	}
	if n, _ := e.st.CountCatalogueItems(ctx, ""); n != l.Total-1 {
		t.Fatalf("after a restart: %d items, want %d", n, l.Total-1)
	}
	if v, _ := e.st.GetSetting(ctx, store.SettingCatalogueStarter); v != "added" {
		t.Fatalf("setting %q", v)
	}
}

func firstID(t *testing.T, e *env) string {
	t.Helper()
	var l struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	e.admin.do("GET", "/api/v1/catalogue?limit=1", nil).json(t, &l)
	if len(l.Items) == 0 {
		t.Fatal("no items")
	}
	return l.Items[0].ID
}

func TestCatalogueStarter_SkippedWhenNotEmptyOrDisabled(t *testing.T) {
	ctx := context.Background()
	// Disabled in the configuration.
	e := newEnv(t, func(c *config.Config) { c.Catalogue.StarterContent = false })
	useExamples(t, e)
	if err := e.srv.SeedStarterCatalogue(ctx); err != nil {
		t.Fatal(err)
	}
	if n, _ := e.st.CountCatalogueItems(ctx, ""); n != 0 {
		t.Fatalf("disabled: %d items", n)
	}
	// A catalogue that already has items is left alone, for good.
	e = newEnv(t)
	useExamples(t, e)
	p := e.admin.createPres(quizDeck())
	if r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/catalogue", map[string]any{"slide_ids": []string{p.Slides[1].ID}}); r.code != 201 {
		t.Fatalf("save: %d %s", r.code, r.body)
	}
	if err := e.srv.SeedStarterCatalogue(ctx); err != nil {
		t.Fatal(err)
	}
	if n, _ := e.st.CountCatalogueItems(ctx, ""); n != 1 {
		t.Fatalf("non-empty catalogue: %d items", n)
	}
	if v, _ := e.st.GetSetting(ctx, store.SettingCatalogueStarter); v != "skipped" {
		t.Fatalf("setting %q", v)
	}
	// No administrator yet: nothing happens and nothing is recorded.
	e = newEnv(t, func(c *config.Config) { c.Auth.LocalEnabled = false })
	useExamples(t, e)
	if err := e.srv.SeedStarterCatalogue(ctx); err != nil {
		t.Fatal(err)
	}
	if v, _ := e.st.GetSetting(ctx, store.SettingCatalogueStarter); v != "" {
		t.Fatalf("no admin: setting %q", v)
	}
}

func TestCatalogueStarter_Endpoint(t *testing.T) {
	e := newEnv(t)
	useExamples(t, e)
	pres := e.user("p@example.com", auth.RolePresenter)
	if r := pres.do("POST", "/api/v1/catalogue/starter", map[string]any{}); r.code != 403 {
		t.Fatalf("presenter: %d %s", r.code, r.body)
	}
	var out struct {
		Added int `json:"added"`
	}
	r := e.admin.do("POST", "/api/v1/catalogue/starter", map[string]any{})
	if r.code != 200 {
		t.Fatalf("admin: %d %s", r.code, r.body)
	}
	r.json(t, &out)
	if out.Added < 20 {
		t.Fatalf("added %d", out.Added)
	}
	// Every built-in item is valid on its own: none is skipped.
	if log := e.logText(); strings.Contains(log, "starter catalogue item skipped") {
		t.Fatalf("starter items skipped:\n%s", log)
	}
	// Running it again does not duplicate anything.
	e.admin.do("POST", "/api/v1/catalogue/starter", map[string]any{}).json(t, &out)
	if out.Added != 0 {
		t.Fatalf("second run added %d", out.Added)
	}
	if !strings.Contains(e.logText(), "catalogue.starter") {
		t.Fatal("not audited")
	}
	// Anonymous callers are refused.
	if r := e.client().do("POST", "/api/v1/catalogue/starter", map[string]any{}); r.code != 401 && r.code != 403 {
		t.Fatalf("anonymous: %d", r.code)
	}
}

func TestStore_ClaimSettingOnce(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ok, err := e.st.ClaimSetting(ctx, "x.once", "a", "u")
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	ok, err = e.st.ClaimSetting(ctx, "x.once", "b", "u")
	if err != nil || ok {
		t.Fatal("second claim", ok, err)
	}
	if v, _ := e.st.GetSetting(ctx, "x.once"); v != "a" {
		t.Fatal(v)
	}
}
