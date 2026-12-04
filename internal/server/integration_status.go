package server

import (
	"errors"
	"html/template"
	"net/http"
	"strings"

	"github.com/rom/plenum/internal/integrations"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/store"
)

func isVendor(dir string) bool {
	switch dir {
	case integrations.DirPowerPoint, integrations.DirTeams, integrations.DirZoom, integrations.DirGoogleSlides:
		return true
	}
	return false
}

// integrationFlags tells the web app, the add-ins and the add-on which
// integrations are on.
func (s *Server) integrationFlags() map[string]bool {
	in := s.cfg().Integrations
	built := s.d().integ.fs != nil
	return map[string]bool{
		"embed": in.Embed.Enabled, "powerpoint": built && in.PowerPoint.Enabled, "google_slides": built && in.GoogleSlides.Enabled,
		"teams": built && in.Teams.Enabled, "zoom": built && in.Zoom.Enabled, "present_from": in.PresentFrom.Enabled,
		"google_import": s.d().google != nil,
	}
}

// handleIntegrationStatus is the status probe of the add-ins and the
// Google Slides add-on: which integrations are on and, given a join code,
// whether its presentation is running. It is public and answers any
// origin (the add-on's sidebar runs on a Google host) but carries no
// credentials. Code lookups count as join attempts: they are rate-limited
// per address and wrong codes count towards the code-miss limit.
func (s *Server) handleIntegrationStatus(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Cross-Origin-Resource-Policy", "cross-origin")
	h.Set("Vary", "Origin")
	if r.Method == http.MethodOptions {
		h.Set("Access-Control-Allow-Methods", "GET")
		h.Set("Access-Control-Max-Age", "600")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	out := map[string]any{}
	for k, v := range s.integrationFlags() {
		out[k] = v
	}
	out["product_name"] = s.cfg().Branding.ProductName
	if code := r.URL.Query().Get("code"); code != "" {
		ip := s.clientIP(r)
		if (s.d().lim.join != nil && !s.d().lim.join.Allow(ip)) || s.d().lim.codeMiss.Exhausted(ip) {
			h.Set("Retry-After", "30")
			writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many requests, try again shortly")
			return
		}
		out["code"] = s.codeStatus(r, code)
	}
	writeJSON(w, http.StatusOK, out)
}

// codeStatus is "live", "not_live" or "unknown" (no such code, or a code
// that cannot be used to join).
func (s *Server) codeStatus(r *http.Request, code string) string {
	if len(code) > 64 {
		return "unknown"
	}
	sess, err := s.sessionByCode(r.Context(), code)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) || errors.Is(err, live.ErrNotFound) {
			s.d().lim.codeMiss.Allow(s.clientIP(r))
		}
		return "unknown"
	}
	if !s.codeAdmits(r, sess.Presentation(), "") {
		return "unknown"
	}
	if sess.State().Active {
		return "live"
	}
	return "not_live"
}

var integrationOffTpl = template.Must(template.New("off").Parse(`<!doctype html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title><link rel="stylesheet" href="/integrations/shared/integrations.css"></head>
<body><main><h1>{{.Title}}</h1><p role="alert">{{.Text}}</p></main></body></html>`))

// integrationOffTexts are the "turned off" page (en, sv, nb, da, fi).
var integrationOffTexts = map[string][2]string{
	"en": {"Turned off", "Your administrator has turned off this %s integration. Ask them to turn it on again or use the Plenum links directly."},
	"sv": {"Avstängd", "Din administratör har stängt av den här integrationen i %s. Be hen slå på den igen eller använd Plenum-länkarna direkt."},
	"nb": {"Slått av", "Administratoren har slått av denne integrasjonen i %s. Be dem slå den på igjen, eller bruk Plenum-lenkene direkte."},
	"da": {"Slået fra", "Din administrator har slået denne integration i %s fra. Bed vedkommende slå den til igen, eller brug Plenum-linkene direkte."},
	"fi": {"Poistettu käytöstä", "Ylläpitäjä on poistanut tämän %s-integraation käytöstä. Pyydä ottamaan se uudelleen käyttöön tai käytä Plenumin linkkejä suoraan."},
}

// integrationOffPage answers add-in and app pages of an integration the
// administrator turned off, in the language of the host application.
func (s *Server) integrationOffPage(w http.ResponseWriter, r *http.Request) {
	lang := registerLang(r)
	tx, ok := integrationOffTexts[lang]
	if !ok {
		lang, tx = "en", integrationOffTexts["en"]
	}
	h := w.Header()
	h.Set("Content-Security-Policy", s.d().integ.cspEmbed)
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNotFound)
	_ = integrationOffTpl.Execute(w, map[string]string{"Lang": lang, "Title": tx[0], "Text": strings.Replace(tx[1], "%s", s.cfg().Branding.ProductName, 1)})
}
