package server

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"net/http"
	"strconv"

	"github.com/rom/plenum/internal/auditchain"
)

// maxAuditExportBytes bounds one export held in memory.
const maxAuditExportBytes = 512 << 20

// handleAuditExport returns the hash-chained audit log as a ZIP with JSON
// Lines, a manifest and a detached Ed25519 signature. The export records
// itself: the audit.export entry is written first and is the last entry.
func (s *Server) handleAuditExport(w http.ResponseWriter, r *http.Request) {
	me := principalFrom(r.Context()).user
	if !s.d().comp.auditExp.Allow(me.ID) {
		w.Header().Set("Retry-After", "60")
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "too many exports, please wait a minute")
		return
	}
	q := r.URL.Query()
	from, _ := strconv.ParseInt(q.Get("from"), 10, 64)
	to, _ := strconv.ParseInt(q.Get("to"), 10, 64)
	if from < 1 {
		from = 1
	}
	if to < 0 || (to > 0 && to < from) {
		writeErr(w, http.StatusBadRequest, "invalid", "invalid sequence range")
		return
	}
	s.audit(r.Context(), r, "", "audit.export", "system", "", "success",
		map[string]any{"from": from, "to": to, "signed": s.d().comp.key != nil})
	_, head, err := s.store.AuditHead(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	cw := &capWriter{max: maxAuditExportBytes}
	xw, err := auditchain.NewWriter(cw, auditchain.Manifest{GeneratedAt: s.now().UnixMilli(), GeneratedBy: me.ID, Instance: s.cfg().Server.PublicURL})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.WalkAudit(r.Context(), from, to, xw.Add); err != nil {
		if errors.Is(err, errDSARTooLarge) {
			writeErr(w, http.StatusRequestEntityTooLarge, "too_large", "export a smaller sequence range (from/to)")
			return
		}
		s.fail(w, r, err)
		return
	}
	if _, err := xw.Close(s.d().comp.key, head); err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="plenum-audit-`+s.now().UTC().Format("20060102-150405")+`.zip"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(cw.buf.Bytes())
}

// handleAuditVerify re-computes the stored chain and reports the signing
// key in use.
func (s *Server) handleAuditVerify(w http.ResponseWriter, r *http.Request) {
	st, err := s.store.VerifyAuditChain(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	outcome := "ok"
	if !st.OK {
		outcome = "failure"
		s.log.Error("audit chain verification failed", "seq", st.Break.Seq, "reason", st.Break.Reason)
	}
	s.audit(r.Context(), r, "", "audit.verify", "system", "", outcome, map[string]any{"entries": st.Entries, "head_seq": st.HeadSeq})
	out := map[string]any{"chain": st, "signing": map[string]any{"configured": s.d().comp.key != nil}}
	if s.d().comp.key != nil {
		pub := s.d().comp.key.Public().(ed25519.PublicKey)
		out["signing"] = map[string]any{"configured": true, "key_id": auditchain.KeyID(pub), "public_key": string(auditchain.MarshalPublicKey(pub))}
	}
	writeJSON(w, http.StatusOK, out)
}

// handleAuditPublicKey serves the PEM public key that verifies exports.
func (s *Server) handleAuditPublicKey(w http.ResponseWriter, r *http.Request) {
	if s.d().comp.key == nil {
		writeErr(w, http.StatusNotFound, "not_configured", "no audit signing key is configured")
		return
	}
	w.Header().Set("Content-Type", "application/x-pem-file")
	w.Header().Set("Content-Disposition", `attachment; filename="plenum-audit.pub"`)
	_, _ = w.Write(bytes.TrimSpace(auditchain.MarshalPublicKey(s.d().comp.key.Public().(ed25519.PublicKey))))
	_, _ = w.Write([]byte("\n"))
}
