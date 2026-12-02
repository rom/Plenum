package textutil

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// ch builds a string from code points so no invisible characters appear
// literally in this source file.
func ch(rs ...rune) string { return string(rs) }

func TestClean_Logical(t *testing.T) {
	cases := []struct {
		name string
		in   string
		opts Options
		want string
	}{
		{"plain", "hello", Options{}, "hello"},
		{"collapse spaces", "a   b\t\tc", Options{}, "a b c"},
		{"trim", "  x  ", Options{}, "x"},
		{"newline single", "a\nb", Options{}, "a b"},
		{"multiline keeps", "a\nb", Options{Multiline: true}, "a\nb"},
		{"multiline collapses blank runs", "a\n\n\n\nb", Options{Multiline: true}, "a\n\nb"},
		{"multiline leading newlines dropped", "\n\n a", Options{Multiline: true}, "a"},
		{"multiline trailing newlines dropped", "a\n\n", Options{Multiline: true}, "a"},
		{"crlf", "a\r\nb", Options{Multiline: true}, "a\nb"},
		{"empty", "", Options{}, ""},
	}
	for _, c := range cases {
		if got := Clean(c.in, c.opts); got != c.want {
			t.Errorf("%s: Clean(%q)=%q want %q", c.name, c.in, got, c.want)
		}
	}
}

func TestClean_Truncation(t *testing.T) {
	if got := Line("abcdef", 3); got != "abc" {
		t.Fatalf("got %q", got)
	}
	// Truncation counts runes, never splits a multi-byte character.
	got := Line("åäöæø", 3)
	if got != "åäö" || !utf8.ValidString(got) {
		t.Fatalf("got %q", got)
	}
	// A pending space at the limit is not emitted as a trailing space.
	if got := Line("ab cd", 3); got != "ab" {
		t.Fatalf("got %q", got)
	}
	if got := Block("ab\n\ncd", 3); got != "ab" {
		t.Fatalf("got %q", got)
	}
	if got := Line("ab", 0); got != "ab" {
		t.Fatalf("no limit: %q", got)
	}
}

func TestClean_BoundaryValue(t *testing.T) {
	for _, n := range []int{1, 2, 99, 100, 101} {
		in := strings.Repeat("x", 100)
		got := Line(in, n)
		want := n
		if want > 100 {
			want = 100
		}
		if RuneLen(got) != want {
			t.Errorf("limit %d: got len %d", n, RuneLen(got))
		}
	}
}

func TestClean_Encoding(t *testing.T) {
	invalid := "a\xff\xfeb\xc3"
	if got := Line(invalid, 0); got != "ab" {
		t.Fatalf("invalid utf8: %q", got)
	}
	bidi := "safe" + ch(0x202E) + "txt.exe"
	if got := Line(bidi, 0); got != "safetxt.exe" {
		t.Fatalf("bidi: %q", got)
	}
	zw := "f" + ch(0x200B) + "u" + ch(0x200D) + "n" + ch(0xFEFF) + "ny" + ch(0x00AD)
	if got := Line(zw, 0); got != "funny" {
		t.Fatalf("zero width: %q", got)
	}
	tags := "hi" + ch(0xE0041, 0xE0042)
	if got := Line(tags, 0); got != "hi" {
		t.Fatalf("tags: %q", got)
	}
	if got := Line("Smörgåsbord ÆØÅ", 0); got != "Smörgåsbord ÆØÅ" {
		t.Fatalf("nordic: %q", got)
	}
	if got := Line("emoji 😀👍🏽", 0); got != "emoji 😀👍🏽" {
		t.Fatalf("emoji: %q", got)
	}
	ctrl := "a" + ch(0x07, 0x1B) + "b" + ch(0xE000) // bell, escape, private use
	if got := Line(ctrl, 0); got != "ab" {
		t.Fatalf("controls: %q", got)
	}
}

func TestClean_Whitespace(t *testing.T) {
	ws := ch(0x00A0, 0x2003, 0x3000) // nbsp, em space, ideographic space
	if got := Line("a"+ws+"b", 0); got != "a b" {
		t.Fatalf("unicode spaces: %q", got)
	}
	if !IsBlank("  \t\n" + ch(0x200B)) {
		t.Fatal("expected blank")
	}
	if IsBlank(" x ") {
		t.Fatal("not blank")
	}
}

func TestIsInvisible_Table(t *testing.T) {
	yes := []rune{0x00AD, 0x200B, 0x200F, 0x202A, 0x202E, 0x2060, 0x2066, 0x206F, 0xFEFF, 0x180E, 0xFFF9, 0xFFFB, 0xE0000, 0xE007F, 0x00, 0x7F, 0xE000}
	for _, r := range yes {
		if !IsInvisible(r) {
			t.Errorf("%U should be invisible", r)
		}
	}
	no := []rune{'a', ' ', '\n', '\t', '\r', 'å', 0x1F600, 0x2010}
	for _, r := range no {
		if IsInvisible(r) {
			t.Errorf("%U should be visible", r)
		}
	}
}

func TestFold_Encoding(t *testing.T) {
	cases := map[string]string{
		"SH1T":                  "shit",
		"$h!t":                  "shit",
		"f.u.c.k":               "fuck",
		"f_u-c*k":               "fuck",
		"fuuuuuck":              "fuuck",
		ch(0xFF46, 0xFF55):      "fu",  // full-width
		ch(0x0430, 0x0441, 's'): "acs", // cyrillic homoglyphs
		"Café":                  "cafe",
		"Smörgås":               "smörgås",
		"hello   world":         "hello world",
		"a" + ch(0x200B) + "b":  "ab",
		"!!!":                   "ii",
		"#%&":                   "",
	}
	for in, want := range cases {
		if got := Fold(in); got != want {
			t.Errorf("Fold(%q)=%q want %q", in, got, want)
		}
	}
}

func TestFold_Determinism(t *testing.T) {
	in := "Ünïcødé 1337 $p34k"
	first := Fold(in)
	for i := 0; i < 50; i++ {
		if Fold(in) != first {
			t.Fatal("non-deterministic")
		}
	}
}

func TestNormalizeWord(t *testing.T) {
	cases := map[string]string{
		"  Hello! ":   "hello",
		"«Fika»":      "fika",
		"rock'n'roll": "rock'n'roll",
		"...":         "",
		"Two  Words":  "two words",
		"ÅSKA":        "åska",
		"#hashtag":    "hashtag",
		"🙂happy🙂":     "happy",
	}
	for in, want := range cases {
		if got := NormalizeWord(in, 25); got != want {
			t.Errorf("NormalizeWord(%q)=%q want %q", in, got, want)
		}
	}
	if got := NormalizeWord(strings.Repeat("a", 40), 25); RuneLen(got) != 25 {
		t.Fatalf("truncation: %d", RuneLen(got))
	}
}

func TestClean_SizeResource(t *testing.T) {
	big := strings.Repeat("ab ", 1<<18) // ~768KB
	got := Line(big, 100)
	if RuneLen(got) > 100 {
		t.Fatal("limit not applied")
	}
}

func TestClean_Corpus(t *testing.T) {
	// Each pair: input -> expected (security relevant spoofing samples).
	corpus := [][2]string{
		{"admin" + ch(0x2066) + "istrator", "administrator"},
		{"<script>alert(1)</script>", "<script>alert(1)</script>"}, // escaping is the renderer's job
		{"\x00null", "null"},
		{"tab\tseparated", "tab separated"},
	}
	for _, c := range corpus {
		if got := Line(c[0], 0); got != c[1] {
			t.Errorf("%q -> %q want %q", c[0], got, c[1])
		}
	}
}

func FuzzClean(f *testing.F) {
	for _, s := range []string{"", "a b", "å\n\n\nb", "\xff", ch(0x202E) + "x", strings.Repeat(" ", 10)} {
		f.Add(s, 5, true)
	}
	f.Fuzz(func(t *testing.T, s string, max int, multi bool) {
		if max < 0 {
			max = -max
		}
		max %= 1000
		out := Clean(s, Options{MaxRunes: max, Multiline: multi})
		if !utf8.ValidString(out) {
			t.Fatal("invalid utf8 output")
		}
		if max > 0 && RuneLen(out) > max {
			t.Fatalf("len %d > %d", RuneLen(out), max)
		}
		for _, r := range out {
			if IsInvisible(r) {
				t.Fatalf("invisible %U in output", r)
			}
		}
		if out != strings.TrimSpace(out) {
			t.Fatalf("untrimmed %q", out)
		}
		if Clean(out, Options{MaxRunes: max, Multiline: multi}) != out {
			t.Fatalf("not idempotent: %q", out)
		}
	})
}

func FuzzFold(f *testing.F) {
	for _, s := range []string{"", "Sh1t", "f.u.c.k", "åäö", "\xff\xfe"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		out := Fold(s)
		if !utf8.ValidString(out) && utf8.ValidString(s) {
			t.Fatal("invalid output")
		}
		if out != strings.TrimSpace(out) || strings.Contains(out, "  ") {
			t.Fatalf("bad spacing %q", out)
		}
	})
}
