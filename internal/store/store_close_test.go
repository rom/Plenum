package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// TestCloseWaitsForConnectionsInUse: a transaction still open when Close
// is called keeps its connection; Close returns only once it has finished
// and the connection is closed, so the database files are settled.
func TestCloseWaitsForConnectionsInUse(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "c.db"), Options{MaxOpenConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := st.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	const hold = 150 * time.Millisecond
	go func() {
		time.Sleep(hold)
		_ = tx.Rollback()
	}()
	start := time.Now()
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d < hold {
		t.Fatalf("Close returned after %v, before the open transaction ended", d)
	}
	if n := st.db.Stats().OpenConnections; n != 0 {
		t.Fatalf("%d connections still open after Close", n)
	}
}

// TestCloseWaitIsBounded: a connection that is never released does not
// block Close for longer than closeWait.
func TestCloseWaitIsBounded(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, "sqlite", "file:"+filepath.Join(t.TempDir(), "b.db"), Options{MaxOpenConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	old := closeWait
	closeWait = 50 * time.Millisecond
	defer func() { closeWait = old }()
	tx, err := st.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_ = st.Close()
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("Close blocked for %v", d)
	}
	_ = tx.Rollback()
}
