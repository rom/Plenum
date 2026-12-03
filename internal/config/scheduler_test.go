package config

import (
	"strings"
	"testing"
	"time"
)

func TestValidate_BoundaryScheduler(t *testing.T) {
	d := Default().Scheduler
	if !d.Enabled || d.CatchUp != "skip" || d.Interval != 15*time.Second {
		t.Fatalf("defaults: %+v", d)
	}
	for name, change := range map[string]func(*Scheduler){
		"interval short":  func(s *Scheduler) { s.Interval = 500 * time.Millisecond },
		"interval long":   func(s *Scheduler) { s.Interval = 6 * time.Minute },
		"catch up":        func(s *Scheduler) { s.CatchUp = "always" },
		"grace negative":  func(s *Scheduler) { s.Grace = -time.Second },
		"grace long":      func(s *Scheduler) { s.Grace = 2 * time.Hour },
		"window short":    func(s *Scheduler) { s.CatchUpWindow = time.Second },
		"window long":     func(s *Scheduler) { s.CatchUpWindow = 31 * 24 * time.Hour },
		"lookahead short": func(s *Scheduler) { s.Lookahead = time.Minute },
		"lookahead long":  func(s *Scheduler) { s.Lookahead = 91 * 24 * time.Hour },
		"mails zero":      func(s *Scheduler) { s.MailsPerMinute = 0 },
		"mails many":      func(s *Scheduler) { s.MailsPerMinute = 10001 },
	} {
		c := Default()
		change(&c.Scheduler)
		if err := c.finalize(); err == nil || !strings.Contains(err.Error(), "scheduler.") {
			t.Errorf("%s: %v", name, err)
		}
	}
	c, err := parse(t, "scheduler:\n  catch_up: late\n  interval: 30s\n")
	if err != nil || c.Scheduler.CatchUp != "late" || c.Scheduler.Interval != 30*time.Second || !c.Scheduler.Enabled {
		t.Fatalf("parse: %+v %v", c.Scheduler, err)
	}
}
