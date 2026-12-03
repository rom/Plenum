package export

import (
	"io"

	"github.com/rom/plenum/internal/pdf"
)

type pdfCanvas struct {
	d      *pdf.Doc
	p      *pdf.Page
	images map[*Logo]*pdf.Image
}

func (c *pdfCanvas) newPage(bg string) {
	c.p = c.d.AddPage()
	c.p.FillRect(0, 0, c.d.W, c.d.H, pdf.Hex(bg))
}

func (c *pdfCanvas) rect(x, y, w, h float64, color string) { c.p.FillRect(x, y, w, h, pdf.Hex(color)) }

func (c *pdfCanvas) line(x1, y1, x2, y2, width float64, color string) {
	c.p.Line(x1, y1, x2, y2, width, pdf.Hex(color))
}

func (c *pdfCanvas) circle(cx, cy, r float64, color string) { c.p.Circle(cx, cy, r, pdf.Hex(color)) }

func (c *pdfCanvas) textLines(x, y, w, size float64, bold bool, color string, lines []string, lineH float64, al align) {
	f := font(bold)
	for i, l := range lines {
		lx := x
		switch al {
		case right:
			lx = x + w - pdf.TextWidth(f, size, l)
		case center:
			lx = x + (w-pdf.TextWidth(f, size, l))/2
		}
		// Baseline: Helvetica's ascender is about 0.72 em; centre the
		// glyphs in the line box.
		base := y + float64(i)*lineH + (lineH-size)/2 + size*0.8
		c.p.Text(lx, base, f, size, pdf.Hex(color), l)
	}
}

func (c *pdfCanvas) textUp(x, y, w, h, size float64, color, text string) {
	// The glyphs extend left of the baseline; centre them in the box like
	// textLines does vertically.
	base := x + (w-size)/2 + size*0.8
	c.p.TextUp(base, y+h, pdf.Bold, size, pdf.Hex(color), text)
}

func (c *pdfCanvas) image(l *Logo, x, y, w, h float64) {
	img, ok := c.images[l]
	if !ok {
		img, _ = c.d.AddImage(l.Data)
		c.images[l] = img
	}
	c.p.DrawImage(img, x, y, w, h)
}

// WritePDF renders the report as an A4 landscape PDF.
func WritePDF(w io.Writer, rep *Report) error {
	d := pdf.New(pdf.A4LandscapeW, pdf.A4LandscapeH)
	d.Title = rep.Title + " – " + rep.subtitle()
	d.Author = "Plenum"
	d.Lang = rep.Lang
	d.Created = rep.Created
	lo := &layout{c: &pdfCanvas{d: d, images: map[*Logo]*pdf.Image{}}, rep: rep, W: d.W, H: d.H, margin: 36}
	lo.logoW, lo.logoH = logoSize(rep.Logo)
	lo.render()
	_, err := d.WriteTo(w)
	return err
}

// logoSize returns the pixel size of a usable logo, or zeros.
func logoSize(l *Logo) (int, int) {
	if l == nil || len(l.Data) > MaxLogoBytes {
		return 0, 0
	}
	if l.MIME != "image/png" && l.MIME != "image/jpeg" {
		return 0, 0
	}
	w, h, ok := pdf.ImageSize(l.Data)
	if !ok {
		return 0, 0
	}
	return w, h
}
