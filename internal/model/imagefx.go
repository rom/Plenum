package model

// Picture tools: a non-destructive transform of a background or a slide
// picture, stored next to the picture and drawn the same way by every
// viewer (web/src/lib/imagefx.ts). The picture itself is never changed.

import (
	"fmt"
	"math"
	"strings"
)

// ImageFx is the transform of a picture. Zero values are the defaults,
// so an untouched picture stores nothing.
type ImageFx struct {
	// Rotate is the rotation in degrees, clockwise, -180–180 (-180 is
	// stored as 180): quarter turns plus a fine rotation.
	Rotate float64 `json:"rotate,omitempty" yaml:"rotate,omitempty"`
	// FlipH and FlipV mirror the picture horizontally and vertically.
	FlipH bool `json:"flip_h,omitempty" yaml:"flip_h,omitempty"`
	FlipV bool `json:"flip_v,omitempty" yaml:"flip_v,omitempty"`
	// Zoom enlarges the picture, 1–5 (0 is 1).
	Zoom float64 `json:"zoom,omitempty" yaml:"zoom,omitempty"`
	// X and Y move the zoomed picture inside its place, -1–1: -1 shows
	// its left (top) edge, 1 its right (bottom) edge, 0 its centre.
	X float64 `json:"x,omitempty" yaml:"x,omitempty"`
	Y float64 `json:"y,omitempty" yaml:"y,omitempty"`
	// Crop is the part of the picture that is shown.
	Crop *CropRect `json:"crop,omitempty" yaml:"crop,omitempty"`
	// Brightness, Contrast and Saturate change the colours by -100–100
	// percent (-100 saturation is grey).
	Brightness int `json:"brightness,omitempty" yaml:"brightness,omitempty"`
	Contrast   int `json:"contrast,omitempty" yaml:"contrast,omitempty"`
	Saturate   int `json:"saturate,omitempty" yaml:"saturate,omitempty"`
	// Blur is the blur radius, 0–20, in pixels of a 1920 pixel wide
	// screen (scaled with the screen).
	Blur float64 `json:"blur,omitempty" yaml:"blur,omitempty"`
	// Tint lays a colour over the picture (#rrggbb) with TintOpacity
	// 0.05–0.9.
	Tint        string  `json:"tint,omitempty" yaml:"tint,omitempty"`
	TintOpacity float64 `json:"tint_opacity,omitempty" yaml:"tint_opacity,omitempty"`
	// Overlay (backgrounds only) is the opacity of the theme colour laid
	// over the picture so text stays readable, 0–0.95; absent is
	// automatic (from the picture's brightness and the theme).
	Overlay *float64 `json:"overlay,omitempty" yaml:"overlay,omitempty"`
}

// CropRect is a part of a picture in fractions of its width and height.
type CropRect struct {
	X float64 `json:"x" yaml:"x"`
	Y float64 `json:"y" yaml:"y"`
	W float64 `json:"w" yaml:"w"`
	H float64 `json:"h" yaml:"h"`
	// Aspect is the shape the crop box keeps in the editor: 16:9, 4:3,
	// 1:1, or empty for free.
	Aspect string `json:"aspect,omitempty" yaml:"aspect,omitempty"`
}

// Ranges of the picture tools.
const (
	FxZoomMax     = 5.0
	FxBlurMax     = 20.0
	FxTintMin     = 0.05
	FxTintMax     = 0.9
	FxOverlayMax  = 0.95
	FxCropMin     = 0.05
	fxColourRange = 100
)

// CropAspects are the crop shapes of the editor.
var CropAspects = []string{"16:9", "4:3", "1:1"}

func fxFinite(v ...float64) bool {
	for _, x := range v {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return false
		}
	}
	return true
}

// round4 keeps four decimals, so stored transforms compare and export
// the same everywhere.
func round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }

// NormalizeImageFx checks and canonicalises a transform. background allows
// Overlay. It returns nil for a transform that changes nothing.
func NormalizeImageFx(fx *ImageFx, field string, background bool) (*ImageFx, error) {
	if fx == nil {
		return nil, nil
	}
	f := func(name string) string { return field + "." + name }
	if !fxFinite(fx.Rotate, fx.Zoom, fx.X, fx.Y, fx.Blur, fx.TintOpacity) {
		return nil, verr(field, "must contain finite numbers")
	}
	if fx.Rotate < -180 || fx.Rotate > 180 {
		return nil, verr(f("rotate"), "must be -180–180 degrees")
	}
	fx.Rotate = math.Round(fx.Rotate*10) / 10
	if fx.Rotate == -180 {
		fx.Rotate = 180
	}
	if fx.Zoom != 0 && (fx.Zoom < 1 || fx.Zoom > FxZoomMax) {
		return nil, verr(f("zoom"), "must be 1–%g", FxZoomMax)
	}
	fx.Zoom = round4(fx.Zoom)
	if fx.Zoom == 1 {
		fx.Zoom = 0
	}
	for name, v := range map[string]*float64{"x": &fx.X, "y": &fx.Y} {
		if *v < -1 || *v > 1 {
			return nil, verr(f(name), "must be -1–1")
		}
		*v = round4(*v)
	}
	for name, v := range map[string]int{"brightness": fx.Brightness, "contrast": fx.Contrast, "saturate": fx.Saturate} {
		if v < -fxColourRange || v > fxColourRange {
			return nil, verr(f(name), "must be -100–100")
		}
	}
	if fx.Blur < 0 || fx.Blur > FxBlurMax {
		return nil, verr(f("blur"), "must be 0–%g", FxBlurMax)
	}
	fx.Blur = math.Round(fx.Blur*10) / 10
	fx.Tint = strings.ToLower(fx.Tint)
	switch {
	case fx.Tint == "" && fx.TintOpacity == 0:
	case !colorRe.MatchString(fx.Tint):
		return nil, verr(f("tint"), "must be #rrggbb")
	case fx.TintOpacity < FxTintMin || fx.TintOpacity > FxTintMax:
		return nil, verr(f("tint_opacity"), "must be %g–%g", FxTintMin, FxTintMax)
	}
	fx.TintOpacity = round4(fx.TintOpacity)
	if fx.Overlay != nil {
		switch o := *fx.Overlay; {
		case !background:
			return nil, verr(f("overlay"), "is only for backgrounds")
		case !fxFinite(o) || o < 0 || o > FxOverlayMax:
			return nil, verr(f("overlay"), "must be 0–%g", FxOverlayMax)
		default:
			o = round4(o)
			fx.Overlay = &o
		}
	}
	if c := fx.Crop; c != nil {
		if !fxFinite(c.X, c.Y, c.W, c.H) {
			return nil, verr(f("crop"), "must contain finite numbers")
		}
		if c.Aspect != "" && !oneOf(c.Aspect, CropAspects) {
			return nil, verr(f("crop.aspect"), "must be 16:9, 4:3, 1:1 or empty")
		}
		const eps = 1e-6
		if c.X < 0 || c.Y < 0 || c.W < FxCropMin || c.H < FxCropMin || c.X+c.W > 1+eps || c.Y+c.H > 1+eps {
			return nil, verr(f("crop"), "must lie inside the picture and be at least %g of it", FxCropMin)
		}
		c.X, c.Y = round4(c.X), round4(c.Y)
		c.W, c.H = round4(math.Min(c.W, 1-c.X)), round4(math.Min(c.H, 1-c.Y))
		if c.X == 0 && c.Y == 0 && c.W == 1 && c.H == 1 && c.Aspect == "" {
			fx.Crop = nil
		}
	}
	if *fx == (ImageFx{}) {
		return nil, nil
	}
	return fx, nil
}

// CheckFxNumbers reports a transform with a number JSON cannot carry
// (NaN or infinity, possible in YAML) before the document is copied
// through JSON, so the error names the field.
func CheckFxNumbers(p *Presentation) error {
	check := func(fx *ImageFx, field string) error {
		if fx == nil {
			return nil
		}
		ok := fxFinite(fx.Rotate, fx.Zoom, fx.X, fx.Y, fx.Blur, fx.TintOpacity)
		if fx.Overlay != nil {
			ok = ok && fxFinite(*fx.Overlay)
		}
		if c := fx.Crop; c != nil {
			ok = ok && fxFinite(c.X, c.Y, c.W, c.H)
		}
		if !ok {
			return verr(field, "must contain finite numbers")
		}
		return nil
	}
	if err := check(p.Settings.BackgroundFx, "settings.background_fx"); err != nil {
		return err
	}
	for i := range p.Slides {
		s := &p.Slides[i]
		for name, fx := range map[string]*ImageFx{"background_fx": s.BackgroundFx, "image_fx": s.ImageFx} {
			if err := check(fx, fmt.Sprintf("slides[%d].%s", i, name)); err != nil {
				return err
			}
		}
	}
	return nil
}
