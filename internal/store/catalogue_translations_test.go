package store

import (
	"testing"

	"github.com/rom/plenum/internal/model"
)

func TestCatalogue_Translations(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		u := newUser("tr@x.se", "presenter")
		other := newUser("tr2@x.se", "presenter")
		for _, x := range []*User{u, other} {
			if err := s.CreateUser(ctx, x); err != nil {
				t.Fatal(err)
			}
		}
		var made []*CatalogueItem
		for _, l := range []string{"sv", "en", "fi"} {
			it := &CatalogueItem{OwnerID: u.ID, Scope: model.ScopeOrg, Status: model.StatusApproved, Title: "Q " + l, Language: l,
				TranslationGroup: "starter:q"}
			made = append(made, mkItem(t, s, it, catDoc("Q "+l, "a", "b")))
		}
		// A draft in the group, and an item of another group.
		mkItem(t, s, &CatalogueItem{OwnerID: u.ID, Scope: model.ScopeOrg, Title: "Q da", Language: "da", TranslationGroup: "starter:q"},
			catDoc("Q da", "a", "b"))
		mkItem(t, s, &CatalogueItem{OwnerID: u.ID, Scope: model.ScopeOrg, Status: model.StatusApproved, Title: "R", Language: "en",
			TranslationGroup: "starter:r"}, catDoc("R", "a", "b"))

		got, err := s.GetCatalogueItem(ctx, made[0].ID)
		if err != nil || got.TranslationGroup != "starter:q" {
			t.Fatalf("%+v %v", got, err)
		}
		// Another presenter sees the approved versions only, by language.
		m, err := s.Translations(ctx, CatalogueQuery{Viewer: other.ID}, []string{"starter:q", "", "starter:q", "starter:none"})
		if err != nil {
			t.Fatal(err)
		}
		var langs []string
		for _, it := range m["starter:q"] {
			langs = append(langs, it.Language)
		}
		if len(m) != 1 || len(langs) != 3 || langs[0] != "en" || langs[1] != "fi" || langs[2] != "sv" {
			t.Fatalf("%v %v", m, langs)
		}
		// Those who manage organisation items also see the draft.
		m, _ = s.Translations(ctx, CatalogueQuery{Viewer: other.ID, ManageOrg: true}, []string{"starter:q", "starter:r"})
		if len(m["starter:q"]) != 4 || len(m["starter:r"]) != 1 {
			t.Fatalf("%v", m)
		}
		if m, err := s.Translations(ctx, CatalogueQuery{Viewer: other.ID}, nil); err != nil || len(m) != 0 {
			t.Fatal(m, err)
		}
		// Plain items have no group.
		plain := mkItem(t, s, &CatalogueItem{OwnerID: u.ID, Title: "Plain"}, catDoc("Plain", "a", "b"))
		if got, _ := s.GetCatalogueItem(ctx, plain.ID); got.TranslationGroup != "" {
			t.Fatalf("group %q", got.TranslationGroup)
		}
	})
}
