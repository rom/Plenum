package server

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/certreload"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/integrations/googletest"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/testtls"
)

func checksOf(t *testing.T, c *client) (checksReport, map[string]checkResult) {
	t.Helper()
	var rep checksReport
	r := c.do("GET", "/api/v1/admin/integrations/checks", nil)
	if r.code != 200 {
		t.Fatalf("checks: %d %s", r.code, r.body)
	}
	r.json(t, &rep)
	out := map[string]checkResult{}
	for _, g := range rep.Groups {
		for _, c := range g.Checks {
			out[c.ID] = c
		}
	}
	return rep, out
}

func expectChecks(t *testing.T, got map[string]checkResult, want map[string]string) {
	t.Helper()
	for id, st := range want {
		c, ok := got[id]
		if !ok {
			t.Errorf("%s: missing", id)
			continue
		}
		if c.Status != st {
			t.Errorf("%s: %s (%s), want %s", id, c.Status, c.Detail, st)
		}
		if !strings.HasPrefix(c.Doc, docsBase) {
			t.Errorf("%s: doc %q", id, c.Doc)
		}
	}
}

func goodChecksConfig(c *config.Config) {
	c.Server.PublicURL = "https://plenum.example.org"
	c.Server.HSTS = true
	c.Integrations.PowerPoint.AddinID = "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
	c.Integrations.Teams.AppID = "11111111-2222-4333-8444-555555555555"
	c.Integrations.Teams.EntraAppID = "0f0e0d0c-0b0a-4908-8706-050403020100"
	c.Integrations.Google.ClientID = "123-abc.apps.googleusercontent.com"
	c.Integrations.Google.ClientSecret = "secret"
}

func TestIntegrationChecks_LogicAllPass(t *testing.T) {
	e := newEnv(t, goodChecksConfig)
	e.srv.d().integ.fs = testIntegrationFS()
	rep, got := checksOf(t, e.admin)
	for id, c := range got {
		if c.Status != checkPass {
			t.Errorf("%s: %s %q", id, c.Status, c.Detail)
		}
	}
	if rep.Summary[checkPass] != len(got) || rep.Summary[checkFail] != 0 || len(rep.Groups) != 5 || rep.CheckedAt == 0 {
		t.Fatalf("%+v", rep)
	}
	if !got["public_url"].Test || !got["google_oauth"].Test || got["google_oauth"].Detail != "https://plenum.example.org/import/google" {
		t.Fatalf("tests: %+v %+v", got["public_url"], got["google_oauth"])
	}
	// Ids are reported so the administrator can pin them.
	if got["teams_ids"].Detail != "11111111-2222-4333-8444-555555555555" {
		t.Fatalf("teams ids: %+v", got["teams_ids"])
	}
}

func TestIntegrationChecks_NegativeMisconfigured(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.Server.PublicURL = "http://plenum.example.org"
		c.Integrations.Embed.Enabled = false
		c.Integrations.FrameAncestors = []string{"https://intranet.example.org"}
		c.Integrations.PresentFrom.AllowedHosts = []string{"files.example.org"}
	})
	_, got := checksOf(t, e.admin)
	expectChecks(t, got, map[string]string{
		"public_url": checkFail, "hsts": checkWarn, "embed_links": checkFail, "sources": checkFail, "tls_cert": checkPass, "clock": checkPass,
		"powerpoint_enabled": checkPass, "powerpoint_frame": checkFail, "powerpoint_manifest": checkFail, "powerpoint_id": checkWarn,
		"google_slides_frame": checkWarn, "google_slides_package": checkFail, "present_from": checkWarn, "google_oauth": checkWarn,
		"teams_frame": checkFail, "teams_package": checkFail, "teams_ids": checkWarn,
		"zoom_frame": checkFail, "zoom_page": checkFail, "zoom_https": checkFail,
	})
	if got["powerpoint_frame"].Detail == "" || got["google_oauth"].Test {
		t.Fatalf("%+v %+v", got["powerpoint_frame"], got["google_oauth"])
	}
	// With the sources but plain http, the manifests fail validation.
	e.srv.d().integ.fs = testIntegrationFS()
	_, got = checksOf(t, e.admin)
	expectChecks(t, got, map[string]string{"powerpoint_manifest": checkFail, "teams_package": checkFail, "google_slides_package": checkPass, "zoom_page": checkPass})
	// A broken Teams manifest fails its check.
	e.srv.d().integ.fs = brokenFS{testIntegrationFS()}
	_, got = checksOf(t, e.admin)
	if got["teams_package"].Status != checkFail || got["teams_package"].Detail == "" {
		t.Fatalf("%+v", got["teams_package"])
	}
}

func TestIntegrationChecks_BoundaryPartial(t *testing.T) {
	e := newEnv(t, goodChecksConfig, func(c *config.Config) {
		c.Integrations.FrameAncestors = []string{"https://teams.microsoft.com", "https://*.zoom.us"}
		c.Integrations.Zoom.Enabled = false
		c.Integrations.GoogleSlides.Enabled = false
		c.Integrations.PresentFrom.Enabled = false
		c.Integrations.Google.ClientID = "not-a-google-client"
	})
	e.srv.d().integ.fs = testIntegrationFS()
	rep, got := checksOf(t, e.admin)
	expectChecks(t, got, map[string]string{
		"teams_frame": checkWarn, "zoom_enabled": checkWarn, "google_slides_enabled": checkWarn, "google_oauth": checkWarn,
	})
	if got["teams_frame"].Detail != "https://teams.live.com" {
		t.Fatalf("missing hosts: %q", got["teams_frame"].Detail)
	}
	if _, ok := got["zoom_page"]; ok {
		t.Fatal("checks of a disabled integration reported")
	}
	for _, g := range rep.Groups {
		if g.ID == "zoom" && g.Enabled {
			t.Fatal("zoom group enabled")
		}
	}
	// Google OAuth on plain http fails: Google refuses such redirect URIs.
	e.cfg.Server.PublicURL = "http://plenum.example.org"
	e.srv.publicURL.Scheme = "http"
	_, got = checksOf(t, e.admin)
	expectChecks(t, got, map[string]string{"google_oauth": checkFail})
}

func TestIntegrationChecks_LogicLTI(t *testing.T) {
	e := newEnv(t, goodChecksConfig, func(c *config.Config) { c.LTI.Enabled = true })
	_, got := checksOf(t, e.admin)
	expectChecks(t, got, map[string]string{"lti_https": checkPass, "lti_platforms": checkWarn})
	if err := e.st.CreateLTIPlatform(t.Context(), &store.LTIPlatform{ID: model.NewID(), Name: "Moodle", Issuer: "https://lms.example.org",
		ClientID: "c", Deployments: []string{"1"}, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	_, got = checksOf(t, e.admin)
	expectChecks(t, got, map[string]string{"lti_platforms": checkPass})
}

func TestIntegrationChecks_SecurityAuthz(t *testing.T) {
	e := newEnv(t)
	presenter := e.user("p@example.com", auth.RolePresenter)
	for _, m := range []string{"GET /api/v1/admin/integrations/checks", "POST /api/v1/admin/integrations/checks/public_url/test"} {
		method, p, _ := strings.Cut(m, " ")
		if r := presenter.do(method, p, nil); r.code != 403 {
			t.Errorf("presenter %s: %d", m, r.code)
		}
		if r := e.client().do(method, p, nil); r.code != 401 {
			t.Errorf("anonymous %s: %d", m, r.code)
		}
	}
	nocsrf := *e.admin
	nocsrf.csrf = ""
	if r := nocsrf.do("POST", "/api/v1/admin/integrations/checks/public_url/test", nil); r.code != 403 {
		t.Fatalf("csrf: %d", r.code)
	}
	if r := e.admin.do("POST", "/api/v1/admin/integrations/checks/clock/test", nil); r.code != 404 {
		t.Fatalf("no test: %d", r.code)
	}
	if r := e.admin.do("POST", "/api/v1/admin/integrations/checks/google_oauth/test", nil); r.code != 404 {
		t.Fatalf("google not configured: %d", r.code)
	}
}

func TestIntegrationChecks_LogicTests(t *testing.T) {
	e := newEnv(t)
	test := func(id string) checkResult {
		t.Helper()
		var res checkResult
		r := e.admin.do("POST", "/api/v1/admin/integrations/checks/"+id+"/test", nil)
		if r.code != 200 {
			t.Fatalf("%s: %d %s", id, r.code, r.body)
		}
		r.json(t, &res)
		return res
	}
	// The public URL answers (here: the test server itself).
	e.cfg.Server.PublicURL = e.ts.URL
	if res := test("public_url"); res.Status != checkPass {
		t.Fatalf("reachable: %+v", res)
	}
	e.srv.now = func() time.Time { return time.Now().Add(10 * time.Minute) }
	if res := test("public_url"); res.Status != checkWarn || res.Detail != "clock_skew" {
		t.Fatalf("skew: %+v", res)
	}
	e.srv.now = time.Now
	missing := httptest.NewServer(http.NotFoundHandler())
	defer missing.Close()
	e.cfg.Server.PublicURL = missing.URL
	if res := test("public_url"); res.Status != checkFail || res.Detail != "HTTP 404" {
		t.Fatalf("404: %+v", res)
	}
	e.cfg.Server.PublicURL = "http://127.0.0.1:1"
	if res := test("public_url"); res.Status != checkFail || res.Detail != "unreachable" {
		t.Fatalf("unreachable: %+v", res)
	}
	e.cfg.Server.PublicURL = "http://bad host"
	if res := test("public_url"); res.Status != checkFail {
		t.Fatalf("bad url: %+v", res)
	}
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(300 * time.Millisecond) }))
	defer slow.Close()
	e.srv.checkClient = &http.Client{Timeout: 50 * time.Millisecond}
	e.cfg.Server.PublicURL = slow.URL
	if res := test("public_url"); res.Status != checkFail {
		t.Fatalf("timeout: %+v", res)
	}
	if !strings.Contains(e.logText(), "integrations.check_test") {
		t.Fatal("tests not audited")
	}

	// Google OAuth client test against the fake.
	ge := newGoogleEnv(t)
	gtest := func() checkResult {
		var res checkResult
		r := ge.admin.do("POST", "/api/v1/admin/integrations/checks/google_oauth/test", nil)
		r.json(t, &res)
		return res
	}
	if res := gtest(); res.Status != checkPass {
		t.Fatalf("google: %+v", res)
	}
	ge.srv.d().google.client.ClientSecret = "wrong"
	if res := gtest(); res.Status != checkFail || res.Detail != "invalid_client" {
		t.Fatalf("google wrong secret: %+v", res)
	}
	ge.srv.d().google.client.TokenURL = "https://unknown.invalid/token"
	if res := gtest(); res.Status != checkWarn || res.Detail != "unreachable" {
		t.Fatalf("google unreachable: %+v", res)
	}
	_ = googletest.Host
}

func writeCert(t *testing.T, dir string, notAfter time.Time) string {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "plenum.example.org"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: notAfter}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, notAfter.Format("20060102")+".pem")
	keyDER, _ := x509.MarshalECPrivateKey(key)
	b := append(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})...)
	if err := os.WriteFile(f, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestCertCheck_Boundary(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	for days, want := range map[int]string{100: checkPass, 20: checkWarn, 3: checkFail, -2: checkFail} {
		if r := certCheck(writeCert(t, dir, now.Add(time.Duration(days)*24*time.Hour+time.Hour)), nil, now); r.Status != want || r.Fix != "" {
			t.Errorf("%d days: %+v, want %s", days, r, want)
		}
	}
	if r := certCheck("", nil, now); r.Status != checkPass || r.Detail != "" {
		t.Fatal("no cert file")
	}
	bad := filepath.Join(dir, "bad.pem")
	_ = os.WriteFile(bad, []byte("not pem"), 0o600)
	for _, f := range []string{bad, filepath.Join(dir, "missing.pem")} {
		if r := certCheck(f, nil, now); r.Status != checkFail || r.Detail != "unreadable" || r.Fix != "unreadable" {
			t.Errorf("%s: %+v", f, r)
		}
	}
	junk := filepath.Join(dir, "junk.pem")
	_ = os.WriteFile(junk, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("junk")}), 0o600)
	if r := certCheck(junk, nil, now); r.Status != checkFail {
		t.Fatal("junk certificate")
	}
	// Through the endpoint.
	e := newEnv(t, func(c *config.Config) {
		c.Server.TLS.CertFile, c.Server.TLS.KeyFile = writeCert(t, dir, now.Add(10*24*time.Hour)), "k"
	})
	_, got := checksOf(t, e.admin)
	if got["tls_cert"].Status != checkWarn || got["tls_cert"].Detail != "10" && got["tls_cert"].Detail != "9" {
		t.Fatalf("%+v", got["tls_cert"])
	}
}

// writePair writes a certificate valid for days and its key.
func writePair(t *testing.T, cert, key string, days int) *testtls.Cert {
	t.Helper()
	c, err := testtls.NewUntil(time.Now().Add(time.Duration(days)*24*time.Hour + time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.WriteFiles(cert, key); err != nil {
		t.Fatal(err)
	}
	return c
}

// The check reports the certificate being served, not the file: a renewal
// that could not be loaded leaves the old one in use.
func TestCertCheck_ServedVersusOnDisk(t *testing.T) {
	dir := t.TempDir()
	cert, key := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	writePair(t, cert, key, 20)
	rl, err := certreload.New(certreload.Options{CertFile: cert, KeyFile: key, Interval: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t, func(c *config.Config) { c.Server.TLS.CertFile, c.Server.TLS.KeyFile = cert, key })
	e.srv.SetServedCert(rl)
	_, got := checksOf(t, e.admin)
	if c := got["tls_cert"]; c.Status != checkWarn || c.Fix != "" || (c.Detail != "20" && c.Detail != "19") {
		t.Fatalf("served: %+v", c)
	}

	// A good renewal on disk: the check loads it and reports it.
	writePair(t, cert, key, 90)
	bump(t, cert, key)
	_, got = checksOf(t, e.admin)
	if c := got["tls_cert"]; c.Status != checkPass || c.Fix != "" || (c.Detail != "90" && c.Detail != "89") {
		t.Fatalf("renewed: %+v", c)
	}

	// A broken renewal (key missing from the pair): the file would pass,
	// but the served certificate is still the 90-day one and the check
	// says the new one is not loaded.
	other := writePair(t, filepath.Join(dir, "o.pem"), filepath.Join(dir, "o.key"), 300)
	if err := os.WriteFile(cert, other.PEM, 0o600); err != nil {
		t.Fatal(err)
	}
	bump(t, cert)
	_, got = checksOf(t, e.admin)
	c := got["tls_cert"]
	if c.Status != checkWarn || c.Fix != "not_loaded" || c.Params["days"] == "" || c.Detail == "" || strings.Contains(c.Detail, "BEGIN") {
		t.Fatalf("not loaded: %+v", c)
	}
	if d := c.Params["days"]; d != "90" && d != "89" {
		t.Fatalf("days %s", d)
	}

	// Served certificate about to expire and the renewal broken: fail.
	r := certCheck(cert, rl, time.Now().Add(88*24*time.Hour))
	if r.Status != checkFail || r.Fix != "not_loaded" {
		t.Fatalf("%+v", r)
	}
	// With the proxy terminating TLS the check passes as before.
	if r := certCheck("", rl, time.Now()); r.Status != checkPass || r.Fix != "" {
		t.Fatalf("%+v", r)
	}
}

// bump moves files' modification time forward, so a rewrite within one
// clock tick is still a change.
func bump(t *testing.T, files ...string) {
	t.Helper()
	for _, f := range files {
		fi, err := os.Stat(f)
		if err != nil {
			t.Fatal(err)
		}
		mt := fi.ModTime().Add(2 * time.Second)
		if err := os.Chtimes(f, mt, mt); err != nil {
			t.Fatal(err)
		}
	}
}

func TestClockCheck_Boundary(t *testing.T) {
	build := "2026-06-01T00:00:00Z"
	b, _ := time.Parse(time.RFC3339, build)
	for name, tc := range map[string]struct {
		now   time.Time
		build string
		want  string
	}{
		"after build":       {b.Add(time.Hour), build, checkPass},
		"slightly before":   {b.Add(-time.Hour), build, checkPass},
		"day before build":  {b.Add(-48 * time.Hour), build, checkFail},
		"far future":        {b.AddDate(11, 0, 0), build, checkWarn},
		"no build date":     {clockFloor.Add(time.Hour), "", checkPass},
		"before floor":      {clockFloor.Add(-time.Hour), "", checkFail},
		"invalid build str": {clockFloor.AddDate(0, 1, 0), "yesterday", checkPass},
	} {
		if st, _ := clockCheck(tc.now, tc.build); st != tc.want {
			t.Errorf("%s: %s, want %s", name, st, tc.want)
		}
	}
}

func TestSourceMatches_Logic(t *testing.T) {
	for _, tc := range []struct {
		src, origin string
		want        bool
	}{
		{"https://*.officeapps.live.com", "https://euc-powerpoint.officeapps.live.com", true},
		{"https://*.officeapps.live.com", "https://officeapps.live.com", false},
		{"https://*.officeapps.live.com", "https://evilofficeapps.live.com", false},
		{"https://teams.microsoft.com", "https://teams.microsoft.com", true},
		{"https://teams.microsoft.com", "https://x.teams.microsoft.com", false},
		{"https://teams.microsoft.com:8443", "https://teams.microsoft.com", false},
		{"http://teams.microsoft.com", "https://teams.microsoft.com", false},
		{"'self'", "https://teams.microsoft.com", false},
		{"https://%zz", "https://teams.microsoft.com", false},
	} {
		if got := sourceMatches(tc.src, tc.origin); got != tc.want {
			t.Errorf("%s vs %s: %v", tc.src, tc.origin, got)
		}
	}
}

func TestPackageChecks_Negative(t *testing.T) {
	if err := checkGooglePackage([]byte("not a zip"), "https://x"); err == nil {
		t.Fatal("bad zip")
	}
	if err := checkTeamsPackage([]byte("not a zip"), "x"); err == nil {
		t.Fatal("bad zip")
	}
	e := newEnv(t, func(c *config.Config) { c.Server.PublicURL = "https://plenum.example.org" })
	e.srv.d().integ.fs = testIntegrationFS()
	zipped := e.client().do("GET", "/integrations/google-slides/plenum-google-slides.zip", nil).body
	if err := checkGooglePackage(zipped, "https://plenum.example.org"); err != nil {
		t.Fatal(err)
	}
	if err := checkGooglePackage(zipped, "https://elsewhere.example.org"); err == nil {
		t.Fatal("wrong address accepted")
	}
	teams := e.client().do("GET", "/integrations/teams/plenum-teams.zip", nil).body
	if err := checkTeamsPackage(teams, "plenum.example.org"); err != nil {
		t.Fatal(err)
	}
	if err := checkTeamsPackage(zipped, "plenum.example.org"); err == nil {
		t.Fatal("google package accepted as Teams package")
	}
}
