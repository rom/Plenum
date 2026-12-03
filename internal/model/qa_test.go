package model

import (
	"testing"
	"time"

	"github.com/rom/plenum/internal/theme"
)

// TestLabelColors_Contrast: label text meets WCAG AA (4.5:1) on its chip.
func TestLabelColors_Contrast(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range LabelColors {
		if seen[c.Key] {
			t.Fatalf("duplicate %s", c.Key)
		}
		seen[c.Key] = true
		r, err := theme.Contrast(c.BG, c.FG)
		if err != nil || r < 4.5 {
			t.Errorf("%s: contrast %.2f (%v)", c.Key, r, err)
		}
	}
	if c, ok := LabelColorOf("teal"); !ok || c.Key != "teal" {
		t.Fatal("lookup")
	}
	if c, ok := LabelColorOf("#000"); ok || c.Key != LabelColors[0].Key {
		t.Fatal("unknown colour")
	}
}

func TestQAWindow_Boundary(t *testing.T) {
	s := Settings{QAOpensAt: " 2026-12-10T09:00:00+01:00 ", QAClosesAt: "2026-12-12T17:00:00Z"}
	if err := normalizeQAWindow(&s); err != nil {
		t.Fatal(err)
	}
	if s.QAOpensAt != "2026-12-10T08:00:00Z" || !s.QAWindowSet() {
		t.Fatalf("normalized: %q", s.QAOpensAt)
	}
	open, _ := time.Parse(time.RFC3339, "2026-12-10T08:00:00Z")
	closeT, _ := time.Parse(time.RFC3339, "2026-12-12T17:00:00Z")
	cases := map[time.Time]int{open.Add(-time.Millisecond): -1, open: 0, closeT.Add(-time.Millisecond): 0, closeT: 1}
	for at, want := range cases {
		if got := s.QAWindow(at); got != want {
			t.Errorf("%v: %d want %d", at, got, want)
		}
	}
	only := Settings{QAClosesAt: "2026-12-12T17:00:00Z"}
	if only.QAWindow(open) != 0 || only.QAWindow(closeT) != 1 {
		t.Fatal("closing only")
	}
	for _, bad := range []Settings{
		{QAOpensAt: "tomorrow"},
		{QAClosesAt: "2026-13-01T00:00:00Z"},
		{QAOpensAt: "1900-01-01T00:00:00Z"},
		{QAOpensAt: "2026-12-12T17:00:00Z", QAClosesAt: "2026-12-12T17:00:00Z"},
		{QAOpensAt: "2026-12-12T17:00:00Z", QAClosesAt: "2026-12-11T17:00:00Z"},
	} {
		if err := NormalizeSettings(&bad); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
	empty := Settings{QAOpensAt: "  "}
	if err := NormalizeSettings(&empty); err != nil || empty.QAOpensAt != "" || empty.QAWindowSet() {
		t.Fatal(err)
	}
	for _, st := range FollowStatuses {
		if !ValidFollowStatus(st) {
			t.Fatal(st)
		}
	}
	if ValidFollowStatus("done") {
		t.Fatal("unknown status")
	}
}
