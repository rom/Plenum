package convert

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// xsheet is a worksheet for buildXLSX. Cells that parse as numbers are
// written as numbers, cells starting with "=" as formulas with a cached
// value after "|", and other text alternates between shared and inline
// strings so both code paths are exercised.
type xsheet struct {
	name string
	rows [][]string
}

func colName(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

func esc(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func buildXLSX(t testing.TB, sheets ...xsheet) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	put := func(name, body string) {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	var shared []string
	var wb, rels strings.Builder
	wb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>`)
	rels.WriteString(`<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for si, sh := range sheets {
		fmt.Fprintf(&wb, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, esc(sh.name), si+1, si+1)
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, si+1, si+1)
		var x strings.Builder
		x.WriteString(`<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
		for ri, row := range sh.rows {
			if row == nil {
				continue // a gap: the next row carries an explicit number
			}
			fmt.Fprintf(&x, `<row r="%d">`, ri+1)
			for ci, v := range row {
				if v == "" {
					continue
				}
				ref := colName(ci) + strconv.Itoa(ri+1)
				switch {
				case strings.HasPrefix(v, "="):
					f, cached, _ := strings.Cut(v[1:], "|")
					fmt.Fprintf(&x, `<c r="%s" t="str"><f>%s</f><v>%s</v></c>`, ref, esc(f), esc(cached))
				case isPlainNumber(v):
					fmt.Fprintf(&x, `<c r="%s"><v>%s</v></c>`, ref, v)
				case (ri+ci)%2 == 0:
					fmt.Fprintf(&x, `<c r="%s" t="s"><v>%d</v></c>`, ref, len(shared))
					shared = append(shared, v)
				default:
					fmt.Fprintf(&x, `<c r="%s" t="inlineStr"><is><t>%s</t></is></c>`, ref, esc(v))
				}
			}
			x.WriteString(`</row>`)
		}
		x.WriteString(`</sheetData></worksheet>`)
		put(fmt.Sprintf("xl/worksheets/sheet%d.xml", si+1), x.String())
	}
	wb.WriteString(`</sheets></workbook>`)
	rels.WriteString(`</Relationships>`)
	put("xl/workbook.xml", wb.String())
	put("xl/_rels/workbook.xml.rels", rels.String())
	var ss strings.Builder
	ss.WriteString(`<?xml version="1.0" encoding="UTF-8"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	for i, s := range shared {
		if i%3 == 1 {
			// Rich text: two runs plus a phonetic hint that must be skipped.
			half := len(s) / 2
			for half > 0 && half < len(s) && (s[half]&0xC0) == 0x80 {
				half--
			}
			fmt.Fprintf(&ss, `<si><r><t>%s</t></r><r><rPr><b/></rPr><t xml:space="preserve">%s</t></r><rPh><t>PHONETIC</t></rPh></si>`, esc(s[:half]), esc(s[half:]))
		} else {
			fmt.Fprintf(&ss, `<si><t>%s</t></si>`, esc(s))
		}
	}
	ss.WriteString(`</sst>`)
	put("xl/sharedStrings.xml", ss.String())
	put("[Content_Types].xml", `<Types/>`)
	z.Close()
	return buf.Bytes()
}

func isPlainNumber(s string) bool {
	_, err := strconv.ParseFloat(s, 64)
	return err == nil && !strings.ContainsAny(s, " ,")
}

func kahootSheet() xsheet {
	return xsheet{name: "Sheet1", rows: [][]string{
		{"", "Quiz template"},
		{"", "Add questions, at least two answer alternatives, time limit and choose correct answers (at least one). Have fun creating your awesome quiz!"},
		{"", "Remember: questions have a limit of 120 characters and answers can have 75 characters max. Text will turn red in Excel or Google Docs if you exceed this limit."},
		nil,
		{"", "Question - max 120 characters", "Answer 1 - max 75 characters", "Answer 2 - max 75 characters", "Answer 3 - max 75 characters", "Answer 4 - max 75 characters", "Time limit (sec) – 5, 10, 20, 30, 60, 90, 120, or 240 secs", "Correct answer(s) - choose at least one"},
		{"1", "Vilket år grundades Stockholm?", "1252", "1523", "1658", "", "30", "1"},
		{"2", "Vilka är nordiska länder?", "Danmark", "Tyskland", "Finland", "Island", "20", "1,3,4"},
		{"3", "Vad heter Finlands huvudstad på svenska?", "Åbo", "", "Helsingfors", "", "240", "3"},
		{"4", "=CONCAT(\"Formula \",\"question\")|Formel: blir aldrig körd?", "Ja", "Nej", "", "", "", "2"},
		{"5", "Utan rätt svar", "A", "B", "", "", "20", ""},
		{"6", "", "orphan answer", "", "", "", "", ""},
	}}
}

func mentimeterSheets() []xsheet {
	return []xsheet{
		{name: "Participants", rows: [][]string{
			{"Session", "Participant", "Vilken dag passar bäst?", "Ett ord om hösten"},
			{"1", "1", "Måndag", "regn"},
			{"1", "2", "Fredag", "löv"},
		}},
		{name: "By Question", rows: [][]string{
			{"Session", "Presentation", "Question number", "Question type", "Question title", "Response", "Percentage"},
			{"1", "Workshop", "1", "Multiple Choice", "Vilken dag passar bäst?", "Måndag", "50%", "Fredag", "50%"},
			{"", "", "", "", "", "Onsdag", "0%"},
			{"1", "Workshop", "2", "Word Cloud", "Ett ord om hösten", "regn", "1", "löv", "1"},
			{"1", "Workshop", "3", "Scales", "Hur nöjd är du?", "Lokalen", "4.5", "Maten", "3"},
			{"1", "Workshop", "4", "Ranking", "Rangordna", "Kaffe", "1", "Te", "2"},
			{"1", "Workshop", "5", "Open Ended", "Vad saknas?"},
			{"1", "Workshop", "6", "Q&A", "Frågor"},
			{"1", "Workshop", "7", "Select Answer", "Huvudstad i Danmark?", "Köpenhamn", "80%", "Århus", "20%"},
			{"1", "Workshop", "8", "Pin on Image", "Var bor du?"},
			{"1", "Workshop", "9", "100 points", "Fördela", "Skola", "50", "Vård", "50"},
			{"1", "Workshop", "10", "Heading", "Tack!"},
			{"2", "Workshop", "1", "Multiple Choice", "Vilken dag passar bäst?", "Torsdag", "100%"},
			{"1", "Workshop", "11", "Ranking", "Bara ett", "X", "1"},
		}},
	}
}

// TestWriteImportCorpus regenerates the spreadsheet files in
// testdata/import. Run with PLENUM_WRITE_CORPUS=1.
func TestWriteImportCorpus(t *testing.T) {
	if os.Getenv("PLENUM_WRITE_CORPUS") == "" {
		t.Skip("set PLENUM_WRITE_CORPUS=1 to regenerate")
	}
	files := map[string][]byte{
		"kahoot.xlsx":                  buildXLSX(t, kahootSheet()),
		"mentimeter.xlsx":              buildXLSX(t, mentimeterSheets()...),
		"mentimeter_participants.xlsx": buildXLSX(t, mentimeterSheets()[0]),
		"questions.xlsx": buildXLSX(t, xsheet{name: "Frågor", rows: [][]string{
			{"Type", "Title", "Options", "Correct"},
			{"quiz", "Största sjön i Sverige?", "Vänern|Vättern|Mälaren", "Vänern"},
			{"word_cloud", "Ett ord om fredagar"},
		}}),
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join("testdata", "import", name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join("testdata", "import", "malformed.xlsx"), pptx(t, map[string]string{"xl/workbook.xml": "<workbook><sheets><sheet name='x' r:id='1'"}), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadXLSX_Logical(t *testing.T) {
	sheets, err := ReadXLSX(buildXLSX(t, kahootSheet(), xsheet{name: "Två & tre", rows: [][]string{{"a", "", "c"}, nil, {"", "12.50", "TRUE"}}}))
	if err != nil {
		t.Fatal(err)
	}
	if len(sheets) != 2 || sheets[1].Name != "Två & tre" {
		t.Fatalf("%+v", sheets)
	}
	k := sheets[0].Rows
	if k[4][1] != "Question - max 120 characters" || k[5][1] != "Vilket år grundades Stockholm?" || k[5][2] != "1252" {
		t.Fatalf("%q", k[4:6])
	}
	if k[3] != nil {
		t.Fatal("gap rows are kept empty")
	}
	if k[8][1] != "Formel: blir aldrig körd?" {
		t.Fatalf("formula must use the cached value, got %q", k[8][1])
	}
	for _, r := range k {
		for _, c := range r {
			if strings.Contains(c, "PHONETIC") {
				t.Fatal("phonetic run leaked")
			}
		}
	}
	two := sheets[1].Rows
	if len(two) != 3 || two[0][2] != "c" || two[2][1] != "12.5" || two[2][2] != "TRUE" {
		t.Fatalf("%q", two)
	}
}

func TestReadXLSX_CellTypes(t *testing.T) {
	shared := []string{"zero", "one"}
	for in, want := range map[[2]string]string{
		{"s", "1"}: "one", {"s", "9"}: "", {"s", "x"}: "", {"b", "1"}: "TRUE", {"b", "0"}: "FALSE",
		{"e", "#DIV/0!"}: "", {"n", "1.0"}: "1", {"", "3.25"}: "3.25", {"str", "a\nb"}: "a b", {"n", "abc"}: "abc",
	} {
		if got := cellText(in[0], in[1], shared); got != want {
			t.Errorf("%v: %q want %q", in, got, want)
		}
	}
	for ref, want := range map[string]int{"A1": 0, "z9": 25, "AA1": 26, "XFD1": 16383} {
		if got, ok := colIndex(ref); !ok || got != want {
			t.Errorf("%s: %d", ref, got)
		}
	}
	for _, bad := range []string{"1", "", "XFDA1", "AAAAA1"} {
		if _, ok := colIndex(bad); ok {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestReadXLSX_Malformed(t *testing.T) {
	wbOK := `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="S" r:id="rId1"/></sheets></workbook>`
	cases := map[string][]byte{
		"not zip":       []byte("PK\x03\x04nope"),
		"no workbook":   pptx(t, map[string]string{"xl/worksheets/sheet1.xml": "<worksheet/>"}),
		"bad workbook":  pptx(t, map[string]string{"xl/workbook.xml": "<workbook><sheets>"}),
		"no sheets":     pptx(t, map[string]string{"xl/workbook.xml": "<workbook><sheets/></workbook>"}),
		"missing sheet": pptx(t, map[string]string{"xl/workbook.xml": wbOK}),
		"bad rels":      pptx(t, map[string]string{"xl/workbook.xml": wbOK, "xl/_rels/workbook.xml.rels": "<Relationships><"}),
		"bad shared":    pptx(t, map[string]string{"xl/workbook.xml": wbOK, "xl/sharedStrings.xml": "<sst><si><t>x</sst>", "xl/worksheets/sheet1.xml": "<worksheet/>"}),
		"bad sheet":     pptx(t, map[string]string{"xl/workbook.xml": wbOK, "xl/worksheets/sheet1.xml": "<worksheet><sheetData><row>"}),
		"deep sheet":    pptx(t, map[string]string{"xl/workbook.xml": wbOK, "xl/worksheets/sheet1.xml": strings.Repeat("<a>", 100) + strings.Repeat("</a>", 100)}),
		"deep shared":   pptx(t, map[string]string{"xl/workbook.xml": wbOK, "xl/sharedStrings.xml": strings.Repeat("<a>", 100) + strings.Repeat("</a>", 100)}),
		"xxe":           pptx(t, map[string]string{"xl/workbook.xml": wbOK, "xl/worksheets/sheet1.xml": `<?xml version="1.0"?><!DOCTYPE w [<!ENTITY x SYSTEM "file:///etc/passwd">]><worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>&x;</t></is></c></row></sheetData></worksheet>`}),
		"too large":     append([]byte("PK\x03\x04"), make([]byte, MaxXLSXBytes)...),
		"traversal":     pptx(t, map[string]string{"xl/workbook.xml": wbOK, "xl/_rels/workbook.xml.rels": rels([3]string{"rId1", "worksheet", "../../etc/passwd"}), "etc/passwd": "<worksheet/>"}),
		"many parts":    manyParts(t),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ReadXLSX(data); !errors.Is(err, ErrInvalid) {
				t.Fatalf("got %v", err)
			}
		})
	}
	// The corpus file is malformed too.
	b, err := os.ReadFile("testdata/import/malformed.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReadXLSX(b); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}

func manyParts(t *testing.T) []byte {
	files := map[string]string{}
	for i := 0; i <= MaxZipEntries; i++ {
		files[fmt.Sprintf("x/%d", i)] = ""
	}
	return pptx(t, files)
}

func TestReadXLSX_Limits(t *testing.T) {
	var rows [][]string
	for i := 0; i < MaxTableRows+50; i++ {
		row := make([]string, MaxTableCols+5)
		for j := range row {
			row[j] = "1"
		}
		rows = append(rows, row)
	}
	sheets, err := ReadXLSX(buildXLSX(t, xsheet{name: "big", rows: rows}))
	if err != nil {
		t.Fatal(err)
	}
	if len(sheets[0].Rows) != MaxTableRows || len(sheets[0].Rows[0]) != MaxTableCols {
		t.Fatalf("%d rows, %d cols", len(sheets[0].Rows), len(sheets[0].Rows[0]))
	}
	// Workbooks without relationships fall back to conventional names and
	// at most MaxSheets sheets are read.
	var wb strings.Builder
	wb.WriteString(`<workbook><sheets>`)
	files := map[string]string{}
	for i := 0; i < MaxSheets+3; i++ {
		fmt.Fprintf(&wb, `<sheet name="s%d"/>`, i)
		files[fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1)] = `<worksheet><sheetData><row><c><v>7</v></c></row></sheetData></worksheet>`
	}
	wb.WriteString(`</sheets></workbook>`)
	files["xl/workbook.xml"] = wb.String()
	sheets, err = ReadXLSX(pptx(t, files))
	if err != nil || len(sheets) != MaxSheets || sheets[0].Rows[0][0] != "7" {
		t.Fatalf("%v %d", err, len(sheets))
	}
	// Too many shared strings.
	var ss strings.Builder
	ss.WriteString("<sst>")
	for i := 0; i <= MaxSharedStrings; i++ {
		ss.WriteString("<si><t>x</t></si>")
	}
	ss.WriteString("</sst>")
	files["xl/sharedStrings.xml"] = ss.String()
	if _, err := ReadXLSX(pptx(t, files)); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}
