package model

import (
	"strings"
	"testing"
)

func TestNormalizeJoinCode(t *testing.T) {
	cases := map[string]string{
		"123456":                "123456",
		"123 456":               "123456",
		"123-456":               "123456",
		"math101":               "MATH101",
		"Math 101":              "MATH101",
		"m.a.t.h":               "MATH",
		"１２３４５６":                "123456",
		"12 34":                 "1234",
		"ABCDEFGHIJKL":          "ABCDEFGHIJKL",
		"":                      "",
		"abc":                   "",
		"ABCDEFGHIJKLM":         "",
		"KÖLN":                  "",
		"ab_cd":                 "",
		"<script>":              "",
		"/j/123456":             "",
		strings.Repeat("1", 65): "",
	}
	for in, want := range cases {
		if got := NormalizeJoinCode(in); got != want {
			t.Errorf("NormalizeJoinCode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCheckJoinCode(t *testing.T) {
	bad := func(s string) bool { return strings.Contains(s, "darn") }
	if c, err := CheckJoinCode("math-101", nil, bad); err != nil || c != "MATH101" {
		t.Fatalf("got %q, %v", c, err)
	}
	for _, in := range []string{"ab", "admin", "Plenum", "x!yz"} {
		if _, err := CheckJoinCode(in, nil, bad); !IsValidation(err) {
			t.Errorf("%q: want validation error, got %v", in, err)
		}
	}
	// Extra reserved words from the configuration, any case and spacing.
	if _, err := CheckJoinCode("ACME", []string{"acme", "bad word!"}, nil); !IsValidation(err) {
		t.Fatalf("configured reserved word accepted: %v", err)
	}
	// Offensive words are found anywhere in the code.
	if _, err := CheckJoinCode("xxDARNxx", nil, bad); !IsValidation(err) {
		t.Fatalf("hidden word accepted: %v", err)
	}
	if _, err := CheckJoinCode("DARN", nil, nil); err != nil {
		t.Fatalf("no filter: %v", err)
	}
	if !IsReservedJoinCode("LOGIN", nil) || IsReservedJoinCode("LOGINS", nil) {
		t.Fatal("reserved list")
	}
}
