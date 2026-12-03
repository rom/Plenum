package config

import (
	"strings"
	"testing"
	"time"
)

func TestCompliance_LogicDefaultsKeepOldBehaviour(t *testing.T) {
	c := Default()
	d := c.Compliance.Deletion
	if d.SoftDelete || d.FourEyes.UserDelete || d.FourEyes.ResultsErase {
		t.Fatal("defaults must keep immediate hard deletes without approval")
	}
	if c.Compliance.Audit.SigningKeyFile != "" || c.Compliance.Audit.AnchorInterval != 24*time.Hour {
		t.Fatal("audit defaults")
	}
	partial, err := parse(t, "compliance:\n  deletion:\n    soft_delete: true\n")
	if err != nil {
		t.Fatal(err)
	}
	if partial.Compliance.Deletion.TrashDays != 30 || partial.Compliance.DSAR.MaxBytes != 50<<20 {
		t.Fatal("a partial section must keep the other defaults")
	}
}

func TestCompliance_Negative(t *testing.T) {
	cases := map[string]string{
		"min_days":             "compliance:\n  retention:\n    min_days: -1\n",
		"must not exceed":      "compliance:\n  retention:\n    min_days: 10\n    max_days: 5\n",
		"privacy.retention":    "privacy:\n  retention_days: 400\ncompliance:\n  retention:\n    max_days: 365\n",
		"trash_days":           "compliance:\n  deletion:\n    soft_delete: true\n    trash_days: 0\n",
		"four_eyes.expiry":     "compliance:\n  deletion:\n    four_eyes:\n      expiry: 30m\n",
		"anchor_interval":      "compliance:\n  audit:\n    anchor_interval: 10s\n",
		"generate_signing_key": "compliance:\n  audit:\n    generate_signing_key: true\n",
		"dsar.max_bytes":       "compliance:\n  dsar:\n    max_bytes: 10\n",
		"per_user_per_hour":    "compliance:\n  dsar:\n    per_user_per_hour: 0\n",
	}
	for want, y := range cases {
		if _, err := parse(t, y); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
	if _, err := parse(t, "compliance:\n  bogus: 1\n"); err == nil {
		t.Error("unknown key accepted")
	}
}

func TestRetentionDays_Boundary(t *testing.T) {
	c := Default()
	c.Privacy.RetentionDays = 180
	c.Compliance.Retention = RetentionBounds{AllowOverride: true, MinDays: 30, MaxDays: 365, AllowKeepForever: true}
	cases := []struct{ in, want int }{
		{0, 180}, {29, 30}, {30, 30}, {31, 31}, {364, 364}, {365, 365}, {366, 365}, {-1, 0},
	}
	for _, tc := range cases {
		if got := c.RetentionDays(tc.in); got != tc.want {
			t.Errorf("RetentionDays(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}
	c.Compliance.Retention.AllowKeepForever = false
	if got := c.RetentionDays(-1); got != 365 {
		t.Errorf("forever not allowed: clamp to max, got %d", got)
	}
	c.Compliance.Retention.MaxDays = 0
	if got := c.RetentionDays(-1); got != 180 {
		t.Errorf("forever not allowed, no max: global, got %d", got)
	}
	c.Compliance.Retention.AllowOverride = false
	if got := c.RetentionDays(7); got != 180 {
		t.Errorf("overrides disabled: %d", got)
	}
}
