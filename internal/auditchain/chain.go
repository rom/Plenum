// Package auditchain implements the tamper-evident hash chain of the audit
// log and its signed export format.
//
// Every audit entry carries prev_hash (the hash of the entry before it) and
// hash = SHA-256 over a canonical, length-prefixed encoding of the entry's
// fields and prev_hash. Changing, deleting, inserting or reordering a row
// breaks the chain at that row. An export is a ZIP with the entries as JSON
// Lines, a manifest (range, head hash, file digest, public key) and a
// detached Ed25519 signature over the manifest, so a verifier who pins the
// public key can also detect a truncated or rewritten tail.
package auditchain

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
)

// Genesis is the prev_hash of the first entry ever written.
var Genesis = strings.Repeat("0", 64)

// Entry is one audit event as it is hashed and exported.
type Entry struct {
	Seq        int64  `json:"seq"`
	ID         string `json:"id"`
	TS         int64  `json:"ts"`
	ActorID    string `json:"actor_id"`
	Actor      string `json:"actor"`
	Action     string `json:"action"`
	TargetType string `json:"target_type"`
	TargetID   string `json:"target_id"`
	IP         string `json:"ip"`
	Outcome    string `json:"outcome"`
	Detail     string `json:"detail"`
	PrevHash   string `json:"prev_hash"`
	Hash       string `json:"hash"`
}

// Canonical returns the byte string that is hashed: a version tag, then
// every field as "<byte length>:<bytes>\n" in a fixed order, ending with
// prev_hash. The length prefix makes the encoding unambiguous whatever the
// fields contain.
func Canonical(e *Entry) []byte {
	var b strings.Builder
	b.WriteString("plenum-audit-v1\n")
	field := func(v string) {
		b.WriteString(strconv.Itoa(len(v)))
		b.WriteByte(':')
		b.WriteString(v)
		b.WriteByte('\n')
	}
	field(strconv.FormatInt(e.Seq, 10))
	field(e.ID)
	field(strconv.FormatInt(e.TS, 10))
	field(e.ActorID)
	field(e.Actor)
	field(e.Action)
	field(e.TargetType)
	field(e.TargetID)
	field(e.IP)
	field(e.Outcome)
	field(e.Detail)
	field(e.PrevHash)
	return []byte(b.String())
}

// Compute returns the hex SHA-256 hash of e (using e.PrevHash).
func Compute(e *Entry) string {
	sum := sha256.Sum256(Canonical(e))
	return hex.EncodeToString(sum[:])
}

// Seal sets e.PrevHash to prev and e.Hash to the computed hash.
func Seal(e *Entry, prev string) {
	e.PrevHash = prev
	e.Hash = Compute(e)
}

// Break describes the first broken link found by Verify.
type Break struct {
	// Index is the 0-based position of the offending entry in the input.
	Index int `json:"index"`
	// Seq is the sequence number the entry claims.
	Seq    int64  `json:"seq"`
	Reason string `json:"reason"`
}

func (b *Break) Error() string {
	return "audit chain broken at entry " + strconv.Itoa(b.Index) + " (seq " + strconv.FormatInt(b.Seq, 10) + "): " + b.Reason
}

// Verify checks entries in order. anchor is the expected prev_hash of the
// first entry; "" accepts whatever the first entry claims (an export that
// starts after a retention purge). It returns nil or the first break.
func Verify(entries []Entry, anchor string) *Break {
	prev := anchor
	var lastSeq int64
	for i := range entries {
		e := &entries[i]
		switch {
		case i == 0 && anchor != "" && e.PrevHash != anchor:
			return &Break{Index: i, Seq: e.Seq, Reason: "prev_hash does not match the expected anchor"}
		case i > 0 && e.Seq != lastSeq+1:
			return &Break{Index: i, Seq: e.Seq, Reason: "sequence gap or reordering (expected seq " + strconv.FormatInt(lastSeq+1, 10) + ")"}
		case i > 0 && e.PrevHash != prev:
			return &Break{Index: i, Seq: e.Seq, Reason: "prev_hash does not match the previous entry's hash"}
		case Compute(e) != e.Hash:
			return &Break{Index: i, Seq: e.Seq, Reason: "hash does not match the entry's content"}
		}
		prev, lastSeq = e.Hash, e.Seq
	}
	return nil
}
