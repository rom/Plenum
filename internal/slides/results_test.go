package slides

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestCleanText_Whitespace(t *testing.T) {
	cases := map[string]string{
		"  hello   world  ":          "hello world",
		"\t\ta\t\tb\t":               "a b",
		"a\n\n\nb":                   "a b",
		"a\r\nb":                     "a b",
		"\u00a0x\u00a0\u00a0y\u3000": "x y",
		"":                           "",
		"   ":                        "",
		"\n\t \r":                    "",
	}
	for in, want := range cases {
		if got := CleanText(in, 100); got != want {
			t.Errorf("CleanText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCleanText_Encoding(t *testing.T) {
	cases := map[string]string{
		"Räksmörgås ÆØÅ æøå":     "Räksmörgås ÆØÅ æøå",
		"emoji 😀🎉":               "emoji 😀🎉",
		"bad\xff\xfeutf8":        "badutf8",
		"nul\x00byte":            "nulbyte",
		"zero\u200bwidth":        "zerowidth",
		"rtl\u202eoverride":      "rtloverride",
		"bom\ufeffx":             "bomx",
		"family 👨\u200d👩\u200d👧": "family 👨\u200d👩\u200d👧", // ZWJ preserved inside emoji sequences
		"bell\a":                 "bell",
		"مرحبا":                  "مرحبا",
	}
	for in, want := range cases {
		if got := CleanText(in, 100); got != want {
			t.Errorf("CleanText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCleanText_Truncation(t *testing.T) {
	if got := CleanText("åäöåäö", 3); got != "åäö" {
		t.Errorf("rune truncation: %q", got)
	}
	if got := CleanText("ab cd", 3); got != "ab" {
		t.Errorf("trailing space after truncation: %q", got)
	}
	if got := CleanText("abc", 0); got != "" {
		t.Errorf("max 0: %q", got)
	}
	if got := CleanText(strings.Repeat("😀", 1000), 10); len([]rune(got)) != 10 {
		t.Errorf("emoji truncation: %d runes", len([]rune(got)))
	}
}

func cfg(t *testing.T, typ, raw string) *Config { t.Helper(); return mustParse(t, typ, raw) }

func TestValidatePayload_Logical(t *testing.T) {
	f := NewFilter(true, nil)
	mc := cfg(t, TypeMultipleChoice, `{"options":[{"id":"a","label":"A"},{"id":"b","label":"B"},{"id":"c","label":"C"}],"multiple":true,"max_choices":2}`)
	p, err := ValidatePayload(TypeMultipleChoice, mc, json.RawMessage(`{"choices":["a","c"]}`), 280, f)
	if err != nil || !reflect.DeepEqual(p.Choices, []string{"a", "c"}) {
		t.Fatalf("mc: %v %+v", err, p)
	}
	mcAll := cfg(t, TypeMultipleChoice, `{"options":[{"id":"a","label":"A"},{"id":"b","label":"B"}],"multiple":true}`)
	mcAll.MaxChoices = 0
	if _, err := ValidatePayload(TypeMultipleChoice, mcAll, json.RawMessage(`{"choices":["a","b"]}`), 280, f); err != nil {
		t.Errorf("max_choices=0 means all: %v", err)
	}
	quiz := cfg(t, TypeQuiz, `{"options":[{"id":"a","label":"A","correct":true},{"id":"b","label":"B","correct":true},{"id":"c","label":"C"}]}`)
	if _, err := ValidatePayload(TypeQuiz, quiz, json.RawMessage(`{"choices":["a","b"]}`), 280, f); err != nil {
		t.Errorf("multi-correct quiz: %v", err)
	}
	wc := cfg(t, TypeWordCloud, `{"max_entries":2,"max_words":2}`)
	p, err = ValidatePayload(TypeWordCloud, wc, json.RawMessage(`{"words":["  shit happens ","   "]}`), 280, f)
	if err != nil || !reflect.DeepEqual(p.Words, []string{"s*** happens"}) {
		t.Errorf("wc: %v %+v", err, p)
	}
	oe := cfg(t, TypeOpenEnded, `{}`)
	p, err = ValidatePayload(TypeOpenEnded, oe, json.RawMessage(`{"text":"  hello\n\nfuck  world "}`), 280, f)
	if err != nil || p.Text != "hello f*** world" {
		t.Errorf("oe: %v %+v", err, p)
	}
	sc := cfg(t, TypeScales, `{"statements":[{"id":"x","label":"X"},{"id":"y","label":"Y"}],"min":1,"max":5}`)
	p, err = ValidatePayload(TypeScales, sc, json.RawMessage(`{"ratings":{"x":1,"y":5}}`), 280, f)
	if err != nil || p.Ratings["y"] != 5 {
		t.Errorf("scales: %v %+v", err, p)
	}
	rk := cfg(t, TypeRanking, `{"items":[{"id":"a","label":"A"},{"id":"b","label":"B"}]}`)
	p, err = ValidatePayload(TypeRanking, rk, json.RawMessage(`{"order":["b","a"]}`), 280, f)
	if err != nil || !reflect.DeepEqual(p.Order, []string{"b", "a"}) {
		t.Errorf("ranking: %v %+v", err, p)
	}
	fm := cfg(t, TypeForm, `{"fields":[
		{"id":"name","label":"Name","required":true},
		{"id":"n","label":"N","kind":"number"},
		{"id":"e","label":"E","kind":"email"},
		{"id":"s","label":"S","kind":"select","options":["x","y"]},
		{"id":"c","label":"C","kind":"checkbox","options":["p","q"]},
		{"id":"yn","label":"YN","kind":"checkbox"},
		{"id":"opt","label":"Opt"}]}`)
	p, err = ValidatePayload(TypeForm, fm, json.RawMessage(`{"fields":{"name":"Åsa shit","n":"3.5","e":"a@b.se","s":"y","c":"p|q","yn":"true"}}`), 280, f)
	if err != nil {
		t.Fatalf("form: %v", err)
	}
	if p.Fields["name"] != "Åsa s***" || p.Fields["c"] != "p|q" {
		t.Errorf("form fields: %+v", p.Fields)
	}
	if _, ok := p.Fields["opt"]; ok {
		t.Error("empty optional field stored")
	}
	// No filter: text passes through unmasked.
	p, _ = ValidatePayload(TypeOpenEnded, oe, json.RawMessage(`{"text":"shit"}`), 280, nil)
	if p.Text != "shit" {
		t.Errorf("nil filter masked: %q", p.Text)
	}
}

func TestValidatePayload_Negative(t *testing.T) {
	mc := cfg(t, TypeMultipleChoice, `{"options":[{"id":"a","label":"A"},{"id":"b","label":"B"}]}`)
	quiz := cfg(t, TypeQuiz, `{"options":[{"id":"a","label":"A","correct":true},{"id":"b","label":"B"}]}`)
	wc := cfg(t, TypeWordCloud, `{"max_entries":2,"max_words":1}`)
	oe := cfg(t, TypeOpenEnded, `{}`)
	sc := cfg(t, TypeScales, `{"statements":[{"id":"x","label":"X"}],"min":1,"max":5}`)
	rk := cfg(t, TypeRanking, `{"items":[{"id":"a","label":"A"},{"id":"b","label":"B"}]}`)
	fm := cfg(t, TypeForm, `{"fields":[
		{"id":"name","label":"Name","required":true},
		{"id":"n","label":"N","kind":"number"},
		{"id":"e","label":"E","kind":"email"},
		{"id":"s","label":"S","kind":"radio","options":["x","y"]},
		{"id":"c","label":"C","kind":"checkbox","options":["p","q"]},
		{"id":"yn","label":"YN","kind":"checkbox"}]}`)
	cases := []struct {
		name, typ string
		c         *Config
		raw       string
	}{
		{"malformed", TypeMultipleChoice, mc, `{"choices":`},
		{"unknown field", TypeMultipleChoice, mc, `{"choices":["a"],"admin":true}`},
		{"wrong type", TypeMultipleChoice, mc, `{"choices":"a"}`},
		{"not object", TypeMultipleChoice, mc, `[1,2]`},
		{"empty raw", TypeMultipleChoice, mc, ``},
		{"no choice", TypeMultipleChoice, mc, `{"choices":[]}`},
		{"too many", TypeMultipleChoice, mc, `{"choices":["a","b"]}`},
		{"unknown option", TypeMultipleChoice, mc, `{"choices":["z"]}`},
		{"quiz too many", TypeQuiz, quiz, `{"choices":["a","b"]}`},
		{"dup option", TypeMultipleChoice, &Config{Options: mc.Options, Multiple: true, MaxChoices: 2}, `{"choices":["a","a"]}`},
		{"wc none", TypeWordCloud, wc, `{"words":[]}`},
		{"wc too many", TypeWordCloud, wc, `{"words":["a","b","c"]}`},
		{"wc too many words", TypeWordCloud, wc, `{"words":["two words"]}`},
		{"wc all blank", TypeWordCloud, wc, `{"words":["  ","\u200b"]}`},
		{"oe empty", TypeOpenEnded, oe, `{"text":"   \n\t"}`},
		{"oe only control", TypeOpenEnded, oe, `{"text":"\u0000\u0007"}`},
		{"scale none", TypeScales, sc, `{"ratings":{}}`},
		{"scale too many", TypeScales, sc, `{"ratings":{"x":1,"y":2}}`},
		{"scale unknown", TypeScales, sc, `{"ratings":{"y":2}}`},
		{"scale low", TypeScales, sc, `{"ratings":{"x":0}}`},
		{"scale high", TypeScales, sc, `{"ratings":{"x":6}}`},
		{"scale float", TypeScales, sc, `{"ratings":{"x":2.5}}`},
		{"rank empty", TypeRanking, rk, `{"order":[]}`},
		{"rank too many", TypeRanking, rk, `{"order":["a","b","a"]}`},
		{"rank dup", TypeRanking, rk, `{"order":["a","a"]}`},
		{"rank unknown", TypeRanking, rk, `{"order":["a","z"]}`},
		{"form required", TypeForm, fm, `{"fields":{}}`},
		{"form number", TypeForm, fm, `{"fields":{"name":"x","n":"twelve"}}`},
		{"form email", TypeForm, fm, `{"fields":{"name":"x","e":"not-an-email"}}`},
		{"form email display name", TypeForm, fm, `{"fields":{"name":"x","e":"Eve <eve@x.se>"}}`},
		{"form radio", TypeForm, fm, `{"fields":{"name":"x","s":"z"}}`},
		{"form checkbox opts", TypeForm, fm, `{"fields":{"name":"x","c":"p|z"}}`},
		{"form checkbox bool", TypeForm, fm, `{"fields":{"name":"x","yn":"maybe"}}`},
		{"form unknown field", TypeForm, fm, `{"fields":{"name":"x","evil":"1"}}`},
		{"content", TypeContent, &Config{}, `{}`},
		{"qa", TypeQA, &Config{}, `{}`},
		{"leaderboard", TypeLeaderboard, &Config{}, `{}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ValidatePayload(c.typ, c.c, json.RawMessage(c.raw), 280, nil)
			if !errors.Is(err, ErrInvalidPayload) {
				t.Fatalf("got %v, want ErrInvalidPayload", err)
			}
		})
	}
}

func TestValidatePayload_Boundary_Truncation(t *testing.T) {
	oe := cfg(t, TypeOpenEnded, `{}`)
	long := strings.Repeat("ö", 500)
	raw, _ := json.Marshal(Payload{Text: long})
	p, err := ValidatePayload(TypeOpenEnded, oe, raw, 280, nil)
	if err != nil || len([]rune(p.Text)) != 280 {
		t.Fatalf("truncation: %v %d", err, len([]rune(p.Text)))
	}
	wc := cfg(t, TypeWordCloud, `{"max_entries":1,"max_words":1}`)
	raw, _ = json.Marshal(Payload{Words: []string{strings.Repeat("x", 100)}})
	p, err = ValidatePayload(TypeWordCloud, wc, raw, 280, nil)
	if err != nil || len(p.Words[0]) != 40 {
		t.Fatalf("word truncation: %v %+v", err, p)
	}
	sc := cfg(t, TypeScales, `{"statements":[{"id":"x","label":"X"}],"min":-10,"max":10}`)
	for _, v := range []int{-10, 10} {
		raw, _ = json.Marshal(Payload{Ratings: map[string]int{"x": v}})
		if _, err := ValidatePayload(TypeScales, sc, raw, 280, nil); err != nil {
			t.Errorf("rating %d: %v", v, err)
		}
	}
}

func TestValidatePayload_Encoding(t *testing.T) {
	oe := cfg(t, TypeOpenEnded, `{}`)
	in := []string{"Hej på dig, åäö ÆØÅ", "🎉 party", "שלום", "a\u200bb", "x\x00y"}
	want := []string{"Hej på dig, åäö ÆØÅ", "🎉 party", "שלום", "ab", "xy"}
	for i, s := range in {
		raw, _ := json.Marshal(Payload{Text: s})
		p, err := ValidatePayload(TypeOpenEnded, oe, raw, 280, nil)
		if err != nil || p.Text != want[i] {
			t.Errorf("%q -> %v %+v", s, err, p)
		}
	}
	// Invalid UTF-8 bytes are replaced by U+FFFD by encoding/json, then dropped.
	p, err := ValidatePayload(TypeOpenEnded, oe, []byte("{\"text\":\"ok\xff\"}"), 280, nil)
	if err != nil || p.Text != "ok" {
		t.Errorf("invalid utf8: %v %+v", err, p)
	}
}

func TestScoreQuiz_Logical_Boundary(t *testing.T) {
	c := &Config{Points: 1000, TimeLimit: 30, SpeedBonus: true, Options: []Option{{ID: "a", Correct: true}, {ID: "b"}}}
	for _, tc := range []struct {
		choices []string
		ms      int64
		ok      bool
		pts     int
	}{
		{[]string{"a"}, 0, true, 1000},
		{[]string{"a"}, 15000, true, 750},
		{[]string{"a"}, 30000, true, 500},
		{[]string{"a"}, 90000, true, 500},
		{[]string{"a"}, -5, true, 1000},
		{[]string{"b"}, 0, false, 0},
		{nil, 0, false, 0},
		{[]string{"a", "b"}, 0, false, 0},
	} {
		p := &Payload{Choices: tc.choices}
		ScoreQuiz(c, p, tc.ms)
		if p.Correct != tc.ok || p.Points != tc.pts || p.TimeMS != tc.ms {
			t.Errorf("%v@%d: got %v/%d", tc.choices, tc.ms, p.Correct, p.Points)
		}
	}
	noBonus := &Config{Points: 700, Options: []Option{{ID: "a", Correct: true}}}
	p := &Payload{Choices: []string{"a"}}
	ScoreQuiz(noBonus, p, 99999)
	if p.Points != 700 {
		t.Errorf("no bonus: %d", p.Points)
	}
}

func entries(ps ...*Payload) []Entry {
	var out []Entry
	for i, p := range ps {
		out = append(out, Entry{ParticipantID: fmt.Sprintf("participant-%04d", i), Payload: p, CreatedAt: int64(i)})
	}
	return out
}

func TestAggregate_Logical(t *testing.T) {
	quiz := cfg(t, TypeQuiz, `{"options":[{"id":"a","label":"A","correct":true},{"id":"b","label":"B"}]}`)
	es := entries(&Payload{Choices: []string{"a"}, Correct: true, TimeMS: 1000}, &Payload{Choices: []string{"b"}, TimeMS: 3000})
	r := Aggregate("s", TypeQuiz, quiz, es, true)
	if r.Respondents != 2 || r.Options[0].Count != 1 || !r.Options[0].Correct || r.CorrectN != 1 || r.AvgTimeMS != 2000 {
		t.Errorf("quiz revealed: %+v", r)
	}
	r = Aggregate("s", TypeQuiz, quiz, es, false)
	if r.Options[0].Correct || r.CorrectN != 0 {
		t.Errorf("quiz hidden leaks: %+v", r)
	}
	r = Aggregate("s", TypeQuiz, quiz, nil, false)
	if r.AvgTimeMS != 0 || r.Respondents != 0 {
		t.Errorf("empty quiz: %+v", r)
	}

	wc := cfg(t, TypeWordCloud, `{}`)
	r = Aggregate("s", TypeWordCloud, wc, entries(&Payload{Words: []string{"Glad", "sad"}}, &Payload{Words: []string{"glad"}}), false)
	if len(r.Words) != 2 || r.Words[0].Text != "Glad" || r.Words[0].Count != 2 {
		t.Errorf("wc: %+v", r.Words)
	}

	oe := cfg(t, TypeOpenEnded, `{}`)
	r = Aggregate("s", TypeOpenEnded, oe, entries(&Payload{Text: "a"}, &Payload{Text: "b"}), false)
	if len(r.Texts) != 2 || r.Texts[1].ID != "1" {
		t.Errorf("oe: %+v", r.Texts)
	}

	sc := cfg(t, TypeScales, `{"statements":[{"id":"x","label":"X"},{"id":"y","label":"Y"}],"min":1,"max":3}`)
	r = Aggregate("s", TypeScales, sc, entries(&Payload{Ratings: map[string]int{"x": 1}}, &Payload{Ratings: map[string]int{"x": 2}}), false)
	if r.Scales[0].Avg != 1.5 || !reflect.DeepEqual(r.Scales[0].Dist, []int{1, 1, 0}) || r.Scales[1].N != 0 {
		t.Errorf("scales: %+v", r.Scales)
	}

	rk := cfg(t, TypeRanking, `{"items":[{"id":"a","label":"A"},{"id":"b","label":"B"},{"id":"c","label":"C"}]}`)
	r = Aggregate("s", TypeRanking, rk, entries(&Payload{Order: []string{"b", "a", "c"}}, &Payload{Order: []string{"b", "c"}}), false)
	if r.Ranking[0].ID != "b" || r.Ranking[0].Score != 3 || r.Ranking[0].Firsts != 2 || r.Ranking[0].AvgPos != 1 {
		t.Errorf("ranking: %+v", r.Ranking)
	}

	fm := cfg(t, TypeForm, `{"fields":[{"id":"s","label":"S","kind":"select","options":["x","y"]},{"id":"c","label":"C","kind":"checkbox","options":["p","q"]},{"id":"t","label":"T"}]}`)
	r = Aggregate("s", TypeForm, fm, entries(&Payload{Fields: map[string]string{"s": "x", "c": "p|q", "t": "hi"}}, &Payload{Fields: map[string]string{"s": "x"}}), false)
	if r.FieldStats["s"]["x"] != 2 || r.FieldStats["c"]["q"] != 1 || len(r.Rows) != 2 || r.FieldStats["t"] != nil {
		t.Errorf("form: %+v", r)
	}

	r = Aggregate("s", TypeContent, &Config{}, nil, false)
	if r.Responses != 0 {
		t.Errorf("content: %+v", r)
	}
}

func TestAggregate_SizeResource_Caps(t *testing.T) {
	var ps []*Payload
	for i := 0; i < 400; i++ {
		ps = append(ps, &Payload{Text: fmt.Sprint(i), Words: []string{fmt.Sprintf("w%d", i)}, Fields: map[string]string{"t": "x"}})
	}
	es := entries(ps...)
	if r := Aggregate("s", TypeOpenEnded, &Config{}, es, false); len(r.Texts) != 300 || r.Texts[0].ID != "100" {
		t.Errorf("open ended cap: %d", len(r.Texts))
	}
	if r := Aggregate("s", TypeWordCloud, &Config{}, es, false); len(r.Words) != 150 {
		t.Errorf("word cap: %d", len(r.Words))
	}
	if r := Aggregate("s", TypeForm, &Config{}, es, false); len(r.Rows) != 200 {
		t.Errorf("form cap: %d", len(r.Rows))
	}
}

// Regression/resilience: stored ratings outside the current scale range (the
// presenter narrowed the scale after answers arrived) must not panic.
func TestAggregate_Resilience_StaleScaleRatings(t *testing.T) {
	sc := &Config{Statements: []Option{{ID: "x", Label: "X"}}, Min: 1, Max: 3}
	r := Aggregate("s", TypeScales, sc, entries(&Payload{Ratings: map[string]int{"x": 5}}, &Payload{Ratings: map[string]int{"x": 0}}, &Payload{Ratings: map[string]int{"x": 2}}), false)
	if r.Scales[0].N != 1 || r.Scales[0].Avg != 2 {
		t.Errorf("stale ratings: %+v", r.Scales[0])
	}
}

func TestAggregate_Determinism_Shuffled(t *testing.T) {
	wc := &Config{}
	var ps []*Payload
	words := []string{"alpha", "beta", "Gamma", "gamma", "delta", "äpple", "Äpple", "😀"}
	for i := 0; i < 200; i++ {
		ps = append(ps, &Payload{Words: []string{words[i%len(words)], words[(i*7)%len(words)]}})
	}
	want := Aggregate("s", TypeWordCloud, wc, entries(ps...), false).Words
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 20; i++ {
		cp := append([]*Payload(nil), ps...)
		rng.Shuffle(len(cp), func(a, b int) { cp[a], cp[b] = cp[b], cp[a] })
		got := Aggregate("s", TypeWordCloud, wc, entries(cp...), false).Words
		// Display casing depends on first-seen; compare case-insensitively.
		if len(got) != len(want) {
			t.Fatal("length differs")
		}
		for k := range got {
			if strings.ToLower(got[k].Text) != strings.ToLower(want[k].Text) || got[k].Count != want[k].Count {
				t.Fatalf("order differs at %d: %+v vs %+v", k, got[k], want[k])
			}
		}
	}
	rk := &Config{Items: []Option{{ID: "a"}, {ID: "b"}, {ID: "c"}}}
	rp := []*Payload{{Order: []string{"a", "b", "c"}}, {Order: []string{"b", "a", "c"}}, {Order: []string{"c", "b", "a"}}}
	first := Aggregate("s", TypeRanking, rk, entries(rp...), false)
	for i := 0; i < 20; i++ {
		if again := Aggregate("s", TypeRanking, rk, entries(rp...), false); !reflect.DeepEqual(first, again) {
			t.Fatal("ranking not deterministic")
		}
	}
}

func TestLeaderboard_Logical(t *testing.T) {
	es := []Entry{
		{ParticipantID: "p-aaaa1", Nickname: "Åsa", Payload: &Payload{Points: 900, Correct: true, TimeMS: 2000}},
		{ParticipantID: "p-bbbb2", Nickname: "Björn", Payload: &Payload{Points: 900, Correct: true, TimeMS: 1000}},
		{ParticipantID: "p-cccc3", Payload: &Payload{Points: 100, TimeMS: 1000}},
		{ParticipantID: "p-aaaa1", Nickname: "Åsa", Payload: &Payload{Points: 0, TimeMS: 5000}},
		{ParticipantID: "p-dddd4", Nickname: "Zed", Payload: &Payload{Points: 100, TimeMS: 1000}},
	}
	lb := Leaderboard(es, 0)
	if len(lb) != 4 || lb[0].Nickname != "Björn" || lb[1].Nickname != "Åsa" || lb[1].Rank != 1 {
		t.Fatalf("leaderboard: %+v", lb)
	}
	if lb[2].Nickname != "Anonymous CCC3" || lb[3].Rank != lb[2].Rank {
		t.Errorf("ties/anonymous: %+v", lb)
	}
	if got := Leaderboard(es, 2); len(got) != 2 {
		t.Errorf("limit: %d", len(got))
	}
	if got := Leaderboard(nil, 5); got == nil || len(got) != 0 {
		t.Errorf("empty: %#v", got)
	}
}

// Regression: anonymous participants with IDs shorter than four bytes used
// to panic with a slice-bounds error.
func TestLeaderboard_Regression_ShortParticipantID(t *testing.T) {
	es := []Entry{{ParticipantID: "ab", Payload: &Payload{Points: 1}}, {ParticipantID: "", Payload: &Payload{Points: 2}}}
	lb := Leaderboard(es, 0)
	if len(lb) != 2 || !strings.HasPrefix(lb[0].Nickname, "Anonymous") {
		t.Fatalf("%+v", lb)
	}
}

func TestLeaderboard_Determinism_Shuffled(t *testing.T) {
	var es []Entry
	for i := 0; i < 50; i++ {
		es = append(es, Entry{ParticipantID: fmt.Sprintf("pid-%03d", i%10), Nickname: fmt.Sprintf("n%d", i%10), Payload: &Payload{Points: (i % 3) * 100, TimeMS: 1000}})
	}
	want := Leaderboard(es, 0)
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 20; i++ {
		cp := append([]Entry(nil), es...)
		rng.Shuffle(len(cp), func(a, b int) { cp[a], cp[b] = cp[b], cp[a] })
		if got := Leaderboard(cp, 0); !reflect.DeepEqual(got, want) {
			t.Fatalf("not deterministic:\n%+v\n%+v", got, want)
		}
	}
}

func TestFilter_Logical(t *testing.T) {
	if NewFilter(false, nil) != nil {
		t.Fatal("disabled filter should be nil")
	}
	var nf *Filter
	if nf.Mask("shit") != "shit" {
		t.Error("nil filter must pass through")
	}
	f := NewFilter(true, []string{"  Skit  ", "fan"})
	cases := map[string]string{
		"Scunthorpe":     "Scunthorpe",
		"SHIT happens":   "S*** happens",
		"skit, fan!":     "s***, f**!",
		"bullshit":       "b*******",
		"shitty":         "shitty",
		"ÅSA fuck":       "ÅSA f***",
		"":               "",
		"   ":            "   ",
		"😀shit😀":         "😀s***😀",
		"shit\u200bshit": "s***\u200bs***",
		"fanfare fan":    "fanfare f**",
		"kys123 kys":     "kys123 k**",
	}
	for in, want := range cases {
		if got := f.Mask(in); got != want {
			t.Errorf("Mask(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFilter_Concurrency(t *testing.T) {
	f := NewFilter(true, nil)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				if f.Mask("oh shit") != "oh s***" {
					t.Error("bad mask")
					return
				}
			}
		}()
	}
	wg.Wait()
	// Building filters concurrently must not race on the shared default list.
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) { defer wg.Done(); _ = NewFilter(true, []string{fmt.Sprint("w", i)}) }(i)
	}
	wg.Wait()
}
