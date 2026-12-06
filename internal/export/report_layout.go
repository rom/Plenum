package export

// Page layout shared by the PDF and PowerPoint reports. The layout works in
// points with the origin top-left; a canvas backend turns the drawing calls
// into PDF operators or DrawingML shapes. Text is measured with Helvetica
// metrics (Arial in PowerPoint is metric-compatible) and wrapped here, so
// both formats look the same.

import (
	"fmt"
	"math"
	"strconv"

	"github.com/rom/plenum/internal/pdf"
)

type align int

const (
	left align = iota
	right
	center
)

// canvas is a drawing backend.
type canvas interface {
	newPage(bg string)
	rect(x, y, w, h float64, color string)
	line(x1, y1, x2, y2, width float64, color string)
	circle(cx, cy, r float64, color string)
	// textLines draws pre-wrapped lines; y is the top of the first line.
	textLines(x, y, w, size float64, bold bool, color string, lines []string, lineH float64, al align)
	// textUp draws one bold line rotated 90° counter-clockwise (read bottom
	// to top) inside the box x, y, w, h (w is the line height, h the
	// text length).
	textUp(x, y, w, h, size float64, color, text string)
	image(l *Logo, x, y, w, h float64)
}

type layout struct {
	c      canvas
	rep    *Report
	W, H   float64
	margin float64
	page   int
	logoW  int
	logoH  int
	// skipTitle leaves out the title page (image exports, one picture per
	// slide).
	skipTitle bool
	// limit stops drawing after this many pages (0: no limit); truncated
	// is then set.
	limit     int
	truncated bool
	// pages describes every page drawn after the title page: the slide
	// number and title it belongs to (image exports name files by them).
	pages []pageInfo
}

// pageInfo names a page of a rendered report.
type pageInfo struct {
	Number int
	Title  string
}

// full reports whether the page limit is reached.
func (lo *layout) full() bool {
	if lo.limit > 0 && lo.page >= lo.limit {
		lo.truncated = true
		return true
	}
	return false
}

const headerH = 72.0

func font(bold bool) pdf.Font {
	if bold {
		return pdf.Bold
	}
	return pdf.Regular
}

func (lo *layout) text(x, y, w, size float64, bold bool, color, s string, al align) {
	lo.c.textLines(x, y, w, size, bold, color, []string{pdf.Fit(font(bold), size, s, w)}, size*1.25, al)
}

func (lo *layout) chartColor(i int) string {
	ch := lo.rep.Colors.Chart
	return ch[i%len(ch)]
}

// render draws the whole report.
func (lo *layout) render() {
	if !lo.skipTitle {
		lo.titlePage()
	}
	for _, rs := range lo.rep.sections() {
		if lo.full() {
			return
		}
		lo.slide(rs)
	}
}

func (lo *layout) titlePage() {
	r, col := lo.rep, lo.rep.Colors
	m := lo.margin
	lo.c.newPage(col.BG)
	lo.page++
	lo.c.rect(0, 0, lo.W, 10, col.Primary)
	lo.c.rect(0, lo.H-10, lo.W, 10, col.Accent)
	if r.Logo != nil && lo.logoW > 0 && lo.logoH > 0 {
		bw, bh := 180.0, 90.0
		s := math.Min(bw/float64(lo.logoW), bh/float64(lo.logoH))
		w, h := float64(lo.logoW)*s, float64(lo.logoH)*s
		lo.c.image(r.Logo, lo.W-m-w, m+10, w, h)
	}
	lines := pdf.Wrap(pdf.Bold, 36, r.Title, lo.W-2*m, 3)
	y := lo.H * 0.34
	lo.c.rect(m, y-18, 64, 6, col.Accent)
	lo.c.textLines(m, y, lo.W-2*m, 36, true, col.Text, lines, 44, left)
	y += 44*float64(len(lines)) + 18
	lo.text(m, y, lo.W-2*m, 18, false, col.Muted, r.subtitle()+" · "+r.Date, left)
	y += 30
	if !r.HideParticipants {
		lo.text(m, y, lo.W-2*m, 18, false, col.Muted, r.L.Participants+": "+strconv.Itoa(r.Participants), left)
	}
	lo.text(m, lo.H-m-6, lo.W-2*m, 10, false, col.Muted, r.L.Generated, left)
}

func (lo *layout) header(rs *ReportSlide) {
	col := lo.rep.Colors
	m := lo.margin
	lo.c.newPage(col.Surface)
	lo.page++
	lo.pages = append(lo.pages, pageInfo{Number: rs.Number, Title: rs.Title})
	lo.c.rect(0, 0, lo.W, headerH, col.Primary)
	title := rs.Title
	if rs.Number > 0 {
		title = strconv.Itoa(rs.Number) + ". " + title
	}
	tw := lo.W - 2*m - 150
	lines := pdf.Wrap(pdf.Bold, 20, title, tw, 2)
	lh := 24.0
	top := (headerH - lh*float64(len(lines))) / 2
	lo.c.textLines(m, top, tw, 20, true, col.OnPrimary, lines, lh, left)
	if rs.ShowCount {
		lo.text(lo.W-m-140, headerH/2-8, 140, 13, false, col.OnPrimary, lo.rep.L.Responses+": "+strconv.Itoa(rs.Respondents), right)
	}
	lo.text(m, lo.H-m+12, lo.W/2, 8, false, col.Muted, lo.rep.Title, left)
	lo.text(lo.W/2, lo.H-m+12, lo.W/2-m, 8, false, col.Muted, strconv.Itoa(lo.page), right)
}

func (lo *layout) slide(rs *ReportSlide) {
	lo.header(rs)
	m := lo.margin
	top, bottom := headerH+22, lo.H-m-4
	x, w := m, lo.W-2*m
	y := top
	if len(rs.Blocks) == 0 {
		lo.text(x, y, w, 14, false, lo.rep.Colors.Muted, lo.rep.L.None, left)
		return
	}
	fill := len(rs.Blocks) == 1
	for i := range rs.Blocks {
		b := &rs.Blocks[i]
		for {
			nat := lo.measure(b, w)
			if nat > bottom-y && y > top {
				if lo.full() {
					return
				}
				lo.header(rs)
				y = top
			}
			// A table taller than a page continues on the next pages,
			// with its header row repeated.
			if b.Kind == KindTable && nat > bottom-y {
				if n := lo.rowsFit(b, w, bottom-y); n > 0 && n < len(b.Rows) {
					part := *b
					part.Rows, part.More = b.Rows[:n], 0
					lo.block(&part, x, y, w, bottom-y, false)
					rest := *b
					rest.Rows, rest.Title = b.Rows[n:], ""
					b = &rest
					if lo.full() {
						return
					}
					lo.header(rs)
					y = top
					continue
				}
			}
			h := math.Min(nat, bottom-y)
			if fill {
				h = bottom - y
			}
			lo.block(b, x, y, w, h, fill)
			y += h + 14
			break
		}
	}
}

// rowsFit counts the rows of a table block that fit in height h (title
// and header row included).
func (lo *layout) rowsFit(b *Block, w, h float64) int {
	if b.Title != "" {
		h -= titleH
	}
	h -= 22
	ws := lo.tableCols(b, w)
	n := 0
	for _, r := range b.Rows {
		_, l := lo.rowLines(b, r, ws)
		h -= float64(l)*13 + 8
		if h < 0 {
			break
		}
		n++
	}
	return n
}

const (
	titleH    = 22.0
	barRow    = 22.0
	listSize  = 11.0
	listLineH = 14.5
)

func (lo *layout) measure(b *Block, w float64) float64 {
	h := 0.0
	if b.Title != "" {
		h += titleH
	}
	switch b.Kind {
	case KindBars:
		h += barRow * float64(len(b.Bars))
	case KindColumns:
		h += 200
	case KindWords:
		h += 220
	case KindPlot:
		h += 300
	case KindStats:
		h += 22 * float64(len(b.Rows))
	case KindBoxes:
		h += barRow*float64(len(b.Boxes)) + 22
	case KindList:
		for _, it := range b.Items {
			h += listLineH*float64(len(pdf.Wrap(pdf.Regular, listSize, it, w-16, 6))) + 5
		}
	case KindTable:
		h += lo.tableHeight(b, w)
	}
	if b.More > 0 {
		h += 18
	}
	return h
}

func (lo *layout) more(b *Block, x, y, w float64, n int) {
	if n > 0 {
		lo.text(x, y, w, 10, false, lo.rep.Colors.Muted, "+ "+fmt.Sprintf(lo.rep.L.More, n), left)
	}
}

func (lo *layout) block(b *Block, x, y, w, h float64, fill bool) {
	col := lo.rep.Colors
	if b.Title != "" {
		lo.text(x, y, w, 13, true, col.Text, b.Title, left)
		y += titleH
		h -= titleH
	}
	moreH := 0.0
	if b.More > 0 {
		moreH = 18
	}
	switch b.Kind {
	case KindBars:
		lo.bars(b, x, y, w, h-moreH, fill)
	case KindColumns:
		lo.columns(b, x, y, w, h-moreH)
	case KindWords:
		lo.words(b, x, y, w, h-moreH)
	case KindPlot:
		lo.plot(b, x, y, w, h-moreH)
	case KindBoxes:
		lo.boxes(b, x, y, w, h-moreH)
	case KindStats:
		for i, r := range b.Rows {
			if float64(i+1)*22 > h {
				break
			}
			lo.text(x, y+float64(i)*22, w*0.45, 12, false, col.Muted, r[0], left)
			lo.text(x+w*0.45, y+float64(i)*22, w*0.55, 13, true, col.Text, r[1], left)
		}
	case KindList:
		lo.list(b, x, y, w, h-moreH)
	case KindTable:
		lo.table(b, x, y, w, h-moreH)
	}
}

func (lo *layout) bars(b *Block, x, y, w, h float64, fill bool) {
	col := lo.rep.Colors
	n := len(b.Bars)
	if n == 0 {
		return
	}
	row := barRow
	if fill {
		row = math.Max(14, math.Min(40, h/float64(n)))
	}
	shown := min(n, int(h/row))
	size := math.Min(13, row*0.5)
	labelW := w * 0.34
	valueW := 96.0
	bx := x + labelW + 10
	bw := w - labelW - 10 - valueW - 8
	maxV := b.Max
	if maxV <= 0 {
		maxV = 1
	}
	for i := 0; i < shown; i++ {
		br := b.Bars[i]
		ry := y + float64(i)*row
		bh := row * 0.62
		cy := ry + (row-bh)/2
		color := lo.chartColor(i)
		if br.Highlight {
			color = col.Success
		}
		lo.text(x, ry+(row-size*1.25)/2, labelW, size, br.Highlight, col.Text, br.Label, left)
		lo.c.rect(bx, cy, bw, bh, col.Border)
		lo.c.rect(bx, cy, bw*math.Max(0, math.Min(1, br.Value/maxV)), bh, color)
		lo.text(bx+bw+8, ry+(row-size*1.25)/2, valueW, size, true, col.Text, br.Display, left)
	}
	lo.more(b, x, y+float64(shown)*row+2, w, b.More+n-shown)
}

func (lo *layout) columns(b *Block, x, y, w, h float64) {
	col := lo.rep.Colors
	n := len(b.Bars)
	if n == 0 || h < 40 {
		return
	}
	maxV := b.Max
	if maxV <= 0 {
		maxV = 1
	}
	cw := w / float64(n)
	base := y + h - 22
	plotH := h - 22 - 18
	size := math.Min(10, cw*0.3)
	for i, br := range b.Bars {
		bh := plotH * math.Max(0, math.Min(1, br.Value/maxV))
		cx := x + float64(i)*cw
		color := lo.chartColor(0)
		if br.Highlight {
			color = col.Success
		}
		lo.c.rect(cx+cw*0.12, base-bh, cw*0.76, bh, color)
		lo.text(cx, base-bh-15, cw, size+1, true, col.Text, br.Display, center)
		lo.text(cx, base+5, cw, size, false, col.Muted, br.Label, center)
	}
	lo.c.line(x, base, x+w, base, 1, col.Border)
}

func (lo *layout) words(b *Block, x, y, w, h float64) {
	if len(b.Words) == 0 {
		return
	}
	const moreLine = 16.0
	measure := func(t string, s float64) float64 { return pdf.TextWidth(pdf.Bold, s, t) }
	placed, dropped := layoutCloud(b.Words, w, h-moreLine, b.Layout, b.Seed, measure)
	for _, p := range placed {
		color := lo.chartColor(p.Color)
		if p.Vertical {
			lo.c.textUp(x+p.X-p.W/2, y+p.Y-p.H/2, p.W, p.H, p.Size, color, p.Text)
			continue
		}
		lh := p.Size * 1.15
		lo.c.textLines(x+p.X-p.W/2, y+p.Y-lh/2, p.W+2, p.Size, true, color, []string{p.Text}, lh, left)
	}
	lo.more(b, x, y+h-moreLine+2, w, b.More+len(dropped))
}

func (lo *layout) list(b *Block, x, y, w, h float64) {
	col := lo.rep.Colors
	cy := y
	drawn := 0
	for _, it := range b.Items {
		lines := pdf.Wrap(pdf.Regular, listSize, it, w-16, 6)
		ih := listLineH * float64(len(lines))
		if cy+ih > y+h {
			break
		}
		lo.c.circle(x+4, cy+listLineH/2-1, 2.2, col.Primary)
		lo.c.textLines(x+14, cy, w-14, listSize, false, col.Text, lines, listLineH, left)
		cy += ih + 5
		drawn++
	}
	lo.more(b, x, cy, w, b.More+len(b.Items)-drawn)
}

func (lo *layout) plot(b *Block, x, y, w, h float64) {
	col := lo.rep.Colors
	size := math.Min(h-24, math.Min(w*0.6, 420))
	if size < 40 {
		return
	}
	px := x + (w-size)/2
	py := y + 14
	lo.c.rect(px, py, size, size, col.BG)
	for _, l := range [][4]float64{{px, py, px + size, py}, {px, py + size, px + size, py + size}, {px, py, px, py + size}, {px + size, py, px + size, py + size}} {
		lo.c.line(l[0], l[1], l[2], l[3], 1, col.Border)
	}
	if b.XLabel != "" || b.YLabel != "" || len(b.Quadrants) > 0 {
		lo.c.line(px+size/2, py, px+size/2, py+size, 0.75, col.Border)
		lo.c.line(px, py+size/2, px+size, py+size/2, 0.75, col.Border)
	}
	if b.YLabel != "" {
		lo.text(px, y, size, 10, true, col.Muted, b.YLabel, left)
	}
	if b.XLabel != "" {
		lo.text(px, py+size+4, size, 10, true, col.Muted, b.XLabel, right)
	}
	if len(b.Quadrants) == 4 {
		q := size / 2
		for i, s := range b.Quadrants {
			qx := px + float64(i%2)*q + 6
			qy := py + float64(i/2)*q + 6
			if i/2 == 1 {
				qy = py + size - 18
			}
			al := left
			if i%2 == 1 {
				qx, al = px+q, right
			}
			lo.text(qx, qy, q-12, 9, false, col.Muted, s, al)
		}
	}
	for i, p := range b.Points {
		cx := px + math.Max(0, math.Min(1, p.X))*size
		cy := py + (1-math.Max(0, math.Min(1, p.Y)))*size
		if p.Label == "" {
			lo.c.circle(cx, cy, 3, col.Primary)
			continue
		}
		color := lo.chartColor(i)
		lo.c.circle(cx, cy, 6, color)
		lx, al := cx+9, left
		if cx > px+size*0.7 {
			lx, al = cx-9-120, right
		}
		lo.text(lx, cy-6, 120, 10, true, col.Text, p.Label, al)
	}
	if b.More > 0 {
		lo.more(b, x, py+size+18, w, b.More)
	}
}

func (lo *layout) tableCols(b *Block, w float64) []float64 {
	n := len(b.Head)
	ws := make([]float64, n)
	if n == 0 {
		return ws
	}
	if n == 2 {
		ws[0], ws[1] = w-90, 90
		return ws
	}
	ws[0] = w * 0.34
	for i := 1; i < n; i++ {
		ws[i] = (w - ws[0]) / float64(n-1)
	}
	return ws
}

func (lo *layout) rowLines(b *Block, row []string, ws []float64) ([][]string, int) {
	cells := make([][]string, len(ws))
	maxL := 1
	for i := range ws {
		v := ""
		if i < len(row) {
			v = row[i]
		}
		cells[i] = pdf.Wrap(pdf.Regular, 10, v, ws[i]-10, 4)
		maxL = max(maxL, len(cells[i]))
	}
	return cells, maxL
}

func (lo *layout) tableHeight(b *Block, w float64) float64 {
	ws := lo.tableCols(b, w)
	h := 22.0
	for _, r := range b.Rows {
		_, n := lo.rowLines(b, r, ws)
		h += float64(n)*13 + 8
	}
	return h
}

func (lo *layout) table(b *Block, x, y, w, h float64) {
	col := lo.rep.Colors
	ws := lo.tableCols(b, w)
	lo.c.rect(x, y, w, 22, col.Border)
	cx := x
	for i, hd := range b.Head {
		al := left
		if i > 0 {
			al = right
		}
		lo.text(cx+5, y+5, ws[i]-10, 10, true, col.Text, hd, al)
		cx += ws[i]
	}
	cy := y + 22
	drawn := 0
	for _, r := range b.Rows {
		cells, n := lo.rowLines(b, r, ws)
		rh := float64(n)*13 + 8
		if cy+rh > y+h {
			break
		}
		cx := x
		for i, c := range cells {
			al := left
			if i > 0 {
				al = right
			}
			lo.c.textLines(cx+5, cy+4, ws[i]-10, 10, false, col.Text, c, 13, al)
			cx += ws[i]
		}
		cy += rh
		lo.c.line(x, cy, x+w, cy, 0.5, col.Border)
		drawn++
	}
	lo.more(b, x, cy+3, w, b.More+len(b.Rows)-drawn)
}
