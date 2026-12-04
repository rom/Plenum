package server

import (
	"bytes"
	"compress/flate"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/auth/samltest"
	"github.com/rom/plenum/internal/config"
)

const samlIdPEntity = "https://idp.test/saml"

func samlEnv(t *testing.T, idp *samltest.IdP, mod func(*config.Config)) *env {
	t.Helper()
	path := filepath.Join(t.TempDir(), "idp.xml")
	if err := os.WriteFile(path, idp.Metadata(), 0o600); err != nil {
		t.Fatal(err)
	}
	return newEnv(t, func(c *config.Config) {
		c.Auth.SAML.Enabled = true
		c.Auth.SAML.Name = "Contoso SAML"
		c.Auth.SAML.IDPMetadataFile = path
		c.Auth.SAML.RoleMapping = map[string]string{"plenum-admins": "admin"}
		if mod != nil {
			mod(c)
		}
	})
}

// samlStart runs /start and returns the request ID, relay state and the
// signed state cookie (sent by hand: it is Secure and the test server is
// plain http).
func samlStart(t *testing.T, c *client) (reqID, relay string, cookie *http.Cookie) {
	t.Helper()
	r := c.raw("GET", "/api/v1/auth/saml/start", nil, nil)
	if r.code != http.StatusFound {
		t.Fatalf("start: %d %s", r.code, r.body)
	}
	return parseSAMLStart(t, r)
}

// parseSAMLStart reads the request ID, relay state and state cookie from a
// /start response.
func parseSAMLStart(t *testing.T, r resp) (reqID, relay string, cookie *http.Cookie) {
	t.Helper()
	loc, _ := url.Parse(r.header.Get("Location"))
	raw, _ := base64.StdEncoding.DecodeString(loc.Query().Get("SAMLRequest"))
	xml, err := io.ReadAll(flate.NewReader(bytes.NewReader(raw)))
	if err != nil {
		t.Fatal(err)
	}
	s := string(xml)
	i := strings.Index(s, `ID="`) + 4
	reqID = s[i : i+strings.IndexByte(s[i:], '"')]
	for _, ck := range (&http.Response{Header: r.header}).Cookies() {
		if ck.Name == samlCookie {
			cookie = ck
		}
	}
	if cookie == nil || !cookie.Secure || cookie.SameSite != http.SameSiteNoneMode || !cookie.HttpOnly {
		t.Fatalf("state cookie %+v", cookie)
	}
	return reqID, loc.Query().Get("RelayState"), cookie
}

func (e *env) samlOpts(reqID string) samltest.Options {
	return samltest.Options{RequestID: reqID, ACS: e.cfg.SAMLACSURL(), Audience: e.cfg.SAMLEntityID(),
		NameID: "nils@example.se", SignAssertion: true,
		Attributes: map[string][]string{"email": {"nils@example.se"}, "displayName": {"Nils Ek"}}}
}

func samlPost(t *testing.T, c *client, cookie *http.Cookie, form url.Values) resp {
	t.Helper()
	hdr := map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Origin": "https://idp.test"}
	if cookie != nil {
		hdr["Cookie"] = cookie.Name + "=" + cookie.Value
	}
	return c.raw("POST", "/api/v1/auth/saml/acs", strings.NewReader(form.Encode()), hdr)
}

func samlLogin(t *testing.T, e *env, idp *samltest.IdP, c *client, mod func(*samltest.Options)) resp {
	t.Helper()
	reqID, relay, ck := samlStart(t, c)
	o := e.samlOpts(reqID)
	if mod != nil {
		mod(&o)
	}
	return samlPost(t, c, ck, url.Values{"SAMLResponse": {samltest.Encode(idp.Response(o))}, "RelayState": {relay}})
}

func TestSAMLFlow_Logic(t *testing.T) {
	idp := samltest.New(samlIdPEntity, false)
	e := samlEnv(t, idp, nil)
	var info map[string]any
	e.client().do("GET", "/api/v1/info", nil).json(t, &info)
	if info["saml"] != "Contoso SAML" {
		t.Fatal(info["saml"])
	}
	md := e.client().raw("GET", "/api/v1/auth/saml/metadata", nil, nil)
	if md.code != 200 || !strings.Contains(md.header.Get("Content-Type"), "samlmetadata+xml") || !bytes.Contains(md.body, []byte(e.cfg.SAMLACSURL())) {
		t.Fatal(md.code, string(md.body))
	}
	c := e.client()
	r := samlLogin(t, e, idp, c, func(o *samltest.Options) { o.Attributes["groups"] = []string{"plenum-admins"} })
	if r.code != http.StatusSeeOther || r.header.Get("Location") != "/dashboard" {
		t.Fatalf("%d %s", r.code, r.header.Get("Location"))
	}
	c.refreshCSRF()
	var me meResponse
	c.do("GET", "/api/v1/auth/me", nil).json(t, &me)
	if me.User == nil || me.User.Email != "nils@example.se" || me.User.Role != "admin" || me.User.Name != "Nils Ek" {
		t.Fatalf("%+v", me.User)
	}
	if !strings.HasPrefix(me.User.OIDCSubject, "saml|"+samlIdPEntity+"|") {
		t.Fatal(me.User.OIDCSubject)
	}
	// The next login updates the role from the IdP.
	c2 := e.client()
	if r := samlLogin(t, e, idp, c2, nil); r.code != http.StatusSeeOther || r.header.Get("Location") != "/dashboard" {
		t.Fatal(r.code, r.header.Get("Location"))
	}
	if u, _ := e.st.GetUserByEmail(context.Background(), "nils@example.se"); u.Role != "presenter" {
		t.Fatal(u.Role)
	}
	var ov map[string]any
	e.admin.do("GET", "/api/v1/admin/overview", nil).json(t, &ov)
	saml := ov["sso"].(map[string]any)["saml"].(map[string]any)
	if saml["idp_entity_id"] != samlIdPEntity || saml["acs_url"] != e.cfg.SAMLACSURL() {
		t.Fatal(saml)
	}
	if !strings.Contains(e.logText(), "auth.login") {
		t.Fatal("no audit")
	}
}

func TestSAMLFlow_Security(t *testing.T) {
	idp := samltest.New(samlIdPEntity, false)
	e := samlEnv(t, idp, nil)
	loc := func(r resp) string { return r.header.Get("Location") }

	t.Run("no state cookie", func(t *testing.T) {
		c := e.client()
		reqID, relay, _ := samlStart(t, c)
		r := samlPost(t, e.client(), nil, url.Values{"SAMLResponse": {samltest.Encode(idp.Response(e.samlOpts(reqID)))}, "RelayState": {relay}})
		if !strings.Contains(loc(r), "sso_state") {
			t.Fatal(loc(r))
		}
	})
	t.Run("forged cookie", func(t *testing.T) {
		c := e.client()
		reqID, relay, ck := samlStart(t, c)
		ck.Value = "x" + ck.Value
		r := samlPost(t, e.client(), ck, url.Values{"SAMLResponse": {samltest.Encode(idp.Response(e.samlOpts(reqID)))}, "RelayState": {relay}})
		if !strings.Contains(loc(r), "sso_state") {
			t.Fatal(loc(r))
		}
	})
	t.Run("relay state mismatch", func(t *testing.T) {
		c := e.client()
		reqID, _, ck := samlStart(t, c)
		r := samlPost(t, c, ck, url.Values{"SAMLResponse": {samltest.Encode(idp.Response(e.samlOpts(reqID)))}, "RelayState": {"other"}})
		if !strings.Contains(loc(r), "sso_state") {
			t.Fatal(loc(r))
		}
	})
	t.Run("request used twice", func(t *testing.T) {
		c := e.client()
		reqID, relay, ck := samlStart(t, c)
		form := url.Values{"SAMLResponse": {samltest.Encode(idp.Response(e.samlOpts(reqID)))}, "RelayState": {relay}}
		if r := samlPost(t, c, ck, form); loc(r) != "/dashboard" {
			t.Fatal(loc(r))
		}
		if r := samlPost(t, c, ck, form); !strings.Contains(loc(r), "sso_state") {
			t.Fatal("replayed POST accepted:", loc(r))
		}
	})
	t.Run("in response to another request", func(t *testing.T) {
		c := e.client()
		other, _, _ := samlStart(t, e.client())
		_, relay, ck := samlStart(t, c)
		r := samlPost(t, c, ck, url.Values{"SAMLResponse": {samltest.Encode(idp.Response(e.samlOpts(other)))}, "RelayState": {relay}})
		if !strings.Contains(loc(r), "sso_failed") {
			t.Fatal(loc(r))
		}
	})
	t.Run("assertion replay", func(t *testing.T) {
		c := e.client()
		reqID, relay, ck := samlStart(t, c)
		o := e.samlOpts(reqID)
		o.AssertionID = "_seen-before"
		if err := e.st.RecordSAMLAssertion(context.Background(), samlIdPEntity, "_seen-before", time.Now().Add(time.Hour).UnixMilli()); err != nil {
			t.Fatal(err)
		}
		r := samlPost(t, c, ck, url.Values{"SAMLResponse": {samltest.Encode(idp.Response(o))}, "RelayState": {relay}})
		if !strings.Contains(loc(r), "sso_replay") {
			t.Fatal(loc(r))
		}
	})
	t.Run("unsigned", func(t *testing.T) {
		r := samlLogin(t, e, idp, e.client(), func(o *samltest.Options) { o.SignAssertion = false })
		if !strings.Contains(loc(r), "sso_failed") {
			t.Fatal(loc(r))
		}
	})
	t.Run("wrong key", func(t *testing.T) {
		evil := samltest.New(samlIdPEntity, false)
		c := e.client()
		reqID, relay, ck := samlStart(t, c)
		r := samlPost(t, c, ck, url.Values{"SAMLResponse": {samltest.Encode(evil.Response(e.samlOpts(reqID)))}, "RelayState": {relay}})
		if !strings.Contains(loc(r), "sso_failed") {
			t.Fatal(loc(r))
		}
	})
	t.Run("expired state", func(t *testing.T) {
		c := e.client()
		reqID, relay, ck := samlStart(t, c)
		e.srv.now = func() time.Time { return time.Now().Add(time.Hour) }
		defer func() { e.srv.now = time.Now }()
		r := samlPost(t, c, ck, url.Values{"SAMLResponse": {samltest.Encode(idp.Response(e.samlOpts(reqID)))}, "RelayState": {relay}})
		if !strings.Contains(loc(r), "sso_expired") {
			t.Fatal(loc(r))
		}
	})
	t.Run("bad form", func(t *testing.T) {
		c := e.client()
		_, _, ck := samlStart(t, c)
		r := c.raw("POST", "/api/v1/auth/saml/acs", strings.NewReader("%zz"), map[string]string{
			"Content-Type": "application/x-www-form-urlencoded", "Cookie": ck.Name + "=" + ck.Value})
		if !strings.Contains(loc(r), "sso_failed") {
			t.Fatal(loc(r))
		}
	})
	t.Run("no e-mail", func(t *testing.T) {
		r := samlLogin(t, e, idp, e.client(), func(o *samltest.Options) {
			o.Attributes, o.NameID, o.NameIDFormat = nil, "opaque-id", "urn:oasis:names:tc:SAML:2.0:nameid-format:persistent"
		})
		if !strings.Contains(loc(r), "sso_account") {
			t.Fatal(loc(r))
		}
	})
	t.Run("disabled account", func(t *testing.T) {
		u, _ := e.st.GetUserByEmail(context.Background(), "nils@example.se")
		u.Disabled = true
		_ = e.st.UpdateUser(context.Background(), u)
		defer func() { u.Disabled = false; _ = e.st.UpdateUser(context.Background(), u) }()
		r := samlLogin(t, e, idp, e.client(), nil)
		if !strings.Contains(loc(r), "sso_disabled") {
			t.Fatal(loc(r))
		}
	})
	t.Run("linking disabled", func(t *testing.T) {
		e.cfg.Auth.SAML.LinkByEmail = false
		defer func() { e.cfg.Auth.SAML.LinkByEmail = true }()
		r := samlLogin(t, e, idp, e.client(), func(o *samltest.Options) {
			o.NameID, o.Attributes = "admin@example.com", map[string][]string{"email": {"admin@example.com"}}
		})
		if !strings.Contains(loc(r), "sso_account") {
			t.Fatal(loc(r))
		}
	})
}

func TestSAMLFlow_LogicMFAContext(t *testing.T) {
	idp := samltest.New(samlIdPEntity, true)
	e := samlEnv(t, idp, func(c *config.Config) {
		c.Auth.RequireMFARoles = []string{"presenter"}
		c.Auth.SAML.MFAAuthnContexts = []string{"urn:mfa"}
	})
	c := e.client()
	samlLogin(t, e, idp, c, func(o *samltest.Options) { o.AuthnContext = "urn:mfa" })
	c.refreshCSRF()
	var me meResponse
	c.do("GET", "/api/v1/auth/me", nil).json(t, &me)
	if !me.MFARequired || me.MFAPending {
		t.Fatalf("%+v", me)
	}
	c2 := e.client()
	samlLogin(t, e, idp, c2, nil)
	c2.refreshCSRF()
	c2.do("GET", "/api/v1/auth/me", nil).json(t, &me)
	if !me.MFAPending {
		t.Fatal("password-only IdP login satisfied MFA")
	}
}

func TestSAMLFlow_Negative(t *testing.T) {
	e := newEnv(t)
	for _, p := range []string{"/api/v1/auth/saml/metadata", "/api/v1/auth/saml/start"} {
		if r := e.client().raw("GET", p, nil, nil); r.code != 404 {
			t.Fatal(p, r.code)
		}
	}
	if r := e.client().raw("POST", "/api/v1/auth/saml/acs", nil, nil); r.code != 404 {
		t.Fatal(r.code)
	}
	var info map[string]any
	e.client().do("GET", "/api/v1/info", nil).json(t, &info)
	if info["saml"] != "" {
		t.Fatal(info["saml"])
	}
	if e.srv.SSOError() != nil {
		t.Fatal(e.srv.SSOError())
	}
	quick, stop := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer stop()
	e.srv.runSAMLRefresh(quick) // nothing to refresh without SAML
}

func TestSAMLFlow_Resilience(t *testing.T) {
	// Metadata URL unreachable: start redirects with sso_unavailable and
	// the refresh loop keeps running.
	e := newEnv(t, func(c *config.Config) {
		c.Auth.SAML.Enabled = true
		c.Auth.SAML.IDPMetadataURL = "https://127.0.0.1:1/metadata"
	})
	r := e.client().raw("GET", "/api/v1/auth/saml/start", nil, nil)
	if !strings.Contains(r.header.Get("Location"), "sso_unavailable") {
		t.Fatal(r.code, r.header.Get("Location"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	e.srv.runSAMLRefresh(ctx)
	if !strings.Contains(e.logText(), "saml metadata refresh failed") {
		t.Fatal("refresh failure not logged")
	}
	var ov map[string]any
	e.admin.do("GET", "/api/v1/admin/overview", nil).json(t, &ov)
	if s := ov["sso"].(map[string]any)["saml"].(map[string]any); s["last_error"] == "" {
		t.Fatal(s)
	}
	// An unreadable SP key is a startup error.
	bad := newEnv(t, func(c *config.Config) {
		c.Auth.SAML.Enabled = true
		c.Auth.SAML.IDPMetadataURL = "https://127.0.0.1:1/metadata"
		c.Auth.SAML.SPCertFile, c.Auth.SAML.SPKeyFile = "/nonexistent/c", "/nonexistent/k"
	})
	if bad.srv.SSOError() == nil {
		t.Fatal("missing key accepted")
	}
	var ov2 map[string]any
	bad.admin.do("GET", "/api/v1/admin/overview", nil).json(t, &ov2)
	b, _ := json.Marshal(ov2["sso"])
	if !strings.Contains(string(b), "sp_cert_file") {
		t.Fatal(string(b))
	}
	// Purging SAML state works.
	_ = e.st.CreateSAMLRequest(context.Background(), "_old", 1)
	e.srv.purge(context.Background())
	if err := e.st.ConsumeSAMLRequest(context.Background(), "_old", 0); err == nil {
		t.Fatal("expired request not purged")
	}
	_ = auth.ErrSAMLUnavailable
}
