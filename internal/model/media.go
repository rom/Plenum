package model

// Validation for the image choice and slider slide types, and for videos
// on slides. Kept apart from model.go; the entry points are called from
// NormalizeSlide.

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/rom/plenum/internal/textutil"
)

// Limits for image choice, slider and video.
const (
	MaxImageOptions = 12
	MaxAltRunes     = 300
	// DefaultToleranceShare is the share of a slider's range used as the
	// tolerance when the presenter did not set one (5 %).
	DefaultToleranceShare = 0.05
)

// normalizeImageChoice validates an image choice slide: 2–12 options, each
// with an image and alt text (the label is optional), and the same single
// or multi-select rules as a multiple choice poll.
func normalizeImageChoice(s *Slide, f func(string) string) error {
	var err error
	if s.Options, err = normalizeOptions(f("options"), s.Options, 2, MaxImageOptions); err != nil {
		return err
	}
	for i, o := range s.Options {
		if o.Image == "" {
			return verr(fmt.Sprintf("%s[%d].image", f("options"), i), "every option needs an image")
		}
		if o.Alt == "" {
			return verr(fmt.Sprintf("%s[%d].alt", f("options"), i), "describe the image (alt text) for screen readers")
		}
	}
	if s.Chart != "columns" {
		s.Chart = "bars"
	}
	if s.MultiSelect {
		s.MaxChoices = clampDefault(s.MaxChoices, 1, len(s.Options), len(s.Options))
	} else {
		s.MaxChoices = 1
	}
	return nil
}

// normalizeSlider validates a slider: the number range rules, end labels
// and an optional target (CorrectValue) with a tolerance.
func normalizeSlider(s *Slide, f func(string) string) error {
	if err := normalizeNumberSlide(s, f); err != nil {
		return err
	}
	if s.Tolerance != nil {
		t := *s.Tolerance
		if !finite(t) || t < 0 || t > s.MaxValue-s.MinValue {
			return verr(f("tolerance"), "tolerance must be from 0 to the size of the range")
		}
		t = cleanFloat(t)
		s.Tolerance = &t
	}
	return nil
}

// SliderTolerance is the distance from the target that counts as close:
// the slide's tolerance, or 5 % of the range.
func (s *Slide) SliderTolerance() float64 {
	if s.Tolerance != nil {
		return *s.Tolerance
	}
	return cleanFloat((s.MaxValue - s.MinValue) * DefaultToleranceShare)
}

// HasTarget reports whether the slide has a hidden value the presenter can
// reveal (number guess and slider with target).
func (s *Slide) HasTarget() bool {
	return (s.Type == Number || s.Type == Slider) && s.CorrectValue != nil
}

// Video kinds.
const (
	VideoFile     = "file"
	VideoYouTube  = "youtube"
	VideoVimeo    = "vimeo"
	VideoPeerTube = "peertube"
)

// Video is a video shown on a slide: an uploaded MP4/WebM file or an embed
// from an allow-listed provider. Embeds are only accepted by the server
// when the provider is enabled in the configuration.
type Video struct {
	Kind string `json:"kind" yaml:"kind"`
	// Src is "/media/<id>" for files, the provider's video id for embeds.
	Src string `json:"src" yaml:"src"`
	// Host is the PeerTube instance (embeds of kind peertube only).
	Host string `json:"host,omitempty" yaml:"host,omitempty"`
	// Captions is an uploaded WebVTT track ("/media/<id>", files only).
	Captions     string `json:"captions,omitempty" yaml:"captions,omitempty"`
	CaptionsLang string `json:"captions_lang,omitempty" yaml:"captions_lang,omitempty"`
	// Title is the accessible name of the player.
	Title string `json:"title,omitempty" yaml:"title,omitempty"`
	// OnPhones also offers the video on participants' phones (never
	// preloaded or played automatically).
	OnPhones bool `json:"on_phones,omitempty" yaml:"on_phones,omitempty"`
}

var (
	youtubeIDRe  = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	vimeoIDRe    = regexp.MustCompile(`^[0-9]{1,12}$`)
	peertubeIDRe = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)
	hostRe       = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)
	langTagRe    = regexp.MustCompile(`^[a-z]{2,3}(?:-[A-Za-z0-9]{2,8})?$`)
)

// ValidHost reports whether h is a plain lowercase DNS host name with a
// dot (no port, no IP address).
func ValidHost(h string) bool { return len(h) <= 253 && hostRe.MatchString(h) }

func localMedia(s string) bool {
	return strings.HasPrefix(s, "/media/") && ValidID(strings.TrimPrefix(s, "/media/"))
}

// NormalizeVideo validates and cleans a slide video in place.
func NormalizeVideo(v *Video, field string) error {
	v.Kind = strings.ToLower(strings.TrimSpace(v.Kind))
	v.Src = strings.TrimSpace(v.Src)
	v.Host = strings.ToLower(strings.TrimSpace(v.Host))
	v.Title = textutil.Line(v.Title, MaxAltRunes)
	v.CaptionsLang = strings.TrimSpace(v.CaptionsLang)
	switch v.Kind {
	case VideoFile:
		if !localMedia(v.Src) {
			return verr(field+".src", "must be an uploaded video")
		}
		v.Host = ""
	case VideoYouTube:
		if !youtubeIDRe.MatchString(v.Src) {
			return verr(field+".src", "not a YouTube video id")
		}
		v.Host = ""
	case VideoVimeo:
		if !vimeoIDRe.MatchString(v.Src) {
			return verr(field+".src", "not a Vimeo video id")
		}
		v.Host = ""
	case VideoPeerTube:
		if !ValidHost(v.Host) {
			return verr(field+".host", "not a PeerTube host name")
		}
		if !peertubeIDRe.MatchString(v.Src) {
			return verr(field+".src", "not a PeerTube video id")
		}
	default:
		return verr(field+".kind", "must be file, youtube, vimeo or peertube")
	}
	if v.Kind != VideoFile {
		v.Captions, v.CaptionsLang = "", ""
	}
	if v.Captions != "" && !localMedia(v.Captions) {
		return verr(field+".captions", "must be an uploaded WebVTT file")
	}
	if v.Captions == "" {
		v.CaptionsLang = ""
	}
	if v.CaptionsLang != "" && !langTagRe.MatchString(v.CaptionsLang) {
		return verr(field+".captions_lang", "use a language code such as en or sv")
	}
	return nil
}

// EmbedOrigin returns the origin an embed is loaded from ("" for files).
func (v *Video) EmbedOrigin() string {
	switch v.Kind {
	case VideoYouTube:
		return "https://www.youtube-nocookie.com"
	case VideoVimeo:
		return "https://player.vimeo.com"
	case VideoPeerTube:
		return "https://" + v.Host
	}
	return ""
}

// ParseVideoURL turns a pasted address into a Video: an uploaded file
// (/media/<id>), a YouTube, Vimeo or PeerTube watch or embed URL.
func ParseVideoURL(raw string) (*Video, error) {
	raw = strings.TrimSpace(raw)
	if localMedia(raw) {
		return &Video{Kind: VideoFile, Src: raw}, nil
	}
	if len(raw) > MaxURLLength {
		return nil, verr("video", "address is too long")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return nil, verr("video", "not a video address")
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	parts := strings.FieldsFunc(u.Path, func(r rune) bool { return r == '/' })
	last := func() string {
		if len(parts) == 0 {
			return ""
		}
		return parts[len(parts)-1]
	}
	var v Video
	switch host {
	case "youtube.com", "m.youtube.com", "youtube-nocookie.com":
		v.Kind = VideoYouTube
		if id := u.Query().Get("v"); id != "" {
			v.Src = id
		} else if len(parts) == 2 && (parts[0] == "embed" || parts[0] == "shorts" || parts[0] == "live" || parts[0] == "v") {
			v.Src = parts[1]
		}
	case "youtu.be":
		v.Kind, v.Src = VideoYouTube, last()
	case "vimeo.com", "player.vimeo.com":
		v.Kind, v.Src = VideoVimeo, last()
		for _, p := range parts {
			if vimeoIDRe.MatchString(p) {
				v.Src = p
				break
			}
		}
	default:
		// PeerTube: /w/<id>, /videos/watch/<id> or /videos/embed/<id>.
		ok := (len(parts) == 2 && parts[0] == "w") ||
			(len(parts) == 3 && parts[0] == "videos" && (parts[1] == "watch" || parts[1] == "embed"))
		if !ok || u.Port() != "" {
			return nil, verr("video", "use a YouTube, Vimeo or PeerTube address")
		}
		v.Kind, v.Host, v.Src = VideoPeerTube, strings.ToLower(u.Hostname()), last()
	}
	if err := NormalizeVideo(&v, "video"); err != nil {
		return nil, err
	}
	return &v, nil
}
