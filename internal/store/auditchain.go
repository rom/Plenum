package store

// Tamper-evident audit log: every row carries seq, prev_hash and hash (see
// package auditchain). Rows are chained in the single writer path
// (appendChained): a process-wide mutex serialises writers of this store,
// and the audit_head row, which is bumped first inside the transaction,
// serialises writers across processes (row lock on PostgreSQL/MySQL, the
// write lock on SQLite). The head row also survives retention purges, so
// the chain continues across them.

import (
	"context"
	"database/sql"
	"strings"

	"github.com/rom/plenum/internal/auditchain"
)

func (e *AuditEvent) chainEntry() auditchain.Entry {
	return auditchain.Entry{Seq: e.Seq, ID: e.ID, TS: e.TS, ActorID: e.ActorID, Actor: e.Actor, Action: e.Action,
		TargetType: e.TargetType, TargetID: e.TargetID, IP: e.IP, Outcome: e.Outcome, Detail: e.Detail,
		PrevHash: e.PrevHash, Hash: e.Hash}
}

// appendChained inserts e as the next link of the chain.
func (s *Store) appendChained(ctx context.Context, e *AuditEvent) error {
	s.auditMu.Lock()
	defer s.auditMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE audit_head SET seq=seq+1 WHERE id=1`); err != nil {
		return err
	}
	var prev string
	if err := tx.QueryRowContext(ctx, `SELECT seq,hash FROM audit_head WHERE id=1`).Scan(&e.Seq, &prev); err != nil {
		return err
	}
	ce := e.chainEntry()
	auditchain.Seal(&ce, prev)
	e.PrevHash, e.Hash = ce.PrevHash, ce.Hash
	if _, err := tx.ExecContext(ctx, s.d.rebind(`INSERT INTO audit_log (id,ts,actor_id,actor,action,target_type,target_id,ip,outcome,detail,seq,prev_hash,hash) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`),
		e.ID, e.TS, e.ActorID, e.Actor, e.Action, e.TargetType, e.TargetID, e.IP, e.Outcome, e.Detail, e.Seq, e.PrevHash, e.Hash); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.d.rebind(`UPDATE audit_head SET hash=? WHERE id=1`), e.Hash); err != nil {
		return err
	}
	return tx.Commit()
}

// initAuditChain chains rows written before the chain existed (empty hash),
// in (ts, id) order, in batches. It runs at startup after migrations and is
// a no-op once every row is chained.
func (s *Store) initAuditChain(ctx context.Context) error {
	s.auditMu.Lock()
	defer s.auditMu.Unlock()
	for {
		n, err := s.chainBatch(ctx, 1000)
		if err != nil || n == 0 {
			return err
		}
	}
}

func (s *Store) chainBatch(ctx context.Context, limit int) (int, error) {
	rows, err := s.query(ctx, `SELECT `+auditCols+` FROM audit_log WHERE hash='' ORDER BY ts, id LIMIT ?`, limit)
	if err != nil {
		return 0, err
	}
	evs, err := scanAudit(rows)
	if err != nil || len(evs) == 0 {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var seq int64
	var prev string
	if err := tx.QueryRowContext(ctx, `SELECT seq,hash FROM audit_head WHERE id=1`).Scan(&seq, &prev); err != nil {
		return 0, err
	}
	for i := range evs {
		seq++
		evs[i].Seq = seq
		ce := evs[i].chainEntry()
		auditchain.Seal(&ce, prev)
		if _, err := tx.ExecContext(ctx, s.d.rebind(`UPDATE audit_log SET seq=?,prev_hash=?,hash=? WHERE id=?`), seq, ce.PrevHash, ce.Hash, evs[i].ID); err != nil {
			return 0, err
		}
		prev = ce.Hash
	}
	if _, err := tx.ExecContext(ctx, s.d.rebind(`UPDATE audit_head SET seq=?,hash=? WHERE id=1`), seq, prev); err != nil {
		return 0, err
	}
	return len(evs), tx.Commit()
}

const auditCols = `id,ts,actor_id,actor,action,target_type,target_id,ip,outcome,detail,seq,prev_hash,hash`

func scanAudit(rows *sql.Rows) ([]AuditEvent, error) {
	defer rows.Close()
	out := []AuditEvent{}
	for rows.Next() {
		var e AuditEvent
		if err := rows.Scan(&e.ID, &e.TS, &e.ActorID, &e.Actor, &e.Action, &e.TargetType, &e.TargetID, &e.IP, &e.Outcome, &e.Detail,
			&e.Seq, &e.PrevHash, &e.Hash); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// AuditHead returns the sequence number and hash of the latest entry ever
// written (the head survives purges).
func (s *Store) AuditHead(ctx context.Context) (int64, string, error) {
	var seq int64
	var h string
	err := s.queryRow(ctx, `SELECT seq,hash FROM audit_head WHERE id=1`).Scan(&seq, &h)
	return seq, h, err
}

// WalkAudit calls fn for every stored entry with fromSeq <= seq <= toSeq
// (toSeq 0 = no upper bound), in chain order, reading in pages.
func (s *Store) WalkAudit(ctx context.Context, fromSeq, toSeq int64, fn func(auditchain.Entry) error) error {
	last := fromSeq - 1
	for {
		q := `SELECT ` + auditCols + ` FROM audit_log WHERE seq>?`
		args := []any{last}
		if toSeq > 0 {
			q += ` AND seq<=?`
			args = append(args, toSeq)
		}
		rows, err := s.query(ctx, q+` ORDER BY seq LIMIT 1000`, args...)
		if err != nil {
			return err
		}
		evs, err := scanAudit(rows)
		if err != nil {
			return err
		}
		for i := range evs {
			if err := fn(evs[i].chainEntry()); err != nil {
				return err
			}
			last = evs[i].Seq
		}
		if len(evs) < 1000 {
			return nil
		}
	}
}

// ChainStatus is the result of VerifyAuditChain.
type ChainStatus struct {
	OK       bool              `json:"ok"`
	Entries  int64             `json:"entries"`
	FirstSeq int64             `json:"first_seq"`
	HeadSeq  int64             `json:"head_seq"`
	HeadHash string            `json:"head_hash"`
	Break    *auditchain.Break `json:"break,omitempty"`
	// Purged is true when older entries were removed by retention (the
	// stored chain starts after genesis).
	Purged bool `json:"purged"`
}

// VerifyAuditChain re-computes the chain from the database and compares
// its end with the head row.
func (s *Store) VerifyAuditChain(ctx context.Context) (*ChainStatus, error) {
	st := &ChainStatus{}
	seq, head, err := s.AuditHead(ctx)
	if err != nil {
		return nil, err
	}
	st.HeadSeq, st.HeadHash = seq, head
	var prev string
	var lastSeq int64
	idx := 0
	err = s.WalkAudit(ctx, 1, 0, func(e auditchain.Entry) error {
		if st.Break == nil {
			if b := auditchain.Verify([]auditchain.Entry{e}, ""); b != nil {
				st.Break = &auditchain.Break{Index: idx, Seq: e.Seq, Reason: b.Reason}
			} else if idx == 0 {
				st.FirstSeq, st.Purged = e.Seq, e.PrevHash != auditchain.Genesis
			} else if e.Seq != lastSeq+1 {
				st.Break = &auditchain.Break{Index: idx, Seq: e.Seq, Reason: "sequence gap (a row was deleted)"}
			} else if e.PrevHash != prev {
				st.Break = &auditchain.Break{Index: idx, Seq: e.Seq, Reason: "prev_hash does not match the previous entry's hash"}
			}
		}
		prev, lastSeq = e.Hash, e.Seq
		idx++
		return nil
	})
	if err != nil {
		return nil, err
	}
	st.Entries = int64(idx)
	if st.Break == nil && idx > 0 && (lastSeq != seq || prev != head) {
		st.Break = &auditchain.Break{Index: idx - 1, Seq: lastSeq, Reason: "the newest rows were deleted or the head was altered"}
	}
	st.OK = st.Break == nil
	return st, nil
}

// purgeAuditPrefix removes the oldest entries: every row whose seq is
// below the first row written at or after cutoff, and below the first row
// that concerns an object under an active legal hold. Deleting only a
// prefix keeps the remaining chain verifiable.
func (s *Store) purgeAuditPrefix(ctx context.Context, cutoff int64) (int64, error) {
	var keep sql.NullInt64
	if err := s.queryRow(ctx, `SELECT MIN(seq) FROM audit_log WHERE ts>=?`, cutoff).Scan(&keep); err != nil {
		return 0, err
	}
	var held sql.NullInt64
	if err := s.queryRow(ctx, `SELECT MIN(seq) FROM audit_log WHERE target_id IN (SELECT target_id FROM legal_holds WHERE released_at=0)
		OR actor_id IN (SELECT target_id FROM legal_holds WHERE released_at=0 AND target_type='user')`).Scan(&held); err != nil {
		return 0, err
	}
	q, args := `DELETE FROM audit_log`, []any{}
	var conds []string
	if keep.Valid {
		conds, args = append(conds, "seq<?"), append(args, keep.Int64)
	}
	if held.Valid {
		conds, args = append(conds, "seq<?"), append(args, held.Int64)
	}
	if len(conds) > 0 {
		q += " WHERE " + strings.Join(conds, " AND ")
	}
	res, err := s.exec(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
