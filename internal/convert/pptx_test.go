package convert

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
)

const nsR = `xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`

func pic(rid string, cx, cy int) string {
	return fmt.Sprintf(`<p:pic><p:blipFill><a:blip r:embed="%s"/></p:blipFill><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm></p:spPr></p:pic>`, rid, cx, cy)
}

func slideWithPics(title string, pics ...string) string {
	return `<?xml version="1.0" encoding="UTF-8"?><p:sld ` + nsP + ` ` + nsR + `><p:cSld><p:spTree>` + shape("title", title) + strings.Join(pics, "") + `</p:spTree></p:cSld></p:sld>`
}

func rels(entries ...[3]string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for _, e := range entries {
		mode := ""
		if strings.HasPrefix(e[2], "http") {
			mode = ` TargetMode="External"`
		}
		b.WriteString(fmt.Sprintf(`<Relationship Id="%s" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/%s" Target="%s"%s/>`, e[0], e[1], e[2], mode))
	}
	b.WriteString(`</Relationships>`)
	return b.String()
}

func notesXML(paras ...string) string {
	return `<?xml version="1.0"?><p:notes ` + nsP + `><p:cSld><p:spTree>` + shape("sldImg") + shape("body", paras...) + shape("sldNum", "7") + `</p:spTree></p:cSld></p:notes>`
}

func pngOf(w, h int, c color.Color) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

// pngHeader returns a syntactically valid PNG signature and IHDR chunk
// claiming the given size (no pixel data).
func pngHeader(w, h uint32) []byte {
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8], ihdr[9] = 8, 6
	binary.Write(&b, binary.BigEndian, uint32(13))
	chunk := append([]byte("IHDR"), ihdr...)
	b.Write(chunk)
	binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(chunk))
	return b.Bytes()
}

func TestParsePPTX_NotesAndMainPicture(t *testing.T) {
	small, big := pngOf(4, 4, color.Black), pngOf(8, 6, color.White)
	data := pptx(t, map[string]string{
		"ppt/slides/slide1.xml":             slideWithPics("Overview", pic("rId2", 100, 100), pic("rId3", 9000, 5000), pic("rId9", 1, 1)),
		"ppt/slides/_rels/slide1.xml.rels":  rels([3]string{"rId1", "notesSlide", "../notesSlides/notesSlide1.xml"}, [3]string{"rId2", "image", "../media/logo.png"}, [3]string{"rId3", "image", "../media/photo.png"}),
		"ppt/notesSlides/notesSlide1.xml":   notesXML("Remember to smile", "Mention the budget &amp; timeline"),
		"ppt/media/logo.png":                string(small),
		"ppt/media/photo.png":               string(big),
		"ppt/slides/slide2.xml":             slideWithPics("Same photo again", pic("rId7", 10, 10)),
		"ppt/slides/_rels/slide2.xml.rels":  rels([3]string{"rId7", "image", "/ppt/media/photo.png"}),
		"ppt/slides/slide3.xml":             slideWithPics("No rels"),
		"ppt/slides/slide4.xml":             slideWithPics("Notes elsewhere", pic("rIdX", 5, 5)),
		"ppt/slides/_rels/slide4.xml.rels":  rels([3]string{"rId1", "notesSlide", "../notesSlides/missing.xml"}),
		"ppt/slides/slide5.xml":             slideWithPics("EMF picture", pic("rId1", 5, 5)),
		"ppt/slides/_rels/slide5.xml.rels":  rels([3]string{"rId1", "image", "../media/image.emf"}),
		"ppt/media/image.emf":               "not an image",
		"ppt/notesSlides/_rels/x.xml.rels":  "<x/>",
		"[Content_Types].xml":               "<Types/>",
		"ppt/presentation.xml":              "<p/>",
		"ppt/slideLayouts/slideLayout1.xml": "<p/>",
	})
	got, err := ParsePPTX(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 {
		t.Fatalf("%d slides", len(got))
	}
	if got[0].Notes != "Remember to smile\nMention the budget & timeline" {
		t.Fatalf("notes %q", got[0].Notes)
	}
	if !bytes.Equal(got[0].ImageData, big) {
		t.Fatal("largest picture should be chosen")
	}
	if !bytes.Equal(got[1].ImageData, big) {
		t.Fatal("absolute part name should resolve")
	}
	if got[2].ImageData != nil || got[2].Notes != "" || got[3].ImageData != nil || got[3].Notes != "" {
		t.Fatalf("unexpected: %+v %+v", got[2], got[3])
	}
	// The EMF part is returned as raw bytes; SanitizeImage rejects it.
	if _, _, err := SanitizeImage(got[4].ImageData); !errors.Is(err, ErrImage) {
		t.Fatal("emf must be rejected")
	}
}

func TestParsePPTX_MaliciousRelationshipTargets(t *testing.T) {
	img := string(pngOf(2, 2, color.Black))
	for _, target := range []string{
		"../../../../etc/passwd", "../../media/x.png", "../media/../../x.png", "/etc/passwd", "../notesSlides/notesSlide1.xml",
		"https://evil.example/x.png", "file:///etc/passwd", `..\media\x.png`, "../media/x.png?x", "", "../media/missing.png",
	} {
		t.Run(target, func(t *testing.T) {
			data := pptx(t, map[string]string{
				"ppt/slides/slide1.xml":            slideWithPics("T", pic("rId1", 10, 10)),
				"ppt/slides/_rels/slide1.xml.rels": rels([3]string{"rId1", "image", target}),
				"ppt/media/x.png":                  img,
				"ppt/notesSlides/notesSlide1.xml":  notesXML("secret"),
				"x.png":                            img,
				"etc/passwd":                       "root:x:0:0",
			})
			got, err := ParsePPTX(data)
			if err != nil {
				t.Fatal(err)
			}
			if got[0].ImageData != nil {
				t.Fatalf("target %q must not resolve", target)
			}
		})
	}
	// A notes relationship pointing at media (or outside) is ignored too.
	data := pptx(t, map[string]string{
		"ppt/slides/slide1.xml":            slideWithPics("T"),
		"ppt/slides/_rels/slide1.xml.rels": rels([3]string{"rId1", "notesSlide", "../../docProps/core.xml"}),
		"docProps/core.xml":                notesXML("leak"),
	})
	if got, err := ParsePPTX(data); err != nil || got[0].Notes != "" {
		t.Fatalf("%v %+v", err, got)
	}
}

func TestParsePPTX_TraversalEntryNamesIgnored(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"ppt/slides/slide1.xml":            slideWithPics("T", pic("rId1", 10, 10)),
		"ppt/slides/_rels/slide1.xml.rels": rels([3]string{"rId1", "image", "../media/x.png"}),
		"ppt/media/../media/x.png":         string(pngOf(2, 2, color.Black)),
		"/ppt/slides/slide2.xml":           slideWithPics("abs"),
		`ppt\slides\slide3.xml`:            slideWithPics("backslash"),
		"../ppt/slides/slide4.xml":         slideWithPics("escape"),
	} {
		w, _ := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		w.Write([]byte(body))
	}
	z.Close()
	got, err := ParsePPTX(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ImageData != nil {
		t.Fatalf("%+v", got)
	}
}

func TestParsePPTX_Limits(t *testing.T) {
	t.Run("too many parts", func(t *testing.T) {
		files := map[string]string{"ppt/slides/slide1.xml": slideWithPics("T")}
		for i := 0; i < MaxZipEntries; i++ {
			files[fmt.Sprintf("junk/%d", i)] = ""
		}
		if _, err := ParsePPTX(pptx(t, files)); err == nil || !strings.Contains(err.Error(), "too many parts") {
			t.Fatal(err)
		}
	})
	t.Run("huge picture skipped", func(t *testing.T) {
		huge := append(pngOf(2, 2, color.Black), bytes.Repeat([]byte{0}, MaxImagePartBytes)...)
		got, err := ParsePPTX(pptx(t, map[string]string{
			"ppt/slides/slide1.xml":            slideWithPics("T", pic("rId1", 10, 10)),
			"ppt/slides/_rels/slide1.xml.rels": rels([3]string{"rId1", "image", "../media/huge.png"}),
			"ppt/media/huge.png":               string(huge),
		}))
		if err != nil || got[0].ImageData != nil {
			t.Fatalf("%v", err)
		}
	})
	t.Run("picture lies about its size", func(t *testing.T) {
		// A header that claims a tiny size does not let a large part through.
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		w, _ := z.Create("ppt/slides/slide1.xml")
		w.Write([]byte(slideWithPics("T", pic("rId1", 10, 10))))
		w, _ = z.Create("ppt/slides/_rels/slide1.xml.rels")
		w.Write([]byte(rels([3]string{"rId1", "image", "../media/x.png"})))
		w, _ = z.CreateRaw(&zip.FileHeader{Name: "ppt/media/x.png", Method: zip.Store, UncompressedSize64: 10, CompressedSize64: MaxImagePartBytes + 10, CRC32: 0})
		w.Write(make([]byte, MaxImagePartBytes+10))
		z.Close()
		got, err := ParsePPTX(buf.Bytes())
		if err == nil && got[0].ImageData != nil {
			t.Fatal("oversized part accepted")
		}
	})
	t.Run("notes zip bomb", func(t *testing.T) {
		bomb := notesXML(strings.Repeat("a", MaxSlideXMLBytes+1))
		_, err := ParsePPTX(pptx(t, map[string]string{
			"ppt/slides/slide1.xml":            slideWithPics("T"),
			"ppt/slides/_rels/slide1.xml.rels": rels([3]string{"rId1", "notesSlide", "../notesSlides/n.xml"}),
			"ppt/notesSlides/n.xml":            bomb,
		}))
		if !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
	})
	t.Run("rels bomb", func(t *testing.T) {
		_, err := ParsePPTX(pptx(t, map[string]string{
			"ppt/slides/slide1.xml":            slideWithPics("T"),
			"ppt/slides/_rels/slide1.xml.rels": "<Relationships>" + strings.Repeat(" ", MaxRelsBytes) + "</Relationships>",
		}))
		if !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
	})
	t.Run("malformed rels and notes", func(t *testing.T) {
		for name, files := range map[string]map[string]string{
			"rels": {"ppt/slides/slide1.xml": slideWithPics("T"), "ppt/slides/_rels/slide1.xml.rels": "<Relationships><oops"},
			"notes": {"ppt/slides/slide1.xml": slideWithPics("T"), "ppt/slides/_rels/slide1.xml.rels": rels([3]string{"rId1", "notesSlide", "../notesSlides/n.xml"}),
				"ppt/notesSlides/n.xml": "<p:notes><unclosed>"},
			"deep notes": {"ppt/slides/slide1.xml": slideWithPics("T"), "ppt/slides/_rels/slide1.xml.rels": rels([3]string{"rId1", "notesSlide", "../notesSlides/n.xml"}),
				"ppt/notesSlides/n.xml": strings.Repeat("<a>", 300) + strings.Repeat("</a>", 300)},
		} {
			if _, err := ParsePPTX(pptx(t, files)); !errors.Is(err, ErrInvalid) {
				t.Errorf("%s: %v", name, err)
			}
		}
	})
	t.Run("picture budget", func(t *testing.T) {
		cache := map[string][]byte{}
		budget := int64(MaxTotalImageBytes)
		data := pptx(t, map[string]string{"ppt/media/a.png": "x"})
		zr, _ := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		idx, _ := indexZip(zr)
		r := map[string]relationship{"r": {ID: "r", Type: "x/image", Target: "../media/a.png"}}
		if b := mainPicture([]picRef{{rid: "r"}, {rid: "missing"}}, r, idx, cache, &budget); b != nil {
			t.Fatal("budget exceeded but picture returned")
		}
		if b := mainPicture([]picRef{{rid: "r"}}, r, idx, cache, &budget); b != nil {
			t.Fatal("cached failure should stay a failure")
		}
	})
}

func TestParsePPTX_XXE(t *testing.T) {
	xxe := `<?xml version="1.0"?><!DOCTYPE p [<!ENTITY xxe SYSTEM "file:///etc/passwd">]><p:notes ` + nsP + `><p:cSld><p:spTree><p:sp><p:nvSpPr><p:nvPr><p:ph type="body"/></p:nvPr></p:nvSpPr><p:txBody><a:p><a:r><a:t>&xxe;</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:notes>`
	_, err := ParsePPTX(pptx(t, map[string]string{
		"ppt/slides/slide1.xml":            slideWithPics("T"),
		"ppt/slides/_rels/slide1.xml.rels": rels([3]string{"rId1", "notesSlide", "../notesSlides/n.xml"}),
		"ppt/notesSlides/n.xml":            xxe,
	}))
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("external entity must not be resolved: %v", err)
	}
	// Billion laughs in a slide: entities are never expanded.
	lol := `<?xml version="1.0"?><!DOCTYPE l [<!ENTITY a "aaaaaaaaaa"><!ENTITY b "&a;&a;&a;&a;&a;&a;&a;&a;&a;&a;">]><p:sld ` + nsP + `><p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>&b;</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>`
	if _, err := ParsePPTX(pptx(t, map[string]string{"ppt/slides/slide1.xml": lol})); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}

func TestSanitizeImage(t *testing.T) {
	t.Run("png", func(t *testing.T) {
		in := append(pngOf(3, 2, color.RGBA{1, 2, 3, 255}), []byte("trailing<script>")...)
		mime, out, err := SanitizeImage(in)
		if err != nil || mime != "image/png" || bytes.Contains(out, []byte("script")) {
			t.Fatal(err, mime)
		}
		if c, _ := png.DecodeConfig(bytes.NewReader(out)); c.Width != 3 || c.Height != 2 {
			t.Fatal(c)
		}
	})
	t.Run("jpeg drops metadata", func(t *testing.T) {
		var buf bytes.Buffer
		jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 5, 5)), nil)
		b := buf.Bytes()
		// Insert an APP1 (EXIF) segment right after SOI.
		exif := append([]byte{0xFF, 0xE1, 0x00, 0x10}, []byte("Exif\x00\x00GPS-SECRET")...)
		withExif := append(append(append([]byte{}, b[:2]...), exif...), b[2:]...)
		mime, out, err := SanitizeImage(withExif)
		if err != nil || mime != "image/jpeg" || bytes.Contains(out, []byte("GPS-SECRET")) {
			t.Fatal(err, mime)
		}
	})
	t.Run("gif becomes png", func(t *testing.T) {
		var buf bytes.Buffer
		gif.Encode(&buf, image.NewPaletted(image.Rect(0, 0, 4, 4), []color.Color{color.Black, color.White}), nil)
		if mime, _, err := SanitizeImage(buf.Bytes()); err != nil || mime != "image/png" {
			t.Fatal(err, mime)
		}
	})
	for name, in := range map[string][]byte{
		"svg":       []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"empty":     nil,
		"garbage":   []byte("hello"),
		"huge":      pngHeader(100000, 100000),
		"too many":  pngHeader(5000, 5000),
		"too wide":  pngHeader(MaxImageSide+1, 1),
		"zero":      pngHeader(0, 10),
		"truncated": pngHeader(10, 10),
		"webp":      []byte("RIFF\x00\x00\x00\x00WEBPVP8 "),
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := SanitizeImage(in); !errors.Is(err, ErrImage) {
				t.Fatal(err)
			}
		})
	}
}

func TestSuggest_NotesAndImages(t *testing.T) {
	src := []SourceSlide{
		{Title: "Goals", Bullets: []string{"A", "B"}, Notes: "Say hello", Image: "/media/abc"},
		{Title: "Why?", Notes: "Pause here"},
	}
	p := Suggest("Deck", src, SuggestOptions{Language: "en", IncludeContent: true})
	if p.Slides[0].Type != model.Content || p.Slides[0].Image != "/media/abc" || !strings.HasPrefix(p.Slides[0].Notes, "Say hello\n\n") {
		t.Fatalf("%+v", p.Slides[0])
	}
	if p.Slides[1].Notes != "" {
		t.Fatal("notes belong to the content slide")
	}
	p = Suggest("Deck", src, SuggestOptions{Language: "en"})
	if p.Slides[0].Notes != "Say hello" || p.Slides[1].Notes != "Pause here" || p.Slides[0].Image != "" {
		t.Fatalf("%+v", p.Slides)
	}
	if err := model.Normalize(p); err != nil {
		t.Fatal(err)
	}
}
