package config

import (
	"strings"
	"testing"
)

func TestVideo_LogicDefaultsOff(t *testing.T) {
	c, err := parse(t, "")
	if err != nil {
		t.Fatal(err)
	}
	v := c.Media.Video
	if !v.UploadsEnabled() || v.MaxBytes != 50<<20 || v.CacheBytes != 256<<20 {
		t.Errorf("defaults %+v", v)
	}
	if len(v.EmbedOrigins()) != 0 || v.Embeds.YouTube || v.Embeds.Vimeo {
		t.Errorf("embeds must be off by default: %+v", v.Embeds)
	}
}

func TestVideo_LogicEmbeds(t *testing.T) {
	c, err := parse(t, "media:\n  video:\n    max_bytes: 0\n    embeds:\n      youtube: true\n      vimeo: true\n      peertube: [\" Video.Example.org \", video.example.org, tube.example.net]\n")
	if err != nil {
		t.Fatal(err)
	}
	v := c.Media.Video
	if v.UploadsEnabled() {
		t.Error("max_bytes 0 must disable uploads")
	}
	got := strings.Join(v.EmbedOrigins(), " ")
	if got != "https://www.youtube-nocookie.com https://player.vimeo.com https://video.example.org https://tube.example.net" {
		t.Errorf("origins %q", got)
	}
	if !v.AllowsPeerTube("tube.example.net") || v.AllowsPeerTube("evil.example.com") {
		t.Error("AllowsPeerTube")
	}
	if c.Media.Video.CacheBytes != 256<<20 {
		t.Error("partial video section lost the cache default")
	}
}

func TestVideo_BoundaryAndMalformed(t *testing.T) {
	bad := map[string]string{
		"too small":   "media:\n  video:\n    max_bytes: 1048575\n",
		"too large":   "media:\n  video:\n    max_bytes: 1073741825\n",
		"cache":       "media:\n  video:\n    cache_bytes: -1\n",
		"scheme":      "media:\n  video:\n    embeds:\n      peertube: [\"https://tube.example.org\"]\n",
		"port":        "media:\n  video:\n    embeds:\n      peertube: [\"tube.example.org:443\"]\n",
		"csp inject":  "media:\n  video:\n    embeds:\n      peertube: [\"tube.example.org; script-src *\"]\n",
		"ip":          "media:\n  video:\n    embeds:\n      peertube: [\"10.0.0.1\"]\n",
		"wildcard":    "media:\n  video:\n    embeds:\n      peertube: [\"*.example.org\"]\n",
		"unknown key": "media:\n  video:\n    autoplay: true\n",
	}
	for name, y := range bad {
		if _, err := parse(t, y); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	many := "media:\n  video:\n    embeds:\n      peertube:\n"
	for i := 0; i <= MaxPeerTubeHosts; i++ {
		many += "        - t" + strings.Repeat("x", i%5) + string(rune('a'+i%26)) + ".example.org\n"
	}
	if _, err := parse(t, many); err == nil {
		t.Error("too many PeerTube hosts accepted")
	}
	for _, ok := range []string{"media:\n  video:\n    max_bytes: 1048576\n", "media:\n  video:\n    max_bytes: 1073741824\n    cache_bytes: 0\n"} {
		if _, err := parse(t, ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
}
