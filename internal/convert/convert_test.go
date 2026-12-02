package convert

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
)

const nsP = `xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"`

func shape(ph string, paras ...string) string {
	var b strings.Builder
	b.WriteString("<p:sp><p:nvSpPr>")
	if ph != "" {
		b.WriteString(`<p:nvPr><p:ph type="` + ph + `"/></p:nvPr>`)
	}
	b.WriteString("</p:nvSpPr><p:txBody>")
	for _, p := range paras {
		b.WriteString("<a:p><a:r><a:t>" + p + "</a:t></a:r></a:p>")
	}
	b.WriteString("</p:txBody></p:sp>")
	return b.String()
}

func slideXML(shapes ...string) string {
	return `<?xml version="1.0" encoding="UTF-8"?><p:sld ` + nsP + `><p:cSld><p:spTree>` + strings.Join(shapes, "") + `</p:spTree></p:cSld></p:sld>`
}

func pptx(t testing.TB, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	z.Close()
	return buf.Bytes()
}

func TestParsePPTX_Logical(t *testing.T) {
	data := pptx(t, map[string]string{
		"ppt/slides/slide10.xml":           slideXML(shape("title", "Tenth"), shape("", "x")),
		"ppt/slides/slide2.xml":            slideXML(shape("ctrTitle", "Second &amp; more"), shape("", "Alpha", "Beta", ""), shape("", "Gamma")),
		"ppt/slides/slide1.xml":            slideXML(shape("", "No title placeholder", "bullet")),
		"ppt/slides/_rels/slide1.xml.rels": "<x/>",
		"ppt/slides/slideX.xml":            "ignored",
		"docProps/app.xml":                 "<x/>",
	})
	got, err := ParsePPTX(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Title != "No title placeholder" || got[1].Title != "Second & more" || got[2].Title != "Tenth" {
		t.Fatalf("order/titles: %+v", got)
	}
	if strings.Join(got[1].Bullets, ",") != "Alpha,Beta,Gamma" {
		t.Fatalf("bullets %+v", got[1].Bullets)
	}
}

func TestParsePPTX_LineBreakAndRuns(t *testing.T) {
	x := slideXML(`<p:sp><p:nvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:txBody><a:p><a:r><a:t>Hello</a:t></a:r><a:br/><a:r><a:t>wörld</a:t></a:r></a:p></p:txBody></p:sp>`)
	got, err := ParsePPTX(pptx(t, map[string]string{"ppt/slides/slide1.xml": x}))
	if err != nil || got[0].Title != "Hello wörld" {
		t.Fatalf("%v %+v", err, got)
	}
}

func TestParsePPTX_Malformed(t *testing.T) {
	cases := map[string][]byte{
		"not zip":       []byte("PK\x03\x04garbage"),
		"empty":         {},
		"no slides":     pptx(t, map[string]string{"word/document.xml": "<x/>"}),
		"bad xml":       pptx(t, map[string]string{"ppt/slides/slide1.xml": "<p:sld><unclosed>"}),
		"undeclared ns": pptx(t, map[string]string{"ppt/slides/slide1.xml": "<p:sld><a:t>x</b:t></p:sld>"}),
		"deep nesting":  pptx(t, map[string]string{"ppt/slides/slide1.xml": strings.Repeat("<a>", 300) + strings.Repeat("</a>", 300)}),
	}
	for name, data := range cases {
		if _, err := ParsePPTX(data); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestParsePPTX_SizeResource(t *testing.T) {
	// Zip bomb: highly compressible slide larger than the per-slide limit.
	bomb := slideXML(shape("title", "x")) + strings.Repeat(" ", MaxSlideXMLBytes+10)
	if _, err := ParsePPTX(pptx(t, map[string]string{"ppt/slides/slide1.xml": bomb})); err == nil {
		t.Fatal("zip bomb accepted")
	}
	// Total size limit across many slides.
	files := map[string]string{}
	chunk := slideXML(shape("title", "t")) + strings.Repeat(" ", MaxSlideXMLBytes-1000)
	for i := 1; i <= MaxTotalXMLBytes/MaxSlideXMLBytes+2; i++ {
		files[fmt.Sprintf("ppt/slides/slide%d.xml", i)] = chunk
	}
	if _, err := ParsePPTX(pptx(t, files)); err == nil {
		t.Fatal("total size limit not enforced")
	}
	if _, err := ParsePPTX(make([]byte, MaxPPTXBytes+1)); err == nil {
		t.Fatal("oversized file accepted")
	}
	// Slide count limit and huge slide numbers.
	files = map[string]string{"ppt/slides/slide99999.xml": slideXML(shape("title", "huge"))}
	for i := 1; i <= MaxSourceSlides+5; i++ {
		files[fmt.Sprintf("ppt/slides/slide%d.xml", i)] = slideXML(shape("title", fmt.Sprint(i)))
	}
	got, err := ParsePPTX(pptx(t, files))
	if err != nil || len(got) != MaxSourceSlides {
		t.Fatalf("%v %d", err, len(got))
	}
	// Bullet limit.
	many := make([]string, 30)
	for i := range many {
		many[i] = fmt.Sprint("b", i)
	}
	got, _ = ParsePPTX(pptx(t, map[string]string{"ppt/slides/slide1.xml": slideXML(shape("title", "T"), shape("", many...))}))
	if len(got[0].Bullets) != MaxBullets {
		t.Fatalf("bullets %d", len(got[0].Bullets))
	}
}

func TestParsePPTX_Security(t *testing.T) {
	// External entities must not be resolved; Go's decoder rejects them.
	xxe := `<?xml version="1.0"?><!DOCTYPE p [<!ENTITY x SYSTEM "file:///etc/passwd">]><p:sld ` + nsP + `><p:sp><p:txBody><a:p><a:r><a:t>&x;</a:t></a:r></a:p></p:txBody></p:sp></p:sld>`
	got, err := ParsePPTX(pptx(t, map[string]string{"ppt/slides/slide1.xml": xxe}))
	if err == nil && len(got) > 0 && strings.Contains(got[0].Title, "root") {
		t.Fatal("XXE resolved")
	}
	// Path traversal names are cleaned and not matched as slides.
	if _, err := ParsePPTX(pptx(t, map[string]string{"../../ppt/slides/slide1.xml": slideXML(shape("title", "x"))})); err == nil {
		t.Fatal("traversal name accepted as slide")
	}
}

func TestParseOutline_Corpus(t *testing.T) {
	b, err := os.ReadFile("testdata/outline.md")
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseOutline(string(b))
	if err != nil {
		t.Fatal(err)
	}
	want := []SourceSlide{
		{Title: "Onboarding week"},
		{Title: "Which tools do you use daily?", Bullets: []string{"Slack", "Teams", "Email"}},
		{Title: "Our values", Bullets: []string{"Trust", "Curiosity", "Courage", "Simplicity"}},
		{Title: "Kahvitauko", Bullets: []string{"Plain paragraph becomes a bullet"}},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("got %+v", got)
	}
}

func TestParseOutline_Edge(t *testing.T) {
	if _, err := ParseOutline(""); err == nil {
		t.Fatal("empty accepted")
	}
	if _, err := ParseOutline("\n\n---\n#\n"); err == nil {
		t.Fatal("blank accepted")
	}
	got, err := ParseOutline("- only bullet\n- second")
	if err != nil || got[0].Title != "only bullet" || len(got[0].Bullets) != 1 {
		t.Fatalf("%v %+v", err, got)
	}
	got, _ = ParseOutline("Title\r\n-   \r\n- x")
	if got[0].Title != "Title" || len(got[0].Bullets) != 1 {
		t.Fatalf("crlf %+v", got)
	}
	var b strings.Builder
	for i := 0; i < MaxSourceSlides+20; i++ {
		fmt.Fprintf(&b, "# S%d\n", i)
	}
	b.WriteString("# T\n" + strings.Repeat("- x\n", 40))
	got, _ = ParseOutline(b.String())
	if len(got) != MaxSourceSlides {
		t.Fatalf("slide cap %d", len(got))
	}
	got, _ = ParseOutline("# T\n" + strings.Repeat("- x\n", 40))
	if len(got[0].Bullets) != MaxBullets {
		t.Fatal("bullet cap")
	}
	if _, err := ParseOutline(strings.Repeat("x", MaxOutlineBytes+1)); err == nil {
		t.Fatal("oversized outline")
	}
}

func TestSuggest_Logical(t *testing.T) {
	src := []SourceSlide{
		{Title: "Which tool?", Bullets: []string{"A", "B"}},
		{Title: "Why?"},
		{Title: "Priorities", Bullets: []string{"x", "y", "z"}},
		{Title: "Two things", Bullets: []string{"x", "y"}},
		{Title: "Many", Bullets: strings.Split("a b c d e f g h i", " ")},
		{Title: "Lonely"},
		{Title: "Alone"},
		{Title: "   "},
	}
	p := Suggest("My talk", src, SuggestOptions{Language: "en", IncludeContent: true, AddQA: true, AddRating: true})
	if err := model.Normalize(p); err != nil {
		t.Fatalf("suggested presentation invalid: %v", err)
	}
	var types []string
	for _, s := range p.Slides {
		if s.Type != model.Content {
			types = append(types, string(s.Type))
		}
	}
	want := "multiple_choice,open_text,ranking,multiple_choice,open_text,scale,word_cloud,qa,scale"
	if strings.Join(types, ",") != want {
		t.Fatalf("types %s", strings.Join(types, ","))
	}
	if p.Title != "Interactive: My talk" || !p.Settings.QAEnabled {
		t.Fatal(p.Title)
	}
}

func TestSuggest_Languages(t *testing.T) {
	for _, l := range []string{"en", "sv", "nb", "da", "fi", "xx"} {
		p := Suggest("Titel", []SourceSlide{{Title: "Ämne"}}, SuggestOptions{Language: l, AddRating: true})
		if err := model.Normalize(p); err != nil {
			t.Fatalf("%s: %v", l, err)
		}
		if len(p.Slides) != 2 {
			t.Fatalf("%s: %d slides", l, len(p.Slides))
		}
	}
	if phr("sv").which == phr("en").which || phr("xx").which != phr("en").which {
		t.Fatal("language fallback")
	}
}

func TestSuggest_Truncation(t *testing.T) {
	long := strings.Repeat("ö", 500)
	p := Suggest(long, []SourceSlide{{Title: long, Bullets: []string{long, long}}}, SuggestOptions{})
	if err := model.Normalize(p); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Slides[0].Title, "…") {
		t.Fatal("title not shortened")
	}
	many := make([]SourceSlide, 300)
	for i := range many {
		many[i] = SourceSlide{Title: "t"}
	}
	if p := Suggest("x", many, SuggestOptions{IncludeContent: true}); len(p.Slides) != model.MaxSlides {
		t.Fatalf("slide cap %d", len(p.Slides))
	}
}

func TestSplitTranscript(t *testing.T) {
	b, _ := os.ReadFile("testdata/transcript.txt")
	lines := SplitTranscript(string(b) + "\n\n   \n")
	if len(lines) != 6 || lines[0] != "We need better onboarding documentation for new developers." || strings.HasPrefix(lines[2], "00:12") {
		t.Fatalf("%q", lines)
	}
}

func TestThemes_Determinism(t *testing.T) {
	b, _ := os.ReadFile("testdata/transcript.txt")
	lines := SplitTranscript(string(b))
	first := Themes(lines, 5)
	for i := 0; i < 20; i++ {
		if fmt.Sprint(Themes(lines, 5)) != fmt.Sprint(first) {
			t.Fatal("non-deterministic themes")
		}
	}
	if len(first) == 0 || first[0].Term != "onboarding documentation" || first[0].Count != 3 {
		t.Fatalf("themes %+v", first)
	}
	for _, th := range first {
		if th.Term == "onboarding" || th.Term == "documentation" {
			t.Fatalf("constituent word not removed: %+v", first)
		}
	}
}

func TestThemes_Edge(t *testing.T) {
	if got := Themes(nil, 5); len(got) != 0 {
		t.Fatal("nil")
	}
	// Small inputs keep singletons; stopwords and numbers are ignored.
	got := Themes([]string{"the 2024 and", "Kaffe och bullar"}, 10)
	for _, th := range got {
		if th.Term == "the" || th.Term == "2024" || th.Term == "och" {
			t.Fatalf("stopword/number kept: %+v", got)
		}
	}
	if len(got) == 0 {
		t.Fatal("no themes from small input")
	}
	if !isNumber("123") || isNumber("12a") {
		t.Fatal("isNumber")
	}
	if capitalize("") != "" || capitalize("åsa") != "Åsa" {
		t.Fatal("capitalize")
	}
}

func TestSummarize(t *testing.T) {
	b, _ := os.ReadFile("testdata/transcript.txt")
	lines := SplitTranscript(string(b))
	qs := []string{"1", "2", "3", "4", "5", "6", "7"}
	for _, l := range []string{"en", "sv", "fi"} {
		p := Summarize("Retro", lines, qs, l)
		if err := model.Normalize(p); err != nil {
			t.Fatalf("%s: %v", l, err)
		}
		if len(p.Slides) != 4 || p.Slides[2].Type != model.MultipleChoice {
			t.Fatalf("%s: slides %+v", l, p.Slides)
		}
		if strings.Count(p.Slides[1].Body, "•") != 6 {
			t.Fatal("top questions not capped")
		}
	}
	p := Summarize("Empty", nil, nil, "en")
	if len(p.Slides) != 1 || p.Slides[0].Type != model.OpenText {
		t.Fatalf("empty summary %+v", p.Slides)
	}
}

func FuzzParseOutline(f *testing.F) {
	b, _ := os.ReadFile("testdata/outline.md")
	f.Add(string(b))
	f.Add("# a\n- b")
	f.Add("---\n\xff")
	f.Fuzz(func(t *testing.T, s string) {
		got, err := ParseOutline(s)
		if err != nil {
			return
		}
		if len(got) == 0 || len(got) > MaxSourceSlides {
			t.Fatalf("bad count %d", len(got))
		}
		for _, sl := range got {
			if len(sl.Bullets) > MaxBullets {
				t.Fatal("too many bullets")
			}
		}
		p := Suggest("t", got, SuggestOptions{IncludeContent: true, AddQA: true, AddRating: true})
		_ = model.Normalize(p)
	})
}

func FuzzParsePPTX(f *testing.F) {
	f.Add(pptx(f, map[string]string{"ppt/slides/slide1.xml": slideXML(shape("title", "T"), shape("", "a", "b"))}))
	f.Add([]byte("PK\x03\x04"))
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := ParsePPTX(data)
		if err == nil && len(got) > MaxSourceSlides {
			t.Fatal("too many slides")
		}
	})
}
