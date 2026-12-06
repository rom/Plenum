package live

import (
	"fmt"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// entryStatusOps counts the entry writes with the given status.
func entryStatusOps(st *fakeStore, status string) int {
	st.mu.Lock()
	defer st.mu.Unlock()
	n := 0
	for _, op := range st.ops {
		if e, ok := op.(store.PutEntry); ok && e.E.Status == status {
			n++
		}
	}
	return n
}

func TestReplies_GroupedOpenText(t *testing.T) {
	p := deck()
	p.Settings.ResultsOnPhones = true
	_, s, ck, _ := started(t, p)
	goTo(t, s, "ot")
	pids := join(t, s, 6)
	for i, txt := range []string{"Yes", "No", "yes!", "Maybe", " YES ", "no"} {
		ck.add(time.Second)
		respondOK(t, s, pids[i], "ot", model.Answer{Text: txt})
	}
	r := s.Snapshot().Results
	if len(r.Entries) != 3 {
		t.Fatalf("groups %+v", r.Entries)
	}
	yes, no, maybe := r.Entries[0], r.Entries[1], r.Entries[2]
	if yes.Body != "Yes" || yes.Count != 3 || no.Body != "No" || no.Count != 2 || maybe.Body != "Maybe" || maybe.Count != 1 {
		t.Fatalf("grouped %+v", r.Entries)
	}
	// The group keeps the id of its first reply and the time of its latest.
	s.mu.Lock()
	first := s.data("ot").entries[0]
	last := s.data("ot").entries[5]
	s.mu.Unlock()
	if yes.ID != first.ID || no.CreatedAt != last.CreatedAt || yes.Status != store.StatusVisible {
		t.Fatalf("group identity %+v", r.Entries)
	}
	if r.Respondents != 6 {
		t.Fatalf("respondents %d", r.Respondents)
	}
	// Phones and the big screen see the same groups, without status.
	s.Control(Control{Action: "show_results"})
	pub := s.ParticipantSnapshot().Results
	if pub == nil || len(pub.Entries) != 3 || pub.Entries[0].Count != 3 || pub.Entries[0].Status != "" {
		t.Fatalf("public %+v", pub)
	}
}

func TestReplies_OrderTiesNewestFirst(t *testing.T) {
	p := deck()
	_, s, _, _ := started(t, p)
	goTo(t, s, "ot")
	pids := join(t, s, 4)
	// Same clock for all: ties are broken by arrival, newest first.
	for i, txt := range []string{"a", "b", "c", "b"} {
		respondOK(t, s, pids[i], "ot", model.Answer{Text: txt})
	}
	r := s.Snapshot().Results
	if len(r.Entries) != 3 || r.Entries[0].Body != "b" || r.Entries[1].Body != "c" || r.Entries[2].Body != "a" {
		t.Fatalf("order %+v", r.Entries)
	}
}

func TestReplies_ModerationActsOnGroup(t *testing.T) {
	p := deck()
	p.Settings.TextModeration = true
	p.Settings.ResultsOnPhones = true
	_, s, ck, st := started(t, p)
	goTo(t, s, "ot")
	s.Control(Control{Action: "show_results"})
	pids := join(t, s, 5)
	for i, txt := range []string{"Pizza", "pizza.", "Tacos", "PIZZA"} {
		ck.add(time.Second)
		respondOK(t, s, pids[i], "ot", model.Answer{Text: txt})
	}
	r := s.Snapshot().Results
	if len(r.Entries) != 2 || r.Entries[0].Count != 3 || r.Entries[0].Status != store.StatusPending {
		t.Fatalf("pending groups %+v", r.Entries)
	}
	if pub := s.ParticipantSnapshot().Results; pub != nil && len(pub.Entries) != 0 {
		t.Fatalf("pending replies leaked %+v", pub.Entries)
	}
	// Approving the group approves all three in one atomic write.
	if err := s.Control(Control{Action: "entry_status", Target: r.Entries[0].ID, Status: store.StatusVisible}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "approval written", func() bool { return entryStatusOps(st, store.StatusVisible) == 3 })
	pub := s.ParticipantSnapshot().Results
	if len(pub.Entries) != 1 || pub.Entries[0].Body != "Pizza" || pub.Entries[0].Count != 3 {
		t.Fatalf("approved %+v", pub.Entries)
	}
	// A later identical reply waits in its own group, then joins.
	ck.add(time.Second)
	respondOK(t, s, pids[4], "ot", model.Answer{Text: "pizza"})
	r = s.Snapshot().Results
	if len(r.Entries) != 3 || r.Entries[0].Count != 3 || r.Entries[0].Status != store.StatusVisible {
		t.Fatalf("after new reply %+v", r.Entries)
	}
	var pending EntryView
	for _, e := range r.Entries {
		if e.Body == "pizza" {
			pending = e
		}
	}
	if pending.Status != store.StatusPending || pending.Count != 1 {
		t.Fatalf("new pending group %+v", r.Entries)
	}
	if err := s.Control(Control{Action: "entry_status", Target: pending.ID, Status: store.StatusVisible}); err != nil {
		t.Fatal(err)
	}
	if pub := s.ParticipantSnapshot().Results; len(pub.Entries) != 1 || pub.Entries[0].Count != 4 {
		t.Fatalf("joined %+v", pub.Entries)
	}
	// Hiding the visible group hides all four; "Tacos" stays pending.
	r = s.Snapshot().Results
	if err := s.Control(Control{Action: "entry_status", Target: r.Entries[0].ID, Status: store.StatusHidden}); err != nil {
		t.Fatal(err)
	}
	r = s.Snapshot().Results
	if len(r.Entries) != 2 || r.Entries[0].Count != 4 || r.Entries[0].Status != store.StatusHidden || r.Entries[1].Body != "Tacos" || r.Entries[1].Status != store.StatusPending {
		t.Fatalf("hidden %+v", r.Entries)
	}
	if pub := s.ParticipantSnapshot().Results; len(pub.Entries) != 0 {
		t.Fatalf("hidden group still public %+v", pub.Entries)
	}
}

func TestReplies_WordCloudModeratedAlone(t *testing.T) {
	p := deck()
	_, s, _, _ := started(t, p)
	goTo(t, s, "wc")
	pids := join(t, s, 2)
	respondOK(t, s, pids[0], "wc", model.Answer{Words: []string{"sun"}})
	respondOK(t, s, pids[1], "wc", model.Answer{Words: []string{"sun"}})
	s.mu.Lock()
	id := s.data("wc").entries[0].ID
	s.mu.Unlock()
	if err := s.Control(Control{Action: "entry_status", Target: id, Status: store.StatusHidden}); err != nil {
		t.Fatal(err)
	}
	r := s.Snapshot().Results
	if len(r.Words) != 1 || r.Words[0].Count != 1 {
		t.Fatalf("word cloud entries are moderated one by one: %+v", r.Words)
	}
}

func TestReplies_ThemesPointAtGroups(t *testing.T) {
	p := deck()
	_, s, ck, _ := started(t, p)
	goTo(t, s, "ot")
	pids := join(t, s, 4)
	for i, txt := range []string{"More climate action", "more climate action!", "Climate first", "Better coffee"} {
		ck.add(time.Second)
		respondOK(t, s, pids[i], "ot", model.Answer{Text: txt})
	}
	r, _ := s.ResultsFor("ot")
	if len(r.Themes) != 1 || r.Themes[0].Count != 3 || len(r.Themes[0].IDs) != 2 {
		t.Fatalf("themes %+v", r.Themes)
	}
	ids := map[string]bool{}
	for _, e := range r.Entries {
		ids[e.ID] = true
	}
	for _, id := range r.Themes[0].IDs {
		if !ids[id] {
			t.Fatalf("theme points at a reply that is not shown: %s in %+v", id, r.Entries)
		}
	}
}

func TestReplies_QuadrantNotesByArea(t *testing.T) {
	_, s, _, _ := started(t, exerciseDeck())
	pids := join(t, s, 3)
	respondOK(t, s, pids[0], "qn", model.Answer{Area: "a1", Text: "Strong team"})
	respondOK(t, s, pids[1], "qn", model.Answer{Area: "a1", Text: "strong team"})
	respondOK(t, s, pids[2], "qn", model.Answer{Area: "a2", Text: "Strong team"})
	r := s.Snapshot().Results
	if len(r.Entries) != 2 || r.Entries[0].Area != "a1" || r.Entries[0].Count != 2 || r.Entries[1].Area != "a2" || r.Entries[1].Count != 1 {
		t.Fatalf("notes %+v", r.Entries)
	}
	if r.Areas[0].Count != 2 {
		t.Fatalf("area counts are per note: %+v", r.Areas)
	}
}

func TestReplies_ShareSnapshotGrouped(t *testing.T) {
	p := deck()
	p.Settings.TextModeration = true
	_, s, _, _ := started(t, p)
	goTo(t, s, "ot")
	pids := join(t, s, 3)
	for i, txt := range []string{"Climate", "climate", "Coffee"} {
		respondOK(t, s, pids[i], "ot", model.Answer{Text: txt})
	}
	r := s.Snapshot().Results
	for _, e := range r.Entries {
		if e.Count == 2 {
			s.Control(Control{Action: "entry_status", Target: e.ID, Status: store.StatusVisible})
		}
	}
	v := s.ShareSnapshot().Results["ot"]
	if len(v.Entries) != 1 || v.Entries[0].Count != 2 || v.Entries[0].Status != "" {
		t.Fatalf("share %+v", v.Entries)
	}
	for _, th := range v.Themes {
		if len(th.IDs) != 1 || th.IDs[0] != v.Entries[0].ID {
			t.Fatalf("share themes %+v", v.Themes)
		}
	}
}

func TestReplies_BoundaryGroupsCapped(t *testing.T) {
	d := newSlideData(0)
	for i := 0; i < MaxEntriesShown+30; i++ {
		d.addEntry(&store.Entry{ID: fmt.Sprint("e", i), Body: fmt.Sprint("answer ", i%(MaxEntriesShown+10)), Status: store.StatusVisible, ParticipantID: fmt.Sprint("p", i), CreatedAt: int64(i)})
	}
	views, alias := groupedEntries(d, true, MaxEntriesShown)
	if len(views) != MaxEntriesShown || views[0].Count != 2 || len(alias) != 20 {
		t.Fatalf("%d groups, first %+v, %d aliases", len(views), views[0], len(alias))
	}
	if groupsReplies(model.WordCloud) || !groupsReplies(model.Prediction) {
		t.Fatal("grouped types")
	}
	if got := aliasIDs([]string{"a", "b", "c", "a"}, map[string]string{"b": "a"}); len(got) != 2 || got[0] != "a" || got[1] != "c" {
		t.Fatalf("alias %v", got)
	}
}

func TestReplies_SecurityRepeatsCountOnce(t *testing.T) {
	p := deck()
	_, s, ck, _ := started(t, p) // "ot" allows two answers per person
	goTo(t, s, "ot")
	pids := join(t, s, 2)
	respondOK(t, s, pids[0], "ot", model.Answer{Text: "Vote me"})
	ck.add(time.Second)
	respondOK(t, s, pids[0], "ot", model.Answer{Text: "vote me!"})
	r := s.Snapshot().Results
	if len(r.Entries) != 1 || r.Entries[0].Count != 1 {
		t.Fatalf("one person sending the same answer twice counts once: %+v", r.Entries)
	}
	respondOK(t, s, pids[1], "ot", model.Answer{Text: "VOTE ME"})
	if r := s.Snapshot().Results; r.Entries[0].Count != 2 {
		t.Fatalf("%+v", r.Entries)
	}
	// Moderating the group still covers all three replies.
	if err := s.Control(Control{Action: "entry_status", Target: r.Entries[0].ID, Status: store.StatusHidden}); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	for _, e := range s.data("ot").entries {
		if e.Status != store.StatusHidden {
			t.Errorf("not hidden: %+v", e)
		}
	}
	s.mu.Unlock()
}
