package model

// Placement and look of the presentation logo (Settings.Logo).
//
// On the big screen (and in every preview and embed of it) the logo sits
// in one of eight places around the slide, in one of three sizes, with
// its own opacity and an optional plate behind it: a box in the theme's
// surface colour, white or black, from fully transparent to opaque. The
// slide content moves aside to leave room for it, so it never covers the
// title, the countdown, the join bar at the top or the screen controls and
// progress meter at the bottom. On phones the logo stays in the top bar,
// with the same opacity and plate. A slide can hide the logo
// (Slide.HideLogo).

// Logo positions (LogoStyle.Position).
const (
	LogoTopLeft      = "top_left"
	LogoTopCenter    = "top_center"
	LogoTopRight     = "top_right"
	LogoMiddleLeft   = "middle_left"
	LogoMiddleRight  = "middle_right"
	LogoBottomLeft   = "bottom_left"
	LogoBottomCenter = "bottom_center"
	LogoBottomRight  = "bottom_right"
)

// LogoPositions lists the positions; the default is bottom right, where
// the logo has always been.
var LogoPositions = []string{LogoTopLeft, LogoTopCenter, LogoTopRight, LogoMiddleLeft, LogoMiddleRight, LogoBottomLeft, LogoBottomCenter, LogoBottomRight}

// LogoSizes lists the sizes (default medium, the size it has always had).
var LogoSizes = []string{"small", "medium", "large"}

// LogoPlates lists the colours of the plate behind the logo (default the
// theme's surface colour).
var LogoPlates = []string{"surface", "white", "black"}

// Bounds of LogoStyle's opacities (percent).
const (
	LogoMinOpacity = 10
	LogoMaxOpacity = 100
)

// LogoStyle is the placement and look of the presentation logo. Missing
// values take the defaults (bottom right, medium, opaque, no plate).
type LogoStyle struct {
	Position string `json:"position" yaml:"position,omitempty"`
	Size     string `json:"size" yaml:"size,omitempty"`
	// Opacity of the logo itself, 10–100 % (0 is read as 100).
	Opacity int `json:"opacity" yaml:"opacity,omitempty"`
	// Plate is the colour of the box behind the logo; PlateOpacity its
	// opacity, 0 (no plate) to 100 %.
	Plate        string `json:"plate" yaml:"plate,omitempty"`
	PlateOpacity int    `json:"plate_opacity,omitempty" yaml:"plate_opacity,omitempty"`
}

// normalizeLogoStyle validates the logo's placement and look and fills in
// the defaults.
func normalizeLogoStyle(l *LogoStyle) error {
	if l.Position == "" {
		l.Position = LogoBottomRight
	}
	if !oneOf(l.Position, LogoPositions) {
		return verr("settings.logo_style.position", "unknown position %q", l.Position)
	}
	if l.Size == "" {
		l.Size = "medium"
	}
	if !oneOf(l.Size, LogoSizes) {
		return verr("settings.logo_style.size", "must be small, medium or large")
	}
	if l.Opacity == 0 {
		l.Opacity = LogoMaxOpacity
	}
	if l.Opacity < LogoMinOpacity || l.Opacity > LogoMaxOpacity {
		return verr("settings.logo_style.opacity", "must be between %d and %d", LogoMinOpacity, LogoMaxOpacity)
	}
	if l.Plate == "" {
		l.Plate = LogoPlates[0]
	}
	if !oneOf(l.Plate, LogoPlates) {
		return verr("settings.logo_style.plate", "must be surface, white or black")
	}
	if l.PlateOpacity < 0 || l.PlateOpacity > 100 {
		return verr("settings.logo_style.plate_opacity", "must be between 0 and 100")
	}
	return nil
}
