package server

import (
	"net/http"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/model"
)

// projectorInput changes the big-screen display settings. Omitted fields
// keep their value.
type projectorInput struct {
	Enabled *bool `json:"enabled"`
	Scale   *int  `json:"scale"`
}

// handleProjector switches projector mode (contrast boost) and the text
// scale of the big screen while presenting. The values are stored in the
// presentation settings, so they persist, and reach every open screen with
// the next presenter frame.
func (s *Server) handleProjector(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok {
		return
	}
	var in projectorInput
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Enabled == nil && in.Scale == nil {
		s.fail(w, r, &model.ValidationError{Field: "enabled", Message: "nothing to change"})
		return
	}
	if in.Enabled != nil {
		p.Settings.ProjectorMode = *in.Enabled
	}
	if in.Scale != nil {
		if *in.Scale < model.ProjectorScaleMin || *in.Scale > model.ProjectorScaleMax {
			s.fail(w, r, &model.ValidationError{Field: "scale", Message: "must be between 80 and 160"})
			return
		}
		p.Settings.ProjectorScale = *in.Scale
	}
	if err := model.Normalize(p); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.UpdatePresentation(r.Context(), p, 0); err != nil {
		s.fail(w, r, err)
		return
	}
	sess, err := s.live.Get(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	cp := *p
	sess.UpdatePresentation(&cp)
	s.audit(r.Context(), r, "", "live.projector", "presentation", p.ID, "success",
		map[string]any{"enabled": p.Settings.ProjectorMode, "scale": p.Settings.ProjectorScale})
	writeJSON(w, http.StatusOK, sess.Snapshot())
}
