package server

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	integrationsrc "github.com/rom/plenum/integrations"
	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/integrations"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/ratelimit"
)

func testIntegrationFS() fs.FS { return integrationsrc.FS() }

func TestIntegrations_LogicFilesAndPackages(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Server.PublicURL = "https://plenum.example.org" })
	e.srv.d().integ.fs = testIntegrationFS()
	c := e.client()
	r := c.do("GET", "/integrations/powerpoint/manifest.xml", nil)
	if r.code != 200 || !strings.HasPrefix(r.header.Get("Content-Type"), "application/xml") {
		t.Fatalf("manifest.xml: %d %s", r.code, r.header.Get("Content-Type"))
	}
	if err := integrations.ValidateOfficeManifest(r.body, "plenum.example.org"); err != nil {
		t.Fatal(err)
	}
	r = c.do("GET", "/integrations/teams/manifest.json", nil)
	if err := integrations.ValidateTeamsManifest(r.body, "plenum.example.org"); r.code != 200 || err != nil {
		t.Fatalf("manifest.json: %d %v", r.code, err)
	}
	r = c.do("GET", "/integrations/teams/plenum-teams.zip", nil)
	if r.code != 200 || r.header.Get("Content-Type") != "application/zip" || !strings.Contains(r.header.Get("Content-Disposition"), "plenum-teams.zip") {
		t.Fatalf("zip: %d %v", r.code, r.header)
	}
	zr, err := zip.NewReader(bytes.NewReader(r.body), int64(len(r.body)))
	if err != nil || len(zr.File) != 3 {
		t.Fatalf("zip: %v", err)
	}
	r = c.do("GET", "/integrations/google-slides/plenum-google-slides.zip", nil)
	if r.code != 200 || !bytes.HasPrefix(r.body, []byte("PK")) {
		t.Fatalf("google zip: %d", r.code)
	}
	if r := c.do("GET", "/integrations/google-slides/Code.gs", nil); r.code != 200 || !strings.Contains(string(r.body), "'https://plenum.example.org'") {
		t.Fatalf("Code.gs: %d", r.code)
	}
	// The Teams pages pin the SDK with SRI, and the CSP allows exactly it.
	tab := string(c.do("GET", "/integrations/teams/tab.html", nil).body)
	if !strings.Contains(tab, `src="`+teamsSDKURL+`"`) || !strings.Contains(tab, `integrity="sha384-`) {
		t.Fatal("teams SDK not pinned")
	}
	if !strings.Contains(string(c.do("GET", "/integrations/powerpoint/content.html", nil).body), officeJSHost+"/lib/1/hosted/office.js") {
		t.Fatal("office.js")
	}
	if r := c.do("GET", "/integrations/zoom/vendor/zoomappssdk-0.16.43.min.js", nil); r.code != 200 || !strings.Contains(r.header.Get("Content-Type"), "javascript") {
		t.Fatalf("zoom sdk: %d %s", r.code, r.header.Get("Content-Type"))
	}
	if r := c.do("GET", "/integrations/powerpoint/icon-32.png", nil); r.code != 200 || r.header.Get("Content-Type") != "image/png" {
		t.Fatalf("icon: %d", r.code)
	}
}

func TestIntegrations_SecurityPaths(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	if r := c.do("GET", "/integrations/teams/manifest.json", nil); r.code != 404 {
		t.Fatalf("no sources: %d", r.code)
	}
	e.srv.d().integ.fs = testIntegrationFS()
	for _, p := range []string{"/integrations/", "/integrations/teams", "/integrations/teams/", "/integrations/nope/x.js",
		"/integrations/teams/missing.js", "/integrations/zoom/vendor", "/integrations/teams/../../go.mod",
		"/integrations/%2e%2e/embed.go", "/integrations/embed.go", "/integrations/teams/.hidden"} {
		if r := c.do("GET", p, nil); r.code != 404 && r.code != 301 && r.code != 307 {
			t.Errorf("%s: %d", p, r.code)
		}
	}
	if r := c.do("POST", "/integrations/teams/manifest.json", nil); r.code != 405 {
		t.Fatalf("POST: %d", r.code)
	}
}

func TestIntegrations_NegativeDisabled(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.Integrations.Teams.Enabled = false
		c.Integrations.PowerPoint.Enabled = false
		c.Integrations.Zoom.Enabled = false
		c.Integrations.GoogleSlides.Enabled = false
	})
	e.srv.d().integ.fs = testIntegrationFS()
	for _, p := range []string{"/integrations/teams/manifest.json", "/integrations/teams/plenum-teams.zip", "/integrations/powerpoint/content.html",
		"/integrations/zoom/index.html", "/integrations/google-slides/Code.gs", "/integrations/shared/common.js"} {
		if r := e.client().do("GET", p, nil); r.code != 404 {
			t.Errorf("%s: %d", p, r.code)
		}
	}
	var o integrationsOverview
	e.admin.do("GET", "/api/v1/admin/integrations", nil).json(t, &o)
	for _, i := range o.Integrations {
		if i.Enabled {
			t.Errorf("%s enabled", i.ID)
		}
	}
}

func TestIntegrations_LogicAdminOverview(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Server.PublicURL = "https://plenum.example.org" })
	r := e.admin.do("GET", "/api/v1/admin/integrations", nil)
	var o integrationsOverview
	r.json(t, &o)
	if r.code != 200 || len(o.Integrations) != 4 || o.Host != "plenum.example.org" || !o.HTTPS || !o.Embed || o.EmbedTTLHours != 720 ||
		len(o.FrameAncestors) == 0 || !o.PresentFrom || len(o.AllowedHosts) == 0 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// Without built-in sources every integration reports the problem.
	for _, i := range o.Integrations {
		if i.Valid || i.Error == "" {
			t.Errorf("%s: %+v", i.ID, i)
		}
	}
	e.srv.d().integ.fs = testIntegrationFS()
	e.admin.do("GET", "/api/v1/admin/integrations", nil).json(t, &o)
	ids := map[string]integrationInfo{}
	for _, i := range o.Integrations {
		ids[i.ID] = i
		if !i.Valid || !i.Enabled || len(i.Files) == 0 {
			t.Errorf("%s: %+v", i.ID, i)
		}
	}
	if ids["teams"].Files[0].URL != "/integrations/teams/plenum-teams.zip" || !model.ValidID(strings.ReplaceAll(ids["teams"].AppID, "-", "")) {
		t.Fatalf("teams: %+v", ids["teams"])
	}
	// A broken manifest shows as invalid with the reason.
	e.srv.d().integ.fs = brokenFS{testIntegrationFS()}
	e.admin.do("GET", "/api/v1/admin/integrations", nil).json(t, &o)
	for _, i := range o.Integrations {
		if i.ID == "teams" && (i.Valid || i.Error == "") {
			t.Fatalf("broken teams manifest reported valid: %+v", i)
		}
	}
	presenter := e.user("p@example.com", auth.RolePresenter)
	if r := presenter.do("GET", "/api/v1/admin/integrations", nil); r.code != 403 {
		t.Fatalf("presenter: %d", r.code)
	}
	if r := e.client().do("GET", "/api/v1/admin/integrations", nil); r.code != 401 {
		t.Fatalf("anonymous: %d", r.code)
	}
}

// brokenFS replaces the Teams manifest with one that fails validation.
type brokenFS struct{ fs.FS }

func (b brokenFS) Open(name string) (fs.File, error) {
	if name == "teams/manifest.json" {
		return b.FS.Open("shared/integrations.css")
	}
	return b.FS.Open(name)
}

func TestDeriveCSP_Logic(t *testing.T) {
	base := "default-src 'self'; script-src 'self'; frame-ancestors 'none'"
	if got := deriveCSP(base, []string{"'self'", "https://a.example"}, []string{"https://cdn.example/x.js"}); got != "default-src 'self'; script-src 'self' https://cdn.example/x.js; frame-ancestors 'self' https://a.example" {
		t.Fatal(got)
	}
}

// ---- Present in Plenum (/present-from) ----

type presentFromEnv struct {
	*env
	upstream *httptest.Server
	pptx     []byte
}

type dnsMap map[string]string

func (d dnsMap) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	if ip, ok := d[host]; ok {
		return []netip.Addr{netip.MustParseAddr(ip)}, nil
	}
	return nil, errors.New("no such host")
}

func newPresentFromEnv(t *testing.T, opts ...envOpt) *presentFromEnv {
	e := newEnv(t, opts...)
	pe := &presentFromEnv{env: e, pptx: makePPTX(t, slideXML, slideXML)}
	var up *httptest.Server
	up = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/presentation/d/abcdefghijklmnop/export/pptx", "/deck.pptx":
			_, _ = w.Write(pe.pptx)
		case "/html":
			_, _ = w.Write([]byte("<html>sign in</html>"))
		case "/corrupt":
			_, _ = w.Write([]byte("PK\x03\x04 not really a zip"))
		case "/big":
			_, _ = w.Write(bytes.Repeat([]byte("PK\x03\x04"), 1<<19))
		case "/to-metadata":
			http.Redirect(w, r, "https://metadata.example.com:"+port(up)+"/x", http.StatusFound)
		case "/to-evil":
			http.Redirect(w, r, "https://evil.test/x", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(up.Close)
	pe.upstream = up
	f := e.srv.d().integ.fetcher
	f.AllowedHosts = []string{"example.com", "docs.example.com", "*.example.com"}
	f.Resolver = dnsMap{"example.com": "127.0.0.1", "docs.example.com": "127.0.0.1", "metadata.example.com": "169.254.169.254"}
	f.AddrAllowed = func(ip netip.Addr) bool { return ip.Unmap().IsLoopback() }
	f.RootCAs = up.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
	f.AnyPort = true
	f.MaxBytes = 1 << 20
	return pe
}

func port(ts *httptest.Server) string {
	u, _ := url.Parse(ts.URL)
	return u.Port()
}

func (pe *presentFromEnv) link(host, p string) string {
	return "https://" + host + ":" + port(pe.upstream) + p
}

func TestPresentFrom_LogicImportsDeck(t *testing.T) {
	pe := newPresentFromEnv(t)
	presenter := pe.user("p@example.com", auth.RolePresenter)
	r := presenter.do("POST", "/api/v1/present-from", map[string]any{"url": pe.link("example.com", "/deck.pptx"), "language": "sv"})
	var p model.Presentation
	r.json(t, &p)
	if r.code != 201 || p.ID == "" || !strings.Contains(p.Title, "Our priorities") || len(p.Slides) < 3 || p.Settings.Language != "sv" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if r := presenter.do("GET", "/api/v1/presentations/"+p.ID, nil); r.code != 200 {
		t.Fatalf("owner cannot read import: %d", r.code)
	}
	logs := pe.logText()
	if !strings.Contains(logs, "present_from.fetch") || !strings.Contains(logs, "presentation.present_from") {
		t.Fatal("not audited")
	}
}

func TestPresentFrom_LogicGoogleSlidesLink(t *testing.T) {
	pe := newPresentFromEnv(t)
	// A Google Slides editor link is turned into its PowerPoint export.
	f := pe.srv.d().integ.fetcher
	f.AllowedHosts = append(f.AllowedHosts, "docs.google.com")
	u, _ := f.CheckURL("https://docs.google.com/presentation/d/abcdefghijklmnop/edit#slide=id.p")
	if got := integrations.ExportURL(u).Path; got != "/presentation/d/abcdefghijklmnop/export/pptx" {
		t.Fatal(got)
	}
	r := pe.admin.do("POST", "/api/v1/present-from", map[string]any{"url": pe.link("docs.example.com", "/presentation/d/abcdefghijklmnop/export/pptx")})
	if r.code != 201 {
		t.Fatalf("%d %s", r.code, r.body)
	}
}

func TestPresentFrom_SecuritySSRF(t *testing.T) {
	pe := newPresentFromEnv(t)
	c := pe.admin
	for name, tc := range map[string]struct {
		url  string
		code int
		err  string
	}{
		"http":           {"http://example.com/deck.pptx", 400, "bad_url"},
		"file":           {"file:///etc/passwd", 400, "bad_url"},
		"userinfo":       {"https://user:pw@example.com/deck.pptx", 400, "bad_url"},
		"not allowed":    {"https://evil.test/deck.pptx", 403, "host_not_allowed"},
		"ip literal":     {"https://127.0.0.1:" + port(pe.upstream) + "/deck.pptx", 403, "host_not_allowed"},
		"metadata ip":    {"https://169.254.169.254/latest/meta-data/", 403, "host_not_allowed"},
		"private dns":    {pe.link("metadata.example.com", "/x"), 403, "host_not_allowed"},
		"redirect to ip": {pe.link("example.com", "/to-metadata"), 403, "host_not_allowed"},
		"redirect evil":  {pe.link("example.com", "/to-evil"), 403, "host_not_allowed"},
		"unresolvable":   {pe.link("nx.example.com", "/deck.pptx"), 502, "fetch_failed"},
		"not found":      {pe.link("example.com", "/missing"), 502, "fetch_failed"},
		"html":           {pe.link("example.com", "/html"), 422, "unsupported"},
		"corrupt":        {pe.link("example.com", "/corrupt"), 422, "unsupported"},
		"too large":      {pe.link("example.com", "/big"), 413, "too_large"},
		"empty":          {"", 400, "bad_url"},
	} {
		r := c.do("POST", "/api/v1/present-from", map[string]any{"url": tc.url})
		if r.code != tc.code || r.errCode() != tc.err {
			t.Errorf("%s: %d %s", name, r.code, r.body)
		}
		if strings.Contains(string(r.body), "sign in") || strings.Contains(string(r.body), "127.0.0.1") {
			t.Errorf("%s: upstream details leaked: %s", name, r.body)
		}
	}
	if !strings.Contains(pe.logText(), "outcome=denied") {
		t.Fatal("denied downloads not audited")
	}
}

func TestPresentFrom_SecurityAuthzAndInput(t *testing.T) {
	pe := newPresentFromEnv(t)
	body := map[string]any{"url": pe.link("example.com", "/deck.pptx")}
	analyst := pe.user("a@example.com", auth.RoleAnalyst)
	if r := analyst.do("POST", "/api/v1/present-from", body); r.code != 403 {
		t.Fatalf("analyst: %d", r.code)
	}
	if r := pe.client().do("POST", "/api/v1/present-from", body); r.code != 401 {
		t.Fatalf("anonymous: %d", r.code)
	}
	nocsrf := *pe.admin
	nocsrf.csrf = ""
	if r := nocsrf.do("POST", "/api/v1/present-from", body); r.code != 403 {
		t.Fatalf("csrf: %d", r.code)
	}
	for _, b := range []any{"nope", `{"url":"x","evil":1}`, `{"url":"` + strings.Repeat("a", 5000) + `"}`} {
		if r := pe.admin.do("POST", "/api/v1/present-from", b); r.code != 400 && r.code != 413 {
			t.Errorf("%.30v: %d", b, r.code)
		}
	}
	if r := pe.admin.do("POST", "/api/v1/present-from", map[string]any{"url": "https://example.com/" + strings.Repeat("a", 2100)}); r.code != 400 {
		t.Fatalf("long url: %d", r.code)
	}
	pe.srv.d().integ.presentLim = ratelimit.New(1, 1, 10)
	pe.admin.do("POST", "/api/v1/present-from", body)
	if r := pe.admin.do("POST", "/api/v1/present-from", body); r.code != 429 {
		t.Fatalf("rate limit: %d", r.code)
	}
	pe.cfg.Integrations.PresentFrom.Enabled = false
	if r := pe.admin.do("POST", "/api/v1/present-from", body); r.code != 404 {
		t.Fatalf("disabled: %d", r.code)
	}
}

func TestPresentFrom_ResilienceTimeout(t *testing.T) {
	pe := newPresentFromEnv(t, func(c *config.Config) { c.Integrations.PresentFrom.Timeout = 200 * time.Millisecond })
	release := make(chan struct{})
	slow := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	defer close(release)
	pe.srv.d().integ.fetcher.RootCAs = slow.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
	start := time.Now()
	r := pe.admin.do("POST", "/api/v1/present-from", map[string]any{"url": "https://example.com:" + port(slow) + "/deck.pptx"})
	if r.code != 502 || time.Since(start) > 3*time.Second {
		t.Fatalf("%d after %v", r.code, time.Since(start))
	}
}
