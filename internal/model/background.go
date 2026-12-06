package model

// Backgrounds of the presentation and of single slides. A background is a
// picture of the built-in library ("bg:alpine-lake-at-rose-dawn", see
// package art), an uploaded image or an https URL. A slide's own
// background replaces the presentation's on that slide; "none" shows the
// plain theme there.

import "github.com/rom/plenum/internal/art"

// BackgroundNone is a slide background that shows no picture, even when
// the presentation has one.
const BackgroundNone = "none"

const backgroundRule = "must be a background picture from the library, an uploaded image or an https URL"

// ValidBackgroundRef reports whether s is an acceptable background: empty,
// anything ValidMediaRef accepts, or a library background picture.
func ValidBackgroundRef(s string) bool {
	if art.IsRef(s) {
		return art.ValidRefIn(s, art.PlaceBackground)
	}
	return ValidMediaRef(s)
}

// SlideBackground returns the background shown on a slide: its own, or
// the presentation's ("" when there is none).
func SlideBackground(set Settings, s *Slide) string {
	switch {
	case s == nil || s.Background == "":
		return set.Background
	case s.Background == BackgroundNone:
		return ""
	}
	return s.Background
}
