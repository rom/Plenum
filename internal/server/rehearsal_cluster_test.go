package server

import (
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/live"
)

// In cluster mode a run lives on the node that owns the presentation's
// lease; console requests (run ids start with the presentation id) and
// phones (run codes start with the real code) reach it from any node.
func TestCluster_RehearsalRouting(t *testing.T) {
	c := newCluster(t, "sqlite", "file:"+filepath.Join(t.TempDir(), "rh.db"), 2)
	a, b := c.nodes[0], c.nodes[1]
	p := c.start(a)
	r := c.client(b).do("POST", "/api/v1/presentations/"+p.ID+"/rehearsals", map[string]any{"participants": 4, "seed": 2})
	mustCode(t, r, 201, "start via b")
	var run runInfo
	r.json(t, &run)
	if a.srv.startedSandbox() == nil || a.srv.startedSandbox().Get(run.ID) == nil || b.srv.startedSandbox() != nil {
		t.Fatal("the run must live on the owner node a")
	}
	if !strings.HasPrefix(run.ID, p.ID+"-") {
		t.Fatalf("run id %s", run.ID)
	}
	var f live.PresenterFrame
	r = c.client(b).do("GET", "/api/v1/rehearsals/"+run.ID+"/live", nil)
	mustCode(t, r, 200, "console via b")
	r.json(t, &f)
	if f.Rehearsal == nil || f.ID != run.ID {
		t.Fatalf("frame %+v", f.Rehearsal)
	}
	ph := c.join(b, run.Code)
	var pf live.ParticipantFrame
	ph.do("GET", "/api/v1/live/"+run.Code+"/state", nil).json(t, &pf)
	if pf.Rehearsal != live.ModeRehearsal {
		t.Fatal("phone via b did not reach the rehearsal")
	}
	// Streams of a run are proxied to the owner (runs have no relays).
	if f, code := firstFrame(t, ph.client, "/api/v1/live/"+run.Code+"/stream?t="+url.QueryEscape(ph.token)); code != 200 || !strings.Contains(f, `"rehearsal":"rehearsal"`) {
		t.Fatalf("phone stream via b: %d %s", code, f)
	}
	if f, code := firstFrame(t, c.client(b), "/api/v1/rehearsals/"+run.ID+"/live/stream"); code != 200 || !strings.Contains(f, `"rehearsal":{`) {
		t.Fatalf("console stream via b: %d %s", code, f)
	}
	// The real session on a is unaffected.
	var real live.PresenterFrame
	c.client(b).do("GET", "/api/v1/presentations/"+p.ID+"/live", nil).json(t, &real)
	if real.Participants != 0 || real.Rehearsal != nil {
		t.Fatalf("real session: %d participants", real.Participants)
	}
	mustCode(t, c.client(b).do("DELETE", "/api/v1/rehearsals/"+run.ID, nil), 200, "end via b")
	// Unknown codes of the right shape still miss.
	if r := c.client(b).do("POST", "/api/v1/join", map[string]string{"code": p.Code + "000000"}); r.code != 404 {
		t.Fatalf("unknown rehearsal code: %d", r.code)
	}
}
