package export

// Word cloud layout for reports. It follows the web app's layout
// (web/src/lib/wordcloud.ts): words sorted by count are placed along an
// Archimedean spiral from the centre, avoiding overlaps of their bounding
// boxes. Vertical words are rotated 90° counter-clockwise (read bottom to
// top) and take a rotated box. Which words are vertical depends only on
// the word, a seed (the slide id) and the slide's cloud layout, so the
// report shows the same orientation as the big screen.

import (
	"math"
	"unicode/utf16"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

// cloudWord is a placed word: centre, box size (after rotation), font
// size, orientation and palette index.
type cloudWord struct {
	Text     string
	Count    int
	X, Y     float64
	W, H     float64
	Size     float64
	Vertical bool
	Color    int
}

// fnv1a hashes the UTF-16 code units of s like the web app's hash().
func fnv1a(s string) uint32 {
	h := uint32(0x811c9dc5)
	for _, u := range utf16.Encode([]rune(s)) {
		h ^= uint32(u)
		h *= 0x01000193
	}
	return h
}

// verticalShare is the share of words drawn vertically for a layout.
func verticalShare(layout string) int {
	switch layout {
	case model.CloudHorizontal:
		return 0
	case model.CloudVertical:
		return 6
	}
	return 3 // mixed: about 30 %
}

// isVertical decides a word's orientation (out of ten hash buckets). The
// most frequent word always stays horizontal so the cloud stays easy to
// read.
func isVertical(text, seed, layout string, top bool) bool {
	share := verticalShare(layout)
	if share == 0 || top {
		return false
	}
	return int(fnv1a(seed+"\x00"+text)%10) < share
}

type cloudRect struct{ x0, y0, x1, y1 float64 }

func (a cloudRect) overlaps(b cloudRect) bool {
	return a.x0 < b.x1 && a.x1 > b.x0 && a.y0 < b.y1 && a.y1 > b.y0
}

// layoutCloud places words in a w × h area. Words that do not fit even
// after shrinking are returned as dropped.
func layoutCloud(words []live.WordCount, w, h float64, layout, seed string, measure func(string, float64) float64) ([]cloudWord, []string) {
	var placed []cloudWord
	var dropped []string
	if len(words) == 0 {
		return nil, nil
	}
	if w < 10 || h < 10 {
		for _, wd := range words {
			dropped = append(dropped, wd.Text)
		}
		return nil, dropped
	}
	maxC, minC := words[0].Count, words[0].Count
	for _, wd := range words {
		maxC, minC = max(maxC, wd.Count), min(minC, wd.Count)
	}
	maxF := math.Max(14, math.Min(46, h/4))
	minF := 10.0
	size := func(c int) float64 {
		if maxC <= minC {
			return (maxF + minF) / 2
		}
		return minF + (maxF-minF)*math.Sqrt(float64(c-minC)/float64(maxC-minC))
	}
	// Scale everything down when the words would not fit in ~45 % of the
	// area.
	const pad = 3.0
	area := 0.0
	for _, wd := range words {
		s := size(wd.Count)
		area += (math.Min(measure(wd.Text, s), math.Max(w, h)) + 2*pad) * (s*1.15 + 2*pad)
	}
	fit := math.Min(1, math.Sqrt(0.45*w*h/math.Max(1, area)))
	var rects []cloudRect
	free := func(r cloudRect) bool {
		if r.x0 < 0 || r.y0 < 0 || r.x1 > w || r.y1 > h {
			return false
		}
		for _, p := range rects {
			if p.overlaps(r) {
				return false
			}
		}
		return true
	}
	aspect := w / h
	maxR := math.Hypot(w, h) / 2
	for i, wd := range words {
		hs := fnv1a(wd.Text)
		vert := isVertical(wd.Text, seed, layout, i == 0)
		s := math.Max(7, size(wd.Count)*fit)
		done := false
		for shrink := 0; shrink < 4 && !done; shrink++ {
			tw, th := measure(wd.Text, s), s*1.15
			bw, bh := tw, th
			if vert {
				bw, bh = th, tw
			}
			start := float64(hs%360) * math.Pi / 180
			for t := 0.0; ; t += math.Min(0.35, 5/math.Max(1, 2*t)) {
				r := 2 * t
				if r > maxR {
					break
				}
				cx := w/2 + r*math.Cos(t+start)*math.Max(1, aspect*0.9)
				cy := h/2 + r*math.Sin(t+start)
				box := cloudRect{cx - bw/2 - pad, cy - bh/2 - pad, cx + bw/2 + pad, cy + bh/2 + pad}
				if free(box) {
					rects = append(rects, box)
					placed = append(placed, cloudWord{Text: wd.Text, Count: wd.Count, X: cx, Y: cy, W: bw, H: bh, Size: s, Vertical: vert, Color: i})
					done = true
					break
				}
			}
			if !done {
				s = math.Max(7, math.Floor(s*0.75))
			}
		}
		if !done {
			dropped = append(dropped, wd.Text)
		}
	}
	return placed, dropped
}
