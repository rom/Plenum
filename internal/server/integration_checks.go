package server

// Set-up checks of the integrations (Admin, Integrations): one endpoint
// that reports pass, warn or fail per check, with the facts the web app
// needs to show a one-line fix and a link to the matching section of
// docs/INTEGRATIONS.md. The checks read the configuration and render the
// manifests and packages in-process; they make no network calls. Two
// checks have an optional "Test" that the administrator starts and that
// does make one short outbound request (public URL reachable, Google
// OAuth client accepted).

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/rom/plenum/internal/buildinfo"
	"github.com/rom/plenum/internal/certreload"
	"github.com/rom/plenum/internal/integrations"
	"github.com/rom/plenum/internal/textutil"
)

// Check results.
const (
	checkPass = "pass"
	checkWarn = "warn"
	checkFail = "fail"
)

// docsBase is where the troubleshooting sections live.
const docsBase = "https://github.com/rom/plenum/blob/main/docs/INTEGRATIONS.md#"

type checkResult struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	// Detail holds facts for the message (hosts, days, URLs); never
	// secrets.
	Detail string `json:"detail,omitempty"`
	Doc    string `json:"doc"`
	// Test is true when the administrator can run an outbound test.
	Test bool `json:"test,omitempty"`
	// Fix names another message than the check's usual one
	// (check.<id>.<fix>); Params are its values besides Detail.
	Fix    string            `json:"fix,omitempty"`
	Params map[string]string `json:"params,omitempty"`
}

type checkGroup struct {
	ID      string        `json:"id"`
	Enabled bool          `json:"enabled"`
	Checks  []checkResult `json:"checks"`
}

type checksReport struct {
	CheckedAt int64          `json:"checked_at"`
	Groups    []checkGroup   `json:"groups"`
	Summary   map[string]int `json:"summary"`
}

// Sample origins that must be allowed to frame the integration pages;
// they stand for the hosts each vendor documents.
var vendorFrameOrigins = map[string][]string{
	integrations.DirPowerPoint:   {"https://euc-powerpoint.officeapps.live.com", "https://www.office.com", "https://powerpoint.cloud.microsoft"},
	integrations.DirTeams:        {"https://teams.microsoft.com", "https://teams.live.com"},
	integrations.DirGoogleSlides: {"https://docs.google.com"},
	integrations.DirZoom:         {"https://app.zoom.us", "https://applications.zoom.us"},
}

// sourceMatches reports whether a CSP host source (https://host or
// https://*.host, with an optional port) allows origin.
func sourceMatches(src, origin string) bool {
	if src == "'self'" {
		return false
	}
	s, err := url.Parse(src)
	o, oerr := url.Parse(origin)
	if err != nil || oerr != nil || s.Scheme != o.Scheme || s.Port() != o.Port() {
		return false
	}
	sh, oh := strings.ToLower(s.Hostname()), strings.ToLower(o.Hostname())
	if rest, ok := strings.CutPrefix(sh, "*."); ok {
		return strings.HasSuffix(oh, "."+rest)
	}
	return sh == oh
}

// frameCheck reports which sample origins of a vendor cannot frame the
// integration pages.
func frameCheck(ancestors []string, vendor string) (string, string) {
	var missing []string
	samples := vendorFrameOrigins[vendor]
	for _, o := range samples {
		ok := false
		for _, a := range ancestors {
			ok = ok || sourceMatches(a, o)
		}
		if !ok {
			missing = append(missing, o)
		}
	}
	switch {
	case len(missing) == 0:
		return checkPass, ""
	case len(missing) < len(samples):
		return checkWarn, strings.Join(missing, " ")
	}
	return checkFail, strings.Join(missing, " ")
}

// certExpiry reads the expiry of the first certificate of a PEM file.
func certExpiry(file string) (time.Time, error) {
	b, err := os.ReadFile(file) // #nosec G304 -- operator supplied path
	if err != nil {
		return time.Time{}, err
	}
	for {
		var blk *pem.Block
		blk, b = pem.Decode(b)
		if blk == nil {
			return time.Time{}, errors.New("no certificate in the file")
		}
		if blk.Type == "CERTIFICATE" {
			c, err := x509.ParseCertificate(blk.Bytes)
			if err != nil {
				return time.Time{}, err
			}
			return c.NotAfter, nil
		}
	}
}

// clockFloor is the earliest plausible time when the build date is not
// stamped.
var clockFloor = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func clockCheck(now time.Time, build string) (string, string) {
	floor := clockFloor
	if t, err := time.Parse(time.RFC3339, build); err == nil {
		floor = t.Add(-24 * time.Hour)
	}
	switch {
	case now.Before(floor):
		return checkFail, now.UTC().Format(time.RFC3339)
	case now.After(floor.AddDate(10, 0, 0)):
		return checkWarn, now.UTC().Format(time.RFC3339)
	}
	return checkPass, now.UTC().Format(time.RFC3339)
}

// certCheck reports on the certificate Plenum serves. With a reloader
// (Plenum terminates TLS) that is the pair in use, which can differ from
// the files: a renewal that could not be loaded leaves the previous pair
// in use, and the check says so.
func certCheck(file string, rl *certreload.Reloader, now time.Time) checkResult {
	if file == "" {
		// TLS ends at a reverse proxy; its certificate is checked there.
		return checkResult{Status: checkPass}
	}
	var exp time.Time
	var pending error
	if rl != nil {
		st := rl.Check()
		exp, pending = st.Leaf.NotAfter, st.Pending
	} else {
		var err error
		if exp, err = certExpiry(file); err != nil {
			return checkResult{Status: checkFail, Detail: "unreadable", Fix: "unreadable"}
		}
	}
	days := int(exp.Sub(now).Hours() / 24)
	r := checkResult{Status: checkPass, Detail: fmt.Sprint(days)}
	switch {
	case days < 7:
		r.Status = checkFail
	case days < 30:
		r.Status = checkWarn
	}
	if pending != nil {
		if r.Status == checkPass {
			r.Status = checkWarn
		}
		r.Detail, r.Fix = textutil.Line(pending.Error(), 300), "not_loaded"
		r.Params = map[string]string{"days": fmt.Sprint(days)}
	}
	return r
}

// memResponse captures an in-process response of an integration file.
type memResponse struct {
	h      http.Header
	status int
	body   bytes.Buffer
}

func (m *memResponse) Header() http.Header { return m.h }
func (m *memResponse) WriteHeader(s int) {
	if m.status == 0 {
		m.status = s
	}
}
func (m *memResponse) Write(b []byte) (int, error) {
	m.WriteHeader(http.StatusOK)
	return m.body.Write(b)
}

// serveIntegration requests an integration file in-process, exactly as a
// vendor would download it.
func (s *Server) serveIntegration(name string) *memResponse {
	r, _ := http.NewRequest(http.MethodGet, "/integrations/"+name, nil)
	r.SetPathValue("path", name)
	m := &memResponse{h: http.Header{}}
	s.handleIntegrationFile(m, r)
	return m
}

func (s *Server) integrationChecks(ctx context.Context) checksReport {
	cfg := s.cfg()
	in := cfg.Integrations
	now := s.now()
	host := ""
	if s.publicURL != nil {
		host = s.publicURL.Host
	}
	https := s.publicURL != nil && s.publicURL.Scheme == "https"
	rep := checksReport{CheckedAt: now.UnixMilli(), Summary: map[string]int{checkPass: 0, checkWarn: 0, checkFail: 0}}
	var g *checkGroup
	group := func(id string, enabled bool) {
		rep.Groups = append(rep.Groups, checkGroup{ID: id, Enabled: enabled, Checks: []checkResult{}})
		g = &rep.Groups[len(rep.Groups)-1]
	}
	add := func(id, status, detail, doc string) *checkResult {
		g.Checks = append(g.Checks, checkResult{ID: id, Status: status, Detail: detail, Doc: docsBase + doc})
		rep.Summary[status]++
		return &g.Checks[len(g.Checks)-1]
	}
	pass := func(ok bool, failStatus string) string {
		if ok {
			return checkPass
		}
		return failStatus
	}

	group("general", true)
	add("public_url", pass(https, checkFail), strings.TrimRight(cfg.Server.PublicURL, "/"), "before-you-start").Test = true
	add("hsts", pass(cfg.Server.HSTS, checkWarn), "", "before-you-start")
	st, d := clockCheck(now, buildinfo.Get(s.version).Date)
	add("clock", st, d, "troubleshooting")
	tc := certCheck(cfg.Server.TLS.CertFile, s.servedCert.Load(), now)
	c := add("tls_cert", tc.Status, tc.Detail, "tls-certificate")
	c.Fix, c.Params = tc.Fix, tc.Params
	add("embed_links", pass(in.Embed.Enabled, checkFail), "", "embed-links")
	add("sources", pass(s.d().integ.fs != nil, checkFail), "", "troubleshooting")

	// vendor adds the checks every vendor has: enabled, frame ancestors.
	vendor := func(id string, enabled bool, frameDoc string) bool {
		group(id, enabled)
		prefix := strings.ReplaceAll(id, "-", "_")
		add(prefix+"_enabled", pass(enabled, checkWarn), "", frameDoc)
		if !enabled {
			return false
		}
		st, d := frameCheck(in.FrameAncestors, id)
		if id == integrations.DirGoogleSlides && st == checkFail {
			st = checkWarn // the add-on itself does not frame Plenum
		}
		add(prefix+"_frame", st, d, "who-may-frame-plenum")
		return true
	}
	served := func(name string) (*memResponse, error) {
		if s.d().integ.fs == nil {
			return nil, errors.New("sources not built in")
		}
		m := s.serveIntegration(name)
		if m.status != http.StatusOK {
			return m, fmt.Errorf("HTTP %d", m.status)
		}
		return m, nil
	}
	errDetail := func(err error) string {
		if err == nil {
			return ""
		}
		return textutil.Line(err.Error(), 300)
	}

	if vendor(integrations.DirPowerPoint, in.PowerPoint.Enabled, "powerpoint-add-in") {
		m, err := served("powerpoint/manifest.xml")
		if err == nil {
			err = integrations.ValidateOfficeManifest(m.body.Bytes(), host)
		}
		add("powerpoint_manifest", pass(err == nil, checkFail), errDetail(err), "powerpoint-add-in")
		add("powerpoint_id", pass(in.PowerPoint.AddinID != "", checkWarn), s.d().integ.opts.AppID(integrations.DirPowerPoint), "before-you-start")
	}
	if vendor(integrations.DirGoogleSlides, in.GoogleSlides.Enabled, "google-slides-add-on-and-present-in-plenum") {
		m, err := served("google-slides/" + integrations.GoogleSlidesPackageName)
		if err == nil {
			err = checkGooglePackage(m.body.Bytes(), strings.TrimRight(cfg.Server.PublicURL, "/"))
		}
		add("google_slides_package", pass(err == nil, checkFail), errDetail(err), "google-slides-add-on-and-present-in-plenum")
		ok := in.PresentFrom.Enabled && integrations.HostAllowed(in.PresentFrom.AllowedHosts, "docs.google.com")
		add("present_from", pass(ok, checkWarn), "", "google-slides-add-on-and-present-in-plenum")
	}
	// The signed-in import works without the add-on (same group).
	if gi := in.Google; !gi.Enabled() {
		add("google_oauth", checkWarn, s.googleRedirectURL(), "signed-in-google-import")
	} else {
		status := checkPass
		if !https || !strings.HasSuffix(gi.ClientID, ".apps.googleusercontent.com") {
			status = checkFail
			if https {
				status = checkWarn
			}
		}
		add("google_oauth", status, s.googleRedirectURL(), "signed-in-google-import").Test = s.d().google != nil
	}
	if vendor(integrations.DirTeams, in.Teams.Enabled, "microsoft-teams-meeting-app") {
		m, err := served("teams/" + integrations.TeamsPackageName)
		if err == nil {
			err = checkTeamsPackage(m.body.Bytes(), host)
		}
		add("teams_package", pass(err == nil, checkFail), errDetail(err), "microsoft-teams-meeting-app")
		add("teams_ids", pass(in.Teams.AppID != "" && in.Teams.EntraAppID != "", checkWarn), s.d().integ.opts.AppID(integrations.DirTeams), "microsoft-teams-meeting-app")
	}
	if vendor(integrations.DirZoom, in.Zoom.Enabled, "zoom-app") {
		m, err := served("zoom/index.html")
		// Zoom requires the OWASP secure headers; nosniff and
		// Referrer-Policy are sent on every response by the middleware.
		if err == nil && (m.h.Get("Strict-Transport-Security") == "" || m.h.Get("Content-Security-Policy") == "") {
			err = errors.New("missing Strict-Transport-Security or Content-Security-Policy")
		}
		add("zoom_page", pass(err == nil, checkFail), errDetail(err), "zoom-app")
		add("zoom_https", pass(https && cfg.Server.HSTS, checkFail), "", "zoom-app")
	}
	if cfg.LTI.Enabled {
		group("lti", true)
		add("lti_https", pass(https, checkFail), "", "lms-lti-13")
		n := 0
		if ps, err := s.store.ListLTIPlatforms(ctx); err == nil {
			for _, p := range ps {
				if p.Enabled {
					n++
				}
			}
		}
		add("lti_platforms", pass(n > 0, checkWarn), fmt.Sprint(n), "set-up")
	}
	return rep
}

// checkGooglePackage checks the Apps Script package: a valid manifest and
// the server's address in Code.gs.
func checkGooglePackage(b []byte, base string) error {
	files, err := unzip(b)
	if err != nil {
		return err
	}
	if err := integrations.ValidateAppsScriptManifest(files["appsscript.json"]); err != nil {
		return err
	}
	if !bytes.Contains(files["Code.gs"], []byte("'"+base+"'")) {
		return errors.New("Code.gs does not point at " + base)
	}
	return nil
}

// checkTeamsPackage checks the Teams package as Teams would on upload.
func checkTeamsPackage(b []byte, host string) error {
	files, err := unzip(b)
	if err != nil {
		return err
	}
	if err := integrations.ValidateTeamsManifest(files["manifest.json"], host); err != nil {
		return err
	}
	return integrations.ValidateTeamsIcons(files["color.png"], files["outline.png"])
}

func unzip(b []byte) (map[string][]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, 4<<20))
		rc.Close()
		if err != nil {
			return nil, err
		}
		out[f.Name] = data
	}
	return out, nil
}

func (s *Server) handleIntegrationChecks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.integrationChecks(r.Context()))
}

// checkTestTimeout bounds the optional outbound tests.
var checkTestTimeout = 5 * time.Second

// handleIntegrationCheckTest runs the optional outbound test of a check.
func (s *Server) handleIntegrationCheckTest(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("check")
	ctx, cancel := context.WithTimeout(r.Context(), checkTestTimeout)
	defer cancel()
	res := checkResult{ID: id, Doc: docsBase + "troubleshooting"}
	switch id {
	case "public_url":
		res.Status, res.Detail = s.testPublicURL(ctx)
	case "google_oauth":
		if s.d().google == nil {
			writeErr(w, http.StatusNotFound, "not_configured", "importing with a Google account is not set up")
			return
		}
		res.Doc = docsBase + "signed-in-google-import"
		switch err := s.d().google.client.TestCredentials(ctx); {
		case err == nil:
			res.Status = checkPass
		case errors.Is(err, integrations.ErrGoogleClient):
			res.Status, res.Detail = checkFail, "invalid_client"
		default:
			res.Status, res.Detail = checkWarn, "unreachable"
		}
	default:
		writeErr(w, http.StatusNotFound, "not_found", "this check has no test")
		return
	}
	s.audit(r.Context(), r, "", "integrations.check_test", "check", id, res.Status, nil)
	writeJSON(w, http.StatusOK, res)
}

// testPublicURL requests <public_url>/healthz from this server, as a
// vendor would reach it, and compares the clock with the answer's Date.
func (s *Server) testPublicURL(ctx context.Context) (string, string) {
	u := strings.TrimRight(s.cfg().Server.PublicURL, "/") + "/healthz"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return checkFail, "bad_url"
	}
	client := s.checkClient
	if client == nil {
		client = &http.Client{Timeout: checkTestTimeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		return checkFail, "unreachable"
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return checkFail, fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	if d, err := http.ParseTime(resp.Header.Get("Date")); err == nil {
		if skew := s.now().Sub(d); skew > 2*time.Minute || skew < -2*time.Minute {
			return checkWarn, "clock_skew"
		}
	}
	return checkPass, ""
}
