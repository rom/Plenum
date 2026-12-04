package config

import (
	"strings"
	"testing"
)

// branding.app_theme: the organisation default appearance of the app.
func TestValidate_AppTheme(t *testing.T) {
	c := Default()
	if c.Branding.AppTheme != "system" {
		t.Fatalf("default: %q", c.Branding.AppTheme)
	}
	for _, v := range []string{"system", "light", "dark", "contrast", "autumn", "nordic"} {
		c.Branding.AppTheme = v
		if err := c.finalize(); err != nil {
			t.Fatalf("%s: %v", v, err)
		}
	}
	for _, v := range []string{"", "System", "neon", "light dark"} {
		c.Branding.AppTheme = v
		if err := c.finalize(); err == nil || !strings.Contains(err.Error(), "branding.app_theme") {
			t.Fatalf("%q: want an error, got %v", v, err)
		}
	}
	got, err := parse(t, "branding:\n  app_theme: winter\n")
	if err != nil || got.Branding.AppTheme != "winter" {
		t.Fatalf("parse: %v %q", err, got.Branding.AppTheme)
	}
	all := AppThemes()
	if all[0] != "system" || !ValidAppTheme("contrast") || ValidAppTheme("") || len(all) < 10 {
		t.Fatalf("AppThemes: %v", all)
	}
	// The admin interface offers exactly these choices.
	f := Lookup("branding.app_theme")
	if f == nil || strings.Join(f.Enum, ",") != strings.Join(all, ",") {
		t.Fatalf("schema: %+v", f)
	}
}
