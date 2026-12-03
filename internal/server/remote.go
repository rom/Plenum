package server

import (
	"context"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/qrcode"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// Phone remote control. A signed-in presenter creates a remote link for one
// presentation; the phone that opens it can drive that presentation (and
// nothing else) until the link expires or is revoked.
//
// The token is "r1:<presentation>:<user>:<expiry>:<key>" signed with a
// purpose-bound HMAC key. <key> is the presentation's current remote
// generation (stored with the live state): revoking rotates it and
// invalidates every earlier link. Every request re-checks that the user
// still exists, is enabled and may present the presentation.
//
// The link carries the token in the URL fragment (/remote#<token>), which
// browsers never send to the server, so it does not end up in access logs
// or Referer headers. Requests send it in the X-Remote-Token header (no
// ambient credentials, so CSRF does not apply); only the event stream, which
// cannot set headers, takes it as a query parameter.
const (
	remoteHeader  = "X-Remote-Token"
	remoteVersion = "r1"
)

// remoteActions are the presenter commands a phone remote may send.
// Destructive commands (reset, delete) stay in the presenter console.
var remoteActions = map[string]bool{
	"start": true, "stop": true, "next": true, "prev": true, "goto": true,
	"show_results": true, "hide_results": true, "lock": true, "unlock": true,
	"reveal": true, "restart_timer": true, "question_status": true,
	"video_play": true, "video_pause": true, "video_restart": true,
}

type remoteCtx struct {
	pres *model.Presentation
	user *store.User
	sess *live.Session
}

type remoteLink struct {
	URL       string `json:"url"`
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expires_at"`
	QR        string `json:"qr"`
}

func (s *Server) signRemote(presID, userID, key string, exp time.Time) string {
	return s.remote.Sign(strings.Join([]string{remoteVersion, presID, userID, strconv.FormatInt(exp.Unix(), 10), key}, ":"))
}

// remoteClaims are the verified fields of a remote token.
type remoteClaims struct {
	presID, userID, key string
	exp                 time.Time
}

// parseRemote checks the signature, format and expiry of a token.
func (s *Server) parseRemote(tok string) (remoteClaims, bool) {
	payload, err := s.remote.Verify(tok)
	if err != nil {
		return remoteClaims{}, false
	}
	parts := strings.Split(payload, ":")
	if len(parts) != 5 || parts[0] != remoteVersion || !model.ValidID(parts[1]) || !model.ValidID(parts[2]) || parts[4] == "" {
		return remoteClaims{}, false
	}
	sec, err := strconv.ParseInt(parts[3], 10, 64)
	if err != nil {
		return remoteClaims{}, false
	}
	c := remoteClaims{presID: parts[1], userID: parts[2], key: parts[4], exp: time.Unix(sec, 0)}
	if !s.now().Before(c.exp) {
		return remoteClaims{}, false
	}
	return c, true
}

// verifyRemote resolves a token to the presentation, user and session it
// may control, or reports why not.
func (s *Server) verifyRemote(ctx context.Context, tok string) (*remoteCtx, bool) {
	c, ok := s.parseRemote(tok)
	if !ok {
		return nil, false
	}
	u, err := s.store.GetUser(ctx, c.userID)
	if err != nil || u.Disabled {
		return nil, false
	}
	p, err := s.store.GetPresentation(ctx, c.presID)
	if err != nil || p.Archived || !auth.CanOnPresentation(u.Role, u.ID, p.OwnerID, auth.ActPresent) {
		return nil, false
	}
	sess, err := s.live.Get(ctx, p.ID)
	if err != nil || !sess.CheckRemoteKey(c.key) {
		return nil, false
	}
	return &remoteCtx{pres: p, user: u, sess: sess}, true
}

// withRemote authenticates phone remote requests.
func (s *Server) withRemote(h func(http.ResponseWriter, *http.Request, *remoteCtx)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get(remoteHeader)
		if tok == "" && r.Method == http.MethodGet {
			tok = r.URL.Query().Get("t")
		}
		if r.Method != http.MethodGet && !s.sameOrigin(r) {
			writeErr(w, http.StatusForbidden, "csrf", "invalid request origin")
			return
		}
		rc, ok := s.verifyRemote(r.Context(), tok)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "remote_invalid", "this remote link has expired or was revoked")
			return
		}
		// Audit records name the presenter who issued the link.
		ctx := context.WithValue(r.Context(), principalKey, &principal{user: rc.user})
		h(w, r.WithContext(ctx), rc)
	}
}

func (s *Server) handleRemoteCreate(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok {
		return
	}
	sess, err := s.live.Get(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	u := principalFrom(r.Context()).user
	exp := s.now().Add(s.cfg.Auth.RemoteTTL)
	tok := s.signRemote(p.ID, u.ID, sess.RemoteKey(), exp)
	link := strings.TrimRight(s.cfg.Server.PublicURL, "/") + "/remote#" + tok
	svg, err := qrcode.SVG(link, "", "")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "remote.create", "presentation", p.ID, "success", map[string]any{"expires_at": exp.UnixMilli()})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, remoteLink{URL: link, Token: tok, ExpiresAt: exp.UnixMilli(),
		QR: "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(svg)})
}

func (s *Server) handleRemoteRevoke(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok {
		return
	}
	sess, err := s.live.Get(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	sess.RotateRemoteKey()
	s.audit(r.Context(), r, "", "remote.revoke", "presentation", p.ID, "success", nil)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRemoteState(w http.ResponseWriter, r *http.Request, rc *remoteCtx) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, rc.sess.Snapshot())
}

func (s *Server) handleRemoteStream(w http.ResponseWriter, r *http.Request, rc *remoteCtx) {
	s.stream(w, r, rc.sess, live.AudiencePresenter)
}

func (s *Server) handleRemoteWS(w http.ResponseWriter, r *http.Request, rc *remoteCtx) {
	s.wsStream(w, r, rc.sess, live.AudiencePresenter)
}

func (s *Server) handleRemoteControl(w http.ResponseWriter, r *http.Request, rc *remoteCtx) {
	var c live.Control
	if err := decode(w, r, 4096, &c); err != nil {
		s.fail(w, r, err)
		return
	}
	if !remoteActions[c.Action] {
		s.audit(r.Context(), r, "", "remote.denied", "presentation", rc.pres.ID, "denied", map[string]any{"action": textutil.Line(c.Action, 32)})
		writeErr(w, http.StatusForbidden, "forbidden", "this action is not available on the remote")
		return
	}
	if c.Action == "question_status" && c.Status != store.StatusVisible && c.Status != store.StatusHidden && c.Status != store.StatusAnswered {
		s.fail(w, r, &model.ValidationError{Field: "status", Message: "must be visible, hidden or answered"})
		return
	}
	if err := rc.sess.Control(c); err != nil {
		s.fail(w, r, err)
		return
	}
	s.trackRun(r.Context(), rc.pres, rc.sess, c.Action)
	s.audit(r.Context(), r, "", "live."+c.Action, "presentation", rc.pres.ID, "success",
		map[string]any{"via": "remote", "target": textutil.Line(c.Target, 64), "status": textutil.Line(c.Status, 16)})
	writeJSON(w, http.StatusOK, rc.sess.Snapshot())
}
