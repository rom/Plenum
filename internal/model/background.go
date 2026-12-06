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

// normalizeBackgroundFx checks the transform of a background and drops it
// when there is no picture to transform.
func normalizeBackgroundFx(fx **ImageFx, bg, field string) error {
	if bg == "" || bg == BackgroundNone {
		*fx = nil
		return nil
	}
	n, err := NormalizeImageFx(*fx, field, true)
	if err == nil {
		*fx = n
	}
	return err
}

// normalizeSlideFx checks the transforms of a slide's own background and
// of its picture. A pin board or jigsaw picture keeps no transform: its
// areas and pieces are placed on the picture as it is.
func normalizeSlideFx(s *Slide, f func(string) string) error {
	if err := normalizeBackgroundFx(&s.BackgroundFx, s.Background, f("background_fx")); err != nil {
		return err
	}
	if s.Image == "" || slidePicturePlace(s) == art.PlaceBoard {
		s.ImageFx = nil
		return nil
	}
	n, err := NormalizeImageFx(s.ImageFx, f("image_fx"), false)
	if err == nil {
		s.ImageFx = n
	}
	return err
}

// SlideBackgroundFx returns the transform of the background shown on a
// slide: the slide's own with its own background, else the presentation's.
func SlideBackgroundFx(set Settings, s *Slide) *ImageFx {
	switch {
	case s == nil || s.Background == "":
		return set.BackgroundFx
	case s.Background == BackgroundNone:
		return nil
	}
	return s.BackgroundFx
}
