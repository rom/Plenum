package live

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rom/plenum/internal/slides"
	"github.com/rom/plenum/internal/store"
)

// optionCounts returns option id -> count from results.
func optionCounts(res *slides.Results) map[string]int {
	out := map[string]int{}
	for _, o := range res.Options {
		out[o.ID] = o.Count
	}
	return out
}

func dbCounts(t *testing.T, st *store.Store, session, slide string) (map[string]int, int) {
	t.Helper()
	rs, err := st.Responses(ctx, session, slide)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	people := map[string]bool{}
	for _, r := range rs {
		var p slides.Payload
		if err := json.Unmarshal(r.Payload, &p); err != nil {
			t.Fatal(err)
		}
		for _, c := range p.Choices {
			out[c]++
		}
		if people[r.ParticipantID] {
			t.Fatalf("duplicate stored vote for %s", r.ParticipantID)
		}
		people[r.ParticipantID] = true
	}
	return out, len(rs)
}

// TestConcurrency_JoinAndVoteStorm is the "everyone votes within seconds"
// scenario: 2000+ participants join, subscribe and vote concurrently while
// the presenter hammers controls and snapshots are produced. Final tallies
// must be exact in memory, in the database, and after a server restart.
func TestConcurrency_JoinAndVoteStorm(t *testing.T) {
	const N = 2400
	f := newFixture(t)
	p, sl := f.deck(`{"reactions_enabled":true}`, slideDef{slides.TypeMultipleChoice, cfgPoll}, slideDef{slides.TypeContent, cfgContent})
	r := f.start(p)
	opts := []string{"o1", "o2", "o3", "o4"}
	want := map[string]int{}
	for i := 0; i < N; i++ {
		want[opts[i%4]]++
	}

	pres := r.Subscribe(true, "")
	var presMsgs atomic.Int64
	presDone := make(chan struct{})
	go func() {
		defer close(presDone)
		for range pres.C {
			presMsgs.Add(1)
		}
	}()

	stop := make(chan struct{})
	var bg sync.WaitGroup
	// Presenter toggling controls that do not change the slide.
	bg.Add(1)
	go func() {
		defer bg.Done()
		acts := []string{"reveal", "hide", "blank", "join"}
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			_ = r.Apply(ctx, Control{Action: acts[i%len(acts)]})
		}
	}()
	// Snapshot readers marshal outside the lock like the REST fallback does.
	for k := 0; k < 2; k++ {
		bg.Add(1)
		go func() {
			defer bg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				_, _ = json.Marshal(r.PresenterSnapshot())
				_, _ = json.Marshal(r.AudienceSnapshot())
				_ = r.Info()
				_ = f.e.ActiveRooms()
				_ = r.React("🎉")
				time.Sleep(time.Millisecond)
			}
		}()
	}

	var wg sync.WaitGroup
	var okVotes, dupRejected atomic.Int64
	errs := make(chan error, N)
	start := make(chan struct{})
	for i := 0; i < N; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			part, _, err := r.Join(ctx, "", fmt.Sprintf("Användare %d 🙂", i))
			if err != nil {
				errs <- fmt.Errorf("join %d: %w", i, err)
				return
			}
			sub := r.Subscribe(false, part.ID)
			if err := r.Submit(sl[0].ID, part, vote(opts[i%4])); err != nil {
				errs <- fmt.Errorf("vote %d: %w", i, err)
			} else {
				okVotes.Add(1)
			}
			if err := r.Submit(sl[0].ID, part, vote(opts[(i+1)%4])); errors.Is(err, ErrAlreadyVoted) {
				dupRejected.Add(1)
			}
			// churn: read whatever is buffered, then unsubscribe
			for len(sub.C) > 0 {
				<-sub.C
			}
			r.Unsubscribe(sub)
			r.Unsubscribe(sub) // double unsubscribe must be harmless
		}(i)
	}
	close(start)
	wg.Wait()
	close(stop)
	bg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if okVotes.Load() != N || dupRejected.Load() != N {
		t.Fatalf("ok=%d dupRejected=%d", okVotes.Load(), dupRejected.Load())
	}

	t.Run("concurrency/exact-in-memory-tally", func(t *testing.T) {
		res := r.PresenterSnapshot().ResultsAll
		if res.Responses != N || res.Respondents != N {
			t.Fatalf("responses %d respondents %d", res.Responses, res.Respondents)
		}
		if got := optionCounts(res); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("got %v want %v", got, want)
		}
		if info := r.Info(); info.Participants != N || info.Subscribers != 1 {
			t.Fatalf("%+v", info)
		}
	})
	t.Run("concurrency/exact-db-tally-after-flush", func(t *testing.T) {
		f.e.Flush()
		got, n := dbCounts(t, f.st, r.ID, sl[0].ID)
		if n != N || fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("db %v (%d) want %v", got, n, want)
		}
		if f.e.M.FlushErrors.Load() != 0 {
			t.Fatalf("flush errors %d", f.e.M.FlushErrors.Load())
		}
	})
	t.Run("resilience/server-restart-does-not-lose-votes", func(t *testing.T) {
		f.restart()
		r2, err := f.e.Room(ctx, r.ID)
		if err != nil {
			t.Fatal(err)
		}
		res := r2.PresenterSnapshot().ResultsAll
		if got := optionCounts(res); res.Responses != N || fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("after restart %v (%d)", got, res.Responses)
		}
		if r2.Info().Participants != N {
			t.Fatal("participants after restart")
		}
	})
	<-presDone // engine restart closed the presenter stream
	if presMsgs.Load() == 0 {
		t.Fatal("presenter got no snapshots")
	}
}

// TestConcurrency_EndDuringVoting ends the session while hundreds of votes
// are in flight: every vote acknowledged with nil must be persisted, every
// other one must be rejected with ErrEnded.
func TestConcurrency_EndDuringVoting(t *testing.T) {
	const N = 600
	f := newFixture(t)
	p, sl := f.deck("", slideDef{slides.TypeMultipleChoice, cfgPoll})
	r := f.start(p)
	parts := make([]*store.Participant, N)
	for i := range parts {
		parts[i], _ = f.join(r)
	}
	subs := make([]*Subscriber, 50)
	for i := range subs {
		subs[i] = r.Subscribe(i%2 == 0, "")
	}
	var wg sync.WaitGroup
	var ok, ended atomic.Int64
	start := make(chan struct{})
	for i := 0; i < N; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			err := r.Submit(sl[0].ID, parts[i], vote("o2"))
			switch {
			case err == nil:
				ok.Add(1)
			case errors.Is(err, ErrEnded):
				ended.Add(1)
			default:
				t.Errorf("unexpected %v", err)
			}
		}(i)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		time.Sleep(time.Millisecond)
		if err := f.e.End(ctx, r.ID); err != nil {
			t.Error(err)
		}
	}()
	// Subscribers drain until closed by End.
	var sw sync.WaitGroup
	for _, s := range subs {
		sw.Add(1)
		go func(s *Subscriber) {
			defer sw.Done()
			for range s.C {
			}
		}(s)
	}
	close(start)
	wg.Wait()
	sw.Wait()
	if ok.Load()+ended.Load() != N {
		t.Fatalf("ok %d ended %d", ok.Load(), ended.Load())
	}
	f.e.Flush()
	_, n := dbCounts(t, f.st, r.ID, sl[0].ID)
	if int64(n) != ok.Load() {
		t.Fatalf("concurrency: acknowledged %d votes but %d persisted", ok.Load(), n)
	}
	if _, err := f.e.Room(ctx, r.ID); !errors.Is(err, ErrEnded) {
		t.Fatal(err)
	}
}

// TestConcurrency_PresenterControlsRace has several presenters driving the
// same room at once; state must stay consistent and versions monotonic.
func TestConcurrency_PresenterControlsRace(t *testing.T) {
	f := newFixture(t)
	p, sl := f.deck("", slideDef{slides.TypeQA, cfgQA}, slideDef{slides.TypeMultipleChoice, cfgPoll}, slideDef{slides.TypeContent, cfgContent})
	r := f.start(p)
	a, _ := f.join(r)
	var qs []*store.Question
	for i := 0; i < 10; i++ {
		q, err := r.AskQuestion(ctx, sl[0].ID, a, fmt.Sprint("fråga ", i))
		if err != nil {
			t.Fatal(err)
		}
		qs = append(qs, q)
	}
	voters := make([]*store.Participant, 200)
	for i := range voters {
		voters[i], _ = f.join(r)
	}
	var wg sync.WaitGroup
	const P, K = 8, 60
	for w := 0; w < P; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			rnd := rand.New(rand.NewSource(int64(w)))
			acts := []string{"reveal", "hide", "lock", "unlock", "blank", "join", "show_correct"}
			for i := 0; i < K; i++ {
				var c Control
				switch rnd.Intn(4) {
				case 0:
					c = Control{Action: "qa", QuestionID: qs[rnd.Intn(len(qs))].ID, Status: []string{"approved", "hidden", "answered", "pending"}[rnd.Intn(4)]}
				default:
					c = Control{Action: acts[rnd.Intn(len(acts))]}
				}
				if err := r.Apply(ctx, c); err != nil {
					t.Error(err)
				}
			}
		}(w)
	}
	// Upvotes race with moderation of the same questions.
	for i := range voters {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			err := r.Upvote(ctx, qs[i%len(qs)].ID, voters[i])
			if err != nil && !errors.Is(err, ErrNotFound) {
				t.Error(err)
			}
		}(i)
	}
	for k := 0; k < 4; k++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				_, _ = json.Marshal(r.PresenterSnapshot())
				_, _ = json.Marshal(r.AudienceSnapshot())
				_ = r.SelfPacedQuestions(sl[0].ID)
			}
		}()
	}
	wg.Wait()
	st := r.PresenterSnapshot().State
	if st.Version != P*K {
		t.Fatalf("version %d want %d (lost update)", st.Version, P*K)
	}
	// Upvote counts in memory must equal the DB.
	f.e.Flush()
	dbq, _ := f.st.Questions(ctx, r.ID)
	mem := map[string]int{}
	for _, q := range r.PresenterSnapshot().AllQuestions {
		mem[q.ID] = q.Upvotes
	}
	for _, q := range dbq {
		if mem[q.ID] != q.Upvotes {
			t.Fatalf("question %s mem %d db %d", q.ID, mem[q.ID], q.Upvotes)
		}
	}
	// Persisted state equals in-memory state.
	ls, _ := f.st.LiveSessionByID(ctx, r.ID)
	var saved State
	_ = json.Unmarshal(ls.State, &saved)
	if saved.Version != st.Version {
		t.Fatalf("regression: persisted state version %d != in-memory %d (older save overwrote newer)", saved.Version, st.Version)
	}
}

// TestConcurrency_SubscribeChurnAndSlowClients covers subscribe/unsubscribe
// churn plus a stalled client that never reads: it loses messages but the
// next snapshot after it drains reflects the latest state.
func TestConcurrency_SubscribeChurnAndSlowClients(t *testing.T) {
	f := newFixture(t)
	p, sl := f.deck("", slideDef{slides.TypeMultipleChoice, cfgPoll}, slideDef{slides.TypeContent, cfgContent})
	r := f.start(p)
	slow := r.Subscribe(false, "")
	defer r.Unsubscribe(slow)
	var wg sync.WaitGroup
	for i := 0; i < 500; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := r.Subscribe(i%7 == 0, "")
			time.Sleep(time.Duration(i%5) * time.Millisecond)
			r.Unsubscribe(s)
		}(i)
	}
	// Generate many state changes (each broadcasts immediately).
	for i := 0; i < 40; i++ {
		ctl(t, r, Control{Action: "blank"})
	}
	wg.Wait()
	t.Run("resilience/slow-subscriber-drops", func(t *testing.T) {
		if f.e.M.Dropped.Load() == 0 {
			t.Fatal("expected dropped messages for a stalled client")
		}
		if len(slow.C) != cap(slow.C) {
			t.Fatalf("buffer %d/%d", len(slow.C), cap(slow.C))
		}
	})
	t.Run("resilience/later-snapshot-arrives", func(t *testing.T) {
		for len(slow.C) > 0 {
			<-slow.C
		}
		ctl(t, r, Control{Action: "next"})
		m := waitFor(t, slow.C, 2*time.Second, func(m string) bool { return contains(m, `"id":"`+sl[1].ID+`"`) })
		var snap AudienceSnapshot
		data := m[len("event: snapshot\ndata: "):]
		if err := json.Unmarshal([]byte(data), &snap); err != nil {
			t.Fatal(err)
		}
		if snap.Slide.Index != 1 || snap.Version != 41 {
			t.Fatalf("stale snapshot: idx %d version %d", snap.Slide.Index, snap.Version)
		}
	})
	if n := r.Info().Subscribers; n != 1 {
		t.Fatalf("subscriber leak: %d", n)
	}
}

// TestConcurrency_RoomLoadRace: many goroutines load the same session after a
// restart; exactly one Room instance must win.
func TestConcurrency_RoomLoadRace(t *testing.T) {
	f := newFixture(t)
	p, _ := f.deck("", slideDef{slides.TypeContent, cfgContent})
	r := f.start(p)
	f.restart()
	var wg sync.WaitGroup
	rooms := make([]*Room, 64)
	for i := range rooms {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			var err error
			if i%2 == 0 {
				rooms[i], err = f.e.Room(ctx, r.ID)
			} else {
				rooms[i], err = f.e.RoomByCode(ctx, r.Code)
			}
			if err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	for _, x := range rooms {
		if x != rooms[0] {
			t.Fatal("concurrency: two Room instances for one session")
		}
	}
	if len(f.e.ActiveRooms()) != 1 {
		t.Fatal()
	}
}

// TestDeterminism_OrderIndependentResults submits the same votes in different
// orders to two sessions of the same deck; results must be identical.
func TestDeterminism_OrderIndependentResults(t *testing.T) {
	f := newFixture(t)
	p, sl := f.deck("", slideDef{slides.TypeMultipleChoice, cfgPoll}, slideDef{slides.TypeWordCloud, cfgWords}, slideDef{slides.TypeScales, `{"title":"S","statements":[{"label":"x"}]}`})
	words := []string{"fika", "lagom", "sisu", "hygge", "kos", "älv", "ö", "😀"}
	run := func(seed int64) []string {
		r := f.start(p)
		parts := make([]*store.Participant, 60)
		for i := range parts {
			parts[i], _ = f.join(r)
		}
		order := rand.New(rand.NewSource(seed)).Perm(len(parts))
		var out []string
		for si, s := range sl {
			if si > 0 {
				ctl(t, r, Control{Action: "next"})
			}
			for _, i := range order {
				var raw string
				switch si {
				case 0:
					raw = `{"choices":["o` + fmt.Sprint(i%4+1) + `"]}`
				case 1:
					raw = `{"words":["` + words[i%len(words)] + `"]}`
				case 2:
					raw = `{"ratings":{"s1":` + fmt.Sprint(i%5+1) + `}}`
				}
				if err := r.Submit(s.ID, parts[i], json.RawMessage(raw)); err != nil {
					t.Fatal(err)
				}
			}
			out = append(out, mustJSON(t, r.PresenterSnapshot().ResultsAll))
		}
		return out
	}
	a, b := run(1), run(2)
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("determinism: slide %d\n%s\n%s", i, a[i], b[i])
		}
	}
	// repeated snapshots of an unchanged room are identical too (cache)
	r := f.start(p)
	x, y := mustJSON(t, r.PresenterSnapshot().ResultsAll), mustJSON(t, r.PresenterSnapshot().ResultsAll)
	if x != y {
		t.Fatal("determinism: repeated snapshot differs")
	}
}

// TestUnexpectedData_CorruptResponseRows: garbage in the responses table must
// never crash loadRoom; valid rows still count.
func TestUnexpectedData_CorruptResponseRows(t *testing.T) {
	f := newFixture(t)
	p, sl := f.deck("", slideDef{slides.TypeMultipleChoice, cfgPoll}, slideDef{slides.TypeLeaderboard, cfgBoard}, slideDef{slides.TypeQuiz, cfgQuiz})
	r := f.start(p)
	a, _ := f.join(r)
	if err := r.Submit(sl[0].ID, a, vote("o1")); err != nil {
		t.Fatal(err)
	}
	f.restart()
	corpus := []string{`{not json`, ``, `null`, `"string"`, `123`, `[]`, `{"choices":123}`, `{"choices":["ghost"]}`,
		`{"choices":[null]}`, `{"words":"x"}`, `{"ratings":{"s1":"x"}}`, "\x00\xff\xfe", `{"choices":["o2"],"points":-99999999999}`}
	for i, c := range corpus {
		if _, err := f.st.DB.Exec(`INSERT INTO responses (id,session_id,slide_id,participant_id,payload,created_at) VALUES (?,?,?,?,?,?)`,
			fmt.Sprint("bad", i), r.ID, []string{sl[0].ID, sl[2].ID}[i%2], fmt.Sprint("ghost", i), c, i); err != nil {
			t.Fatal(err)
		}
	}
	// rows for slides that no longer exist
	_, _ = f.st.DB.Exec(`INSERT INTO responses (id,session_id,slide_id,participant_id,payload,created_at) VALUES ('orphan',?,'deleted-slide','x','{}',1)`, r.ID)
	r2, err := f.e.Room(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	res := r2.PresenterSnapshot().ResultsAll
	if optionCounts(res)["o1"] != 1 {
		t.Fatalf("valid vote lost: %+v", res.Options)
	}
	for i := 0; i < 3; i++ {
		_, _ = json.Marshal(r2.PresenterSnapshot())
		_, _ = json.Marshal(r2.AudienceSnapshot())
		ctl(t, r2, Control{Action: "next"})
	}
	_ = r2.MyAnswers("ghost0")
}

// TestCorpus_TemplatesRunLive loads every built-in template into a live room
// and walks through all slides, producing snapshots for each.
func TestCorpus_TemplatesRunLive(t *testing.T) {
	f := newFixture(t)
	tpls, err := slides.Templates()
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range tpls {
		t.Run("corpus/"+tp.Key, func(t *testing.T) {
			d := tp.Deck()
			var defs []slideDef
			for _, s := range d.Slides {
				b, _ := json.Marshal(s.Config)
				defs = append(defs, slideDef{s.Type, string(b)})
			}
			p, _ := f.deck("", defs...)
			r := f.start(p)
			for i := 0; i < len(defs); i++ {
				ps := r.PresenterSnapshot()
				if ps.Slide == nil || ps.Slide.Config.Title == "(invalid slide)" {
					t.Fatalf("slide %d invalid", i)
				}
				if js := mustJSON(t, r.AudienceSnapshot()); contains(js, `"notes"`) {
					t.Fatalf("notes leaked on slide %d", i)
				}
				ctl(t, r, Control{Action: "next"})
			}
		})
	}
}
