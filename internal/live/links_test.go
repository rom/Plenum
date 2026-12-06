package live

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// linkedDecks returns two presentations; the first links to the second.
func linkedDecks() (*model.Presentation, *model.Presentation) {
	a := &model.Presentation{ID: "presa", Title: "Intro", Code: "111111", Slides: []model.Slide{
		{ID: "a1", Type: model.MultipleChoice, Title: "Pick", Options: []model.Option{opt("x", "X"), opt("y", "Y")},
			Links: []model.SlideLink{{Presentation: "presb", Slide: "b2", Label: "Deep dive"}}},
		{ID: "a2", Type: model.Content, Title: "End"},
	}}
	b := &model.Presentation{ID: "presb", Title: "Deep dive", Code: "222222", Slides: []model.Slide{
		{ID: "b0", Type: model.Content, Title: "Hidden", Hidden: true},
		{ID: "b1", Type: model.Content, Title: "Start"},
		{ID: "b2", Type: model.MultipleChoice, Title: "Vote", Options: []model.Option{opt("p", "P"), opt("q", "Q")}},
	}}
	for _, p := range []*model.Presentation{a, b} {
		if err := model.Normalize(p); err != nil {
			panic(err)
		}
	}
	return a, b
}

func TestLinks_EnterAndLeave(t *testing.T) {
	a, b := linkedDecks()
	st := newFake(a, b)
	m, ck := newMgr(t, st, cfg())
	ctx := context.Background()
	sa, err := m.Get(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	sb, err := m.Get(ctx, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := sa.Control(Control{Action: "start"}); err != nil {
		t.Fatal(err)
	}
	pa := join(t, sa, 1)[0]
	if _, err := sa.Respond(pa, "a1", model.Answer{Choices: []string{"x"}}); err != nil {
		t.Fatal(err)
	}

	// Enter the target at its linked slide, with the way back.
	stack := []LinkFrame{{ID: a.ID, Slide: "a1", Title: "Intro", Via: ViaLink}}
	found, err := sb.EnterLinked("b2", stack)
	if err != nil || !found {
		t.Fatalf("enter: %v %v", found, err)
	}
	bs := sb.State()
	if !bs.Active || bs.SlideIndex != 2 || len(bs.LinkStack) != 1 || bs.LinkStack[0].Slide != "a1" || bs.StartedAt == 0 {
		t.Fatalf("target state: %+v", bs)
	}
	// The way back is saved at once (another node or a restart reads it).
	var saved State
	st.mu.Lock()
	raw := st.state[b.ID]
	st.mu.Unlock()
	if err := json.Unmarshal(raw, &saved); err != nil || len(saved.LinkStack) != 1 {
		t.Fatalf("saved state: %s %v", raw, err)
	}

	// The origin hands over: it stops, keeps its slide and tells phones.
	ck.add(time.Second)
	if err := sa.LeaveTo(LinkTarget{ID: b.ID, Title: "Deep dive", Code: "222222"}); err != nil {
		t.Fatal(err)
	}
	as := sa.State()
	if as.Active || as.SlideIndex != 0 || as.Forward == nil || as.Forward.At != ck.now().UnixMilli() {
		t.Fatalf("origin state: %+v", as)
	}
	pf := sa.ParticipantSnapshot()
	if pf.Follow == nil || pf.Follow.Code != "222222" || pf.Follow.Title != "Deep dive" || pf.Active {
		t.Fatalf("participant frame: %+v", pf.Follow)
	}
	// Answers to the origin are closed now.
	if _, err := sa.Respond(pa, "a1", model.Answer{Choices: []string{"y"}}); err != ErrClosed {
		t.Fatalf("answer after hand-over: %v", err)
	}
	// A phone that follows joins the target as its own participant; the
	// answer is stored against the target presentation.
	pb := join(t, sb, 1)[0]
	if _, err := sb.Respond(pb, "b2", model.Answer{Choices: []string{"p"}}); err != nil {
		t.Fatal(err)
	}
	m.Flush()
	var forA, forB int
	st.mu.Lock()
	ops := append([]store.Op(nil), st.ops...)
	st.mu.Unlock()
	for _, op := range ops {
		if r, ok := op.(store.PutResponse); ok {
			switch r.R.PresentationID {
			case a.ID:
				forA++
				if r.R.SlideID != "a1" {
					t.Errorf("answer for A on %s", r.R.SlideID)
				}
			case b.ID:
				forB++
				if r.R.SlideID != "b2" {
					t.Errorf("answer for B on %s", r.R.SlideID)
				}
			}
		}
	}
	if forA != 1 || forB != 1 {
		t.Fatalf("answers: A %d, B %d", forA, forB)
	}

	// Back: the origin is entered again at the slide it was left at; its
	// hand-over ends, and the target hands over to it.
	if _, err := sa.EnterLinked("a1", nil); err != nil {
		t.Fatal(err)
	}
	if err := sb.LeaveTo(LinkTarget{ID: a.ID, Title: "Intro", Code: "111111"}); err != nil {
		t.Fatal(err)
	}
	if f := sa.ParticipantSnapshot(); f.Follow != nil || !f.Active {
		t.Fatalf("origin after back: %+v", f.Follow)
	}
	if f := sb.ParticipantSnapshot(); f.Follow == nil || f.Follow.Code != "111111" {
		t.Fatalf("target after back: %+v", f.Follow)
	}
	// The earlier answer on the origin is still there.
	if r, _ := sa.ResultsFor("a1"); r == nil || r.Respondents != 1 {
		t.Fatalf("origin results after back: %+v", r)
	}
}

func TestLinks_EnterFallbacks(t *testing.T) {
	_, b := linkedDecks()
	_, s, _, _ := started(t, b)
	// A target slide that no longer exists starts at the first visible
	// slide and says so.
	found, err := s.EnterLinked("gone", nil)
	if err != nil || found {
		t.Fatalf("missing slide: %v %v", found, err)
	}
	if s.State().SlideIndex != 1 {
		t.Fatalf("index %d, want first visible", s.State().SlideIndex)
	}
	// Start of the presentation (no slide).
	if err := s.Control(Control{Action: "goto", Index: 2}); err != nil {
		t.Fatal(err)
	}
	if found, _ := s.EnterLinked("", nil); !found || s.State().SlideIndex != 1 {
		t.Fatalf("start: %v %d", found, s.State().SlideIndex)
	}
	// The way back is bounded: the oldest entries are forgotten.
	long := make([]LinkFrame, MaxLinkDepth+5)
	for i := range long {
		long[i] = LinkFrame{ID: "p" + strings.Repeat("x", i%3+1), Title: strings.Repeat("t", 300), Via: ViaLink}
	}
	long[len(long)-1].ID = "newest"
	if _, err := s.EnterLinked("", long); err != nil {
		t.Fatal(err)
	}
	st := s.State().LinkStack
	if len(st) != MaxLinkDepth || st[len(st)-1].ID != "newest" || len([]rune(st[0].Title)) > 200 {
		t.Fatalf("stack: %d %+v", len(st), st[len(st)-1])
	}
	// link_clear forgets the way back.
	if err := s.Control(Control{Action: "link_clear"}); err != nil {
		t.Fatal(err)
	}
	if len(s.State().LinkStack) != 0 {
		t.Fatal("stack not cleared")
	}
}

func TestLinks_LeaveRulesAndProjections(t *testing.T) {
	a, _ := linkedDecks()
	a.Settings.JoinQROnly = true
	a.Settings.Next = &model.ChainNext{Presentation: "presn", Title: "Part two"}
	_, s, _, _ := started(t, a)
	if err := s.LeaveTo(LinkTarget{ID: a.ID}); err != ErrBadAction {
		t.Fatalf("leave to itself: %v", err)
	}
	if err := s.LeaveTo(LinkTarget{}); err != ErrBadAction {
		t.Fatalf("leave to nothing: %v", err)
	}
	// A QR-only target: phones get no code (they scan the big screen).
	if err := s.LeaveTo(LinkTarget{ID: "presb", Title: "Deep dive", Code: "222222", QROnly: true}); err != nil {
		t.Fatal(err)
	}
	f := s.ParticipantSnapshot()
	if f.Follow == nil || f.Follow.Code != "" || !f.Follow.QROnly {
		t.Fatalf("qr-only follow: %+v", f.Follow)
	}
	s.mu.Lock()
	s.state.LinkStack = []LinkFrame{{ID: "presz", Title: "Secret"}}
	scr := string(s.frame(AudienceScreen))
	pres := s.presenterFrame()
	s.mu.Unlock()
	// Embeds (screen frames) never name other presentations.
	if strings.Contains(scr, "presb") || strings.Contains(scr, "presz") || strings.Contains(scr, "presn") || strings.Contains(scr, `"links"`) {
		t.Fatalf("screen frame leaks links: %s", scr)
	}
	if pres.State.Forward == nil || len(pres.State.LinkStack) != 1 || pres.Settings.Next == nil {
		t.Fatalf("presenter frame: %+v", pres.State)
	}
	// Presenting it again ends the hand-over.
	if err := s.Control(Control{Action: "start"}); err != nil {
		t.Fatal(err)
	}
	if f := s.ParticipantSnapshot(); f.Follow != nil {
		t.Fatal("follow after restart")
	}
	// Rehearsal runs cannot follow links.
	s.mu.Lock()
	s.rehearsal = &RehearsalView{Mode: ModeRehearsal}
	s.mu.Unlock()
	if _, err := s.EnterLinked("", nil); err != ErrBadAction {
		t.Fatalf("rehearsal enter: %v", err)
	}
	if err := s.LeaveTo(LinkTarget{ID: "presb"}); err != ErrBadAction {
		t.Fatalf("rehearsal leave: %v", err)
	}
}

func TestLinks_StackHelpers(t *testing.T) {
	if !ValidVia(ViaLink) || !ValidVia(ViaChain) || !ValidVia(ViaAuto) || ValidVia("") || ValidVia("jump") {
		t.Fatal("ValidVia")
	}
	st := []LinkFrame{{Via: ViaAuto}, {Via: ViaLink}, {Via: ViaAuto}, {Via: ViaAuto}}
	if n := AutoHops(st); n != 2 {
		t.Fatalf("AutoHops %d", n)
	}
	if AutoHops(nil) != 0 || AutoHops([]LinkFrame{{Via: ViaChain}}) != 0 {
		t.Fatal("AutoHops of no automatic steps")
	}
}
