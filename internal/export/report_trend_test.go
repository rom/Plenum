package export

import (
	"bytes"
	"strings"
	"testing"
)

func TestMarkdownTrend_SecurityInertText(t *testing.T) {
	rep := &Report{Title: "T", Lang: "xx", Trend: &TrendSection{MinGroup: 5,
		Sessions: [][]string{{"[click](http://evil)", "2027-01-01", "12"}, {"<b>x</b>|y", "2027-02-01", "3"}},
		Tables: []TrendTable{{Title: "1. **Pick**", Rows: [][]string{
			{"", "respondents", "12", "3"},
			{"Opt ![img](x)", "share", "50", "–"},
			{"Other", "custom", "1", "2"},
			{"short"},
		}}}}}
	var buf bytes.Buffer
	if err := WriteMarkdown(&buf, rep); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, bad := range []string{"[click](http://evil)", "<b>", "![img]", "**Pick**", "</b>|y"} {
		if strings.Contains(out, bad) {
			t.Fatalf("markdown not inert (%q):\n%s", bad, out)
		}
	}
	for _, want := range []string{"## Trend across sessions", "Respondents", "Other: custom", "because fewer than 5 participants"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "short") {
		t.Fatal("incomplete row rendered")
	}
}

func TestMarkdownTrend_EncodingLanguages(t *testing.T) {
	for lang, want := range map[string]string{"sv": "Utveckling", "nb": "Utvikling", "da": "Udvikling", "fi": "Kehitys", "en": "Trend"} {
		var buf bytes.Buffer
		if err := WriteMarkdown(&buf, &Report{Lang: lang, Trend: &TrendSection{Sessions: [][]string{{"Vår", "2027-01-01", "5"}}}}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(buf.String(), "## "+want) {
			t.Errorf("%s: %s", lang, buf.String())
		}
	}
}
