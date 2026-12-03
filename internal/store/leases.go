package store

import (
	"context"
	"errors"
	"strings"
	"time"
)

// Session ownership leases (cluster mode, see docs/ARCHITECTURE.md
// "Scale-out"). Exactly one node runs the live session of a presentation;
// it holds a row in live_leases that it renews every lease_ttl/3. Other
// nodes read the row to find the owner (node id and advertise address).
//
// The statements never rely on "rows affected": MySQL reports changed rows
// rather than matched rows by default, so every write is followed by a read
// of the row it may have changed. Nothing uses ON DUPLICATE KEY UPDATE,
// which fires on any unique key.
var leasesMigration = []string{
	`CREATE TABLE live_leases (
		presentation_id {KEY} PRIMARY KEY,
		node_id {KEY} NOT NULL,
		addr {TEXT} NOT NULL,
		expires_at {BIGINT} NOT NULL,
		epoch {BIGINT} NOT NULL
	){TABLEOPTS}`,
	`CREATE INDEX live_leases_node ON live_leases (node_id)`,
}

// Lease is the ownership record of one presentation's live session.
type Lease struct {
	PresentationID string
	NodeID         string
	Addr           string
	ExpiresAt      int64 // Unix ms; 0 once released
	// Epoch increases every time the lease changes hands (or is taken
	// again after it expired), so it works as a fencing token.
	Epoch int64
}

// Live reports whether the lease is held at now.
func (l Lease) Live(now time.Time) bool { return l.ExpiresAt > now.UnixMilli() }

// GetLease returns the lease row of a presentation (ErrNotFound if it was
// never leased). The row may be expired: check Live.
func (s *Store) GetLease(ctx context.Context, presID string) (Lease, error) {
	l := Lease{PresentationID: presID}
	err := s.queryRow(ctx, `SELECT node_id, addr, expires_at, epoch FROM live_leases WHERE presentation_id=?`, presID).
		Scan(&l.NodeID, &l.Addr, &l.ExpiresAt, &l.Epoch)
	if err != nil {
		return Lease{}, notFound(err)
	}
	return l, nil
}

// AcquireLease takes the lease of a presentation for node (advertised at
// addr) for ttl, if it is free, expired or already held by node. It returns
// the lease as it now stands and whether node holds it; when another node
// holds it, the returned lease names that node.
func (s *Store) AcquireLease(ctx context.Context, presID, node, addr string, ttl time.Duration) (Lease, bool, error) {
	for attempt := 0; attempt < 3; attempt++ {
		now := s.ms()
		exp := now + ttl.Milliseconds()
		// epoch is assigned first: MySQL evaluates single-table SET
		// clauses left to right with the new values, so node_id must
		// still be the old one when epoch is computed.
		if _, err := s.exec(ctx, `UPDATE live_leases SET
				epoch = CASE WHEN node_id=? AND expires_at>? THEN epoch ELSE epoch+1 END,
				node_id=?, addr=?, expires_at=?
			WHERE presentation_id=? AND (node_id=? OR expires_at<=?)`,
			node, now, node, addr, exp, presID, node, now); err != nil {
			if retryable(err) {
				continue
			}
			return Lease{}, false, err
		}
		l, err := s.GetLease(ctx, presID)
		switch {
		case err == nil:
			if l.NodeID == node && l.ExpiresAt == exp {
				return l, true, nil
			}
			if l.Live(time.UnixMilli(now)) || l.NodeID == node {
				// Held by somebody else (or by us with a newer expiry set
				// concurrently, which cannot happen within one process).
				return l, l.NodeID == node, nil
			}
			// Expired between our UPDATE and the read: try again.
			continue
		case !errors.Is(err, ErrNotFound):
			return Lease{}, false, err
		}
		_, err = s.exec(ctx, `INSERT INTO live_leases (presentation_id, node_id, addr, expires_at, epoch) VALUES (?,?,?,?,1)`,
			presID, node, addr, exp)
		if err == nil {
			return Lease{PresentationID: presID, NodeID: node, Addr: addr, ExpiresAt: exp, Epoch: 1}, true, nil
		}
		if !s.d.isUniqueViolation(err) && !retryable(err) {
			return Lease{}, false, err
		}
		// Somebody inserted first: loop to read (and maybe take over) it.
	}
	l, err := s.GetLease(ctx, presID)
	if err != nil {
		return Lease{}, false, err
	}
	return l, false, nil
}

// RenewLeases extends every lease node still holds to now+ttl in one
// statement and returns the presentations node still holds.
//
// A lease that expired but was not taken over (the row still names node
// and was not released, expires_at 0) is renewed too: every takeover writes
// the new holder's node_id, so an unchanged node_id proves nobody else held
// the lease in between, and the database serialises a takeover racing this
// renewal. Without this, a database hiccup longer than the TTL would drop
// every session of a node although no other node took any of them over.
func (s *Store) RenewLeases(ctx context.Context, node, addr string, ttl time.Duration) ([]string, error) {
	now := s.ms()
	if _, err := s.exec(ctx, `UPDATE live_leases SET expires_at=?, addr=? WHERE node_id=? AND expires_at>0`,
		now+ttl.Milliseconds(), addr, node); err != nil {
		return nil, err
	}
	rows, err := s.query(ctx, `SELECT presentation_id FROM live_leases WHERE node_id=? AND expires_at>?`, node, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ReleaseLease gives up node's lease of a presentation. The row stays (with
// expires_at 0) so the epoch keeps increasing. Releasing a lease that node
// no longer holds does nothing.
func (s *Store) ReleaseLease(ctx context.Context, presID, node string) error {
	_, err := s.exec(ctx, `UPDATE live_leases SET expires_at=0 WHERE presentation_id=? AND node_id=?`, presID, node)
	return err
}

// LiveLeases lists the leases held at now (admin overview).
func (s *Store) LiveLeases(ctx context.Context) ([]Lease, error) {
	rows, err := s.query(ctx, `SELECT presentation_id, node_id, addr, expires_at, epoch FROM live_leases WHERE expires_at>? ORDER BY presentation_id`, s.ms())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Lease
	for rows.Next() {
		var l Lease
		if err := rows.Scan(&l.PresentationID, &l.NodeID, &l.Addr, &l.ExpiresAt, &l.Epoch); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// retryable reports transient lock conflicts (MySQL/MariaDB can report a
// deadlock when several nodes insert the same new lease at once).
func retryable(err error) bool {
	m := strings.ToLower(err.Error())
	return strings.Contains(m, "deadlock") || strings.Contains(m, "1213") || strings.Contains(m, "40001")
}
