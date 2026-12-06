package server

import (
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/store"
)

func TestFolders_Color(t *testing.T) {
	e := newEnv(t)
	u := e.user("p@example.com", auth.RolePresenter)
	r := u.do("POST", "/api/v1/folders", map[string]any{"name": "Kurser", "color": "teal"})
	if r.code != 201 {
		t.Fatalf("create: %d %s", r.code, r.body)
	}
	var f store.Folder
	r.json(t, &f)
	if f.Color != "teal" {
		t.Fatalf("color = %q", f.Color)
	}
	for _, bad := range []any{"Teal", "#ff0000", "chartreuse", 3} {
		if r := u.do("POST", "/api/v1/folders", map[string]any{"name": "X", "color": bad}); r.code != 400 {
			t.Fatalf("create with %v: %d %s", bad, r.code, r.body)
		}
		if r := u.do("PUT", "/api/v1/folders/"+f.ID, map[string]any{"name": "Kurser", "color": bad}); r.code != 400 {
			t.Fatalf("update with %v: %d %s", bad, r.code, r.body)
		}
	}
	// Renaming without a colour keeps it; "" removes it.
	if r := u.do("PUT", "/api/v1/folders/"+f.ID, map[string]any{"name": "Arkiv"}); r.code != 200 {
		t.Fatalf("rename: %d %s", r.code, r.body)
	}
	var list []store.Folder
	u.do("GET", "/api/v1/folders", nil).json(t, &list)
	if len(list) != 1 || list[0].Name != "Arkiv" || list[0].Color != "teal" {
		t.Fatalf("list = %+v", list)
	}
	if r := u.do("PUT", "/api/v1/folders/"+f.ID, map[string]any{"name": "Arkiv", "color": ""}); r.code != 200 {
		t.Fatalf("clear: %d %s", r.code, r.body)
	}
	u.do("GET", "/api/v1/folders", nil).json(t, &list)
	if list[0].Color != "" {
		t.Fatalf("not cleared: %+v", list)
	}
}

func TestDashboard_SharedAndRunCounts(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@example.com", auth.RolePresenter)
	other := e.user("other@example.com", auth.RolePresenter)
	e.user("third@example.com", auth.RolePresenter)
	shared, plain := owner.createPres(simpleDeck("Shared")), owner.createPres(simpleDeck("Plain"))
	for _, email := range []string{"other@example.com", "third@example.com"} {
		if r := owner.do("POST", "/api/v1/presentations/"+shared.ID+"/access", map[string]any{"email": email, "role": "viewer"}); r.code/100 != 2 {
			t.Fatalf("share: %d %s", r.code, r.body)
		}
	}
	// Two runs: start, stop and start again resumes the first; a new
	// session after "reset all" is the second.
	mustControl(t, owner, plain.ID, "start")
	mustControl(t, owner, plain.ID, "stop")
	mustControl(t, owner, plain.ID, "start")
	mustControl(t, owner, plain.ID, "reset_all")
	mustControl(t, owner, plain.ID, "stop")
	byTitle := map[string]presSummary{}
	for _, p := range owner.list("") {
		byTitle[p.Title] = p
	}
	if p := byTitle["Shared"]; p.SharedUsers != 2 || p.SharedGroups != 0 || p.Runs != 0 {
		t.Fatalf("shared = %+v", p)
	}
	if p := byTitle["Plain"]; p.SharedUsers != 0 || p.Runs != 2 {
		t.Fatalf("plain = %+v", p)
	}
	// Admins listing everything see the share counts too.
	for _, p := range e.admin.list("?scope=all") {
		if p.ID == shared.ID && p.SharedUsers != 2 {
			t.Fatalf("admin view = %+v", p)
		}
	}
	// A recipient sees the run count and their own folder, but not who
	// else it is shared with.
	f := other.mkFolder("Från andra")
	if r := other.do("PUT", "/api/v1/presentations/"+shared.ID+"/folder", map[string]string{"folder_id": f.ID}); r.code != 200 {
		t.Fatalf("file: %d %s", r.code, r.body)
	}
	got := other.list("?scope=shared")
	if len(got) != 1 || got[0].SharedUsers != 0 || got[0].Access != "viewer" || got[0].FolderID != f.ID {
		t.Fatalf("recipient view = %+v", got)
	}
}
