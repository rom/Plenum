package analytics

import (
	"fmt"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func quizDeck2() *model.Presentation {
	return &model.Presentation{ID: "p", Slides: []model.Slide{
		{ID: "q1", Type: model.Quiz, Title: "Q1", Options: opts("A", "B"), Correct: []string{"o0"}},
		{ID: "q2", Type: model.Quiz, Title: "Q2", Options: opts("A", "B"), Correct: []string{"o0"}},
		{ID: "c", Type: model.Content, Title: "Break"},
		{ID: "mc", Type: model.MultipleChoice, Title: "Poll", Options: opts("X", "Y")},
		{ID: "ot", Type: model.OpenText, Title: "Text"},
	}}
}

func TestInsights_LogicFunnelQuizAndTimeline(t *testing.T) {
	var b builder
	// 10 participants; strong ones (0-4) answer both quiz questions right,
	// weak ones (5-9) both wrong; only 6 answer the poll, 4 the text.
	for i := 0; i < 10; i++ {
		pid := fmt.Sprintf("p%d", i)
		ans := "o0"
		if i >= 5 {
			ans = "o1"
		}
		base := int64(60_000 * i)
		b.resp("q1", 1, pid, 1000+base/10, model.Answer{Choices: []string{ans}}, 0)
		b.resp("q2", 1, pid, 2000+base/10, model.Answer{Choices: []string{ans}}, 0)
		if i < 6 {
			b.resp("mc", 1, pid, 3000+int64(i)*1000, model.Answer{Choices: []string{"o0"}}, 0)
		}
		if i < 4 {
			b.word("ot", 1, pid, 4000, "hello", store.StatusVisible)
		}
		b.res.Participants = append(b.res.Participants, store.Participant{ID: pid, CreatedAt: 500})
	}
	b.res.Questions = []store.Question{
		{ID: "a", ParticipantID: "p1", Body: "Why?", Status: store.StatusAnswered, CreatedAt: 1500},
		{ID: "b", ParticipantID: "p2", Body: "How?", Status: store.StatusVisible, CreatedAt: 1600},
		{ID: "c", ParticipantID: "p2", Body: "secret", Status: store.StatusHidden, CreatedAt: 1700},
		{ID: "d", ParticipantID: "p3", Body: "later", Status: store.StatusPending, CreatedAt: 1800},
	}
	b.res.Votes = []store.QAVote{{QuestionID: "b", ParticipantID: "p4"}, {QuestionID: "b", ParticipantID: "p5"}, {QuestionID: "a", ParticipantID: "p5"}, {QuestionID: "zz", ParticipantID: "p6"}}
	ix := NewIndex(quizDeck2(), []store.RunSession{{ID: "s1", Seq: 1}}, &b.res, 5)
	in := ix.Insights(0, &b.res)
	if in.Participants != 10 || in.Joined != 10 || len(in.Questions) != 4 {
		t.Fatalf("insights %+v", in)
	}
	q1, mc, ot := in.Questions[0], in.Questions[2], in.Questions[3]
	if q1.ResponseRate != 100 || q1.Difficulty == nil || *q1.Difficulty != 50 || q1.Discrimination == nil || *q1.Discrimination != 1 {
		t.Fatalf("q1 %+v", q1)
	}
	if mc.Respondents != 6 || mc.Retention != 60 || mc.DropOff != 40 || mc.MedianSeconds == nil || *mc.MedianSeconds != 2.5 {
		t.Fatalf("mc %+v", mc)
	}
	if ot.Respondents != 4 || ot.MedianSeconds != nil || ot.Difficulty != nil {
		t.Fatalf("small group figures must be hidden: %+v", ot)
	}
	if in.BucketMs != 60_000 || len(in.Timeline) == 0 || in.Timeline[0].Joins != 10 {
		t.Fatalf("timeline %d %+v", in.BucketMs, in.Timeline)
	}
	total := 0
	for _, p := range in.Timeline {
		total += p.Answers
	}
	if total != 10+10+6+4 {
		t.Fatalf("answers in timeline %d", total)
	}
	qa := in.QA
	if qa.Questions != 4 || qa.Answered != 1 || qa.AnsweredRate != 25 || qa.Pending != 1 || qa.Hidden != 1 || qa.Upvotes != 3 || qa.Askers != 3 || qa.Voters != 2 {
		t.Fatalf("qa %+v", qa)
	}
	if len(qa.Top) != 2 || qa.Top[0].Body != "How?" || qa.Top[0].Votes != 2 {
		t.Fatalf("top %+v", qa.Top)
	}
	for _, q := range qa.Top {
		if q.Body == "secret" || q.Body == "later" {
			t.Fatal("hidden or pending question listed")
		}
	}
	if len(qa.PerBucket) == 0 || qa.PerBucket[0].Questions != 4 {
		t.Fatalf("qa buckets %+v", qa.PerBucket)
	}
}

func TestInsights_BoundaryEmptyAndSingleQuiz(t *testing.T) {
	p := &model.Presentation{Slides: []model.Slide{{ID: "q1", Type: model.Quiz, Options: opts("A", "B"), Correct: []string{"o0"}}}}
	var b builder
	for i := 0; i < 5; i++ {
		b.resp("q1", 1, fmt.Sprintf("p%d", i), 1, model.Answer{Choices: []string{"o0"}}, 0)
	}
	in := NewIndex(p, []store.RunSession{{ID: "s"}}, &b.res, 5).Insights(0, nil)
	q := in.Questions[0]
	if q.Difficulty == nil || *q.Difficulty != 100 || q.Discrimination != nil {
		t.Fatalf("single quiz %+v", q)
	}
	empty := NewIndex(p, []store.RunSession{{ID: "s"}}, &store.Results{}, 5).Insights(0, &store.Results{})
	if empty.Participants != 0 || len(empty.Timeline) != 0 || empty.Questions[0].ResponseRate != 0 {
		t.Fatalf("empty %+v", empty)
	}
}

func TestInsights_LogicSessionWindow(t *testing.T) {
	p := &model.Presentation{Slides: []model.Slide{{ID: "mc", Type: model.MultipleChoice, Options: opts("A")}}}
	var b builder
	b.resp("mc", 1, "a", 10, model.Answer{Choices: []string{"o0"}}, 0)
	b.resp("mc", 1, "b", 2000, model.Answer{Choices: []string{"o0"}}, 0)
	b.res.Participants = []store.Participant{{ID: "a", CreatedAt: 5}, {ID: "b", CreatedAt: 1900}}
	b.res.Questions = []store.Question{{ID: "q", Status: store.StatusVisible, CreatedAt: 1950}}
	ix := NewIndex(p, []store.RunSession{{ID: "s1"}, {ID: "s2", StartedAt: 1000}}, &b.res, 1)
	s1, s2 := ix.Insights(0, &b.res), ix.Insights(1, &b.res)
	if s1.Joined != 1 || s1.QA.Questions != 0 || s2.Joined != 1 || s2.QA.Questions != 1 || s2.Participants != 1 {
		t.Fatalf("%+v %+v", s1, s2)
	}
}

func TestInsights_BoundaryTimelineBuckets(t *testing.T) {
	step, pts := timeline([]int64{0}, []int64{int64(30 * 24 * time.Hour / time.Millisecond)})
	if len(pts) > MaxTimelineBuckets || step != 24*3600_000 {
		t.Fatalf("step %d, %d points", step, len(pts))
	}
	step, pts = timeline([]int64{0}, []int64{int64(5 * 365 * 24 * time.Hour / time.Millisecond)})
	if len(pts) != MaxTimelineBuckets || pts[len(pts)-1].Answers != 1 {
		t.Fatalf("clamped %d %d", step, len(pts))
	}
	if _, ok := pearson([]float64{1}, []float64{1}); ok {
		t.Fatal("pearson of one value")
	}
}

// TestInsights_QAMergedDuplicates: a duplicate merged into another question
// is not a question of its own; its votes count for the primary, once per
// participant (someone who voted for both counts once).
func TestInsights_QAMergedDuplicates(t *testing.T) {
	var b builder
	for i := 0; i < 6; i++ {
		pid := fmt.Sprintf("p%d", i)
		b.resp("q1", 1, pid, 1000, model.Answer{Choices: []string{"o0"}}, 0)
		b.res.Participants = append(b.res.Participants, store.Participant{ID: pid, CreatedAt: 500})
	}
	b.res.Questions = []store.Question{
		{ID: "a", ParticipantID: "p1", Body: "Primary", Status: store.StatusVisible, CreatedAt: 1500},
		{ID: "dup", ParticipantID: "p2", Body: "Duplicate", Status: store.StatusVisible, CreatedAt: 1600, MergedInto: "a", MergedAt: 1700},
		{ID: "b", ParticipantID: "p3", Body: "Other", Status: store.StatusVisible, CreatedAt: 1650},
	}
	b.res.Votes = []store.QAVote{
		{QuestionID: "a", ParticipantID: "p4"},
		{QuestionID: "dup", ParticipantID: "p4"}, // same voter: counts once
		{QuestionID: "dup", ParticipantID: "p5"},
		{QuestionID: "b", ParticipantID: "p0"},
	}
	ix := NewIndex(quizDeck2(), []store.RunSession{{ID: "s1", Seq: 1}}, &b.res, 5)
	qa := ix.Insights(0, &b.res).QA
	if qa.Questions != 2 || qa.Upvotes != 3 || qa.Voters != 3 || qa.Askers != 2 {
		t.Fatalf("qa %+v", qa)
	}
	if len(qa.Top) != 2 || qa.Top[0].Body != "Primary" || qa.Top[0].Votes != 2 {
		t.Fatalf("top %+v", qa.Top)
	}
}
