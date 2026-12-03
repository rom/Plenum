package config

import "time"

// Scheduler configures scheduled and recurring sessions (see
// docs/ARCHITECTURE.md "Scheduled sessions"). Every node runs the
// scheduler; occurrences are created and opened exactly once through
// unique keys and conditional updates in the database, so no leader is
// needed.
type Scheduler struct {
	// Enabled runs the scheduler on this node. Disabling it on every node
	// stops timed starts (schedules can still be edited).
	Enabled bool `yaml:"enabled"`
	// Interval is how often the scheduler looks for work.
	Interval time.Duration `yaml:"interval"`
	// CatchUp is the default for occurrences whose start passed by more
	// than Grace while no node was running: "skip" marks them missed,
	// "late" opens the latest one of each schedule late (if its window has
	// not closed). A schedule can override it.
	CatchUp string `yaml:"catch_up"`
	// Grace is how late an occurrence may still open as normal.
	Grace time.Duration `yaml:"grace"`
	// CatchUpWindow is how far back occurrences missed during downtime are
	// still created (to be recorded as missed or opened late).
	CatchUpWindow time.Duration `yaml:"catch_up_window"`
	// Lookahead is how far ahead occurrences are created; reminders
	// further ahead than this are sent when the occurrence is created.
	Lookahead time.Duration `yaml:"lookahead"`
	// MailsPerMinute bounds reminder and invitation e-mails per node.
	MailsPerMinute int `yaml:"mails_per_minute"`
}

func defaultScheduler() Scheduler {
	return Scheduler{Enabled: true, Interval: 15 * time.Second, CatchUp: "skip", Grace: 5 * time.Minute,
		CatchUpWindow: 24 * time.Hour, Lookahead: 8 * 24 * time.Hour, MailsPerMinute: 120}
}

func (c *Config) finalizeScheduler(add func(string, ...any)) {
	s := &c.Scheduler
	if s.Interval < time.Second || s.Interval > 5*time.Minute {
		add("scheduler.interval: must be between 1s and 5m")
	}
	if s.CatchUp != "skip" && s.CatchUp != "late" {
		add("scheduler.catch_up: must be skip or late")
	}
	if s.Grace < 0 || s.Grace > time.Hour {
		add("scheduler.grace: must be between 0 and 1h")
	}
	if s.CatchUpWindow < time.Minute || s.CatchUpWindow > 30*24*time.Hour {
		add("scheduler.catch_up_window: must be between 1m and 720h")
	}
	if s.Lookahead < time.Hour || s.Lookahead > 90*24*time.Hour {
		add("scheduler.lookahead: must be between 1h and 2160h")
	}
	if s.MailsPerMinute < 1 || s.MailsPerMinute > 10000 {
		add("scheduler.mails_per_minute: must be between 1 and 10000")
	}
}
