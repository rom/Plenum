package live

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestRemoteKey_CreateCheckRotate(t *testing.T) {
	st := newFake(deck())
	m, _ := newMgr(t, st, cfg())
	s, err := m.Get(context.Background(), "pres")
	if err != nil {
		t.Fatal(err)
	}
	if s.CheckRemoteKey("") {
		t.Fatal("empty key accepted")
	}
	k := s.RemoteKey()
	if len(k) != 16 || s.RemoteKey() != k || !s.CheckRemoteKey(k) || s.CheckRemoteKey(k+"x") {
		t.Fatalf("key %q", k)
	}
	// Persisted immediately, and never sent in presenter frames.
	st.mu.Lock()
	saved := string(st.state["pres"])
	st.mu.Unlock()
	if !strings.Contains(saved, `"remote_key":"`+k+`"`) {
		t.Fatalf("not persisted: %s", saved)
	}
	b, _ := json.Marshal(s.Snapshot())
	if strings.Contains(string(b), k) || strings.Contains(string(b), "remote_key") {
		t.Fatal("key leaked in presenter frame")
	}
	k2 := s.RotateRemoteKey()
	if k2 == k || s.CheckRemoteKey(k) || !s.CheckRemoteKey(k2) {
		t.Fatal("rotation")
	}
	// Reloading restores the key from the saved state.
	m.Unload("pres")
	s2, _ := m.Get(context.Background(), "pres")
	if !s2.CheckRemoteKey(k2) {
		t.Fatal("key lost on reload")
	}
}

func TestRemoteKey_ConcurrentCreateIsStable(t *testing.T) {
	m, _ := newMgr(t, newFake(deck()), cfg())
	s, _ := m.Get(context.Background(), "pres")
	var wg sync.WaitGroup
	keys := make(chan string, 32)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); keys <- s.RemoteKey() }()
	}
	wg.Wait()
	close(keys)
	first := ""
	for k := range keys {
		if first == "" {
			first = k
		}
		if k != first {
			t.Fatal("concurrent first use created different keys")
		}
	}
}

func TestRemoteKey_SaveFailureStaysDirty(t *testing.T) {
	st := newFake(deck())
	m, _ := newMgr(t, st, cfg())
	s, _ := m.Get(context.Background(), "pres")
	st.mu.Lock()
	st.saveErr = errors.New("disk full")
	st.mu.Unlock()
	k := s.RotateRemoteKey()
	if !s.CheckRemoteKey(k) {
		t.Fatal("rotation must apply in memory even when saving fails")
	}
	s.mu.Lock()
	dirty := s.stateDirty
	s.mu.Unlock()
	if !dirty {
		t.Fatal("failed save not retried later")
	}
}
