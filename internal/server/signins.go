package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"time"

	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

const (
	// maxSignInUA is the longest user agent kept with a sign-in.
	maxSignInUA = 200
	// recentSignIns is how many sign-ins Account → Recent sign-ins lists.
	recentSignIns = 10
	// freshSignIn is how long after signing in the "last signed in" notice
	// may appear (it is shown once per sign-in on each device).
	freshSignIn = time.Hour
)

// sessionMark is a fingerprint of a session that the audit log keeps with
// its sign-in, so the history can tell the current sign-in from earlier
// ones. It cannot be turned back into the session or its cookie.
func sessionMark(sessionID string) string {
	h := sha256.Sum256([]byte("signin|" + sessionID))
	return hex.EncodeToString(h[:8])
}

// auditSignIn records a successful sign-in (auth.login) with what the
// account's own sign-in history shows: the method and other detail from
// the caller, the browser's user agent (one line, at most 200 characters)
// and the session's fingerprint. The IP address is the audit event's
// (behind trusted proxies, the client's; see clientIP).
func (s *Server) auditSignIn(r *http.Request, u *store.User, se *store.Session, detail map[string]any) {
	if detail == nil {
		detail = map[string]any{}
	}
	detail["ua"] = textutil.Line(r.UserAgent(), maxSignInUA)
	if se != nil {
		detail["session"] = sessionMark(se.ID)
	}
	s.audit(r.Context(), r, u.Email, "auth.login", "user", u.ID, "success", detail)
}

// signIn is one sign-in of the history.
type signIn struct {
	At      int64  `json:"at"`
	IP      string `json:"ip"`
	UA      string `json:"ua"`
	Method  string `json:"method"`
	Current bool   `json:"current,omitempty"`
}

type signInsResponse struct {
	// Previous is the sign-in before the current one (null: none).
	Previous *signIn `json:"previous"`
	// FailedSince counts failed attempts after Previous (or, without one,
	// since the account was created).
	FailedSince int      `json:"failed_since"`
	Recent      []signIn `json:"recent"`
}

// handleSignIns lists the signed-in user's own recent sign-ins (from the
// audit log): the previous one and the failed attempts since then for the
// notice after signing in, and the last ten for Account.
func (s *Server) handleSignIns(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	evs, err := s.store.ListSignIns(r.Context(), p.user.Email, recentSignIns+1)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	mark := sessionMark(p.session.ID)
	list := make([]signIn, 0, len(evs))
	cur := -1
	for i, e := range evs {
		var d struct {
			Method  string `json:"method"`
			UA      string `json:"ua"`
			Session string `json:"session"`
		}
		_ = json.Unmarshal([]byte(e.Detail), &d)
		si := signIn{At: e.TS, IP: textutil.Line(e.IP, 64), UA: textutil.Line(d.UA, maxSignInUA), Method: textutil.Line(d.Method, 16)}
		if cur < 0 && d.Session == mark {
			cur, si.Current = i, true
		}
		list = append(list, si)
	}
	out := signInsResponse{Recent: list}
	if len(out.Recent) > recentSignIns {
		out.Recent = out.Recent[:recentSignIns]
	}
	// The previous sign-in: the one before this session's, or (for a
	// session from before sign-ins were marked) the newest one older than
	// the session.
	prev := -1
	if cur >= 0 {
		prev = cur + 1
	} else {
		for i, e := range evs {
			if e.TS < p.session.CreatedAt {
				prev = i
				break
			}
		}
	}
	after := p.user.CreatedAt
	if prev >= 0 && prev < len(list) {
		pv := list[prev]
		pv.Current = false
		out.Previous = &pv
		after = pv.At
	}
	if out.FailedSince, err = s.store.CountFailedSignIns(r.Context(), p.user.Email, after); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
