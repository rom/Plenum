package server

// Exam mode: participant sign-in for presentations whose settings say
// participant_access "sso". This is the one exception to "participants
// never log in", and it is opt-in per presentation.
//
//  1. The join page asks GET /api/v1/access/{code}. For "sso" it explains
//     what will be shared before the participant continues.
//  2. GET /api/v1/participant/sso/start?code=… sets a signed, short-lived
//     state cookie (state, nonce, PKCE verifier, presentation) and
//     redirects to the identity provider.
//  3. The provider redirects to the normal OIDC callback; a participant
//     state cookie routes it here. No operator account or session is
//     created. The IdP subject is turned into a per-presentation pseudonym
//     (HMAC with a key derived from the master secret) and the domain and
//     group policy is applied. Only the pseudonym and whether the policy
//     admitted the person are stored (participant_sso); the e-mail address,
//     name, groups and subject are discarded with the request.
//  4. On success a signed, HttpOnly cookie scoped to that presentation is
//     set and the browser goes back to /j/<code>. Joining and every
//     participant request of that presentation require it; the
//     participant id is the pseudonym, so rejoining keeps one answer set
//     per person.

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

const (
	partStateCookie  = "plenum_poidc"      // sign-in state (path /api/v1/auth/oidc)
	partCookiePrefix = "plenum_psso_"      // + presentation id (path /api/v1)
	partStateTTL     = 10 * time.Minute    // like the operator flow
	partDefaultTTL   = 8 * time.Hour       // default participant sign-in lifetime
	partStatePrefix  = "s"                 // payload kinds signed by partSSO
	partCookieKind   = "p"                 //
	partSep          = "~"                 //
	partReturnPrefix = "/j/"               // where the browser goes back to
	partErrDenied    = "denied"            // ?sso= values for the join page
	partErrFailed    = "failed"            //
	partOK           = "ok"                //
	partCookiePath   = "/api/v1"           //
	partStatePath    = "/api/v1/auth/oidc" //
)

func (s *Server) participantTTL() time.Duration {
	if d := s.cfg().Auth.OIDC.ParticipantTTL; d > 0 {
		return d
	}
	return partDefaultTTL
}

func (s *Server) participantGroupsClaim() string {
	o := s.cfg().Auth.OIDC
	switch {
	case o.ParticipantGroupsClaim != "":
		return o.ParticipantGroupsClaim
	case o.RoleClaim != "":
		return o.RoleClaim
	}
	return "groups"
}

// ssoParticipant returns the pseudonymous participant id from the signed
// participant cookie for presentation presID.
func (s *Server) ssoParticipant(r *http.Request, presID string) (string, bool) {
	c, err := r.Cookie(partCookiePrefix + presID)
	if err != nil || c.Value == "" {
		return "", false
	}
	payload, err := s.partSSO.Verify(c.Value)
	if err != nil {
		return "", false
	}
	parts := strings.Split(payload, partSep)
	if len(parts) != 4 || parts[0] != partCookieKind || parts[1] != presID || !model.ValidID(parts[2]) {
		return "", false
	}
	exp, err := strconv.ParseInt(parts[3], 10, 64)
	if err != nil || s.now().Unix() > exp {
		return "", false
	}
	return parts[2], true
}

// ssoGate applies a presentation's participant access policy to a
// participant request. For open presentations it returns pid unchanged.
// For "sso" presentations the signed participant cookie is required and
// its pseudonym is the participant id; with requireMatch the request's
// token must belong to that same pseudonym.
func (s *Server) ssoGate(w http.ResponseWriter, r *http.Request, p model.Presentation, pid string, requireMatch bool) (string, bool) {
	if p.Settings.AccessLTIRequired() {
		tok := r.Header.Get(participantHeader)
		if tok == "" {
			tok = r.URL.Query().Get("t")
		}
		return pid, s.ltiGate(w, tok, p.ID, pid)
	}
	if !p.Settings.AccessSSORequired() {
		return pid, true
	}
	if s.d().oidc == nil {
		writeErr(w, http.StatusForbidden, "sso_unavailable", "sign-in is required but single sign-on is not configured")
		return "", false
	}
	sso, ok := s.ssoParticipant(r, p.ID)
	if !ok || (requireMatch && sso != pid) {
		writeErr(w, http.StatusForbidden, "sso_required", "sign in to take part")
		return "", false
	}
	return sso, true
}

// accessInfo is what the join page shows before a participant signs in.
type accessInfo struct {
	ParticipantAccess string   `json:"participant_access"`
	Title             string   `json:"title,omitempty"`
	Provider          string   `json:"provider,omitempty"`
	Available         bool     `json:"available"`
	Domains           []string `json:"domains"`
	GroupsRequired    bool     `json:"groups_required"`
	SignedIn          bool     `json:"signed_in"`
	PrivacyURL        string   `json:"privacy_url,omitempty"`
}

// handleParticipantAccess tells the join page whether a presentation needs
// participant sign-in and what will be shared.
func (s *Server) handleParticipantAccess(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.audienceSession(w, r, r.PathValue("code"))
	if !ok {
		return
	}
	p := sess.Presentation()
	if !s.codeAdmits(r, p, "") {
		s.codeRefused(w, r)
		return
	}
	info := accessInfo{ParticipantAccess: model.AccessOpen, Domains: []string{}}
	if p.Settings.AccessLTIRequired() {
		info = accessInfo{ParticipantAccess: model.AccessLTI, Title: p.Title, Available: s.d().lti != nil, Domains: []string{},
			PrivacyURL: s.cfg().Branding.PrivacyURL}
	}
	if p.Settings.AccessSSORequired() {
		_, signed := s.ssoParticipant(r, p.ID)
		info = accessInfo{ParticipantAccess: model.AccessSSO, Title: p.Title, Available: s.d().oidc != nil,
			Domains: append([]string{}, p.Settings.AccessDomains...), GroupsRequired: len(p.Settings.AccessGroups) > 0,
			SignedIn: signed, PrivacyURL: s.cfg().Branding.PrivacyURL}
		if s.d().oidc != nil {
			info.Provider = s.d().oidc.Name()
		}
	}
	writeJSON(w, http.StatusOK, info)
}

// handleParticipantSSOStart begins a participant sign-in.
func (s *Server) handleParticipantSSOStart(w http.ResponseWriter, r *http.Request) {
	if s.d().lim.join != nil && !s.d().lim.join.Allow(s.clientIP(r)) {
		w.Header().Set("Retry-After", "5")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many people joining from your network, retrying…")
		return
	}
	ip := s.clientIP(r)
	if s.d().lim.codeMiss.Exhausted(ip) {
		w.Header().Set("Retry-After", "30")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many wrong codes, please wait a moment")
		return
	}
	sess, err := s.sessionByCode(r.Context(), r.URL.Query().Get("code"))
	if err != nil {
		if errors.Is(err, live.ErrNotFound) || errors.Is(err, store.ErrNotFound) {
			s.d().lim.codeMiss.Allow(ip)
		}
		s.fail(w, r, err)
		return
	}
	p := sess.Presentation()
	if !s.codeAdmits(r, p, "") {
		s.codeRefused(w, r)
		return
	}
	back := partReturnPrefix + url.PathEscape(p.Code)
	if !p.Settings.AccessSSORequired() {
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	if s.d().oidc == nil {
		http.Redirect(w, r, back+"?sso="+partErrFailed, http.StatusFound)
		return
	}
	state, nonce, verifier := auth.RandomToken(16), auth.RandomToken(16), auth.RandomToken(32)
	exp := s.now().Add(partStateTTL).Unix()
	payload := strings.Join([]string{partStatePrefix, state, nonce, verifier, strconv.FormatInt(exp, 10), p.ID}, partSep)
	http.SetCookie(w, &http.Cookie{Name: partStateCookie, Value: s.partSSO.Sign(payload), Path: partStatePath,
		MaxAge: int(partStateTTL.Seconds()), HttpOnly: true, Secure: s.cfg().Auth.CookieSecure, SameSite: http.SameSiteLaxMode})
	u, err := s.d().oidc.AuthURL(r.Context(), state, nonce, verifier)
	if err != nil {
		s.log.Error("participant sign-in: oidc start failed", "err", err)
		http.Redirect(w, r, back+"?sso="+partErrFailed, http.StatusFound)
		return
	}
	http.Redirect(w, r, u, http.StatusFound)
}

// participantSSOCallback handles the OIDC callback when it belongs to a
// participant sign-in (the participant state cookie matches the state
// parameter). It reports whether it handled the request.
func (s *Server) participantSSOCallback(w http.ResponseWriter, r *http.Request) bool {
	c, err := r.Cookie(partStateCookie)
	if err != nil || c.Value == "" {
		return false
	}
	payload, err := s.partSSO.Verify(c.Value)
	if err != nil {
		return false
	}
	parts := strings.Split(payload, partSep)
	if len(parts) != 6 || parts[0] != partStatePrefix || parts[1] != r.URL.Query().Get("state") {
		return false // not this flow (an operator sign-in in the same browser)
	}
	http.SetCookie(w, &http.Cookie{Name: partStateCookie, Value: "", Path: partStatePath, MaxAge: -1, HttpOnly: true,
		Secure: s.cfg().Auth.CookieSecure, SameSite: http.SameSiteLaxMode})
	nonce, verifier, presID := parts[2], parts[3], parts[5]
	p, err := s.store.GetPresentation(r.Context(), presID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return true
	}
	back := partReturnPrefix + url.PathEscape(p.Code)
	fail := func(reason string, err error) {
		s.log.Warn("participant sign-in failed", "reason", reason, "err", err)
		http.Redirect(w, r, back+"?sso="+partErrFailed, http.StatusFound)
	}
	exp, err := strconv.ParseInt(parts[4], 10, 64)
	if err != nil || s.now().Unix() > exp {
		fail("expired", err)
		return true
	}
	if e := r.URL.Query().Get("error"); e != "" {
		fail("denied_by_idp", errors.New(textutil.Line(e, 100)))
		return true
	}
	if !p.Settings.AccessSSORequired() {
		http.Redirect(w, r, back, http.StatusFound)
		return true
	}
	id, err := s.d().oidc.ParticipantExchange(r.Context(), r.URL.Query().Get("code"), verifier, nonce, s.participantGroupsClaim())
	if err != nil {
		fail("exchange", err)
		return true
	}
	pid := s.partPseudo.Pseudonym(p.ID, id.Subject)
	allowed := auth.ParticipantAllowed(id, p.Settings.AccessDomains, p.Settings.AccessGroups)
	if err := s.store.RecordParticipantSSO(r.Context(), p.ID, pid, allowed); err != nil {
		fail("store", err)
		return true
	}
	if !allowed {
		http.Redirect(w, r, back+"?sso="+partErrDenied, http.StatusFound)
		return true
	}
	ttl := s.participantTTL()
	val := s.partSSO.Sign(strings.Join([]string{partCookieKind, p.ID, pid, strconv.FormatInt(s.now().Add(ttl).Unix(), 10)}, partSep))
	http.SetCookie(w, &http.Cookie{Name: partCookiePrefix + p.ID, Value: val, Path: partCookiePath, MaxAge: int(ttl.Seconds()),
		HttpOnly: true, Secure: s.cfg().Auth.CookieSecure, SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, back+"?sso="+partOK, http.StatusFound)
	return true
}
