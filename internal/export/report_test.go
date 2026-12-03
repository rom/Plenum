package export

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/wordgroup"
)

// reportFixture covers every slide type with results.
func reportFixture() ReportInput {
	o := func(id, l string) model.Option { return model.Option{ID: id, Label: l} }
	p := &model.Presentation{ID: "pres", Title: "Årsmöte – Smörgåsbord & <b>bold</b>", Settings: model.Settings{Theme: "nordic", Language: "sv", PrimaryColor: "#123456"},
		Slides: []model.Slide{
			{ID: "mc", Type: model.MultipleChoice, Title: "Vilken färg? æ ø å", Options: []model.Option{o("a", "Röd"), o("b", "Blå"), o("c", "=cmd|' /C calc'!A0")}},
			{ID: "qz", Type: model.Quiz, Title: "Quiz", Options: []model.Option{o("a", "Right"), o("b", "Wrong")}, Correct: []string{"a"}},
			{ID: "wc", Type: model.WordCloud, Title: "Ett ord"},
			{ID: "ot", Type: model.OpenText, Title: "Tankar"},
			{ID: "sc", Type: model.Scale, Title: "Skala", ScaleMin: 1, ScaleMax: 5, Options: []model.Option{o("s1", "Kaffe"), o("s2", "Te")}},
			{ID: "rk", Type: model.Ranking, Title: "Rank", Options: []model.Option{o("x", "X"), o("y", "Y")}},
			{ID: "pt", Type: model.Points, Title: "Points", Options: []model.Option{o("a", "A"), o("b", "B")}},
			{ID: "nu", Type: model.Number, Title: "Number", Unit: "kr"},
			{ID: "mx", Type: model.Matrix, Title: "Matrix", XLabel: "Effort", YLabel: "Impact", Quadrants: []string{"a", "b", "c", "d"}},
			{ID: "pn", Type: model.Pin, Title: "Pin"},
			{ID: "fm", Type: model.Form, Title: "Form"},
			{ID: "lb", Type: model.Leaderboard, Title: "Topplista"},
			{ID: "qa", Type: model.QA, Title: "Frågor"},
			{ID: "ct", Type: model.Content, Title: "Data", DataChart: &model.DataChart{Type: "column", Title: "Sales", Unit: "€", Labels: []string{"Q1", "Q2"}, Series: []model.ChartSeries{{Name: "2025", Values: []float64{3, -4}}}}},
			{ID: "ct2", Type: model.Content, Title: "Table", DataChart: &model.DataChart{Type: "line", Labels: []string{"Jan", "Feb"}, Series: []model.ChartSeries{{Name: "A", Values: []float64{1, 2}}, {Name: "B", Values: []float64{3}}}}},
			{ID: "ct3", Type: model.Content, Title: "No chart"},
			{ID: "empty", Type: model.MultipleChoice, Title: "Nobody answered", Options: []model.Option{o("a", "A")}},
		}}
	var entries []live.EntryView
	for i := 0; i < 25; i++ {
		entries = append(entries, live.EntryView{ID: fmt.Sprint(i), Body: fmt.Sprintf("Svar %d om klimat [x](https://evil.example) <script>alert(1)</script>", i), Status: "visible"})
	}
	entries = append(entries, live.EntryView{ID: "h", Body: "HIDDEN SECRET", Status: "hidden"}, live.EntryView{ID: "p", Body: "PENDING SECRET", Status: "pending"})
	var words []live.WordCount
	for i := 0; i < 80; i++ {
		words = append(words, live.WordCount{Text: fmt.Sprintf("ord%d", i), Count: 80 - i})
	}
	words[0] = live.WordCount{Text: "klimat", Count: 99, Variants: []wordgroup.Variant{{Text: "klimat", Count: 90}, {Text: "klimatet", Count: 9}}}
	words[1] = live.WordCount{Text: "🎉 www.evil.com", Count: 98}
	var pins []model.Point
	for i := 0; i < 700; i++ {
		pins = append(pins, model.Point{X: float64(i%10) / 10, Y: float64(i%7) / 7})
	}
	res := map[string]*live.Results{
		"mc": {Respondents: 4, Options: []live.OptionResult{{Label: "Röd", Count: 3, Percent: 75}, {Label: "Blå", Count: 1, Percent: 25}, {Label: "=cmd|' /C calc'!A0", Count: 0}}},
		"qz": {Respondents: 2, Options: []live.OptionResult{{Label: "Right", Count: 1, Percent: 50, Correct: true}, {Label: "Wrong", Count: 1, Percent: 50}}},
		"wc": {Respondents: 9, Words: words, Merged: true},
		"ot": {Respondents: 27, Entries: entries, Themes: []wordgroup.Theme{{Label: "klimat", Keywords: []string{"svar"}, Count: 25}}},
		"sc": {Respondents: 3, Statements: []live.StatementResult{{Label: "Kaffe", Count: 3, Average: 4.3}, {Label: "Te", Count: 3, Average: 2}}},
		"rk": {Respondents: 2, Ranking: []live.RankResult{{Label: "Y", Score: 1.5}, {Label: "X", Score: 0.5}}},
		"pt": {Respondents: 2, Points: []live.PointsResult{{Label: "A", Average: 60}, {Label: "B", Average: 40}}},
		"nu": {Respondents: 5, Number: &live.NumberResult{Count: 5, Mean: 12.5, Median: 12, Min: 1, Max: 30, Correct: fptr(12),
			Bins: []live.Bin{{From: 0, To: 10, Count: 2}, {From: 10, To: 20, Count: 2}, {From: 20, To: 30, Count: 1}}}},
		"mx": {Respondents: 2, Matrix: []live.MatrixResult{{Label: "Idea 1", X: 2.5, Y: 9, Count: 2}, {Label: "Idea 2", X: 9, Y: 1, Count: 1}, {Label: "Unrated", Count: 0}}},
		"pn": {Respondents: 700, Pins: pins},
		"fm": {Respondents: 2, Fields: []live.FieldResult{
			{Label: "Namn", Kind: model.ShortText, Count: 2, Texts: []string{"Ödön", "Åsa"}},
			{Label: "E-post", Kind: model.Email, Count: 2, Hidden: true},
			{Label: "Val", Kind: model.SingleChoice, Count: 2, Options: []live.OptionResult{{Label: "Ja", Count: 2, Percent: 100}}},
			{Label: "Betyg", Kind: model.Rating, Count: 2, Options: []live.OptionResult{{Label: "5", Count: 2, Percent: 100}}, Stats: &live.NumberStats{Average: 5, Min: 5, Max: 5}},
			{Label: "Antal", Kind: model.NumberField, Count: 2, Stats: &live.NumberStats{Average: 3, Min: 1, Max: 5}},
			{Label: "Datum", Kind: model.Date, Count: 0},
		}},
		"lb":    {Leaderboard: []live.LeaderEntry{{Rank: 1, Nickname: "Glad Älg", Score: 900}, {Rank: 2, Nickname: "Tyst Uggla", Score: 500}}},
		"empty": {Respondents: 0},
	}
	qs := []live.QuestionView{
		{ID: "1", Body: "Varför? <img src=x onerror=alert(1)>", Nickname: "Real Name", Status: "visible", Votes: 2},
		{ID: "2", Body: "Answered one", Nickname: "Other Person", Status: "answered", Votes: 5},
		{ID: "3", Body: "PENDING QUESTION", Status: "pending", Votes: 9},
		{ID: "4", Body: "HIDDEN QUESTION", Status: "hidden", Votes: 9},
	}
	return ReportInput{Presentation: p, Results: res, Questions: qs, Participants: 42, Now: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)}
}

func testLogo(t *testing.T) *Logo {
	img := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	for i := 0; i < 40; i++ {
		img.Set(i, i/2, color.NRGBA{200, 0, 0, 255})
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return &Logo{Data: b.Bytes(), MIME: "image/png"}
}

func TestBuildReport(t *testing.T) {
	rep := BuildReport(reportFixture())
	if rep.Lang != "sv" || rep.L.Results != "Resultat" || rep.Date != "2026-12-03" || rep.Participants != 42 || rep.Colors.Primary != "#123456" {
		t.Fatalf("%+v", rep)
	}
	byTitle := map[string]ReportSlide{}
	for _, s := range rep.Slides {
		byTitle[s.Title] = s
	}
	if _, ok := byTitle["Frågor"]; ok {
		t.Error("Q&A slide must not get a page of its own")
	}
	if _, ok := byTitle["No chart"]; ok {
		t.Error("content slide without chart included")
	}
	if s := byTitle["Nobody answered"]; !s.ShowCount || len(s.Blocks) != 0 {
		t.Errorf("%+v", s)
	}
	if b := byTitle["Ett ord"].Blocks[0]; len(b.Words) != MaxReportWords || b.More != 20 || b.Words[0].Variants != nil {
		t.Errorf("words %d more %d", len(b.Words), b.More)
	}
	ot := byTitle["Tankar"].Blocks
	if len(ot) != 2 || ot[0].Bars[0].Label != "klimat · svar" || len(ot[1].Items) != MaxReportTexts || ot[1].More != 10 {
		t.Errorf("%+v", ot)
	}
	for _, it := range ot[1].Items {
		if strings.Contains(it, "SECRET") {
			t.Error("hidden or pending entry in report")
		}
	}
	if b := byTitle["Pin"].Blocks[0]; len(b.Points) != MaxReportPoints || b.More != 200 {
		t.Errorf("pins %d", len(b.Points))
	}
	if b := byTitle["Matrix"].Blocks[0]; len(b.Points) != 2 || b.Points[0].X != 0.25 || b.Points[0].Y != 0.9 {
		t.Errorf("%+v", b.Points)
	}
	if b := byTitle["Number"].Blocks; len(b) != 2 || !b[0].Bars[1].Highlight || b[1].Rows[4][1] != "12 kr" {
		t.Errorf("%+v", b)
	}
	if b := byTitle["Quiz"].Blocks[0]; !b.Bars[0].Highlight {
		t.Error("correct answer not highlighted")
	}
	if b := byTitle["Form"].Blocks; len(b) != 7 || b[1].Rows[0][1] != "2 (Dolt)" {
		t.Errorf("%+v", b)
	}
	if b := byTitle["Data"].Blocks[0]; b.Kind != KindColumns || b.Bars[1].Display != "-4 €" || b.Max != 4 {
		t.Errorf("%+v", b)
	}
	if b := byTitle["Table"].Blocks[0]; b.Kind != KindTable || len(b.Head) != 3 || b.Rows[1][2] != "" {
		t.Errorf("%+v", b)
	}
	if len(rep.Questions) != 1 || len(rep.Questions[0].Rows) != 2 || rep.Questions[0].Rows[0][0] != "Answered one" {
		t.Fatalf("%+v", rep.Questions)
	}
	// Unknown language and theme fall back.
	in := reportFixture()
	in.Presentation.Settings.Language, in.Presentation.Settings.Theme, in.Presentation.Settings.PrimaryColor = "xx", "nope", "red"
	rep = BuildReport(in)
	if rep.L.Results != "Results" || rep.Colors.Primary == "red" || rep.Colors.BG == "" {
		t.Fatalf("%+v", rep.Colors)
	}
}

func TestBuildReport_Size(t *testing.T) {
	p := &model.Presentation{Title: "Big"}
	res := map[string]*live.Results{}
	for i := 0; i < MaxReportSlides+20; i++ {
		id := fmt.Sprint(i)
		var opts []live.OptionResult
		for j := 0; j < 50; j++ {
			opts = append(opts, live.OptionResult{Label: strings.Repeat("x", 500), Count: j, Percent: 2})
		}
		p.Slides = append(p.Slides, model.Slide{ID: id, Type: model.MultipleChoice, Title: strings.Repeat("T", 1000)})
		res[id] = &live.Results{Respondents: 1, Options: opts}
	}
	rep := BuildReport(ReportInput{Presentation: p, Results: res})
	if len(rep.Slides) != MaxReportSlides || len(rep.Slides[0].Blocks[0].Bars) != MaxReportBars || rep.Slides[0].Blocks[0].More != 20 {
		t.Fatal(len(rep.Slides))
	}
	if len([]rune(rep.Slides[0].Title)) > model.MaxTitleRunes || len([]rune(rep.Slides[0].Blocks[0].Bars[0].Label)) > model.MaxLabelRunes {
		t.Fatal("text not clipped")
	}
	var buf bytes.Buffer
	if err := WritePDF(&buf, rep); err != nil {
		t.Fatal(err)
	}
	checkPDF(t, buf.Bytes())
}

// checkPDF verifies the xref table points at every object.
func checkPDF(t *testing.T, b []byte) {
	t.Helper()
	m := regexp.MustCompile(`startxref\n(\d+)\n%%EOF\n$`).FindSubmatch(b)
	if !bytes.HasPrefix(b, []byte("%PDF-1.4")) || m == nil {
		t.Fatal("not a PDF")
	}
	xref, _ := strconv.Atoi(string(m[1]))
	lines := strings.Split(string(b[xref:]), "\n")
	var n int
	fmt.Sscanf(lines[1], "0 %d", &n)
	for i := 1; i < n; i++ {
		off, _ := strconv.Atoi(lines[2+i][:10])
		if !bytes.HasPrefix(b[off:], []byte(fmt.Sprintf("%d 0 obj\n", i))) {
			t.Fatalf("object %d not at %d", i, off)
		}
	}
	if bin, err := exec.LookPath("pdfinfo"); err == nil {
		f := filepath.Join(t.TempDir(), "r.pdf")
		os.WriteFile(f, b, 0o600)
		if out, err := exec.Command(bin, f).CombinedOutput(); err != nil || bytes.Contains(out, []byte("Error")) {
			t.Fatalf("pdfinfo: %v %s", err, out)
		}
	}
}

func TestWritePDF(t *testing.T) {
	rep := BuildReport(reportFixture())
	rep.Logo = testLogo(t)
	var buf bytes.Buffer
	if err := WritePDF(&buf, rep); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	checkPDF(t, b)
	if !bytes.Contains(b, []byte("/Subtype /Image")) {
		t.Error("logo not embedded")
	}
	if os.Getenv("PLENUM_REPORT_OUT") != "" {
		os.WriteFile(filepath.Join(os.Getenv("PLENUM_REPORT_OUT"), "report.pdf"), b, 0o600)
	}
	// Text extraction (if poppler is installed) shows Nordic characters
	// and no participant secrets or Q&A names.
	if bin, err := exec.LookPath("pdftotext"); err == nil {
		f := filepath.Join(t.TempDir(), "r.pdf")
		os.WriteFile(f, b, 0o600)
		out, err := exec.Command(bin, f, "-").Output()
		if err != nil {
			t.Fatal(err)
		}
		txt := string(out)
		for _, want := range []string{"Årsmöte", "Vilken färg? æ ø å", "Deltagare: 42", "Glad Älg", "Answered one"} {
			if !strings.Contains(txt, want) {
				t.Errorf("pdf text missing %q", want)
			}
		}
		for _, bad := range []string{"SECRET", "Real Name", "Other Person", "PENDING QUESTION", "HIDDEN QUESTION"} {
			if strings.Contains(txt, bad) {
				t.Errorf("pdf leaks %q", bad)
			}
		}
	}
	// A broken or unsupported logo is skipped.
	for _, l := range []*Logo{{Data: []byte("junk"), MIME: "image/png"}, {Data: testLogo(t).Data, MIME: "image/gif"}, {Data: make([]byte, MaxLogoBytes+1), MIME: "image/png"}} {
		rep.Logo = l
		buf.Reset()
		if err := WritePDF(&buf, rep); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(buf.Bytes(), []byte("/Subtype /Image")) {
			t.Error("bad logo embedded")
		}
	}
	if err := WritePDF(&failWriter{}, rep); err == nil {
		t.Error("write error not reported")
	}
}

func readPPTX(t *testing.T, b []byte) map[string]string {
	t.Helper()
	files := readZip(t, b) // also checks every XML part is well-formed
	type override struct {
		PartName    string `xml:"PartName,attr"`
		ContentType string `xml:"ContentType,attr"`
	}
	var ct struct {
		Overrides []override `xml:"Override"`
		Defaults  []struct {
			Extension string `xml:"Extension,attr"`
		} `xml:"Default"`
	}
	if err := xml.Unmarshal([]byte(files["[Content_Types].xml"]), &ct); err != nil {
		t.Fatal(err)
	}
	declared := map[string]string{}
	for _, o := range ct.Overrides {
		declared[strings.TrimPrefix(o.PartName, "/")] = o.ContentType
		if _, ok := files[strings.TrimPrefix(o.PartName, "/")]; !ok {
			t.Errorf("content type for missing part %s", o.PartName)
		}
	}
	exts := map[string]bool{}
	for _, d := range ct.Defaults {
		exts[d.Extension] = true
	}
	for name := range files {
		ext := name[strings.LastIndex(name, ".")+1:]
		if _, ok := declared[name]; !ok && !exts[ext] {
			t.Errorf("part %s has no content type", name)
		}
		if strings.HasPrefix(name, "ppt/slides/slide") && declared[name] != ctPML+"slide+xml" {
			t.Errorf("slide %s content type %q", name, declared[name])
		}
	}
	if declared["ppt/presentation.xml"] != ctPML+"presentation.main+xml" {
		t.Error("presentation content type")
	}
	// Every relationship target exists.
	for name, body := range files {
		if !strings.HasSuffix(name, ".rels") {
			continue
		}
		var rs struct {
			Rel []struct {
				Target string `xml:"Target,attr"`
			} `xml:"Relationship"`
		}
		xml.Unmarshal([]byte(body), &rs)
		base := strings.TrimSuffix(strings.Replace(name, "_rels/", "", 1), ".rels")
		dir := filepath.Dir(base)
		for _, r := range rs.Rel {
			target := filepath.Clean(filepath.Join(dir, r.Target))
			if name == "_rels/.rels" {
				target = r.Target
			}
			if _, ok := files[target]; !ok {
				t.Errorf("%s: missing target %s", name, target)
			}
		}
	}
	return files
}

func TestWritePPTX(t *testing.T) {
	rep := BuildReport(reportFixture())
	rep.Logo = testLogo(t)
	var buf bytes.Buffer
	if err := WritePPTX(&buf, rep); err != nil {
		t.Fatal(err)
	}
	files := readPPTX(t, buf.Bytes())
	if os.Getenv("PLENUM_REPORT_OUT") != "" {
		os.WriteFile(filepath.Join(os.Getenv("PLENUM_REPORT_OUT"), "report.pptx"), buf.Bytes(), 0o600)
	}
	if _, ok := files["ppt/media/logo.png"]; !ok {
		t.Fatal("logo missing")
	}
	var all strings.Builder
	n := 0
	for name, body := range files {
		if strings.HasPrefix(name, "ppt/slides/slide") {
			all.WriteString(body)
			n++
		}
	}
	if !strings.Contains(files["ppt/presentation.xml"], fmt.Sprintf(`r:id="rId%d"`, n+2)) || n < len(rep.Slides)+2 {
		t.Fatalf("slides %d", n)
	}
	txt := all.String()
	for _, want := range []string{"Årsmöte – Smörgåsbord &amp; &lt;b&gt;bold&lt;/b&gt;", "Vilken färg? æ ø å", "🎉", "Glad Älg", `prst="ellipse"`, `srgbClr val="123456"`} {
		if !strings.Contains(txt, want) {
			t.Errorf("pptx missing %q", want)
		}
	}
	for _, bad := range []string{"SECRET", "Real Name", "<script", "<b>"} {
		if strings.Contains(txt, bad) {
			t.Errorf("pptx contains %q", bad)
		}
	}
	if !strings.Contains(files["docProps/core.xml"], "2026-12-03T10:00:00Z") {
		t.Error("core properties")
	}
	// JPEG logo and no logo.
	var jb bytes.Buffer
	jpeg.Encode(&jb, image.NewGray(image.Rect(0, 0, 8, 8)), nil)
	rep.Logo = &Logo{Data: jb.Bytes(), MIME: "image/jpeg"}
	buf.Reset()
	WritePPTX(&buf, rep)
	if _, ok := readPPTX(t, buf.Bytes())["ppt/media/logo.jpeg"]; !ok {
		t.Error("jpeg logo")
	}
	rep.Logo = nil
	buf.Reset()
	WritePPTX(&buf, rep)
	for name := range readPPTX(t, buf.Bytes()) {
		if strings.HasPrefix(name, "ppt/media/") {
			t.Error("media without logo")
		}
	}
	for i := 0; i < 30; i++ {
		_ = WritePPTX(&failWriter{after: i}, rep) // must not panic
	}
	if err := WritePPTX(&failWriter{}, rep); err == nil {
		t.Error("write error not reported")
	}
}

func TestWritePPTX_PageLimit(t *testing.T) {
	cv := &pptxCanvas{}
	for i := 0; i < maxPPTXPg+3; i++ {
		cv.newPage("#FFFFFF")
		cv.rect(0, 0, 1, 1, "#000000")
		cv.rect(0, 0, 0, 1, "#000000") // ignored
		cv.line(5, 5, 1, 1, 1, "bad")
	}
	if len(cv.pages) != maxPPTXPg {
		t.Fatal(len(cv.pages))
	}
	if !strings.Contains(cv.pages[0].shapes.String(), `flipH="1" flipV="1"`) || !strings.Contains(cv.pages[0].shapes.String(), `val="000000"`) {
		t.Fatal(cv.pages[0].shapes.String())
	}
	if emu(nan()) != 0 {
		t.Fatal("NaN")
	}
}

func nan() float64 { z := 0.0; return z / z }

func TestWriteMarkdown(t *testing.T) {
	rep := BuildReport(reportFixture())
	var buf bytes.Buffer
	if err := WriteMarkdown(&buf, rep); err != nil {
		t.Fatal(err)
	}
	md := buf.String()
	if os.Getenv("PLENUM_REPORT_OUT") != "" {
		os.WriteFile(filepath.Join(os.Getenv("PLENUM_REPORT_OUT"), "report.md"), buf.Bytes(), 0o600)
	}
	for _, want := range []string{
		"# Årsmöte – Smörgåsbord \\& \\<b\\>bold\\</b\\>\n",
		"Resultat · 2026-12-03 · Deltagare: 42",
		"## 1\\. Vilken färg? æ ø å",
		"| Alternativ | Antal | % |\n| --- | ---: | ---: |\n| Röd | 3 | 75 % |",
		"| Right ✓ | 1 | 50 % |",
		"| klimat | 99 |",
		"- Medelvärde: **12.5 kr**",
		"| Idea 1 | 2.5 | 9 |",
		"_Inga svar_",
		"## Frågor",
		"| Answered one | 5 |",
		"_\\+ 20 till_",
		"| Effort |",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q", want)
		}
	}
	for _, bad := range []string{"SECRET", "Real Name", "Other Person", "://", "www.", "PENDING QUESTION"} {
		if strings.Contains(md, bad) {
			t.Errorf("markdown contains %q", bad)
		}
	}
	if m := regexp.MustCompile(`[^\\](<|\]\()`).FindString(md); m != "" {
		t.Errorf("unescaped markup %q", m)
	}
	if err := WriteMarkdown(&failWriter{}, rep); err == nil {
		t.Error("write error not reported")
	}
}

func TestMDText_Security(t *testing.T) {
	cases := map[string]string{
		"plain text":                      "plain text",
		"[x](https://evil.example)":       `\[x\](https\[:\]//evil.example)`,
		"![img](http://x/y.png)":          `!\[img\](http\[:\]//x/y.png)`,
		"<script>alert(1)</script>":       `\<script\>alert(1)\</script\>`,
		"www.evil.com":                    `www\[.\]evil.com`,
		"mail me: a@b.com":                `mail me: a\[at\]b.com`,
		"| a | b |":                       `\| a \| b \|`,
		"line\nbreak\r\n# heading":        `line break # heading`,
		"# heading":                       `\# heading`,
		"- item":                          `\- item`,
		"+ item":                          `\+ item`,
		"1. item":                         `1\. item`,
		"12) item":                        `12\) item`,
		"**bold** _em_ `code` ~~s~~":      "\\*\\*bold\\*\\* \\_em\\_ \\`code\\` \\~\\~s\\~\\~",
		"&lt; &amp;":                      `\&lt; \&amp;`,
		"back\\slash":                     `back\\slash`,
		"javascript:alert(1)":             "javascript:alert(1)",
		"Smörgås 🎉":                       "Smörgås 🎉",
		"FTP://host":                      `FTP\[:\]//host`,
		"{{template}}":                    `\{\{template\}\}`,
		"x<!-- comment -->":               `x\<!-- comment --\>`,
		"=SUM(A1)":                        `\=SUM(A1)`,
		"[link]: https://evil.example \"": `\[link\]: https\[:\]//evil.example "`,
	}
	for in, want := range cases {
		got := mdText(in)
		if got != want {
			t.Errorf("mdText(%q)=%q want %q", in, got, want)
		}
	}
	// Property: every markup character is escaped, and the text as rendered
	// (escapes removed) contains no auto-linkable URL or address.
	active := regexp.MustCompile("(^|[^\\\\])[<>\\[\\]|`*_~&]")
	for in := range cases {
		got := mdText(in)
		if strings.Contains(in, "\\") {
			continue
		}
		if m := active.FindString(got); m != "" {
			t.Errorf("mdText(%q)=%q has unescaped %q", in, got, m)
		}
		shown := regexp.MustCompile(`\\(.)`).ReplaceAllString(got, "$1")
		for _, bad := range []string{"://", "www.", "@"} {
			if strings.Contains(shown, bad) {
				t.Errorf("mdText(%q) renders %q", in, shown)
			}
		}
	}
	if mdText("12.5 kr") != "12.5 kr" || mdText("3. place") != `3\. place` {
		t.Error("numbers")
	}
}

// TestPPTX_ConvertsWithLibreOffice is an optional end-to-end check that an
// office suite opens the file. It runs only when soffice is installed and
// PLENUM_SOFFICE_TEST=1 (it is slow).
func TestPPTX_ConvertsWithLibreOffice(t *testing.T) {
	bin, err := exec.LookPath("soffice")
	if err != nil || os.Getenv("PLENUM_SOFFICE_TEST") != "1" {
		t.Skip("soffice check disabled")
	}
	rep := BuildReport(reportFixture())
	rep.Logo = testLogo(t)
	dir := t.TempDir()
	var buf bytes.Buffer
	WritePPTX(&buf, rep)
	os.WriteFile(filepath.Join(dir, "r.pptx"), buf.Bytes(), 0o600)
	out, err := exec.Command(bin, "--headless", "--convert-to", "pdf", "--outdir", dir, filepath.Join(dir, "r.pptx")).CombinedOutput()
	if err != nil {
		t.Fatalf("%v %s", err, out)
	}
	f, err := os.Open(filepath.Join(dir, "r.pdf"))
	if err != nil {
		t.Fatalf("no pdf: %s", out)
	}
	defer f.Close()
	b, _ := io.ReadAll(f)
	if len(b) < 1000 {
		t.Fatal("empty conversion")
	}
}

// FuzzMDText checks that no user text can produce unescaped Markdown or
// HTML markup, a line break or an auto-linked URL or address.
func FuzzMDText(f *testing.F) {
	for _, s := range []string{"[x](https://e.example)", "<b>", "www.a.b", "a@b.c", "# h", "1. x", "`c`", "|", `\[`, "é 🎉", "WWW.X"} {
		f.Add(s)
	}
	// A markup character preceded by an even number of backslashes is active.
	active := regexp.MustCompile("(^|[^\\\\])(\\\\\\\\)*[<>\\[\\]|`*_~&]")
	// GFM auto-links "scheme://" and "www." at a word start.
	autolink := regexp.MustCompile(`[a-z0-9+.-]://|(^|[^a-z0-9])www\.`)
	f.Fuzz(func(t *testing.T, s string) {
		got := mdText(s)
		if strings.ContainsAny(got, "\n\r") {
			t.Fatalf("line break in %q", got)
		}
		if m := active.FindString(got); m != "" {
			t.Fatalf("mdText(%q)=%q: unescaped %q", s, got, m)
		}
		shown := strings.ToLower(regexp.MustCompile(`\\(.)`).ReplaceAllString(got, "$1"))
		if autolink.MatchString(shown) || strings.Contains(shown, "@") {
			t.Fatalf("mdText(%q) renders %q", s, shown)
		}
	})
}
