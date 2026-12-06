package server

import (
	"testing"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func TestAI_LogicGroupedRepliesCountAsVotes(t *testing.T) {
	sl := model.Slide{ID: "ot", Type: model.OpenText, Title: "Ideas"}
	res := &live.Results{Entries: []live.EntryView{
		{ID: "a", Body: "More breaks", Status: store.StatusVisible, Count: 3},
		{ID: "b", Body: "Hidden", Status: store.StatusHidden, Count: 2},
		{ID: "c", Body: "Shorter talks", Status: store.StatusVisible, Count: 1},
	}}
	items := slideItems(sl, res, false)
	if len(items) != 2 || items[0].Text != "More breaks" || items[0].Votes != 3 || items[1].Votes != 0 {
		t.Fatalf("%+v", items)
	}
}

func TestReplyView_SecurityControlAPI(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	e.admin.control(p.ID, live.Control{Action: "goto", Index: 2})
	a, b := e.join(p.Code), e.join(p.Code)
	a.respond("ot", model.Answer{Text: "Same answer"})
	b.respond("ot", model.Answer{Text: "same answer!"})
	var snap live.PresenterFrame
	e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/live", nil).json(t, &snap)
	if snap.Results == nil || len(snap.Results.Entries) != 1 || snap.Results.Entries[0].Count != 2 {
		t.Fatalf("grouped entries %+v", snap.Results)
	}
	id := snap.Results.Entries[0].ID
	if r := e.admin.control(p.ID, live.Control{Action: "replies_zoom", Target: id}); r.code != 200 {
		t.Fatalf("zoom: %d %s", r.code, r.body)
	}
	e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/live", nil).json(t, &snap)
	if snap.Replies == nil || snap.Replies.Zoom == nil || snap.Replies.Zoom.Body != "Same answer" || snap.Replies.Zoom.Count != 2 {
		t.Fatalf("zoom view %+v", snap.Replies)
	}
	if r := e.admin.control(p.ID, live.Control{Action: "replies_scroll", Index: 5}); r.code != 400 {
		t.Fatalf("scroll past the end: %d", r.code)
	}
	if r := e.admin.control(p.ID, live.Control{Action: "replies_zoom", Target: "nope"}); r.code != 404 {
		t.Fatalf("unknown reply: %d", r.code)
	}
	// Participants cannot drive the big screen.
	if r := a.do("POST", "/api/v1/presentations/"+p.ID+"/live", live.Control{Action: "replies_unzoom"}); r.code != 401 && r.code != 403 {
		t.Fatalf("participant control: %d", r.code)
	}
	if r := e.admin.control(p.ID, live.Control{Action: "replies_unzoom"}); r.code != 200 {
		t.Fatalf("unzoom: %d", r.code)
	}
}
