package config

import "time"

// Versions configures the version history of presentations (see
// docs/USAGE.md "Version history").
type Versions struct {
	// Enabled takes automatic versions and allows named ones. Turning it
	// off keeps the stored versions (they can still be listed, compared
	// and restored) but adds no new ones.
	Enabled bool `yaml:"enabled"`
	// AutoInterval is the least time between two automatic versions taken
	// while people edit.
	AutoInterval time.Duration `yaml:"auto_interval"`
	// MaxAuto automatic versions are kept per presentation; the oldest are
	// pruned first.
	MaxAuto int `yaml:"max_auto"`
	// MaxNamed named versions may exist per presentation; saving more is
	// refused until some are deleted.
	MaxNamed int `yaml:"max_named"`
	// MaxBytes bounds the stored documents of all versions of one
	// presentation together.
	MaxBytes int64 `yaml:"max_bytes"`
}

func defaultVersions() Versions {
	return Versions{Enabled: true, AutoInterval: 10 * time.Minute, MaxAuto: 50, MaxNamed: 30, MaxBytes: 64 << 20}
}

func (c *Config) finalizeVersions(add func(string, ...any)) {
	v := &c.Versions
	if v.AutoInterval < time.Minute || v.AutoInterval > 24*time.Hour {
		add("versions.auto_interval: must be between 1m and 24h")
	}
	if v.MaxAuto < 1 || v.MaxAuto > 500 {
		add("versions.max_auto: must be between 1 and 500")
	}
	if v.MaxNamed < 0 || v.MaxNamed > 500 {
		add("versions.max_named: must be between 0 and 500")
	}
	if v.MaxBytes < 4<<20 || v.MaxBytes > 1<<30 {
		add("versions.max_bytes: must be between 4 MiB and 1 GiB")
	}
}
