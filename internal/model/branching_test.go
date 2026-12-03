package model

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)


// survey is a self-paced deck with skip logic on every branchable type.
func survey() *Presentation {
	return &Presentation{Title: "Survey", Settings: Settings{Pace: "audience"}, Slides: []Slide{
		{ID: "role", Type: MultipleChoice, Title: "Role?", Options: []Option{{ID: "dev", Label: "Dev"}, {ID: "ops", Label: "Ops"}, {ID: "pm", Label: "PM"}},
			Branching: &Branching{Rules: []BranchRule{{Option: "ops", Goto: "ops_q"}, {Option: "pm", Goto: EndSurvey}}}},
		{ID: "dev_q", Type: Scale, Title: "Rate the IDE", Options: []Option{{ID: "ide", Label: "IDE"}},
			Branching: &Branching{Rules: []BranchRule{{Min: fp(4), Goto: "num"}}, Otherwise: "ops_q"}},
		{ID: "intro", Type: Content, Title: "Intro"},
		{ID: "ops_q", Type: Number, Title: "Pages per week", MinValue: 0, MaxValue: 100,
			Branching: &Branching{Rules: []BranchRule{{Min: fp(10), Max: fp(100), Goto: "form"}}}},
		{ID: "num", Type: WordCloud, Title: "One word"},
		{ID: "form", Type: Form, Title: "About you", Fields: []FormField{
			{ID: "team", Label: "Team", Kind: SingleChoice, Options: []Option{{ID: "red", Label: "Red"}, {ID: "blue", Label: "Blue"}}},
			{ID: "ok", Label: "Contact me", Kind: Checkbox},
			{ID: "city", Label: "City", Kind: ShortText},
			{ID: "stars", Label: "Stars", Kind: Rating},
		}, Branching: &Branching{Rules: []BranchRule{
			{Field: "team", Option: "red", Goto: "last"},
			{Field: "ok", Value: " TRUE ", Goto: "last"},
			{Field: "city", Value: "  Åbo ", Goto: EndSurvey},
			{Field: "stars", Max: fp(2), Goto: EndSurvey},
		}}},
		{ID: "mid", Type: OpenText, Title: "Anything else?"},
		{ID: "last", Type: MultipleChoice, Title: "Again?", Options: []Option{{ID: "y", Label: "Yes"}}},
	}}
}

func mustNormalize(t *testing.T, p *Presentation) {
	t.Helper()
	if err := Normalize(p); err != nil {
		t.Fatal(err)
	}
}

func pathOf(p *Presentation, answers map[string]*Answer) []string {
	return SurveyPath(p, func(id string) *Answer { return answers[id] })
}

func TestBranching_LogicPaths(t *testing.T) {
	p := survey()
	mustNormalize(t, p)
	if r := p.Slides[5].Branching.Rules[1]; r.Value != "true" {
		t.Fatalf("checkbox value not normalised: %q", r.Value)
	}
	if r := p.Slides[1].Branching.Rules[0]; r.Option != "ide" {
		t.Fatalf("single statement not defaulted: %+v", r)
	}
	num := func(v float64) *float64 { return &v }
	cases := []struct {
		name    string
		answers map[string]*Answer
		want    string
	}{
		{"nothing answered follows defaults", nil, "role dev_q ops_q num form mid last"},
		{"pm ends at once", map[string]*Answer{"role": {Choices: []string{"pm"}}}, "role"},
		{"ops jumps over dev", map[string]*Answer{"role": {Choices: []string{"ops"}}}, "role ops_q num form mid last"},
		{"high rating jumps", map[string]*Answer{"dev_q": {Scores: map[string]int{"ide": 4}}}, "role dev_q num form mid last"},
		{"low rating uses otherwise", map[string]*Answer{"dev_q": {Scores: map[string]int{"ide": 3}}}, "role dev_q ops_q num form mid last"},
		{"number range lower bound", map[string]*Answer{"ops_q": {Number: num(10)}}, "role dev_q ops_q form mid last"},
		{"number below range", map[string]*Answer{"ops_q": {Number: num(9.99)}}, "role dev_q ops_q num form mid last"},
		{"form choice", map[string]*Answer{"form": {Fields: map[string]FieldValue{"team": {Choices: []string{"red"}}}}}, "role dev_q ops_q num form last"},
		{"form checkbox", map[string]*Answer{"form": {Fields: map[string]FieldValue{"ok": {Bool: num2b(true)}}}}, "role dev_q ops_q num form last"},
		{"form text case-insensitive", map[string]*Answer{"form": {Fields: map[string]FieldValue{"city": {Text: "ÅBO"}}}}, "role dev_q ops_q num form"},
		{"form rating", map[string]*Answer{"form": {Fields: map[string]FieldValue{"stars": {Number: num(2)}}}}, "role dev_q ops_q num form"},
		{"form rating above", map[string]*Answer{"form": {Fields: map[string]FieldValue{"stars": {Number: num(3)}}}}, "role dev_q ops_q num form mid last"},
		{"first matching rule wins", map[string]*Answer{"form": {Fields: map[string]FieldValue{"team": {Choices: []string{"red"}}, "city": {Text: "Åbo"}}}}, "role dev_q ops_q num form last"},
	}
	for _, c := range cases {
		if got := strings.Join(pathOf(p, c.answers), " "); got != c.want {
			t.Errorf("%s: path %q, want %q", c.name, got, c.want)
		}
	}
}

func num2b(b bool) *bool { return &b }

func TestBranching_LogicCheckboxFalse(t *testing.T) {
	s := &Slide{Type: Form, Fields: []FormField{{ID: "ok", Kind: Checkbox}}}
	r := BranchRule{Field: "ok", Value: "false"}
	if !r.Matches(s, &Answer{Fields: map[string]FieldValue{}}) {
		t.Fatal("an unsent check box is unchecked")
	}
	if r.Matches(s, &Answer{Fields: map[string]FieldValue{"ok": {Bool: num2b(true)}}}) {
		t.Fatal("checked matched false")
	}
	if r.Matches(s, nil) {
		t.Fatal("no answer never matches")
	}
	if (&BranchRule{Field: "missing", Value: "x"}).Matches(s, &Answer{}) {
		t.Fatal("unknown field matched")
	}
	if (&BranchRule{Option: "a"}).Matches(&Slide{Type: Ranking}, &Answer{Order: []string{"a"}}) {
		t.Fatal("non-branchable type matched")
	}
}

func TestBranching_EdgeNoSelfPacedSlides(t *testing.T) {
	p := &Presentation{Title: "x", Slides: []Slide{{ID: "c", Type: Content}, {ID: "q", Type: Quiz}}}
	if got := pathOf(p, nil); len(got) != 0 {
		t.Fatalf("%v", got)
	}
	if p.HasBranching() {
		t.Fatal("no branching")
	}
	if BranchTarget(&Slide{}, nil) != "" {
		t.Fatal("no rules → next")
	}
}

// Run-time safety: even if a stored deck somehow carries a backward or
// unknown target (it never passes Normalize), the walk still ends.
func TestBranching_EdgeRuntimeInvalidTargetsTerminate(t *testing.T) {
	p := &Presentation{Title: "x", Slides: []Slide{
		{ID: "a", Type: MultipleChoice, Branching: &Branching{Otherwise: "c"}},
		{ID: "b", Type: MultipleChoice, Branching: &Branching{Otherwise: "a"}},
		{ID: "c", Type: MultipleChoice, Branching: &Branching{Otherwise: "c"}},
		{ID: "d", Type: MultipleChoice, Branching: &Branching{Otherwise: "zzz"}},
		{ID: "e", Type: Content},
		{ID: "f", Type: MultipleChoice},
	}}
	if got := strings.Join(pathOf(p, nil), " "); got != "a c d f" {
		t.Fatalf("path %q", got)
	}
}

func TestBranching_NegativeValidation(t *testing.T) {
	cases := []struct {
		name  string
		edit  func(p *Presentation)
		field string
	}{
		{"unknown target", func(p *Presentation) { p.Slides[0].Branching.Rules[0].Goto = "nope" }, "slides[0].branching.rules[0].goto"},
		{"empty target", func(p *Presentation) { p.Slides[0].Branching.Rules[0].Goto = " " }, "slides[0].branching.rules[0].goto"},
		{"backward jump (cycle)", func(p *Presentation) { p.Slides[3].Branching.Rules[0].Goto = "role" }, "slides[3].branching.rules[0].goto"},
		{"self jump (cycle)", func(p *Presentation) { p.Slides[3].Branching.Rules[0].Goto = "ops_q" }, "slides[3].branching.rules[0].goto"},
		{"otherwise backward", func(p *Presentation) { p.Slides[1].Branching.Otherwise = "role" }, "slides[1].branching.otherwise"},
		{"target not self-paced", func(p *Presentation) { p.Slides[0].Branching.Rules[0].Goto = "intro" }, "slides[0].branching.rules[0].goto"},
		{"deleted option", func(p *Presentation) { p.Slides[0].Options = p.Slides[0].Options[:2] }, "slides[0].branching.rules[1].option"},
		{"deleted target slide", func(p *Presentation) { p.Slides = append(p.Slides[:3], p.Slides[4:]...) }, "slides[0].branching.rules[0].goto"},
		{"unknown statement", func(p *Presentation) { p.Slides[1].Branching.Rules[0].Option = "zzz" }, "slides[1].branching.rules[0].option"},
		{"scale no bounds", func(p *Presentation) { p.Slides[1].Branching.Rules[0].Min = nil }, "slides[1].branching.rules[0].min"},
		{"scale out of range", func(p *Presentation) { p.Slides[1].Branching.Rules[0].Min = fp(6) }, "slides[1].branching.rules[0].min"},
		{"scale fraction", func(p *Presentation) { p.Slides[1].Branching.Rules[0].Min = fp(2.5) }, "slides[1].branching.rules[0].min"},
		{"min above max", func(p *Presentation) { p.Slides[3].Branching.Rules[0].Min = fp(101) }, "slides[3].branching.rules[0].min"},
		{"huge number", func(p *Presentation) { p.Slides[3].Branching.Rules[0].Max = fp(1e300) }, "slides[3].branching.rules[0].min"},
		{"unknown field", func(p *Presentation) { p.Slides[5].Branching.Rules[0].Field = "x" }, "slides[5].branching.rules[0].field"},
		{"deleted field option", func(p *Presentation) { p.Slides[5].Fields[0].Options[0].ID = "green" }, "slides[5].branching.rules[0].option"},
		{"checkbox value", func(p *Presentation) { p.Slides[5].Branching.Rules[1].Value = "yes" }, "slides[5].branching.rules[1].value"},
		{"blank text value", func(p *Presentation) { p.Slides[5].Branching.Rules[2].Value = " ​ " }, "slides[5].branching.rules[2].value"},
		{"rating without range", func(p *Presentation) { p.Slides[5].Branching.Rules[3].Max = nil }, "slides[5].branching.rules[3].min"},
		{"rules on content", func(p *Presentation) { p.Slides[2].Branching = &Branching{Otherwise: "num"} }, "slides[2].branching.rules"},
		{"conditions on word cloud", func(p *Presentation) {
			p.Slides[4].Branching = &Branching{Rules: []BranchRule{{Goto: EndSurvey}}}
		}, "slides[4].branching.rules"},
		{"too many rules", func(p *Presentation) {
			for len(p.Slides[0].Branching.Rules) <= MaxBranchRules {
				p.Slides[0].Branching.Rules = append(p.Slides[0].Branching.Rules, BranchRule{Option: "dev", Goto: EndSurvey})
			}
		}, "slides[0].branching.rules"},
	}
	for _, c := range cases {
		p := survey()
		c.edit(p)
		err := Normalize(p)
		var ve *ValidationError
		if err == nil || !IsValidation(err) {
			t.Errorf("%s: want validation error, got %v", c.name, err)
			continue
		}
		ve = err.(*ValidationError)
		if ve.Field != c.field {
			t.Errorf("%s: field %q, want %q (%s)", c.name, ve.Field, c.field, ve.Message)
		}
	}
}

func TestBranching_BoundaryRules(t *testing.T) {
	p := survey()
	p.Slides[0].Branching.Rules = nil
	for i := 0; i < MaxBranchRules; i++ {
		p.Slides[0].Branching.Rules = append(p.Slides[0].Branching.Rules, BranchRule{Option: "dev", Goto: "last"})
	}
	mustNormalize(t, p)
	// The last slide can only end the survey.
	p = survey()
	p.Slides[7].Branching = &Branching{Rules: []BranchRule{{Option: "y", Goto: EndSurvey}}}
	mustNormalize(t, p)
}

func TestBranching_UnexpectedFieldsCleared(t *testing.T) {
	p := survey()
	r := &p.Slides[0].Branching.Rules[0]
	r.Field, r.Min, r.Max, r.Value = "x", fp(1), fp(2), "v"
	n := &p.Slides[3].Branching.Rules[0]
	n.Option, n.Value, n.Field = "o", "v", "f"
	mustNormalize(t, p)
	if *r != (BranchRule{Option: "ops", Goto: "ops_q"}) {
		t.Fatalf("mc rule not cleaned: %+v", *r)
	}
	if n.Option != "" || n.Value != "" || n.Field != "" || n.Min == nil {
		t.Fatalf("number rule not cleaned: %+v", *n)
	}
}

func TestBranching_EmptyBranchingDropped(t *testing.T) {
	p := survey()
	p.Slides[6].Branching = &Branching{Otherwise: "  "}
	mustNormalize(t, p)
	if p.Slides[6].Branching != nil {
		t.Fatal("empty branching kept")
	}
	// An unconditional jump is allowed on any self-paced slide.
	p.Slides[4].Branching = &Branching{Otherwise: EndSurvey}
	mustNormalize(t, p)
	if got := strings.Join(pathOf(p, nil), " "); got != "role dev_q ops_q num" {
		t.Fatalf("%q", got)
	}
}

func TestBranching_YAMLRoundTrip(t *testing.T) {
	p := survey()
	mustNormalize(t, p)
	b, err := yaml.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "goto: '@end'") && !strings.Contains(string(b), `goto: "@end"`) {
		t.Fatalf("end target not in YAML:\n%s", b)
	}
	var back Presentation
	dec := yaml.NewDecoder(strings.NewReader(string(b)))
	dec.KnownFields(true)
	if err := dec.Decode(&back); err != nil {
		t.Fatal(err)
	}
	mustNormalize(t, &back)
	for i := range p.Slides {
		if !reflect.DeepEqual(p.Slides[i].Branching, back.Slides[i].Branching) {
			t.Fatalf("slide %d: %+v != %+v", i, p.Slides[i].Branching, back.Slides[i].Branching)
		}
	}
	j, _ := json.Marshal(p)
	var viaJSON Presentation
	if err := json.Unmarshal(j, &viaJSON); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Slides[5].Branching, viaJSON.Slides[5].Branching) {
		t.Fatal("JSON round trip")
	}
}

func TestBranching_EncodingTextValue(t *testing.T) {
	p := survey()
	p.Slides[5].Branching.Rules[2].Value = "Göteborg‮"
	mustNormalize(t, p)
	if v := p.Slides[5].Branching.Rules[2].Value; v != "Göteborg" {
		t.Fatalf("bidi override not stripped: %q", v)
	}
	a := &Answer{Fields: map[string]FieldValue{"city": {Text: "GÖTEBORG"}}}
	if BranchTarget(&p.Slides[5], a) != EndSurvey {
		t.Fatal("case-insensitive match with non-ASCII")
	}
}
