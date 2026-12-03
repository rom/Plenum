package lti

import (
	"errors"
	"net/url"
	"strings"
)

// LoginRequest is a third-party initiated login (OIDC login initiation)
// from a platform, received on the tool's login URL by GET or POST.
type LoginRequest struct {
	Issuer         string
	LoginHint      string
	TargetLinkURI  string
	MessageHint    string
	ClientID       string
	DeploymentID   string
	StorageTarget  string
	PlatformLocale string
}

// ErrLogin is returned for incomplete login initiations.
var ErrLogin = errors.New("lti: invalid login initiation")

// ParseLogin reads the login initiation parameters (form or query).
func ParseLogin(v url.Values) (LoginRequest, error) {
	r := LoginRequest{Issuer: v.Get("iss"), LoginHint: v.Get("login_hint"), TargetLinkURI: v.Get("target_link_uri"),
		MessageHint: v.Get("lti_message_hint"), ClientID: v.Get("client_id"), DeploymentID: v.Get("lti_deployment_id"),
		StorageTarget: v.Get("lti_storage_target"), PlatformLocale: v.Get("lang")}
	if r.Issuer == "" || r.LoginHint == "" || r.TargetLinkURI == "" {
		return r, ErrLogin
	}
	// Hints are opaque to the tool but bounded: they travel in URLs and
	// are kept with the login state.
	for _, s := range []string{r.Issuer, r.LoginHint, r.TargetLinkURI, r.MessageHint, r.ClientID, r.DeploymentID} {
		if len(s) > 4096 {
			return r, ErrLogin
		}
	}
	return r, nil
}

// AuthRequestURL builds the authentication request to the platform's OIDC
// authorization endpoint (response_type=id_token, response_mode=form_post,
// prompt=none).
func AuthRequestURL(authEndpoint, clientID, redirectURI, loginHint, messageHint, state, nonce string) (string, error) {
	u, err := url.Parse(authEndpoint)
	if err != nil || u.Host == "" {
		return "", errors.New("lti: bad authorization endpoint")
	}
	q := u.Query()
	q.Set("scope", "openid")
	q.Set("response_type", "id_token")
	q.Set("response_mode", "form_post")
	q.Set("prompt", "none")
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("login_hint", loginHint)
	if messageHint != "" {
		q.Set("lti_message_hint", messageHint)
	}
	q.Set("state", state)
	q.Set("nonce", nonce)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// Origin returns scheme://host[:port] of an absolute URL ("" if invalid).
func Origin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
}
