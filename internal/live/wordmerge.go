package live

// Merging of similar word cloud entries and keyword themes for open text
// answers (see package wordgroup).

import (
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
	"github.com/rom/plenum/internal/wordgroup"
)

// MaxUnmerged bounds the spellings a presenter can split off per slide.
const MaxUnmerged = 200

// mergeEnabled reports whether similar words are merged on sl: the live
// toggle wins over the slide's setting. Caller holds s.mu.
func (s *Session) mergeEnabled(sl *model.Slide) bool {
	if v, ok := s.state.MergeWords[sl.ID]; ok {
		return v
	}
	return sl.MergeWords
}

// groupWords merges similar words on word cloud results and adds keyword
// themes to open text results for presenter views. Caller holds s.mu.
func (s *Session) groupWords(sl *model.Slide, r *Results, audience bool) {
	if r == nil {
		return
	}
	lang := s.pres.Settings.Language
	switch {
	case sl.Type == model.WordCloud && s.mergeEnabled(sl):
		r.Merged = true
		r.Words = mergedWords(s.data(sl.ID).entries, s.state.HiddenWords[sl.ID], s.state.Unmerged[sl.ID], lang, audience)
	case sl.Type == model.OpenText && !audience:
		docs := make([]wordgroup.Doc, 0, len(r.Entries))
		for _, e := range r.Entries {
			if e.Status != store.StatusHidden {
				docs = append(docs, wordgroup.Doc{ID: e.ID, Text: e.Body})
			}
		}
		r.Themes = wordgroup.Themes(docs, lang, 0)
	}
}

// mergedWords tallies visible word cloud entries into merged groups.
// Hiding a word hides every spelling merged with it, except spellings the
// presenter split off.
func mergedWords(entries []*store.Entry, hidden, unmerged []string, lang string, audience bool) []WordCount {
	counts := map[string]int{}
	for _, e := range entries {
		if e.Status == store.StatusVisible {
			counts[e.Body]++
		}
	}
	keep := hiddenSet(unmerged)
	hiddenKeys := map[string]bool{}
	for _, h := range hidden {
		delete(counts, h)
		if !keep[h] {
			hiddenKeys[wordgroup.Key(h, lang)] = true
		}
	}
	if len(hiddenKeys) > 0 {
		for w := range counts {
			if !keep[w] && hiddenKeys[wordgroup.Key(w, lang)] {
				delete(counts, w)
			}
		}
	}
	groups := wordgroup.Merge(counts, lang, keep)
	if len(groups) > MaxWords {
		groups = groups[:MaxWords]
	}
	out := make([]WordCount, len(groups))
	for i, g := range groups {
		out[i] = WordCount{Text: g.Text, Count: g.Count}
		if !audience {
			out[i].Variants = g.Variants
		}
	}
	return out
}

// controlMerge handles merge_words (status "on" or "off"), split_word and
// join_word (word = a spelling) on the current word cloud slide. Caller
// holds s.mu.
func (s *Session) controlMerge(c Control) error {
	cur := s.current()
	if cur == nil || cur.Type != model.WordCloud {
		return ErrBadAction
	}
	switch c.Action {
	case "merge_words":
		if c.Status != "on" && c.Status != "off" {
			return ErrBadAction
		}
		s.state.MergeWords[cur.ID] = c.Status == "on"
	default:
		w := textutil.NormalizeWord(c.Word, 50)
		if w == "" {
			return ErrBadAction
		}
		list := s.state.Unmerged[cur.ID]
		out := list[:0:0]
		for _, x := range list {
			if x != w {
				out = append(out, x)
			}
		}
		if c.Action == "split_word" {
			if len(out) >= MaxUnmerged {
				return ErrLimit
			}
			out = append(out, w)
		}
		if len(out) == 0 {
			delete(s.state.Unmerged, cur.ID)
		} else {
			s.state.Unmerged[cur.ID] = out
		}
	}
	s.touch(true)
	return nil
}
