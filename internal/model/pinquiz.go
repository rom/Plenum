package model

// The pin-on-image quiz (quiz kind "pin"): participants place one pin on
// the slide image, and the pin is correct when it lies inside any of the
// correct areas the presenter marked. Areas are circles or rectangles in
// image-relative coordinates (0..1 from the top left), so they fit the
// image at any size. The server alone decides what is correct: the areas
// are never sent to participants before the reveal.

import (
	"fmt"
	"math"

	"github.com/rom/plenum/internal/textutil"
)

// Shapes of a correct area.
const (
	AreaCircle = "circle"
	AreaRect   = "rect"
)

// Limits of the pin quiz.
const (
	MaxPinAreas = 10
	// MinAreaSize is the smallest width or height of an area (1 % of the
	// image).
	MinAreaSize = 0.01
	// MaxImageAltRunes bounds the text alternative of the image.
	MaxImageAltRunes = 300
	// PinWindow is how far (as a share of the image) outside the nearest
	// area a pin still earns partial credit: full credit at the edge,
	// linearly less down to none a quarter of the image away.
	PinWindow = 0.25
)

// Area is a correct area of a pin quiz: a rectangle or a circle (an
// ellipse filling the W × H box) centred on X, Y. All values are shares
// of the image's width (X, W) and height (Y, H). The editor keeps circles
// round on screen by giving them the image's aspect ratio.
type Area struct {
	Shape string  `json:"shape" yaml:"shape"`
	X     float64 `json:"x" yaml:"x"`
	Y     float64 `json:"y" yaml:"y"`
	W     float64 `json:"w" yaml:"w"`
	H     float64 `json:"h" yaml:"h"`
}

// edgeEps forgives rounding on area edges: a pin on the edge is inside.
const edgeEps = 1e-9

// Contains reports whether p lies inside the area (edges included).
func (a Area) Contains(p Point) bool {
	dx, dy := math.Abs(p.X-a.X), math.Abs(p.Y-a.Y)
	rx, ry := a.W/2, a.H/2
	if a.Shape == AreaRect {
		return dx <= rx+edgeEps && dy <= ry+edgeEps
	}
	if rx <= 0 || ry <= 0 {
		return false
	}
	return (dx/rx)*(dx/rx)+(dy/ry)*(dy/ry) <= 1+edgeEps
}

// Distance is how far p lies outside the area (0 inside), in shares of
// the image. For a circle it is measured along the line to the centre.
func (a Area) Distance(p Point) float64 {
	if a.Contains(p) {
		return 0
	}
	dx, dy := math.Abs(p.X-a.X), math.Abs(p.Y-a.Y)
	rx, ry := a.W/2, a.H/2
	if a.Shape == AreaRect {
		return math.Hypot(math.Max(0, dx-rx), math.Max(0, dy-ry))
	}
	if rx <= 0 || ry <= 0 {
		return math.Hypot(dx, dy)
	}
	k := math.Sqrt((dx/rx)*(dx/rx) + (dy/ry)*(dy/ry))
	return math.Hypot(dx, dy) * (1 - 1/k)
}

// PinArea returns the index of the first correct area that contains p,
// or -1.
func (s *Slide) PinArea(p Point) int {
	for i, a := range s.Areas {
		if a.Contains(p) {
			return i
		}
	}
	return -1
}

// pinCredit is the share of the points a pin earns: 1 inside an area,
// with partial credit linearly less with the distance to the nearest area,
// otherwise 0.
func pinCredit(s *Slide, a Answer) float64 {
	if len(a.Pins) != 1 || len(s.Areas) == 0 {
		return 0
	}
	p := a.Pins[0]
	if s.PinArea(p) >= 0 {
		return 1
	}
	if !s.PartialCredit {
		return 0
	}
	d := math.Inf(1)
	for _, ar := range s.Areas {
		d = math.Min(d, ar.Distance(p))
	}
	return math.Max(0, 1-d/PinWindow)
}

// normalizePinQuiz validates a pin quiz: an image with a text
// alternative and 1–MaxPinAreas correct areas inside the image.
func normalizePinQuiz(s *Slide, f func(string) string) error {
	s.Options = nil
	if s.Image == "" {
		return verr(f("image"), "add the image participants place their pin on")
	}
	s.ImageAlt = textutil.Line(s.ImageAlt, MaxImageAltRunes)
	if s.ImageAlt == "" {
		return verr(f("image_alt"), "describe the image (alt text) for screen readers")
	}
	if len(s.Areas) == 0 {
		return verr(f("areas"), "mark at least one correct area")
	}
	if len(s.Areas) > MaxPinAreas {
		return verr(f("areas"), "at most %d correct areas", MaxPinAreas)
	}
	for i := range s.Areas {
		if err := normalizeArea(&s.Areas[i], fmt.Sprintf("%s[%d]", f("areas"), i)); err != nil {
			return err
		}
	}
	return nil
}

func normalizeArea(a *Area, field string) error {
	if a.Shape == "" {
		a.Shape = AreaCircle
	}
	if a.Shape != AreaCircle && a.Shape != AreaRect {
		return verr(field+".shape", "must be circle or rect")
	}
	for _, v := range []float64{a.X, a.Y, a.W, a.H} {
		if !finite(v) {
			return verr(field, "must be numbers")
		}
	}
	a.X, a.Y, a.W, a.H = roundTo(a.X, 1e4), roundTo(a.Y, 1e4), roundTo(a.W, 1e4), roundTo(a.H, 1e4)
	if a.W < MinAreaSize || a.H < MinAreaSize || a.W > 1 || a.H > 1 {
		return verr(field, "width and height must be from %g to 1 of the image", MinAreaSize)
	}
	const eps = 1e-6
	if a.X-a.W/2 < -eps || a.X+a.W/2 > 1+eps || a.Y-a.H/2 < -eps || a.Y+a.H/2 > 1+eps {
		return verr(field, "the area must be inside the image")
	}
	return nil
}

// normalizePins validates pins on an image: 1..max points, each inside
// the image (0..1), rounded to 4 decimals.
func normalizePins(pins []Point, max int) ([]Point, error) {
	if len(pins) == 0 {
		return nil, verr("pins", "place a pin")
	}
	if len(pins) > max {
		if max == 1 {
			return nil, verr("pins", "place one pin")
		}
		return nil, verr("pins", "at most %d pins", max)
	}
	out := make([]Point, 0, len(pins))
	for _, p := range pins {
		if !finite(p.X) || !finite(p.Y) || p.X < 0 || p.Y < 0 || p.X > 1 || p.Y > 1 {
			return nil, verr("pins", "pins must be inside the image")
		}
		out = append(out, Point{X: roundTo(p.X, 1e4), Y: roundTo(p.Y, 1e4)})
	}
	return out, nil
}

// PinText renders a pin as percentages of the image ("x 42 %, y 17 %").
func PinText(p Point) string {
	return fmt.Sprintf("x %s %%, y %s %%", trimFloat(p.X*100), trimFloat(p.Y*100))
}

// AreaText describes a correct area for exports.
func AreaText(a Area) string {
	return fmt.Sprintf("%s at x %s %%, y %s %% (%s × %s %%)", a.Shape, trimFloat(a.X*100), trimFloat(a.Y*100), trimFloat(a.W*100), trimFloat(a.H*100))
}

func trimFloat(v float64) string {
	return fmt.Sprintf("%g", math.Round(v*10)/10)
}
