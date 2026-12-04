package art

// References to library items, stored in the image fields of slides and
// options ("icon:rocket?color=accent&size=l"). The grammar is strict so a
// reference is always one canonical string:
//
//	ref   = kind ":" id [ "?" param *( "&" param ) ]
//	kind  = "icon" / "clipart"
//	id    = 1–40 of a–z, 0–9, single hyphens between them
//	param = "color=" ( "primary" / "accent" / "text" / "muted" / 6 lowercase hex digits )   ; icons only
//	      / "size=" ( "s" / "l" )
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
	return strings.HasPrefix(s, KindIcon+":") || strings.HasPrefix(s, KindClipart+":")
}

// ParseRef parses a reference without checking that the item exists.
func ParseRef(s string) (Ref, bool) {
	if len(s) > maxRefLen {
		return Ref{}, false
	}
	kind, rest, ok := strings.Cut(s, ":")
	if !ok || (kind != KindIcon && kind != KindClipart) {
		return Ref{}, false
	}
	id, query, hasQuery := strings.Cut(rest, "?")
	if len(id) > 40 || !idRe.MatchString(id) {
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
				if seen >= 2 || v == DefaultSize || !oneOf(v, Sizes) {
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
	if r.Size != "" && r.Size != DefaultSize {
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

func oneOf(s string, list []string) bool {
	for _, x := range list {
		if s == x {
			return true
		}
	}
	return false
}
