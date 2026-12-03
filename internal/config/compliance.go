package config

import "time"

// Compliance configures retention overrides, deletion workflows, the audit
// signing key and data subject access exports. The defaults keep the
// behaviour of earlier versions: immediate hard deletes, no approvals.
type Compliance struct {
	Retention RetentionBounds `yaml:"retention"`
	Deletion  Deletion        `yaml:"deletion"`
	Audit     AuditIntegrity  `yaml:"audit"`
	DSAR      DSAR            `yaml:"dsar"`
}

// RetentionBounds limits the per-presentation retention override.
type RetentionBounds struct {
	// AllowOverride lets owners set a per-presentation retention.
	AllowOverride bool `yaml:"allow_override"`
	// MinDays and MaxDays bound an override (0 = no bound).
	MinDays int `yaml:"min_days"`
	MaxDays int `yaml:"max_days"`
	// AllowKeepForever permits "keep until the presentation is deleted".
	AllowKeepForever bool `yaml:"allow_keep_forever"`
}

// Deletion configures soft delete and four-eyes approval.
type Deletion struct {
	// SoftDelete moves deleted presentations and users to the trash for
	// TrashDays before the maintenance job removes them for good.
	SoftDelete bool `yaml:"soft_delete"`
	TrashDays  int  `yaml:"trash_days"`
	// FourEyes requires a second administrator to approve.
	FourEyes FourEyes `yaml:"four_eyes"`
}

// FourEyes selects which actions need a second administrator.
type FourEyes struct {
	UserDelete   bool          `yaml:"user_delete"`
	ResultsErase bool          `yaml:"results_erase"`
	Expiry       time.Duration `yaml:"expiry"`
}

// AuditIntegrity configures the signed audit export and anchoring.
type AuditIntegrity struct {
	// SigningKeyFile holds an Ed25519 private key (PEM PKCS#8 or base64
	// seed). Without it exports are hash-chained but unsigned.
	SigningKeyFile string `yaml:"signing_key_file"`
	// GenerateSigningKey creates SigningKeyFile (and a .pub next to it) on
	// first start when it does not exist.
	GenerateSigningKey bool `yaml:"generate_signing_key"`
	// AnchorInterval logs the chain head at INFO this often (0 disables).
	AnchorInterval time.Duration `yaml:"anchor_interval"`
}

// DSAR bounds data subject access exports.
type DSAR struct {
	MaxBytes       int64 `yaml:"max_bytes"`
	PerUserPerHour int   `yaml:"per_user_per_hour"`
}

func defaultCompliance() Compliance {
	return Compliance{
		Retention: RetentionBounds{AllowOverride: true, AllowKeepForever: true},
		Deletion:  Deletion{TrashDays: 30, FourEyes: FourEyes{Expiry: 72 * time.Hour}},
		Audit:     AuditIntegrity{AnchorInterval: 24 * time.Hour},
		DSAR:      DSAR{MaxBytes: 50 << 20, PerUserPerHour: 5},
	}
}

func (c *Config) finalizeCompliance(add func(string, ...any)) {
	cc := c.Compliance
	r := cc.Retention
	if r.MinDays < 0 || r.MaxDays < 0 {
		add("compliance.retention: min_days and max_days cannot be negative")
	}
	if r.MaxDays > 0 && r.MinDays > r.MaxDays {
		add("compliance.retention: min_days must not exceed max_days")
	}
	if g := c.Privacy.RetentionDays; g > 0 && ((r.MinDays > 0 && g < r.MinDays) || (r.MaxDays > 0 && g > r.MaxDays)) {
		add("privacy.retention_days: must lie within compliance.retention min_days..max_days")
	}
	if cc.Deletion.SoftDelete && (cc.Deletion.TrashDays < 1 || cc.Deletion.TrashDays > 3650) {
		add("compliance.deletion.trash_days: must be between 1 and 3650")
	}
	if d := cc.Deletion.FourEyes.Expiry; d < time.Hour || d > 30*24*time.Hour {
		add("compliance.deletion.four_eyes.expiry: must be between 1h and 720h")
	}
	if cc.Audit.AnchorInterval < 0 || (cc.Audit.AnchorInterval > 0 && cc.Audit.AnchorInterval < time.Minute) {
		add("compliance.audit.anchor_interval: must be 0 (off) or at least 1m")
	}
	if cc.Audit.GenerateSigningKey && cc.Audit.SigningKeyFile == "" {
		add("compliance.audit.generate_signing_key: needs signing_key_file")
	}
	if cc.DSAR.MaxBytes < 1<<20 || cc.DSAR.MaxBytes > 1<<30 {
		add("compliance.dsar.max_bytes: must be between 1MiB and 1GiB")
	}
	if cc.DSAR.PerUserPerHour < 1 || cc.DSAR.PerUserPerHour > 1000 {
		add("compliance.dsar.per_user_per_hour: must be between 1 and 1000")
	}
}

// RetentionDays returns the effective retention in days for a
// presentation override (0 = inherit, -1 = keep until deleted, else days);
// the result 0 means results are never purged. Overrides are clamped into
// the configured bounds, and ignored when overrides are disabled.
func (c *Config) RetentionDays(override int) int {
	g := c.Privacy.RetentionDays
	r := c.Compliance.Retention
	if override == 0 || !r.AllowOverride {
		return g
	}
	if override < 0 {
		if r.AllowKeepForever {
			return 0
		}
		if r.MaxDays > 0 {
			return r.MaxDays
		}
		return g
	}
	if r.MinDays > 0 && override < r.MinDays {
		return r.MinDays
	}
	if r.MaxDays > 0 && override > r.MaxDays {
		return r.MaxDays
	}
	return override
}
