package store

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func TestUpdatePresentationRev_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		p := samplePres("o1")
		if err := s.CreatePresentation(ctx, p, 6); err != nil {
			t.Fatal(err)
		}
		if p.Revision != 1 {
			t.Fatalf("revision %d", p.Revision)
		}
		p.Title = "Two"
		p.Collab = &model.CollabMeta{Slides: map[string]model.Stamp{p.Slides[0].ID: {Rev: 2, By: "u"}}, Settings: model.Stamp{Rev: 2, By: "u"}}
		if err := s.UpdatePresentationRev(ctx, p, 1); err != nil || p.Revision != 2 {
			t.Fatalf("%v %d", err, p.Revision)
		}
		got, _ := s.GetPresentation(ctx, p.ID)
		if got.Revision != 2 || got.Title != "Two" || got.Collab.SlideStamp(p.Slides[0].ID).By != "u" {
			t.Fatalf("%+v", got)
		}
		if err := s.UpdatePresentationRev(ctx, p, 1); !errors.Is(err, ErrStale) {
			t.Fatalf("stale: %v", err)
		}
		missing := samplePres("o1")
		if err := s.UpdatePresentationRev(ctx, missing, 1); !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing: %v", err)
		}
		// The legacy update bumps the revision too.
		if err := s.UpdatePresentation(ctx, got, 0); err != nil || got.Revision != 3 {
			t.Fatalf("%v %d", err, got.Revision)
		}
	})
}

func TestUpdatePresentationRev_Concurrency(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		p := samplePres("o1")
		if err := s.CreatePresentation(ctx, p, 6); err != nil {
			t.Fatal(err)
		}
		var wins, stale atomic.Int32
		var wg sync.WaitGroup
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				cp := *p
				switch err := s.UpdatePresentationRev(ctx, &cp, 1); {
				case err == nil:
					wins.Add(1)
				case errors.Is(err, ErrStale):
					stale.Add(1)
				default:
					t.Error(err)
				}
			}()
		}
		wg.Wait()
		if wins.Load() != 1 || stale.Load() != 9 {
			t.Fatalf("wins %d stale %d", wins.Load(), stale.Load())
		}
	})
}

func TestOrgTemplates_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		u := newUser("pub@x.se", "admin")
		u.Name = "Pub Lisher"
		if err := s.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		p := samplePres(u.ID)
		a := &OrgTemplate{ID: model.NewID(), SourceID: p.ID, PublisherID: u.ID, Title: "A – åäö", Description: "d", Category: "quiz", Language: "sv", Presentation: p}
		b := &OrgTemplate{ID: model.NewID(), SourceID: p.ID, PublisherID: "gone", Title: "B", Category: "survey", Language: "en", Presentation: &model.Presentation{}}
		for _, x := range []*OrgTemplate{a, b} {
			if err := s.CreateOrgTemplate(ctx, x); err != nil {
				t.Fatal(err)
			}
		}
		got, err := s.GetOrgTemplate(ctx, a.ID)
		if err != nil || got.PublisherName != "Pub Lisher" || got.Title != a.Title || len(got.Presentation.Slides) != 1 || got.Presentation.Title != p.Title {
			t.Fatalf("%v %+v", err, got)
		}
		if err := s.SetOrgTemplateFeatured(ctx, b.ID, true); err != nil {
			t.Fatal(err)
		}
		list, err := s.ListOrgTemplates(ctx)
		if err != nil || len(list) != 2 || list[0].ID != b.ID || !list[0].Featured || list[0].PublisherName != "" || list[0].Presentation.Slides == nil {
			t.Fatalf("%v %+v", err, list)
		}
		if n, _ := s.CountOrgTemplates(ctx); n != 2 {
			t.Fatal(n)
		}
		if err := s.DeleteOrgTemplate(ctx, a.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.GetOrgTemplate(ctx, a.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if err := s.DeleteOrgTemplate(ctx, a.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if err := s.SetOrgTemplateFeatured(ctx, a.ID, true); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if ok, err := s.MediaExists(ctx, "nope"); ok || err != nil {
			t.Fatal(ok, err)
		}
	})
}

func TestOrgTemplates_CorruptDocument(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		id := model.NewID()
		if err := s.CreateOrgTemplate(ctx, &OrgTemplate{ID: id, Title: "t", Category: "quiz", Language: "en", Presentation: &model.Presentation{}}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.exec(ctx, `UPDATE catalogue_versions SET doc=? WHERE item_id=?`, "{not json", id); err != nil {
			t.Fatal(err)
		}
		if _, err := s.GetOrgTemplate(ctx, id); err == nil {
			t.Fatal("corrupt document accepted")
		}
		if _, err := s.ListOrgTemplates(ctx); err == nil {
			t.Fatal("corrupt document listed")
		}
	})
}
