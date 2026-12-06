package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/quizgen"
)

type quizPreview struct {
	Questions []quizgenQuestion `json:"questions"`
	Available int               `json:"available"`
	Issues    []quizgen.Issue   `json:"issues"`
}

func (c *client) quizPreview(path string, body map[string]any) quizPreview {
	c.e.t.Helper()
	r := c.do("POST", path, body)
	mustCode(c.e.t, r, 200, "preview "+path)
	var out quizPreview
	r.json(c.e.t, &out)
	return out
}

func TestQuizgen_TopicsFromTheBankWithoutCatalogue(t *testing.T) {
	e := newEnv(t)
	pres := e.user("p@x.se", auth.RolePresenter)
	r := pres.do("GET", "/api/v1/quizgen/topics?language=sv", nil)
	mustCode(t, r, 200, "topics")
	var out struct {
		Topics []quizgen.Topic `json:"topics"`
		Total  int             `json:"total"`
	}
	r.json(t, &out)
	names := map[string]int{}
	for _, tp := range out.Topics {
		names[tp.Name] = tp.Count
	}
	if names["Geografi"] < 10 || names["Historia"] < 10 || out.Total < 100 {
		t.Fatalf("topics %+v total %d", out.Topics, out.Total)
	}
	mustCode(t, pres.do("GET", "/api/v1/quizgen/topics?language=xx", nil), 400, "bad language")
}

func TestQuizgen_BankBalancedNoDuplicatesAndSwap(t *testing.T) {
	e := newEnv(t)
	pres := e.user("p@x.se", auth.RolePresenter)
	body := map[string]any{"source": "bank", "language": "en", "topics": []string{"Geography", "history"}, "count": 10}
	got := pres.quizPreview("/api/v1/quizgen/questions", body)
	if len(got.Questions) != 10 || got.Available < 20 {
		t.Fatalf("%d questions of %d", len(got.Questions), got.Available)
	}
	topics := map[string]int{}
	seen := map[string]bool{}
	for i, q := range got.Questions {
		if seen[q.Key] || seen[q.Slide.Title] {
			t.Fatalf("duplicate %s", q.Key)
		}
		seen[q.Key], seen[q.Slide.Title] = true, true
		topics[q.Origin.Topic]++
		if q.Slide.Type != model.Quiz || q.Origin.Kind != quizgen.OriginBank || q.Origin.Bank == "" {
			t.Fatalf("question %+v", q)
		}
		// Not shuffled: grouped in the order of the chosen topics.
		if i < 5 && q.Origin.Topic != "Geography" {
			t.Fatalf("order: %d is %s", i, q.Origin.Topic)
		}
	}
	if topics["Geography"] != 5 || topics["History"] != 5 {
		t.Fatalf("not balanced: %v", topics)
	}
	// Kinds and difficulty filters.
	tf := pres.quizPreview("/api/v1/quizgen/questions", map[string]any{"source": "bank", "language": "fi", "kinds": []string{"true_false"}, "count": 50,
		"min_difficulty": 1, "max_difficulty": 2, "shuffle": true})
	if len(tf.Questions) == 0 {
		t.Fatal("no true/false questions")
	}
	for _, q := range tf.Questions {
		if q.Slide.QuizKind != model.QuizTrueFalse || q.Origin.Difficulty < 1 || q.Origin.Difficulty > 2 {
			t.Fatalf("filter: %+v", q.Origin)
		}
	}
	// Swap one question: the others are excluded (by key and by title).
	var exclude []string
	for _, q := range got.Questions {
		exclude = append(exclude, q.Key, q.Slide.Title)
	}
	one := pres.quizPreview("/api/v1/quizgen/questions", map[string]any{"source": "bank", "language": "en", "topics": []string{"Geography"}, "count": 1, "exclude": exclude})
	if len(one.Questions) != 1 || seen[one.Questions[0].Key] || one.Questions[0].Origin.Topic != "Geography" {
		t.Fatalf("swap %+v", one.Questions)
	}
	// Nothing matches: an empty preview, not an error.
	none := pres.quizPreview("/api/v1/quizgen/questions", map[string]any{"source": "bank", "language": "en", "topics": []string{"Underwater basket weaving"}, "count": 5})
	if len(none.Questions) != 0 || none.Available != 0 {
		t.Fatalf("%+v", none)
	}
}

// Catalogue questions take part with their provenance; the starter copy
// of a bank question replaces the bank's own (no duplicate), and other
// people's personal questions stay invisible.
func TestQuizgen_CatalogueQuestionsAndStarterCopies(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.srv.addStarterContent(ctx, e.adminUser()); err != nil {
		t.Fatal(err)
	}
	pres := e.user("p@x.se", auth.RolePresenter)
	other := e.user("o@x.se", auth.RolePresenter)
	mine := pres.createPres(&model.Presentation{Title: "Mine", Slides: []model.Slide{{Type: model.Quiz, Title: "My own question about fjords?",
		Options: []model.Option{{ID: "a", Label: "Yes"}, {ID: "b", Label: "No"}}, Correct: []string{"a"}}}})
	it, r := pres.saveItem(mine.ID, map[string]any{"slide_ids": []string{mine.Slides[0].ID}, "topic": "Fjords", "difficulty": 2, "language": "en"})
	mustCode(t, r, 201, "save item")
	theirs := other.createPres(&model.Presentation{Title: "Theirs", Slides: []model.Slide{{Type: model.Quiz, Title: "Their secret question?",
		Options: []model.Option{{ID: "a", Label: "Yes"}, {ID: "b", Label: "No"}}, Correct: []string{"a"}}}})
	_, r = other.saveItem(theirs.ID, map[string]any{"slide_ids": []string{theirs.Slides[0].ID}, "topic": "Fjords", "language": "en"})
	mustCode(t, r, 201, "save other item")

	got := pres.quizPreview("/api/v1/quizgen/questions", map[string]any{"source": "bank", "language": "en", "topics": []string{"fjords"}, "count": 5})
	if len(got.Questions) != 1 || got.Questions[0].Origin.Kind != quizgen.OriginCatalogue || got.Questions[0].Origin.Item != it.ID || got.Questions[0].Origin.Version != 1 {
		t.Fatalf("%+v", got.Questions)
	}
	all := pres.quizPreview("/api/v1/quizgen/questions", map[string]any{"source": "bank", "language": "en", "count": 50, "topics": []string{"Geography"}})
	titles := map[string]bool{}
	for _, q := range all.Questions {
		if titles[q.Slide.Title] {
			t.Fatalf("duplicate %q", q.Slide.Title)
		}
		titles[q.Slide.Title] = true
		if q.Origin.Kind != quizgen.OriginCatalogue {
			t.Fatalf("starter copy not used: %+v", q.Origin)
		}
	}
	// Build: provenance kept for usable items, recorded as a use; dropped
	// for an item the caller cannot use.
	qs := []map[string]any{
		{"slide": got.Questions[0].Slide, "origin": got.Questions[0].Origin},
		{"slide": got.Questions[0].Slide, "origin": map[string]any{"kind": "catalogue", "item": "nope0000000000", "version": 1}},
	}
	for _, x := range other.catalogue("?owner=me").Items {
		qs = append(qs, map[string]any{"slide": got.Questions[0].Slide, "origin": map[string]any{"kind": "catalogue", "item": x.ID, "version": 1}})
	}
	// A slide that claims the provenance itself, with a text origin.
	forged := got.Questions[0].Slide
	forged.Source = &model.SlideSource{Item: it.ID, Version: 1}
	qs = append(qs, map[string]any{"slide": forged, "origin": map[string]any{"kind": "text", "line": 1}})
	r = pres.do("POST", "/api/v1/quizgen", map[string]any{"title": "Fjord quiz", "language": "en", "questions": qs, "options": map[string]any{}})
	mustCode(t, r, 201, "create")
	var p model.Presentation
	r.json(t, &p)
	if len(p.Slides) != 4 || p.Slides[0].Source == nil || p.Slides[0].Source.Item != it.ID || p.Slides[1].Source != nil || p.Slides[2].Source != nil || p.Slides[3].Source != nil {
		t.Fatalf("%+v", p.Slides)
	}
	if l := pres.catalogue("?owner=me").Items; len(l) != 1 || l[0].Uses != 1 {
		t.Fatalf("uses %+v", l)
	}
}

func TestQuizgen_TextAndCSV(t *testing.T) {
	e := newEnv(t)
	pres := e.user("p@x.se", auth.RolePresenter)
	text := "Q: Capital of Norway?\n* Oslo\n- Bergen\n\nQ: Broken\n- a\n- b\n\nLargest ocean | Pacific | Atlantic\nstray line"
	got := pres.quizPreview("/api/v1/quizgen/questions", map[string]any{"source": "text", "language": "nb", "text": text})
	if len(got.Questions) != 2 || got.Questions[1].Origin.Line != 9 || got.Questions[0].Origin.Kind != quizgen.OriginText {
		t.Fatalf("%+v", got.Questions)
	}
	if len(got.Issues) != 2 || got.Issues[0].Line != 5 || got.Issues[0].Code != quizgen.IssueNoCorrect || got.Issues[1].Line != 10 || got.Issues[1].Code != quizgen.IssueNoQuestion {
		t.Fatalf("issues %+v", got.Issues)
	}
	csv := "type,title,options,correct\nquiz,Capital of Sweden?,Stockholm|Oslo,Stockholm\nword_cloud,One word\nquiz,Bad,A|B,C\n"
	got = pres.quizPreview("/api/v1/quizgen/questions", map[string]any{"source": "csv", "language": "en", "text": csv})
	if len(got.Questions) != 1 || got.Questions[0].Slide.Title != "Capital of Sweden?" {
		t.Fatalf("csv %+v", got.Questions)
	}
	var notQuiz, row bool
	for _, is := range got.Issues {
		notQuiz = notQuiz || (is.Code == quizgen.IssueNotQuiz && is.Message == "One word")
		row = row || (is.Line == 4 && is.Message != "")
	}
	if !notQuiz || !row {
		t.Fatalf("csv issues %+v", got.Issues)
	}
	got = pres.quizPreview("/api/v1/quizgen/questions", map[string]any{"source": "csv", "language": "en", "text": "nothing,here\n"})
	if len(got.Questions) != 0 || len(got.Issues) != 1 || got.Issues[0].Message == "" {
		t.Fatalf("csv without header %+v", got)
	}
	var b strings.Builder
	b.WriteString("title,options,correct\n")
	for i := 0; i < quizgen.MaxQuestions+2; i++ {
		fmt.Fprintf(&b, "Question %d,A|B,A\n", i)
	}
	got = pres.quizPreview("/api/v1/quizgen/questions", map[string]any{"source": "csv", "language": "en", "text": b.String()})
	if len(got.Questions) != quizgen.MaxQuestions || got.Issues[len(got.Issues)-1].Code != quizgen.IssueTooMany {
		t.Fatalf("csv limit: %d %+v", len(got.Questions), got.Issues)
	}
}

func TestQuizgen_ValidationBoundary(t *testing.T) {
	e := newEnv(t)
	pres := e.user("p@x.se", auth.RolePresenter)
	bad := []map[string]any{
		{"source": "magic", "language": "en", "count": 5},
		{"source": "bank", "language": "en", "count": 0},
		{"source": "bank", "language": "en", "count": 51},
		{"source": "bank", "language": "klingon", "count": 5},
		{"source": "bank", "language": "en", "count": 5, "kinds": []string{"essay"}},
		{"source": "bank", "language": "en", "count": 5, "min_difficulty": 5, "max_difficulty": 1},
		{"source": "text", "language": "xx", "text": "a | b"},
		{"source": "text", "language": "en", "text": strings.Repeat("x", quizgen.MaxTextBytes+1)},
		{"source": "bank", "language": "en", "count": 5, "unknown": true},
	}
	for i, b := range bad {
		if r := pres.do("POST", "/api/v1/quizgen/questions", b); r.code != 400 {
			t.Errorf("case %d: %d %s", i, r.code, r.body)
		}
	}
	mustCode(t, pres.do("POST", "/api/v1/quizgen/questions", map[string]any{"source": "text", "language": "en", "text": strings.Repeat("x", maxQuizgenRequest+10)}), 413, "body too large")

	quiz := model.Slide{Type: model.Quiz, Title: "Q?", Options: []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}, Correct: []string{"a"}}
	one := []map[string]any{{"slide": quiz, "origin": map[string]any{"kind": "text"}}}
	many := make([]map[string]any, quizgen.MaxQuestions+1)
	for i := range many {
		many[i] = one[0]
	}
	poll := quiz
	poll.Type = model.MultipleChoice
	noCorrect := quiz
	noCorrect.Correct = nil
	builds := []map[string]any{
		{"language": "en", "questions": []any{}},
		{"language": "en", "questions": many},
		{"language": "xx", "questions": one},
		{"language": "en", "questions": []map[string]any{{"slide": poll}}},
		{"language": "en", "questions": []map[string]any{{"slide": noCorrect}}},
		{"language": "en", "questions": one, "options": map[string]any{"time_limit": 2}},
		{"language": "en", "questions": one, "options": map[string]any{"points": 1}},
		{"language": "en", "questions": one, "options": map[string]any{"teams": 13}},
		{"language": "en", "questions": one, "options": map[string]any{"leaderboard_every": -1}},
	}
	for i, b := range builds {
		if r := pres.do("POST", "/api/v1/quizgen", b); r.code != 400 {
			t.Errorf("build %d: %d %s", i, r.code, r.body)
		}
	}
}

func TestQuizgen_CreateWithCommonOptions(t *testing.T) {
	e := newEnv(t)
	pres := e.user("p@x.se", auth.RolePresenter)
	got := pres.quizPreview("/api/v1/quizgen/questions", map[string]any{"source": "text", "language": "sv",
		"text": "A | 1 | 2\nB | 1 | 2\nC | 1 | 2\nD | 1 | 2\nE | 1 | 2\nQ: Sant?\n* Sant\n- Falskt"})
	var qs []map[string]any
	for _, q := range got.Questions {
		qs = append(qs, map[string]any{"key": q.Key, "slide": q.Slide, "origin": q.Origin})
	}
	// An edited question (the preview is editable) is validated again.
	edited := got.Questions[0].Slide
	edited.Title = "  Edited <b>title</b>​  "
	qs[0]["slide"] = edited
	r := pres.do("POST", "/api/v1/quizgen", map[string]any{"title": "", "language": "sv", "questions": qs,
		"options": map[string]any{"time_limit": 45, "points": 2000, "leaderboard_every": 2, "teams": 3, "title_slide": true, "podium": true}})
	mustCode(t, r, 201, "create")
	var p model.Presentation
	r.json(t, &p)
	var types []string
	for _, s := range p.Slides {
		types = append(types, string(s.Type))
		if s.Type == model.Quiz && (s.TimeLimit != 45 || s.Points != 2000) {
			t.Fatalf("options not applied: %+v", s)
		}
	}
	if strings.Join(types, ",") != "start,quiz,quiz,leaderboard,quiz,quiz,leaderboard,quiz,quiz,leaderboard" {
		t.Fatalf("%v", types)
	}
	if p.Title != "Quiz" || p.Settings.Language != "sv" || !p.Settings.TeamsOn() || len(p.Settings.Teams.Teams) != 3 || p.Settings.Teams.Teams[0].Name != "Lag 1" {
		t.Fatalf("%q %+v", p.Title, p.Settings.Teams)
	}
	if p.Slides[1].Title != "Edited <b>title</b>" || p.Slides[8].QuizKind != model.QuizTrueFalse {
		t.Fatalf("%q %+v", p.Slides[1].Title, p.Slides[8])
	}
	if !strings.Contains(e.logText(), "quizgen.create") {
		t.Fatal("not audited")
	}
	stored, err := e.st.GetPresentation(context.Background(), p.ID)
	if err != nil || len(stored.Slides) != 10 || stored.OwnerID == "" {
		t.Fatalf("stored %v", err)
	}
}

func TestQuizgen_InsertIntoPresentation(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	viewer := e.user("viewer@x.se", auth.RolePresenter)
	editor := e.user("editor@x.se", auth.RolePresenter)
	stranger := e.user("stranger@x.se", auth.RolePresenter)
	p := owner.createPres(quizDeck())
	base := "/api/v1/presentations/" + p.ID
	mustCode(t, owner.do("POST", base+"/access", map[string]any{"email": "viewer@x.se", "role": "viewer"}), 201, "share viewer")
	mustCode(t, owner.do("POST", base+"/access", map[string]any{"email": "editor@x.se", "role": "editor"}), 201, "share editor")
	body := map[string]any{"source": "text", "language": "en", "text": "A | 1 | 2\nB | 1 | 2"}
	got := editor.quizPreview(base+"/quizgen/questions", body)
	var qs []map[string]any
	for _, q := range got.Questions {
		qs = append(qs, map[string]any{"slide": q.Slide, "origin": q.Origin})
	}
	build := map[string]any{"questions": qs, "options": map[string]any{"podium": true, "teams": 2}}
	for _, c := range []*client{viewer, stranger} {
		mustCode(t, c.do("POST", base+"/quizgen/questions", body), 404, "preview without write access")
		mustCode(t, c.do("POST", base+"/quizgen", build), 404, "build without write access")
	}
	r := editor.do("POST", base+"/quizgen", build)
	mustCode(t, r, 200, "insert")
	var out struct {
		Slides []model.Slide       `json:"slides"`
		Teams  *model.TeamSettings `json:"teams"`
	}
	r.json(t, &out)
	if len(out.Slides) != 3 || out.Slides[2].Type != model.Leaderboard || out.Teams == nil || len(out.Teams.Teams) != 2 {
		t.Fatalf("%+v", out)
	}
	// Nothing is saved by the insert itself: the editor saves.
	if cur, _ := e.st.GetPresentation(context.Background(), p.ID); len(cur.Slides) != len(p.Slides) {
		t.Fatal("insert changed the presentation")
	}
	// The slide limit counts what is already there.
	full := &model.Presentation{Title: "Full"}
	for i := 0; i < model.MaxSlides-1; i++ {
		full.Slides = append(full.Slides, model.Slide{Type: model.Content, Title: fmt.Sprint(i)})
	}
	fp := owner.createPres(full)
	mustCode(t, owner.do("POST", "/api/v1/presentations/"+fp.ID+"/quizgen", build), 400, "over the slide limit")
}

func TestQuizgen_SecurityPermissions(t *testing.T) {
	e := newEnv(t)
	analyst := e.user("a@x.se", auth.RoleAnalyst)
	body := map[string]any{"source": "bank", "language": "en", "count": 5}
	mustCode(t, analyst.do("POST", "/api/v1/quizgen/questions", body), 403, "analyst preview")
	mustCode(t, analyst.do("GET", "/api/v1/quizgen/topics?language=en", nil), 403, "analyst topics")
	mustCode(t, analyst.do("POST", "/api/v1/quizgen", map[string]any{"language": "en"}), 403, "analyst create")
	anon := e.client()
	if r := anon.do("POST", "/api/v1/quizgen/questions", body); r.code != 401 && r.code != 403 {
		t.Fatalf("anonymous: %d", r.code)
	}
}

// With "approved items only", drafts (questions and quiz sets) are not
// offered; unknown origins become text; malformed builds are refused; an
// insert with a catalogue question records its use for the presentation.
func TestQuizgen_ApprovedOnlyOriginsAndBadBuilds(t *testing.T) {
	e := newEnv(t)
	pres := e.user("p@x.se", auth.RolePresenter)
	quiz := func(title string) model.Slide {
		return model.Slide{Type: model.Quiz, Title: title, Options: []model.Option{{ID: "a", Label: "Yes"}, {ID: "b", Label: "No"}}, Correct: []string{"a"}}
	}
	src := pres.createPres(&model.Presentation{Title: "Src", Slides: []model.Slide{quiz("Draft about lakes?"), quiz("Set question one?"), quiz("Set question two?")}})
	it, r := pres.saveItem(src.ID, map[string]any{"slide_ids": []string{src.Slides[0].ID}, "topic": "Lakes", "language": "en"})
	mustCode(t, r, 201, "save question")
	_, r = pres.saveItem(src.ID, map[string]any{"kind": "quiz", "title": "Lake set", "slide_ids": []string{src.Slides[1].ID, src.Slides[2].ID}, "topic": "Lakes", "language": "en"})
	mustCode(t, r, 201, "save set")
	topics := func() map[string]int {
		r := pres.do("GET", "/api/v1/quizgen/topics?language=en", nil)
		mustCode(t, r, 200, "topics")
		var out struct {
			Topics []quizgen.Topic `json:"topics"`
		}
		r.json(t, &out)
		m := map[string]int{}
		for _, tp := range out.Topics {
			m[tp.Name] = tp.Count
		}
		return m
	}
	if n := topics()["Lakes"]; n != 3 {
		t.Fatalf("own drafts: %d", n)
	}
	mustCode(t, e.admin.do("PUT", "/api/v1/admin/catalogue/settings", map[string]any{"approved_only": true}), 200, "approved only")
	if n, ok := topics()["Lakes"]; ok {
		t.Fatalf("drafts offered with approved only: %d", n)
	}
	mustCode(t, e.admin.do("PUT", "/api/v1/admin/catalogue/settings", map[string]any{"approved_only": false}), 200, "any status")

	p := pres.createPres(quizDeck())
	base := "/api/v1/presentations/" + p.ID
	qs := []map[string]any{
		{"slide": quiz("From the catalogue?"), "origin": map[string]any{"kind": "catalogue", "item": it.ID, "version": 1}},
		{"slide": quiz("Odd origin?"), "origin": map[string]any{"kind": "elsewhere"}},
	}
	r = pres.do("POST", base+"/quizgen", map[string]any{"questions": qs, "options": map[string]any{}})
	mustCode(t, r, 200, "insert")
	var out struct {
		Slides []model.Slide `json:"slides"`
	}
	r.json(t, &out)
	if len(out.Slides) != 2 || out.Slides[0].Source == nil || out.Slides[0].Source.Item != it.ID || out.Slides[1].Source != nil {
		t.Fatalf("%+v", out.Slides)
	}
	if l := pres.catalogue("?owner=me&kind=question").Items; len(l) != 1 || l[0].Uses != 1 {
		t.Fatalf("uses %+v", l)
	}
	for _, path := range []string{"/api/v1/quizgen", base + "/quizgen"} {
		mustCode(t, pres.do("POST", path, map[string]any{"language": "en", "questions": qs, "surprise": 1}), 400, "unknown field "+path)
		mustCode(t, pres.do("POST", path, map[string]any{"language": "en", "questions": []any{}}), 400, "no questions "+path)
	}
}

// Without a database every path that reads the catalogue fails cleanly.
func TestQuizgen_ResilienceDatabaseDown(t *testing.T) {
	e := newEnv(t)
	u := e.adminUser()
	ctx := context.WithValue(context.Background(), principalKey, &principal{user: u})
	c, err := e.srv.catalogueCtx(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	e.st.Close()
	if _, err := e.srv.quizCandidates(ctx, c, "en", nil); err == nil {
		t.Fatal("candidates without a database")
	}
	in := &quizgenBuild{Questions: []quizgenQuestion{{Slide: model.Slide{Type: model.Quiz, Title: "Q?", Options: []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}, Correct: []string{"a"}},
		Origin: quizgen.Origin{Kind: quizgen.OriginCatalogue, Item: model.NewID(), Version: 1}}}}
	if _, _, _, err := e.srv.quizSlides(ctx, in, "en"); err == nil {
		t.Fatal("provenance without a database")
	}
	for _, h := range []struct {
		fn   http.HandlerFunc
		body string
	}{
		{e.srv.handleQuizgenTopics, ""},
		{e.srv.handleQuizgenQuestions, `{"source":"bank","language":"en","count":3}`},
	} {
		w := httptest.NewRecorder()
		h.fn(w, httptest.NewRequest("POST", "/api/v1/quizgen/questions?language=en", strings.NewReader(h.body)).WithContext(ctx))
		if w.Code < 500 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
}
