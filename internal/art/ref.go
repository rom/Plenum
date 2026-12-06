package art

// References to library items, stored in the image fields of slides and
// options ("icon:rocket?color=accent&size=l"). The grammar is strict so a
// reference is always one canonical string:
//
//	ref   = kind ":" id [ "?" param *( "&" param ) ]
//	kind  = "icon" / "clipart" / "anim" / "avatar" / "emoji" / "bg"
//	id    = 1–40 of a–z, 0–9, single hyphens between them (an emoji's id
//	        is its code points in lowercase hex: "1f389", "2764-fe0f"; a
//	        background picture's id may have 60)
//	param = "color=" ( "primary" / "accent" / "text" / "muted" / 6 lowercase hex digits )   ; icons only
//	      / "size=" ( "s" / "l" )                                                         ; not on backgrounds
//
// Defaults are left out: colour primary, size m (medium). Each parameter
// appears at most once, color before size.

import (
	"regexp"
	"strings"
)

// Colour tokens of icons: theme colours, so an icon follows the theme.
var ColorTokens = []string{"primary", "accent", "text", "muted"}

// Sizes of a library picture inside its place on the slide.
var Sizes = []string{"s", "m", "l"}

// Default colour and size (left out of references).
const (
	DefaultColor = "primary"
	DefaultSize  = "m"
	maxRefLen    = 80
	maxID        = 40
	maxBgID      = 60
)

var (
	idRe  = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	hexRe = regexp.MustCompile(`^[0-9a-f]{6}$`)
)

// Ref is a parsed reference.
type Ref struct {
	Kind string
	ID   string
	// Color is a token of ColorTokens or a hex colour without "#"
	// (icons only; always set after parsing).
	Color string
	// Size is s, m or l (always set after parsing).
	Size string
}

// IsRef reports whether s uses a library scheme (valid or not).
func IsRef(s string) bool {
	kind, _, ok := strings.Cut(s, ":")
	return ok && oneOf(kind, Kinds)
}

// Places where library pictures are used.
const (
	// PlaceSlide is the picture of a slide (every kind).
	PlaceSlide = "slide"
	// PlaceBoard is the picture of a slide that participants work on
	// (pin boards, pin quizzes, jigsaws): no animations.
	PlaceBoard = "board"
	// PlaceOption is the picture of an option or item: no animations,
	// which would distract in a grid of answers.
	PlaceOption = "option"
	// PlaceLogo is the presentation logo, also drawn into PDF and
	// PowerPoint results: still pictures the exports can draw.
	PlaceLogo = "logo"
	// PlaceBackground is the background of a slide or presentation:
	// background pictures only.
	PlaceBackground = "background"
)

// AllowedIn reports whether pictures of a kind may be used in a place.
func AllowedIn(kind, place string) bool {
	switch place {
	case PlaceSlide:
		return oneOf(kind, Kinds)
	case PlaceBoard, PlaceOption:
		return kind != KindAnim && oneOf(kind, Kinds)
	case PlaceLogo:
		return kind == KindIcon || kind == KindClipart || kind == KindAvatar
	case PlaceBackground:
		return kind == KindBg
	}
	return false
}

// ParseRef parses a reference without checking that the item exists.
func ParseRef(s string) (Ref, bool) {
	if len(s) > maxRefLen {
		return Ref{}, false
	}
	kind, rest, ok := strings.Cut(s, ":")
	if !ok || !oneOf(kind, Kinds) {
		return Ref{}, false
	}
	id, query, hasQuery := strings.Cut(rest, "?")
	limit := maxID
	if kind == KindBg {
		limit = maxBgID
	}
	if len(id) > limit || !idRe.MatchString(id) || (kind == KindEmoji && EmojiText(id) == "") {
		return Ref{}, false
	}
	r := Ref{Kind: kind, ID: id, Size: DefaultSize}
	if kind == KindIcon {
		r.Color = DefaultColor
	}
	if hasQuery {
		if query == "" {
			return Ref{}, false
		}
		seen := 0 // 1 = color, 2 = size: parameters in this order, each once
		for p := range strings.SplitSeq(query, "&") {
			k, v, ok := strings.Cut(p, "=")
			if !ok {
				return Ref{}, false
			}
			switch k {
			case "color":
				if kind != KindIcon || seen >= 1 || v == DefaultColor || !(oneOf(v, ColorTokens) || hexRe.MatchString(v)) {
					return Ref{}, false
				}
				r.Color, seen = v, 1
			case "size":
				if kind == KindBg || seen >= 2 || v == DefaultSize || !oneOf(v, Sizes) {
					return Ref{}, false
				}
				r.Size, seen = v, 2
			default:
				return Ref{}, false
			}
		}
	}
	return r, true
}

// String formats the canonical reference.
func (r Ref) String() string {
	var params []string
	if r.Kind == KindIcon && r.Color != "" && r.Color != DefaultColor {
		params = append(params, "color="+r.Color)
	}
	if r.Size != "" && r.Size != DefaultSize && r.Kind != KindBg {
		params = append(params, "size="+r.Size)
	}
	s := r.Kind + ":" + r.ID
	if len(params) > 0 {
		s += "?" + strings.Join(params, "&")
	}
	return s
}

// Item returns the referenced item, or nil when it does not exist.
func (r Ref) Item() *Item { return Lookup(r.Kind, r.ID) }

// ValidRef reports whether s is a well-formed reference to an existing
// library item.
func ValidRef(s string) bool {
	r, ok := ParseRef(s)
	return ok && r.Item() != nil
}

// ValidRefIn reports whether s is a valid reference to an item that may
// be used in place.
func ValidRefIn(s, place string) bool {
	r, ok := ParseRef(s)
	return ok && AllowedIn(r.Kind, place) && r.Item() != nil
}

func oneOf(s string, list []string) bool {
	for _, x := range list {
		if s == x {
			return true
		}
	}
	return false
}
