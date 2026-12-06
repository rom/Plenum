package server

import (
	"context"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/store"
)

// TestCluster_CohostRouting: a co-host on other nodes than the one that
// owns the live session streams through a relay, and their controls are
// proxied to the owner, where the capability is checked and audited;
// their presence and activity reach the relayed presenter frames.
func TestCluster_CohostRouting(t *testing.T) {
	eachCluster(t, func(t *testing.T, driver, dsn string) {
		c := newCluster(t, driver, dsn, 3)
		a, b, cn := c.nodes[0], c.nodes[1], c.nodes[2]
		p := c.start(a)
		if _, err := CreateUser(context.Background(), a.st, 12, NewUserInput("co@x.se", "Co Host", auth.RolePresenter, testPassword)); err != nil {
			t.Fatal(err)
		}
		if r := c.client(a).do("POST", "/api/v1/presentations/"+p.ID+"/access", map[string]any{"email": "co@x.se", "role": "co-host", "caps": []string{"slides"}}); r.code != 201 {
			t.Fatalf("share: %d %s", r.code, r.body)
		}
		jar, _ := cookiejar.New(nil)
		on := func(n *node) *client {
			return &client{e: n.env, hc: &http.Client{Jar: jar}, headers: map[string]string{}, retryBusy: true}
		}
		cb := on(b)
		if r := cb.do("POST", "/api/v1/auth/login", map[string]string{"email": "co@x.se", "password": testPassword}); r.code != 200 {
			t.Fatalf("login: %d", r.code)
		}
		cb.refreshCSRF()
		cc := on(cn)
		cc.csrf = cb.csrf
		st := openSSE(t, cn.env, cc, cohostPath(p.ID)+"/stream")
		st.waitFor(t, func(f string) bool { return frameField(t, f, "type") == "presenter" })
		if r := cb.do("POST", cohostPath(p.ID), live.Control{Action: "next"}); r.code != 200 {
			t.Fatalf("next via b: %d %s", r.code, r.body)
		}
		st.waitFor(t, func(f string) bool { return strings.Contains(f, `"slide_index":1`) })
		// Presence and the activity line reach the stream relayed by c.
		if r := cc.do("POST", cohostPath(p.ID)+"/presence", map[string]any{}); r.code != 204 {
			t.Fatalf("presence via c: %d %s", r.code, r.body)
		}
		st.waitFor(t, func(f string) bool {
			return strings.Contains(f, `"cohosts":[{"id"`) && strings.Contains(f, `"kind":"slide"`)
		})
		if r := cc.do("GET", cohostPath(p.ID), nil); r.code != 200 || !strings.Contains(string(r.body), `"slide_index":1`) {
			t.Fatalf("snapshot via c: %d %s", r.code, r.body)
		}
		if r := cc.do("POST", cohostPath(p.ID), live.Control{Action: "stop"}); r.code != 403 {
			t.Fatalf("stop via c: %d", r.code)
		}
		if r := cc.do("POST", cohostPath(p.ID), live.Control{Action: "entry_status", Target: "x", Status: "visible"}); r.code != 403 {
			t.Fatalf("replies without the capability via c: %d", r.code)
		}
		evs, err := a.st.ListAudit(context.Background(), store.AuditFilter{TargetID: p.ID, Limit: 100})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, ev := range evs {
			if ev.Actor == "co@x.se" {
				got = append(got, ev.Action+":"+ev.Outcome)
			}
		}
		if s := strings.Join(got, " "); !strings.Contains(s, "live.next:success") || strings.Count(s, "cohost.denied:denied") != 2 {
			t.Fatalf("audit %v", got)
		}
	})
}
