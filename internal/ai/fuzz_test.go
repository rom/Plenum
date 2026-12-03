package ai

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

func seedOutputs(f *testing.F) {
	for _, s := range []string{goodQuestions, `{}`, `{"slides":null}`, "```json\n{\"slides\":[]}\n```", `{"overview":"o","themes":[{"title":"t","summary":"s","quotes":["q"]}]}`,
		`{"suggestions":[{"type":"open_text","title":"x","rationale":"r"}]}`, `{"slides":[{"type":"quiz","title":"q","options":["a","b"],"correct":[-1,0,99999999999]}]}`,
		"{\"slides\":[{\"type\":\"open_text\",\"title\":\"\xff\xfe\"}]}", `[[[[[[[[[[[[`, `{"a":` + strings.Repeat("[", 50)} {
		f.Add(s)
	}
}

func checkText(t *testing.T, s string, max int) {
	t.Helper()
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > max || strings.ContainsAny(s, "<>\n") {
		t.Fatalf("unsafe text %q", s)
	}
	for _, r := range s {
		if textutil.IsInvisible(r) {
			t.Fatalf("invisible rune in %q", s)
		}
	}
}

func FuzzParseQuestions(f *testing.F) {
	seedOutputs(f)
	f.Fuzz(func(t *testing.T, text string) {
		slides, err := ParseQuestions(text, "en")
		if err != nil {
			return
		}
		if len(slides) == 0 || len(slides) > MaxDraftSlides {
			t.Fatalf("%d slides", len(slides))
		}
		for i := range slides {
			s := slides[i]
			checkText(t, s.Title, maxTitleRunes)
			for _, o := range s.Options {
				checkText(t, o.Label, maxOptionRunes)
			}
			if err := model.NormalizeSlide(&s, i); err != nil {
				t.Fatalf("slide %d not valid: %v", i, err)
			}
		}
	})
}

func FuzzParseSummary(f *testing.F) {
	seedOutputs(f)
	f.Fuzz(func(t *testing.T, text string) {
		s, err := ParseSummary(text, summaryItems)
		if err != nil {
			return
		}
		checkText(t, s.Overview, maxSummaryRunes)
		if len(s.Themes) == 0 || len(s.Themes) > MaxThemes {
			t.Fatalf("%d themes", len(s.Themes))
		}
		for _, th := range s.Themes {
			checkText(t, th.Title, 80)
			checkText(t, th.Summary, maxSummaryRunes)
			if len(th.Quotes) > MaxQuotes || th.Count < 0 || th.Count > len(summaryItems) {
				t.Fatalf("theme %+v", th)
			}
			for _, q := range th.Quotes {
				checkText(t, q, maxQuoteRunes)
			}
		}
	})
}

func FuzzParseFollowUps(f *testing.F) {
	seedOutputs(f)
	f.Fuzz(func(t *testing.T, text string) {
		fs, err := ParseFollowUps(text, "sv")
		if err != nil {
			return
		}
		if len(fs) == 0 || len(fs) > MaxFollowUps {
			t.Fatalf("%d suggestions", len(fs))
		}
		for _, x := range fs {
			checkText(t, x.Slide.Title, maxTitleRunes)
			checkText(t, x.Rationale, maxRationaleRunes)
		}
	})
}

func FuzzRedact(f *testing.F) {
	for _, s := range []string{"anna@example.se", "+46 70 123 45 67", "19850709-1234", "2024-05-12", "åäö", "\xff"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		out := Redact(s)
		if utf8.ValidString(s) && !utf8.ValidString(out) {
			t.Fatalf("invalid UTF-8 from %q", s)
		}
		if emailRe.MatchString(out) {
			t.Fatalf("e-mail survived in %q", out)
		}
		if Redact(out) != out {
			t.Fatalf("not idempotent: %q -> %q", out, Redact(out))
		}
	})
}
