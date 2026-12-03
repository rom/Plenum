package live

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rom/plenum/internal/cluster/bus"
	"github.com/rom/plenum/internal/store"
)

// Relay serves the streams of a session that runs on another node: it
// forwards the frames the owner publishes on the bus to local subscribers.
// It caches the last frame per audience (new subscribers get it at once),
// sends its own heartbeats, tells the owner how many local subscribers it
// has per audience (interest), and watches the owner: when nothing arrived
// for a lease TTL it re-reads the lease, follows a new owner, or closes
// its subscribers (without "bye") when no node runs the session any more,
// so clients reconnect and the next request acquires the lease somewhere.
type Relay struct {
	m        *Manager
	id       string
	instance uint64
	checking atomic.Bool

	mu         sync.Mutex
	owner      string
	subs       map[*Subscriber]struct{}
	counts     [3]int
	last       [3][]byte
	lastRecv   time.Time
	emptySince time.Time
	fresh      bool // the owner should send full frames now
	dirty      bool // counts changed since the last interest message
	closed     bool
	unsub      func()
}

// relay returns the relay of a presentation owned by oe, creating it.
func (m *Manager) relay(id string, oe *OwnedElsewhere) (*Relay, error) {
	c := m.cl
	if c.draining.Load() || oe.NodeID == c.cfg.NodeID {
		return nil, ErrBusy
	}
	m.mu.Lock()
	r := m.relays[id]
	m.mu.Unlock()
	if r != nil && r.touch() {
		return r, nil
	}
	nr := &Relay{m: m, id: id, owner: oe.NodeID, subs: map[*Subscriber]struct{}{},
		lastRecv: time.Now(), emptySince: time.Now(), fresh: true, instance: rand.Uint64()} // #nosec G404 -- not a secret
	unsub, err := c.cfg.Bus.Subscribe(SubjectFrames(id), nr.onBus)
	if err != nil {
		return nil, err
	}
	nr.unsub = unsub
	m.mu.Lock()
	if cur := m.relays[id]; cur != nil && cur.touch() {
		m.mu.Unlock()
		unsub()
		return cur, nil
	}
	m.relays[id] = nr
	m.mu.Unlock()
	return nr, nil
}

func (m *Manager) relaySnapshot() []*Relay {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*Relay, 0, len(m.relays))
	for _, r := range m.relays {
		out = append(out, r)
	}
	return out
}

// touch reports whether the relay is still open and, if it has no
// subscribers, restarts its idle clock: a relay just handed to a caller that
// has not subscribed yet must not be shut as idle under it.
func (r *Relay) touch() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return false
	}
	if len(r.subs) == 0 {
		r.emptySince = time.Now()
	}
	return true
}

func (r *Relay) isClosed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.closed
}

// Owner returns the node the relay follows.
func (r *Relay) Owner() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.owner
}

// Subscribe implements FrameSource.
func (r *Relay) Subscribe(a Audience) *Subscriber {
	sub := &Subscriber{C: make(chan []byte, 1), audience: a}
	r.mu.Lock()
	if r.closed {
		sub.close(CloseRestart)
		r.mu.Unlock()
		return sub
	}
	r.subs[sub] = struct{}{}
	r.counts[a]++
	r.emptySince = time.Time{}
	first := r.counts[a] == 1
	r.dirty = true
	if f := r.last[a]; f != nil {
		sub.C <- f
	}
	r.mu.Unlock()
	r.m.subscribers.Add(1)
	r.m.cl.relayedSubs.Add(1)
	if first {
		r.sendInterest()
	}
	return sub
}

// Unsubscribe implements FrameSource.
func (r *Relay) Unsubscribe(sub *Subscriber) {
	r.mu.Lock()
	if _, ok := r.subs[sub]; !ok {
		r.mu.Unlock()
		return
	}
	delete(r.subs, sub)
	r.counts[sub.audience]--
	r.dirty = true
	if len(r.subs) == 0 {
		r.emptySince = time.Now()
	}
	r.mu.Unlock()
	r.m.subscribers.Add(-1)
	r.m.cl.relayedSubs.Add(-1)
}

// sendInterest tells the owner how many local subscribers there are.
func (r *Relay) sendInterest() {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	in := interestMsg{P: r.id, C: r.counts, F: r.fresh, I: r.instance}
	r.fresh, r.dirty = false, false
	owner := r.owner
	r.mu.Unlock()
	b, _ := json.Marshal(in)
	r.m.cl.publish(SubjectNode(owner), bus.KindInterest, b)
}

// flushInterest sends changed counts (called on the broadcast tick, so
// many joins and leaves cost one message per tick).
func (r *Relay) flushInterest() {
	r.mu.Lock()
	dirty := r.dirty && !r.closed
	r.mu.Unlock()
	if dirty {
		r.sendInterest()
	}
}

func (r *Relay) onBus(msg []byte) {
	c := r.m.cl
	e, ok := c.open(SubjectFrames(r.id), msg)
	if !ok {
		return
	}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	if e.Node != r.owner {
		r.mu.Unlock()
		if e.Kind == bus.KindFrame || e.Kind == bus.KindAlive {
			go r.recheck() // somebody else runs the session now
		}
		return
	}
	r.lastRecv = time.Now()
	switch e.Kind {
	case bus.KindFrame:
		if len(e.Payload) < 2 || e.Payload[0] > byte(AudienceScreen) {
			r.mu.Unlock()
			c.recvErrors.Add(1)
			return
		}
		a, frame := Audience(e.Payload[0]), e.Payload[1:]
		r.last[a] = frame
		for sub := range r.subs {
			if sub.audience == a {
				deliverLatest(sub, frame, &r.m.dropped)
			}
		}
		c.framesRelay.Add(1)
	case bus.KindGone:
		reason := CloseRestart
		if len(e.Payload) > 0 && e.Payload[0] == goneEnded {
			reason = CloseEnded
		}
		r.mu.Unlock()
		r.shut(reason)
		return
	}
	r.mu.Unlock()
}

// deliverLatest replaces any unread frame with the new one.
func deliverLatest(sub *Subscriber, frame []byte, dropped *atomic.Int64) {
	if sub.closed {
		return
	}
	select {
	case sub.C <- frame:
	default:
		select {
		case <-sub.C:
			dropped.Add(1)
		default:
		}
		select {
		case sub.C <- frame:
		default:
		}
	}
}

func (r *Relay) heartbeat() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for sub := range r.subs {
		select {
		case sub.C <- heartbeatFrame:
		default:
		}
	}
}

// maintain runs every lease_ttl/3: interest heartbeat, watchdog, cleanup.
func (r *Relay) maintain(now time.Time) {
	c := r.m.cl
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	idle := len(r.subs) == 0 && !r.emptySince.IsZero() && now.Sub(r.emptySince) >= c.interval
	stale := now.Sub(r.lastRecv) > c.cfg.LeaseTTL
	r.mu.Unlock()
	switch {
	case idle:
		r.sendInterest() // zero counts: the owner stops publishing
		r.shut(CloseRestart)
	case stale:
		go r.recheck()
	default:
		r.sendInterest()
	}
}

// recheck re-reads the lease after silence or a hint from another node.
func (r *Relay) recheck() {
	if !r.checking.CompareAndSwap(false, true) {
		return
	}
	defer r.checking.Store(false)
	c := r.m.cl
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	l, err := c.cfg.Leases.GetLease(ctx, r.id)
	cancel()
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		r.m.log.Warn("cluster: relay could not read the lease", "presentation", r.id, "err", err)
		return
	}
	now := time.Now()
	if err != nil || !l.Live(now) || l.NodeID == c.cfg.NodeID {
		// No live owner: let clients reconnect; the next request loads
		// the session on some node.
		r.shut(CloseRestart)
		return
	}
	r.mu.Lock()
	if l.NodeID != r.owner {
		r.owner, r.fresh = l.NodeID, true
	}
	r.lastRecv = now
	r.mu.Unlock()
	r.sendInterest()
}

// shut closes the relay and its subscribers.
func (r *Relay) shut(reason CloseReason) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	n := int64(len(r.subs))
	for sub := range r.subs {
		sub.close(reason)
		delete(r.subs, sub)
	}
	r.mu.Unlock()
	r.m.subscribers.Add(-n)
	r.m.cl.relayedSubs.Add(-n)
	if r.unsub != nil {
		r.unsub()
	}
	r.m.mu.Lock()
	if r.m.relays[r.id] == r {
		delete(r.m.relays, r.id)
	}
	r.m.mu.Unlock()
}
