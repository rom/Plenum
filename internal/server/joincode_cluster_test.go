package server

import (
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

// A code changed while the session runs on node a: every node admits the
// new code at once (database lookups, no stale cache), refuses the old one
// for newcomers, and keeps serving participants who joined with the old
// one; the QR join link works through any node.
func TestCluster_JoinCodeChange(t *testing.T) {
	eachCluster(t, func(t *testing.T, driver, dsn string) {
		c := newCluster(t, driver, dsn, 2)
		a, b := c.nodes[0], c.nodes[1]
		p := c.start(a)
		old := p.Code
		early := c.join(b, old)
		// Prime b's routing cache with the old code.
		if r := early.on(b).do("GET", "/api/v1/live/"+old+"/state", nil); r.code != 200 {
			t.Fatalf("state via b: %d", r.code)
		}
		// Change the code through b: routed to a, which runs the session.
		r := c.client(b).do("PUT", "/api/v1/presentations/"+p.ID+"/join/code", map[string]string{"code": "CLUSTER1"})
		if r.code != 200 {
			t.Fatalf("set code via b: %d %s", r.code, r.body)
		}
		if l := c.lease(); l.NodeID != "a" {
			t.Fatalf("session moved: %+v", l)
		}
		for _, n := range []*node{a, b} {
			pn := c.join(n, "cluster1")
			if r := pn.respond("mc", model.Answer{Choices: []string{"a"}}); r.code != 200 {
				t.Fatalf("respond via %s: %d %s", n.name, r.code, r.body)
			}
			cl := &client{e: n.env, hc: &http.Client{}, headers: map[string]string{}}
			if r := cl.do("POST", "/api/v1/join", map[string]string{"code": old}); r.code != 404 {
				t.Fatalf("old code via %s: %d %s", n.name, r.code, r.body)
			}
		}
		// The early participant keeps going through both nodes.
		for _, n := range []*node{a, b} {
			if r := early.on(n).respond("mc", model.Answer{Choices: []string{"b"}}); r.code != 200 {
				t.Fatalf("early participant via %s: %d %s", n.name, r.code, r.body)
			}
		}
		s := openSSE(t, b.env, early.on(b).client, "/api/v1/live/"+old+"/stream?t="+early.token)
		s.waitFor(t, func(f string) bool { return frameField(t, f, "code") == "CLUSTER1" })

		// QR-only: switch it on through the editor, join through b.
		d := quizDeck()
		d.Settings.JoinQROnly = true
		if r := c.client(b).do("PUT", "/api/v1/presentations/"+p.ID, map[string]any{"title": p.Title, "settings": d.Settings, "slides": p.Slides}); r.code != 200 {
			t.Fatalf("save: %d %s", r.code, r.body)
		}
		var info joinInfo
		c.client(b).do("GET", "/api/v1/presentations/"+p.ID+"/join", nil).json(t, &info)
		tok := strings.TrimPrefix(info.QRURL, a.cfg.Server.PublicURL+"/q#")
		if !qrTokenRe.MatchString(tok) {
			t.Fatalf("join info %+v", info)
		}
		var snap live.PresenterFrame
		c.client(b).do("GET", "/api/v1/presentations/"+p.ID+"/live", nil).json(t, &snap)
		if snap.Join == nil || !snap.Join.QROnly || snap.Join.URL != info.QRURL {
			t.Fatalf("frame join view %+v", snap.Join)
		}
		jar, _ := cookiejar.New(nil)
		ph := &client{e: b.env, hc: &http.Client{Jar: jar}, headers: map[string]string{}}
		if r := ph.do("POST", "/api/v1/join", map[string]string{"code": "CLUSTER1"}); r.code != 404 {
			t.Fatalf("typed code on a QR-only presentation: %d", r.code)
		}
		if r := ph.do("POST", "/api/v1/join/qr", map[string]string{"token": tok}); r.code != 200 {
			t.Fatalf("join/qr via b: %d %s", r.code, r.body)
		}
		if r := ph.do("POST", "/api/v1/join", map[string]string{"code": "CLUSTER1"}); r.code != 200 {
			t.Fatalf("join with pass via b: %d %s", r.code, r.body)
		}
	})
}
