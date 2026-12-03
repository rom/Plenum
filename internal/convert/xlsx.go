package convert

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/rom/plenum/internal/textutil"
)

// A small, read-only reader for Office Open XML spreadsheets (.xlsx). It
// reads cell values only: shared strings, inline strings, numbers and
// booleans, and for formula cells the value Excel cached when the file was
// saved. Formulas are never evaluated, and macros, external links, pivot
// caches and every other part are ignored. The same archive protections as
// for PowerPoint files apply (bounded reads, exact part names, no external
// entities).

// Limits for spreadsheets.
const (
	MaxXLSXBytes       = 10 << 20
	MaxSheetXMLBytes   = 32 << 20
	MaxSharedStrBytes  = 16 << 20
	MaxSharedStrings   = 200_000
	MaxSheets          = 32
	MaxTableRows       = 2000
	MaxTableCols       = 64
	MaxCellRunes       = 4000
	maxXLSXTotalXML    = 96 << 20
	maxXLSXNestedDepth = 64
)

// Sheet is one worksheet: its name and its rows of cell text. Rows are
// trimmed of trailing empty cells; empty rows are kept (as nil) so row
// numbers in error messages match what the user sees in Excel.
type Sheet struct {
	Name string
	Rows [][]string
}

// ReadXLSX returns the worksheets of an .xlsx file in workbook order.
func ReadXLSX(data []byte) ([]Sheet, error) {
	if len(data) > MaxXLSXBytes {
		return nil, fmt.Errorf("%w: file too large", ErrInvalid)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("%w: not a spreadsheet (%v)", ErrInvalid, err)
	}
	idx, err := indexZip(zr)
	if err != nil {
		return nil, err
	}
	var total int64
	read := func(name string, limit int64) ([]byte, error) {
		f := idx[name]
		if f == nil {
			return nil, nil
		}
		raw, ok, err := readPart(f, limit)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("%w: %s too large", ErrInvalid, path.Base(name))
		}
		total += int64(len(raw))
		if total > maxXLSXTotalXML {
			return nil, fmt.Errorf("%w: spreadsheet too large", ErrInvalid)
		}
		return raw, nil
	}
	wb, err := read("xl/workbook.xml", MaxRelsBytes)
	if err != nil {
		return nil, err
	}
	if wb == nil {
		return nil, fmt.Errorf("%w: not an .xlsx spreadsheet", ErrInvalid)
	}
	var book struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			RID  string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := strictDecode(wb, &book); err != nil {
		return nil, err
	}
	relsRaw, err := read("xl/_rels/workbook.xml.rels", MaxRelsBytes)
	if err != nil {
		return nil, err
	}
	rels := map[string]relationship{}
	if relsRaw != nil {
		if rels, err = parseRels(relsRaw); err != nil {
			return nil, err
		}
	}
	ssRaw, err := read("xl/sharedStrings.xml", MaxSharedStrBytes)
	if err != nil {
		return nil, err
	}
	shared, err := parseSharedStrings(ssRaw)
	if err != nil {
		return nil, err
	}
	var out []Sheet
	for i, s := range book.Sheets {
		if len(out) >= MaxSheets {
			break
		}
		name := ""
		if r, ok := rels[s.RID]; ok {
			name = resolveTarget("xl", r, "xl/worksheets/")
		}
		if name == "" {
			// Workbooks without relationships use the conventional name.
			name = fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1)
		}
		raw, err := read(name, MaxSheetXMLBytes)
		if err != nil {
			return nil, err
		}
		if raw == nil {
			continue
		}
		rows, err := parseSheetXML(raw, shared)
		if err != nil {
			return nil, err
		}
		out = append(out, Sheet{Name: textutil.Line(s.Name, 64), Rows: rows})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: the spreadsheet has no worksheets", ErrInvalid)
	}
	return out, nil
}

func strictDecode(raw []byte, v any) error {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = true
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return nil
}

// parseSharedStrings reads the shared string table. Rich text runs (r/t)
// are concatenated; phonetic hints (rPh) are skipped.
func parseSharedStrings(raw []byte) ([]string, error) {
	if raw == nil {
		return nil, nil
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = true
	var out []string
	var cur strings.Builder
	var inSI, inT bool
	skip, depth := 0, 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: shared strings: %v", ErrInvalid, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth > maxXLSXNestedDepth {
				return nil, fmt.Errorf("%w: nesting too deep", ErrInvalid)
			}
			switch t.Name.Local {
			case "si":
				inSI = true
				cur.Reset()
			case "rPh":
				skip++
			case "t":
				inT = true
			}
		case xml.EndElement:
			depth--
			switch t.Name.Local {
			case "si":
				if len(out) >= MaxSharedStrings {
					return nil, fmt.Errorf("%w: too many strings", ErrInvalid)
				}
				out = append(out, cur.String())
				inSI = false
			case "rPh":
				skip--
			case "t":
				inT = false
			}
		case xml.CharData:
			if inSI && inT && skip == 0 && cur.Len() < MaxCellRunes*4 {
				cur.Write(t)
			}
		}
	}
	return out, nil
}

// colIndex converts a cell reference such as "AB12" to a zero-based column
// index; ok is false for malformed references.
func colIndex(ref string) (int, bool) {
	n, i := 0, 0
	for ; i < len(ref); i++ {
		c := ref[i]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		if c < 'A' || c > 'Z' {
			break
		}
		n = n*26 + int(c-'A'+1)
		if n > 16384 {
			return 0, false
		}
	}
	if i == 0 {
		return 0, false
	}
	return n - 1, true
}

// parseSheetXML reads the cell values of one worksheet. Cells past
// MaxTableCols and rows past MaxTableRows are ignored.
func parseSheetXML(raw []byte, shared []string) ([][]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = true
	var rows [][]string
	var row []string
	rowNum, col := -1, 0
	var cellType string
	var val strings.Builder
	var inV, inIS, inT, inCell bool
	inFormula := false
	depth := 0
	setCell := func(c int, v string) {
		if c >= MaxTableCols || rowNum < 0 || rowNum >= MaxTableRows {
			return
		}
		for len(row) <= c {
			row = append(row, "")
		}
		row[c] = v
	}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: worksheet: %v", ErrInvalid, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth > maxXLSXNestedDepth {
				return nil, fmt.Errorf("%w: nesting too deep", ErrInvalid)
			}
			switch t.Name.Local {
			case "row":
				next := rowNum + 1
				for _, a := range t.Attr {
					if a.Name.Local == "r" {
						if n, err := strconv.Atoi(a.Value); err == nil && n >= 1 && n <= 1048576 {
							next = n - 1
						}
					}
				}
				if next <= rowNum {
					next = rowNum + 1
				}
				rowNum, col, row = next, 0, nil
			case "c":
				inCell, cellType = true, ""
				val.Reset()
				c := col
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "r":
						if n, ok := colIndex(a.Value); ok {
							c = n
						}
					case "t":
						cellType = a.Value
					}
				}
				col = c
			case "v":
				inV = inCell
			case "f":
				inFormula = true
			case "is":
				inIS = inCell
			case "t":
				inT = inIS
			}
		case xml.EndElement:
			depth--
			switch t.Name.Local {
			case "c":
				if inCell {
					setCell(col, cellText(cellType, val.String(), shared))
					col++
				}
				inCell = false
			case "v":
				inV = false
			case "f":
				inFormula = false
			case "is":
				inIS = false
			case "t":
				inT = false
			case "row":
				if rowNum >= 0 && rowNum < MaxTableRows {
					for len(rows) < rowNum {
						rows = append(rows, nil)
					}
					rows = append(rows, row)
				}
				row = nil
			}
		case xml.CharData:
			// Formula text (f) is never read: only the cached value (v).
			if (inV || inT) && !inFormula && val.Len() < MaxCellRunes*4 {
				val.Write(t)
			}
		}
	}
	return rows, nil
}

func cellText(typ, v string, shared []string) string {
	switch typ {
	case "s":
		i, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || i < 0 || i >= len(shared) {
			return ""
		}
		v = shared[i]
	case "b":
		if strings.TrimSpace(v) == "1" {
			return "TRUE"
		}
		return "FALSE"
	case "e":
		return "" // #DIV/0!, #REF! and friends
	case "", "n":
		// Numbers are stored in full precision; show integers plainly.
		if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
			v = strconv.FormatFloat(f, 'f', -1, 64)
		}
	}
	return textutil.Line(v, MaxCellRunes)
}
