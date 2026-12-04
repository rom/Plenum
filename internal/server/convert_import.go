package server

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/convert"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// MaxQuestionFileBytes bounds an uploaded question file (CSV, XLSX or
// Markdown).
const MaxQuestionFileBytes = convert.MaxXLSXBytes

// handleConvertQuestions previews an import of a question file: the
// draft presentation plus row-level errors and warnings. Nothing is
// stored; the client saves the draft with POST /presentations/import.
func (s *Server) handleConvertQuestions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	format := q.Get("format")
	known := false
	for _, f := range convert.ImportFormats {
		known = known || f == format
	}
	if !known {
		writeErr(w, http.StatusBadRequest, "bad_request", "format must be one of csv, kahoot, mentimeter or markdown")
		return
	}
	lang := q.Get("language")
	if !validLang(lang) {
		lang = "en"
	}
	body, err := readBody(w, r, MaxQuestionFileBytes)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	res, err := convert.ImportQuestions(format, body, textutil.Line(q.Get("title"), 120), lang)
	if errors.Is(err, convert.ErrInvalid) {
		writeErr(w, http.StatusUnprocessableEntity, "unsupported", err.Error())
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// isMarkdown reports whether an import body is Plenum Markdown.
func isMarkdown(r *http.Request) bool {
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	f := r.URL.Query().Get("format")
	return mt == "text/markdown" || mt == "text/x-markdown" || f == "md" || f == "markdown"
}

// parseMarkdownDocument reads a Plenum Markdown import body.
func parseMarkdownDocument(body []byte) (*model.Presentation, error) {
	text := strings.TrimPrefix(string(body), "\uFEFF")
	if !utf8.ValidString(text) {
		return nil, fmt.Errorf("%w: Markdown must be UTF-8 text", errBadJSON)
	}
	p, err := convert.ParseMarkdown(text)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", errBadJSON, strings.TrimPrefix(err.Error(), convert.ErrInvalid.Error()+": "))
	}
	return p, nil
}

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
		if err != nil || int64(len(clean)) > s.cfg().Media.MaxBytes {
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
