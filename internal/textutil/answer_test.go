package textutil

import (
	"strings"
	"testing"
)

func TestAnswerKey(t *testing.T) {
	cases := map[string]string{
		"  Ångström ":        "angstrom",
		"CAFÉ, crème!":       "cafe creme",
		"Søren  Kierkegaard": "soren kierkegaard",
		"Straße":             "strasse",
		"e-mail/address":     "e mail address",
		"Œuvre":              "oeuvre",
		"1984":               "1984",
		"‮abc":               "abc",
		"":                   "",
		"!!!":                "",
	}
	for in, want := range cases {
		if got := AnswerKey(in); got != want {
			t.Errorf("AnswerKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDistance(t *testing.T) {
	cases := []struct {
		a, b string
		d    int
	}{
		{"", "", 0}, {"abc", "", 3}, {"", "ab", 2}, {"stockholm", "stokholm", 1},
		{"paris", "pairs", 1}, {"kitten", "sitting", 3}, {"åäö", "aäö", 1}, {"same", "same", 0},
	}
	for _, c := range cases {
		if got := Distance(c.a, c.b, 100); got != c.d {
			t.Errorf("Distance(%q,%q) = %d, want %d", c.a, c.b, got, c.d)
		}
	}
}

func TestDistance_BoundaryLongInput(t *testing.T) {
	long := strings.Repeat("a", 500)
	if got := Distance(long, "a", 100); got != 500 {
		t.Fatalf("long input should be maximally distant, got %d", got)
	}
}

func TestTypoBudget(t *testing.T) {
	for key, want := range map[string]int{"cat": 0, "oslo": 1, "bergen!": 1, "helsinki": 2, "": 0} {
		if got := TypoBudget(key); got != want {
			t.Errorf("TypoBudget(%q) = %d, want %d", key, got, want)
		}
	}
}
