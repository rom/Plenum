package live

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

var mod = QAActor{ID: "moduser", Name: "Mia Moderator"}

func moderate(t *testing.T, s *Session, a QAAction) string {
	t.Helper()
	id, err := s.Moderate(a, mod)
	if err != nil {
		t.Fatalf("%s: %v", a.Action, err)
	}
	return id
}

func askVisible(t *testing.T, s *Session, pid, text string) string {
	t.Helper()
	q, err := s.Ask(pid, text, true)
	if err != nil {
		t.Fatal(err)
	}
	if q.Status != store.StatusVisible {
		moderate(t, s, QAAction{Action: "status", Target: q.ID, Status: store.StatusVisible})
	}
	return q.ID
}

func qaCfg() Config {
	c := cfg()
	c.MaxQuestionsPerSession = 100
	return c
}

func startedQA(t *testing.T, p *model.Presentation) (*Session, *clock, *fakeStore) {
	t.Helper()
	st := newFake(p)
	m, ck := newMgr(t, st, qaCfg())
	s, err := m.Get(context.Background(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Control(Control{Action: "start"}); err != nil {
		t.Fatal(err)
	}
	return s, ck, st
}

func findQ(qs []QuestionView, id string) *QuestionView {
	for i := range qs {
		if qs[i].ID == id {
			return &qs[i]
		}
	}
	return nil
}

// TestQA_Security_ParticipantFramesCarryNoModeratorData: hidden, pending
// and merged questions, private notes, labels and assignees never reach
// participant or big-screen (embed) frames, while presenters and
// moderators see all of it.
func TestQA_Security_ParticipantFramesCarryNoModeratorData(t *testing.T) {
	p := deck()
	p.Settings.QAModeration = true
	s, _, _ := startedQA(t, p)
	pids := join(t, s, 3)
	pub := askVisible(t, s, pids[0], "Public question")
	dup := askVisible(t, s, pids[1], "Duplicate SECRETDUP")
	hid := askVisible(t, s, pids[1], "Hidden SECRETHIDDEN")
	moderate(t, s, QAAction{Action: "status", Target: hid, Status: store.StatusHidden})
	if _, err := s.Ask(pids[2], "Pending SECRETPENDING", true); err != nil {
		t.Fatal(err)
	}
	lab := moderate(t, s, QAAction{Action: "label_create", Name: "SECRETLABEL", Color: "red"})
	moderate(t, s, QAAction{Action: "labels", Target: pub, Labels: []string{lab}})
	moderate(t, s, QAAction{Action: "assign", Target: pub, Assignee: "assigneeid1"})
	moderate(t, s, QAAction{Action: "reply", Target: pub, Body: "SECRETNOTE for speakers", Visibility: model.ReplyPrivate})
	moderate(t, s, QAAction{Action: "reply", Target: pub, Body: "Published answer"})
	moderate(t, s, QAAction{Action: "reply", Target: hid, Body: "Answer on hidden SECRETHIDREPLY"})
	moderate(t, s, QAAction{Action: "merge", Target: pub, IDs: []string{dup}})

	s.mu.Lock()
	part := string(s.frame(AudienceParticipant))
	screen := string(s.frame(AudienceScreen))
	pres := string(s.frame(AudiencePresenter))
	s.mu.Unlock()
	for name, f := range map[string]string{"participant": part, "screen": screen} {
		for _, secret := range []string{"SECRETDUP", "SECRETHIDDEN", "SECRETPENDING", "SECRETLABEL", "assigneeid1", "SECRETNOTE",
			"SECRETHIDREPLY", lab, "moduser", "Mia Moderator", `"visibility"`, `"merged"`, `"labels"`, `"assignee"`, `"followup"`} {
			if strings.Contains(f, secret) {
				t.Errorf("%s frame leaks %q", name, secret)
			}
		}
		if !strings.Contains(f, "Published answer") {
			t.Errorf("%s frame lacks the public reply", name)
		}
	}
	for _, want := range []string{"SECRETDUP", "SECRETHIDDEN", "SECRETPENDING", "SECRETLABEL", "assigneeid1", "SECRETNOTE", "Mia Moderator"} {
		if !strings.Contains(pres, want) {
			t.Errorf("presenter frame lacks %q", want)
		}
	}
	// The REST fallback uses the same projection.
	b, _ := json.Marshal(s.ParticipantSnapshot())
	if strings.Contains(string(b), "SECRETNOTE") || strings.Contains(string(b), "SECRETDUP") {
		t.Fatal("participant snapshot leaks")
	}
	b, _ = json.Marshal(s.ScreenSnapshot())
	if strings.Contains(string(b), "SECRETLABEL") {
		t.Fatal("screen snapshot leaks")
	}
}

func TestQA_MergeVotesWithoutDoubleCounting(t *testing.T) {
	s, _, st := startedQA(t, deck())
	pids := join(t, s, 4)
	a := askVisible(t, s, pids[0], "How do we hire?")
	b := askVisible(t, s, pids[1], "Hiring plans?")
	c := askVisible(t, s, pids[2], "Hiring next year?")
	for _, v := range []struct {
		pid, q string
	}{{pids[0], a}, {pids[1], a}, {pids[1], b}, {pids[2], b}, {pids[3], c}} {
		if _, err := s.Upvote(v.pid, v.q, true); err != nil {
			t.Fatal(err)
		}
	}
	moderate(t, s, QAAction{Action: "merge", Target: a, IDs: []string{b, c}})
	qs := s.Snapshot().Questions
	if len(qs) != 1 || qs[0].ID != a || qs[0].Votes != 4 || len(qs[0].Merged) != 2 {
		t.Fatalf("merged: %+v", qs)
	}
	if qs[0].Merged[0].ID != b || qs[0].Merged[0].Votes != 2 || qs[0].Merged[0].MergedAt == 0 {
		t.Fatalf("history: %+v", qs[0].Merged)
	}
	// Merged originals are gone for participants; voting on them fails.
	if pq := s.ParticipantSnapshot().Questions; len(pq) != 1 || pq[0].Votes != 4 {
		t.Fatalf("participants: %+v", pq)
	}
	if _, err := s.Upvote(pids[0], b, true); !errors.Is(err, ErrNotFound) {
		t.Fatal("vote on merged question")
	}
	// pids[2] voted only on b: it now counts as a vote on a.
	if mine, _ := s.Mine(pids[2]); len(mine.Votes) != 1 || mine.Votes[0] != a {
		t.Fatalf("mine: %+v", mine.Votes)
	}
	if n, _ := s.Upvote(pids[2], a, true); n != 4 {
		t.Fatalf("idempotent vote: %d", n)
	}
	// Removing the vote removes it from every merged question too.
	if n, _ := s.Upvote(pids[1], a, false); n != 3 {
		t.Fatalf("unvote: %d", n)
	}
	if n, _ := s.Upvote(pids[1], a, true); n != 4 {
		t.Fatalf("revote: %d", n)
	}
	// Unmerge restores the original question with its own votes.
	moderate(t, s, QAAction{Action: "unmerge", Target: c})
	snap := s.Snapshot().Questions
	if q := findQ(snap, c); q == nil || q.Votes != 1 {
		t.Fatalf("unmerged: %+v", snap)
	}
	if q := findQ(snap, a); q == nil || q.Votes != 3 || len(q.Merged) != 1 {
		t.Fatalf("primary after unmerge: %+v", q)
	}
	s.m.Flush()
	var merged bool
	for _, op := range st.ops {
		if pq, ok := op.(store.PutQuestion); ok && pq.Q.ID == b && pq.Q.MergedInto == a {
			merged = true
		}
	}
	if !merged {
		t.Fatal("merge not persisted")
	}
}

func TestQA_Merge_Boundary(t *testing.T) {
	s, _, _ := startedQA(t, deck())
	pids := join(t, s, 1)
	a := askVisible(t, s, pids[0], "A")
	b := askVisible(t, s, pids[0], "B")
	c := askVisible(t, s, pids[0], "C")
	bad := []QAAction{
		{Action: "merge", Target: "nope", IDs: []string{b}},
		{Action: "merge", Target: a},
		{Action: "merge", Target: a, IDs: []string{a}},
		{Action: "merge", Target: a, IDs: []string{b, b}},
		{Action: "merge", Target: a, IDs: []string{"nope"}},
		{Action: "merge", Target: a, IDs: make([]string, model.MaxMergeBatch+1)},
		{Action: "unmerge", Target: a},
		{Action: "frobnicate", Target: a},
	}
	for _, x := range bad {
		if _, err := s.Moderate(x, mod); err == nil {
			t.Errorf("%+v accepted", x)
		}
	}
	// Merging a primary flattens: its children move along.
	moderate(t, s, QAAction{Action: "merge", Target: b, IDs: []string{c}})
	moderate(t, s, QAAction{Action: "merge", Target: a, IDs: []string{b}})
	if qs := s.Snapshot().Questions; len(qs) != 1 || len(qs[0].Merged) != 2 {
		t.Fatalf("flatten: %+v", qs)
	}
	// A merged question cannot be a primary.
	if _, err := s.Moderate(QAAction{Action: "merge", Target: b, IDs: []string{a}}, mod); !errors.Is(err, ErrBadAction) {
		t.Fatal(err)
	}
	// Deleting the primary frees the merged questions.
	moderate(t, s, QAAction{Action: "delete", Target: a})
	if qs := s.Snapshot().Questions; len(qs) != 2 {
		t.Fatalf("after delete: %+v", qs)
	}
	if strings.Contains(strings.Join(s.Transcript(), " "), "A\n") {
		t.Fatal("deleted question in transcript")
	}
}

func TestQA_RepliesAndFollowup(t *testing.T) {
	s, _, _ := startedQA(t, deck())
	pids := join(t, s, 1)
	q := askVisible(t, s, pids[0], "When is the release?")
	if _, err := s.Moderate(QAAction{Action: "reply", Target: q, Body: "   "}, mod); err == nil {
		t.Fatal("empty reply accepted")
	}
	if _, err := s.Moderate(QAAction{Action: "reply", Target: q, Body: "x", Visibility: "secret"}, mod); !errors.Is(err, ErrBadAction) {
		t.Fatal("bad visibility accepted")
	}
	note := moderate(t, s, QAAction{Action: "reply", Target: q, Body: "Ask product", Visibility: model.ReplyPrivate})
	ans := moderate(t, s, QAAction{Action: "reply", Target: q, Body: "In March.", MarkAnswered: true})
	v := findQ(s.Snapshot().Questions, q)
	if v.Status != store.StatusAnswered || v.Followup != model.FollowAnswered || len(v.Replies) != 2 || v.Replies[0].AuthorName != "Mia Moderator" {
		t.Fatalf("after reply: %+v", v)
	}
	moderate(t, s, QAAction{Action: "reply_edit", Target: q, Reply: ans, Body: "In April."})
	moderate(t, s, QAAction{Action: "reply_edit", Target: q, Reply: note, Visibility: model.ReplyPublic})
	if _, err := s.Moderate(QAAction{Action: "reply_edit", Target: q, Reply: note, Visibility: "x"}, mod); !errors.Is(err, ErrBadAction) {
		t.Fatal(err)
	}
	if _, err := s.Moderate(QAAction{Action: "reply_edit", Target: q, Reply: note, Body: " \n "}, mod); err == nil {
		t.Fatal("blank edit accepted")
	}
	pv := findQ(s.ParticipantSnapshot().Questions, q)
	if len(pv.Replies) != 2 || pv.Replies[0].Body != "Ask product" || pv.Replies[1].Body != "In April." || pv.Followup != "" {
		t.Fatalf("participant replies: %+v", pv)
	}
	moderate(t, s, QAAction{Action: "reply_delete", Target: q, Reply: note})
	if _, err := s.Moderate(QAAction{Action: "reply_delete", Target: q, Reply: note}, mod); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	// Follow-up status and the live "answered" status stay in step.
	moderate(t, s, QAAction{Action: "followup", Target: q, Status: model.FollowInProgress})
	if v := findQ(s.Snapshot().Questions, q); v.Status != store.StatusVisible || v.Followup != model.FollowInProgress {
		t.Fatalf("in progress: %+v", v)
	}
	moderate(t, s, QAAction{Action: "status", Target: q, Status: store.StatusAnswered})
	if v := findQ(s.Snapshot().Questions, q); v.Followup != model.FollowAnswered {
		t.Fatalf("answered: %+v", v)
	}
	moderate(t, s, QAAction{Action: "status", Target: q, Status: store.StatusVisible})
	if v := findQ(s.Snapshot().Questions, q); v.Followup != model.FollowOpen {
		t.Fatalf("reopened: %+v", v)
	}
	moderate(t, s, QAAction{Action: "followup", Target: q, Status: model.FollowWontAnswer})
	if _, err := s.Moderate(QAAction{Action: "followup", Target: q, Status: "later"}, mod); !errors.Is(err, ErrBadAction) {
		t.Fatal(err)
	}
	// Reply limit.
	for i := 0; i < model.MaxRepliesPerQuestion-1; i++ {
		moderate(t, s, QAAction{Action: "reply", Target: q, Body: "r"})
	}
	if _, err := s.Moderate(QAAction{Action: "reply", Target: q, Body: "r"}, mod); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
	if _, err := s.Moderate(QAAction{Action: "reply", Target: "nope", Body: "r"}, mod); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestQA_LabelsAndAssignment(t *testing.T) {
	s, _, _ := startedQA(t, deck())
	pids := join(t, s, 1)
	q := askVisible(t, s, pids[0], "Budget?")
	mgmt := moderate(t, s, QAAction{Action: "label_create", Name: "Management"})
	sec := moderate(t, s, QAAction{Action: "label_create", Name: "Security", Color: "purple"})
	for _, x := range []QAAction{
		{Action: "label_create", Name: " "},
		{Action: "label_create", Name: "Management"},
		{Action: "label_create", Name: "X", Color: "#ff0000"},
		{Action: "label_update", Label: "nope", Name: "Y"},
		{Action: "label_update", Label: sec, Name: "Management"},
		{Action: "label_delete", Label: "nope"},
		{Action: "labels", Target: q, Labels: []string{"nope"}},
		{Action: "labels", Target: q, Labels: []string{mgmt, mgmt, mgmt, mgmt, mgmt, mgmt}},
		{Action: "assign", Target: q, Assignee: "not valid!"},
	} {
		if _, err := s.Moderate(x, mod); err == nil {
			t.Errorf("%+v accepted", x)
		}
	}
	moderate(t, s, QAAction{Action: "label_update", Label: sec, Name: "Infosec", Color: "teal"})
	moderate(t, s, QAAction{Action: "labels", Target: q, Labels: []string{mgmt, sec, mgmt}})
	moderate(t, s, QAAction{Action: "assign", Target: q, Assignee: "speaker01"})
	snap := s.Snapshot()
	if len(snap.Labels) != 2 || snap.Labels[1].Name != "Infosec" || snap.Labels[1].BG == "" || snap.Labels[0].Color != "blue" {
		t.Fatalf("labels: %+v", snap.Labels)
	}
	v := findQ(snap.Questions, q)
	if len(v.Labels) != 2 || v.Assignee != "speaker01" {
		t.Fatalf("question: %+v", v)
	}
	if a, _ := s.QuestionAssignee(q); a != "speaker01" {
		t.Fatal(a)
	}
	if _, err := s.QuestionAssignee("nope"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	moderate(t, s, QAAction{Action: "label_delete", Label: mgmt})
	if v := findQ(s.Snapshot().Questions, q); len(v.Labels) != 1 || v.Labels[0] != sec {
		t.Fatalf("after label delete: %+v", v.Labels)
	}
	if l := s.Labels(); len(l) != 1 {
		t.Fatal(l)
	}
	for i := 1; i < model.MaxQALabels; i++ {
		moderate(t, s, QAAction{Action: "label_create", Name: "L" + string(rune('A'+i))})
	}
	if _, err := s.Moderate(QAAction{Action: "label_create", Name: "one too many"}, mod); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
	// Follow-up list: label names, owner id, published answer.
	moderate(t, s, QAAction{Action: "reply", Target: q, Body: "We will publish it.", MarkAnswered: true})
	hid := askVisible(t, s, pids[0], "spam")
	moderate(t, s, QAAction{Action: "status", Target: hid, Status: store.StatusHidden})
	list := s.Followup()
	if len(list) != 1 || list[0].Labels[0] != "Infosec" || list[0].Assignee != "speaker01" || list[0].Answer != "We will publish it." || list[0].Status != model.FollowAnswered {
		t.Fatalf("followup: %+v", list)
	}
}

func TestQA_OpeningHours(t *testing.T) {
	p := deck()
	base := time.UnixMilli(1_700_000_000_000).UTC()
	p.Settings.QAOpensAt = base.Add(time.Hour).Format(time.RFC3339)
	p.Settings.QAClosesAt = base.Add(3 * time.Hour).Format(time.RFC3339)
	st := newFake(p)
	m, ck := newMgr(t, st, qaCfg())
	s, err := m.Get(context.Background(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	pids := join(t, s, 2)
	if _, err := s.Ask(pids[0], "Early", true); !errors.Is(err, ErrQANotOpen) {
		t.Fatalf("before opening: %v", err)
	}
	if f := s.ParticipantSnapshot(); f.Questions != nil || f.Settings.QAOpensAt == "" {
		t.Fatalf("closed frame: %+v", f)
	}
	s.tick() // records the window state
	before := s.version
	ck.add(90 * time.Minute)
	s.tick()
	if s.version == before {
		t.Fatal("opening did not re-send frames")
	}
	// Open before the session starts: ask and vote without a running session.
	q, err := s.Ask(pids[0], "Before the event", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Upvote(pids[1], q.ID, true); err != nil {
		t.Fatal(err)
	}
	if f := s.ParticipantSnapshot(); f.Active || len(f.Questions) != 1 {
		t.Fatalf("pre-event frame: %+v", f)
	}
	// Live and after the event, still inside the window.
	s.Control(Control{Action: "start"})
	s.Control(Control{Action: "stop"})
	if _, err := s.Ask(pids[1], "After the event", true); err != nil {
		t.Fatal(err)
	}
	ck.add(2 * time.Hour)
	if _, err := s.Ask(pids[0], "Too late", true); !errors.Is(err, ErrQAClosed) {
		t.Fatalf("after closing: %v", err)
	}
	if _, err := s.Upvote(pids[0], q.ID, true); !errors.Is(err, ErrQAClosed) {
		t.Fatal(err)
	}
	if f := s.ParticipantSnapshot(); f.Questions != nil {
		t.Fatal("closed window still shows questions")
	}
	// Moderation still works after closing (handled after the event).
	moderate(t, s, QAAction{Action: "reply", Target: q.ID, Body: "Answered afterwards", MarkAnswered: true})
	// Publishing the follow-up list shows status and answers after the event.
	pub := *p
	pub.Settings.QAPublishFollowup = true
	s.UpdatePresentation(&pub)
	f := s.ParticipantSnapshot()
	if len(f.Questions) != 2 || findQ(f.Questions, q.ID).Followup != model.FollowAnswered || len(findQ(f.Questions, q.ID).Replies) != 1 {
		t.Fatalf("published followup: %+v", f.Questions)
	}
	s.Control(Control{Action: "start"})
	if f := s.ParticipantSnapshot(); findQ(f.Questions, q.ID).Followup != "" {
		t.Fatal("follow-up status shown during the live session")
	}
	// Q&A off: nothing, even with a published list.
	off := pub
	off.Settings.QAEnabled = false
	s.UpdatePresentation(&off)
	s.Control(Control{Action: "stop"})
	if f := s.ParticipantSnapshot(); f.Questions != nil {
		t.Fatal("questions without Q&A")
	}
}

func TestQA_RestoreModerationData(t *testing.T) {
	p := deck()
	st := newFake(p)
	st.results = &store.Results{
		Questions: []store.Question{
			{ID: "q1", PresentationID: p.ID, ParticipantID: "p1", Body: "Primary", Status: store.StatusVisible, CreatedAt: 1, Assignee: "u1", Followup: model.FollowInProgress},
			{ID: "q2", PresentationID: p.ID, ParticipantID: "p2", Body: "Dup", Status: store.StatusVisible, CreatedAt: 2, MergedInto: "q1", MergedAt: 5},
		},
		Votes:      []store.QAVote{{QuestionID: "q1", ParticipantID: "p1"}, {QuestionID: "q2", ParticipantID: "p1"}, {QuestionID: "q2", ParticipantID: "p2"}},
		Replies:    []store.QAReply{{ID: "r1", QuestionID: "q1", Body: "note", Visibility: model.ReplyPrivate}, {ID: "rx", QuestionID: "gone", Body: "orphan"}},
		Labels:     []store.QALabel{{ID: "l1", Name: "Product", Color: "green"}},
		LabelLinks: []store.QALabelLink{{QuestionID: "q1", LabelID: "l1"}, {QuestionID: "gone", LabelID: "l1"}},
	}
	m, _ := newMgr(t, st, qaCfg())
	s, err := m.Get(context.Background(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	qs := s.Snapshot().Questions
	if len(qs) != 1 || qs[0].Votes != 2 || qs[0].Assignee != "u1" || qs[0].Followup != model.FollowInProgress ||
		len(qs[0].Replies) != 1 || len(qs[0].Labels) != 1 || len(qs[0].Merged) != 1 {
		t.Fatalf("restored: %+v", qs)
	}
}

func TestQAWindow_Settings(t *testing.T) {
	var set model.Settings
	if set.QAWindowSet() || set.QAWindow(time.Now()) != 0 {
		t.Fatal("no window")
	}
	set.QAEnabled = false
	s, _, _ := startedQA(t, deck())
	s.mu.Lock()
	s.pres.Settings.QAEnabled = false
	err := s.qaGate()
	off := s.qaOffline()
	s.mu.Unlock()
	if !errors.Is(err, ErrQADisabled) || off {
		t.Fatal(err)
	}
}

// TestQA_Pin: a pinned question comes first for everyone until it is
// answered, hidden or unpinned; only visible questions can be pinned.
func TestQA_Pin(t *testing.T) {
	s, _, _ := startedQA(t, deck())
	pids := join(t, s, 2)
	a := askVisible(t, s, pids[0], "Popular?")
	b := askVisible(t, s, pids[1], "Quiet?")
	if _, err := s.Upvote(pids[1], a, true); err != nil {
		t.Fatal(err)
	}
	moderate(t, s, QAAction{Action: "pin", Target: b})
	for name, qs := range map[string][]QuestionView{"presenter": s.Snapshot().Questions, "participant": s.ParticipantSnapshot().Questions} {
		if len(qs) != 2 || qs[0].ID != b || !qs[0].Pinned || qs[1].Pinned {
			t.Fatalf("%s: %+v", name, qs)
		}
	}
	// Answering it drops the pin for good.
	moderate(t, s, QAAction{Action: "status", Target: b, Status: store.StatusAnswered})
	moderate(t, s, QAAction{Action: "status", Target: b, Status: store.StatusVisible})
	if qs := s.Snapshot().Questions; qs[0].ID != a || qs[0].Pinned || qs[1].Pinned || s.State().QAPinned != "" {
		t.Fatalf("after answering: %+v", qs)
	}
	moderate(t, s, QAAction{Action: "pin", Target: b})
	moderate(t, s, QAAction{Action: "unpin"})
	if qs := s.Snapshot().Questions; qs[0].ID != a {
		t.Fatalf("after unpin: %+v", qs)
	}
	// Hidden, pending, merged and unknown questions cannot be pinned.
	moderate(t, s, QAAction{Action: "status", Target: b, Status: store.StatusHidden})
	if _, err := s.Moderate(QAAction{Action: "pin", Target: b}, mod); !errors.Is(err, ErrBadAction) {
		t.Fatal("pinned a hidden question", err)
	}
	if _, err := s.Moderate(QAAction{Action: "pin", Target: "nope"}, mod); !errors.Is(err, ErrNotFound) {
		t.Fatal("pinned an unknown question", err)
	}
	c := askVisible(t, s, pids[0], "Same as popular?")
	moderate(t, s, QAAction{Action: "merge", Target: a, IDs: []string{c}})
	if _, err := s.Moderate(QAAction{Action: "pin", Target: c}, mod); !errors.Is(err, ErrBadAction) {
		t.Fatal("pinned a merged question", err)
	}
}
