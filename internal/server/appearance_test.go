package server

import (
	"context"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
)

// The appearance of the application: each user's choice, stored on the
// server, and the organisation default for everyone who has not chosen.
func TestAppearance(t *testing.T) {
	e := newEnv(t)
	var info map[string]any
	e.client().do("GET", "/api/v1/info", nil).json(t, &info)
	if info["app_theme"] != "system" {
		t.Fatalf("default app theme: %v", info["app_theme"])
	}

	c := e.user("look@example.com", auth.RolePresenter)
	var me meResponse
	c.do("GET", "/api/v1/auth/me", nil).json(t, &me)
	if me.User.UITheme != "" {
		t.Fatalf("new user: %q", me.User.UITheme)
	}
	for _, v := range []string{"autumn", "contrast", "light", "dark", "system", "nordic"} {
		r := c.do("PUT", "/api/v1/auth/appearance", map[string]string{"theme": v})
		if r.code != 200 {
			t.Fatalf("%s: %d %s", v, r.code, r.body)
		}
		var out map[string]string
		r.json(t, &out)
		if out["ui_theme"] != v || out["app_theme"] != "system" {
			t.Fatalf("%s: %v", v, out)
		}
		c.do("GET", "/api/v1/auth/me", nil).json(t, &me)
		if me.User.UITheme != v {
			t.Fatalf("me after %s: %q", v, me.User.UITheme)
		}
	}
	// Back to the organisation default.
	if r := c.do("PUT", "/api/v1/auth/appearance", map[string]string{"theme": ""}); r.code != 200 {
		t.Fatalf("reset: %d %s", r.code, r.body)
	}
	if u, _ := e.st.GetUserByEmail(context.Background(), "look@example.com"); u.UITheme != "" {
		t.Fatalf("reset stored %q", u.UITheme)
	}
	// Only known themes; never markup or CSS.
	for _, bad := range []string{"nope", "Autumn", `light"]{}*{color:red}`, "<script>", "projector"} {
		if r := c.do("PUT", "/api/v1/auth/appearance", map[string]string{"theme": bad}); r.code != 400 || r.errCode() != "invalid_theme" {
			t.Fatalf("%q: %d %s", bad, r.code, r.body)
		}
	}
	// Signed-in only, with the CSRF token.
	if r := e.client().do("PUT", "/api/v1/auth/appearance", map[string]string{"theme": "dark"}); r.code != 401 {
		t.Fatalf("anonymous: %d", r.code)
	}
	noCSRF := *c
	noCSRF.csrf = ""
	if r := noCSRF.do("PUT", "/api/v1/auth/appearance", map[string]string{"theme": "dark"}); r.code != 403 {
		t.Fatalf("without CSRF: %d %s", r.code, r.body)
	}

	// The administrator sets the organisation default in Admin → Settings.
	mustPut(t, e.admin, map[string]any{"branding.app_theme": "winter"})
	e.client().do("GET", "/api/v1/info", nil).json(t, &info)
	if info["app_theme"] != "winter" {
		t.Fatalf("org default: %v", info["app_theme"])
	}
	v := getSettings(t, e.admin)
	if r := putSettings(e.admin, v.Version, map[string]any{"branding.app_theme": "neon-pink"}); r.code != 400 {
		t.Fatalf("unknown org default: %d %s", r.code, r.body)
	}
	if r := c.do("PUT", "/api/v1/auth/appearance", map[string]string{"theme": "sky"}); r.code != 200 || !strings.Contains(string(r.body), `"app_theme":"winter"`) {
		t.Fatalf("after org default: %d %s", r.code, r.body)
	}
}
