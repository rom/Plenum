package live

import (
	"errors"
	"sort"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// Q&A moderation: written replies (public answers and private notes),
// labels, assignment to speakers, a follow-up status, merging duplicates
// and opening hours for collecting questions outside the live session.
//
// Privacy rule: everything here is moderator data except public replies
// of visible questions and, once the presenter publishes the follow-up
// list after the event, the follow-up status. The participant and screen
// projections (sortedQuestions with audience=true) are the only place
// that decides what leaves the moderator's view.

// Q&A opening hours errors. Their messages are safe to show.
var (
	ErrQANotOpen = errors.New("questions are not open yet")
	ErrQAClosed  = errors.New("questions are closed")
)

// ReplyView is a written reply as shown under a question.
type ReplyView struct {
	ID   string `json:"id"`
	Body string `json:"body"`
	// Moderator view only.
	Visibility string `json:"visibility,omitempty"`
	AuthorID   string `json:"author_id,omitempty"`
	AuthorName string `json:"author_name,omitempty"`
	CreatedAt  int64  `json:"created_at"`
	UpdatedAt  int64  `json:"updated_at,omitempty"`
}

// MergedView is a question merged into a primary one (moderator view).
type MergedView struct {
	ID        string      `json:"id"`
	Body      string      `json:"body"`
	Nickname  string      `json:"nickname,omitempty"`
	Status    string      `json:"status"`
	Votes     int         `json:"votes"`
	CreatedAt int64       `json:"created_at"`
	MergedAt  int64       `json:"merged_at"`
	Replies   []ReplyView `json:"replies,omitempty"`
}

// LabelView is a Q&A label with its palette colours.
type LabelView struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
	BG    string `json:"bg"`
	FG    string `json:"fg"`
}

// QAActor is the operator performing a moderation action.
type QAActor struct {
	ID   string
	Name string
}

// QAAction is one moderation command (see Moderate).
type QAAction struct {
	Action       string   `json:"action"`
	Target       string   `json:"target,omitempty"`
	IDs          []string `json:"ids,omitempty"`
	Status       string   `json:"status,omitempty"`
	Body         string   `json:"body,omitempty"`
	Visibility   string   `json:"visibility,omitempty"`
	Reply        string   `json:"reply,omitempty"`
	MarkAnswered bool     `json:"mark_answered,omitempty"`
	Labels       []string `json:"labels,omitempty"`
	Label        string   `json:"label,omitempty"`
	Name         string   `json:"name,omitempty"`
	Color        string   `json:"color,omitempty"`
	Assignee     string   `json:"assignee,omitempty"`
}

// QAActions lists the moderation commands.
var QAActions = []string{"status", "delete", "reply", "reply_edit", "reply_delete", "labels", "assign",
	"followup", "merge", "unmerge", "label_create", "label_update", "label_delete", "pin", "unpin"}

// qaGate checks that participants may ask and vote now. Caller holds s.mu.
func (s *Session) qaGate() error {
	set := s.pres.Settings
	if !set.QAEnabled {
		return ErrQADisabled
	}
	switch set.QAWindow(s.m.now()) {
	case -1:
		return ErrQANotOpen
	case 1:
		return ErrQAClosed
	}
	return nil
}

// followupPublished reports whether participants see the follow-up list:
// the presenter published it and the live session is over. Caller holds
// s.mu.
func (s *Session) followupPublished() bool {
	return s.pres.Settings.QAPublishFollowup && !s.state.Active
}

// qaOffline reports whether participants see Q&A while the session is not
// running: inside configured opening hours, or a published follow-up list.
// Caller holds s.mu.
func (s *Session) qaOffline() bool {
	set := s.pres.Settings
	if !set.QAEnabled {
		return false
	}
	return (set.QAWindowSet() && set.QAWindow(s.m.now()) == 0) || s.followupPublished()
}

// autoQAWindow re-sends frames when the opening hours begin or end, so
// phones that are waiting see the change. Caller holds s.mu.
func (s *Session) autoQAWindow() {
	if !s.pres.Settings.QAWindowSet() {
		return
	}
	w := s.pres.Settings.QAWindow(s.m.now()) + 2 // never 0, so the first check sets it
	if w != s.qaWindowSeen {
		if s.qaWindowSeen != 0 {
			s.touch(false)
		}
		s.qaWindowSeen = w
	}
}

func publicStatus(st string) bool { return st == store.StatusVisible || st == store.StatusAnswered }

// followup returns the effective follow-up status of a question.
func (q *question) followup() string {
	if q.q.Followup != "" {
		return q.q.Followup
	}
	if q.q.Status == store.StatusAnswered {
		return model.FollowAnswered
	}
	return model.FollowOpen
}

// mergedChildren maps primary question ids to the questions merged into
// them, in submission order. Caller holds s.mu.
func (s *Session) mergedChildren() map[string][]*question {
	var out map[string][]*question
	for _, id := range s.qOrder {
		q := s.questions[id]
		if q.q.MergedInto == "" {
			continue
		}
		if out == nil {
			out = map[string][]*question{}
		}
		out[q.q.MergedInto] = append(out[q.q.MergedInto], q)
	}
	return out
}

// voteCount counts the distinct participants who voted for q or for any
// question merged into it: someone who voted on both counts once.
func voteCount(q *question, children []*question) int {
	n := len(q.votes)
	if len(children) == 0 {
		return n
	}
	seen := map[string]bool{}
	for _, c := range children {
		for pid := range c.votes {
			if !q.votes[pid] && !seen[pid] {
				seen[pid] = true
				n++
			}
		}
	}
	return n
}

// votedFor reports whether pid voted for q or a question merged into it.
func votedFor(pid string, q *question, children []*question) bool {
	if q.votes[pid] {
		return true
	}
	for _, c := range children {
		if c.votes[pid] {
			return true
		}
	}
	return false
}

func replyViews(q *question, moderator bool) []ReplyView {
	var out []ReplyView
	for _, r := range q.replies {
		if !moderator && r.Visibility != model.ReplyPublic {
			continue
		}
		v := ReplyView{ID: r.ID, Body: r.Body, CreatedAt: r.CreatedAt}
		if moderator {
			v.Visibility, v.AuthorID, v.AuthorName, v.UpdatedAt = r.Visibility, r.AuthorID, r.AuthorName, r.UpdatedAt
		}
		out = append(out, v)
	}
	return out
}

// sortedQuestions returns Q&A questions ordered by votes then age:
// unanswered first. audience=true is the participant and big-screen
// projection: only visible and answered primary questions, public replies
// and (when published) the follow-up status; never labels, assignees,
// private notes or merged originals. Caller holds s.mu.
func (s *Session) sortedQuestions(audience bool) []QuestionView {
	children := s.mergedChildren()
	showFollow := !audience || s.followupPublished()
	out := make([]QuestionView, 0, len(s.qOrder))
	for _, id := range s.qOrder {
		q := s.questions[id]
		if q.q.MergedInto != "" || (audience && !publicStatus(q.q.Status)) {
			continue
		}
		kids := children[id]
		v := QuestionView{ID: q.q.ID, Body: q.q.Body, Nickname: q.q.Nickname, Status: q.q.Status,
			Votes: voteCount(q, kids), CreatedAt: q.q.CreatedAt, Replies: replyViews(q, !audience),
			Pinned: id == s.state.QAPinned && q.q.Status == store.StatusVisible}
		if showFollow {
			v.Followup = q.followup()
		}
		if !audience {
			v.Assignee = q.q.Assignee
			v.Labels = append([]string(nil), q.labels...)
			for _, c := range kids {
				v.Merged = append(v.Merged, MergedView{ID: c.q.ID, Body: c.q.Body, Nickname: c.q.Nickname, Status: c.q.Status,
					Votes: len(c.votes), CreatedAt: c.q.CreatedAt, MergedAt: c.q.MergedAt, Replies: replyViews(c, true)})
			}
		}
		out = append(out, v)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Pinned != out[j].Pinned {
			return out[i].Pinned
		}
		ai, aj := out[i].Status == store.StatusAnswered, out[j].Status == store.StatusAnswered
		if ai != aj {
			return !ai
		}
		if out[i].Votes != out[j].Votes {
			return out[i].Votes > out[j].Votes
		}
		return out[i].CreatedAt < out[j].CreatedAt
	})
	return out
}

// labelViews returns the presentation's labels. Caller holds s.mu.
func (s *Session) labelViews() []LabelView {
	out := make([]LabelView, 0, len(s.labels))
	for _, l := range s.labels {
		c, _ := model.LabelColorOf(l.Color)
		out = append(out, LabelView{ID: l.ID, Name: l.Name, Color: c.Key, BG: c.BG, FG: c.FG})
	}
	return out
}

// Labels returns the presentation's Q&A labels.
func (s *Session) Labels() []LabelView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.labelViews()
}

// updateQuestion persists a changed copy of q, then applies it. Caller
// holds s.mu.
func (s *Session) updateQuestion(q *question, change func(*store.Question)) error {
	upd := q.q
	change(&upd)
	if !s.m.w.enqueue(store.PutQuestion{Q: upd}) {
		return ErrBusy
	}
	q.q = upd
	return nil
}

// Moderate applies a moderation command by actor. It returns the id of a
// created reply or label. Moderation works whether or not the session is
// running, so questions can be handled after the event.
func (s *Session) Moderate(a QAAction, by QAActor) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, err := s.moderate(a, by)
	if err == nil {
		s.touch(false)
	}
	return id, err
}

func (s *Session) moderate(a QAAction, by QAActor) (string, error) {
	switch a.Action {
	case "label_create", "label_update", "label_delete":
		return s.moderateLabel(a)
	case "merge":
		return "", s.merge(a.Target, a.IDs)
	case "unpin":
		s.state.QAPinned = ""
		s.touch(true)
		return "", nil
	}
	q, ok := s.questions[a.Target]
	if !ok {
		return "", ErrNotFound
	}
	switch a.Action {
	case "status":
		return "", s.setQuestionStatus(a.Target, a.Status)
	case "delete":
		return "", s.deleteQuestion(a.Target)
	case "reply":
		return s.addReply(q, a, by)
	case "reply_edit", "reply_delete":
		return "", s.changeReply(q, a)
	case "labels":
		return "", s.setLabels(q, a.Labels)
	case "assign":
		if a.Assignee != "" && !model.ValidID(a.Assignee) {
			return "", ErrBadAction
		}
		return "", s.updateQuestion(q, func(x *store.Question) { x.Assignee = a.Assignee })
	case "followup":
		return "", s.setFollowup(q, a.Status)
	case "pin":
		// Only a visible question can be pinned: approve it first.
		if q.q.MergedInto != "" || q.q.Status != store.StatusVisible {
			return "", ErrBadAction
		}
		s.state.QAPinned = q.q.ID
		s.touch(true)
		return "", nil
	case "unmerge":
		if q.q.MergedInto == "" {
			return "", ErrBadAction
		}
		return "", s.updateQuestion(q, func(x *store.Question) { x.MergedInto, x.MergedAt = "", 0 })
	}
	return "", ErrBadAction
}

// setFollowup changes the follow-up status, keeping the live "answered"
// status in step. Caller holds s.mu.
func (s *Session) setFollowup(q *question, st string) error {
	if !model.ValidFollowStatus(st) {
		return ErrBadAction
	}
	return s.updateQuestion(q, func(x *store.Question) {
		x.Followup = st
		switch {
		case st == model.FollowAnswered && x.Status == store.StatusVisible:
			x.Status = store.StatusAnswered
		case st != model.FollowAnswered && x.Status == store.StatusAnswered:
			x.Status = store.StatusVisible
		}
	})
}

// deleteQuestion removes a question; questions merged into it become
// standalone again. Caller holds s.mu.
func (s *Session) deleteQuestion(id string) error {
	if _, ok := s.questions[id]; !ok {
		return ErrNotFound
	}
	for _, c := range s.mergedChildren()[id] {
		if err := s.updateQuestion(c, func(x *store.Question) { x.MergedInto, x.MergedAt = "", 0 }); err != nil {
			return err
		}
	}
	if !s.m.w.enqueue(store.DeleteQuestion{ID: id}) {
		return ErrBusy
	}
	delete(s.questions, id)
	for i, x := range s.qOrder {
		if x == id {
			s.qOrder = append(s.qOrder[:i], s.qOrder[i+1:]...)
			break
		}
	}
	return nil
}

// merge folds ids into primary. Votes are combined at read time (see
// voteCount), so unmerge restores every question exactly. Questions
// already merged into one of ids move to primary too (merges are one level
// deep). Caller holds s.mu.
func (s *Session) merge(primary string, ids []string) error {
	p, ok := s.questions[primary]
	if !ok {
		return ErrNotFound
	}
	if p.q.MergedInto != "" || len(ids) == 0 || len(ids) > model.MaxMergeBatch {
		return ErrBadAction
	}
	seen := map[string]bool{}
	var list []*question
	for _, id := range ids {
		q, ok := s.questions[id]
		if !ok {
			return ErrNotFound
		}
		if id == primary || seen[id] {
			return ErrBadAction
		}
		seen[id] = true
		list = append(list, q)
	}
	now := s.m.now().UnixMilli()
	children := s.mergedChildren()
	for _, q := range list {
		for _, c := range children[q.q.ID] {
			if err := s.updateQuestion(c, func(x *store.Question) { x.MergedInto = primary }); err != nil {
				return err
			}
		}
		if err := s.updateQuestion(q, func(x *store.Question) { x.MergedInto, x.MergedAt = primary, now }); err != nil {
			return err
		}
	}
	return nil
}

// addReply posts a reply. Caller holds s.mu.
func (s *Session) addReply(q *question, a QAAction, by QAActor) (string, error) {
	vis := a.Visibility
	if vis == "" {
		vis = model.ReplyPublic
	}
	if vis != model.ReplyPublic && vis != model.ReplyPrivate {
		return "", ErrBadAction
	}
	body := textutil.Block(a.Body, model.MaxReplyRunes)
	if body == "" {
		return "", &model.ValidationError{Field: "body", Message: "enter a reply"}
	}
	if len(q.replies) >= model.MaxRepliesPerQuestion {
		return "", ErrLimit
	}
	now := s.m.now().UnixMilli()
	r := store.QAReply{ID: model.NewID(), PresentationID: s.pres.ID, QuestionID: q.q.ID, AuthorID: by.ID,
		AuthorName: textutil.Line(by.Name, 200), Body: body, Visibility: vis, CreatedAt: now, UpdatedAt: now}
	if !s.m.w.enqueue(store.PutQAReply{R: r}) {
		return "", ErrBusy
	}
	q.replies = append(q.replies, &r)
	if a.MarkAnswered && vis == model.ReplyPublic {
		if err := s.setFollowup(q, model.FollowAnswered); err != nil {
			return r.ID, err
		}
	}
	return r.ID, nil
}

// changeReply edits or deletes a reply. Caller holds s.mu.
func (s *Session) changeReply(q *question, a QAAction) error {
	idx := -1
	for i, r := range q.replies {
		if r.ID == a.Reply {
			idx = i
		}
	}
	if idx < 0 {
		return ErrNotFound
	}
	if a.Action == "reply_delete" {
		if !s.m.w.enqueue(store.DeleteQAReply{ID: a.Reply}) {
			return ErrBusy
		}
		q.replies = append(q.replies[:idx], q.replies[idx+1:]...)
		return nil
	}
	upd := *q.replies[idx]
	if a.Visibility != "" {
		if a.Visibility != model.ReplyPublic && a.Visibility != model.ReplyPrivate {
			return ErrBadAction
		}
		upd.Visibility = a.Visibility
	}
	if a.Body != "" {
		upd.Body = textutil.Block(a.Body, model.MaxReplyRunes)
		if upd.Body == "" {
			return &model.ValidationError{Field: "body", Message: "enter a reply"}
		}
	}
	upd.UpdatedAt = s.m.now().UnixMilli()
	if !s.m.w.enqueue(store.PutQAReply{R: upd}) {
		return ErrBusy
	}
	q.replies[idx] = &upd
	return nil
}

// setLabels replaces the labels of a question. Caller holds s.mu.
func (s *Session) setLabels(q *question, ids []string) error {
	if len(ids) > model.MaxLabelsPerQuestion {
		return &model.ValidationError{Field: "labels", Message: "too many labels"}
	}
	known := map[string]bool{}
	for _, l := range s.labels {
		known[l.ID] = true
	}
	var out []string
	seen := map[string]bool{}
	for _, id := range ids {
		if !known[id] {
			return ErrNotFound
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	if !s.m.w.enqueue(store.SetQuestionLabels{PresentationID: s.pres.ID, QuestionID: q.q.ID, Labels: out}) {
		return ErrBusy
	}
	q.labels = out
	return nil
}

// moderateLabel creates, renames/recolours or deletes a label. Caller
// holds s.mu.
func (s *Session) moderateLabel(a QAAction) (string, error) {
	idx := -1
	for i, l := range s.labels {
		if l.ID == a.Label {
			idx = i
		}
	}
	if a.Action == "label_delete" {
		if idx < 0 {
			return "", ErrNotFound
		}
		if !s.m.w.enqueue(store.DeleteQALabel{ID: a.Label}) {
			return "", ErrBusy
		}
		s.labels = append(s.labels[:idx], s.labels[idx+1:]...)
		for _, q := range s.questions {
			out := q.labels[:0:0]
			for _, l := range q.labels {
				if l != a.Label {
					out = append(out, l)
				}
			}
			q.labels = out
		}
		return a.Label, nil
	}
	var l store.QALabel
	if a.Action == "label_create" {
		if len(s.labels) >= model.MaxQALabels {
			return "", ErrLimit
		}
		l = store.QALabel{ID: model.NewID(), PresentationID: s.pres.ID, CreatedAt: s.m.now().UnixMilli(), Color: model.LabelColors[0].Key}
		if len(s.labels) > 0 {
			l.Position = s.labels[len(s.labels)-1].Position + 1
		}
	} else {
		if idx < 0 {
			return "", ErrNotFound
		}
		l = s.labels[idx]
	}
	if a.Name != "" || a.Action == "label_create" {
		l.Name = textutil.Line(a.Name, model.MaxQALabelRunes)
		if l.Name == "" {
			return "", &model.ValidationError{Field: "name", Message: "enter a label name"}
		}
	}
	if a.Color != "" {
		if _, ok := model.LabelColorOf(a.Color); !ok {
			return "", &model.ValidationError{Field: "color", Message: "unknown colour"}
		}
		l.Color = a.Color
	}
	for i, o := range s.labels {
		if i != idx && o.Name == l.Name {
			return "", &model.ValidationError{Field: "name", Message: "a label with this name exists"}
		}
	}
	if !s.m.w.enqueue(store.PutQALabel{L: l}) {
		return "", ErrBusy
	}
	if idx < 0 {
		s.labels = append(s.labels, l)
	} else {
		s.labels[idx] = l
	}
	return l.ID, nil
}

// QuestionAssignee returns the assignee of a question ("" when none).
func (s *Session) QuestionAssignee(id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q, ok := s.questions[id]
	if !ok {
		return "", ErrNotFound
	}
	return q.q.Assignee, nil
}

// FollowupItem is one row of the post-event follow-up list.
type FollowupItem struct {
	ID        string   `json:"id"`
	Question  string   `json:"question"`
	Nickname  string   `json:"nickname,omitempty"`
	Votes     int      `json:"votes"`
	Status    string   `json:"status"`
	Moderated string   `json:"moderation"`
	Assignee  string   `json:"assignee,omitempty"`
	Labels    []string `json:"labels,omitempty"`
	Answer    string   `json:"answer,omitempty"`
	Merged    int      `json:"merged,omitempty"`
	CreatedAt int64    `json:"created_at"`
}

// Followup returns the follow-up list for moderators: every question that
// is not hidden or merged, most votes first, with its owner (assignee id),
// follow-up status, label names and published answer (the public replies,
// oldest first).
func (s *Session) Followup() []FollowupItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := map[string]string{}
	for _, l := range s.labels {
		names[l.ID] = l.Name
	}
	children := s.mergedChildren()
	var out []FollowupItem
	for _, v := range s.sortedQuestions(false) {
		if v.Status == store.StatusHidden {
			continue
		}
		q := s.questions[v.ID]
		it := FollowupItem{ID: v.ID, Question: v.Body, Nickname: v.Nickname, Votes: v.Votes, Status: v.Followup,
			Moderated: v.Status, Assignee: v.Assignee, Merged: len(children[v.ID]), CreatedAt: v.CreatedAt}
		for _, l := range q.labels {
			it.Labels = append(it.Labels, names[l])
		}
		for _, r := range q.replies {
			if r.Visibility == model.ReplyPublic {
				if it.Answer != "" {
					it.Answer += "\n\n"
				}
				it.Answer += r.Body
			}
		}
		out = append(out, it)
	}
	return out
}
