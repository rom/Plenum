package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/collab"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// Collaborative editing: revision-checked saves, slide-level patches that
// merge concurrent edits, and a presence stream per presentation for the
// people who have it open in the editor. See internal/collab.

// maxSaveAttempts bounds retries when another process saved in between
// (the in-process save lock makes this rare).
const maxSaveAttempts = 4

// presenceInterval is how often presence streams send a keepalive and
// re-check that the viewer may still read the presentation.
var presenceInterval = 20 * time.Second

// displayName is how other editors see u.
func displayName(u *store.User) string {
	if n := strings.TrimSpace(u.Name); n != "" {
		return textutil.Line(n, 80)
	}
	if i := strings.IndexByte(u.Email, '@'); i > 0 {
		return u.Email[:i]
	}
	return u.Email
}

// commitPres stamps the parts of next that differ from cur, writes next if
// the stored revision still is cur's, and tells the live session and the
// other editors. When nothing changed it writes nothing and next becomes a
// copy of cur.
func (s *Server) commitPres(ctx context.Context, cur, next *model.Presentation, by *store.User) (collab.Changes, error) {
	return s.commitPresNote(ctx, cur, next, by, "")
}

// commitPresNote is commitPres for a follow-up insert: the announcement to
// editors names the inserted slide.
func (s *Server) commitPresNote(ctx context.Context, cur, next *model.Presentation, by *store.User, followUp string) (collab.Changes, error) {
	ch := collab.Stamp(cur, next, cur.Revision+1, by.ID)
	if !ch.Any() {
		*next = *collab.Clone(cur)
		return ch, nil
	}
	if err := s.store.UpdatePresentationRev(ctx, next, cur.Revision); err != nil {
		return ch, err
	}
	s.versionBeforeEdit(ctx, cur, by.ID)
	if sess := s.live.Loaded(next.ID); sess != nil {
		cp := *next
		sess.UpdatePresentation(&cp)
		if cur.Settings.JoinQROnly != next.Settings.JoinQROnly {
			s.refreshJoin(ctx, next.ID)
		}
	}
	s.collab.Publish(next.ID, collab.Update{Revision: next.Revision, By: by.ID, ByName: displayName(by), Slides: ch.Slides,
		Deleted: ch.Deleted, Settings: ch.Settings, Order: ch.Order, FollowUp: followUp})
	return ch, nil
}

// writeStale answers a save based on an old revision: 409 with the
// current document, so the client can merge or reload.
func writeStale(w http.ResponseWriter, cur *model.Presentation) {
	writeJSON(w, http.StatusConflict, map[string]any{
		"error":        apiError{Code: "stale", Message: store.ErrStale.Error()},
		"presentation": cur,
	})
}

// handleUpdatePresentation replaces the whole document. A "revision" in
// the body (or the older "expect_updated_at") makes the save conditional:
// when somebody else saved since, the answer is 409 "stale" with the
// current document. Without either, the save overwrites.
func (s *Server) handleUpdatePresentation(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActWrite)
	if !ok {
		return
	}
	var in struct {
		model.Presentation
		ExpectUpdated int64 `json:"expect_updated_at"`
	}
	if err := decode(w, r, MaxDocumentBytes, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	u := principalFrom(r.Context()).user
	defer s.collab.LockSave(p.ID)()
	for attempt := 1; ; attempt++ {
		if attempt > 1 {
			var err error
			if p, err = s.store.GetPresentation(r.Context(), p.ID); err != nil {
				s.fail(w, r, err)
				return
			}
		}
		if (in.Revision > 0 && in.Revision != p.Revision) || (in.ExpectUpdated != 0 && in.ExpectUpdated != p.UpdatedAt) {
			writeStale(w, p)
			return
		}
		next := collab.Clone(p)
		next.Title, next.Settings, next.Slides, next.Archived = in.Title, in.Settings, in.Slides, in.Archived
		if next.Slides == nil {
			next.Slides = []model.Slide{}
		}
		if err := model.Normalize(next); err != nil {
			s.fail(w, r, err)
			return
		}
		if err := s.checkVideoPolicy(next, p); err != nil {
			s.fail(w, r, err)
			return
		}
		if err := s.checkChain(r.Context(), u, next, p); err != nil {
			s.fail(w, r, err)
			return
		}
		_, err := s.commitPres(r.Context(), p, next, u)
		if errors.Is(err, store.ErrStale) && attempt < maxSaveAttempts {
			continue
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		s.audit(r.Context(), r, "", "presentation.update", "presentation", next.ID, "success", map[string]any{"slides": len(next.Slides), "revision": next.Revision})
		writeJSON(w, http.StatusOK, next)
		return
	}
}

// handlePatchPresentation applies a slide-level patch (collab.Patch). Parts
// nobody else changed since the client's base merge automatically; parts
// somebody else changed too are answered with 409 "conflict", listing them
// with the stored version ("theirs"). Everything that merged is saved
// either way, and the response carries the resulting document.
func (s *Server) handlePatchPresentation(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActWrite)
	if !ok {
		return
	}
	var in collab.Patch
	if err := decode(w, r, MaxDocumentBytes, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := in.Validate(); err != nil {
		s.fail(w, r, err)
		return
	}
	u := principalFrom(r.Context()).user
	defer s.collab.LockSave(p.ID)()
	var next *model.Presentation
	var conflicts []collab.Conflict
	var ch collab.Changes
	for attempt := 1; ; attempt++ {
		cur, err := s.store.GetPresentation(r.Context(), p.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		next, conflicts, err = collab.Apply(cur, in)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		collab.PruneBranches(next)
		if err := model.Normalize(next); err != nil {
			s.fail(w, r, err)
			return
		}
		if err := s.checkVideoPolicy(next, cur); err != nil {
			s.fail(w, r, err)
			return
		}
		if err := s.checkChain(r.Context(), u, next, cur); err != nil {
			s.fail(w, r, err)
			return
		}
		ch, err = s.commitPres(r.Context(), cur, next, u)
		if errors.Is(err, store.ErrStale) && attempt < maxSaveAttempts {
			continue
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		break
	}
	s.nameConflicts(r.Context(), conflicts)
	if ch.Any() || len(conflicts) > 0 {
		s.audit(r.Context(), r, "", "presentation.update", "presentation", next.ID, "success", map[string]any{
			"mode": "patch", "revision": next.Revision, "changed": len(ch.Slides), "deleted": len(ch.Deleted), "conflicts": len(conflicts)})
	}
	if len(conflicts) > 0 {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":        apiError{Code: "conflict", Message: "somebody else changed the same slide"},
			"presentation": next, "conflicts": conflicts,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"presentation": next, "conflicts": []collab.Conflict{}})
}

// nameConflicts fills in who made the competing changes.
func (s *Server) nameConflicts(ctx context.Context, cs []collab.Conflict) {
	names := map[string]string{}
	for i := range cs {
		id := cs[i].By
		if id == "" {
			continue
		}
		if _, ok := names[id]; !ok {
			if u, err := s.store.GetUser(ctx, id); err == nil {
				names[id] = displayName(u)
			} else {
				names[id] = ""
			}
		}
		cs[i].Name = names[id]
	}
}

// ---- presence ----

// presenceMember describes the caller as a member of the presentation's
// editing room: editors (write access) in edit mode, others read-only.
func presenceMember(u *store.User, sub auth.Subject) collab.Member {
	mode := collab.ModeView
	if auth.Allowed(sub, auth.ActWrite) {
		mode = collab.ModeEdit
	}
	return collab.Member{ID: model.NewID(), UserID: u.ID, Name: displayName(u), Mode: mode}
}

// stillAllowed re-checks that the user may read the presentation (access
// can be revoked while a stream is open).
func (s *Server) stillAllowed(ctx context.Context, u *store.User, presID string) bool {
	p, err := s.store.GetPresentation(ctx, presID)
	if err != nil {
		return false
	}
	cur, err := s.store.GetUser(ctx, u.ID)
	if err != nil || cur.Disabled {
		return false
	}
	sub, err := s.subjectFor(ctx, cur, p)
	return err == nil && auth.Allowed(sub, auth.ActRead)
}

func (s *Server) joinPresence(w http.ResponseWriter, r *http.Request) (*collab.Sub, collab.Member, string, bool) {
	p, sub, ok := s.loadPresAccess(w, r, auth.ActRead)
	if !ok {
		return nil, collab.Member{}, "", false
	}
	if s.cl != nil {
		// Presence lives on one node: the lease holder. Taking the lease
		// here routes every editor of this presentation to this node.
		sess, err := s.live.Get(r.Context(), p.ID)
		if err != nil {
			s.fail(w, r, err)
			return nil, collab.Member{}, "", false
		}
		sess.KeepAlive()
	}
	m := presenceMember(principalFrom(r.Context()).user, sub)
	hs, err := s.collab.Join(p.ID, m, p.Revision)
	if err != nil {
		w.Header().Set("Retry-After", "30")
		writeErr(w, http.StatusServiceUnavailable, "full", "too many people have this presentation open")
		return nil, m, "", false
	}
	return hs, m, p.ID, true
}

func helloFrame(m collab.Member) []byte {
	b, _ := json.Marshal(map[string]any{"type": "hello", "you": m.ID, "mode": m.Mode, "colors": collab.Colors})
	return b
}

var pingFrame = []byte(`{"type":"ping"}`)

// handlePresenceStream is the editors' Server-Sent Events stream: a hello
// frame with the caller's connection id, then presence frames (who is
// here, on which slide, who edits what, the latest saved revision).
func (s *Server) handlePresenceStream(w http.ResponseWriter, r *http.Request) {
	if s.streams.Add(1) > int64(s.cfg().Server.MaxStreams) {
		s.streams.Add(-1)
		w.Header().Set("Retry-After", "5")
		writeErr(w, http.StatusServiceUnavailable, "busy", "server busy, retrying")
		return
	}
	defer s.streams.Add(-1)
	hs, m, presID, ok := s.joinPresence(w, r)
	if !ok {
		return
	}
	defer s.collab.Leave(hs)
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	write := func(b []byte) bool {
		_ = rc.SetWriteDeadline(time.Now().Add(30 * time.Second))
		defer func() { _ = rc.SetWriteDeadline(time.Time{}) }()
		for _, part := range [][]byte{[]byte("data: "), b, []byte("\n\n")} {
			if _, err := w.Write(part); err != nil {
				return false
			}
		}
		return rc.Flush() == nil
	}
	if _, err := w.Write([]byte("retry: 1500\n\n")); err != nil || !write(helloFrame(m)) {
		return
	}
	u := principalFrom(r.Context()).user
	tick := time.NewTicker(presenceInterval)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			if !s.stillAllowed(r.Context(), u, presID) || !write(pingFrame) {
				return
			}
		case frame, ok := <-hs.C:
			if !ok {
				_, _ = w.Write([]byte("event: bye\ndata: {}\n\n"))
				_ = rc.Flush()
				return
			}
			if !write(frame) {
				return
			}
		}
	}
}

// handlePresenceWS carries the same frames over a WebSocket (read-only, as
// the live WebSocket transport).
func (s *Server) handlePresenceWS(w http.ResponseWriter, r *http.Request) {
	cfg := s.cfg().Server.WebSocket
	if !cfg.Enabled {
		writeErr(w, http.StatusNotFound, "not_found", "the WebSocket transport is disabled")
		return
	}
	if !s.sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "csrf", "invalid request origin")
		return
	}
	ip := s.clientIP(r)
	if !s.wsConns.acquire(ip, cfg.MaxPerIP) {
		w.Header().Set("Retry-After", "10")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many connections from your network")
		return
	}
	defer s.wsConns.release(ip)
	if s.streams.Add(1) > int64(s.cfg().Server.MaxStreams) {
		s.streams.Add(-1)
		w.Header().Set("Retry-After", "5")
		writeErr(w, http.StatusServiceUnavailable, "busy", "server busy, retrying")
		return
	}
	defer s.streams.Add(-1)
	hs, m, presID, ok := s.joinPresence(w, r)
	if !ok {
		return
	}
	defer s.collab.Leave(hs)
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})
	var patterns []string
	if s.publicURL != nil && s.publicURL.Host != "" {
		patterns = []string{s.publicURL.Host}
	}
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: patterns})
	if err != nil {
		return
	}
	defer func() { _ = c.CloseNow() }()
	c.SetReadLimit(wsReadLimit)
	ctx := c.CloseRead(r.Context())
	write := func(b []byte) bool {
		wctx, cancel := context.WithTimeout(ctx, wsWriteTimeout)
		defer cancel()
		return c.Write(wctx, websocket.MessageText, b) == nil
	}
	if !write(helloFrame(m)) {
		return
	}
	u := principalFrom(r.Context()).user
	tick := time.NewTicker(presenceInterval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if !s.stillAllowed(ctx, u, presID) || !write(pingFrame) {
				return
			}
		case frame, ok := <-hs.C:
			if !ok {
				_ = write(wsBye)
				_ = c.Close(websocket.StatusGoingAway, "reconnect")
				return
			}
			if !write(frame) {
				return
			}
		}
	}
}

// handlePresenceSnapshot returns the current presence frame (the stream's
// polling fallback).
func (s *Server) handlePresenceSnapshot(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActRead)
	if !ok {
		return
	}
	f := s.collab.Snapshot(p.ID)
	if f.Revision < p.Revision {
		f.Revision = p.Revision
	}
	writeJSON(w, http.StatusOK, f)
}

// handlePresenceBeat is the heartbeat of an open editor: which slide it is
// on and whether it is editing it (soft lock). It answers with the lease
// on that slide, which names somebody else when they hold it. A soft lock
// never blocks a save.
func (s *Server) handlePresenceBeat(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActRead)
	if !ok {
		return
	}
	var in struct {
		Conn    string `json:"conn"`
		Slide   string `json:"slide"`
		Editing bool   `json:"editing"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !model.ValidID(in.Conn) || (in.Slide != "" && !model.ValidID(in.Slide)) {
		s.fail(w, r, &model.ValidationError{Field: "conn", Message: "invalid id"})
		return
	}
	if s.cl != nil {
		if sess := s.live.Loaded(p.ID); sess != nil {
			sess.KeepAlive()
		}
	}
	u := principalFrom(r.Context()).user
	lease, err := s.collab.Heartbeat(p.ID, collab.Beat{ConnID: in.Conn, UserID: u.ID, Slide: in.Slide, Editing: in.Editing})
	if err != nil {
		writeErr(w, http.StatusConflict, "not_connected", "reconnect to the presentation")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"lease": lease})
}
