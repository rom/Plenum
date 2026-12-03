package config

import (
	"regexp"
	"strings"
)

// Video configures videos on slides. Uploaded MP4 and WebM files are
// served by Plenum itself; embeds from video platforms are off until an
// operator enables them, and only enabled providers are added to the
// Content-Security-Policy frame-src.
type Video struct {
	// MaxBytes bounds one uploaded video; 0 disables video uploads.
	MaxBytes int64 `yaml:"max_bytes"`
	// CacheBytes bounds the memory used to keep videos ready for range
	// requests (shared by every viewer of the same video).
	CacheBytes int64       `yaml:"cache_bytes"`
	Embeds     VideoEmbeds `yaml:"embeds"`
}

// VideoEmbeds lists the video platforms that may be embedded.
type VideoEmbeds struct {
	// YouTube embeds use the youtube-nocookie.com player.
	YouTube bool `yaml:"youtube"`
	Vimeo   bool `yaml:"vimeo"`
	// PeerTube lists the instance host names that may be embedded.
	PeerTube []string `yaml:"peertube"`
}

// Limits of the video settings.
const (
	MinVideoBytes      = 1 << 20
	MaxVideoBytes      = 1 << 30
	MaxVideoCacheBytes = 8 << 30
	MaxPeerTubeHosts   = 50
)

func defaultVideo() Video {
	return Video{MaxBytes: 50 << 20, CacheBytes: 256 << 20}
}

var embedHost = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

// UploadsEnabled reports whether video files can be uploaded.
func (v *Video) UploadsEnabled() bool { return v.MaxBytes > 0 }

// EmbedOrigins returns the origins of the enabled embed providers.
func (v *Video) EmbedOrigins() []string {
	var out []string
	if v.Embeds.YouTube {
		out = append(out, "https://www.youtube-nocookie.com")
	}
	if v.Embeds.Vimeo {
		out = append(out, "https://player.vimeo.com")
	}
	for _, h := range v.Embeds.PeerTube {
		out = append(out, "https://"+h)
	}
	return out
}

// AllowsPeerTube reports whether the PeerTube instance host is enabled.
func (v *Video) AllowsPeerTube(host string) bool {
	for _, h := range v.Embeds.PeerTube {
		if h == host {
			return true
		}
	}
	return false
}

func (c *Config) finalizeVideo(add func(string, ...any)) {
	v := &c.Media.Video
	if v.MaxBytes != 0 && (v.MaxBytes < MinVideoBytes || v.MaxBytes > MaxVideoBytes) {
		add("media.video.max_bytes: must be 0 (uploads off) or between 1MiB and 1GiB")
	}
	if v.CacheBytes < 0 || v.CacheBytes > MaxVideoCacheBytes {
		add("media.video.cache_bytes: must be between 0 and 8GiB")
	}
	if len(v.Embeds.PeerTube) > MaxPeerTubeHosts {
		add("media.video.embeds.peertube: at most %d hosts", MaxPeerTubeHosts)
	}
	seen := map[string]bool{}
	hosts := v.Embeds.PeerTube[:0:0]
	for _, h := range v.Embeds.PeerTube {
		h = strings.ToLower(strings.TrimSpace(h))
		if len(h) > 253 || !embedHost.MatchString(h) {
			add("media.video.embeds.peertube: %q must be a host name such as video.example.org (no scheme, port or path)", h)
			continue
		}
		if !seen[h] {
			seen[h] = true
			hosts = append(hosts, h)
		}
	}
	v.Embeds.PeerTube = hosts
}
