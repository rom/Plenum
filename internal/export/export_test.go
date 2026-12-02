package export

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func TestSafeCell_Security(t *testing.T) {
	cases := map[string]string{
		"=SUM(A1)":           "'=SUM(A1)",
		"+cmd|' /C calc'!A0": "'+cmd|' /C calc'!A0",
		"-2+3":               "'-2+3",
		"@SUM(1)":            "'@SUM(1)",
		"\tx":                "'\tx",
		"\rx":                "'\rx",
		"|x":                 "'|x",
		"%x":                 "'%x",
		"-3":                 "-3",
		"+4.5":               "+4.5",
		"":                   "",
		"hello":              "hello",
		"a=b":                "a=b",
		"Åsa":                "Åsa",
	}
	for in, want := range cases {
		if got := SafeCell(in); got != want {
			t.Errorf("SafeCell(%q)=%q want %q", in, got, want)
		}
	}
}

func TestWriteCSV(t *testing.T) {
	var buf bytes.Buffer
	sheets := []Sheet{{Name: "One", Rows: [][]string{{"a", "=1+1"}, {"Smörgås, \"quoted\"", "line\nbreak"}}}, {Name: "=Two", Rows: [][]string{{"x"}}}}
	if err := WriteCSV(&buf, sheets); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	if !bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("missing BOM")
	}
	recs, err := csv.NewReader(bytes.NewReader(b[3:])).ReadAll()
	if err == nil {
		t.Logf("records: %v", recs)
	}
	r := csv.NewReader(bytes.NewReader(b[3:]))
	r.FieldsPerRecord = -1
	recs, err = r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if recs[0][0] != "# One" || recs[1][1] != "'=1+1" || recs[2][0] != "Smörgås, \"quoted\"" || recs[2][1] != "line\nbreak" {
		t.Fatalf("%q", recs)
	}
	found := false
	for _, rec := range recs {
		if len(rec) == 1 && rec[0] == "# '=Two" {
			found = true
		}
	}
	if !found {
		t.Fatalf("sheet name not neutralised: %q", recs)
	}
	// Single sheet has no header line.
	buf.Reset()
	WriteCSV(&buf, []Sheet{{Name: "S", Rows: [][]string{{"v"}}}})
	if strings.Contains(buf.String(), "#") {
		t.Fatal("single sheet header")
	}
}

type failWriter struct{ after int }

func (f *failWriter) Write(p []byte) (int, error) {
	if f.after <= 0 {
		return 0, errors.New("disk full")
	}
	f.after--
	return len(p), nil
}

func TestWrite_Resilience(t *testing.T) {
	sheets := []Sheet{{Name: "A", Rows: [][]string{{"x"}}}, {Name: "B", Rows: [][]string{{strings.Repeat("y", 10000)}}}}
	for i := 0; i < 4; i++ {
		if err := WriteCSV(&failWriter{after: i}, sheets); err == nil && i == 0 {
			t.Error("CSV write error not reported")
		}
	}
	for i := 0; i < 20; i++ {
		_ = WriteXLSX(&failWriter{after: i}, sheets) // must not panic
	}
	if err := WriteXLSX(&failWriter{}, sheets); err == nil {
		t.Error("XLSX write error not reported")
	}
}

func readZip(t *testing.T, b []byte) map[string]string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range z.File {
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		out[f.Name] = string(data)
		if strings.HasSuffix(f.Name, ".xml") || strings.HasSuffix(f.Name, ".rels") {
			dec := xml.NewDecoder(bytes.NewReader(data))
			for {
				if _, err := dec.Token(); err == io.EOF {
					break
				} else if err != nil {
					t.Fatalf("%s: invalid XML: %v", f.Name, err)
				}
			}
		}
	}
	return out
}

func TestWriteXLSX_Structure(t *testing.T) {
	var buf bytes.Buffer
	ctrl := string([]rune{'a', 0x01, 'b', 0xFFFE, 'c'})
	sheets := []Sheet{
		{Name: "Summary", Rows: [][]string{{"Head", "N"}, {"<b>&</b>", "42"}, {"=HYPERLINK(\"x\")", "-1.5"}, {ctrl, "1e5"}, {"NaN", "007"}}},
		{Name: "Summary", Rows: nil},
		{Name: "a/b:c*d?[e]", Rows: [][]string{{"x"}}},
		{Name: strings.Repeat("Ö", 40), Rows: [][]string{{strings.Repeat("z", MaxCellRunes+10)}}},
		{Name: "", Rows: nil},
	}
	if err := WriteXLSX(&buf, sheets); err != nil {
		t.Fatal(err)
	}
	files := readZip(t, buf.Bytes())
	for _, n := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/styles.xml", "xl/worksheets/sheet5.xml"} {
		if _, ok := files[n]; !ok {
			t.Fatalf("missing %s", n)
		}
	}
	s1 := files["xl/worksheets/sheet1.xml"]
	for _, want := range []string{"&lt;b&gt;&amp;&lt;/b&gt;", "<v>42</v>", "&#39;=HYPERLINK", "<v>-1.5</v>", ">abc<", ">1e5<", ">NaN<", ">007<", `s="1"`} {
		if !strings.Contains(s1, want) {
			t.Errorf("sheet1 missing %q", want)
		}
	}
	wb := files["xl/workbook.xml"]
	for _, want := range []string{`name="Summary"`, `name="Summary (2)"`, `name="a_b_c_d__e_"`, `name="Sheet"`} {
		if !strings.Contains(wb, want) {
			t.Errorf("workbook missing %q in %s", want, wb)
		}
	}
	if strings.Contains(files["xl/worksheets/sheet4.xml"], strings.Repeat("z", MaxCellRunes+1)) {
		t.Error("cell not truncated to Excel limit")
	}
	// Empty workbook still valid.
	buf.Reset()
	if err := WriteXLSX(&buf, nil); err != nil {
		t.Fatal(err)
	}
	readZip(t, buf.Bytes())
}

func TestColName_Boundary(t *testing.T) {
	for i, want := range map[int]string{0: "A", 25: "Z", 26: "AA", 51: "AZ", 52: "BA", 701: "ZZ", 702: "AAA"} {
		if got := colName(i); got != want {
			t.Errorf("colName(%d)=%s want %s", i, got, want)
		}
	}
}

func TestSheetName_Uniqueness(t *testing.T) {
	used := map[string]bool{}
	names := map[string]bool{}
	long := strings.Repeat("x", 31)
	for i := 0; i < 15; i++ {
		n := sheetName(long, used)
		if utf8.RuneCountInString(n) > 31 || names[n] {
			t.Fatalf("bad name %q", n)
		}
		names[n] = true
	}
	if sheetName("'quoted'", map[string]bool{}) != "quoted" {
		t.Fatal("quotes")
	}
}

func presentation() *model.Presentation {
	p := &model.Presentation{ID: "p1", Title: "Deck", Slides: []model.Slide{
		{ID: "mc", Type: model.MultipleChoice, Title: "Pick", Options: []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}, MaxChoices: 1},
		{ID: "sc", Type: model.Scale, Title: "Rate", Options: []model.Option{{ID: "s", Label: "S"}}, ScaleMin: 1, ScaleMax: 5},
		{ID: "rk", Type: model.Ranking, Title: "Rank", Options: []model.Option{{ID: "x", Label: "X"}, {ID: "y", Label: "Y"}}},
		{ID: "wc", Type: model.WordCloud, Title: "Words"},
		{ID: "ot", Type: model.OpenText, Title: "Open"},
		{ID: "lb", Type: model.Leaderboard, Title: "Board"},
		{ID: "ct", Type: model.Content, Title: "Content"},
		{ID: "qz", Type: model.Quiz, Title: "Quiz", Options: []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}, Correct: []string{"b"}},
	}}
	return p
}

func TestBuild_Logical(t *testing.T) {
	p := presentation()
	res := &store.Results{
		Responses: []store.Response{
			{SlideID: "rk", Round: 0, ParticipantID: "u1", Answer: model.Answer{Order: []string{"y", "x"}}, CreatedAt: 2},
			{SlideID: "mc", Round: 0, ParticipantID: "u1", Answer: model.Answer{Choices: []string{"b"}}, CreatedAt: 1},
			{SlideID: "mc", Round: 1, ParticipantID: "u2", Answer: model.Answer{Choices: []string{"a"}}, CreatedAt: 1},
			{SlideID: "sc", Round: 0, ParticipantID: "u1", Answer: model.Answer{Scores: map[string]int{"s": 4}}, CreatedAt: 3},
			{SlideID: "gone", Round: 0, ParticipantID: "u1", CreatedAt: 3},
			{SlideID: "qz", Round: 0, ParticipantID: "u1", Answer: model.Answer{Choices: []string{"b"}}, Score: 900, CreatedAt: 3},
			{SlideID: "wc", Round: 0, ParticipantID: "u1", CreatedAt: 3},
		},
		Entries: []store.Entry{
			{ID: "e1", SlideID: "ot", ParticipantID: "u1", Body: "=cmd", Status: "visible", CreatedAt: 5},
			{ID: "e2", SlideID: "wc", ParticipantID: "u1", Body: "fika", Status: "visible", CreatedAt: 4},
			{ID: "e3", SlideID: "zz", ParticipantID: "u1", Body: "x", Status: "visible"},
			{ID: "e4", SlideID: "wc", Round: 3, ParticipantID: "u1", Body: "old", Status: "visible"},
		},
		Questions: []store.Question{{ID: "q1", Body: "Low?", Status: "visible"}, {ID: "q2", Body: "Top?", Status: "answered", Nickname: "Ada"}},
		Votes:     []store.QAVote{{QuestionID: "q2", ParticipantID: "u1"}, {QuestionID: "q2", ParticipantID: "u3"}},
	}
	current := map[string]*live.Results{
		"mc": {Options: []live.OptionResult{{Label: "A", Count: 0}, {Label: "B", Count: 1, Percent: 100}}},
		"sc": {Statements: []live.StatementResult{{Label: "S", Count: 1, Average: 4}}},
		"rk": {Ranking: []live.RankResult{{Label: "Y", Score: 2, Count: 1}}},
		"wc": {Words: []live.WordCount{{Text: "fika", Count: 1}}},
		"lb": {Leaderboard: []live.LeaderEntry{{Rank: 1, Nickname: "Brave Otter", Score: 900}}},
		"ot": {Respondents: 1},
		"qz": {Options: []live.OptionResult{{Label: "B", Count: 1, Correct: true}}},
	}
	sheets := Build(p, res, map[string]int{"mc": 0}, current)
	if len(sheets) != 4 {
		t.Fatal("sheets")
	}
	joined := func(s Sheet) string {
		var b strings.Builder
		for _, r := range s.Rows {
			b.WriteString(strings.Join(r, "|") + "\n")
		}
		return b.String()
	}
	sum, resp, texts, qa := joined(sheets[0]), joined(sheets[1]), joined(sheets[2]), joined(sheets[3])
	for _, want := range []string{"1|multiple_choice|Pick|B|1||100", "2|scale|Rate|S|1|4|", "3|ranking|Rank|Y|1|2|", "4|word_cloud|Words|fika|1||", "6|leaderboard|Board|Brave Otter|1|900|", "5|open_text|Open||1||", "B ✓"} {
		if !strings.Contains(sum, want) {
			t.Errorf("summary missing %q:\n%s", want, sum)
		}
	}
	if !strings.Contains(resp, "Pick|0|P-") || !strings.Contains(resp, "1. Y; 2. X") || !strings.Contains(resp, "S: 4") || strings.Contains(resp, "u1") {
		t.Errorf("responses:\n%s", resp)
	}
	if strings.Contains(resp, "|1|P-") && strings.Contains(resp, "Pick|1|") {
		t.Errorf("old round exported:\n%s", resp)
	}
	if !strings.Contains(texts, "=cmd") || strings.Contains(texts, "old") || strings.Contains(texts, "|x|") {
		t.Errorf("texts:\n%s", texts)
	}
	if strings.Index(qa, "Top?") > strings.Index(qa, "Low?") || !strings.Contains(qa, "Top?|2|answered|Ada") {
		t.Errorf("qa order:\n%s", qa)
	}
	// Nil stored results still yields headers.
	if s := Build(p, nil, nil, nil); len(s[1].Rows) != 1 {
		t.Fatal("nil results")
	}
}

func TestPseudonym_Determinism(t *testing.T) {
	a := pseudonym("p", "u")
	if a != pseudonym("p", "u") || a == pseudonym("p2", "u") || !strings.HasPrefix(a, "P-") || len(a) != 10 {
		t.Fatal(a)
	}
}

func FuzzSafeCell(f *testing.F) {
	for _, s := range []string{"=1", "-1", "+x", "@", "", "abc"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		out := SafeCell(s)
		if out == "" {
			return
		}
		switch out[0] {
		case '=', '@', '\t', '\r', '|', '%':
			t.Fatalf("dangerous output %q", out)
		case '+', '-':
			if out != s {
				t.Fatalf("number changed %q", out)
			}
		}
	})
}
