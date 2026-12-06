package art

import (
	"bytes"
	"encoding/xml"
	"errors"
	"image/png"
	"io"
	"regexp"
	"strings"
	"testing"
)

var testPalette = Palette{Primary: "#3B5BDB", Accent: "#e8590c", Text: "#14142b", Muted: "#4e4b66", Surface: "#ffffff", Chart3: "#2f9e44", Chart4: "#f59f00"}

func TestLibraryContents(t *testing.T) {
	if err := Err(); err != nil {
		t.Fatal(err)
	}
	if n := len(Icons()); n < 350 {
		t.Errorf("%d icons, want at least 350", n)
	}
	if n := len(Clipart()); n < 100 {
		t.Errorf("%d illustrations, want at least 100", n)
	}
	cats := map[string]bool{}
	for _, c := range Categories {
		cats[c] = true
	}
	used := map[string]bool{}
	for _, it := range append(append([]*Item{}, Icons()...), Clipart()...) {
		if !idRe.MatchString(it.ID) || len(it.ID) > 40 {
			t.Errorf("bad id %q", it.ID)
		}
		if !cats[it.Category] {
			t.Errorf("%s: unknown category %q", it.ID, it.Category)
		}
		if it.Kind == KindIcon {
			used[it.Category] = true
		}
		for _, l := range Langs {
			if strings.TrimSpace(it.Names[l]) == "" || strings.TrimSpace(it.Keywords[l]) == "" {
				t.Errorf("%s:%s has no name or keywords in %s", it.Kind, it.ID, l)
			}
		}
		if Lookup(it.Kind, it.ID) != it {
			t.Errorf("lookup %s:%s", it.Kind, it.ID)
		}
	}
	for _, c := range Categories {
		if !used[c] {
			t.Errorf("no icons in category %s", c)
		}
	}
	// Breaks have their own icons and illustrations.
	breaks := map[string]int{}
	for _, it := range append(append([]*Item{}, Icons()...), Clipart()...) {
		if it.Category == "break" {
			breaks[it.Kind]++
		}
	}
	if breaks[KindIcon] < 10 || breaks[KindClipart] < 6 {
		t.Errorf("break pictures: %v", breaks)
	}
	if Lookup(KindIcon, "no-such-icon") != nil {
		t.Error("unknown id found")
	}
	ids := IDs(KindIcon)
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			t.Errorf("duplicate icon id %q", id)
		}
		seen[id] = true
	}
	if len(IDs(KindClipart)) != len(Clipart()) {
		t.Error("clipart ids")
	}
}

func TestParseRef(t *testing.T) {
	good := map[string]Ref{
		"icon:rocket":                        {KindIcon, "rocket", "primary", "m"},
		"icon:rocket?color=accent":           {KindIcon, "rocket", "accent", "m"},
		"icon:rocket?color=1f6feb&size=l":    {KindIcon, "rocket", "1f6feb", "l"},
		"icon:arrow-up?size=s":               {KindIcon, "arrow-up", "primary", "s"},
		"clipart:team-highfive":              {KindClipart, "team-highfive", "", "m"},
		"clipart:team-highfive?size=l":       {KindClipart, "team-highfive", "", "l"},
		"anim:confetti":                      {KindAnim, "confetti", "", "m"},
		"anim:hourglass-flip?size=s":         {KindAnim, "hourglass-flip", "", "s"},
		"avatar:person-hijab":                {KindAvatar, "person-hijab", "", "m"},
		"avatar:robot?size=l":                {KindAvatar, "robot", "", "l"},
		"emoji:1f389":                        {KindEmoji, "1f389", "", "m"},
		"emoji:2764-fe0f?size=s":             {KindEmoji, "2764-fe0f", "", "s"},
		"icon:face-happy?color=muted&size=s": {KindIcon, "face-happy", "muted", "s"},
	}
	for s, want := range good {
		r, ok := ParseRef(s)
		if !ok || r != want {
			t.Errorf("ParseRef(%q) = %+v %v, want %+v", s, r, ok, want)
		}
		if r.String() != s {
			t.Errorf("String() = %q, want %q", r.String(), s)
		}
		if !IsRef(s) || !ValidRef(s) {
			t.Errorf("%q should be valid", s)
		}
	}
	bad := []string{
		"", "icon:", "icon:Rocket", "icon:rocket?", "icon:rocket?color=primary", "icon:rocket?size=m",
		"icon:rocket?color=red", "icon:rocket?color=1F6FEB", "icon:rocket?color=#1f6feb", "icon:rocket?size=xl",
		"icon:rocket?size=l&color=accent", "icon:rocket?color=accent&color=text", "icon:rocket?size=l&size=s",
		"icon:rocket?foo=1", "icon:rocket?color", "clipart:sun?color=accent", "image:rocket", "icon:-rocket",
		"icon:rock--et", "icon:rocket/../x", "icon:" + strings.Repeat("a", 41), "icon:a?" + strings.Repeat("x", 80),
		"https://example.org/x.png", "/media/abc", "icon:rocket&size=l", "javascript:alert(1)",
		"anim:confetti?color=accent", "avatar:robot?color=text", "emoji:1f389?color=accent", "emoji:1F389", "emoji:U+1F389",
		"emoji:1f389-", "anim:", "avatar:Robot", "emojis:1f389", "Anim:confetti", "emoji:🎉", "emoji:x", "emoji:d800", "emoji:110000", "emoji:1",
	}
	for _, s := range bad {
		if _, ok := ParseRef(s); ok {
			t.Errorf("ParseRef(%q) accepted", s)
		}
		if ValidRef(s) {
			t.Errorf("ValidRef(%q) accepted", s)
		}
	}
	if ValidRef("icon:no-such-icon") || ValidRef("clipart:rocket") || ValidRef("anim:rocket") || ValidRef("avatar:no-one") ||
		ValidRef("emoji:1f60") || ValidRef("emoji:41") || ValidRef("emoji:1f600-1f600") {
		t.Error("unknown items must not validate")
	}
	if !IsRef("icon:whatever") || IsRef("/media/x") || !IsRef("anim:x") || !IsRef("avatar:x") || !IsRef("emoji:x") || IsRef("emojis:x") || IsRef("anim") {
		t.Error("IsRef")
	}
	if (Ref{Kind: KindIcon, ID: "x"}).String() != "icon:x" {
		t.Error("empty colour and size use the defaults")
	}
}

func TestPaletteColor(t *testing.T) {
	p := testPalette
	for tok, want := range map[string]string{"primary": "#3b5bdb", "accent": "#e8590c", "text": "#14142b", "muted": "#4e4b66", "1f6feb": "#1f6feb", "nope": "#3b5bdb"} {
		if got := p.Color(tok); got != want {
			t.Errorf("Color(%s) = %s, want %s", tok, got, want)
		}
	}
	v := p.vars()
	if v["art-1"] != "#3b5bdb" || v["art-2"] != "#e8590c" || v["art-soft"] != "#d8def8" || v["art-3"] != "#2f9e44" {
		t.Errorf("vars %v", v)
	}
	if v := (Palette{Primary: "bad"}).vars(); len(v) != 0 {
		t.Errorf("invalid colours must be skipped: %v", v)
	}
	if got := resolve(`fill="var(--art-1,#000000)" stroke="var(--art-leaf,#40A060)"`, map[string]string{"art-1": "#123456"}); got != `fill="#123456" stroke="#40a060"` {
		t.Errorf("resolve: %s", got)
	}
}

func TestRenderEverything(t *testing.T) {
	for _, it := range append(append(append(append([]*Item{}, Icons()...), Clipart()...), Avatars()...), Anims()...) {
		r := Ref{Kind: it.Kind, ID: it.ID, Color: "accent", Size: DefaultSize}
		doc, err := SVG(r, testPalette)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(doc), "var(") {
			t.Errorf("%s: unresolved custom property", it.ID)
		}
		img, err := Render(r, testPalette, 32)
		if err != nil {
			t.Fatalf("%s: %v", it.ID, err)
		}
		// Something is drawn.
		var ink int
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] > 0 {
				ink++
			}
		}
		if ink < 20 {
			t.Errorf("%s:%s draws almost nothing", it.Kind, it.ID)
		}
	}
	icon, _ := SVG(Ref{Kind: KindIcon, ID: "rocket", Color: "1f6feb"}, testPalette)
	if !strings.Contains(string(icon), `stroke="#1f6feb"`) {
		t.Errorf("icon colour: %s", icon)
	}
	data, err := PNG(Ref{Kind: KindClipart, ID: "sauna"}, testPalette, 64)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds().Dx() != 64 {
		t.Fatalf("png: %v", err)
	}
	if _, err := PNG(Ref{Kind: KindIcon, ID: "rocket"}, testPalette, 0); err == nil {
		t.Error("size 0 accepted")
	}
	if _, err := Render(Ref{Kind: KindIcon, ID: "rocket"}, testPalette, MaxPixels+1); err == nil {
		t.Error("oversized accepted")
	}
	if _, err := SVG(Ref{Kind: KindIcon, ID: "nope"}, testPalette); !errors.Is(err, ErrUnknown) {
		t.Errorf("unknown: %v", err)
	}
	if _, err := PNG(Ref{Kind: KindIcon, ID: "nope"}, testPalette, 8); err == nil {
		t.Error("unknown rendered")
	}
}

var (
	allowedElems = map[string]bool{"svg": true, "g": true, "path": true, "circle": true, "ellipse": true, "rect": true, "line": true, "polyline": true, "polygon": true}
	allowedAttrs = map[string]bool{
		"xmlns": true, "viewBox": true, "d": true, "cx": true, "cy": true, "r": true, "rx": true, "ry": true, "x": true, "y": true,
		"width": true, "height": true, "x1": true, "y1": true, "x2": true, "y2": true, "points": true, "fill": true, "stroke": true,
		"stroke-width": true, "stroke-linecap": true, "stroke-linejoin": true, "opacity": true,
	}
	colorVal = regexp.MustCompile(`^(none|var\(--art-[a-z0-9-]+,#[0-9a-f]{6}\))$`)
	varVal   = regexp.MustCompile(`var\(--(art-[a-z0-9-]+),(#[0-9a-f]{6})\)`)
)

// TestClipartSubset checks that every illustration is plain, safe SVG in
// the subset the renderers understand: no scripts, styles, links, images,
// foreign objects, event handlers or external references, every colour a
// custom property with a fallback, and the same fallback for a property in
// every file.
func TestClipartSubset(t *testing.T) {
	fallback := map[string]string{}
	var drawn []*Item
	for _, it := range append(append(append([]*Item{}, Clipart()...), Avatars()...), Anims()...) {
		if it.SVG != "" {
			drawn = append(drawn, it)
		}
	}
	if len(drawn) < len(Clipart())+len(Avatars())+1 {
		t.Fatalf("only %d drawn pictures", len(drawn))
	}
	for _, it := range drawn {
		dec := xml.NewDecoder(strings.NewReader(it.SVG))
		depth := 0
		for {
			tok, err := dec.Token()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("%s: %v", it.ID, err)
			}
			switch x := tok.(type) {
			case xml.StartElement:
				if !allowedElems[x.Name.Local] || (x.Name.Space != "" && x.Name.Space != "http://www.w3.org/2000/svg") {
					t.Errorf("%s: element %s", it.ID, x.Name.Local)
				}
				if (depth == 0) != (x.Name.Local == "svg") {
					t.Errorf("%s: svg must be the root and only the root", it.ID)
				}
				depth++
				attrs := map[string]string{}
				for _, a := range x.Attr {
					attrs[a.Name.Local] = a.Value
					if !allowedAttrs[a.Name.Local] || (a.Name.Space != "" && a.Name.Local != "xmlns") {
						t.Errorf("%s: attribute %s:%s", it.ID, a.Name.Space, a.Name.Local)
					}
					if a.Name.Local == "fill" || a.Name.Local == "stroke" {
						if !colorVal.MatchString(a.Value) {
							t.Errorf("%s: colour %q", it.ID, a.Value)
						}
						if m := varVal.FindStringSubmatch(a.Value); m != nil {
							if f, ok := fallback[m[1]]; ok && f != m[2] {
								t.Errorf("%s: --%s falls back to %s here and %s elsewhere", it.ID, m[1], m[2], f)
							}
							fallback[m[1]] = m[2]
						}
					}
				}
				if x.Name.Local == "svg" {
					if attrs["viewBox"] != "0 0 120 120" || attrs["stroke-linecap"] != "round" || attrs["stroke-linejoin"] != "round" {
						t.Errorf("%s: root must be 120×120 with round caps and joins", it.ID)
					}
				} else if x.Name.Local != "g" && x.Name.Local != "line" {
					if _, ok := attrs["fill"]; !ok {
						t.Errorf("%s: %s without fill", it.ID, x.Name.Local)
					}
				}
			case xml.EndElement:
				depth--
			case xml.CharData:
				if strings.TrimSpace(string(x)) != "" {
					t.Errorf("%s: text content", it.ID)
				}
			case xml.ProcInst, xml.Directive:
				t.Errorf("%s: processing instruction or directive", it.ID)
			}
		}
		for _, bad := range []string{"<script", "href", "url(", "javascript", "<style", "on", "<!ENTITY"} {
			if bad == "on" {
				if regexp.MustCompile(`\son[a-z]+=`).MatchString(it.SVG) {
					t.Errorf("%s: event handler", it.ID)
				}
				continue
			}
			if strings.Contains(strings.ToLower(it.SVG), bad) {
				t.Errorf("%s: contains %s", it.ID, bad)
			}
		}
	}
	for _, it := range Icons() {
		if _, _, err := parsePath(it.Path); err != nil {
			t.Errorf("icon %s: %v", it.ID, err)
		}
		if strings.ContainsAny(it.Path, `"<>&'`) {
			t.Errorf("icon %s: unsafe characters in path", it.ID)
		}
	}
}

func TestRasterizerEdges(t *testing.T) {
	ok := func(doc string) {
		t.Helper()
		if _, err := rasterize([]byte(doc), 16); err != nil {
			t.Errorf("%s: %v", doc, err)
		}
	}
	fail := func(doc string) {
		t.Helper()
		if _, err := rasterize([]byte(doc), 16); err == nil {
			t.Errorf("accepted %s", doc)
		}
	}
	svg := func(body string) string {
		return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">` + body + `</svg>`
	}
	ok(svg(`<g fill="#ff0000" opacity="0.5"><rect x="2" y="2" width="8" height="6"/><rect x="2" y="2" width="8" height="8" rx="2"/><ellipse cx="12" cy="12" rx="4" ry="2"/></g>`))
	ok(svg(`<path d="M2 2L10 10H4V4h2v2l1 1C8 8 9 9 10 10S12 12 13 13c1 1 2 2 3 3Q17 17 18 18T20 20q1 1 2 2t1 1A4 4 0 0 1 2 2a3 4 30 1 0 2 2ZM5 5l1 1zm1 1 1 1" fill="none" stroke="#000000" stroke-width="2"/>`))
	ok(svg(`<path d="M1 1 2 2 3 1Z L5 5" stroke="#000000" fill="none"/><polyline points="1,1 5,5 9,1" stroke="#000000" fill="none"/><polygon points="1,1 5,5 9,1"/><line x1="1" y1="1" x2="1" y2="1" stroke="#000000"/>`))
	ok(svg(`<path d="M2 2a0 0 0 0 1 4 4M6 6a4 4 0 0 1 6 6" fill="none" stroke="#000000"/>`))
	fail(`<rect width="2" height="2"/>`)
	fail(``)
	fail(`<svg viewBox="0 0 24 12"></svg>`)
	fail(svg(`<text>hi</text>`))
	fail(svg(`<rect fill="red" width="2" height="2"/>`))
	fail(svg(`<rect stroke="url(#x)" width="2" height="2"/>`))
	fail(svg(`<rect stroke-width="wide" width="2" height="2"/>`))
	fail(svg(`<rect opacity="half" width="2" height="2"/>`))
	fail(svg(`<polygon points="1,1 2"/>`))
	fail(svg(`<path d="L2 2"/>`))
	fail(svg(`<path d="M2"/>`))
	fail(svg(`<path d="M2 2 #"/>`))
	fail(svg(`<path d="M2 2A1 1 0 2 1 4 4"/>`))
	fail(svg(`<path d="M2 2A1 1 0 1 1 4"/>`))
	fail(svg(`<path d="M2 2A1 1"/>`))
	fail(svg(`<path d="M2 2A1 1 0 1"/>`))
	fail(svg(`<path d="M2 2L1"/>`))
	fail(svg(`<path d="M2 2H"/>`))
	fail(svg(`<path d="M2 2V"/>`))
	fail(svg(`<path d="M2 2C1 1"/>`))
	fail(svg(`<path d="M2 2S1 1"/>`))
	fail(svg(`<path d="M2 2Q1 1"/>`))
	fail(svg(`<path d="M2 2T1"/>`))
	fail(svg(`<rect width="2" height="2"`))
	if mix("#ffffff", "#000000", 0.5) != "#808080" {
		t.Error("mix")
	}
	if arc(pt{1, 1}, pt{1, 1}, 2, 2, 0, false, true) != nil {
		t.Error("zero-length arc")
	}
}

// References come from user documents: parsing never panics, and anything
// accepted is canonical (formats back to the same string).
func FuzzParseRef(f *testing.F) {
	for _, s := range []string{"icon:rocket", "icon:rocket?color=accent&size=l", "clipart:sun?size=s", "icon:a?color=00ff00", "icon:?", "clipart:x?color=text"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		r, ok := ParseRef(s)
		if !ok {
			return
		}
		if r.String() != s {
			t.Fatalf("%q accepted but formats as %q", s, r.String())
		}
		_ = ValidRef(s)
	})
}

func TestOtherKinds(t *testing.T) {
	for _, k := range []struct {
		kind string
		min  int
	}{{KindAnim, 30}, {KindAvatar, 110}, {KindEmoji, 300}} {
		items := ItemsOf(k.kind)
		if len(items) < k.min {
			t.Errorf("%d %s items, want at least %d", len(items), k.kind, k.min)
		}
		used := map[string]bool{}
		seen := map[string]bool{}
		for _, it := range items {
			if it.Kind != k.kind || seen[it.ID] || !idRe.MatchString(it.ID) || len(it.ID) > 40 {
				t.Errorf("bad or duplicate %s id %q", k.kind, it.ID)
			}
			seen[it.ID] = true
			if !oneOf(it.Category, CategoriesOf(k.kind)) {
				t.Errorf("%s:%s: unknown category %q", it.Kind, it.ID, it.Category)
			}
			used[it.Category] = true
			for _, l := range Langs {
				if strings.TrimSpace(it.Names[l]) == "" || strings.TrimSpace(it.Keywords[l]) == "" {
					t.Errorf("%s:%s has no name or keywords in %s", it.Kind, it.ID, l)
				}
			}
			ref := it.Kind + ":" + it.ID
			if !ValidRef(ref) || Lookup(it.Kind, it.ID) != it {
				t.Errorf("%s does not validate", ref)
			}
		}
		for _, c := range CategoriesOf(k.kind) {
			if !used[c] {
				t.Errorf("no %s items in category %s", k.kind, c)
			}
		}
		if len(IDs(k.kind)) != len(items) {
			t.Errorf("IDs(%s)", k.kind)
		}
	}
	if ItemsOf("nope") != nil || CategoriesOf(KindIcon)[0] != Categories[0] {
		t.Error("ItemsOf or CategoriesOf")
	}
	// Animations move an existing still picture (or their own) with a
	// known motion; tracing needs strokes.
	own := 0
	for _, it := range Anims() {
		if !oneOf(it.Motion, Motions) {
			t.Errorf("anim:%s: unknown motion %q", it.ID, it.Motion)
		}
		if it.Base == "" {
			own++
			if it.SVG == "" || !strings.Contains(it.SVG, "<g>") {
				t.Errorf("anim:%s needs its own picture with groups", it.ID)
			}
			continue
		}
		r, ok := ParseRef(it.Base)
		if !ok || r.String() != it.Base || r.Kind == KindAnim || r.Kind == KindEmoji || r.Item() == nil {
			t.Errorf("anim:%s: bad base %q", it.ID, it.Base)
		}
		if (it.Motion == "draw" || it.Motion == "ring" || strings.HasPrefix(it.Motion, "stagger-")) && r.Kind != KindIcon {
			t.Errorf("anim:%s: %s needs an icon or its own picture", it.ID, it.Motion)
		}
	}
	if own == 0 {
		t.Error("no animation with its own picture")
	}
	for _, it := range Emoji() {
		if it.Char == "" || EmojiText(it.ID) != it.Char {
			t.Errorf("emoji:%s has no text", it.ID)
		}
	}
	for _, bad := range []string{"", "x", "1", "zz", "1f600-", "110000", "d800", "1234567"} {
		if EmojiText(bad) != "" {
			t.Errorf("EmojiText(%q) accepted", bad)
		}
	}
	if EmojiText("2764-fe0f") != "\u2764\ufe0f" {
		t.Error("EmojiText")
	}
}

func TestPlacesAndStills(t *testing.T) {
	cases := []struct {
		ref                        string
		slide, board, option, logo bool
	}{
		{"icon:rocket", true, true, true, true},
		{"clipart:sauna", true, true, true, true},
		{"avatar:robot", true, true, true, true},
		{"emoji:1f389", true, true, true, false},
		{"anim:confetti", true, false, false, false},
		{"anim:nope", false, false, false, false},
		{"/media/x", false, false, false, false},
	}
	for _, c := range cases {
		for place, want := range map[string]bool{PlaceSlide: c.slide, PlaceBoard: c.board, PlaceOption: c.option, PlaceLogo: c.logo} {
			if ValidRefIn(c.ref, place) != want {
				t.Errorf("ValidRefIn(%q, %s) = %v", c.ref, place, !want)
			}
		}
	}
	if AllowedIn(KindIcon, "elsewhere") {
		t.Error("unknown place")
	}
	// The still picture of an animation is its base, drawn like the base.
	a, _ := SVG(Ref{Kind: KindAnim, ID: "hourglass-flip", Size: "m"}, testPalette)
	b, _ := SVG(Ref{Kind: KindIcon, ID: "hourglass", Color: DefaultColor, Size: "m"}, testPalette)
	if string(a) != string(b) {
		t.Errorf("animation still %s", a)
	}
	own, err := SVG(Ref{Kind: KindAnim, ID: "confetti", Size: "m"}, testPalette)
	if err != nil || strings.Contains(string(own), "var(") || !strings.Contains(string(own), "<g>") {
		t.Errorf("own animation still: %v %s", err, own)
	}
	e, err := SVG(Ref{Kind: KindEmoji, ID: "1f389", Size: "m"}, testPalette)
	if err != nil || !strings.Contains(string(e), "\U0001f389") || !strings.Contains(string(e), "<text") {
		t.Errorf("emoji svg: %v %s", err, e)
	}
	if _, err := PNG(Ref{Kind: KindEmoji, ID: "1f389"}, testPalette, 32); !errors.Is(err, ErrNoRaster) {
		t.Errorf("emoji png: %v", err)
	}
	if _, err := PNG(Ref{Kind: KindAvatar, ID: "person-hijab"}, testPalette, 32); err != nil {
		t.Error(err)
	}
}
