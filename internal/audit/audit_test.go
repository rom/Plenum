package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/store"
)

func openStore(t *testing.T) *store.Store {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "audit.db") + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	st, err := store.Open(context.Background(), config.Database{Driver: "sqlite", DSN: dsn, MaxOpenConns: 4, MaxIdleConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if _, err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return st
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func all(t *testing.T, st *store.Store) []*store.AuditEntry {
	t.Helper()
	es, err := st.ListAudit(context.Background(), store.AuditFilter{Limit: 5000, Asc: true})
	if err != nil {
		t.Fatal(err)
	}
	return es
}

func TestRecord_Logical_ChainVerifies(t *testing.T) {
	st := openStore(t)
	l := New(st, quiet(), true, true, false)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		if err := l.Record(ctx, Event{Actor: "admin@example.se", Action: fmt.Sprintf("act.%d", i), Details: map[string]any{"i": i}}); err != nil {
			t.Fatal(err)
		}
	}
	es := all(t, st)
	if len(es) != 5 || es[0].PrevHash != "" || es[0].Outcome != "success" {
		t.Fatalf("entries: %+v", es[0])
	}
	for i := 1; i < len(es); i++ {
		if es[i].PrevHash != es[i-1].Hash || len(es[i].Hash) != 64 {
			t.Fatalf("chain link %d broken", i)
		}
	}
	res, err := Verify(ctx, st)
	if err != nil || !res.OK || res.Checked != 5 {
		t.Fatalf("verify: %+v %v", res, err)
	}
	// A fresh logger (process restart) continues the chain from the DB head.
	l2 := New(st, quiet(), true, true, false)
	_ = l2.Record(ctx, Event{Action: "after.restart", Outcome: "failure"})
	es = all(t, st)
	if es[5].PrevHash != es[4].Hash {
		t.Error("restart did not resume chain")
	}
	if res, _ := Verify(ctx, st); !res.OK || res.Checked != 6 {
		t.Errorf("verify after restart: %+v", res)
	}
}

func TestRecord_DisabledAndNil(t *testing.T) {
	var l *Logger
	if err := l.Record(context.Background(), Event{Action: "x"}); err != nil {
		t.Error(err)
	}
	st := openStore(t)
	if err := New(st, quiet(), false, true, false).Record(context.Background(), Event{Action: "x"}); err != nil {
		t.Error(err)
	}
	if n := len(all(t, st)); n != 0 {
		t.Errorf("disabled logger wrote %d entries", n)
	}
	// No chain: hashes stay empty.
	nc := New(st, quiet(), true, false, false)
	_ = nc.Record(context.Background(), Event{Action: "x"})
	if e := all(t, st)[0]; e.Hash != "" || e.PrevHash != "" {
		t.Errorf("unchained entry has hash: %+v", e)
	}
}

func TestVerify_Security_TamperDetection(t *testing.T) {
	ctx := context.Background()
	setup := func() (*store.Store, []*store.AuditEntry) {
		st := openStore(t)
		l := New(st, quiet(), true, true, false)
		for i := 0; i < 6; i++ {
			_ = l.Record(ctx, Event{Actor: "u", Action: "a", TargetID: fmt.Sprint(i)})
		}
		return st, all(t, st)
	}
	cases := map[string]struct {
		sql    string
		reason string
	}{
		"modified field":   {`UPDATE audit_log SET actor='mallory' WHERE id=?`, "hash mismatch"},
		"modified details": {`UPDATE audit_log SET details='{"x":1}' WHERE id=?`, "hash mismatch"},
		"modified outcome": {`UPDATE audit_log SET outcome='failure' WHERE id=?`, "hash mismatch"},
		"modified ts":      {`UPDATE audit_log SET ts=ts+1 WHERE id=?`, "hash mismatch"},
		"deleted row":      {`DELETE FROM audit_log WHERE id=?`, "prev_hash mismatch"},
		"forged hash":      {`UPDATE audit_log SET hash='00' WHERE id=?`, "hash mismatch"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			st, es := setup()
			target := es[3].ID
			if _, err := st.DB.ExecContext(ctx, st.Rebind(c.sql), target); err != nil {
				t.Fatal(err)
			}
			res, err := Verify(ctx, st)
			if err != nil {
				t.Fatal(err)
			}
			if res.OK || !strings.Contains(res.Reason, c.reason) || res.Checked != 3 {
				t.Fatalf("got %+v", res)
			}
		})
	}
	// Purging the oldest rows (retention) keeps the remainder verifiable.
	st, es := setup()
	if _, err := st.DB.ExecContext(ctx, st.Rebind(`DELETE FROM audit_log WHERE id<=?`), es[1].ID); err != nil {
		t.Fatal(err)
	}
	if res, _ := Verify(ctx, st); !res.OK || res.Checked != 4 {
		t.Errorf("after retention purge: %+v", res)
	}
}

func TestVerify_EmptyAndLarge(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	if res, err := Verify(ctx, st); err != nil || !res.OK || res.Checked != 0 {
		t.Fatalf("empty: %+v %v", res, err)
	}
	// More than one verification batch (1000 rows).
	l := New(st, quiet(), true, true, false)
	for i := 0; i < 1005; i++ {
		if err := l.Record(ctx, Event{Action: "bulk"}); err != nil {
			t.Fatal(err)
		}
	}
	if res, err := Verify(ctx, st); err != nil || !res.OK || res.Checked != 1005 {
		t.Fatalf("large: %+v %v", res, err)
	}
}

func TestRecord_Concurrency_ThenVerify(t *testing.T) {
	st := openStore(t)
	l := New(st, quiet(), true, true, false)
	ctx := context.Background()
	var wg sync.WaitGroup
	errs := make(chan error, 200)
	for g := 0; g < 10; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				errs <- l.Record(ctx, Event{Actor: fmt.Sprint("g", g), Action: "concurrent", Details: map[string]any{"i": i}})
			}
		}(g)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	res, err := Verify(ctx, st)
	if err != nil || !res.OK || res.Checked != 200 {
		t.Fatalf("verify after concurrent writes: %+v %v", res, err)
	}
}

func TestRecord_Encoding_Details(t *testing.T) {
	st := openStore(t)
	var buf bytes.Buffer
	l := New(st, slog.New(slog.NewJSONHandler(&buf, nil)), true, true, true)
	ctx := context.Background()
	ev := Event{Actor: "Åsa Öberg 😀", Action: "login", IP: "::1", TargetType: "user", TargetID: "ÆØÅ\u200b\u202e",
		Details: map[string]any{"note": "مرحبا\x00\xff", "nested": map[string]any{"k": []int{1, 2}}}}
	if err := l.Record(ctx, ev); err != nil {
		t.Fatal(err)
	}
	e := all(t, st)[0]
	if e.Actor != ev.Actor || e.TargetID != ev.TargetID {
		t.Errorf("text mangled: %+v", e)
	}
	if !json.Valid(e.Details) {
		t.Errorf("details not valid JSON: %s", e.Details)
	}
	if !strings.Contains(buf.String(), `"msg":"audit"`) || !strings.Contains(buf.String(), `"action":"login"`) {
		t.Errorf("stdout mirror: %s", buf.String())
	}
	if res, _ := Verify(ctx, st); !res.OK {
		t.Errorf("verify: %+v", res)
	}
}

func TestRecord_SizeResource_DetailsCapped(t *testing.T) {
	st := openStore(t)
	l := New(st, quiet(), true, true, false)
	ctx := context.Background()
	_ = l.Record(ctx, Event{Action: "big", Details: map[string]any{"blob": strings.Repeat("x", 20<<10)}})
	_ = l.Record(ctx, Event{Action: "unmarshalable", Details: map[string]any{"ch": make(chan int)}})
	_ = l.Record(ctx, Event{Action: "boundary", Details: map[string]any{"b": strings.Repeat("y", 16<<10-20)}})
	es := all(t, st)
	if string(es[0].Details) != "{}" || string(es[1].Details) != "{}" {
		t.Errorf("oversized/unmarshalable details not replaced: %.40s / %.40s", es[0].Details, es[1].Details)
	}
	if len(es[2].Details) < 16<<10-20 {
		t.Errorf("details just under the cap dropped: %d", len(es[2].Details))
	}
	if res, _ := Verify(ctx, st); !res.OK {
		t.Errorf("verify: %+v", res)
	}
}

func TestDigest_Regression_UnambiguousEncoding(t *testing.T) {
	// Without length prefixes, shifting a boundary between two fields would
	// produce the same hash ("ab"+"c" == "a"+"bc").
	a := &store.AuditEntry{TS: 1, Actor: "ab", Action: "c", Details: []byte("{}")}
	b := &store.AuditEntry{TS: 1, Actor: "a", Action: "bc", Details: []byte("{}")}
	if digest("", a) == digest("", b) {
		t.Fatal("field boundary ambiguity")
	}
	if digest("", a) != digest("", a) {
		t.Fatal("digest not deterministic")
	}
	if digest("x", a) == digest("", a) {
		t.Fatal("prev hash not bound")
	}
}

func TestResilience_StoreErrors(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()
	var buf bytes.Buffer
	l := New(st, slog.New(slog.NewTextHandler(&buf, nil)), true, true, false)
	_ = l.Record(ctx, Event{Action: "first"})
	_ = st.Close()
	if err := l.Record(ctx, Event{Action: "after.close"}); err == nil {
		t.Error("write to closed store reported success")
	}
	if !strings.Contains(buf.String(), "audit write failed") {
		t.Error("write failure not logged")
	}
	// A fresh chained logger cannot load the chain head.
	if err := New(st, quiet(), true, true, false).Record(ctx, Event{Action: "x"}); err == nil || !strings.Contains(err.Error(), "chain head") {
		t.Errorf("chain head error: %v", err)
	}
	if _, err := Verify(ctx, st); err == nil {
		t.Error("verify on closed store reported success")
	}
	// Cancelled request context: the write is detached and still succeeds.
	st2 := openStore(t)
	l2 := New(st2, quiet(), true, true, false)
	cctx, cancel := context.WithCancel(ctx)
	_ = l2.Record(cctx, Event{Action: "warm"}) // load chain head while ctx is live
	cancel()
	if err := l2.Record(cctx, Event{Action: "cancelled.request"}); err != nil {
		t.Errorf("cancelled request not audited: %v", err)
	}
}
