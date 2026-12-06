package server

// The background pictures of the built-in library (package art): WebP
// files embedded in the binary, served like other static files to anyone
// (they are public library artwork, shown on big screens, embeds and
// phones without a login).
//
//	GET /art/bg/<id>.webp         the picture (at most 1920 px wide)
//	GET /art/bg/thumb/<id>.webp   its 400 px thumbnail (the picture library)

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/rom/plenum/internal/art"
)

// bgETags caches the entity tag of each embedded picture.
var bgETags sync.Map

func (s *Server) handleBackgroundPicture(w http.ResponseWriter, r *http.Request) {
	id, ok := strings.CutSuffix(r.PathValue("file"), ".webp")
	thumb := strings.HasPrefix(r.URL.Path, "/art/bg/thumb/")
	var data []byte
	if ok {
		// art.Background only knows the manifest's ids, so no other file
		// of the embedded tree can be named.
		data, ok = art.Background(id, thumb)
	}
	if !ok {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	key := r.URL.Path
	tag, found := bgETags.Load(key)
	if !found {
		sum := sha256.Sum256(data)
		tag = `"` + hex.EncodeToString(sum[:12]) + `"`
		bgETags.Store(key, tag)
	}
	h := w.Header()
	h.Set("Content-Type", "image/webp")
	// A picture keeps its id when it is regenerated, so the cache is
	// revalidated after a week (the ETag makes that a 304).
	h.Set("Cache-Control", "public, max-age=604800")
	h.Set("ETag", tag.(string))
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cross-Origin-Resource-Policy", "same-site")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
}
