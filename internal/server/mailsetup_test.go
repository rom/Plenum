package server

import (
	"context"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/mail"
	"github.com/rom/plenum/internal/store"
)

func TestInitMail_Senders(t *testing.T) {
	e := newEnv(t)
	mk := func(m config.Mail) *Server {
		cfg := *e.cfg
		cfg.Mail = m
		return New(Deps{Config: &cfg, Store: e.st, Live: e.lm, Log: slog.New(slog.DiscardHandler), Secret: []byte("0123456789abcdef0123456789abcdef")})
	}
	if s := mk(config.Mail{}); s.mailer.enabled.Load() || s.passwordResetEnabled() {
		t.Fatal("no SMTP must mean mail disabled")
	}
	ok := mk(config.Mail{Host: "smtp.example.com", Port: 587, From: "Plenum <p@example.com>", Security: "starttls", Timeout: time.Second})
	if !ok.mailer.enabled.Load() || !ok.passwordResetEnabled() {
		t.Fatal("SMTP configured but mail disabled")
	}
	if bad := mk(config.Mail{Host: "smtp.example.com", From: "nope", Security: "starttls"}); bad.mailer.enabled.Load() {
		t.Fatal("invalid SMTP settings enabled mail")
	}
	if !ok.FlushMail(time.Second) {
		t.Fatal("idle flush")
	}
}

func TestMailFail(t *testing.T) {
	e := newEnv(t)
	w := httptest.NewRecorder()
	e.srv.mailFail(w, httptest.NewRequest("POST", "/x", nil), errMailQueue)
	if w.Code != 503 || w.Header().Get("Retry-After") == "" {
		t.Fatal(w.Code)
	}
	w = httptest.NewRecorder()
	e.srv.mailFail(w, httptest.NewRequest("POST", "/x", nil), store.ErrNotFound)
	if w.Code != 404 {
		t.Fatal(w.Code)
	}
}

type blockingSender chan struct{}

func (b blockingSender) Send(ctx context.Context, m mail.Message) error { <-b; return nil }

func TestInvite_QueueFull(t *testing.T) {
	e := newEnv(t, withMail)
	block := make(blockingSender)
	e.srv.mailer.outbox = mail.NewOutbox(block, nil, 1, time.Second)
	if !e.srv.mailer.outbox.Enqueue(mail.Message{To: "busy@x.se"}) {
		t.Fatal("first message")
	}
	r := e.admin.do("POST", "/api/v1/admin/users/"+e.uid("admin@example.com")+"/invite", map[string]any{})
	if r.code != 503 || r.errCode() != "busy" {
		t.Fatalf("invite with full queue: %d %s", r.code, r.body)
	}
	// Creating a user with invite still creates the account (the admin can resend).
	if r := e.admin.do("POST", "/api/v1/admin/users", map[string]any{"email": "q@x.se", "role": "presenter", "invite": true}); r.code != 201 {
		t.Fatalf("create with full queue: %d", r.code)
	}
	close(block)
}

func TestSharing_ViewerNotifyAndLive(t *testing.T) {
	e := newEnv(t, withMail)
	owner := e.user("owner@x.se", auth.RolePresenter)
	ed := e.user("ed@x.se", auth.RolePresenter)
	e.user("vi@x.se", auth.RoleAnalyst)
	p := owner.createPres(quizDeck())
	base := "/api/v1/presentations/" + p.ID + "/access"
	owner.do("POST", base, map[string]any{"email": "ed@x.se", "role": "editor"})
	if r := owner.do("POST", base, map[string]any{"email": "vi@x.se", "role": "viewer", "notify": true}); r.code != 201 {
		t.Fatal(r.code)
	}
	e.srv.FlushMail(5 * time.Second)
	if m := e.mail.To("vi@x.se"); len(m) != 1 || !strings.Contains(m[0].Text, "/results/"+p.ID) {
		t.Fatalf("viewer link: %+v", m)
	}
	// Notifications can be switched off globally.
	e.cfg.Sharing.Notify = false
	e.user("x@x.se", auth.RolePresenter)
	owner.do("POST", base, map[string]any{"email": "x@x.se", "role": "viewer", "notify": true})
	e.srv.FlushMail(5 * time.Second)
	if len(e.mail.To("x@x.se")) != 0 {
		t.Fatal("notify ignored sharing.notify=false")
	}
	// The editor runs the session; the shared list shows it live.
	if r := ed.control(p.ID, live.Control{Action: "start"}); r.code != 200 {
		t.Fatalf("editor start: %d %s", r.code, r.body)
	}
	var list []presSummary
	ed.do("GET", "/api/v1/presentations?scope=shared", nil).json(t, &list)
	if len(list) != 1 || !list[0].Live {
		t.Fatalf("live flag: %+v", list)
	}
	// A grant to a deleted account cannot be updated.
	gone := e.uid("x@x.se")
	if err := e.st.DeleteUser(context.Background(), gone); err != nil {
		t.Fatal(err)
	}
	e.st.PutGrant(context.Background(), &store.Grant{PresentationID: p.ID, UserID: gone, Role: "viewer"})
	if r := owner.do("PUT", base+"/"+gone, map[string]any{"role": "editor"}); r.code != 404 {
		t.Fatalf("update deleted user: %d", r.code)
	}
	// Admins see the access list with the owner filled in.
	var acc struct {
		Owner accessOwner `json:"owner"`
	}
	e.admin.do("GET", base, nil).json(t, &acc)
	if acc.Owner.Email != "owner@x.se" {
		t.Fatalf("owner: %+v", acc.Owner)
	}
}

func TestStoreFailures_Sharing(t *testing.T) {
	e := newEnv(t, withMail)
	owner := e.user("owner@x.se", auth.RolePresenter)
	p := owner.createPres(quizDeck())
	e.user("ada@x.se", auth.RolePresenter)
	e.st.Close()
	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/api/v1/presentations?scope=shared", nil},
		{"GET", "/api/v1/users/search?q=ada", nil},
	} {
		if r := owner.do(tc.method, tc.path, tc.body); r.code != 401 && r.code != 500 {
			t.Errorf("%s %s: %d", tc.method, tc.path, r.code)
		}
	}
	// Background reset with a broken database logs and gives up.
	e.srv.sendReset(context.Background(), httptest.NewRequest("POST", "/", nil), "ada@x.se", "en")
	e.srv.purgeTokens(context.Background())
	if !strings.Contains(e.logText(), "purging e-mail links failed") {
		t.Fatal("purge failure not logged")
	}
	if _, err := e.srv.issueToken(context.Background(), &store.User{ID: "u"}, store.TokenInvite, time.Hour); err == nil {
		t.Fatal("token on closed store")
	}
	_ = p
}
