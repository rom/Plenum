package live

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
)

// aheadAll walks a participant's window forward until it stops growing
// (as tapping Next through the whole survey would) and returns every
// question handed out.
func aheadAll(t *testing.T, s *Session, pid string) []PublicSlide {
	t.Helper()
	v, err := s.Ahead(pid, "")
	if err != nil {
		t.Fatal(err)
	}
	for n := -1; n != len(v.Slides); {
		n = len(v.Slides)
		for _, sl := range v.Slides {
			if v, err = s.Ahead(pid, sl.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	return v.Slides
}

func ids(sl []PublicSlide) string {
	out := make([]string, len(sl))
	for i, x := range sl {
		out[i] = x.ID
	}
	return strings.Join(out, " ")
}

// linearSurvey has n multiple-choice questions q1…qn and a content slide.
func linearSurvey(n int) *model.Presentation {
	p := &model.Presentation{ID: "lin", Title: "Long survey", Code: "246802", Settings: model.Settings{Pace: "audience"}}
	for i := 1; i <= n; i++ {
		p.Slides = append(p.Slides, model.Slide{ID: fmt.Sprintf("q%d", i), Type: model.MultipleChoice, Title: fmt.Sprintf("Question number %d", i),
			Options: []model.Option{opt("a", "A"), opt("b", "B")}})
		if i == 2 {
			p.Slides = append(p.Slides, model.Slide{ID: "ct", Type: model.Content, Title: "Intermission"})
		}
	}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func ahead(t *testing.T, s *Session, pid, at string) *AheadView {
	t.Helper()
	v, err := s.Ahead(pid, at)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestAhead_SecurityFrameCarriesNoQuestions(t *testing.T) {
	_, s, _, _ := started(t, linearSurvey(8))
	join(t, s, 1)
	b, err := json.Marshal(s.ParticipantSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "Question number") || strings.Contains(string(b), `"slides"`) {
		t.Fatalf("the broadcast frame carries questions: %s", b)
	}
	if f := s.ParticipantSnapshot(); f.Deck == "" || f.Deck != ahead(t, s, join(t, s, 1)[0], "").Deck {
		t.Fatalf("deck revision missing or different: %q", f.Deck)
	}
}

func TestAhead_LogicWindowIsCurrentPlusReadAhead(t *testing.T) {
	_, s, _, _ := started(t, linearSurvey(8))
	pid := join(t, s, 1)[0]
	v := ahead(t, s, pid, "")
	if got := ids(v.Slides); got != "q1 q2 q3" {
		t.Fatalf("first window %q", got)
	}
	if len(v.Order) != 8 || v.Order[0] != "q1" || v.Order[7] != "q8" || slices.Contains(v.Order, "ct") {
		t.Fatalf("order %v", v.Order)
	}
	if len(v.Path) != 8 || v.Branching {
		t.Fatalf("path %v branching %v", v.Path, v.Branching)
	}
	// Moving on: the questions already seen stay (going back), the window
	// grows by the read-ahead.
	if got := ids(ahead(t, s, pid, "q2").Slides); got != "q1 q2 q3 q4" {
		t.Fatalf("at q2 %q", got)
	}
	if got := ids(ahead(t, s, pid, "q4").Slides); got != "q1 q2 q3 q4 q5 q6" {
		t.Fatalf("at q4 %q", got)
	}
	// Going back never shrinks it.
	if got := ids(ahead(t, s, pid, "q1").Slides); got != "q1 q2 q3 q4 q5 q6" {
		t.Fatalf("back at q1 %q", got)
	}
	// Each participant has their own window.
	other := join(t, s, 2)[1]
	if got := ids(ahead(t, s, other, "").Slides); got != "q1 q2 q3" {
		t.Fatalf("second participant %q", got)
	}
}

func TestAhead_SecurityCannotJumpPastWindow(t *testing.T) {
	_, s, _, _ := started(t, linearSurvey(8))
	pid := join(t, s, 1)[0]
	ahead(t, s, pid, "")
	// A question the phone was not given: the window moves on by one
	// read-ahead from the furthest question given, the same as tapping
	// Next, never straight to the requested one.
	if got := ids(ahead(t, s, pid, "q8").Slides); got != "q1 q2 q3 q4 q5" {
		t.Fatalf("jump to q8 %q", got)
	}
	for _, at := range []string{"nope", "ct", "@end"} {
		if got := ids(ahead(t, s, pid, at).Slides); got != "q1 q2 q3 q4 q5" {
			t.Fatalf("at %q: %q", at, got)
		}
	}
}

func TestAhead_LogicBranchingReadsAheadAlongBranches(t *testing.T) {
	// a: x → d, otherwise the next question (b); d: y → end.
	p := linearSurvey(0)
	p.Slides = nil
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		p.Slides = append(p.Slides, model.Slide{ID: id, Type: model.MultipleChoice, Title: "Question " + id, Options: []model.Option{opt("x", "X"), opt("y", "Y")}})
	}
	p.Slides[0].Branching = &model.Branching{Rules: []model.BranchRule{{Option: "x", Goto: "d"}}}
	p.Slides[3].Branching = &model.Branching{Rules: []model.BranchRule{{Option: "y", Goto: model.EndSurvey}}}
	if err := model.Normalize(p); err != nil {
		t.Fatal(err)
	}
	_, s, _, _ := started(t, p)
	pid := join(t, s, 1)[0]
	v := ahead(t, s, pid, "")
	// Both branches of a, two steps deep: b, c and d, e; not f or g.
	if got := ids(v.Slides); got != "a b c d e" || !v.Branching {
		t.Fatalf("branching window %q", got)
	}
	respondOK(t, s, pid, "a", choose("x"))
	v = ahead(t, s, pid, "d")
	if got := ids(v.Slides); got != "a b c d e f" {
		t.Fatalf("at d %q", got)
	}
	if got := strings.Join(v.Path, " "); got != "a d e f g" {
		t.Fatalf("path %q", got)
	}
	// Changing a's answer (going back) uses the window already handed out.
	respondOK(t, s, pid, "a", choose("y"))
	if got := strings.Join(ahead(t, s, pid, "b").Path, " "); got != "a b c d e f g" {
		t.Fatalf("path after change %q", got)
	}
	// End of the survey: nothing past @end is read ahead from d's y-branch.
	q := linearSurvey(0)
	q.Slides = []model.Slide{
		{ID: "a", Type: model.MultipleChoice, Title: "A", Options: []model.Option{opt("x", "X")}, Branching: &model.Branching{Otherwise: model.EndSurvey}},
		{ID: "b", Type: model.MultipleChoice, Title: "B", Options: []model.Option{opt("x", "X")}},
	}
	if err := model.Normalize(q); err != nil {
		t.Fatal(err)
	}
	_, s2, _, _ := started(t, q)
	pid2 := join(t, s2, 1)[0]
	if v := ahead(t, s2, pid2, ""); ids(v.Slides) != "a" || strings.Join(v.Path, " ") != "a" {
		t.Fatalf("ended survey: %q %v", ids(v.Slides), v.Path)
	}
}

func TestAhead_SecurityNoAnswersBeforeReveal(t *testing.T) {
	p := exerciseDeck()
	p.Settings.Pace = "audience"
	_, s, _, _ := started(t, p)
	pid := join(t, s, 1)[0]
	all := aheadAll(t, s, pid)
	if !strings.Contains(ids(all), "pr") || strings.Contains(ids(all), "qc") {
		t.Fatalf("self-paced slides %q", ids(all))
	}
	for _, sl := range all {
		if sl.Correct != nil || sl.CorrectValue != nil || sl.Tolerance != nil || sl.Explanation != "" || sl.Accepted != nil {
			t.Fatalf("answer of %s handed out before the reveal: %+v", sl.ID, sl)
		}
	}
	b, _ := json.Marshal(all)
	if strings.Contains(string(b), "B is fastest") {
		t.Fatal("explanation leaked")
	}
	// The presenter moves the prediction to its reflection phase: the
	// revision changes and the phone's next window carries the answer.
	before := s.ParticipantSnapshot().Deck
	if err := s.Control(Control{Action: "phase", Target: "pr", Status: model.PhaseReflect}); err != nil {
		t.Fatal(err)
	}
	if s.ParticipantSnapshot().Deck == before {
		t.Fatal("deck revision unchanged by the reveal")
	}
	for _, sl := range ahead(t, s, pid, "pr").Slides {
		if sl.ID == "pr" && (len(sl.Correct) != 1 || sl.Explanation == "") {
			t.Fatalf("revealed prediction %+v", sl)
		}
	}
}

func TestAhead_LogicRevisionFollowsChanges(t *testing.T) {
	_, s, _, _ := started(t, linearSurvey(3))
	rev := s.ParticipantSnapshot().Deck
	if s.ParticipantSnapshot().Deck != rev {
		t.Fatal("revision not stable")
	}
	pid := join(t, s, 1)[0]
	respondOK(t, s, pid, "q1", choose("a"))
	if s.ParticipantSnapshot().Deck != rev {
		t.Fatal("an answer changed the shared revision")
	}
	if err := s.Control(Control{Action: "reset", Target: "q2"}); err != nil {
		t.Fatal(err)
	}
	if s.ParticipantSnapshot().Deck == rev {
		t.Fatal("a new round must change the revision")
	}
	rev = s.ParticipantSnapshot().Deck
	p := linearSurvey(3)
	p.Slides[0].Title = "Edited"
	s.UpdatePresentation(p)
	if s.ParticipantSnapshot().Deck == rev {
		t.Fatal("an edit must change the revision")
	}
}

func TestAhead_EdgeAnsweredAndRestart(t *testing.T) {
	_, s, _, _ := started(t, linearSurvey(8))
	pid := join(t, s, 1)[0]
	// Without skip logic any question may be answered (skipping is
	// allowed); an answered question is a valid place to read on from.
	respondOK(t, s, pid, "q6", choose("a"))
	if got := ids(ahead(t, s, pid, "q6").Slides); got != "q1 q2 q3 q6 q7 q8" {
		t.Fatalf("from an answered question %q", got)
	}
	// After a restart (grants are kept in memory only) the window is
	// rebuilt from the start and the participant's answers.
	s.mu.Lock()
	s.participants[pid].ahead = nil
	s.mu.Unlock()
	if got := ids(ahead(t, s, pid, "").Slides); got != "q1 q2 q3 q6 q7 q8" {
		t.Fatalf("rebuilt %q", got)
	}
	// A phone that had moved past what the server remembers: the window
	// moves on one read-ahead at a time from the furthest question given.
	s.mu.Lock()
	s.participants[pid].ahead = nil
	s.mu.Unlock()
	respondOK(t, s, pid, "q2", choose("a"))
	if got := ids(ahead(t, s, pid, "q5").Slides); !strings.Contains(got, "q5") {
		t.Fatalf("catching up %q", got)
	}
}

func TestAhead_ErrorsAndPresenterPace(t *testing.T) {
	p := linearSurvey(3)
	p.Settings.Pace = "presenter"
	_, s, _, _ := started(t, p)
	pid := join(t, s, 1)[0]
	if _, err := s.Ahead(pid, ""); !errors.Is(err, ErrNotCurrent) {
		t.Fatalf("presenter pace: %v", err)
	}
	if f := s.ParticipantSnapshot(); f.Deck != "" || f.Slide == nil || f.Slide.ID != "q1" {
		t.Fatalf("presenter pace frame unchanged: %+v", f)
	}
	_, s2, _, _ := started(t, linearSurvey(3))
	if _, err := s2.Ahead("nobody", ""); !errors.Is(err, ErrNotParticipant) {
		t.Fatalf("unknown participant: %v", err)
	}
	pid2 := join(t, s2, 1)[0]
	if err := s2.Control(Control{Action: "stop"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s2.Ahead(pid2, ""); !errors.Is(err, ErrClosed) {
		t.Fatalf("closed: %v", err)
	}
}

func TestAhead_LogicHiddenAndShuffled(t *testing.T) {
	p := linearSurvey(6)
	p.Slides[1].Hidden = true // q2
	p.Settings.ShuffleQuestions = true
	if err := model.Normalize(p); err != nil {
		t.Fatal(err)
	}
	_, s, _, _ := started(t, p)
	pids := join(t, s, 4)
	orders := map[string]bool{}
	for _, pid := range pids {
		v := ahead(t, s, pid, "")
		if slices.Contains(v.Order, "q2") || len(v.Order) != 5 || strings.Contains(ids(v.Slides), "q2") {
			t.Fatalf("hidden slide offered: %v", v.Order)
		}
		sorted := slices.Clone(v.Order)
		slices.Sort(sorted)
		if strings.Join(sorted, " ") != "q1 q3 q4 q5 q6" {
			t.Fatalf("not a permutation: %v", v.Order)
		}
		if ids(v.Slides) != strings.Join(v.Order[:3], " ") || strings.Join(v.Path, " ") != strings.Join(v.Order, " ") {
			t.Fatalf("window and path follow the participant's order: %v %q %v", v.Order, ids(v.Slides), v.Path)
		}
		if again := ahead(t, s, pid, ""); !slices.Equal(again.Order, v.Order) {
			t.Fatal("order not stable")
		}
		// The receipt's next question follows the same order.
		rc, err := s.Respond(pid, v.Order[0], choose("a"))
		if err != nil || rc.Next != v.Order[1] {
			t.Fatalf("next %+v %v (order %v)", rc, err, v.Order)
		}
		orders[strings.Join(v.Order, " ")] = true
	}
	if len(orders) < 2 {
		t.Fatalf("every participant got the same order: %v", orders)
	}
}
