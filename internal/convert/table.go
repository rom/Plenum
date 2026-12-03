package convert

import (
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// MaxCSVBytes bounds an uploaded CSV file.
const MaxCSVBytes = 2 << 20

// decodeText turns uploaded text into UTF-8: a UTF-8 BOM is removed,
// UTF-16 (with BOM, as written by Excel's "Unicode text") is decoded, and
// bytes that are not valid UTF-8 are read as Windows-1252, which is what
// Excel on Nordic Windows systems writes for "CSV (semicolon delimited)".
// The second result names the encoding that was assumed.
func decodeText(b []byte) (string, string) {
	switch {
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		b = b[3:]
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}), bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		var order binary.ByteOrder = binary.LittleEndian
		if b[0] == 0xFE {
			order = binary.BigEndian
		}
		b = b[2:]
		u := make([]uint16, len(b)/2)
		for i := range u {
			u[i] = order.Uint16(b[2*i:])
		}
		return string(utf16.Decode(u)), "UTF-16"
	}
	if utf8.Valid(b) {
		return string(b), "UTF-8"
	}
	var sb strings.Builder
	for _, c := range b {
		if c >= 0x80 && c < 0xA0 {
			sb.WriteRune(cp1252[c-0x80])
		} else {
			sb.WriteRune(rune(c))
		}
	}
	return sb.String(), "Windows-1252"
}

var cp1252 = [32]rune{
	'€', '�', '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', '�', 'Ž', '�',
	'�', '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', '�', 'ž', 'Ÿ',
}

// sniffDelimiter picks the field separator from the first line: the most
// frequent of semicolon, comma and tab outside quotes (comma on a tie).
func sniffDelimiter(text string) rune {
	line := text
	if i := strings.IndexAny(text, "\r\n"); i >= 0 {
		line = text[:i]
	}
	counts := map[rune]int{}
	inQ := false
	for _, r := range line {
		switch {
		case r == '"':
			inQ = !inQ
		case !inQ && (r == ',' || r == ';' || r == '\t'):
			counts[r]++
		}
	}
	best := ','
	for _, r := range []rune{';', '\t'} {
		if counts[r] > counts[best] {
			best = r
		}
	}
	return best
}

// ReadCSV parses an uploaded CSV file into rows, tolerating a BOM, UTF-16
// and Windows-1252 text, comma, semicolon or tab delimiters, quoted fields
// with embedded separators, quotes and line breaks, and rows of different
// lengths. At most MaxTableRows rows are returned; more is an error.
func ReadCSV(data []byte) ([]TableRow, string, error) {
	if len(data) > MaxCSVBytes {
		return nil, "", fmt.Errorf("%w: file too large (max %d MB)", ErrInvalid, MaxCSVBytes>>20)
	}
	text, enc := decodeText(data)
	if strings.TrimSpace(text) == "" {
		return nil, enc, fmt.Errorf("%w: the file is empty", ErrInvalid)
	}
	r := csv.NewReader(strings.NewReader(text))
	r.Comma = sniffDelimiter(text)
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	var rows []TableRow
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			var pe *csv.ParseError
			if errors.As(err, &pe) {
				return nil, enc, fmt.Errorf("%w: line %d: %v", ErrInvalid, pe.Line, pe.Err)
			}
			return nil, enc, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		if len(rows) >= MaxTableRows {
			return nil, enc, fmt.Errorf("%w: too many rows (max %d)", ErrInvalid, MaxTableRows)
		}
		if len(rec) > MaxTableCols {
			rec = rec[:MaxTableCols]
		}
		line, _ := r.FieldPos(0)
		rows = append(rows, TableRow{Num: line, Cells: rec})
	}
	return rows, enc, nil
}

// TableRow is one row of a CSV file or worksheet with the row number the
// user sees (CSV line or spreadsheet row, starting at 1).
type TableRow struct {
	Num   int
	Cells []string
}

// Cell returns the trimmed cell at index i, or "" when the row is shorter
// or i is negative.
func (r TableRow) Cell(i int) string {
	if i < 0 || i >= len(r.Cells) {
		return ""
	}
	return strings.TrimSpace(r.Cells[i])
}

// Empty reports whether every cell is blank.
func (r TableRow) Empty() bool {
	for _, c := range r.Cells {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// tableRows numbers the rows of a worksheet.
func tableRows(s Sheet) []TableRow {
	out := make([]TableRow, 0, len(s.Rows))
	for i, r := range s.Rows {
		out = append(out, TableRow{Num: i + 1, Cells: r})
	}
	return out
}
