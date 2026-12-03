package config

import "time"

// LTI configures Plenum as an LTI 1.3 tool for learning management systems
// (Moodle, Canvas, Blackboard, Brightspace, …). Platforms themselves are
// registered by an administrator in the admin view or the API; these keys
// only switch the integration on and tune it. See docs/INTEGRATIONS.md.
type LTI struct {
	// Enabled serves the LTI endpoints (/lti/...) and the admin API.
	Enabled bool `yaml:"enabled"`
	// KeyOverlap is how long a rotated-out tool key stays in the JWKS so
	// platforms can still verify messages signed just before the rotation.
	KeyOverlap time.Duration `yaml:"key_overlap"`
	// AllowInsecureURLs accepts http:// platform URLs. For local testing
	// only; never in production.
	AllowInsecureURLs bool `yaml:"allow_insecure_urls"`
	// GradeMaxAttempts is how often a score is sent before it is marked
	// failed (with exponential backoff between attempts).
	GradeMaxAttempts int `yaml:"grade_max_attempts"`
	// LaunchesPerMinutePerIP bounds login initiations and launches per
	// client address.
	LaunchesPerMinutePerIP float64 `yaml:"launches_per_minute_per_ip"`
}

func defaultLTI() LTI {
	return LTI{KeyOverlap: 7 * 24 * time.Hour, GradeMaxAttempts: 8, LaunchesPerMinutePerIP: 120}
}

func (c *Config) finalizeLTI(add func(string, ...any)) {
	l := &c.LTI
	if l.KeyOverlap < time.Hour || l.KeyOverlap > 90*24*time.Hour {
		add("lti.key_overlap: must be between 1h and 2160h")
	}
	if l.GradeMaxAttempts < 1 || l.GradeMaxAttempts > 30 {
		add("lti.grade_max_attempts: must be between 1 and 30")
	}
	if l.LaunchesPerMinutePerIP < 1 || l.LaunchesPerMinutePerIP > 100000 {
		add("lti.launches_per_minute_per_ip: must be between 1 and 100000")
	}
}
