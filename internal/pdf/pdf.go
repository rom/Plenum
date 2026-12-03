// Package pdf is a small, dependency-free PDF 1.4 writer for reports: vector
// rectangles, lines, circles, text in the standard Helvetica fonts and
// JPEG/PNG images.
//
// Text uses the standard 14 fonts with WinAnsiEncoding (Windows-1252), which
// every PDF viewer provides, so no font is embedded. That character set
// covers English and the Nordic languages (å ä ö æ ø é ü š ž …); other
// characters (emoji, CJK, …) are replaced by "?". Glyph widths are those of
// Helvetica (metric-compatible Liberation Sans) and drive line wrapping.
//
// Coordinates are in points with the origin at the top-left corner of the
// page and y growing downwards.
package pdf

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"golang.org/x/text/encoding/charmap"
)

// Font selects one of the two supported standard fonts.
type Font int

// Supported fonts.
const (
	Regular Font = iota
	Bold
)

// Color is an RGB colour with components from 0 to 1.
type Color struct{ R, G, B float64 }

// Hex parses "#RRGGBB"; anything else gives black.
func Hex(s string) Color {
	if len(s) != 7 || s[0] != '#' {
		return Color{}
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return Color{}
	}
	return Color{float64(v>>16&0xFF) / 255, float64(v>>8&0xFF) / 255, float64(v&0xFF) / 255}
}

// Page sizes in points.
const (
	A4LandscapeW = 841.89
	A4LandscapeH = 595.28
)

// MaxPages bounds the size of a document.
const MaxPages = 2000

// Doc is a PDF document under construction.
type Doc struct {
	W, H   float64
	Title  string
	Author string
	// Lang is the document language (BCP 47, e.g. "sv"); it is written to
	// the catalog so screen readers pick the right voice.
	Lang    string
	Created time.Time
	pages   []*Page
	images  []*Image
}

// New returns an empty document with pages of w × h points.
func New(w, h float64) *Doc { return &Doc{W: w, H: h} }

// Page is one page; drawing operations append to its content stream.
type Page struct {
	d   *Doc
	buf bytes.Buffer
}

// AddPage appends a page. Beyond MaxPages it returns a page that is not
// written, so callers never need to check.
func (d *Doc) AddPage() *Page {
	p := &Page{d: d}
	if len(d.pages) < MaxPages {
		d.pages = append(d.pages, p)
	}
	return p
}

// Pages returns the number of pages.
func (d *Doc) Pages() int { return len(d.pages) }

func num(f float64) string {
	if f != f || f > 1e7 || f < -1e7 { // NaN or absurd: clamp
		f = 0
	}
	s := strconv.FormatFloat(f, 'f', 2, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" || s == "" {
		return "0"
	}
	return s
}

func (c Color) op(stroke bool) string {
	o := "rg"
	if stroke {
		o = "RG"
	}
	return num(c.R) + " " + num(c.G) + " " + num(c.B) + " " + o + "\n"
}

// FillRect fills a rectangle whose top-left corner is (x, y).
func (p *Page) FillRect(x, y, w, h float64, c Color) {
	if w <= 0 || h <= 0 {
		return
	}
	p.buf.WriteString(c.op(false))
	fmt.Fprintf(&p.buf, "%s %s %s %s re f\n", num(x), num(p.d.H-y-h), num(w), num(h))
}

// StrokeRect outlines a rectangle.
func (p *Page) StrokeRect(x, y, w, h, width float64, c Color) {
	p.buf.WriteString(c.op(true))
	fmt.Fprintf(&p.buf, "%s w %s %s %s %s re S\n", num(width), num(x), num(p.d.H-y-h), num(w), num(h))
}

// Line draws a straight line.
func (p *Page) Line(x1, y1, x2, y2, width float64, c Color) {
	p.buf.WriteString(c.op(true))
	fmt.Fprintf(&p.buf, "%s w %s %s m %s %s l S\n", num(width), num(x1), num(p.d.H-y1), num(x2), num(p.d.H-y2))
}

// Circle fills a circle centred on (cx, cy).
func (p *Page) Circle(cx, cy, r float64, c Color) {
	const k = 0.5523
	y := p.d.H - cy
	p.buf.WriteString(c.op(false))
	fmt.Fprintf(&p.buf, "%s %s m %s %s %s %s %s %s c %s %s %s %s %s %s c %s %s %s %s %s %s c %s %s %s %s %s %s c f\n",
		num(cx+r), num(y),
		num(cx+r), num(y+k*r), num(cx+k*r), num(y+r), num(cx), num(y+r),
		num(cx-k*r), num(y+r), num(cx-r), num(y+k*r), num(cx-r), num(y),
		num(cx-r), num(y-k*r), num(cx-k*r), num(y-r), num(cx), num(y-r),
		num(cx+k*r), num(y-r), num(cx+r), num(y-k*r), num(cx+r), num(y))
}

// Encode converts s to WinAnsi bytes; unsupported characters become '?'
// and control characters a space.
func Encode(s string) []byte {
	out := make([]byte, 0, len(s))
	enc := charmap.Windows1252
	for _, r := range s {
		switch {
		case r < 0x20 || (r >= 0x7F && r <= 0x9F):
			out = append(out, ' ')
			continue
		case r == 0x2212: // minus sign
			out = append(out, '-')
			continue
		case r == 0x00A0:
			out = append(out, ' ')
			continue
		}
		b, ok := enc.EncodeRune(r)
		if !ok {
			b = '?'
		}
		out = append(out, b)
	}
	return out
}

func pdfString(b []byte) string {
	var sb strings.Builder
	sb.WriteByte('(')
	for _, c := range b {
		switch {
		case c == '(' || c == ')' || c == '\\':
			sb.WriteByte('\\')
			sb.WriteByte(c)
		case c < 0x20 || c >= 0x7F:
			fmt.Fprintf(&sb, "\\%03o", c)
		default:
			sb.WriteByte(c)
		}
	}
	sb.WriteByte(')')
	return sb.String()
}

// Text draws s with its baseline at y.
func (p *Page) Text(x, y float64, f Font, size float64, c Color, s string) {
	if s == "" {
		return
	}
	p.buf.WriteString(c.op(false))
	fmt.Fprintf(&p.buf, "BT /F%d %s Tf %s %s Td %s Tj ET\n", int(f)+1, num(size), num(x), num(p.d.H-y), pdfString(Encode(s)))
}

// TextUp draws s rotated 90° counter-clockwise (reading bottom to top)
// with its baseline starting at x, y; the glyphs extend to the left of
// the baseline.
func (p *Page) TextUp(x, y float64, f Font, size float64, c Color, s string) {
	if s == "" {
		return
	}
	p.buf.WriteString(c.op(false))
	fmt.Fprintf(&p.buf, "BT /F%d %s Tf 0 1 -1 0 %s %s Tm %s Tj ET\n", int(f)+1, num(size), num(x), num(p.d.H-y), pdfString(Encode(s)))
}

// TextWidth returns the width of s in points.
func TextWidth(f Font, size float64, s string) float64 {
	w := 0
	tbl := &widths[0]
	if f == Bold {
		tbl = &widths[1]
	}
	for _, b := range Encode(s) {
		if b >= 32 {
			w += int(tbl[b-32])
		}
	}
	return float64(w) * size / 1000
}

// Fit truncates s with an ellipsis so it is at most max points wide.
func Fit(f Font, size float64, s string, max float64) string {
	if TextWidth(f, size, s) <= max {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && TextWidth(f, size, string(r)+"…") > max {
		r = r[:len(r)-1]
	}
	if len(r) == 0 {
		return ""
	}
	return strings.TrimRight(string(r), " ") + "…"
}

// Wrap breaks s into lines at most max points wide, breaking long words.
// At most maxLines lines are returned (0 = no limit); a cut is marked with
// an ellipsis.
func Wrap(f Font, size float64, s string, max float64, maxLines int) []string {
	var lines []string
	for _, para := range strings.Split(s, "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			cand := word
			if line != "" {
				cand = line + " " + word
			}
			if TextWidth(f, size, cand) <= max {
				line = cand
				continue
			}
			if line != "" {
				lines = append(lines, line)
			}
			// Break words longer than a line.
			for TextWidth(f, size, word) > max {
				r := []rune(word)
				n := len(r)
				for n > 1 && TextWidth(f, size, string(r[:n])) > max {
					n--
				}
				lines = append(lines, string(r[:n]))
				word = string(r[n:])
			}
			line = word
		}
		if line != "" || len(lines) == 0 {
			lines = append(lines, line)
		}
	}
	if maxLines > 0 && len(lines) > maxLines {
		lines = lines[:maxLines]
		lines[maxLines-1] = Fit(f, size, lines[maxLines-1]+" …", max)
	}
	return lines
}

// Image is an image added to a document.
type Image struct {
	W, H    int
	id      int
	filter  string // "DCTDecode" or "FlateDecode"
	color   string // DeviceRGB, DeviceGray, DeviceCMYK
	decode  string
	data    []byte
	smask   []byte // flate-compressed alpha, or nil
	objNum  int
	maskNum int
}

// DrawImage draws img into the box (x, y, w, h).
func (p *Page) DrawImage(img *Image, x, y, w, h float64) {
	if img == nil || w <= 0 || h <= 0 {
		return
	}
	fmt.Fprintf(&p.buf, "q %s 0 0 %s %s %s cm /Im%d Do Q\n", num(w), num(h), num(x), num(p.d.H-y-h), img.id)
}

func deflate(b []byte) []byte {
	var buf bytes.Buffer
	z, _ := zlib.NewWriterLevel(&buf, zlib.BestCompression)
	_, _ = z.Write(b)
	_ = z.Close()
	return buf.Bytes()
}

func utf16Text(s string) string {
	ascii := true
	for _, r := range s {
		if r >= 0x7F || r < 0x20 {
			ascii = false
			break
		}
	}
	if ascii {
		return pdfString([]byte(s))
	}
	var sb strings.Builder
	sb.WriteString("<FEFF")
	for _, u := range utf16.Encode([]rune(s)) {
		fmt.Fprintf(&sb, "%04X", u)
	}
	sb.WriteByte('>')
	return sb.String()
}

// WriteTo serialises the document.
func (d *Doc) WriteTo(w io.Writer) (int64, error) {
	if len(d.pages) == 0 {
		d.AddPage()
	}
	var out bytes.Buffer
	var offsets []int
	obj := func(body string) int {
		offsets = append(offsets, out.Len())
		n := len(offsets)
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", n, body)
		return n
	}
	stream := func(dict string, data []byte) int {
		offsets = append(offsets, out.Len())
		n := len(offsets)
		fmt.Fprintf(&out, "%d 0 obj\n<< %s /Length %d >>\nstream\n", n, dict, len(data))
		out.Write(data)
		out.WriteString("\nendstream\nendobj\n")
		return n
	}
	out.WriteString("%PDF-1.4\n%\xE2\xE3\xCF\xD3\n")
	// Object numbers are fixed up front: 1 catalog, 2 pages, 3-4 fonts.
	nPages := len(d.pages)
	firstPage := 5
	catalog := "<< /Type /Catalog /Pages 2 0 R /ViewerPreferences << /DisplayDocTitle true >>"
	if d.Lang != "" {
		catalog += " /Lang " + pdfString(Encode(d.Lang))
	}
	obj(catalog + " >>")
	kids := make([]string, nPages)
	for i := range d.pages {
		kids[i] = fmt.Sprintf("%d 0 R", firstPage+2*i)
	}
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), nPages))
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	// Images come after the pages; compute their numbers now.
	next := firstPage + 2*nPages
	var xobj strings.Builder
	for _, img := range d.images {
		img.objNum = next
		next++
		if img.smask != nil {
			img.maskNum = next
			next++
		}
		fmt.Fprintf(&xobj, " /Im%d %d 0 R", img.id, img.objNum)
	}
	res := "<< /Font << /F1 3 0 R /F2 4 0 R >>"
	if xobj.Len() > 0 {
		res += " /XObject <<" + xobj.String() + " >>"
	}
	res += " >>"
	for i, p := range d.pages {
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %s %s] /Resources %s /Contents %d 0 R >>",
			num(d.W), num(d.H), res, firstPage+2*i+1))
		stream("/Filter /FlateDecode", deflate(p.buf.Bytes()))
	}
	for _, img := range d.images {
		dict := fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /%s /BitsPerComponent 8 /Filter /%s",
			img.W, img.H, img.color, img.filter)
		if img.decode != "" {
			dict += " /Decode " + img.decode
		}
		if img.smask != nil {
			dict += fmt.Sprintf(" /SMask %d 0 R", img.maskNum)
		}
		stream(dict, img.data)
		if img.smask != nil {
			stream(fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /FlateDecode",
				img.W, img.H), img.smask)
		}
	}
	created := d.Created
	if created.IsZero() {
		created = time.Now()
	}
	info := fmt.Sprintf("<< /Producer (Plenum) /CreationDate (D:%s)", created.UTC().Format("20060102150405Z"))
	if d.Title != "" {
		info += " /Title " + utf16Text(d.Title)
	}
	if d.Author != "" {
		info += " /Author " + utf16Text(d.Author)
	}
	infoNum := obj(info + " >>")
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, infoNum, xref)
	return out.WriteTo(w)
}
