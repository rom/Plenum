package export

// Raster pictures of a report (JPEG pages, and PNG charts embedded in DOCX
// and RTF documents), drawn by the shared layout.
//
// Shapes are filled with an anti-aliasing scanline rasteriser
// (golang.org/x/image/vector), text is drawn with the Go fonts (a
// humanist sans serif with Latin, Greek and Cyrillic, so Nordic letters
// render), scaled down when a line is wider than the Helvetica width the
// layout measured.

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"strconv"
	"sync"

	xdraw "golang.org/x/image/draw"
	xfont "golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

var (
	fontsOnce sync.Once
	fontReg   *opentype.Font
	fontBold  *opentype.Font
)

func loadFonts() {
	fontsOnce.Do(func() {
		fontReg, _ = opentype.Parse(goregular.TTF)
		fontBold, _ = opentype.Parse(gobold.TTF)
	})
}

// Maximum size of a decoded logo (pixels), against decompression bombs.
const maxLogoPixels = 25_000_000

type faceKey struct {
	bold bool
	px   int // size in quarter pixels
}

type rasterCanvas struct {
	w, h  float64 // page size in points
	scale float64
	img   *image.RGBA
	ras   vector.Rasterizer
	faces map[faceKey]xfont.Face
	logo  image.Image
	// done receives every finished page.
	done func(*image.RGBA) error
	err  error
}

func newRasterCanvas(w, h, scale float64, done func(*image.RGBA) error) *rasterCanvas {
	loadFonts()
	return &rasterCanvas{w: w, h: h, scale: scale, faces: map[faceKey]xfont.Face{}, done: done}
}

func hexColor(s string) color.RGBA {
	if !isHex(s) {
		return color.RGBA{A: 255}
	}
	v, _ := strconv.ParseUint(s[1:], 16, 32)
	return color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
}

// finish hands the current page to done.
func (c *rasterCanvas) finish() {
	if c.img != nil && c.err == nil && c.done != nil {
		c.err = c.done(c.img)
	}
	c.img = nil
}

func (c *rasterCanvas) newPage(bg string) {
	c.finish()
	c.img = image.NewRGBA(image.Rect(0, 0, int(math.Ceil(c.w*c.scale)), int(math.Ceil(c.h*c.scale))))
	draw.Draw(c.img, c.img.Bounds(), image.NewUniform(hexColor(bg)), image.Point{}, draw.Src)
}

// fill rasterises a closed polygon (points in page coordinates).
func (c *rasterCanvas) fill(pts [][2]float64, col string) {
	if len(pts) < 3 {
		return
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i := range pts {
		pts[i][0] *= c.scale
		pts[i][1] *= c.scale
		minX, maxX = math.Min(minX, pts[i][0]), math.Max(maxX, pts[i][0])
		minY, maxY = math.Min(minY, pts[i][1]), math.Max(maxY, pts[i][1])
	}
	r := image.Rect(int(math.Floor(minX)), int(math.Floor(minY)), int(math.Ceil(maxX)), int(math.Ceil(maxY))).Intersect(c.img.Bounds())
	if r.Empty() {
		return
	}
	c.ras.Reset(r.Dx(), r.Dy())
	ox, oy := float32(r.Min.X), float32(r.Min.Y)
	c.ras.MoveTo(float32(pts[0][0])-ox, float32(pts[0][1])-oy)
	for _, p := range pts[1:] {
		c.ras.LineTo(float32(p[0])-ox, float32(p[1])-oy)
	}
	c.ras.ClosePath()
	c.ras.Draw(c.img, r, image.NewUniform(hexColor(col)), image.Point{})
}

func (c *rasterCanvas) rect(x, y, w, h float64, col string) {
	if w <= 0 || h <= 0 {
		return
	}
	c.fill([][2]float64{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}, col)
}

func (c *rasterCanvas) line(x1, y1, x2, y2, width float64, col string) {
	width = math.Max(width, 1/c.scale)
	dx, dy := x2-x1, y2-y1
	l := math.Hypot(dx, dy)
	if l == 0 {
		return
	}
	nx, ny := -dy/l*width/2, dx/l*width/2
	c.fill([][2]float64{{x1 + nx, y1 + ny}, {x2 + nx, y2 + ny}, {x2 - nx, y2 - ny}, {x1 - nx, y1 - ny}}, col)
}

func (c *rasterCanvas) circle(cx, cy, r float64, col string) {
	const n = 36
	pts := make([][2]float64, n)
	for i := range pts {
		a := 2 * math.Pi * float64(i) / n
		pts[i] = [2]float64{cx + r*math.Cos(a), cy + r*math.Sin(a)}
	}
	c.fill(pts, col)
}

// face returns a font face of a size in pixels.
func (c *rasterCanvas) face(bold bool, px float64) xfont.Face {
	k := faceKey{bold, max(4, int(math.Round(px*4)))}
	if f, ok := c.faces[k]; ok {
		return f
	}
	src := fontReg
	if bold {
		src = fontBold
	}
	f, err := opentype.NewFace(src, &opentype.FaceOptions{Size: float64(k.px) / 4, DPI: 72, Hinting: xfont.HintingNone})
	if err != nil {
		return nil
	}
	c.faces[k] = f
	return f
}

// fitFace returns the face for a line of text and its width in pixels:
// the line is drawn smaller when the Go font is wider than the space.
func (c *rasterCanvas) fitFace(bold bool, size float64, s string, maxPx float64) (xfont.Face, float64) {
	px := size * c.scale
	f := c.face(bold, px)
	if f == nil {
		return nil, 0
	}
	w := float64(xfont.MeasureString(f, s)) / 64
	if maxPx > 0 && w > maxPx {
		f = c.face(bold, px*maxPx/w)
		if f == nil {
			return nil, 0
		}
		w = float64(xfont.MeasureString(f, s)) / 64
	}
	return f, w
}

func (c *rasterCanvas) textLines(x, y, w, size float64, bold bool, col string, lines []string, lineH float64, al align) {
	src := image.NewUniform(hexColor(col))
	for i, l := range lines {
		if l == "" {
			continue
		}
		f, tw := c.fitFace(bold, size, l, (w+2)*c.scale)
		if f == nil {
			continue
		}
		lx := x * c.scale
		switch al {
		case right:
			lx = (x+w)*c.scale - tw
		case center:
			lx = (x+w/2)*c.scale - tw/2
		}
		base := (y + float64(i)*lineH + (lineH-size)/2 + size*0.8) * c.scale
		d := xfont.Drawer{Dst: c.img, Src: src, Face: f, Dot: fixed.Point26_6{X: fixed.Int26_6(lx * 64), Y: fixed.Int26_6(base * 64)}}
		d.DrawString(l)
	}
}

// textUp draws the text horizontally into a mask, then copies it rotated
// 90° counter-clockwise.
func (c *rasterCanvas) textUp(x, y, w, h, size float64, col, text string) {
	f, tw := c.fitFace(true, size, text, (h+2)*c.scale)
	if f == nil || tw <= 0 {
		return
	}
	mw, mh := int(math.Ceil(tw))+1, int(math.Ceil(w*c.scale))+1
	mask := image.NewAlpha(image.Rect(0, 0, mw, mh))
	base := ((w-size)/2 + size*0.8) * c.scale
	d := xfont.Drawer{Dst: mask, Src: image.Opaque, Face: f, Dot: fixed.Point26_6{Y: fixed.Int26_6(base * 64)}}
	d.DrawString(text)
	rot := image.NewAlpha(image.Rect(0, 0, mh, mw))
	for v := 0; v < mh; v++ {
		for u := 0; u < mw; u++ {
			rot.Pix[(mw-1-u)*rot.Stride+v] = mask.Pix[v*mask.Stride+u]
		}
	}
	ox, oy := int(math.Round(x*c.scale)), int(math.Round((y+h)*c.scale))-mw
	draw.DrawMask(c.img, image.Rect(ox, oy, ox+mh, oy+mw), image.NewUniform(hexColor(col)), image.Point{}, rot, image.Point{}, draw.Over)
}

func (c *rasterCanvas) image(l *Logo, x, y, w, h float64) {
	if c.logo == nil {
		w, h, ok := imageSize(l.Data)
		if !ok || w*h > maxLogoPixels {
			return
		}
		img, _, err := image.Decode(bytes.NewReader(l.Data))
		if err != nil {
			return
		}
		c.logo = img
	}
	r := image.Rect(int(x*c.scale), int(y*c.scale), int((x+w)*c.scale), int((y+h)*c.scale))
	xdraw.ApproxBiLinear.Scale(c.img, r, c.logo, c.logo.Bounds(), xdraw.Over, nil)
}

// imageSize reads the pixel size of a PNG or JPEG without decoding it.
func imageSize(data []byte) (int, int, bool) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, false
	}
	return cfg.Width, cfg.Height, true
}

// renderJPGPages draws the report as JPEG pictures.
func renderJPGPages(rep *Report) ([]imagePage, bool, error) {
	var out []imagePage
	cv := newRasterCanvas(imageW, imageH, imageScale, func(img *image.RGBA) error {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err != nil {
			return err
		}
		out = append(out, imagePage{data: buf.Bytes()})
		return nil
	})
	lo := imageLayout(cv, rep)
	lo.render()
	if len(lo.pages) == 0 {
		lo.slide(&ReportSlide{Title: rep.Title})
	}
	cv.finish()
	if cv.err != nil {
		return nil, false, cv.err
	}
	for i := range out {
		out[i].info = lo.pages[i]
	}
	return out, lo.truncated, nil
}

// blockPNG draws one block (a chart) as a PNG of width w points on the
// report's surface colour, for documents that embed charts as pictures.
// It returns the PNG and the block's size in points.
func blockPNG(rep *Report, b *Block, w float64) ([]byte, float64, float64, error) {
	plain := *b
	plain.Title = ""
	tmp := &layout{rep: rep, W: w}
	h := math.Ceil(tmp.measure(&plain, w)) + 4
	if b.Kind == KindPlot {
		h = math.Min(h, w*0.75)
	}
	var data []byte
	cv := newRasterCanvas(w, h, imageScale, func(img *image.RGBA) error {
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return err
		}
		data = buf.Bytes()
		return nil
	})
	lo := &layout{c: cv, rep: rep, W: w, H: h}
	cv.newPage(rep.Colors.Surface)
	lo.block(&plain, 0, 2, w, h-4, false)
	cv.finish()
	return data, w, h, cv.err
}
