package server

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/config"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// mp4Bytes is a minimal ISO base media file: an ftyp box and padding.
func mp4Bytes(brand string, n int) []byte {
	b := make([]byte, 24, max(n, 24))
	binary.BigEndian.PutUint32(b[0:4], 24)
	copy(b[4:8], "ftyp")
	copy(b[8:12], brand)
	copy(b[16:20], "isom")
	copy(b[20:24], "mp41")
	for len(b) < n {
		b = append(b, byte(len(b)))
	}
	return b
}

// webmBytes is an EBML header with the given DocType, then padding.
func webmBytes(docType string, n int) []byte {
	head := []byte{0x42, 0x86, 0x81, 0x01, 0x42, 0x82, byte(0x80 | len(docType))}
	head = append(head, docType...)
	b := append([]byte{0x1A, 0x45, 0xDF, 0xA3, byte(0x80 | len(head))}, head...)
	for len(b) < n {
		b = append(b, 0xEC)
	}
	return b
}

func TestSniffVideo_Malformed(t *testing.T) {
	ok := map[string][]byte{"mp4": mp4Bytes("isom", 64), "m4v": mp4Bytes("M4V ", 64), "webm": webmBytes("webm", 64)}
	for name, b := range ok {
		if _, err := sniffVideo(b); err != nil {
			t.Errorf("%s refused: %v", name, err)
		}
	}
	short := mp4Bytes("isom", 24)[:15]
	lying := mp4Bytes("isom", 64)
	binary.BigEndian.PutUint32(lying[0:4], 1<<20)
	bad := map[string][]byte{
		"quicktime": mp4Bytes("qt  ", 64), "avif": mp4Bytes("avif", 64), "heic": mp4Bytes("heic", 64), "m4a": mp4Bytes("M4A ", 64),
		"short": short, "lying size": lying, "matroska": webmBytes("matroska", 64), "png": pngBytes(2, 2),
		"html": []byte("<html><script>alert(1)</script></html>"), "empty": nil,
		"ebml truncated": {0x1A, 0x45, 0xDF, 0xA3, 0x9F, 0x42}, "ebml zero vint": {0x1A, 0x45, 0xDF, 0xA3, 0x00},
		"ebml bad child": {0x1A, 0x45, 0xDF, 0xA3, 0x83, 0x42, 0x82, 0x88}, "ebml no doctype": {0x1A, 0x45, 0xDF, 0xA3, 0x84, 0x42, 0x86, 0x81, 0x01},
		"ebml child id": {0x1A, 0x45, 0xDF, 0xA3, 0x81, 0x00},
	}
	for name, b := range bad {
		if m, err := sniffVideo(b); err == nil {
			t.Errorf("%s accepted as %s", name, m)
		}
	}
	if v, n := ebmlVint([]byte{0x01, 0, 0, 0, 0, 0, 0, 0, 5}, false); n != 8 || v != 0 {
		t.Errorf("8-byte vint %d %d", v, n)
	}
}

func TestValidVTT_Encoding(t *testing.T) {
	for _, ok := range []string{"WEBVTT", "WEBVTT\n\n00:00.000 --> 00:01.000\nHej på dig 🎉", "\uFEFFWEBVTT - Svenska\r\n", "WEBVTT\tx"} {
		if !validVTT([]byte(ok)) {
			t.Errorf("%q refused", ok)
		}
	}
	for _, bad := range []string{"", "WEBVTTX", "webvtt", "1\n00:00:01,000 --> 00:00:02,000\nSRT", "WEBVTT\n\xff\xfe", "WEBVTT\n\x00"} {
		if validVTT([]byte(bad)) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestVideoUpload_SecurityAndRange(t *testing.T) {
	e := newEnv(t)
	pres := e.user("v@example.com", auth.RolePresenter)
	video := mp4Bytes("mp42", 4096)
	r := pres.raw("POST", "/api/v1/media/video", bytes.NewReader(video), nil)
	var m map[string]any
	r.json(t, &m)
	if r.code != 201 || m["mime"] != "video/mp4" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	url := m["url"].(string)
	// Participants (no login) can fetch it, with ranges.
	anon := e.client()
	got := anon.raw("GET", url, nil, map[string]string{"Range": "bytes=100-199"})
	if got.code != 206 || len(got.body) != 100 || !bytes.Equal(got.body, video[100:200]) {
		t.Fatalf("range: %d %d", got.code, len(got.body))
	}
	h := got.header
	if h.Get("Content-Type") != "video/mp4" || h.Get("Accept-Ranges") != "bytes" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") ||
		h.Get("Content-Range") != "bytes 100-199/4096" || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("headers %v", h)
	}
	// Second request comes from the cache, a full one has the whole file.
	if full := anon.raw("GET", url, nil, nil); full.code != 200 || !bytes.Equal(full.body, video) {
		t.Fatalf("full: %d", full.code)
	}
	if bad := anon.raw("GET", url, nil, map[string]string{"Range": "bytes=5000-6000"}); bad.code != 416 {
		t.Fatalf("unsatisfiable range: %d", bad.code)
	}
	if head := anon.raw("HEAD", url, nil, nil); head.code != 200 || head.header.Get("Content-Length") != "4096" {
		t.Fatalf("head: %d %v", head.code, head.header)
	}
	// Wrong formats are refused and audited; images are not videos.
	for name, b := range map[string][]byte{"png": pngBytes(2, 2), "mov": mp4Bytes("qt  ", 64), "html": []byte("<script>")} {
		if r := pres.raw("POST", "/api/v1/media/video", bytes.NewReader(b), nil); r.code != 415 {
			t.Errorf("%s accepted: %d", name, r.code)
		}
	}
	events, _ := e.st.ListAudit(t.Context(), store.AuditFilter{Action: "media.upload"})
	rejected := 0
	for _, ev := range events {
		if ev.Outcome == "rejected" {
			rejected++
		}
	}
	if rejected != 3 {
		t.Errorf("rejected uploads audited: %d", rejected)
	}
	// Size limit from the configuration.
	e.cfg.Media.Video.MaxBytes = 2048
	if r := pres.raw("POST", "/api/v1/media/video", bytes.NewReader(video), nil); r.code != 413 {
		t.Fatalf("oversized: %d", r.code)
	}
	// Deleting evicts the cached copy.
	id := strings.TrimPrefix(url, "/media/")
	if r := pres.do("DELETE", "/api/v1/media/"+id, nil); r.code != 204 {
		t.Fatal(r.code)
	}
	if r := anon.raw("GET", url, nil, nil); r.code != 404 {
		t.Fatalf("deleted video still served: %d", r.code)
	}
	// CSRF and permissions.
	noCSRF := *pres
	noCSRF.csrf = ""
	if r := noCSRF.raw("POST", "/api/v1/media/video", bytes.NewReader(video[:1024]), nil); r.code != 403 {
		t.Fatalf("no CSRF: %d", r.code)
	}
	if r := anon.raw("POST", "/api/v1/media/captions", strings.NewReader("WEBVTT"), nil); r.code != 401 {
		t.Fatalf("anonymous captions: %d", r.code)
	}
	analyst := e.user("a@example.com", auth.RoleAnalyst)
	if r := analyst.raw("POST", "/api/v1/media/video", bytes.NewReader(video[:1024]), nil); r.code != 403 {
		t.Fatalf("analyst upload: %d", r.code)
	}
	// Uploads can be switched off.
	e.cfg.Media.Video.MaxBytes = 0
	if r := pres.raw("POST", "/api/v1/media/video", bytes.NewReader(video[:1024]), nil); r.code != 403 || r.errCode() != "disabled" {
		t.Fatalf("disabled: %d %s", r.code, r.body)
	}
}

func TestCaptionsUpload_Logic(t *testing.T) {
	e := newEnv(t)
	pres := e.user("c@example.com", auth.RolePresenter)
	vtt := "WEBVTT\n\n00:00.000 --> 00:02.000\nVälkommen <b>alla</b>\n"
	r := pres.raw("POST", "/api/v1/media/captions", strings.NewReader(vtt), nil)
	var m map[string]any
	r.json(t, &m)
	if r.code != 201 || m["mime"] != vttMIME {
		t.Fatalf("%d %s", r.code, r.body)
	}
	got := e.client().raw("GET", m["url"].(string), nil, nil)
	if got.code != 200 || got.header.Get("Content-Type") != vttMIME || string(got.body) != vtt {
		t.Fatalf("%d %v", got.code, got.header)
	}
	if r := pres.raw("POST", "/api/v1/media/captions", strings.NewReader("1\n00:00:01,000 --> 00:00:02,000\nsrt\n"), nil); r.code != 415 {
		t.Fatalf("srt accepted: %d", r.code)
	}
	big := "WEBVTT\n" + strings.Repeat("x", MaxCaptionBytes)
	if r := pres.raw("POST", "/api/v1/media/captions", strings.NewReader(big), nil); r.code != 413 {
		t.Fatalf("oversized captions: %d", r.code)
	}
}

func TestVideoCache_SizeBounded(t *testing.T) {
	c := newVideoCache(100)
	add := func(id string, n int) { c.put(&cachedVideo{id: id, data: make([]byte, n)}) }
	add("a", 40)
	add("b", 40)
	if c.get("a") == nil { // a becomes most recent
		t.Fatal("a missing")
	}
	add("c", 40) // evicts b
	if c.get("b") != nil || c.get("a") == nil || c.get("c") == nil || c.used != 80 {
		t.Fatalf("lru: used %d", c.used)
	}
	add("huge", 101) // larger than the cache: not kept
	add("a", 40)     // already cached: no double count
	if c.get("huge") != nil || c.used != 80 {
		t.Fatalf("used %d", c.used)
	}
	c.evict("a")
	c.evict("nope")
	if c.get("a") != nil || c.used != 40 {
		t.Fatalf("evict: used %d", c.used)
	}
	z := newVideoCache(0)
	z.put(&cachedVideo{id: "x", data: []byte{1}})
	if z.get("x") != nil {
		t.Fatal("cache_bytes 0 must disable caching")
	}
}

func TestVideoCache_Concurrency(t *testing.T) {
	c := newVideoCache(1000)
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := string(rune('a' + i%10))
			c.put(&cachedVideo{id: id, data: make([]byte, 150)})
			c.get(id)
			if i%7 == 0 {
				c.evict(id)
			}
		}(i)
	}
	wg.Wait()
	total := int64(0)
	for e := c.order.Front(); e != nil; e = e.Next() {
		total += int64(len(e.Value.(*cachedVideo).data))
	}
	if total != c.used || c.used > 1000 || len(c.byID) != c.order.Len() {
		t.Fatalf("inconsistent cache: used %d total %d", c.used, total)
	}
}

func videoDeck(v *model.Video) *model.Presentation {
	return &model.Presentation{Title: "Film", Slides: []model.Slide{{Type: model.Content, Title: "Watch", Video: v}}}
}

func TestVideoPolicy_SecurityEmbedsOffByDefault(t *testing.T) {
	e := newEnv(t)
	pres := e.user("p@example.com", auth.RolePresenter)
	for _, v := range []*model.Video{{Kind: "youtube", Src: "dQw4w9WgXcQ"}, {Kind: "vimeo", Src: "76979871"}, {Kind: "peertube", Host: "tube.example.org", Src: "kkGMgK9ZtnKfYAgnEtQxbv"}} {
		r := pres.do("POST", "/api/v1/presentations/import", videoDeck(v))
		if r.code != 400 || !strings.Contains(string(r.body), "not enabled") || !strings.Contains(string(r.body), "slides[0].video") {
			t.Errorf("%s embed accepted: %d %s", v.Kind, r.code, r.body)
		}
	}
	// Uploaded files are always allowed.
	p := pres.createPres(videoDeck(&model.Video{Kind: "file", Src: "/media/abc"}))
	if p.Slides[0].Video == nil {
		t.Fatal("file video dropped")
	}
	// Nothing is framed and the editor is told embeds are off.
	r := e.client().do("GET", "/api/v1/info", nil)
	if strings.Contains(r.header.Get("Content-Security-Policy"), "frame-src") {
		t.Fatalf("frame-src without embeds: %s", r.header.Get("Content-Security-Policy"))
	}
	var info struct {
		Video struct {
			Upload bool `json:"upload"`
			Embeds struct {
				YouTube  bool     `json:"youtube"`
				PeerTube []string `json:"peertube"`
			} `json:"embeds"`
		} `json:"video"`
	}
	r.json(t, &info)
	if !info.Video.Upload || info.Video.Embeds.YouTube || info.Video.Embeds.PeerTube == nil {
		t.Fatalf("info %s", r.body)
	}
}

func TestVideoPolicy_LogicEnabledEmbeds(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.Media.Video.Embeds = config.VideoEmbeds{YouTube: true, PeerTube: []string{"tube.example.org"}}
	})
	pres := e.user("p@example.com", auth.RolePresenter)
	csp := e.client().do("GET", "/api/v1/info", nil).header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "frame-src 'self' https://www.youtube-nocookie.com https://tube.example.org") || strings.Contains(csp, "vimeo") {
		t.Fatalf("csp %s", csp)
	}
	yt := pres.createPres(videoDeck(&model.Video{Kind: "youtube", Src: "dQw4w9WgXcQ"}))
	pres.createPres(videoDeck(&model.Video{Kind: "peertube", Host: "tube.example.org", Src: "kkGMgK9ZtnKfYAgnEtQxbv"}))
	for _, v := range []*model.Video{{Kind: "vimeo", Src: "76979871"}, {Kind: "peertube", Host: "evil.example.com", Src: "kkGMgK9ZtnKfYAgnEtQxbv"}} {
		if r := pres.do("POST", "/api/v1/presentations/import", videoDeck(v)); r.code != 400 {
			t.Errorf("%+v accepted: %d", v, r.code)
		}
	}
	// Turning a provider off keeps existing decks editable, but no new
	// embeds of that provider can be added.
	e.cfg.Media.Video.Embeds.YouTube = false
	yt.Title = "Renamed"
	r := pres.do("PUT", "/api/v1/presentations/"+yt.ID, map[string]any{"title": yt.Title, "settings": yt.Settings, "slides": yt.Slides, "expect_updated_at": yt.UpdatedAt})
	if r.code != 200 {
		t.Fatalf("edit of existing embed: %d %s", r.code, r.body)
	}
	r.json(t, yt)
	yt.Slides[0].Video.Src = "aaaaaaaaaaa"
	r = pres.do("PUT", "/api/v1/presentations/"+yt.ID, map[string]any{"title": yt.Title, "settings": yt.Settings, "slides": yt.Slides, "expect_updated_at": yt.UpdatedAt})
	if r.code != 400 {
		t.Fatalf("new embed after disabling: %d %s", r.code, r.body)
	}
}

func TestVideoControl_LogicPresenterAndRemote(t *testing.T) {
	e := newEnv(t)
	pres := e.user("p@example.com", auth.RolePresenter)
	p := pres.createPres(videoDeck(&model.Video{Kind: "file", Src: "/media/abc", OnPhones: true}))
	if r := pres.control(p.ID, live.Control{Action: "start"}); r.code != 200 {
		t.Fatal(r.code)
	}
	if r := pres.control(p.ID, live.Control{Action: "video_play"}); r.code != 200 {
		t.Fatalf("play: %d %s", r.code, r.body)
	}
	var snap struct {
		Video *live.VideoView `json:"video"`
	}
	pres.do("GET", "/api/v1/presentations/"+p.ID+"/live", nil).json(t, &snap)
	if snap.Video == nil || !snap.Video.Playing {
		t.Fatalf("snapshot %+v", snap.Video)
	}
	if r := pres.control(p.ID, live.Control{Action: "video_seek", Position: -5}); r.code != 400 {
		t.Fatalf("bad seek: %d", r.code)
	}
	// Someone else's presentation is not found.
	other := e.user("o@example.com", auth.RolePresenter)
	if r := other.control(p.ID, live.Control{Action: "video_pause"}); r.code != 404 {
		t.Fatalf("IDOR: %d", r.code)
	}
	// The phone remote may play and pause but not seek.
	var rem struct {
		URL string `json:"url"`
	}
	pres.do("POST", "/api/v1/presentations/"+p.ID+"/remote", map[string]any{}).json(t, &rem)
	token := rem.URL[strings.Index(rem.URL, "#")+1:]
	if i := strings.Index(token, "="); i >= 0 {
		token = token[i+1:]
	}
	rc := e.client()
	send := func(ctl live.Control) int {
		b, _ := json.Marshal(ctl)
		return rc.raw("POST", "/api/v1/remote/control", bytes.NewReader(b), map[string]string{remoteHeader: token, "Content-Type": "application/json"}).code
	}
	if c := send(live.Control{Action: "video_pause"}); c != 200 {
		t.Fatalf("remote pause: %d (%s)", c, rem.URL)
	}
	if c := send(live.Control{Action: "video_seek", Position: 3}); c != 403 && c != 400 {
		t.Fatalf("remote seek: %d", c)
	}
	// Phones get the video because it is offered on phones.
	part := e.join(p.Code)
	var f live.ParticipantFrame
	part.do("GET", "/api/v1/live/"+p.Code+"/state", nil).json(t, &f)
	if f.Slide == nil || f.Slide.Video == nil || f.Slide.Video.Src != "/media/abc" {
		t.Fatalf("phone frame %+v", f.Slide)
	}
}
