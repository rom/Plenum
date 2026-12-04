package server

// LTI 1.3 launches (1EdTech security framework, OIDC third-party login).
//
//  1. The platform sends the browser to /lti/login (GET or POST) with iss,
//     login_hint, target_link_uri and lti_message_hint. Plenum finds the
//     registration, stores a login state (nonce and the hints) for ten
//     minutes, sets a cookie that binds the state to this browser
//     (SameSite=None; Secure; Partitioned; HttpOnly, path /lti/: the launch
//     arrives cross-site, usually inside an iframe) and redirects to the
//     platform's authorization endpoint.
//  2. The platform posts the signed id_token and the state to /lti/launch.
//     Plenum checks that the cookie names the same state, consumes the
//     state (one use), validates the id_token (internal/lti: signature with
//     the platform's JWKS, iss, aud, azp, exp, iat, nonce, deployment,
//     message type, version) and records the nonce as used.
//  3. Plenum resolves the launch (instructor account, learner pseudonym,
//     resource link → presentation) and redirects to the web app at
//     /embed/lti with a signed, one-time, five-minute ticket in the URL
//     fragment (never sent to servers or in Referer headers).
//  4. The web app exchanges the ticket (POST /api/v1/lti/session). A
//     learner gets a participant token and joins; an instructor gets a
//     context token for the views that work inside the iframe (choosing
//     the presentation, deep linking) and a button that opens Plenum in a
//     new window, where a second one-time ticket starts an ordinary
//     operator session (first-party cookie).
//
// When the browser blocks the state cookie (third-party cookies off and
// no support for partitioned cookies) the launch cannot be bound to the
// browser; Plenum then shows a button that restarts the login in a new
// top-level window (/lti/relogin), where the cookie is first-party. The
// id_token of the blocked launch is discarded unread.

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/lti"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

const (
	ltiStateCookie = "plenum_lti_state"
	ltiCookiePath  = "/lti/"
	ltiStateTTL    = 10 * time.Minute
	ltiViewPath    = "/embed/lti"
	ltiContextHdr  = "X-LTI-Context"
	// Custom parameters Plenum puts on links it creates by deep linking.
	ltiCustomLink   = "plenum_link"
	ltiCustomGraded = "plenum_graded"
	// Launch roles of a ticket.
	ltiRoleLearner    = "learner"
	ltiRoleInstructor = "instructor"
	ltiRoleDeepLink   = "deeplink"
	// Synthetic e-mail domain of accounts whose e-mail is not kept.
	ltiNoEmailDomain = "lti.invalid"
)

// ltiLoginState is kept in lti_states between login and launch.
type ltiLoginState struct {
	Platform    string `json:"p"`
	Nonce       string `json:"n"`
	LoginHint   string `json:"lh"`
	MessageHint string `json:"mh,omitempty"`
	Target      string `json:"t"`
}

// ltiFail sends the browser to the LTI view with an error code.
func (s *Server) ltiFail(w http.ResponseWriter, r *http.Request, code string, err error) {
	if err != nil {
		s.log.Warn("lti launch failed", "reason", code, "err", err)
	}
	http.Redirect(w, r, ltiViewPath+"#error="+url.QueryEscape(code), http.StatusSeeOther)
}

// ltiParseForm reads a bounded form (query and body).
func ltiParseForm(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
	return r.ParseForm()
}

func (s *Server) handleLTILogin(w http.ResponseWriter, r *http.Request) {
	if s.d().lti == nil {
		http.NotFound(w, r)
		return
	}
	if !s.ltiLimit(w, r) {
		return
	}
	if err := ltiParseForm(w, r); err != nil {
		s.ltiFail(w, r, "login", err)
		return
	}
	req, err := lti.ParseLogin(r.Form)
	if err != nil {
		s.ltiFail(w, r, "login", err)
		return
	}
	p, err := s.store.FindLTIPlatform(r.Context(), req.Issuer, req.ClientID)
	if err != nil || !p.Enabled {
		s.ltiFail(w, r, "platform", errors.New("unknown or disabled platform"))
		return
	}
	if req.DeploymentID != "" && !slices.Contains(p.Deployments, req.DeploymentID) {
		s.ltiFail(w, r, "deployment", errors.New("unknown deployment"))
		return
	}
	if lti.Origin(req.TargetLinkURI) != lti.Origin(s.cfg().Server.PublicURL) {
		s.ltiFail(w, r, "login", errors.New("target_link_uri is not this tool"))
		return
	}
	s.ltiStartLogin(w, r, p, ltiLoginState{Platform: p.ID, LoginHint: req.LoginHint, MessageHint: req.MessageHint, Target: req.TargetLinkURI})
}

// ltiStartLogin stores a new login state, binds it to the browser and
// redirects to the platform.
func (s *Server) ltiStartLogin(w http.ResponseWriter, r *http.Request, p *store.LTIPlatform, st ltiLoginState) {
	id := auth.RandomToken(18)
	st.Nonce = auth.RandomToken(18)
	if err := s.store.PutLTIState(r.Context(), id, st, s.now().Add(ltiStateTTL).UnixMilli()); err != nil {
		s.ltiFail(w, r, "login", err)
		return
	}
	u, err := lti.AuthRequestURL(p.AuthURL, p.ClientID, s.publicPath("/lti/launch"), st.LoginHint, st.MessageHint, id, st.Nonce)
	if err != nil {
		s.ltiFail(w, r, "platform", err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: ltiStateCookie, Value: s.d().lti.signer.Sign("st~" + id), Path: ltiCookiePath,
		MaxAge: int(ltiStateTTL.Seconds()), HttpOnly: true, Secure: true, SameSite: http.SameSiteNoneMode, Partitioned: true})
	http.Redirect(w, r, u, http.StatusFound)
}

// ltiCookieState returns the state id the browser's cookie is bound to.
func (s *Server) ltiCookieState(r *http.Request) (string, bool) {
	c, err := r.Cookie(ltiStateCookie)
	if err != nil {
		return "", false
	}
	v, err := s.d().lti.signer.Verify(c.Value)
	if err != nil {
		return "", false
	}
	return strings.CutPrefix(v, "st~")
}

// handleLTIRelogin restarts a login whose state cookie was blocked, in a
// new top-level window.
func (s *Server) handleLTIRelogin(w http.ResponseWriter, r *http.Request) {
	if s.d().lti == nil {
		http.NotFound(w, r)
		return
	}
	if !s.ltiLimit(w, r) {
		return
	}
	t, err := s.ltiOpen(r.Context(), r.URL.Query().Get("t"), ltiKindRelogin, true)
	if err != nil {
		s.ltiFail(w, r, "state", err)
		return
	}
	var st ltiLoginState
	if err := s.store.TakeLTIState(r.Context(), t.S, s.now().UnixMilli(), &st); err != nil {
		s.ltiFail(w, r, "state", err)
		return
	}
	p, err := s.store.GetLTIPlatform(r.Context(), st.Platform)
	if err != nil || !p.Enabled {
		s.ltiFail(w, r, "platform", err)
		return
	}
	s.ltiStartLogin(w, r, p, st)
}

func (s *Server) clearLTICookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: ltiStateCookie, Value: "", Path: ltiCookiePath, MaxAge: -1, HttpOnly: true,
		Secure: true, SameSite: http.SameSiteNoneMode, Partitioned: true})
}

// ltiPlatform is what id_token validation needs, with a cached key set.
func (s *Server) ltiPlatform(p *store.LTIPlatform) lti.Platform {
	key := p.ID + " " + p.JWKSURL
	s.d().lti.mu.Lock()
	ks, ok := s.d().lti.keysets[key]
	if !ok {
		ks = &lti.KeySet{URL: p.JWKSURL, Client: s.d().lti.http, Now: s.now}
		s.d().lti.keysets[key] = ks
	}
	s.d().lti.mu.Unlock()
	return lti.Platform{Issuer: p.Issuer, ClientID: p.ClientID, Deployments: p.Deployments, Keys: ks}
}

func (s *Server) handleLTILaunch(w http.ResponseWriter, r *http.Request) {
	if s.d().lti == nil {
		http.NotFound(w, r)
		return
	}
	if !s.ltiLimit(w, r) {
		return
	}
	if err := ltiParseForm(w, r); err != nil {
		s.ltiFail(w, r, "launch", err)
		return
	}
	if e := r.PostForm.Get("error"); e != "" {
		s.ltiFail(w, r, "denied", errors.New(textutil.Line(e+": "+r.PostForm.Get("error_description"), 200)))
		return
	}
	stateID, raw := r.PostForm.Get("state"), r.PostForm.Get("id_token")
	if stateID == "" || len(stateID) > 64 || raw == "" {
		s.ltiFail(w, r, "launch", errors.New("missing state or id_token"))
		return
	}
	now := s.now()
	bound, ok := s.ltiCookieState(r)
	if !ok {
		// The cookie did not come back: third-party cookies are blocked.
		// Offer to restart in a new window if the state is genuine.
		var st ltiLoginState
		if err := s.store.GetLTIState(r.Context(), stateID, now.UnixMilli(), &st); err != nil {
			s.ltiFail(w, r, "state", err)
			return
		}
		t := s.ltiSeal(ltiTicket{K: ltiKindRelogin, I: model.NewID(), S: stateID}, ltiStateTTL)
		http.Redirect(w, r, ltiViewPath+"#relogin="+url.QueryEscape(t), http.StatusSeeOther)
		return
	}
	if bound != stateID {
		s.ltiFail(w, r, "state", errors.New("state does not match this browser"))
		return
	}
	s.clearLTICookie(w)
	var st ltiLoginState
	if err := s.store.TakeLTIState(r.Context(), stateID, now.UnixMilli(), &st); err != nil {
		s.ltiFail(w, r, "state", err)
		return
	}
	p, err := s.store.GetLTIPlatform(r.Context(), st.Platform)
	if err != nil || !p.Enabled {
		s.ltiFail(w, r, "platform", err)
		return
	}
	l, err := lti.Validate(r.Context(), s.ltiPlatform(p), raw, st.Nonce, now)
	if err != nil {
		s.audit(r.Context(), r, "lti:"+p.Name, "lti.launch", "lti_platform", p.ID, "failure", map[string]any{"reason": ltiReason(err)})
		s.ltiFail(w, r, "token", err)
		return
	}
	// Replay protection: a nonce is accepted once (the state is single
	// use as well).
	if err := s.store.UseLTIOnce(r.Context(), onceID("n:", l.Issuer+"|"+l.Nonce), now.Add(lti.MaxTokenAge+ltiStateTTL).UnixMilli()); err != nil {
		s.audit(r.Context(), r, "lti:"+p.Name, "lti.launch", "lti_platform", p.ID, "failure", map[string]any{"reason": "replay"})
		s.ltiFail(w, r, "replay", err)
		return
	}
	var t ltiTicket
	var code string
	switch l.MessageType {
	case lti.MsgDeepLinking:
		t, code, err = s.ltiDeepLinkLaunch(r, p, l)
	default:
		t, code, err = s.ltiResourceLaunch(r, p, l)
	}
	if code != "" {
		s.ltiFail(w, r, code, err)
		return
	}
	t.K, t.I, t.P = ltiKindLaunch, model.NewID(), p.ID
	http.Redirect(w, r, ltiViewPath+"#t="+url.QueryEscape(s.ltiSeal(t, ltiLaunchTTL)), http.StatusSeeOther)
}

// ltiReason names a validation failure for the audit log.
func ltiReason(err error) string {
	for _, e := range []struct {
		err  error
		name string
	}{{lti.ErrSignature, "signature"}, {lti.ErrNonce, "nonce"}, {lti.ErrDeployment, "deployment"},
		{lti.ErrMessageType, "message_type"}, {lti.ErrVersion, "version"}, {lti.ErrClaims, "claims"}} {
		if errors.Is(err, e.err) {
			return e.name
		}
	}
	return "token"
}

// ltiLinkID derives the id of a resource link (stable per platform,
// deployment and resource link id).
func (s *Server) ltiLinkID(platformID, deployment, resourceLink string) string {
	return s.d().lti.subject.Pseudonym("link", platformID, deployment, resourceLink)
}

// ltiLinkPresentation verifies the plenum_link custom parameter of a
// deep-linked resource link and returns its presentation.
func (s *Server) ltiLinkPresentation(platformID, v string) string {
	payload, err := s.d().lti.signer.Verify(v)
	if err != nil {
		return ""
	}
	parts := strings.Split(payload, "~")
	if len(parts) != 3 || parts[0] != "dl" || parts[2] != platformID || !model.ValidID(parts[1]) {
		return ""
	}
	return parts[1]
}

// ltiResourceLaunch handles an LtiResourceLinkRequest.
func (s *Server) ltiResourceLaunch(r *http.Request, p *store.LTIPlatform, l *lti.Launch) (ltiTicket, string, error) {
	ctx := r.Context()
	link, err := s.store.GetLTILink(ctx, s.ltiLinkID(p.ID, l.DeploymentID, l.ResourceLink.ID))
	if errors.Is(err, store.ErrNotFound) {
		link = &store.LTILink{ID: s.ltiLinkID(p.ID, l.DeploymentID, l.ResourceLink.ID), PlatformID: p.ID,
			DeploymentID: l.DeploymentID, ResourceLinkID: l.ResourceLink.ID}
	} else if err != nil {
		return ltiTicket{}, "launch", err
	}
	if link.PresentationID == "" {
		if pres := s.ltiLinkPresentation(p.ID, l.Custom[ltiCustomLink]); pres != "" {
			link.PresentationID = pres
			link.Gradable = l.Custom[ltiCustomGraded] == "1"
		}
	}
	link.ContextID, link.ContextTitle = l.Context.ID, textutil.Line(l.Context.Title, 200)
	link.Title = textutil.Line(l.ResourceLink.Title, 200)
	if l.AGS != nil {
		link.LineItemsURL, link.AGSScopes = l.AGS.LineItems, l.AGS.Scope
		if l.AGS.LineItem != "" {
			link.LineItemURL, link.Gradable = l.AGS.LineItem, true
		}
	} else {
		link.LineItemsURL, link.AGSScopes = "", nil
	}
	if l.NRPS != nil {
		link.NRPSURL = l.NRPS.ContextMembershipsURL
	}
	var pres *model.Presentation
	if link.PresentationID != "" {
		if pres, err = s.store.GetPresentation(ctx, link.PresentationID); err != nil || pres.Archived {
			link.PresentationID, pres = "", nil // deleted or archived: choose again
		}
	}
	if err := s.store.PutLTILink(ctx, link); err != nil {
		return ltiTicket{}, "launch", err
	}
	detail := map[string]any{"platform": p.Name, "context": l.Context.ID, "link": link.ID, "message": l.MessageType}
	if l.IsInstructor() {
		u, code, err := s.ltiInstructor(r, p, l)
		if code != "" {
			return ltiTicket{}, code, err
		}
		t := ltiTicket{R: ltiRoleInstructor, U: u.ID, L: link.ID}
		if pres != nil {
			t.Pres = pres.ID
			s.ltiGrantInstructor(r, p, u, pres)
		}
		detail["role"] = ltiRoleInstructor
		s.audit(ctx, r, u.Email, "lti.launch", "presentation", t.Pres, "success", detail)
		return t, "", nil
	}
	if pres == nil {
		return ltiTicket{}, "not_ready", errors.New("the link has no presentation yet")
	}
	pid := s.partPseudo.Pseudonym("lti", pres.ID, l.Issuer, l.Subject)
	learner := &store.LTILearner{LinkID: link.ID, ParticipantID: pid, PresentationID: pres.ID, PlatformID: p.ID, UserSub: l.Subject}
	if p.StorePII {
		learner.Name, learner.Email = textutil.Line(l.Name, 120), textutil.Line(store.NormalizeEmail(l.Email), 320)
	}
	if err := s.store.TouchLTILearner(ctx, learner); err != nil {
		return ltiTicket{}, "launch", err
	}
	return ltiTicket{R: ltiRoleLearner, Pres: pres.ID, Pid: pid, L: link.ID}, "", nil
}

// ltiDeepLinkLaunch handles an LtiDeepLinkingRequest (instructors only).
func (s *Server) ltiDeepLinkLaunch(r *http.Request, p *store.LTIPlatform, l *lti.Launch) (ltiTicket, string, error) {
	if !l.IsInstructor() {
		return ltiTicket{}, "role", errors.New("deep linking needs an instructor role")
	}
	if !l.DeepLink.Accepts(lti.TypeResourceLink) {
		return ltiTicket{}, "unsupported", errors.New("the platform does not accept resource links")
	}
	ret, err := s.ltiURL("deep_link_return_url", l.DeepLink.ReturnURL, true)
	if err != nil {
		return ltiTicket{}, "launch", err
	}
	if !slices.Contains(s.ltiOrigins(r.Context()), lti.Origin(ret)) {
		return ltiTicket{}, "return_origin", errors.New("the deep linking return URL is not on a registered origin")
	}
	u, code, err := s.ltiInstructor(r, p, l)
	if code != "" {
		return ltiTicket{}, code, err
	}
	s.audit(r.Context(), r, u.Email, "lti.launch", "lti_platform", p.ID, "success",
		map[string]any{"platform": p.Name, "context": l.Context.ID, "message": l.MessageType, "role": ltiRoleInstructor})
	return ltiTicket{R: ltiRoleDeepLink, U: u.ID, DL: &ltiDL{ReturnURL: ret, Data: l.DeepLink.Data, Deployment: l.DeploymentID,
		LineItem: l.DeepLink.AcceptLineItem}}, "", nil
}

// ltiInstructor finds or provisions the operator account of an
// instructor. An LTI identity is linked to an account once (platform +
// hashed subject); after that the e-mail address plays no role. The first
// launch links to an existing account with the same e-mail only when both
// the registration (link_by_email) and the SSO rules (auth.oidc.
// link_by_email) allow it, and never to an administrator or a disabled
// account. Otherwise a presenter account is created in the platform's
// unit. Without store_pii the account gets a synthetic address and a
// generic name.
func (s *Server) ltiInstructor(r *http.Request, p *store.LTIPlatform, l *lti.Launch) (*store.User, string, error) {
	ctx := r.Context()
	subject := s.d().lti.subject.Pseudonym("sub", p.ID, l.Subject)
	uid, err := s.store.GetLTIAccount(ctx, p.ID, subject)
	if err == nil {
		u, err := s.store.GetUser(ctx, uid)
		if err != nil {
			return nil, "account", err
		}
		if u.Disabled {
			return nil, "account_disabled", errors.New("account disabled")
		}
		return u, "", nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, "account", err
	}
	email := store.NormalizeEmail(l.Email)
	if !strings.Contains(email, "@") || len(email) > 320 {
		email = ""
	}
	if email != "" {
		existing, err := s.store.GetUserByEmail(ctx, email)
		switch {
		case err == nil:
			if !p.LinkByEmail || !s.cfg().Auth.OIDC.LinkByEmail || existing.Role == auth.RoleAdmin || existing.Disabled {
				s.audit(ctx, r, "lti:"+p.Name, "lti.account_link", "user", existing.ID, "denied", map[string]any{"platform": p.Name})
				return nil, "account_exists", errors.New("an account with this e-mail exists and may not be linked")
			}
			if err := s.store.PutLTIAccount(ctx, p.ID, subject, existing.ID); err != nil {
				return nil, "account", err
			}
			s.audit(ctx, r, existing.Email, "lti.account_link", "user", existing.ID, "success", map[string]any{"platform": p.Name})
			return existing, "", nil
		case !errors.Is(err, store.ErrNotFound):
			return nil, "account", err
		}
	}
	u := &store.User{ID: model.NewID(), Role: auth.RolePresenter}
	if p.StorePII && email != "" {
		u.Email, u.Name = email, textutil.Line(l.Name, 120)
	} else {
		u.Email = "lti-" + strings.ToLower(subject) + "@" + ltiNoEmailDomain
	}
	if u.Name == "" {
		u.Name = textutil.Line("Instructor ("+p.Name+")", 120)
	}
	if err := s.store.CreateUser(ctx, u); err != nil {
		return nil, "account", err
	}
	if p.UnitID != "" {
		if err := s.store.SetUserUnit(ctx, u.ID, p.UnitID); err != nil {
			s.log.Warn("lti: unit assignment failed", "err", err)
		}
	}
	if err := s.store.PutLTIAccount(ctx, p.ID, subject, u.ID); err != nil {
		return nil, "account", err
	}
	s.audit(ctx, r, u.Email, "lti.account_create", "user", u.ID, "success", map[string]any{"platform": p.Name, "unit": p.UnitID})
	return u, "", nil
}

// ltiGrantInstructor gives a course instructor the platform's share role
// on a linked presentation they cannot present yet (never downgrading).
func (s *Server) ltiGrantInstructor(r *http.Request, p *store.LTIPlatform, u *store.User, pres *model.Presentation) {
	role := p.InstructorAccess
	if role == store.LTIAccessNone || role == "" {
		return
	}
	ctx := r.Context()
	sub, err := s.subjectFor(ctx, u, pres)
	if err != nil || auth.Allowed(sub, auth.ActPresent) || (role == auth.ShareViewer && auth.Allowed(sub, auth.ActRead)) {
		return
	}
	if auth.StrongestShare(sub.Share, role) == sub.Share {
		return
	}
	if _, err := s.store.PutGrant(ctx, &store.Grant{PresentationID: pres.ID, UserID: u.ID, Role: role, GrantedBy: "lti:" + p.ID}); err != nil {
		s.log.Warn("lti: grant failed", "err", err)
		return
	}
	s.audit(ctx, r, u.Email, "lti.grant", "presentation", pres.ID, "success", map[string]any{"platform": p.Name, "role": role, "user": u.ID})
}

// ---- web app API (tickets and context tokens; no cookies) ----

type ltiPresentationRef struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Code  string `json:"code"`
	// Quiz is the number of visible quiz questions, MaxPoints their
	// points (what grades are out of).
	Quiz      int `json:"quiz"`
	MaxPoints int `json:"max_points"`
}

func ltiRef(p *model.Presentation) *ltiPresentationRef {
	ref := &ltiPresentationRef{ID: p.ID, Title: p.Title, Code: p.Code}
	for _, sl := range p.Slides {
		if sl.Type == model.Quiz && !sl.Hidden && sl.Points > 0 {
			ref.Quiz++
			ref.MaxPoints += sl.Points
		}
	}
	return ref
}

type ltiSessionResponse struct {
	Role         string              `json:"role"`
	Platform     string              `json:"platform"`
	Presentation *ltiPresentationRef `json:"presentation"`
	// Learners: the participant token and id for the presentation.
	ParticipantToken string `json:"participant_token,omitempty"`
	Participant      string `json:"participant,omitempty"`
	// Instructors: the context token (X-LTI-Context) and who they are.
	Context string `json:"context,omitempty"`
	User    string `json:"user,omitempty"`
	// Deep linking: whether the platform takes a gradebook column.
	AcceptLineItem bool `json:"accept_lineitem,omitempty"`
}

// handleLTISession exchanges a launch ticket (once).
func (s *Server) handleLTISession(w http.ResponseWriter, r *http.Request) {
	if !s.ltiEnabled(w) || !s.ltiLimit(w, r) {
		return
	}
	if !s.sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "csrf", "invalid request origin")
		return
	}
	var in struct {
		Ticket string `json:"ticket"`
	}
	if err := decode(w, r, 16<<10, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	t, err := s.ltiOpen(r.Context(), in.Ticket, ltiKindLaunch, true)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "lti_expired", "this launch has expired; open the activity again from your course")
		return
	}
	p, err := s.store.GetLTIPlatform(r.Context(), t.P)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := ltiSessionResponse{Role: t.R, Platform: p.Name}
	if t.Pres != "" {
		pres, err := s.store.GetPresentation(r.Context(), t.Pres)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		out.Presentation = ltiRef(pres)
	}
	switch t.R {
	case ltiRoleLearner:
		out.ParticipantToken, out.Participant = s.ltiPart.Sign(t.Pres+":"+t.Pid), t.Pid
	default:
		u, err := s.store.GetUser(r.Context(), t.U)
		if err != nil || u.Disabled {
			writeErr(w, http.StatusForbidden, "account_disabled", "this account is disabled")
			return
		}
		out.User = u.Name
		ct := ltiTicket{K: ltiKindContext, R: t.R, P: t.P, U: t.U, Pres: t.Pres, L: t.L, DL: t.DL}
		out.Context = s.ltiSeal(ct, ltiContextTTL)
		if t.DL != nil {
			out.AcceptLineItem = t.DL.LineItem
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// ltiCtx is an authenticated instructor context (X-LTI-Context).
type ltiCtx struct {
	t    *ltiTicket
	user *store.User
	p    *store.LTIPlatform
}

func (s *Server) withLTIContext(h func(http.ResponseWriter, *http.Request, *ltiCtx)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.ltiEnabled(w) {
			return
		}
		if r.Method != http.MethodGet && !s.sameOrigin(r) {
			writeErr(w, http.StatusForbidden, "csrf", "invalid request origin")
			return
		}
		t, err := s.ltiOpen(r.Context(), r.Header.Get(ltiContextHdr), ltiKindContext, false)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "lti_expired", "this launch has expired; open the activity again from your course")
			return
		}
		u, err := s.store.GetUser(r.Context(), t.U)
		if err != nil || u.Disabled {
			writeErr(w, http.StatusForbidden, "account_disabled", "this account is disabled")
			return
		}
		p, err := s.store.GetLTIPlatform(r.Context(), t.P)
		if err != nil || !p.Enabled {
			writeErr(w, http.StatusForbidden, "platform_disabled", "this LMS is no longer registered")
			return
		}
		h(w, r, &ltiCtx{t: t, user: u, p: p})
	}
}

// ltiPresentable loads a presentation the context's user may present.
func (s *Server) ltiPresentable(ctx context.Context, u *store.User, id string) (*model.Presentation, error) {
	if !model.ValidID(id) {
		return nil, store.ErrNotFound
	}
	p, err := s.store.GetPresentation(ctx, id)
	if err != nil || p.Archived {
		return nil, store.ErrNotFound
	}
	sub, err := s.subjectFor(ctx, u, p)
	if err != nil {
		return nil, err
	}
	if !auth.Allowed(sub, auth.ActPresent) {
		return nil, store.ErrNotFound
	}
	return p, nil
}

// handleLTIPresentations lists what an instructor can link: their own
// presentations and those shared with them that they may present.
//
// The content catalogue (quizzes published for reuse) is a natural second
// source here once it exists: list its entries next to these, and link a
// chosen entry by copying it into the instructor's presentations first.
func (s *Server) handleLTIPresentations(w http.ResponseWriter, r *http.Request, c *ltiCtx) {
	ctx := r.Context()
	own, err := s.store.ListPresentations(ctx, c.user.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := []*ltiPresentationRef{}
	seen := map[string]bool{}
	for _, p := range own {
		if !p.Archived {
			seen[p.ID] = true
			out = append(out, ltiRef(p))
		}
	}
	shared, err := s.store.ListSharedWith(ctx, c.user.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	viaGroups, err := s.store.ListSharedViaGroups(ctx, c.user.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for _, sp := range append(shared, viaGroups...) {
		if seen[sp.ID] || sp.Archived {
			continue
		}
		if p, err := s.ltiPresentable(ctx, c.user, sp.ID); err == nil {
			seen[p.ID] = true
			out = append(out, ltiRef(p))
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// handleLTIBind links an unbound resource link to a presentation.
func (s *Server) handleLTIBind(w http.ResponseWriter, r *http.Request, c *ltiCtx) {
	if c.t.R != ltiRoleInstructor || c.t.L == "" {
		writeErr(w, http.StatusForbidden, "forbidden", "only instructors can choose the presentation")
		return
	}
	var in struct {
		PresentationID string `json:"presentation_id"`
		Gradable       bool   `json:"gradable"`
	}
	if err := decode(w, r, 4096, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	pres, err := s.ltiPresentable(r.Context(), c.user, in.PresentationID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	link, err := s.store.GetLTILink(r.Context(), c.t.L)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	link.PresentationID = pres.ID
	link.Gradable = link.Gradable || in.Gradable
	if err := s.store.PutLTILink(r.Context(), link); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, c.user.Email, "lti.link", "presentation", pres.ID, "success",
		map[string]any{"platform": c.p.Name, "link": link.ID, "gradable": link.Gradable})
	t := *c.t
	t.Pres = pres.ID
	writeJSON(w, http.StatusOK, map[string]any{"context": s.ltiSeal(t, ltiContextTTL), "presentation": ltiRef(pres)})
}

// handleLTIDeepLink builds the signed deep linking response for the
// chosen presentation. The browser posts it to the platform.
func (s *Server) handleLTIDeepLink(w http.ResponseWriter, r *http.Request, c *ltiCtx) {
	if c.t.R != ltiRoleDeepLink || c.t.DL == nil {
		writeErr(w, http.StatusForbidden, "forbidden", "not a deep linking request")
		return
	}
	var in struct {
		PresentationID string `json:"presentation_id"`
		Gradable       bool   `json:"gradable"`
		Title          string `json:"title"`
	}
	if err := decode(w, r, 4096, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	pres, err := s.ltiPresentable(r.Context(), c.user, in.PresentationID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ref := ltiRef(pres)
	title := textutil.Line(in.Title, 200)
	if title == "" {
		title = textutil.Line(pres.Title, 200)
	}
	item := lti.ContentItem{Type: lti.TypeResourceLink, Title: title, URL: s.publicPath("/lti/launch"),
		Custom: map[string]string{ltiCustomLink: s.d().lti.signer.Sign("dl~" + pres.ID + "~" + c.p.ID)}}
	if in.Gradable {
		if ref.MaxPoints == 0 {
			writeErr(w, http.StatusConflict, "no_quiz", "this presentation has no quiz questions to grade")
			return
		}
		item.Custom[ltiCustomGraded] = "1"
		if c.t.DL.LineItem {
			item.LineItem = &lti.ContentLineItem{Label: title, ScoreMaximum: float64(ref.MaxPoints), ResourceID: pres.ID, Tag: "plenum"}
		}
	}
	key, err := s.ltiActiveKey(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	jwt, err := lti.DeepLinkResponse(key, c.p.Issuer, c.p.ClientID, c.t.DL.Deployment, c.t.DL.Data, "", []lti.ContentItem{item}, s.now())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, c.user.Email, "lti.deeplink", "presentation", pres.ID, "success",
		map[string]any{"platform": c.p.Name, "gradable": in.Gradable})
	writeJSON(w, http.StatusOK, map[string]string{"return_url": c.t.DL.ReturnURL, "jwt": jwt})
}

// handleLTIHandoff issues a one-time ticket that signs the instructor in
// when opened in a new (top-level) window.
func (s *Server) handleLTIHandoff(w http.ResponseWriter, r *http.Request, c *ltiCtx) {
	if c.t.R != ltiRoleInstructor {
		writeErr(w, http.StatusForbidden, "forbidden", "only instructors can open Plenum")
		return
	}
	t := s.ltiSeal(ltiTicket{K: ltiKindHandoff, I: model.NewID(), P: c.t.P, U: c.user.ID, Pres: c.t.Pres}, ltiHandoffTTL)
	writeJSON(w, http.StatusOK, map[string]string{"url": ltiViewPath + "#h=" + url.QueryEscape(t)})
}

// handleLTISignin consumes a hand-off ticket and starts an operator
// session (first-party cookie, so only in a top-level window).
func (s *Server) handleLTISignin(w http.ResponseWriter, r *http.Request) {
	if !s.ltiEnabled(w) || !s.ltiLimit(w, r) {
		return
	}
	if !s.sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "csrf", "invalid request origin")
		return
	}
	var in struct {
		Ticket string `json:"ticket"`
	}
	if err := decode(w, r, 16<<10, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	t, err := s.ltiOpen(r.Context(), in.Ticket, ltiKindHandoff, true)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "lti_expired", "this link has expired; open the activity again from your course")
		return
	}
	u, err := s.store.GetUser(r.Context(), t.U)
	if err != nil || u.Disabled {
		writeErr(w, http.StatusForbidden, "account_disabled", "this account is disabled")
		return
	}
	if _, err := s.startSession(w, r, u, false); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, u.Email, "auth.login", "user", u.ID, "success", map[string]any{"method": "lti", "platform": t.P})
	next := "/dashboard"
	if t.Pres != "" {
		next = "/present/" + t.Pres
	}
	writeJSON(w, http.StatusOK, map[string]string{"redirect": next})
}

// ---- learner participant tokens ----

// verifyLTIParticipant checks a participant token issued to an LTI
// learner for a presentation.
func (s *Server) verifyLTIParticipant(tok, presID string) (string, bool) {
	payload, err := s.ltiPart.Verify(tok)
	if err != nil {
		return "", false
	}
	pres, pid, ok := strings.Cut(payload, ":")
	if !ok || pres != presID || !model.ValidID(pid) {
		return "", false
	}
	return pid, true
}

// ltiGate enforces participant_access "lti": the request's participant
// token must have been issued by an LTI launch.
func (s *Server) ltiGate(w http.ResponseWriter, tok, presID, pid string) bool {
	lpid, ok := s.verifyLTIParticipant(tok, presID)
	if !ok || (pid != "" && lpid != pid) {
		writeErr(w, http.StatusForbidden, "lti_required", "open this activity from your course in the learning platform")
		return false
	}
	return true
}
