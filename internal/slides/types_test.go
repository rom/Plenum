package slides

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTypes_Catalogue(t *testing.T) {
	for _, ti := range Types {
		if !IsType(ti.Type) || Interactive(ti.Type) != ti.Interactive {
			t.Errorf("type %s inconsistent", ti.Type)
		}
	}
	if IsType("bogus") || Interactive("bogus") || IsType("") {
		t.Error("unknown type accepted")
	}
}

func mustParse(t *testing.T, typ, raw string) *Config {
	t.Helper()
	c, err := Parse(typ, json.RawMessage(raw))
	if err != nil {
		t.Fatalf("Parse(%s, %s): %v", typ, raw, err)
	}
	return c
}

func TestParse_Defaults_Logical(t *testing.T) {
	c := mustParse(t, TypeMultipleChoice, `{"title":"Q","options":[{"label":"a"},{"label":"b","id":"o1"},{"label":"c","id":"o1"}],"multiple":true}`)
	if c.Chart != "bars" || c.MaxChoices != 3 {
		t.Errorf("mc defaults: %+v", c)
	}
	ids := map[string]bool{}
	for _, o := range c.Options {
		if ids[o.ID] {
			t.Errorf("duplicate id %s", o.ID)
		}
		ids[o.ID] = true
	}
	q := mustParse(t, TypeQuiz, `{"options":[{"label":"a","correct":true},{"label":"b"}]}`)
	if q.Points != 1000 || q.TimeLimit != 30 {
		t.Errorf("quiz defaults: %+v", q)
	}
	w := mustParse(t, TypeWordCloud, ``)
	if w.MaxEntries != 3 || w.MaxWords != 3 || w.Display != "cloud" {
		t.Errorf("wc defaults: %+v", w)
	}
	o := mustParse(t, TypeOpenEnded, `{}`)
	if o.Display != "wall" || o.MaxEntries != 1 {
		t.Errorf("oe defaults: %+v", o)
	}
	s := mustParse(t, TypeScales, `{"statements":[{"label":"x"}]}`)
	if s.Min != 1 || s.Max != 5 || s.Statements[0].ID != "s1" {
		t.Errorf("scales defaults: %+v", s)
	}
	r := mustParse(t, TypeRanking, `{"items":[{"label":"x"},{"label":"y"}]}`)
	if r.Items[1].ID != "i2" {
		t.Errorf("ranking ids: %+v", r.Items)
	}
	f := mustParse(t, TypeForm, `{"fields":[{"label":"Name"},{"id":"mail","label":"E-mail","kind":"email"}]}`)
	if f.Fields[0].ID != "f1" || f.Fields[0].Kind != "text" || f.Fields[1].ID != "mail" {
		t.Errorf("form defaults: %+v", f.Fields)
	}
	for _, typ := range []string{TypeQA, TypeLeaderboard, TypeContent} {
		mustParse(t, typ, `{"title":"x"}`)
	}
}

func TestParse_Negative(t *testing.T) {
	cases := []struct{ typ, raw string }{
		{"nope", `{}`},
		{TypeContent, `{"title":`},
		{TypeContent, `{"unknown":1}`},
		{TypeContent, `[]`},
		{TypeContent, `{"title":` + `"` + strings.Repeat("x", 301) + `"}`},
		{TypeContent, `{"description":"` + strings.Repeat("x", 2001) + `"}`},
		{TypeContent, `{"image":"javascript:alert(1)"}`},
		{TypeContent, `{"video":"http://youtube.com/x"}`},
		{TypeContent, `{"layout":"sideways"}`},
		{TypeContent, `{"chart":"radar"}`},
		{TypeContent, `{"display":"marquee"}`},
		{TypeContent, `{"align":"right"}`},
		{TypeContent, `{"size":"tiny"}`},
		{TypeContent, `{"time_limit":-1}`},
		{TypeContent, `{"time_limit":3601}`},
		{TypeContent, `{"bullets":[` + strings.TrimSuffix(strings.Repeat(`"b",`, 21), ",") + `]}`},
		{TypeContent, `{"bullets":["` + strings.Repeat("x", 501) + `"]}`},
		{TypeContent, `{"words":[{"text":"a","weight":-1}]}`},
		{TypeContent, `{"words":[{"text":"` + strings.Repeat("x", 61) + `","weight":1}]}`},
		{TypeContent, `{"words":[` + strings.TrimSuffix(strings.Repeat(`{"text":"a","weight":1},`, 201), ",") + `]}`},
		{TypeMultipleChoice, `{}`},
		{TypeMultipleChoice, `{"options":[{"label":"a","id":"bad id"}]}`},
		{TypeMultipleChoice, `{"options":[{"label":"a"}],"max_choices":2}`},
		{TypeMultipleChoice, `{"options":[{"label":"a"}],"max_choices":-1}`},
		{TypeMultipleChoice, `{"options":[{"label":"` + strings.Repeat("x", 201) + `"}]}`},
		{TypeMultipleChoice, `{"options":[{"label":"a","image":"data:image/png;base64,AA"}]}`},
		{TypeMultipleChoice, `{"options":[` + strings.TrimSuffix(strings.Repeat(`{"label":"a"},`, 31), ",") + `]}`},
		{TypeQuiz, `{"options":[{"label":"a"},{"label":"b"}]}`},
		{TypeQuiz, `{"options":[{"label":"a","correct":true}]}`},
		{TypeQuiz, `{"options":[{"label":"a","correct":true},{"label":"b"}],"points":100001}`},
		{TypeQuiz, `{"options":[{"label":"a","correct":true},{"label":"b"}],"points":-5}`},
		{TypeWordCloud, `{"max_entries":11}`},
		{TypeWordCloud, `{"max_words":-1}`},
		{TypeOpenEnded, `{"max_entries":11}`},
		{TypeScales, `{}`},
		{TypeScales, `{"statements":[{"label":"x"}],"min":5,"max":5}`},
		{TypeScales, `{"statements":[{"label":"x"}],"min":-11,"max":1}`},
		{TypeScales, `{"statements":[{"label":"x"}],"min":1,"max":101}`},
		{TypeScales, `{"statements":[{"label":"x"}],"min":0,"max":21}`},
		{TypeScales, `{"statements":[{"label":"x"}],"min_label":"` + strings.Repeat("x", 61) + `"}`},
		{TypeRanking, `{"items":[{"label":"x"}]}`},
		{TypeForm, `{}`},
		{TypeForm, `{"fields":[{"id":"a b","label":"x"}]}`},
		{TypeForm, `{"fields":[{"id":"a","label":"x"},{"id":"a","label":"y"}]}`},
		{TypeForm, `{"fields":[{"label":"x","kind":"file"}]}`},
		{TypeForm, `{"fields":[{"label":"` + strings.Repeat("x", 201) + `"}]}`},
		{TypeForm, `{"fields":[{"label":"x","kind":"select"}]}`},
		{TypeForm, `{"fields":[{"label":"x","kind":"radio","options":["` + strings.Repeat("x", 201) + `"]}]}`},
		{TypeForm, `{"fields":[{"label":"x","kind":"select","options":[` + strings.TrimSuffix(strings.Repeat(`"o",`, 51), ",") + `]}]}`},
		{TypeForm, `{"fields":[` + strings.TrimSuffix(strings.Repeat(`{"label":"x"},`, 31), ",") + `]}`},
	}
	for _, c := range cases {
		if _, err := Parse(c.typ, json.RawMessage(c.raw)); err == nil {
			t.Errorf("Parse(%s, %.80s) accepted", c.typ, c.raw)
		}
	}
	if _, err := Normalize("nope", nil); err == nil {
		t.Error("Normalize accepted unknown type")
	}
}

func TestParse_Boundary(t *testing.T) {
	ok := []struct{ typ, raw string }{
		{TypeContent, `{"title":"` + strings.Repeat("å", 300) + `"}`},
		{TypeContent, `{"time_limit":3600,"video":"https://youtu.be/x"}`},
		{TypeContent, `{"bullets":[` + strings.TrimSuffix(strings.Repeat(`"b",`, 20), ",") + `]}`},
		{TypeMultipleChoice, `{"options":[` + strings.TrimSuffix(strings.Repeat(`{"label":"a"},`, 30), ",") + `]}`},
		{TypeMultipleChoice, `{"options":[{"label":"a","id":"` + strings.Repeat("z", 32) + `"}]}`},
		{TypeScales, `{"statements":[{"label":"x"}],"min":-10,"max":10}`},
		{TypeScales, `{"statements":[{"label":"x"}],"min":0,"max":20}`},
		{TypeQuiz, `{"options":[{"label":"a","correct":true},{"label":"b"}],"points":100000}`},
		{TypeForm, `{"fields":[{"label":"x","kind":"checkbox"}]}`},
		{TypeWordCloud, `{"max_entries":10,"max_words":10}`},
	}
	for _, c := range ok {
		if _, err := Parse(c.typ, json.RawMessage(c.raw)); err != nil {
			t.Errorf("Parse(%s, %.60s): %v", c.typ, c.raw, err)
		}
	}
	if _, err := Parse(TypeMultipleChoice, json.RawMessage(`{"options":[{"label":"a","id":"`+strings.Repeat("z", 33)+`"}]}`)); err == nil {
		t.Error("33-char id accepted")
	}
}

func TestParse_Encoding(t *testing.T) {
	for _, s := range []string{"Räksmörgås ÆØÅ æøå", "😀🎉", "مرحبا بالعالم", "a\u200db", "Zero\u200bwidth"} {
		raw, _ := json.Marshal(Config{Title: s})
		c, err := Parse(TypeContent, raw)
		if err != nil || c.Title != s {
			t.Errorf("title %q: %v %+v", s, err, c)
		}
	}
	raw, _ := json.Marshal(Config{Title: "nul\x00byte"})
	if _, err := Parse(TypeContent, raw); err == nil {
		t.Error("NUL in title accepted")
	}
}

func TestNormalize_DropsUnknownData_Determinism(t *testing.T) {
	raw := json.RawMessage(`{"title":"  Q  ","options":[{"label":"b"},{"label":"a"}]}`)
	a, err := Normalize(TypeMultipleChoice, raw)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		b, _ := Normalize(TypeMultipleChoice, raw)
		if string(a) != string(b) {
			t.Fatal("not deterministic")
		}
	}
	// idempotent
	b, err := Normalize(TypeMultipleChoice, a)
	if err != nil || string(a) != string(b) {
		t.Fatalf("not idempotent: %s vs %s", a, b)
	}
}

func TestPublicConfig_Security(t *testing.T) {
	c := mustParse(t, TypeQuiz, `{"notes":"secret","options":[{"label":"a","correct":true},{"label":"b"}]}`)
	p := PublicConfig(TypeQuiz, c, false)
	if p.Notes != "" {
		t.Error("notes leaked")
	}
	for _, o := range p.Options {
		if o.Correct {
			t.Error("correct answer leaked before reveal")
		}
	}
	if !c.Options[0].Correct {
		t.Error("PublicConfig mutated original")
	}
	r := PublicConfig(TypeQuiz, c, true)
	if !r.Options[0].Correct || r.Notes != "" {
		t.Error("reveal should show answers but never notes")
	}
	m := PublicConfig(TypeContent, &Config{Notes: "n", Title: "t"}, false)
	if m.Notes != "" || m.Title != "t" {
		t.Error("content public config")
	}
}
