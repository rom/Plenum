package server

import (
	"fmt"
	"net/http"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

// projectorInput changes the big-screen display settings. Omitted fields
// keep their value.
type projectorInput struct {
	Enabled *bool `json:"enabled"`
	Scale   *int  `json:"scale"`
}

// apply checks the input and copies it into the settings.
func (in projectorInput) apply(st *model.Settings) error {
	if in.Enabled == nil && in.Scale == nil {
		return &model.ValidationError{Field: "enabled", Message: "nothing to change"}
	}
	if in.Scale != nil {
		if *in.Scale < model.ProjectorScaleMin || *in.Scale > model.ProjectorScaleMax {
			return &model.ValidationError{Field: "scale", Message: fmt.Sprintf("must be between %d and %d", model.ProjectorScaleMin, model.ProjectorScaleMax)}
		}
		st.ProjectorScale = *in.Scale
	}
	if in.Enabled != nil {
		st.ProjectorMode = *in.Enabled
	}
	return nil
}

// handleProjector switches projector mode (contrast boost) and the zoom of
// the big screen while presenting. The values are stored in the
// presentation settings, so they persist, and reach every open screen with
// the next presenter frame.
func (s *Server) handleProjector(w http.ResponseWriter, r *http.Request) {
	p, ok := s.loadPres(w, r, auth.ActPresent)
	if !ok {
		return
	}
	sess, err := s.live.Get(r.Context(), p.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.changeProjector(w, r, p, sess, "console")
}

// handleRemoteProjector is the same change from the phone remote (zoom
// buttons), authorised by the signed remote link.
func (s *Server) handleRemoteProjector(w http.ResponseWriter, r *http.Request, rc *remoteCtx) {
	s.changeProjector(w, r, rc.pres, rc.sess, "remote")
}

// changeProjector applies a projectorInput from the request body, saves the
// presentation and pushes it to the live session.
func (s *Server) changeProjector(w http.ResponseWriter, r *http.Request, p *model.Presentation, sess *live.Session, via string) {
	var in projectorInput
	if err := decode(w, r, 1024, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := in.apply(&p.Settings); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := model.Normalize(p); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.UpdatePresentation(r.Context(), p, 0); err != nil {
		s.fail(w, r, err)
		return
	}
	cp := *p
	sess.UpdatePresentation(&cp)
	s.audit(r.Context(), r, "", "live.projector", "presentation", p.ID, "success",
		map[string]any{"enabled": p.Settings.ProjectorMode, "scale": p.Settings.ProjectorScale, "via": via})
	writeJSON(w, http.StatusOK, sess.Snapshot())
}
