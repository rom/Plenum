package export

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func mediaPres() *model.Presentation {
	return &model.Presentation{ID: "p", Title: "Media", Settings: model.Settings{Language: "fi"}, Slides: []model.Slide{
		{ID: "ic", Type: model.ImageChoice, Title: "Logo", Options: []model.Option{
			{ID: "a", Label: "Red", Image: "/media/a", Alt: "red logo"}, {ID: "b", Image: "/media/b", Alt: "=blue logo"}}},
		{ID: "sl", Type: model.Slider, Title: "Warmth", MinValue: 0, MaxValue: 10, Step: 1, Unit: "°C", CorrectValue: fptr(7)},
		{ID: "nu", Type: model.Number, Title: "Guess", MaxValue: 10, Step: 1, CorrectValue: fptr(3)},
	}}
}

func mediaResults() map[string]*live.Results {
	return map[string]*live.Results{
		"ic": {Respondents: 3, Options: []live.OptionResult{{ID: "a", Label: "Red", Count: 1, Percent: 33.3}, {ID: "b", Label: "=blue logo", Count: 2, Percent: 66.7}}},
		"sl": {Respondents: 4, Number: &live.NumberResult{Count: 4, Mean: 7.5, Median: 7.5, Min: 5, Max: 10, Correct: fptr(7), Tolerance: fptr(0.5), MAE: fptr(1.5), Within: fptr(50),
			Bins: []live.Bin{{From: 5, To: 5, Count: 1}, {From: 7, To: 7, Count: 1}}}},
		"nu": {Respondents: 1, Number: &live.NumberResult{Count: 1, Mean: 3, Median: 3, Min: 3, Max: 3, Correct: fptr(3)}},
	}
}

func TestBuild_LogicImageChoiceAndSlider(t *testing.T) {
	p := mediaPres()
	res := &store.Results{Responses: []store.Response{
		{SlideID: "ic", ParticipantID: "x", Answer: model.Answer{Choices: []string{"b"}}},
		{SlideID: "sl", ParticipantID: "x", Answer: model.Answer{Number: fptr(8)}},
	}}
	sheets := Build(p, res, map[string]int{}, mediaResults())
	var all strings.Builder
	for _, sh := range sheets {
		for _, r := range sh.Rows {
			all.WriteString(strings.Join(r, "|") + "\n")
		}
	}
	text := all.String()
	for _, want := range []string{"image_choice|Logo|Red|1", "image_choice|Logo|=blue logo|2", "Target ✓||7 °C", "Mean absolute error|4|1.5 °C",
		"Within ± 0.5 °C|4||50", "Correct ✓||3", "|Logo|0|P-", "|=blue logo|", "|Warmth|0|P-"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "Guess|Mean absolute") {
		t.Error("closeness rows on a number slide")
	}
}

func TestDescribe_EncodingAltFallback(t *testing.T) {
	p := mediaPres()
	if got := describe(&p.Slides[0], model.Answer{Choices: []string{"a", "b"}}); got != "Red; =blue logo" {
		t.Errorf("describe %q", got)
	}
	if got := describe(&p.Slides[1], model.Answer{Number: fptr(2.5)}); got != "2.5 °C" {
		t.Errorf("slider %q", got)
	}
}

func TestBuildReport_LogicSliderStats(t *testing.T) {
	in := ReportInput{Presentation: mediaPres(), Results: mediaResults(), Now: time.Unix(0, 0)}
	rep := BuildReport(in)
	var sl *ReportSlide
	for i := range rep.Slides {
		if rep.Slides[i].Title == "Warmth" {
			sl = &rep.Slides[i]
		}
	}
	if sl == nil || len(sl.Blocks) != 3 {
		t.Fatalf("slider slide %+v", sl)
	}
	stats := sl.Blocks[2]
	want := [][]string{{"Tavoitearvo", "7 °C"}, {"Toleranssi", "± 0.5 °C"}, {"Keskimääräinen poikkeama", "1.5 °C"}, {"Toleranssin sisällä", "50 %"}}
	for i, row := range want {
		if strings.Join(stats.Rows[i], "=") != strings.Join(row, "=") {
			t.Errorf("row %d: %q", i, stats.Rows[i])
		}
	}
	for _, r := range sl.Blocks[1].Rows {
		if r[0] == rep.L.Correct {
			t.Error("slider target shown as a correct answer")
		}
	}
	// All three writers render it.
	var md, pdf, pptx bytes.Buffer
	if err := WriteMarkdown(&md, rep); err != nil || !strings.Contains(md.String(), "Keskimääräinen poikkeama") {
		t.Fatalf("markdown %v", err)
	}
	if err := WritePDF(&pdf, rep); err != nil || pdf.Len() == 0 {
		t.Fatal(err)
	}
	if err := WritePPTX(&pptx, rep); err != nil || pptx.Len() == 0 {
		t.Fatal(err)
	}
}

func TestSliderBlocks_EdgeMissingFigures(t *testing.T) {
	p := mediaPres()
	r := &live.Results{Number: &live.NumberResult{Count: 1, Correct: fptr(7)}}
	if b := sliderBlocks(&p.Slides[1], r, "xx"); b != nil {
		t.Errorf("blocks without closeness %+v", b)
	}
	r.Number.MAE, r.Number.Within, r.Number.Tolerance = fptr(1), fptr(100), fptr(1)
	p.Slides[1].Unit = ""
	b := sliderBlocks(&p.Slides[1], r, "xx")
	if len(b) != 1 || b[0].Rows[0][0] != "Target" || b[0].Rows[0][1] != "7" {
		t.Errorf("fallback language %+v", b)
	}
	if sliderBlocks(&p.Slides[2], r, "en") != nil {
		t.Error("number slide got slider blocks")
	}
}
