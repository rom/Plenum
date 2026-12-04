package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestIntegrations_LogicDefaults(t *testing.T) {
	c, err := Parse(strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	in := c.Integrations
	if !in.Embed.Enabled || !in.PowerPoint.Enabled || !in.Teams.Enabled || !in.Zoom.Enabled || !in.GoogleSlides.Enabled || !in.PresentFrom.Enabled {
		t.Fatalf("defaults: %+v", in)
	}
	if in.EmbedTTL != 30*24*time.Hour || in.PresentFrom.MaxBytes != 50<<20 || in.PresentFrom.Timeout != 30*time.Second {
		t.Fatalf("limits: %+v", in)
	}
	// Normal routes are never frameable by default; the vendor hosts only
	// apply to the embed routes.
	if len(c.Server.FrameAncestors) != 1 || c.Server.FrameAncestors[0] != "'none'" {
		t.Fatalf("server.frame_ancestors: %v", c.Server.FrameAncestors)
	}
	for _, h := range []string{"https://teams.microsoft.com", "https://*.officeapps.live.com", "https://docs.google.com", "https://*.zoom.us"} {
		found := false
		for _, a := range in.FrameAncestors {
			found = found || a == h
		}
		if !found {
			t.Errorf("default frame ancestors lack %s", h)
		}
	}
	// Defaults are copies: changing one config does not change another.
	c.Integrations.FrameAncestors[0] = "x"
	if Default().Integrations.FrameAncestors[0] == "x" || DefaultFrameAncestors[0] == "x" {
		t.Fatal("defaults shared")
	}
}

func TestIntegrations_LogicCustom(t *testing.T) {
	c, err := Parse(strings.NewReader(`integrations:
  frame_ancestors: ["'self'", "https://intranet.example.org", "https://*.example.org:8443"]
  embed_ttl: 1h
  teams:
    app_id: 11111111-2222-4333-8444-555555555555
    entra_app_id: 0F0E0D0C-0B0A-4908-8706-050403020100
  powerpoint:
    addin_id: aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee
  present_from:
    allowed_hosts: [" Files.Example.ORG ", "*.example.net"]
    max_bytes: 1048576
    timeout: 1s
  zoom:
    enabled: false
`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Integrations.Zoom.Enabled || c.Integrations.PresentFrom.AllowedHosts[0] != "files.example.org" || c.Integrations.EmbedTTL != time.Hour {
		t.Fatalf("%+v", c.Integrations)
	}
}

func TestIntegrations_NegativeValidation(t *testing.T) {
	bad := map[string]string{
		"ancestor http":     "integrations:\n  frame_ancestors: [\"http://x.example\"]\n",
		"ancestor star":     "integrations:\n  frame_ancestors: [\"*\"]\n",
		"ancestor inject":   "integrations:\n  frame_ancestors: [\"https://x.example; script-src *\"]\n",
		"ancestor none":     "integrations:\n  frame_ancestors: [\"'none'\"]\n",
		"ancestor path":     "integrations:\n  frame_ancestors: [\"https://x.example/path\"]\n",
		"ancestor empty":    "integrations:\n  frame_ancestors: [\"\"]\n",
		"ttl short":         "integrations:\n  embed_ttl: 59m\n",
		"ttl long":          "integrations:\n  embed_ttl: 8785h\n",
		"teams id":          "integrations:\n  teams:\n    app_id: nope\n",
		"entra id":          "integrations:\n  teams:\n    entra_app_id: nope\n",
		"addin id":          "integrations:\n  powerpoint:\n    addin_id: 1234\n",
		"host url":          "integrations:\n  present_from:\n    allowed_hosts: [\"https://docs.google.com\"]\n",
		"host ip":           "integrations:\n  present_from:\n    allowed_hosts: [\"10.0.0.1\"]\n",
		"host wildcard all": "integrations:\n  present_from:\n    allowed_hosts: [\"*\"]\n",
		"host tld":          "integrations:\n  present_from:\n    allowed_hosts: [\"*.com.\"]\n",
		"bytes small":       "integrations:\n  present_from:\n    max_bytes: 1000\n",
		"bytes big":         "integrations:\n  present_from:\n    max_bytes: 999999999999\n",
		"timeout":           "integrations:\n  present_from:\n    timeout: 10m\n",
		"unknown":           "integrations:\n  slack: {}\n",
	}
	for name, y := range bad {
		if _, err := Parse(strings.NewReader(y)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestGoogleImport_Logic(t *testing.T) {
	c, err := Parse(strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	if g := c.Integrations.Google; g.Enabled() || g.Scope != GoogleScopeReadonly {
		t.Fatalf("defaults: %+v", g)
	}
	file := t.TempDir() + "/google"
	if err := os.WriteFile(file, []byte("s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err = Parse(strings.NewReader("integrations:\n  google:\n    client_id: \" 123-abc.apps.googleusercontent.com \"\n    client_secret_file: " + file + "\n    scope: drive.file\n"))
	if err != nil {
		t.Fatal(err)
	}
	g := c.Integrations.Google
	if !g.Enabled() || g.ClientID != "123-abc.apps.googleusercontent.com" || g.ClientSecret != "s3cret" ||
		g.ScopeURL() != "https://www.googleapis.com/auth/drive.file" {
		t.Fatalf("%+v", g)
	}
	if r := c.Redacted(); r.Integrations.Google.ClientSecret != "REDACTED" || c.Integrations.Google.ClientSecret != "s3cret" {
		t.Fatal("client secret not redacted")
	}
}

func TestGoogleImport_NegativeValidation(t *testing.T) {
	bad := map[string]string{
		"scope":       "integrations:\n  google:\n    scope: drive\n",
		"no secret":   "integrations:\n  google:\n    client_id: abc.apps.googleusercontent.com\n",
		"bad id":      "integrations:\n  google:\n    client_id: \"a b\"\n    client_secret: x\n",
		"id with url": "integrations:\n  google:\n    client_id: https://evil.example/\n    client_secret: x\n",
		"secret file": "integrations:\n  google:\n    client_id: a\n    client_secret_file: /nonexistent/plenum-google\n",
	}
	for name, y := range bad {
		if _, err := Parse(strings.NewReader(y)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestValidGUID_Boundary(t *testing.T) {
	for s, want := range map[string]bool{
		"11111111-2222-4333-8444-555555555555":   true,
		"AAAAAAAA-BBBB-4CCC-8DDD-EEEEEEEEEEEE":   true,
		"11111111-2222-4333-8444-55555555555":    false,
		"11111111-2222-4333-8444-5555555555555":  false,
		"{11111111-2222-4333-8444-555555555555}": false,
		"":                                       false,
	} {
		if ValidGUID(s) != want {
			t.Errorf("%q: want %v", s, want)
		}
	}
}
