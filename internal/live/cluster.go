package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rom/plenum/internal/cluster/bus"
	"github.com/rom/plenum/internal/store"
)

// Cluster mode (scale-out). Every running presentation has exactly one
// owner node, the holder of its lease in the database. The owner runs the
// Session as on a single node and, for every audience that other nodes
// relay, publishes the serialised frames on the bus. Edge nodes hold the
// SSE/WebSocket connections of their clients in a Relay that forwards the
// owner's frames; everything else is proxied to the owner by the server.
//
// Subjects: plenum.f.<presentation> (owner → edges: frames, alive, gone)
// and plenum.n.<node> (to one node: interest, recheck, discard).

// LeaseStore persists leases (*store.Store).
type LeaseStore interface {
	AcquireLease(ctx context.Context, presID, node, addr string, ttl time.Duration) (store.Lease, bool, error)
	RenewLeases(ctx context.Context, node, addr string, ttl time.Duration) ([]string, error)
	ReleaseLease(ctx context.Context, presID, node string) error
	GetLease(ctx context.Context, presID string) (store.Lease, error)
}

// ClusterConfig enables cluster mode.
type ClusterConfig struct {
	NodeID   string
	Addr     string // advertise URL
	LeaseTTL time.Duration
	Leases   LeaseStore
	Bus      bus.Bus
	// Key signs bus envelopes (bus.DeriveKey of the auth secret).
	Key []byte
}

// OwnedElsewhere is returned by Get when another live node runs the
// session. Handlers that cannot relay answer 503 + Retry-After.
type OwnedElsewhere struct {
	NodeID string
	Addr   string
}

func (e *OwnedElsewhere) Error() string {
	return fmt.Sprintf("the session runs on node %s", e.NodeID)
}

// Gone reasons (payload of bus.KindGone).
const (
	goneMoved byte = 1 // reconnect: the session continues elsewhere
	goneEnded byte = 2 // the presentation was deleted: say "bye"
)

// SubjectFrames is the subject of a presentation's frames.
func SubjectFrames(presID string) string { return "plenum.f." + presID }

// SubjectNode is the subject of messages to one node.
func SubjectNode(node string) string { return "plenum.n." + node }

type outMsg struct {
	subject string
	data    []byte
}

type cluster struct {
	m        *Manager
	cfg      ClusterConfig
	codec    *bus.Codec
	interval time.Duration // renew/heartbeat period: LeaseTTL/3
	margin   time.Duration // safety margin of the local lease deadline

	draining atomic.Bool
	unsub    func()

	outMu     sync.Mutex
	out       chan outMsg
	outClosed bool
	outDone   chan struct{}

	stop chan struct{}
	done chan struct{}

	relayedSubs  atomic.Int64
	pubErrors    atomic.Int64
	recvErrors   atomic.Int64
	badMessages  atomic.Int64
	renewErrors  atomic.Int64
	leasesLost   atomic.Int64
	framesRelay  atomic.Int64
	framesPublic atomic.Int64
}

func newCluster(m *Manager, cfg ClusterConfig) *cluster {
	c := &cluster{
		m: m, cfg: cfg, codec: bus.NewCodec(cfg.Key, cfg.NodeID),
		interval: cfg.LeaseTTL / 3, margin: cfg.LeaseTTL / 5,
		out: make(chan outMsg, 8192), outDone: make(chan struct{}),
		stop: make(chan struct{}), done: make(chan struct{}),
	}
	unsub, err := cfg.Bus.Subscribe(SubjectNode(cfg.NodeID), c.onNode)
	if err != nil {
		m.log.Error("cluster: subscribing to the node subject failed", "err", err)
		unsub = func() {}
	}
	c.unsub = unsub
	go c.publisher()
	go c.loop()
	return c
}

// publisher sends queued messages in order so no caller blocks on the bus.
func (c *cluster) publisher() {
	defer close(c.outDone)
	for msg := range c.out {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if err := c.cfg.Bus.Publish(ctx, msg.subject, msg.data); err != nil {
			c.pubErrors.Add(1)
			c.m.log.Debug("cluster: publish failed", "subject", msg.subject, "err", err)
		}
		cancel()
	}
}

func (c *cluster) publish(subject string, kind bus.Kind, payload []byte) {
	data := c.codec.Seal(subject, kind, payload)
	c.outMu.Lock()
	defer c.outMu.Unlock()
	if c.outClosed {
		return
	}
	select {
	case c.out <- outMsg{subject: subject, data: data}:
	default:
		c.pubErrors.Add(1) // the bus is not keeping up: drop
	}
}

func (c *cluster) publishFrame(presID string, a Audience, frame []byte) {
	p := make([]byte, 0, len(frame)+1)
	p = append(p, byte(a))
	c.publish(SubjectFrames(presID), bus.KindFrame, append(p, frame...))
	c.framesPublic.Add(1)
}

// open verifies a bus message and counts the ones dropped.
func (c *cluster) open(subject string, msg []byte) (bus.Envelope, bool) {
	e, err := c.codec.Open(subject, msg)
	switch {
	case err == nil:
		return e, true
	case errors.Is(err, bus.ErrSelf):
	case errors.Is(err, bus.ErrStale):
		c.recvErrors.Add(1)
	default:
		c.badMessages.Add(1)
		c.m.log.Warn("cluster: dropped a bus message that failed verification", "subject", subject, "err", err)
	}
	return bus.Envelope{}, false
}

type interestMsg struct {
	P string `json:"p"` // presentation
	C [3]int `json:"c"` // local subscribers per audience
	F bool   `json:"f"` // fresh: send full frames now
	I uint64 `json:"i"` // relay instance
}

// onNode handles messages addressed to this node.
func (c *cluster) onNode(msg []byte) {
	e, ok := c.open(SubjectNode(c.cfg.NodeID), msg)
	if !ok {
		return
	}
	switch e.Kind {
	case bus.KindInterest:
		var in interestMsg
		if json.Unmarshal(e.Payload, &in) != nil || in.P == "" {
			c.recvErrors.Add(1)
			return
		}
		for _, n := range in.C {
			if n < 0 || n > 10_000_000 {
				c.recvErrors.Add(1)
				return
			}
		}
		s := c.m.Loaded(in.P)
		if s == nil || !s.leaseValid() {
			// Not (or no longer) ours: tell the edge to look again.
			c.publish(SubjectNode(e.Node), bus.KindRecheck, []byte(in.P))
			return
		}
		s.setRemote(e.Node, in, time.Now().Add(c.cfg.LeaseTTL))
	case bus.KindRecheck:
		c.m.mu.Lock()
		r := c.m.relays[string(e.Payload)]
		c.m.mu.Unlock()
		if r != nil {
			go r.recheck()
		}
	case bus.KindDiscard:
		c.m.discard(string(e.Payload), false)
	default:
		c.recvErrors.Add(1)
	}
}

// acquire takes the lease of a session being loaded.
func (c *cluster) acquire(ctx context.Context, s *Session) error {
	before := time.Now()
	l, ok, err := c.cfg.Leases.AcquireLease(ctx, s.pres.ID, c.cfg.NodeID, c.cfg.Addr, c.cfg.LeaseTTL)
	if err != nil {
		return err
	}
	if !ok {
		return &OwnedElsewhere{NodeID: l.NodeID, Addr: l.Addr}
	}
	s.leaseUntil.Store(before.Add(c.cfg.LeaseTTL - c.margin).UnixNano())
	s.acquiredAt = time.Now()
	return nil
}

func (c *cluster) releaseLease(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.cfg.Leases.ReleaseLease(ctx, id, c.cfg.NodeID); err != nil {
		c.m.log.Warn("cluster: releasing a lease failed (it expires on its own)", "presentation", id, "err", err)
	}
}

// release gives up a session that was removed from the manager.
func (c *cluster) release(s *Session, reason byte) {
	s.leaseUntil.Store(0)
	// Tell the edges before giving up the lease: an edge that re-reads the
	// lease in between would otherwise see no owner and close its streams
	// as "moved" (reconnect) instead of with the real reason.
	c.publish(SubjectFrames(s.pres.ID), bus.KindGone, []byte{reason})
	c.releaseLease(s.pres.ID)
}

// endRelay closes this node's relay of a deleted presentation with "bye".
func (c *cluster) endRelay(id string) {
	c.m.mu.Lock()
	r := c.m.relays[id]
	c.m.mu.Unlock()
	if r != nil {
		r.shut(CloseEnded)
	}
}

// tookOver closes a relay of a presentation this node now owns (its
// subscribers reconnect to the local session).
func (c *cluster) tookOver(id string) {
	c.m.mu.Lock()
	r := c.m.relays[id]
	c.m.mu.Unlock()
	if r != nil {
		r.shut(CloseRestart)
	}
}

// forwardDiscard asks the owner of a presentation to drop its session.
func (c *cluster) forwardDiscard(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	l, err := c.cfg.Leases.GetLease(ctx, id)
	if err != nil || !l.Live(time.Now()) || l.NodeID == c.cfg.NodeID {
		return
	}
	c.publish(SubjectNode(l.NodeID), bus.KindDiscard, []byte(id))
}

func (c *cluster) loop() {
	defer close(c.done)
	t := time.NewTimer(c.interval)
	defer t.Stop()
	for {
		select {
		case <-c.stop:
			return
		case <-t.C:
			next := c.interval
			if !c.draining.Load() && !c.renew() {
				// Retry soon instead of a full interval later: with the
				// local deadline at lease_ttl - lease_ttl/5, two missed
				// renewals in a row would drop every session (seen under
				// load when the database pool was saturated).
				next = c.retryInterval()
			}
			c.heartbeat()
			t.Reset(next)
		}
	}
}

// retryInterval is the delay before retrying a failed renewal.
func (c *cluster) retryInterval() time.Duration { return max(c.interval/5, time.Millisecond) }

// renew extends all leases in one statement and drops the sessions whose
// lease was lost, without persisting them (another node may own them). It
// reports whether the database answered.
func (c *cluster) renew() bool {
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), c.interval)
	held, err := c.cfg.Leases.RenewLeases(ctx, c.cfg.NodeID, c.cfg.Addr, c.cfg.LeaseTTL)
	cancel()
	if err != nil {
		c.renewErrors.Add(1)
		c.m.log.Warn("cluster: renewing leases failed", "err", err)
		return false
	}
	mine := make(map[string]bool, len(held))
	for _, id := range held {
		mine[id] = true
	}
	until := start.Add(c.cfg.LeaseTTL - c.margin).UnixNano()
	for _, s := range c.m.snapshot() {
		switch {
		case mine[s.pres.ID]:
			if s.leaseUntil.Load() != 0 {
				s.leaseUntil.Store(max(until, s.leaseUntil.Load()))
			}
		case s.acquiredAt.Before(start):
			c.lose(s)
		}
	}
	return true
}

// lose drops a session whose lease is gone.
func (c *cluster) lose(s *Session) {
	c.m.mu.Lock()
	if c.m.sessions[s.pres.ID] == s {
		delete(c.m.sessions, s.pres.ID)
	}
	c.m.mu.Unlock()
	s.leaseUntil.Store(0)
	s.mu.Lock()
	s.discarded = true
	s.mu.Unlock()
	c.leasesLost.Add(1)
	s.closeSubscribers(CloseRestart)
	c.m.log.Warn("cluster: lost the lease of a session; dropped it without saving", "presentation", s.pres.ID)
	c.publish(SubjectFrames(s.pres.ID), bus.KindGone, []byte{goneMoved})
}

// heartbeat expires remote interest, tells edges that relayed sessions are
// alive and runs the relays' own heartbeat and watchdog.
func (c *cluster) heartbeat() {
	now := time.Now()
	for _, s := range c.m.snapshot() {
		if s.expireRemote(now) {
			c.publish(SubjectFrames(s.pres.ID), bus.KindAlive, nil)
		}
	}
	for _, r := range c.m.relaySnapshot() {
		r.maintain(now)
	}
}

func (c *cluster) closeOut(wait time.Duration) {
	c.outMu.Lock()
	if !c.outClosed {
		c.outClosed = true
		close(c.out)
	}
	c.outMu.Unlock()
	select {
	case <-c.outDone:
	case <-time.After(wait):
	}
}

// close stops the cluster machinery (after the main loop stopped).
func (c *cluster) close(graceful bool) {
	select {
	case <-c.stop:
	default:
		close(c.stop)
	}
	<-c.done
	c.unsub()
	for _, r := range c.m.relaySnapshot() {
		r.shut(CloseRestart)
	}
	wait := 2 * time.Second
	if !graceful {
		wait = 0
	}
	c.closeOut(wait)
}

// Drain prepares a graceful shutdown in cluster mode: no new sessions are
// loaded, every session is saved (state and queued answers), its lease is
// released and its streams close without "bye" so clients reconnect to
// another node at once. Relayed streams close the same way.
func (m *Manager) Drain() {
	c := m.cl
	if c == nil || c.draining.Swap(true) {
		return
	}
	m.mu.Lock()
	sessions := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		sessions = append(sessions, s)
	}
	m.sessions = map[string]*Session{}
	m.mu.Unlock()
	for _, s := range sessions {
		s.persistState(true)
	}
	m.w.Flush()
	for _, s := range sessions {
		s.closeSubscribers(CloseRestart)
		c.release(s, goneMoved)
	}
	for _, r := range m.relaySnapshot() {
		r.shut(CloseRestart)
	}
	m.log.Info("cluster: drained", "node", c.cfg.NodeID, "sessions", len(sessions))
}

// Clustered reports whether cluster mode is on.
func (m *Manager) Clustered() bool { return m.cl != nil }

// Draining reports whether Drain was called.
func (m *Manager) Draining() bool { return m.cl != nil && m.cl.draining.Load() }

// BusErr reports the bus connection (nil when healthy or single node).
func (m *Manager) BusErr() error {
	if m.cl == nil {
		return nil
	}
	return m.cl.cfg.Bus.Healthy()
}

// Source returns the frame source of a presentation: the local session,
// or in cluster mode a relay of the owner's frames.
func (m *Manager) Source(ctx context.Context, id string) (FrameSource, error) {
	s, err := m.Get(ctx, id)
	if err == nil {
		return s, nil
	}
	var oe *OwnedElsewhere
	if m.cl != nil && errors.As(err, &oe) {
		return m.relay(id, oe)
	}
	return nil, err
}

// ClusterStats are cluster metrics.
type ClusterStats struct {
	NodeID             string `json:"node_id"`
	Leases             int    `json:"leases"`
	Relays             int    `json:"relays"`
	RelayedSubscribers int64  `json:"relayed_subscribers"`
	FramesPublished    int64  `json:"frames_published_total"`
	FramesRelayed      int64  `json:"frames_relayed_total"`
	BusPublishErrors   int64  `json:"bus_publish_errors_total"`
	BusReceiveErrors   int64  `json:"bus_receive_errors_total"`
	BadMessages        int64  `json:"bus_bad_messages_total"`
	RenewErrors        int64  `json:"lease_renew_errors_total"`
	LeasesLost         int64  `json:"leases_lost_total"`
	Draining           bool   `json:"draining"`
}

// ClusterStats returns cluster metrics (zero on a single node).
func (m *Manager) ClusterStats() ClusterStats {
	c := m.cl
	if c == nil {
		return ClusterStats{}
	}
	m.mu.Lock()
	st := ClusterStats{NodeID: c.cfg.NodeID, Leases: len(m.sessions), Relays: len(m.relays)}
	m.mu.Unlock()
	st.RelayedSubscribers = c.relayedSubs.Load()
	st.FramesPublished, st.FramesRelayed = c.framesPublic.Load(), c.framesRelay.Load()
	st.BusPublishErrors, st.BusReceiveErrors = c.pubErrors.Load(), c.recvErrors.Load()
	st.BadMessages, st.RenewErrors, st.LeasesLost = c.badMessages.Load(), c.renewErrors.Load(), c.leasesLost.Load()
	st.Draining = c.draining.Load()
	return st
}

// leaseValid reports whether the local lease deadline has not passed.
func (s *Session) leaseValid() bool { return time.Now().UnixNano() < s.leaseUntil.Load() }

// remoteInterest is what one edge node relays.
type remoteInterest struct {
	counts   [3]int
	instance uint64
	expires  time.Time
}

// setRemote records an edge's interest. New edges, changed counts and
// fresh relays bump the version so frames go out on the next tick.
func (s *Session) setRemote(node string, in interestMsg, expires time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ri := s.remote[node]
	zero := in.C == [3]int{}
	changed := in.F || ri == nil || ri.counts != in.C || ri.instance != in.I
	switch {
	case zero:
		if ri != nil {
			delete(s.remote, node)
		}
	case ri == nil:
		if s.remote == nil {
			s.remote = map[string]*remoteInterest{}
		}
		s.remote[node] = &remoteInterest{counts: in.C, instance: in.I, expires: expires}
	default:
		ri.counts, ri.instance, ri.expires = in.C, in.I, expires
	}
	if changed {
		s.recountRemote()
		s.version++
		s.lastActivity = s.m.now()
	}
}

// recountRemote sums remote participants. Caller holds s.mu.
func (s *Session) recountRemote() {
	n := 0
	for _, ri := range s.remote {
		n += ri.counts[AudienceParticipant]
	}
	s.remoteOn = n
}

// remoteAudiences reports which audiences other nodes relay. Caller holds
// s.mu.
func (s *Session) remoteAudiences() (out [3]bool, some bool) {
	for _, ri := range s.remote {
		for a, n := range ri.counts {
			if n > 0 {
				out[a], some = true, true
			}
		}
	}
	return out, some
}

// expireRemote drops interest not refreshed in time (three missed
// heartbeats) and reports whether any remains.
func (s *Session) expireRemote(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for node, ri := range s.remote {
		if now.After(ri.expires) {
			delete(s.remote, node)
			changed = true
		}
	}
	if changed {
		s.recountRemote()
		s.version++
	}
	return len(s.remote) > 0
}
