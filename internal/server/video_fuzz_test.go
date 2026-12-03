package server

import (
	"testing"
	"unicode/utf8"
)

// FuzzSniffVideo checks that container sniffing never panics on arbitrary
// bytes and only ever reports the two accepted types.
func FuzzSniffVideo(f *testing.F) {
	f.Add([]byte("\x00\x00\x00\x18ftypisom\x00\x00\x02\x00isommp41"))
	f.Add([]byte("\x1a\x45\xdf\xa3\x88\x42\x82\x84webm"))
	f.Add([]byte("\x1a\x45\xdf\xa3\xff"))
	f.Add([]byte("WEBVTT\n\n00:00.000 --> 00:01.000\nHej"))
	f.Fuzz(func(t *testing.T, b []byte) {
		mime, err := sniffVideo(b)
		if err == nil && mime != "video/mp4" && mime != "video/webm" {
			t.Fatalf("unexpected type %q", mime)
		}
		if validVTT(b) && !utf8.Valid(b) {
			t.Fatal("invalid UTF-8 accepted as WebVTT")
		}
	})
}
