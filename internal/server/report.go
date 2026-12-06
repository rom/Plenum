package server

// Results reports and the document and image exports shared by every
// export endpoint: PDF, PowerPoint, Word, RTF, Markdown, SVG and JPEG,
// all rendered from an export.Report (see internal/export/doc.go).

import (
	"context"
	"errors"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/rom/plenum/internal/art"
	"github.com/rom/plenum/internal/export"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

// reportLogo loads the presentation logo when it is an uploaded PNG or
// JPEG, or draws it when it comes from the picture library. Remote logos are never fetched (no server-side requests to
// user-supplied URLs).
func (s *Server) reportLogo(r *http.Request, p *model.Presentation) *export.Logo {
	if art.IsRef(p.Settings.Logo) {
		return export.LibraryLogo(p.Settings, p.Settings.Logo)
	}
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

// renderSlots bounds concurrent document renderings (pictures are CPU
// heavy); renderWait is how long a request waits for a slot.
var (
	renderSlots = make(chan struct{}, max(1, runtime.NumCPU()/2))
	renderWait  = 10 * time.Second
)

var errRenderBusy = errors.New("too many exports at once, try again shortly")

// renderDocument renders a report in a document or image format, at most
// len(renderSlots) at a time. It writes an error response and returns
// false on failure.
func (s *Server) renderDocument(w http.ResponseWriter, r *http.Request, rep *export.Report, format string) (*export.Rendered, bool) {
	ctx, cancel := context.WithTimeout(r.Context(), renderWait)
	defer cancel()
	select {
	case renderSlots <- struct{}{}:
	case <-ctx.Done():
		w.Header().Set("Retry-After", "5")
		writeErr(w, http.StatusServiceUnavailable, "busy", errRenderBusy.Error())
		return nil, false
	}
	defer func() { <-renderSlots }()
	out, err := export.RenderDocument(rep, format)
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	return out, true
}

// sendRendered writes a rendered export as a download named base plus
// the format's extension.
func sendRendered(w http.ResponseWriter, out *export.Rendered, base string) {
	h := w.Header()
	h.Set("Content-Type", out.MIME)
	h.Set("Content-Disposition", `attachment; filename="`+out.Filename(base)+`"`)
	h.Set("Cache-Control", "no-store")
	if out.Format == "svg" {
		// Pictures are inert, but never let one run as a page of this
		// origin.
		h.Set("Content-Security-Policy", "default-src 'none'; img-src data:; style-src 'unsafe-inline'; sandbox")
	}
	_, _ = w.Write(out.Data)
}

func (s *Server) writeReport(w http.ResponseWriter, r *http.Request, p *model.Presentation, src *runSource, byID map[string]*live.Results, format string, withSpread bool) {
	sess := src.sess
	snap := sess.Snapshot()
	rep := export.BuildReport(export.ReportInput{Presentation: p, Results: byID, Questions: snap.Questions,
		Followup: s.followupRows(r.Context(), sess.Followup()), Participants: snap.Participants, Now: s.now(), Spread: withSpread})
	switch format {
	case "md", "docx", "rtf":
		// Flowing documents carry the trend tables.
		rep.Trend = s.reportTrend(r.Context(), p)
	}
	if format != "md" {
		rep.Logo = s.reportLogo(r, p)
	}
	out, ok := s.renderDocument(w, r, rep, format)
	if !ok {
		return
	}
	s.audit(r.Context(), r, "", "results.export", "presentation", p.ID, "success", src.auditDetail(map[string]any{"format": format, "spread": withSpread}))
	sendRendered(w, out, safeFilename(p.Title)+"-results"+src.fileSuffix()+"-"+s.now().UTC().Format("20060102"))
}

// writeTables sends sheets as CSV or XLSX, or as a table document or
// picture (export.ExtraFormats) titled by meta, and audits the export.
func (s *Server) writeTables(w http.ResponseWriter, r *http.Request, format, name, action, targetType, targetID string, meta export.TableMeta, sheets []export.Sheet, detail map[string]any) {
	if format == "csv" || format == "xlsx" {
		s.writeSheets(w, r, format, name, action, targetType, targetID, sheets, detail)
		return
	}
	if detail == nil {
		detail = map[string]any{}
	}
	detail["format"] = format
	meta.Now = s.now()
	out, ok := s.renderDocument(w, r, export.TableReport(meta, sheets), format)
	if !ok {
		return
	}
	s.audit(r.Context(), r, "", action, targetType, targetID, "success", detail)
	sendRendered(w, out, name)
}

// tableMeta titles a table export of a presentation.
func (s *Server) tableMeta(p *model.Presentation, kind string) export.TableMeta {
	return export.TableMeta{Title: p.Title, Subtitle: export.TableSubtitle(p.Settings.Language, kind), Settings: p.Settings}
}

// tableFormat checks the {format} of a table export: csv, xlsx or one of
// export.ExtraFormats.
func tableFormat(w http.ResponseWriter, r *http.Request) (string, bool) {
	f := r.PathValue("format")
	if f != "csv" && f != "xlsx" && !export.IsExtraFormat(f) {
		writeErr(w, http.StatusNotFound, "not_found", "unknown format")
		return "", false
	}
	return f, true
}
