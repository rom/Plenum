package server

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/qrcode"
)

// Embed links. A presenter creates an embed link for one presentation; the
// page that opens it (/embed#<token>, usually inside an iframe in
// PowerPoint, Teams or Zoom) shows the big screen of that presentation,
// read-only, until the link expires or is revoked.
//
// The token is "e1:<presentation>:<user>:<expiry>:<key>" signed with a
// purpose-bound HMAC key ("embed"), so remote tokens cannot be replayed as
// embed tokens or the other way round. <key> is the presentation's embed
// generation (stored with the live state, separate from the remote key):
// revoking rotates it. Every request re-checks that the issuing user still
// exists, is enabled and may present the presentation (auth.Allowed), and
// that embedding is enabled. The token travels in the URL fragment and in
// the X-Embed-Token header (no cookie, so CSRF does not apply); only the
// event stream and WebSocket, which cannot set headers, take it as a query
// parameter (never logged: the access log records paths only).
const (
	embedHeader  = "X-Embed-Token"
	embedVersion = "e1"
)

type embedCtx struct {
	pres *model.Presentation
	sess *live.Session // nil when src relays another node's session
	src  live.FrameSource
}

type embedLink struct {
	URL            string `json:"url"`
	Token          string `json:"token"`
	ExpiresAt      int64  `json:"expires_at"`
	Code           string `json:"code"`
	ParticipantURL string `json:"participant_url"`
}

func (s *Server) signEmbed(presID, userID, key string, exp time.Time) string {
	return s.embed.Sign(strings.Join([]string{embedVersion, presID, userID, strconv.FormatInt(exp.Unix(), 10), key}, ":"))
}

// parseEmbed checks the signature, format and expiry of a token.
func (s *Server) parseEmbed(tok string) (remoteClaims, bool) {
	payload, err := s.embed.Verify(tok)
	if err != nil {
		return remoteClaims{}, false
	}
	parts := strings.Split(payload, ":")
	if len(parts) != 5 || parts[0] != embedVersion || !model.ValidID(parts[1]) || !model.ValidID(parts[2]) || parts[4] == "" {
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

func (s *Server) verifyEmbed(ctx context.Context, tok string, relay bool) (*embedCtx, bool, error) {
	c, ok := s.parseEmbed(tok)
	if !ok {
		return nil, false, nil
	}
	u, err := s.store.GetUser(ctx, c.userID)
	if err != nil || u.Disabled {
		return nil, false, nil
	}
	p, err := s.store.GetPresentation(ctx, c.presID)
	if err != nil || p.Archived {
		return nil, false, nil
	}
	sub, err := s.subjectFor(ctx, u, p)
	if err != nil || !auth.Allowed(sub, auth.ActPresent) {
		return nil, false, nil
	}
	sess, err := s.live.Get(ctx, p.ID)
	if err != nil {
		src, retry := s.relayFor(ctx, p.ID, err, relay, func(st live.State) bool { return keyMatches(st.EmbedKey, c.key) })
		if src == nil {
			return nil, false, retry
		}
		return &embedCtx{pres: p, src: src}, true, nil
	}
	if !sess.CheckEmbedKey(c.key) {
		return nil, false, nil
	}
	return &embedCtx{pres: p, sess: sess, src: sess}, true, nil
}

// withEmbed authenticates embed requests. Embed links are read-only, so
// only GET handlers use it.
func (s *Server) withEmbed(h func(http.ResponseWriter, *http.Request, *embedCtx)) http.HandlerFunc {
	return s.embedAuth(h, false)
}

// withEmbedStream authenticates embed streams, which other nodes relay.
func (s *Server) withEmbedStream(h func(http.ResponseWriter, *http.Request, *embedCtx)) http.HandlerFunc {
	return s.embedAuth(h, true)
}

func (s *Server) embedAuth(h func(http.ResponseWriter, *http.Request, *embedCtx), relay bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.cfg.Integrations.Embed.Enabled {
			writeErr(w, http.StatusNotFound, "not_found", "embedding is disabled")
			return
		}
		tok := r.Header.Get(embedHeader)
		if tok == "" {
			tok = r.URL.Query().Get("t")
		}
		ec, ok, retry := s.verifyEmbed(r.Context(), tok, relay)
		if retry != nil {
			s.fail(w, r, retry)
			return
		}
		if !ok {
			writeErr(w, http.StatusUnauthorized, "embed_invalid", "this embed link has expired or was revoked")
			return
		}
		h(w, r, ec)
	}
}

func (s *Server) handleEmbedCreate(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.Integrations.Embed.Enabled {
		writeErr(w, http.StatusNotFound, "not_found", "embedding is disabled")
		return
	}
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
	exp := s.now().Add(s.cfg.Integrations.EmbedTTL)
	tok := s.signEmbed(p.ID, u.ID, sess.EmbedKey(), exp)
	base := strings.TrimRight(s.cfg.Server.PublicURL, "/")
	s.audit(r.Context(), r, "", "embed.create", "presentation", p.ID, "success", map[string]any{"expires_at": exp.UnixMilli()})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, embedLink{URL: base + "/embed#" + tok, Token: tok, ExpiresAt: exp.UnixMilli(),
		Code: p.Code, ParticipantURL: base + "/embed/j/" + p.Code})
}

func (s *Server) handleEmbedRevoke(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok {
		return
	}
	sess, err := s.live.Get(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	sess.RotateEmbedKey()
	s.audit(r.Context(), r, "", "embed.revoke", "presentation", p.ID, "success", nil)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleEmbedState(w http.ResponseWriter, r *http.Request, ec *embedCtx) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, ec.sess.ScreenSnapshot())
}

func (s *Server) handleEmbedStream(w http.ResponseWriter, r *http.Request, ec *embedCtx) {
	s.stream(w, r, ec.src, live.AudienceScreen)
}

func (s *Server) handleEmbedWS(w http.ResponseWriter, r *http.Request, ec *embedCtx) {
	s.wsStream(w, r, ec.src, live.AudienceScreen)
}

// handleRemoteSlides lists the slides (index, id, title) for a remote link,
// so the PowerPoint add-in can map its slides to Plenum slides.
func (s *Server) handleRemoteSlides(w http.ResponseWriter, r *http.Request, rc *remoteCtx) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, rc.sess.SlideList())
}

// handleEmbedPage serves the single page app for the embed routes
// (/embed, /embed/j/<code>) with a CSP that lets the configured hosts
// frame it. Every other page keeps server.frame_ancestors ('none').
func (s *Server) handleEmbedPage(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Integrations.Embed.Enabled {
		w.Header().Set("Content-Security-Policy", s.integ.cspEmbed)
	}
	s.handleStatic(w, r)
}

// handleQRPNG serves the join QR code as PNG (/api/v1/qr/<code>.png), for
// the Google Slides add-on, which cannot insert SVG images.
func (s *Server) handleQRPNG(w http.ResponseWriter, r *http.Request, raw string) {
	code := normalizeCode(raw)
	if code == "" {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	img, err := qrcode.PNG(strings.TrimRight(s.cfg.Server.PublicURL, "/") + "/j/" + code)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	// Google fetches the image server-side when it is inserted.
	w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
	_, _ = w.Write(img)
}
