package server

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"

	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/convert"
	"github.com/rom/plenum/internal/integrations"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/ratelimit"
	"github.com/rom/plenum/internal/textutil"
)

// Third-party scripts allowed on integration pages only. The Teams
// library is pinned and checked with SRI in the HTML (integrations/teams);
// Office.js cannot be pinned (Microsoft updates it in place and requires
// the CDN copy), so its origin is allowed on the PowerPoint pages only.
const (
	teamsSDKURL  = "https://res.cdn.office.net/teams-js/2.60.0/js/MicrosoftTeams.min.js"
	officeJSHost = "https://appsforoffice.microsoft.com"
)

// integState holds the integrations wiring.
type integState struct {
	fs          fs.FS // integration sources (nil: not built in)
	opts        integrations.Options
	fetcher     *integrations.Fetcher
	presentLim  *ratelimit.Limiter // nil when rate limiting is off
	cspEmbed    string             // /embed, /integrations/shared, /integrations/zoom
	cspOffice   string             // /integrations/powerpoint
	cspTeams    string             // /integrations/teams
	cspDownload string             // packages and Apps Script sources
}

func (s *Server) initIntegrations(d *dynamic) {
	in := d.cfg.Integrations
	anc := append([]string{"'self'"}, in.FrameAncestors...)
	d.integ = integState{
		fs: s.integFS,
		opts: integrations.Options{PublicURL: d.cfg.Server.PublicURL, ProductName: d.cfg.Branding.ProductName,
			PowerPointID: in.PowerPoint.AddinID, TeamsID: in.Teams.AppID, EntraAppID: in.Teams.EntraAppID},
		fetcher: &integrations.Fetcher{AllowedHosts: in.PresentFrom.AllowedHosts, MaxBytes: min(in.PresentFrom.MaxBytes, convert.MaxPPTXBytes),
			Timeout: in.PresentFrom.Timeout},
		cspEmbed:    deriveCSP(d.csp, anc, nil),
		cspOffice:   deriveCSP(d.csp, anc, []string{officeJSHost}),
		cspTeams:    deriveCSP(d.csp, anc, []string{teamsSDKURL}),
		cspDownload: "default-src 'none'; frame-ancestors 'none'; sandbox",
	}
	if d.cfg.RateLimit.Enabled {
		d.integ.presentLim = s.rl.New("present", 6, 3, 10000)
	}
}

// deriveCSP replaces frame-ancestors and extends script-src of a policy.
func deriveCSP(base string, ancestors, scripts []string) string {
	parts := strings.Split(base, "; ")
	for i, p := range parts {
		switch {
		case strings.HasPrefix(p, "frame-ancestors "):
			parts[i] = "frame-ancestors " + strings.Join(ancestors, " ")
		case strings.HasPrefix(p, "script-src ") && len(scripts) > 0:
			parts[i] = p + " " + strings.Join(scripts, " ")
		}
	}
	return strings.Join(parts, "; ")
}

// integrationEnabled reports whether a vendor directory is served.
func integrationEnabled(c config.Integrations, vendor string) bool {
	switch vendor {
	case integrations.DirPowerPoint:
		return c.PowerPoint.Enabled
	case integrations.DirTeams:
		return c.Teams.Enabled
	case integrations.DirZoom:
		return c.Zoom.Enabled
	case integrations.DirGoogleSlides:
		return c.GoogleSlides.Enabled
	case integrations.DirShared:
		return c.PowerPoint.Enabled || c.Teams.Enabled || c.Zoom.Enabled
	}
	return false
}

// handleIntegrationFile serves /integrations/<vendor>/<file>: static pages
// for the add-ins and apps (frameable by the configured hosts), manifests
// with the public URL filled in, and the Teams and Google Slides packages.
func (s *Server) handleIntegrationFile(w http.ResponseWriter, r *http.Request) {
	name := path.Clean("/" + r.PathValue("path"))[1:]
	vendor, file, ok := strings.Cut(name, "/")
	if ok && s.d().integ.fs != nil && vendor != integrations.DirShared && !integrationEnabled(s.cfg().Integrations, vendor) &&
		path.Ext(file) == ".html" && isVendor(vendor) {
		// An add-in or app page the administrator turned off: say so
		// inside PowerPoint, Teams or Zoom instead of a bare error.
		s.integrationOffPage(w, r)
		return
	}
	if !ok || s.d().integ.fs == nil || !integrationEnabled(s.cfg().Integrations, vendor) || strings.HasPrefix(path.Base(file), ".") {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	var body []byte
	var err error
	switch name {
	case integrations.DirTeams + "/" + integrations.TeamsPackageName:
		body, err = integrations.TeamsPackage(s.d().integ.fs, s.d().integ.opts)
	case integrations.DirGoogleSlides + "/" + integrations.GoogleSlidesPackageName:
		body, err = integrations.GoogleSlidesPackage(s.d().integ.fs, s.d().integ.opts)
	default:
		if st, serr := fs.Stat(s.d().integ.fs, name); serr != nil || st.IsDir() {
			http.NotFound(w, r)
			return
		}
		body, err = integrations.RenderFile(s.d().integ.fs, s.d().integ.opts, name)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ext := path.Ext(name)
	ctype := mime.TypeByExtension(ext)
	switch ext {
	case ".json":
		ctype = "application/json"
	case ".xml":
		ctype = "application/xml; charset=utf-8"
	case ".gs":
		ctype = "text/plain; charset=utf-8"
	}
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	switch {
	case ext == ".zip":
		h.Set("Content-Disposition", `attachment; filename="`+path.Base(name)+`"`)
		h.Set("Content-Security-Policy", s.d().integ.cspDownload)
	case vendor == integrations.DirGoogleSlides:
		// Apps Script sources are downloads, never pages of this origin.
		ctype = "text/plain; charset=utf-8"
		h.Set("Content-Security-Policy", s.d().integ.cspDownload)
	case vendor == integrations.DirPowerPoint:
		h.Set("Content-Security-Policy", s.d().integ.cspOffice)
	case vendor == integrations.DirTeams:
		h.Set("Content-Security-Policy", s.d().integ.cspTeams)
	default:
		h.Set("Content-Security-Policy", s.d().integ.cspEmbed)
	}
	if vendor == integrations.DirZoom {
		// Zoom checks the OWASP secure headers of every page of a Zoom
		// App (HSTS, nosniff, CSP, Referrer-Policy); see INTEGRATIONS.md.
		h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
	}
	h.Set("Content-Type", ctype)
	h.Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, path.Base(name), s.started, bytes.NewReader(body))
}

type integrationFile struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

type integrationInfo struct {
	ID      string            `json:"id"`
	Enabled bool              `json:"enabled"`
	Valid   bool              `json:"valid"`
	Error   string            `json:"error,omitempty"`
	AppID   string            `json:"app_id,omitempty"`
	Files   []integrationFile `json:"files"`
}

type integrationsOverview struct {
	PublicURL      string            `json:"public_url"`
	Host           string            `json:"host"`
	HTTPS          bool              `json:"https"`
	HSTS           bool              `json:"hsts"`
	Embed          bool              `json:"embed"`
	EmbedTTLHours  int               `json:"embed_ttl_hours"`
	FrameAncestors []string          `json:"frame_ancestors"`
	PresentFrom    bool              `json:"present_from"`
	AllowedHosts   []string          `json:"allowed_hosts"`
	Integrations   []integrationInfo `json:"integrations"`
}

// handleIntegrations is the admin overview: status, manifest validity and
// downloads of every integration.
func (s *Server) handleIntegrations(w http.ResponseWriter, r *http.Request) {
	c := s.cfg().Integrations
	host := ""
	if s.publicURL != nil {
		host = s.publicURL.Host
	}
	out := integrationsOverview{
		PublicURL: strings.TrimRight(s.cfg().Server.PublicURL, "/"), Host: host,
		HTTPS: s.publicURL != nil && s.publicURL.Scheme == "https", HSTS: s.cfg().Server.HSTS,
		Embed: c.Embed.Enabled, EmbedTTLHours: int(c.EmbedTTL.Hours()), FrameAncestors: c.FrameAncestors,
		PresentFrom: c.PresentFrom.Enabled, AllowedHosts: c.PresentFrom.AllowedHosts,
	}
	base := "/integrations/"
	check := func(name string, validate func([]byte) error) error {
		if s.d().integ.fs == nil {
			return errors.New("the integration sources are not built into this binary")
		}
		b, err := integrations.RenderFile(s.d().integ.fs, s.d().integ.opts, name)
		if err != nil {
			return err
		}
		return validate(b)
	}
	add := func(id string, enabled bool, appID string, err error, files ...string) {
		info := integrationInfo{ID: id, Enabled: enabled, Valid: err == nil, AppID: appID, Files: []integrationFile{}}
		if err != nil {
			info.Error = textutil.Line(err.Error(), 300)
		}
		for _, f := range files {
			info.Files = append(info.Files, integrationFile{Name: path.Base(f), URL: base + f})
		}
		out.Integrations = append(out.Integrations, info)
	}
	o := s.d().integ.opts
	add(integrations.DirPowerPoint, c.PowerPoint.Enabled, o.AppID(integrations.DirPowerPoint),
		check("powerpoint/manifest.xml", func(b []byte) error { return integrations.ValidateOfficeManifest(b, host) }),
		"powerpoint/manifest.xml")
	add(integrations.DirGoogleSlides, c.GoogleSlides.Enabled, "",
		check("google-slides/appsscript.json", integrations.ValidateAppsScriptManifest),
		"google-slides/"+integrations.GoogleSlidesPackageName)
	add(integrations.DirTeams, c.Teams.Enabled, o.AppID(integrations.DirTeams),
		check("teams/manifest.json", func(b []byte) error { return integrations.ValidateTeamsManifest(b, host) }),
		"teams/"+integrations.TeamsPackageName, "teams/manifest.json")
	add(integrations.DirZoom, c.Zoom.Enabled, "", check("zoom/index.html", func([]byte) error { return nil }), "zoom/index.html")
	writeJSON(w, http.StatusOK, out)
}

// handlePresentFrom imports a deck from a link ("Present in Plenum"): a
// Google Slides link (exported as PowerPoint) or a direct .pptx link on an
// allow-listed host. The download is SSRF-safe (see
// integrations.Fetcher); the result is created as the caller's
// presentation, with polls suggested like the slide import.
func (s *Server) handlePresentFrom(w http.ResponseWriter, r *http.Request) {
	if !s.cfg().Integrations.PresentFrom.Enabled {
		writeErr(w, http.StatusNotFound, "not_found", "importing from links is disabled")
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
	u := principalFrom(r.Context()).user
	if s.d().integ.presentLim != nil && !s.d().integ.presentLim.Allow(u.ID) {
		w.Header().Set("Retry-After", "10")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many imports, try again shortly")
		return
	}
	link, err := s.d().integ.fetcher.CheckURL(in.URL)
	if err != nil {
		s.presentFromFailed(w, r, "", err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg().Integrations.PresentFrom.Timeout)
	defer cancel()
	data, err := s.d().integ.fetcher.Fetch(ctx, integrations.ExportURL(link))
	if err != nil {
		s.presentFromFailed(w, r, link.Hostname(), err)
		return
	}
	if !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		s.presentFromFailed(w, r, link.Hostname(), errNotPPTX)
		return
	}
	src, err := convert.ParsePPTX(data)
	if err != nil {
		s.presentFromFailed(w, r, link.Hostname(), errNotPPTX)
		return
	}
	s.audit(r.Context(), r, "", "present_from.fetch", "url", "", "success", map[string]any{"host": link.Hostname(), "bytes": len(data)})
	s.createFromDeck(w, r, src, link.Hostname(), in.Language, "presentation.present_from")
}

// createFromDeck creates the caller's presentation from the slides of a
// downloaded deck, with polls suggested like the slide import.
func (s *Server) createFromDeck(w http.ResponseWriter, r *http.Request, src []convert.SourceSlide, fallbackTitle, lang, action string) {
	if !validLang(lang) {
		lang = "en"
	}
	s.storeSlideImages(r, src, true)
	p := convert.Suggest(textutil.Line(src[0].Title, 120), src, convert.SuggestOptions{Language: lang, IncludeContent: true, AddQA: true, AddRating: true})
	if p.Title == "" {
		p.Title = textutil.Line(fallbackTitle, 120)
	}
	if p.Settings.Language == "" {
		p.Settings.Language = lang
	}
	if err := model.Normalize(p); err != nil {
		s.fail(w, r, err)
		return
	}
	s.createPresentation(w, r, p, action)
}

var errNotPPTX = errors.New("not a PowerPoint file")

// presentFromFailed maps download errors to answers that name the cause
// without echoing anything the remote server sent.
func (s *Server) presentFromFailed(w http.ResponseWriter, r *http.Request, host string, err error) {
	status, code, msg, outcome := http.StatusBadGateway, "fetch_failed", "the file could not be downloaded; check that link sharing is on", "failure"
	switch {
	case errors.Is(err, integrations.ErrBadURL):
		status, code, msg, outcome = http.StatusBadRequest, "bad_url", "paste an https link to a Google Slides deck or a .pptx file", "denied"
	case errors.Is(err, integrations.ErrHost), errors.Is(err, integrations.ErrPrivate), errors.Is(err, integrations.ErrRedirects):
		status, code, msg, outcome = http.StatusForbidden, "host_not_allowed", "Plenum is not allowed to download from this address", "denied"
	case errors.Is(err, integrations.ErrTooLarge):
		status, code, msg = http.StatusRequestEntityTooLarge, "too_large", "the presentation is too large"
	case errors.Is(err, errNotPPTX):
		status, code, msg = http.StatusUnprocessableEntity, "unsupported", "the link did not return a PowerPoint file; check that link sharing is on"
	}
	detail := map[string]any{"reason": code}
	if host != "" {
		detail["host"] = textutil.Line(host, 253)
	}
	s.audit(r.Context(), r, "", "present_from.fetch", "url", "", outcome, detail)
	if outcome == "failure" {
		s.log.Warn("present-from download failed", "host", host, "err", err)
	}
	writeErr(w, status, code, msg)
}
