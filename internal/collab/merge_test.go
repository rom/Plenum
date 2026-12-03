package collab

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
)

// deck returns a normalised presentation with slides a, b, c at revision
// rev, every part stamped at rev 1 by "alice".
func deck(t *testing.T) *model.Presentation {
	t.Helper()
	p := &model.Presentation{ID: "p1", Title: "Deck", Revision: 1, Slides: []model.Slide{
		{ID: "a", Type: model.Content, Title: "A"},
		{ID: "b", Type: model.Content, Title: "B"},
		{ID: "c", Type: model.Content, Title: "C"},
	}}
	if err := model.Normalize(p); err != nil {
		t.Fatal(err)
	}
	Stamp(&model.Presentation{}, p, 1, "alice")
	return p
}

// save applies a patch as the server does and returns the new document.
func save(t *testing.T, cur *model.Presentation, p Patch, by string) (*model.Presentation, []Conflict) {
	t.Helper()
	next, conflicts, err := Apply(cur, p)
	if err != nil {
		t.Fatal(err)
	}
	PruneBranches(next)
	if err := model.Normalize(next); err != nil {
		t.Fatal(err)
	}
	if ch := Stamp(cur, next, cur.Revision+1, by); ch.Any() {
		next.Revision = cur.Revision + 1
	}
	return next, conflicts
}

func ids(p *model.Presentation) string {
	var out []string
	for _, s := range p.Slides {
		out = append(out, s.ID)
	}
	return strings.Join(out, ",")
}

func edit(p *model.Presentation, id, title string) SlidePatch {
	s, _ := p.SlideByID(id)
	cp := *s
	cp.Title = title
	return SlidePatch{Base: p.Collab.SlideStamp(id).Rev, Slide: cp}
}

func TestMerge_LogicDifferentSlidesMerge(t *testing.T) {
	base := deck(t)
	// Alice and Bob both start from revision 1.
	r2, c := save(t, base, Patch{Slides: []SlidePatch{edit(base, "a", "Alice")}}, "alice")
	if len(c) != 0 {
		t.Fatal(c)
	}
	r3, c := save(t, r2, Patch{Slides: []SlidePatch{edit(base, "b", "Bob")}}, "bob")
	if len(c) != 0 {
		t.Fatalf("different slides conflicted: %+v", c)
	}
	if r3.Slides[0].Title != "Alice" || r3.Slides[1].Title != "Bob" || r3.Revision != 3 {
		t.Fatalf("merge lost an edit: %+v", r3.Slides)
	}
	if st := r3.Collab.SlideStamp("b"); st.Rev != 3 || st.By != "bob" {
		t.Fatalf("stamp %+v", st)
	}
	if st := r3.Collab.SlideStamp("a"); st.Rev != 2 || st.By != "alice" {
		t.Fatalf("stamp %+v", st)
	}
}

func TestMerge_LogicSameSlideConflicts(t *testing.T) {
	base := deck(t)
	r2, _ := save(t, base, Patch{Slides: []SlidePatch{edit(base, "a", "Alice")}}, "alice")
	r3, c := save(t, r2, Patch{Slides: []SlidePatch{edit(base, "a", "Bob"), edit(base, "c", "Bob C")}}, "bob")
	if len(c) != 1 || c[0].SlideID != "a" || c[0].Reason != ReasonEdited || c[0].By != "alice" || c[0].Rev != 2 || c[0].Theirs.Title != "Alice" {
		t.Fatalf("conflict %+v", c)
	}
	if r3.Slides[0].Title != "Alice" || r3.Slides[2].Title != "Bob C" {
		t.Fatalf("conflicting part must keep theirs, the rest must merge: %+v", r3.Slides)
	}
	// Keep mine: re-send with the conflict's revision as the base.
	mine := edit(base, "a", "Bob")
	mine.Base = c[0].Rev
	r4, c := save(t, r3, Patch{Slides: []SlidePatch{mine}}, "bob")
	if len(c) != 0 || r4.Slides[0].Title != "Bob" {
		t.Fatalf("keep mine failed: %+v %+v", c, r4.Slides[0])
	}
}

func TestMerge_LogicSettingsVersusSlides(t *testing.T) {
	base := deck(t)
	r2, _ := save(t, base, Patch{Settings: &SettingsPatch{Base: 1, Title: "Renamed", Settings: base.Settings}}, "alice")
	r3, c := save(t, r2, Patch{Slides: []SlidePatch{edit(base, "b", "Bob")}}, "bob")
	if len(c) != 0 || r3.Title != "Renamed" || r3.Slides[1].Title != "Bob" {
		t.Fatalf("settings vs slide should merge: %+v %q", c, r3.Title)
	}
	// Both changing the settings conflicts.
	_, c = save(t, r3, Patch{Settings: &SettingsPatch{Base: 1, Title: "Mine", Settings: base.Settings}}, "bob")
	if len(c) != 1 || c[0].Kind != "settings" || c[0].By != "alice" {
		t.Fatalf("settings conflict %+v", c)
	}
}

func TestMerge_LogicAddDeleteAndOrder(t *testing.T) {
	base := deck(t)
	// Alice adds d after a; Bob deletes c and moves b first.
	newD := model.Slide{ID: "d", Type: model.Content, Title: "D"}
	r2, _ := save(t, base, Patch{Slides: []SlidePatch{{Slide: newD}}, Order: &OrderPatch{Base: 1, IDs: []string{"a", "d", "b", "c"}}}, "alice")
	if ids(r2) != "a,d,b,c" {
		t.Fatal(ids(r2))
	}
	r3, c := save(t, r2, Patch{Deleted: []Deletion{{ID: "c", Base: 1}}, Order: &OrderPatch{Base: 1, IDs: []string{"b", "a"}}}, "bob")
	if len(c) != 0 {
		t.Fatal(c)
	}
	// Bob's order wins for what he knew; Alice's new slide stays after a.
	if ids(r3) != "b,a,d" {
		t.Fatalf("order %s", ids(r3))
	}
	if r3.Collab.Order.By != "bob" {
		t.Fatalf("order stamp %+v", r3.Collab.Order)
	}
	if _, ok := r3.Collab.Slides["c"]; ok {
		t.Fatal("stamp of deleted slide kept")
	}
}

func TestMerge_LogicNewSlideWithoutOrderGoesLast(t *testing.T) {
	base := deck(t)
	r2, _ := save(t, base, Patch{Slides: []SlidePatch{{Slide: model.Slide{ID: "z", Type: model.Content, Title: "Z"}}}}, "alice")
	if ids(r2) != "a,b,c,z" {
		t.Fatal(ids(r2))
	}
}

func TestMerge_LogicEditDeletedSlide(t *testing.T) {
	base := deck(t)
	r2, _ := save(t, base, Patch{Deleted: []Deletion{{ID: "b", Base: 1}}, Order: &OrderPatch{Base: 1, IDs: []string{"a", "c"}}}, "alice")
	r3, c := save(t, r2, Patch{Slides: []SlidePatch{edit(base, "b", "Bob")}}, "bob")
	if len(c) != 1 || c[0].Reason != ReasonDeleted || c[0].Theirs != nil || c[0].By != "alice" || c[0].Rev != 0 {
		t.Fatalf("conflict %+v", c)
	}
	if ids(r3) != "a,c" {
		t.Fatal(ids(r3))
	}
	// Keep mine re-adds the slide (base 0).
	mine := edit(base, "b", "Bob")
	mine.Base = 0
	r4, c := save(t, r3, Patch{Slides: []SlidePatch{mine}}, "bob")
	if len(c) != 0 || ids(r4) != "a,c,b" {
		t.Fatalf("%+v %s", c, ids(r4))
	}
}

func TestMerge_LogicDeleteEditedSlide(t *testing.T) {
	base := deck(t)
	r2, _ := save(t, base, Patch{Slides: []SlidePatch{edit(base, "b", "Alice")}}, "alice")
	r3, c := save(t, r2, Patch{Deleted: []Deletion{{ID: "b", Base: 1}}, Order: &OrderPatch{Base: 1, IDs: []string{"a", "c"}}}, "bob")
	if len(c) != 1 || c[0].Reason != ReasonEditedDeleted || c[0].Theirs.Title != "Alice" {
		t.Fatalf("conflict %+v", c)
	}
	// The edited slide survives at its place even though Bob's order
	// omitted it.
	if ids(r3) != "a,b,c" {
		t.Fatal(ids(r3))
	}
	// Deleting something already gone is a no-op.
	r4, c := save(t, r3, Patch{Deleted: []Deletion{{ID: "zz", Base: 1}}}, "bob")
	if len(c) != 0 || r4.Revision != r3.Revision {
		t.Fatal("no-op changed something")
	}
}

func TestMerge_EdgeNilCollabMeta(t *testing.T) {
	p := deck(t)
	p.Collab = nil // a presentation saved before revisions existed
	next, c, err := Apply(p, Patch{Settings: &SettingsPatch{Title: "T"}, Deleted: []Deletion{{ID: "a"}}, Slides: []SlidePatch{{Base: 0, Slide: model.Slide{ID: "x", Type: model.Content, Title: "X"}}, {Base: 5, Slide: model.Slide{ID: "gone", Type: model.Content}}}})
	if err != nil || len(c) != 1 || c[0].By != "" {
		t.Fatalf("%v %+v", err, c)
	}
	if next.Title != "T" || ids(next) != "b,c,x" {
		t.Fatalf("%q %s", next.Title, ids(next))
	}
	if (&Patch{}).Empty() != true || (&Patch{Order: &OrderPatch{}}).Empty() {
		t.Fatal("Empty")
	}
	var nilMeta *model.CollabMeta
	if nilMeta.SlideStamp("a").Rev != 0 {
		t.Fatal("nil meta")
	}
}

func TestMerge_MalformedPatch(t *testing.T) {
	p := deck(t)
	big := make([]SlidePatch, model.MaxSlides+1)
	bigDel := make([]Deletion, model.MaxSlides+1)
	cases := map[string]Patch{
		"bad id":        {Slides: []SlidePatch{{Slide: model.Slide{ID: "../x"}}}},
		"duplicate":     {Slides: []SlidePatch{{Slide: model.Slide{ID: "a"}}, {Slide: model.Slide{ID: "a"}}}},
		"delete+edit":   {Slides: []SlidePatch{{Slide: model.Slide{ID: "a"}}}, Deleted: []Deletion{{ID: "a"}}},
		"bad delete id": {Deleted: []Deletion{{ID: ""}}},
		"bad order id":  {Order: &OrderPatch{IDs: []string{"a", "<b>"}}},
		"too many":      {Slides: big},
		"too many del":  {Deleted: bigDel},
		"long order":    {Order: &OrderPatch{IDs: make([]string, 2*model.MaxSlides+1)}},
	}
	for name, c := range cases {
		_, _, err := Apply(p, c)
		var ve *model.ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestStamp_DeterminismUnchangedIsNoop(t *testing.T) {
	p := deck(t)
	next := Clone(p)
	if ch := Stamp(p, next, 2, "bob"); ch.Any() {
		t.Fatalf("identical document stamped: %+v", ch)
	}
	if !reflect.DeepEqual(next.Collab, p.Collab) {
		t.Fatal("stamps changed")
	}
	next.Archived = true
	if ch := Stamp(p, next, 2, "bob"); !ch.Settings || ch.Order || len(ch.Slides) != 0 {
		t.Fatalf("%+v", ch)
	}
}

func TestPruneBranches_LogicDropsInvalidJumps(t *testing.T) {
	p := &model.Presentation{Title: "S", Settings: model.Settings{Pace: "audience"}, Slides: []model.Slide{
		{ID: "q1", Type: model.MultipleChoice, Title: "Q1", Options: []model.Option{{ID: "o1", Label: "x"}},
			Branching: &model.Branching{Rules: []model.BranchRule{{Option: "o1", Goto: "gone"}, {Option: "o1", Goto: "q2"}, {Option: "o1", Goto: model.EndSurvey}}, Otherwise: "q0"}},
		{ID: "q2", Type: model.OpenText, Title: "Q2"},
		{ID: "q0", Type: model.OpenText, Title: "Q0", Branching: &model.Branching{Otherwise: "q2"}},
	}}
	if n := PruneBranches(p); n != 2 {
		t.Fatalf("removed %d", n)
	}
	b := p.Slides[0].Branching
	if len(b.Rules) != 2 || b.Otherwise != "q0" {
		t.Fatalf("%+v", b)
	}
	if p.Slides[2].Branching.Otherwise != "" {
		t.Fatal("backward jump kept")
	}
}
