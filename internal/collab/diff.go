package collab

import (
	"bytes"
	"encoding/json"
	"sort"

	"github.com/rom/plenum/internal/model"
)

// Comparing two versions of a presentation (version history): which
// slides were added, removed, changed or moved, and which settings
// changed. Slides are matched by id; a slide whose content is byte-for-byte
// the same JSON is unchanged.

// Kinds of slide differences.
const (
	DiffAdded   = "added"
	DiffRemoved = "removed"
	DiffChanged = "changed"
	DiffMoved   = "moved"
)

// DiffSummary counts the differences between two versions.
type DiffSummary struct {
	Added   int `json:"added"`
	Removed int `json:"removed"`
	Changed int `json:"changed"`
	// Moved counts slides whose place among the other slides changed
	// (a changed slide can be moved too).
	Moved    int  `json:"moved"`
	Settings bool `json:"settings"`
	Title    bool `json:"title"`
}

// Any reports whether there is any difference.
func (s DiffSummary) Any() bool {
	return s.Added+s.Removed+s.Changed+s.Moved > 0 || s.Settings || s.Title
}

// SlideDiff is one slide that differs. From and To are 1-based positions
// in the old and the new version (0 when the slide is not there).
type SlideDiff struct {
	Kind  string          `json:"kind"`
	ID    string          `json:"id"`
	Type  model.SlideType `json:"type"`
	Title string          `json:"title"`
	From  int             `json:"from"`
	To    int             `json:"to"`
	// Moved is set on a changed slide that also moved.
	Moved bool `json:"moved,omitempty"`
}

// Diff is the full comparison of two versions.
type Diff struct {
	Summary DiffSummary `json:"summary"`
	Slides  []SlideDiff `json:"slides"`
	// SettingKeys names the presentation settings that differ (JSON keys).
	SettingKeys []string `json:"setting_keys"`
	OldTitle    string   `json:"old_title"`
	NewTitle    string   `json:"new_title"`
}

// SlideJSON is the canonical encoding used to decide whether a slide
// changed.
func SlideJSON(s *model.Slide) []byte {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err) // slides are JSON-safe
	}
	return b
}

// Compare lists the differences from old to cur (title, settings and
// slides; collaboration stamps and ids of the presentation are ignored).
func Compare(old, cur *model.Presentation) Diff {
	d := Diff{Slides: []SlideDiff{}, SettingKeys: settingKeys(old.Settings, cur.Settings), OldTitle: old.Title, NewTitle: cur.Title}
	d.Summary.Title = old.Title != cur.Title
	d.Summary.Settings = len(d.SettingKeys) > 0
	oldPos := make(map[string]int, len(old.Slides))
	for i := range old.Slides {
		oldPos[old.Slides[i].ID] = i
	}
	curPos := make(map[string]int, len(cur.Slides))
	for i := range cur.Slides {
		curPos[cur.Slides[i].ID] = i
	}
	moved := movedIDs(old.Slides, cur.Slides, oldPos, curPos)
	for i := range cur.Slides {
		s := &cur.Slides[i]
		j, ok := oldPos[s.ID]
		sd := SlideDiff{ID: s.ID, Type: s.Type, Title: s.Title, To: i + 1}
		switch {
		case !ok:
			sd.Kind = DiffAdded
			d.Summary.Added++
		case !bytes.Equal(SlideJSON(&old.Slides[j]), SlideJSON(s)):
			sd.Kind, sd.From, sd.Moved = DiffChanged, j+1, moved[s.ID]
			d.Summary.Changed++
		case moved[s.ID]:
			sd.Kind, sd.From = DiffMoved, j+1
		default:
			continue
		}
		if moved[s.ID] {
			d.Summary.Moved++
		}
		d.Slides = append(d.Slides, sd)
	}
	for j := range old.Slides {
		s := &old.Slides[j]
		if _, ok := curPos[s.ID]; ok {
			continue
		}
		d.Slides = append(d.Slides, SlideDiff{Kind: DiffRemoved, ID: s.ID, Type: s.Type, Title: s.Title, From: j + 1})
		d.Summary.Removed++
	}
	return d
}

// movedIDs returns the slides kept in both versions that are not part of
// the longest common subsequence of their order: the fewest slides that
// explain the new order as moves.
func movedIDs(old, cur []model.Slide, oldPos, curPos map[string]int) map[string]bool {
	var a, b []string
	for i := range old {
		if _, ok := curPos[old[i].ID]; ok {
			a = append(a, old[i].ID)
		}
	}
	for i := range cur {
		if _, ok := oldPos[cur[i].ID]; ok {
			b = append(b, cur[i].ID)
		}
	}
	n, m := len(a), len(b)
	// lcs[i][j] is the LCS length of a[i:] and b[j:].
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	keep := map[string]bool{}
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case a[i] == b[j]:
			keep[a[i]] = true
			i++
			j++
		case lcs[i+1][j] >= lcs[i][j+1]:
			i++
		default:
			j++
		}
	}
	out := map[string]bool{}
	for _, id := range b {
		if !keep[id] {
			out[id] = true
		}
	}
	return out
}

// settingKeys lists the JSON keys of the settings that differ, sorted.
func settingKeys(a, b model.Settings) []string {
	ma, mb := settingsMap(a), settingsMap(b)
	out := []string{}
	for k, va := range ma {
		if vb, ok := mb[k]; !ok || !bytes.Equal(va, vb) {
			out = append(out, k)
		}
	}
	for k := range mb {
		if _, ok := ma[k]; !ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func settingsMap(s model.Settings) map[string]json.RawMessage {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	m := map[string]json.RawMessage{}
	if err := json.Unmarshal(b, &m); err != nil {
		panic(err)
	}
	return m
}
