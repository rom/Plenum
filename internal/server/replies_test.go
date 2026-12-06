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
