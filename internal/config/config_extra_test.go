package config

import "testing"

func TestValidate_PprofMustBeLoopback(t *testing.T) {
	for addr, ok := range map[string]bool{"127.0.0.1:6060": true, "[::1]:6060": true, "0.0.0.0:6060": false, "10.0.0.1:6060": false, "localhost:6060": false, "nonsense": false} {
		c := Default()
		c.Monitoring.PprofListen = addr
		if err := c.Validate(); (err == nil) != ok {
			t.Errorf("%s: valid=%v err=%v", addr, ok, err)
		}
	}
	c := Default()
	c.Limits.CodeMissesPerMinute = -1
	if c.Validate() == nil {
		t.Error("negative code_misses_per_minute must be rejected")
	}
}
