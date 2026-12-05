package export

import (
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
)

// Start, pause and end slides take no answers: reports leave them out.
func TestBuildReport_LogicSkipsSpecialSlides(t *testing.T) {
	p := &model.Presentation{Title: "Day", Slides: []model.Slide{
		{ID: "st", Type: model.Start, Agenda: []string{"Intro"}},
		{ID: "mc", Type: model.MultipleChoice, Title: "Pick", Options: []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}},
		{ID: "br", Type: model.Pause, BreakMinutes: 10},
		{ID: "en", Type: model.End, ShowSummary: true},
	}}
	rep := BuildReport(ReportInput{Presentation: p, Now: time.Unix(0, 0)})
	if len(rep.Slides) != 1 || rep.Slides[0].Title != "Pick" {
		t.Fatalf("report slides %+v", rep.Slides)
	}
}
