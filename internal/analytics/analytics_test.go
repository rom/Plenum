package analytics

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/export"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func deck() *model.Presentation {
	opt := func(l ...string) []model.Option {
		out := make([]model.Option, len(l))
		for i, s := range l {
			out[i] = model.Option{ID: fmt.Sprintf("o%d", i), Label: s}
		}
		return out
	}
	num := 42.0
	return &model.Presentation{ID: "pres1", Title: "Course", Slides: []model.Slide{
		{ID: "intro", Type: model.Content, Title: "Welcome"},
		{ID: "mc", Type: model.MultipleChoice, Title: "Pick", Options: opt("A", "B")},
		{ID: "sc", Type: model.Scale, Title: "Rate", Options: opt("Food"), ScaleMin: 1, ScaleMax: 5},
		{ID: "wc", Type: model.WordCloud, Title: "Words"},
		{ID: "qz", Type: model.Quiz, Title: "Quiz", Options: opt("Yes", "No"), Correct: []string{"o0"}},
		{ID: "rk", Type: model.Ranking, Title: "Rank", Options: opt("X", "Y")},
		{ID: "pt", Type: model.Points, Title: "Points", Options: opt("P", "Q")},
		{ID: "nu", Type: model.Number, Title: "Guess", CorrectValue: &num},
		{ID: "ot", Type: model.OpenText, Title: "Comments"},
	}}
}

// builder collects answers at given times.
type builder struct{ res store.Results }

func (b *builder) resp(slide string, round int, pid string, at int64, a model.Answer, score int) {
	b.res.Responses = append(b.res.Responses, store.Response{SlideID: slide, Round: round, ParticipantID: pid, Answer: a, Score: score, CreatedAt: at})
}

func (b *builder) word(slide string, round int, pid string, at int64, body, status string) {
	b.res.Entries = append(b.res.Entries, store.Entry{ID: fmt.Sprintf("e%d", len(b.res.Entries)), SlideID: slide, Round: round, ParticipantID: pid,
		Body: body, Status: status, CreatedAt: at})
}

func fl(v float64) *float64 { return &v }

// session fills one session: n participants starting at t, in round r.
func (b *builder) session(prefix string, n int, t int64, r int, choice string) {
	for i := 0; i < n; i++ {
		pid := fmt.Sprintf("%s%d", prefix, i)
		at := t + int64(i)
		b.resp("mc", r, pid, at, model.Answer{Choices: []string{choice}}, 0)
		b.resp("sc", r, pid, at, model.Answer{Scores: map[string]int{"o0": 1 + i%5}}, 0)
		b.word("wc", r, pid, at, "alpha", store.StatusVisible)
		if i%2 == 0 {
			b.word("wc", r, pid, at, "beta", store.StatusVisible)
		}
		b.word("wc", r, pid, at, "secret", store.StatusHidden)
		ans := "o0"
		score := 900
		if i%2 == 1 {
			ans, score = "o1", 0
		}
		b.resp("qz", r, pid, at, model.Answer{Choices: []string{ans}}, score)
		b.resp("rk", r, pid, at, model.Answer{Order: []string{"o1", "o0"}}, 0)
		b.resp("pt", r, pid, at, model.Answer{Points: map[string]int{"o0": 70, "o1": 30}}, 0)
		b.resp("nu", r, pid, at, model.Answer{Number: fl(float64(10 * (i + 1)))}, 0)
		b.word("ot", r, pid, at, "text", store.StatusVisible)
	}
}

func sessions(starts ...int64) []store.RunSession {
	out := make([]store.RunSession, len(starts))
	for i, s := range starts {
		out[i] = store.RunSession{ID: fmt.Sprintf("s%d", i+1), PresentationID: "pres1", Seq: i + 1, StartedAt: s, EndedAt: s + 50}
	}
	return out
}

func find(qs []Question, id string) *Question {
	for i := range qs {
		if qs[i].SlideID == id {
			return &qs[i]
		}
	}
	return nil
}

func TestNewIndex_LogicAssignsAnswersByStartTime(t *testing.T) {
	b := &builder{}
	b.session("early", 2, 10, 0, "o0") // before the first session: goes to it
	b.session("a", 3, 100, 0, "o0")
	b.session("b", 4, 200, 1, "o1")
	ix := NewIndex(deck(), sessions(100, 200), &b.res, 1)
	sums := ix.Summaries()
	if sums[0].Participants != 5 || sums[1].Participants != 4 {
		t.Fatalf("participants %+v", sums)
	}
	if sums[0].Rounds != 1 || sums[1].Rounds != 1 || sums[0].Open || sums[0].Suppressed {
		t.Fatalf("summary %+v", sums[0])
	}
}

func TestNewIndex_EdgeNoSessionsOrResults(t *testing.T) {
	ix := NewIndex(deck(), nil, &store.Results{Responses: []store.Response{{SlideID: "mc"}}}, 0)
	if ix.MinGroup != 1 || len(ix.Summaries()) != 0 || ix.Cohorts() != nil {
		t.Fatal("empty index")
	}
	ix = NewIndex(deck(), sessions(1), nil, 5)
	g := ix.Session(0)
	if g.Participants != 0 || !g.Suppressed {
		t.Fatalf("empty group %+v", g)
	}
	for _, q := range ix.Aggregate(g) {
		if q.Respondents != 0 || q.Suppressed || q.Options != nil {
			t.Fatalf("empty question %+v", q)
		}
	}
}

func TestAggregate_LogicEveryType(t *testing.T) {
	b := &builder{}
	b.session("p", 4, 100, 0, "o0")
	ix := NewIndex(deck(), sessions(100), &b.res, 2)
	qs := ix.Aggregate(ix.Session(0))
	if len(qs) != 8 || find(qs, "intro") != nil {
		t.Fatalf("questions %d", len(qs))
	}
	mc := find(qs, "mc")
	if mc.Respondents != 4 || mc.Participation != 100 || mc.Options[0].Value != 100 || mc.Options[1].Value != 0 || mc.Options[0].Correct {
		t.Fatalf("mc %+v", mc)
	}
	sc := find(qs, "sc").Statements[0]
	if sc.Count != 4 || sc.Mean != 2.5 || !reflect.DeepEqual(sc.Distribution, []int{1, 1, 1, 1, 0}) {
		t.Fatalf("scale %+v", sc)
	}
	wc := find(qs, "wc")
	if len(wc.Words) != 2 || wc.Words[0].Label != "alpha" || wc.Words[0].Count != 4 || wc.Words[1].Count != 2 || wc.Words[0].Value != 66.7 {
		t.Fatalf("words %+v (hidden entries must not count)", wc.Words)
	}
	qz := find(qs, "qz")
	if qz.Quiz.Correct != 2 || qz.Quiz.CorrectShare != 50 || qz.Quiz.MeanScore != 450 || !qz.Options[0].Correct {
		t.Fatalf("quiz %+v", qz.Quiz)
	}
	rk := find(qs, "rk").Ranking
	if rk[0].Value != 1 || rk[1].Value != 2 {
		t.Fatalf("ranking %+v", rk)
	}
	pt := find(qs, "pt").Points
	if pt[0].Value != 70 || pt[0].Count != 280 {
		t.Fatalf("points %+v", pt)
	}
	if nu := find(qs, "nu").Num; nu.Count != 4 || nu.Mean != 25 {
		t.Fatalf("number %+v", nu)
	}
	if ot := find(qs, "ot"); ot.Respondents != 4 || ot.Suppressed || ot.Spread != nil {
		t.Fatalf("open text %+v", ot)
	}
	if sp := find(qs, "sc").Spread; sp == nil || sp.Items[0].Stats == nil || sp.Items[0].Stats.N != 4 || sp.Items[0].Stats.Median != 2.5 || sp.MinGroup != 2 {
		t.Fatalf("scale spread %+v", sp)
	}
	if sp := find(qs, "mc").Spread; sp == nil || sp.Kind != "choice" || *sp.Items[0].Share != 100 || sp.Agreement == nil || *sp.Agreement != 1 {
		t.Fatalf("choice spread %+v", sp)
	}
}

func TestAggregate_UnexpectedAnswers(t *testing.T) {
	b := &builder{}
	for i := 0; i < 3; i++ {
		pid := fmt.Sprintf("p%d", i)
		b.resp("sc", 0, pid, 1, model.Answer{Scores: map[string]int{"o0": 99, "zz": 3}}, 0) // out of range, unknown statement
		b.resp("mc", 0, pid, 1, model.Answer{Choices: []string{"nope"}}, 0)
		b.resp("nu", 0, pid, 1, model.Answer{}, 0)
	}
	ix := NewIndex(deck(), sessions(0), &b.res, 1)
	qs := ix.Aggregate(ix.Session(0))
	if st := find(qs, "sc").Statements[0]; st.Count != 0 || st.Mean != 0 {
		t.Fatalf("out of range scale counted %+v", st)
	}
	if o := find(qs, "mc").Options; o[0].Count != 0 || o[1].Count != 0 {
		t.Fatalf("unknown option counted %+v", o)
	}
	if n := find(qs, "nu").Num; n.Count != 0 {
		t.Fatalf("missing number counted %+v", n)
	}
	vs := Values(&deck().Slides[7], find(qs, "nu"))
	if v := vs[len(vs)-1]; v.Value != nil {
		t.Fatal("empty number mean should be nil")
	}
}

func TestAggregate_BoundaryBrokenScale(t *testing.T) {
	p := deck()
	p.Slides[2].ScaleMin, p.Slides[2].ScaleMax = 5, 1 // never valid, must not panic
	b := &builder{}
	b.resp("sc", 0, "p", 1, model.Answer{Scores: map[string]int{"o0": 3}}, 0)
	ix := NewIndex(p, sessions(0), &b.res, 1)
	if st := find(ix.Aggregate(ix.Session(0)), "sc").Statements[0]; len(st.Distribution) != 1 || st.Count != 0 {
		t.Fatalf("broken scale %+v", st)
	}
}

func TestAggregate_SecuritySmallGroupSuppressed(t *testing.T) {
	b := &builder{}
	b.session("p", 4, 100, 0, "o0")
	ix := NewIndex(deck(), sessions(100), &b.res, 5)
	g := ix.Session(0)
	if !g.Suppressed || g.Participants != 4 {
		t.Fatalf("group %+v", g)
	}
	for _, q := range ix.Aggregate(g) {
		if !q.Suppressed || q.Options != nil || q.Words != nil || q.Statements != nil || q.Quiz != nil || q.Num != nil || q.Ranking != nil || q.Points != nil || q.Spread != nil {
			t.Fatalf("breakdown leaked for %s: %+v", q.SlideID, q)
		}
		sl, _ := ix.Pres.SlideByID(q.SlideID)
		for _, v := range Values(sl, &q) {
			if v.Value != nil && v.Metric != MetricRespondents && v.Metric != MetricParticipation {
				t.Fatalf("value leaked %s %+v", q.SlideID, v)
			}
			if strings.HasPrefix(v.Key, "word:") {
				t.Fatal("words leaked")
			}
		}
	}
	// A question answered by fewer than the minimum in a large group is
	// suppressed too.
	b.resp("ot", 0, "x", 100, model.Answer{}, 0)
	b2 := &builder{}
	b2.session("q", 6, 100, 0, "o0")
	b2.resp("pt", 0, "q0", 101, model.Answer{Points: map[string]int{"o0": 1}}, 0)
	b2.res.Responses = filter(b2.res.Responses, func(r store.Response) bool { return r.SlideID != "pt" || r.ParticipantID == "q0" })
	ix = NewIndex(deck(), sessions(100), &b2.res, 5)
	qs := ix.Aggregate(ix.Session(0))
	if pt := find(qs, "pt"); !pt.Suppressed || pt.Points != nil || pt.Respondents != 1 {
		t.Fatalf("single respondent not suppressed %+v", pt)
	}
	if mc := find(qs, "mc"); mc.Suppressed {
		t.Fatal("large question suppressed")
	}
}

func filter(rs []store.Response, keep func(store.Response) bool) []store.Response {
	var out []store.Response
	for _, r := range rs {
		if keep(r) {
			out = append(out, r)
		}
	}
	return out
}

func TestRound_LogicKthRoundWithinSession(t *testing.T) {
	b := &builder{}
	b.session("r1-", 3, 100, 0, "o0")
	b.session("r2-", 2, 110, 1, "o1") // reset within the same session
	ix := NewIndex(deck(), sessions(100), &b.res, 1)
	if s := ix.Summaries()[0]; s.Rounds != 2 || s.Participants != 5 {
		t.Fatalf("summary %+v", s)
	}
	latest := find(ix.Aggregate(ix.Session(0)), "mc")
	if latest.Respondents != 2 || latest.Options[1].Value != 100 {
		t.Fatalf("session = latest round %+v", latest)
	}
	g1, err := ix.Resolve("round:s1:1")
	if err != nil || g1.Participants != 3 || g1.Kind != "round" || g1.Label != "#1 · R1" {
		t.Fatalf("round 1 %+v %v", g1, err)
	}
	g3, err := ix.Resolve("round:s1:3")
	if err != nil || g3.Participants != 0 {
		t.Fatalf("round beyond the last must be empty %+v %v", g3, err)
	}
}

func TestResolve_Negative(t *testing.T) {
	b := &builder{}
	b.session("p", 2, 100, 0, "o0")
	ss := sessions(100)
	ss[0].Cohort = "Spring"
	ix := NewIndex(deck(), ss, &b.res, 1)
	for _, ref := range []string{"", "session:", "session:nope", "round:s1", "round:s1:0", "round:s1:1001", "round:s1:x",
		"round:nope:1", "cohort:", "cohort:Autumn", "wat:s1", "session"} {
		if _, err := ix.Resolve(ref); !errors.Is(err, ErrUnknownRef) {
			t.Errorf("%q resolved", ref)
		}
	}
	for _, ref := range []string{"session:s1", "round:s1:1", "round:s1:1000", "cohort:Spring"} {
		if _, err := ix.Resolve(ref); err != nil {
			t.Errorf("%q: %v", ref, err)
		}
	}
}

func TestCohort_LogicUnionOfSessions(t *testing.T) {
	b := &builder{}
	b.session("a", 3, 100, 0, "o0")
	b.session("b", 3, 200, 1, "o1")
	b.session("c", 2, 300, 2, "o1")
	ss := sessions(100, 200, 300)
	ss[0].Cohort, ss[1].Cohort, ss[2].Cohort = "Spring 2027", "Spring 2027", "Autumn"
	ix := NewIndex(deck(), ss, &b.res, 1)
	cs := ix.Cohorts()
	if len(cs) != 2 || cs[0].Label != "Spring 2027" || cs[0].Sessions != 2 || cs[0].Participants != 6 || cs[1].Participants != 2 {
		t.Fatalf("cohorts %+v", cs)
	}
	g, _ := ix.Resolve("cohort:Spring 2027")
	mc := find(ix.Aggregate(g), "mc")
	if mc.Respondents != 6 || mc.Options[0].Value != 50 || g.StartedAt != 100 {
		t.Fatalf("cohort aggregate %+v", mc)
	}
}

func TestCompare_LogicDeltas(t *testing.T) {
	b := &builder{}
	b.session("a", 4, 100, 0, "o0")
	b.session("b", 5, 200, 1, "o1")
	// A word that is only in B's list must be compared with its real count
	// in A (0 here) and vice versa.
	b.word("wc", 1, "b0", 201, "gamma", store.StatusVisible)
	ix := NewIndex(deck(), sessions(100, 200), &b.res, 1)
	ga, _ := ix.Resolve("session:s1")
	gb, _ := ix.Resolve("session:s2")
	c := ix.Compare(ga, gb)
	if len(c.Questions) != 8 {
		t.Fatalf("questions %d", len(c.Questions))
	}
	rows := map[string]Row{}
	for _, q := range c.Questions {
		for _, r := range q.Rows {
			rows[q.SlideID+"/"+r.Key] = r
		}
	}
	if r := rows["mc/share:o0"]; *r.A != 100 || *r.B != 0 || *r.Delta != -100 {
		t.Fatalf("share row %+v", r)
	}
	if r := rows["mc/respondents"]; *r.Delta != 1 {
		t.Fatalf("respondents row %+v", r)
	}
	if r := rows["wc/word:gamma"]; r.A == nil || *r.A != 0 || *r.B != 1 || *r.Delta != 1 {
		t.Fatalf("word only in B %+v", r)
	}
	if r := rows["sc/mean:o0"]; r.Delta == nil {
		t.Fatalf("mean row %+v", r)
	}
	if r := rows["sc/dist:o0:5"]; *r.A != 0 || *r.B != 1 || *r.Delta != 1 {
		t.Fatalf("distribution row %+v", r)
	}
	if r := rows["qz/correct"]; *r.A != 50 || *r.B != 60 || *r.Delta != 10 {
		t.Fatalf("quiz row %+v", r)
	}
	// A suppressed side has no breakdown and therefore no delta.
	ix.MinGroup = 5
	ga, _ = ix.Resolve("session:s1")
	gb, _ = ix.Resolve("session:s2")
	c = ix.Compare(ga, gb)
	for _, q := range c.Questions {
		for _, r := range q.Rows {
			if r.Metric != MetricRespondents && r.Metric != MetricParticipation && (r.A != nil || r.Delta != nil) {
				t.Fatalf("suppressed side leaked %s %+v", q.SlideID, r)
			}
		}
	}
}

func TestTrend_LogicSessionsAndCohorts(t *testing.T) {
	b := &builder{}
	b.session("a", 2, 100, 0, "o0")
	b.session("b", 2, 200, 1, "o1")
	ss := sessions(100, 200)
	ss[0].Label, ss[1].Cohort = "Pilot", "Spring"
	ix := NewIndex(deck(), ss, &b.res, 1)
	pts, err := ix.Trend("mc", "")
	if err != nil || len(pts) != 2 || pts[0].Group.Label != "Pilot" || pts[1].Group.Label != "#2" {
		t.Fatalf("trend %+v %v", pts, err)
	}
	if v := lookup(pts[1].Values, "share:o1"); v == nil || *v != 100 {
		t.Fatalf("share %v", v)
	}
	pts, err = ix.Trend("mc", "cohort")
	if err != nil || len(pts) != 1 || pts[0].Group.Kind != "cohort" {
		t.Fatalf("cohort trend %+v %v", pts, err)
	}
	for _, bad := range [][2]string{{"intro", "session"}, {"nope", "session"}, {"mc", "year"}} {
		if _, err := ix.Trend(bad[0], bad[1]); err == nil {
			t.Errorf("trend %v accepted", bad)
		}
	}
}

func TestSheets_SecurityFormulaSafe(t *testing.T) {
	p := deck()
	p.Slides[1].Options[0].Label = "=HYPERLINK(\"http://x\")"
	b := &builder{}
	b.session("a", 2, 100, 0, "o0")
	b.session("b", 2, 200, 1, "o1")
	ss := sessions(100, 200)
	ss[0].Label, ss[0].Cohort = "@SUM(A1)", "+cmd"
	ix := NewIndex(p, ss, &b.res, 1)
	ga, _ := ix.Resolve("session:s1")
	gb, _ := ix.Resolve("cohort:+cmd")
	sheets := ix.Sheets(ix.Compare(ga, gb))
	names := []string{}
	for _, s := range sheets {
		names = append(names, s.Name)
	}
	if strings.Join(names, ",") != "Groups,Comparison,Sessions,Trend" {
		t.Fatalf("sheets %v", names)
	}
	var buf bytes.Buffer
	if err := export.WriteCSV(&buf, sheets); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, bad := range []string{",=HYPERLINK", ",@SUM", ",+cmd", "\n=", "\n@", "\n+"} {
		if strings.Contains(out, bad) {
			t.Fatalf("formula not neutralised (%q):\n%s", bad, out)
		}
	}
	if !strings.Contains(out, "'=HYPERLINK") || !strings.Contains(out, "'@SUM(A1)") {
		t.Fatal("labels missing")
	}
	if err := export.WriteXLSX(&buf, sheets); err != nil {
		t.Fatal(err)
	}
	// The trend sheet has one column per session.
	if tr := sheets[3]; len(tr.Rows[0]) != 6 || tr.Rows[0][4] != "@SUM(A1)" {
		t.Fatalf("trend head %v", tr.Rows[0])
	}
}

func TestSheets_SizeTrendColumnsBounded(t *testing.T) {
	starts := make([]int64, MaxTrendColumns+5)
	for i := range starts {
		starts[i] = int64(i * 10)
	}
	ix := NewIndex(deck(), sessions(starts...), &store.Results{}, 1)
	g := ix.Session(0)
	sh := ix.Sheets(ix.Compare(g, g))
	if n := len(sh[3].Rows[0]); n != 4+MaxTrendColumns {
		t.Fatalf("trend columns %d", n)
	}
	if sh[3].Rows[0][4] != "#6" {
		t.Fatalf("oldest sessions must be dropped first: %v", sh[3].Rows[0][4])
	}
}

func TestReportTrend_Logic(t *testing.T) {
	b := &builder{}
	b.session("a", 2, 100, 0, "o0")
	if NewIndex(deck(), sessions(100), &b.res, 1).ReportTrend() != nil {
		t.Fatal("one session has no trend")
	}
	starts := []int64{100}
	for i := 1; i < MaxReportSessions+2; i++ {
		starts = append(starts, int64(100+i*100))
		b.session(fmt.Sprintf("s%d-", i), 3, int64(100+i*100), i, "o1")
	}
	ix := NewIndex(deck(), sessions(starts...), &b.res, 3)
	tr := ix.ReportTrend()
	if len(tr.Sessions) != MaxReportSessions || tr.Sessions[0][0] != "#3" || tr.MinGroup != 3 || len(tr.Tables) != 8 {
		t.Fatalf("trend %+v", tr.Sessions)
	}
	for _, tb := range tr.Tables {
		if len(tb.Rows) > MaxReportRows {
			t.Fatalf("too many rows in %s", tb.Title)
		}
		for _, r := range tb.Rows {
			if r[1] == MetricCount || len(r) != 2+MaxReportSessions {
				t.Fatalf("row %v", r)
			}
		}
	}
	var buf bytes.Buffer
	if err := export.WriteMarkdown(&buf, &export.Report{Title: "T", Lang: "sv", Trend: tr}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "Utveckling över tillfällen") {
		t.Fatal(buf.String())
	}
}

func TestSummaries_DeterminismOrder(t *testing.T) {
	b := &builder{}
	b.session("a", 2, 100, 0, "o0")
	b.session("b", 2, 200, 1, "o1")
	ss := sessions(100, 200)
	ss[1].Cohort, ss[0].Cohort = "B", "A"
	var first []CohortSummary
	for i := 0; i < 20; i++ {
		cs := NewIndex(deck(), ss, &b.res, 1).Cohorts()
		if first == nil {
			first = cs
		} else if !reflect.DeepEqual(first, cs) {
			t.Fatal("cohort order not deterministic")
		}
	}
	if first[0].Label != "A" {
		t.Fatal("cohorts follow session order")
	}
}

func TestSessionLabel_Encoding(t *testing.T) {
	ss := sessions(1)
	ss[0].Label = "Kurs våren 2027 – Åbo 👩‍🏫"
	ix := NewIndex(deck(), ss, nil, 1)
	if g := ix.Session(0); g.Label != ss[0].Label {
		t.Fatalf("label %q", g.Label)
	}
}
