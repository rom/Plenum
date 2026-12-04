package server

// Audio on slides: MP3, AAC (ADTS), M4A, Ogg (Opus or Vorbis) and WAV
// uploads for soundtracks and sound effects. Like videos they are
// sniffed from their content (never from the file name or the declared
// type), size- and duration-limited, never transcoded and served with
// range support from the shared media cache. The duration is read from
// the container header, without decoding the audio.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"net/http"
	"time"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

var errUnsupportedAudio = errors.New("unsupported audio format (use MP3, M4A/AAC, Ogg Opus/Vorbis or WAV)")

// sniffedAudio is what sniffing found out about an audio file.
type sniffedAudio struct {
	mime    string
	seconds float64
}

// sniffAudio identifies an audio file by its header and estimates its
// duration in seconds.
func sniffAudio(b []byte) (sniffedAudio, error) {
	var (
		info sniffedAudio
		ok   bool
	)
	switch {
	case len(b) >= 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WAVE":
		info.mime = "audio/wav"
		info.seconds, ok = wavDuration(b)
	case len(b) >= 4 && string(b[0:4]) == "OggS":
		info.mime = "audio/ogg"
		info.seconds, ok = oggDuration(b)
	case len(b) >= 12 && string(b[4:8]) == "ftyp":
		info.mime = "audio/mp4"
		info.seconds, ok = m4aDuration(b)
	default:
		var adts bool
		info.seconds, adts, ok = mpegDuration(b)
		info.mime = "audio/mpeg"
		if adts {
			info.mime = "audio/aac"
		}
	}
	if !ok || !(info.seconds > 0) || math.IsInf(info.seconds, 0) {
		return sniffedAudio{}, errUnsupportedAudio
	}
	info.seconds = math.Round(info.seconds*10) / 10
	return info, nil
}

// wavDuration reads the fmt and data chunks of a RIFF WAVE file (PCM,
// IEEE float or extensible).
func wavDuration(b []byte) (float64, bool) {
	var byteRate uint32
	for p := 12; p+8 <= len(b); {
		id, size := string(b[p:p+4]), binary.LittleEndian.Uint32(b[p+4:p+8])
		body := p + 8
		switch id {
		case "fmt ":
			if size < 16 || body+16 > len(b) {
				return 0, false
			}
			format := binary.LittleEndian.Uint16(b[body:])
			if format != 1 && format != 3 && format != 0xFFFE {
				return 0, false
			}
			if binary.LittleEndian.Uint16(b[body+2:]) == 0 || binary.LittleEndian.Uint32(b[body+4:]) == 0 {
				return 0, false
			}
			byteRate = binary.LittleEndian.Uint32(b[body+8:])
		case "data":
			if byteRate == 0 {
				return 0, false
			}
			n := int64(size)
			if rest := int64(len(b) - body); n > rest {
				n = rest // streamed files carry a placeholder size
			}
			return float64(n) / float64(byteRate), true
		}
		next := int64(body) + int64(size) + int64(size&1)
		if next > int64(len(b)) {
			return 0, false
		}
		p = int(next)
	}
	return 0, false
}

// oggDuration reads the codec from the first Ogg page (Opus or Vorbis
// only) and the duration from the granule position of the last page.
func oggDuration(b []byte) (float64, bool) {
	if len(b) < 28 || b[4] != 0 || b[5]&0x02 == 0 {
		return 0, false // version 0, beginning of stream
	}
	nseg := int(b[26])
	start := 27 + nseg
	if start > len(b) {
		return 0, false
	}
	pkt := b[start:]
	var rate, preskip float64
	switch {
	case len(pkt) >= 19 && string(pkt[0:8]) == "OpusHead":
		rate, preskip = 48000, float64(binary.LittleEndian.Uint16(pkt[10:12]))
	case len(pkt) >= 16 && pkt[0] == 1 && string(pkt[1:7]) == "vorbis":
		rate = float64(binary.LittleEndian.Uint32(pkt[12:16]))
	default:
		return 0, false
	}
	if rate == 0 {
		return 0, false
	}
	last := bytes.LastIndex(b, []byte("OggS"))
	if last+14 > len(b) {
		return 0, false
	}
	granule := binary.LittleEndian.Uint64(b[last+6 : last+14])
	if granule == math.MaxUint64 { // no packet ends on this page
		return 0, false
	}
	return (float64(granule) - preskip) / rate, true
}

// m4aBrands are the ISO base media major brands accepted as audio.
var m4aBrands = map[string]bool{
	"M4A ": true, "M4B ": true, "mp42": true, "mp41": true, "isom": true, "iso2": true, "iso5": true, "iso6": true, "dash": true,
}

// mp4Box walks the boxes in b and returns the body of the first one of
// type typ.
func mp4Box(b []byte, typ string) ([]byte, bool) {
	for len(b) >= 8 {
		size := uint64(binary.BigEndian.Uint32(b[0:4]))
		head := uint64(8)
		switch size {
		case 0:
			size = uint64(len(b))
		case 1:
			if len(b) < 16 {
				return nil, false
			}
			size, head = binary.BigEndian.Uint64(b[8:16]), 16
		}
		if size < head || size > uint64(len(b)) {
			return nil, false
		}
		if string(b[4:8]) == typ {
			return b[head:size], true
		}
		b = b[size:]
	}
	return nil, false
}

// m4aDuration reads the duration of an MPEG-4 audio file from its movie
// header (moov/mvhd).
func m4aDuration(b []byte) (float64, bool) {
	size := binary.BigEndian.Uint32(b[0:4])
	if size < 12 || int64(size) > int64(len(b)) || !m4aBrands[string(b[8:12])] {
		return 0, false
	}
	moov, ok := mp4Box(b, "moov")
	if !ok {
		return 0, false
	}
	h, ok := mp4Box(moov, "mvhd")
	if !ok || len(h) < 20 {
		return 0, false
	}
	var scale, dur uint64
	if h[0] == 1 {
		if len(h) < 32 {
			return 0, false
		}
		scale, dur = uint64(binary.BigEndian.Uint32(h[20:24])), binary.BigEndian.Uint64(h[24:32])
	} else {
		scale, dur = uint64(binary.BigEndian.Uint32(h[12:16])), uint64(binary.BigEndian.Uint32(h[16:20]))
	}
	if scale == 0 {
		return 0, false
	}
	return float64(dur) / float64(scale), true
}

// MPEG audio (MP3) tables, layer III.
var (
	mp3Rates1 = [15]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}
	mp3Rates2 = [15]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}
	mp3Freqs  = [3]int{44100, 48000, 32000}
	adtsFreqs = [13]int{96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350}
)

type mpegFrame struct {
	length  int // bytes
	samples int
	rate    int // samples per second
	bitrate int // kbit/s (MP3 only)
	side    int // MP3 side information size
	adts    bool
}

// parseMPEGFrame parses an MP3 (layer III) or ADTS AAC frame header.
func parseMPEGFrame(b []byte) (mpegFrame, bool) {
	if len(b) < 7 || b[0] != 0xFF || b[1]&0xE0 != 0xE0 {
		return mpegFrame{}, false
	}
	if b[1]&0xF6 == 0xF0 { // ADTS: 12-bit sync, layer 00
		fi := int(b[2]>>2) & 0x0F
		if fi >= len(adtsFreqs) {
			return mpegFrame{}, false
		}
		n := int(b[3]&0x03)<<11 | int(b[4])<<3 | int(b[5]>>5)
		head := 7
		if b[1]&0x01 == 0 {
			head = 9 // with CRC
		}
		if n <= head {
			return mpegFrame{}, false
		}
		return mpegFrame{length: n, samples: 1024 * (int(b[6]&0x03) + 1), rate: adtsFreqs[fi], adts: true}, true
	}
	version, layer := (b[1]>>3)&3, (b[1]>>1)&3
	bi, fi := int(b[2]>>4), int(b[2]>>2)&3
	if version == 1 || layer != 1 || bi == 0 || bi == 15 || fi == 3 {
		return mpegFrame{}, false
	}
	pad := int(b[2]>>1) & 1
	mono := b[3]>>6 == 3
	f := mpegFrame{rate: mp3Freqs[fi]}
	if version == 3 { // MPEG-1
		f.bitrate, f.samples = mp3Rates1[bi], 1152
		f.length = 144000*f.bitrate/f.rate + pad
		f.side = 32
		if mono {
			f.side = 17
		}
	} else { // MPEG-2 and 2.5
		f.rate /= 2
		if version == 0 {
			f.rate /= 2
		}
		f.bitrate, f.samples = mp3Rates2[bi], 576
		f.length = 72000*f.bitrate/f.rate + pad
		f.side = 17
		if mono {
			f.side = 9
		}
	}
	return f, f.length > 4
}

// mpegDuration finds the first of two consecutive valid MPEG frames
// (after an ID3v2 tag and padding) and estimates the duration: from the
// Xing/Info header of a VBR MP3, by walking ADTS frames, or from the bit
// rate of a constant bit rate MP3.
func mpegDuration(b []byte) (secs float64, adts, ok bool) {
	p := 0
	if len(b) >= 10 && string(b[0:3]) == "ID3" {
		for _, c := range b[6:10] {
			if c&0x80 != 0 {
				return 0, false, false
			}
		}
		size := int(b[6])<<21 | int(b[7])<<14 | int(b[8])<<7 | int(b[9])
		p = 10 + size
		if b[5]&0x10 != 0 {
			p += 10 // footer
		}
	}
	// Some encoders pad between the tag and the first frame.
	for limit := p + 4096; p < len(b) && p < limit && b[p] == 0; p++ {
	}
	f, ok := parseMPEGFrame(b[min(p, len(b)):])
	if !ok || p+f.length > len(b) {
		return 0, false, false
	}
	if p+f.length < len(b) { // a second frame must follow, unless the file is one frame long
		g, ok := parseMPEGFrame(b[p+f.length:])
		if !ok || g.adts != f.adts || g.rate != f.rate {
			return 0, false, false
		}
	}
	if f.adts {
		frames, q := 0, p
		for q < len(b) {
			g, ok := parseMPEGFrame(b[q:])
			if !ok {
				break
			}
			frames += g.samples
			q += g.length
		}
		return float64(frames) / float64(f.rate), true, true
	}
	if x := p + 4 + f.side; x+12 <= len(b) && (string(b[x:x+4]) == "Xing" || string(b[x:x+4]) == "Info") {
		if binary.BigEndian.Uint32(b[x+4:x+8])&1 != 0 {
			n := binary.BigEndian.Uint32(b[x+8 : x+12])
			return float64(n) * float64(f.samples) / float64(f.rate), false, true
		}
	}
	return float64(len(b)-p) * 8 / float64(f.bitrate*1000), false, true
}

// handleAudioUpload accepts an audio file as the raw request body.
func (s *Server) handleAudioUpload(w http.ResponseWriter, r *http.Request) {
	ac := s.cfg().Media.Audio
	if !ac.UploadsEnabled() {
		writeErr(w, http.StatusForbidden, "disabled", "audio uploads are disabled on this server")
		return
	}
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(videoUploadTime))
	body, err := readBody(w, r, ac.MaxBytes)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	info, err := sniffAudio(body)
	if err != nil {
		s.audit(r.Context(), r, "", "media.upload", "media", "", "rejected", map[string]any{"bytes": len(body), "kind": "audio"})
		writeErr(w, http.StatusUnsupportedMediaType, "unsupported", err.Error())
		return
	}
	if ac.MaxSeconds > 0 && info.seconds > float64(ac.MaxSeconds) {
		s.audit(r.Context(), r, "", "media.upload", "media", "", "rejected", map[string]any{"bytes": len(body), "kind": "audio", "seconds": info.seconds})
		writeErr(w, http.StatusRequestEntityTooLarge, "too_long", "audio is too long")
		return
	}
	m := &store.Media{ID: model.NewID(), OwnerID: principalFrom(r.Context()).user.ID, MIME: info.mime, Data: body}
	if err := s.store.PutMedia(r.Context(), m); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "media.upload", "media", m.ID, "success", map[string]any{"bytes": m.Size, "mime": info.mime, "kind": "audio", "seconds": info.seconds})
	writeJSON(w, http.StatusCreated, map[string]any{"id": m.ID, "url": "/media/" + m.ID, "mime": info.mime, "size": m.Size, "duration": info.seconds})
}

// audioInfo tells the editor what audio features are available.
func (s *Server) audioInfo() map[string]any {
	ac := s.cfg().Media.Audio
	return map[string]any{"upload": ac.UploadsEnabled(), "max_bytes": ac.MaxBytes, "max_seconds": ac.MaxSeconds, "builtin": model.BuiltinSounds}
}
