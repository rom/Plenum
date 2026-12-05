package server

import (
	"bytes"
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// wavBytes is a 16-bit mono PCM WAVE file of the given length.
func wavBytes(rate, seconds int) []byte {
	data := rate * 2 * seconds
	b := make([]byte, 44+data)
	copy(b[0:], "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+data))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1) // PCM
	binary.LittleEndian.PutUint16(b[22:], 1) // mono
	binary.LittleEndian.PutUint32(b[24:], uint32(rate))
	binary.LittleEndian.PutUint32(b[28:], uint32(rate*2))
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(data))
	return b
}

// oggPage is one Ogg page carrying a single packet.
func oggPage(flags byte, granule uint64, pkt []byte) []byte {
	b := []byte("OggS")
	b = append(b, 0, flags)
	b = binary.LittleEndian.AppendUint64(b, granule)
	b = append(b, make([]byte, 12)...) // serial, sequence, CRC
	b = append(b, 1, byte(len(pkt)))
	return append(b, pkt...)
}

func opusBytes(seconds float64) []byte {
	head := []byte("OpusHead")
	head = append(head, 1, 2)
	head = binary.LittleEndian.AppendUint16(head, 312)
	head = binary.LittleEndian.AppendUint32(head, 48000)
	head = append(head, 0, 0, 0)
	b := oggPage(0x02, 0, head)
	b = append(b, oggPage(0, 0, make([]byte, 40))...)
	return append(b, oggPage(0x04, uint64(seconds*48000)+312, make([]byte, 40))...)
}

func vorbisBytes(rate uint32, samples uint64) []byte {
	id := append([]byte{1}, "vorbis"...)
	id = binary.LittleEndian.AppendUint32(id, 0)
	id = append(id, 2)
	id = binary.LittleEndian.AppendUint32(id, rate)
	id = append(id, make([]byte, 14)...)
	return append(oggPage(0x02, 0, id), oggPage(0x04, samples, make([]byte, 20))...)
}

func box(typ string, body []byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(8+len(body)))
	return append(append(b, typ...), body...)
}

// m4aBytes is an ftyp box and a moov box with a movie header.
func m4aBytes(brand string, version byte, scale uint32, dur uint64) []byte {
	ftyp := box("ftyp", append([]byte(brand), 0, 0, 0, 0, 'i', 's', 'o', 'm'))
	h := []byte{version, 0, 0, 0}
	if version == 1 {
		h = append(h, make([]byte, 16)...)
		h = binary.BigEndian.AppendUint32(h, scale)
		h = binary.BigEndian.AppendUint64(h, dur)
	} else {
		h = append(h, make([]byte, 8)...)
		h = binary.BigEndian.AppendUint32(h, scale)
		h = binary.BigEndian.AppendUint32(h, uint32(dur))
	}
	h = append(h, make([]byte, 80)...)
	return append(append(ftyp, box("free", make([]byte, 16))...), box("moov", box("mvhd", h))...)
}

// mp3Bytes is an MPEG-1 layer III stream (128 kbit/s, 44.1 kHz) of n
// frames, optionally behind an ID3v2 tag and with a Xing header.
func mp3Bytes(n int, id3, xing bool) []byte {
	var b []byte
	if id3 {
		b = append([]byte("ID3"), 4, 0, 0, 0, 0, 0, 20)
		b = append(b, make([]byte, 20)...)
		b = append(b, 0, 0, 0) // padding before the first frame
	}
	for i := 0; i < n; i++ {
		f := make([]byte, 417)
		copy(f, []byte{0xFF, 0xFB, 0x90, 0x00})
		if xing && i == 0 {
			copy(f[36:], "Xing")
			binary.BigEndian.PutUint32(f[40:], 1)
			binary.BigEndian.PutUint32(f[44:], 1000) // frames: 1000×1152/44100 s
		}
		b = append(b, f...)
	}
	return b
}

// adtsBytes is an AAC stream of n ADTS frames at 44.1 kHz.
func adtsBytes(n int) []byte {
	var b []byte
	const size = 200
	for i := 0; i < n; i++ {
		f := make([]byte, size)
		copy(f, []byte{0xFF, 0xF1, 0x50, 0x80 | size>>11, byte(size >> 3 & 0xFF), byte(size&7)<<5 | 0x1F, 0xFC})
		b = append(b, f...)
	}
	return b
}

func TestSniffAudio_Logic(t *testing.T) {
	cases := []struct {
		name string
		b    []byte
		mime string
		secs float64
	}{
		{"wav", wavBytes(8000, 3), "audio/wav", 3},
		{"opus", opusBytes(2.5), "audio/ogg", 2.5},
		{"vorbis", vorbisBytes(44100, 441000), "audio/ogg", 10},
		{"m4a", m4aBytes("M4A ", 0, 1000, 61500), "audio/mp4", 61.5},
		{"m4a v1", m4aBytes("isom", 1, 44100, 44100*7), "audio/mp4", 7},
		{"mp3 cbr", mp3Bytes(10, false, false), "audio/mpeg", 0.3},
		{"mp3 id3 xing", mp3Bytes(3, true, true), "audio/mpeg", 26.1},
		{"aac adts", adtsBytes(43), "audio/aac", 1},
	}
	for _, c := range cases {
		got, err := sniffAudio(c.b)
		if err != nil || got.mime != c.mime || math.Abs(got.seconds-c.secs) > 0.05 {
			t.Errorf("%s: %+v %v (want %s %.1f)", c.name, got, err, c.mime, c.secs)
		}
	}
	// A wav file whose data chunk claims more than was sent (streamed).
	w := wavBytes(8000, 2)
	binary.LittleEndian.PutUint32(w[40:], 0xFFFFFFF0)
	if got, err := sniffAudio(w); err != nil || got.seconds != 2 {
		t.Errorf("streamed wav %+v %v", got, err)
	}
	// MPEG-2 layer III, mono (22.05 kHz, 64 kbit/s).
	f := make([]byte, 208)
	copy(f, []byte{0xFF, 0xF3, 0x80, 0xC0})
	if got, err := sniffAudio(append(append([]byte{}, f...), f...)); err != nil || got.mime != "audio/mpeg" {
		t.Errorf("mpeg-2 %+v %v", got, err)
	}
}

func TestSniffAudio_Malformed(t *testing.T) {
	badFmt := wavBytes(8000, 1)
	binary.LittleEndian.PutUint16(badFmt[20:], 2) // ADPCM
	noRate := wavBytes(8000, 1)
	binary.LittleEndian.PutUint32(noRate[28:], 0)
	noData := wavBytes(8000, 1)[:36]
	lyingChunk := wavBytes(8000, 1)
	binary.LittleEndian.PutUint32(lyingChunk[16:], 1<<30)
	emptyWav := wavBytes(8000, 0)
	flac := oggPage(0x02, 0, append([]byte{0x7F}, "FLAC"+strings.Repeat("x", 30)...))
	noBOS := opusBytes(1)
	noBOS[5] = 0
	badGranule := opusBytes(1)
	binary.LittleEndian.PutUint64(badGranule[len(badGranule)-40-28+6:], math.MaxUint64)
	zeroRate := vorbisBytes(0, 100)
	mp4NoMoov := mp4Bytes("isom", 64)
	noMvhd := append(box("ftyp", []byte("M4A \x00\x00\x00\x00")), box("moov", box("trak", make([]byte, 8)))...)
	zeroScale := m4aBytes("M4A ", 0, 0, 100)
	brokenBox := append(box("ftyp", []byte("M4A \x00\x00\x00\x00")), 0, 0, 0, 3, 'm', 'o', 'o', 'v')
	oneFrame := mp3Bytes(2, false, false)[:420] // the second frame is cut off
	badSync := mp3Bytes(2, false, false)
	badSync[418] = 0x00
	freeBitrate := mp3Bytes(2, false, false)
	freeBitrate[2] = 0x00
	unsyncID3 := append([]byte("ID3"), 4, 0, 0, 0x80, 0, 0, 0)
	bad := map[string][]byte{
		"empty": nil, "html": []byte("<html><script>alert(1)</script></html>"), "png": pngBytes(2, 2), "text": []byte("hello world, this is not audio"),
		"wav adpcm": badFmt, "wav no byte rate": noRate, "wav no data": noData, "wav lying chunk": lyingChunk, "wav empty": emptyWav,
		"riff avi": append([]byte("RIFF\x00\x00\x00\x00AVI "), make([]byte, 40)...),
		"ogg flac": flac, "ogg no bos": noBOS, "ogg open granule": badGranule, "ogg zero rate": zeroRate, "ogg short": []byte("OggS\x00\x02"),
		"mp4 video header": mp4NoMoov, "quicktime": m4aBytes("qt  ", 0, 1000, 1000), "m4a no mvhd": noMvhd, "m4a zero scale": zeroScale,
		"m4a broken box": brokenBox, "mp3 truncated": oneFrame, "mp3 bad second frame": badSync, "mp3 free bitrate": freeBitrate,
		"id3 only": unsyncID3, "id3 no frames": append([]byte("ID3\x04\x00\x00\x00\x00\x00\x02"), 0, 0),
	}
	for name, b := range bad {
		if got, err := sniffAudio(b); err == nil {
			t.Errorf("%s accepted as %+v", name, got)
		}
	}
}

func TestAudioUpload_SecurityAndRange(t *testing.T) {
	e := newEnv(t)
	pres := e.user("snd@example.com", auth.RolePresenter)
	wav := wavBytes(8000, 2)
	r := pres.raw("POST", "/api/v1/media/audio", bytes.NewReader(wav), map[string]string{"Content-Type": "text/html"})
	var m map[string]any
	r.json(t, &m)
	if r.code != 201 || m["mime"] != "audio/wav" || m["duration"] != 2.0 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	url := m["url"].(string)
	anon := e.client()
	got := anon.raw("GET", url, nil, map[string]string{"Range": "bytes=44-143"})
	if got.code != 206 || !bytes.Equal(got.body, wav[44:144]) {
		t.Fatalf("range: %d %d", got.code, len(got.body))
	}
	h := got.header
	if h.Get("Content-Type") != "audio/wav" || h.Get("Accept-Ranges") != "bytes" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") ||
		h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cross-Origin-Resource-Policy") != "same-site" {
		t.Fatalf("headers %v", h)
	}
	if full := anon.raw("GET", url, nil, nil); full.code != 200 || !bytes.Equal(full.body, wav) {
		t.Fatalf("full: %d", full.code)
	}
	// The media list shows the file with its type, for the sound picker.
	var list []store.Media
	pres.do("GET", "/api/v1/media", nil).json(t, &list)
	if len(list) != 1 || list[0].MIME != "audio/wav" {
		t.Fatalf("list %+v", list)
	}
	// Disguised or foreign files are refused and audited.
	for name, b := range map[string][]byte{"png": pngBytes(2, 2), "html": []byte("<script>alert(1)</script>"), "video": mp4Bytes("isom", 64)} {
		if r := pres.raw("POST", "/api/v1/media/audio", bytes.NewReader(b), map[string]string{"Content-Type": "audio/mpeg"}); r.code != 415 {
			t.Errorf("%s accepted: %d", name, r.code)
		}
	}
	// Duration and size limits from the configuration.
	e.cfg.Media.Audio.MaxSeconds = 1
	if r := pres.raw("POST", "/api/v1/media/audio", bytes.NewReader(wav), nil); r.code != 413 || r.errCode() != "too_long" {
		t.Fatalf("too long: %d %s", r.code, r.body)
	}
	e.cfg.Media.Audio.MaxSeconds = 0
	e.cfg.Media.Audio.MaxBytes = 1024
	if r := pres.raw("POST", "/api/v1/media/audio", bytes.NewReader(wav), nil); r.code != 413 {
		t.Fatalf("oversized: %d", r.code)
	}
	events, _ := e.st.ListAudit(t.Context(), store.AuditFilter{Action: "media.upload"})
	rejected := 0
	for _, ev := range events {
		if ev.Outcome == "rejected" {
			rejected++
		}
	}
	if rejected != 4 {
		t.Errorf("rejected uploads audited: %d", rejected)
	}
	// CSRF, login and permission checks.
	e.cfg.Media.Audio.MaxBytes = 1 << 20
	noCSRF := *pres
	noCSRF.csrf = ""
	if r := noCSRF.raw("POST", "/api/v1/media/audio", bytes.NewReader(wav), nil); r.code != 403 {
		t.Fatalf("no CSRF: %d", r.code)
	}
	if r := anon.raw("POST", "/api/v1/media/audio", bytes.NewReader(wav), nil); r.code != 401 {
		t.Fatalf("anonymous: %d", r.code)
	}
	analyst := e.user("an@example.com", auth.RoleAnalyst)
	if r := analyst.raw("POST", "/api/v1/media/audio", bytes.NewReader(wav), nil); r.code != 403 {
		t.Fatalf("analyst: %d", r.code)
	}
	// Deleting evicts the cached copy.
	if r := pres.do("DELETE", "/api/v1/media/"+strings.TrimPrefix(url, "/media/"), nil); r.code != 204 {
		t.Fatal(r.code)
	}
	if r := anon.raw("GET", url, nil, nil); r.code != 404 {
		t.Fatalf("deleted audio still served: %d", r.code)
	}
	e.cfg.Media.Audio.MaxBytes = 0
	if r := pres.raw("POST", "/api/v1/media/audio", bytes.NewReader(wav), nil); r.code != 403 || r.errCode() != "disabled" {
		t.Fatalf("disabled: %d %s", r.code, r.body)
	}
	var info map[string]any
	anon.do("GET", "/api/v1/info", nil).json(t, &info)
	a, _ := info["audio"].(map[string]any)
	if a == nil || a["upload"] != false || len(a["builtin"].([]any)) != len(model.BuiltinSounds) {
		t.Errorf("info %v", info["audio"])
	}
}

// Sounds in a presentation: only uploaded files and built-in effects are
// accepted, and phones receive only what is meant for them.
func TestSoundSettings_SecurityThirdPartyRefused(t *testing.T) {
	e := newEnv(t)
	pres := e.user("snd2@example.com", auth.RolePresenter)
	doc := map[string]any{"title": "Sound", "slides": []map[string]any{
		{"type": "content", "title": "x", "sound": map[string]any{"track": map[string]any{"src": "https://cdn.example.org/a.mp3"}}},
	}}
	if r := pres.do("POST", "/api/v1/presentations/import", doc); r.code != 400 || !strings.Contains(string(r.body), "sound.track.src") {
		t.Fatalf("third-party sound accepted: %d %s", r.code, r.body)
	}
	doc["slides"] = []map[string]any{{"type": "content", "title": "x", "sound": map[string]any{"open": map[string]any{"src": "builtin:gong", "target": "both"}}}}
	doc["settings"] = map[string]any{"sound": map[string]any{"events": map[string]any{"reveal": "both", "qa_question": "console"}}}
	var p model.Presentation
	r := pres.do("POST", "/api/v1/presentations/import", doc)
	r.json(t, &p)
	if r.code != 201 || p.Slides[0].Sound == nil || p.Settings.Sound.Events["reveal"] != "both" {
		t.Fatalf("%d %s", r.code, r.body)
	}
}

// Library sounds ("library:<id>") survive an import, a YAML export and
// a re-import, and unknown library ids are refused.
func TestSoundLibrary_ImportExportRoundTrip(t *testing.T) {
	e := newEnv(t)
	pres := e.user("snd3@example.com", auth.RolePresenter)
	doc := map[string]any{"title": "Library", "slides": []map[string]any{
		{"type": "content", "title": "x", "sound": map[string]any{"open": map[string]any{"src": "library:fanfare", "target": "both"}, "track": map[string]any{"src": "library:lofi", "loop": true}}},
	}, "settings": map[string]any{"sound": map[string]any{
		"background": map[string]any{"src": "library:calm"},
		"events":     map[string]any{"reveal": "both"},
		"effects":    map[string]any{"reveal": "library:tada"},
	}}}
	var p model.Presentation
	r := pres.do("POST", "/api/v1/presentations/import", doc)
	r.json(t, &p)
	if r.code != 201 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	y := pres.raw("GET", "/api/v1/presentations/"+p.ID+"/document", nil, nil)
	if y.code != 200 || !strings.Contains(string(y.body), "library:lofi") || !strings.Contains(string(y.body), "library:tada") {
		t.Fatalf("export %d %s", y.code, y.body)
	}
	var back model.Presentation
	r = pres.raw("POST", "/api/v1/presentations/import", bytes.NewReader(y.body), map[string]string{"Content-Type": "application/yaml"})
	r.json(t, &back)
	ss := back.Settings.Sound
	if r.code != 201 || ss == nil || ss.Background.Src != "library:calm" || ss.Effects["reveal"] != "library:tada" ||
		back.Slides[0].Sound.Open.Src != "library:fanfare" || back.Slides[0].Sound.Track.Src != "library:lofi" {
		t.Fatalf("re-import %d %s", r.code, r.body)
	}
	doc["settings"] = map[string]any{"sound": map[string]any{"effects": map[string]any{"reveal": "library:siren"}}}
	if r := pres.do("POST", "/api/v1/presentations/import", doc); r.code != 400 || !strings.Contains(string(r.body), "effects.reveal") {
		t.Fatalf("unknown library id accepted: %d %s", r.code, r.body)
	}
}

func TestMP4Box_Boundary(t *testing.T) {
	// A 64-bit size, a box running to the end (size 0) and a short one.
	large := append(binary.BigEndian.AppendUint32(nil, 1), "moov"...)
	large = binary.BigEndian.AppendUint64(large, 24)
	large = append(large, "12345678"...)
	if b, ok := mp4Box(large, "moov"); !ok || string(b) != "12345678" {
		t.Errorf("64-bit box %q %v", b, ok)
	}
	toEnd := append(binary.BigEndian.AppendUint32(nil, 0), "mvhd1234"...)
	if b, ok := mp4Box(toEnd, "mvhd"); !ok || string(b) != "1234" {
		t.Errorf("to-end box %q %v", b, ok)
	}
	if _, ok := mp4Box(append(binary.BigEndian.AppendUint32(nil, 1), "moov"...), "moov"); ok {
		t.Error("truncated 64-bit box accepted")
	}
	if _, ok := mp4Box(box("free", nil), "moov"); ok {
		t.Error("missing box found")
	}
	short := m4aBytes("M4A ", 1, 1000, 1000)
	if _, err := sniffAudio(short[:len(short)-90]); err == nil {
		t.Error("truncated mvhd accepted")
	}
	if _, ok := parseMPEGFrame([]byte{0xFF, 0xF1, 0x7C, 0x80, 0, 0, 0}); ok {
		t.Error("ADTS with a reserved sample rate accepted")
	}
	if _, ok := parseMPEGFrame([]byte{0xFF, 0xF1, 0x50, 0x80, 0, 0x20, 0}); ok {
		t.Error("ADTS frame shorter than its header accepted")
	}
}

// Sound start times (relative to the slide, the countdown or the reveal)
// and event offsets survive an import, a YAML export and a re-import;
// out-of-range or misplaced ones are refused with the field.
func TestSoundStart_ImportExportRoundTrip(t *testing.T) {
	e := newEnv(t)
	pres := e.user("snd4@example.com", auth.RolePresenter)
	doc := map[string]any{"title": "Timing", "slides": []map[string]any{
		{"type": "multiple_choice", "title": "Q", "timer": 30, "options": []map[string]any{{"label": "a"}, {"label": "b"}}, "sound": map[string]any{
			"open":  map[string]any{"src": "library:drumroll", "start": map[string]any{"at": "countdown_end", "offset": -3}},
			"track": map[string]any{"src": "library:tension", "start": map[string]any{"at": "slide", "offset": 12}},
		}},
	}, "settings": map[string]any{"sound": map[string]any{
		"events":  map[string]any{"time_up": "both"},
		"offsets": map[string]any{"time_up": -2.5},
	}}}
	var p model.Presentation
	r := pres.do("POST", "/api/v1/presentations/import", doc)
	r.json(t, &p)
	if r.code != 201 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	y := pres.raw("GET", "/api/v1/presentations/"+p.ID+"/document", nil, nil)
	if y.code != 200 || !strings.Contains(string(y.body), "countdown_end") {
		t.Fatalf("export %d %s", y.code, y.body)
	}
	var back model.Presentation
	r = pres.raw("POST", "/api/v1/presentations/import", bytes.NewReader(y.body), map[string]string{"Content-Type": "application/yaml"})
	r.json(t, &back)
	snd := back.Slides[0].Sound
	if r.code != 201 || snd.Open.Start == nil || *snd.Open.Start != (model.SoundStart{At: model.StartCountdownEnd, Offset: -3}) ||
		snd.Track.Start == nil || snd.Track.Start.Offset != 12 || back.Settings.Sound.Offsets["time_up"] != -2.5 {
		t.Fatalf("re-import %d %s", r.code, r.body)
	}
	for field, bad := range map[string]map[string]any{
		"sound.open.start.at":     {"at": "reveal", "offset": 2},
		"sound.open.start.offset": {"at": "countdown_end", "offset": -601},
	} {
		doc["slides"].([]map[string]any)[0]["sound"] = map[string]any{"open": map[string]any{"src": "builtin:gong", "start": bad}}
		if r := pres.do("POST", "/api/v1/presentations/import", doc); r.code != 400 || !strings.Contains(string(r.body), field) {
			t.Errorf("%v accepted: %d %s", bad, r.code, r.body)
		}
	}
}
