package export

import (
	"bytes"
	"errors"
	"image"
	"testing"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func TestParticipantSheets(t *testing.T) {
	fx := reportFixture()
	p := fx.Presentation
	p.Settings.Language = "da"
	d := &store.ParticipantData{
		Responses: []store.Response{{SlideID: "mc", Round: 1, Answer: model.Answer{Choices: []string{"a"}}, CreatedAt: 1}, {SlideID: "gone", Round: 1}},
		Entries:   []store.Entry{{SlideID: "ot", Round: 1, Body: "Min tekst", Status: "visible", CreatedAt: 2}},
		Questions: []store.Question{{Body: "Mit spørgsmål", Status: "visible", CreatedAt: 3}},
	}
	sheets := ParticipantSheets(p, d)
	if len(sheets) != 3 || sheets[0].Name != "Svar" || sheets[0].Rows[1][2] != "Röd" || sheets[0].Rows[2][0] != "" || sheets[2].Rows[1][0] != "Mit spørgsmål" {
		t.Fatalf("%+v", sheets)
	}
	p.Settings.Language = "xx"
	if ParticipantSheets(p, &store.ParticipantData{})[0].Name != "Answers" {
		t.Fatal("fallback language")
	}
}

func TestTableSubtitle(t *testing.T) {
	if TableSubtitle("sv", "breakdown") != "Uppdelning" || TableSubtitle("xx", "usage") != "Usage" || TableSubtitle("fi", "nope") != "" {
		t.Fatal("subtitles")
	}
	for _, l := range []string{"en", "sv", "nb", "da", "fi"} {
		if len(tableTitles[l]) != len(tableTitles["en"]) || contentText[l].Notes == "" || answerText[l].Answers == "" {
			t.Fatalf("missing labels for %s", l)
		}
	}
}

// BenchmarkRenderJPGMaxPages renders the largest picture export (the
// page limit of a long table).
func BenchmarkRenderJPGMaxPages(b *testing.B) {
	rows := [][]string{{"Name", "A", "B"}}
	for i := 0; i < MaxDocRows; i++ {
		rows = append(rows, []string{"Rad nummer " + string(rune('A'+i%26)), "12", "34"})
	}
	rep := TableReport(TableMeta{Title: "Big"}, []Sheet{{Name: "S", Rows: rows}})
	for b.Loop() {
		if _, err := RenderDocument(rep, "jpg"); err != nil {
			b.Fatal(err)
		}
	}
}

func TestCanvasLogo(t *testing.T) {
	logo := testLogo(t)
	sv := &svgCanvas{w: 100, h: 100}
	sv.newPage("#ffffff")
	sv.image(logo, 1, 1, 20, 10)
	sv.image(&Logo{Data: []byte{0xff, 0xd8}, MIME: "image/jpeg"}, 1, 1, 20, 10)
	doc := sv.document(0, "t", "en")
	checkSVG(t, "logo", doc)
	if !bytes.Contains(doc, []byte("data:image/png;base64,")) || !bytes.Contains(doc, []byte("data:image/jpeg;base64,")) {
		t.Fatal("logo not embedded")
	}
	var got *image.RGBA
	rc := newRasterCanvas(100, 100, 1, func(img *image.RGBA) error { got = img; return nil })
	rc.newPage("#ffffff")
	rc.image(logo, 0, 0, 40, 20)
	rc.image(logo, 50, 50, 40, 20) // decoded once
	rc.finish()
	if r, _, _, _ := got.At(1, 0).RGBA(); r>>8 < 150 {
		t.Fatalf("logo pixel %v", got.At(1, 0))
	}
	// A failing page sink surfaces as an error.
	bad := newRasterCanvas(10, 10, 1, func(*image.RGBA) error { return errors.New("sink") })
	bad.newPage("#000000")
	bad.newPage("#000000")
	if bad.err == nil {
		t.Fatal("sink error lost")
	}
}
