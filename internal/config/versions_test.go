package config

import (
	"strings"
	"testing"
	"time"
)

func TestValidate_BoundaryVersions(t *testing.T) {
	d := Default().Versions
	if !d.Enabled || d.AutoInterval != 10*time.Minute || d.MaxAuto != 50 || d.MaxNamed != 30 || d.MaxBytes != 64<<20 {
		t.Fatalf("defaults: %+v", d)
	}
	for name, change := range map[string]func(*Versions){
		"interval short": func(v *Versions) { v.AutoInterval = 30 * time.Second },
		"interval long":  func(v *Versions) { v.AutoInterval = 25 * time.Hour },
		"auto zero":      func(v *Versions) { v.MaxAuto = 0 },
		"auto many":      func(v *Versions) { v.MaxAuto = 501 },
		"named negative": func(v *Versions) { v.MaxNamed = -1 },
		"named many":     func(v *Versions) { v.MaxNamed = 501 },
		"bytes small":    func(v *Versions) { v.MaxBytes = 1 << 20 },
		"bytes large":    func(v *Versions) { v.MaxBytes = 2 << 30 },
	} {
		c := Default()
		change(&c.Versions)
		if err := c.finalize(); err == nil || !strings.Contains(err.Error(), "versions.") {
			t.Errorf("%s: %v", name, err)
		}
	}
	c, err := parse(t, "versions:\n  enabled: false\n  auto_interval: 1m\n  max_named: 0\n")
	if err != nil || c.Versions.Enabled || c.Versions.AutoInterval != time.Minute || c.Versions.MaxNamed != 0 || c.Versions.MaxAuto != 50 {
		t.Fatalf("parse: %+v %v", c.Versions, err)
	}
}
