// Package audit writes a hash-chained, tamper-evident audit trail.
//
// Every entry stores SHA-256(prev_hash || canonical(entry)). Modifying or
// deleting a row in the middle of the log breaks the chain, which
// Verify() detects. Writes are serialised with a mutex so the chain stays
// linear within one process (multi-instance deployments should use the
// database's serialisable isolation or a single writer; see docs/SECURITY.md).
package audit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/rom/plenum/internal/store"
)

// Event describes something worth auditing.
type Event struct {
	ActorID    string
	Actor      string
	Action     string
	TargetType string
	TargetID   string
	IP         string
	Outcome    string // success | failure | denied
	Details    map[string]any
}

// Logger appends audit entries.
type Logger struct {
	st      *store.Store
	log     *slog.Logger
	enabled bool
	chain   bool
	stdout  bool
	mu      sync.Mutex
	last    string
	loaded  bool
}

// New creates an audit logger.
func New(st *store.Store, log *slog.Logger, enabled, chain, stdout bool) *Logger {
	return &Logger{st: st, log: log, enabled: enabled, chain: chain, stdout: stdout}
}

func digest(prev string, e *store.AuditEntry) string {
	h := sha256.New()
	// Length-prefixed fields: unambiguous canonical encoding.
	for _, f := range []string{prev, strconv.FormatInt(e.TS, 10), e.ActorID, e.Actor, e.Action, e.TargetType, e.TargetID, e.IP, e.Outcome, string(e.Details)} {
		h.Write([]byte(strconv.Itoa(len(f))))
		h.Write([]byte{':'})
		h.Write([]byte(f))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Record writes an event. Failures are logged but never block the caller's
// operation, except that they are surfaced through the returned error.
func (l *Logger) Record(ctx context.Context, ev Event) error {
	if l == nil || !l.enabled {
		return nil
	}
	if ev.Outcome == "" {
		ev.Outcome = "success"
	}
	details := []byte("{}")
	if len(ev.Details) > 0 {
		b, err := json.Marshal(ev.Details)
		if err == nil && len(b) < 16<<10 {
			details = b
		}
	}
	e := &store.AuditEntry{
		TS: time.Now().UnixMilli(), ActorID: ev.ActorID, Actor: ev.Actor, Action: ev.Action,
		TargetType: ev.TargetType, TargetID: ev.TargetID, IP: ev.IP, Outcome: ev.Outcome, Details: details,
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.chain {
		if !l.loaded {
			h, err := l.st.LastAuditHash(ctx)
			if err != nil {
				return fmt.Errorf("audit: load chain head: %w", err)
			}
			l.last, l.loaded = h, true
		}
		e.PrevHash = l.last
		e.Hash = digest(e.PrevHash, e)
	}
	// Detach from request cancellation so an aborted request is still audited.
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := l.st.InsertAudit(wctx, e); err != nil {
		l.log.Error("audit write failed", "action", ev.Action, "err", err)
		return err
	}
	if l.chain {
		l.last = e.Hash
	}
	if l.stdout {
		l.log.Info("audit", "action", e.Action, "actor", e.Actor, "target_type", e.TargetType,
			"target_id", e.TargetID, "ip", e.IP, "outcome", e.Outcome, "details", json.RawMessage(details))
	}
	return nil
}

// VerifyResult reports the outcome of a chain verification.
type VerifyResult struct {
	Checked  int    `json:"checked"`
	OK       bool   `json:"ok"`
	BrokenAt int64  `json:"broken_at,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// Verify walks the chain from the oldest retained entry.
func Verify(ctx context.Context, st *store.Store) (VerifyResult, error) {
	var res VerifyResult
	var after int64
	prev := ""
	first := true
	for {
		batch, err := st.ListAudit(ctx, store.AuditFilter{AfterID: after, Limit: 1000, Asc: true})
		if err != nil {
			return res, err
		}
		for _, e := range batch {
			if first {
				// Retention may have purged older rows; trust the first prev_hash.
				prev = e.PrevHash
				first = false
			}
			if e.PrevHash != prev {
				return VerifyResult{Checked: res.Checked, BrokenAt: e.ID, Reason: "prev_hash mismatch (entry removed or reordered)"}, nil
			}
			if digest(prev, e) != e.Hash {
				return VerifyResult{Checked: res.Checked, BrokenAt: e.ID, Reason: "hash mismatch (entry modified)"}, nil
			}
			prev = e.Hash
			res.Checked++
			after = e.ID
		}
		if len(batch) < 1000 {
			break
		}
	}
	res.OK = true
	return res, nil
}
