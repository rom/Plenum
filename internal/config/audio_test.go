package config

import "testing"

func TestAudio_LogicDefaults(t *testing.T) {
	c, err := parse(t, "")
	if err != nil {
		t.Fatal(err)
	}
	a := c.Media.Audio
	if !a.UploadsEnabled() || a.MaxBytes != 20<<20 || a.MaxSeconds != 1800 {
		t.Errorf("defaults %+v", a)
	}
	c, err = parse(t, "media:\n  audio:\n    max_bytes: 0\n")
	if err != nil {
		t.Fatal(err)
	}
	if c.Media.Audio.UploadsEnabled() || c.Media.Audio.MaxSeconds != 1800 {
		t.Errorf("off %+v", c.Media.Audio)
	}
}

func TestAudio_BoundaryAndMalformed(t *testing.T) {
	for name, y := range map[string]string{
		"too small":    "media:\n  audio:\n    max_bytes: 65535\n",
		"too large":    "media:\n  audio:\n    max_bytes: 536870913\n",
		"negative":     "media:\n  audio:\n    max_seconds: -1\n",
		"too long":     "media:\n  audio:\n    max_seconds: 14401\n",
		"unknown key":  "media:\n  audio:\n    autoplay: true\n",
		"wrong type":   "media:\n  audio:\n    max_bytes: lots\n",
		"negative max": "media:\n  audio:\n    max_bytes: -5\n",
	} {
		if _, err := parse(t, y); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	for _, ok := range []string{
		"media:\n  audio:\n    max_bytes: 65536\n    max_seconds: 0\n",
		"media:\n  audio:\n    max_bytes: 536870912\n    max_seconds: 14400\n",
	} {
		if _, err := parse(t, ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
}
