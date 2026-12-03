package config

import (
	"testing"
	"time"
)

func TestValidate_BoundaryRehearsal(t *testing.T) {
	d := Default().Rehearsal
	if !d.Enabled || d.MaxSyntheticPerRun != 500 || d.MaxSyntheticPerServer != 2000 || d.StartsPerHour != 30 {
		t.Fatalf("defaults %+v", d)
	}
	for name, change := range map[string]func(*Rehearsal){
		"per run 0":      func(r *Rehearsal) { r.MaxSyntheticPerRun = 0 },
		"per run big":    func(r *Rehearsal) { r.MaxSyntheticPerRun = 10001 },
		"server < run":   func(r *Rehearsal) { r.MaxSyntheticPerServer = 100 },
		"runs":           func(r *Rehearsal) { r.MaxRuns = 0 },
		"joiners":        func(r *Rehearsal) { r.RealJoiners = -1 },
		"starts":         func(r *Rehearsal) { r.StartsPerHour = -1 },
		"duration short": func(r *Rehearsal) { r.MaxDuration = time.Minute },
		"duration long":  func(r *Rehearsal) { r.MaxDuration = 25 * time.Hour },
	} {
		c := Default()
		change(&c.Rehearsal)
		if err := c.finalize(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	c, err := parse(t, "rehearsal:\n  enabled: false\n  max_synthetic_per_run: 50\n  max_synthetic_per_server: 50\n  real_joiners: 0\n  starts_per_hour: 0\n  max_duration: 1h\n")
	if err != nil || c.Rehearsal.Enabled || c.Rehearsal.MaxSyntheticPerRun != 50 || c.Rehearsal.MaxDuration != time.Hour {
		t.Fatalf("parse: %+v %v", c.Rehearsal, err)
	}
}
