// Package art is Plenum's built-in picture library: stroke icons and
// flat clipart that presenters put on slides by reference ("icon:rocket",
// "clipart:team-highfive") instead of uploading a file. All artwork is
// hand-written SVG made for Plenum (see NOTICE.md).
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
package art

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
)

//go:embed icons.json clipart.json clipart/*.svg
var files embed.FS

// Kinds of library items (the scheme of a reference).
const (
	KindIcon    = "icon"
	KindClipart = "clipart"
)

// Langs are the languages every item is named in.
var Langs = []string{"en", "sv", "nb", "da", "fi"}

// Categories in display order. Clipart uses a subset.
var Categories = []string{
	"people", "communication", "business", "education", "science", "nature", "weather", "food",
	"travel", "sports", "celebration", "technology", "health", "shapes", "emotions", "nordic",
	"break", "animals", "office", "arts", "games", "home",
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
	// SVG is the whole SVG document of an illustration.
	SVG string
}

// rawItem is an entry of icons.json or clipart.json: per language a
// [name, keywords] pair.
type rawItem struct {
	ID  string    `json:"id"`
	Cat string    `json:"cat"`
	D   string    `json:"d,omitempty"`
	En  [2]string `json:"en"`
	Sv  [2]string `json:"sv"`
	Nb  [2]string `json:"nb"`
	Da  [2]string `json:"da"`
	Fi  [2]string `json:"fi"`
}

type library struct {
	icons, clipart []*Item
	byKey          map[string]*Item
	err            error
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
			it := &Item{Kind: kind, ID: r.ID, Category: r.Cat, Path: r.D, Names: map[string]string{}, Keywords: map[string]string{}}
			for lang, nk := range map[string][2]string{"en": r.En, "sv": r.Sv, "nb": r.Nb, "da": r.Da, "fi": r.Fi} {
				it.Names[lang], it.Keywords[lang] = nk[0], nk[1]
			}
			if kind == KindClipart {
				svg, err := files.ReadFile("clipart/" + r.ID + ".svg")
				if err != nil {
					l.err = fmt.Errorf("art: clipart %q has no SVG file", r.ID)
					continue
				}
				it.SVG = string(svg)
			}
			l.byKey[kind+":"+r.ID] = it
			out = append(out, it)
		}
		return out
	}
	l.icons = read(KindIcon, "icons.json")
	l.clipart = read(KindClipart, "clipart.json")
	return l
}

// Icons returns every icon in library order.
func Icons() []*Item { return load().icons }

// Clipart returns every illustration in library order.
func Clipart() []*Item { return load().clipart }

// Lookup returns the item of a kind and id, or nil.
func Lookup(kind, id string) *Item { return load().byKey[kind+":"+id] }

// Err reports a problem loading the embedded library (tests only: the
// files are fixed at build time).
func Err() error { return load().err }

// IDs returns the sorted ids of a kind (for documentation and tests).
func IDs(kind string) []string {
	var src []*Item
	if kind == KindIcon {
		src = Icons()
	} else {
		src = Clipart()
	}
	out := make([]string, len(src))
	for i, it := range src {
		out[i] = it.ID
	}
	sort.Strings(out)
	return out
}
