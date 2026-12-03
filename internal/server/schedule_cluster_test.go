package server

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/schedule"
	"github.com/rom/plenum/internal/store"
)

// TestCluster_ScheduleExactlyOnce: two nodes run their schedulers at the
// same moments; every occurrence exists once, opens once on the node that
// holds the session's lease, and closes once.
func TestCluster_ScheduleExactlyOnce(t *testing.T) {
	eachCluster(t, func(t *testing.T, driver, dsn string) {
		c := newCluster(t, driver, dsn, 2)
		clk := newTestClock()
		for _, n := range c.nodes {
			n.srv.now = clk.now
		}
		a := c.nodes[0]
		p := c.client(a).createPres(surveyDeck())
		r := c.client(a).do("PUT", "/api/v1/presentations/"+p.ID+"/schedule", schedule.Spec{Timezone: "Europe/Stockholm", DurationMinutes: 30,
			Start:      schedule.Start{Kind: schedule.KindAbsolute, At: clk.now().Add(time.Hour).In(mustLoc("Europe/Stockholm")).Format(schedule.LocalLayout)},
			Recurrence: &schedule.Recurrence{Freq: schedule.Daily, Count: 3}})
		if r.code != 200 {
			t.Fatalf("put: %d %s", r.code, r.body)
		}
		tickAll := func() {
			var wg sync.WaitGroup
			for round := 0; round < 3; round++ {
				for _, n := range c.nodes {
					wg.Add(1)
					go func() { defer wg.Done(); n.srv.schedulerTick(context.Background()) }()
				}
			}
			wg.Wait()
		}
		tickAll()
		x, err := a.st.ScheduleOf(context.Background(), p.ID)
		if err != nil {
			t.Fatal(err)
		}
		occ, _ := a.st.OccurrencesOf(context.Background(), x.ID, 0, 1<<62, 100)
		if len(occ) != 3 {
			t.Fatalf("%d occurrences", len(occ))
		}
		clk.add(time.Hour + time.Second)
		tickAll()
		occ, _ = a.st.OccurrencesOf(context.Background(), x.ID, 0, 1<<62, 100)
		runs, _ := a.st.ListRunSessions(context.Background(), p.ID)
		if occ[0].Status != store.OccOpen || len(runs) != 1 || runs[0].ID != occ[0].ID {
			t.Fatalf("open: %+v runs %+v", occ[0], runs)
		}
		// The node that opened it holds the lease and runs the session.
		l, err := a.st.GetLease(context.Background(), p.ID)
		if err != nil || !l.Live(time.Now()) {
			t.Fatalf("lease: %+v %v", l, err)
		}
		var owner *node
		for _, n := range c.nodes {
			if n.name == l.NodeID {
				owner = n
			}
		}
		if owner == nil || owner.lm.Loaded(p.ID) == nil || !owner.lm.Loaded(p.ID).State().Active {
			t.Fatalf("owner %s does not run it", l.NodeID)
		}
		// Participants on either node can answer.
		for _, n := range c.nodes {
			if r := c.join(n, p.Code).respond("mc", model.Answer{Choices: []string{"a"}}); r.code != 200 {
				t.Fatalf("answer via %s: %d %s", n.name, r.code, r.body)
			}
		}
		clk.add(30 * time.Minute)
		tickAll()
		occ, _ = a.st.OccurrencesOf(context.Background(), x.ID, 0, 1<<62, 100)
		if occ[0].Status != store.OccClosed || owner.lm.Loaded(p.ID).State().Active {
			t.Fatalf("not closed: %+v", occ[0])
		}
		closes := 0
		events, _ := a.st.ListAudit(context.Background(), store.AuditFilter{Action: "schedule.close", Limit: 100})
		for _, ev := range events {
			if ev.TargetID == p.ID {
				closes++
			}
		}
		if closes != 1 {
			t.Fatalf("%d close audits", closes)
		}
	})
}
