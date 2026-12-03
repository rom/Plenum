package export

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

// dumpDir writes rendered files for manual inspection when
// PLENUM_EXPORT_DUMP is set.
func dump(t *testing.T, name string, b []byte) {
	if dir := os.Getenv("PLENUM_EXPORT_DUMP"); dir != "" {
		_ = os.WriteFile(filepath.Join(dir, name), b, 0o600)
	}
}

func fixtureReport(t *testing.T) *Report {
	rep := BuildReport(reportFixture())
	rep.Logo = testLogo(t)
	return rep
}

// xmlWellFormed parses b completely.
func xmlWellFormed(t *testing.T, name string, b []byte) {
	t.Helper()
	d := xml.NewDecoder(bytes.NewReader(b))
	for {
		_, err := d.Token()
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			t.Fatalf("%s: not well-formed XML: %v", name, err)
		}
	}
}

func unzip(t *testing.T, b []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(rc)
		rc.Close()
		out[f.Name] = data
	}
	return out
}

// checkSVG parses an SVG and checks that it only uses inert elements and
// attributes: no scripts, event handlers, links or external references.
func checkSVG(t *testing.T, name string, b []byte) {
	t.Helper()
	xmlWellFormed(t, name, b)
	elems := map[string]bool{"svg": true, "title": true, "rect": true, "line": true, "circle": true, "text": true, "image": true}
	attrs := map[string]bool{"xmlns": true, "version": true, "width": true, "height": true, "viewBox": true, "role": true, "lang": true, "font-family": true,
		"x": true, "y": true, "fill": true, "x1": true, "y1": true, "x2": true, "y2": true, "stroke": true, "stroke-width": true, "cx": true, "cy": true, "r": true,
		"font-size": true, "font-weight": true, "text-anchor": true, "transform": true, "preserveAspectRatio": true, "href": true}
	d := xml.NewDecoder(bytes.NewReader(b))
	titled := false
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if !elems[se.Name.Local] {
			t.Fatalf("%s: element %q", name, se.Name.Local)
		}
		titled = titled || se.Name.Local == "title"
		for _, a := range se.Attr {
			if !attrs[a.Name.Local] {
				t.Fatalf("%s: attribute %q", name, a.Name.Local)
			}
			if a.Name.Local == "href" && !strings.HasPrefix(a.Value, "data:image/png;base64,") && !strings.HasPrefix(a.Value, "data:image/jpeg;base64,") {
				t.Fatalf("%s: href %q", name, a.Value)
			}
			if (a.Name.Local == "fill" || a.Name.Local == "stroke") && (len(a.Value) != 7 || a.Value[0] != '#') {
				t.Fatalf("%s: colour %q", name, a.Value)
			}
		}
	}
	if !titled {
		t.Fatalf("%s: no title", name)
	}
}

func TestRenderDocument_AllFormats(t *testing.T) {
	rep := fixtureReport(t)
	for _, f := range DocumentFormats {
		out, err := RenderDocument(rep, f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if len(out.Data) < 100 {
			t.Fatalf("%s: too small", f)
		}
		dump(t, "report."+out.Ext, out.Data)
		fm, _ := LookupFormat(f)
		if fm.Image {
			if out.Ext != "zip" || out.MIME != "application/zip" || out.Filename("x") != "x-"+f+".zip" {
				t.Fatalf("%s: %+v", f, out.Ext)
			}
		} else if out.MIME != fm.MIME || out.Filename("x") != "x."+f {
			t.Fatalf("%s: %s %s", f, out.MIME, out.Filename("x"))
		}
	}
	if _, err := RenderDocument(rep, "exe"); err == nil {
		t.Fatal("unknown format accepted")
	}
	if !IsDocumentFormat("docx") || IsDocumentFormat("csv") || !IsExtraFormat("jpg") || IsExtraFormat("pptx") {
		t.Fatal("format sets")
	}
}

func TestWriteDOCX(t *testing.T) {
	rep := fixtureReport(t)
	var buf bytes.Buffer
	if err := WriteDOCX(&buf, rep); err != nil {
		t.Fatal(err)
	}
	files := unzip(t, buf.Bytes())
	for _, p := range []string{"[Content_Types].xml", "_rels/.rels", "word/document.xml", "word/_rels/document.xml.rels", "word/styles.xml", "docProps/core.xml", "docProps/app.xml"} {
		b, ok := files[p]
		if !ok {
			t.Fatalf("missing %s", p)
		}
		xmlWellFormed(t, p, b)
	}
	doc := string(files["word/document.xml"])
	for _, want := range []string{"Årsmöte", "Vilken färg? æ ø å", "Glad Älg", "Answered one", "&lt;img src=x", "w:tblHeader", `w:pStyle w:val="Heading1"`, "r:embed=\"rId2\""} {
		if !strings.Contains(doc, want) {
			t.Errorf("document lacks %q", want)
		}
	}
	for _, secret := range []string{"HIDDEN SECRET", "PENDING SECRET", "PENDING QUESTION", "Real Name", "<script>", "<img "} {
		if strings.Contains(doc, secret) {
			t.Errorf("document contains %q", secret)
		}
	}
	// Every image relationship points to a PNG that decodes.
	n := 0
	for name, b := range files {
		if strings.HasPrefix(name, "word/media/") {
			if _, err := png.Decode(bytes.NewReader(b)); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			n++
		}
	}
	if n == 0 || strings.Count(string(files["word/_rels/document.xml.rels"]), "relationships/image") != n {
		t.Fatalf("images: %d", n)
	}
	if strings.Contains(string(files["word/_rels/document.xml.rels"]), "External") {
		t.Fatal("external relationship")
	}
}

// rtfBalanced checks braces outside escapes.
func rtfBalanced(s string) bool {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}

func TestWriteRTF(t *testing.T) {
	rep := fixtureReport(t)
	var buf bytes.Buffer
	if err := WriteRTF(&buf, rep); err != nil {
		t.Fatal(err)
	}
	s := buf.String()
	if !strings.HasPrefix(s, `{\rtf1`) || !rtfBalanced(s) {
		t.Fatal("not a balanced RTF document")
	}
	for _, r := range s {
		if r >= 0x80 {
			t.Fatalf("non-ASCII %q in RTF", r)
		}
	}
	for _, want := range []string{`\pngblip`, `\trowd`, `\u197?rsm\u246?te`, `\lang1053`, `\outlinelevel`} {
		if !strings.Contains(s, want) {
			t.Errorf("RTF lacks %q", want)
		}
	}
	for _, secret := range []string{"HIDDEN SECRET", "PENDING", "Real Name"} {
		if strings.Contains(s, secret) {
			t.Errorf("RTF contains %q", secret)
		}
	}
}

func TestRTFText_Security(t *testing.T) {
	cases := map[string]string{
		`a{b}c\d`:              `a\{b\}c\\d`,
		"x\x00y\x1bz":          "xyz",
		"line\nbreak":          "line break",
		"😀":                    `\u-10179?\u-8704?`,
		`{\field{\*\fldinst}}`: `\{\\field\{\\*\\fldinst\}\}`,
	}
	for in, want := range cases {
		if got := rtfText(in); got != want {
			t.Errorf("rtfText(%q) = %q, want %q", in, got, want)
		}
		if !rtfBalanced("{" + rtfText(in) + "}") {
			t.Errorf("unbalanced for %q", in)
		}
	}
}

func TestSVGPages(t *testing.T) {
	rep := fixtureReport(t)
	rep.Slides[0].Title = `"><script>alert(1)</script><a href="https://evil.example">x</a>`
	rep.Colors.Primary = `red" onload="alert(1)`
	pages, trunc := renderSVGPages(rep)
	if trunc || len(pages) < len(rep.Slides) {
		t.Fatalf("pages %d trunc %v", len(pages), trunc)
	}
	for i, p := range pages {
		checkSVG(t, p.info.Title, p.data)
		if i == 0 && !strings.Contains(string(p.data), "&lt;script&gt;") {
			t.Fatal("title not escaped")
		}
	}
	if !strings.Contains(string(pages[0].data), `xml:lang="sv"`) {
		t.Fatal("language")
	}
}

func TestJPGPages(t *testing.T) {
	rep := fixtureReport(t)
	pages, trunc, err := renderJPGPages(rep)
	if err != nil || trunc {
		t.Fatal(err, trunc)
	}
	for _, p := range pages {
		img, err := jpeg.Decode(bytes.NewReader(p.data))
		if err != nil {
			t.Fatal(err)
		}
		if b := img.Bounds(); b.Dx() != int(imageW*imageScale) || b.Dy() != int(imageH*imageScale) {
			t.Fatalf("size %v", b)
		}
	}
	dump(t, "page1.jpg", pages[0].data)
	dump(t, "page3.jpg", pages[2].data)
}

func TestRenderDocument_SinglePageImage(t *testing.T) {
	rep := BuildReport(reportFixture())
	rep.Slides = rep.Slides[:1]
	rep.Questions, rep.Followup = nil, nil
	for _, f := range []string{"svg", "jpg"} {
		out, err := RenderDocument(rep, f)
		if err != nil {
			t.Fatal(err)
		}
		if out.Ext != f || out.Filename("r") != "r."+f {
			t.Fatalf("%s: %s", f, out.Ext)
		}
		if f == "jpg" {
			if _, _, err := image.Decode(bytes.NewReader(out.Data)); err != nil {
				t.Fatal(err)
			}
		} else {
			checkSVG(t, "single", out.Data)
		}
	}
	// An empty report still gives one picture.
	empty := &Report{Title: "Empty", L: reportLabels["en"], Colors: colorsFor(model.Settings{})}
	out, err := RenderDocument(empty, "svg")
	if err != nil || out.Ext != "svg" {
		t.Fatal(err, out.Ext)
	}
}

func TestImagePageLimit(t *testing.T) {
	rows := [][]string{{"Name", "Value"}}
	for i := 0; i < MaxDocRows+50; i++ {
		rows = append(rows, []string{"row " + strings.Repeat("x", i%40), "1"})
	}
	rep := TableReport(TableMeta{Title: "Big", Now: time.Now()}, []Sheet{{Name: "S", Rows: rows}})
	if rep.Slides[0].Blocks[0].More != 50 || len(rep.Slides[0].Blocks[0].Rows) != MaxDocRows {
		t.Fatal("row limit")
	}
	out, err := RenderDocument(rep, "svg")
	if err != nil || !out.Truncated {
		t.Fatal(err, out.Truncated)
	}
	if n := len(unzip(t, out.Data)); n != MaxImagePages {
		t.Fatalf("%d pages", n)
	}
	// The PDF has every row: tables continue on following pages.
	var buf bytes.Buffer
	if err := WritePDF(&buf, rep); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(buf.Bytes(), []byte("/Count 7")) && bytes.Count(buf.Bytes(), []byte("/Type /Page\n")) < 50 && bytes.Count(buf.Bytes(), []byte("/Type /Page ")) < 50 {
		n := bytes.Count(buf.Bytes(), []byte("/Type /Page")) - bytes.Count(buf.Bytes(), []byte("/Type /Pages"))
		if n < 50 {
			t.Fatalf("pdf pages %d", n)
		}
	}
}

func TestImageZipNames(t *testing.T) {
	rep := fixtureReport(t)
	out, err := RenderDocument(rep, "svg")
	if err != nil {
		t.Fatal(err)
	}
	files := unzip(t, out.Data)
	if _, ok := files["01-vilken-farg-a-o-a.svg"]; !ok {
		names := []string{}
		for n := range files {
			names = append(names, n)
		}
		t.Fatalf("names: %v", names)
	}
	for n := range files {
		if strings.ContainsAny(n, `/\ "'`) || !strings.HasSuffix(n, ".svg") {
			t.Fatalf("bad name %q", n)
		}
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{"Hej Åsa!": "hej-asa", "": "", "../../etc": "etc", "Ölé ü": "ole-u", strings.Repeat("a", 90): strings.Repeat("a", 40)} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTableReport(t *testing.T) {
	sheets := []Sheet{{Name: "Ärenden", Rows: [][]string{{"Fråga", "Röster", "c3", "c4", "c5", "c6", "c7", "c8", "c9", "c10", "c11", "c12", "c13", "c14"}, {"=1+1", "3"}}}, {Name: "Tom"}}
	rep := TableReport(TableMeta{Title: "Uppföljning", Subtitle: "Export", Settings: model.Settings{Language: "fi"}, Now: time.Now()}, sheets)
	if rep.Lang != "fi" || len(rep.Slides) != 2 || len(rep.Slides[0].Blocks[0].Head) != MaxDocCols || !rep.HideParticipants {
		t.Fatalf("%+v", rep.Slides)
	}
	for _, f := range DocumentFormats {
		out, err := RenderDocument(rep, f)
		if err != nil {
			t.Fatal(f, err)
		}
		if f == "md" && (strings.Contains(string(out.Data), "Osallistujat") || !strings.Contains(string(out.Data), "Export")) {
			t.Fatalf("md header: %s", out.Data)
		}
	}
	// Unknown language falls back to English.
	if TableReport(TableMeta{Settings: model.Settings{Language: "xx"}}, nil).Lang != "en" {
		t.Fatal("lang")
	}
}

func TestContentReport(t *testing.T) {
	fx := reportFixture()
	p := fx.Presentation
	p.Slides[0].Body = "Rad ett\n\nRad två"
	p.Slides[0].Notes = "SPEAKER NOTE"
	p.Slides[1].Accepted = []string{"ja"}
	p.Slides = append(p.Slides, model.Slide{ID: "f", Type: model.Form, Title: "Form", Fields: []model.FormField{{Label: "Namn"}}})
	rep := ContentReport(TableMeta{Title: p.Title, Settings: p.Settings, Now: time.Now()}, []*model.Presentation{p}, true)
	var md bytes.Buffer
	WriteMarkdown(&md, rep)
	s := md.String()
	for _, want := range []string{"Rad två", "SPEAKER NOTE", "Right ✓ (Rätt svar)", "Namn", "Talaranteckningar"} {
		if !strings.Contains(s, want) {
			t.Errorf("content lacks %q", want)
		}
	}
	rep = ContentReport(TableMeta{Title: "Cat", Now: time.Now()}, []*model.Presentation{p, p}, false)
	md.Reset()
	WriteMarkdown(&md, rep)
	if strings.Contains(md.String(), "SPEAKER NOTE") || !strings.Contains(md.String(), "Årsmöte") {
		t.Fatal("notes or prefixes")
	}
}

func TestRegisterBlocks(t *testing.T) {
	const custom model.SlideType = "x_custom_test"
	in := reportFixture()
	in.Presentation.Slides[0].Type = model.MultipleChoice
	RegisterBlocks(model.MultipleChoice, func(sl *model.Slide, r *live.Results, l Labels, lang string) []Block {
		return []Block{{Kind: KindStats, Rows: [][]string{{"Custom", lang}}}}
	})
	rep := BuildReport(in)
	RegisterBlocks(model.MultipleChoice, nil)
	if b := rep.Slides[0].Blocks[0]; b.Kind != KindStats || b.Rows[0][1] != "sv" {
		t.Fatalf("%+v", b)
	}
	if _, ok := registeredBlocks(custom); ok {
		t.Fatal("registered")
	}
	if b := BuildReport(in).Slides[0].Blocks[0]; b.Kind != KindBars {
		t.Fatal("unregister")
	}
}

func TestGenericBlocks(t *testing.T) {
	r := &live.Results{SlideID: "s", Respondents: 3, Entries: []live.EntryView{{Body: "SECRET TEXT"}},
		NPS:         &live.NPSResult{Score: 20, Count: 3},
		Leaderboard: []live.LeaderEntry{{Rank: 1, Nickname: "Älg", Score: 5}},
		Heat:        []int{1, 2}}
	blocks := genericBlocks(r)
	var md bytes.Buffer
	rep := &Report{Title: "T", L: reportLabels["en"], Slides: []ReportSlide{{Title: "x", Blocks: blocks}}}
	WriteMarkdown(&md, rep)
	s := md.String()
	if strings.Contains(s, "SECRET TEXT") || strings.Contains(s, "slide_id") {
		t.Fatalf("leak: %s", s)
	}
	for _, want := range []string{"Nps · Score", "Älg", "Nickname", "Heat"} {
		if !strings.Contains(s, want) {
			t.Errorf("generic lacks %q:\n%s", want, s)
		}
	}
	// A slide type with no rendering gets the generic table.
	in := reportFixture()
	in.Presentation.Slides = []model.Slide{{ID: "n", Type: model.MultipleChoice, Title: "No options"}}
	in.Results = map[string]*live.Results{"n": {Respondents: 2, Heat: []int{4}}}
	rep = BuildReport(in)
	if len(rep.Slides[0].Blocks) == 0 || rep.Slides[0].Blocks[0].Kind != KindTable {
		t.Fatalf("%+v", rep.Slides[0].Blocks)
	}
	if humanKey("") != "" || scalarText(true) != "✓" || scalarText(false) != "–" {
		t.Fatal("helpers")
	}
	if _, ok := recordTable("x", []any{map[string]any{"id": "1"}}); ok {
		t.Fatal("empty table")
	}
}

func TestTrendInSections(t *testing.T) {
	rep := fixtureReport(t)
	rep.Trend = &TrendSection{Sessions: [][]string{{"#1", "2026-01-01", "5"}}, Tables: []TrendTable{{Title: "Q", Rows: [][]string{{"", "mean", "3"}, {"x"}}}}, MinGroup: 5}
	var buf bytes.Buffer
	if err := WriteDOCX(&buf, rep); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(unzip(t, buf.Bytes())["word/document.xml"]), "Medelvärde") {
		t.Fatal("trend missing")
	}
}

func TestDarkThemeDocuments(t *testing.T) {
	in := reportFixture()
	in.Presentation.Settings.Theme = "dark"
	in.Presentation.Settings.PrimaryColor = ""
	rep := BuildReport(in)
	var buf bytes.Buffer
	WriteDOCX(&buf, rep)
	if !strings.Contains(string(unzip(t, buf.Bytes())["word/styles.xml"]), "1F1F1F") {
		t.Fatal("dark theme text on white paper")
	}
	buf.Reset()
	WriteRTF(&buf, rep)
	if !strings.Contains(buf.String(), `\red31\green31\blue31`) {
		t.Fatal("rtf colours")
	}
}

func TestRasterHelpers(t *testing.T) {
	if hexColor("bad").A != 255 || luminance("#ffffff") < 0.99 {
		t.Fatal("colours")
	}
	if _, _, ok := imageSize([]byte("nope")); ok {
		t.Fatal("size")
	}
	// A logo that does not decode is skipped.
	cv := newRasterCanvas(100, 100, 1, nil)
	cv.newPage("#ffffff")
	cv.image(&Logo{Data: []byte("x"), MIME: "image/png"}, 0, 0, 10, 10)
	cv.line(1, 1, 1, 1, 1, "#000000")
	cv.rect(0, 0, 0, 5, "#000000")
	cv.fill([][2]float64{{1, 1}}, "#000000")
	cv.fill([][2]float64{{-50, -50}, {-40, -50}, {-40, -40}}, "#000000")
	cv.textUp(0, 0, 10, 10, 9, "#000000", "")
	cv.finish()
}

// TestDOCX_ConvertsWithLibreOffice is an optional check that an office
// suite opens the Word and RTF files (PLENUM_SOFFICE_TEST=1).
func TestDOCX_ConvertsWithLibreOffice(t *testing.T) {
	bin, err := exec.LookPath("soffice")
	if err != nil || os.Getenv("PLENUM_SOFFICE_TEST") != "1" {
		t.Skip("soffice check disabled")
	}
	rep := fixtureReport(t)
	dir := t.TempDir()
	for _, f := range []string{"docx", "rtf"} {
		out, err := RenderDocument(rep, f)
		if err != nil {
			t.Fatal(err)
		}
		src := filepath.Join(dir, "r."+f)
		os.WriteFile(src, out.Data, 0o600)
		o, err := exec.Command(bin, "--headless", "--convert-to", "txt:Text (encoded):UTF8", "--outdir", filepath.Join(dir, f), src).CombinedOutput()
		if err != nil {
			t.Fatalf("%v %s", err, o)
		}
		txt, err := os.ReadFile(filepath.Join(dir, f, "r.txt"))
		if err != nil || !strings.Contains(string(txt), "Vilken färg") {
			t.Fatalf("%s: %v %q", f, err, o)
		}
	}
}
