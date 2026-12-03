package collab

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newTestHub() (*Hub, *clock) {
	c := &clock{t: time.Unix(1_700_000_000, 0)}
	h := NewHub(Options{MemberTTL: 90 * time.Second, LeaseTTL: 20 * time.Second, SweepEvery: time.Hour, MaxMembers: 3, Now: c.now})
	return h, c
}

func last(t *testing.T, s *Sub) Frame {
	t.Helper()
	var f Frame
	select {
	case b, ok := <-s.C:
		if !ok {
			t.Fatal("closed")
		}
		if err := json.Unmarshal(b, &f); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("no frame")
	}
	return f
}

func TestHub_LogicJoinLeave(t *testing.T) {
	h, _ := newTestHub()
	defer h.Close()
	a, err := h.Join("p", Member{ID: "c1", UserID: "u1", Name: "Anna Andersson", Mode: ModeEdit}, 4)
	if err != nil {
		t.Fatal(err)
	}
	f := last(t, a)
	if len(f.Members) != 1 || f.Members[0].Initials != "AA" || f.Revision != 4 || f.Members[0].Mode != ModeEdit {
		t.Fatalf("%+v", f)
	}
	b, _ := h.Join("p", Member{ID: "c2", UserID: "u2", Name: "Bo", Mode: "weird"}, 3)
	fa, fb := last(t, a), last(t, b)
	if len(fa.Members) != 2 || len(fb.Members) != 2 || fb.Members[1].Mode != ModeView || fb.Revision != 4 {
		t.Fatalf("%+v", fb)
	}
	h.Leave(b)
	h.Leave(b) // twice is harmless
	if f := last(t, a); len(f.Members) != 1 {
		t.Fatalf("%+v", f)
	}
	if _, ok := <-b.C; ok {
		t.Fatal("left subscription still open")
	}
	h.Leave(a)
	if f := h.Snapshot("p"); len(f.Members) != 0 {
		t.Fatal("room kept")
	}
}

func TestHub_BoundaryRoomFull(t *testing.T) {
	h, _ := newTestHub()
	defer h.Close()
	for i := 0; i < 3; i++ {
		if _, err := h.Join("p", Member{ID: fmt.Sprint(i), UserID: "u"}, 1); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.Join("p", Member{ID: "x", UserID: "u"}, 1); err != ErrRoomFull {
		t.Fatalf("got %v", err)
	}
}

func TestHub_LogicPresenceExpiry(t *testing.T) {
	h, c := newTestHub()
	defer h.Close()
	a, _ := h.Join("p", Member{ID: "c1", UserID: "u1", Name: "A", Mode: ModeEdit}, 1)
	b, _ := h.Join("p", Member{ID: "c2", UserID: "u2", Name: "B", Mode: ModeEdit}, 1)
	c.add(60 * time.Second)
	if _, err := h.Heartbeat("p", Beat{ConnID: "c1", UserID: "u1", Slide: "s1"}); err != nil {
		t.Fatal(err)
	}
	c.add(40 * time.Second) // c2 silent for 100 s, c1 for 40 s
	h.Sweep()
	f := h.Snapshot("p")
	if len(f.Members) != 1 || f.Members[0].ID != "c1" || f.Members[0].Slide != "s1" {
		t.Fatalf("%+v", f)
	}
	// The expired member's stream is closed so its client reconnects.
	for range b.C {
	}
	_ = a
}

func TestHub_LogicLeaseAndExpiry(t *testing.T) {
	h, c := newTestHub()
	defer h.Close()
	h.Join("p", Member{ID: "c1", UserID: "u1", Name: "Anna", Mode: ModeEdit}, 1)
	h.Join("p", Member{ID: "c2", UserID: "u2", Name: "Bo", Mode: ModeEdit}, 1)
	h.Join("p", Member{ID: "c3", UserID: "u3", Name: "Viv", Mode: ModeView}, 1)
	l, err := h.Heartbeat("p", Beat{ConnID: "c1", UserID: "u1", Slide: "s1", Editing: true})
	if err != nil || l == nil || l.ConnID != "c1" || l.Name != "Anna" {
		t.Fatalf("%+v %v", l, err)
	}
	// Bo asks for the same slide: Anna keeps it (soft lock, reported).
	l, _ = h.Heartbeat("p", Beat{ConnID: "c2", UserID: "u2", Slide: "s1", Editing: true})
	if l == nil || l.ConnID != "c1" {
		t.Fatalf("%+v", l)
	}
	// Viewers never take leases but see them.
	l, _ = h.Heartbeat("p", Beat{ConnID: "c3", UserID: "u3", Slide: "s1", Editing: true})
	if l == nil || l.ConnID != "c1" {
		t.Fatalf("%+v", l)
	}
	if f := h.Snapshot("p"); len(f.Leases) != 1 {
		t.Fatalf("%+v", f.Leases)
	}
	// Renewal keeps it alive past the first TTL.
	c.add(15 * time.Second)
	h.Heartbeat("p", Beat{ConnID: "c1", UserID: "u1", Slide: "s1", Editing: true})
	c.add(15 * time.Second)
	if l, _ := h.Heartbeat("p", Beat{ConnID: "c2", UserID: "u2", Slide: "s1", Editing: true}); l.ConnID != "c1" {
		t.Fatal("renewed lease lost")
	}
	// Without renewal it expires; Bo can then take it.
	c.add(21 * time.Second)
	if f := h.Snapshot("p"); len(f.Leases) != 0 {
		t.Fatal("expired lease listed")
	}
	l, _ = h.Heartbeat("p", Beat{ConnID: "c2", UserID: "u2", Slide: "s1", Editing: true})
	if l.ConnID != "c2" {
		t.Fatalf("%+v", l)
	}
	// Moving to another slide or stopping releases it.
	h.Heartbeat("p", Beat{ConnID: "c2", UserID: "u2", Slide: "s2", Editing: false})
	if f := h.Snapshot("p"); len(f.Leases) != 0 {
		t.Fatalf("%+v", f.Leases)
	}
	h.Heartbeat("p", Beat{ConnID: "c2", UserID: "u2", Slide: "s2", Editing: true})
	c.add(25 * time.Second)
	h.Sweep()
	if f := h.Snapshot("p"); len(f.Leases) != 0 {
		t.Fatal("sweep kept expired lease")
	}
}

func TestHub_SecurityHeartbeatNeedsOwnConnection(t *testing.T) {
	h, _ := newTestHub()
	defer h.Close()
	h.Join("p", Member{ID: "c1", UserID: "u1", Mode: ModeEdit}, 1)
	if _, err := h.Heartbeat("p", Beat{ConnID: "c1", UserID: "intruder", Slide: "s", Editing: true}); err != ErrUnknownMember {
		t.Fatal("another user's connection accepted")
	}
	if _, err := h.Heartbeat("other", Beat{ConnID: "c1", UserID: "u1"}); err != ErrUnknownMember {
		t.Fatal("connection of another presentation accepted")
	}
	if _, err := h.Heartbeat("p", Beat{ConnID: "nope", UserID: "u1"}); err != ErrUnknownMember {
		t.Fatal("unknown connection accepted")
	}
}

func TestHub_LogicPublish(t *testing.T) {
	h, _ := newTestHub()
	defer h.Close()
	h.Publish("nobody", Update{Revision: 9}) // no room: ignored
	a, _ := h.Join("p", Member{ID: "c1", UserID: "u1"}, 1)
	last(t, a)
	h.Publish("p", Update{Revision: 2, By: "u2", Slides: []string{"s1"}})
	f := last(t, a)
	if f.Revision != 2 || f.Last == nil || f.Last.Slides[0] != "s1" || f.Last.At == 0 {
		t.Fatalf("%+v", f)
	}
}

func TestHub_ConcurrencyJoinBeatPublish(t *testing.T) {
	h := NewHub(Options{SweepEvery: time.Millisecond, MemberTTL: time.Hour})
	defer h.Close()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s, err := h.Join("p", Member{ID: fmt.Sprint("c", i), UserID: fmt.Sprint("u", i), Mode: ModeEdit}, 1)
			if err != nil {
				t.Error(err)
				return
			}
			for j := 0; j < 50; j++ {
				h.Heartbeat("p", Beat{ConnID: s.ID, UserID: fmt.Sprint("u", i), Slide: fmt.Sprint("s", j%3), Editing: j%2 == 0})
				h.Publish("p", Update{Revision: int64(j)})
				select {
				case <-s.C:
				default:
				}
			}
			h.Leave(s)
		}(i)
	}
	wg.Wait()
	if f := h.Snapshot("p"); len(f.Members) != 0 || len(f.Leases) != 0 {
		t.Fatalf("%+v", f)
	}
	// The sweeper stops by itself once no presentation is open.
	deadline := time.Now().Add(2 * time.Second)
	for {
		h.mu.Lock()
		running := h.sweeping
		h.mu.Unlock()
		if !running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("sweeper still running")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestHub_ConcurrencySaveLock(t *testing.T) {
	h := NewHub(Options{})
	n := 0
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer h.LockSave("p")()
			n++
		}()
	}
	wg.Wait()
	if n != 50 {
		t.Fatal(n)
	}
}

func TestInitials_Encoding(t *testing.T) {
	cases := map[string]string{"Åsa Öberg": "ÅÖ", "anna.berg@example.com": "AB", "": "?", "  ": "?", "élodie": "É", "Jean-Luc Picard Smith": "JL", "!!!": "?"}
	for in, want := range cases {
		if got := Initials(in); got != want {
			t.Errorf("%q: %q want %q", in, got, want)
		}
	}
	if ColorIndex("x") != ColorIndex("x") || ColorIndex("x") < 0 || ColorIndex("x") >= Colors {
		t.Fatal("colour")
	}
}

func TestHub_EdgeCloseEndsStreams(t *testing.T) {
	h, _ := newTestHub()
	a, _ := h.Join("p", Member{ID: "c1", UserID: "u1"}, 1)
	h.Close()
	h.Close()
	for range a.C {
	}
	if f := h.Snapshot("p"); len(f.Members) != 0 {
		t.Fatal("members after close")
	}
}
