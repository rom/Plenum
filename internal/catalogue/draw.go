package catalogue

import (
	"fmt"

	"github.com/rom/plenum/internal/model"
)

// Candidate is a question that may be drawn: a slide of an item version.
type Candidate struct {
	ItemID  string
	Version int
	Index   int
	Slide   model.Slide
}

// Sample picks n candidates at random (all of them, shuffled, when there
// are fewer). intn returns a uniform integer in [0, n).
func Sample(c []Candidate, n int, intn func(int) int) []Candidate {
	out := append([]Candidate(nil), c...)
	for i := len(out) - 1; i > 0; i-- {
		j := intn(i + 1)
		out[i], out[j] = out[j], out[i]
	}
	if n < len(out) {
		out = out[:n]
	}
	return out
}

// PrepareSlide turns an item's slide into a slide of a presentation: a
// new id (or keep, when given), no skip logic, visible, and the source
// recorded. Option ids are kept, so results of the same question in
// different presentations line up in the statistics.
func PrepareSlide(sl model.Slide, item string, version, index int, keep string) model.Slide {
	sl.ID = keep
	if sl.ID == "" {
		sl.ID = model.NewID()
	}
	sl.Branching = nil
	sl.Hidden = false
	sl.Source = &model.SlideSource{Item: item, Version: version, Index: index}
	return sl
}

// ApplyDraw puts the drawn questions into p. Slides of earlier draws that
// were not drawn again are hidden (never deleted, so the results of
// earlier sessions keep their questions); a question drawn again keeps its
// slide id. The drawn slides form one block where the first earlier drawn
// slide was, or at the end (before a final leaderboard).
func ApplyDraw(p *model.Presentation, drawn []Candidate) error {
	chosen := map[string]model.Slide{}
	var block []string
	for _, c := range drawn {
		id := model.DrawnSlideID(c.ItemID, c.Index)
		sl := PrepareSlide(c.Slide, c.ItemID, c.Version, c.Index, id)
		sl.Source.Draw = true
		chosen[id] = sl
		block = append(block, id)
	}
	at := -1
	var keep, old []model.Slide
	for _, s := range p.Slides {
		if s.Source != nil && s.Source.Draw {
			if at < 0 {
				at = len(keep)
			}
			if _, again := chosen[s.ID]; !again {
				s.Hidden = true
				old = append(old, s)
			}
			continue
		}
		keep = append(keep, s)
	}
	if at < 0 {
		at = len(keep)
		if at > 0 && keep[at-1].Type == model.Leaderboard {
			at--
		}
	}
	total := len(keep) + len(block) + len(old)
	if total > model.MaxSlides {
		return &model.ValidationError{Field: "settings.draw.count", Message: fmt.Sprintf("the drawn questions would make more than %d slides", model.MaxSlides)}
	}
	out := make([]model.Slide, 0, total)
	out = append(out, keep[:at]...)
	for _, id := range block {
		out = append(out, chosen[id])
	}
	out = append(out, old...)
	out = append(out, keep[at:]...)
	p.Slides = out
	return nil
}
