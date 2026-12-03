package wordgroup

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzKey checks that folding and merging never panic, keep valid UTF-8,
// are idempotent and never lose counts.
func FuzzKey(f *testing.F) {
	for _, s := range []string{"Climate", "climates", "Smörgås", "é", "👩‍💻", "\xff", "", "  a  b  ", "bilarna", "talot"} {
		f.Add(s, "en")
		f.Add(s, "sv")
	}
	f.Fuzz(func(t *testing.T, s, lang string) {
		k := Fold(s)
		if !utf8.ValidString(k) {
			t.Fatalf("invalid UTF-8 from %q", s)
		}
		if Fold(k) != k {
			t.Fatalf("Fold not idempotent: %q -> %q -> %q", s, k, Fold(k))
		}
		_ = Key(s, lang)
		in := map[string]int{s: 2, s + "s": 1, "x" + s: 1}
		want := 0
		for w, c := range in {
			if strings.TrimSpace(w) != "" {
				want += c
			}
		}
		total := 0
		for _, g := range Merge(in, lang, nil) {
			total += g.Count
		}
		if total != want {
			t.Fatalf("counts %d want %d for %q", total, want, s)
		}
		_ = Themes([]Doc{{"1", s}, {"2", s}}, lang, 0)
	})
}
