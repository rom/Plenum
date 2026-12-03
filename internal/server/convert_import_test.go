package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/convert"
	"github.com/rom/plenum/internal/model"
)

func zipOf(t *testing.T, files map[string][]byte) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(body)
	}
	zw.Close()
	return buf.Bytes()
}

const picSlide = `<?xml version="1.0"?><p:sld xmlns:p="p" xmlns:a="a" xmlns:r="r"><p:cSld><p:spTree>
<p:sp><p:nvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:txBody><a:p><a:r><a:t>%s</a:t></a:r></a:p></p:txBody></p:sp>
<p:pic><p:blipFill><a:blip r:embed="rId2"/></p:blipFill><p:spPr><a:xfrm><a:ext cx="100" cy="100"/></a:xfrm></p:spPr></p:pic>
</p:spTree></p:cSld></p:sld>`

const picRels = `<Relationships><Relationship Id="rId1" Type="http://x/notesSlide" Target="../notesSlides/notesSlide1.xml"/><Relationship Id="rId2" Type="http://x/image" Target="../media/image1.png"/></Relationships>`

const notesPart = `<p:notes xmlns:p="p" xmlns:a="a"><p:cSld><p:spTree><p:sp><p:nvSpPr><p:nvPr><p:ph type="body"/></p:nvPr></p:nvSpPr><p:txBody><a:p><a:r><a:t>Tala långsamt</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:notes>`

func pptxWithPictures(t *testing.T, img []byte) []byte {
	return zipOf(t, map[string][]byte{
		"ppt/slides/slide1.xml":            []byte(strings.Replace(picSlide, "%s", "Första", 1)),
		"ppt/slides/_rels/slide1.xml.rels": []byte(picRels),
		"ppt/slides/slide2.xml":            []byte(strings.Replace(picSlide, "%s", "Andra", 1)),
		"ppt/slides/_rels/slide2.xml.rels": []byte(strings.Replace(picRels, "rId1", "rIdX", 1)),
		"ppt/notesSlides/notesSlide1.xml":  []byte(notesPart),
		"ppt/media/image1.png":             img,
	})
}

func TestConvertSlides_PicturesAndNotes(t *testing.T) {
	e := newEnv(t)
	c := e.admin
	var out struct {
		Source       []convert.SourceSlide `json:"source"`
		Presentation model.Presentation    `json:"presentation"`
		Images       imageReport           `json:"images"`
	}
	img := append(pngBytes(20, 10), []byte("trailing junk")...)
	r := c.raw("POST", "/api/v1/convert/slides?include_content=1&qa=0&rating=0", bytes.NewReader(pptxWithPictures(t, img)), nil)
	r.json(t, &out)
	if r.code != 200 || out.Images != (imageReport{Found: 2, Stored: 2}) {
		t.Fatalf("%d %s", r.code, r.body)
	}
	s := out.Presentation.Slides
	if s[0].Type != model.Content || !strings.HasPrefix(s[0].Image, "/media/") || s[0].Image != s[2].Image {
		t.Fatalf("picture should be stored once and attached: %+v", s)
	}
	if !strings.HasPrefix(s[0].Notes, "Tala långsamt") || out.Source[0].Notes != "Tala långsamt" {
		t.Fatalf("notes: %q", s[0].Notes)
	}
	if strings.Contains(string(r.body), "image_data") || strings.Contains(string(r.body), "ImageData") {
		t.Fatal("raw picture bytes must not be returned")
	}
	m := e.client().raw("GET", s[0].Image, nil, nil)
	if m.code != 200 || m.header.Get("Content-Type") != "image/png" || bytes.Contains(m.body, []byte("trailing junk")) {
		t.Fatalf("%d %s", m.code, m.header.Get("Content-Type"))
	}
	var list []json.RawMessage
	c.do("GET", "/api/v1/media", nil).json(t, &list)
	if len(list) != 1 {
		t.Fatalf("%d media stored", len(list))
	}

	// Without content slides, pictures are not stored.
	r = c.raw("POST", "/api/v1/convert/slides", bytes.NewReader(pptxWithPictures(t, img)), nil)
	out.Presentation = model.Presentation{}
	r.json(t, &out)
	if r.code != 200 || out.Images != (imageReport{Found: 2, Skipped: 2}) {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// Pictures that are not safe raster images are skipped.
	for name, bad := range map[string][]byte{
		"svg":     []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"garbage": []byte("GIF89a garbage"),
	} {
		r = c.raw("POST", "/api/v1/convert/slides?include_content=1", bytes.NewReader(pptxWithPictures(t, bad)), nil)
		out.Presentation = model.Presentation{}
		r.json(t, &out)
		if r.code != 200 || out.Images.Stored != 0 || out.Images.Skipped != 2 || out.Presentation.Slides[0].Image != "" {
			t.Fatalf("%s: %d %s", name, r.code, r.body)
		}
	}
	// Re-encoded pictures larger than the media limit are skipped.
	e.cfg.Media.MaxBytes = 100
	r = c.raw("POST", "/api/v1/convert/slides?include_content=1", bytes.NewReader(pptxWithPictures(t, pngBytes(200, 200))), nil)
	r.json(t, &out)
	if out.Images.Stored != 0 {
		t.Fatalf("%s", r.body)
	}
}

func TestConvertQuestions_API(t *testing.T) {
	e := newEnv(t)
	c := e.admin
	csv, _ := os.ReadFile("../convert/testdata/import/questions_errors.csv")
	var res convert.ImportResult
	r := c.raw("POST", "/api/v1/convert/questions?format=csv&language=sv&title=Mitt+quiz", bytes.NewReader(csv), map[string]string{"Content-Type": "text/csv"})
	r.json(t, &res)
	if r.code != 200 || res.Presentation.Title != "Mitt quiz" || len(res.Presentation.Slides) != 1 || len(res.Errors) != 6 || res.Presentation.Settings.Language != "sv" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// Nothing is stored by a preview.
	var list []json.RawMessage
	c.do("GET", "/api/v1/presentations", nil).json(t, &list)
	if len(list) != 0 {
		t.Fatal("preview must not create presentations")
	}
	// Saving the draft goes through the normal import.
	if r := c.do("POST", "/api/v1/presentations/import", res.Presentation); r.code != 201 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	for _, f := range []struct{ format, file string }{{"kahoot", "kahoot.xlsx"}, {"mentimeter", "mentimeter.xlsx"}, {"csv", "questions.xlsx"}} {
		b, _ := os.ReadFile("../convert/testdata/import/" + f.file)
		r := c.raw("POST", "/api/v1/convert/questions?format="+f.format+"&language=zz", bytes.NewReader(b), nil)
		r.json(t, &res)
		if r.code != 200 || len(res.Presentation.Slides) == 0 || res.Presentation.Settings.Language != "en" {
			t.Fatalf("%s: %d %s", f.file, r.code, r.body)
		}
	}
	md := convert.MarshalMarkdown(func() *model.Presentation {
		p := &model.Presentation{Title: "MD", Slides: []model.Slide{{Type: model.WordCloud, Title: "Ord"}}}
		model.Normalize(p)
		return p
	}())
	if r := c.raw("POST", "/api/v1/convert/questions?format=markdown", bytes.NewReader(md), nil); r.code != 200 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	cases := []struct {
		path string
		body []byte
		code int
	}{
		{"/api/v1/convert/questions", csv, 400},
		{"/api/v1/convert/questions?format=pdf", csv, 400},
		{"/api/v1/convert/questions?format=csv", []byte("nonsense"), 422},
		{"/api/v1/convert/questions?format=kahoot", csv, 422},
		{"/api/v1/convert/questions?format=mentimeter", []byte("PK\x03\x04broken"), 422},
		{"/api/v1/convert/questions?format=markdown", []byte("## Q\n<!-- type: quiz -->\n- a\n- b\n"), 400},
		{"/api/v1/convert/questions?format=csv", make([]byte, MaxQuestionFileBytes+1), 413},
	}
	for _, tc := range cases {
		if r := c.raw("POST", tc.path, bytes.NewReader(tc.body), nil); r.code != tc.code {
			t.Errorf("%s: %d %s", tc.path, r.code, r.body)
		}
	}
	// Authorisation: analysts cannot create presentations; anonymous
	// callers are rejected.
	analyst := e.user("analyst@example.org", "analyst")
	if r := analyst.raw("POST", "/api/v1/convert/questions?format=csv", bytes.NewReader(csv), nil); r.code != 403 {
		t.Fatal(r.code)
	}
	if r := e.client().raw("POST", "/api/v1/convert/questions?format=csv", bytes.NewReader(csv), nil); r.code != 401 {
		t.Fatal(r.code)
	}
}

func TestMarkdownDocument_ImportExport(t *testing.T) {
	e := newEnv(t)
	c := e.admin
	src := &model.Presentation{Title: "Markdown åäö", Settings: model.Settings{Theme: "forest"}, Slides: []model.Slide{
		{Type: model.Quiz, Title: "2+2?", Options: []model.Option{{ID: "a", Label: "3"}, {ID: "b", Label: "4"}}, Correct: []string{"b"}},
		{Type: model.Content, Title: "Info", Body: "- not a list\nText", Notes: "Notes"},
	}}
	p := c.createPres(src)
	r := c.raw("GET", "/api/v1/presentations/"+p.ID+"/document?format=md", nil, nil)
	if r.code != 200 || !strings.HasPrefix(r.header.Get("Content-Type"), "text/markdown") || !strings.Contains(r.header.Get("Content-Disposition"), `filename="markdown-aao.md"`) {
		t.Fatalf("%d %v", r.code, r.header)
	}
	if !strings.Contains(string(r.body), "- [x] 4") {
		t.Fatal(string(r.body))
	}
	md := r.body
	r = c.raw("POST", "/api/v1/presentations/import", bytes.NewReader(md), map[string]string{"Content-Type": "text/markdown; charset=utf-8"})
	var back model.Presentation
	r.json(t, &back)
	if r.code != 201 || back.ID == p.ID || back.Title != p.Title || len(back.Slides) != 2 || back.Settings.Theme != "forest" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	a, _ := json.Marshal(p.Slides)
	b, _ := json.Marshal(back.Slides)
	if string(a) != string(b) {
		t.Fatalf("round trip\n%s\n%s", a, b)
	}
	// ?format=md also selects Markdown, a BOM is fine.
	if r := c.raw("POST", "/api/v1/presentations/import?format=md", bytes.NewReader(append([]byte("\xef\xbb\xbf"), md...)), nil); r.code != 201 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	for name, body := range map[string][]byte{
		"not utf8":   []byte("## \xff\xfe\n"),
		"bad type":   []byte("## x\n<!-- type: nope -->\n"),
		"invalid":    []byte("## Q\n<!-- type: quiz -->\n- a\n- b\n"),
		"empty":      []byte(""),
		"bad config": []byte("## Q\n<!-- config: {\"budget\":\"x\"} -->\n"),
	} {
		if r := c.raw("POST", "/api/v1/presentations/import", bytes.NewReader(body), map[string]string{"Content-Type": "text/markdown"}); r.code != 400 {
			t.Errorf("%s: %d %s", name, r.code, r.body)
		}
	}
	// Others cannot export someone else's presentation.
	other := e.user("p@example.org", "presenter")
	if r := other.raw("GET", "/api/v1/presentations/"+p.ID+"/document?format=md", nil, nil); r.code != 404 && r.code != 403 {
		t.Fatal(r.code)
	}
}
