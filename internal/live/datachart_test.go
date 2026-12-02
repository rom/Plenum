package live

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func TestDataChart_ReachesPhonesAndScreens(t *testing.T) {
	p := deck()
	_, i := p.SlideByID("ct")
	p.Slides[i].DataChart = &model.DataChart{Type: "donut", Labels: []string{"Yes", "No"},
		Series: []model.ChartSeries{{Name: "Votes", Values: []float64{3, 1}}}}
	_, s, _, _ := started(t, p)
	goTo(t, s, "ct")
	pf := s.ParticipantSnapshot()
	if pf.Slide == nil || pf.Slide.DataChart == nil || pf.Slide.DataChart.Type != "donut" || pf.Slide.DataChart.Series[0].Values[0] != 3 {
		t.Fatalf("participant frame lacks the chart: %+v", pf.Slide)
	}
	b, _ := json.Marshal(pf)
	if !strings.Contains(string(b), `"data_chart":{"type":"donut"`) {
		t.Fatalf("json: %s", b)
	}
	if pr := s.Snapshot(); pr.Slide == nil || pr.Slide.DataChart == nil {
		t.Fatal("presenter frame lacks the chart")
	}
	// Slides without a chart do not send the key at all.
	goTo(t, s, "mc")
	b, _ = json.Marshal(s.ParticipantSnapshot())
	if strings.Contains(string(b), "data_chart") {
		t.Fatal("empty chart serialised")
	}
}
