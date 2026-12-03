package store

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
)

func TestReportDefinitions_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		p := samplePres("o1")
		if err := s.CreatePresentation(ctx, p, 6); err != nil {
			t.Fatal(err)
		}
		d := &ReportDefinition{PresentationID: p.ID, Name: "Board – åäö", Spec: `{"format":"pdf"}`, CreatedBy: "o1"}
		if err := s.CreateReportDefinition(ctx, d); err != nil || d.ID == "" || d.CreatedAt == 0 {
			t.Fatalf("%v %+v", err, d)
		}
		got, err := s.GetReportDefinition(ctx, p.ID, d.ID)
		if err != nil || got.Name != d.Name || got.Spec != d.Spec {
			t.Fatalf("%v %+v", err, got)
		}
		d.Name, d.Spec = "Renamed", `{"format":"xlsx"}`
		if err := s.UpdateReportDefinition(ctx, d); err != nil {
			t.Fatal(err)
		}
		list, err := s.ListReportDefinitions(ctx, p.ID)
		if err != nil || len(list) != 1 || list[0].Name != "Renamed" || list[0].Spec != `{"format":"xlsx"}` {
			t.Fatalf("%v %+v", err, list)
		}
		// Another presentation cannot see or change it.
		if _, err := s.GetReportDefinition(ctx, "other", d.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("cross-presentation get: %v", err)
		}
		if err := s.DeleteReportDefinition(ctx, "other", d.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("cross-presentation delete: %v", err)
		}
		if err := s.UpdateReportDefinition(ctx, &ReportDefinition{PresentationID: "other", ID: d.ID}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("cross-presentation update: %v", err)
		}
		if err := s.DeleteReportDefinition(ctx, p.ID, d.ID); err != nil {
			t.Fatal(err)
		}
		// Bounded per presentation, and removed with the presentation.
		for i := 0; i < MaxReportDefinitions; i++ {
			if err := s.CreateReportDefinition(ctx, &ReportDefinition{PresentationID: p.ID, Name: fmt.Sprint(i), Spec: "{}"}); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.CreateReportDefinition(ctx, &ReportDefinition{PresentationID: p.ID, Name: "x", Spec: "{}"}); !errors.Is(err, ErrTooManyReports) {
			t.Fatalf("limit: %v", err)
		}
		if err := s.DeletePresentation(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
		if list, _ := s.ListReportDefinitions(ctx, p.ID); len(list) != 0 {
			t.Fatalf("left after delete: %d", len(list))
		}
	})
}

func TestLoadResponses_LogicSelectedSlides(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		var ops []Op
		for i := 0; i < 3; i++ {
			for _, sl := range []string{"a", "b", "c"} {
				ops = append(ops, PutResponse{Response{PresentationID: "p", SlideID: sl, Round: 1, ParticipantID: fmt.Sprint(i),
					Answer: model.Answer{Choices: []string{"x"}}, CreatedAt: int64(i)}})
			}
		}
		if err := s.Apply(ctx, ops); err != nil {
			t.Fatal(err)
		}
		got, err := s.LoadSlideResponses(ctx, "p", "a", "c")
		if err != nil || len(got) != 6 {
			t.Fatalf("%v %d", err, len(got))
		}
		for _, r := range got {
			if r.SlideID == "b" || r.Answer.Choices[0] != "x" {
				t.Fatalf("%+v", r)
			}
		}
		if got, err := s.LoadSlideResponses(ctx, "p"); err != nil || got != nil {
			t.Fatal("no slides")
		}
	})
}

// TestUsage_Logical10k aggregates 10 000 generated participants of one
// session in the database on every dialect.
func TestUsage_Logical10k(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		owner := newUser(fmt.Sprintf("u%d@example.org", time.Now().UnixNano()), "presenter")
		if err := s.CreateUser(ctx, owner); err != nil {
			t.Fatal(err)
		}
		p := samplePres(owner.ID)
		if err := s.CreatePresentation(ctx, p, 6); err != nil {
			t.Fatal(err)
		}
		day0 := int64(1_700_006_400_000) // 2023-11-15 00:00 UTC
		if err := s.CreateRunSession(ctx, &RunSession{PresentationID: p.ID, StartedAt: day0 + 1000}); err != nil {
			t.Fatal(err)
		}
		const n = 10000
		ops := make([]Op, 0, 1000)
		for i := 0; i < n; i++ {
			at := day0 + int64(i%2)*dayMs + int64(i)
			ops = append(ops, PutParticipant{Participant{PresentationID: p.ID, ID: fmt.Sprintf("p%05d", i), Nickname: "", CreatedAt: at}})
			if len(ops) == cap(ops) {
				if err := s.Apply(ctx, ops); err != nil {
					t.Fatal(err)
				}
				ops = ops[:0]
			}
		}
		start := time.Now()
		counts, err := s.UsageParticipants(ctx, day0, day0+3*dayMs)
		if err != nil {
			t.Fatal(err)
		}
		byDay := map[int64]int{}
		for _, c := range counts {
			if c.OwnerID != owner.ID {
				t.Fatalf("owner %+v", c)
			}
			byDay[c.Day] += c.Count
		}
		if byDay[day0] != n/2 || byDay[day0+dayMs] != n/2 || len(byDay) != 2 {
			t.Fatalf("days %v", byDay)
		}
		sess, err := s.UsageSessions(ctx, day0, day0+dayMs)
		if err != nil || len(sess) != 1 || sess[0].OwnerID != owner.ID || sess[0].PresentationID != p.ID {
			t.Fatalf("%v %+v", err, sess)
		}
		if d := time.Since(start); d > 10*time.Second {
			t.Fatalf("usage queries took %v", d)
		}
		if out, _ := s.UsageSessions(ctx, day0+dayMs, day0+2*dayMs); len(out) != 0 {
			t.Fatal("range")
		}
	})
}
