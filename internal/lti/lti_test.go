package lti_test

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/rom/plenum/internal/lti"
	"github.com/rom/plenum/internal/lti/ltitest"
)

func platformFor(p *ltitest.Platform) lti.Platform {
	return lti.Platform{Issuer: p.Issuer(), ClientID: p.ClientID, Deployments: []string{p.DeploymentID},
		Keys: &lti.KeySet{URL: p.JWKSURL(), Client: p.Client()}}
}

func TestValidate_ResourceLink(t *testing.T) {
	p := ltitest.New(t)
	c := p.Claims(lti.MsgResourceLink, "u1", []string{lti.RoleLearner}, "n1")
	c[lti.ClaimCustom] = map[string]any{"plenum": "x", "num": 3}
	l, err := lti.Validate(context.Background(), platformFor(p), p.Sign(t, c), "n1", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if l.Subject != "u1" || l.ResourceLink.ID != "link-1" || !l.IsLearner() || l.IsInstructor() || l.AGS == nil ||
		!l.AGS.Can(lti.ScopeScore) || l.NRPS == nil || l.Custom["plenum"] != "x" || l.Custom["num"] != "" || l.Context.ID != "course-1" {
		t.Fatalf("launch = %+v", l)
	}
}

func TestValidate_DeepLinking(t *testing.T) {
	p := ltitest.New(t)
	c := p.Claims(lti.MsgDeepLinking, "t1", []string{lti.RoleInstructor}, "n1")
	l, err := lti.Validate(context.Background(), platformFor(p), p.Sign(t, c), "n1", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if l.DeepLink == nil || !l.DeepLink.Accepts(lti.TypeResourceLink) || l.DeepLink.Accepts("file") || !l.IsInstructor() {
		t.Fatalf("launch = %+v", l)
	}
}

// Every check of the security framework rejects a bad token.
func TestValidate_SecurityNegative(t *testing.T) {
	p := ltitest.New(t)
	other := ltitest.New(t) // a different issuer with its own key
	ctx := context.Background()
	now := time.Now()
	base := func() map[string]any { return p.Claims(lti.MsgResourceLink, "u1", []string{lti.RoleLearner}, "n1") }
	pubDER, _ := x509.MarshalPKIXPublicKey(&p.Key.PublicKey)
	cases := []struct {
		name  string
		token func() string
		nonce string
		want  error
	}{
		{"bad signature (other key, same kid)", func() string { return ltitest.SignRS256(t, other.Key, p.KID, base()) }, "n1", lti.ErrSignature},
		{"unknown kid", func() string { return ltitest.SignRS256(t, other.Key, "nope", base()) }, "n1", lti.ErrSignature},
		{"alg none", func() string { return ltitest.Unsigned(base()) }, "n1", lti.ErrToken},
		{"HS256 with the public key (alg confusion)", func() string { return ltitest.SignHS256(t, pubDER, p.KID, base()) }, "n1", lti.ErrToken},
		{"wrong aud", func() string { c := base(); c["aud"] = "someone-else"; return p.Sign(t, c) }, "n1", lti.ErrToken},
		{"several aud without azp", func() string { c := base(); c["aud"] = []string{p.ClientID, "x"}; return p.Sign(t, c) }, "n1", lti.ErrToken},
		{"wrong azp", func() string { c := base(); c["azp"] = "x"; return p.Sign(t, c) }, "n1", lti.ErrToken},
		{"wrong iss", func() string { c := base(); c["iss"] = "https://evil.example"; return p.Sign(t, c) }, "n1", lti.ErrToken},
		{"expired", func() string {
			c := base()
			c["exp"] = now.Add(-time.Minute).Unix()
			c["iat"] = now.Add(-5 * time.Minute).Unix()
			return p.Sign(t, c)
		}, "n1", lti.ErrToken},
		{"iat in the future", func() string { c := base(); c["iat"] = now.Add(time.Hour).Unix(); return p.Sign(t, c) }, "n1", lti.ErrToken},
		{"iat too old", func() string { c := base(); c["iat"] = now.Add(-time.Hour).Unix(); return p.Sign(t, c) }, "n1", lti.ErrToken},
		{"no iat", func() string { c := base(); delete(c, "iat"); return p.Sign(t, c) }, "n1", lti.ErrToken},
		{"nonce mismatch", func() string { return p.Sign(t, base()) }, "other", lti.ErrNonce},
		{"no expected nonce", func() string { return p.Sign(t, base()) }, "", lti.ErrNonce},
		{"unknown deployment", func() string { c := base(); c[lti.ClaimDeploymentID] = "deploy-x"; return p.Sign(t, c) }, "n1", lti.ErrDeployment},
		{"missing deployment", func() string { c := base(); delete(c, lti.ClaimDeploymentID); return p.Sign(t, c) }, "n1", lti.ErrDeployment},
		{"wrong version", func() string { c := base(); c[lti.ClaimVersion] = "1.1"; return p.Sign(t, c) }, "n1", lti.ErrVersion},
		{"unknown message type", func() string {
			c := base()
			c[lti.ClaimMessageType] = "LtiSubmissionReviewRequest"
			return p.Sign(t, c)
		}, "n1", lti.ErrMessageType},
		{"no resource link", func() string { c := base(); delete(c, lti.ClaimResourceLink); return p.Sign(t, c) }, "n1", lti.ErrClaims},
		{"anonymous", func() string { c := base(); delete(c, "sub"); return p.Sign(t, c) }, "n1", lti.ErrClaims},
		{"deep link without settings", func() string {
			c := base()
			c[lti.ClaimMessageType] = lti.MsgDeepLinking
			return p.Sign(t, c)
		}, "n1", lti.ErrClaims},
		{"garbage", func() string { return "a.b.c" }, "n1", lti.ErrToken},
		{"too large", func() string { return strings.Repeat("a", 70<<10) }, "n1", lti.ErrToken},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := lti.Validate(ctx, platformFor(p), tc.token(), tc.nonce, now)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
	// No key set at all.
	if _, err := lti.Validate(ctx, lti.Platform{Issuer: p.Issuer(), ClientID: p.ClientID, Deployments: []string{p.DeploymentID}},
		p.Sign(t, base()), "n1", now); !errors.Is(err, lti.ErrSignature) {
		t.Fatalf("no keys: %v", err)
	}
}

// The key set is cached and refetched once for an unknown kid (platform
// key rotation), but not more often than MinRefresh.
func TestKeySet_RefetchOnUnknownKid(t *testing.T) {
	p := ltitest.New(t)
	clock := time.Now()
	ks := &lti.KeySet{URL: p.JWKSURL(), Client: p.Client(), MinRefresh: time.Minute, Now: func() time.Time { return clock }}
	pl := lti.Platform{Issuer: p.Issuer(), ClientID: p.ClientID, Deployments: []string{p.DeploymentID}, Keys: ks}
	tok := func() string { return p.Sign(t, p.Claims(lti.MsgResourceLink, "u", []string{lti.RoleLearner}, "n")) }
	for i := 0; i < 3; i++ {
		if _, err := lti.Validate(context.Background(), pl, tok(), "n", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if p.JWKSHits != 1 {
		t.Fatalf("JWKS fetched %d times, want 1 (cached)", p.JWKSHits)
	}
	p.RotateKey(t)
	// Within MinRefresh an unknown kid does not refetch.
	if _, err := lti.Validate(context.Background(), pl, tok(), "n", time.Now()); !errors.Is(err, lti.ErrSignature) {
		t.Fatalf("rotated within min refresh: %v", err)
	}
	clock = clock.Add(2 * time.Minute)
	if _, err := lti.Validate(context.Background(), pl, tok(), "n", time.Now()); err != nil {
		t.Fatalf("rotated key after refresh: %v", err)
	}
	if p.JWKSHits != 2 {
		t.Fatalf("JWKS fetched %d times, want 2", p.JWKSHits)
	}
}

func TestFetchJWKS_Errors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/500":
			w.WriteHeader(500)
		case "/big":
			_, _ = w.Write([]byte(strings.Repeat(" ", 300<<10)))
		case "/bad":
			_, _ = w.Write([]byte("{"))
		}
	}))
	defer srv.Close()
	for _, path := range []string{"/500", "/big", "/bad"} {
		if _, err := lti.FetchJWKS(context.Background(), nil, srv.URL+path); err == nil {
			t.Errorf("%s: no error", path)
		}
	}
	if _, err := lti.FetchJWKS(context.Background(), nil, "http://127.0.0.1:1/x"); err == nil {
		t.Error("unreachable: no error")
	}
	if _, err := lti.FetchJWKS(context.Background(), nil, "::bad"); err == nil {
		t.Error("bad url: no error")
	}
}

func TestRoles(t *testing.T) {
	cases := []struct {
		roles               []string
		instructor, learner bool
	}{
		{[]string{lti.RoleInstructor}, true, false},
		{[]string{lti.RoleTeachingAsst}, true, false},
		{[]string{lti.RoleContentDev}, true, false},
		{[]string{"Instructor"}, true, false},
		{[]string{lti.RoleLearner}, false, true},
		{[]string{"http://purl.imsglobal.org/vocab/lis/v2/membership/Learner#Learner"}, false, true},
		{[]string{"http://purl.imsglobal.org/vocab/lis/v2/institution/person#Instructor"}, false, false},
		{[]string{"http://purl.imsglobal.org/vocab/lis/v2/system/person#Administrator"}, false, false},
		{[]string{lti.RoleMentor}, false, false},
		{nil, false, false},
	}
	for _, c := range cases {
		l := &lti.Launch{Roles: c.roles}
		if l.IsInstructor() != c.instructor || l.IsLearner() != c.learner {
			t.Errorf("%v: instructor=%v learner=%v", c.roles, l.IsInstructor(), l.IsLearner())
		}
	}
	if (lti.Member{Roles: []string{"Learner"}}).IsLearner() != true {
		t.Error("member learner")
	}
	var a *lti.AGSEndpoint
	if a.Can(lti.ScopeScore) {
		t.Error("nil AGS grants nothing")
	}
}

func TestToolKey_SealOpenSign(t *testing.T) {
	k, err := lti.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	master := []byte("master-secret-0123456789-0123456789")
	sealed, err := k.Seal(master)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sealed, "PRIVATE") {
		t.Fatal("sealed key is plain")
	}
	back, err := lti.OpenKey(master, k.KID, sealed)
	if err != nil || !back.Private.Equal(k.Private) {
		t.Fatalf("open: %v", err)
	}
	// Wrong secret, wrong kid (bound as AAD), tampering.
	for name, f := range map[string]func() error{
		"secret": func() error {
			_, err := lti.OpenKey([]byte("other-secret-xxxxxxxxxxxxxxxxxxxxx"), k.KID, sealed)
			return err
		},
		"kid":    func() error { _, err := lti.OpenKey(master, "other", sealed); return err },
		"prefix": func() error { _, err := lti.OpenKey(master, k.KID, "v2."+sealed[3:]); return err },
		"base64": func() error { _, err := lti.OpenKey(master, k.KID, "v1.!!!"); return err },
		"short":  func() error { _, err := lti.OpenKey(master, k.KID, "v1.AAAA"); return err },
		"tampered": func() error {
			b := []byte(sealed)
			b[len(b)-2] ^= 1
			_, err := lti.OpenKey(master, k.KID, string(b))
			return err
		},
	} {
		if err := f(); !errors.Is(err, lti.ErrSealed) {
			t.Errorf("%s: %v", name, err)
		}
	}
	pub, err := k.PublicJSON()
	if err != nil || strings.Contains(pub, `"d"`) {
		t.Fatalf("public json leaks private part: %s", pub)
	}
	set, err := lti.JWKS([]string{pub})
	if err != nil {
		t.Fatal(err)
	}
	var ks jose.JSONWebKeySet
	if err := json.Unmarshal(set, &ks); err != nil || len(ks.Keys) != 1 || ks.Keys[0].KeyID != k.KID {
		t.Fatalf("jwks = %s", set)
	}
	if _, err := lti.JWKS([]string{"{"}); err == nil {
		t.Fatal("bad stored key accepted")
	}
	tok, err := k.Sign(map[string]any{"x": 1})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := jwt.ParseSigned(tok, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil || parsed.Headers[0].KeyID != k.KID {
		t.Fatalf("sign: %v", err)
	}
	var out map[string]any
	if err := parsed.Claims(&ks.Keys[0], &out); err != nil || out["x"].(float64) != 1 {
		t.Fatalf("verify: %v", err)
	}
}

func TestDeepLinkResponse(t *testing.T) {
	k, _ := lti.GenerateKey()
	now := time.Now()
	items := []lti.ContentItem{{Type: lti.TypeResourceLink, Title: "Quiz", URL: "https://plenum.example/lti/launch",
		Custom: map[string]string{"plenum_link": "x"}, LineItem: &lti.ContentLineItem{Label: "Quiz", ScoreMaximum: 10}}}
	tok, err := lti.DeepLinkResponse(k, "https://lms.example", "client-1", "dep-1", "data-1", "done", items, now)
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := jwt.ParseSigned(tok, []jose.SignatureAlgorithm{jose.RS256})
	var c map[string]any
	if err := parsed.Claims(&k.Private.PublicKey, &c); err != nil {
		t.Fatal(err)
	}
	if c["iss"] != "client-1" || c["aud"] != "https://lms.example" || c[lti.ClaimMessageType] != lti.MsgDeepLinkingResult ||
		c[lti.ClaimDLData] != "data-1" || c[lti.ClaimDeploymentID] != "dep-1" || c["nonce"] == "" || c[lti.ClaimDLMessage] != "done" {
		t.Fatalf("claims = %v", c)
	}
	ci := c[lti.ClaimDLContentItems].([]any)[0].(map[string]any)
	if ci["type"] != "ltiResourceLink" || ci["lineItem"].(map[string]any)["scoreMaximum"].(float64) != 10 {
		t.Fatalf("item = %v", ci)
	}
	// Without items and data the claims are still well formed.
	tok, _ = lti.DeepLinkResponse(k, "a", "b", "c", "", "", nil, now)
	parsed, _ = jwt.ParseSigned(tok, []jose.SignatureAlgorithm{jose.RS256})
	c = nil
	_ = parsed.Claims(&k.Private.PublicKey, &c)
	if _, ok := c[lti.ClaimDLData]; ok || c[lti.ClaimDLContentItems] == nil {
		t.Fatalf("claims = %v", c)
	}
}

func TestLogin(t *testing.T) {
	v := url.Values{"iss": {"https://lms"}, "login_hint": {"h"}, "target_link_uri": {"https://t/lti/launch"}, "lti_message_hint": {"m"},
		"client_id": {"c"}, "lti_deployment_id": {"d"}}
	r, err := lti.ParseLogin(v)
	if err != nil || r.ClientID != "c" || r.DeploymentID != "d" || r.MessageHint != "m" {
		t.Fatalf("%+v %v", r, err)
	}
	for _, k := range []string{"iss", "login_hint", "target_link_uri"} {
		w := url.Values{}
		for kk, vv := range v {
			if kk != k {
				w[kk] = vv
			}
		}
		if _, err := lti.ParseLogin(w); !errors.Is(err, lti.ErrLogin) {
			t.Errorf("missing %s accepted", k)
		}
	}
	v.Set("login_hint", strings.Repeat("x", 5000))
	if _, err := lti.ParseLogin(v); err == nil {
		t.Error("huge hint accepted")
	}
	u, err := lti.AuthRequestURL("https://lms/auth?x=1", "c", "https://t/lti/launch", "h", "m", "s", "n")
	if err != nil {
		t.Fatal(err)
	}
	pu, _ := url.Parse(u)
	q := pu.Query()
	if q.Get("x") != "1" || q.Get("response_type") != "id_token" || q.Get("response_mode") != "form_post" || q.Get("prompt") != "none" ||
		q.Get("scope") != "openid" || q.Get("nonce") != "n" || q.Get("state") != "s" || q.Get("lti_message_hint") != "m" {
		t.Fatalf("auth url = %s", u)
	}
	u, _ = lti.AuthRequestURL("https://lms/auth", "c", "r", "h", "", "s", "n")
	if strings.Contains(u, "lti_message_hint") {
		t.Fatal("empty message hint sent")
	}
	if _, err := lti.AuthRequestURL("not a url", "c", "r", "h", "", "s", "n"); err == nil {
		t.Fatal("bad endpoint accepted")
	}
	if lti.Origin("https://LMS.example:8443/a/b") != "https://lms.example:8443" || lti.Origin("nope") != "" {
		t.Fatal("origin")
	}
}

func servicesFor(t *testing.T, p *ltitest.Platform) (*lti.Services, lti.ServicePlatform) {
	k, err := lti.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	pub, _ := k.PublicJSON()
	jwks, _ := lti.JWKS([]string{pub})
	tool := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(jwks) }))
	t.Cleanup(tool.Close)
	p.ToolJWKS = tool.URL
	s := &lti.Services{HTTP: p.Client(), Key: func(context.Context) (*lti.ToolKey, error) { return k, nil }}
	return s, lti.ServicePlatform{ID: "p1", ClientID: p.ClientID, TokenURL: p.TokenURL()}
}

func TestServices_AGS(t *testing.T) {
	p := ltitest.New(t)
	s, sp := servicesFor(t, p)
	ctx := context.Background()
	li, err := s.FindOrCreateLineItem(ctx, sp, p.LineItemsURL(), lti.LineItem{Label: "Quiz", ScoreMaximum: 10, ResourceLinkID: "link-1", Tag: "plenum"})
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.FindOrCreateLineItem(ctx, sp, p.LineItemsURL(), lti.LineItem{Label: "Quiz", ScoreMaximum: 10, ResourceLinkID: "link-1", Tag: "plenum"})
	if err != nil || again.ID != li.ID || len(p.LineItems()) != 1 {
		t.Fatalf("not found again: %v %d", err, len(p.LineItems()))
	}
	given, max := 7.5, 10.0
	if err := s.PostScore(ctx, sp, li.ID, lti.Score{UserID: "u1", ScoreGiven: &given, ScoreMaximum: &max,
		ActivityProgress: lti.ActivityCompleted, GradingProgress: lti.GradingFullyGraded}); err != nil {
		t.Fatal(err)
	}
	sc := p.Scores(li.ID)
	if len(sc) != 1 || *sc[0].ScoreGiven != 7.5 || sc[0].Timestamp == "" {
		t.Fatalf("scores = %+v", sc)
	}
	// Transient failure is retryable.
	p.FailScores = 1
	err = s.PostScore(ctx, sp, li.ID, lti.Score{UserID: "u1", ActivityProgress: lti.ActivityInitialized, GradingProgress: lti.GradingNotReady})
	if !lti.Retryable(err) {
		t.Fatalf("503 not retryable: %v", err)
	}
	// A missing line item is permanent.
	err = s.PostScore(ctx, sp, p.Server.URL+"/lineitems/999", lti.Score{UserID: "u1", ActivityProgress: "Completed", GradingProgress: "FullyGraded"})
	var se *lti.ServiceError
	if !errors.As(err, &se) || se.Retry() || lti.Retryable(err) == true {
		t.Fatalf("404: %v", err)
	}
	if !strings.Contains(se.Error(), "404") {
		t.Fatal(se.Error())
	}
	if lti.Retryable(nil) {
		t.Fatal("nil retryable")
	}
	if _, err := lti.ScoresURL("::"); err == nil {
		t.Fatal("bad lineitem url")
	}
	if u, _ := lti.ScoresURL("https://lms/li/5?type=1"); u != "https://lms/li/5/scores?type=1" {
		t.Fatalf("scores url = %s", u)
	}
	// Tokens are cached; Forget drops them.
	if _, err := s.Token(ctx, sp, []string{lti.ScopeScore}); err != nil {
		t.Fatal(err)
	}
	s.Forget("p1")
	if _, err := s.Token(ctx, sp, []string{lti.ScopeScore}); err != nil {
		t.Fatal(err)
	}
}

func TestServices_TokenRejected(t *testing.T) {
	p := ltitest.New(t)
	s, sp := servicesFor(t, p)
	sp.ClientID = "not-registered"
	if _, err := s.Token(context.Background(), sp, []string{lti.ScopeScore}); err == nil {
		t.Fatal("token for a wrong client id")
	}
	s.Key = func(context.Context) (*lti.ToolKey, error) { return nil, errors.New("no key") }
	sp.ClientID = p.ClientID
	if _, err := s.Token(context.Background(), sp, []string{lti.ScopeLineItem}); err == nil {
		t.Fatal("no key")
	}
}

func TestServices_NRPS(t *testing.T) {
	p := ltitest.New(t)
	s, sp := servicesFor(t, p)
	p.SetMembers([]lti.Member{{UserID: "u1", Roles: []string{lti.RoleLearner}}, {UserID: "u2", Roles: []string{lti.RoleLearner}},
		{UserID: "t1", Roles: []string{lti.RoleInstructor}}})
	m, err := s.Members(context.Background(), sp, p.MembershipsURL())
	if err != nil || len(m) != 3 {
		t.Fatalf("members = %v %v", m, err)
	}
}
