package store

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/model"
)

func addVersion(t *testing.T, s *Store, p *model.Presentation, kind, name string, lim VersionLimits) *Version {
	t.Helper()
	v := &Version{ID: model.NewID(), Kind: kind, Reason: ReasonEdit, Name: name, AuthorID: p.OwnerID}
	if kind == VersionNamed {
		v.Reason = ReasonManual
	}
	if err := s.AddVersion(ctx, v, p, lim); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestVersions_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		u := newUser("ver@x.se", auth.RolePresenter)
		u.Name = "Vera"
		if err := s.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		p := samplePres(u.ID)
		if err := s.CreatePresentation(ctx, p, 6); err != nil {
			t.Fatal(err)
		}
		if _, err := s.LatestVersion(ctx, p.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("latest of none: %v", err)
		}
		v1 := addVersion(t, s, p, VersionAuto, "", VersionLimits{})
		if v1.Seq != 1 || v1.Revision != p.Revision || v1.Slides != 1 || v1.Size <= 0 || v1.SavedAt != v1.CreatedAt || string(v1.Summary) != "{}" {
			t.Fatalf("%+v", v1)
		}
		p.Title = "Second"
		p.Slides = append(p.Slides, model.Slide{ID: model.NewID(), Type: model.Content, Title: "Two"})
		v2 := &Version{ID: model.NewID(), Kind: VersionNamed, Reason: ReasonManual, Name: "Before review", AuthorID: u.ID,
			Summary: json.RawMessage(`{"added":1}`), SavedAt: 42}
		if err := s.AddVersion(ctx, v2, p, VersionLimits{}); err != nil || v2.Seq != 2 || v2.SavedAt != 42 {
			t.Fatalf("%v %+v", err, v2)
		}
		list, err := s.ListVersions(ctx, p.ID)
		if err != nil || len(list) != 2 || list[0].ID != v2.ID || list[0].AuthorName != "Vera" || list[0].AuthorEmail != "ver@x.se" ||
			string(list[0].Summary) != `{"added":1}` || list[0].Doc != nil {
			t.Fatalf("%v %+v", err, list)
		}
		latest, err := s.LatestVersion(ctx, p.ID)
		if err != nil || latest.ID != v2.ID {
			t.Fatalf("%v %+v", err, latest)
		}
		got, err := s.GetVersion(ctx, p.ID, v1.ID)
		if err != nil || got.Doc == nil || got.Doc.Title != "Quarterly – åäö ✓" || len(got.Doc.Slides) != 1 || got.Doc.ID != p.ID {
			t.Fatalf("%v %+v", err, got)
		}
		prev, err := s.PreviousVersion(ctx, p.ID, v2.Seq)
		if err != nil || prev.ID != v1.ID {
			t.Fatalf("%v %+v", err, prev)
		}
		if _, err := s.PreviousVersion(ctx, p.ID, v1.Seq); !errors.Is(err, ErrNotFound) {
			t.Fatalf("before first: %v", err)
		}
		docs, err := s.VersionDocs(ctx, p.ID)
		if err != nil || len(docs) != 2 || docs[0].ID != v1.ID || len(docs[1].Doc.Slides) != 2 {
			t.Fatalf("%v %+v", err, docs)
		}
		// Another presentation's id never finds the version.
		if _, err := s.GetVersion(ctx, "other", v1.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("cross presentation: %v", err)
		}
		// Naming an automatic version makes it a named one.
		if err := s.NameVersion(ctx, p.ID, v1.ID, "Kept", VersionLimits{}); err != nil {
			t.Fatal(err)
		}
		if err := s.NameVersion(ctx, p.ID, v1.ID, "Kept", VersionLimits{}); err != nil {
			t.Fatalf("same name again: %v", err)
		}
		got, _ = s.GetVersion(ctx, p.ID, v1.ID)
		if got.Kind != VersionNamed || got.Name != "Kept" {
			t.Fatalf("%+v", got)
		}
		if err := s.NameVersion(ctx, p.ID, "missing", "x", VersionLimits{}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing: %v", err)
		}
		if err := s.DeleteVersion(ctx, p.ID, v1.ID); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteVersion(ctx, p.ID, v1.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("twice: %v", err)
		}
		// The sequence keeps counting after a delete of an older version.
		v3 := addVersion(t, s, p, VersionAuto, "", VersionLimits{})
		if v3.Seq != 3 {
			t.Fatalf("seq %d", v3.Seq)
		}
		// Deleting the author keeps the versions without the author.
		if err := s.DeleteUser(ctx, u.ID); err != nil {
			t.Fatal(err)
		}
		list, _ = s.ListVersions(ctx, p.ID)
		if len(list) != 2 || list[0].AuthorID != "" || list[0].AuthorName != "" {
			t.Fatalf("%+v", list)
		}
	})
}

func TestVersions_BoundaryPruneAndLimits(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		p := samplePres("o1")
		if err := s.CreatePresentation(ctx, p, 6); err != nil {
			t.Fatal(err)
		}
		lim := VersionLimits{MaxAuto: 2, MaxNamed: 1}
		named := addVersion(t, s, p, VersionNamed, "Keep me", lim)
		a1 := addVersion(t, s, p, VersionAuto, "", lim)
		addVersion(t, s, p, VersionAuto, "", lim)
		addVersion(t, s, p, VersionAuto, "", lim)
		list, _ := s.ListVersions(ctx, p.ID)
		if len(list) != 3 || list[2].ID != named.ID {
			t.Fatalf("pruning kept %+v", list)
		}
		for _, v := range list {
			if v.ID == a1.ID {
				t.Fatal("the oldest automatic version was not pruned")
			}
		}
		// The named limit refuses more named versions, and naming an
		// automatic one.
		v := &Version{ID: model.NewID(), Kind: VersionNamed, Reason: ReasonManual, Name: "Two"}
		if err := s.AddVersion(ctx, v, p, lim); !errors.Is(err, ErrVersionLimit) {
			t.Fatalf("named limit: %v", err)
		}
		if err := s.NameVersion(ctx, p.ID, list[0].ID, "x", lim); !errors.Is(err, ErrVersionLimit) {
			t.Fatalf("name limit: %v", err)
		}
		// Renaming the named one is fine at the limit.
		if err := s.NameVersion(ctx, p.ID, named.ID, "Renamed", lim); err != nil {
			t.Fatal(err)
		}
		// A byte budget prunes automatic versions and refuses named ones
		// that do not fit.
		size := list[0].Size
		tight := VersionLimits{MaxAuto: 10, MaxNamed: 10, MaxBytes: size * 2}
		addVersion(t, s, p, VersionAuto, "", tight)
		list, _ = s.ListVersions(ctx, p.ID)
		var total int64
		for _, v := range list {
			total += v.Size
		}
		if total > tight.MaxBytes || len(list) != 2 {
			t.Fatalf("bytes %d > %d: %+v", total, tight.MaxBytes, list)
		}
		v = &Version{ID: model.NewID(), Kind: VersionNamed, Reason: ReasonManual, Name: "Big"}
		if err := s.AddVersion(ctx, v, p, VersionLimits{MaxBytes: size}); !errors.Is(err, ErrVersionLimit) {
			t.Fatalf("named bytes: %v", err)
		}
		// A duplicate id is a conflict, not a silent overwrite.
		dup := &Version{ID: named.ID, Kind: VersionAuto, Reason: ReasonEdit}
		if err := s.AddVersion(ctx, dup, p, VersionLimits{}); !errors.Is(err, ErrConflict) {
			t.Fatalf("duplicate id: %v", err)
		}
		// Deleting the presentation deletes its versions.
		if err := s.DeletePresentation(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
		if list, _ := s.ListVersions(ctx, p.ID); len(list) != 0 {
			t.Fatalf("left behind: %+v", list)
		}
	})
}

func TestVersions_NegativeCorrupt(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		p := samplePres("o1")
		if err := s.CreatePresentation(ctx, p, 6); err != nil {
			t.Fatal(err)
		}
		v := addVersion(t, s, p, VersionAuto, "", VersionLimits{})
		if _, err := s.exec(ctx, `UPDATE presentation_versions SET doc=?,summary=? WHERE id=?`, "{broken", "nope", v.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.GetVersion(ctx, p.ID, v.ID); err == nil {
			t.Fatal("corrupt document accepted")
		}
		if _, err := s.VersionDocs(ctx, p.ID); err == nil {
			t.Fatal("corrupt document listed")
		}
		list, err := s.ListVersions(ctx, p.ID)
		if err != nil || string(list[0].Summary) != "{}" {
			t.Fatalf("%v %+v", err, list)
		}
		// A document without slides reads as an empty list.
		if _, err := s.exec(ctx, `UPDATE presentation_versions SET doc=? WHERE id=?`, `{"title":"x"}`, v.ID); err != nil {
			t.Fatal(err)
		}
		got, err := s.GetVersion(ctx, p.ID, v.ID)
		if err != nil || got.Doc.Slides == nil {
			t.Fatalf("%v %+v", err, got)
		}
	})
}

func TestVersionSlides_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		p := samplePres("o1")
		p.Slides = append(p.Slides, model.Slide{ID: "second0000000000", Type: model.Content, Title: "Two"})
		if err := s.CreatePresentation(ctx, p, 6); err != nil {
			t.Fatal(err)
		}
		addVersion(t, s, p, VersionAuto, "", VersionLimits{})
		p.Slides = p.Slides[:1]
		addVersion(t, s, p, VersionAuto, "", VersionLimits{})
		list, err := s.VersionSlides(ctx, p.ID, "second0000000000")
		if err != nil || len(list) != 2 {
			t.Fatalf("%v %+v", err, list)
		}
		if list[0].Slide == nil || list[0].Slide.Title != "Two" || list[0].Index != 1 || list[0].After != p.Slides[0].ID {
			t.Fatalf("%+v", list[0])
		}
		if list[1].Slide != nil || list[1].Index != -1 || list[1].Seq != 2 {
			t.Fatalf("%+v", list[1])
		}
		first, err := s.VersionSlides(ctx, p.ID, p.Slides[0].ID)
		if err != nil || first[0].After != "" || first[0].Index != 0 {
			t.Fatalf("%v %+v", err, first)
		}
		// Corrupt documents are reported, not skipped.
		for _, doc := range []string{"{broken", `{"slides":[1]}`, `{"slides":[{"id":"second0000000000","title":5}]}`} {
			if _, err := s.exec(ctx, `UPDATE presentation_versions SET doc=?,summary=? WHERE presentation_id=? AND seq=1`, doc, "x", p.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := s.VersionSlides(ctx, p.ID, "second0000000000"); err == nil {
				t.Fatalf("corrupt %s accepted", doc)
			}
		}
	})
}
