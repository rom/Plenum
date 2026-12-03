package wordgroup

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

func TestFold_Encoding(t *testing.T) {
	cases := map[string]string{
		"Climate":          "climate",
		"  Smörgås  bord ": "smorgas bord",
		"Æble":             "aeble",
		"Ø":                "o",
		"Straße":           "strasse",
		"été":            "ete", // combining accents
		"été":              "ete",
		"well-being":       "wellbeing",
		"climate's":        "climates",
		"zero​width":       "zerowidth",
		"❤️":               "❤",
		"👩‍💻":              "👩‍💻", // ZWJ sequence kept intact
		"🎉":                "🎉",
		"ŠŽ":               "sz",
		"Ærø":              "aero",
		"日本語":              "日本語",
		"":                 "",
		"\xff\xfe":         "",
		"3.5":              "3.5",
	}
	for in, want := range cases {
		if got := Fold(in); got != want {
			t.Errorf("Fold(%q)=%q want %q", in, got, want)
		}
	}
	long := strings.Repeat("a", MaxWordRunes+50)
	if got := Fold(long); len([]rune(got)) != MaxWordRunes {
		t.Errorf("Fold not bounded: %d", len(got))
	}
}

func TestStem(t *testing.T) {
	cases := []struct{ lang, in, want string }{
		{"en", "climates", "climate"},
		{"en", "cities", "city"},
		{"en", "boxes", "box"},
		{"en", "churches", "church"},
		{"en", "wishes", "wish"},
		{"en", "classes", "class"},
		{"en", "glass", "glass"},
		{"en", "virus", "virus"},
		{"en", "analysis", "analysis"},
		{"en", "bus", "bus"}, // too short
		{"en", "gas", "gas"}, // too short
		{"en", "cats", "cat"},
		{"en", "dogs", "dog"},
		{"en", "trees", "tree"},
		{"xx", "trees", "tree"}, // unknown language falls back to English
		{"sv", "bilar", "bil"},
		{"sv", "bilarna", "bil"},
		{"sv", "datorer", "dator"},
		{"sv", "flickor", "flick"},
		{"sv", "over", "over"},
		{"sv", "fika", "fika"},
		{"nb", "bilene", "bil"},
		{"nb", "biler", "bil"},
		{"nb", "jente", "jent"},
		{"da", "bilerne", "bil"},
		{"fi", "talot", "talo"},
		{"fi", "kissat", "kissa"},
		{"fi", "kirst", "kirst"}, // consonant before t
		{"fi", "talo", "talo"},
		{"en", "日本語です", "日本語です"},
		{"en", "2024s", "2024s"},
		{"en", "", ""},
	}
	for _, c := range cases {
		if got := Stem(c.in, c.lang); got != c.want {
			t.Errorf("Stem(%q,%s)=%q want %q", c.in, c.lang, got, c.want)
		}
	}
}

func TestKey_MultiWord(t *testing.T) {
	if got := Key("Climate  Changes", "en"); got != "climate change" {
		t.Fatal(got)
	}
	if Key("😀", "en") != "😀" {
		t.Fatal("emoji key")
	}
}

func TestDistance(t *testing.T) {
	cases := []struct {
		a, b string
		max  int
		want int
	}{
		{"climate", "climate", 1, 0},
		{"climate", "climte", 1, 1},
		{"climate", "cilmate", 1, 1}, // transposition
		{"climate", "klimat", 1, 2},
		{"", "abc", 5, 3},
		{"abc", "", 1, 2},
		{"sustainability", "sustainabilty", 2, 1},
		{"sustainability", "sustianabilty", 2, 2},
		{"kitten", "sitting", 3, 3},
		{"kitten", "sitting", 1, 2},
		{"åäö", "aäö", 1, 1},
	}
	for _, c := range cases {
		if got := Distance(c.a, c.b, c.max); got != c.want {
			t.Errorf("Distance(%q,%q,%d)=%d want %d", c.a, c.b, c.max, got, c.want)
		}
	}
}

func groupsText(gs []Group) string {
	var parts []string
	for _, g := range gs {
		s := fmt.Sprintf("%s:%d", g.Text, g.Count)
		if len(g.Variants) > 0 {
			var vs []string
			for _, v := range g.Variants {
				vs = append(vs, fmt.Sprintf("%s=%d", v.Text, v.Count))
			}
			s += "[" + strings.Join(vs, ",") + "]"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, " ")
}

func TestMergeEnglish_Corpus(t *testing.T) {
	counts := map[string]int{
		"climate": 5, "Climate": 2, "climates": 1, "climte": 1, // typo is too short (6) for typo merge
		"sustainability": 3, "sustainabilty": 1, "sustianabilty": 1,
		"cities": 2, "city": 1,
		"cats": 1, "cat": 1,
		"well-being": 1, "wellbeing": 2,
		"battle": 1, "bottle": 1, // six letters: never typo-merged
		"🎉": 4, "🎉️": 1,
	}
	got := groupsText(Merge(counts, "en", nil))
	want := "climate:8[climate=5,Climate=2,climates=1] sustainability:5[sustainability=3,sustainabilty=1,sustianabilty=1] 🎉:5[🎉=4,🎉️=1] cities:3[cities=2,city=1] wellbeing:3[wellbeing=2,well-being=1] cat:2[cat=1,cats=1] battle:1 bottle:1 climte:1"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestMergeSwedish_Corpus(t *testing.T) {
	counts := map[string]int{
		"bil": 2, "bilar": 3, "bilarna": 1, "Bilar": 1,
		"hållbarhet": 4, "hallbarhet": 1, "hållbarheten": 1, // diacritics; definite "-en" is not stripped
		"samarbete": 3, "samarbette": 1, // typo, 9 letters
		"fika": 2, "fik": 1,
		"öl": 1, "ol": 1, // folded alike
	}
	got := groupsText(Merge(counts, "sv", nil))
	want := "bilar:7[bilar=3,bil=2,Bilar=1,bilarna=1] hållbarhet:5[hållbarhet=4,hallbarhet=1] samarbete:4[samarbete=3,samarbette=1] fika:2 ol:2[ol=1,öl=1] fik:1 hållbarheten:1"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestMergeFinnish_Corpus(t *testing.T) {
	counts := map[string]int{
		"talo": 2, "talot": 2, "Kissat": 1, "kissa": 3,
		"yhteistyö": 3, "yhteistyo": 1, "yhteistoy": 1, // diacritics, transposition
		"hyvä": 1, "hyvät": 1,
	}
	got := groupsText(Merge(counts, "fi", nil))
	want := "yhteistyö:5[yhteistyö=3,yhteistoy=1,yhteistyo=1] kissa:4[kissa=3,Kissat=1] talo:4[talo=2,talot=2] hyvä:2[hyvä=1,hyvät=1]"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestMerge_KeepApart(t *testing.T) {
	counts := map[string]int{"climate": 3, "climates": 2, "Climate": 1}
	got := groupsText(Merge(counts, "en", map[string]bool{"climates": true}))
	if got != "climate:4[climate=3,Climate=1] climates:2" {
		t.Fatal(got)
	}
	// Keeping the display variant apart leaves the others merged.
	got = groupsText(Merge(counts, "en", map[string]bool{"climate": true}))
	if got != "climate:3 climates:3[climates=2,Climate=1]" {
		t.Fatal(got)
	}
}

func TestMerge_IgnoresInvalid(t *testing.T) {
	got := Merge(map[string]int{"": 3, "  ": 1, "x": 0, "y": -2, "ok": 1, "-": 2}, "en", nil)
	if groupsText(got) != "-:2 ok:1" {
		t.Fatal(groupsText(got))
	}
	if len(Merge(nil, "en", nil)) != 0 {
		t.Fatal("nil input")
	}
}

func TestMerge_TypoNeverDisplayed(t *testing.T) {
	got := Merge(map[string]int{"sustainability": 1, "sustainabilty": 1}, "en", nil)
	if len(got) != 1 || got[0].Text != "sustainability" {
		t.Fatal(groupsText(got))
	}
}

func TestMerge_DisplayTieBreak(t *testing.T) {
	got := Merge(map[string]int{"Climate": 1, "climate": 1}, "en", nil)
	if got[0].Text != "climate" {
		t.Fatal(got)
	}
	got = Merge(map[string]int{"trees": 1, "tree": 1}, "en", nil)
	if got[0].Text != "tree" {
		t.Fatal(got)
	}
	got = Merge(map[string]int{"cafe": 1, "café": 1}, "en", nil)
	if got[0].Text != "cafe" {
		t.Fatal(got)
	}
}

func TestMerge_Determinism(t *testing.T) {
	words := []string{"climate", "Climate", "climates", "klimat", "klimaatti", "energy", "energi", "energia", "sustainability",
		"sustainabilty", "🎉", "data", "Data", "datas", "hållbarhet", "hallbarhet", "talot", "talo", "cities", "city"}
	counts := map[string]int{}
	for i, w := range words {
		counts[w] = 1 + i%3
	}
	first := groupsText(Merge(counts, "en", nil))
	for i := 0; i < 50; i++ {
		// Rebuild the map in a random order; Go map order varies anyway.
		m := map[string]int{}
		for _, j := range rand.Perm(len(words)) {
			m[words[j]] = counts[words[j]]
		}
		if got := groupsText(Merge(m, "en", nil)); got != first {
			t.Fatalf("non-deterministic:\n%s\n%s", got, first)
		}
	}
}

func TestMerge_Size(t *testing.T) {
	counts := map[string]int{}
	for i := 0; i < 5000; i++ {
		counts[fmt.Sprintf("wordnumber%05d", i)] = 1 + i%7
	}
	got := Merge(counts, "en", nil)
	total := 0
	for _, g := range got {
		total += g.Count
	}
	want := 0
	for _, c := range counts {
		want += c
	}
	if total != want {
		t.Fatalf("counts lost: %d vs %d", total, want)
	}
}

func TestThemesEnglish_Corpus(t *testing.T) {
	docs := []Doc{
		{"1", "More focus on climate change"},
		{"2", "Climate goals for the company"},
		{"3", "Better coffee in the kitchen"},
		{"4", "The coffee machine is broken"},
		{"5", "Remote work on Fridays"},
		{"6", "Climate-friendly travel and remote meetings"},
		{"7", "Nothing"},
		{"8", "remote work please"},
	}
	got := Themes(docs, "en", 0)
	if len(got) != 3 {
		t.Fatalf("%+v", got)
	}
	if got[0].Label != "climate" || !reflect.DeepEqual(got[0].IDs, []string{"1", "2", "6"}) {
		t.Fatalf("%+v", got[0])
	}
	if got[1].Label != "coffee" || got[1].Count != 2 || got[2].Label != "remote" || !reflect.DeepEqual(got[2].IDs, []string{"5", "8"}) {
		t.Fatalf("%+v", got)
	}
	if !reflect.DeepEqual(got[2].Keywords, []string{"work"}) {
		t.Fatalf("keywords %+v", got[2].Keywords)
	}
}

func TestThemesNordic_Corpus(t *testing.T) {
	sv := []Doc{
		{"a", "Fler cyklar och bättre cykelbanor"},
		{"b", "Bättre kollektivtrafik"},
		{"c", "Cykelbanor i hela staden"},
		{"d", "Billigare kollektivtrafik för unga"},
		{"e", "Och så vidare"},
	}
	got := Themes(sv, "sv", 0)
	if len(got) != 2 || got[0].Label != "cykelbanor" || got[1].Label != "kollektivtrafik" {
		t.Fatalf("%+v", got)
	}
	fi := []Doc{
		{"1", "Enemmän pyöräteitä"},
		{"2", "Pyörätiet kuntoon"},
		{"3", "Halvempi joukkoliikenne"},
		{"4", "Joukkoliikenne toimii hyvin"},
		{"5", "Pyöräteitä ja puistoja"},
	}
	got = Themes(fi, "fi", 0)
	if len(got) != 2 || got[0].Label != "joukkoliikenne" || got[1].Label != "pyöräteitä" || got[1].Count != 2 {
		t.Fatalf("%+v", got)
	}
}

func TestThemes_Edge(t *testing.T) {
	if Themes(nil, "en", 3) != nil {
		t.Fatal("nil docs")
	}
	// Only stop words, numbers and short words: no themes.
	docs := []Doc{{"1", "the and 2024"}, {"2", "the and 2024"}, {"3", "ok ok"}}
	if got := Themes(docs, "en", 3); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
	// Emoji and invalid UTF-8 do not panic; max is respected.
	var many []Doc
	for i := 0; i < 40; i++ {
		many = append(many, Doc{fmt.Sprint(i), fmt.Sprintf("topic%d topic%d 🎉 \xff", i%10, i%10)})
	}
	got := Themes(many, "en", 3)
	if len(got) != 3 {
		t.Fatalf("%+v", got)
	}
	// Bounded input.
	big := make([]Doc, MaxThemeDocs+100)
	for i := range big {
		big[i] = Doc{fmt.Sprint(i), "same words " + strings.Repeat("x", MaxDocRunes*2)}
	}
	got = Themes(big, "en", 0)
	if len(got) != 1 || got[0].Count != MaxThemeDocs {
		t.Fatalf("%d %+v", len(got), got[0].Count)
	}
}

func TestThemes_Determinism(t *testing.T) {
	docs := []Doc{{"1", "alpha beta"}, {"2", "beta gamma"}, {"3", "gamma alpha"}, {"4", "delta"}, {"5", "alpha"}}
	first := fmt.Sprint(Themes(docs, "en", 0))
	for i := 0; i < 30; i++ {
		if got := fmt.Sprint(Themes(docs, "en", 0)); got != first {
			t.Fatal("non-deterministic")
		}
	}
	if first != "[{alpha [] 3 [1 3 5]} {beta [] 1 [2]}]" && !strings.HasPrefix(first, "[{alpha") {
		t.Fatal(first)
	}
}
