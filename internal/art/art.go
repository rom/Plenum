// Package art is Plenum's built-in picture library: stroke icons, flat
// clipart, animations, avatars and Unicode emoji that presenters put on
// slides by reference ("icon:rocket", "clipart:team-highfive",
// "anim:confetti", "avatar:person-hijab", "emoji:1f389") instead of
// uploading a file. All artwork is hand-written SVG made for Plenum (see
// NOTICE.md); emoji are drawn by the viewer's own emoji font.
//
// The data files are shared with the web app, which imports the same JSON
// and SVG files, so the server validates exactly the ids the editor offers.
//
//   - icons.json: one 24×24 stroke path per icon (2 px round strokes, the
//     style of the interface icons), category, and a name and search
//     keywords in each of the five languages
//   - clipart.json and clipart/<id>.svg: 120×120 flat illustrations whose
//     colours are CSS custom properties with fallbacks
//     (fill="var(--art-1,#3b5bdb)"), so they follow the presentation theme
//   - avatars.json and avatars/<id>.svg: round 120×120 avatars in the same
//     SVG subset (people, animals, characters, patterns)
//   - animations.json: an icon or illustration ("base") with one of a fixed
//     set of motions (Motions) that browsers apply; an animation without a
//     base has its own picture in anim/<id>.svg whose top-level groups move
//     one after the other. Animations play for at most five seconds and
//     then rest on their still picture, which is also what exports and
//     reduced motion show
//   - emoji.json: a curated list of Unicode emoji (id = code points in
//     lowercase hex joined by "-") with names and keywords
//   - backgrounds.json and backgrounds-web/: the background pictures
//     ("bg:alpine-lake-at-rose-dawn"), abstract artwork and photographs
//     added by the owner. The originals (internal/art/backgrounds, about
//     450 MB of PNG) are not embedded: scripts/backgrounds.py writes WebP
//     versions (full/ at most 1920 px wide, thumb/ 400 px) and the
//     manifest with each picture's size, average colour and brightness,
//     which the server serves under /art/bg/ (see Background)
package art

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

//go:embed icons.json clipart.json clipart/*.svg avatars.json avatars/*.svg animations.json anim/*.svg emoji.json backgrounds.json
var files embed.FS

//go:embed backgrounds-web/full/*.webp backgrounds-web/thumb/*.webp
var bgFiles embed.FS

// Kinds of library items (the scheme of a reference).
const (
	KindIcon    = "icon"
	KindClipart = "clipart"
	KindAnim    = "anim"
	KindAvatar  = "avatar"
	KindEmoji   = "emoji"
	KindBg      = "bg"
)

// Kinds lists every kind in display order.
var Kinds = []string{KindIcon, KindClipart, KindAnim, KindAvatar, KindEmoji, KindBg}

// Langs are the languages every item is named in.
var Langs = []string{"en", "sv", "nb", "da", "fi"}

// Categories in display order. Clipart uses a subset.
var Categories = []string{
	"people", "communication", "business", "education", "science", "nature", "weather", "food",
	"travel", "sports", "celebration", "technology", "health", "shapes", "emotions", "nordic",
	"break", "animals", "office", "arts", "games", "home",
}

// AnimCategories, AvatarCategories and EmojiCategories are the categories
// of the other kinds, in display order.
var (
	AnimCategories   = []string{"waiting", "celebrate", "attention", "thinking", "weather", "arrows", "nature"}
	AvatarCategories = []string{"people", "animals", "characters", "patterns"}
	EmojiCategories  = []string{"smileys", "people", "animals", "food", "activities", "travel", "objects", "symbols"}
	BgCategories     = []string{
		"abstract-calm", "abstract-vivid", "landscapes", "water", "plants", "animals", "food", "home", "city",
		"technology", "industry", "transport", "space", "minerals", "sports",
	}
)

// Groups of background pictures: abstract artwork and photographs.
const (
	BgAbstract = "abstract"
	BgPhoto    = "photo"
)

// Tones of a background picture: whether dark or light text reads better
// on it.
const (
	ToneLight = "light"
	ToneDark  = "dark"
)

// Motions are the movements an animation can have (web/src/lib/artanim.ts
// defines them). The "draw" family traces strokes, so it needs an icon or
// an animation's own picture as its base.
var Motions = []string{
	"spin", "spin-slow", "flip", "pulse", "heartbeat", "bounce", "drop", "float", "drift", "nudge", "wiggle", "swing", "shake",
	"pop", "fade", "rise", "draw", "ring", "stagger-bounce", "stagger-fade", "stagger-fall", "stagger-grow", "stagger-pulse",
}

// CategoriesOf returns the categories of a kind.
func CategoriesOf(kind string) []string {
	switch kind {
	case KindAnim:
		return AnimCategories
	case KindAvatar:
		return AvatarCategories
	case KindEmoji:
		return EmojiCategories
	case KindBg:
		return BgCategories
	}
	return Categories
}

// Item is one icon or illustration.
type Item struct {
	Kind     string
	ID       string
	Category string
	// Names and Keywords are keyed by language; Keywords are space
	// separated search words.
	Names    map[string]string
	Keywords map[string]string
	// Path is the stroke path of an icon (24×24 view box).
	Path string
	// SVG is the whole SVG document of an illustration, an avatar or an
	// animation without a base.
	SVG string
	// Base is the picture an animation moves ("icon:hourglass"), empty
	// when it has its own SVG; Motion is its movement (one of Motions).
	Base, Motion string
	// Char is the text of an emoji.
	Char string
	// Background pictures: the group (BgAbstract or BgPhoto), the size of
	// the full picture in pixels, its average colour (#rrggbb), its tone
	// (ToneLight or ToneDark) and the 5th and 95th percentile of its
	// relative luminance (0–1), from which readable text is worked out.
	Group  string
	W, H   int
	Color  string
	Tone   string
	Lo, Hi float64
}

// rawItem is an entry of icons.json or clipart.json: per language a
// [name, keywords] pair.
type rawItem struct {
	ID  string `json:"id"`
	Cat string `json:"cat"`
	D   string `json:"d,omitempty"`
	// Base and Motion of an animation.
	Base   string `json:"base,omitempty"`
	Motion string `json:"motion,omitempty"`
	// Background pictures (backgrounds.json).
	Group string    `json:"group,omitempty"`
	W     int       `json:"w,omitempty"`
	H     int       `json:"h,omitempty"`
	Color string    `json:"color,omitempty"`
	Tone  string    `json:"tone,omitempty"`
	Lo    float64   `json:"lo,omitempty"`
	Hi    float64   `json:"hi,omitempty"`
	En    [2]string `json:"en"`
	Sv    [2]string `json:"sv"`
	Nb    [2]string `json:"nb"`
	Da    [2]string `json:"da"`
	Fi    [2]string `json:"fi"`
}

type library struct {
	icons, clipart, anims, avatars, emoji, bgs []*Item
	byKey                                      map[string]*Item
	err                                        error
}

var (
	libOnce sync.Once
	lib     library
)

func load() *library {
	libOnce.Do(func() { lib = build() })
	return &lib
}

func build() library {
	l := library{byKey: map[string]*Item{}}
	read := func(kind, file string) []*Item {
		data, err := files.ReadFile(file)
		if err != nil {
			l.err = err
			return nil
		}
		var raw []rawItem
		if err := json.Unmarshal(data, &raw); err != nil {
			l.err = fmt.Errorf("art: %s: %w", file, err)
			return nil
		}
		out := make([]*Item, 0, len(raw))
		for _, r := range raw {
			it := &Item{Kind: kind, ID: r.ID, Category: r.Cat, Path: r.D, Base: r.Base, Motion: r.Motion, Names: map[string]string{}, Keywords: map[string]string{},
				Group: r.Group, W: r.W, H: r.H, Color: r.Color, Tone: r.Tone, Lo: r.Lo, Hi: r.Hi}
			for lang, nk := range map[string][2]string{"en": r.En, "sv": r.Sv, "nb": r.Nb, "da": r.Da, "fi": r.Fi} {
				it.Names[lang], it.Keywords[lang] = nk[0], nk[1]
			}
			dir := map[string]string{KindClipart: "clipart/", KindAvatar: "avatars/", KindAnim: "anim/"}[kind]
			if dir != "" && (kind != KindAnim || r.Base == "") {
				svg, err := files.ReadFile(dir + r.ID + ".svg")
				if err != nil {
					l.err = fmt.Errorf("art: %s %q has no SVG file", kind, r.ID)
					continue
				}
				it.SVG = string(svg)
			}
			if kind == KindEmoji {
				it.Char = EmojiText(r.ID)
			}
			l.byKey[kind+":"+r.ID] = it
			out = append(out, it)
		}
		return out
	}
	l.icons = read(KindIcon, "icons.json")
	l.clipart = read(KindClipart, "clipart.json")
	l.avatars = read(KindAvatar, "avatars.json")
	l.anims = read(KindAnim, "animations.json")
	l.emoji = read(KindEmoji, "emoji.json")
	l.bgs = read(KindBg, "backgrounds.json")
	return l
}

// EmojiText returns the characters of an emoji id ("2764-fe0f"), or ""
// when the id is not a list of code points.
func EmojiText(id string) string {
	var b strings.Builder
	for part := range strings.SplitSeq(id, "-") {
		n, err := strconv.ParseUint(part, 16, 32)
		if err != nil || len(part) < 2 || len(part) > 6 || n > unicode.MaxRune || !utf8.ValidRune(rune(n)) {
			return ""
		}
		b.WriteRune(rune(n))
	}
	return b.String()
}

// Icons returns every icon in library order.
func Icons() []*Item { return load().icons }

// Clipart returns every illustration in library order.
func Clipart() []*Item { return load().clipart }

// Anims returns every animation in library order.
func Anims() []*Item { return load().anims }

// Avatars returns every avatar in library order.
func Avatars() []*Item { return load().avatars }

// Emoji returns every emoji in library order.
func Emoji() []*Item { return load().emoji }

// Backgrounds returns every background picture in library order.
func Backgrounds() []*Item { return load().bgs }

// Background returns the WebP file of a background picture: the full
// picture, or its 400 px wide thumbnail. ok is false for an unknown id.
func Background(id string, thumb bool) (data []byte, ok bool) {
	if Lookup(KindBg, id) == nil {
		return nil, false
	}
	dir := "backgrounds-web/full/"
	if thumb {
		dir = "backgrounds-web/thumb/"
	}
	data, err := bgFiles.ReadFile(dir + id + ".webp")
	return data, err == nil
}

// ItemsOf returns the items of a kind in library order.
func ItemsOf(kind string) []*Item {
	switch kind {
	case KindIcon:
		return Icons()
	case KindClipart:
		return Clipart()
	case KindAnim:
		return Anims()
	case KindAvatar:
		return Avatars()
	case KindEmoji:
		return Emoji()
	case KindBg:
		return Backgrounds()
	}
	return nil
}

// Lookup returns the item of a kind and id, or nil.
func Lookup(kind, id string) *Item { return load().byKey[kind+":"+id] }

// Err reports a problem loading the embedded library (tests only: the
// files are fixed at build time).
func Err() error { return load().err }

// IDs returns the sorted ids of a kind (for documentation and tests).
func IDs(kind string) []string {
	src := ItemsOf(kind)
	out := make([]string, len(src))
	for i, it := range src {
		out[i] = it.ID
	}
	sort.Strings(out)
	return out
}
