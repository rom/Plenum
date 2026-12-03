package export

import (
	"bytes"
	"fmt"
	"testing"
)

func TestAddDataTables_LogicTableAfterEveryChart(t *testing.T) {
	var bars []Bar
	for i := 0; i < MaxReportRows+5; i++ {
		bars = append(bars, Bar{Label: fmt.Sprint(i), Value: float64(i), Display: fmt.Sprint(i)})
	}
	rep := &Report{Lang: "sv", L: reportLabels["sv"], Colors: Colors{Chart: []string{"#000000"}}, Slides: []ReportSlide{{Blocks: []Block{
		{Kind: KindBars, Bars: bars[:3]},
		{Kind: KindStats, Rows: [][]string{{"a", "b"}}},
		{Kind: KindColumns, Bars: bars},
		{Kind: KindBars},
	}}}}
	AddDataTables(rep)
	b := rep.Slides[0].Blocks
	if len(b) != 6 || b[1].Kind != KindTable || b[1].Head[0] != "Alternativ" || len(b[1].Rows) != 3 || b[4].Kind != KindTable || b[4].More != 5 {
		t.Fatalf("blocks %+v", b)
	}
	var buf bytes.Buffer
	if err := WritePDF(&buf, rep); err != nil || !bytes.Contains(buf.Bytes(), []byte("/Lang")) || !bytes.Contains(buf.Bytes(), []byte("/DisplayDocTitle true")) {
		t.Fatalf("pdf: %v", err)
	}
	// Pages are bounded.
	many := &Report{L: reportLabels["en"], Slides: []ReportSlide{{}}}
	for i := 0; i < 2*MaxReportBlocks; i++ {
		many.Slides[0].Blocks = append(many.Slides[0].Blocks, Block{Kind: KindBars, Bars: bars[:1]})
	}
	AddDataTables(many)
	if len(many.Slides[0].Blocks) != 2*MaxReportBlocks {
		t.Fatalf("bounded: %d", len(many.Slides[0].Blocks))
	}
}
