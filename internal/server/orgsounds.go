package server

import (
	"net/http"
	"strings"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
	"github.com/rom/plenum/internal/textutil"
)

// The organisation's sound library: people who may publish to the
// organisation (template.publish, like the template gallery) share their
// own uploaded audio files with a title, and everybody who may upload
// media picks them in the sound browser. Sharing makes nothing readable
// that was not already: uploads are served publicly by unguessable id.
// Only the person who shared a sound, or someone with template.manage,
// removes it from the list; the upload itself stays.

// OrgSoundKinds are the kinds of shared sounds.
var OrgSoundKinds = []string{"effect", "music"}

// MaxOrgSoundTitle limits the title of a shared sound (runes).
const MaxOrgSoundTitle = 200

type orgSoundOut struct {
	store.OrgSound
	Mine      bool `json:"mine"`
	CanRemove bool `json:"can_remove"`
}

func (s *Server) handleListOrgSounds(w http.ResponseWriter, r *http.Request) {
	u := principalFrom(r.Context()).user
	list, err := s.store.ListOrgSounds(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	rb := s.d().rbac
	manage := rb.Can(u.Role, auth.PermTemplateManage)
	publish := rb.Can(u.Role, auth.PermTemplatePublish)
	out := make([]orgSoundOut, 0, len(list))
	for _, o := range list {
		mine := o.AddedBy == u.ID
		out = append(out, orgSoundOut{OrgSound: o, Mine: mine, CanRemove: manage || (mine && publish)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"sounds": out, "can_share": publish, "kinds": OrgSoundKinds})
}

// handleShareOrgSound shares one of the caller's uploaded audio files.
func (s *Server) handleShareOrgSound(w http.ResponseWriter, r *http.Request) {
	u := principalFrom(r.Context()).user
	if !s.d().rbac.Can(u.Role, auth.PermTemplatePublish) {
		s.audit(r.Context(), r, "", "access.denied", "permission", string(auth.PermTemplatePublish), "denied", nil)
		writeErr(w, http.StatusForbidden, "forbidden", "you do not have permission to do this")
		return
	}
	var in struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Kind  string `json:"kind"`
	}
	if err := decode(w, r, 4096, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	in.ID = strings.TrimPrefix(in.ID, "/media/")
	title := textutil.Line(in.Title, MaxOrgSoundTitle)
	switch {
	case !model.ValidID(in.ID):
		s.fail(w, r, &model.ValidationError{Field: "id", Message: "choose one of your uploaded audio files"})
		return
	case title == "":
		s.fail(w, r, &model.ValidationError{Field: "title", Message: "give the sound a title"})
		return
	case in.Kind != "effect" && in.Kind != "music":
		s.fail(w, r, &model.ValidationError{Field: "kind", Message: "must be effect or music"})
		return
	}
	m, err := s.store.GetMedia(r.Context(), in.ID)
	// Only one's own uploads (administrators: any), and only audio.
	if err != nil || (m.OwnerID != u.ID && u.Role != auth.RoleAdmin) || !strings.HasPrefix(m.MIME, "audio/") {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	if n, err := s.store.CountOrgSounds(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	} else if n >= store.MaxOrgSounds {
		writeErr(w, http.StatusConflict, "limit", "the organisation's sound library is full; remove old sounds first")
		return
	}
	o := &store.OrgSound{MediaID: m.ID, Title: title, Kind: in.Kind, AddedBy: u.ID}
	if err := s.store.AddOrgSound(r.Context(), o); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "sound.share", "media", m.ID, "success", map[string]any{"title": title, "kind": in.Kind})
	writeJSON(w, http.StatusCreated, orgSoundOut{OrgSound: store.OrgSound{MediaID: m.ID, Title: title, Kind: in.Kind, AddedBy: u.ID,
		CreatedAt: o.CreatedAt, MIME: m.MIME, Size: m.Size, AddedByName: displayName(u)}, Mine: true, CanRemove: true})
}

// handleUnshareOrgSound removes a sound from the organisation's library.
func (s *Server) handleUnshareOrgSound(w http.ResponseWriter, r *http.Request) {
	u := principalFrom(r.Context()).user
	o, err := s.store.GetOrgSound(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	rb := s.d().rbac
	own := o.AddedBy == u.ID && rb.Can(u.Role, auth.PermTemplatePublish)
	if !own && !rb.Can(u.Role, auth.PermTemplateManage) {
		writeErr(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	if err := s.store.RemoveOrgSound(r.Context(), o.MediaID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), r, "", "sound.unshare", "media", o.MediaID, "success", map[string]any{"title": o.Title, "own": own})
	w.WriteHeader(http.StatusNoContent)
}
