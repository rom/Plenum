package live

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
)

// questionDeck has one slide of every new poll type and quiz variant.
func questionDeck() *model.Presentation {
	p := &model.Presentation{ID: "pres4", Title: "Questions", Code: "888888", Settings: model.Settings{ResultsOnPhones: true},
		Slides: []model.Slide{
			{ID: "yn", Type: model.YesNo, Title: "Coffee?", DontKnow: true},
			{ID: "np", Type: model.NPS, Title: "Recommend?"},
			{ID: "fb", Type: model.FillBlanks, Title: "Complete", Cloze: "I like ___ and ___."},
			{ID: "ca", Type: model.Categorize, Title: "Sort", Categories: []model.Option{opt("f", "Fruit"), opt("v", "Veg")},
				Options: []model.Option{opt("t", "Tomato"), opt("c", "Carrot")}},
			{ID: "ta", Type: model.Quiz, QuizKind: model.QuizTypeAnswer, Title: "Capital of Sweden?", Accepted: []string{"Stockholm"}, Fuzzy: true, TimeLimit: 10, Explanation: "It has been since 1523."},
			{ID: "tf", Type: model.Quiz, QuizKind: model.QuizTrueFalse, Title: "Water is wet", Correct: []string{model.TrueID}, TimeLimit: 10},
			{ID: "or", Type: model.Quiz, QuizKind: model.QuizOrder, Title: "Order", PartialCredit: true, TimeLimit: 10,
				Options: []model.Option{opt("o1", "First"), opt("o2", "Second"), opt("o3", "Third"), opt("o4", "Fourth"), opt("o5", "Fifth"), opt("o6", "Sixth")}},
			{ID: "nu", Type: model.Quiz, QuizKind: model.QuizNumber, Title: "Guess", MinValue: 0, MaxValue: 100, Step: 1, CorrectValue: f64(40), TimeLimit: 10},
			{ID: "ma", Type: model.Quiz, QuizKind: model.QuizMatch, Title: "Match", TimeLimit: 10,
				Options: []model.Option{{ID: "se", Label: "Sweden", Match: "Stockholm"}, {ID: "no", Label: "Norway", Match: "Oslo"}, {ID: "fi", Label: "Finland", Match: "Helsinki"}}},
			{ID: "cq", Type: model.Quiz, QuizKind: model.QuizCategorize, Title: "Animals", TimeLimit: 10,
				Categories: []model.Option{opt("m", "Mammal"), opt("b", "Bird")},
				Options:    []model.Option{{ID: "cat", Label: "Cat", Match: "m"}, {ID: "owl", Label: "Owl", Match: "b"}}},
			{ID: "gr", Type: model.Quiz, QuizKind: model.QuizGraded, Title: "Explain photosynthesis", Accepted: []string{"light to sugar"}, TimeLimit: 60},
			{ID: "lb", Type: model.Leaderboard, Title: "LB"},
		}}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

func TestQuestions_PollResults(t *testing.T) {
	_, s, _, _ := started(t, questionDeck())
	pids := join(t, s, 4)
	for i, c := range []string{model.YesID, model.YesID, model.NoID, model.UnsureID} {
		respondOK(t, s, pids[i], "yn", model.Answer{Choices: []string{c}})
	}
	r := s.Snapshot().Results
	if len(r.Options) != 3 || r.Options[0].Count != 2 || r.Options[0].Percent != 50 || r.Options[2].Label != "Don't know" {
		t.Fatalf("yes/no %+v", r.Options)
	}

	goTo(t, s, "np")
	for i, v := range []float64{10, 9, 7, 3} {
		respondOK(t, s, pids[i], "np", model.Answer{Number: f64(v)})
	}
	n := s.Snapshot().Results.NPS
	if n.Count != 4 || n.Promoters != 2 || n.Passives != 1 || n.Detractors != 1 || n.Score != 25 || n.Average != 7.3 || n.Histogram[10] != 1 {
		t.Fatalf("nps %+v", n)
	}
	if _, err := s.Respond(pids[0], "np", model.Answer{Number: f64(11)}); !model.IsValidation(err) {
		t.Fatalf("out of range nps: %v", err)
	}

	goTo(t, s, "fb")
	respondOK(t, s, pids[0], "fb", model.Answer{Blanks: []string{"Coffee", "tea"}})
	respondOK(t, s, pids[1], "fb", model.Answer{Blanks: []string{"coffee!", ""}})
	b := s.Snapshot().Results.Blanks
	if len(b) != 2 || b[0].Count != 2 || !reflect.DeepEqual(b[0].Words, []WordCount{{Text: "coffee", Count: 2}}) || b[1].Count != 1 {
		t.Fatalf("blanks %+v", b)
	}

	goTo(t, s, "ca")
	respondOK(t, s, pids[0], "ca", model.Answer{Buckets: map[string]string{"t": "f", "c": "v"}})
	respondOK(t, s, pids[1], "ca", model.Answer{Buckets: map[string]string{"t": "v"}})
	so := s.Snapshot().Results.Sorted
	if len(so) != 2 || !reflect.DeepEqual(so[0].Counts, []int{1, 1}) || so[0].Count != 2 || so[1].Count != 1 || so[0].Match != "" {
		t.Fatalf("sorted %+v", so)
	}
}

func TestQuestions_FillBlanksModerationAndProfanity(t *testing.T) {
	p := questionDeck()
	p.Settings.TextModeration = true
	p.Settings.Profanity = "block"
	_, s, _, _ := started(t, p)
	goTo(t, s, "fb")
	pids := join(t, s, 2)
	if _, err := s.Respond(pids[0], "fb", model.Answer{Blanks: []string{"shit"}}); !errors.Is(err, ErrRejected) {
		t.Fatalf("profanity: %v", err)
	}
	respondOK(t, s, pids[1], "fb", model.Answer{Blanks: []string{"tea"}})
	if err := s.Control(Control{Action: "show_results"}); err != nil {
		t.Fatal(err)
	}
	if pr := s.Snapshot().Results; !pr.Moderated || len(pr.Blanks[0].Words) != 1 {
		t.Fatalf("presenter sees moderated words: %+v", pr)
	}
	b, _ := json.Marshal(s.ScreenSnapshot())
	if strings.Contains(string(b), "tea") {
		t.Fatalf("moderated text on the big screen: %s", b)
	}
}

// answerQuiz opens a quiz slide and lets each participant answer after
// the given delay.
func answerQuiz(t *testing.T, s *Session, ck *clock, slide string, pids []string, answers []model.Answer, after time.Duration) {
	t.Helper()
	goTo(t, s, slide)
	ck.add(after)
	for i, a := range answers {
		respondOK(t, s, pids[i], slide, a)
	}
}

func scoreOf(s *Session, pid string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.scores()[pid]
}

func TestQuestions_QuizScoring(t *testing.T) {
	_, s, ck, _ := started(t, questionDeck())
	pids := join(t, s, 3)
	answerQuiz(t, s, ck, "ta", pids, []model.Answer{{Text: "stokholm"}, {Text: "STOCKHOLM"}, {Text: "Oslo"}}, 0)
	if scoreOf(s, pids[0]) != 1000 || scoreOf(s, pids[2]) != 0 {
		t.Fatalf("type answer scores %d %d", scoreOf(s, pids[0]), scoreOf(s, pids[2]))
	}
	if _, err := s.Respond(pids[0], "ta", model.Answer{Text: "again"}); !errors.Is(err, ErrAlreadyAnswered) {
		t.Fatalf("second answer: %v", err)
	}
	q := s.Snapshot().Results.Quiz
	if q.Kind != model.QuizTypeAnswer || *q.Correct != 2 || len(q.Answers) != 3 || !q.Answers[1].Correct || q.Answers[2].Correct {
		t.Fatalf("type answer results %+v", q)
	}

	// Speed bonus: half the time gone gives 75 %.
	answerQuiz(t, s, ck, "tf", pids[:2], []model.Answer{{Choices: []string{model.TrueID}}, {Choices: []string{model.FalseID}}}, 5*time.Second)
	if got := scoreOf(s, pids[0]); got != 1750 {
		t.Fatalf("true/false score %d", got)
	}

	goTo(t, s, "or")
	ps := s.ParticipantSnapshot().Slide
	var shown []string
	for _, o := range ps.Options {
		shown = append(shown, o.ID)
	}
	if reflect.DeepEqual(shown, []string{"o1", "o2", "o3", "o4", "o5", "o6"}) {
		t.Fatal("order quiz items sent in the correct order")
	}
	if reflect.DeepEqual(s.ParticipantSnapshot().Slide.Options, ps.Options) == false {
		t.Fatal("shuffle not stable")
	}
	respondOK(t, s, pids[0], "or", model.Answer{Order: []string{"o1", "o2", "o3", "o4", "o6", "o5"}})
	if got := scoreOf(s, pids[0]) - 1750; got != 667 {
		t.Fatalf("partial order score %d", got)
	}
	items := s.Snapshot().Results.Quiz.Items
	if items[0].ID != "o1" || items[0].Right != 1 || items[4].Right != 0 || items[0].AvgPosition != 1 {
		t.Fatalf("order items %+v", items)
	}

	answerQuiz(t, s, ck, "nu", pids[:2], []model.Answer{{Number: f64(40)}, {Number: f64(50)}}, 0)
	nr := s.Snapshot().Results.Number
	if nr == nil || nr.Count != 2 || nr.Correct == nil || len(nr.Bins) == 0 {
		t.Fatalf("number quiz results %+v", nr)
	}
	if got := scoreOf(s, pids[1]); got != 1000+600 {
		t.Fatalf("closest wins score %d", got)
	}
}

func TestQuestions_MatchSecurity(t *testing.T) {
	_, s, _, _ := started(t, questionDeck())
	goTo(t, s, "ma")
	pids := join(t, s, 2)
	f := s.ParticipantSnapshot()
	b, _ := json.Marshal(f)
	for _, leak := range []string{`"match":`, "explanation"} {
		if strings.Contains(string(b), leak) {
			t.Fatalf("%s leaked: %s", leak, b)
		}
	}
	if len(f.Slide.Right) != 3 {
		t.Fatalf("right items %+v", f.Slide.Right)
	}
	byLabel := map[string]string{}
	for _, r := range f.Slide.Right {
		if r.ID == "se" || r.ID == "no" || r.ID == "fi" {
			t.Fatal("right-hand ids reveal the pairs")
		}
		byLabel[r.Label] = r.ID
	}
	respondOK(t, s, pids[0], "ma", model.Answer{Buckets: map[string]string{"se": byLabel["Stockholm"], "no": byLabel["Oslo"], "fi": byLabel["Helsinki"]}})
	if scoreOf(s, pids[0]) != 1000 {
		t.Fatalf("perfect match score %d", scoreOf(s, pids[0]))
	}
	// Raw option ids are not accepted as right-hand ids.
	if _, err := s.Respond(pids[1], "ma", model.Answer{Buckets: map[string]string{"se": "se"}}); !model.IsValidation(err) {
		t.Fatalf("raw id accepted: %v", err)
	}
	// Stored answers are canonical, so exports need no session secret.
	s.mu.Lock()
	stored := s.slides["ma"].responses[pids[0]].Answer.Buckets
	s.mu.Unlock()
	if stored["se"] != "se" || stored["no"] != "no" {
		t.Fatalf("stored %+v", stored)
	}
	// The screen does not see pairs before the reveal, everybody does after.
	sb, _ := json.Marshal(s.ScreenSnapshot())
	if strings.Contains(string(sb), "Stockholm") && strings.Contains(string(sb), `"match":`) {
		t.Fatalf("screen leaks pairs: %s", sb)
	}
	if err := s.Control(Control{Action: "reveal"}); err != nil {
		t.Fatal(err)
	}
	f = s.ParticipantSnapshot()
	if f.Slide.Options[0].Match != "Stockholm" || f.Results.Quiz.Items[0].Right != 1 {
		t.Fatalf("after reveal %+v %+v", f.Slide.Options, f.Results.Quiz)
	}
}

func TestQuestions_CategorizeQuiz(t *testing.T) {
	_, s, _, _ := started(t, questionDeck())
	goTo(t, s, "cq")
	pids := join(t, s, 1)
	b, _ := json.Marshal(s.ParticipantSnapshot())
	if strings.Contains(string(b), `"match":`) {
		t.Fatalf("categories leaked: %s", b)
	}
	respondOK(t, s, pids[0], "cq", model.Answer{Buckets: map[string]string{"cat": "m", "owl": "m"}})
	if scoreOf(s, pids[0]) != 500 {
		t.Fatalf("per-item score %d", scoreOf(s, pids[0]))
	}
	r := s.Snapshot().Results
	if r.Sorted[0].Match != "m" || r.Sorted[0].Right != 1 || *r.Quiz.Partial != 1 {
		t.Fatalf("presenter results %+v %+v", r.Sorted, r.Quiz)
	}
}

func TestQuestions_GradedQueue(t *testing.T) {
	_, s, _, _ := started(t, questionDeck())
	goTo(t, s, "gr")
	pids := join(t, s, 3)
	respondOK(t, s, pids[0], "gr", model.Answer{Text: "Light to sugar"})
	respondOK(t, s, pids[1], "gr", model.Answer{Text: "Plants eat sunlight"})
	respondOK(t, s, pids[2], "gr", model.Answer{Text: "No idea", Grade: &model.Grade{Status: model.GradeCorrect, Points: 1000}})
	if scoreOf(s, pids[0]) != 1000 || scoreOf(s, pids[2]) != 0 {
		t.Fatalf("auto grading %d %d", scoreOf(s, pids[0]), scoreOf(s, pids[2]))
	}
	q := s.Snapshot().Results.Quiz
	if q.Pending != 2 || len(q.Grading) != 3 {
		t.Fatalf("queue %+v", q)
	}
	var key string
	for _, g := range q.Grading {
		if g.Text == "Plants eat sunlight" {
			key = g.Key
		}
		if strings.Contains(g.Key, pids[0]) {
			t.Fatal("grading key exposes the participant id")
		}
	}
	// The audience never sees graded free text or the queue.
	b, _ := json.Marshal(s.ScreenSnapshot())
	if strings.Contains(string(b), "sunlight") || strings.Contains(string(b), "grading") {
		t.Fatalf("screen shows graded text: %s", b)
	}
	if err := s.Control(Control{Action: "grade", Target: key, Status: model.GradePartial, Points: 400, Comment: "Partly"}); err != nil {
		t.Fatal(err)
	}
	if scoreOf(s, pids[1]) != 400 {
		t.Fatalf("partial grade score %d", scoreOf(s, pids[1]))
	}
	// Grades stay hidden from participants until the reveal.
	for _, pid := range pids[:2] {
		if mine, _ := s.Mine(pid); mine.Answers["gr"].Grade != nil || mine.Answers["gr"].Text == "" || mine.Quiz != nil {
			t.Fatalf("grade before the reveal %+v", mine.Answers["gr"])
		}
	}
	if err := s.Control(Control{Action: "reveal"}); err != nil {
		t.Fatal(err)
	}
	if mine, _ := s.Mine(pids[0]); mine.Answers["gr"].Grade == nil || !mine.Answers["gr"].Grade.Auto {
		t.Fatalf("auto grade after the reveal %+v", mine.Answers["gr"])
	}
	if mine, _ := s.Mine(pids[0]); !mine.Quiz["gr"].Correct || mine.Quiz["gr"].Score != 1000 {
		t.Fatalf("outcome %+v", mine.Quiz)
	}
	mine, _ := s.Mine(pids[1])
	if o := mine.Quiz["gr"]; !o.Partial || o.Correct || o.Score != 400 {
		t.Fatalf("partial outcome %+v", mine.Quiz)
	}
	if g := mine.Answers["gr"].Grade; g == nil || g.Comment != "Partly" || g.Points != 400 {
		t.Fatalf("participant grade %+v", mine.Answers["gr"])
	}
	// Grading works after moving on, and the leaderboard follows.
	goTo(t, s, "lb")
	if err := s.Control(Control{Action: "grade", Slide: "gr", Target: key, Status: model.GradeCorrect}); err != nil {
		t.Fatal(err)
	}
	lb := s.Snapshot().Results.Leaderboard
	if lb[0].Score != 1000 || lb[1].Score != 1000 {
		t.Fatalf("leaderboard after grading %+v", lb)
	}
	bad := []Control{
		{Action: "grade", Slide: "gr", Target: "nope", Status: model.GradeCorrect},
		{Action: "grade", Slide: "gr", Target: key, Status: "great"},
		{Action: "grade", Slide: "gr", Target: key, Status: model.GradePartial, Points: 5000},
		{Action: "grade", Slide: "ta", Target: key, Status: model.GradeCorrect},
		{Action: "grade", Target: key, Status: model.GradeCorrect}, // current slide is the leaderboard
		{Action: "grade", Slide: "missing", Target: key, Status: model.GradeCorrect},
	}
	for _, c := range bad {
		if err := s.Control(c); err == nil {
			t.Errorf("grade %+v accepted", c)
		}
	}
	if err := s.Control(Control{Action: "reset", Target: "gr"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Control(Control{Action: "grade", Slide: "gr", Target: key, Status: model.GradeCorrect}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("grading a reset slide: %v", err)
	}
}

func TestQuestions_TypeAnswerRevealAndModeration(t *testing.T) {
	p := questionDeck()
	p.Settings.TextModeration = true
	_, s, ck, _ := started(t, p)
	pids := join(t, s, 2)
	answerQuiz(t, s, ck, "ta", pids, []model.Answer{{Text: "Stockholm"}, {Text: "Gothenburg"}}, 0)
	f := s.ParticipantSnapshot()
	b, _ := json.Marshal(f)
	for _, leak := range []string{"accepted", "1523", "Stockholm"} {
		if strings.Contains(string(b), leak) {
			t.Fatalf("%s before reveal: %s", leak, b)
		}
	}
	if err := s.Control(Control{Action: "reveal"}); err != nil {
		t.Fatal(err)
	}
	f = s.ParticipantSnapshot()
	if f.Slide.Explanation == "" || len(f.Slide.Accepted) != 1 {
		t.Fatalf("explanation and accepted answers after reveal: %+v", f.Slide)
	}
	if a := f.Results.Quiz.Answers; len(a) != 1 || a[0].Text != "Stockholm" || !f.Results.Moderated {
		t.Fatalf("moderated audience answers %+v", f.Results.Quiz)
	}
	if len(s.Snapshot().Results.Quiz.Answers) != 2 {
		t.Fatal("presenter sees all answers")
	}
}

func TestQuestions_ProfanityInTypedAnswer(t *testing.T) {
	p := questionDeck()
	p.Settings.Profanity = "block"
	_, s, _, _ := started(t, p)
	goTo(t, s, "gr")
	pid := join(t, s, 1)[0]
	if _, err := s.Respond(pid, "gr", model.Answer{Text: "shit"}); !errors.Is(err, ErrRejected) {
		t.Fatalf("profanity: %v", err)
	}
}

func TestQuestions_Helpers(t *testing.T) {
	if quizScore(&model.Slide{Type: model.Quiz, QuizKind: model.QuizOrder, Options: []model.Option{opt("a", "A")}, TimeLimit: 10, Points: 100}, model.Answer{Order: []string{"a"}}, 0) != 100 {
		t.Fatal("order score")
	}
	sl := &model.Slide{ID: "x", Type: model.Quiz, QuizKind: model.QuizMatch, Options: []model.Option{opt("a", "A")}}
	if a := canonicalMatch("seed", sl, model.Answer{}); a.Buckets != nil {
		t.Fatal("empty answer")
	}
	if token("k1", "s", "a") == token("k2", "s", "a") || token("k1", "s", "a") != token("k1", "s", "a") {
		t.Fatal("token must depend on the seed and be stable")
	}
	if answerKey("s", "p") == answerKey("s", "q") {
		t.Fatal("answer keys collide")
	}
	if n := tallyNPS(nil); n.Count != 0 || n.Score != 0 {
		t.Fatal("empty nps")
	}
}
