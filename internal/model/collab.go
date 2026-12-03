package model

// Collaborative editing bookkeeping. Every saved change bumps a
// presentation's Revision; CollabMeta remembers, per part of the document,
// the revision that last changed it and who changed it. The server uses it
// to merge slide-level patches from several editors (internal/collab), and
// clients use it as the base of their next patch.

// Stamp records the revision that last changed a part of a presentation
// and the user who made that change.
type Stamp struct {
	Rev int64  `json:"rev"`
	By  string `json:"by,omitempty"`
}

// CollabMeta holds the stamps of a presentation's parts: every slide (by
// id), the "settings" part (title, settings and the archived flag) and
// the slide order.
type CollabMeta struct {
	Slides   map[string]Stamp `json:"slides,omitempty"`
	Settings Stamp            `json:"settings"`
	Order    Stamp            `json:"order"`
}

// SlideStamp returns the stamp of slide id (zero when never stamped).
func (c *CollabMeta) SlideStamp(id string) Stamp {
	if c == nil {
		return Stamp{}
	}
	return c.Slides[id]
}
