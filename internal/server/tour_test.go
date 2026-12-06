package server

import (
	"context"
	"testing"

	"github.com/rom/plenum/internal/auth"
)

// The welcome tour: shown until the user finishes or skips it, stored on
// the server for all their devices, and asked for again from Account.
func TestTour(t *testing.T) {
	e := newEnv(t)
	c := e.user("new@example.com", auth.RolePresenter)
	var me meResponse
	c.do("GET", "/api/v1/auth/me", nil).json(t, &me)
	if me.User.TourDone != 0 {
		t.Fatalf("new user: %d", me.User.TourDone)
	}

	r := c.do("PUT", "/api/v1/auth/tour", map[string]bool{"done": true})
	if r.code != 200 {
		t.Fatalf("done: %d %s", r.code, r.body)
	}
	var out map[string]int64
	r.json(t, &out)
	if out["tour_done"] <= 0 {
		t.Fatalf("done: %v", out)
	}
	c.do("GET", "/api/v1/auth/me", nil).json(t, &me)
	if me.User.TourDone != out["tour_done"] {
		t.Fatalf("me after done: %d", me.User.TourDone)
	}
	// Another device of the same user sees it as done.
	other := tourSignIn(e, "new@example.com")
	other.do("GET", "/api/v1/auth/me", nil).json(t, &me)
	if me.User.TourDone == 0 {
		t.Fatal("second device: tour not done")
	}

	// Show it again.
	if r := c.do("PUT", "/api/v1/auth/tour", map[string]bool{"done": false}); r.code != 200 || string(r.body) != "{\"tour_done\":0}\n" {
		t.Fatalf("again: %d %s", r.code, r.body)
	}
	if u, _ := e.st.GetUserByEmail(context.Background(), "new@example.com"); u.TourDone != 0 {
		t.Fatalf("again stored %d", u.TourDone)
	}
	// Signing in again keeps the choice.
	tourSignIn(e, "new@example.com")
	if u, _ := e.st.GetUserByEmail(context.Background(), "new@example.com"); u.TourDone != 0 {
		t.Fatalf("after sign-in %d", u.TourDone)
	}
}

// tourSignIn signs an existing account in on a new device.
func tourSignIn(e *env, email string) *client {
	e.t.Helper()
	c := e.client()
	if r := c.do("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": testPassword}); r.code != 200 {
		e.t.Fatalf("login %s: %d %s", email, r.code, r.body)
	}
	c.refreshCSRF()
	return c
}

func TestTour_Security(t *testing.T) {
	e := newEnv(t)
	c := e.user("t@example.com", auth.RoleAnalyst)
	// Only a boolean, nothing else, nothing large.
	for _, body := range []any{map[string]any{}, map[string]any{"done": "yes"}, map[string]any{"done": true, "user": "x"}, []int{1}} {
		if r := c.do("PUT", "/api/v1/auth/tour", body); r.code != 400 {
			t.Fatalf("%v: %d %s", body, r.code, r.body)
		}
	}
	// Signed-in only, with the CSRF token; never someone else's account.
	if r := e.client().do("PUT", "/api/v1/auth/tour", map[string]bool{"done": true}); r.code != 401 {
		t.Fatalf("anonymous: %d", r.code)
	}
	noCSRF := *c
	noCSRF.csrf = ""
	if r := noCSRF.do("PUT", "/api/v1/auth/tour", map[string]bool{"done": true}); r.code != 403 {
		t.Fatalf("without CSRF: %d %s", r.code, r.body)
	}
	if r := c.do("PUT", "/api/v1/auth/tour", map[string]bool{"done": true}); r.code != 200 {
		t.Fatalf("analyst: %d %s", r.code, r.body)
	}
	if u, _ := e.st.GetUserByEmail(context.Background(), "admin@example.com"); u.TourDone != 0 {
		t.Fatalf("admin changed: %d", u.TourDone)
	}
}
