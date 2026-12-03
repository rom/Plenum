package collab

import (
	"encoding/json"
	"errors"
	"hash/fnv"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// The hub keeps, per presentation, who has it open in the editor (presence)
// and who is editing which slide (soft locks). It is in memory only: after
// a restart clients reconnect and announce themselves again.
//
// Every open stream is one member, so a person with two tabs appears
// twice. Members say where they are with heartbeats; a member that has not
// sent one for MemberTTL is dropped (its stream is closed so the client
// reconnects). A soft lock ("X is editing this slide") is a lease renewed by
// heartbeats; it expires after LeaseTTL and never blocks anybody's save.

// Errors.
var (
	// ErrUnknownMember: the heartbeat names no live member of this user.
	ErrUnknownMember = errors.New("not connected to this presentation")
	// ErrRoomFull: too many people have the presentation open.
	ErrRoomFull = errors.New("too many editors")
)

// Modes of a member.
const (
	ModeEdit = "edit"
	ModeView = "view"
)

// Options tune the hub. Zero values take the defaults.
type Options struct {
	MemberTTL  time.Duration // default 90 s
	LeaseTTL   time.Duration // default 20 s
	SweepEvery time.Duration // default 5 s
	MaxMembers int           // per presentation, default 50
	Now        func() time.Time
}

// Member is one open editor or viewer.
type Member struct {
	ID       string `json:"id"` // connection id
	UserID   string `json:"user_id"`
	Name     string `json:"name"`
	Initials string `json:"initials"`
	Color    int    `json:"color"` // palette index, see Colors
	Mode     string `json:"mode"`
	Slide    string `json:"slide,omitempty"`
	Since    int64  `json:"since"`
	seen     time.Time
}

// Lease is a soft lock on a slide.
type Lease struct {
	SlideID string `json:"slide_id"`
	ConnID  string `json:"conn_id"`
	UserID  string `json:"user_id"`
	Name    string `json:"name"`
	Expires int64  `json:"expires"`
	until   time.Time
}

// Update announces a saved change to everybody who has the presentation
// open.
type Update struct {
	Revision int64    `json:"revision"`
	By       string   `json:"by"`
	ByName   string   `json:"by_name"`
	Slides   []string `json:"slides"`
	Deleted  []string `json:"deleted"`
	Settings bool     `json:"settings"`
	Order    bool     `json:"order"`
	At       int64    `json:"at"`
	// FollowUp is the id of a slide inserted from the presenter console
	// ("Ask follow-up"); editors use it to announce the insertion and, for
	// the user who made it, to offer it as an undo step.
	FollowUp string `json:"followup,omitempty"`
}

// Frame is what subscribers receive: a complete snapshot, so a skipped
// frame loses nothing.
type Frame struct {
	Type     string   `json:"type"` // "presence"
	Revision int64    `json:"revision"`
	Members  []Member `json:"members"`
	Leases   []Lease  `json:"leases"`
	Last     *Update  `json:"last,omitempty"`
}

// Colors is the number of avatar colours clients must provide.
const Colors = 8

// Sub is an open stream.
type Sub struct {
	C      chan []byte
	ID     string
	pres   string
	closed bool
}

type room struct {
	members map[string]*Member
	subs    map[string]*Sub
	leases  map[string]*Lease // by slide id
	rev     int64
	last    *Update
}

// Hub is safe for concurrent use.
type Hub struct {
	o        Options
	mu       sync.Mutex
	rooms    map[string]*room
	sweeping bool
	stop     chan struct{}
	saveMu   [64]sync.Mutex
}

// NewHub returns a hub.
func NewHub(o Options) *Hub {
	if o.MemberTTL <= 0 {
		o.MemberTTL = 90 * time.Second
	}
	if o.LeaseTTL <= 0 {
		o.LeaseTTL = 20 * time.Second
	}
	if o.SweepEvery <= 0 {
		o.SweepEvery = 5 * time.Second
	}
	if o.MaxMembers <= 0 {
		o.MaxMembers = 50
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Hub{o: o, rooms: map[string]*room{}, stop: make(chan struct{})}
}

// LockSave serialises saves of one presentation within this process (the
// database revision check still protects against other processes). It
// returns the unlock function.
func (h *Hub) LockSave(presID string) func() {
	f := fnv.New32a()
	_, _ = f.Write([]byte(presID))
	m := &h.saveMu[f.Sum32()%uint32(len(h.saveMu))]
	m.Lock()
	return m.Unlock
}

// Join adds a member for a new stream and returns its subscription. The
// first frame is queued immediately. rev is the presentation's current
// revision.
func (h *Hub) Join(presID string, m Member, rev int64) (*Sub, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.rooms[presID]
	if r == nil {
		r = &room{members: map[string]*Member{}, subs: map[string]*Sub{}, leases: map[string]*Lease{}}
		h.rooms[presID] = r
	}
	if len(r.members) >= h.o.MaxMembers {
		if len(r.members) == 0 {
			delete(h.rooms, presID)
		}
		return nil, ErrRoomFull
	}
	if rev > r.rev {
		r.rev = rev
	}
	now := h.o.Now()
	mm := m
	mm.seen, mm.Since = now, now.UnixMilli()
	if mm.Initials == "" {
		mm.Initials = Initials(mm.Name)
	}
	mm.Color = ColorIndex(mm.UserID)
	if mm.Mode != ModeEdit {
		mm.Mode = ModeView
	}
	sub := &Sub{C: make(chan []byte, 1), ID: mm.ID, pres: presID}
	r.members[mm.ID] = &mm
	r.subs[mm.ID] = sub
	h.broadcast(r)
	h.startSweeper()
	return sub, nil
}

// Leave removes the member of a closed stream and its leases.
func (h *Hub) Leave(sub *Sub) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.rooms[sub.pres]
	if r == nil || r.subs[sub.ID] != sub {
		return
	}
	h.remove(sub.pres, r, sub.ID)
	h.broadcast(r)
}

func (h *Hub) remove(presID string, r *room, id string) {
	if s := r.subs[id]; s != nil && !s.closed {
		s.closed = true
		close(s.C)
	}
	delete(r.subs, id)
	delete(r.members, id)
	for slide, l := range r.leases {
		if l.ConnID == id {
			delete(r.leases, slide)
		}
	}
	if len(r.members) == 0 {
		delete(h.rooms, presID)
	}
}

// Beat is a heartbeat: where a member is and whether it is editing.
type Beat struct {
	ConnID  string
	UserID  string
	Slide   string
	Editing bool // ask for (or renew) the lease on Slide
}

// Heartbeat records a member's position and, when editing, renews or
// takes the soft lock on its slide. It returns the lease holding the
// slide afterwards (nil when none), which is somebody else's when the
// slide was already taken. Only members in edit mode can take leases.
func (h *Hub) Heartbeat(presID string, b Beat) (*Lease, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.rooms[presID]
	if r == nil {
		return nil, ErrUnknownMember
	}
	m := r.members[b.ConnID]
	if m == nil || m.UserID != b.UserID {
		return nil, ErrUnknownMember
	}
	now := h.o.Now()
	m.seen = now
	changed := m.Slide != b.Slide
	m.Slide = b.Slide
	// A member holds at most one lease: drop the ones on other slides, or
	// all of them when it stopped editing.
	for slide, l := range r.leases {
		if l.ConnID == m.ID && (!b.Editing || slide != b.Slide) {
			delete(r.leases, slide)
			changed = true
		}
	}
	var held *Lease
	if b.Editing && b.Slide != "" && m.Mode == ModeEdit {
		l := r.leases[b.Slide]
		switch {
		case l == nil || !now.Before(l.until) || l.ConnID == m.ID:
			if l == nil || l.ConnID != m.ID {
				changed = true
			}
			l = &Lease{SlideID: b.Slide, ConnID: m.ID, UserID: m.UserID, Name: m.Name}
			l.until = now.Add(h.o.LeaseTTL)
			l.Expires = l.until.UnixMilli()
			r.leases[b.Slide] = l
		}
		cp := *l
		held = &cp
	} else if l := r.leases[b.Slide]; l != nil && now.Before(l.until) {
		cp := *l
		held = &cp
	}
	if changed {
		h.broadcast(r)
	}
	return held, nil
}

// Publish announces a saved revision.
func (h *Hub) Publish(presID string, u Update) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.rooms[presID]
	if r == nil {
		return
	}
	if u.At == 0 {
		u.At = h.o.Now().UnixMilli()
	}
	if u.Revision > r.rev {
		r.rev = u.Revision
	}
	cp := u
	r.last = &cp
	h.broadcast(r)
}

// Sweep drops members without a recent heartbeat and expired leases.
func (h *Hub) Sweep() {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.o.Now()
	for id, r := range h.rooms {
		changed := false
		for mid, m := range r.members {
			if now.Sub(m.seen) >= h.o.MemberTTL {
				h.remove(id, r, mid)
				changed = true
			}
		}
		for slide, l := range r.leases {
			if !now.Before(l.until) {
				delete(r.leases, slide)
				changed = true
			}
		}
		if changed && h.rooms[id] != nil {
			h.broadcast(r)
		}
	}
}

// startSweeper runs Sweep periodically while any presentation is open.
// Called with h.mu held.
func (h *Hub) startSweeper() {
	if h.sweeping {
		return
	}
	h.sweeping = true
	go func() {
		t := time.NewTicker(h.o.SweepEvery)
		defer t.Stop()
		for {
			select {
			case <-h.stop:
				return
			case <-t.C:
			}
			h.Sweep()
			h.mu.Lock()
			if len(h.rooms) == 0 {
				h.sweeping = false
				h.mu.Unlock()
				return
			}
			h.mu.Unlock()
		}
	}()
}

// Close stops the sweeper and ends every stream.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	select {
	case <-h.stop:
	default:
		close(h.stop)
	}
	for id, r := range h.rooms {
		for mid := range r.members {
			h.remove(id, r, mid)
		}
	}
}

// Snapshot returns the current frame of a presentation (for tests and the
// REST fallback).
func (h *Hub) Snapshot(presID string) Frame {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.rooms[presID]
	if r == nil {
		return Frame{Type: "presence", Members: []Member{}, Leases: []Lease{}}
	}
	return h.frame(r)
}

func (h *Hub) frame(r *room) Frame {
	f := Frame{Type: "presence", Revision: r.rev, Members: make([]Member, 0, len(r.members)), Leases: make([]Lease, 0, len(r.leases)), Last: r.last}
	for _, m := range r.members {
		f.Members = append(f.Members, *m)
	}
	sort.Slice(f.Members, func(i, j int) bool {
		if f.Members[i].Since != f.Members[j].Since {
			return f.Members[i].Since < f.Members[j].Since
		}
		return f.Members[i].ID < f.Members[j].ID
	})
	now := h.o.Now()
	for _, l := range r.leases {
		if now.Before(l.until) {
			f.Leases = append(f.Leases, *l)
		}
	}
	sort.Slice(f.Leases, func(i, j int) bool { return f.Leases[i].SlideID < f.Leases[j].SlideID })
	return f
}

// broadcast encodes one frame and offers it to every subscriber; a
// subscriber that has not read the previous frame gets it replaced.
// Called with h.mu held.
func (h *Hub) broadcast(r *room) {
	b, err := json.Marshal(h.frame(r))
	if err != nil {
		return
	}
	for _, s := range r.subs {
		if s.closed {
			continue
		}
		select {
		case s.C <- b:
		default:
			select {
			case <-s.C:
			default:
			}
			select {
			case s.C <- b:
			default:
			}
		}
	}
}

// Initials derives up to two letters from a display name or e-mail.
func Initials(name string) string {
	name = strings.TrimSpace(name)
	if i := strings.IndexByte(name, '@'); i > 0 {
		name = name[:i]
	}
	words := strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	var b strings.Builder
	for _, w := range words {
		r, _ := utf8.DecodeRuneInString(w)
		b.WriteRune(unicode.ToUpper(r))
		if utf8.RuneCountInString(b.String()) == 2 {
			break
		}
	}
	if b.Len() == 0 {
		return "?"
	}
	return b.String()
}

// ColorIndex maps a user to a stable avatar colour.
func ColorIndex(userID string) int {
	f := fnv.New32a()
	_, _ = f.Write([]byte(userID))
	return int(f.Sum32() % Colors)
}
