package live

// Grouping of identical open text replies (open text answers, quadrant
// notes, prediction reflections): an answer that several participants
// sent is shown once with a count instead of once per participant. See
// wordgroup.ReplyKey for what counts as identical.
//
// Moderation stays per reply in the database, but acts on what the
// presenter sees: a group in the presenter view holds replies with the
// same key, the same area and the same status, and moderating it
// (entry_status with the group's id) changes every reply of that group
// at once (one atomic write). A reply sent later starts a new group in
// its own status (pending with pre-moderation, visible without) and joins
// the visible group once it is visible.

import (
	"sort"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/wordgroup"
)

// groupsReplies reports whether the text entries of a slide type are
// grouped.
func groupsReplies(t model.SlideType) bool {
	return t == model.OpenText || t == model.QuadrantNotes || t == model.Prediction
}

// replyKey returns the cached grouping key of e. Caller holds s.mu.
func (d *slideData) replyKey(e *store.Entry) string {
	if d.keys == nil {
		d.keys = map[string]string{}
	}
	k, ok := d.keys[e.ID]
	if !ok {
		k = wordgroup.ReplyKey(e.Body)
		d.keys[e.ID] = k
	}
	return k
}

type replyGroupKey struct{ area, status, key string }

func (d *slideData) groupKeyOf(e *store.Entry, audience bool) replyGroupKey {
	k := replyGroupKey{area: e.Tag, key: d.replyKey(e)}
	if !audience {
		k.status = e.Status
	}
	return k
}

// groupedEntries returns the grouped replies of a slide, most answered
// first, then most recently answered first, at most limit groups. Each
// group carries the id, text and area of its first reply, the number of
// different participants who gave it (a participant who sends the same
// answer twice counts once) and the time of its latest reply. Audience views see visible replies only.
// alias maps the id of every other reply of a group to the group's id.
// Caller holds s.mu.
func groupedEntries(d *slideData, audience bool, limit int) (views []EntryView, alias map[string]string) {
	idx := map[replyGroupKey]int{}
	alias = map[string]string{}
	var last []int               // index in d.entries of the newest reply of each group
	var people []map[string]bool // participants of each group
	for i, e := range d.entries {
		if audience && e.Status != store.StatusVisible {
			continue
		}
		k := d.groupKeyOf(e, audience)
		if g, ok := idx[k]; ok {
			if !people[g][e.ParticipantID] {
				people[g][e.ParticipantID] = true
				views[g].Count++
			}
			views[g].CreatedAt = max(views[g].CreatedAt, e.CreatedAt)
			last[g] = i
			alias[e.ID] = views[g].ID
			continue
		}
		idx[k] = len(views)
		v := EntryView{ID: e.ID, Body: e.Body, CreatedAt: e.CreatedAt, Area: e.Tag, Count: 1}
		if !audience {
			v.Status = e.Status
		}
		views = append(views, v)
		last = append(last, i)
		people = append(people, map[string]bool{e.ParticipantID: true})
	}
	order := make([]int, len(views))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool {
		x, y := views[order[a]], views[order[b]]
		if x.Count != y.Count {
			return x.Count > y.Count
		}
		if x.CreatedAt != y.CreatedAt {
			return x.CreatedAt > y.CreatedAt
		}
		return last[order[a]] > last[order[b]]
	})
	out := make([]EntryView, 0, min(len(order), limit))
	for _, i := range order {
		if len(out) == limit {
			break
		}
		out = append(out, views[i])
	}
	return out, alias
}

// groupReplies replaces the entries of r by the grouped replies and points
// the keyword themes at the groups. Caller holds s.mu.
func groupReplies(sl *model.Slide, d *slideData, r *Results, audience bool) {
	if r == nil || !groupsReplies(sl.Type) {
		return
	}
	var alias map[string]string
	r.Entries, alias = groupedEntries(d, audience, MaxEntriesShown)
	for i := range r.Themes {
		r.Themes[i].IDs = aliasIDs(r.Themes[i].IDs, alias)
	}
}

// aliasIDs maps reply ids to their group ids, without repeats.
func aliasIDs(ids []string, alias map[string]string) []string {
	seen := make(map[string]bool, len(ids))
	out := ids[:0:0]
	for _, id := range ids {
		if a, ok := alias[id]; ok {
			id = a
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// entryGroup returns the replies moderated together with e: on a slide
// with grouped replies every reply of the same round with the same key,
// area and status; elsewhere e alone. Caller holds s.mu.
func (s *Session) entryGroup(d *slideData, e *store.Entry) []*store.Entry {
	sl, _ := s.pres.SlideByID(e.SlideID)
	if sl == nil || !groupsReplies(sl.Type) {
		return []*store.Entry{e}
	}
	k := d.groupKeyOf(e, false)
	var out []*store.Entry
	for _, x := range d.entries {
		if x == e || d.groupKeyOf(x, false) == k {
			out = append(out, x)
		}
	}
	return out
}
