package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/collab"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

type versionList struct {
	Versions []presVersionView `json:"versions"`
	Revision int64             `json:"revision"`
	Limits   struct {
		Enabled  bool `json:"enabled"`
		MaxAuto  int  `json:"max_auto"`
		MaxNamed int  `json:"max_named"`
	} `json:"limits"`
}

func (c *client) versions(id string) versionList {
	c.e.t.Helper()
	r := c.do("GET", "/api/v1/presentations/"+id+"/versions", nil)
	if r.code != 200 {
		c.e.t.Fatalf("list versions: %d %s", r.code, r.body)
	}
	var out versionList
	r.json(c.e.t, &out)
	return out
}

// save replaces the document's title (a whole-document save).
func (c *client) saveTitle(id, title string) model.Presentation {
	c.e.t.Helper()
	var cur model.Presentation
	c.do("GET", "/api/v1/presentations/"+id, nil).json(c.e.t, &cur)
	cur.Title = title
	r := c.do("PUT", "/api/v1/presentations/"+id, cur)
	if r.code != 200 {
		c.e.t.Fatalf("save: %d %s", r.code, r.body)
	}
	r.json(c.e.t, &cur)
	return cur
}

// later moves the server clock past the automatic version interval.
func (e *env) later(d time.Duration) {
	at := e.srv.now().Add(d)
	e.srv.now = func() time.Time { return at }
}

func TestVersions_LogicAutomaticWhileEditing(t *testing.T) {
	e, owner, ed, p := sharedEditors(t)
	// An imported presentation starts with its imported state.
	list := owner.versions(p.ID)
	if len(list.Versions) != 1 || list.Versions[0].Revision != 1 || list.Versions[0].Reason != store.ReasonImport ||
		list.Versions[0].Kind != store.VersionAuto || list.Versions[0].Title != "Shared deck" || !list.Limits.Enabled {
		t.Fatalf("%+v", list)
	}
	// Without any version, the first save keeps the state before it.
	if err := e.st.DeleteVersion(context.Background(), p.ID, list.Versions[0].ID); err != nil {
		t.Fatal(err)
	}
	owner.saveTitle(p.ID, "One")
	list = owner.versions(p.ID)
	if len(list.Versions) != 1 || list.Versions[0].Revision != 1 || list.Versions[0].Reason != store.ReasonEdit {
		t.Fatalf("%+v", list)
	}
	// More saves within the interval add nothing.
	ed.saveTitle(p.ID, "Two")
	owner.saveTitle(p.ID, "Three")
	if n := len(owner.versions(p.ID).Versions); n != 1 {
		t.Fatalf("%d versions within the interval", n)
	}
	// After the interval the state before the next save is kept, credited
	// to whoever saved it last.
	e.later(11 * time.Minute)
	ed.saveTitle(p.ID, "Four")
	list = owner.versions(p.ID)
	if len(list.Versions) != 2 || list.Versions[0].Title != "Three" || list.Versions[0].Author != "Test" ||
		list.Versions[0].AuthorID != e.uid("owner@x.se") || list.Versions[0].Seq != 2 {
		t.Fatalf("%+v", list.Versions)
	}
	var sum collab.DiffSummary
	if err := json.Unmarshal(list.Versions[0].Summary, &sum); err != nil || !sum.Title {
		t.Fatalf("summary %s", list.Versions[0].Summary)
	}
	// A slide-level patch is a save like any other.
	e.later(11 * time.Minute)
	var cur model.Presentation
	owner.do("GET", "/api/v1/presentations/"+p.ID, nil).json(t, &cur)
	if r, _ := owner.patch(p.ID, collab.Patch{Revision: cur.Revision, Slides: []collab.SlidePatch{slideEdit(&cur, "s1", "Patched")}}); r.code != 200 {
		t.Fatalf("patch %d %s", r.code, r.body)
	}
	if n := len(owner.versions(p.ID).Versions); n != 3 {
		t.Fatalf("%d versions after a patch", n)
	}
}

func TestVersions_LogicDisabled(t *testing.T) {
	e := newEnv(t, func(c *configT) { c.Versions.Enabled = false })
	p := e.admin.createPres(collabDeck())
	e.admin.saveTitle(p.ID, "Changed")
	list := e.admin.versions(p.ID)
	if len(list.Versions) != 0 || list.Limits.Enabled {
		t.Fatalf("%+v", list)
	}
	if r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/versions", map[string]string{"name": "x"}); r.code != 409 || r.errCode() != "disabled" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if r := e.admin.control(p.ID, live.Control{Action: "start"}); r.code != 200 {
		t.Fatal(r.code)
	}
	if n := len(e.admin.versions(p.ID).Versions); n != 0 {
		t.Fatalf("%d versions with history off", n)
	}
}

func TestVersions_BoundaryNoNamed(t *testing.T) {
	e := newEnv(t, func(c *configT) { c.Versions.MaxNamed = 0 })
	p := e.admin.createPres(collabDeck())
	base := "/api/v1/presentations/" + p.ID + "/versions"
	if r := e.admin.do("POST", base, map[string]string{"name": "x"}); r.code != 409 || r.errCode() != "limit" {
		t.Fatalf("%d %s", r.code, r.body)
	}
	v := e.admin.versions(p.ID).Versions[0]
	if r := e.admin.do("PUT", base+"/"+v.ID, map[string]string{"name": "x"}); r.code != 409 || r.errCode() != "limit" {
		t.Fatalf("%d %s", r.code, r.body)
	}
}

func TestVersions_LogicNamedRenameDelete(t *testing.T) {
	e := newEnv(t, func(c *configT) { c.Versions.MaxNamed = 2 })
	p := e.admin.createPres(collabDeck())
	base := "/api/v1/presentations/" + p.ID + "/versions"
	if r := e.admin.do("POST", base, map[string]string{"name": "  "}); r.code != 400 {
		t.Fatalf("empty name %d", r.code)
	}
	if r := e.admin.do("POST", base, `{"name":"x","extra":1}`); r.code != 400 {
		t.Fatalf("unknown field %d", r.code)
	}
	r := e.admin.do("POST", base, map[string]string{"name": "Before the workshop\n" + strings.Repeat("x", 200)})
	var v presVersionView
	r.json(t, &v)
	if r.code != 201 || v.Kind != store.VersionNamed || v.Reason != store.ReasonManual || len([]rune(v.Name)) > MaxVersionName ||
		strings.Contains(v.Name, "\n") || v.Author == "" || v.Revision != p.Revision {
		t.Fatalf("%d %+v", r.code, v)
	}
	if !has(e.auditActions(p.ID), "presentation.version.create:success") {
		t.Fatal("not audited")
	}
	if r := e.admin.do("POST", base, map[string]string{"name": "Second"}); r.code != 201 {
		t.Fatalf("second %d", r.code)
	}
	if r := e.admin.do("POST", base, map[string]string{"name": "Third"}); r.code != 409 || r.errCode() != "limit" {
		t.Fatalf("limit %d %s", r.code, r.body)
	}
	// Rename.
	if r := e.admin.do("PUT", base+"/"+v.ID, map[string]string{"name": "Renamed"}); r.code != 200 {
		t.Fatalf("rename %d %s", r.code, r.body)
	}
	if r := e.admin.do("PUT", base+"/"+v.ID, map[string]string{"name": ""}); r.code != 400 {
		t.Fatalf("rename empty %d", r.code)
	}
	if r := e.admin.do("PUT", base+"/"+v.ID, `{`); r.code != 400 {
		t.Fatalf("rename bad JSON %d", r.code)
	}
	// Naming an automatic version is refused at the limit.
	e.admin.saveTitle(p.ID, "Edited")
	e.later(11 * time.Minute)
	e.admin.saveTitle(p.ID, "Edited again")
	list := e.admin.versions(p.ID)
	auto := list.Versions[0]
	if auto.Kind != store.VersionAuto {
		t.Fatalf("%+v", list.Versions)
	}
	if r := e.admin.do("PUT", base+"/"+auto.ID, map[string]string{"name": "Keep"}); r.code != 409 || r.errCode() != "limit" {
		t.Fatalf("name auto at limit %d %s", r.code, r.body)
	}
	if r := e.admin.do("DELETE", base+"/"+auto.ID, nil); r.code != 409 || r.errCode() != "automatic" {
		t.Fatalf("delete auto %d %s", r.code, r.body)
	}
	if r := e.admin.do("DELETE", base+"/"+v.ID, nil); r.code != 204 {
		t.Fatalf("delete %d", r.code)
	}
	if r := e.admin.do("DELETE", base+"/"+v.ID, nil); r.code != 404 {
		t.Fatalf("delete twice %d", r.code)
	}
	// With room again an automatic version can be named (and kept).
	r = e.admin.do("PUT", base+"/"+auto.ID, map[string]string{"name": "Keep"})
	r.json(t, &v)
	if r.code != 200 || v.Kind != store.VersionNamed || v.Name != "Keep" {
		t.Fatalf("%d %+v", r.code, v)
	}
	acts := e.auditActions(p.ID)
	if !has(acts, "presentation.version.rename:success") || !has(acts, "presentation.version.delete:success") {
		t.Fatalf("%v", acts)
	}
}

func TestVersions_SecurityRoles(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@x.se", auth.RolePresenter)
	viewer := e.user("viewer@x.se", auth.RolePresenter)
	stranger := e.user("stranger@x.se", auth.RolePresenter)
	p := owner.createPres(collabDeck())
	e.grant(p.ID, "viewer@x.se", auth.ShareViewer)
	r := owner.do("POST", "/api/v1/presentations/"+p.ID+"/versions", map[string]string{"name": "v"})
	var v presVersionView
	r.json(t, &v)
	base := "/api/v1/presentations/" + p.ID + "/versions"
	// Viewers may look, not change.
	if n := len(viewer.versions(p.ID).Versions); n != 2 {
		t.Fatalf("viewer sees %d", n)
	}
	for _, path := range []string{base + "/" + v.ID, base + "/" + v.ID + "/compare"} {
		if r := viewer.do("GET", path, nil); r.code != 200 {
			t.Fatalf("viewer GET %s: %d", path, r.code)
		}
	}
	for _, c := range []struct{ method, path string }{
		{"POST", base}, {"PUT", base + "/" + v.ID}, {"DELETE", base + "/" + v.ID}, {"POST", base + "/" + v.ID + "/restore"},
	} {
		if r := viewer.do(c.method, c.path, map[string]string{"name": "x"}); r.code != 404 {
			t.Fatalf("viewer %s %s: %d", c.method, c.path, r.code)
		}
	}
	// Strangers see nothing.
	for _, path := range []string{base, base + "/" + v.ID, base + "/" + v.ID + "/compare"} {
		if r := stranger.do("GET", path, nil); r.code != 404 {
			t.Fatalf("stranger GET %s: %d", path, r.code)
		}
	}
	// A version id of another presentation is not found here.
	q := owner.createPres(collabDeck())
	if r := owner.do("GET", "/api/v1/presentations/"+q.ID+"/versions/"+v.ID, nil); r.code != 404 {
		t.Fatalf("cross presentation %d", r.code)
	}
	if r := owner.do("GET", base+"/not*valid", nil); r.code != 404 {
		t.Fatalf("invalid id %d", r.code)
	}
	if r := owner.do("GET", base+"/"+v.ID+"/compare?with=bad*id", nil); r.code != 404 {
		t.Fatalf("invalid other %d", r.code)
	}
	if r := owner.do("GET", base+"/"+v.ID+"/compare?with="+model.NewID(), nil); r.code != 404 {
		t.Fatalf("missing other %d", r.code)
	}
}

func TestVersions_LogicGetCompareRestore(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(collabDeck())
	base := "/api/v1/presentations/" + p.ID + "/versions"
	r := e.admin.do("POST", base, map[string]string{"name": "Original"})
	var orig presVersionView
	r.json(t, &orig)
	// Change the deck: drop a slide, edit one, retitle.
	var cur model.Presentation
	e.admin.do("GET", "/api/v1/presentations/"+p.ID, nil).json(t, &cur)
	cur.Slides = cur.Slides[1:]
	cur.Slides[0].Title = "Two edited"
	cur.Title = "Edited deck"
	if r := e.admin.do("PUT", "/api/v1/presentations/"+p.ID, cur); r.code != 200 {
		t.Fatal(r.code)
	}
	e.admin.do("GET", "/api/v1/presentations/"+p.ID, nil).json(t, &cur)
	// Get.
	var got struct {
		Version      presVersionView    `json:"version"`
		Presentation model.Presentation `json:"presentation"`
	}
	e.admin.do("GET", base+"/"+orig.ID, nil).json(t, &got)
	if got.Version.Name != "Original" || len(got.Presentation.Slides) != 3 || got.Presentation.Title != "Shared deck" {
		t.Fatalf("%+v", got)
	}
	// Compare with the current document.
	var d collab.Diff
	e.admin.do("GET", base+"/"+orig.ID+"/compare", nil).json(t, &d)
	if d.Summary.Removed != 1 || d.Summary.Changed != 1 || !d.Summary.Title || d.NewTitle != "Edited deck" {
		t.Fatalf("%+v", d)
	}
	// Compare with another version (itself: nothing differs).
	e.admin.do("GET", base+"/"+orig.ID+"/compare?with="+orig.ID, nil).json(t, &d)
	if d.Summary.Any() {
		t.Fatalf("%+v", d)
	}
	// Restore based on an old revision: stale.
	r = e.admin.do("POST", base+"/"+orig.ID+"/restore", map[string]any{"revision": cur.Revision - 1})
	if r.code != 409 || r.errCode() != "stale" {
		t.Fatalf("stale %d %s", r.code, r.body)
	}
	r = e.admin.do("POST", base+"/"+orig.ID+"/restore", map[string]any{"revision": cur.Revision})
	var res struct {
		Presentation model.Presentation `json:"presentation"`
	}
	r.json(t, &res)
	if r.code != 200 || len(res.Presentation.Slides) != 3 || res.Presentation.Title != "Shared deck" || res.Presentation.Revision != cur.Revision+1 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// The state before the restore was kept first.
	list := e.admin.versions(p.ID)
	if v := list.Versions[0]; v.Reason != store.ReasonBeforeRestore || v.Title != "Edited deck" || v.Revision != cur.Revision {
		t.Fatalf("no version before the restore: %+v", list.Versions)
	}
	if !has(e.auditActions(p.ID), "presentation.version.restore:success") {
		t.Fatal("restore not audited")
	}
	// While live: refused unless confirmed.
	if r := e.admin.control(p.ID, live.Control{Action: "start"}); r.code != 200 {
		t.Fatal(r.code)
	}
	if v := e.admin.versions(p.ID).Versions[0]; v.Reason != store.ReasonSession || v.Slides != 3 {
		t.Fatalf("session start not kept: %+v", v)
	}
	before := list.Versions[0]
	r = e.admin.do("POST", base+"/"+before.ID+"/restore", map[string]any{})
	if r.code != 409 || r.errCode() != "live" {
		t.Fatalf("live %d %s", r.code, r.body)
	}
	r = e.admin.do("POST", base+"/"+before.ID+"/restore", map[string]any{"while_live": true})
	if r.code != 200 {
		t.Fatalf("%d %s", r.code, r.body)
	}
	// The live session got the restored deck.
	if sess := e.lm.Loaded(p.ID); sess == nil || len(sess.SlideList()) != 2 {
		t.Fatal("live session not updated")
	}
	if r := e.admin.do("POST", base+"/"+orig.ID+"/restore", `{"bad":1}`); r.code != 400 {
		t.Fatalf("bad body %d", r.code)
	}
}

func TestVersions_NegativeRestoreInvalid(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(collabDeck())
	v := &store.Version{ID: model.NewID(), Kind: store.VersionNamed, Reason: store.ReasonManual, Name: "Broken"}
	bad := collab.Clone(p)
	bad.Settings.Next = &model.ChainNext{Presentation: p.ID}
	if err := e.st.AddVersion(context.Background(), v, bad, store.VersionLimits{}); err != nil {
		t.Fatal(err)
	}
	r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/versions/"+v.ID+"/restore", map[string]any{})
	if r.code != 400 {
		t.Fatalf("a version that links to itself restored: %d %s", r.code, r.body)
	}
}

func TestVersions_LogicOccasions(t *testing.T) {
	e := newEnv(t)
	// Import.
	r := e.admin.raw("POST", "/api/v1/presentations/import", strings.NewReader(`{"title":"Imported","slides":[{"type":"content","title":"Hi"}]}`),
		map[string]string{"Content-Type": "application/json"})
	var p model.Presentation
	r.json(t, &p)
	if r.code != 201 {
		t.Fatalf("import %d %s", r.code, r.body)
	}
	list := e.admin.versions(p.ID)
	if len(list.Versions) != 1 || list.Versions[0].Reason != store.ReasonImport {
		t.Fatalf("%+v", list.Versions)
	}
	// Session start: the same revision is not kept twice.
	e.admin.control(p.ID, live.Control{Action: "start"})
	if n := len(e.admin.versions(p.ID).Versions); n != 1 {
		t.Fatalf("%d", n)
	}
	e.admin.saveTitle(p.ID, "Changed")
	e.admin.control(p.ID, live.Control{Action: "stop"})
	e.admin.control(p.ID, live.Control{Action: "start"})
	list = e.admin.versions(p.ID)
	if list.Versions[0].Reason != store.ReasonSession || list.Versions[0].Title != "Changed" {
		t.Fatalf("%+v", list.Versions)
	}
	// Publishing as a template.
	e.admin.saveTitle(p.ID, "Published")
	if r := e.admin.publish(p.ID, map[string]any{"category": "quiz"}); r.code != 201 {
		t.Fatalf("publish %d %s", r.code, r.body)
	}
	list = e.admin.versions(p.ID)
	if list.Versions[0].Reason != store.ReasonTemplate || list.Versions[0].Title != "Published" {
		t.Fatalf("%+v", list.Versions)
	}
}

func TestLastEditor_Logic(t *testing.T) {
	if lastEditor(&model.Presentation{}) != "" {
		t.Fatal("no stamps")
	}
	p := &model.Presentation{Collab: &model.CollabMeta{Settings: model.Stamp{Rev: 2, By: "a"}, Order: model.Stamp{Rev: 3, By: "b"},
		Slides: map[string]model.Stamp{"s1": {Rev: 5, By: "c"}, "s2": {Rev: 4, By: "d"}}}}
	if got := lastEditor(p); got != "c" {
		t.Fatalf("%q", got)
	}
	p.Collab.Slides = nil
	if got := lastEditor(p); got != "b" {
		t.Fatalf("%q", got)
	}
}

func TestViewPresVersion_EdgeAuthorName(t *testing.T) {
	if v := viewPresVersion(store.Version{AuthorEmail: "ada@example.com"}); v.Author != "ada" {
		t.Fatalf("%q", v.Author)
	}
	if v := viewPresVersion(store.Version{AuthorEmail: "odd"}); v.Author != "odd" {
		t.Fatalf("%q", v.Author)
	}
	if v := viewPresVersion(store.Version{AuthorName: " Ada ", AuthorEmail: "x@y"}); v.Author != "Ada" {
		t.Fatalf("%q", v.Author)
	}
}

func TestVersions_ResilienceStoreFaults(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(collabDeck())
	base := "/api/v1/presentations/" + p.ID + "/versions"
	r := e.admin.do("POST", base, map[string]string{"name": "Kept"})
	var v presVersionView
	r.json(t, &v)
	e.sqlExec(failTrigger("vi", "INSERT", "presentation_versions"), failTrigger("vu", "UPDATE", "presentation_versions"),
		failTrigger("vd", "DELETE", "presentation_versions"))
	expect5xx(t, "create", e.admin.do("POST", base, map[string]string{"name": "x"}))
	expect5xx(t, "rename", e.admin.do("PUT", base+"/"+v.ID, map[string]string{"name": "x"}))
	expect5xx(t, "delete", e.admin.do("DELETE", base+"/"+v.ID, nil))
	// No restore without keeping the current state first.
	e.admin.saveTitle(p.ID, "Changed")
	expect5xx(t, "restore", e.admin.do("POST", base+"/"+v.ID+"/restore", map[string]any{}))
	var cur model.Presentation
	e.admin.do("GET", "/api/v1/presentations/"+p.ID, nil).json(t, &cur)
	if cur.Title != "Changed" {
		t.Fatalf("restored without a backup: %q", cur.Title)
	}
	// Saves, session starts and imports go on when the history fails.
	e.later(11 * time.Minute)
	e.admin.saveTitle(p.ID, "Changed again")
	if r := e.admin.control(p.ID, live.Control{Action: "start"}); r.code != 200 {
		t.Fatalf("start %d", r.code)
	}
	if !strings.Contains(e.logText(), "version snapshot failed") || !strings.Contains(e.logText(), "automatic version failed") {
		t.Fatal("history failures not logged")
	}
	e.sqlExec("DROP TABLE presentation_versions")
	expect5xx(t, "list", e.admin.do("GET", base, nil))
	e.later(11 * time.Minute)
	e.admin.saveTitle(p.ID, "Third")
	if !strings.Contains(e.logText(), "version lookup failed") {
		t.Fatal("lookup failure not logged")
	}
}

type slideHistoryResp struct {
	SlideID string        `json:"slide_id"`
	Current bool          `json:"current"`
	Changes []slideChange `json:"changes"`
}

func TestSlideHistory_Logic(t *testing.T) {
	e := newEnv(t)
	viewer := e.user("viewer@x.se", auth.RolePresenter)
	stranger := e.user("stranger@x.se", auth.RolePresenter)
	p := e.admin.createPres(collabDeck())
	e.grant(p.ID, "viewer@x.se", auth.ShareViewer)
	vpath := "/api/v1/presentations/" + p.ID + "/versions"
	var cur model.Presentation
	e.admin.do("GET", "/api/v1/presentations/"+p.ID, nil).json(t, &cur)
	s2 := cur.Slides[1].ID
	// v2: slide two changed; v3: deleted; v4: back again.
	cur.Slides[1].Title = "Two, edited"
	e.admin.do("PUT", "/api/v1/presentations/"+p.ID, cur).json(t, &cur)
	e.admin.do("POST", vpath, map[string]string{"name": "Edited"})
	two := cur.Slides[1]
	cur.Slides = append(cur.Slides[:1], cur.Slides[2:]...)
	e.admin.do("PUT", "/api/v1/presentations/"+p.ID, cur).json(t, &cur)
	e.admin.do("POST", vpath, map[string]string{"name": "Deleted"})
	// A version without the slide that follows another without it adds
	// nothing to its history.
	e.admin.saveTitle(p.ID, "Retitled")
	e.admin.do("POST", vpath, map[string]string{"name": "Retitled"})
	path := "/api/v1/presentations/" + p.ID + "/slides/" + s2 + "/history"
	var h slideHistoryResp
	viewer.do("GET", path, nil).json(t, &h)
	if h.SlideID != s2 || h.Current || len(h.Changes) != 3 {
		t.Fatalf("%+v", h)
	}
	if c := h.Changes[0]; c.Kind != collab.DiffRemoved || c.Version.Name != "Deleted" || c.Slide.Title != "Two, edited" || c.Position != 2 || c.After != cur.Slides[0].ID {
		t.Fatalf("removed %+v", c)
	}
	if c := h.Changes[1]; c.Kind != collab.DiffChanged || c.Version.Name != "Edited" || c.Slide.Title != "Two, edited" {
		t.Fatalf("changed %+v", c)
	}
	if c := h.Changes[2]; c.Kind != collab.DiffAdded || c.Version.Reason != store.ReasonImport || c.Slide.Title != "Two" || c.Position != 2 {
		t.Fatalf("added %+v", c)
	}
	// Put it back: it is current, and its return counts as added.
	e.admin.do("GET", "/api/v1/presentations/"+p.ID, nil).json(t, &cur)
	cur.Slides = append(cur.Slides, two)
	e.admin.do("PUT", "/api/v1/presentations/"+p.ID, cur)
	e.admin.do("POST", vpath, map[string]string{"name": "Back"})
	e.admin.do("GET", path, nil).json(t, &h)
	if !h.Current || len(h.Changes) != 4 || h.Changes[0].Kind != collab.DiffAdded || h.Changes[0].Position != 3 {
		t.Fatalf("%+v", h)
	}
	// Unknown slides have no history; bad ids and strangers get 404.
	e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/slides/"+model.NewID()+"/history", nil).json(t, &h)
	if len(h.Changes) != 0 || h.Current {
		t.Fatalf("%+v", h)
	}
	if r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/slides/bad*id/history", nil); r.code != 404 {
		t.Fatalf("bad id %d", r.code)
	}
	if r := stranger.do("GET", path, nil); r.code != 404 {
		t.Fatalf("stranger %d", r.code)
	}
	e.sqlExec("DROP TABLE presentation_versions")
	expect5xx(t, "history", e.admin.do("GET", path, nil))
}
