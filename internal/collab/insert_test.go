package collab

import (
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func slideIDs(p *model.Presentation) string {
	var out []string
	for _, s := range p.Slides {
		out = append(out, s.ID)
	}
	return strings.Join(out, ",")
}

func TestInsertAfter_LogicAnchors(t *testing.T) {
	cur := &model.Presentation{Title: "x", Slides: []model.Slide{{ID: "a"}, {ID: "b"}, {ID: "c"}}}
	n := model.Slide{ID: "n", Type: model.OpenText, Title: "N"}
	cases := []struct {
		after  string
		seenAt int
		want   string
		idx    int
		anchor string
	}{
		{"a", 0, "a,n,b,c", 1, AnchorFound},
		{"c", -1, "a,b,c,n", 3, AnchorFound},
		{"b", 0, "a,b,n,c", 2, AnchorMoved},
		{"gone", 1, "a,b,c,n", 3, AnchorMissing},
		{"", -1, "a,b,c,n", 3, AnchorMissing},
	}
	for _, c := range cases {
		next, idx, anchor := InsertAfter(cur, n, c.after, c.seenAt)
		if slideIDs(next) != c.want || idx != c.idx || anchor != c.anchor {
			t.Errorf("after %q: %s %d %s", c.after, slideIDs(next), idx, anchor)
		}
	}
	if slideIDs(cur) != "a,b,c" {
		t.Fatal("input modified")
	}
	empty := &model.Presentation{Title: "x"}
	if next, idx, anchor := InsertAfter(empty, n, "a", 0); slideIDs(next) != "n" || idx != 0 || anchor != AnchorMissing {
		t.Fatalf("empty: %s %d %s", slideIDs(next), idx, anchor)
	}
}

// An insert merges with an editor's patch based on the revision before it:
// the editor's order does not mention the new slide, which stays after its
// stored predecessor.
func TestInsertAfter_LogicMergesWithOlderPatch(t *testing.T) {
	base := &model.Presentation{Title: "x", Slides: []model.Slide{{ID: "a", Type: model.Content, Title: "A"}, {ID: "b", Type: model.Content, Title: "B"}}}
	Stamp(&model.Presentation{}, base, 1, "u")
	ins, _, _ := InsertAfter(base, model.Slide{ID: "n", Type: model.Content, Title: "N"}, "a", 0)
	Stamp(base, ins, 2, "presenter")
	edited := model.Slide{ID: "b", Type: model.Content, Title: "B2"}
	got, conflicts, err := Apply(ins, Patch{Revision: 1, Slides: []SlidePatch{{Base: 1, Slide: edited}},
		Order: &OrderPatch{Base: 1, IDs: []string{"b", "a"}}})
	if err != nil || len(conflicts) != 0 {
		t.Fatal(err, conflicts)
	}
	if slideIDs(got) != "b,a,n" || got.Slides[0].Title != "B2" {
		t.Fatalf("%s %s", slideIDs(got), got.Slides[0].Title)
	}
}

func TestFollowUpID_Edge(t *testing.T) {
	a := FollowUpID("p", "u", "r")
	if a != FollowUpID("p", "u", "r") || !model.ValidID(a) || len(a) != 16 {
		t.Fatalf("%q", a)
	}
	for _, b := range []string{FollowUpID("p", "u2", "r"), FollowUpID("p2", "u", "r"), FollowUpID("p", "u", "r2"), FollowUpID("pu", "", "r")} {
		if b == a {
			t.Fatal("collision")
		}
	}
}
