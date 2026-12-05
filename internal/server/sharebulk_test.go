package server

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// named creates a presenter (or other role) with a display name.
func (e *env) named(email, name, role string) *client {
	e.t.Helper()
	c := e.user(email, role)
	u, err := e.st.GetUserByEmail(context.Background(), email)
	if err != nil {
		e.t.Fatal(err)
	}
	u.Name = name
	if err := e.st.UpdateUser(context.Background(), u); err != nil {
		e.t.Fatal(err)
	}
	return c
}

type bulkOut struct {
	Role    string            `json:"role"`
	Results []bulkShareResult `json:"results"`
}

func bulk(t *testing.T, c *client, pid string, body map[string]any) (int, bulkOut, string) {
	t.Helper()
	r := c.do("POST", "/api/v1/presentations/"+pid+"/access/bulk", body)
	var out bulkOut
	if r.code == 200 {
		r.json(t, &out)
	}
	return r.code, out, r.errCode()
}

func statuses(out bulkOut) string {
	var s []string
	for _, r := range out.Results {
		s = append(s, r.Token+"="+r.Status)
	}
	return strings.Join(s, " ")
}

func TestBulkShare_Mentions(t *testing.T) {
	e := newEnv(t, withMail)
	owner := e.named("owner@x.se", "Olle Owner", auth.RolePresenter)
	e.named("ada.lovelace@x.se", "Ada Lovelace", auth.RolePresenter)
	e.named("bo@x.se", "Bo Berg", auth.RolePresenter)
	e.named("carl@example.com", "Carl Carlsson", auth.RolePresenter)
	e.named("anna.svensson@x.se", "Anna Svensson", auth.RolePresenter)
	e.named("annika@x.se", "Annika Berg", auth.RolePresenter)
	e.named("ana@x.se", "Ana Lyst", auth.RoleAnalyst)
	e.named("gone@x.se", "Gone Away", auth.RolePresenter)
	gone, _ := e.st.GetUserByEmail(context.Background(), "gone@x.se")
	gone.Disabled = true
	if err := e.st.UpdateUser(context.Background(), gone); err != nil {
		t.Fatal(err)
	}
	p := owner.createPres(quizDeck())

	code, out, _ := bulk(t, owner, p.ID, map[string]any{"role": "editor", "notify": true, "tokens": []string{
		"@ada", "@bo", "carl@example.com", "@ann", "@nobody", "@gone", "gone@x.se", "nobody@x.se", "@ADA",
		"@lovelace", "@ana", "@olle", "owner@x.se", "not an address", "@<script>", "@ab", "@a",
	}})
	if code != 200 || out.Role != "editor" {
		t.Fatalf("bulk: %d %+v", code, out)
	}
	want := "@ada=shared @bo=shared carl@example.com=shared @ann=ambiguous @nobody=not_found @gone=not_found gone@x.se=not_found " +
		"nobody@x.se=not_found @ADA=duplicate @lovelace=duplicate @ana=role_not_allowed @olle=not_found owner@x.se=owner " +
		"not an address=invalid @<script>=invalid @ab=not_found @a=too_short"
	if got := statuses(out); got != want {
		t.Fatalf("statuses:\n got %s\nwant %s", got, want)
	}
	// Results carry only id, e-mail and name; an ambiguous mention lists
	// the candidates the colleague search would suggest.
	if u := out.Results[0].User; u == nil || u.Email != "ada.lovelace@x.se" || u.Name != "Ada Lovelace" {
		t.Fatalf("user: %+v", out.Results[0])
	}
	amb := out.Results[3]
	if amb.User != nil || len(amb.Candidates) != 2 || amb.Candidates[0].Email != "anna.svensson@x.se" || amb.Candidates[1].Email != "annika@x.se" {
		t.Fatalf("ambiguous: %+v", amb)
	}
	for _, r := range out.Results[4:8] {
		if r.User != nil || len(r.Candidates) != 0 {
			t.Fatalf("not found leaks: %+v", r)
		}
	}
	// The grants exist and were audited one by one.
	for _, email := range []string{"ada.lovelace@x.se", "bo@x.se", "carl@example.com"} {
		if role, err := e.st.GetGrantRole(context.Background(), p.ID, e.uid(email)); err != nil || role != "editor" {
			t.Fatalf("%s: %q %v", email, role, err)
		}
	}
	if n := e.auditCount("share.grant"); n != 3 {
		t.Fatalf("audit: %d", n)
	}
	evs, _ := e.st.ListAudit(context.Background(), store.AuditFilter{Action: "share.grant"})
	if len(evs) == 0 || !strings.Contains(evs[0].Detail, `"via":"bulk"`) {
		t.Fatalf("audit detail: %+v", evs)
	}
	e.srv.FlushMail(5 * time.Second)
	if len(e.mail.To("bo@x.se")) != 1 || len(e.mail.To("annika@x.se")) != 0 {
		t.Fatal("notifications")
	}

	// Picking from an ambiguous list: a full address or a more exact mention.
	_, out, _ = bulk(t, owner, p.ID, map[string]any{"role": "viewer", "tokens": []string{"@annika", "@ada", "@bo", "@ada.lovelace"}})
	if got := statuses(out); got != "@annika=shared @ada=updated @bo=updated @ada.lovelace=duplicate" {
		t.Fatalf("second round: %s", got)
	}
	_, out, _ = bulk(t, owner, p.ID, map[string]any{"role": "viewer", "tokens": []string{"bo@x.se"}})
	if got := statuses(out); got != "bo@x.se=unchanged" {
		t.Fatalf("unchanged: %s", got)
	}
	if n := e.auditCount("share.update"); n != 2 {
		t.Fatalf("update audit: %d", n)
	}
	// "@first.last" finds the name when no address starts with it.
	e.named("dora.d@x.se", "Dora Dahl", auth.RolePresenter)
	_, out, _ = bulk(t, owner, p.ID, map[string]any{"role": "viewer", "tokens": []string{"@dora_dahl", "@dahl"}})
	if got := statuses(out); got != "@dora_dahl=shared @dahl=duplicate" {
		t.Fatalf("name forms: %s", got)
	}
}

func TestBulkShare_Validation(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	e.user("ann@x.se", auth.RolePresenter)
	p := owner.createPres(quizDeck())
	many := make([]string, MaxBulkShareTokens+1)
	for i := range many {
		many[i] = "@ann"
	}
	for _, body := range []map[string]any{
		{"role": "boss", "tokens": []string{"ann@x.se"}},
		{"role": "viewer", "tokens": []string{}},
		{"role": "viewer"},
		{"role": "viewer", "tokens": many},
	} {
		if code, _, _ := bulk(t, owner, p.ID, body); code != 400 && code != 422 {
			t.Fatalf("%v: %d", body, code)
		}
	}
	if code, _, _ := bulk(t, owner, p.ID, map[string]any{"role": "viewer", "tokens": []string{strings.Repeat("a", 20000)}}); code != 413 && code != 400 {
		t.Fatalf("huge body: %d", code)
	}
	// Exact mode: mentions need a full address, which does not reveal anything.
	e.cfg.Sharing.UserSearch = "exact"
	_, out, _ := bulk(t, owner, p.ID, map[string]any{"role": "viewer", "tokens": []string{"@ann", "ann@x.se"}})
	if got := statuses(out); got != "@ann=email_required ann@x.se=shared" {
		t.Fatalf("exact: %s", got)
	}
	// CSRF and authentication as for every mutation.
	if r := e.client().do("POST", "/api/v1/presentations/"+p.ID+"/access/bulk", map[string]any{"role": "viewer", "tokens": []string{"ann@x.se"}}); r.code != 401 {
		t.Fatalf("anonymous: %d", r.code)
	}
	owner.csrf = ""
	if code, _, _ := bulk(t, owner, p.ID, map[string]any{"role": "viewer", "tokens": []string{"ann@x.se"}}); code != 403 {
		t.Fatalf("csrf: %d", code)
	}
}

// TestBulkShare_Visibility: callers without share rights learn nothing,
// not even whether the presentation exists, and get no lookups.
func TestBulkShare_Visibility(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	ed := e.user("ed@x.se", auth.RolePresenter)
	co := e.user("co@x.se", auth.RolePresenter)
	stranger := e.user("stranger@x.se", auth.RolePresenter)
	ana := e.user("ana@x.se", auth.RoleAnalyst)
	e.named("ann@x.se", "Ann", auth.RolePresenter)
	p := owner.createPres(quizDeck())
	e.grant(p.ID, "ed@x.se", "editor")
	e.grant(p.ID, "co@x.se", "co-owner")
	e.grant(p.ID, "ana@x.se", "viewer")
	body := map[string]any{"role": "viewer", "tokens": []string{"@ann"}}
	for name, c := range map[string]*client{"editor": ed, "stranger": stranger, "analyst": ana} {
		if code, _, _ := bulk(t, c, p.ID, body); code != 404 {
			t.Errorf("%s: %d", name, code)
		}
	}
	if code, _, _ := bulk(t, stranger, "nope", body); code != 404 {
		t.Fatalf("unknown id: %d", code)
	}
	// A co-owner may share; the owner is not someone to add.
	_, out, _ := bulk(t, co, p.ID, map[string]any{"role": "viewer", "tokens": []string{"@ann", "owner@x.se", "co@x.se", "ed@x.se"}})
	if got := statuses(out); got != "@ann=shared owner@x.se=owner co@x.se=self ed@x.se=updated" {
		t.Fatalf("co-owner: %s", got)
	}
	// The user search behind mentions: only roles that can share, never
	// the caller or disabled accounts, only id, e-mail and name, and words
	// inside the name match too.
	var got []map[string]any
	co.do("GET", "/api/v1/users/search?q=ann", nil).json(t, &got)
	if len(got) != 1 || len(got[0]) != 3 || got[0]["email"] != "ann@x.se" {
		t.Fatalf("search: %+v", got)
	}
	e.named("zed@x.se", "Zed Annberg", auth.RolePresenter)
	co.do("GET", "/api/v1/users/search?q=annb", nil).json(t, &got)
	if len(got) != 1 || got[0]["email"] != "zed@x.se" {
		t.Fatalf("later word: %+v", got)
	}
	if r := ana.do("GET", "/api/v1/users/search?q=ann", nil); r.code != 403 {
		t.Fatalf("analyst search: %d", r.code)
	}
}

func TestBulkShare_Limits(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.RateLimit.Enabled = true })
	owner := e.user("owner@x.se", auth.RolePresenter)
	p := owner.createPres(quizDeck())
	// Every token costs one search: 20 tokens fit the burst once, not twice.
	toks := make([]string, MaxBulkShareTokens)
	for i := range toks {
		toks[i] = "@nobody" + string(rune('a'+i))
	}
	if code, _, _ := bulk(t, owner, p.ID, map[string]any{"role": "viewer", "tokens": toks}); code != 200 {
		t.Fatalf("first: %d", code)
	}
	code, _, ec := bulk(t, owner, p.ID, map[string]any{"role": "viewer", "tokens": toks})
	if code != 429 || ec != "rate_limited" {
		t.Fatalf("second: %d %s", code, ec)
	}
}

func TestBulkShare_GrantLimit(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	p := owner.createPres(quizDeck())
	ctx := context.Background()
	for i := 0; i < store.MaxGrantsPerPresentation; i++ {
		u := &store.User{ID: model.NewID(), Email: "u" + strconv.Itoa(i) + "@x.se", Role: auth.RolePresenter}
		if err := e.st.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		if _, err := e.st.PutGrant(ctx, &store.Grant{PresentationID: p.ID, UserID: u.ID, Role: "viewer", GrantedBy: "test"}); err != nil {
			t.Fatal(err)
		}
	}
	e.user("late@x.se", auth.RolePresenter)
	_, out, _ := bulk(t, owner, p.ID, map[string]any{"role": "editor", "tokens": []string{"late@x.se", "u1@x.se"}})
	if got := statuses(out); got != "late@x.se=limit u1@x.se=updated" {
		t.Fatalf("limit: %s", got)
	}
}

func TestPickMention(t *testing.T) {
	list := []store.UserMatch{{ID: "1", Email: "ada@x.se", Name: "Ada Lovelace"}, {ID: "2", Email: "adam@x.se", Name: "Adam Smith"}}
	if m, ok := pickMention("ada", list); !ok || m.ID != "1" {
		t.Fatal("local part")
	}
	if m, ok := pickMention("adam smith", list); !ok || m.ID != "2" {
		t.Fatal("full name")
	}
	if m, ok := pickMention("ada.lovelace", list); !ok || m.ID != "1" {
		t.Fatal("dotted name")
	}
	if _, ok := pickMention("ad", list); ok {
		t.Fatal("ambiguous picked")
	}
	// Two-letter mentions match exactly only.
	if got := exactMentions("BO", []store.UserMatch{{Email: "bo@x.se"}, {Email: "bob@x.se"}, {Email: "x@x.se", Name: "Bo Berg"}, {Email: "y@x.se", Name: "Bob"}}); len(got) != 2 {
		t.Fatalf("exactMentions: %+v", got)
	}
	both := []store.UserMatch{{ID: "1", Email: "ada@x.se", Name: "Ada A"}, {ID: "2", Email: "ada@y.se", Name: "Ada B"}}
	if _, ok := pickMention("ada", both); ok {
		t.Fatal("two exact picked")
	}
	if !mentionName("åsa.öberg") || mentionName("a b") || mentionName("x<y") || mentionName("") || mentionName(strings.Repeat("a", 121)) {
		t.Fatal("mentionName")
	}
}
