package export

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/spread"
)

func TestBinsText(t *testing.T) {
	bins := []spread.Bin{{From: 1, To: 1, Count: 2}, {From: 2, To: 2}, {From: 3, To: 3, Count: 1}}
	if got := BinsText(bins); got != "1: 2 · 3: 1" {
		t.Fatalf("whole bins: %q", got)
	}
	if got := BinsText([]spread.Bin{{From: 0.5, To: 1.25, Count: 4}}); got != "0.5–1.25: 4" {
		t.Fatalf("range bin: %q", got)
	}
	if BinsText(nil) != "" || BinsText([]spread.Bin{{From: 1, To: 1}}) != "" {
		t.Fatal("no answers gives no text")
	}
}

func TestBuildReport_SpreadCounts(t *testing.T) {
	in, _ := spreadFixture(t)
	rep := BuildReport(in)
	sp := spreadText["en"]
	// Choices: the count is shown next to the share.
	for _, b := range blocksOf(rep, 1) {
		if b.Kind == KindBoxes {
			if b.Boxes[0].Display != "3 · 50 %" {
				t.Fatalf("choice display %q", b.Boxes[0].Display)
			}
		}
	}
	// Numeric items: a table of answers per value, without suppressed
	// items.
	var per *Block
	sc := blocksOf(rep, 2)
	for i := range sc {
		if sc[i].Kind == KindTable && len(sc[i].Head) == 2 && sc[i].Head[1] == sp.PerValue {
			per = &sc[i]
		}
	}
	if per == nil || len(per.Rows) != 1 || per.Rows[0][0] != "Coffee" || per.Rows[0][1] != "1: 2 · 2: 1 · 3: 1 · 4: 1 · 5: 1" {
		t.Fatalf("per value table %+v", per)
	}
	// A suppressed question has no counts at all.
	for _, b := range blocksOf(rep, 5) {
		if b.Kind == KindTable {
			t.Fatalf("suppressed question has a table: %+v", b)
		}
	}
	for _, l := range spreadText {
		if l.PerValue == "" {
			t.Fatal("missing per-value label")
		}
	}
}

func TestSpreadSheet_PerValue(t *testing.T) {
	in, p := spreadFixture(t)
	sh := SpreadSheet(p, in.Results)
	var buf bytes.Buffer
	if err := WriteCSV(&buf, []Sheet{sh}); err != nil {
		t.Fatal(err)
	}
	csv := buf.String()
	if !strings.Contains(csv, "1: 2 · 2: 1 · 3: 1 · 4: 1 · 5: 1") {
		t.Fatalf("csv lacks the counts per value:\n%s", csv)
	}
	for _, r := range sh.Rows[1:] {
		if r[3] == "Tea" && r[20] != "" {
			t.Fatalf("suppressed item has counts: %v", r)
		}
	}
}

func TestReplyText(t *testing.T) {
	if ReplyText("Yes", 3) != "Yes ×3" || ReplyText("Yes", 1) != "Yes" || ReplyText("Yes", 0) != "Yes" {
		t.Fatal("reply text")
	}
	if got := ReplyText(strings.Repeat("a", MaxReportTextRunes+10), 2); !strings.HasSuffix(got, " ×2") {
		t.Fatalf("clipped reply keeps its count: %q", got)
	}
}
