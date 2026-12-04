package server

// LTI Dynamic Registration (1EdTech LTI Dynamic Registration 1.0).
//
// An administrator creates a registration link in Plenum (a signed,
// one-time URL valid for 24 hours). Pasted into the LMS ("add a tool by
// URL"), the LMS opens it with openid_configuration and
// registration_token. Plenum reads the platform's OpenID configuration,
// checks that it belongs to the issuer it names, registers itself at the
// platform's registration endpoint with its tool configuration, stores
// the platform (client id, deployment, endpoints) and answers with a page
// that tells the LMS to close the dialog (postMessage
// org.imsglobal.lti.close). The link replaces the admin's session: no
// cookie is involved, so it works inside the LMS's iframe.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"strings"

	"github.com/rom/plenum/internal/lti"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

const maxRegistrationBytes = 256 << 10

// handleLTICreateRegistration issues a dynamic registration link.
func (s *Server) handleLTICreateRegistration(w http.ResponseWriter, r *http.Request) {
	if !s.ltiEnabled(w) {
		return
	}
	var in struct {
		UnitID string `json:"unit_id"`
	}
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.ltiCheckUnit(r.Context(), in.UnitID); err != nil {
		s.fail(w, r, err)
		return
	}
	t := s.ltiSeal(ltiTicket{K: ltiKindRegister, I: model.NewID(), Unit: in.UnitID}, ltiRegisterTTL)
	s.audit(r.Context(), r, "", "lti.registration_link", "lti_platform", "", "success", map[string]any{"unit": in.UnitID})
	writeJSON(w, http.StatusCreated, map[string]any{"url": s.publicPath("/lti/register") + "?rt=" + t,
		"expires_at": s.now().Add(ltiRegisterTTL).UnixMilli()})
}

// platformConfig is the part of a platform's OpenID configuration that
// registration uses.
type platformConfig struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	JWKSURI               string   `json:"jwks_uri"`
	RegistrationEndpoint  string   `json:"registration_endpoint"`
	TokenAuthAlgs         []string `json:"token_endpoint_auth_signing_alg_values_supported"`
	LTI                   struct {
		ProductFamily string `json:"product_family_code"`
	} `json:"https://purl.imsglobal.org/spec/lti-platform-configuration"`
}

func (s *Server) ltiGetJSON(ctx context.Context, method, rawURL, bearer string, body any, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := s.d().lti.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxRegistrationBytes+1))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, textutil.Line(string(b), 200))
	}
	if len(b) > maxRegistrationBytes {
		return errors.New("response too large")
	}
	return json.Unmarshal(b, out)
}

var ltiRegisterPage = template.Must(template.New("r").Parse(`<!doctype html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title><script src="/lti/register.js" defer></script>
<style>body{font-family:system-ui,sans-serif;margin:2rem;line-height:1.5;color:#1a1a2e;background:#fff}h1{font-size:1.4rem}</style>
</head><body><main><h1>{{.Title}}</h1><p role="status">{{.Text}}</p></main></body></html>`))

// registerTexts are the result page's messages (en, sv, nb, da, fi).
var registerTexts = map[string][4]string{
	"en": {"Registered", "%s is registered with your learning platform. You can close this window.", "Registration failed", "%s could not be registered: %s Ask your administrator for a new registration link."},
	"sv": {"Registrerad", "%s är registrerat i er lärplattform. Du kan stänga fönstret.", "Registreringen misslyckades", "%s kunde inte registreras: %s Be din administratör om en ny registreringslänk."},
	"nb": {"Registrert", "%s er registrert i læringsplattformen deres. Du kan lukke vinduet.", "Registreringen mislyktes", "%s kunne ikke registreres: %s Be administratoren om en ny registreringslenke."},
	"da": {"Registreret", "%s er registreret i jeres læringsplatform. Du kan lukke vinduet.", "Registreringen mislykkedes", "%s kunne ikke registreres: %s Bed din administrator om et nyt registreringslink."},
	"fi": {"Rekisteröity", "%s on rekisteröity oppimisalustallenne. Voit sulkea ikkunan.", "Rekisteröinti epäonnistui", "Palvelua %s ei voitu rekisteröidä: %s Pyydä ylläpitäjältä uusi rekisteröintilinkki."},
}

func registerLang(r *http.Request) string {
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		tag := strings.ToLower(strings.TrimSpace(strings.SplitN(part, ";", 2)[0]))
		tag = strings.SplitN(tag, "-", 2)[0]
		if tag == "no" || tag == "nn" {
			tag = "nb"
		}
		if _, ok := registerTexts[tag]; ok {
			return tag
		}
	}
	return "en"
}

func (s *Server) registerResult(w http.ResponseWriter, r *http.Request, frameOrigin string, ok bool, reason string) {
	lang := registerLang(r)
	tx := registerTexts[lang]
	name := s.cfg().Branding.ProductName
	title, text := tx[0], fmt.Sprintf(tx[1], name)
	status := http.StatusOK
	if !ok {
		title, text, status = tx[2], fmt.Sprintf(tx[3], name, reason), http.StatusBadRequest
	}
	anc := "'none'"
	if frameOrigin != "" {
		anc = frameOrigin
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors "+anc)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = ltiRegisterPage.Execute(w, map[string]string{"Lang": lang, "Title": title, "Text": text})
}

// handleLTIRegisterJS tells the LMS to close the registration dialog.
func (s *Server) handleLTIRegisterJS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(`(window.opener || window.parent).postMessage({ subject: 'org.imsglobal.lti.close' }, '*');` + "\n"))
}

// handleLTIRegister performs dynamic registration.
func (s *Server) handleLTIRegister(w http.ResponseWriter, r *http.Request) {
	if s.d().lti == nil {
		http.NotFound(w, r)
		return
	}
	if !s.ltiLimit(w, r) {
		return
	}
	q := r.URL.Query()
	cfgURL := q.Get("openid_configuration")
	frame := lti.Origin(cfgURL)
	t, err := s.ltiOpen(r.Context(), q.Get("rt"), ltiKindRegister, true)
	if err != nil {
		s.registerResult(w, r, frame, false, "the registration link has expired or was used already.")
		return
	}
	fail := func(reason string, err error) {
		s.log.Warn("lti dynamic registration failed", "reason", reason, "err", err)
		s.audit(r.Context(), r, "lti", "lti.platform_create", "lti_platform", "", "failure", map[string]any{"method": "dynamic", "reason": reason})
		s.registerResult(w, r, frame, false, reason)
	}
	if _, err := s.ltiURL("openid_configuration", cfgURL, true); err != nil {
		fail("the platform's configuration URL is not valid.", err)
		return
	}
	var pc platformConfig
	if err := s.ltiGetJSON(r.Context(), http.MethodGet, cfgURL, "", nil, &pc); err != nil {
		fail("the platform's configuration could not be read.", err)
		return
	}
	// The configuration must belong to the issuer it names (same origin),
	// and every endpoint must be a valid URL.
	if lti.Origin(pc.Issuer) != frame {
		fail("the platform's configuration does not match its issuer.", errors.New("issuer origin mismatch"))
		return
	}
	for f, v := range map[string]string{"issuer": pc.Issuer, "authorization_endpoint": pc.AuthorizationEndpoint,
		"jwks_uri": pc.JWKSURI, "registration_endpoint": pc.RegistrationEndpoint, "token_endpoint": pc.TokenEndpoint} {
		if _, err := s.ltiURL(f, v, true); err != nil {
			fail("the platform's configuration is incomplete.", err)
			return
		}
	}
	var reg struct {
		ClientID string `json:"client_id"`
		ToolConf struct {
			DeploymentID string `json:"deployment_id"`
		} `json:"https://purl.imsglobal.org/spec/lti-tool-configuration"`
	}
	if err := s.ltiGetJSON(r.Context(), http.MethodPost, pc.RegistrationEndpoint, q.Get("registration_token"), s.ltiClientMetadata(), &reg); err != nil {
		fail("the platform refused the registration.", err)
		return
	}
	name := textutil.Line(pc.LTI.ProductFamily, 60)
	if name == "" {
		name = lti.Origin(pc.Issuer)
	}
	in := ltiPlatformInput{Name: name, Issuer: pc.Issuer, ClientID: reg.ClientID, Deployments: []string{reg.ToolConf.DeploymentID},
		AuthURL: pc.AuthorizationEndpoint, JWKSURL: pc.JWKSURI, TokenURL: pc.TokenEndpoint, UnitID: t.Unit}
	p := &store.LTIPlatform{ID: model.NewID(), Enabled: true, CreatedBy: "dynamic-registration"}
	if reg.ToolConf.DeploymentID == "" {
		// Some platforms assign the deployment when the tool is installed
		// in a course: register disabled until an admin adds it.
		in.Deployments, p.Enabled = []string{"pending"}, false
	}
	if err := s.ltiPlatformFrom(r.Context(), in, p); err != nil {
		fail("the platform's answer is not valid.", err)
		return
	}
	if err := s.store.CreateLTIPlatform(r.Context(), p); err != nil {
		fail("this platform is registered already.", err)
		return
	}
	s.refreshLTICSP(r.Context())
	d := ltiAuditDetail(p)
	d["method"] = "dynamic"
	s.audit(r.Context(), r, "lti", "lti.platform_create", "lti_platform", p.ID, "success", d)
	s.registerResult(w, r, frame, true, "")
}
