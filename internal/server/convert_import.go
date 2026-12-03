package server

import (
	"crypto/sha256"
	"net/http"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/convert"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

// imageReport tells the client what happened to pictures found in a
// converted PowerPoint file.
type imageReport struct {
	Found   int `json:"found"`
	Stored  int `json:"stored"`
	Skipped int `json:"skipped"`
}

// storeSlideImages validates, re-encodes and stores the main picture of
// each source slide as the caller's media, setting SourceSlide.Image. The
// pictures are only stored when content slides are generated (otherwise
// they would never be shown) and the caller may upload media. Pictures
// that fail validation are skipped, never fatal. ImageData is cleared.
func (s *Server) storeSlideImages(r *http.Request, src []convert.SourceSlide, use bool) imageReport {
	var rep imageReport
	u := principalFrom(r.Context()).user
	allowed := use && auth.Can(u.Role, auth.PermMediaUpload)
	seen := map[[32]byte]string{} // a picture reused on several slides is stored once
	for i := range src {
		data := src[i].ImageData
		src[i].ImageData = nil
		if data == nil {
			continue
		}
		rep.Found++
		if !allowed {
			rep.Skipped++
			continue
		}
		sum := sha256.Sum256(data)
		if ref, ok := seen[sum]; ok {
			if ref == "" {
				rep.Skipped++
			} else {
				src[i].Image = ref
				rep.Stored++
			}
			continue
		}
		seen[sum] = ""
		_, clean, err := convert.SanitizeImage(data)
		if err != nil || int64(len(clean)) > s.cfg.Media.MaxBytes {
			rep.Skipped++
			continue
		}
		// The re-encoded bytes go through the same check as direct
		// uploads before they are stored.
		mime, err := sniffImage(clean)
		if err != nil {
			rep.Skipped++
			continue
		}
		m := &store.Media{ID: model.NewID(), OwnerID: u.ID, MIME: mime, Data: clean}
		if err := s.store.PutMedia(r.Context(), m); err != nil {
			rep.Skipped++
			continue
		}
		s.audit(r.Context(), r, "", "media.upload", "media", m.ID, "success", map[string]any{"bytes": m.Size, "mime": mime, "source": "pptx"})
		src[i].Image = "/media/" + m.ID
		seen[sum] = src[i].Image
		rep.Stored++
	}
	return rep
}
