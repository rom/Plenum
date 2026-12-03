package integrations

// Signed-in Google Slides import: OAuth 2.0 authorization code flow with
// PKCE (S256) against Google, then the deck's PowerPoint export through
// the Drive API. The access token is used for one import and revoked;
// it is never stored. All requests go through a Fetcher, so they reach
// only allow-listed https hosts on public addresses.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

// Google's endpoints.
const (
	GoogleAuthURL   = "https://accounts.google.com/o/oauth2/v2/auth"
	GoogleTokenURL  = "https://oauth2.googleapis.com/token"
	GoogleDriveURL  = "https://www.googleapis.com/drive/v3"
	GoogleRevokeURL = "https://oauth2.googleapis.com/revoke"
	// GoogleSlidesMIME is the Drive type of a Google Slides deck.
	GoogleSlidesMIME = "application/vnd.google-apps.presentation"
	pptxMIME         = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
)

// GoogleHosts are the hosts the import talks to, including the download
// hosts Drive may redirect an export to.
var GoogleHosts = []string{"accounts.google.com", "oauth2.googleapis.com", "www.googleapis.com", "*.googleusercontent.com"}

// Google import errors; none of them carries text from Google.
var (
	ErrGoogleToken  = errors.New("google: the authorization could not be completed")
	ErrGoogleAccess = errors.New("google: no access to the file")
	ErrNotSlides    = errors.New("google: the file is not a Google Slides presentation")
	ErrGoogleClient = errors.New("google: the OAuth client id or secret was rejected")
	ErrBadFileID    = errors.New("google: not a Google Slides link")
)

// GoogleClient talks to Google for one deployment.
type GoogleClient struct {
	ClientID, ClientSecret string
	// Scope is the full Drive scope URL.
	Scope string
	// RedirectURL is <public_url>/import/google.
	RedirectURL string
	// Endpoints; empty means Google's.
	AuthURL, TokenURL, DriveURL, RevokeURL string
	// Fetcher makes every request (host allow-list, public addresses,
	// size limit, timeout).
	Fetcher *Fetcher
}

func or(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func (g *GoogleClient) config() *oauth2.Config {
	return &oauth2.Config{
		ClientID: g.ClientID, ClientSecret: g.ClientSecret, RedirectURL: g.RedirectURL, Scopes: []string{g.Scope},
		Endpoint: oauth2.Endpoint{AuthURL: or(g.AuthURL, GoogleAuthURL), TokenURL: or(g.TokenURL, GoogleTokenURL), AuthStyle: oauth2.AuthStyleInParams},
	}
}

// AuthCodeURL is the consent page for state, with the S256 challenge of
// verifier. Online access only: no refresh token is issued.
func (g *GoogleClient) AuthCodeURL(state, verifier string) string {
	return g.config().AuthCodeURL(state, oauth2.S256ChallengeOption(verifier), oauth2.AccessTypeOnline,
		oauth2.SetAuthURLParam("include_granted_scopes", "false"), oauth2.SetAuthURLParam("prompt", "consent"))
}

func (g *GoogleClient) ctx(ctx context.Context) context.Context {
	return context.WithValue(ctx, oauth2.HTTPClient, g.Fetcher.Client())
}

// Exchange trades the authorization code for an access token, proving
// possession of verifier (PKCE).
func (g *GoogleClient) Exchange(ctx context.Context, code, verifier string) (string, error) {
	tok, err := g.config().Exchange(g.ctx(ctx), code, oauth2.VerifierOption(verifier))
	if err != nil || tok.AccessToken == "" {
		return "", fmt.Errorf("%w: %v", ErrGoogleToken, err)
	}
	return tok.AccessToken, nil
}

// DriveFile is the metadata the import needs.
type DriveFile struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	MimeType string `json:"mimeType"`
}

func (g *GoogleClient) driveURL(p string, q url.Values) (*url.URL, error) {
	u, err := url.Parse(or(g.DriveURL, GoogleDriveURL) + p)
	if err != nil {
		return nil, err
	}
	u.RawQuery = q.Encode()
	return u, nil
}

func (g *GoogleClient) get(ctx context.Context, u *url.URL, token string) ([]byte, error) {
	b, err := g.Fetcher.FetchWith(ctx, u, http.Header{"Authorization": {"Bearer " + token}, "User-Agent": {"Plenum-GoogleImport/1"}})
	var se *StatusError
	if errors.As(err, &se) && (se.Code == http.StatusNotFound || se.Code == http.StatusForbidden || se.Code == http.StatusUnauthorized) {
		return nil, ErrGoogleAccess
	}
	return b, err
}

// File reads a file's metadata. Shared drives are included.
func (g *GoogleClient) File(ctx context.Context, token, id string) (*DriveFile, error) {
	u, err := g.driveURL("/files/"+url.PathEscape(id), url.Values{"fields": {"id,name,mimeType"}, "supportsAllDrives": {"true"}})
	if err != nil {
		return nil, err
	}
	b, err := g.get(ctx, u, token)
	if err != nil {
		return nil, err
	}
	var f DriveFile
	if err := json.Unmarshal(b, &f); err != nil || f.ID == "" {
		return nil, fmt.Errorf("%w: bad metadata", ErrFetch)
	}
	return &f, nil
}

// ExportPPTX checks that the file is a Google Slides deck and exports it
// as PowerPoint, up to the fetcher's MaxBytes.
func (g *GoogleClient) ExportPPTX(ctx context.Context, token, id string) (*DriveFile, []byte, error) {
	f, err := g.File(ctx, token, id)
	if err != nil {
		return nil, nil, err
	}
	if f.MimeType != GoogleSlidesMIME {
		return f, nil, ErrNotSlides
	}
	u, err := g.driveURL("/files/"+url.PathEscape(id)+"/export", url.Values{"mimeType": {pptxMIME}})
	if err != nil {
		return f, nil, err
	}
	b, err := g.get(ctx, u, token)
	return f, b, err
}

// Revoke ends the token at Google (best effort).
func (g *GoogleClient) Revoke(ctx context.Context, token string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, or(g.RevokeURL, GoogleRevokeURL),
		strings.NewReader(url.Values{"token": {token}}.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := g.Fetcher.Client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return &StatusError{Code: resp.StatusCode}
	}
	return nil
}

// TestCredentials asks the token endpoint to redeem a code that cannot be
// valid: Google answers invalid_grant when the client id and secret are
// right and invalid_client (401) when they are not. Nothing is granted.
func (g *GoogleClient) TestCredentials(ctx context.Context) error {
	form := url.Values{"grant_type": {"authorization_code"}, "code": {"plenum-setup-check"}, "redirect_uri": {g.RedirectURL},
		"client_id": {g.ClientID}, "client_secret": {g.ClientSecret}, "code_verifier": {strings.Repeat("a", 43)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, or(g.TokenURL, GoogleTokenURL), strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := g.Fetcher.Client().Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrFetch, err)
	}
	defer resp.Body.Close()
	var body struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 16<<10)).Decode(&body)
	switch {
	case body.Error == "invalid_grant":
		return nil
	case resp.StatusCode == http.StatusUnauthorized || body.Error == "invalid_client" || body.Error == "unauthorized_client":
		return ErrGoogleClient
	}
	return fmt.Errorf("%w: %w", ErrFetch, &StatusError{Code: resp.StatusCode})
}

var (
	driveIDRE     = regexp.MustCompile(`^[A-Za-z0-9_-]{10,200}$`)
	drivePathRE   = regexp.MustCompile(`^/(?:presentation|file)(?:/u/[0-9]+)?/d/([A-Za-z0-9_-]{10,200})(?:/.*)?$`)
	googleDocHost = map[string]bool{"docs.google.com": true, "drive.google.com": true}
)

// GoogleFileID returns the Drive file id of a Google Slides or Drive link
// (https://docs.google.com/presentation/d/<id>/edit,
// https://drive.google.com/file/d/<id>/view, https://drive.google.com/open?id=<id>)
// or of a bare id.
func GoogleFileID(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) > maxURLLength {
		return "", ErrBadFileID
	}
	if driveIDRE.MatchString(raw) {
		return raw, nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || !googleDocHost[strings.ToLower(u.Host)] {
		return "", ErrBadFileID
	}
	if m := drivePathRE.FindStringSubmatch(u.Path); m != nil {
		return m[1], nil
	}
	if id := u.Query().Get("id"); u.Path == "/open" && driveIDRE.MatchString(id) {
		return id, nil
	}
	return "", ErrBadFileID
}
