package store

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func mkPres(t *testing.T, s *Store, owner, title string) *model.Presentation {
	t.Helper()
	p := &model.Presentation{ID: model.NewID(), OwnerID: owner, Title: title, Slides: []model.Slide{}}
	if err := model.Normalize(p); err != nil {
		t.Fatal(err)
	}
	if err := s.CreatePresentation(ctx, p, 6); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFolders_LogicCRUDAndCounts(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		a := &Folder{ID: model.NewID(), OwnerID: "u1", Name: "Kurser åäö"}
		b := &Folder{ID: model.NewID(), OwnerID: "u1", Name: "arkiv"}
		other := &Folder{ID: model.NewID(), OwnerID: "u2", Name: "Kurser åäö"} // same name, other user
		for _, f := range []*Folder{a, b, other} {
			if err := s.CreateFolder(ctx, f); err != nil {
				t.Fatal(err)
			}
		}
		p1, p2 := mkPres(t, s, "u1", "One"), mkPres(t, s, "u1", "Two")
		if err := s.SetPresentationFolder(ctx, "u1", p1.ID, a.ID); err != nil {
			t.Fatal(err)
		}
		if err := s.SetPresentationFolder(ctx, "u1", p2.ID, a.ID); err != nil {
			t.Fatal(err)
		}
		// Moving is an upsert.
		if err := s.SetPresentationFolder(ctx, "u1", p2.ID, b.ID); err != nil {
			t.Fatal(err)
		}
		list, err := s.ListFolders(ctx, "u1")
		if err != nil || len(list) != 2 {
			t.Fatalf("list = %v %v", list, err)
		}
		if list[0].Name != "arkiv" || list[0].Count != 1 || list[1].Count != 1 {
			t.Fatalf("sorted with counts = %+v", list)
		}
		m, _ := s.PresentationFolders(ctx, "u1")
		if m[p1.ID] != a.ID || m[p2.ID] != b.ID {
			t.Fatalf("filings = %v", m)
		}
		if n, _ := s.CountFolders(ctx, "u1"); n != 2 {
			t.Fatalf("count = %d", n)
		}
		if err := s.RenameFolder(ctx, b.ID, "Archive"); err != nil {
			t.Fatal(err)
		}
		if f, err := s.GetFolder(ctx, b.ID); err != nil || f.Name != "Archive" || f.OwnerID != "u1" {
			t.Fatalf("get = %+v %v", f, err)
		}
		if err := s.SetPresentationFolder(ctx, "u1", p1.ID, ""); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteFolder(ctx, b.ID); err != nil {
			t.Fatal(err)
		}
		m, _ = s.PresentationFolders(ctx, "u1")
		if len(m) != 0 {
			t.Fatalf("filings after delete = %v", m)
		}
	})
}

func TestFolders_NegativeDuplicatesAndMissing(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		f := &Folder{ID: model.NewID(), OwnerID: "u1", Name: "Team"}
		if err := s.CreateFolder(ctx, f); err != nil {
			t.Fatal(err)
		}
		if err := s.CreateFolder(ctx, &Folder{ID: model.NewID(), OwnerID: "u1", Name: "TEAM"}); !errors.Is(err, ErrConflict) {
			t.Fatalf("case-insensitive duplicate: %v", err)
		}
		g := &Folder{ID: model.NewID(), OwnerID: "u1", Name: "Other"}
		_ = s.CreateFolder(ctx, g)
		if err := s.RenameFolder(ctx, g.ID, "team"); !errors.Is(err, ErrConflict) {
			t.Fatalf("rename to duplicate: %v", err)
		}
		if err := s.RenameFolder(ctx, "nope", "x"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("rename missing: %v", err)
		}
		if err := s.DeleteFolder(ctx, "nope"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("delete missing: %v", err)
		}
		if _, err := s.GetFolder(ctx, "nope"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("get missing: %v", err)
		}
	})
}

func TestTags_LogicReplaceAndOwnerScope(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		p1, p2 := mkPres(t, s, "u1", "One"), mkPres(t, s, "u2", "Two")
		if err := s.SetTags(ctx, p1.ID, []string{"zeta", "alfa", "möte"}); err != nil {
			t.Fatal(err)
		}
		if err := s.SetTags(ctx, p2.ID, []string{"alfa"}); err != nil {
			t.Fatal(err)
		}
		mine, err := s.Tags(ctx, "u1")
		if err != nil || len(mine) != 1 || fmt.Sprint(mine[p1.ID]) != "[alfa möte zeta]" {
			t.Fatalf("owner tags = %v %v", mine, err)
		}
		all, _ := s.Tags(ctx, "")
		if len(all) != 2 {
			t.Fatalf("all tags = %v", all)
		}
		if err := s.SetTags(ctx, p1.ID, nil); err != nil {
			t.Fatal(err)
		}
		mine, _ = s.Tags(ctx, "u1")
		if len(mine) != 0 {
			t.Fatalf("cleared tags = %v", mine)
		}
		if err := s.SetTags(ctx, p1.ID, []string{"dup", "dup"}); !errors.Is(err, ErrConflict) {
			t.Fatalf("duplicate tag rows: %v", err)
		}
		// The failed replace rolled back: no partial rows.
		mine, _ = s.Tags(ctx, "u1")
		if len(mine) != 0 {
			t.Fatalf("partial tags = %v", mine)
		}
	})
}

func TestOrganisation_LogicCascadeOnDelete(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		u := newUser("org@example.com", "presenter")
		if err := s.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		p := mkPres(t, s, u.ID, "P")
		f := &Folder{ID: model.NewID(), OwnerID: u.ID, Name: "F"}
		_ = s.CreateFolder(ctx, f)
		_ = s.SetPresentationFolder(ctx, u.ID, p.ID, f.ID)
		_ = s.SetTags(ctx, p.ID, []string{"x"})
		if err := s.DeletePresentation(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
		if tags, _ := s.Tags(ctx, ""); len(tags) != 0 {
			t.Fatalf("tags survived = %v", tags)
		}
		if m, _ := s.PresentationFolders(ctx, u.ID); len(m) != 0 {
			t.Fatalf("filing survived = %v", m)
		}
		if err := s.DeleteUser(ctx, u.ID); err != nil {
			t.Fatal(err)
		}
		if l, _ := s.ListFolders(ctx, u.ID); len(l) != 0 {
			t.Fatalf("folders survived = %v", l)
		}
	})
}

func TestFolders_ConcurrencyUniqueName(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		var wg sync.WaitGroup
		var mu sync.Mutex
		ok := 0
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if s.CreateFolder(ctx, &Folder{ID: model.NewID(), OwnerID: "u1", Name: "Same"}) == nil {
					mu.Lock()
					ok++
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		if ok != 1 {
			t.Fatalf("%d concurrent creates of one name succeeded", ok)
		}
	})
}

func TestFolders_EncodingNames(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		names := []string{"Möten 🗓️", "Æble øl", "Ääkköset", "日本語"}
		for _, n := range names {
			if err := s.CreateFolder(ctx, &Folder{ID: model.NewID(), OwnerID: "enc", Name: n}); err != nil {
				t.Fatalf("%q: %v", n, err)
			}
		}
		if err := s.CreateFolder(ctx, &Folder{ID: model.NewID(), OwnerID: "enc", Name: "äÄKKÖSET"}); !errors.Is(err, ErrConflict) {
			t.Fatalf("Unicode case fold duplicate: %v", err)
		}
		l, _ := s.ListFolders(ctx, "enc")
		if len(l) != len(names) {
			t.Fatalf("list = %v", l)
		}
	})
}
