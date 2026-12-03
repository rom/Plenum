// Package collab implements collaborative editing of presentations: the
// slide-level merge of concurrent edits (this file) and the presence and
// soft-lock hub for editors who have a presentation open (hub.go).
//
// The merge is a three-way check without server-side history. Every part
// of a presentation (each slide, the "settings" part and the slide order)
// carries a stamp with the revision that last changed it
// (model.CollabMeta). A client sends only the parts it changed, each with
// the stamp revision it based the change on. If the part's current stamp
// is newer, somebody else changed it in the meantime: that part is a
// conflict and keeps the stored version. Everything else merges.
package collab

import (
	"encoding/json"
	"fmt"

	"github.com/rom/plenum/internal/model"
)

// SlidePatch is a changed or added slide. Base is the stamp revision of
// the slide the change is based on; 0 means the slide is new.
type SlidePatch struct {
	Base  int64       `json:"base"`
	Slide model.Slide `json:"slide"`
}

// Deletion removes a slide that was at stamp revision Base.
type Deletion struct {
	ID   string `json:"id"`
	Base int64  `json:"base"`
}

// SettingsPatch replaces the title, settings and archived flag.
type SettingsPatch struct {
	Base     int64          `json:"base"`
	Title    string         `json:"title"`
	Settings model.Settings `json:"settings"`
	Archived bool           `json:"archived"`
}

// OrderPatch is the slide order the client wants (ids it knows about).
type OrderPatch struct {
	Base int64    `json:"base"`
	IDs  []string `json:"ids"`
}

// Patch is a slide-level change set from one editor.
type Patch struct {
	// Revision is the presentation revision the client last saw
	// (informational; the per-part bases decide conflicts).
	Revision int64          `json:"revision"`
	Settings *SettingsPatch `json:"settings,omitempty"`
	Slides   []SlidePatch   `json:"slides,omitempty"`
	Deleted  []Deletion     `json:"deleted,omitempty"`
	Order    *OrderPatch    `json:"order,omitempty"`
}

// Conflict reasons.
const (
	// ReasonEdited: both changed the same slide (or the settings).
	ReasonEdited = "edited"
	// ReasonDeleted: the client edited a slide somebody else deleted.
	ReasonDeleted = "deleted"
	// ReasonEditedDeleted: the client deleted a slide somebody else edited.
	ReasonEditedDeleted = "edited_deleted"
)

// Conflict is a part of a patch that was not applied because somebody
// else changed the same part since the client's base.
type Conflict struct {
	Kind    string `json:"kind"` // "slide" or "settings"
	SlideID string `json:"slide_id,omitempty"`
	Reason  string `json:"reason"`
	// By is the user who made the competing change ("" if unknown) and Rev
	// its stamp revision: a client that wants to keep its own version
	// re-sends it with Rev as the base.
	By   string `json:"by,omitempty"`
	Rev  int64  `json:"rev"`
	Name string `json:"by_name,omitempty"`
	// Theirs is the stored slide (nil when they deleted it).
	Theirs *model.Slide `json:"theirs,omitempty"`
}

// Limits for one patch.
const maxPatchItems = model.MaxSlides

func verr(field, format string, a ...any) error {
	return &model.ValidationError{Field: field, Message: fmt.Sprintf(format, a...)}
}

// Clone deep-copies a presentation.
func Clone(p *model.Presentation) *model.Presentation {
	b, err := json.Marshal(p)
	if err != nil {
		panic(err) // presentations are JSON-safe
	}
	var c model.Presentation
	if err := json.Unmarshal(b, &c); err != nil {
		panic(err)
	}
	if c.Slides == nil {
		c.Slides = []model.Slide{}
	}
	return &c
}

// Validate checks the shape of a patch (sizes, ids, duplicates) before
// it is applied.
func (p *Patch) Validate() error {
	if len(p.Slides) > maxPatchItems {
		return verr("slides", "at most %d slides", maxPatchItems)
	}
	if len(p.Deleted) > maxPatchItems {
		return verr("deleted", "at most %d slides", maxPatchItems)
	}
	if p.Order != nil && len(p.Order.IDs) > 2*maxPatchItems {
		return verr("order", "too many ids")
	}
	seen := map[string]bool{}
	for i, s := range p.Slides {
		if !model.ValidID(s.Slide.ID) {
			return verr(fmt.Sprintf("slides[%d].slide.id", i), "invalid id")
		}
		if seen[s.Slide.ID] {
			return verr(fmt.Sprintf("slides[%d].slide.id", i), "duplicate id")
		}
		seen[s.Slide.ID] = true
	}
	for i, d := range p.Deleted {
		if !model.ValidID(d.ID) || seen[d.ID] {
			return verr(fmt.Sprintf("deleted[%d].id", i), "invalid or duplicate id")
		}
		seen[d.ID] = true
	}
	if p.Order != nil {
		for i, id := range p.Order.IDs {
			if !model.ValidID(id) {
				return verr(fmt.Sprintf("order.ids[%d]", i), "invalid id")
			}
		}
	}
	return nil
}

// Empty reports whether the patch changes nothing.
func (p *Patch) Empty() bool {
	return p.Settings == nil && len(p.Slides) == 0 && len(p.Deleted) == 0 && p.Order == nil
}

// Apply merges patch p into a copy of cur. It returns the merged
// presentation (not yet normalised or stamped) and the parts that
// conflicted, which keep the stored version. cur is not modified.
func Apply(cur *model.Presentation, p Patch) (*model.Presentation, []Conflict, error) {
	if err := p.Validate(); err != nil {
		return nil, nil, err
	}
	next := Clone(cur)
	meta := cur.Collab
	var conflicts []Conflict
	if p.Settings != nil {
		if st := metaSettings(meta); st.Rev > p.Settings.Base {
			conflicts = append(conflicts, Conflict{Kind: "settings", Reason: ReasonEdited, By: st.By, Rev: st.Rev})
		} else {
			next.Title, next.Settings, next.Archived = p.Settings.Title, p.Settings.Settings, p.Settings.Archived
		}
	}
	index := map[string]int{}
	for i, s := range next.Slides {
		index[s.ID] = i
	}
	deleted := map[string]bool{}
	for _, d := range p.Deleted {
		i, ok := index[d.ID]
		if !ok {
			continue // already gone
		}
		if st := meta.SlideStamp(d.ID); st.Rev > d.Base {
			theirs := cur.Slides[i]
			conflicts = append(conflicts, Conflict{Kind: "slide", SlideID: d.ID, Reason: ReasonEditedDeleted, By: st.By, Rev: st.Rev, Theirs: &theirs})
			continue
		}
		deleted[d.ID] = true
	}
	var added []model.Slide
	for _, sp := range p.Slides {
		id := sp.Slide.ID
		i, ok := index[id]
		switch {
		case ok:
			if st := meta.SlideStamp(id); st.Rev > sp.Base {
				theirs := cur.Slides[i]
				conflicts = append(conflicts, Conflict{Kind: "slide", SlideID: id, Reason: ReasonEdited, By: st.By, Rev: st.Rev, Theirs: &theirs})
				continue
			}
			next.Slides[i] = sp.Slide
		case sp.Base > 0:
			// The client edited a slide that existed at its base but has
			// been deleted since. The order stamp names the last
			// structural change, the best guess at who deleted it.
			st := metaOrder(meta)
			conflicts = append(conflicts, Conflict{Kind: "slide", SlideID: id, Reason: ReasonDeleted, By: st.By, Rev: 0})
		default:
			added = append(added, sp.Slide)
		}
	}
	next.Slides = order(next.Slides, deleted, added, p.Order)
	return next, conflicts, nil
}

func metaSettings(m *model.CollabMeta) model.Stamp {
	if m == nil {
		return model.Stamp{}
	}
	return m.Settings
}

func metaOrder(m *model.CollabMeta) model.Stamp {
	if m == nil {
		return model.Stamp{}
	}
	return m.Order
}

// order builds the final slide sequence: the stored slides minus deleted
// ones plus added ones, arranged by the client's order where it has one.
// Slides the client's order does not mention (added by somebody else, or
// kept because a deletion conflicted) are placed after their stored
// predecessor; new slides it does not mention go last.
func order(stored []model.Slide, deleted map[string]bool, added []model.Slide, op *OrderPatch) []model.Slide {
	byID := map[string]model.Slide{}
	var serverIDs []string
	for _, s := range stored {
		if deleted[s.ID] {
			continue
		}
		byID[s.ID] = s
		serverIDs = append(serverIDs, s.ID)
	}
	var addedIDs []string
	for _, s := range added {
		byID[s.ID] = s
		addedIDs = append(addedIDs, s.ID)
	}
	var result []string
	in := map[string]bool{}
	if op != nil {
		for _, id := range op.IDs {
			if _, ok := byID[id]; ok && !in[id] {
				result = append(result, id)
				in[id] = true
			}
		}
	}
	// Stored slides the order does not mention go after their predecessor.
	for i, id := range serverIDs {
		if in[id] {
			continue
		}
		pos := 0
		for j := i - 1; j >= 0; j-- {
			if k := indexOf(result, serverIDs[j]); k >= 0 {
				pos = k + 1
				break
			}
		}
		result = append(result, "")
		copy(result[pos+1:], result[pos:])
		result[pos] = id
		in[id] = true
	}
	for _, id := range addedIDs {
		if !in[id] {
			result = append(result, id)
			in[id] = true
		}
	}
	out := make([]model.Slide, 0, len(result))
	for _, id := range result {
		out = append(out, byID[id])
	}
	return out
}

func indexOf(list []string, id string) int {
	for i, x := range list {
		if x == id {
			return i
		}
	}
	return -1
}

// Changes describes what a save changed.
type Changes struct {
	Slides   []string `json:"slides"`
	Deleted  []string `json:"deleted"`
	Settings bool     `json:"settings"`
	Order    bool     `json:"order"`
}

// Any reports whether anything changed.
func (c Changes) Any() bool {
	return len(c.Slides) > 0 || len(c.Deleted) > 0 || c.Settings || c.Order
}

// Stamp compares next (normalised) with prev and stamps every part that
// differs with revision rev and user by. It sets next.Collab and returns
// what changed.
func Stamp(prev, next *model.Presentation, rev int64, by string) Changes {
	meta := &model.CollabMeta{Slides: map[string]model.Stamp{}}
	if prev.Collab != nil {
		meta.Settings, meta.Order = prev.Collab.Settings, prev.Collab.Order
		for id, st := range prev.Collab.Slides {
			meta.Slides[id] = st
		}
	}
	ch := Changes{Slides: []string{}, Deleted: []string{}}
	before := map[string]string{}
	var prevIDs []string
	for _, s := range prev.Slides {
		before[s.ID] = mustJSON(s)
		prevIDs = append(prevIDs, s.ID)
	}
	var nextIDs []string
	present := map[string]bool{}
	for _, s := range next.Slides {
		nextIDs = append(nextIDs, s.ID)
		present[s.ID] = true
		if before[s.ID] != mustJSON(s) {
			meta.Slides[s.ID] = model.Stamp{Rev: rev, By: by}
			ch.Slides = append(ch.Slides, s.ID)
		}
	}
	for _, id := range prevIDs {
		if !present[id] {
			ch.Deleted = append(ch.Deleted, id)
		}
	}
	for id := range meta.Slides {
		if !present[id] {
			delete(meta.Slides, id)
		}
	}
	if prev.Title != next.Title || prev.Archived != next.Archived || mustJSON(prev.Settings) != mustJSON(next.Settings) {
		meta.Settings = model.Stamp{Rev: rev, By: by}
		ch.Settings = true
	}
	if !equalIDs(prevIDs, nextIDs) {
		meta.Order = model.Stamp{Rev: rev, By: by}
		ch.Order = true
	}
	next.Collab = meta
	return ch
}

func equalIDs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}
