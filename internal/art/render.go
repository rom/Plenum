package art

// Rendering: a self-contained SVG document with the theme's colours filled
// in (for exports that take SVG), and a PNG drawn by a small rasteriser
// for the exports that need pixels (PDF, PPTX, DOCX, JPG). The rasteriser
// understands exactly the SVG subset the library is written in (checked
// by the tests): path, circle, ellipse, rect, line, polyline, polygon and
// g, with fill, stroke, stroke-width and opacity; strokes are drawn with
// round caps and joins, as the artwork specifies.

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/image/vector"
)

// Palette holds the theme colours a picture is drawn in (#RRGGBB).
type Palette struct {
	Primary, Accent, Text, Muted, Surface string
	// Chart3 and Chart4 are the third and fourth chart colours of the
	// theme (illustrations use them as extra colours).
	Chart3, Chart4 string
}

// vars maps the illustrations' themed custom properties to the palette:
// --art-1 to --art-4 (primary, accent, third and fourth chart colour),
// --art-muted and --art-soft (a light tint of the primary on the surface).
// Other properties (skin, leaf, sun, the fixed dark --art-dark, …) keep
// their fallback colours, so faces and outlines stay readable on light
// shapes in dark themes too.
func (p Palette) vars() map[string]string {
	m := map[string]string{}
	set := func(k, v string) {
		if isHex(v) {
			m[k] = strings.ToLower(v)
		}
	}
	set("art-1", p.Primary)
	set("art-2", p.Accent)
	set("art-3", p.Chart3)
	set("art-4", p.Chart4)
	set("art-muted", p.Muted)
	if isHex(p.Primary) && isHex(p.Surface) {
		m["art-soft"] = mix(p.Primary, p.Surface, 0.2)
	}
	return m
}

// Color returns the colour of an icon reference in the palette.
func (p Palette) Color(token string) string {
	c := map[string]string{"primary": p.Primary, "accent": p.Accent, "text": p.Text, "muted": p.Muted}[token]
	if hexRe.MatchString(token) {
		c = "#" + token
	}
	if !isHex(c) {
		c = "#3b5bdb"
	}
	return strings.ToLower(c)
}

var varRe = regexp.MustCompile(`var\(--([a-z0-9-]+),\s*(#[0-9a-fA-F]{6})\)`)

// resolve replaces var(--art-x,#fallback) with the palette's colour.
func resolve(svg string, vars map[string]string) string {
	return varRe.ReplaceAllStringFunc(svg, func(m string) string {
		sub := varRe.FindStringSubmatch(m)
		if v, ok := vars[sub[1]]; ok {
			return v
		}
		return strings.ToLower(sub[2])
	})
}

// IconSVG returns the SVG document of an icon path in a colour.
func IconSVG(path, col string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="` + col +
		`" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="` + path + `"/></svg>`
}

// ErrUnknown is returned for references to items that do not exist.
var ErrUnknown = errors.New("art: unknown library item")

// ErrNoRaster is returned for pictures the rasteriser cannot draw: emoji,
// which need the viewer's emoji font, and background pictures, which are
// photographs (see Background), not vector art.
var ErrNoRaster = errors.New("art: emoji and background pictures are not vector art")

// SVG returns the picture of a reference as a standalone SVG document
// with the palette's colours filled in. An animation is its still picture
// (what exports and reduced motion show); an emoji is a text element that
// needs an emoji font.
func SVG(r Ref, p Palette) ([]byte, error) {
	it := r.Item()
	if it == nil {
		return nil, ErrUnknown
	}
	switch it.Kind {
	case KindBg:
		return nil, ErrNoRaster
	case KindIcon:
		return []byte(IconSVG(it.Path, p.Color(r.Color))), nil
	case KindAnim:
		if it.Base != "" {
			base, ok := ParseRef(it.Base)
			if !ok {
				return nil, ErrUnknown
			}
			base.Size = r.Size
			return SVG(base, p)
		}
	case KindEmoji:
		return []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 120"><text x="60" y="60" font-size="90" text-anchor="middle" dominant-baseline="central">` +
			html.EscapeString(it.Char) + `</text></svg>`), nil
	}
	return []byte(resolve(it.SVG, p.vars())), nil
}

// MaxPixels bounds the side of a rendered picture.
const MaxPixels = 2048

// PNG renders a reference as a transparent square PNG of px pixels.
func PNG(r Ref, p Palette, px int) ([]byte, error) {
	img, err := Render(r, p, px)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Render draws a reference into a transparent square image of px pixels.
func Render(r Ref, p Palette, px int) (*image.RGBA, error) {
	if px < 1 || px > MaxPixels {
		return nil, fmt.Errorf("art: size %d out of range", px)
	}
	if r.Kind == KindEmoji || r.Kind == KindBg {
		return nil, ErrNoRaster
	}
	doc, err := SVG(r, p)
	if err != nil {
		return nil, err
	}
	return rasterize(doc, px)
}

// ---------- rasteriser ----------

type paint struct {
	fill, stroke     color.NRGBA
	hasFill, hasStrk bool
	width, opacity   float64
}

type rasterizer struct {
	img   *image.RGBA
	scale float64
	ras   vector.Rasterizer
}

// rasterize draws an SVG document of the library subset.
func rasterize(doc []byte, px int) (*image.RGBA, error) {
	dec := xml.NewDecoder(bytes.NewReader(doc))
	rz := &rasterizer{img: image.NewRGBA(image.Rect(0, 0, px, px))}
	var stack []paint
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("art: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			cur := paint{hasFill: true, fill: color.NRGBA{A: 255}, width: 1, opacity: 1}
			if len(stack) > 0 {
				cur = stack[len(stack)-1]
			}
			attrs := map[string]string{}
			for _, a := range t.Attr {
				attrs[a.Name.Local] = a.Value
			}
			if err := cur.apply(attrs); err != nil {
				return nil, err
			}
			stack = append(stack, cur)
			if t.Name.Local == "svg" {
				vb := numbers(attrs["viewBox"])
				if len(vb) != 4 || vb[2] <= 0 || vb[2] != vb[3] {
					return nil, errors.New("art: the view box must be square")
				}
				rz.scale = float64(px) / vb[2]
				continue
			}
			if rz.scale == 0 {
				return nil, errors.New("art: not an svg document")
			}
			subs, closed, err := shape(t.Name.Local, attrs)
			if err != nil {
				return nil, err
			}
			rz.draw(subs, closed, cur)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if rz.scale == 0 {
		return nil, errors.New("art: not an svg document")
	}
	return rz.img, nil
}

func (p *paint) apply(a map[string]string) error {
	if v, ok := a["fill"]; ok {
		c, has, err := parseColor(v)
		if err != nil {
			return err
		}
		p.fill, p.hasFill = c, has
	}
	if v, ok := a["stroke"]; ok {
		c, has, err := parseColor(v)
		if err != nil {
			return err
		}
		p.stroke, p.hasStrk = c, has
	}
	if v, ok := a["stroke-width"]; ok {
		w, err := strconv.ParseFloat(v, 64)
		if err != nil || w < 0 {
			return fmt.Errorf("art: bad stroke-width %q", v)
		}
		p.width = w
	}
	if v, ok := a["opacity"]; ok {
		o, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return fmt.Errorf("art: bad opacity %q", v)
		}
		p.opacity *= math.Max(0, math.Min(1, o))
	}
	return nil
}

func parseColor(v string) (color.NRGBA, bool, error) {
	if v == "none" {
		return color.NRGBA{}, false, nil
	}
	if !isHex(v) {
		return color.NRGBA{}, false, fmt.Errorf("art: unsupported colour %q", v)
	}
	n, _ := strconv.ParseUint(v[1:], 16, 32)
	return color.NRGBA{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 255}, true, nil
}

func (rz *rasterizer) draw(subs [][]pt, closed []bool, p paint) {
	b := rz.img.Bounds()
	if p.hasFill {
		rz.ras.Reset(b.Dx(), b.Dy())
		n := 0
		for _, s := range subs {
			if len(s) < 3 {
				continue
			}
			rz.ras.MoveTo(rz.xy(s[0]))
			for _, q := range s[1:] {
				rz.ras.LineTo(rz.xy(q))
			}
			rz.ras.ClosePath()
			n++
		}
		if n > 0 {
			rz.ras.Draw(rz.img, b, image.NewUniform(withAlpha(p.fill, p.opacity)), image.Point{})
		}
	}
	if p.hasStrk && p.width > 0 {
		// Round caps and joins: the union of a rectangle per segment and
		// a disc per point, all with the same winding so they add up.
		rz.ras.Reset(b.Dx(), b.Dy())
		r := p.width / 2
		for i, s := range subs {
			if len(s) == 0 {
				continue
			}
			pts := s
			if closed[i] && len(s) > 1 {
				pts = append(append([]pt(nil), s...), s[0])
			}
			for j, q := range pts {
				rz.disc(q, r)
				if j > 0 {
					rz.segment(pts[j-1], q, r)
				}
			}
		}
		rz.ras.Draw(rz.img, b, image.NewUniform(withAlpha(p.stroke, p.opacity)), image.Point{})
	}
}

func withAlpha(c color.NRGBA, o float64) color.NRGBA {
	c.A = uint8(math.Round(float64(c.A) * o))
	return c
}

func (rz *rasterizer) xy(q pt) (float32, float32) {
	return float32(q.x * rz.scale), float32(q.y * rz.scale)
}

func (rz *rasterizer) segment(a, b pt, r float64) {
	dx, dy := b.x-a.x, b.y-a.y
	l := math.Hypot(dx, dy)
	if l == 0 {
		return
	}
	nx, ny := -dy/l*r, dx/l*r
	rz.ras.MoveTo(rz.xy(pt{a.x + nx, a.y + ny}))
	rz.ras.LineTo(rz.xy(pt{b.x + nx, b.y + ny}))
	rz.ras.LineTo(rz.xy(pt{b.x - nx, b.y - ny}))
	rz.ras.LineTo(rz.xy(pt{a.x - nx, a.y - ny}))
	rz.ras.ClosePath()
}

// disc is traced clockwise on screen to match the segments' winding.
func (rz *rasterizer) disc(c pt, r float64) {
	const n = 24
	for i := 0; i < n; i++ {
		a := -2 * math.Pi * float64(i) / n
		q := pt{c.x + r*math.Cos(a), c.y + r*math.Sin(a)}
		if i == 0 {
			rz.ras.MoveTo(rz.xy(q))
		} else {
			rz.ras.LineTo(rz.xy(q))
		}
	}
	rz.ras.ClosePath()
}

// ---------- shapes ----------

type pt struct{ x, y float64 }

// shape turns an element into flattened subpaths.
func shape(name string, a map[string]string) ([][]pt, []bool, error) {
	f := func(k string) float64 {
		v, _ := strconv.ParseFloat(a[k], 64)
		return v
	}
	switch name {
	case "g":
		return nil, nil, nil
	case "path":
		return parsePath(a["d"])
	case "circle":
		return [][]pt{ellipse(f("cx"), f("cy"), f("r"), f("r"))}, []bool{true}, nil
	case "ellipse":
		return [][]pt{ellipse(f("cx"), f("cy"), f("rx"), f("ry"))}, []bool{true}, nil
	case "rect":
		return [][]pt{rect(f("x"), f("y"), f("width"), f("height"), f("rx"), f("ry"))}, []bool{true}, nil
	case "line":
		return [][]pt{{{f("x1"), f("y1")}, {f("x2"), f("y2")}}}, []bool{false}, nil
	case "polyline", "polygon":
		n := numbers(a["points"])
		if len(n)%2 != 0 {
			return nil, nil, fmt.Errorf("art: odd points in %s", name)
		}
		var s []pt
		for i := 0; i+1 < len(n); i += 2 {
			s = append(s, pt{n[i], n[i+1]})
		}
		return [][]pt{s}, []bool{name == "polygon"}, nil
	}
	return nil, nil, fmt.Errorf("art: unsupported element %q", name)
}

func ellipse(cx, cy, rx, ry float64) []pt {
	n := max(12, int(math.Ceil(math.Max(rx, ry)*2)))
	n = min(n, 96)
	out := make([]pt, n)
	for i := range out {
		a := 2 * math.Pi * float64(i) / float64(n)
		out[i] = pt{cx + rx*math.Cos(a), cy + ry*math.Sin(a)}
	}
	return out
}

func rect(x, y, w, h, rx, ry float64) []pt {
	if rx == 0 {
		rx = ry
	}
	if ry == 0 {
		ry = rx
	}
	rx, ry = math.Min(rx, w/2), math.Min(ry, h/2)
	if rx <= 0 {
		return []pt{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}
	}
	var out []pt
	corner := func(cx, cy, from float64) {
		for i := 0; i <= 6; i++ {
			a := from + math.Pi/2*float64(i)/6
			out = append(out, pt{cx + rx*math.Cos(a), cy + ry*math.Sin(a)})
		}
	}
	corner(x+w-rx, y+ry, -math.Pi/2)
	corner(x+w-rx, y+h-ry, 0)
	corner(x+rx, y+h-ry, math.Pi/2)
	corner(x+rx, y+ry, math.Pi)
	return out
}

var numRe = regexp.MustCompile(`-?(?:\d+\.?\d*|\.\d+)(?:[eE][-+]?\d+)?`)

func numbers(s string) []float64 {
	var out []float64
	for _, m := range numRe.FindAllString(s, -1) {
		v, _ := strconv.ParseFloat(m, 64)
		out = append(out, v)
	}
	return out
}

// pathLexer reads the commands and numbers of path data.
type pathLexer struct {
	s string
	i int
}

func (l *pathLexer) skip() {
	for l.i < len(l.s) && (l.s[l.i] == ' ' || l.s[l.i] == ',' || l.s[l.i] == '\n' || l.s[l.i] == '\t' || l.s[l.i] == '\r') {
		l.i++
	}
}

func (l *pathLexer) command() (byte, bool) {
	l.skip()
	if l.i < len(l.s) && strings.IndexByte("MmLlHhVvCcSsQqTtAaZz", l.s[l.i]) >= 0 {
		c := l.s[l.i]
		l.i++
		return c, true
	}
	return 0, false
}

func (l *pathLexer) more() bool {
	l.skip()
	return l.i < len(l.s) && strings.IndexByte("MmLlHhVvCcSsQqTtAaZz", l.s[l.i]) < 0
}

func (l *pathLexer) num() (float64, error) {
	l.skip()
	m := numRe.FindStringIndex(l.s[l.i:])
	if m == nil || m[0] != 0 {
		return 0, fmt.Errorf("art: bad path data at %d", l.i)
	}
	v, _ := strconv.ParseFloat(l.s[l.i:l.i+m[1]], 64)
	l.i += m[1]
	return v, nil
}

func (l *pathLexer) flag() (bool, error) {
	l.skip()
	if l.i < len(l.s) && (l.s[l.i] == '0' || l.s[l.i] == '1') {
		l.i++
		return l.s[l.i-1] == '1', nil
	}
	return false, fmt.Errorf("art: bad arc flag at %d", l.i)
}

func (l *pathLexer) nums(n int) ([]float64, error) {
	out := make([]float64, n)
	for i := range out {
		v, err := l.num()
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

// parsePath flattens SVG path data into polylines.
func parsePath(d string) ([][]pt, []bool, error) {
	l := &pathLexer{s: d}
	var subs [][]pt
	var closed []bool
	var cur, start, ctrl pt
	var last byte
	add := func(q pt) { subs[len(subs)-1] = append(subs[len(subs)-1], q) }
	for {
		cmd, ok := l.command()
		if !ok {
			l.skip()
			if l.i < len(l.s) {
				return nil, nil, fmt.Errorf("art: bad path data at %d", l.i)
			}
			break
		}
		rel := cmd >= 'a'
		up := cmd &^ 0x20
		if up != 'M' && len(subs) == 0 {
			return nil, nil, errors.New("art: path must start with M")
		}
		if up != 'M' && up != 'Z' && last == 'Z' {
			// Drawing on after a close starts a new subpath there.
			subs, closed = append(subs, []pt{cur}), append(closed, false)
		}
		first := true
		for first || l.more() {
			base := pt{}
			if rel {
				base = cur
			}
			switch up {
			case 'Z':
				closed[len(closed)-1] = true
				cur = start
				first = false
				last = 'Z'
				goto next
			case 'M':
				v, err := l.nums(2)
				if err != nil {
					return nil, nil, err
				}
				cur = pt{base.x + v[0], base.y + v[1]}
				if first {
					subs, closed = append(subs, []pt{cur}), append(closed, false)
					start = cur
				} else {
					add(cur) // further pairs are lines
				}
			case 'L':
				v, err := l.nums(2)
				if err != nil {
					return nil, nil, err
				}
				cur = pt{base.x + v[0], base.y + v[1]}
				add(cur)
			case 'H':
				v, err := l.num()
				if err != nil {
					return nil, nil, err
				}
				cur = pt{base.x + v, cur.y}
				if !rel {
					cur.x = v
				}
				add(cur)
			case 'V':
				v, err := l.num()
				if err != nil {
					return nil, nil, err
				}
				cur = pt{cur.x, base.y + v}
				if !rel {
					cur.y = v
				}
				add(cur)
			case 'C', 'S':
				var c1 pt
				var v []float64
				var err error
				if up == 'C' {
					if v, err = l.nums(6); err != nil {
						return nil, nil, err
					}
					c1 = pt{base.x + v[0], base.y + v[1]}
					v = v[2:]
				} else {
					if v, err = l.nums(4); err != nil {
						return nil, nil, err
					}
					c1 = cur
					if last == 'C' || last == 'S' {
						c1 = pt{2*cur.x - ctrl.x, 2*cur.y - ctrl.y}
					}
				}
				c2 := pt{base.x + v[0], base.y + v[1]}
				end := pt{base.x + v[2], base.y + v[3]}
				for i := 1; i <= 16; i++ {
					t := float64(i) / 16
					u := 1 - t
					add(pt{u*u*u*cur.x + 3*u*u*t*c1.x + 3*u*t*t*c2.x + t*t*t*end.x, u*u*u*cur.y + 3*u*u*t*c1.y + 3*u*t*t*c2.y + t*t*t*end.y})
				}
				ctrl, cur = c2, end
			case 'Q', 'T':
				var c pt
				var v []float64
				var err error
				if up == 'Q' {
					if v, err = l.nums(4); err != nil {
						return nil, nil, err
					}
					c = pt{base.x + v[0], base.y + v[1]}
					v = v[2:]
				} else {
					if v, err = l.nums(2); err != nil {
						return nil, nil, err
					}
					c = cur
					if last == 'Q' || last == 'T' {
						c = pt{2*cur.x - ctrl.x, 2*cur.y - ctrl.y}
					}
				}
				end := pt{base.x + v[0], base.y + v[1]}
				for i := 1; i <= 12; i++ {
					t := float64(i) / 12
					u := 1 - t
					add(pt{u*u*cur.x + 2*u*t*c.x + t*t*end.x, u*u*cur.y + 2*u*t*c.y + t*t*end.y})
				}
				ctrl, cur = c, end
			case 'A':
				v, err := l.nums(3)
				if err != nil {
					return nil, nil, err
				}
				large, err := l.flag()
				if err != nil {
					return nil, nil, err
				}
				sweep, err := l.flag()
				if err != nil {
					return nil, nil, err
				}
				e, err := l.nums(2)
				if err != nil {
					return nil, nil, err
				}
				end := pt{base.x + e[0], base.y + e[1]}
				for _, q := range arc(cur, end, v[0], v[1], v[2], large, sweep) {
					add(q)
				}
				cur = end
			}
			last = up
			first = false
		}
	next:
	}
	return subs, closed, nil
}

// arc flattens an elliptical arc (SVG endpoint parameterisation, F.6.5).
func arc(p0, p1 pt, rx, ry, phiDeg float64, large, sweep bool) []pt {
	if p0 == p1 {
		return nil
	}
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx == 0 || ry == 0 {
		return []pt{p1}
	}
	phi := phiDeg * math.Pi / 180
	cos, sin := math.Cos(phi), math.Sin(phi)
	dx, dy := (p0.x-p1.x)/2, (p0.y-p1.y)/2
	x1 := cos*dx + sin*dy
	y1 := -sin*dx + cos*dy
	if lam := x1*x1/(rx*rx) + y1*y1/(ry*ry); lam > 1 {
		s := math.Sqrt(lam)
		rx, ry = rx*s, ry*s
	}
	num := rx*rx*ry*ry - rx*rx*y1*y1 - ry*ry*x1*x1
	den := rx*rx*y1*y1 + ry*ry*x1*x1
	co := math.Sqrt(math.Max(0, num/den))
	if large == sweep {
		co = -co
	}
	cx1, cy1 := co*rx*y1/ry, -co*ry*x1/rx
	cx := cos*cx1 - sin*cy1 + (p0.x+p1.x)/2
	cy := sin*cx1 + cos*cy1 + (p0.y+p1.y)/2
	ang := func(ux, uy, vx, vy float64) float64 {
		a := math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
		return a
	}
	t1 := ang(1, 0, (x1-cx1)/rx, (y1-cy1)/ry)
	dt := ang((x1-cx1)/rx, (y1-cy1)/ry, (-x1-cx1)/rx, (-y1-cy1)/ry)
	if !sweep && dt > 0 {
		dt -= 2 * math.Pi
	} else if sweep && dt < 0 {
		dt += 2 * math.Pi
	}
	n := max(2, int(math.Ceil(math.Abs(dt)/(math.Pi/18))))
	out := make([]pt, 0, n)
	for i := 1; i <= n; i++ {
		t := t1 + dt*float64(i)/float64(n)
		x, y := rx*math.Cos(t), ry*math.Sin(t)
		out = append(out, pt{cos*x - sin*y + cx, sin*x + cos*y + cy})
	}
	out[len(out)-1] = p1
	return out
}

// ---------- colours ----------

func isHex(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	_, err := strconv.ParseUint(s[1:], 16, 32)
	return err == nil
}

// mix blends share of a into b (both #RRGGBB).
func mix(a, b string, share float64) string {
	ca, _, _ := parseColor(a)
	cb, _, _ := parseColor(b)
	m := func(x, y uint8) uint8 { return uint8(math.Round(float64(x)*share + float64(y)*(1-share))) }
	return fmt.Sprintf("#%02x%02x%02x", m(ca.R, cb.R), m(ca.G, cb.G), m(ca.B, cb.B))
}
