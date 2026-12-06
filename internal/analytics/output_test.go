package analytics

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/export"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func sheetText(t *testing.T, sh ...export.Sheet) string {
	t.Helper()
	var buf bytes.Buffer
	if err := export.WriteCSV(&buf, sh); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestBreakdownOutput_LogicSheetAndReport(t *testing.T) {
	var x bdb
	x.fill("hr", "o0", "o0", 6)
	x.fill("it", "o1", "o1", 2)
	x.fill("lg", "o2", "o2", 3)
	x.fill("na", "", "o2", 1)
	ix := x.index(5)
	b, _ := ix.Breakdown(0, BreakdownSpec{Source: "dept", Target: "pref"})
	csv := sheetText(t, b.Sheet("sv"))
	for _, want := range []string{"Preferred option per Department", "Övriga (små grupper)", "IT, Legal, Inget svar", "Totalt", "Minsta gruppstorlek"} {
		if !strings.Contains(csv, want) {
			t.Errorf("sheet lacks %q:\n%s", want, csv)
		}
	}
	rs := b.ReportSlide("en", 3)
	if rs.Respondents != 12 || rs.Blocks[0].Kind != export.KindTable || rs.Blocks[0].Rows[0][0] != "HR" || rs.Blocks[len(rs.Blocks)-1].Kind != export.KindList {
		t.Fatalf("report slide %+v", rs)
	}
	// Every format renders it.
	rep := &export.Report{Title: "T", Lang: "en", Colors: export.Colors{Chart: []string{"#000000"}}, Slides: []export.ReportSlide{rs}}
	for _, w := range []func(*bytes.Buffer, *export.Report) error{
		func(b *bytes.Buffer, r *export.Report) error { return export.WritePDF(b, r) },
		func(b *bytes.Buffer, r *export.Report) error { return export.WriteMarkdown(b, r) },
	} {
		var buf bytes.Buffer
		if err := w(&buf, rep); err != nil {
			t.Fatal(err)
		}
	}

	// Scale (NPS) sheet has mean, median and NPS columns.
	for i := 0; i < 5; i++ {
		x.b.resp("nps", 1, fmt.Sprintf("hr%d", i), 10, model.Answer{Number: fl(9)}, 0)
	}
	nb, _ := x.index(5).Breakdown(0, BreakdownSpec{Source: "dept", Target: "nps"})
	if csv := sheetText(t, nb.Sheet("fi")); !strings.Contains(csv, "Mediaani") || !strings.Contains(csv, "NPS") {
		t.Fatalf("nps sheet %s", csv)
	}
	if rs := nb.ReportSlide("xx", 1); rs.Blocks[0].Head[len(rs.Blocks[0].Head)-1] != "Median" {
		t.Fatalf("scale head %+v", rs.Blocks[0].Head)
	}
	// Suppressed tables say so and show no rows.
	var y bdb
	y.fill("hr", "o0", "o0", 2)
	sb, _ := y.index(5).Breakdown(0, BreakdownSpec{Source: "dept", Target: "pref"})
	if csv := sheetText(t, sb.Sheet("en")); !strings.Contains(csv, "fewer than 5 participants in total") || strings.Contains(csv, "HR") {
		t.Fatalf("suppressed sheet %s", csv)
	}
	if rs := sb.ReportSlide("en", 1); len(rs.Blocks) != 1 || rs.Blocks[0].Kind != export.KindList {
		t.Fatalf("suppressed slide %+v", rs)
	}
	if OutLabels("da").Total != "I alt" || OutLabels("zz").Total != "Total" {
		t.Fatal("labels")
	}
}

func TestBreakdownOutput_BoundaryManyColumns(t *testing.T) {
	p := bdDeck()
	var many []model.Option
	for i := 0; i < 20; i++ {
		many = append(many, model.Option{ID: fmt.Sprintf("x%d", i), Label: fmt.Sprint(i)})
	}
	p.Slides[1].Options = many
	var b builder
	for i := 0; i < 40; i++ {
		pid := fmt.Sprint(i)
		b.resp("dept", 1, pid, 1, model.Answer{Choices: []string{"o0"}}, 0)
		b.resp("pref", 1, pid, 1, model.Answer{Choices: []string{fmt.Sprintf("x%d", i%20)}}, 0)
	}
	bd, err := NewIndex(p, []store.RunSession{{ID: "s"}}, &b.res, 5).Breakdown(0, BreakdownSpec{Source: "dept", Target: "pref"})
	if err != nil {
		t.Fatal(err)
	}
	rs := bd.ReportSlide("en", 1)
	if len(rs.Blocks[0].Head) != export.MaxReportCols || rs.Blocks[0].More != 20-(export.MaxReportCols-2) {
		t.Fatalf("columns capped: %d more %d", len(rs.Blocks[0].Head), rs.Blocks[0].More)
	}
}

func TestInsightsOutput_LogicSheetsAndSlides(t *testing.T) {
	var b builder
	for i := 0; i < 6; i++ {
		pid := fmt.Sprintf("p%d", i)
		b.resp("q1", 1, pid, int64(1000*i), model.Answer{Choices: []string{"o0"}}, 0)
		b.resp("q2", 1, pid, int64(1000*i), model.Answer{Choices: []string{"o1"}}, 0)
		b.res.Participants = append(b.res.Participants, store.Participant{ID: pid, CreatedAt: 0})
	}
	b.res.Questions = []store.Question{{ID: "q", Body: "Why?", Status: store.StatusVisible, CreatedAt: 10}}
	b.res.Votes = []store.QAVote{{QuestionID: "q", ParticipantID: "p1"}}
	ix := NewIndex(quizDeck2(), []store.RunSession{{ID: "s1"}}, &b.res, 5)
	in := ix.Insights(0, &b.res)
	sh := in.Sheets("nb")
	if len(sh) != 3 || !strings.Contains(sheetText(t, sh...), "Svarprosent %") || !strings.Contains(sheetText(t, sh[2]), "Why?") {
		t.Fatalf("sheets %+v", sh)
	}
	slides := in.ReportSlides("en", true)
	if len(slides) != 3 || slides[0].Blocks[0].Kind != export.KindBars || slides[1].Blocks[0].Kind != export.KindColumns || slides[2].Title != "Q&A" {
		t.Fatalf("slides %+v", slides)
	}
	if got := in.ReportSlides("en", false); len(got) != 2 {
		t.Fatalf("without Q&A: %d", len(got))
	}
}

func TestQuestionSlides_LogicStoredSession(t *testing.T) {
	var b builder
	b.session("a", 6, 0, 1, "o0")
	ix := NewIndex(deck(), sessions(0), &b.res, 5)
	g := ix.Session(0)
	polls := ix.QuestionSlides(g, "en", false)
	quiz := ix.QuestionSlides(g, "en", true)
	if len(quiz) != 1 || len(polls) < 6 {
		t.Fatalf("polls %d quiz %d", len(polls), len(quiz))
	}
	kinds := map[string]bool{}
	for _, rs := range polls {
		for _, bl := range rs.Blocks {
			kinds[string(bl.Kind)] = true
		}
	}
	if !kinds["bars"] || !kinds["stats"] {
		t.Fatalf("block kinds %v", kinds)
	}
	if st := quiz[0].Blocks[len(quiz[0].Blocks)-1]; st.Kind != export.KindStats {
		t.Fatalf("quiz stats %+v", quiz[0].Blocks)
	}
	// Small groups show only a note.
	small := NewIndex(deck(), sessions(0), &b.res, 50)
	for _, rs := range small.QuestionSlides(small.Session(0), "en", false) {
		if rs.Respondents > 0 && (len(rs.Blocks) != 1 || rs.Blocks[0].Kind != export.KindList) {
			t.Fatalf("suppressed %+v", rs)
		}
	}
	vs := ix.ValueSheet(g, "en")
	if len(vs.Rows) < 10 || !strings.HasPrefix(vs.Name, "Session") {
		t.Fatalf("value sheet %+v", vs)
	}
	if texts := ix.Texts(0, "ot"); len(texts) != 6 || ix.Texts(0, "nope") != nil {
		t.Fatalf("texts %v", texts)
	}
	if rs := ix.Replies(0, "ot"); len(rs) != 6 || rs[0].Author == "" || rs[0].Text != ix.Texts(0, "ot")[0] || ix.Replies(0, "nope") != nil {
		t.Fatalf("replies %v", rs)
	}
}
