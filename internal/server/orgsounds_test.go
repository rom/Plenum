package server

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/store"
)

type orgSoundList struct {
	Sounds []struct {
		ID          string `json:"id"`
		Title       string `json:"title"`
		Kind        string `json:"kind"`
		Mine        bool   `json:"mine"`
		CanRemove   bool   `json:"can_remove"`
		AddedByName string `json:"added_by_name"`
		MIME        string `json:"mime"`
	} `json:"sounds"`
	CanShare bool `json:"can_share"`
}

func uploadWav(t *testing.T, c *client) string {
	t.Helper()
	var up struct {
		ID string `json:"id"`
	}
	r := c.raw("POST", "/api/v1/media/audio", bytes.NewReader(wavBytes(8000, 1)), map[string]string{"Content-Type": "audio/wav"})
	r.json(t, &up)
	if r.code != 201 {
		t.Fatalf("upload %d %s", r.code, r.body)
	}
	return up.ID
}

func TestOrgSounds_ShareListRemove(t *testing.T) {
	e := newEnv(t, func(c *configT) { c.RBAC.Grants = map[string][]string{"presenter": {"template.publish"}} })
	ann := e.user("ann@example.com", auth.RolePresenter)
	bob := e.user("bob@example.com", auth.RolePresenter)
	admin := e.user("root@example.com", auth.RoleAdmin)
	id := uploadWav(t, ann)
	img := ann.raw("POST", "/api/v1/media", bytes.NewReader(pngBytes(2, 2)), map[string]string{"Content-Type": "image/png"})
	var imgUp struct {
		ID string `json:"id"`
	}
	img.json(t, &imgUp)

	var empty orgSoundList
	bob.do("GET", "/api/v1/sounds/org", nil).json(t, &empty)
	if len(empty.Sounds) != 0 || !empty.CanShare {
		t.Fatalf("empty %+v", empty)
	}
	// Only one's own audio uploads, with a title and a kind.
	for name, body := range map[string]map[string]any{
		"someone else's": {"id": id, "title": "Mine now", "kind": "effect"},
		"image":          {"id": imgUp.ID, "title": "Picture", "kind": "effect"},
		"missing":        {"id": "nonexistent1", "title": "Ghost", "kind": "effect"},
	} {
		if r := bob.do("POST", "/api/v1/sounds/org", body); r.code != 404 {
			t.Errorf("%s: %d %s", name, r.code, r.body)
		}
	}
	for name, body := range map[string]map[string]any{
		"no title": {"id": id, "title": " ", "kind": "effect"},
		"bad kind": {"id": id, "title": "Bell", "kind": "podcast"},
		"bad id":   {"id": "../etc", "title": "Bell", "kind": "music"},
	} {
		if r := ann.do("POST", "/api/v1/sounds/org", body); r.code != 400 {
			t.Errorf("%s: %d %s", name, r.code, r.body)
		}
	}
	r := ann.do("POST", "/api/v1/sounds/org", map[string]any{"id": "/media/" + id, "title": "  School bell\n", "kind": "effect"})
	if r.code != 201 || !strings.Contains(string(r.body), `"title":"School bell"`) {
		t.Fatalf("share %d %s", r.code, r.body)
	}
	if r := ann.do("POST", "/api/v1/sounds/org", map[string]any{"id": id, "title": "Again", "kind": "effect"}); r.code != 409 {
		t.Fatalf("shared twice: %d", r.code)
	}
	var list orgSoundList
	bob.do("GET", "/api/v1/sounds/org", nil).json(t, &list)
	if len(list.Sounds) != 1 || list.Sounds[0].ID != id || list.Sounds[0].Mine || list.Sounds[0].CanRemove || list.Sounds[0].MIME != "audio/wav" {
		t.Fatalf("bob's list %+v", list)
	}
	// Bob cannot remove Ann's sound; the administrator (template.manage) can.
	if r := bob.do("DELETE", "/api/v1/sounds/org/"+id, nil); r.code != 404 {
		t.Fatalf("bob removed: %d", r.code)
	}
	ann.do("GET", "/api/v1/sounds/org", nil).json(t, &list)
	if !list.Sounds[0].Mine || !list.Sounds[0].CanRemove {
		t.Fatalf("ann's list %+v", list)
	}
	if r := admin.do("DELETE", "/api/v1/sounds/org/"+id, nil); r.code != 204 {
		t.Fatalf("admin remove: %d %s", r.code, r.body)
	}
	if r := admin.do("DELETE", "/api/v1/sounds/org/"+id, nil); r.code != 404 {
		t.Fatalf("removed twice: %d", r.code)
	}
	// Ann shares again and removes her own; deleting the upload also unshares.
	ann.do("POST", "/api/v1/sounds/org", map[string]any{"id": id, "title": "Bell", "kind": "music"})
	if r := ann.do("DELETE", "/api/v1/sounds/org/"+id, nil); r.code != 204 {
		t.Fatalf("own remove: %d", r.code)
	}
	ann.do("POST", "/api/v1/sounds/org", map[string]any{"id": id, "title": "Bell", "kind": "music"})
	if r := ann.do("DELETE", "/api/v1/media/"+id, nil); r.code != 204 {
		t.Fatalf("delete media: %d", r.code)
	}
	bob.do("GET", "/api/v1/sounds/org", nil).json(t, &list)
	if len(list.Sounds) != 0 {
		t.Fatalf("deleted upload still listed %+v", list)
	}
	if e.auditCount("sound.share") != 3 || e.auditCount("sound.unshare") != 2 {
		t.Errorf("audit share %d unshare %d", e.auditCount("sound.share"), e.auditCount("sound.unshare"))
	}
}

func TestOrgSounds_SecurityNeedsPublishPermission(t *testing.T) {
	e := newEnv(t)
	pres := e.user("pres@example.com", auth.RolePresenter)
	analyst := e.user("analyst@example.com", auth.RoleAnalyst)
	id := uploadWav(t, pres)
	var list orgSoundList
	pres.do("GET", "/api/v1/sounds/org", nil).json(t, &list)
	if list.CanShare {
		t.Fatal("presenter may share without template.publish")
	}
	if r := pres.do("POST", "/api/v1/sounds/org", map[string]any{"id": id, "title": "Bell", "kind": "effect"}); r.code != 403 {
		t.Fatalf("share without permission: %d", r.code)
	}
	if e.auditCount("access.denied") == 0 {
		t.Fatal("denied share not audited")
	}
	// No media permission: no library at all.
	if r := analyst.do("GET", "/api/v1/sounds/org", nil); r.code != 403 {
		t.Fatalf("analyst list: %d", r.code)
	}
	if r := pres.do("DELETE", "/api/v1/sounds/org/nonexistent1", nil); r.code != 404 {
		t.Fatalf("missing: %d", r.code)
	}
}

func TestOrgSounds_BoundaryFull(t *testing.T) {
	e := newEnv(t, func(c *configT) { c.RBAC.Grants = map[string][]string{"presenter": {"template.publish"}} })
	ann := e.user("ann@example.com", auth.RolePresenter)
	id := uploadWav(t, ann)
	for i := 0; i < store.MaxOrgSounds; i++ {
		if err := e.st.AddOrgSound(t.Context(), &store.OrgSound{MediaID: fmt.Sprintf("full%04d", i), Title: "x", Kind: "effect", AddedBy: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	if r := ann.do("POST", "/api/v1/sounds/org", map[string]any{"id": id, "title": "Bell", "kind": "effect"}); r.code != 409 || r.errCode() != "limit" {
		t.Fatalf("full library: %d %s", r.code, r.body)
	}
}
