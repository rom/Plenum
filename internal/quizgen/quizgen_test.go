package quizgen

import (
	"fmt"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func first(int) int { return 0 }

// keep never swaps (the Fisher–Yates step picks the element itself).
func keep(n int) int { return n - 1 }

func cand(key, topic, kind string, diff int, tags ...string) Candidate {
	return Candidate{Key: key, Title: "Question " + key, Topic: topic, Kind: kind, Difficulty: diff, Tags: tags}
}

func keys(c []Candidate) string {
	var out []string
	for _, x := range c {
		out = append(out, x.Key)
	}
	return strings.Join(out, ",")
}

func TestSpec_Normalize(t *testing.T) {
	sp := Spec{Language: "sv", Count: 5, Topics: []string{" Geografi ", "geografi", "", "Historia"}, Tags: []string{"Quiz", "quiz"}, Kinds: []string{"", "choice", "order"}}
	if err := sp.Normalize(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(sp.Topics, "|") != "Geografi|Historia" || strings.Join(sp.Tags, ",") != "quiz" || strings.Join(sp.Kinds, ",") != "choice,order" {
		t.Fatalf("%+v", sp)
	}
	if sp.MinDifficulty != 1 || sp.MaxDifficulty != 5 {
		t.Fatalf("difficulty %d-%d", sp.MinDifficulty, sp.MaxDifficulty)
	}
	bad := []Spec{
		{Language: "xx", Count: 5},
		{Language: "en", Count: 0},
		{Language: "en", Count: MaxQuestions + 1},
		{Language: "en", Count: 5, MinDifficulty: 4, MaxDifficulty: 2},
		{Language: "en", Count: 5, MaxDifficulty: 6},
		{Language: "en", Count: 5, Kinds: []string{"essay"}},
		{Language: "en", Count: 5, Topics: make([]string, MaxTopics+1)},
		{Language: "en", Count: 5, Tags: []string{"a", "b", "c", "d", "e", "f"}},
		{Language: "en", Count: 5, Tags: []string{"a<b"}},
		{Language: "en", Count: 5, Exclude: make([]string, MaxExclude+1)},
	}
	for i, b := range bad {
		if err := b.Normalize(); err == nil {
			t.Errorf("case %d: accepted %+v", i, b)
		}
	}
}

func TestPick_BalancedAcrossTopicsWithoutDuplicates(t *testing.T) {
	var c []Candidate
	for i := 0; i < 6; i++ {
		c = append(c, cand(fmt.Sprintf("g%d", i), "Geography", "choice", 2))
	}
	c = append(c, cand("h0", "History", "choice", 2), cand("h1", "history", "choice", 2))
	// A duplicate by title and one by translation group.
	dupTitle := cand("x", "History", "choice", 2)
	dupTitle.Title = "Question g0!"
	c = append(c, dupTitle)
	c[0].Group = "starter:a"
	dupGroup := cand("bank:a", "Geography", "choice", 2)
	dupGroup.Group = "starter:a"
	c = append(c, dupGroup)
	sp := Spec{Language: "en", Count: 6}
	if err := sp.Normalize(); err != nil {
		t.Fatal(err)
	}
	got, n := Pick(c, sp, first)
	if n != 8 {
		t.Fatalf("pool %d", n)
	}
	geo, hist := 0, 0
	seen := map[string]bool{}
	for _, x := range got {
		if seen[x.Key] {
			t.Fatalf("duplicate %s", x.Key)
		}
		seen[x.Key] = true
		if x.Key == "x" || x.Key == "bank:a" {
			t.Fatalf("duplicate picked: %s", keys(got))
		}
		if x.Topic == "Geography" {
			geo++
		} else {
			hist++
		}
	}
	// Both history questions are taken before a fifth geography one.
	if len(got) != 6 || hist != 2 || geo != 4 {
		t.Fatalf("picked %s", keys(got))
	}
	// Not shuffled: grouped by topic (alphabetical without chosen topics).
	if got[0].Topic != "Geography" || got[len(got)-1].Topic != "history" && got[len(got)-1].Topic != "History" {
		t.Fatalf("order %s", keys(got))
	}
}

func TestPick_ChosenTopicsOrderFiltersAndExclude(t *testing.T) {
	c := []Candidate{
		cand("a", "Science", "choice", 1), cand("b", "Science", "order", 3, "school"), cand("c", "Art", "true_false", 5, "school"),
		cand("d", "Art", "choice", 0, "school"), cand("e", "Music", "choice", 3, "school"),
	}
	sp := Spec{Language: "en", Count: 10, Topics: []string{"art", "SCIENCE"}, Tags: []string{"school"}}
	if err := sp.Normalize(); err != nil {
		t.Fatal(err)
	}
	got, n := Pick(c, sp, keep)
	if keys(got) != "c,d,b" || n != 3 {
		t.Fatalf("got %s (%d)", keys(got), n)
	}
	// A narrower difficulty range drops unrated questions.
	sp.MinDifficulty, sp.MaxDifficulty = 3, 5
	if got, _ = Pick(c, sp, keep); keys(got) != "c,b" {
		t.Fatalf("difficulty: %s", keys(got))
	}
	sp.Kinds = []string{"order"}
	if got, _ = Pick(c, sp, first); keys(got) != "b" {
		t.Fatalf("kinds: %s", keys(got))
	}
	sp.Kinds, sp.Exclude = nil, []string{"c", "question b"}
	if got, _ = Pick(c, sp, first); len(got) != 0 {
		t.Fatalf("exclude: %s", keys(got))
	}
}

func TestPick_Shuffle(t *testing.T) {
	var c []Candidate
	for i := 0; i < 4; i++ {
		c = append(c, cand(fmt.Sprintf("a%d", i), "A", "choice", 1), cand(fmt.Sprintf("b%d", i), "B", "choice", 1))
	}
	sp := Spec{Language: "en", Count: 8, Shuffle: true}
	if err := sp.Normalize(); err != nil {
		t.Fatal(err)
	}
	// intn returning the top index reverses nothing; returning 0 rotates.
	got, _ := Pick(c, sp, first)
	if len(got) != 8 || keys(got) == "a0,a1,a2,a3,b0,b1,b2,b3" {
		t.Fatalf("not shuffled: %s", keys(got))
	}
}

func TestTopics(t *testing.T) {
	c := []Candidate{cand("a", "Science", "choice", 1), cand("b", "science", "choice", 1), cand("c", "Art", "choice", 1), cand("d", "", "choice", 1)}
	got := Topics(c)
	if len(got) != 2 || got[0].Name != "Art" || got[1].Count != 2 {
		t.Fatalf("%+v", got)
	}
}

func TestOptions_Normalize(t *testing.T) {
	ok := []Options{{}, {TimeLimit: 5, Points: 10, LeaderboardEvery: 3, Teams: 2}, {TimeLimit: 300, Points: 10000, Teams: 12}}
	for _, o := range ok {
		if err := o.Normalize(); err != nil {
			t.Errorf("%+v: %v", o, err)
		}
	}
	bad := []Options{{TimeLimit: 4}, {TimeLimit: 301}, {Points: 9}, {Points: 10001}, {LeaderboardEvery: -1}, {LeaderboardEvery: 51}, {Teams: 1}, {Teams: 13}}
	for _, o := range bad {
		if err := o.Normalize(); err == nil {
			t.Errorf("accepted %+v", o)
		}
	}
}

func TestAssemble(t *testing.T) {
	var qs []model.Slide
	for i := 0; i < 5; i++ {
		q := Question(model.Slide{ID: "old", Type: model.Quiz, Title: fmt.Sprintf("Q%d", i), Hidden: true, Options: []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}, Correct: []string{"a"}, TimeLimit: 20, Points: 1000,
			Source: &model.SlideSource{Item: "x", Version: 1}, Branching: &model.Branching{}}, Options{TimeLimit: 30, Points: 500})
		qs = append(qs, q)
	}
	graded := Question(model.Slide{Type: model.Quiz, QuizKind: model.QuizGraded, Title: "G", TimeLimit: 120}, Options{TimeLimit: 30})
	if graded.TimeLimit != 120 {
		t.Fatalf("graded time limit %d", graded.TimeLimit)
	}
	if q := qs[0]; q.ID == "old" || q.Hidden || q.Source != nil || q.Branching != nil || q.TimeLimit != 30 || q.Points != 500 {
		t.Fatalf("%+v", q)
	}
	out := Assemble("Friday quiz", qs, Options{TitleSlide: true, Podium: true, LeaderboardEvery: 2}, "sv")
	var types []string
	for _, s := range out {
		types = append(types, string(s.Type))
	}
	want := "start,quiz,quiz,leaderboard,quiz,quiz,leaderboard,quiz,leaderboard"
	if strings.Join(types, ",") != want {
		t.Fatalf("%s", strings.Join(types, ","))
	}
	if out[0].Title != "Friday quiz" || out[3].Title != "Ställning" || out[len(out)-1].Title != "Slutresultat" {
		t.Fatalf("titles %q %q %q", out[0].Title, out[3].Title, out[len(out)-1].Title)
	}
	// No leaderboard after the last question when it divides evenly.
	out = Assemble("x", qs[:4], Options{LeaderboardEvery: 2}, "xx")
	if len(out) != 5 || out[2].Type != model.Leaderboard || out[2].Title != "Standings" {
		t.Fatalf("%d slides", len(out))
	}
	p := &model.Presentation{Title: "t", Slides: Assemble("t", qs, Options{TitleSlide: true, Podium: true, LeaderboardEvery: 1}, "fi")}
	p.Settings.Language = "fi"
	p.Settings.Teams = TeamSettings(3, "fi")
	if err := model.Normalize(p); err != nil {
		t.Fatal(err)
	}
	if !p.Settings.TeamsOn() || p.Settings.Teams.Teams[2].Name != "Joukkue 3" {
		t.Fatalf("%+v", p.Settings.Teams)
	}
	if TeamSettings(0, "en") != nil || DefaultTitle("da") != "Quiz" || DefaultTitle("fi") != "Tietovisa" {
		t.Fatal("defaults")
	}
}

func TestParseText_AllForms(t *testing.T) {
	text := `# A comment
Q: What is the capital of Norway?
* Oslo
- Bergen
- Trondheim
> Oslo has been the capital
> since 1814.

q:   Name the largest planet.
= Jupiter
= jupiter planet

K: Put these in order, smallest first.
1. Mouse
2) Cat
3. Horse

S: The sun is a star.
* True
- False

F: Sant eller falskt?
- Sant
+ Falskt

Which ocean is the largest? | Pacific | Atlantic | Indian
Capital of Finland | Helsinki
Pipe \| inside | yes | no
Q: Two correct
* A
* B
- C
`
	qs, issues := ParseText(text, "en")
	if len(issues) != 0 {
		t.Fatalf("issues %+v", issues)
	}
	if len(qs) != 9 {
		t.Fatalf("%d questions", len(qs))
	}
	c := qs[0].Slide
	if qs[0].Line != 2 || c.QuizKind != model.QuizChoice || len(c.Options) != 3 || c.Correct[0] != "a" || c.Explanation != "Oslo has been the capital since 1814." {
		t.Fatalf("choice %+v", c)
	}
	if s := qs[1].Slide; s.QuizKind != model.QuizTypeAnswer || len(s.Accepted) != 2 || s.Title != "Name the largest planet." {
		t.Fatalf("type answer %+v", s)
	}
	if s := qs[2].Slide; s.QuizKind != model.QuizOrder || len(s.Options) != 3 || s.Options[2].Label != "Horse" {
		t.Fatalf("order %+v", s)
	}
	if s := qs[3].Slide; s.QuizKind != model.QuizTrueFalse || s.Correct[0] != model.TrueID {
		t.Fatalf("true/false %+v", s)
	}
	if s := qs[4].Slide; s.QuizKind != model.QuizTrueFalse || s.Correct[0] != model.FalseID {
		t.Fatalf("sant/falskt %+v", s)
	}
	if s := qs[5].Slide; s.QuizKind != model.QuizChoice || s.Options[0].Label != "Pacific" || s.Correct[0] != s.Options[0].ID || qs[5].Line != 26 {
		t.Fatalf("pipe %+v line %d", s, qs[5].Line)
	}
	if s := qs[6].Slide; s.QuizKind != model.QuizTypeAnswer || s.Accepted[0] != "Helsinki" {
		t.Fatalf("pipe answer %+v", s)
	}
	if s := qs[7].Slide; s.Title != "Pipe | inside" {
		t.Fatalf("escaped pipe %q", s.Title)
	}
	if s := qs[8].Slide; len(s.Correct) != 2 {
		t.Fatalf("two correct %+v", s)
	}
	for _, q := range qs {
		if q.Slide.Type != model.Quiz || q.Slide.ID == "" || q.Slide.TimeLimit == 0 {
			t.Fatalf("not normalised %+v", q.Slide)
		}
	}
}

func TestParseText_Errors(t *testing.T) {
	long := strings.Repeat("x", model.MaxTitleRunes+1)
	cases := []struct {
		text string
		line int
		code string
		n    int
	}{
		{"* Oslo", 1, IssueNoQuestion, 0},
		{"Q:\n* a\n- b", 1, IssueEmptyQuestion, 0},
		{"Q: x\n* a\nsomething", 3, IssueUnknownLine, 0},
		{"Q: x\n*\n- b", 2, IssueEmptyField, 0},
		{"Q: x\n=", 2, IssueEmptyField, 0},
		{"Q: x\n1. ", 2, IssueEmptyField, 0},
		{"x | | b", 1, IssueEmptyField, 0},
		{"Q: x", 1, IssueNoAnswers, 0},
		{"\n\nQ: x\n- a\n- b", 3, IssueNoCorrect, 0},
		{"Q: x\n* a", 1, IssueTooFewOptions, 2},
		{"Q: x\n* a\n- b\n- c\n- d\n- e\n- f\n- g\n- h\n- i", 1, IssueTooManyOptions, 8},
		{"Q: x\n1. a", 1, IssueTooFewItems, 2},
		{"Q: x\n1. a\n2. b\n3. c\n4. d\n5. e\n6. f\n7. g\n8. h\n9. i\n10. j\n11. k", 1, IssueTooManyItems, model.MaxOrderItems},
		{"Q: x\n* a\n= b", 1, IssueMixed, 0},
		{"Q: " + long + "\n* a\n- b", 1, IssueTitleTooLong, model.MaxTitleRunes},
		{"Q: x\n* " + strings.Repeat("y", model.MaxLabelRunes+1) + "\n- b", 1, IssueOptionTooLong, model.MaxLabelRunes},
		{"Q: x\n* Oslo\n- oslo!", 1, IssueDuplicate, 0},
		{"Q: x\n" + strings.Repeat("= a\n", 1) + strings.Repeat("= b\n", 0), 0, "", 0},
	}
	for i, c := range cases {
		_, issues := ParseText(c.text, "en")
		if c.code == "" {
			if len(issues) != 0 {
				t.Errorf("case %d: %+v", i, issues)
			}
			continue
		}
		if len(issues) != 1 || issues[0].Line != c.line || issues[0].Code != c.code || issues[0].N != c.n {
			t.Errorf("case %d (%q): got %+v, want line %d %s %d", i, c.text, issues, c.line, c.code, c.n)
		}
	}
	var many strings.Builder
	for i := 0; i < model.MaxAccepted+1; i++ {
		fmt.Fprintf(&many, "= answer %d\n", i)
	}
	if _, is := ParseText("Q: x\n"+many.String(), "en"); len(is) != 1 || is[0].Code != IssueTooManyAccepted {
		t.Fatalf("accepted: %+v", is)
	}
	// Good questions survive next to bad ones.
	qs, issues := ParseText("Q: good\n* a\n- b\n\nQ: bad\n- a\n- b\n\nanother | x | y", "en")
	if len(qs) != 2 || len(issues) != 1 || issues[0].Line != 5 {
		t.Fatalf("%d questions, %+v", len(qs), issues)
	}
	// More than the limit: reported once.
	var b strings.Builder
	for i := 0; i < MaxQuestions+3; i++ {
		fmt.Fprintf(&b, "Question %d | right | wrong\n", i)
	}
	qs, issues = ParseText(b.String(), "en")
	if len(qs) != MaxQuestions || len(issues) != 1 || issues[0].Code != IssueTooMany || issues[0].Line != MaxQuestions+1 {
		t.Fatalf("%d questions, %+v", len(qs), issues)
	}
	// Issues are bounded.
	_, issues = ParseText(strings.Repeat("stray\n", maxIssues+10), "en")
	if len(issues) != maxIssues {
		t.Fatalf("%d issues", len(issues))
	}
}

// Markup and invisible characters are text, never markup: the slide keeps
// them as plain characters for the (escaping) renderers, and invisible
// bidi controls are removed.
func TestParseText_Security(t *testing.T) {
	qs, issues := ParseText("Q: <img src=x onerror=alert(1)>\u202e\n* <b>yes</b>\n- no", "en")
	if len(issues) != 0 || len(qs) != 1 {
		t.Fatalf("%+v", issues)
	}
	if strings.ContainsRune(qs[0].Slide.Title, '\u202e') {
		t.Fatal("bidi control kept")
	}
}

// The same edge cases as web/tests/quizgen.test.ts, so the live preview and
// the server agree.
func TestParseText_MatchesTheBrowserParser(t *testing.T) {
	qs, issues := ParseText("Q: First\n* a | b\n- c\nSecond | yes | no", "en")
	if len(issues) != 0 || len(qs) != 2 {
		t.Fatalf("%d %+v", len(qs), issues)
	}
	if qs[0].Slide.Options[0].Label != "a | b" || qs[1].Slide.Title != "Second" || qs[1].Line != 4 {
		t.Fatalf("%+v", qs)
	}
	qs, _ = ParseText("Q: x\n* True\n- Maybe", "en")
	if len(qs) != 1 || qs[0].Slide.QuizKind != "" {
		t.Fatalf("%+v", qs)
	}
	_, issues = ParseText("Q: x\n* True\n- True!", "en")
	if len(issues) != 1 || issues[0].Code != "duplicateOption" {
		t.Fatalf("%+v", issues)
	}
}
