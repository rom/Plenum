// Package ltitest is a fake LTI 1.3 platform (an LMS) for tests: an issuer
// with its own RSA key and JWKS endpoint, an OAuth 2 token endpoint that
// checks the tool's signed client assertion, AGS line item and score
// endpoints and an NRPS membership endpoint. It signs launch id_tokens
// exactly as a platform would, and can be told to misbehave (wrong key,
// HMAC "signature", unsigned tokens) for negative tests.
package ltitest

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/rom/plenum/internal/lti"
)

// Platform is a fake LMS.
type Platform struct {
	Server       *httptest.Server
	Key          *rsa.PrivateKey
	KID          string
	ClientID     string
	DeploymentID string
	// ToolJWKS is the tool's JWKS URL; the token endpoint verifies client
	// assertions with it. Set by the test once the tool runs.
	ToolJWKS string
	// ToolClient fetches the tool's JWKS (defaults to http.DefaultClient).
	ToolClient *http.Client
	// FailScores makes the next n score posts fail with HTTP FailStatus
	// (503 when 0).
	FailScores int
	FailStatus int
	// ScoreHook, when set, runs at the start of every score post (before
	// the platform locks its state, so it may call the platform).
	ScoreHook func()

	mu        sync.Mutex
	lineItems map[string]*lti.LineItem
	scores    map[string][]lti.Score // line item id -> scores
	members   []lti.Member
	tokens    int
	JWKSHits  int
	nextItem  int
}

// New starts a fake platform.
func New(t testing.TB) *Platform {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &Platform{Key: k, KID: "platform-key-1", ClientID: "plenum-client-1", DeploymentID: "deploy-1",
		lineItems: map[string]*lti.LineItem{}, scores: map[string][]lti.Score{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /jwks", p.handleJWKS)
	mux.HandleFunc("POST /token", p.handleToken)
	mux.HandleFunc("GET /lineitems", p.handleListItems)
	mux.HandleFunc("POST /lineitems", p.handleCreateItem)
	mux.HandleFunc("POST /lineitems/{id}/scores", p.handleScore)
	mux.HandleFunc("GET /memberships", p.handleMembers)
	mux.HandleFunc("GET /auth", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	p.Server = httptest.NewTLSServer(mux)
	t.Cleanup(p.Server.Close)
	return p
}

// Issuer is the platform's issuer (its base URL).
func (p *Platform) Issuer() string { return p.Server.URL }

// AuthURL is the OIDC authorization endpoint.
func (p *Platform) AuthURL() string { return p.Server.URL + "/auth" }

// JWKSURL is the platform's key set.
func (p *Platform) JWKSURL() string { return p.Server.URL + "/jwks" }

// TokenURL is the OAuth 2 token endpoint.
func (p *Platform) TokenURL() string { return p.Server.URL + "/token" }

// LineItemsURL is the AGS line items container of the test course.
func (p *Platform) LineItemsURL() string { return p.Server.URL + "/lineitems" }

// MembershipsURL is the NRPS endpoint of the test course.
func (p *Platform) MembershipsURL() string { return p.Server.URL + "/memberships" }

// Client is an HTTP client that trusts the platform's test certificate.
func (p *Platform) Client() *http.Client { return p.Server.Client() }

// RotateKey replaces the platform's signing key (new kid).
func (p *Platform) RotateKey(t testing.TB) {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	p.Key, p.KID = k, p.KID+"r"
	p.mu.Unlock()
}

func (p *Platform) handleJWKS(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	p.JWKSHits++
	set := jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &p.Key.PublicKey, KeyID: p.KID, Algorithm: "RS256", Use: "sig"}}}
	p.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(set)
}

// Claims returns base claims of a launch of the given message type for a
// user with the given roles.
func (p *Platform) Claims(msgType, sub string, roles []string, nonce string) map[string]any {
	now := time.Now()
	c := map[string]any{
		"iss": p.Issuer(), "sub": sub, "aud": p.ClientID, "nonce": nonce,
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
		lti.ClaimMessageType: msgType, lti.ClaimVersion: lti.Version, lti.ClaimDeploymentID: p.DeploymentID,
		lti.ClaimRoles:   roles,
		lti.ClaimContext: map[string]any{"id": "course-1", "label": "BIO101", "title": "Biology 101"},
		"name":           "Test Person " + sub, "email": sub + "@school.example.org",
	}
	switch msgType {
	case lti.MsgResourceLink:
		c[lti.ClaimResourceLink] = map[string]any{"id": "link-1", "title": "Week 1 quiz"}
		c[lti.ClaimAGS] = map[string]any{"scope": []string{lti.ScopeLineItem, lti.ScopeScore, lti.ScopeResultReadOnly},
			"lineitems": p.LineItemsURL()}
		c[lti.ClaimNRPS] = map[string]any{"context_memberships_url": p.MembershipsURL(), "service_versions": []string{"2.0"}}
	case lti.MsgDeepLinking:
		c[lti.ClaimDeepLinkSettings] = map[string]any{"deep_link_return_url": p.Server.URL + "/deeplink/return",
			"accept_types": []string{"ltiResourceLink"}, "accept_presentation_document_targets": []string{"iframe", "window"},
			"accept_lineitem": true, "data": "opaque-platform-data"}
	}
	return c
}

// Sign signs claims with the platform key (RS256).
func (p *Platform) Sign(t testing.TB, claims map[string]any) string {
	t.Helper()
	p.mu.Lock()
	k, kid := p.Key, p.KID
	p.mu.Unlock()
	return SignRS256(t, k, kid, claims)
}

// SignRS256 signs claims with any RSA key.
func SignRS256(t testing.TB, k *rsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	s, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: k}, (&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", kid))
	if err != nil {
		t.Fatal(err)
	}
	out, err := jwt.Signed(s).Claims(claims).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// SignHS256 "signs" claims with HMAC using the given secret (for example
// the platform's public key bytes): the algorithm confusion attack.
func SignHS256(t testing.TB, secret []byte, kid string, claims map[string]any) string {
	t.Helper()
	s, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.HS256, Key: secret}, (&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", kid))
	if err != nil {
		t.Fatal(err)
	}
	out, err := jwt.Signed(s).Claims(claims).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Unsigned builds an alg "none" token.
func Unsigned(claims map[string]any) string {
	enc := func(v any) string {
		b, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	return enc(map[string]string{"alg": "none", "typ": "JWT"}) + "." + enc(claims) + "."
}

// handleToken implements the client credentials grant with a JWT client
// assertion verified against the tool's JWKS.
func (p *Platform) handleToken(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	if r.PostForm.Get("grant_type") != "client_credentials" ||
		r.PostForm.Get("client_assertion_type") != "urn:ietf:params:oauth:client-assertion-type:jwt-bearer" {
		http.Error(w, `{"error":"unsupported_grant_type"}`, http.StatusBadRequest)
		return
	}
	tok, err := jwt.ParseSigned(r.PostForm.Get("client_assertion"), []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		http.Error(w, `{"error":"invalid_client"}`, http.StatusUnauthorized)
		return
	}
	c := p.ToolClient
	if c == nil {
		c = http.DefaultClient
	}
	keys, err := lti.FetchJWKS(r.Context(), c, p.ToolJWKS)
	if err != nil {
		http.Error(w, `{"error":"invalid_client","detail":"jwks"}`, http.StatusUnauthorized)
		return
	}
	var claims jwt.Claims
	ok := false
	for i := range keys {
		if len(tok.Headers) == 1 && tok.Headers[0].KeyID == keys[i].KeyID && tok.Claims(&keys[i], &claims) == nil {
			ok = true
		}
	}
	if !ok || claims.Issuer != p.ClientID || claims.Subject != p.ClientID ||
		claims.ValidateWithLeeway(jwt.Expected{AnyAudience: jwt.Audience{p.TokenURL()}, Time: time.Now()}, time.Minute) != nil {
		http.Error(w, `{"error":"invalid_client"}`, http.StatusUnauthorized)
		return
	}
	p.mu.Lock()
	p.tokens++
	n := p.tokens
	p.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at-" + strconv.Itoa(n), "token_type": "Bearer",
		"expires_in": 3600, "scope": r.PostForm.Get("scope")})
}

func (p *Platform) authorized(r *http.Request) bool {
	return strings.HasPrefix(r.Header.Get("Authorization"), "Bearer at-")
}

func (p *Platform) handleListItems(w http.ResponseWriter, r *http.Request) {
	if !p.authorized(r) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	p.mu.Lock()
	out := []lti.LineItem{}
	for _, li := range p.lineItems {
		if rl := r.URL.Query().Get("resource_link_id"); rl != "" && li.ResourceLinkID != rl {
			continue
		}
		if tag := r.URL.Query().Get("tag"); tag != "" && li.Tag != tag {
			continue
		}
		out = append(out, *li)
	}
	p.mu.Unlock()
	w.Header().Set("Content-Type", "application/vnd.ims.lis.v2.lineitemcontainer+json")
	_ = json.NewEncoder(w).Encode(out)
}

func (p *Platform) handleCreateItem(w http.ResponseWriter, r *http.Request) {
	if !p.authorized(r) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var li lti.LineItem
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&li); err != nil || li.ScoreMaximum <= 0 || li.Label == "" {
		http.Error(w, "bad line item", http.StatusBadRequest)
		return
	}
	p.mu.Lock()
	p.nextItem++
	li.ID = fmt.Sprintf("%s/lineitems/%d", p.Server.URL, p.nextItem)
	p.lineItems[li.ID] = &li
	p.mu.Unlock()
	w.Header().Set("Content-Type", "application/vnd.ims.lis.v2.lineitem+json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(li)
}

// AddLineItem registers a line item (as created by deep linking) and
// returns its URL.
func (p *Platform) AddLineItem(li lti.LineItem) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.nextItem++
	li.ID = fmt.Sprintf("%s/lineitems/%d", p.Server.URL, p.nextItem)
	p.lineItems[li.ID] = &li
	return li.ID
}

func (p *Platform) handleScore(w http.ResponseWriter, r *http.Request) {
	if !p.authorized(r) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if r.Header.Get("Content-Type") != "application/vnd.ims.lis.v1.score+json" {
		w.WriteHeader(http.StatusUnsupportedMediaType)
		return
	}
	id := p.Server.URL + "/lineitems/" + r.PathValue("id")
	p.mu.Lock()
	hook := p.ScoreHook
	p.mu.Unlock()
	if hook != nil {
		hook()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.FailScores > 0 {
		p.FailScores--
		status := p.FailStatus
		if status == 0 {
			status = http.StatusServiceUnavailable
		}
		w.WriteHeader(status)
		return
	}
	if _, ok := p.lineItems[id]; !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	var sc lti.Score
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&sc); err != nil || sc.UserID == "" || sc.Timestamp == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	p.scores[id] = append(p.scores[id], sc)
	w.WriteHeader(http.StatusOK)
}

// SetScoreHook sets ScoreHook while the platform may be serving.
func (p *Platform) SetScoreHook(fn func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ScoreHook = fn
}

// FailNext makes the next n score posts fail with the given status.
func (p *Platform) FailNext(n, status int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.FailScores, p.FailStatus = n, status
}

// Scores returns the scores posted to a line item.
func (p *Platform) Scores(lineItem string) []lti.Score {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]lti.Score(nil), p.scores[lineItem]...)
}

// LineItems returns the line items.
func (p *Platform) LineItems() []lti.LineItem {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []lti.LineItem
	for _, li := range p.lineItems {
		out = append(out, *li)
	}
	return out
}

// SetMembers sets the course roster served by NRPS.
func (p *Platform) SetMembers(m []lti.Member) {
	p.mu.Lock()
	p.members = m
	p.mu.Unlock()
}

func (p *Platform) handleMembers(w http.ResponseWriter, r *http.Request) {
	if !p.authorized(r) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	p.mu.Lock()
	members := p.members
	p.mu.Unlock()
	// Two pages: the first member, then the rest, to exercise paging.
	page := r.URL.Query().Get("page")
	w.Header().Set("Content-Type", "application/vnd.ims.lti-nrps.v2.membershipcontainer+json")
	if page == "" && len(members) > 1 {
		w.Header().Set("Link", `<`+p.MembershipsURL()+`?page=2>; rel="next"`)
		members = members[:1]
	} else if page == "2" {
		members = members[1:]
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"id": r.URL.String(), "members": members})
}

// FormPostLaunch builds the form a platform posts to the tool's launch
// URL.
func FormPostLaunch(idToken, state string) url.Values {
	return url.Values{"id_token": {idToken}, "state": {state}}
}
