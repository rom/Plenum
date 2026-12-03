package bus

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"time"
)

// Kind is the type of a bus message.
type Kind byte

// Message kinds.
const (
	KindFrame    Kind = 1 // owner → edges: one serialised frame (payload: audience byte + frame)
	KindAlive    Kind = 2 // owner → edges: the session is alive (no payload)
	KindGone     Kind = 3 // owner → edges: the session left this node (payload: reason byte)
	KindInterest Kind = 4 // edge → owner: local subscriber counts (JSON)
	KindRecheck  Kind = 5 // any → edge: "I do not own this, re-read the lease" (payload: presentation id)
	KindDiscard  Kind = 6 // any → owner: the presentation was deleted (payload: presentation id)
)

// MaxAge is how old (or how far in the future) a message may be.
const MaxAge = 60 * time.Second

// Envelope is a verified message.
type Envelope struct {
	Kind    Kind
	Node    string
	Time    time.Time
	Payload []byte
}

// Errors from Open.
var (
	ErrMalformed = errors.New("bus: malformed message")
	ErrBadMAC    = errors.New("bus: bad signature")
	ErrStale     = errors.New("bus: stale message")
	ErrSelf      = errors.New("bus: own message")
)

const (
	magic   = "PB1"
	macSize = sha256.Size
)

// Codec seals and opens envelopes. The wire format is
//
//	"PB1" | kind (1) | unix ms (8, big endian) | len(node) (1) | node | payload | HMAC-SHA256
//
// and the MAC covers the subject too, so a message cannot be replayed on
// another subject (to another presentation or node).
type Codec struct {
	key  []byte
	node string
	now  func() time.Time
}

// DeriveKey derives the bus key from the auth secret.
func DeriveKey(secret []byte) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte("plenum-cluster-bus-v1"))
	return m.Sum(nil)
}

// NewCodec creates a codec for node with a key from DeriveKey.
func NewCodec(key []byte, node string) *Codec {
	return &Codec{key: key, node: node, now: time.Now}
}

// SetClock replaces the clock (tests).
func (c *Codec) SetClock(now func() time.Time) { c.now = now }

func (c *Codec) mac(subject string, body []byte) []byte {
	m := hmac.New(sha256.New, c.key)
	m.Write([]byte(subject))
	m.Write([]byte{0})
	m.Write(body)
	return m.Sum(nil)
}

// Seal builds a signed message from this node.
func (c *Codec) Seal(subject string, kind Kind, payload []byte) []byte {
	b := make([]byte, 0, len(magic)+1+8+1+len(c.node)+len(payload)+macSize)
	b = append(b, magic...)
	b = append(b, byte(kind))
	b = binary.BigEndian.AppendUint64(b, uint64(c.now().UnixMilli()))
	b = append(b, byte(len(c.node)))
	b = append(b, c.node...)
	b = append(b, payload...)
	return append(b, c.mac(subject, b)...)
}

// Open verifies a message received on subject. Messages from this node
// are reported as ErrSelf.
func (c *Codec) Open(subject string, msg []byte) (Envelope, error) {
	const head = len(magic) + 1 + 8 + 1
	if len(msg) < head+macSize || string(msg[:len(magic)]) != magic {
		return Envelope{}, ErrMalformed
	}
	nl := int(msg[head-1])
	if len(msg) < head+nl+macSize {
		return Envelope{}, ErrMalformed
	}
	body, sum := msg[:len(msg)-macSize], msg[len(msg)-macSize:]
	if !hmac.Equal(sum, c.mac(subject, body)) {
		return Envelope{}, ErrBadMAC
	}
	e := Envelope{
		Kind:    Kind(msg[len(magic)]),
		Time:    time.UnixMilli(int64(binary.BigEndian.Uint64(msg[len(magic)+1:]))), // #nosec G115 -- signed by a peer
		Node:    string(msg[head : head+nl]),
		Payload: body[head+nl:],
	}
	if d := c.now().Sub(e.Time); d > MaxAge || d < -MaxAge {
		return Envelope{}, ErrStale
	}
	if e.Node == c.node {
		return e, ErrSelf
	}
	return e, nil
}
