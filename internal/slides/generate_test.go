package slides

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

func TestParseOutline_Corpus(t *testing.T) {
	want := map[string]int{"en_markdown.md": 4, "sv_plain.txt": 3, "crlf.txt": 2, "nordic_emoji.md": 2}
	for name, data := range readCorpus(t, "outlines/*") {
		t.Run(name, func(t *testing.T) {
			ss := ParseOutline(string(data))
			if len(ss) != want[name] {
				t.Fatalf("got %d slides: %+v", len(ss), ss)
			}
			for _, s := range ss {
				if s.Title == "" {
					t.Errorf("empty title: %+v", s)
				}
			}
			for _, mode := range []GenerateMode{ModeMixed, ModeQuiz, ModePoll} {
				d, err := FromOutline("", ss, mode)
				if err != nil {
					t.Fatal(err)
				}
				for i, sl := range d.Slides {
					if _, err := Parse(sl.Type, sl.Config); err != nil {
						t.Errorf("%s slide %d invalid: %v", mode, i, err)
					}
				}
			}
		})
	}
}

func TestParseOutline_Logical(t *testing.T) {
	ss := ParseOutline(string(readCorpus(t, "outlines/en_markdown.md")["en_markdown.md"]))
	if ss[0].Title != "Onboarding plan" || len(ss[0].Bullets) != 3 {
		t.Errorf("first: %+v", ss[0])
	}
	if ss[3].Title != "Retrospective notes" || len(ss[3].Bullets) != 2 {
		t.Errorf("plain block: %+v", ss[3])
	}
	// Bullets without a heading: the first bullet becomes the title.
	ss = ParseOutline("- alpha\n- beta\n")
	if len(ss) != 1 || ss[0].Title != "alpha" || !reflect.DeepEqual(ss[0].Bullets, []string{"beta"}) {
		t.Errorf("headless: %+v", ss)
	}
	// Plain line after bullets separated by a blank line starts a new slide.
	ss = ParseOutline("Title\n- a\n\nNext\nmore")
	if len(ss) != 2 || ss[1].Title != "Next" || ss[1].Bullets[0] != "more" {
		t.Errorf("blocks: %+v", ss)
	}
	ss = ParseOutline("# Heading\n-   \n- x")
	if len(ss[0].Bullets) != 1 {
		t.Errorf("empty bullet kept: %+v", ss)
	}
}

func TestParseOutline_EdgeWhitespace(t *testing.T) {
	for _, in := range []string{"", "   ", "\n\n\n", "---\n***\n___", "\t\r\n"} {
		if ss := ParseOutline(in); len(ss) != 0 {
			t.Errorf("ParseOutline(%q) = %+v", in, ss)
		}
	}
	if _, err := FromOutline("x", nil, ModeMixed); err == nil {
		t.Error("FromOutline(nil) succeeded")
	}
}

func TestParseOutline_SizeResource(t *testing.T) {
	var b strings.Builder
	for i := 0; i < MaxDeckSlides+50; i++ {
		fmt.Fprintf(&b, "# Slide %d\n- %s\n", i, strings.Repeat("x", 500))
	}
	ss := ParseOutline(b.String())
	if len(ss) > MaxDeckSlides+1 {
		t.Fatalf("too many slides: %d", len(ss))
	}
	if r := []rune(ss[0].Bullets[0]); len(r) != 200 {
		t.Errorf("bullet not truncated: %d", len(r))
	}
	d, err := FromOutline("Big", ss, ModeMixed)
	if err != nil || len(d.Slides) > MaxDeckSlides {
		t.Fatalf("FromOutline size: %v %d", err, len(d.Slides))
	}
}

func TestFromOutline_Logical(t *testing.T) {
	src := []OutlineSlide{
		{Title: "What do you prefer?", Bullets: []string{"Tea", "Coffee"}},
		{Title: "Any ideas?"},
		{Title: "Priorities", Bullets: []string{"A", "B", "C"}},
		{Title: "Choices", Bullets: []string{"A", "B"}},
		{Title: "Lonely"},
		{Title: "Third", Bullets: []string{"A", "B", "C"}},
	}
	d, err := FromOutline("", src, ModeMixed)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "What do you prefer?" || d.Theme != "aurora" {
		t.Errorf("title/theme: %q %q", d.Title, d.Theme)
	}
	var types []string
	for _, s := range d.Slides {
		types = append(types, s.Type)
	}
	want := []string{TypeContent, TypeMultipleChoice, TypeContent, TypeOpenEnded, TypeContent, TypeRanking,
		TypeContent, TypeMultipleChoice, TypeContent, TypeWordCloud, TypeContent, TypeMultipleChoice,
		TypeScales, TypeQA, TypeWordCloud}
	if !reflect.DeepEqual(types, want) {
		t.Errorf("types:\n got %v\nwant %v", types, want)
	}
	d, _ = FromOutline("Poll", []OutlineSlide{{Title: "X", Bullets: []string{"a", "b"}}, {Title: "Y"}}, ModePoll)
	if d.Slides[1].Type != TypeMultipleChoice || d.Slides[3].Type != TypeWordCloud {
		t.Errorf("poll mode: %+v", d.Slides)
	}
}

func TestFromOutline_Quiz(t *testing.T) {
	src := ParseOutline(string(readCorpus(t, "outlines/en_markdown.md")["en_markdown.md"]))
	d, err := FromOutline("Quiz", src, ModeQuiz)
	if err != nil {
		t.Fatal(err)
	}
	nq := 0
	for _, s := range d.Slides {
		if s.Type != TypeQuiz {
			continue
		}
		nq++
		c, err := Parse(TypeQuiz, s.Config)
		if err != nil {
			t.Fatal(err)
		}
		correct := 0
		for _, o := range c.Options {
			if o.Correct {
				correct++
			}
		}
		if correct != 1 || len(c.Options) < 2 || len(c.Options) > 4 {
			t.Errorf("quiz %q options: %+v", c.Title, c.Options)
		}
	}
	if nq != 4 {
		t.Errorf("want 4 quiz questions, got %d", nq)
	}
	last := d.Slides[len(d.Slides)-3]
	if last.Type != TypeLeaderboard || !ParseSettings(d.Settings).CollectNicknames {
		t.Errorf("leaderboard/settings missing")
	}
	// Single definition: no distractors, so no quiz question.
	d, _ = FromOutline("", []OutlineSlide{{Title: "T", Bullets: []string{"Term: meaning here", "no definition"}}}, ModeQuiz)
	for _, s := range d.Slides {
		if s.Type == TypeQuiz {
			t.Error("quiz with one option generated")
		}
	}
}

func TestFromOutline_Determinism(t *testing.T) {
	for name, data := range readCorpus(t, "outlines/*") {
		for _, mode := range []GenerateMode{ModeMixed, ModeQuiz, ModePoll} {
			first, _ := FromOutline(name, ParseOutline(string(data)), mode)
			a, _ := json.Marshal(first)
			for i := 0; i < 5; i++ {
				again, _ := FromOutline(name, ParseOutline(string(data)), mode)
				b, _ := json.Marshal(again)
				if string(a) != string(b) {
					t.Fatalf("%s/%s not deterministic", name, mode)
				}
			}
		}
	}
}

func TestFromOutline_Truncation(t *testing.T) {
	long := strings.Repeat("ö", 400)
	d, err := FromOutline(long, []OutlineSlide{{Title: long, Bullets: []string{long, long, long}}}, ModePoll)
	if err != nil {
		t.Fatal(err)
	}
	if len([]rune(d.Title)) != 200 {
		t.Errorf("deck title %d", len([]rune(d.Title)))
	}
	if truncRunes("abc", 3) != "abc" || truncRunes("abcd", 3) != "ab…" {
		t.Error("truncRunes")
	}
}

// --- PPTX --------------------------------------------------------------------

const dml = `http://schemas.openxmlformats.org/drawingml/2006/main`

func slideXML(paras ...string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="` + dml + `"><p:cSld><p:spTree>`)
	for _, p := range paras {
		b.WriteString(`<a:p><a:r><a:t>` + p + `</a:t></a:r></a:p>`)
	}
	b.WriteString(`</p:spTree></p:cSld></p:sld>`)
	return b.String()
}

func makeZip(t *testing.T, files map[string]string, order ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if len(order) == 0 {
		for k := range files {
			order = append(order, k)
		}
	}
	for _, name := range order {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(files[name]))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// rawZip writes stored entries whose central-directory header declares the
// given uncompressed size while carrying only a few bytes of data.
func rawZip(t *testing.T, decl map[string]uint64) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, size := range decl {
		data := []byte("<x/>")
		w, err := zw.CreateRaw(&zip.FileHeader{Name: name, Method: zip.Store,
			CompressedSize64: uint64(len(data)), UncompressedSize64: size})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestParsePPTX_Logical(t *testing.T) {
	files := map[string]string{
		"ppt/slides/slide10.xml":          slideXML("Tenth", "bullet"),
		"ppt/slides/slide2.xml":           slideXML("Second &amp; more", "Åsa", "  ", "Ørsted"),
		"ppt/slides/slide1.xml":           slideXML("First"),
		"ppt/slides/slide3.xml":           slideXML(),
		"ppt/notesSlides/notesSlide2.xml": slideXML("Speaker note", "2"),
		"ppt/presentation.xml":            "<ignored/>",
		"docProps/app.xml":                "not xml at all <<<",
	}
	ss, err := ParsePPTX(makeZip(t, files))
	if err != nil {
		t.Fatal(err)
	}
	if len(ss) != 3 || ss[0].Title != "First" || ss[1].Title != "Second & more" || ss[2].Title != "Tenth" {
		t.Fatalf("order/titles: %+v", ss)
	}
	if !reflect.DeepEqual(ss[1].Bullets, []string{"Åsa", "Ørsted"}) || ss[1].Notes != "Speaker note" {
		t.Errorf("slide 2: %+v", ss[1])
	}
}

func TestParsePPTX_Malformed(t *testing.T) {
	if _, err := ParsePPTX([]byte("not a zip")); err == nil {
		t.Error("non-zip accepted")
	}
	if _, err := ParsePPTX(nil); err == nil {
		t.Error("nil accepted")
	}
	if _, err := ParsePPTX(makeZip(t, map[string]string{"ppt/slides/slide1.xml": "<a:p><unclosed>"})); err == nil {
		t.Error("broken xml accepted")
	}
	if _, err := ParsePPTX(makeZip(t, map[string]string{"ppt/slides/slide1.xml": slideXML()})); err == nil {
		t.Error("empty presentation accepted")
	}
	if _, err := ParsePPTX(makeZip(t, map[string]string{"word/document.xml": slideXML("x")})); err == nil {
		t.Error("docx accepted")
	}
	// Truncated zip.
	good := makeZip(t, map[string]string{"ppt/slides/slide1.xml": slideXML("x")})
	if _, err := ParsePPTX(good[:len(good)/2]); err == nil {
		t.Error("truncated zip accepted")
	}
	// Corrupted compressed data.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("ppt/slides/slide1.xml")
	_, _ = w.Write([]byte(strings.Repeat(slideXML("hello"), 50)))
	_ = zw.Close()
	b := buf.Bytes()
	for i := 60; i < 120 && i < len(b); i++ {
		b[i] ^= 0xFF
	}
	if _, err := ParsePPTX(b); err == nil {
		t.Error("corrupted zip accepted")
	}
}

func TestParsePPTX_SizeResource(t *testing.T) {
	// Too many parts.
	many := map[string]string{}
	for i := 0; i <= maxPPTXFiles; i++ {
		many[fmt.Sprintf("f%d.txt", i)] = ""
	}
	if _, err := ParsePPTX(makeZip(t, many)); err == nil || !strings.Contains(err.Error(), "too many") {
		t.Errorf("too many parts: %v", err)
	}
	// Zip bomb: a real, highly-compressible slide just over the per-part limit.
	bomb := strings.Repeat(" ", maxPPTXSlideBytes+1)
	if _, err := ParsePPTX(makeZip(t, map[string]string{"ppt/slides/slide1.xml": bomb})); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("slide bomb: %v", err)
	}
	// Lying header: declared size far beyond the limit is refused up front.
	if _, err := ParsePPTX(rawZip(t, map[string]uint64{"ppt/notesSlides/notesSlide1.xml": 1 << 40})); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("declared huge notes: %v", err)
	}
	// Deep nesting.
	deep := strings.Repeat("<x>", 300) + strings.Repeat("</x>", 300)
	if _, err := ParsePPTX(makeZip(t, map[string]string{"ppt/slides/slide1.xml": deep})); err == nil || !strings.Contains(err.Error(), "deep") {
		t.Errorf("deep nesting: %v", err)
	}
	// Overlong paragraph is capped; > 20 bullets are capped.
	var ps []string
	ps = append(ps, strings.Repeat("y", 10000))
	for i := 0; i < 30; i++ {
		ps = append(ps, fmt.Sprintf("b%d", i))
	}
	ss, err := ParsePPTX(makeZip(t, map[string]string{"ppt/slides/slide1.xml": slideXML(ps...)}))
	if err != nil || len([]rune(ss[0].Title)) != 200 || len(ss[0].Bullets) != 20 {
		t.Errorf("caps: %v", err)
	}
	// More slides than MaxDeckSlides are capped.
	lots := map[string]string{}
	for i := 1; i <= MaxDeckSlides+5; i++ {
		lots[fmt.Sprintf("ppt/slides/slide%d.xml", i)] = slideXML("s")
	}
	if ss, err := ParsePPTX(makeZip(t, lots)); err != nil || len(ss) != MaxDeckSlides {
		t.Errorf("slide cap: %v %d", err, len(ss))
	}
}

func TestParsePPTX_Security_XXE(t *testing.T) {
	x := `<?xml version="1.0"?><!DOCTYPE a [<!ENTITY xxe SYSTEM "file:///etc/passwd">]><a:p xmlns:a="` + dml + `"><a:t>&xxe;</a:t></a:p>`
	ss, err := ParsePPTX(makeZip(t, map[string]string{"ppt/slides/slide1.xml": x}))
	if err == nil {
		for _, s := range ss {
			if strings.Contains(s.Title, "root:") {
				t.Fatal("external entity resolved")
			}
		}
	}
}

// --- Conversations -----------------------------------------------------------

func TestParseConversation_Corpus(t *testing.T) {
	want := map[string]struct{ utts, speakers int }{
		"en_meeting.txt":       {12, 4},
		"sv_workshop.txt":      {10, 5},
		"plain_paragraphs.txt": {2, 2}, // "Another paragraph:" reads as a speaker label
	}
	for name, data := range readCorpus(t, "transcripts/*") {
		t.Run(name, func(t *testing.T) {
			u := ParseConversation(string(data))
			sp := map[string]bool{}
			for _, x := range u {
				sp[x.Speaker] = true
				if x.Text == "" {
					t.Error("empty utterance")
				}
			}
			if len(u) != want[name].utts || len(sp) != want[name].speakers {
				t.Errorf("got %d utterances, %d speakers: %+v", len(u), len(sp), u)
			}
			d, err := FromConversation("", u)
			if err != nil {
				t.Fatal(err)
			}
			for i, s := range d.Slides {
				if _, err := Parse(s.Type, s.Config); err != nil {
					t.Errorf("slide %d: %v", i, err)
				}
			}
		})
	}
}

func TestSummarize_Logical(t *testing.T) {
	u := ParseConversation(string(readCorpus(t, "transcripts/en_meeting.txt")["en_meeting.txt"]))
	s := Summarize(u, 0)
	if len(s.Topics) != 4 || len(s.Questions) != 3 || len(s.Actions) < 4 {
		t.Errorf("summary: topics=%d questions=%v actions=%v", len(s.Topics), s.Questions, s.Actions)
	}
	if s.Speakers[0].Text != "Alice" || s.Speakers[0].Count != 4 {
		t.Errorf("speakers: %+v", s.Speakers)
	}
	found := false
	for _, k := range s.Keywords {
		if k.Text == "search" {
			found = true
		}
		if stopwords[k.Text] {
			t.Errorf("stopword %q in keywords", k.Text)
		}
	}
	if !found {
		t.Errorf("keyword 'search' missing: %+v", s.Keywords)
	}
	sv := Summarize(ParseConversation(string(readCorpus(t, "transcripts/sv_workshop.txt")["sv_workshop.txt"])), 3)
	if len(sv.Actions) < 3 {
		t.Errorf("swedish actions: %+v", sv.Actions)
	}
	if e := Summarize(nil, 4); len(e.Topics) != 0 || len(e.Keywords) != 0 {
		t.Errorf("empty: %+v", e)
	}
	// Short conversation: one topic; no keywords -> "Part 1".
	one := Summarize([]Utterance{{Text: "ok ok"}}, 4)
	if len(one.Topics) != 1 || one.Topics[0].Title != "Part 1" {
		t.Errorf("one: %+v", one.Topics)
	}
}

func TestSummarize_Determinism(t *testing.T) {
	for name, data := range readCorpus(t, "transcripts/*") {
		u := ParseConversation(string(data))
		first := Summarize(u, 4)
		d1, _ := FromConversation("t", u)
		for i := 0; i < 10; i++ {
			if again := Summarize(u, 4); !reflect.DeepEqual(first, again) {
				t.Fatalf("%s: Summarize not deterministic", name)
			}
			d2, _ := FromConversation("t", u)
			if !reflect.DeepEqual(d1, d2) {
				t.Fatalf("%s: FromConversation not deterministic", name)
			}
		}
	}
}

func TestKeywords_Determinism_Shuffled(t *testing.T) {
	texts := []string{"alpha beta gamma", "beta gamma delta", "gamma delta epsilon", "Åland åland ÅLAND", "zeta eta theta"}
	want := Keywords(texts, 10)
	rng := rand.New(rand.NewSource(3))
	for i := 0; i < 20; i++ {
		cp := append([]string(nil), texts...)
		rng.Shuffle(len(cp), func(a, b int) { cp[a], cp[b] = cp[b], cp[a] })
		if got := Keywords(cp, 10); !reflect.DeepEqual(got, want) {
			t.Fatalf("shuffled: %+v vs %+v", got, want)
		}
	}
	if want[0].Text != "gamma" && want[0].Text != "åland" {
		t.Errorf("top keyword: %+v", want)
	}
}

func TestKeywords_EdgeEncoding(t *testing.T) {
	if k := Keywords(nil, 5); len(k) != 0 {
		t.Error("nil input")
	}
	if k := Keywords([]string{"alpha beta"}, 0); len(k) != 0 {
		t.Error("n=0")
	}
	k := Keywords([]string{"12345 -- --- ab the och og ja 😀😀😀 smörgås-bord -x- \u200bfika\u200b"}, 10)
	got := map[string]bool{}
	for _, w := range k {
		got[w.Text] = true
	}
	for _, bad := range []string{"12345", "ab", "the", "och", "og", "--"} {
		if got[bad] {
			t.Errorf("%q should be filtered: %+v", bad, k)
		}
	}
	if !got["smörgås-bord"] {
		t.Errorf("hyphenated nordic word missing: %+v", k)
	}
}

func TestParseConversation_Edge(t *testing.T) {
	if u := ParseConversation(""); len(u) != 0 {
		t.Error("empty")
	}
	if _, err := FromConversation("x", nil); err == nil {
		t.Error("empty conversation converted")
	}
	u := ParseConversation("[12:00:01] [Team] Åsa Öberg: hej\r\ncontinued line\nhttp://x.se: link")
	if u[0].Speaker != "Åsa Öberg" || u[0].Text != "hej" {
		t.Errorf("speaker: %+v", u)
	}
	// Plain lines continue a speakerless utterance.
	u = ParseConversation("line one\nline two")
	if len(u) != 1 || u[0].Text != "line one line two" {
		t.Errorf("merge: %+v", u)
	}
	// Size limit: at most 20000 utterances.
	big := strings.Repeat("A: x\n", 20010)
	if u := ParseConversation(big); len(u) != 20000 {
		t.Errorf("cap: %d", len(u))
	}
}

func TestFromConversation_Logical(t *testing.T) {
	u := ParseConversation(string(readCorpus(t, "transcripts/en_meeting.txt")["en_meeting.txt"]))
	d, err := FromConversation("", u)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Conversation summary" || d.Theme != "light" {
		t.Errorf("title: %q", d.Title)
	}
	types := map[string]int{}
	for _, s := range d.Slides {
		types[s.Type]++
	}
	if types[TypeRanking] != 1 || types[TypeMultipleChoice] != 1 || types[TypeQA] != 1 || types[TypeOpenEnded] != 1 {
		t.Errorf("types: %+v", types)
	}
	if !strings.Contains(string(d.Slides[0].Config), "from 4 participants") {
		t.Errorf("description: %s", d.Slides[0].Config)
	}
}
