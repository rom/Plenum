package config

import (
	"strings"
	"testing"
	"time"
)

func TestLTI_DefaultsAndBounds(t *testing.T) {
	c := Default()
	if c.LTI.Enabled || c.LTI.KeyOverlap != 7*24*time.Hour || c.LTI.GradeMaxAttempts != 8 {
		t.Fatalf("defaults: %+v", c.LTI)
	}
	c.LTI = LTI{KeyOverlap: time.Minute, GradeMaxAttempts: 0, LaunchesPerMinutePerIP: 0}
	var msgs []string
	c.finalizeLTI(func(f string, a ...any) { msgs = append(msgs, f) })
	if len(msgs) != 3 || !strings.Contains(strings.Join(msgs, "|"), "lti.key_overlap") {
		t.Fatalf("errors: %v", msgs)
	}
}
