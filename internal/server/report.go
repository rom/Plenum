package server

// Results reports: PDF, PowerPoint and Markdown.

import (
	"bytes"
	"net/http"
	"strings"

	"github.com/rom/plenum/internal/export"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

var reportFormats = map[string]bool{"pdf": true, "pptx": true, "md": true}

var reportTypes = map[string]string{
	"pdf":  "application/pdf",
	"pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	"md":   "text/markdown; charset=utf-8",
}

// reportLogo loads the presentation logo when it is an uploaded PNG or
// JPEG. Remote logos are never fetched (no server-side requests to
// user-supplied URLs).
func (s *Server) reportLogo(r *http.Request, p *model.Presentation) *export.Logo {
	id, ok := strings.CutPrefix(p.Settings.Logo, "/media/")
	if !ok || !model.ValidID(id) {
		return nil
	}
	m, err := s.store.GetMedia(r.Context(), id)
	if err != nil || len(m.Data) > export.MaxLogoBytes || (m.MIME != "image/png" && m.MIME != "image/jpeg") {
		return nil
	}
	return &export.Logo{Data: m.Data, MIME: m.MIME}
}

func (s *Server) writeReport(w http.ResponseWriter, r *http.Request, p *model.Presentation, sess *live.Session, byID map[string]*live.Results, format string) {
	snap := sess.Snapshot()
	rep := export.BuildReport(export.ReportInput{Presentation: p, Results: byID, Questions: snap.Questions,
		Followup: s.followupRows(r.Context(), sess.Followup()), Participants: snap.Participants, Now: s.now()})
	if format != "md" {
		rep.Logo = s.reportLogo(r, p)
	} else {
		rep.Trend = s.reportTrend(r.Context(), p)
	}
	var buf bytes.Buffer
	var err error
	switch format {
	case "pdf":
		err = export.WritePDF(&buf, rep)
	case "pptx":
		err = export.WritePPTX(&buf, rep)
	default:
		err = export.WriteMarkdown(&buf, rep)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	name := safeFilename(p.Title) + "-results-" + s.now().UTC().Format("20060102") + "." + format
	w.Header().Set("Content-Type", reportTypes[format])
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	s.audit(r.Context(), r, "", "results.export", "presentation", p.ID, "success", map[string]any{"format": format})
	_, _ = w.Write(buf.Bytes())
}
