package store

import (
	"testing"
)

func seedQA(t *testing.T, s *Store, pid string, at int64) {
	t.Helper()
	q := pid + "q"
	err := s.Apply(ctx, []Op{
		PutQuestion{Question{ID: q, PresentationID: pid, ParticipantID: "p1", Body: "Primary", Status: StatusVisible, CreatedAt: at}},
		PutQuestion{Question{ID: pid + "d", PresentationID: pid, ParticipantID: "p2", Body: "Dup", Status: StatusVisible, CreatedAt: at + 1,
			MergedInto: q, MergedAt: at + 1}},
		SetVote{V: QAVote{QuestionID: q, ParticipantID: "p1", PresentationID: pid}, On: true},
		PutQAReply{QAReply{ID: pid + "r1", PresentationID: pid, QuestionID: q, AuthorID: "u", AuthorName: "Ann Åström", Body: "Svar – åäö", Visibility: "public", CreatedAt: at, UpdatedAt: at}},
		PutQAReply{QAReply{ID: pid + "r2", PresentationID: pid, QuestionID: q, AuthorID: "u", AuthorName: "Ann", Body: "note", Visibility: "private", CreatedAt: at + 1, UpdatedAt: at + 1}},
		PutQALabel{QALabel{ID: pid + "l1", PresentationID: pid, Name: "Security", Color: "red", Position: 1, CreatedAt: at}},
		PutQALabel{QALabel{ID: pid + "l0", PresentationID: pid, Name: "Product", Color: "blue", Position: 0, CreatedAt: at}},
		SetQuestionLabels{PresentationID: pid, QuestionID: q, Labels: []string{pid + "l1", pid + "l0"}},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestQAModeration_Logical(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		seedQA(t, s, "p", 1000)
		seedQA(t, s, "other", 1000)
		r, err := s.LoadResults(ctx, "p")
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Questions) != 2 || r.Questions[1].MergedInto != "pq" || r.Questions[1].MergedAt != 1001 {
			t.Fatalf("questions: %+v", r.Questions)
		}
		if len(r.Replies) != 2 || r.Replies[0].Body != "Svar – åäö" || r.Replies[0].AuthorName != "Ann Åström" || r.Replies[1].Visibility != "private" {
			t.Fatalf("replies: %+v", r.Replies)
		}
		if len(r.Labels) != 2 || r.Labels[0].Name != "Product" || len(r.LabelLinks) != 2 {
			t.Fatalf("labels: %+v %+v", r.Labels, r.LabelLinks)
		}
		// Updates: moderation columns, reply edit, label rename, relabel.
		err = s.Apply(ctx, []Op{
			PutQuestion{Question{ID: "pq", PresentationID: "p", ParticipantID: "p1", Body: "Primary", Status: StatusAnswered, CreatedAt: 1000,
				Assignee: "u2", Followup: "answered"}},
			PutQAReply{QAReply{ID: "pr1", PresentationID: "p", QuestionID: "pq", AuthorID: "u", AuthorName: "Ann", Body: "Edited", Visibility: "private", CreatedAt: 1000, UpdatedAt: 2000}},
			PutQALabel{QALabel{ID: "pl1", PresentationID: "p", Name: "Infosec", Color: "teal", Position: 1, CreatedAt: 1000}},
			SetQuestionLabels{PresentationID: "p", QuestionID: "pq", Labels: []string{"pl1", "pl1"}},
			DeleteQAReply{ID: "pr2"},
		})
		if err != nil {
			t.Fatal(err)
		}
		r, _ = s.LoadResults(ctx, "p")
		if q := r.Questions[0]; q.Assignee != "u2" || q.Followup != "answered" || q.Status != StatusAnswered || q.Body != "Primary" {
			t.Fatalf("updated question: %+v", q)
		}
		if len(r.Replies) != 1 || r.Replies[0].Body != "Edited" || r.Replies[0].UpdatedAt != 2000 || r.Replies[0].AuthorName != "Ann Åström" {
			t.Fatalf("updated replies: %+v", r.Replies)
		}
		if r.Labels[1].Name != "Infosec" || r.Labels[1].Color != "teal" || len(r.LabelLinks) != 1 {
			t.Fatalf("updated labels: %+v %+v", r.Labels, r.LabelLinks)
		}
		// Deleting a label detaches it; deleting a question takes its
		// votes, replies and labels along.
		if err := s.Apply(ctx, []Op{DeleteQALabel{ID: "pl1"}}); err != nil {
			t.Fatal(err)
		}
		r, _ = s.LoadResults(ctx, "p")
		if len(r.Labels) != 1 || len(r.LabelLinks) != 0 {
			t.Fatalf("label delete: %+v %+v", r.Labels, r.LabelLinks)
		}
		if err := s.Apply(ctx, []Op{DeleteQuestion{ID: "otherq"}}); err != nil {
			t.Fatal(err)
		}
		o, _ := s.LoadResults(ctx, "other")
		if len(o.Questions) != 1 || len(o.Votes) != 0 || len(o.Replies) != 0 || len(o.LabelLinks) != 0 || len(o.Labels) != 2 {
			t.Fatalf("question delete: %+v", o)
		}
		// Erasing results keeps the labels (setup), not the replies.
		if err := s.DeleteResults(ctx, "p"); err != nil {
			t.Fatal(err)
		}
		r, _ = s.LoadResults(ctx, "p")
		if len(r.Questions)+len(r.Replies)+len(r.LabelLinks) != 0 || len(r.Labels) != 1 {
			t.Fatalf("erase: %+v", r)
		}
	})
}

func TestQAModeration_LogicPurgeAndDelete(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		owner := newUser("qa@x.se", "presenter")
		s.CreateUser(ctx, owner)
		p := samplePres(owner.ID)
		if err := s.CreatePresentation(ctx, p, 6); err != nil {
			t.Fatal(err)
		}
		seedQA(t, s, p.ID, 10)
		seedQA(t, s, "fresh", 5000)
		// Retention purge (per-presentation policy path).
		if _, err := s.PurgeResults(ctx, 100, func(int) int { return 0 }); err != nil {
			t.Fatal(err)
		}
		if _, err := s.PurgeBefore(ctx, 100); err != nil {
			t.Fatal(err)
		}
		r, _ := s.LoadResults(ctx, p.ID)
		if len(r.Questions)+len(r.Votes)+len(r.Replies)+len(r.LabelLinks) != 0 || len(r.Labels) != 2 {
			t.Fatalf("purge: %+v", r)
		}
		f, _ := s.LoadResults(ctx, "fresh")
		if len(f.Questions) != 2 || len(f.Replies) != 2 || len(f.LabelLinks) != 2 {
			t.Fatalf("fresh data purged: %+v", f)
		}
		// Deleting the presentation removes its labels too.
		if err := s.DeletePresentation(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
		r, _ = s.LoadResults(ctx, p.ID)
		if len(r.Labels) != 0 {
			t.Fatal("labels survive presentation delete")
		}
	})
}

func TestQAModeration_LogicPurgeByPolicy(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		owner := newUser("qp@x.se", "presenter")
		s.CreateUser(ctx, owner)
		p := samplePres(owner.ID)
		if err := s.CreatePresentation(ctx, p, 6); err != nil {
			t.Fatal(err)
		}
		seedQA(t, s, p.ID, 10)
		s.SetRetention(ctx, p.ID, 1, "u")
		n, err := s.PurgeResults(ctx, 10*dayMS, func(o int) int { return o })
		if err != nil || n == 0 {
			t.Fatalf("%d %v", n, err)
		}
		r, _ := s.LoadResults(ctx, p.ID)
		if len(r.Questions)+len(r.Replies)+len(r.LabelLinks)+len(r.Votes) != 0 {
			t.Fatalf("policy purge: %+v", r)
		}
	})
}
