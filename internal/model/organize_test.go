package model

import (
	"strings"
	"testing"
)

func TestNormalizeTag_Whitespace(t *testing.T) {
	cases := map[string]string{
		"  Workshop  ":                   "workshop",
		"Team\tA B":                      "team a b",
		"​hr‍":                           "hr",
		"Q1-2026":                        "q1-2026",
		"#planning!":                     "planning",
		"<script>":                       "script",
		"ÅÄÖ möte":                       "åäö möte",
		"ÆØÅ":                            "æøå",
		"Ääkköset":                       "ääkköset",
		"v1.2_beta":                      "v1.2_beta",
		"café":                          "café",
		"Ｗｉｄｅ":                           "ｗｉｄｅ",
		strings.Repeat("ö", MaxTagRunes): strings.Repeat("ö", MaxTagRunes),
	}
	for in, want := range cases {
		got, err := NormalizeTag(in)
		if err != nil || got != want {
			t.Errorf("NormalizeTag(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestNormalizeTag_Negative(t *testing.T) {
	for _, in := range []string{"", "   ", "​", "!!!", "a/b", "a<b", "=cmd|x", "emoji 🎉 tag",
		strings.Repeat("x", MaxTagRunes+1), strings.Repeat("x", 5000)} {
		if _, err := NormalizeTag(in); !IsValidation(err) {
			t.Errorf("NormalizeTag(%q) accepted", in)
		}
	}
}

func TestNormalizeTags_BoundaryAndDeterminism(t *testing.T) {
	ten := []string{"j", "i", "h", "g", "f", "e", "d", "c", "b", "a"}
	out, err := NormalizeTags(append(ten, "A", " b "))
	if err != nil || strings.Join(out, "") != "abcdefghij" {
		t.Fatalf("10 tags with duplicates = %v %v", out, err)
	}
	if _, err := NormalizeTags(append(ten, "k")); !IsValidation(err) {
		t.Fatal("11 tags accepted")
	}
	if _, err := NormalizeTags(make([]string, MaxTags*4+1)); !IsValidation(err) {
		t.Fatal("huge tag list accepted")
	}
	if out, err := NormalizeTags(nil); err != nil || out == nil || len(out) != 0 {
		t.Fatalf("nil tags = %v %v", out, err)
	}
	if _, err := NormalizeTags([]string{"ok", ""}); !IsValidation(err) {
		t.Fatal("empty tag in list accepted")
	}
}

func TestNormalizeFolderName_Boundary(t *testing.T) {
	if n, err := NormalizeFolderName("  Möten ​ 2026\n"); err != nil || n != "Möten 2026" {
		t.Fatalf("got %q %v", n, err)
	}
	if _, err := NormalizeFolderName(strings.Repeat("å", MaxFolderNameRunes)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", " \t ", "‮", strings.Repeat("å", MaxFolderNameRunes+1), strings.Repeat("x", 2000)} {
		if _, err := NormalizeFolderName(bad); !IsValidation(err) {
			t.Errorf("folder name %q accepted", bad)
		}
	}
	if FolderKey("ÄBC") != FolderKey("äbc") {
		t.Fatal("folder key must fold case")
	}
}
