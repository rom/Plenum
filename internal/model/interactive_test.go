package model

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func fp(v float64) *float64 { return &v }
func bp(v bool) *bool       { return &v }

func formSlide() Slide {
	return Slide{Type: Form, Title: "Sign up", Fields: []FormField{
		{ID: "name", Label: "Name", Kind: ShortText, Required: true},
		{ID: "bio", Label: "About you", Kind: LongText},
		{ID: "age", Label: "Age", Kind: NumberField, Min: fp(0), Max: fp(120)},
		{ID: "mail", Label: "E-mail", Kind: Email},
		{ID: "team", Label: "Team", Kind: SingleChoice, Options: opts("Red", "Blue")},
		{ID: "langs", Label: "Languages", Kind: MultiChoice, Options: opts("Go", "TS", "SQL")},
		{ID: "ok", Label: "I agree", Kind: Checkbox, Required: true},
		{ID: "news", Label: "Newsletter", Kind: Checkbox},
		{ID: "day", Label: "Arrival", Kind: Date},
		{ID: "stars", Label: "Rating", Kind: Rating},
	}}
}

func mustNorm(t *testing.T, s *Slide) {
	t.Helper()
	if err := NormalizeSlide(s, 0); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizeInteractive_Defaults(t *testing.T) {
	pts := Slide{Type: Points, Title: "p", Options: opts("a", "b")}
	num := Slide{Type: Number, Title: "n"}
	mx := Slide{Type: Matrix, Title: "m", Options: opts("a"), Quadrants: []string{" ", "", "", ""}}
	pin := Slide{Type: Pin, Title: "p", Options: opts("x")}
	fm := formSlide()
	for _, s := range []*Slide{&pts, &num, &mx, &pin, &fm} {
		mustNorm(t, s)
	}
	if pts.Budget != 100 {
		t.Errorf("budget %d", pts.Budget)
	}
	if num.MinValue != 0 || num.MaxValue != 100 || num.Step != 1 || num.CorrectValue != nil {
		t.Errorf("number defaults %+v", num)
	}
	if mx.Quadrants != nil {
		t.Errorf("blank quadrants kept: %q", mx.Quadrants)
	}
	if pin.MaxPins != 1 || pin.Options != nil {
		t.Errorf("pin defaults %+v", pin)
	}
	if fm.Fields[0].MaxLength != 200 || fm.Fields[1].MaxLength != 1000 || fm.Fields[2].MaxLength != 0 {
		t.Errorf("field lengths %+v", fm.Fields[:3])
	}
}

func TestNormalizeInteractive_ClearsIrrelevantFields(t *testing.T) {
	s := Slide{Type: MultipleChoice, Title: "q", Options: opts("a"), Fields: formSlide().Fields, Budget: 50,
		MinValue: 1, MaxValue: 9, Step: 2, CorrectValue: fp(3), Unit: "kg", XLabel: "x", YLabel: "y",
		Quadrants: []string{"a", "b", "c", "d"}, MaxPins: 3}
	mustNorm(t, &s)
	if s.Fields != nil || s.Budget != 0 || s.MaxValue != 0 || s.Step != 0 || s.CorrectValue != nil || s.Unit != "" ||
		s.XLabel != "" || s.Quadrants != nil || s.MaxPins != 0 {
		t.Fatalf("not cleared: %+v", s)
	}
	// Form fields carry their own options; slide options are dropped.
	f := formSlide()
	f.Options = opts("stray")
	f.Fields[0].Options = opts("x", "y")
	f.Fields[0].Min = fp(1)
	mustNorm(t, &f)
	if f.Options != nil || f.Fields[0].Options != nil || f.Fields[0].Min != nil {
		t.Fatalf("form not cleaned: %+v", f.Fields[0])
	}
}

func TestNormalizeInteractive_BoundaryValue(t *testing.T) {
	for in, want := range map[int]int{1: 10, 10: 10, 1000: 1000, 1001: 1000, 0: 100} {
		s := Slide{Type: Points, Title: "p", Options: opts("a", "b"), Budget: in}
		mustNorm(t, &s)
		if s.Budget != want {
			t.Errorf("budget %d -> %d want %d", in, s.Budget, want)
		}
	}
	for in, want := range map[int]int{-1: 1, 1: 1, 10: 10, 11: 10} {
		s := Slide{Type: Pin, Title: "p", MaxPins: in}
		mustNorm(t, &s)
		if s.MaxPins != want {
			t.Errorf("pins %d -> %d", in, s.MaxPins)
		}
	}
	// 30 fields accepted, 31 rejected.
	f := Slide{Type: Form, Title: "f"}
	for i := 0; i < MaxFormFields; i++ {
		f.Fields = append(f.Fields, FormField{Label: "L", Kind: ShortText})
	}
	mustNorm(t, &f)
	f.Fields = append(f.Fields, FormField{Label: "L", Kind: ShortText})
	if err := NormalizeSlide(&f, 0); err == nil {
		t.Fatal("31 fields accepted")
	}
	// Points needs 2..20 options.
	if err := NormalizeSlide(&Slide{Type: Points, Title: "p", Options: opts("a")}, 0); err == nil {
		t.Error("1 points option accepted")
	}
	many := make([]string, MaxPointsItems+1)
	for i := range many {
		many[i] = "x"
	}
	if err := NormalizeSlide(&Slide{Type: Points, Title: "p", Options: opts(many...)}, 0); err == nil {
		t.Error("21 points options accepted")
	}
	if err := NormalizeSlide(&Slide{Type: Points, Title: "p", Options: opts(many[:MaxPointsItems]...)}, 0); err != nil {
		t.Error(err)
	}
	// Number: step equal to the range is fine, larger is not; steps cap.
	ok := Slide{Type: Number, Title: "n", MinValue: 0, MaxValue: 10, Step: 10, CorrectValue: fp(10)}
	mustNorm(t, &ok)
	for _, bad := range []Slide{
		{Type: Number, Title: "n", MinValue: 0, MaxValue: 10, Step: 10.5},
		{Type: Number, Title: "n", MinValue: 0, MaxValue: 1e9, Step: 1},
		{Type: Number, Title: "n", MinValue: 0, MaxValue: 10, CorrectValue: fp(10.01)},
		{Type: Number, Title: "n", MinValue: 0, MaxValue: 2e12},
	} {
		if err := NormalizeSlide(&bad, 0); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	// Field text lengths clamp.
	g := Slide{Type: Form, Title: "f", Fields: []FormField{{Label: "a", Kind: ShortText, MaxLength: 9999}, {Label: "b", Kind: LongText, MaxLength: 9999}}}
	mustNorm(t, &g)
	if g.Fields[0].MaxLength != 500 || g.Fields[1].MaxLength != 2000 {
		t.Errorf("clamp %+v", g.Fields)
	}
}

func TestNormalizeInteractive_Negative(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	cases := map[string]Slide{
		"number min>=max":    {Type: Number, Title: "n", MinValue: 5, MaxValue: 5},
		"number NaN":         {Type: Number, Title: "n", MinValue: nan, MaxValue: 1},
		"number Inf":         {Type: Number, Title: "n", MaxValue: inf},
		"number neg step":    {Type: Number, Title: "n", MaxValue: 10, Step: -1},
		"number NaN step":    {Type: Number, Title: "n", MaxValue: 10, Step: nan},
		"number NaN correct": {Type: Number, Title: "n", MaxValue: 10, CorrectValue: fp(nan)},
		"matrix no items":    {Type: Matrix, Title: "m"},
		"matrix 3 quadrants": {Type: Matrix, Title: "m", Options: opts("a"), Quadrants: []string{"a", "b", "c"}},
		"form no fields":     {Type: Form, Title: "f"},
		"form bad kind":      {Type: Form, Title: "f", Fields: []FormField{{Label: "a", Kind: "file"}}},
		"form no label":      {Type: Form, Title: "f", Fields: []FormField{{Label: " ", Kind: ShortText}}},
		"form bad id":        {Type: Form, Title: "f", Fields: []FormField{{ID: "a b", Label: "a", Kind: ShortText}}},
		"form dup id":        {Type: Form, Title: "f", Fields: []FormField{{ID: "a", Label: "a", Kind: ShortText}, {ID: "a", Label: "b", Kind: Email}}},
		"form choice 1 opt":  {Type: Form, Title: "f", Fields: []FormField{{Label: "a", Kind: SingleChoice, Options: opts("x")}}},
		"form min>max":       {Type: Form, Title: "f", Fields: []FormField{{Label: "a", Kind: NumberField, Min: fp(5), Max: fp(1)}}},
		"form min Inf":       {Type: Form, Title: "f", Fields: []FormField{{Label: "a", Kind: NumberField, Min: fp(inf)}}},
		"form max NaN":       {Type: Form, Title: "f", Fields: []FormField{{Label: "a", Kind: NumberField, Max: fp(nan)}}},
		"pin no title":       {Type: Pin},
		"pin bad image":      {Type: Pin, Title: "p", Image: "javascript:alert(1)"},
	}
	for name, s := range cases {
		err := NormalizeSlide(&s, 3)
		if err == nil || !IsValidation(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestFieldValue_JSON(t *testing.T) {
	in := `{"a":"text","b":4.5,"c":true,"d":["x","y"],"e":null,"f":[]}`
	var m map[string]FieldValue
	if err := json.Unmarshal([]byte(in), &m); err != nil {
		t.Fatal(err)
	}
	if m["a"].Text != "text" || *m["b"].Number != 4.5 || !*m["c"].Bool || len(m["d"].Choices) != 2 || !m["e"].empty() || !m["f"].empty() || m["f"].Choices == nil {
		t.Fatalf("%+v", m)
	}
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != `{"a":"text","b":4.5,"c":true,"d":["x","y"],"e":"","f":[]}` {
		t.Fatalf("round trip %s", out)
	}
}

func TestFieldValue_Malformed(t *testing.T) {
	for _, in := range []string{`{"a":{"x":1}}`, `{"a":[1,2]}`, `{"a":tru}`, `{"a":1e999}`, `{"a":-}`} {
		var m map[string]FieldValue
		if err := json.Unmarshal([]byte(in), &m); err == nil {
			t.Errorf("%s accepted", in)
		}
	}
	var v FieldValue
	if err := v.UnmarshalJSON([]byte("  ")); err == nil {
		t.Error("empty accepted")
	}
	if err := v.UnmarshalJSON([]byte("nul")); err == nil {
		t.Error("bad null accepted")
	}
}

func TestNormalizeAnswer_PointsLogic(t *testing.T) {
	s := Slide{Type: Points, Title: "p", Options: opts("a", "b", "c"), Budget: 100}
	mustNorm(t, &s)
	a, err := NormalizeAnswer(&s, Answer{Points: map[string]int{"o0": 60, "o1": 40, "o2": 0}, Text: "ignored"})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Points) != 2 || a.Points["o0"] != 60 || a.Text != "" {
		t.Fatalf("%+v", a)
	}
	// Spending less than the budget is allowed.
	if _, err := NormalizeAnswer(&s, Answer{Points: map[string]int{"o2": 1}}); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizeAnswer_PointsBoundary(t *testing.T) {
	s := Slide{Type: Points, Title: "p", Options: opts("a", "b"), Budget: 100}
	mustNorm(t, &s)
	good := []map[string]int{{"o0": 100}, {"o0": 99, "o1": 1}, {"o0": 1}}
	bad := []map[string]int{nil, {}, {"o0": 0}, {"o0": 101}, {"o0": 60, "o1": 41}, {"o0": -1, "o1": 2}, {"x": 1}}
	for _, p := range good {
		if _, err := NormalizeAnswer(&s, Answer{Points: p}); err != nil {
			t.Errorf("%v rejected: %v", p, err)
		}
	}
	for _, p := range bad {
		if _, err := NormalizeAnswer(&s, Answer{Points: p}); err == nil {
			t.Errorf("%v accepted", p)
		}
	}
}

func TestNormalizeAnswer_NumberBoundary(t *testing.T) {
	s := Slide{Type: Number, Title: "n", MinValue: -10, MaxValue: 10, Step: 0.1}
	mustNorm(t, &s)
	for in, want := range map[float64]float64{-10: -10, 10: 10, 0.3: 0.3, 0.30000000001: 0.3, 9.9: 9.9} {
		a, err := NormalizeAnswer(&s, Answer{Number: fp(in)})
		if err != nil || *a.Number != want {
			t.Errorf("%v -> %v (%v)", in, a.Number, err)
		}
	}
	for _, in := range []float64{-10.1, 10.1, 0.35, math.NaN(), math.Inf(-1)} {
		if _, err := NormalizeAnswer(&s, Answer{Number: fp(in)}); err == nil {
			t.Errorf("%v accepted", in)
		}
	}
	if _, err := NormalizeAnswer(&s, Answer{Text: "5"}); err == nil {
		t.Error("missing number accepted")
	}
}

func TestNormalizeAnswer_MatrixAndPin(t *testing.T) {
	m := Slide{Type: Matrix, Title: "m", Options: opts("a", "b")}
	mustNorm(t, &m)
	a, err := NormalizeAnswer(&m, Answer{Positions: map[string]Point{"o0": {X: 0, Y: 10}, "o1": {X: 3.14159, Y: 7.77}}})
	if err != nil || a.Positions["o1"] != (Point{X: 3.1, Y: 7.8}) {
		t.Fatalf("%+v %v", a, err)
	}
	for _, bad := range []map[string]Point{nil, {"x": {}}, {"o0": {X: -0.1}}, {"o0": {Y: 10.01}}, {"o0": {X: math.NaN()}}, {"o0": {Y: math.Inf(1)}}} {
		if _, err := NormalizeAnswer(&m, Answer{Positions: bad}); err == nil {
			t.Errorf("matrix %v accepted", bad)
		}
	}
	p := Slide{Type: Pin, Title: "p", MaxPins: 2}
	mustNorm(t, &p)
	a, err = NormalizeAnswer(&p, Answer{Pins: []Point{{X: 0, Y: 1}, {X: 0.123456, Y: 0.5}}})
	if err != nil || a.Pins[1] != (Point{X: 0.1235, Y: 0.5}) {
		t.Fatalf("%+v %v", a, err)
	}
	for _, bad := range [][]Point{nil, {{X: 1.01}}, {{Y: -0.001}}, {{X: math.NaN()}}, {{}, {}, {}}} {
		if _, err := NormalizeAnswer(&p, Answer{Pins: bad}); err == nil {
			t.Errorf("pin %v accepted", bad)
		}
	}
}

func TestNormalizeAnswer_FormLogic(t *testing.T) {
	s := formSlide()
	mustNorm(t, &s)
	a, err := NormalizeAnswer(&s, Answer{Fields: map[string]FieldValue{
		"name":  {Text: "  Åsa  Öberg "},
		"bio":   {Text: "line one\n\n\n\nline two"},
		"age":   {Number: fp(42)},
		"mail":  {Text: "asa@example.se"},
		"team":  {Text: "o1"},
		"langs": {Choices: []string{"o2", "o0"}},
		"ok":    {Bool: bp(true)},
		"news":  {Bool: bp(false)},
		"day":   {Text: "2026-12-24"},
		"stars": {Number: fp(5)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	f := a.Fields
	if f["name"].Text != "Åsa Öberg" || f["team"].Choices[0] != "o1" || len(f["langs"].Choices) != 2 || *f["news"].Bool || *f["stars"].Number != 5 {
		t.Fatalf("%+v", f)
	}
	if strings.Count(f["bio"].Text, "\n") > 2 {
		t.Errorf("newlines not collapsed: %q", f["bio"].Text)
	}
	// Optional blanks are dropped; only required fields are needed.
	a, err = NormalizeAnswer(&s, Answer{Fields: map[string]FieldValue{"name": {Text: "Bo"}, "ok": {Bool: bp(true)}, "bio": {Text: "   "}, "langs": {Choices: []string{}}}})
	if err != nil || len(a.Fields) != 2 {
		t.Fatalf("%+v %v", a, err)
	}
}

func TestNormalizeAnswer_FormNegative(t *testing.T) {
	s := formSlide()
	mustNorm(t, &s)
	base := func() map[string]FieldValue {
		return map[string]FieldValue{"name": {Text: "Bo"}, "ok": {Bool: bp(true)}}
	}
	cases := map[string]func(m map[string]FieldValue){
		"missing required": func(m map[string]FieldValue) { delete(m, "name") },
		"blank required":   func(m map[string]FieldValue) { m["name"] = FieldValue{Text: "​ "} },
		"unchecked":        func(m map[string]FieldValue) { m["ok"] = FieldValue{Bool: bp(false)} },
		"unknown field":    func(m map[string]FieldValue) { m["zzz"] = FieldValue{Text: "x"} },
		"number as text":   func(m map[string]FieldValue) { m["age"] = FieldValue{Text: "42"} },
		"text as number":   func(m map[string]FieldValue) { m["name"] = FieldValue{Number: fp(1)} },
		"bool as text":     func(m map[string]FieldValue) { m["ok"] = FieldValue{Text: "yes"} },
		"age too high":     func(m map[string]FieldValue) { m["age"] = FieldValue{Number: fp(121)} },
		"age NaN":          func(m map[string]FieldValue) { m["age"] = FieldValue{Number: fp(math.NaN())} },
		"bad email":        func(m map[string]FieldValue) { m["mail"] = FieldValue{Text: "not an email"} },
		"long email": func(m map[string]FieldValue) {
			m["mail"] = FieldValue{Text: strings.Repeat("a", 60) + "@" + strings.Repeat("b", 200) + ".se"}
		},
		"bad date":       func(m map[string]FieldValue) { m["day"] = FieldValue{Text: "2026-02-30"} },
		"rating 0":       func(m map[string]FieldValue) { m["stars"] = FieldValue{Number: fp(0)} },
		"rating 2.5":     func(m map[string]FieldValue) { m["stars"] = FieldValue{Number: fp(2.5)} },
		"rating 6":       func(m map[string]FieldValue) { m["stars"] = FieldValue{Number: fp(6)} },
		"single two":     func(m map[string]FieldValue) { m["team"] = FieldValue{Choices: []string{"o0", "o1"}} },
		"single unknown": func(m map[string]FieldValue) { m["team"] = FieldValue{Text: "o9"} },
		"single mixed":   func(m map[string]FieldValue) { m["team"] = FieldValue{Text: "o0", Choices: []string{"o1"}} },
		"multi dup":      func(m map[string]FieldValue) { m["langs"] = FieldValue{Choices: []string{"o0", "o0"}} },
		"choice as bool": func(m map[string]FieldValue) { m["langs"] = FieldValue{Bool: bp(true)} },
		"rating as text": func(m map[string]FieldValue) { m["stars"] = FieldValue{Number: fp(3), Text: "3"} },
		"checkbox mixed": func(m map[string]FieldValue) { m["news"] = FieldValue{Bool: bp(true), Number: fp(1)} },
		"too long":       func(m map[string]FieldValue) { m["name"] = FieldValue{Text: strings.Repeat("x", 200*4+65)} },
	}
	for name, mut := range cases {
		m := base()
		mut(m)
		if _, err := NormalizeAnswer(&s, Answer{Fields: m}); err == nil || !IsValidation(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := NormalizeAnswer(&s, Answer{}); err == nil {
		t.Error("empty form accepted")
	}
	opt := Slide{Type: Form, Title: "f", Fields: []FormField{{ID: "a", Label: "A", Kind: ShortText}}}
	mustNorm(t, &opt)
	if _, err := NormalizeAnswer(&opt, Answer{Fields: map[string]FieldValue{"a": {Text: " "}}}); err == nil {
		t.Error("all-blank form accepted")
	}
}

func TestNormalizeAnswer_FormTruncation(t *testing.T) {
	s := Slide{Type: Form, Title: "f", Fields: []FormField{{ID: "a", Label: "A", Kind: ShortText, MaxLength: 5}}}
	mustNorm(t, &s)
	a, err := NormalizeAnswer(&s, Answer{Fields: map[string]FieldValue{"a": {Text: "åäöæøüé"}}})
	if err != nil || a.Fields["a"].Text != "åäöæø" {
		t.Fatalf("%q %v", a.Fields["a"].Text, err)
	}
}

func TestNormalizeAnswer_InteractiveUnexpected(t *testing.T) {
	// Answer fields for another slide type are rejected or ignored.
	pts := Slide{Type: Points, Title: "p", Options: opts("a", "b")}
	num := Slide{Type: Number, Title: "n"}
	fm := formSlide()
	for _, s := range []*Slide{&pts, &num, &fm} {
		mustNorm(t, s)
		if _, err := NormalizeAnswer(s, Answer{Choices: []string{"o0"}, Scores: map[string]int{"o0": 1}}); err == nil {
			t.Errorf("%s accepted a choice answer", s.Type)
		}
	}
	// Decoding wrong JSON types fails before validation.
	var a Answer
	for _, in := range []string{`{"number":"5"}`, `{"points":{"a":"1"}}`, `{"pins":[{"x":"0"}]}`, `{"positions":{"a":[1,2]}}`, `{"points":{"a":1.5}}`} {
		if err := json.Unmarshal([]byte(in), &a); err == nil {
			t.Errorf("%s decoded", in)
		}
	}
}

func TestInteractive_YAMLRoundTrip(t *testing.T) {
	p := Presentation{Title: "All new", Slides: []Slide{
		formSlide(),
		{Type: Points, Title: "p", Options: opts("a", "b"), Budget: 50},
		{Type: Number, Title: "n", MinValue: -5, MaxValue: 5, Step: 0.5, CorrectValue: fp(0), Unit: "°C"},
		{Type: Matrix, Title: "m", Options: opts("a"), XLabel: "Effort", YLabel: "Impact", Quadrants: []string{"a", "b", "c", "d"}},
		{Type: Pin, Title: "p", MaxPins: 3, Image: "/media/abc"},
	}}
	if err := Normalize(&p); err != nil {
		t.Fatal(err)
	}
	b, err := yaml.Marshal(&p)
	if err != nil {
		t.Fatal(err)
	}
	var q Presentation
	dec := yaml.NewDecoder(strings.NewReader(string(b)))
	dec.KnownFields(true)
	if err := dec.Decode(&q); err != nil {
		t.Fatal(err)
	}
	if err := Normalize(&q); err != nil {
		t.Fatal(err)
	}
	j1, _ := json.Marshal(p.Slides)
	j2, _ := json.Marshal(q.Slides)
	if string(j1) != string(j2) {
		t.Fatalf("round trip differs:\n%s\n%s", j1, j2)
	}
	// A correct value of zero survives (pointer, not omitempty on value).
	if q.Slides[2].CorrectValue == nil || *q.Slides[2].CorrectValue != 0 {
		t.Fatal("zero correct value lost")
	}
}

// FuzzNormalizeInteractiveAnswer decodes arbitrary JSON answers for the
// newer slide types: never panics, and normalising twice is idempotent.
func FuzzNormalizeInteractiveAnswer(f *testing.F) {
	f.Add(`{"fields":{"name":"Bo","ok":true,"age":3,"langs":["o0"]}}`)
	f.Add(`{"points":{"o0":50,"o1":50}}`)
	f.Add(`{"number":12.5}`)
	f.Add(`{"positions":{"o0":{"x":1,"y":9}}}`)
	f.Add(`{"pins":[{"x":0.5,"y":0.5}]}`)
	slides := []Slide{formSlide(), {Type: Points, Title: "p", Options: opts("a", "b")},
		{Type: Number, Title: "n", MinValue: -1, MaxValue: 100, Step: 0.5},
		{Type: Matrix, Title: "m", Options: opts("a", "b")}, {Type: Pin, Title: "p", MaxPins: 3}}
	for i := range slides {
		if err := NormalizeSlide(&slides[i], i); err != nil {
			f.Fatal(err)
		}
	}
	f.Fuzz(func(t *testing.T, raw string) {
		var a Answer
		if json.Unmarshal([]byte(raw), &a) != nil {
			return
		}
		for i := range slides {
			out, err := NormalizeAnswer(&slides[i], a)
			if err != nil {
				continue
			}
			again, err := NormalizeAnswer(&slides[i], out)
			if err != nil {
				t.Fatalf("%s: normalised answer rejected: %v", slides[i].Type, err)
			}
			b1, _ := json.Marshal(out)
			b2, _ := json.Marshal(again)
			if string(b1) != string(b2) {
				t.Fatalf("%s: not idempotent: %s vs %s", slides[i].Type, b1, b2)
			}
		}
	})
}
