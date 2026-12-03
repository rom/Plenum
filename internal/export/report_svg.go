package export

// SVG pictures of a report, one per page, drawn by the shared layout.
//
// The output is inert: every text goes through xmlEscape, colours are
// checked hex values, there are no scripts, event attributes, links,
// external references or fonts; a logo is embedded as a data: URI of the
// already validated PNG or JPEG bytes.

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
)

// Picture size of image exports: 16:9 like the PowerPoint report.
const (
	imageW      = pptxW
	imageH      = pptxH
	imageMargin = 32.0
)

// svgFonts names the theme font with metric-compatible fallbacks that
// cover Nordic letters; text is measured with Helvetica metrics.
const svgFonts = "Helvetica, Arial, 'Liberation Sans', 'Nimbus Sans', 'DejaVu Sans', sans-serif"

type svgCanvas struct {
	w, h  float64
	pages []*strings.Builder
	cur   *strings.Builder
}

func svgNum(f float64) string { return strconv.FormatFloat(f, 'f', 2, 64) }

// svgColor returns a checked colour value.
func svgColor(c string) string {
	if isHex(c) {
		return strings.ToLower(c)
	}
	return "#000000"
}

func (c *svgCanvas) newPage(bg string) {
	c.cur = &strings.Builder{}
	c.pages = append(c.pages, c.cur)
	fmt.Fprintf(c.cur, `<rect x="0" y="0" width="%s" height="%s" fill="%s"/>`, svgNum(c.w), svgNum(c.h), svgColor(bg))
}

func (c *svgCanvas) rect(x, y, w, h float64, color string) {
	if w <= 0 || h <= 0 {
		return
	}
	fmt.Fprintf(c.cur, `<rect x="%s" y="%s" width="%s" height="%s" fill="%s"/>`, svgNum(x), svgNum(y), svgNum(w), svgNum(h), svgColor(color))
}

func (c *svgCanvas) line(x1, y1, x2, y2, width float64, color string) {
	fmt.Fprintf(c.cur, `<line x1="%s" y1="%s" x2="%s" y2="%s" stroke="%s" stroke-width="%s"/>`, svgNum(x1), svgNum(y1), svgNum(x2), svgNum(y2), svgColor(color), svgNum(width))
}

func (c *svgCanvas) circle(cx, cy, r float64, color string) {
	fmt.Fprintf(c.cur, `<circle cx="%s" cy="%s" r="%s" fill="%s"/>`, svgNum(cx), svgNum(cy), svgNum(r), svgColor(color))
}

func weight(bold bool) string {
	if bold {
		return "700"
	}
	return "400"
}

func (c *svgCanvas) textLines(x, y, w, size float64, bold bool, color string, lines []string, lineH float64, al align) {
	anchor, tx := "start", x
	switch al {
	case right:
		anchor, tx = "end", x+w
	case center:
		anchor, tx = "middle", x+w/2
	}
	for i, l := range lines {
		if l == "" {
			continue
		}
		base := y + float64(i)*lineH + (lineH-size)/2 + size*0.8
		fmt.Fprintf(c.cur, `<text x="%s" y="%s" font-size="%s" font-weight="%s" fill="%s" text-anchor="%s">%s</text>`,
			svgNum(tx), svgNum(base), svgNum(size), weight(bold), svgColor(color), anchor, xmlEscape(l))
	}
}

func (c *svgCanvas) textUp(x, y, w, h, size float64, color, text string) {
	base := x + (w-size)/2 + size*0.8
	fmt.Fprintf(c.cur, `<text transform="translate(%s %s) rotate(-90)" font-size="%s" font-weight="700" fill="%s">%s</text>`,
		svgNum(base), svgNum(y+h), svgNum(size), svgColor(color), xmlEscape(text))
}

func (c *svgCanvas) image(l *Logo, x, y, w, h float64) {
	mime := "image/png"
	if l.MIME == "image/jpeg" {
		mime = "image/jpeg"
	}
	fmt.Fprintf(c.cur, `<image x="%s" y="%s" width="%s" height="%s" preserveAspectRatio="xMidYMid meet" href="data:%s;base64,%s"/>`,
		svgNum(x), svgNum(y), svgNum(w), svgNum(h), mime, base64.StdEncoding.EncodeToString(l.Data))
}

// document wraps page i as a standalone SVG file.
func (c *svgCanvas) document(i int, title, lang string) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, `<?xml version="1.0" encoding="UTF-8"?>`+"\n"+
		`<svg xmlns="http://www.w3.org/2000/svg" version="1.1" width="%s" height="%s" viewBox="0 0 %s %s" role="img" xml:lang="%s" font-family="%s">`,
		svgNum(c.w), svgNum(c.h), svgNum(c.w), svgNum(c.h), xmlEscape(lang), svgFonts)
	fmt.Fprintf(&b, `<title>%s</title>`, xmlEscape(title))
	b.WriteString(c.pages[i].String())
	b.WriteString("</svg>\n")
	return []byte(b.String())
}

// imageLayout prepares the layout of an image export: 16:9 pages without
// the title page, at most MaxImagePages.
func imageLayout(c canvas, rep *Report) *layout {
	lo := &layout{c: c, rep: rep, W: imageW, H: imageH, margin: imageMargin, skipTitle: true, limit: MaxImagePages}
	lo.logoW, lo.logoH = logoSize(rep.Logo)
	return lo
}

// pageTitle is the accessible title of a picture.
func pageTitle(rep *Report, p pageInfo) string {
	t := p.Title
	if p.Number > 0 {
		t = strconv.Itoa(p.Number) + ". " + t
	}
	return rep.Title + " – " + t
}

// renderSVGPages draws the report as SVG pictures.
func renderSVGPages(rep *Report) ([]imagePage, bool) {
	cv := &svgCanvas{w: imageW, h: imageH}
	lo := imageLayout(cv, rep)
	lo.render()
	if len(cv.pages) == 0 {
		// Nothing to show: one page with the "no responses" text.
		lo.slide(&ReportSlide{Title: rep.Title})
	}
	out := make([]imagePage, len(cv.pages))
	for i := range cv.pages {
		out[i] = imagePage{info: lo.pages[i], data: cv.document(i, pageTitle(rep, lo.pages[i]), rep.Lang)}
	}
	return out, lo.truncated
}
