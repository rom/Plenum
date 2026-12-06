package wordgroup

import (
	"strings"
	"testing"
)

func TestReplyKey(t *testing.T) {
	same := [][]string{
		{"Yes", "yes", "YES", "  yes  ", "yes!", "Yes.", "yes ?!", "yes…", "yes。"},
		{"more  coffee", "More\ncoffee", "more\tcoffee", "MORE COFFEE!"},
		{"Café", "café", "CAFÉ"},         // NFC: composed and decomposed
		{"Straße", "STRASSE", "strasse"},  // full case folding
		{"a​b", "ab"},                     // zero-width space dropped
		{"👍", "👍 ", "👍!"},                 // emoji kept
		{"?", "?"},                        // only marks: kept as they are
		{"Hello, world", "hello, world."}, // inner punctuation counts
		{"‮abc", "abc"},                   // bidi override dropped
		{"👨‍👩‍👧", "👨‍👩‍👧!"},               // emoji joiner kept
	}
	for _, g := range same {
		for _, s := range g[1:] {
			if ReplyKey(s) != ReplyKey(g[0]) {
				t.Errorf("%q and %q should group: %q vs %q", g[0], s, ReplyKey(g[0]), ReplyKey(s))
			}
		}
	}
	apart := [][2]string{
		{"café", "cafe"},
		{"yes", "no"},
		{"?", "!"},
		{"hello world", "world hello"},
		{"a-b", "ab"},
		{"yes", "yes yes"},
		{"👨‍👩‍👧", "👨👩👧"},
	}
	for _, p := range apart {
		if ReplyKey(p[0]) == ReplyKey(p[1]) {
			t.Errorf("%q and %q should stay apart", p[0], p[1])
		}
	}
}

func TestReplyKey_Boundary(t *testing.T) {
	long := strings.Repeat("a", MaxReplyKeyRunes)
	if ReplyKey(long+"b") == ReplyKey(long+"bc") {
		t.Fatal("long replies of different length must stay apart")
	}
	if ReplyKey(long+"b") != ReplyKey(strings.ToUpper(long)+"b") {
		t.Fatal("long replies differing in case only should group")
	}
	if ReplyKey("") != "" || ReplyKey("   ") != "" {
		t.Fatal("empty")
	}
}

func TestGroupReplies(t *testing.T) {
	in := []Reply{{"Tea", "a"}, {"Coffee", "b"}, {"coffee!", "c"}, {"  ", "d"}, {"tea", "e"}, {"COFFEE", "f"}, {"Water", "g"},
		{"coffee", "b"}, {"Water", ""}, {"water", ""}}
	got := GroupReplies(in)
	want := []TextGroup{{"Coffee", 3}, {"Water", 3}, {"Tea", 2}}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%d: %+v (an author counts once per group, unknown authors each time)", i, got)
		}
	}
	if GroupReplies(nil) != nil {
		t.Fatal("nil")
	}
}
