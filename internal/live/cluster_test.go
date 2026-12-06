package live

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rom/plenum/internal/cluster/bus"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/moderation"
	"github.com/rom/plenum/internal/store"
)

// testTTL is short to keep the tests fast, but renewals run every testTTL/3
// with that as their timeout: under -race on a slow single-CPU runner a
// SQLite write can take over 100 ms, so 300 ms let healthy leases expire.
const testTTL = time.Second

var clusterKey = bus.DeriveKey([]byte("0123456789abcdef0123456789abcdef"))

type clusterEnv struct {
	t   *testing.T
	st  *store.Store
	hub *bus.Hub
	id  string
}

func newClusterEnv(t *testing.T) *clusterEnv {
	t.Helper()
	// Idle connections kept, as in production: opening a connection per
	// statement makes lease renewals slow enough under -race to miss.
	st, err := store.Open(context.Background(), "sqlite", "file:"+filepath.Join(t.TempDir(), "c.db"), store.Options{MaxOpenConns: 4, MaxIdleConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	p := &model.Presentation{ID: model.NewID(), Title: "Deck", Settings: model.Settings{QAEnabled: true},
		Slides: []model.Slide{{Type: model.MultipleChoice, Title: "Q", Options: []model.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}}}}
	model.Normalize(p)
	if err := st.CreatePresentation(context.Background(), p, 6); err != nil {
		t.Fatal(err)
	}
	return &clusterEnv{t: t, st: st, hub: bus.NewHub(), id: p.ID}
}

func (e *clusterEnv) node(name string) *Manager {
	e.t.Helper()
	b := e.hub.Bus()
	m := NewManager(Config{BroadcastInterval: 10 * time.Millisecond, HeartbeatInterval: 50 * time.Millisecond,
		PersistInterval: 20 * time.Millisecond, IdleUnloadAfter: time.Hour, MaxParticipants: 100,
		MaxOpenTextPerSlide: 100, MaxQuestionsPerSession: 100,
		Cluster: &ClusterConfig{NodeID: name, Addr: "http://" + name, LeaseTTL: testTTL, Leases: e.st, Bus: b, Key: clusterKey},
	}, e.st, moderation.New(nil, nil), slog.New(slog.NewTextHandler(io.Discard, nil)))
	e.t.Cleanup(func() { m.Close(); b.Close() })
	return m
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// next returns the next non-ping frame, or "" when the channel closed.
func next(t *testing.T, sub *Subscriber) (map[string]any, bool) {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case f, ok := <-sub.C:
			if !ok {
				return nil, false
			}
			var v map[string]any
			if err := json.Unmarshal(f, &v); err != nil {
				t.Fatalf("bad frame %q", f)
			}
			if v["type"] == "ping" {
				continue
			}
			return v, true
		case <-timeout:
			t.Fatal("no frame")
		}
	}
}

func waitClosed(t *testing.T, sub *Subscriber) {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case _, ok := <-sub.C:
			if !ok {
				return
			}
		case <-timeout:
			t.Fatal("subscriber not closed")
		}
	}
}

func TestClusterOwnerAndRelay(t *testing.T) {
	e := newClusterEnv(t)
	a, b := e.node("a"), e.node("b")
	ctx := context.Background()
	sess, err := a.Get(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Get(ctx, e.id); err == nil {
		t.Fatal("second node acquired a held lease")
	} else {
		var oe *OwnedElsewhere
		if !errors.As(err, &oe) || oe.NodeID != "a" || oe.Addr != "http://a" || !strings.Contains(err.Error(), "node a") {
			t.Fatalf("want OwnedElsewhere(a): %v", err)
		}
	}
	src, err := b.Source(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	rl, ok := src.(*Relay)
	if !ok || rl.Owner() != "a" {
		t.Fatalf("edge source: %T", src)
	}
	pres := sess.Subscribe(AudiencePresenter)
	part := src.Subscribe(AudienceParticipant)
	screen := src.Subscribe(AudienceScreen)
	// Subscribe first: a relay without subscribers is shut after one
	// maintenance interval (100 ms with the test TTL), which a slow -race
	// run can exceed between two Source calls.
	if again, _ := b.Source(ctx, e.id); again != src {
		t.Fatal("relay not reused")
	}
	// The edge's participant counts as online on the owner.
	eventually(t, "remote online", func() bool {
		f, _ := next(t, pres)
		return f["online"] == float64(1)
	})
	if err := sess.Control(Control{Action: "start"}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "relayed active frame", func() bool {
		f, ok := next(t, part)
		return ok && f["active"] == true
	})
	if f, _ := next(t, screen); f["type"] != "presenter" {
		t.Fatalf("screen frame: %v", f)
	}
	// A late subscriber gets the cached frame at once.
	late := src.Subscribe(AudienceParticipant)
	select {
	case f := <-late.C:
		if !strings.Contains(string(f), `"active":true`) {
			t.Fatalf("cached frame: %s", f)
		}
	case <-time.After(time.Second):
		t.Fatal("no cached frame")
	}
	eventually(t, "two remote participants", func() bool {
		f, _ := next(t, pres)
		return f["online"] == float64(2)
	})
	src.Unsubscribe(late)
	src.Unsubscribe(late)
	cs := b.ClusterStats()
	if cs.Relays != 1 || cs.RelayedSubscribers != 2 || cs.FramesRelayed == 0 || cs.NodeID != "b" {
		t.Fatalf("edge stats: %+v", cs)
	}
	if as := a.ClusterStats(); as.Leases != 1 || as.FramesPublished == 0 {
		t.Fatalf("owner stats: %+v", as)
	}
	if b.BusErr() != nil || !b.Clustered() || b.Draining() {
		t.Fatal("bus state")
	}
	eventually(t, "online after a relayed unsubscribe", func() bool { return a.Sessions()[0].Online == 1 })
	// Idle sessions keep the relay alive (owner "alive" messages).
	time.Sleep(2 * testTTL)
	if rl.isClosed() {
		t.Fatal("relay closed while the owner is alive")
	}
	// Graceful shutdown of the owner: relayed streams close without bye
	// and the edge can take over at once.
	a.Close()
	waitClosed(t, part)
	if part.Reason() != CloseRestart {
		t.Fatal("expected a restart close")
	}
	if pres.Reason() != CloseRestart {
		t.Fatal("owner streams must close without bye in cluster mode")
	}
	s2, err := b.Get(ctx, e.id)
	if err != nil {
		t.Fatalf("takeover after graceful shutdown: %v", err)
	}
	if !s2.State().Active {
		t.Fatal("state not persisted on drain")
	}
}

func TestClusterCrashTakeover(t *testing.T) {
	e := newClusterEnv(t)
	a, b := e.node("a"), e.node("b")
	ctx := context.Background()
	if _, err := a.Get(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	src, err := b.Source(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	sub := src.Subscribe(AudienceParticipant)
	if _, ok := next(t, sub); !ok {
		t.Fatal("no first frame")
	}
	start := time.Now()
	a.Halt()
	a.Halt()
	// The edge's watchdog notices after about a TTL and closes (no bye).
	waitClosed(t, sub)
	if sub.Reason() != CloseRestart || time.Since(start) < testTTL/2 {
		t.Fatalf("relay closed too early or with bye: %v", time.Since(start))
	}
	eventually(t, "takeover after TTL", func() bool {
		_, err := b.Get(ctx, e.id)
		return err == nil
	})
	if a.Get(ctx, e.id); a.Loaded(e.id) != nil {
		t.Fatal("halted node still has the session")
	}
}

// flakyLeases fails the next n renewals.
type flakyLeases struct {
	LeaseStore
	mu    sync.Mutex
	fails int
	calls int
	at    []time.Time
}

func (f *flakyLeases) RenewLeases(ctx context.Context, node, addr string, ttl time.Duration) ([]string, error) {
	f.mu.Lock()
	f.calls++
	f.at = append(f.at, time.Now())
	fail := f.fails > 0
	if fail {
		f.fails--
	}
	f.mu.Unlock()
	if fail {
		return nil, errors.New("pool exhausted")
	}
	return f.LeaseStore.RenewLeases(ctx, node, addr, ttl)
}

// Regression (cluster load test): a failed renewal was only retried a full
// interval (lease_ttl/3) later, so two slow database moments in a row
// dropped every session. Failures are now retried after interval/5.
func TestClusterRenewRetriesSoonAfterFailure(t *testing.T) {
	e := newClusterEnv(t)
	fl := &flakyLeases{LeaseStore: e.st}
	b := e.hub.Bus()
	m := NewManager(Config{BroadcastInterval: 10 * time.Millisecond, HeartbeatInterval: 50 * time.Millisecond,
		PersistInterval: 20 * time.Millisecond, IdleUnloadAfter: time.Hour, MaxParticipants: 100,
		MaxOpenTextPerSlide: 100, MaxQuestionsPerSession: 100,
		Cluster: &ClusterConfig{NodeID: "a", Addr: "http://a", LeaseTTL: 3 * time.Second, Leases: fl, Bus: b, Key: clusterKey},
	}, e.st, moderation.New(nil, nil), slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(func() { m.Close(); b.Close() })
	if got := m.cl.retryInterval(); got != 200*time.Millisecond {
		t.Fatal(got)
	}
	sess, err := m.Get(context.Background(), e.id)
	if err != nil {
		t.Fatal(err)
	}
	// Interval 1 s, local deadline 2.4 s after each renewal. Two failures
	// in a row: with retries 200 ms apart the third attempt (at ~1.4 s)
	// renews in time; a full interval later (3 s) would be too late.
	fl.mu.Lock()
	fl.fails = 2
	fl.mu.Unlock()
	eventually(t, "renewal after two failures", func() bool {
		fl.mu.Lock()
		defer fl.mu.Unlock()
		return fl.calls >= 3
	})
	fl.mu.Lock()
	n := len(fl.at)
	gap1, gap2 := fl.at[n-2].Sub(fl.at[n-3]), fl.at[n-1].Sub(fl.at[n-2])
	fl.mu.Unlock()
	if gap1 > 600*time.Millisecond || gap2 > 600*time.Millisecond {
		t.Fatalf("failed renewals retried after %v and %v, want ~200ms", gap1, gap2)
	}
	time.Sleep(1500 * time.Millisecond)
	if m.Loaded(e.id) != sess || !sess.leaseValid() || m.ClusterStats().LeasesLost != 0 {
		t.Fatal("session dropped after transient renewal failures")
	}
	if n := m.ClusterStats().RenewErrors; n != 2 {
		t.Fatalf("renew errors %d", n)
	}
	if retry := (&cluster{interval: 0}).retryInterval(); retry != time.Millisecond {
		t.Fatal(retry)
	}
}

func TestClusterLeaseLossFencing(t *testing.T) {
	e := newClusterEnv(t)
	a := e.node("a")
	ctx := context.Background()
	sess, err := a.Get(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	sub := sess.Subscribe(AudienceParticipant)
	// a pauses past its local deadline and another node takes the lease.
	if err := e.st.ReleaseLease(ctx, e.id, "a"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := e.st.AcquireLease(ctx, e.id, "x", "http://x", time.Minute); !ok || err != nil {
		t.Fatal("steal", err)
	}
	sess.leaseUntil.Store(1)
	if _, err := a.Get(ctx, e.id); err == nil {
		t.Fatal("fenced session served")
	}
	if err := sess.Control(Control{Action: "start"}); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, sub)
	if sub.Reason() != CloseRestart || a.Loaded(e.id) != nil || a.ClusterStats().LeasesLost != 1 {
		t.Fatal("lost session not dropped")
	}
	// Nothing was persisted after the loss.
	a.Flush()
	if st, _ := a.StoredState(ctx, e.id); st.Active {
		t.Fatal("state persisted after the lease was lost")
	}
	if _, err := a.Get(ctx, e.id); err == nil {
		t.Fatal("acquired a stolen lease")
	}
	// Local fencing: an expired local deadline refuses service and saves.
	if err := e.st.ReleaseLease(ctx, e.id, "x"); err != nil {
		t.Fatal(err)
	}
	s2, err := a.Get(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	s2.leaseUntil.Store(1)
	if _, err := a.Get(ctx, e.id); !errors.Is(err, ErrBusy) {
		t.Fatalf("expired local lease: %v", err)
	}
	s2.mu.Lock()
	s2.state.Active = true
	s2.stateDirty = true
	s2.mu.Unlock()
	s2.persistState(true)
	if st, _ := a.StoredState(ctx, e.id); st.Active {
		t.Fatal("persisted while fenced")
	}
}

func TestClusterDrainDiscardAndRecheck(t *testing.T) {
	e := newClusterEnv(t)
	a, b := e.node("a"), e.node("b")
	ctx := context.Background()
	if _, err := a.Get(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	src, _ := b.Source(ctx, e.id)
	sub := src.Subscribe(AudienceParticipant)
	next(t, sub)
	// Deleting on a non-owner forwards the discard; edges say bye.
	b.Discard(e.id)
	waitClosed(t, sub)
	if sub.Reason() != CloseEnded {
		t.Fatal("deleted presentation must end streams with bye")
	}
	eventually(t, "owner discarded", func() bool { return a.Loaded(e.id) == nil })

	// Interest for a session the receiver does not run triggers a recheck
	// on the edge, which closes its relay when no node owns it.
	if _, err := a.Get(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	src, _ = b.Source(ctx, e.id)
	sub = src.Subscribe(AudienceParticipant)
	next(t, sub)
	a.Unload(e.id)
	waitClosed(t, sub)
	if sub.Reason() != CloseRestart {
		t.Fatal("unload must not say bye in cluster mode")
	}

	// Drain refuses new sessions and relays.
	if _, err := a.Get(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	a.Drain()
	a.Drain()
	if _, err := a.Get(ctx, e.id); !errors.Is(err, ErrBusy) || !a.Draining() {
		t.Fatalf("draining get: %v", err)
	}
	if _, err := a.relay(e.id, &OwnedElsewhere{NodeID: "b"}); !errors.Is(err, ErrBusy) {
		t.Fatal("relay while draining")
	}
	if _, err := b.Get(ctx, e.id); err != nil {
		t.Fatalf("takeover after drain: %v", err)
	}
	// Relaying from oneself is refused.
	if _, err := b.relay(e.id, &OwnedElsewhere{NodeID: "b"}); !errors.Is(err, ErrBusy) {
		t.Fatal("self relay")
	}
}

func TestClusterBadMessages(t *testing.T) {
	e := newClusterEnv(t)
	a, b := e.node("a"), e.node("b")
	ctx := context.Background()
	if _, err := a.Get(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	src, _ := b.Source(ctx, e.id)
	sub := src.Subscribe(AudienceParticipant)
	next(t, sub)
	evil := e.hub.Bus()
	defer evil.Close()
	forged := bus.NewCodec(bus.DeriveKey([]byte("not the cluster secret at all!!!")), "a")
	_ = evil.Publish(ctx, SubjectFrames(e.id), forged.Seal(SubjectFrames(e.id), bus.KindFrame, append([]byte{0}, `{"type":"state","title":"pwned"}`...)))
	_ = evil.Publish(ctx, SubjectFrames(e.id), []byte("garbage"))
	_ = evil.Publish(ctx, SubjectNode("a"), []byte("garbage"))
	eventually(t, "bad messages counted", func() bool { return b.ClusterStats().BadMessages >= 2 && a.ClusterStats().BadMessages >= 1 })
	select {
	case f := <-sub.C:
		if strings.Contains(string(f), "pwned") {
			t.Fatal("forged frame delivered")
		}
	case <-time.After(50 * time.Millisecond):
	}
	// Correctly signed but malformed payloads are counted, not crashing.
	good, peer := bus.NewCodec(clusterKey, "a"), bus.NewCodec(clusterKey, "c")
	_ = evil.Publish(ctx, SubjectFrames(e.id), good.Seal(SubjectFrames(e.id), bus.KindFrame, []byte{9}))
	_ = evil.Publish(ctx, SubjectNode("a"), peer.Seal(SubjectNode("a"), bus.KindInterest, []byte("{")))
	_ = evil.Publish(ctx, SubjectNode("a"), peer.Seal(SubjectNode("a"), bus.KindInterest, []byte(`{"p":"x","c":[-1,0,0]}`)))
	_ = evil.Publish(ctx, SubjectNode("a"), peer.Seal(SubjectNode("a"), bus.Kind(99), nil))
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !(b.ClusterStats().BusReceiveErrors >= 1 && a.ClusterStats().BusReceiveErrors >= 3) {
		time.Sleep(5 * time.Millisecond)
	}
	if !(b.ClusterStats().BusReceiveErrors >= 1 && a.ClusterStats().BusReceiveErrors >= 3) {
		t.Fatalf("receive errors: a %+v b %+v", a.ClusterStats(), b.ClusterStats())
	}
	// A stale (replayed) message is dropped.
	old := bus.NewCodec(clusterKey, "a")
	old.SetClock(func() time.Time { return time.Now().Add(-2 * time.Minute) })
	before := b.ClusterStats().BusReceiveErrors
	_ = evil.Publish(ctx, SubjectFrames(e.id), old.Seal(SubjectFrames(e.id), bus.KindGone, []byte{goneEnded}))
	eventually(t, "stale dropped", func() bool { return b.ClusterStats().BusReceiveErrors > before })
	if src.(*Relay).isClosed() {
		t.Fatal("stale gone message was honoured")
	}
	// A frame from a node that is not the owner makes the edge re-check.
	other := bus.NewCodec(clusterKey, "c")
	_ = evil.Publish(ctx, SubjectFrames(e.id), other.Seal(SubjectFrames(e.id), bus.KindAlive, nil))
	time.Sleep(20 * time.Millisecond)
	if src.(*Relay).Owner() != "a" {
		t.Fatal("owner changed without a lease change")
	}
}

func TestClusterBusDown(t *testing.T) {
	e := newClusterEnv(t)
	a := e.node("a")
	e.hub.SetDown(errors.New("partition"))
	if a.BusErr() == nil {
		t.Fatal("bus error not reported")
	}
	sess, _ := a.Get(context.Background(), e.id)
	sess.setRemote("z", interestMsg{P: e.id, C: [3]int{1, 0, 0}}, time.Now().Add(time.Hour))
	sess.Control(Control{Action: "start"})
	eventually(t, "publish errors", func() bool { return a.ClusterStats().BusPublishErrors > 0 })
	e.hub.SetDown(nil)
	// Remote interest expires and the frames stop.
	sess.setRemote("z", interestMsg{P: e.id, C: [3]int{1, 0, 0}}, time.Now().Add(-time.Second))
	eventually(t, "interest expired", func() bool {
		sess.mu.Lock()
		defer sess.mu.Unlock()
		return len(sess.remote) == 0 && sess.remoteOn == 0
	})
	sess.setRemote("z", interestMsg{P: e.id, C: [3]int{2, 0, 0}}, time.Now().Add(time.Hour))
	sess.setRemote("z", interestMsg{P: e.id}, time.Now().Add(time.Hour))
	if sess.Presentation().ID != e.id || len(sess.remote) != 0 {
		t.Fatal("zero interest kept")
	}
	if (&Manager{}).BusErr() != nil || (&Manager{}).ClusterStats().NodeID != "" {
		t.Fatal("single node cluster accessors")
	}
}

func TestClusterConcurrentFirstGet(t *testing.T) {
	e := newClusterEnv(t)
	nodes := []*Manager{e.node("a"), e.node("b"), e.node("c")}
	ctx := context.Background()
	errs := make(chan error, len(nodes))
	for _, m := range nodes {
		go func(m *Manager) {
			_, err := m.Get(ctx, e.id)
			errs <- err
		}(m)
	}
	owners := 0
	for range nodes {
		err := <-errs
		var oe *OwnedElsewhere
		switch {
		case err == nil:
			owners++
		case errors.As(err, &oe):
		default:
			t.Fatal(err)
		}
	}
	if owners != 1 {
		t.Fatalf("%d owners", owners)
	}
}

// A break shown over the deck on the owner reaches the edge's phones and
// big screens, and a new owner after a takeover still shows it.
func TestClusterSpecialRelayAndTakeover(t *testing.T) {
	e := newClusterEnv(t)
	a, b := e.node("a"), e.node("b")
	ctx := context.Background()
	sess, err := a.Get(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	src, err := b.Source(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	part := src.Subscribe(AudienceParticipant)
	screen := src.Subscribe(AudienceScreen)
	if err := sess.Control(Control{Action: "start"}); err != nil {
		t.Fatal(err)
	}
	if err := sess.Control(Control{Action: "special_show", Status: "pause", Index: 5}); err != nil {
		t.Fatal(err)
	}
	until := sess.State().Interstitial.Until
	special := func(f map[string]any) bool {
		sp, ok := f["special"].(map[string]any)
		return ok && sp["kind"] == "pause" && sp["until"] == float64(until) && sp["overlay"] == true
	}
	eventually(t, "relayed break on phones", func() bool { f, ok := next(t, part); return ok && special(f) })
	eventually(t, "relayed break on the screen", func() bool { f, ok := next(t, screen); return ok && special(f) })
	a.Close()
	waitClosed(t, part)
	s2, err := b.Get(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	if in := s2.State().Interstitial; in == nil || in.Kind != "pause" || in.Until != until {
		t.Fatalf("new owner lost the break: %+v", in)
	}
}

// TestClusterLinkHandOver follows a link between presentations owned by
// different nodes: the target is entered on its owner, the origin hands
// over on its owner, and phones streaming the origin through a relay on
// the other node get the hand-over.
func TestClusterLinkHandOver(t *testing.T) {
	e := newClusterEnv(t)
	target := &model.Presentation{ID: model.NewID(), Title: "Deep dive",
		Slides: []model.Slide{{ID: "t1", Type: model.Content, Title: "Start"}, {ID: "t2", Type: model.Content, Title: "Detail"}}}
	model.Normalize(target)
	ctx := context.Background()
	if err := e.st.CreatePresentation(ctx, target, 6); err != nil {
		t.Fatal(err)
	}
	a, b := e.node("a"), e.node("b")
	origin, err := a.Get(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	dest, err := b.Get(ctx, target.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := origin.Control(Control{Action: "start"}); err != nil {
		t.Fatal(err)
	}
	src, err := b.Source(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := src.(*Relay); !ok {
		t.Fatalf("origin on node b: %T", src)
	}
	phone := src.Subscribe(AudienceParticipant)
	eventually(t, "relayed active frame", func() bool {
		f, ok := next(t, phone)
		return ok && f["active"] == true
	})
	if _, err := dest.EnterLinked("t2", []LinkFrame{{ID: e.id, Title: "Deck", Via: ViaLink}}); err != nil {
		t.Fatal(err)
	}
	if err := origin.LeaveTo(LinkTarget{ID: target.ID, Title: target.Title, Code: target.Code}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "relayed hand-over", func() bool {
		f, ok := next(t, phone)
		fw, _ := f["follow"].(map[string]any)
		return ok && fw != nil && fw["code"] == target.Code && fw["title"] == "Deep dive"
	})
	// The way back is in the database at once, for a node that takes the
	// target over.
	raw, err := e.st.LoadLiveState(ctx, target.ID)
	if err != nil {
		t.Fatal(err)
	}
	var st State
	if err := json.Unmarshal(raw, &st); err != nil || len(st.LinkStack) != 1 || st.LinkStack[0].ID != e.id || !st.Active || st.SlideIndex != 1 {
		t.Fatalf("saved target state: %s %v", raw, err)
	}
	src.Unsubscribe(phone)
}
