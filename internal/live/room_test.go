package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/slides"
	"github.com/rom/plenum/internal/store"
)

var ctx = context.Background()

func vote(choice string) json.RawMessage { return json.RawMessage(`{"choices":["` + choice + `"]}`) }

func TestEngine_StartLookupAndErrors(t *testing.T) {
	f := newFixture(t)
	p, _ := f.deck("", slideDef{slides.TypeMultipleChoice, cfgPoll})
	r := f.start(p)
	t.Run("logical/code-format", func(t *testing.T) {
		if len(r.Code) != f.cfg.CodeLength || r.Code[0] == '0' {
			t.Fatalf("code %q", r.Code)
		}
	})
	t.Run("logical/room-by-code", func(t *testing.T) {
		r2, err := f.e.RoomByCode(ctx, r.Code)
		if err != nil || r2 != r {
			t.Fatal(err)
		}
	})
	t.Run("negative/unknown-code", func(t *testing.T) {
		if _, err := f.e.RoomByCode(ctx, "000000"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	})
	t.Run("negative/unknown-session", func(t *testing.T) {
		if _, err := f.e.Room(ctx, "nope"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	})
	t.Run("logical/info-and-owner", func(t *testing.T) {
		infos := f.e.ActiveRooms()
		if len(infos) != 1 || infos[0].Code != r.Code || infos[0].Slides != 1 || infos[0].Title != "Deck ÆØÅ 🎉" {
			t.Fatalf("%+v", infos)
		}
		if !r.IsOwner(f.owner.ID) || r.IsOwner("x") {
			t.Fatal("owner")
		}
		if f.e.Filter() == nil {
			t.Fatal("filter enabled by default")
		}
	})
	t.Run("logical/room-by-code-loads-from-db", func(t *testing.T) {
		f.restart()
		r2, err := f.e.RoomByCode(ctx, r.Code)
		if err != nil || r2.ID != r.ID {
			t.Fatal(err)
		}
	})
	t.Run("negative/ended-session", func(t *testing.T) {
		if err := f.e.End(ctx, r.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.e.Room(ctx, r.ID); !errors.Is(err, ErrEnded) {
			t.Fatal(err)
		}
		if _, err := f.e.RoomByCode(ctx, r.Code); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		// Ending an unknown session is harmless.
		if err := f.e.End(ctx, "unknown"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("malformed-input/corrupt-state", func(t *testing.T) {
		ls := &store.LiveSession{PresentationID: p.ID, OwnerID: f.owner.ID, Code: "999999", State: json.RawMessage(`{not json`)}
		if err := f.st.CreateLiveSession(ctx, ls); err != nil {
			t.Fatal(err)
		}
		if _, err := f.e.Room(ctx, ls.ID); err == nil {
			t.Fatal("expected error for corrupt state")
		}
	})
	t.Run("negative/missing-presentation", func(t *testing.T) {
		ls := &store.LiveSession{PresentationID: p.ID, OwnerID: f.owner.ID, Code: "888888", State: json.RawMessage(`{}`)}
		_ = f.st.CreateLiveSession(ctx, ls)
		if _, err := f.st.DB.Exec(`PRAGMA foreign_keys=OFF`); err != nil {
			t.Fatal(err)
		}
		// Point the session at a presentation that doesn't exist.
		if _, err := f.st.DB.Exec(`UPDATE live_sessions SET presentation_id='ghost' WHERE id=?`, ls.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.e.Room(ctx, ls.ID); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestEngine_DBErrors(t *testing.T) {
	f := newFixture(t)
	p, _ := f.deck("", slideDef{slides.TypeContent, cfgContent})
	r := f.start(p)
	_ = f.st.Close()
	t.Run("resilience/closed-db", func(t *testing.T) {
		if _, err := f.e.NewCode(ctx); err == nil {
			t.Error("NewCode")
		}
		if _, err := f.e.Start(ctx, p, f.owner.ID); err == nil {
			t.Error("Start")
		}
		if _, err := f.e.Room(ctx, "other"); err == nil {
			t.Error("Room")
		}
		if _, err := f.e.RoomByCode(ctx, "123456"); err == nil {
			t.Error("RoomByCode")
		}
		if _, _, err := r.Join(ctx, "", ""); err == nil {
			t.Error("Join")
		}
		if err := r.Apply(ctx, Control{Action: "blank"}); err == nil {
			t.Error("Apply should report persistence failure")
		}
		if err := f.e.End(ctx, r.ID); err == nil {
			t.Error("End")
		}
		if v := r.VotedQuestions(ctx, "pid"); len(v) != 0 {
			t.Error("VotedQuestions")
		}
		f.e.ReloadPresentation(ctx, p.ID) // logs, must not panic
		f.e.ExpireStale(ctx)
		if err := r.SetNickname(ctx, &store.Participant{ID: "x"}, "n"); err == nil {
			t.Error("SetNickname")
		}
	})
}

func TestEngine_NewCodeExhausted(t *testing.T) {
	c := testLiveConfig()
	f := newFixtureCfg(t, c)
	// boundary: with code length 1 only 9 codes exist (1..9); occupy them all.
	f.e.cfg.CodeLength = 1
	p, _ := f.deck("", slideDef{slides.TypeContent, cfgContent})
	for d := 1; d <= 9; d++ {
		ls := &store.LiveSession{PresentationID: p.ID, OwnerID: f.owner.ID, Code: fmt.Sprint(d), State: json.RawMessage(`{}`)}
		if err := f.st.CreateLiveSession(ctx, ls); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.e.NewCode(ctx); err == nil {
		t.Fatal("boundary: expected code allocation failure")
	}
}

func TestEngine_Streams(t *testing.T) {
	c := testLiveConfig()
	c.MaxStreamsPerIP = 2
	f := newFixtureCfg(t, c)
	t.Run("boundary/per-ip-limit", func(t *testing.T) {
		if !f.e.AcquireStream("1.1.1.1") || !f.e.AcquireStream("1.1.1.1") {
			t.Fatal("first two must succeed")
		}
		if f.e.AcquireStream("1.1.1.1") {
			t.Fatal("third must fail")
		}
		if !f.e.AcquireStream("2.2.2.2") {
			t.Fatal("other ip")
		}
		f.e.ReleaseStream("1.1.1.1")
		if !f.e.AcquireStream("1.1.1.1") {
			t.Fatal("after release")
		}
		f.e.ReleaseStream("1.1.1.1")
		f.e.ReleaseStream("1.1.1.1")
		f.e.ReleaseStream("1.1.1.1") // extra release must not go negative
		f.e.ReleaseStream("2.2.2.2")
		if n := f.e.M.Streams.Load(); n != 0 {
			t.Fatalf("streams %d", n)
		}
		if len(f.e.streams) != 0 {
			t.Fatal("map not cleaned")
		}
	})
}

func TestRoom_JoinAndParticipants(t *testing.T) {
	c := testLiveConfig()
	c.MaxParticipants = 3
	f := newFixtureCfg(t, c)
	p, _ := f.deck("", slideDef{slides.TypeMultipleChoice, cfgPoll})
	r := f.start(p)
	part, tok, err := r.Join(ctx, "", "  Åsa   🦊  ")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("whitespace/nickname-cleaned", func(t *testing.T) {
		if part.Nickname != "Åsa 🦊" {
			t.Fatalf("%q", part.Nickname)
		}
	})
	t.Run("logical/resume-with-token", func(t *testing.T) {
		p2, tok2, err := r.Join(ctx, tok, "")
		if err != nil || p2.ID != part.ID || tok2 != tok {
			t.Fatal(err)
		}
		p3, _, err := r.Join(ctx, tok, "Bjørn")
		if err != nil || p3.Nickname != "Bjørn" {
			t.Fatal(err)
		}
	})
	t.Run("security/profanity-masked-nickname", func(t *testing.T) {
		p4, _, err := r.Join(ctx, "", "shit happens")
		if err != nil || strings.Contains(p4.Nickname, "shit") {
			t.Fatalf("%q %v", p4.Nickname, err)
		}
	})
	t.Run("truncation/nickname-24-runes", func(t *testing.T) {
		p5, _, err := r.Join(ctx, "", strings.Repeat("ö", 100))
		if err != nil || len([]rune(p5.Nickname)) != 24 {
			t.Fatalf("%q %v", p5.Nickname, err)
		}
	})
	t.Run("boundary/session-full", func(t *testing.T) {
		if _, _, err := r.Join(ctx, "", ""); !errors.Is(err, ErrFull) {
			t.Fatal(err)
		}
		// Rejoining with a valid token still works when full.
		if _, _, err := r.Join(ctx, tok, ""); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("negative/participant-lookup", func(t *testing.T) {
		if _, err := r.Participant(ctx, ""); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if _, err := r.Participant(ctx, "garbage"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		got, err := r.Participant(ctx, tok)
		if err != nil || got.ID != part.ID {
			t.Fatal(err)
		}
	})
	t.Run("security/token-from-other-session-rejected", func(t *testing.T) {
		r2 := f.start(p)
		if _, err := r2.Participant(ctx, tok); !errors.Is(err, ErrNotFound) {
			t.Fatalf("foreign token accepted: %v", err)
		}
		p2, tok2, err := r2.Join(ctx, tok, "")
		if err != nil || p2.ID == part.ID || tok2 == tok || p2.SessionID != r2.ID {
			t.Fatal("foreign token must yield a fresh participant")
		}
	})
	t.Run("negative/join-after-end", func(t *testing.T) {
		_ = f.e.End(ctx, r.ID)
		if _, _, err := r.Join(ctx, "", ""); !errors.Is(err, ErrEnded) {
			t.Fatal(err)
		}
	})
}

func TestRoom_SubmitRules(t *testing.T) {
	f := newFixture(t)
	p, sl := f.deck("",
		slideDef{slides.TypeMultipleChoice, cfgPoll},       // 0
		slideDef{slides.TypeMultipleChoice, cfgPollChange}, // 1
		slideDef{slides.TypeWordCloud, cfgWords},           // 2
		slideDef{slides.TypeOpenEnded, cfgOpen},            // 3
		slideDef{slides.TypeQA, cfgQA},                     // 4
		slideDef{slides.TypeContent, cfgContent},           // 5
		slideDef{slides.TypeQuiz, cfgQuiz},                 // 6
	)
	r := f.start(p)
	a, _ := f.join(r)
	b, _ := f.join(r)

	t.Run("logical/vote", func(t *testing.T) {
		if err := r.Submit(sl[0].ID, a, vote("o1")); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("negative/double-vote", func(t *testing.T) {
		if err := r.Submit(sl[0].ID, a, vote("o2")); !errors.Is(err, ErrAlreadyVoted) {
			t.Fatal(err)
		}
	})
	t.Run("negative/not-current-slide", func(t *testing.T) {
		if err := r.Submit(sl[1].ID, a, vote("o1")); !errors.Is(err, ErrNotActive) {
			t.Fatal(err)
		}
		if err := r.Submit("unknown", a, vote("o1")); !errors.Is(err, ErrNotActive) {
			t.Fatal(err)
		}
	})
	t.Run("malformed-input/payloads", func(t *testing.T) {
		for _, raw := range []string{``, `{`, `null`, `[]`, `{"choices":[]}`, `{"choices":["zz"]}`, `{"choices":["o1","o1"]}`, `{"choices":"o1"}`, `{"evil":1}`, `{"choices":["o1","o2"]}`} {
			if err := r.Submit(sl[0].ID, b, json.RawMessage(raw)); err == nil {
				t.Errorf("payload %q accepted", raw)
			}
		}
	})
	t.Run("security/locked-slide-rejects", func(t *testing.T) {
		ctl(t, r, Control{Action: "lock"})
		if err := r.Submit(sl[0].ID, b, vote("o1")); !errors.Is(err, ErrLocked) {
			t.Fatal(err)
		}
		ctl(t, r, Control{Action: "unlock"})
		if err := r.Submit(sl[0].ID, b, vote("o4")); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("logical/allow-change-replaces", func(t *testing.T) {
		ctl(t, r, Control{Action: "next"})
		for _, ch := range []string{"o1", "o2", "o1", "o2"} {
			if err := r.Submit(sl[1].ID, a, vote(ch)); err != nil {
				t.Fatal(err)
			}
		}
		res := r.PresenterSnapshot().ResultsAll
		if res.Responses != 1 || res.Options[1].Count != 1 || res.Options[0].Count != 0 {
			t.Fatalf("%+v", res.Options)
		}
		f.e.Flush()
		rs, _ := f.st.Responses(ctx, r.ID, sl[1].ID)
		if len(rs) != 1 || !strings.Contains(string(rs[0].Payload), "o2") {
			t.Fatalf("regression: changed vote persisted %d rows", len(rs))
		}
	})
	t.Run("boundary/word-cloud-max-entries", func(t *testing.T) {
		ctl(t, r, Control{Action: "next"})
		if err := r.Submit(sl[2].ID, a, json.RawMessage(`{"words":["fika","  Smörgåsbord  "]}`)); err != nil {
			t.Fatal(err)
		}
		if err := r.Submit(sl[2].ID, a, json.RawMessage(`{"words":["lagom"]}`)); err != nil {
			t.Fatal(err)
		}
		if err := r.Submit(sl[2].ID, a, json.RawMessage(`{"words":["sisu"]}`)); !errors.Is(err, ErrLimit) {
			t.Fatal(err)
		}
		res := r.PresenterSnapshot().ResultsAll
		found := false
		for _, w := range res.Words {
			if w.Text == "Smörgåsbord" {
				found = true
			}
		}
		if !found {
			t.Fatalf("whitespace/encoding: %+v", res.Words)
		}
	})
	t.Run("boundary/open-ended-max-entries", func(t *testing.T) {
		ctl(t, r, Control{Action: "next"})
		for i := 0; i < 2; i++ {
			if err := r.Submit(sl[3].ID, a, json.RawMessage(`{"text":"svar `+fmt.Sprint(i)+` 🤔"}`)); err != nil {
				t.Fatal(err)
			}
		}
		if err := r.Submit(sl[3].ID, a, json.RawMessage(`{"text":"tre"}`)); !errors.Is(err, ErrLimit) {
			t.Fatal(err)
		}
		if err := r.Submit(sl[3].ID, b, json.RawMessage(`{"text":"   \t\n  "}`)); err == nil {
			t.Fatal("whitespace-only answer accepted")
		}
	})
	t.Run("negative/qa-and-content-not-interactive", func(t *testing.T) {
		ctl(t, r, Control{Action: "next"})
		if err := r.Submit(sl[4].ID, a, json.RawMessage(`{"text":"x"}`)); !errors.Is(err, ErrNotInteractive) {
			t.Fatal(err)
		}
		ctl(t, r, Control{Action: "next"})
		if err := r.Submit(sl[5].ID, a, json.RawMessage(`{}`)); !errors.Is(err, ErrNotInteractive) {
			t.Fatal(err)
		}
	})
	t.Run("logical/my-answers", func(t *testing.T) {
		m := r.MyAnswers(a.ID)
		if len(m) != 4 {
			t.Fatalf("%v", m)
		}
		if len(r.MyAnswers("nobody")) != 0 {
			t.Fatal()
		}
	})
	t.Run("logical/quiz-scoring-and-once", func(t *testing.T) {
		ctl(t, r, Control{Action: "next"})
		if err := r.Submit(sl[6].ID, a, vote("hel")); err != nil {
			t.Fatal(err)
		}
		if err := r.Submit(sl[6].ID, a, vote("tur")); !errors.Is(err, ErrAlreadyVoted) {
			t.Fatal(err)
		}
		if err := r.Submit(sl[6].ID, b, vote("tur")); err != nil {
			t.Fatal(err)
		}
		ps := r.PresenterSnapshot()
		if len(ps.Leaderboard) != 2 || ps.Leaderboard[0].Points == 0 || ps.Leaderboard[1].Points != 0 {
			t.Fatalf("%+v", ps.Leaderboard)
		}
	})
	t.Run("security/quiz-after-time-limit-rejected", func(t *testing.T) {
		c, _, _ := r.Join(ctx, "", "late")
		r.mu.Lock()
		r.state.SlideStartedAt = store.Now() - 12_000 // 10 s limit + 1.5 s grace exceeded
		r.mu.Unlock()
		if err := r.Submit(sl[6].ID, c, vote("hel")); !errors.Is(err, ErrTooLate) {
			t.Fatal(err)
		}
		d, _, _ := r.Join(ctx, "", "justintime")
		r.mu.Lock()
		r.state.SlideStartedAt = store.Now() - 11_000 // within grace
		r.mu.Unlock()
		if err := r.Submit(sl[6].ID, d, vote("hel")); err != nil {
			t.Fatalf("boundary: within grace rejected: %v", err)
		}
	})
	t.Run("negative/submit-after-end", func(t *testing.T) {
		_ = f.e.End(ctx, r.ID)
		if err := r.Submit(sl[6].ID, b, vote("hel")); !errors.Is(err, ErrEnded) {
			t.Fatal(err)
		}
	})
}

func TestRoom_OtherSlideTypes(t *testing.T) {
	f := newFixture(t)
	p, sl := f.deck(`{"profanity_filter":false}`,
		slideDef{slides.TypeScales, `{"title":"Rate","statements":[{"label":"Coffee"},{"label":"Tea"}]}`},
		slideDef{slides.TypeRanking, `{"title":"Rank","items":[{"label":"A"},{"label":"B"},{"label":"C"}]}`},
		slideDef{slides.TypeForm, `{"title":"Form","fields":[{"label":"Name","required":true}]}`},
		slideDef{slides.TypeOpenEnded, cfgOpen},
	)
	r := f.start(p)
	a, _ := f.join(r)
	if err := r.Submit(sl[0].ID, a, json.RawMessage(`{"ratings":{"s1":5,"s2":1}}`)); err != nil {
		t.Fatal(err)
	}
	if err := r.Submit(sl[0].ID, a, json.RawMessage(`{"ratings":{"s1":4}}`)); !errors.Is(err, ErrAlreadyVoted) {
		t.Fatal(err)
	}
	ctl(t, r, Control{Action: "next"})
	if err := r.Submit(sl[1].ID, a, json.RawMessage(`{"order":["i3","i1","i2"]}`)); err != nil {
		t.Fatal(err)
	}
	ctl(t, r, Control{Action: "next"})
	if err := r.Submit(sl[2].ID, a, json.RawMessage(`{"fields":{"f1":"Ånund"}}`)); err != nil {
		t.Fatal(err)
	}
	ctl(t, r, Control{Action: "next"})
	t.Run("logical/presentation-disables-profanity-filter", func(t *testing.T) {
		if err := r.Submit(sl[3].ID, a, json.RawMessage(`{"text":"shit"}`)); err != nil {
			t.Fatal(err)
		}
		res := r.PresenterSnapshot().ResultsAll
		if res.Texts[0].Text != "shit" {
			t.Fatalf("%q", res.Texts[0].Text)
		}
	})
}

func TestRoom_SelfPaced(t *testing.T) {
	f := newFixture(t)
	p, sl := f.deck(`{"self_paced":true}`,
		slideDef{slides.TypeQuiz, cfgQuiz},
		slideDef{slides.TypeQA, cfgQAOpen},
		slideDef{slides.TypeMultipleChoice, cfgPoll},
	)
	r := f.start(p)
	a, _ := f.join(r)
	t.Run("logical/any-slide-accepts", func(t *testing.T) {
		if err := r.Submit(sl[2].ID, a, vote("o2")); err != nil {
			t.Fatal(err)
		}
		r.mu.Lock()
		r.state.SlideStartedAt = 0 // ages ago: self-paced has no timer
		r.mu.Unlock()
		if err := r.Submit(sl[0].ID, a, vote("hel")); err != nil {
			t.Fatal(err)
		}
		q, err := r.AskQuestion(ctx, sl[1].ID, a, "Hvorfor?")
		if err != nil || q.Status != "approved" {
			t.Fatal(err)
		}
		if qs := r.SelfPacedQuestions(sl[1].ID); len(qs) != 1 {
			t.Fatal(qs)
		}
	})
	t.Run("security/deck-hides-answers-and-notes", func(t *testing.T) {
		d := r.Deck()
		js := mustJSON(t, d)
		if len(d) != 3 || contains(js, `"correct":true`) || contains(js, "SECRET-NOTES") {
			t.Fatal(js)
		}
	})
	t.Run("logical/audience-snapshot-has-no-slide", func(t *testing.T) {
		s := r.AudienceSnapshot()
		if s.Slide != nil || s.SlideCount != 3 {
			t.Fatal("self-paced snapshot must not pin a slide")
		}
	})
	t.Run("negative/upvote-disabled", func(t *testing.T) {
		qs := r.SelfPacedQuestions(sl[1].ID)
		if err := r.Upvote(ctx, qs[0].ID, a); !errors.Is(err, ErrNotInteractive) {
			t.Fatal(err)
		}
	})
}

func TestRoom_QA(t *testing.T) {
	f := newFixture(t)
	p, sl := f.deck("", slideDef{slides.TypeQA, cfgQA}, slideDef{slides.TypeMultipleChoice, cfgPoll})
	r := f.start(p)
	a, _ := f.join(r)
	b, _ := f.join(r)
	q, err := r.AskQuestion(ctx, sl[0].ID, a, "  Hur   mår ni? 😀  ")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("whitespace/question-cleaned", func(t *testing.T) {
		if q.Text != "Hur mår ni? 😀" || q.Status != "pending" {
			t.Fatalf("%q %s", q.Text, q.Status)
		}
	})
	t.Run("security/pending-question-hidden-from-audience", func(t *testing.T) {
		js := mustJSON(t, r.AudienceSnapshot())
		if contains(js, "Hur mår") {
			t.Fatal("pending question leaked")
		}
		ps := r.PresenterSnapshot()
		if len(ps.AllQuestions) != 1 || len(ps.Questions) != 1 {
			t.Fatal("presenter must see pending")
		}
	})
	t.Run("security/upvote-pending-rejected", func(t *testing.T) {
		if err := r.Upvote(ctx, q.ID, b); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	})
	t.Run("logical/approve-and-upvote-once", func(t *testing.T) {
		ctl(t, r, Control{Action: "qa", QuestionID: q.ID, Status: "approved"})
		if err := r.Upvote(ctx, q.ID, b); err != nil {
			t.Fatal(err)
		}
		if err := r.Upvote(ctx, q.ID, b); !errors.Is(err, ErrAlreadyVoted) {
			t.Fatalf("security: second upvote: %v", err)
		}
		if !r.VotedQuestions(ctx, b.ID)[q.ID] {
			t.Fatal("voted cache")
		}
		js := mustJSON(t, r.AudienceSnapshot())
		if !contains(js, "Hur mår ni? 😀") || !contains(js, `"upvotes":1`) {
			t.Fatal(js)
		}
	})
	t.Run("security/hidden-question-not-shown", func(t *testing.T) {
		ctl(t, r, Control{Action: "qa", QuestionID: q.ID, Status: "hidden"})
		if contains(mustJSON(t, r.AudienceSnapshot()), "Hur mår") {
			t.Fatal("hidden question leaked")
		}
		if err := r.Upvote(ctx, q.ID, a); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		ctl(t, r, Control{Action: "qa", QuestionID: q.ID, Status: "answered"})
		if qs := r.PresenterSnapshot().AllQuestions; qs[0].AnsweredAt == 0 {
			t.Fatal("answered_at")
		}
	})
	t.Run("logical/ordering-answered-last-then-upvotes", func(t *testing.T) {
		ctl(t, r, Control{Action: "qa", QuestionID: q.ID, Status: "approved"})
		q2, _ := r.AskQuestion(ctx, sl[0].ID, b, "second")
		q3, _ := r.AskQuestion(ctx, sl[0].ID, b, "third")
		ctl(t, r, Control{Action: "qa", QuestionID: q2.ID, Status: "answered"})
		ctl(t, r, Control{Action: "qa", QuestionID: q3.ID, Status: "approved"})
		qs := r.PresenterSnapshot().AllQuestions
		if qs[0].ID != q.ID || qs[1].ID != q3.ID || qs[2].ID != q2.ID {
			t.Fatalf("%+v", qs)
		}
	})
	t.Run("negative/bad-qa-controls", func(t *testing.T) {
		if err := r.Apply(ctx, Control{Action: "qa", QuestionID: "nope", Status: "approved"}); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if err := r.Apply(ctx, Control{Action: "qa", QuestionID: q.ID, Status: "deleted"}); !errors.Is(err, ErrBadControl) {
			t.Fatal(err)
		}
	})
	t.Run("negative/ask-validation", func(t *testing.T) {
		if _, err := r.AskQuestion(ctx, sl[0].ID, a, " \t\n "); !errors.Is(err, slides.ErrInvalidPayload) {
			t.Fatal(err)
		}
		if _, err := r.AskQuestion(ctx, sl[1].ID, a, "wrong slide"); !errors.Is(err, ErrNotActive) {
			t.Fatal(err)
		}
		masked, err := r.AskQuestion(ctx, sl[0].ID, a, "what the fuck")
		if err != nil || contains(masked.Text, "fuck") {
			t.Fatal("profanity not masked")
		}
		ctl(t, r, Control{Action: "lock"})
		if _, err := r.AskQuestion(ctx, sl[0].ID, a, "locked"); !errors.Is(err, ErrLocked) {
			t.Fatal(err)
		}
		ctl(t, r, Control{Action: "unlock"})
	})
	t.Run("boundary/max-20-questions", func(t *testing.T) {
		c, _ := f.join(r)
		for i := 0; i < 20; i++ {
			if _, err := r.AskQuestion(ctx, sl[0].ID, c, fmt.Sprint("q", i)); err != nil {
				t.Fatal(i, err)
			}
		}
		if _, err := r.AskQuestion(ctx, sl[0].ID, c, "21st"); !errors.Is(err, ErrLimit) {
			t.Fatal(err)
		}
	})
	t.Run("negative/upvote-unknown", func(t *testing.T) {
		if err := r.Upvote(ctx, "nope", a); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	})
	t.Run("resilience/voted-questions-reload-from-db", func(t *testing.T) {
		f.restart()
		r2, err := f.e.Room(ctx, r.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !r2.VotedQuestions(ctx, b.ID)[q.ID] {
			t.Fatal("upvote lost across restart")
		}
		if err := r2.Upvote(ctx, q.ID, b); !errors.Is(err, ErrAlreadyVoted) {
			t.Fatalf("security: upvote twice after restart: %v", err)
		}
		_ = f.e.End(ctx, r2.ID)
		if _, err := r2.AskQuestion(ctx, sl[0].ID, a, "x"); !errors.Is(err, ErrEnded) {
			t.Fatal(err)
		}
		if err := r2.Upvote(ctx, q.ID, a); !errors.Is(err, ErrEnded) {
			t.Fatal(err)
		}
	})
}

func TestRoom_AudienceSnapshotSecurity(t *testing.T) {
	f := newFixture(t)
	p, sl := f.deck("",
		slideDef{slides.TypeQuiz, cfgQuiz},
		slideDef{slides.TypeMultipleChoice, cfgPollHidden},
		slideDef{slides.TypeContent, cfgContent},
		slideDef{slides.TypeMultipleChoice, cfgPoll},
	)
	r := f.start(p)
	a, _ := f.join(r)
	sub := r.Subscribe(false, a.ID)
	defer r.Unsubscribe(sub)
	first := string(<-sub.C)

	t.Run("security/quiz-correct-hidden-before-show_correct", func(t *testing.T) {
		if err := r.Submit(sl[0].ID, a, vote("hel")); err != nil {
			t.Fatal(err)
		}
		for _, js := range []string{first, mustJSON(t, r.AudienceSnapshot())} {
			if contains(js, `"correct":true`) || contains(js, "SECRET-NOTES") || contains(js, `"correct_n"`) {
				t.Fatalf("leak: %s", js)
			}
		}
		ctl(t, r, Control{Action: "reveal"}) // reveal alone must not leak the answer
		if js := mustJSON(t, r.AudienceSnapshot()); contains(js, `"correct":true`) {
			t.Fatalf("reveal leaked correct answer: %s", js)
		}
		ps := mustJSON(t, r.PresenterSnapshot())
		if !contains(ps, `"correct":true`) || !contains(ps, "SECRET-NOTES-QUIZ") {
			t.Fatal("presenter must see answer and notes")
		}
	})
	t.Run("security/quiz-correct-shown-after-show_correct", func(t *testing.T) {
		ctl(t, r, Control{Action: "show_correct"})
		js := mustJSON(t, r.AudienceSnapshot())
		if !contains(js, `"correct":true`) || contains(js, "SECRET-NOTES") {
			t.Fatal(js)
		}
		if err := r.Submit(sl[0].ID, a, vote("hel")); err == nil {
			t.Fatal("show_correct must lock")
		}
		// stream receives the update too
		waitFor(t, sub.C, 2*time.Second, func(m string) bool { return contains(m, `"correct":true`) })
	})
	t.Run("security/results-hidden-until-reveal", func(t *testing.T) {
		ctl(t, r, Control{Action: "next"})
		if err := r.Submit(sl[1].ID, a, vote("o2")); err != nil {
			t.Fatal(err)
		}
		if s := r.AudienceSnapshot(); s.Results != nil {
			t.Fatal("results leaked before reveal")
		}
		if ps := r.PresenterSnapshot(); ps.Revealed || ps.ResultsAll == nil {
			t.Fatal("presenter view")
		}
		ctl(t, r, Control{Action: "reveal"})
		if s := r.AudienceSnapshot(); s.Results == nil || s.Results.Options[1].Count != 1 {
			t.Fatal("results not shown after reveal")
		}
		ctl(t, r, Control{Action: "hide"})
		if s := r.AudienceSnapshot(); s.Results != nil {
			t.Fatal("results shown after hide")
		}
	})
	t.Run("security/speaker-notes-never-in-audience", func(t *testing.T) {
		ctl(t, r, Control{Action: "next"})
		js := mustJSON(t, r.AudienceSnapshot())
		if contains(js, "SECRET-NOTES") {
			t.Fatal(js)
		}
		if r.PresenterSnapshot().Notes != "SECRET-NOTES-CONTENT" {
			t.Fatal("presenter notes")
		}
	})
	t.Run("security/results-visibility-on_reveal-setting", func(t *testing.T) {
		p2, sl2 := f.deck(`{"results_visibility":"on_reveal"}`, slideDef{slides.TypeMultipleChoice, cfgPoll})
		r2 := f.start(p2)
		b, _ := f.join(r2)
		_ = r2.Submit(sl2[0].ID, b, vote("o1"))
		if r2.AudienceSnapshot().Results != nil {
			t.Fatal("on_reveal leaked results")
		}
		ctl(t, r2, Control{Action: "reveal"})
		if r2.AudienceSnapshot().Results == nil {
			t.Fatal("not shown after reveal")
		}
	})
	t.Run("logical/audience-stream-results-visible-poll", func(t *testing.T) {
		ctl(t, r, Control{Action: "next"})
		if err := r.Submit(sl[3].ID, a, vote("o3")); err != nil {
			t.Fatal(err)
		}
		waitFor(t, sub.C, 2*time.Second, func(m string) bool { return contains(m, `"id":"o3","label":"Sogne","count":1`) })
	})
}

func TestRoom_ControlsAndEdges(t *testing.T) {
	f := newFixture(t)
	t.Run("edge/empty-deck", func(t *testing.T) {
		p, _ := f.deck("")
		r := f.start(p)
		for _, a := range []string{"next", "prev", "reveal", "hide", "lock", "unlock", "show_correct", "reset", "blank", "join"} {
			ctl(t, r, Control{Action: a})
		}
		if err := r.Apply(ctx, Control{Action: "goto", Index: 0}); !errors.Is(err, ErrBadControl) {
			t.Fatal(err)
		}
		s := r.AudienceSnapshot()
		if s.Slide != nil || s.SlideCount != 0 {
			t.Fatal("empty deck has no slide")
		}
		ps := r.PresenterSnapshot()
		if ps.Slide != nil || len(ps.Slides) != 0 {
			t.Fatal()
		}
		a, _ := f.join(r)
		if err := r.Submit("x", a, vote("o1")); !errors.Is(err, ErrNotActive) {
			t.Fatal(err)
		}
		if len(r.Deck()) != 0 {
			t.Fatal()
		}
	})
	p, sl := f.deck("", slideDef{slides.TypeMultipleChoice, cfgPoll}, slideDef{slides.TypeContent, cfgContent}, slideDef{slides.TypeContent, cfgContent})
	r := f.start(p)
	idx := func() int { return r.PresenterSnapshot().State.SlideIndex }
	t.Run("edge/prev-at-zero", func(t *testing.T) {
		ctl(t, r, Control{Action: "prev"})
		if idx() != 0 {
			t.Fatal(idx())
		}
	})
	t.Run("edge/next-at-end", func(t *testing.T) {
		ctl(t, r, Control{Action: "goto", Index: 2})
		ctl(t, r, Control{Action: "next"})
		if idx() != 2 {
			t.Fatal(idx())
		}
	})
	t.Run("boundary/goto-out-of-range", func(t *testing.T) {
		for _, i := range []int{-1, 3, 1 << 30} {
			if err := r.Apply(ctx, Control{Action: "goto", Index: i}); !errors.Is(err, ErrBadControl) {
				t.Fatalf("goto %d: %v", i, err)
			}
		}
		ctl(t, r, Control{Action: "goto", Index: 0})
		if idx() != 0 {
			t.Fatal()
		}
	})
	t.Run("negative/unknown-action", func(t *testing.T) {
		for _, a := range []string{"", "NEXT", "drop table", "next "} {
			if err := r.Apply(ctx, Control{Action: a}); !errors.Is(err, ErrBadControl) {
				t.Fatalf("%q: %v", a, err)
			}
		}
	})
	t.Run("logical/toggles-and-version", func(t *testing.T) {
		v0 := r.PresenterSnapshot().State.Version
		ctl(t, r, Control{Action: "blank"})
		ctl(t, r, Control{Action: "join"})
		st := r.PresenterSnapshot().State
		if !st.Blank || !st.ShowJoin || st.Version != v0+2 {
			t.Fatalf("%+v", st)
		}
		ctl(t, r, Control{Action: "next"}) // slide change clears blank
		if r.PresenterSnapshot().State.Blank {
			t.Fatal("blank should clear on slide change")
		}
		ctl(t, r, Control{Action: "prev"})
	})
	t.Run("logical/reset-clears-votes-in-db", func(t *testing.T) {
		a, _ := f.join(r)
		if err := r.Submit(sl[0].ID, a, vote("o1")); err != nil {
			t.Fatal(err)
		}
		ctl(t, r, Control{Action: "lock"})
		ctl(t, r, Control{Action: "reset"})
		if r.PresenterSnapshot().ResultsAll.Responses != 0 || r.PresenterSnapshot().Locked {
			t.Fatal("reset")
		}
		f.e.Flush()
		if rs, _ := f.st.Responses(ctx, r.ID, sl[0].ID); len(rs) != 0 {
			t.Fatal("reset not persisted")
		}
		if err := r.Submit(sl[0].ID, a, vote("o2")); err != nil {
			t.Fatalf("can vote again after reset: %v", err)
		}
	})
	t.Run("resilience/state-persisted-across-restart", func(t *testing.T) {
		ctl(t, r, Control{Action: "goto", Index: 1})
		ctl(t, r, Control{Action: "reveal"})
		f.restart()
		r2, err := f.e.Room(ctx, r.ID)
		if err != nil {
			t.Fatal(err)
		}
		st := r2.PresenterSnapshot().State
		if st.SlideIndex != 1 || !st.Revealed[sl[1].ID] {
			t.Fatalf("%+v", st)
		}
		r = r2
	})
	t.Run("negative/apply-after-end", func(t *testing.T) {
		_ = f.e.End(ctx, r.ID)
		if err := r.Apply(ctx, Control{Action: "next"}); !errors.Is(err, ErrEnded) {
			t.Fatal(err)
		}
		if s := r.AudienceSnapshot(); s.Status != "ended" {
			t.Fatal(s.Status)
		}
		if s := r.PresenterSnapshot(); s.Status != "ended" {
			t.Fatal(s.Status)
		}
		sub := r.Subscribe(false, "")
		m, ok := <-sub.C
		if !ok || !contains(string(m), `"status":"ended"`) {
			t.Fatal("ended subscribe")
		}
		if _, ok := <-sub.C; ok {
			t.Fatal("channel should be closed")
		}
	})
}

func TestRoom_ReloadPresentation(t *testing.T) {
	f := newFixture(t)
	th := &store.Theme{Name: "Custom", Config: json.RawMessage(`{"bg":"#000"}`)}
	if err := f.st.CreateTheme(ctx, th); err != nil {
		t.Fatal(err)
	}
	p, sl := f.deck("", slideDef{slides.TypeContent, cfgContent}, slideDef{slides.TypeContent, cfgContent}, slideDef{slides.TypeContent, cfgContent})
	p.ThemeID = th.ID
	_ = f.st.UpdatePresentation(ctx, p)
	r := f.start(p)
	if string(r.AudienceSnapshot().Theme) != `{"bg":"#000"}` {
		t.Fatal("custom theme")
	}
	ctl(t, r, Control{Action: "goto", Index: 2})
	t.Run("edge/index-clamped-after-delete", func(t *testing.T) {
		_ = f.st.DeleteSlide(ctx, sl[2])
		_ = f.st.DeleteSlide(ctx, sl[1])
		f.e.ReloadPresentation(ctx, p.ID)
		f.e.ReloadPresentation(ctx, "other") // no-op
		if s := r.PresenterSnapshot(); s.State.SlideIndex != 0 || s.SlideCount != 1 {
			t.Fatalf("%+v", s.State)
		}
	})
	t.Run("unexpected-data/invalid-slide-config", func(t *testing.T) {
		if _, err := f.st.DB.Exec(`UPDATE slides SET config='{"bogus":1' WHERE id=?`, sl[0].ID); err != nil {
			t.Fatal(err)
		}
		f.e.ReloadPresentation(ctx, p.ID)
		if s := r.AudienceSnapshot(); s.Slide == nil || s.Slide.Config.Title != "(invalid slide)" {
			t.Fatal("invalid slide placeholder")
		}
	})
}

func TestRoom_Reactions(t *testing.T) {
	f := newFixture(t)
	p, _ := f.deck(`{"reactions_enabled":true}`, slideDef{slides.TypeContent, cfgContent})
	r := f.start(p)
	pres := r.Subscribe(true, "")
	defer r.Unsubscribe(pres)
	<-pres.C
	t.Run("negative/unknown-emoji", func(t *testing.T) {
		for _, e := range []string{"", "x", "💩", "👍👍", " 👍"} {
			if err := r.React(e); !errors.Is(err, slides.ErrInvalidPayload) {
				t.Fatalf("%q: %v", e, err)
			}
		}
	})
	t.Run("logical/reaction-reaches-presenter", func(t *testing.T) {
		if err := r.React("👍"); err != nil {
			t.Fatal(err)
		}
		waitFor(t, pres.C, 2*time.Second, func(m string) bool { return contains(m, `"reactions":{"👍":1}`) })
	})
	t.Run("negative/disabled", func(t *testing.T) {
		p2, _ := f.deck("", slideDef{slides.TypeContent, cfgContent})
		r2 := f.start(p2)
		if err := r2.React("👍"); !errors.Is(err, ErrNotInteractive) {
			t.Fatal(err)
		}
	})
}

func TestRoom_LeaderboardSlide(t *testing.T) {
	f := newFixture(t)
	p, sl := f.deck(`{"collect_nicknames":true}`, slideDef{slides.TypeQuiz, cfgQuiz}, slideDef{slides.TypeLeaderboard, cfgBoard})
	r := f.start(p)
	names := []string{"Åke", "Øystein", "Päivi"}
	for i, n := range names {
		pa, _, err := r.Join(ctx, "", n)
		if err != nil {
			t.Fatal(err)
		}
		ch := "tur"
		if i < 2 {
			ch = "hel"
		}
		if err := r.Submit(sl[0].ID, pa, vote(ch)); err != nil {
			t.Fatal(err)
		}
	}
	ctl(t, r, Control{Action: "next"})
	s := r.AudienceSnapshot()
	if s.Results == nil || len(s.Results.Leaderboard) != 3 {
		t.Fatalf("leaderboard: %+v", s.Results)
	}
	if lb := s.Results.Leaderboard; lb[2].Nickname != "Päivi" || lb[2].Points != 0 {
		t.Fatalf("encoding/logical: %+v", lb)
	}
	if ps := r.PresenterSnapshot(); len(ps.Leaderboard) != 3 {
		t.Fatal()
	}
}

func TestRoom_Heartbeat(t *testing.T) {
	c := testLiveConfig()
	c.HeartbeatInterval = 15 * time.Millisecond
	f := newFixtureCfg(t, c)
	p, _ := f.deck("", slideDef{slides.TypeContent, cfgContent})
	r := f.start(p)
	s := r.Subscribe(false, "")
	defer r.Unsubscribe(s)
	waitFor(t, s.C, 2*time.Second, func(m string) bool { return m == ": ping\n\n" })
}

func TestEngine_ExpireStale(t *testing.T) {
	c := testLiveConfig()
	c.SessionExpiry = -time.Hour // everything is "old"
	f := newFixtureCfg(t, c)
	p, _ := f.deck("", slideDef{slides.TypeContent, cfgContent})
	r := f.start(p)
	// a DB-only active session (not loaded) is expired too
	ls := &store.LiveSession{PresentationID: p.ID, OwnerID: f.owner.ID, Code: "777777", State: json.RawMessage(`{}`)}
	_ = f.st.CreateLiveSession(ctx, ls)
	f.e.ExpireStale(ctx)
	if len(f.e.ActiveRooms()) != 0 {
		t.Fatal("room not expired")
	}
	for _, id := range []string{r.ID, ls.ID} {
		got, _ := f.st.LiveSessionByID(ctx, id)
		if got.Status != "ended" {
			t.Fatalf("%s still %s", id, got.Status)
		}
	}
}

func TestSSEFormat(t *testing.T) {
	b := sse("snapshot", map[string]string{"a": "Å"})
	if string(b) != "event: snapshot\ndata: {\"a\":\"Å\"}\n\n" {
		t.Fatalf("%q", b)
	}
	if string(sse("x", func() {})) != "event: x\ndata: {}\n\n" {
		t.Fatal("unmarshalable value must degrade to {}")
	}
	if !errors.Is(errf(ErrLimit, "n=%d", 3), ErrLimit) {
		t.Fatal()
	}
}
