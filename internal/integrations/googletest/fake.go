// Package googletest is a fake Google OAuth 2.0 and Drive server for
// tests of the signed-in Google Slides import. It never talks to Google:
// it runs on an httptest TLS server reachable as google.example.com (a
// name in httptest's certificate) through a fake resolver.
package googletest

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/rom/plenum/internal/integrations"
)

// Host is the name the fake answers as.
const Host = "google.example.com"

// File is a file in the fake Drive.
type File struct {
	Name, MimeType string
	Data           []byte
	// ExportRedirect, when set, makes the export answer with a redirect.
	ExportRedirect string
}

type grant struct {
	challenge, redirect string
}

// Fake is the fake server.
type Fake struct {
	Server                 *httptest.Server
	ClientID, ClientSecret string

	mu      sync.Mutex
	files   map[string]File
	codes   map[string]grant
	tokens  map[string]bool
	revoked []string
	// TokenStatus, when set, makes the token endpoint fail with it.
	tokenStatus int
	n           int
}

// New starts a fake server; it is closed when the test ends.
func New(cleanup func(func())) *Fake {
	f := &Fake{ClientID: "fake-client.apps.googleusercontent.com", ClientSecret: "fake-secret",
		files: map[string]File{}, codes: map[string]grant{}, tokens: map[string]bool{}}
	f.Server = httptest.NewTLSServer(http.HandlerFunc(f.serve))
	cleanup(f.Server.Close)
	return f
}

// URL is an https URL of the fake for path.
func (f *Fake) URL(path string) string {
	u, _ := url.Parse(f.Server.URL)
	return "https://" + Host + ":" + u.Port() + path
}

// DownloadURL is an https URL of the fake on another host
// (download.example.com), like the hosts Drive redirects exports to.
func (f *Fake) DownloadURL(path string) string {
	return strings.Replace(f.URL(path), Host, "download.example.com", 1)
}

// AddFile puts a file into the fake Drive.
func (f *Fake) AddFile(id string, file File) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.files[id] = file
}

// FailTokens makes the token endpoint answer with status (0: normal).
func (f *Fake) FailTokens(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokenStatus = status
}

// Revoked lists the tokens revoked so far.
func (f *Fake) Revoked() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.revoked...)
}

// Authorize plays the user consenting on the authorization page: it
// checks the request and returns the code Google would send back.
func (f *Fake) Authorize(authURL string) (code, state string, err error) {
	u, err := url.Parse(authURL)
	if err != nil {
		return "", "", err
	}
	q := u.Query()
	if q.Get("client_id") != f.ClientID || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" ||
		q.Get("code_challenge") == "" || q.Get("state") == "" || q.Get("scope") == "" {
		return "", "", errors.New("googletest: bad authorization request " + u.RawQuery)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	code = "code-" + strings.Repeat("x", f.n)
	f.codes[code] = grant{challenge: q.Get("code_challenge"), redirect: q.Get("redirect_uri")}
	return code, q.Get("state"), nil
}

// Fetcher returns a fetcher that reaches the fake (and nothing else).
func (f *Fake) Fetcher() *integrations.Fetcher {
	return &integrations.Fetcher{
		AllowedHosts: []string{Host, "*.example.com"},
		MaxBytes:     1 << 20,
		Timeout:      5 * time.Second,
		Resolver:     resolver{},
		AddrAllowed:  func(ip netip.Addr) bool { return ip.Unmap().IsLoopback() },
		RootCAs:      f.Server.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs,
		AnyPort:      true,
	}
}

// Client returns a Google client configured for the fake.
func (f *Fake) Client(redirect string) *integrations.GoogleClient {
	return &integrations.GoogleClient{
		ClientID: f.ClientID, ClientSecret: f.ClientSecret, Scope: "https://www.googleapis.com/auth/drive.readonly", RedirectURL: redirect,
		AuthURL: f.URL("/o/oauth2/v2/auth"), TokenURL: f.URL("/token"), DriveURL: f.URL("/drive/v3"), RevokeURL: f.URL("/revoke"),
		Fetcher: f.Fetcher(),
	}
}

// resolver maps the fake's names to loopback; every other name fails.
type resolver struct{}

func (resolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	if host == Host || strings.HasSuffix(host, ".example.com") {
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}
	return nil, errors.New("no such host")
}

func jsonErr(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}

func (f *Fake) serve(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/token":
		f.token(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/revoke":
		_ = r.ParseForm()
		f.mu.Lock()
		f.revoked = append(f.revoked, r.PostForm.Get("token"))
		delete(f.tokens, r.PostForm.Get("token"))
		f.mu.Unlock()
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/drive/v3/files/"):
		f.drive(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/download":
		f.mu.Lock()
		file, ok := f.files[r.URL.Query().Get("id")]
		f.mu.Unlock()
		if !ok || r.Header.Get("Authorization") != "" {
			// A bearer token must never follow a redirect to another host.
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		_, _ = w.Write(file.Data)
	default:
		http.NotFound(w, r)
	}
}

func (f *Fake) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		jsonErr(w, http.StatusBadRequest, "invalid_request")
		return
	}
	p := r.PostForm
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.tokenStatus != 0 {
		jsonErr(w, f.tokenStatus, "server_error")
		return
	}
	if p.Get("client_id") != f.ClientID || p.Get("client_secret") != f.ClientSecret {
		jsonErr(w, http.StatusUnauthorized, "invalid_client")
		return
	}
	g, ok := f.codes[p.Get("code")]
	delete(f.codes, p.Get("code"))
	sum := sha256.Sum256([]byte(p.Get("code_verifier")))
	if !ok || p.Get("grant_type") != "authorization_code" || p.Get("redirect_uri") != g.redirect ||
		base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge {
		jsonErr(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	f.n++
	tok := "ya29.fake-" + strings.Repeat("t", f.n)
	f.tokens[tok] = true
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"access_token": tok, "token_type": "Bearer", "expires_in": 3599, "scope": "https://www.googleapis.com/auth/drive.readonly"})
}

func (f *Fake) drive(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	ok := f.tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	f.mu.Unlock()
	if !ok {
		jsonErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/drive/v3/files/")
	id, export := strings.CutSuffix(rest, "/export")
	f.mu.Lock()
	file, found := f.files[id]
	f.mu.Unlock()
	if !found {
		jsonErr(w, http.StatusNotFound, "notFound")
		return
	}
	if !export {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"id": id, "name": file.Name, "mimeType": file.MimeType})
		return
	}
	if r.URL.Query().Get("mimeType") != "application/vnd.openxmlformats-officedocument.presentationml.presentation" {
		jsonErr(w, http.StatusBadRequest, "badRequest")
		return
	}
	if file.ExportRedirect != "" {
		http.Redirect(w, r, file.ExportRedirect, http.StatusFound)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.presentationml.presentation")
	_, _ = w.Write(file.Data)
}
