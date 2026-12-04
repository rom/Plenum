package server

// Videos on slides: MP4/WebM uploads and WebVTT caption tracks (sniffed,
// size-limited, never transcoded), served with range support from a
// bounded in-memory cache, plus the policy that only enabled embed
// providers may be used.

import (
	"bytes"
	"container/list"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// Limits for video uploads and serving.
const (
	MaxCaptionBytes = 512 << 10
	// videoUploadTime is how long a video upload may take (the server's
	// read timeout is meant for small requests).
	videoUploadTime = 15 * time.Minute
	// videoServeTime bounds the delivery of one (range) response.
	videoServeTime = 30 * time.Minute
	vttMIME        = "text/vtt; charset=utf-8"
)

var errUnsupportedVideo = errors.New("unsupported video format (use MP4 or WebM)")

// mp4Brands are the ISO base media major brands accepted as MP4 video.
// QuickTime ("qt  "), audio-only (M4A) and image formats that share the
// container (AVIF, HEIF) are refused.
var mp4Brands = map[string]bool{
	"isom": true, "iso2": true, "iso3": true, "iso4": true, "iso5": true, "iso6": true, "iso8": true, "iso9": true,
	"mp41": true, "mp42": true, "mp71": true, "avc1": true, "dash": true, "M4V ": true, "M4VH": true, "M4VP": true, "MSNV": true,
}

// sniffVideo identifies MP4 and WebM files by their container header.
func sniffVideo(b []byte) (string, error) {
	if len(b) >= 16 && string(b[4:8]) == "ftyp" {
		size := binary.BigEndian.Uint32(b[0:4])
		if size < 16 || int64(size) > int64(len(b)) || !mp4Brands[string(b[8:12])] {
			return "", errUnsupportedVideo
		}
		return "video/mp4", nil
	}
	if len(b) >= 4 && bytes.Equal(b[:4], []byte{0x1A, 0x45, 0xDF, 0xA3}) {
		if ebmlDocType(b[4:]) == "webm" {
			return "video/webm", nil
		}
	}
	return "", errUnsupportedVideo
}

// ebmlVint reads an EBML variable-length integer. keepMarker keeps the
// length marker bit (element ids) instead of clearing it (sizes).
func ebmlVint(b []byte, keepMarker bool) (uint64, int) {
	if len(b) == 0 || b[0] == 0 {
		return 0, 0
	}
	n := 1
	for mask := byte(0x80); b[0]&mask == 0; mask >>= 1 {
		n++
	}
	if n > 8 || len(b) < n {
		return 0, 0
	}
	v := uint64(b[0])
	if !keepMarker {
		v &= uint64(0xFF >> n)
	}
	for _, c := range b[1:n] {
		v = v<<8 | uint64(c)
	}
	return v, n
}

// ebmlDocType returns the DocType of an EBML header (the bytes after the
// EBML magic), or "".
func ebmlDocType(b []byte) string {
	size, n := ebmlVint(b, false)
	if n == 0 || size > uint64(len(b)-n) || size > 256 {
		return ""
	}
	h := b[n : n+int(size)]
	for len(h) > 0 {
		id, k := ebmlVint(h, true)
		if k == 0 {
			return ""
		}
		l, m := ebmlVint(h[k:], false)
		if m == 0 || l > uint64(len(h)-k-m) {
			return ""
		}
		data := h[k+m : k+m+int(l)]
		if id == 0x4282 {
			return string(data)
		}
		h = h[k+m+int(l):]
	}
	return ""
}

// validVTT checks a WebVTT caption file: UTF-8 text starting with the
// "WEBVTT" signature, without NUL bytes.
func validVTT(b []byte) bool {
	b = bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF"))
	if !bytes.HasPrefix(b, []byte("WEBVTT")) || !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return false
	}
	rest := b[len("WEBVTT"):]
	return len(rest) == 0 || rest[0] == ' ' || rest[0] == '\t' || rest[0] == '\n' || rest[0] == '\r'
}

// storeUpload saves an uploaded media file and answers like the image
// upload.
func (s *Server) storeUpload(w http.ResponseWriter, r *http.Request, body []byte, mime, kind string) {
	m := &store.Media{ID: model.NewID(), OwnerID: principalFrom(r.Context()).user.ID, MIME: mime, Data: body}
	if err := s.store.PutMedia(r.Context(), m); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "media.upload", "media", m.ID, "success", map[string]any{"bytes": m.Size, "mime": mime, "kind": kind})
	writeJSON(w, http.StatusCreated, map[string]any{"id": m.ID, "url": "/media/" + m.ID, "mime": mime, "size": m.Size})
}

// handleVideoUpload accepts an MP4 or WebM file as the raw request body.
func (s *Server) handleVideoUpload(w http.ResponseWriter, r *http.Request) {
	vc := s.cfg().Media.Video
	if !vc.UploadsEnabled() {
		writeErr(w, http.StatusForbidden, "disabled", "video uploads are disabled on this server")
		return
	}
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(videoUploadTime))
	body, err := readBody(w, r, vc.MaxBytes)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	mime, err := sniffVideo(body)
	if err != nil {
		s.audit(r.Context(), r, "", "media.upload", "media", "", "rejected", map[string]any{"bytes": len(body), "kind": "video"})
		writeErr(w, http.StatusUnsupportedMediaType, "unsupported", err.Error())
		return
	}
	s.storeUpload(w, r, body, mime, "video")
}

// handleCaptionsUpload accepts a WebVTT caption track.
func (s *Server) handleCaptionsUpload(w http.ResponseWriter, r *http.Request) {
	body, err := readBody(w, r, MaxCaptionBytes)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !validVTT(body) {
		writeErr(w, http.StatusUnsupportedMediaType, "unsupported", "captions must be a WebVTT (.vtt) file")
		return
	}
	s.storeUpload(w, r, body, vttMIME, "captions")
}

// serveVideo answers a (range) request for a cached video.
func serveVideo(w http.ResponseWriter, r *http.Request, v *cachedVideo) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(videoServeTime))
	h := w.Header()
	h.Set("Content-Type", v.mime)
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cross-Origin-Resource-Policy", "same-site")
	h.Set("ETag", `"`+v.id+`"`)
	http.ServeContent(w, r, "", v.modified, bytes.NewReader(v.data))
}

// serveCachedVideo serves a video that is already in memory.
func (s *Server) serveCachedVideo(w http.ResponseWriter, r *http.Request, id string) bool {
	v := s.videos.get(id)
	if v == nil {
		return false
	}
	serveVideo(w, r, v)
	return true
}

// serveStoredVideo caches a video loaded from the database and serves it.
func (s *Server) serveStoredVideo(w http.ResponseWriter, r *http.Request, m *store.Media) {
	v := &cachedVideo{id: m.ID, mime: m.MIME, data: m.Data, modified: time.UnixMilli(m.CreatedAt)}
	s.videos.put(v)
	serveVideo(w, r, v)
}

// isVideoMIME reports whether a media file is streamed with range
// support from the cache: videos and audio files (see audio.go).
func isVideoMIME(m string) bool {
	return strings.HasPrefix(m, "video/") || strings.HasPrefix(m, "audio/")
}

type cachedVideo struct {
	id, mime string
	data     []byte
	modified time.Time
}

// videoCache keeps recently served videos in memory, bounded by total
// size, so many viewers of one video share one copy and range requests do
// not reload the whole file from the database.
type videoCache struct {
	mu    sync.Mutex
	limit int64
	used  int64
	order *list.List // front = most recent; values are *cachedVideo
	byID  map[string]*list.Element
}

func newVideoCache(limit int64) *videoCache {
	return &videoCache{limit: limit, order: list.New(), byID: map[string]*list.Element{}}
}

func (c *videoCache) get(id string) *cachedVideo {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.byID[id]; ok {
		c.order.MoveToFront(e)
		return e.Value.(*cachedVideo)
	}
	return nil
}

func (c *videoCache) put(v *cachedVideo) {
	size := int64(len(v.data))
	c.mu.Lock()
	defer c.mu.Unlock()
	if size > c.limit {
		return
	}
	if e, ok := c.byID[v.id]; ok {
		c.order.MoveToFront(e)
		return
	}
	c.byID[v.id] = c.order.PushFront(v)
	c.used += size
	for c.used > c.limit {
		c.removeLocked(c.order.Back())
	}
}

func (c *videoCache) evict(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.byID[id]; ok {
		c.removeLocked(e)
	}
}

func (c *videoCache) removeLocked(e *list.Element) {
	v := c.order.Remove(e).(*cachedVideo)
	delete(c.byID, v.id)
	c.used -= int64(len(v.data))
}

// videoInfo tells the editor what video features are available.
func (s *Server) videoInfo() map[string]any {
	vc := s.cfg().Media.Video
	peertube := vc.Embeds.PeerTube
	if peertube == nil {
		peertube = []string{}
	}
	return map[string]any{
		"upload": vc.UploadsEnabled(), "max_bytes": vc.MaxBytes, "caption_max_bytes": MaxCaptionBytes,
		"embeds": map[string]any{"youtube": vc.Embeds.YouTube, "vimeo": vc.Embeds.Vimeo, "peertube": peertube},
	}
}

// videoKey identifies an embed for comparison with the stored version.
func videoKey(v *model.Video) string { return v.Kind + "|" + v.Host + "|" + v.Src }

// checkVideoPolicy refuses embeds from providers that are not enabled in
// the configuration. Embeds already stored in old (the previous version of
// an edited presentation) are kept so a deck stays editable after an
// operator turns a provider off; they are not shown while it is off.
func (s *Server) checkVideoPolicy(p, old *model.Presentation) error {
	known := map[string]bool{}
	if old != nil {
		for _, sl := range old.Slides {
			if sl.Video != nil {
				known[videoKey(sl.Video)] = true
			}
		}
	}
	e := s.cfg().Media.Video.Embeds
	for i, sl := range p.Slides {
		v := sl.Video
		if v == nil || known[videoKey(v)] {
			continue
		}
		var name string
		switch {
		case v.Kind == model.VideoYouTube && !e.YouTube:
			name = "YouTube"
		case v.Kind == model.VideoVimeo && !e.Vimeo:
			name = "Vimeo"
		case v.Kind == model.VideoPeerTube && !s.cfg().Media.Video.AllowsPeerTube(v.Host):
			name = "PeerTube from " + v.Host
		default:
			continue
		}
		return &model.ValidationError{Field: fmt.Sprintf("slides[%d].video", i), Message: name + " videos are not enabled on this server"}
	}
	return nil
}

// frameSources returns the frame-src directive for enabled embeds, or "".
func frameSources(origins []string) string {
	if len(origins) == 0 {
		return ""
	}
	return "frame-src 'self' " + strings.Join(origins, " ")
}
