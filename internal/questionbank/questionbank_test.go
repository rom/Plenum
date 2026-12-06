package questionbank

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

func mustLoad(t *testing.T) *Bank {
	t.Helper()
	b, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// normalized validates one built slide exactly like catalogue content in
// that language (see server.cleanDoc) and returns the result.
func normalized(t *testing.T, id, lang string, s model.Slide) model.Slide {
	t.Helper()
	p := &model.Presentation{Title: "bank", Settings: model.Settings{Language: lang}, Slides: []model.Slide{s}}
	if err := model.Normalize(p); err != nil {
		t.Fatalf("%s (%s): %v", id, lang, err)
	}
	return p.Slides[0]
}

func TestBank_Size(t *testing.T) {
	b := mustLoad(t)
	if len(b.Questions) < 400 {
		t.Fatalf("%d questions, want at least 400", len(b.Questions))
	}
	cats, types, quizKinds := map[string]int{}, map[model.SlideType]int{}, map[string]int{}
	for _, q := range b.Questions {
		cats[q.Category]++
		s := q.Slides["en"]
		types[s.Type]++
		if s.Type == model.Quiz {
			quizKinds[s.QuizKind]++
		}
	}
	if len(cats) < 40 {
		t.Fatalf("categories %v", cats)
	}
	if len(types) < 20 {
		t.Fatalf("only %d slide types: %v", len(types), types)
	}
	for _, k := range []string{model.QuizChoice, model.QuizTrueFalse, model.QuizTypeAnswer, model.QuizOrder, model.QuizNumber, model.QuizMatch, model.QuizCategorize, model.QuizGraded} {
		if quizKinds[k] == 0 {
			t.Errorf("no quiz of kind %q", k)
		}
	}
	if quizKinds[model.QuizChoice]+quizKinds[model.QuizTrueFalse] < 80 {
		t.Errorf("quiz kinds %v", quizKinds)
	}
	if len(b.Sets) < 18 {
		t.Fatalf("%d quiz sets", len(b.Sets))
	}
}

// The Swedish standard questions (questions common in Swedish workplaces,
// schools and the public sector) are found by their tag and kept in
// categories of their own, named sv-…, written in every language.
func TestBank_SwedishStandard(t *testing.T) {
	b := mustLoad(t)
	n, cats, sets := 0, map[string]bool{}, 0
	for _, q := range b.Questions {
		tagged := false
		for _, tag := range q.Tags {
			tagged = tagged || tag == SwedishStandardTag
		}
		if tagged != strings.HasPrefix(q.Category, "sv-") {
			t.Fatalf("%s (%s): tag %v", q.ID, q.Category, q.Tags)
		}
		if !tagged {
			continue
		}
		if !strings.HasPrefix(q.ID, "sv-") {
			t.Fatalf("%s: a Swedish standard question id starts with sv-", q.ID)
		}
		n++
		cats[q.Category] = true
	}
	for _, s := range b.Sets {
		if cats[s.Category] {
			sets++
		}
	}
	if n < 90 || len(cats) < 12 || sets < 5 {
		t.Fatalf("%d Swedish standard questions in %d categories, %d quiz sets", n, len(cats), sets)
	}
}

func TestBank_EveryQuestionInEveryLanguage(t *testing.T) {
	b := mustLoad(t)
	ids := map[string]bool{}
	titles := map[string]map[string]string{}
	for _, l := range Langs {
		titles[l] = map[string]string{}
	}
	for _, q := range b.Questions {
		if ids[q.ID] || !model.ValidID(q.ID) || len(q.ID) > MaxIDLen {
			t.Fatalf("bad or duplicate id %q", q.ID)
		}
		ids[q.ID] = true
		if len(q.Slides) != len(Langs) {
			t.Fatalf("%s: %d languages", q.ID, len(q.Slides))
		}
		if q.Difficulty < 0 || q.Difficulty > model.MaxDifficulty {
			t.Fatalf("%s: difficulty %d", q.ID, q.Difficulty)
		}
		if _, err := model.NormalizeTags(append([]string{"starter"}, q.Tags...)); err != nil {
			t.Fatalf("%s: tags %v: %v", q.ID, q.Tags, err)
		}
		en := normalized(t, q.ID, "en", q.Slides["en"])
		for _, l := range Langs {
			raw, ok := q.Slides[l]
			if !ok || strings.TrimSpace(q.Topic[l]) == "" || textutil.RuneLen(q.Topic[l]) > model.MaxCatalogueTopic {
				t.Fatalf("%s: missing %s or topic too long", q.ID, l)
			}
			s := normalized(t, q.ID, l, raw)
			if s.Title != raw.Title || textutil.RuneLen(s.Title) > model.MaxPresTitle {
				t.Fatalf("%s (%s): title %q changed or too long for an item title", q.ID, l, raw.Title)
			}
			key := strings.ToLower(s.Title)
			if other := titles[l][key]; other != "" {
				t.Fatalf("%s and %s share the %s title %q", other, q.ID, l, s.Title)
			}
			titles[l][key] = q.ID
			// The same question in every language: same type, kind,
			// option ids, correct answers and numbers.
			if s.Type != en.Type || s.QuizKind != en.QuizKind || len(s.Options) != len(en.Options) ||
				len(s.Categories) != len(en.Categories) || strings.Join(s.Correct, ",") != strings.Join(en.Correct, ",") ||
				!sameFloat(s.CorrectValue, en.CorrectValue) || s.MinValue != en.MinValue || s.MaxValue != en.MaxValue {
				t.Fatalf("%s (%s) differs from English", q.ID, l)
			}
			for i, o := range s.Options {
				if o.ID != en.Options[i].ID || (s.IsQuiz(model.QuizCategorize) && o.Match != en.Options[i].Match) {
					t.Fatalf("%s (%s): option %d differs from English", q.ID, l, i)
				}
				if textutil.IsBlank(o.Label) {
					t.Fatalf("%s (%s): option %d has no label", q.ID, l, i)
				}
			}
			checkAnswers(t, q.ID, l, &s)
		}
	}
}

func sameFloat(a, b *float64) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// checkAnswers makes sure quiz answers point at what exists and quizzes
// explain themselves.
func checkAnswers(t *testing.T, id, lang string, s *model.Slide) {
	t.Helper()
	opts := map[string]bool{}
	for _, o := range s.Options {
		opts[o.ID] = true
	}
	for _, c := range s.Correct {
		if !opts[c] {
			t.Fatalf("%s (%s): correct answer %q is not an option", id, lang, c)
		}
	}
	if s.Type != model.Quiz {
		return
	}
	switch s.QuizKind {
	case model.QuizChoice, model.QuizTrueFalse:
		if len(s.Correct) == 0 {
			t.Fatalf("%s (%s): no correct answer", id, lang)
		}
	case model.QuizTypeAnswer:
		if len(s.Accepted) == 0 {
			t.Fatalf("%s (%s): no accepted answer", id, lang)
		}
	case model.QuizNumber:
		if s.CorrectValue == nil {
			t.Fatalf("%s (%s): no correct value", id, lang)
		}
	case model.QuizCategorize:
		cats := map[string]bool{}
		for _, c := range s.Categories {
			cats[c.ID] = true
		}
		for _, o := range s.Options {
			if !cats[o.Match] {
				t.Fatalf("%s (%s): %q has no category", id, lang, o.Label)
			}
		}
	case model.QuizMatch:
		for _, o := range s.Options {
			if textutil.IsBlank(o.Match) {
				t.Fatalf("%s (%s): %q has no partner", id, lang, o.Label)
			}
		}
	}
	if (s.QuizKind == model.QuizChoice || s.QuizKind == model.QuizTrueFalse) && textutil.IsBlank(s.Explanation) {
		t.Fatalf("%s (%s): a choice or true/false quiz needs an explanation", id, lang)
	}
}

func TestBank_Sets(t *testing.T) {
	b := mustLoad(t)
	byID := map[string]Question{}
	for _, q := range b.Questions {
		byID[q.ID] = q
	}
	for _, s := range b.Sets {
		if err := allLangs(s.Title); err != nil {
			t.Fatal(s.Category, err)
		}
		for _, l := range Langs {
			if textutil.RuneLen(s.Title[l]) > model.MaxPresTitle {
				t.Fatalf("set %s: %s title too long", s.Category, l)
			}
		}
		for _, id := range s.Questions {
			q, ok := byID[id]
			if !ok || q.Category != s.Category || q.Slides["en"].Type != model.Quiz {
				t.Fatalf("set %s: question %s", s.Category, id)
			}
		}
	}
}

func TestLoad_Errors(t *testing.T) {
	const topic = "topic: {en: a, sv: a, nb: a, da: a, fi: a}\n"
	five := func(t string) string {
		var b strings.Builder
		for _, l := range Langs {
			b.WriteString("    " + l + ": " + t + "\n")
		}
		return b.String()
	}
	q := func(slide, text string) string {
		return "category: c\n" + topic + "questions:\n  - id: q1\n    slide: " + slide + "\n" + five(text)
	}
	cases := map[string]string{
		"unknown field":   "category: c\n" + topic + "bogus: 1\n",
		"no category":     topic + "questions: []\n",
		"topic language":  "category: c\ntopic: {en: a}\n",
		"bad id":          strings.Replace(q("{type: open_text}", "{title: x}"), "id: q1", "id: 'bad id'", 1),
		"neutral title":   q("{type: open_text, title: x}", "{title: x}"),
		"missing lang":    "category: c\n" + topic + "questions:\n  - id: q1\n    slide: {type: open_text}\n    en: {title: x}\n",
		"missing title":   q("{type: open_text}", "{body: x}"),
		"option count":    q("{type: ranking, options: [{id: a}, {id: b}]}", "{title: x, options: [a]}"),
		"category count":  q("{type: categorize}", "{title: x, options: [a, b], categories: [a, b]}") + "", // valid; replaced below
		"match count":     q("{type: quiz, quiz_kind: match}", "{title: x, options: [a, b], matches: [a]}"),
		"set too small":   "category: c\n" + topic + "set: {en: a, sv: a, nb: a, da: a, fi: a}\nquestions: []\n",
		"set language":    "category: c\n" + topic + "set: {en: a}\nquestions: []\n",
		"duplicate id":    q("{type: open_text}", "{title: x}") + "  - id: q1\n    slide: {type: open_text}\n" + five("{title: y}"),
		"duplicate files": "",
	}
	cases["category count"] = q("{type: categorize, categories: [{id: a}]}", "{title: x, options: [a, b], categories: [a, b]}")
	for name, src := range cases {
		fsys := fstest.MapFS{"data/a.yaml": {Data: []byte(src)}}
		if name == "duplicate files" {
			ok := q("{type: open_text}", "{title: x}")
			fsys = fstest.MapFS{"data/a.yaml": {Data: []byte(ok)}, "data/b.yaml": {Data: []byte(ok)}}
		}
		if _, err := load(fsys); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	// A valid file loads, with letter ids and per-language labels.
	src := q("{type: quiz, correct: [b]}", "{title: x, options: [one, two], explanation: e, accepted: [z]}")
	b, err := load(fstest.MapFS{"data/a.yaml": {Data: []byte(src)}})
	if err != nil {
		t.Fatal(err)
	}
	s := b.Questions[0].Slides["fi"]
	if s.Options[1].ID != "b" || s.Options[1].Label != "two" || s.Correct[0] != "b" || len(s.Accepted) != 1 {
		t.Fatalf("%+v", s)
	}
}
