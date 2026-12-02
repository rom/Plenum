package server

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/store"
)

// enroll runs setup+enable for a logged-in client and returns the generator and recovery codes.
func enroll(t *testing.T, c *client) (*totpGen, []string) {
	t.Helper()
	var setup struct{ Secret, URI string }
	must(t, c.post("/api/v1/auth/mfa/setup", nil), http.StatusOK).decode(t, &setup)
	if setup.Secret == "" || !strings.HasPrefix(setup.URI, "otpauth://totp/") {
		t.Fatalf("setup: %+v", setup)
	}
	g := &totpGen{secret: setup.Secret}
	expect(t, c.post("/api/v1/auth/mfa/enable", obj{"code": "000000x"}), http.StatusUnauthorized, "enable with garbage code")
	var en struct {
		RecoveryCodes []string `json:"recovery_codes"`
		Me            meJSON   `json:"me"`
	}
	must(t, c.post("/api/v1/auth/mfa/enable", obj{"code": g.code(t)}), http.StatusOK).decode(t, &en)
	if len(en.RecoveryCodes) != 10 || !en.Me.User.MFAEnabled || en.Me.MFARequired {
		t.Fatalf("enable: %+v", en)
	}
	return g, en.RecoveryCodes
}

func TestSecurity_MFA_RequiredRoleMustEnroll(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *config.Config) { c.Auth.MFA.RequiredRoles = []string{"admin"} })
	u := e.user("admin")
	c, r := e.login(u.Email, testPassword)
	var me meJSON
	must(t, r, http.StatusOK).decode(t, &me)
	if !me.MFAEnrollment || me.MFARequired {
		t.Fatalf("login of unenrolled admin: %+v", me)
	}
	for _, p := range []string{"/api/v1/admin/users", "/api/v1/presentations", "/api/v1/admin/overview"} {
		r := c.get(p)
		if r.code != http.StatusUnauthorized || r.errCode() != "mfa_required" {
			t.Errorf("%s before enrollment: %s", p, r)
		}
	}
	must(t, c.get("/api/v1/auth/me"), http.StatusOK).decode(t, &me)
	if !me.MFAEnrollment {
		t.Error("me does not report enrollment requirement")
	}
	expect(t, c.post("/api/v1/auth/mfa/enable", obj{"code": "123456"}), http.StatusConflict, "enable before setup")
	g, _ := enroll(t, c)
	expect(t, c.get("/api/v1/admin/users"), http.StatusOK, "admin API after enrollment")
	expect(t, c.post("/api/v1/auth/mfa/setup", nil), http.StatusConflict, "setup when already enabled")
	// MFA cannot be switched off for a role that requires it.
	expect(t, c.post("/api/v1/auth/mfa/disable", obj{"password": testPassword, "code": g.code(t)}), http.StatusForbidden, "disable for required role")
	if l, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "auth.mfa_enabled"}); len(l) != 1 {
		t.Errorf("mfa_enabled audit entries: %d", len(l))
	}
}

func TestSecurity_MFA_VerifyReplayRecoveryDisable(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	u := e.user("presenter")
	// Not enabled yet: verify is meaningless.
	expect(t, e.as(u).post("/api/v1/auth/mfa/verify", obj{"code": "123456"}), http.StatusBadRequest, "verify without MFA")
	g, recovery := enroll(t, e.as(u))

	c1, r := e.login(u.Email, testPassword)
	var me meJSON
	must(t, r, http.StatusOK).decode(t, &me)
	if !me.MFARequired {
		t.Fatalf("login with MFA enabled: %+v", me)
	}
	if r := c1.get("/api/v1/presentations"); r.errCode() != "mfa_required" {
		t.Errorf("API before verify: %s", r)
	}
	expect(t, c1.post("/api/v1/auth/mfa/setup", nil), http.StatusConflict, "setup while MFA pending")
	expect(t, c1.post("/api/v1/auth/mfa/verify", obj{"code": "999999"}), http.StatusUnauthorized, "wrong code")
	code := g.code(t)
	must(t, c1.post("/api/v1/auth/mfa/verify", obj{"code": code}), http.StatusOK)
	expect(t, c1.get("/api/v1/presentations"), http.StatusOK, "API after verify")

	// Replay of the same code in another session is rejected.
	c2, _ := e.login(u.Email, testPassword)
	expect(t, c2.post("/api/v1/auth/mfa/verify", obj{"code": code}), http.StatusUnauthorized, "replayed TOTP code")
	// Recovery codes work once (case/whitespace-insensitive).
	must(t, c2.post("/api/v1/auth/mfa/verify", obj{"recovery_code": "  " + strings.ToUpper(recovery[0]) + " "}), http.StatusOK)
	c3, _ := e.login(u.Email, testPassword)
	expect(t, c3.post("/api/v1/auth/mfa/verify", obj{"recovery_code": recovery[0]}), http.StatusUnauthorized, "reused recovery code")
	expect(t, c3.post("/api/v1/auth/mfa/verify", obj{"code": "x"}, withHeader("Content-Type", "text/plain")), http.StatusUnsupportedMediaType, "verify wrong content type")

	// Disable needs both the password and a fresh code.
	fresh := g.code(t)
	expect(t, c1.post("/api/v1/auth/mfa/disable", obj{"password": "Wrong-Pass-1", "code": fresh}), http.StatusUnauthorized, "disable wrong password")
	expect(t, c1.post("/api/v1/auth/mfa/disable", obj{"password": testPassword, "code": code}), http.StatusUnauthorized, "disable with replayed code")
	must(t, c1.post("/api/v1/auth/mfa/disable", obj{"password": testPassword, "code": fresh}), http.StatusOK)
	_, r = e.login(u.Email, testPassword)
	must(t, r, http.StatusOK).decode(t, &me)
	if me.MFARequired || me.User.MFAEnabled {
		t.Errorf("MFA still active after disable: %+v", me)
	}
	if l, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "auth.mfa"}); len(l) < 4 {
		t.Errorf("auth.mfa audit entries: %d", len(l))
	}
}

func TestSecurity_MFA_AdminResetRevokesSessions(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	u := e.user("presenter")
	c := e.as(u)
	enroll(t, c)
	admin := e.admin()
	var out struct {
		MFAEnabled bool `json:"mfa_enabled"`
	}
	must(t, admin.post("/api/v1/admin/users/"+u.ID+"/reset-mfa", nil), http.StatusOK).decode(t, &out)
	if out.MFAEnabled {
		t.Error("reset-mfa left MFA enabled")
	}
	expect(t, c.get("/api/v1/auth/me"), http.StatusUnauthorized, "session after MFA reset")
	expect(t, admin.post("/api/v1/admin/users/nope/reset-mfa", nil), http.StatusNotFound, "reset unknown user")
	fresh, _ := e.st.UserByID(context.Background(), u.ID)
	if fresh.TOTPSecret != "" || fresh.RecoveryCodes != "" {
		t.Error("secret material not cleared")
	}
}

func TestSecurity_MFA_SecretEncryptedAtRest(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	u := e.user("presenter")
	c := e.as(u)
	var setup struct{ Secret string }
	must(t, c.post("/api/v1/auth/mfa/setup", nil), http.StatusOK).decode(t, &setup)
	stored, _ := e.st.UserByID(context.Background(), u.ID)
	if stored.TOTPSecret == "" || strings.Contains(stored.TOTPSecret, setup.Secret) || !strings.HasPrefix(stored.TOTPSecret, "v1:") {
		t.Errorf("TOTP secret not sealed: %q", stored.TOTPSecret)
	}
	// A session whose MFA is not complete (and not required) may not start setup.
	ctx := context.Background()
	other := e.as(e.user("presenter"))
	// Simulate an MFA-pending session for a user that does not need MFA.
	usr := other.u
	tok := "pending-session-token"
	_ = e.st.CreateUserSession(ctx, &store.UserSession{IDHash: auth.HashToken(tok), UserID: usr.ID, CSRF: "csrf-pending", CreatedAt: store.Now(),
		ExpiresAt: store.Now() + 3600_000, LastSeen: store.Now()})
	p := e.client()
	p.csrf = "csrf-pending"
	expect(t, p.post("/api/v1/auth/mfa/setup", nil, withHeader("Cookie", "plenum_session="+tok)), http.StatusForbidden, "setup from not fully authenticated session")
}
