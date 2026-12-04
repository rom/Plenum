package server

// Signed-in Google Slides import (integrations.google). A presenter
// names a deck they can open in Google; Plenum sends them to Google's
// consent page (authorization code flow with PKCE), Google sends them
// back to the web app at /import/google with a code, and the web app
// posts the code here. Plenum then exchanges the code, exports the deck
// as PowerPoint through the Drive API and imports it like "Present in
// Plenum", and revokes the token.
//
//   - The state is random, stored hashed with the user and the login
//     session that started the flow (oauth_states), taken once and only
//     by that session, and expires after 10 minutes.
//   - The PKCE verifier is derived from the state with a key from the
//     master secret, so nothing secret is stored; Google sees only the
//     S256 challenge until the code is redeemed.
//   - The access token lives in memory for one request and is revoked
//     afterwards; no refresh token is asked for (access_type=online).
//   - The finish call is an ordinary authenticated, CSRF-protected API
//     call, so the session cookie (SameSite=Strict) never has to cross
//     sites and a forged callback cannot import into someone else's
//     account.

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/convert"
	"github.com/rom/plenum/internal/integrations"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

const (
	googleStatePurpose = "google_import"
	googleStateTTL     = 10 * time.Minute
	googleRedirectPath = "/import/google"
)

// googleImport is the configured import; nil when off.
type googleImport struct {
	client  *integrations.GoogleClient
	pkceKey []byte
}

func (s *Server) initGoogleImport(d *dynamic) {
	g := d.cfg.Integrations.Google
	if !g.Enabled() {
		return
	}
	m := hmac.New(sha256.New, s.secret)
	m.Write([]byte("plenum google-import pkce"))
	d.google = &googleImport{
		pkceKey: m.Sum(nil),
		client: &integrations.GoogleClient{
			ClientID: g.ClientID, ClientSecret: g.ClientSecret, Scope: g.ScopeURL(), RedirectURL: s.googleRedirectURL(),
			Fetcher: &integrations.Fetcher{AllowedHosts: integrations.GoogleHosts, MaxBytes: d.integ.fetcher.MaxBytes,
				Timeout: d.cfg.Integrations.PresentFrom.Timeout},
		},
	}
}

func (s *Server) googleRedirectURL() string {
	return strings.TrimRight(s.settings.boot.Server.PublicURL, "/") + googleRedirectPath
}

// verifier derives the PKCE code verifier of a state (43 characters of
// base64url, as RFC 7636 requires).
func (g *googleImport) verifier(state string) string {
	m := hmac.New(sha256.New, g.pkceKey)
	m.Write([]byte(state))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func stateID(state string) string {
	sum := sha256.Sum256([]byte("oauth-state|" + state))
	return hex.EncodeToString(sum[:])
}

type googleStateDoc struct {
	FileID   string `json:"file_id"`
	Language string `json:"language"`
}

// handleGoogleImportStart begins an import: it checks the link, stores
// the state and returns Google's consent page.
func (s *Server) handleGoogleImportStart(w http.ResponseWriter, r *http.Request) {
	if s.d().google == nil {
		writeErr(w, http.StatusNotFound, "not_configured", "importing with a Google account is not set up")
		return
	}
	var in struct {
		URL      string `json:"url"`
		Language string `json:"language"`
	}
	if err := decode(w, r, 4096, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	pr := principalFrom(r.Context())
	if s.d().integ.presentLim != nil && !s.d().integ.presentLim.Allow(pr.user.ID) {
		w.Header().Set("Retry-After", "10")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many imports, try again shortly")
		return
	}
	id, err := integrations.GoogleFileID(in.URL)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_url", "paste the link of a Google Slides presentation")
		return
	}
	lang := in.Language
	if !validLang(lang) {
		lang = ""
	}
	doc, _ := json.Marshal(googleStateDoc{FileID: id, Language: lang})
	state := auth.RandomToken(32)
	now := s.now()
	err = s.store.PutOAuthState(r.Context(), &store.OAuthState{ID: stateID(state), Purpose: googleStatePurpose, UserID: pr.user.ID,
		SessionID: pr.session.ID, Doc: doc, CreatedAt: now.UnixMilli(), ExpiresAt: now.Add(googleStateTTL).UnixMilli()})
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many imports are waiting for Google, try again shortly")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "google_import.start", "user", pr.user.ID, "success", map[string]any{"scope": s.cfg().Integrations.Google.Scope})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"auth_url": s.d().google.client.AuthCodeURL(state, s.d().google.verifier(state)),
		"expires_at": now.Add(googleStateTTL).UnixMilli()})
}

// handleGoogleImportFinish completes an import with the code Google sent
// back to /import/google.
func (s *Server) handleGoogleImportFinish(w http.ResponseWriter, r *http.Request) {
	if s.d().google == nil {
		writeErr(w, http.StatusNotFound, "not_configured", "importing with a Google account is not set up")
		return
	}
	var in struct {
		State string `json:"state"`
		Code  string `json:"code"`
		Error string `json:"error"`
	}
	if err := decode(w, r, 8192, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	pr := principalFrom(r.Context())
	deny := func(status int, code, msg, reason string) {
		s.audit(r.Context(), r, "", "google_import.finish", "user", pr.user.ID, "denied", map[string]any{"reason": reason})
		writeErr(w, status, code, msg)
	}
	if in.State == "" || len(in.State) > 128 || len(in.Code) > 2048 {
		deny(http.StatusBadRequest, "state_invalid", "this sign-in has expired or was already used; start the import again", "malformed")
		return
	}
	st, err := s.store.TakeOAuthState(r.Context(), stateID(in.State), googleStatePurpose, s.now().UnixMilli())
	if errors.Is(err, store.ErrNotFound) {
		deny(http.StatusBadRequest, "state_invalid", "this sign-in has expired or was already used; start the import again", "unknown_state")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// The state belongs to the session that started the flow; anyone else
	// (another account, or the same account signed in elsewhere) is
	// refused, and the state is gone either way.
	if st.UserID != pr.user.ID || !hmac.Equal([]byte(st.SessionID), []byte(pr.session.ID)) {
		deny(http.StatusBadRequest, "state_invalid", "this sign-in has expired or was already used; start the import again", "session_mismatch")
		return
	}
	if in.Error != "" || in.Code == "" {
		deny(http.StatusBadRequest, "google_denied", "Google did not give Plenum access; nothing was imported", "consent_"+textutil.Line(in.Error, 40))
		return
	}
	var doc googleStateDoc
	if err := json.Unmarshal(st.Doc, &doc); err != nil || doc.FileID == "" {
		deny(http.StatusBadRequest, "state_invalid", "this sign-in has expired or was already used; start the import again", "bad_state")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg().Integrations.PresentFrom.Timeout)
	defer cancel()
	g := s.d().google.client
	token, err := g.Exchange(ctx, in.Code, s.d().google.verifier(in.State))
	if err != nil {
		s.googleImportFailed(w, r, err)
		return
	}
	defer func() {
		// The token was for this import only.
		if err := g.Revoke(context.WithoutCancel(r.Context()), token); err != nil {
			s.log.Warn("google token revocation failed", "err", err)
		}
	}()
	file, data, err := g.ExportPPTX(ctx, token, doc.FileID)
	if err == nil && !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		err = errNotPPTX
	}
	var src []convert.SourceSlide
	if err == nil {
		if src, err = convert.ParsePPTX(data); err != nil {
			err = errNotPPTX
		}
	}
	if err != nil {
		s.googleImportFailed(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "google_import.fetch", "user", pr.user.ID, "success", map[string]any{"bytes": len(data)})
	lang := doc.Language
	if lang == "" {
		lang = "en"
	}
	s.createFromDeck(w, r, src, file.Name, lang, "presentation.google_import")
}

// googleImportFailed maps import errors to answers without anything
// Google sent.
func (s *Server) googleImportFailed(w http.ResponseWriter, r *http.Request, err error) {
	status, code, msg, outcome := http.StatusBadGateway, "fetch_failed", "Google could not be reached or did not send the presentation; try again", "failure"
	switch {
	case errors.Is(err, integrations.ErrGoogleToken):
		code, msg = "google_token", "Google did not accept the sign-in; start the import again"
	case errors.Is(err, integrations.ErrGoogleAccess):
		status, code, msg, outcome = http.StatusForbidden, "google_no_access", "Google did not let Plenum open this file with your account", "denied"
		if s.cfg().Integrations.Google.Scope == "drive.file" {
			msg = "Google lets Plenum open only presentations you open with Plenum from Google Drive (Open with, Plenum)"
		}
	case errors.Is(err, integrations.ErrNotSlides), errors.Is(err, errNotPPTX):
		status, code, msg, outcome = http.StatusUnprocessableEntity, "unsupported", "the file is not a Google Slides presentation", "denied"
	case errors.Is(err, integrations.ErrTooLarge):
		status, code, msg = http.StatusRequestEntityTooLarge, "too_large", "the presentation is too large"
	case errors.Is(err, integrations.ErrHost), errors.Is(err, integrations.ErrPrivate), errors.Is(err, integrations.ErrRedirects):
		status, code, msg, outcome = http.StatusForbidden, "host_not_allowed", "Google sent the file from an address Plenum does not download from", "denied"
	}
	uid := principalFrom(r.Context()).user.ID
	s.audit(r.Context(), r, "", "google_import.fetch", "user", uid, outcome, map[string]any{"reason": code})
	if outcome == "failure" || code == "google_token" {
		s.log.Warn("google import failed", "reason", code, "err", err)
	}
	writeErr(w, status, code, msg)
}
