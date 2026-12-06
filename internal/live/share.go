package live

import (
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/wordgroup"
)

// ShareView is the public projection of the current results for result
// sharing links: what an audience may see, with correct answers revealed.
// Open text and word clouds contain only visible (approved) entries, and
// keyword themes are built from those alone. Q&A holds only visible and
// answered primary questions with their public replies, without author
// names, labels, assignees, private notes or merged originals.
type ShareView struct {
	Results      map[string]*Results
	Questions    []QuestionView
	Participants int
}

// ShareSnapshot returns the share projection of the current results.
func (s *Session) ShareSnapshot() *ShareView {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := &ShareView{Results: map[string]*Results{}, Participants: len(s.participants)}
	for i := range s.pres.Slides {
		sl := &s.pres.Slides[i]
		var r *Results
		switch {
		case sl.Type == model.Leaderboard:
			r = s.results(sl, true)
		case sl.Type.Interactive():
			r = tally(sl, s.data(sl.ID), hiddenSet(s.state.HiddenWords[sl.ID]), true, true)
			s.moderateForm(r, true)
			s.moderateQuestion(r, true)
			s.groupWords(sl, r, true)
			if sl.Type == model.OpenText {
				docs := make([]wordgroup.Doc, 0, len(r.Entries))
				for _, e := range r.Entries {
					docs = append(docs, wordgroup.Doc{ID: e.ID, Text: e.Body})
				}
				r.Themes = wordgroup.Themes(docs, s.pres.Settings.Language, 0)
			}
			groupReplies(sl, s.data(sl.ID), r, true)
		}
		if r != nil {
			v.Results[sl.ID] = r
		}
	}
	for _, q := range s.sortedQuestions(true) {
		if q.Status != store.StatusVisible && q.Status != store.StatusAnswered {
			continue
		}
		q.Nickname, q.Labels, q.Assignee, q.Merged = "", nil, "", nil
		for k := range q.Replies {
			q.Replies[k].AuthorID, q.Replies[k].AuthorName, q.Replies[k].Visibility = "", "", ""
		}
		v.Questions = append(v.Questions, q)
	}
	return v
}
