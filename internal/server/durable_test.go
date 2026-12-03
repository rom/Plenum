package server

import (
	"database/sql"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/failpoint"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

type receiptView struct {
	SlideID    string `json:"slide_id"`
	Round      int    `json:"round"`
	Remaining  int    `json:"remaining"`
	Durability string `json:"durability"`
	Saved      bool   `json:"saved"`
}

func startedDeck(t *testing.T, e *env, settings func(*model.Settings)) (*model.Presentation, *participant) {
	t.Helper()
	d := quizDeck()
	if settings != nil {
		settings(&d.Settings)
	}
	p := e.admin.createPres(d)
	e.admin.control(p.ID, live.Control{Action: "start"})
	e.admin.control(p.ID, live.Control{Action: "goto", Index: 1}) // word cloud
	return p, e.join(p.Code)
}

func receiptOf(t *testing.T, r resp) receiptView {
	t.Helper()
	var rc receiptView
	r.json(t, &rc)
	return rc
}

// count runs a COUNT query on the test database (second connection).
func (e *env) count(q string, args ...any) int {
	e.t.Helper()
	db, err := sql.Open("sqlite", "file:"+e.db+"?_pragma=busy_timeout(5000)")
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(q, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func metricsText(e *env) string {
	return string(e.client().do("GET", "/metrics", nil).body)
}

func TestDurableReceipt_LogicSavedAfterCommit(t *testing.T) {
	e := newEnv(t)
	p, a := startedDeck(t, e, nil)
	r := a.respondKeyed("wc", "durable-key-00000001", model.Answer{Words: []string{"hello"}})
	rc := receiptOf(t, r)
	if r.code != 200 || !rc.Saved || rc.Durability != "durable" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// The receipt was only sent after the commit: the key is stored.
	if n := e.count(`SELECT COUNT(*) FROM answer_keys WHERE presentation_id=? AND idem_key=?`, p.ID, "durable-key-00000001"); n != 1 {
		t.Fatal(n)
	}
	// A retry is confirmed as saved and counts once.
	r = a.respondKeyed("wc", "durable-key-00000001", model.Answer{Words: []string{"hello"}})
	if rc := receiptOf(t, r); r.code != 200 || !rc.Saved || r.header.Get(replayedHeader) != "true" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if n := wordCount(t, e, p, "wc"); n != 1 {
		t.Fatal(n)
	}
	m := metricsText(e)
	for _, want := range []string{`plenum_answer_durability_mode{mode="durable"} 1`, `plenum_answer_durability_mode{mode="fast"} 0`,
		`plenum_answer_receipts_total{state="saved"} 2`, "plenum_answer_commit_wait_seconds_count", "plenum_live_durable_sessions 1",
		"plenum_live_write_transactions_total"} {
		if !strings.Contains(m, want) {
			t.Errorf("metrics: missing %s", want)
		}
	}
	// The participant's own view says the answer is saved.
	var mine live.MyAnswers
	a.do("GET", "/api/v1/live/"+p.Code+"/me", nil).json(t, &mine)
	if mine.Durability != live.DurabilityDurable || len(mine.Unsaved) != 0 {
		t.Fatalf("%+v", mine)
	}
	// The admin overview shows the mode.
	var ov struct {
		Live     live.Stats           `json:"live"`
		Sessions []live.ActiveSummary `json:"sessions"`
	}
	e.admin.do("GET", "/api/v1/admin/overview", nil).json(t, &ov)
	if ov.Live.Durability != live.DurabilityDurable || ov.Live.DurableSessions != 1 || ov.Sessions[0].Durability != live.DurabilityDurable {
		t.Fatalf("%+v", ov)
	}
}

func TestDurableReceipt_LogicFastModeNeverSaved(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Live.Durability = "fast" })
	_, a := startedDeck(t, e, nil)
	r := a.respondKeyed("wc", "fast-key-0000000001", model.Answer{Words: []string{"hi"}})
	if rc := receiptOf(t, r); r.code != 200 || rc.Saved || rc.Durability != "fast" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	var info struct {
		Durability string `json:"answer_durability"`
	}
	e.client().do("GET", "/api/v1/info", nil).json(t, &info)
	if info.Durability != "fast" {
		t.Fatal(info)
	}
	if m := metricsText(e); !strings.Contains(m, `plenum_answer_durability_mode{mode="fast"} 1`) || !strings.Contains(m, `plenum_answer_receipts_total{state="sent"} 1`) {
		t.Fatal(m)
	}
	// Binding votes and exam mode override the server's fast mode.
	_, b := startedDeck(t, e, func(s *model.Settings) { s.DurableAnswers = true })
	r = b.respondKeyed("wc", "fast-key-0000000002", model.Answer{Words: []string{"hi"}})
	if rc := receiptOf(t, r); r.code != 200 || !rc.Saved || rc.Durability != "durable" {
		t.Fatalf("%d %s", r.code, r.body)
	}
}

func TestDurableReceipt_ResilienceSlowCommitIsAccepted(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Live.CommitTimeout = 30 * time.Millisecond })
	p, a := startedDeck(t, e, nil)
	release := make(chan struct{})
	failpoint.Enable(failpoint.WriterBeforeApply, func() { <-release })
	t.Cleanup(func() { failpoint.Disable(failpoint.WriterBeforeApply) })
	r := a.respondKeyed("wc", "slow-key-0000000001", model.Answer{Words: []string{"slow"}})
	rc := receiptOf(t, r)
	if r.code != 202 || rc.Saved || rc.Durability != "durable" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	var mine live.MyAnswers
	a.do("GET", "/api/v1/live/"+p.Code+"/me", nil).json(t, &mine)
	if len(mine.Unsaved) != 1 || mine.Unsaved[0] != "wc" {
		t.Fatalf("%+v", mine)
	}
	failpoint.Disable(failpoint.WriterBeforeApply)
	close(release)
	// Asking again with the same key waits for the same write. A slow
	// database can take longer than the 30 ms commit timeout, so the phone
	// may hear "accepted" again; it retries the same key until "saved".
	r = a.respondKeyed("wc", "slow-key-0000000001", model.Answer{Words: []string{"slow"}})
	for deadline := time.Now().Add(10 * time.Second); r.code == 202 && time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
		r = a.respondKeyed("wc", "slow-key-0000000001", model.Answer{Words: []string{"slow"}})
	}
	if rc := receiptOf(t, r); r.code != 200 || !rc.Saved {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if n := wordCount(t, e, p, "wc"); n != 1 {
		t.Fatal(n)
	}
	if !regexp.MustCompile(`plenum_answer_receipts_total\{state="accepted"\} [1-9]`).MatchString(metricsText(e)) {
		t.Fatal("accepted receipt not counted")
	}
}

func TestDurableReceipt_NegativeFailedWriteIsRetried(t *testing.T) {
	e := newEnv(t)
	p, a := startedDeck(t, e, nil)
	e.sqlExec(`CREATE TRIGGER fail_keys BEFORE INSERT ON answer_keys BEGIN SELECT RAISE(ABORT, 'injected'); END`)
	r := a.respondKeyed("wc", "failing-key-00000001", model.Answer{Words: []string{"lost"}})
	if r.code != 503 || !strings.Contains(string(r.body), "not_saved") || r.header.Get("Retry-After") == "" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// A choice answer whose write failed and that was then replaced by a
	// newer answer is not written again over the newer one.
	e.admin.control(p.ID, live.Control{Action: "goto", Index: 0})
	if r := a.respondKeyed("mc", "failing-key-00000002", model.Answer{Choices: []string{"a"}}); r.code != 503 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	e.sqlExec(`DROP TRIGGER fail_keys`)
	if r := a.respondKeyed("mc", "failing-key-00000003", model.Answer{Choices: []string{"b"}}); r.code != 200 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if r := a.respondKeyed("mc", "failing-key-00000002", model.Answer{Choices: []string{"a"}}); r.code != 409 || !strings.Contains(string(r.body), "superseded") {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// The failed word-cloud answer is written on retry, once.
	e.admin.control(p.ID, live.Control{Action: "goto", Index: 1})
	r = a.respondKeyed("wc", "failing-key-00000001", model.Answer{Words: []string{"lost"}})
	if rc := receiptOf(t, r); r.code != 200 || !rc.Saved {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if n := e.count(`SELECT COUNT(*) FROM text_entries WHERE presentation_id=?`, p.ID); n != 1 {
		t.Fatalf("entries in the database: %d", n)
	}
	if !strings.Contains(metricsText(e), `plenum_answer_receipts_total{state="failed"} 2`) {
		t.Fatal("failed receipts not counted")
	}
}
