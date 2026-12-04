package server

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/qrcode"
	"github.com/rom/plenum/internal/store"
)

// Presenter-chosen join codes and QR-only joining.
//
// Choosing a code: PUT /api/v1/presentations/{id}/join/code with present
// access (owner, editor, co-owner, admin; not a pure moderator or viewer).
// The code is validated (model.CheckJoinCode: alphabet, length, reserved
// words, profanity filter), stored race-safely (store.SetPresentationCode:
// globally unique, released codes quarantined), audited and rate-limited
// per user. A running session switches at once: the old code stops
// admitting new participants, and participants who joined with it keep
// working with it during the quarantine (they hold a token for the
// presentation). In cluster mode the request is routed to the node that
// runs the session; other nodes look codes up in the database (their short
// routing cache only ever maps a code to its previous presentation, which
// the quarantine keeps from being anybody else's).
//
// QR-only joining (settings.join_qr_only): the big screen shows a QR code
// for <public_url>/q#<token> instead of the code. The token is
// HMAC(server secret, presentation id, nonce), 16 characters (80 bits);
// the database keeps only the nonce and a hash of the token. It is in the
// URL fragment, which browsers never send to servers (no access logs, no
// Referer), and the page strips it from the address bar. The phone posts
// it to POST /api/v1/join/qr, which answers with the join code and sets a
// signed per-presentation pass cookie (HttpOnly, path /api/v1); with that
// cookie the usual code-based join, access check and sign-in work. Without
// it (or a participant token, or an exam-mode sign-in of the presentation)
// a QR-only presentation does not exist for code lookups: the answer is
// the same 404 as for an unknown code, and it costs the same miss budget.
const (
	joinPassPrefix  = "plenum_jqr_" // + presentation id
	joinPassKind    = "jp1"
	joinPassTTL     = 12 * time.Hour
	qrPath          = "/q#"
	maxCodeAttempts = 20
)

// qrTokenRe matches QR join tokens (auth.Signer.Pseudonym's alphabet).
var qrTokenRe = regexp.MustCompile(`^[a-kmnp-z2-9]{16}$`)

// joinInfo is what the presenter console and editor show about joining.
type joinInfo struct {
	Code        string `json:"code"`
	CodeURL     string `json:"code_url"`
	QROnly      bool   `json:"qr_only"`
	QRRotate    bool   `json:"qr_rotate"`
	QRURL       string `json:"qr_url,omitempty"`
	CustomCodes bool   `json:"custom_codes"`
	CodeLength  int    `json:"code_length"`
}

func (s *Server) publicBase() string { return strings.TrimRight(s.cfg().Server.PublicURL, "/") }

func (s *Server) codeURL(code string) string { return s.publicBase() + "/j/" + code }

func (s *Server) qrURL(token string) string { return s.publicBase() + qrPath + token }

func (s *Server) qrTokenOf(presID, nonce string) string { return s.joinQR.Pseudonym(presID, nonce) }

// qrToken returns the presentation's QR join token, issuing the first one
// when none exists.
func (s *Server) qrToken(ctx context.Context, presID string) (string, error) {
	nonce, err := s.store.JoinLinkNonce(ctx, presID)
	if errors.Is(err, store.ErrNotFound) {
		return s.rotateQR(ctx, presID)
	}
	if err != nil {
		return "", err
	}
	return s.qrTokenOf(presID, nonce), nil
}

// rotateQR issues a new QR join token; every earlier one stops working.
func (s *Server) rotateQR(ctx context.Context, presID string) (string, error) {
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		nonce := auth.RandomToken(12)
		tok := s.qrTokenOf(presID, nonce)
		if err = s.store.SetJoinLink(ctx, presID, nonce, auth.HashToken(tok)); err == nil {
			return tok, nil
		}
		if !errors.Is(err, store.ErrConflict) {
			return "", err
		}
	}
	return "", err
}

// joinLinkFor is the live engine's JoinLinker: what the big screen's QR
// code encodes for p.
func (s *Server) joinLinkFor(ctx context.Context, p *model.Presentation) string {
	if !p.Settings.JoinQROnly {
		return s.codeURL(p.Code)
	}
	tok, err := s.qrToken(ctx, p.ID)
	if err != nil {
		s.log.Error("join link failed", "presentation", p.ID, "err", err)
		return ""
	}
	return s.qrURL(tok)
}

// refreshJoin recomputes a loaded session's join URL.
func (s *Server) refreshJoin(ctx context.Context, presID string) {
	sess := s.live.Loaded(presID)
	if sess == nil {
		return
	}
	p := sess.Presentation()
	sess.SetJoinURL(s.joinLinkFor(ctx, &p))
}

func (s *Server) joinInfoFor(ctx context.Context, p *model.Presentation) (joinInfo, error) {
	info := joinInfo{Code: p.Code, CodeURL: s.codeURL(p.Code), QROnly: p.Settings.JoinQROnly, QRRotate: p.Settings.JoinQRRotate,
		CustomCodes: s.cfg().Live.CustomCodes, CodeLength: s.cfg().Live.CodeLength}
	if p.Settings.JoinQROnly {
		tok, err := s.qrToken(ctx, p.ID)
		if err != nil {
			return info, err
		}
		info.QRURL = s.qrURL(tok)
	}
	return info, nil
}

// handleJoinInfo: GET /api/v1/presentations/{id}/join.
func (s *Server) handleJoinInfo(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok {
		return
	}
	info, err := s.joinInfoFor(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

// handleSetCode: PUT /api/v1/presentations/{id}/join/code with
// {"code": "MATH101"} or {"random": true}.
func (s *Server) handleSetCode(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok {
		return
	}
	u := principalFrom(r.Context()).user
	if !s.d().lim.codeChange.Allow(u.ID) {
		w.Header().Set("Retry-After", "30")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many code changes, please wait a moment")
		return
	}
	var in struct {
		Code   string `json:"code"`
		Random bool   `json:"random"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	ctx := r.Context()
	q := s.cfg().Live.CodeQuarantine
	var code, old string
	var err error
	if in.Random {
		for attempt := 0; attempt < maxCodeAttempts; attempt++ {
			code = store.NewCode(s.cfg().Live.CodeLength)
			if old, err = s.store.SetPresentationCode(ctx, p.ID, code, q); !errors.Is(err, store.ErrCodeTaken) {
				break
			}
		}
	} else {
		if !s.cfg().Live.CustomCodes {
			writeErr(w, http.StatusForbidden, "custom_codes_disabled", "choosing your own code is turned off on this server")
			return
		}
		code, err = model.CheckJoinCode(in.Code, s.cfg().Live.ReservedCodes, s.live.Offensive)
		if err != nil {
			s.audit(ctx, r, "", "presentation.code_change", "presentation", p.ID, "failure", map[string]any{"reason": "invalid"})
			s.fail(w, r, err)
			return
		}
		old, err = s.store.SetPresentationCode(ctx, p.ID, code, q)
	}
	if errors.Is(err, store.ErrCodeTaken) {
		s.audit(ctx, r, "", "presentation.code_change", "presentation", p.ID, "failure", map[string]any{"reason": "taken"})
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":       apiError{Code: "code_taken", Message: store.ErrCodeTaken.Error(), Field: "code"},
			"suggestions": s.codeSuggestions(ctx, p.ID, code),
		})
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p.Code = code
	if old != code {
		if sess := s.live.Loaded(p.ID); sess != nil {
			sess.SetCode(code)
		}
		s.refreshJoin(ctx, p.ID)
		s.audit(ctx, r, "", "presentation.code_change", "presentation", p.ID, "success",
			map[string]any{"old": old, "new": code, "random": in.Random})
	}
	info, err := s.joinInfoFor(ctx, p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

// codeSuggestions proposes up to three free codes close to a taken one.
func (s *Server) codeSuggestions(ctx context.Context, presID, code string) []string {
	out := []string{}
	if code == "" {
		return out
	}
	base := code
	if len(base) > model.JoinCodeMax-2 {
		base = base[:model.JoinCodeMax-2]
	}
	year := strconv.Itoa(s.now().Year() % 100)
	for _, c := range []string{base + year, base + "2", base + "3", base + "4", base + "5", base + "1", base + "X"} {
		if len(out) == 3 {
			break
		}
		c, err := model.CheckJoinCode(c, s.cfg().Live.ReservedCodes, s.live.Offensive)
		if err != nil || c == code {
			continue
		}
		if ok, err := s.store.CodeAvailable(ctx, presID, c, s.cfg().Live.CodeQuarantine); err == nil && ok {
			out = append(out, c)
		}
	}
	return out
}

// handleRotateQR: POST /api/v1/presentations/{id}/join/qr issues a new QR
// join link; earlier links (printed, shared, photographed) stop working.
// Participants who already joined are unaffected.
func (s *Server) handleRotateQR(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok {
		return
	}
	u := principalFrom(r.Context()).user
	if !s.d().lim.codeChange.Allow(u.ID) {
		w.Header().Set("Retry-After", "30")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many changes, please wait a moment")
		return
	}
	if _, err := s.rotateQR(r.Context(), p.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.refreshJoin(r.Context(), p.ID)
	s.audit(r.Context(), r, "", "presentation.join_link_rotate", "presentation", p.ID, "success", nil)
	info, err := s.joinInfoFor(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

// handleJoinQR: POST /api/v1/join/qr {"token": "..."} turns a QR join
// token into the join code and a pass cookie for it.
func (s *Server) handleJoinQR(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if s.d().lim.join != nil && !s.d().lim.join.Allow(ip) {
		w.Header().Set("Retry-After", "5")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many people joining from your network, retrying…")
		return
	}
	if s.d().lim.codeMiss.Exhausted(ip) {
		w.Header().Set("Retry-After", "30")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many wrong codes, please wait a moment")
		return
	}
	var in struct {
		Token string `json:"token"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	p, err := s.presForQRToken(r.Context(), in.Token)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.d().lim.codeMiss.Allow(ip)
		}
		s.fail(w, r, err)
		return
	}
	s.setJoinPass(w, p.ID)
	writeJSON(w, http.StatusOK, map[string]string{"code": p.Code})
}

// presForQRToken resolves a QR join token to its (not archived, not
// trashed) presentation, or store.ErrNotFound.
func (s *Server) presForQRToken(ctx context.Context, tok string) (*model.Presentation, error) {
	if !qrTokenRe.MatchString(tok) {
		return nil, store.ErrNotFound
	}
	id, err := s.store.PresentationForJoinLink(ctx, auth.HashToken(tok))
	if err != nil {
		return nil, err
	}
	p, err := s.store.GetPresentation(ctx, id)
	if err != nil {
		return nil, err
	}
	if p.Archived {
		return nil, store.ErrNotFound
	}
	return p, nil
}

func (s *Server) setJoinPass(w http.ResponseWriter, presID string) {
	exp := s.now().Add(joinPassTTL).Unix()
	val := s.joinPass.Sign(strings.Join([]string{joinPassKind, presID, strconv.FormatInt(exp, 10)}, partSep))
	http.SetCookie(w, &http.Cookie{Name: joinPassPrefix + presID, Value: val, Path: partCookiePath, MaxAge: int(joinPassTTL.Seconds()),
		HttpOnly: true, Secure: s.cfg().Auth.CookieSecure, SameSite: http.SameSiteLaxMode})
}

// hasJoinPass reports whether the request carries a valid pass cookie for
// the presentation (it came through the QR join link).
func (s *Server) hasJoinPass(r *http.Request, presID string) bool {
	c, err := r.Cookie(joinPassPrefix + presID)
	if err != nil || c.Value == "" {
		return false
	}
	payload, err := s.joinPass.Verify(c.Value)
	if err != nil {
		return false
	}
	parts := strings.Split(payload, partSep)
	if len(parts) != 3 || parts[0] != joinPassKind || parts[1] != presID {
		return false
	}
	exp, err := strconv.ParseInt(parts[2], 10, 64)
	return err == nil && s.now().Unix() <= exp
}

// codeAdmits reports whether a code-based lookup of p may go on: always
// for presentations that do not require the QR code; otherwise only with
// a pass cookie, a participant token of p (pid != "") or the exam-mode
// sign-in of p.
func (s *Server) codeAdmits(r *http.Request, p model.Presentation, pid string) bool {
	if !p.Settings.JoinQROnly || pid != "" || s.hasJoinPass(r, p.ID) {
		return true
	}
	_, signed := s.ssoParticipant(r, p.ID)
	return signed
}

// codeRefused answers a refused QR-only code lookup exactly like an
// unknown code (404, one miss from the enumeration budget).
func (s *Server) codeRefused(w http.ResponseWriter, r *http.Request) {
	s.d().lim.codeMiss.Allow(s.clientIP(r))
	s.fail(w, r, store.ErrNotFound)
}

// heldPres finds the presentation that gave up code within the quarantine
// (see store.HeldCodeOwner), for a participant whose token belongs to it;
// otherwise store.ErrNotFound, so the caller answers as for an unknown
// code. Participant streams (which may be relayed from another node) use
// it directly; heldSession loads the session.
func (s *Server) heldPres(ctx context.Context, code, tok string) (*model.Presentation, error) {
	code = normalizeCode(code)
	if code == "" || tok == "" {
		return nil, store.ErrNotFound
	}
	id, err := s.store.HeldCodeOwner(ctx, code, s.cfg().Live.CodeQuarantine)
	if err != nil {
		return nil, store.ErrNotFound
	}
	if _, ok := s.verifyParticipant(tok, id); !ok {
		return nil, store.ErrNotFound
	}
	p, err := s.store.GetPresentation(ctx, id)
	if err != nil || p.Archived {
		return nil, store.ErrNotFound
	}
	return p, nil
}

func (s *Server) heldSession(ctx context.Context, code, tok string) (*live.Session, error) {
	p, err := s.heldPres(ctx, code, tok)
	if err != nil {
		return nil, live.ErrNotFound
	}
	return s.live.Get(ctx, p.ID)
}

// handleQRImage: POST /api/v1/qr {"url": "..."} renders the QR code of a
// join URL of this server (code or QR join link) as an SVG data URI. The
// link is in the body, never in a URL, so it stays out of logs.
func (s *Server) handleQRImage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URL string `json:"url"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	base := s.publicBase()
	ok := false
	if tok, found := strings.CutPrefix(in.URL, base+qrPath); found {
		ok = qrTokenRe.MatchString(tok)
	} else if code, found := strings.CutPrefix(in.URL, base+"/j/"); found {
		ok = code != "" && normalizeCode(code) == code
	}
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid", "not a join link of this server")
		return
	}
	svg, err := qrcode.SVG(in.URL, "", "")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"qr": "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(svg)})
}
