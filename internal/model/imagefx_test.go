package model

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/art"
)

func fptr(v float64) *float64 { return &v }

func TestNormalizeImageFx(t *testing.T) {
	// An untouched transform stores nothing.
	for _, fx := range []*ImageFx{nil, {}, {Zoom: 1}, {Crop: &CropRect{W: 1, H: 1}}, {Rotate: -0.01}} {
		if n, err := NormalizeImageFx(fx, "fx", true); n != nil || err != nil {
			t.Errorf("%+v: %+v, %v", fx, n, err)
		}
	}
	// Values are rounded and canonical.
	n, err := NormalizeImageFx(&ImageFx{Rotate: -180, Zoom: 2.123456, X: -0.333333, Y: 1, Brightness: -20, Contrast: 100, Saturate: -100,
		Blur: 3.04, Tint: "#FFAA00", TintOpacity: 0.25, Overlay: fptr(0.555555), FlipH: true,
		Crop: &CropRect{X: 0.1, Y: 0.2, W: 0.9000001, H: 0.5, Aspect: "16:9"}}, "fx", true)
	want := &ImageFx{Rotate: 180, Zoom: 2.1235, X: -0.3333, Y: 1, Brightness: -20, Contrast: 100, Saturate: -100,
		Blur: 3, Tint: "#ffaa00", TintOpacity: 0.25, Overlay: fptr(0.5556), FlipH: true,
		Crop: &CropRect{X: 0.1, Y: 0.2, W: 0.9, H: 0.5, Aspect: "16:9"}}
	if err != nil || !reflect.DeepEqual(n, want) {
		t.Fatalf("got %+v, %v", n, err)
	}
	if n, _ := NormalizeImageFx(&ImageFx{Rotate: 90.04}, "fx", false); n == nil || n.Rotate != 90 {
		t.Errorf("rotate rounding: %+v", n)
	}
	// Every value is checked: ranges, finite numbers, the overlay only on
	// backgrounds, the crop inside the picture.
	nan, inf := math.NaN(), math.Inf(1)
	for _, c := range []struct {
		fx    ImageFx
		field string
		bg    bool
	}{
		{ImageFx{Rotate: nan}, "fx", true},
		{ImageFx{Zoom: inf}, "fx", true},
		{ImageFx{X: nan}, "fx", true},
		{ImageFx{Blur: math.Inf(-1)}, "fx", true},
		{ImageFx{Rotate: -180.01}, "fx.rotate", true},
		{ImageFx{Rotate: 181}, "fx.rotate", true},
		{ImageFx{Zoom: 0.5}, "fx.zoom", true},
		{ImageFx{Zoom: 5.01}, "fx.zoom", true},
		{ImageFx{X: 1.5}, "fx.x", true},
		{ImageFx{Y: -1.01}, "fx.y", true},
		{ImageFx{Brightness: 101}, "fx.brightness", true},
		{ImageFx{Contrast: -101}, "fx.contrast", true},
		{ImageFx{Saturate: 200}, "fx.saturate", true},
		{ImageFx{Blur: -1}, "fx.blur", true},
		{ImageFx{Blur: 21}, "fx.blur", true},
		{ImageFx{Tint: "red", TintOpacity: 0.5}, "fx.tint", true},
		{ImageFx{TintOpacity: 0.5}, "fx.tint", true},
		{ImageFx{Tint: "#000000"}, "fx.tint_opacity", true},
		{ImageFx{Tint: "#000000", TintOpacity: 0.95}, "fx.tint_opacity", true},
		{ImageFx{Overlay: fptr(0.5)}, "fx.overlay", false},
		{ImageFx{Overlay: fptr(-0.1)}, "fx.overlay", true},
		{ImageFx{Overlay: fptr(0.96)}, "fx.overlay", true},
		{ImageFx{Overlay: fptr(nan)}, "fx.overlay", true},
		{ImageFx{Crop: &CropRect{W: nan, H: 1}}, "fx.crop", true},
		{ImageFx{Crop: &CropRect{X: 0.5, W: 0.6, H: 1}}, "fx.crop", true},
		{ImageFx{Crop: &CropRect{Y: -0.1, W: 0.5, H: 0.5}}, "fx.crop", true},
		{ImageFx{Crop: &CropRect{W: 0.04, H: 0.5}}, "fx.crop", true},
		{ImageFx{Crop: &CropRect{W: 0.5, H: 0.5, Aspect: "2:1"}}, "fx.crop.aspect", true},
	} {
		fx := c.fx
		_, err := NormalizeImageFx(&fx, "fx", c.bg)
		var v *ValidationError
		if !errors.As(err, &v) || v.Field != c.field {
			t.Errorf("%+v: %v, want an error on %s", c.fx, err, c.field)
		}
	}
}

func TestSlideFx(t *testing.T) {
	bg := "bg:" + art.Backgrounds()[0].ID
	fx := func() *ImageFx { return &ImageFx{Zoom: 2, Overlay: fptr(0.3)} }
	set := Settings{Background: bg, BackgroundFx: fx()}
	if err := NormalizeSettings(&set); err != nil || set.BackgroundFx == nil || set.BackgroundFx.Zoom != 2 {
		t.Fatalf("settings: %v %+v", err, set.BackgroundFx)
	}
	// No background, no transform.
	plain := Settings{BackgroundFx: fx()}
	if err := NormalizeSettings(&plain); err != nil || plain.BackgroundFx != nil {
		t.Errorf("transform without a background kept: %v", err)
	}
	bad := Settings{Background: bg, BackgroundFx: &ImageFx{Zoom: 9}}
	if err := NormalizeSettings(&bad); err == nil || !strings.Contains(err.Error(), "settings.background_fx.zoom") {
		t.Errorf("bad settings transform: %v", err)
	}

	s := Slide{ID: "a", Type: Content, Title: "x", Background: bg, BackgroundFx: fx(), Image: "clipart:sauna", ImageFx: &ImageFx{FlipH: true}}
	if err := NormalizeSlide(&s, 0); err != nil || s.BackgroundFx == nil || s.ImageFx == nil || !s.ImageFx.FlipH {
		t.Fatalf("slide: %v %+v", err, s)
	}
	// A slide picture has no overlay; its transform goes with the picture.
	s.ImageFx.Overlay = fptr(0.2)
	if err := NormalizeSlide(&s, 0); err == nil || !strings.Contains(err.Error(), "slides[0].image_fx.overlay") {
		t.Errorf("overlay on a picture: %v", err)
	}
	s.ImageFx.Overlay = nil
	s.BackgroundFx.Blur = 99
	if err := NormalizeSlide(&s, 0); err == nil || !strings.Contains(err.Error(), "slides[0].background_fx.blur") {
		t.Errorf("bad slide background transform: %v", err)
	}
	for _, sl := range []Slide{
		{ID: "b", Type: Content, Title: "x", Background: BackgroundNone, BackgroundFx: fx(), ImageFx: &ImageFx{Zoom: 2}},
		{ID: "c", Type: Content, Title: "x", BackgroundFx: fx()},
		{ID: "d", Type: Pin, Title: "x", Image: "clipart:sauna", ImageFx: &ImageFx{Zoom: 2}},
	} {
		if err := NormalizeSlide(&sl, 0); err != nil || sl.BackgroundFx != nil || sl.ImageFx != nil {
			t.Errorf("%s: transform kept without its picture or on a pin board: %v %+v", sl.ID, err, sl)
		}
	}

	// The transform shown follows the background shown.
	own := &ImageFx{Zoom: 3}
	if SlideBackgroundFx(set, nil) != set.BackgroundFx || SlideBackgroundFx(set, &Slide{}) != set.BackgroundFx ||
		SlideBackgroundFx(set, &Slide{Background: BackgroundNone, BackgroundFx: own}) != nil ||
		SlideBackgroundFx(set, &Slide{Background: bg, BackgroundFx: own}) != own {
		t.Error("SlideBackgroundFx")
	}
}

func TestCheckFxNumbers(t *testing.T) {
	nan := math.NaN()
	ok := &Presentation{Settings: Settings{BackgroundFx: &ImageFx{Zoom: 2, Overlay: fptr(0.5), Crop: &CropRect{W: 1, H: 1}}}, Slides: []Slide{{ImageFx: &ImageFx{X: 1}}}}
	if err := CheckFxNumbers(ok); err != nil {
		t.Fatal(err)
	}
	for field, p := range map[string]*Presentation{
		"settings.background_fx":  {Settings: Settings{BackgroundFx: &ImageFx{Overlay: fptr(nan)}}},
		"slides[1].image_fx":      {Slides: []Slide{{}, {ImageFx: &ImageFx{Crop: &CropRect{W: math.Inf(1)}}}}},
		"slides[0].background_fx": {Slides: []Slide{{BackgroundFx: &ImageFx{Blur: nan}}}},
	} {
		var v *ValidationError
		if err := CheckFxNumbers(p); !errors.As(err, &v) || v.Field != field {
			t.Errorf("%s: %v", field, err)
		}
	}
}
