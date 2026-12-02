package export

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/rom/plenum/internal/slides"
	"github.com/rom/plenum/internal/store"
)

func TestSafeCell_Security_FormulaInjection(t *testing.T) {
	cases := map[string]string{
		"=1+1":              "'=1+1",
		"+1":                "'+1",
		"-1":                "'-1",
		"@SUM(A1)":          "'@SUM(A1)",
		"\t=1":              "'\t=1",
		"\r=1":              "'\r=1",
		"=HYPERLINK(\"x\")": "'=HYPERLINK(\"x\")",
		"plain":             "plain",
		"":                  "",
		"a=1":               "a=1",
		"\x00=1":            "'=1", // control char stripped first, then neutralised
		"\x01\x02+cmd":      "'+cmd",
	}
	for in, want := range cases {
		if got := SafeCell(in); got != want {
			t.Errorf("SafeCell(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSafeCell_Encoding(t *testing.T) {
	cases := map[string]string{
		"Åäö ÆØÅ æøå":       "Åäö ÆØÅ æøå",
		"😀":                 "😀",
		"bad\xffutf8":       "badutf8",
		"nul\x00":           "nul",
		"keep\ttab\nnl\rcr": "keep\ttab\nnl\rcr",
		"￾￿":                "",
		"rtl \u202e":        "rtl \u202e",
		"zw\u200b":          "zw\u200b",
		"עברית":             "עברית",
	}
	for in, want := range cases {
		got := SafeCell(in)
		if got != want {
			t.Errorf("SafeCell(%q) = %q, want %q", in, got, want)
		}
		if !utf8.ValidString(got) {
			t.Errorf("SafeCell(%q) produced invalid UTF-8", in)
		}
	}
}

func TestPseudonym_Logical(t *testing.T) {
	a := Pseudonym("s1", "p1")
	if a != Pseudonym("s1", "p1") || a == Pseudonym("s2", "p1") || a == Pseudonym("s1", "p2") {
		t.Error("pseudonym not stable / not session-scoped")
	}
	if !strings.HasPrefix(a, "P-") || len(a) != 8 || strings.Contains(a, "p1") {
		t.Errorf("pseudonym format: %q", a)
	}
}

func TestColName_Boundary(t *testing.T) {
	for i, want := range map[int]string{0: "A", 25: "Z", 26: "AA", 51: "AZ", 52: "BA", 701: "ZZ", 702: "AAA", 16383: "XFD"} {
		if got := colName(i); got != want {
			t.Errorf("colName(%d) = %q, want %q", i, got, want)
		}
	}
}

func TestSheetName_Malformed(t *testing.T) {
	cases := map[string]string{
		"Summary":               "Summary",
		"a[b]c:d*e?f/g\\h":      "a_b_c_d_e_f_g_h",
		"":                      "Sheet",
		"   ":                   "Sheet",
		strings.Repeat("å", 40): strings.Repeat("å", 31),
		"Résultats 😀":           "Résultats 😀",
	}
	for in, want := range cases {
		if got := SheetName(in); got != want {
			t.Errorf("SheetName(%q) = %q, want %q", in, got, want)
		}
	}
}

func mcfg(t *testing.T, typ, raw string) *slides.Config {
	t.Helper()
	c, err := slides.Parse(typ, json.RawMessage(raw))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func sampleData(t *testing.T) *Data {
	t.Helper()
	sl := func(id, typ string) *store.Slide { return &store.Slide{ID: id, Type: typ} }
	d := &Data{
		Session: &store.LiveSession{ID: "sess", Code: "123456", StartedAt: 1_700_000_000_000, EndedAt: 1_700_000_600_000},
		Title:   "=Möte & <test>",
		Slides: []*store.Slide{
			sl("mc", slides.TypeMultipleChoice), sl("qz", slides.TypeQuiz), sl("wc", slides.TypeWordCloud),
			sl("oe", slides.TypeOpenEnded), sl("sc", slides.TypeScales), sl("rk", slides.TypeRanking),
			sl("fm", slides.TypeForm), sl("qa", slides.TypeQA), sl("lb", slides.TypeLeaderboard), sl("ct", slides.TypeContent),
		},
		Configs: map[string]*slides.Config{
			"mc": mcfg(t, slides.TypeMultipleChoice, `{"title":"=Poll","options":[{"id":"a","label":"=evil()"},{"id":"b","label":"Bä"}],"multiple":true}`),
			"qz": mcfg(t, slides.TypeQuiz, `{"title":"Quiz","options":[{"id":"a","label":"Right","correct":true},{"id":"b","label":"Wrong"}]}`),
			"wc": mcfg(t, slides.TypeWordCloud, `{"title":"Cloud"}`),
			"oe": mcfg(t, slides.TypeOpenEnded, `{"title":"Open"}`),
			"sc": mcfg(t, slides.TypeScales, `{"title":"Scale","statements":[{"id":"x","label":"X"}]}`),
			"rk": mcfg(t, slides.TypeRanking, `{"title":"Rank","items":[{"id":"a","label":"A"},{"id":"b","label":"B"}]}`),
			"fm": mcfg(t, slides.TypeForm, `{"title":"Form","fields":[{"id":"n","label":"Name"},{"id":"s","label":"S","kind":"select","options":["x"]}]}`),
			"qa": mcfg(t, slides.TypeQA, `{"title":"Q&A"}`),
			"lb": mcfg(t, slides.TypeLeaderboard, `{"title":"Top"}`),
			"ct": mcfg(t, slides.TypeContent, `{"title":"Thanks"}`),
		},
		Nicknames: map[string]string{"p1": "Åsa", "p2": "@bob"},
	}
	add := func(slide, pid string, at int64, p string) {
		d.Responses = append(d.Responses, &store.Response{SlideID: slide, ParticipantID: pid, CreatedAt: at, Payload: json.RawMessage(p)})
	}
	add("mc", "p1", 3, `{"choices":["a","b"]}`)
	add("mc", "p2", 1, `{"choices":["zz"]}`)
	add("qz", "p1", 2, `{"choices":["a"],"correct":true,"points":900,"time_ms":1000}`)
	add("qz", "p2", 2, `{"choices":["b"],"time_ms":2000}`)
	add("wc", "p1", 2, `{"words":["=cmd","glad"]}`)
	add("oe", "p1", 2, `{"text":"+danger <b>&</b> \u0001"}`)
	add("sc", "p1", 2, `{"ratings":{"x":4}}`)
	add("rk", "p1", 2, `{"order":["b","a"]}`)
	add("fm", "p1", 2, `{"fields":{"n":"-1","s":"x"}}`)
	add("ghost", "p1", 2, `{"text":"slide was deleted"}`)
	add("oe", "p2", 2, `not json`)
	d.Questions = []*store.Question{
		{SlideID: "qa", ParticipantID: "p2", Text: "@here why?", Status: "approved", Upvotes: 3, CreatedAt: 5},
		{SlideID: "ghost", ParticipantID: "p2", Text: "orphan"},
	}
	return d
}

func TestAnswerText_Logical(t *testing.T) {
	d := sampleData(t)
	cases := []struct {
		typ, slide, payload, want string
	}{
		{slides.TypeMultipleChoice, "mc", `{"choices":["a","b","zz"]}`, "=evil(); Bä; zz"},
		{slides.TypeQuiz, "qz", `{"choices":["a"],"correct":true,"points":5}`, "Right (correct=true, points=5)"},
		{slides.TypeWordCloud, "wc", `{"words":["a","b"]}`, "a; b"},
		{slides.TypeOpenEnded, "oe", `{"text":"hi"}`, "hi"},
		{slides.TypeScales, "sc", `{"ratings":{"x":3,"gone":1}}`, "X=3"},
		{slides.TypeRanking, "rk", `{"order":["b","a"]}`, "1. B; 2. A"},
		{slides.TypeForm, "fm", `{"fields":{"n":"Åsa"}}`, "Name: Åsa"},
		{slides.TypeContent, "ct", `{}`, ""},
	}
	for _, c := range cases {
		var p slides.Payload
		_ = json.Unmarshal([]byte(c.payload), &p)
		if got := AnswerText(c.typ, d.Configs[c.slide], &p); got != c.want {
			t.Errorf("%s: %q, want %q", c.typ, got, c.want)
		}
	}
}

func TestCSV_Logical_Security(t *testing.T) {
	d := sampleData(t)
	var buf bytes.Buffer
	if err := CSV(&buf, d, false); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	if !bytes.HasPrefix(b, []byte("\xEF\xBB\xBF")) {
		t.Fatal("missing BOM")
	}
	recs, err := csv.NewReader(bytes.NewReader(b[3:])).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if recs[0][0] != "slide" || len(recs) != 1+9+1 { // header + 9 valid responses + 1 question
		t.Fatalf("rows: %d\n%v", len(recs), recs)
	}
	for _, r := range recs {
		for _, c := range r {
			if c != "" && strings.ContainsRune("=+-@\t\r", rune(c[0])) {
				t.Errorf("unsafe cell %q", c)
			}
		}
	}
	// Ordered by slide index then time: mc p2 (t=1) before mc p1 (t=3).
	if recs[1][5] != "zz" || recs[2][5] != "'=evil(); Bä" {
		t.Errorf("ordering/escaping: %v / %v", recs[1], recs[2])
	}
	// Pseudonyms only: no raw participant IDs leak.
	if strings.Contains(string(b), "p1") || strings.Contains(string(b), "Åsa,") {
		t.Error("participant identifiers leaked into raw export")
	}

	buf.Reset()
	if err := CSV(&buf, d, true); err != nil {
		t.Fatal(err)
	}
	sum, err := csv.NewReader(bytes.NewReader(buf.Bytes()[3:])).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	joined := map[string]bool{}
	for _, r := range sum {
		joined[r[2]+"|"+r[3]+"|"+r[4]] = true
	}
	for _, want := range []string{
		"multiple_choice|'=evil()|1", "quiz|Right|1", "word_cloud|'=cmd|1", "open_ended|responses|1",
		"scales|X|4.00", "ranking|B|2.00", "form|responses|1", "qa|questions|1", "leaderboard|Åsa|900",
		"multiple_choice|respondents|2",
	} {
		if !joined[want] {
			t.Errorf("summary missing %q\n%v", want, sum)
		}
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

func TestCSV_Resilience_WriterErrors(t *testing.T) {
	d := sampleData(t)
	if err := CSV(&failWriter{0}, d, false); err == nil {
		t.Error("BOM write error swallowed")
	}
	if err := CSV(&failWriter{1}, d, true); err == nil {
		t.Error("flush error swallowed")
	}
	if err := XLSX(&failWriter{0}, d); err == nil {
		t.Error("xlsx write error swallowed")
	}
	for n := 0; n < 40; n++ {
		_ = XLSX(&failWriter{n}, d) // must never panic
	}
}

// openXLSX unzips a workbook and proves every part is well-formed XML.
func openXLSX(t *testing.T, b []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(rc)
		_ = rc.Close()
		dec := xml.NewDecoder(bytes.NewReader(body))
		dec.Strict = true
		for {
			_, err := dec.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("%s is not well-formed XML: %v\n%s", f.Name, err, body)
			}
		}
		parts[f.Name] = string(body)
	}
	for _, need := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/styles.xml"} {
		if _, ok := parts[need]; !ok {
			t.Fatalf("missing part %s", need)
		}
	}
	return parts
}

// cellTexts extracts the inline string values of a worksheet.
func cellTexts(t *testing.T, sheet string) []string {
	t.Helper()
	var ws struct {
		Rows []struct {
			Cells []struct {
				T string `xml:"is>t"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal([]byte(sheet), &ws); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range ws.Rows {
		for _, c := range r.Cells {
			out = append(out, c.T)
		}
	}
	return out
}

func TestXLSX_WellFormed_Security(t *testing.T) {
	d := sampleData(t)
	var buf bytes.Buffer
	if err := XLSX(&buf, d); err != nil {
		t.Fatal(err)
	}
	parts := openXLSX(t, buf.Bytes())
	if !strings.Contains(parts["xl/workbook.xml"], `name="Session"`) || !strings.Contains(parts["xl/workbook.xml"], `name="Responses"`) {
		t.Error("sheet names")
	}
	cells := cellTexts(t, parts["xl/worksheets/sheet1.xml"])
	if cells[1] != "'=Möte & <test>" {
		t.Errorf("title cell: %q", cells[1])
	}
	if !strings.Contains(parts["xl/worksheets/sheet1.xml"], "Ended (UTC)") {
		t.Error("ended row missing")
	}
	for _, s := range []string{"xl/worksheets/sheet2.xml", "xl/worksheets/sheet3.xml"} {
		for _, c := range cellTexts(t, parts[s]) {
			if c != "" && strings.ContainsRune("=+-@", rune(c[0])) {
				t.Errorf("%s: unsafe cell %q", s, c)
			}
		}
	}
	// Session still running: no "Ended" row.
	d.Session.EndedAt = 0
	buf.Reset()
	_ = XLSX(&buf, d)
	if strings.Contains(openXLSX(t, buf.Bytes())["xl/worksheets/sheet1.xml"], "Ended (UTC)") {
		t.Error("ended row for running session")
	}
}

func TestWriteWorkbook_Corpus_Encoding(t *testing.T) {
	f, err := os.Open("testdata/cells.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var rows [][]string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if l := sc.Text(); l != "" && !strings.HasPrefix(l, "#") {
			rows = append(rows, []string{l})
		}
	}
	rows = append(rows, []string{"nul\x00 bell\a bad\xff fffe￾", "tab\tnl\n", "\u200b\u202eRTL"})
	var buf bytes.Buffer
	if err := WriteWorkbook(&buf, []Sheet{{Name: "Corpus", Rows: rows}}); err != nil {
		t.Fatal(err)
	}
	cells := cellTexts(t, openXLSX(t, buf.Bytes())["xl/worksheets/sheet1.xml"])
	i := 0
	for _, r := range rows {
		for _, in := range r {
			if want := SafeCell(in); cells[i] != want {
				t.Errorf("cell %d: %q, want %q", i, cells[i], want)
			}
			i++
		}
	}
}

func TestWriteWorkbook_EdgeSheetNames(t *testing.T) {
	sheets := []Sheet{
		{Name: "Data", Rows: [][]string{{"a"}}},
		{Name: "data", Rows: nil},
		{Name: "DATA"},
		{Name: "x/y\"<&>"},
		{Name: ""},
		{Name: strings.Repeat("Ö", 40)},
		{Name: strings.Repeat("Ö", 40)},
	}
	var buf bytes.Buffer
	if err := WriteWorkbook(&buf, sheets); err != nil {
		t.Fatal(err)
	}
	wb := openXLSX(t, buf.Bytes())["xl/workbook.xml"]
	var w struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := xml.Unmarshal([]byte(wb), &w); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, s := range w.Sheets {
		k := strings.ToLower(s.Name)
		if seen[k] {
			t.Errorf("duplicate sheet name %q", s.Name)
		}
		seen[k] = true
		if utf8.RuneCountInString(s.Name) > 31 || strings.ContainsAny(s.Name, `[]:*?/\`) {
			t.Errorf("invalid sheet name %q", s.Name)
		}
	}
	if len(w.Sheets) != len(sheets) {
		t.Errorf("sheets: %d", len(w.Sheets))
	}
	// Empty workbook is still a valid package.
	buf.Reset()
	if err := WriteWorkbook(&buf, nil); err != nil {
		t.Fatal(err)
	}
	openXLSX(t, buf.Bytes())
}

func TestWriteWorkbook_SizeTruncation(t *testing.T) {
	big := strings.Repeat("x", 40000)
	multi := strings.Repeat("å", 20000) // 40000 bytes; truncation must not split a rune
	var buf bytes.Buffer
	if err := WriteWorkbook(&buf, []Sheet{{Name: "Big", Rows: [][]string{{big, multi}}}}); err != nil {
		t.Fatal(err)
	}
	cells := cellTexts(t, openXLSX(t, buf.Bytes())["xl/worksheets/sheet1.xml"])
	if len(cells[0]) != 32767 {
		t.Errorf("ascii cell len %d", len(cells[0]))
	}
	if !utf8.ValidString(cells[1]) || len(cells[1]) > 32767 {
		t.Errorf("multibyte cell invalid or too long: %d", len(cells[1]))
	}
	// Many rows/columns.
	rows := make([][]string, 2000)
	for i := range rows {
		rows[i] = make([]string, 30)
		for j := range rows[i] {
			rows[i][j] = "v"
		}
	}
	buf.Reset()
	if err := WriteWorkbook(&buf, []Sheet{{Name: "Rows", Rows: rows}}); err != nil {
		t.Fatal(err)
	}
	if c := cellTexts(t, openXLSX(t, buf.Bytes())["xl/worksheets/sheet1.xml"]); len(c) != 60000 {
		t.Errorf("cells: %d", len(c))
	}
}

func TestExport_Determinism_Concurrency(t *testing.T) {
	d := sampleData(t)
	var first bytes.Buffer
	_ = CSV(&first, d, true)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var b bytes.Buffer
			if err := CSV(&b, d, true); err != nil || b.String() != first.String() {
				t.Error("CSV summary not deterministic")
			}
			b.Reset()
			if err := XLSX(&b, d); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
}

func TestExport_EmptySession(t *testing.T) {
	d := &Data{Session: &store.LiveSession{ID: "s"}, Configs: map[string]*slides.Config{}}
	var buf bytes.Buffer
	if err := CSV(&buf, d, false); err != nil {
		t.Fatal(err)
	}
	if err := CSV(&buf, d, true); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	if err := XLSX(&buf, d); err != nil {
		t.Fatal(err)
	}
	openXLSX(t, buf.Bytes())
}
