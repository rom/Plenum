package config

// Audio configures uploaded audio files (soundtracks and sound effects on
// slides). Files are served by Plenum itself; built-in effects need no
// upload, and third-party audio addresses are never accepted.
type Audio struct {
	// MaxBytes bounds one uploaded audio file; 0 disables audio uploads.
	MaxBytes int64 `yaml:"max_bytes"`
	// MaxSeconds bounds the duration of an uploaded file when it can be
	// read from the file's header; 0 means no limit.
	MaxSeconds int `yaml:"max_seconds"`
}

// Limits of the audio settings.
const (
	MinAudioBytes   = 64 << 10
	MaxAudioBytes   = 512 << 20
	MaxAudioSeconds = 4 * 3600
)

func defaultAudio() Audio {
	return Audio{MaxBytes: 20 << 20, MaxSeconds: 1800}
}

// UploadsEnabled reports whether audio files can be uploaded.
func (a *Audio) UploadsEnabled() bool { return a.MaxBytes > 0 }

func (c *Config) finalizeAudio(add func(string, ...any)) {
	a := &c.Media.Audio
	if a.MaxBytes != 0 && (a.MaxBytes < MinAudioBytes || a.MaxBytes > MaxAudioBytes) {
		add("media.audio.max_bytes: must be 0 (uploads off) or between 64KiB and 512MiB")
	}
	if a.MaxSeconds < 0 || a.MaxSeconds > MaxAudioSeconds {
		add("media.audio.max_seconds: must be between 0 (no limit) and %d", MaxAudioSeconds)
	}
}
