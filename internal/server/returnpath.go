package server

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

// Return address after a single sign-on: the login page passes the page the
// user came from (path and query, such as a Google Drive "Open with" link)
// to the SSO start, which keeps it in the signed state cookie of that login
// attempt. The IdP's response cannot change it. The same rules are applied
// on the login page (web/src/lib/returnpath.ts); keep the two in step.

const (
	defaultReturn = "/dashboard"
	maxReturnLen  = 2048
)

// safeReturnPath checks a return address and gives back its path and query
// (the fragment is dropped), or "" when it is not a safe same-origin path:
// it must start with a single "/", be at most maxReturnLen bytes of
// printable ASCII without spaces or backslashes, have no "//" or "\" in its
// decoded path, no encoded control characters, and no scheme or host. The
// login page itself is refused so a sign-in cannot loop.
func safeReturnPath(raw string) string {
	if raw == "" || len(raw) > maxReturnLen || raw[0] != '/' || strings.HasPrefix(raw, "//") {
		return ""
	}
	for i := 0; i < len(raw); i++ {
		if c := raw[i]; c <= ' ' || c >= 0x7f || c == '\\' {
			return ""
		}
	}
	noFrag, _, _ := strings.Cut(raw, "#")
	rawPath, _, _ := strings.Cut(noFrag, "?")
	path, err := url.PathUnescape(rawPath)
	if err != nil || strings.Contains(path, "//") || strings.Contains(path, `\`) {
		return ""
	}
	all, err := url.PathUnescape(noFrag)
	if err != nil || !utf8.ValidString(all) {
		return ""
	}
	for i := 0; i < len(all); i++ {
		if c := all[i]; c < ' ' || c == 0x7f {
			return ""
		}
	}
	u, err := url.Parse(noFrag)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" || !strings.HasPrefix(u.Path, "/") || u.Path == "/login" {
		return ""
	}
	out := u.EscapedPath()
	if u.RawQuery != "" {
		out += "?" + u.RawQuery
	}
	return out
}

// returnTarget is the page a sign-in lands on: the safe return path or the
// default page.
func returnTarget(raw string) string {
	if p := safeReturnPath(raw); p != "" {
		return p
	}
	return defaultReturn
}

// startReturn reads the return path a login start was given, as the field
// kept in the signed state cookie (base64url, so it cannot clash with the
// cookie's separators). An unsafe or missing path is kept as "".
func startReturn(r *http.Request) string {
	return base64.RawURLEncoding.EncodeToString([]byte(safeReturnPath(r.URL.Query().Get("next"))))
}

// stateReturn turns the cookie field back into the page to land on,
// checking it once more.
func stateReturn(field string) string {
	b, err := base64.RawURLEncoding.DecodeString(field)
	if err != nil {
		return defaultReturn
	}
	return returnTarget(string(b))
}

// loginErrorURL is the login page with an SSO error, keeping a non-default
// return path so a second try still lands there.
func loginErrorURL(reason, next string) string {
	u := "/login?error=" + url.QueryEscape(reason)
	if next != "" && next != defaultReturn {
		u += "&next=" + url.QueryEscape(next)
	}
	return u
}
