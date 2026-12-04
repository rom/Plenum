package server

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auditchain"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func (e *env) auditActions(target string) []string {
	e.t.Helper()
	evs, err := e.st.ListAudit(context.Background(), store.AuditFilter{TargetID: target, Limit: 1000})
	if err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for _, ev := range evs {
		out = append(out, ev.Action+":"+ev.Outcome)
	}
	return out
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (c *client) hold(typ, id string) store.LegalHold {
	c.e.t.Helper()
	r := c.do("POST", "/api/v1/admin/holds", map[string]string{"target_type": typ, "target_id": id, "reason": "Litigation", "case_ref": "CASE-7"})
	if r.code != 201 {
		c.e.t.Fatalf("hold: %d %s", r.code, r.body)
	}
	var h store.LegalHold
	r.json(c.e.t, &h)
	return h
}

func TestLegalHold_SecurityBlocksDeletion(t *testing.T) {
	e := newEnv(t)
	pres := e.user("p@x.se", "presenter")
	p := pres.createPres(quizDeck())
	h := e.admin.hold("presentation", p.ID)

	for _, tc := range []struct{ method, path string }{
		{"DELETE", "/api/v1/presentations/" + p.ID},
		{"DELETE", "/api/v1/presentations/" + p.ID + "/results"},
	} {
		r := pres.do(tc.method, tc.path, nil)
		if r.code != 409 || r.errCode() != "legal_hold" || !strings.Contains(string(r.body), "legal hold") {
			t.Fatalf("%s %s: %d %s", tc.method, tc.path, r.code, r.body)
		}
	}
	acts := e.auditActions(p.ID)
	if !has(acts, "legal_hold.place:success") || !has(acts, "presentation.delete:denied") || !has(acts, "results.erase:denied") {
		t.Fatalf("%v", acts)
	}
	var list []map[string]any
	e.admin.do("GET", "/api/v1/admin/holds", nil).json(t, &list)
	if len(list) != 1 || list[0]["label"] != p.Title || list[0]["case_ref"] != "CASE-7" {
		t.Fatalf("%+v", list)
	}
	if r := e.admin.do("POST", "/api/v1/admin/holds/"+h.ID+"/release", map[string]string{"reason": ""}); r.code != 400 {
		t.Fatal("release without reason")
	}
	if r := e.admin.do("POST", "/api/v1/admin/holds/"+h.ID+"/release", map[string]string{"reason": "Case closed"}); r.code != 200 {
		t.Fatalf("release: %d %s", r.code, r.body)
	}
	if r := e.admin.do("POST", "/api/v1/admin/holds/"+h.ID+"/release", map[string]string{"reason": "again"}); r.code != 409 {
		t.Fatalf("double release: %d", r.code)
	}
	e.admin.do("GET", "/api/v1/admin/holds", nil).json(t, &list)
	if len(list) != 0 {
		t.Fatal("released hold still active")
	}
	e.admin.do("GET", "/api/v1/admin/holds?all=1", nil).json(t, &list)
	if len(list) != 1 {
		t.Fatal("history")
	}
	if r := pres.do("DELETE", "/api/v1/presentations/"+p.ID, nil); r.code != 204 {
		t.Fatalf("delete after release: %d %s", r.code, r.body)
	}

	// A hold on a user blocks deleting the account and their presentations.
	p2 := pres.createPres(quizDeck())
	e.admin.hold("user", e.uid("p@x.se"))
	if r := e.admin.do("DELETE", "/api/v1/admin/users/"+e.uid("p@x.se"), nil); r.code != 409 || r.errCode() != "legal_hold" {
		t.Fatalf("user delete: %d %s", r.code, r.body)
	}
	if r := pres.do("DELETE", "/api/v1/presentations/"+p2.ID, nil); r.code != 409 {
		t.Fatalf("owner hold: %d", r.code)
	}
}

func TestLegalHold_Malformed(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	cases := []struct {
		body any
		code int
	}{
		{map[string]string{"target_type": "folder", "target_id": p.ID, "reason": "x"}, 400},
		{map[string]string{"target_type": "presentation", "target_id": p.ID, "reason": "  "}, 400},
		{map[string]string{"target_type": "presentation", "target_id": "../etc", "reason": "x"}, 404},
		{map[string]string{"target_type": "presentation", "target_id": model.NewID(), "reason": "x"}, 404},
		{map[string]string{"target_type": "user", "target_id": model.NewID(), "reason": "x"}, 404},
		{map[string]any{"target_type": "user", "extra": 1}, 400},
		{`{"target_type":`, 400},
	}
	for i, c := range cases {
		if r := e.admin.do("POST", "/api/v1/admin/holds", c.body); r.code != c.code {
			t.Errorf("case %d: %d %s", i, r.code, r.body)
		}
	}
	if r := e.admin.do("POST", "/api/v1/admin/holds/"+model.NewID()+"/release", map[string]string{"reason": "x"}); r.code != 404 {
		t.Fatal("unknown hold")
	}
	if r := e.admin.do("POST", "/api/v1/admin/holds/x/release", `{"reason":`); r.code != 400 {
		t.Fatal("bad json")
	}
}

func TestCompliance_SecurityRBACAndCSRF(t *testing.T) {
	e := newEnv(t)
	pres := e.user("p@x.se", "presenter")
	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/v1/admin/holds"}, {"POST", "/api/v1/admin/holds"}, {"GET", "/api/v1/admin/approvals"},
		{"GET", "/api/v1/admin/audit/export"}, {"GET", "/api/v1/admin/audit/verify"}, {"DELETE", "/api/v1/admin/trash/x"},
		{"GET", "/api/v1/admin/users/x/export"}, {"POST", "/api/v1/admin/approvals/x/approve"},
	} {
		if r := pres.do(tc.method, tc.path, map[string]string{}); r.code != 403 {
			t.Errorf("%s %s: %d", tc.method, tc.path, r.code)
		}
	}
	anon := e.client()
	if r := anon.do("GET", "/api/v1/account/export", nil); r.code != 401 {
		t.Fatal("anonymous export")
	}
	csrf := e.admin.csrf
	e.admin.csrf = ""
	if r := e.admin.do("POST", "/api/v1/admin/holds", map[string]string{}); r.code != 403 || r.errCode() != "csrf" {
		t.Fatalf("csrf: %d", r.code)
	}
	e.admin.csrf = csrf
}

func TestRetention_LogicAndBoundary(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.Privacy.RetentionDays = 30
		c.Compliance.Retention = config.RetentionBounds{AllowOverride: true, MinDays: 7, MaxDays: 90, AllowKeepForever: false}
	})
	pres := e.user("p@x.se", "presenter")
	other := e.user("o@x.se", "presenter")
	p := pres.createPres(quizDeck())
	path := "/api/v1/presentations/" + p.ID + "/retention"
	var v retentionView
	pres.do("GET", path, nil).json(t, &v)
	if v.Days != 0 || v.EffectiveDays != 30 || v.MinDays != 7 || v.MaxDays != 90 || v.AllowForever {
		t.Fatalf("%+v", v)
	}
	for days, code := range map[int]int{6: 400, 7: 200, 90: 200, 91: 400, -1: 400, -2: 400, 0: 200} {
		if r := pres.do("PUT", path, map[string]int{"days": days}); r.code != code {
			t.Errorf("days %d: %d %s", days, r.code, r.body)
		}
	}
	if r := pres.do("PUT", path, map[string]int{"days": 10}); r.code != 200 {
		t.Fatal(r.code)
	}
	pres.do("GET", path, nil).json(t, &v)
	if v.Days != 10 || v.EffectiveDays != 10 {
		t.Fatalf("%+v", v)
	}
	if r := other.do("PUT", path, map[string]int{"days": 10}); r.code != 404 {
		t.Fatalf("IDOR: %d", r.code)
	}
	if r := other.do("GET", path, nil); r.code != 404 {
		t.Fatalf("IDOR read: %d", r.code)
	}
	if r := pres.do("PUT", path, `{"days":"x"}`); r.code != 400 {
		t.Fatal("malformed")
	}
	if !has(e.auditActions(p.ID), "retention.set:success") {
		t.Fatal("not audited")
	}
	e.cfg.Compliance.Retention.AllowOverride = false
	if r := pres.do("PUT", path, map[string]int{"days": 10}); r.code != 409 {
		t.Fatalf("locked: %d", r.code)
	}

	// The purge job honours the override (10 days) over the global 30.
	e.cfg.Compliance.Retention.AllowOverride = true
	pres.control(p.ID, live.Control{Action: "start"})
	e.join(p.Code).respond("mc", model.Answer{Choices: []string{"a"}})
	e.lm.Flush()
	e.srv.now = func() time.Time { return time.Now().Add(15 * 24 * time.Hour) }
	e.srv.purge(context.Background())
	if r, _ := e.st.LoadResults(context.Background(), p.ID); len(r.Responses) != 0 {
		t.Fatal("override not honoured")
	}
}

func TestSoftDelete_LogicTrashAndRestore(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Compliance.Deletion.SoftDelete = true; c.Compliance.Deletion.TrashDays = 7 })
	pres := e.user("p@x.se", "presenter")
	other := e.user("o@x.se", "presenter")
	p := pres.createPres(quizDeck())
	r := pres.do("DELETE", "/api/v1/presentations/"+p.ID, nil)
	if r.code != 200 || !strings.Contains(string(r.body), "trashed") {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if r := pres.do("GET", "/api/v1/presentations/"+p.ID, nil); r.code != 404 {
		t.Fatal("trashed presentation still readable")
	}
	if r := e.client().do("POST", "/api/v1/join", map[string]string{"code": p.Code}); r.code != 404 {
		t.Fatalf("trashed presentation joinable: %d", r.code)
	}
	var items []store.TrashItem
	pres.do("GET", "/api/v1/trash", nil).json(t, &items)
	if len(items) != 1 || items[0].TargetID != p.ID {
		t.Fatalf("%+v", items)
	}
	other.do("GET", "/api/v1/trash", nil).json(t, &items)
	if len(items) != 0 {
		t.Fatal("someone else's trash visible")
	}
	if r := other.do("POST", "/api/v1/trash/"+p.ID+"/restore", nil); r.code != 404 {
		t.Fatalf("IDOR restore: %d", r.code)
	}
	if r := pres.do("POST", "/api/v1/trash/"+p.ID+"/restore", nil); r.code != 204 {
		t.Fatalf("restore: %d %s", r.code, r.body)
	}
	if r := pres.do("GET", "/api/v1/presentations/"+p.ID, nil); r.code != 200 {
		t.Fatal("restored presentation missing")
	}
	acts := e.auditActions(p.ID)
	if !has(acts, "presentation.trash:success") || !has(acts, "presentation.restore:success") {
		t.Fatalf("%v", acts)
	}

	// The job empties the trash after the grace period, except held items.
	pres.do("DELETE", "/api/v1/presentations/"+p.ID, nil)
	held := pres.createPres(quizDeck())
	pres.do("DELETE", "/api/v1/presentations/"+held.ID, nil)
	e.admin.hold("presentation", held.ID)
	e.srv.now = func() time.Time { return time.Now().Add(6 * 24 * time.Hour) }
	e.srv.purge(context.Background())
	if _, err := e.st.GetPresentationAny(context.Background(), p.ID); err != nil {
		t.Fatal("purged before the grace period ended")
	}
	e.srv.now = func() time.Time { return time.Now().Add(8 * 24 * time.Hour) }
	e.srv.purge(context.Background())
	if _, err := e.st.GetPresentationAny(context.Background(), p.ID); err == nil {
		t.Fatal("not purged after the grace period")
	}
	if _, err := e.st.GetPresentationAny(context.Background(), held.ID); err != nil {
		t.Fatal("held presentation purged")
	}
	if !strings.Contains(e.logText(), "trash purge skipped: legal hold") {
		t.Fatal("skip not logged")
	}
	if r := e.admin.do("DELETE", "/api/v1/admin/trash/"+held.ID, nil); r.code != 409 {
		t.Fatalf("admin purge of held item: %d", r.code)
	}

	// Users: trashed (disabled), restorable by an admin, purgeable now.
	uid := e.uid("o@x.se")
	if r := e.admin.do("DELETE", "/api/v1/admin/users/"+uid, nil); r.code != 200 {
		t.Fatalf("user soft delete: %d %s", r.code, r.body)
	}
	if r := other.do("GET", "/api/v1/auth/me", nil); r.code != 401 {
		t.Fatal("trashed user still signed in")
	}
	e.admin.do("GET", "/api/v1/trash?scope=all", nil).json(t, &items)
	if len(items) != 2 {
		t.Fatalf("%+v", items)
	}
	if r := e.admin.do("POST", "/api/v1/trash/"+uid+"/restore", nil); r.code != 204 {
		t.Fatal("restore user")
	}
	if u, _ := e.st.GetUser(context.Background(), uid); u.Disabled {
		t.Fatal("restored user still disabled")
	}
	e.admin.do("DELETE", "/api/v1/admin/users/"+uid, nil)
	if r := e.admin.do("DELETE", "/api/v1/admin/trash/"+uid, nil); r.code != 204 {
		t.Fatalf("purge now: %d %s", r.code, r.body)
	}
	if _, err := e.st.GetUser(context.Background(), uid); err == nil {
		t.Fatal("user not deleted")
	}
	if r := e.admin.do("DELETE", "/api/v1/admin/trash/"+uid, nil); r.code != 404 {
		t.Fatal("gone")
	}
}

func TestFourEyes_SecurityApproval(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.Compliance.Deletion.FourEyes = config.FourEyes{UserDelete: true, ResultsErase: true, Expiry: 2 * time.Hour}
	})
	admin2 := e.user("admin2@x.se", "admin")
	e.user("victim@x.se", "presenter")
	vid := e.uid("victim@x.se")
	r := e.admin.do("DELETE", "/api/v1/admin/users/"+vid+"?reason=Left+the+company", nil)
	if r.code != 202 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	var pending struct {
		Status  string                `json:"status"`
		Request store.DeletionRequest `json:"request"`
	}
	r.json(t, &pending)
	if pending.Status != "pending_approval" || pending.Request.Reason != "Left the company" {
		t.Fatalf("%+v", pending)
	}
	var again struct {
		Request store.DeletionRequest `json:"request"`
	}
	e.admin.do("DELETE", "/api/v1/admin/users/"+vid, nil).json(t, &again)
	if again.Request.ID != pending.Request.ID {
		t.Fatal("duplicate request created")
	}
	rid := pending.Request.ID
	if r := e.admin.do("POST", "/api/v1/admin/approvals/"+rid+"/approve", nil); r.code != 403 || r.errCode() != "four_eyes" {
		t.Fatalf("self approval: %d %s", r.code, r.body)
	}
	if _, err := e.st.GetUser(context.Background(), vid); err != nil {
		t.Fatal("deleted without approval")
	}
	var list []store.DeletionRequest
	admin2.do("GET", "/api/v1/admin/approvals", nil).json(t, &list)
	if len(list) != 1 {
		t.Fatalf("%+v", list)
	}
	if r := admin2.do("POST", "/api/v1/approvals/"+rid+"/cancel", nil); r.code != 404 {
		t.Fatalf("cancel by someone else: %d", r.code)
	}
	if r := admin2.do("POST", "/api/v1/admin/approvals/"+rid+"/approve", nil); r.code != 200 {
		t.Fatalf("approve: %d %s", r.code, r.body)
	}
	if _, err := e.st.GetUser(context.Background(), vid); err == nil {
		t.Fatal("approved deletion not executed")
	}
	if r := admin2.do("POST", "/api/v1/admin/approvals/"+rid+"/approve", nil); r.code != 409 {
		t.Fatalf("second approval: %d", r.code)
	}
	acts := e.auditActions(vid)
	if !has(acts, "approval.request:pending") || !has(acts, "approval.approve:denied") || !has(acts, "approval.approve:success") || !has(acts, "user.delete:success") {
		t.Fatalf("%v", acts)
	}

	// Results erase requested by a presenter, rejected, then re-requested
	// and cancelled by the requester, then approved.
	pres := e.user("p@x.se", "presenter")
	p := pres.createPres(quizDeck())
	pres.control(p.ID, live.Control{Action: "start"})
	e.join(p.Code).respond("mc", model.Answer{Choices: []string{"a"}})
	e.lm.Flush()
	pres.do("DELETE", "/api/v1/presentations/"+p.ID+"/results", nil).json(t, &pending)
	if r := e.admin.do("POST", "/api/v1/admin/approvals/"+pending.Request.ID+"/reject", nil); r.code != 200 {
		t.Fatal("reject")
	}
	pres.do("DELETE", "/api/v1/presentations/"+p.ID+"/results", nil).json(t, &pending)
	if r := pres.do("POST", "/api/v1/approvals/"+pending.Request.ID+"/cancel", nil); r.code != 200 {
		t.Fatalf("cancel: %d %s", r.code, r.body)
	}
	pres.do("DELETE", "/api/v1/presentations/"+p.ID+"/results", nil).json(t, &pending)
	h := e.admin.hold("presentation", p.ID)
	if r := e.admin.do("POST", "/api/v1/admin/approvals/"+pending.Request.ID+"/approve", nil); r.code != 409 {
		t.Fatalf("approve while held: %d", r.code)
	}
	e.admin.do("POST", "/api/v1/admin/holds/"+h.ID+"/release", map[string]string{"reason": "done"})
	if r := e.admin.do("POST", "/api/v1/admin/approvals/"+pending.Request.ID+"/approve", nil); r.code != 200 {
		t.Fatalf("approve: %d %s", r.code, r.body)
	}
	if res, _ := e.st.LoadResults(context.Background(), p.ID); len(res.Responses) != 0 {
		t.Fatal("results not erased")
	}

	// Expiry.
	pres.do("DELETE", "/api/v1/presentations/"+p.ID+"/results", nil).json(t, &pending)
	e.srv.now = func() time.Time { return time.Now().Add(3 * time.Hour) }
	if r := e.admin.do("POST", "/api/v1/admin/approvals/"+pending.Request.ID+"/approve", nil); r.code != 410 {
		t.Fatalf("expired: %d", r.code)
	}
	admin2.do("GET", "/api/v1/admin/approvals?all=1", nil).json(t, &list)
	for _, x := range list {
		if x.ID == pending.Request.ID && x.Status != store.RequestExpired {
			t.Fatalf("%+v", x)
		}
	}
	if r := e.admin.do("POST", "/api/v1/admin/approvals/"+model.NewID()+"/approve", nil); r.code != 404 {
		t.Fatal("unknown request")
	}
}

func TestFourEyes_EdgeLastAdminAndSelf(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Compliance.Deletion.FourEyes.UserDelete = true })
	admin2 := e.user("admin2@x.se", "admin")
	// admin requests deletion of admin2; admin2 cannot approve their own deletion.
	var pending struct {
		Request store.DeletionRequest `json:"request"`
	}
	e.admin.do("DELETE", "/api/v1/admin/users/"+e.uid("admin2@x.se"), nil).json(t, &pending)
	if r := admin2.do("POST", "/api/v1/admin/approvals/"+pending.Request.ID+"/approve", nil); r.code != 409 || r.errCode() != "self" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// Soft delete + four eyes: approval trashes the account.
	e.cfg.Compliance.Deletion.SoftDelete, e.cfg.Compliance.Deletion.TrashDays = true, 3
	e.user("x@x.se", "presenter")
	e.admin.do("DELETE", "/api/v1/admin/users/"+e.uid("x@x.se"), nil).json(t, &pending)
	if r := admin2.do("POST", "/api/v1/admin/approvals/"+pending.Request.ID+"/approve", nil); r.code != 200 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if it, err := e.st.GetTrash(context.Background(), e.uid("x@x.se")); err != nil || it.TargetType != "user" {
		t.Fatal("approved soft delete must trash the account")
	}
}

func zipFiles(t *testing.T, b []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatalf("zip: %v (%q)", err, b[:min(len(b), 200)])
	}
	out := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		d, _ := io.ReadAll(rc)
		rc.Close()
		out[f.Name] = string(d)
	}
	return out
}

func TestDSAR_SecurityExcludesOthersData(t *testing.T) {
	e := newEnv(t)
	a := e.user("alice@x.se", "presenter")
	e.user("bob@x.se", "presenter")
	p := a.createPres(quizDeck())
	if r := a.do("POST", "/api/v1/presentations/"+p.ID+"/access", map[string]any{"email": "bob@x.se", "role": "viewer"}); r.code != 201 {
		t.Fatalf("share: %d %s", r.code, r.body)
	}
	// Bob shares with Alice too; Bob's own grant list must not leak.
	b := e.user("bob2@x.se", "presenter")
	pb := b.createPres(quizDeck())
	b.do("POST", "/api/v1/presentations/"+pb.ID+"/access", map[string]any{"email": "alice@x.se", "role": "editor"})
	b.do("POST", "/api/v1/presentations/"+pb.ID+"/access", map[string]any{"email": "bob@x.se", "role": "viewer"})
	e.admin.do("PUT", "/api/v1/admin/users/"+e.uid("alice@x.se"), map[string]any{"role": "presenter"})
	// Participant data on Alice's presentation (someone else's).
	a.control(p.ID, live.Control{Action: "start"})
	part := e.join(p.Code)
	part.do("POST", "/api/v1/live/"+p.Code+"/questions", map[string]string{"text": "secret participant question"})
	e.lm.Flush()
	up := a.raw("POST", "/api/v1/media", bytes.NewReader(pngBytes(4, 4)), map[string]string{"Content-Type": "image/png"})
	if up.code != 201 {
		t.Fatalf("upload: %d %s", up.code, up.body)
	}

	r := a.raw("GET", "/api/v1/account/export", nil, nil)
	if r.code != 200 || r.header.Get("Content-Type") != "application/zip" || !strings.Contains(r.header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("%d %s", r.code, r.header)
	}
	files := zipFiles(t, r.body)
	for _, name := range []string{"manifest.json", "profile.json", "sessions.json", "grants.json", "folders.json", "media.json", "audit.json",
		"summary.md", "summary.html", "presentations/" + p.ID + ".json"} {
		if _, ok := files[name]; !ok {
			t.Fatalf("missing %s in %v", name, keys(files))
		}
	}
	all := strings.Join(values(files), "\n")
	for _, leak := range []string{"bob@x.se", "bob2@x.se", "admin@example.com", "secret participant question", a.csrf} {
		if strings.Contains(all, leak) {
			t.Errorf("export leaks %q", leak)
		}
	}
	if !strings.Contains(files["profile.json"], "alice@x.se") || !strings.Contains(files["summary.html"], "<h1>Your data in Plenum</h1>") {
		t.Fatal("own data missing")
	}
	if strings.Contains(files["grants.json"], pb.ID) && strings.Contains(files["grants.json"], e.uid("bob@x.se")) &&
		strings.Count(files["grants.json"], e.uid("bob@x.se")) > 1 {
		t.Fatal("grant between other people leaked")
	}
	var grants []store.GrantRef
	json.Unmarshal([]byte(files["grants.json"]), &grants)
	for _, g := range grants {
		if g.PresentationID == pb.ID && g.UserID != e.uid("alice@x.se") {
			t.Fatalf("grant of someone else on a presentation Alice does not own: %+v", g)
		}
	}
	var man dsarManifest
	json.Unmarshal([]byte(files["manifest.json"]), &man)
	if man.Media != 1 || man.Presentations != 1 || man.Format != DSARFormat {
		t.Fatalf("%+v", man)
	}
	// Admin export for Alice is audited with the admin as actor.
	if r := e.admin.raw("GET", "/api/v1/admin/users/"+e.uid("alice@x.se")+"/export", nil, nil); r.code != 200 {
		t.Fatal(r.code)
	}
	if r := e.admin.raw("GET", "/api/v1/admin/users/"+model.NewID()+"/export", nil, nil); r.code != 404 {
		t.Fatal("unknown user")
	}
	evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "dsar.export", Limit: 10})
	if len(evs) != 2 || evs[0].ActorID != e.uid("admin@example.com") || evs[0].TargetID != e.uid("alice@x.se") {
		t.Fatalf("%+v", evs)
	}
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func values(m map[string]string) []string {
	var out []string
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

func TestDSAR_SizeAndRateLimit(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Compliance.DSAR.PerUserPerHour = 2 })
	a := e.user("alice@x.se", "presenter")
	for i := 0; i < 2; i++ {
		if r := a.raw("GET", "/api/v1/account/export", nil, nil); r.code != 200 {
			t.Fatal(r.code)
		}
	}
	if r := a.raw("GET", "/api/v1/account/export", nil, nil); r.code != 429 {
		t.Fatalf("rate limit: %d", r.code)
	}
	e.cfg.Compliance.DSAR.MaxBytes = 400
	if r := e.admin.raw("GET", "/api/v1/account/export", nil, nil); r.code != 413 {
		t.Fatalf("size limit: %d %s", r.code, r.body)
	}
}

func TestRedactEmails_Encoding(t *testing.T) {
	in := `{"email":"Bob.Smith+x@sub.example.org","me":"alice@x.se","n":"åsa@exämple.se"}`
	got := redactEmails(in, "ALICE@x.se")
	if strings.Contains(got, "Bob.Smith") || !strings.Contains(got, "alice@x.se") || strings.Contains(got, "åsa@") {
		t.Fatal(got)
	}
	if mediaExt("image/jpeg") != ".jpg" || mediaExt("image/gif") != ".gif" || mediaExt("image/webp") != ".webp" || mediaExt("x") != ".bin" {
		t.Fatal("ext")
	}
	if fmtTS(0) != "—" {
		t.Fatal("fmtTS")
	}
}

func TestParticipantExport_SecurityOwnDataOnly(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	me := e.join(p.Code)
	them := e.join(p.Code)
	me.respond("mc", model.Answer{Choices: []string{"a"}})
	them.respond("mc", model.Answer{Choices: []string{"b"}})
	me.do("POST", "/api/v1/live/"+p.Code+"/questions", map[string]string{"text": "my question"})
	them.do("POST", "/api/v1/live/"+p.Code+"/questions", map[string]string{"text": "their question"})
	r := me.do("GET", "/api/v1/live/"+p.Code+"/export", nil)
	if r.code != 200 || !strings.Contains(r.header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("%d %s", r.code, r.body)
	}
	var out participantExport
	r.json(t, &out)
	if len(out.Responses) != 1 || out.Participant["id"] != me.id || len(out.Questions) != 1 || out.Questions[0]["question"] != "my question" {
		t.Fatalf("%+v", out)
	}
	if strings.Contains(string(r.body), "their question") || strings.Contains(string(r.body), them.id) {
		t.Fatal("other participant's data leaked")
	}
	if out.Responses[0]["slide_title"] != "Pick" || !strings.Contains(out.Notice, "token") {
		t.Fatalf("%+v", out.Responses)
	}
	if r := e.client().do("GET", "/api/v1/live/"+p.Code+"/export", nil); r.code != 401 {
		t.Fatalf("no token: %d", r.code)
	}
	// Rate limited per participant.
	codes := map[int]int{}
	for i := 0; i < 10; i++ {
		codes[me.do("GET", "/api/v1/live/"+p.Code+"/export", nil).code]++
	}
	if codes[429] == 0 {
		t.Fatalf("%v", codes)
	}
}

func TestAuditExport_SecuritySignedChain(t *testing.T) {
	e := newEnv(t)
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	// Unsigned first.
	if r := e.admin.raw("GET", "/api/v1/admin/audit/pubkey", nil, nil); r.code != 404 {
		t.Fatal("pubkey without key")
	}
	r := e.admin.raw("GET", "/api/v1/admin/audit/export", nil, nil)
	ex, err := auditchain.Read(bytes.NewReader(r.body), int64(len(r.body)))
	if err != nil {
		t.Fatal(err)
	}
	if rep := auditchain.VerifyExport(ex, nil); !rep.OK() || rep.Signature != "unsigned" {
		t.Fatalf("%+v", rep)
	}
	e.srv.d().comp.key = key
	e.admin.createPres(quizDeck())
	r = e.admin.raw("GET", "/api/v1/admin/audit/export", nil, nil)
	if r.code != 200 || r.header.Get("Content-Type") != "application/zip" {
		t.Fatal(r.code)
	}
	ex, err = auditchain.Read(bytes.NewReader(r.body), int64(len(r.body)))
	if err != nil {
		t.Fatal(err)
	}
	rep := auditchain.VerifyExport(ex, pub)
	if !rep.OK() || !rep.KeyPinned || rep.FirstSeq != 1 || rep.Anchor != auditchain.Genesis {
		t.Fatalf("%+v", rep)
	}
	if last := ex.Entries[len(ex.Entries)-1]; last.Action != "audit.export" {
		t.Fatalf("the export must record itself: %+v", last)
	}
	// Range export.
	r = e.admin.raw("GET", "/api/v1/admin/audit/export?from=2&to=3", nil, nil)
	ex, _ = auditchain.Read(bytes.NewReader(r.body), int64(len(r.body)))
	if len(ex.Entries) != 2 || ex.Entries[0].Seq != 2 {
		t.Fatalf("%+v", ex.Entries)
	}
	if r := e.admin.raw("GET", "/api/v1/admin/audit/export?from=5&to=2", nil, nil); r.code != 400 {
		t.Fatal("bad range")
	}
	pk := e.admin.raw("GET", "/api/v1/admin/audit/pubkey", nil, nil)
	if got, err := auditchain.ParsePublicKey(pk.body); err != nil || !got.Equal(pub) {
		t.Fatal("pubkey endpoint")
	}
	var v struct {
		Chain   store.ChainStatus `json:"chain"`
		Signing map[string]any    `json:"signing"`
	}
	e.admin.do("GET", "/api/v1/admin/audit/verify", nil).json(t, &v)
	if !v.Chain.OK || v.Signing["key_id"] != auditchain.KeyID(pub) {
		t.Fatalf("%+v", v)
	}
	e.sqlExec(`UPDATE audit_log SET actor='mallory' WHERE seq=2`)
	e.admin.do("GET", "/api/v1/admin/audit/verify", nil).json(t, &v)
	if v.Chain.OK || v.Chain.Break.Seq != 2 {
		t.Fatalf("tampering not detected: %+v", v.Chain)
	}
	if !strings.Contains(e.logText(), "audit chain verification failed") {
		t.Fatal("not logged")
	}
}

func TestAuditExport_SizeRateLimited(t *testing.T) {
	e := newEnv(t)
	codes := map[int]int{}
	for i := 0; i < 8; i++ {
		codes[e.admin.raw("GET", "/api/v1/admin/audit/export", nil, nil).code]++
	}
	if codes[http.StatusTooManyRequests] == 0 {
		t.Fatalf("%v", codes)
	}
}

func TestAuditAnchor_LogicLoggedPerInterval(t *testing.T) {
	e := newEnv(t)
	e.srv.purge(context.Background())
	e.srv.purge(context.Background())
	if n := strings.Count(e.logText(), "audit anchor"); n != 1 {
		t.Fatalf("anchored %d times", n)
	}
	e.srv.now = func() time.Time { return time.Now().Add(25 * time.Hour) }
	e.srv.purge(context.Background())
	if n := strings.Count(e.logText(), "audit anchor"); n != 2 {
		t.Fatalf("anchored %d times", n)
	}
	e.cfg.Compliance.Audit.AnchorInterval = 0
	e.srv.now = func() time.Time { return time.Now().Add(100 * time.Hour) }
	e.srv.purge(context.Background())
	if n := strings.Count(e.logText(), "audit anchor"); n != 2 {
		t.Fatal("disabled anchoring still logs")
	}
}

func TestCompliance_ResilienceDatabaseFaults(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.Compliance.Deletion.SoftDelete = true
		c.Compliance.Deletion.FourEyes = config.FourEyes{UserDelete: true, ResultsErase: true, Expiry: time.Hour}
	})
	pres := e.user("p@x.se", "presenter")
	p := pres.createPres(quizDeck())
	uid := e.uid("p@x.se")
	// Hold labels for users and for targets that no longer exist.
	e.admin.hold("user", uid)
	gone := e.admin.createPres(quizDeck())
	e.admin.hold("presentation", gone.ID)
	e.st.DeletePresentation(context.Background(), gone.ID)
	var holds []map[string]any
	e.admin.do("GET", "/api/v1/admin/holds", nil).json(t, &holds)
	labels := map[string]bool{}
	for _, h := range holds {
		labels[h["label"].(string)] = true
	}
	if !labels["p@x.se"] || !labels[""] {
		t.Fatalf("%v", labels)
	}
	e.sqlExec("DROP TABLE legal_holds")
	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/v1/admin/holds"},
		{"DELETE", "/api/v1/presentations/" + p.ID},
		{"DELETE", "/api/v1/presentations/" + p.ID + "/results"},
		{"DELETE", "/api/v1/admin/users/" + uid},
		{"GET", "/api/v1/presentations/" + p.ID + "/retention"},
		{"POST", "/api/v1/admin/holds/" + model.NewID() + "/release"},
	} {
		if r := e.admin.do(tc.method, tc.path, map[string]string{"reason": "x"}); r.code != 500 {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, r.code, r.body)
		}
	}
	e.sqlExec("DROP TABLE presentation_retention", "DROP TABLE deletion_requests", "DROP TABLE trash")
	for _, tc := range []struct{ method, path string }{
		{"PUT", "/api/v1/presentations/" + p.ID + "/retention"},
		{"GET", "/api/v1/trash"},
		{"POST", "/api/v1/trash/" + p.ID + "/restore"},
		{"GET", "/api/v1/admin/approvals"},
		{"POST", "/api/v1/admin/approvals/" + model.NewID() + "/approve"},
	} {
		if r := e.admin.do(tc.method, tc.path, map[string]int{"days": 9}); r.code != 500 {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, r.code, r.body)
		}
	}
	e.srv.purge(context.Background())
	for _, msg := range []string{"retention purge failed", "trash purge failed", "expiring approvals failed"} {
		if !strings.Contains(e.logText(), msg) {
			t.Errorf("%q not logged", msg)
		}
	}
	e.sqlExec("DROP TABLE audit_head")
	if r := e.admin.raw("GET", "/api/v1/admin/audit/export", nil, nil); r.code != 500 {
		t.Fatal(r.code)
	}
	if r := e.admin.raw("GET", "/api/v1/admin/audit/verify", nil, nil); r.code != 500 {
		t.Fatal(r.code)
	}
	e.srv.now = func() time.Time { return time.Now().Add(48 * time.Hour) }
	e.srv.purge(context.Background())
	if !strings.Contains(e.logText(), "audit anchor failed") {
		t.Fatal("anchor failure not logged")
	}
}
