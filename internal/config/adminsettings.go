package config

import (
	"strings"
	"time"
)

// AdminSettings controls editing the configuration in the admin
// interface (Admin → Settings). It is read from the configuration file
// only; the admin interface shows it read-only.
type AdminSettings struct {
	// Enabled allows administrators to change settings in the admin
	// interface. When false the admin settings are ignored and the
	// configuration file alone applies.
	Enabled bool `yaml:"enabled"`
	// Locked lists keys ("auth.local_enabled") or whole sections
	// ("auth.oidc", "cluster") that keep their file value and cannot be
	// changed in the admin interface.
	Locked []string `yaml:"locked"`
	// PollInterval is how often each node checks whether the stored admin
	// settings changed (another node saved, or `plenum settings reset`).
	PollInterval time.Duration `yaml:"poll_interval"`
}

// Bounds of admin_settings.poll_interval.
const (
	MinSettingsPoll = 500 * time.Millisecond
	MaxSettingsPoll = 5 * time.Minute
)

// IsLocked reports whether key is locked by admin_settings.locked.
func (a AdminSettings) IsLocked(key string) bool {
	for _, l := range a.Locked {
		if key == l || strings.HasPrefix(key, l+".") {
			return true
		}
	}
	return false
}

func (c *Config) finalizeAdminSettings(add func(string, ...any)) {
	if d := c.AdminSettings.PollInterval; d < MinSettingsPoll || d > MaxSettingsPoll {
		add("admin_settings.poll_interval: must be between %v and %v", MinSettingsPoll, MaxSettingsPoll)
	}
	for _, l := range c.AdminSettings.Locked {
		if !KnownPrefix(l) {
			add("admin_settings.locked: %q is not a configuration key or section", l)
		}
	}
}
