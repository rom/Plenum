package export

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func followupFixture() []FollowupRow {
	return []FollowupRow{
		{Question: "When is the release?", Votes: 7, Labels: []string{"Product", "Roadmap"}, Owner: "Ann", Status: model.FollowAnswered,
			Moderation: "answered", Answer: "In March.", Merged: 2, CreatedAt: 1_700_000_000_000},
		{Question: "=HYPERLINK(\"x\")", Votes: 1, Status: model.FollowWontAnswer, Moderation: "visible"},
		{Question: "Pending one", Status: model.FollowOpen, Moderation: "pending", Owner: "Bo"},
	}
}

func TestFollowupSheet(t *testing.T) {
	sh := FollowupSheet(followupFixture())
	if sh.Name != "Follow-up" || len(sh.Rows) != 4 || sh.Rows[1][2] != "Product, Roadmap" || sh.Rows[1][3] != "Ann" ||
		sh.Rows[1][7] != "2" || sh.Rows[1][8] != "2023-11-14 22:13:20" {
		t.Fatalf("%+v", sh.Rows)
	}
	var buf bytes.Buffer
	if err := WriteCSV(&buf, []Sheet{sh}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "\n=HYPERLINK") || !strings.Contains(buf.String(), "In March.") {
		t.Fatalf("csv: %s", buf.String())
	}
}

func TestFollowupReport(t *testing.T) {
	in := reportFixture()
	in.Followup = followupFixture()
	rep := BuildReport(in)
	if len(rep.Followup) != 1 {
		t.Fatalf("blocks: %+v", rep.Followup)
	}
	b := rep.Followup[0]
	if len(b.Rows) != 2 || b.Rows[0][1] != "Ann" || b.Rows[0][2] != rep.L.AnsweredStatus || b.Rows[1][2] != rep.L.WontAnswer {
		t.Fatalf("rows (pending must be left out): %+v", b.Rows)
	}
	var md bytes.Buffer
	if err := WriteMarkdown(&md, rep); err != nil || !strings.Contains(md.String(), "## "+rep.L.Followup) || !strings.Contains(md.String(), "In March.") {
		t.Fatalf("markdown: %v", err)
	}
	var pdf bytes.Buffer
	if err := WritePDF(&pdf, rep); err != nil || pdf.Len() == 0 {
		t.Fatal(err)
	}
	var pptx bytes.Buffer
	if err := WritePPTX(&pptx, rep); err != nil {
		t.Fatal(err)
	}
	// Nothing followed up: no extra section.
	in.Followup = []FollowupRow{{Question: "Q", Status: model.FollowOpen, Moderation: "visible"}}
	if rep := BuildReport(in); rep.Followup != nil {
		t.Fatal("plain list reported")
	}
	// Only pending questions followed up: nothing to report.
	in.Followup = []FollowupRow{{Question: "Q", Owner: "Ann", Status: model.FollowOpen, Moderation: "pending"}}
	if rep := BuildReport(in); rep.Followup != nil {
		t.Fatal("pending reported")
	}
	// Bounded.
	in.Followup = nil
	for i := 0; i < MaxReportQuestions+3; i++ {
		in.Followup = append(in.Followup, FollowupRow{Question: "Q", Owner: "A", Status: model.FollowInProgress, Moderation: "visible"})
	}
	if rep := BuildReport(in); len(rep.Followup[0].Rows) != MaxReportQuestions || rep.Followup[0].More != 3 {
		t.Fatalf("bound: %d %d", len(rep.Followup[0].Rows), rep.Followup[0].More)
	}
	for lang, l := range reportLabels {
		if l.Followup == "" || l.Owner == "" || l.WontAnswer == "" || l.InProgress == "" || l.Open == "" || l.AnsweredStatus == "" || l.Status == "" || l.Answer == "" {
			t.Errorf("%s: missing follow-up labels", lang)
		}
	}
}
