package live

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/moderation"
	"github.com/rom/plenum/internal/store"
)

// allTypesDeck has one slide of every interactive type and quiz kind.
func allTypesDeck() *model.Presentation {
	p := &model.Presentation{ID: "presall", Title: "Everything", Code: "112233",
		Settings: model.Settings{QAEnabled: true, Reactions: true, Nicknames: true, Language: "sv"}}
	for prefix, d := range map[string]*model.Presentation{"a": deck(), "b": newDeck(), "c": questionDeck()} {
		for _, sl := range d.Slides {
			sl.ID = prefix + "_" + sl.ID
			p.Slides = append(p.Slides, sl)
		}
	}
	sort.SliceStable(p.Slides, func(i, j int) bool { return p.Slides[i].ID < p.Slides[j].ID })
	p.Slides = append(p.Slides, model.Slide{ID: "d_mc_multi", Type: model.MultipleChoice, Title: "Multi", MultiSelect: true, MaxChoices: 2,
		Options: []model.Option{opt("a", "A"), opt("b", "B"), opt("c", "C")}},
		model.Slide{ID: "d_img", Type: model.ImageChoice, Title: "Img", Options: []model.Option{{ID: "i1", Label: "One", Image: "/media/aaaaaaaaaaaaaaaa", Alt: "one"}, {ID: "i2", Label: "Two", Image: "/media/bbbbbbbbbbbbbbbb", Alt: "two"}}},
		model.Slide{ID: "d_sl", Type: model.Slider, Title: "Slider", MinValue: 0, MaxValue: 10, Step: 0.5})
	for _, sl := range puzzleDeck().Slides {
		if sl.Type.IsPuzzle() && sl.PoolFrom == "" {
			sl.ID = "e_" + sl.ID
			p.Slides = append(p.Slides, sl)
		}
	}
	if err := model.Normalize(p); err != nil {
		panic(err)
	}
	return p
}

type sbx struct {
	b  *Sandbox
	ck *clock
}

func newSbx(t *testing.T, c SandboxConfig) *sbx {
	t.Helper()
	c.Tick = time.Hour // the tests step by hand
	c.Engine = cfg()
	c.Engine.MaxQuestionsPerSession = 100
	b := NewSandbox(c, moderation.New(nil, nil), quiet)
	ck := &clock{t: time.UnixMilli(1_700_000_000_000)}
	b.now, b.m.now = ck.now, ck.now
	t.Cleanup(b.Close)
	return &sbx{b: b, ck: ck}
}

// run advances the clock by d in steps of 100ms.
func (x *sbx) run(d time.Duration) {
	for el := time.Duration(0); el < d; el += 100 * time.Millisecond {
		x.ck.add(100 * time.Millisecond)
		x.b.Step(x.ck.now())
	}
}

func (x *sbx) start(t *testing.T, p *model.Presentation, o SimOptions) *Run {
	t.Helper()
	r, err := x.b.Start(context.Background(), StartOptions{Presentation: p, Mode: ModeRehearsal, Owner: "u1", Code: "11223344", AllowJoin: true, Sim: o})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSimulator_AnswersEveryType(t *testing.T) {
	x := newSbx(t, SandboxConfig{})
	p := allTypesDeck()
	r := x.start(t, p, SimOptions{Participants: 40, Skill: 0.6, Seed: 7})
	x.run(15 * time.Second)
	if st := r.sim.Stats(); st.Joined != 40 {
		t.Fatalf("joined %+v", st)
	}
	s := r.Session()
	for i, sl := range p.Slides {
		if err := s.Control(Control{Action: "goto", Index: i}); err != nil {
			t.Fatal(err)
		}
		x.run(time.Duration(max(25, sl.TimeLimit+2)) * time.Second)
		if !sl.Type.Interactive() {
			continue
		}
		s.mu.Lock()
		n := 0
		if d := s.slides[sl.ID]; d != nil {
			n = d.respondents()
		}
		s.mu.Unlock()
		if n < 20 || n > 40 {
			t.Errorf("%s (%s %s): %d respondents", sl.ID, sl.Type, sl.QuizKind, n)
		}
	}
	st := r.sim.Stats()
	if st.Questions == 0 || st.Upvotes == 0 || st.Reactions == 0 || st.Changed == 0 {
		t.Fatalf("ambient activity missing: %+v", st)
	}
	// Nicknames were set and words come from the Swedish bank.
	s.mu.Lock()
	nicks := 0
	for _, pp := range s.participants {
		if pp.nickname != "" {
			nicks++
		}
	}
	words := s.results(&p.Slides[indexOf(p, "a_wc")], false)
	s.mu.Unlock()
	if nicks == 0 {
		t.Fatal("no nicknames")
	}
	sv := map[string]bool{}
	for _, w := range simBanks["sv"].words {
		sv[w] = true
	}
	if len(words.Words) == 0 || !sv[words.Words[0].Text] {
		t.Fatalf("words %+v", words.Words)
	}
}

func indexOf(p *model.Presentation, id string) int {
	_, i := p.SlideByID(id)
	return i
}

// quizCorrect plays the choice quiz and returns the share of correct
// answers.
func quizCorrect(t *testing.T, skill float64) float64 {
	x := newSbx(t, SandboxConfig{})
	p := deck()
	r := x.start(t, p, SimOptions{Participants: 100, Skill: skill, Seed: 3})
	x.run(13 * time.Second)
	s := r.Session()
	goTo(t, s, "qz")
	x.run(10 * time.Second)
	s.mu.Lock()
	defer s.mu.Unlock()
	right, all := 0, 0
	for _, resp := range s.slides["qz"].responses {
		all++
		if resp.Score > 0 {
			right++
		}
	}
	if all < 50 {
		t.Fatalf("only %d quiz answers", all)
	}
	return float64(right) / float64(all)
}

func TestSimulator_SkillControlsCorrectness(t *testing.T) {
	low, mid, high := quizCorrect(t, 0), quizCorrect(t, 0.5), quizCorrect(t, 1)
	if !(low < 0.2 && high > 0.8 && mid > 0.25 && mid < 0.75) {
		t.Fatalf("correct shares: skill 0 %.2f, 0.5 %.2f, 1 %.2f", low, mid, high)
	}
}

// answersByIndex returns each synthetic participant's answers by index.
func answersByIndex(r *Run) map[int]map[string]string {
	s, sm := r.sess, r.sim
	idx := map[string]int{}
	for i, id := range sm.ids {
		idx[id] = i
	}
	out := map[int]map[string]string{}
	s.mu.Lock()
	defer s.mu.Unlock()
	for sid, d := range s.slides {
		for pid, resp := range d.responses {
			if out[idx[pid]] == nil {
				out[idx[pid]] = map[string]string{}
			}
			a := resp.Answer
			if a.Buckets != nil && sid == "c_ma" {
				a.Buckets = nil // opaque per-session ids
			}
			b, _ := json.Marshal(a)
			out[idx[pid]][sid] = string(b)
		}
		for _, e := range d.entries {
			if out[idx[e.ParticipantID]] == nil {
				out[idx[e.ParticipantID]] = map[string]string{}
			}
			out[idx[e.ParticipantID]][sid+"/"+e.ID[:0]] += e.Body + "|"
		}
	}
	return out
}

func TestSimulator_DeterministicWithSeed(t *testing.T) {
	play := func(seed uint64) map[int]map[string]string {
		x := newSbx(t, SandboxConfig{})
		p := allTypesDeck()
		r := x.start(t, p, SimOptions{Participants: 25, Skill: 0.5, Seed: seed})
		x.run(14 * time.Second)
		for _, id := range []string{"a_mc", "a_wc", "a_sc", "b_pt", "c_np", "c_ma", "c_or"} {
			if err := r.sess.Control(Control{Action: "goto", Index: indexOf(p, id)}); err != nil {
				t.Fatal(err)
			}
			x.run(15 * time.Second)
		}
		return answersByIndex(r)
	}
	a, b, c := play(11), play(11), play(12)
	if len(a) == 0 || !reflect.DeepEqual(a, b) {
		t.Fatal("same seed, different answers")
	}
	if reflect.DeepEqual(a, c) {
		t.Fatal("different seeds, same answers")
	}
}

func TestSimulator_PauseAndSpeed(t *testing.T) {
	x := newSbx(t, SandboxConfig{})
	r := x.start(t, deck(), SimOptions{Participants: 50, Seed: 1})
	r.sim.SetPaused(true)
	x.run(30 * time.Second)
	if st := r.sim.Stats(); st.Joined != 0 {
		t.Fatalf("paused but %d joined", st.Joined)
	}
	if v := r.sess.Snapshot().Rehearsal; v == nil || !v.Paused || v.Mode != ModeRehearsal || v.Synthetic != 50 {
		t.Fatalf("view %+v", v)
	}
	r.sim.SetPaused(false)
	r.sim.SetSpeed(4)
	x.run(3500 * time.Millisecond) // 14 s of simulator time
	if st := r.sim.Stats(); st.Joined != 50 {
		t.Fatalf("at 4x everyone should have joined: %+v", st)
	}
	if v := r.sess.Snapshot().Rehearsal; v.Speed != 4 || v.Joined != 50 {
		t.Fatalf("view %+v", v)
	}
	r.sim.SetSpeed(100)
	if r.sim.speed != MaxSimSpeed {
		t.Fatal("speed not clamped")
	}
	r.sim.SetSpeed(0.01)
	if r.sim.speed != MinSimSpeed {
		t.Fatal("speed not clamped")
	}
}

func TestSandbox_IsolatedFromRealSession(t *testing.T) {
	// A real session of the same presentation runs at the same time.
	p := deck()
	realM, realS, _, realSt := started(t, p)
	x := newSbx(t, SandboxConfig{})
	r := x.start(t, p, SimOptions{Participants: 30, Seed: 5})
	if r.ID == p.ID || r.Code == p.Code || r.sess == realS || r.sess.ID() != r.ID {
		t.Fatalf("run not keyed apart: %+v", r)
	}
	x.run(15 * time.Second)
	goTo(t, r.sess, "mc")
	x.run(10 * time.Second)
	// A real phone joins the rehearsal.
	pid, err := r.sess.Join("", "realphone000001")
	if err != nil {
		t.Fatal(err)
	}
	respondOK(t, r.sess, pid, "mc", model.Answer{Choices: []string{"a"}})
	realM.Flush()
	if n := realSt.opCount(); n != 0 {
		t.Fatalf("real store got %d ops from the rehearsal", n)
	}
	if realS.Snapshot().Participants != 0 || realS.Snapshot().Respondents["mc"] != 0 {
		t.Fatal("real session sees rehearsal participants")
	}
	if x.b.Discarded() == 0 {
		t.Fatal("sandbox writes were not discarded")
	}
	if _, ok := x.b.m.store.(*memStore); !ok {
		t.Fatal("sandbox engine has a real store")
	}
	if r.sess.Rehearsal() != ModeRehearsal || realS.Rehearsal() != "" || r.Simulator() != r.sim {
		t.Fatal("run mode not reported")
	}
	if err := x.b.m.store.SaveLiveState(context.Background(), r.ID, []byte("x")); err != nil {
		t.Fatal(err)
	}
	if b, err := x.b.m.store.LoadLiveState(context.Background(), r.ID); err == nil || b != nil {
		t.Fatal("sandbox live state was kept")
	}
	// Frames say what this is.
	pf := r.sess.ParticipantSnapshot()
	if pf.Rehearsal != ModeRehearsal {
		t.Fatalf("participant frame %q", pf.Rehearsal)
	}
	r.sess.mu.Lock()
	sf := r.sess.screenFrame()
	r.sess.mu.Unlock()
	if sf.Rehearsal == nil || sf.Rehearsal.PresentationID != "" || r.sess.Snapshot().Rehearsal.PresentationID != p.ID {
		t.Fatal("screen/presenter rehearsal view")
	}
	if realS.ParticipantSnapshot().Rehearsal != "" || realS.Snapshot().Rehearsal != nil {
		t.Fatal("real session marked as rehearsal")
	}
	// Ending forgets everything.
	sum := x.b.End(r.ID)
	if sum == nil || sum.Synthetic != 30 || sum.RealParticipants != 1 || sum.Stats.Answers == 0 || len(sum.Busiest) == 0 {
		t.Fatalf("summary %+v", sum)
	}
	if sum.Slides[indexOf(p, "mc")].Seconds < 9 || sum.Slides[indexOf(p, "mc")].Responses < 20 {
		t.Fatalf("slide summary %+v", sum.Slides[0])
	}
	if x.b.Get(r.ID) != nil || x.b.ByCode(r.Code) != nil || x.b.Synthetic() != 0 || x.b.m.Loaded(r.ID) != nil {
		t.Fatal("run not forgotten")
	}
	if _, err := x.b.st.GetPresentation(context.Background(), r.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("copy not dropped")
	}
	if x.b.End(r.ID) != nil {
		t.Fatal("double end")
	}
}

func TestSandbox_Limits(t *testing.T) {
	x := newSbx(t, SandboxConfig{MaxSynthetic: 100, MaxPerRun: 60, MaxRuns: 2, MaxDuration: time.Minute, RealJoiners: 2})
	p := deck()
	start := func(n int, allow bool) (*Run, error) {
		return x.b.Start(context.Background(), StartOptions{Presentation: p, Mode: ModeDemo, Owner: "u", Code: "99887766", AllowJoin: allow, Sim: SimOptions{Participants: n}})
	}
	if _, err := start(61, true); !model.IsValidation(err) {
		t.Fatalf("per run: %v", err)
	}
	if _, err := x.b.Start(context.Background(), StartOptions{Presentation: p, Mode: "live"}); !errors.Is(err, ErrBadAction) {
		t.Fatalf("mode: %v", err)
	}
	a, err := start(60, false)
	if err != nil {
		t.Fatal(err)
	}
	if x.b.ByCode("99887766") != nil || x.b.ByCode("") != nil {
		t.Fatal("code registered without allow_join")
	}
	if _, err := start(41, true); !errors.Is(err, ErrSandboxBusy) {
		t.Fatalf("server cap: %v", err)
	}
	b, err := start(40, true)
	if err != nil {
		t.Fatal(err)
	}
	if x.b.ByCode("99887766") != b.sess || !x.b.CodeTaken("99887766") || x.b.CodeTaken("1") {
		t.Fatal("code lookup")
	}
	if _, err := start(0, true); !errors.Is(err, ErrSandboxRuns) {
		t.Fatalf("run cap: %v", err)
	}
	if len(x.b.List()) != 2 || x.b.Synthetic() != 100 || x.b.Config().RealJoiners != 2 {
		t.Fatal("list")
	}
	// Real joiners are capped on top of the synthetic audience.
	x.run(14 * time.Second)
	for i := 0; i < 2; i++ {
		if _, err := b.sess.Join("", "realphone00000"+string(rune('a'+i))); err != nil {
			t.Fatal(err)
		}
	}
	// 40 synthetic + 2 real fills 62 = MaxPerRun+RealJoiners only with
	// 20 more; the cap is per session, so check it directly.
	if got := b.sess.m.cfg.MaxParticipants; got != 62 {
		t.Fatalf("participant cap %d", got)
	}
	// Runs expire.
	x.ck.add(2 * time.Minute)
	x.b.Step(x.ck.now())
	if len(x.b.List()) != 0 || x.b.Get(a.ID) != nil {
		t.Fatal("expired runs kept")
	}
}

func TestSandbox_AudiencePaceAndEmptyDeck(t *testing.T) {
	x := newSbx(t, SandboxConfig{})
	p := newDeck()
	p.Settings.Pace = "audience"
	r := x.start(t, p, SimOptions{Participants: 10, Seed: 9})
	x.run(60 * time.Second)
	s := r.Session()
	s.mu.Lock()
	answered := 0
	for _, d := range s.slides {
		if d.respondents() > 0 {
			answered++
		}
	}
	s.mu.Unlock()
	if answered < 3 {
		t.Fatalf("self-paced: %d slides answered", answered)
	}
	empty := &model.Presentation{ID: "empty", Title: "Empty", Code: "1"}
	if _, err := x.b.Start(context.Background(), StartOptions{Presentation: empty, Mode: ModeDemo, Code: "", Sim: SimOptions{Participants: -3}}); err != nil {
		t.Fatal(err)
	}
	x.run(time.Second)
}

func TestSimulator_Helpers(t *testing.T) {
	if snap(7.3, 0, 10, 0) != 7 || snap(11, 0, 10, 3) != 9 || snap(-1, 0, 10, 1) != 0 || snap(5, 5, 4, 1) != 5 {
		t.Fatal("snap")
	}
	if clip("abcdef", 3) != "abc" || clip("abc", 0) != "abc" {
		t.Fatal("clip")
	}
	if weightedPick([]float64{1, 1}, map[int]bool{0: true, 1: true}, nil) != -1 {
		t.Fatal("pick none")
	}
	if zipf(0, nil) != 0 {
		t.Fatal("zipf")
	}
	if simBankFor("xx").words[0] != simBanks["en"].words[0] {
		t.Fatal("bank fallback")
	}
	for lang, b := range simBanks {
		if len(b.words) < 30 || len(b.sentences) < 10 || len(b.questions) < 10 {
			t.Fatalf("%s bank too small", lang)
		}
	}
	o := SimOptions{Participants: -1, Skill: 3}
	o.normalize()
	if o.Participants != 0 || o.Skill != 1 || o.Speed != 1 {
		t.Fatalf("%+v", o)
	}
	var sm Simulator
	sm.ids = []string{"a"}
	if !sm.IsSynthetic("a") || sm.IsSynthetic("b") {
		t.Fatal("IsSynthetic")
	}
}
