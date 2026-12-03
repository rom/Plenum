package server

import (
	"fmt"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func simpleDeck(title string) *model.Presentation {
	return &model.Presentation{Title: title, Slides: []model.Slide{{Type: model.WordCloud, Title: "Words"}}}
}

func (c *client) mkFolder(name string) store.Folder {
	c.e.t.Helper()
	r := c.do("POST", "/api/v1/folders", map[string]string{"name": name})
	if r.code != 201 {
		c.e.t.Fatalf("create folder %q: %d %s", name, r.code, r.body)
	}
	var f store.Folder
	r.json(c.e.t, &f)
	return f
}

func (c *client) list(query string) []presSummary {
	c.e.t.Helper()
	r := c.do("GET", "/api/v1/presentations"+query, nil)
	if r.code != 200 {
		c.e.t.Fatalf("list %s: %d %s", query, r.code, r.body)
	}
	var out []presSummary
	r.json(c.e.t, &out)
	return out
}

func titles(l []presSummary) string {
	var out []string
	for _, p := range l {
		out = append(out, p.Title)
	}
	return strings.Join(out, ",")
}

func TestFolders_LogicFileFilterAndSearch(t *testing.T) {
	e := newEnv(t)
	u := e.user("p@example.com", auth.RolePresenter)
	a, b, c := u.createPres(simpleDeck("Alpha")), u.createPres(simpleDeck("Beta")), u.createPres(simpleDeck("Gamma"))
	f := u.mkFolder("  Kurser   2026 ")
	if f.Name != "Kurser 2026" {
		t.Fatalf("name not normalised: %q", f.Name)
	}
	if r := u.do("PUT", "/api/v1/presentations/"+a.ID+"/folder", map[string]string{"folder_id": f.ID}); r.code != 200 {
		t.Fatalf("move: %d %s", r.code, r.body)
	}
	u.do("PUT", "/api/v1/presentations/"+b.ID+"/folder", map[string]string{"folder_id": f.ID})
	if r := u.do("PUT", "/api/v1/presentations/"+b.ID+"/tags", map[string]any{"tags": []string{" Workshop ", "HR", "hr", "Möte"}}); r.code != 200 {
		t.Fatalf("tags: %d %s", r.code, r.body)
	} else {
		var out struct{ Tags []string }
		r.json(t, &out)
		if strings.Join(out.Tags, ",") != "hr,möte,workshop" {
			t.Fatalf("normalised tags = %v", out.Tags)
		}
	}
	u.do("PUT", "/api/v1/presentations/"+c.ID+"/tags", map[string]any{"tags": []string{"hr"}})

	all := u.list("")
	if len(all) != 3 {
		t.Fatalf("list = %s", titles(all))
	}
	for _, p := range all {
		if p.Tags == nil {
			t.Fatal("tags must be an array, never null")
		}
	}
	cases := map[string]string{
		"?folder=" + f.ID:                       "Alpha,Beta",
		"?folder=none":                          "Gamma",
		"?tag=HR":                               "Beta,Gamma",
		"?tag=hr&folder=" + f.ID:                "Beta",
		"?q=alp":                                "Alpha",
		"?q=WORKSHOP":                           "Beta",
		"?q=" + url.QueryEscape(a.Code[:3]+" "): titlesWithCode(all, a.Code[:3]),
		"?folder=" + model.NewID():              "",
		"?tag=nothing":                          "",
	}
	for q, want := range cases {
		if got := titles(sortByTitle(u.list(q))); got != want {
			t.Errorf("%s = %q want %q", q, got, want)
		}
	}
	var folders []store.Folder
	u.do("GET", "/api/v1/folders", nil).json(t, &folders)
	if len(folders) != 1 || folders[0].Count != 2 {
		t.Fatalf("folders = %+v", folders)
	}
	var tags []tagCount
	u.do("GET", "/api/v1/tags", nil).json(t, &tags)
	if fmt.Sprint(tags) != "[{hr 2} {möte 1} {workshop 1}]" {
		t.Fatalf("tags = %v", tags)
	}
	// Unfile, rename, delete.
	if r := u.do("PUT", "/api/v1/presentations/"+a.ID+"/folder", map[string]string{"folder_id": ""}); r.code != 200 {
		t.Fatal(r.code)
	}
	if r := u.do("PUT", "/api/v1/folders/"+f.ID, map[string]string{"name": "Arkiv"}); r.code != 200 {
		t.Fatalf("rename: %d %s", r.code, r.body)
	}
	if r := u.do("DELETE", "/api/v1/folders/"+f.ID, nil); r.code != 204 {
		t.Fatalf("delete: %d", r.code)
	}
	if got := titles(sortByTitle(u.list("?folder=none"))); got != "Alpha,Beta,Gamma" {
		t.Fatalf("after delete = %s", got)
	}
}

func titlesWithCode(l []presSummary, prefix string) string {
	var out []presSummary
	for _, p := range l {
		if strings.Contains(p.Code, prefix) {
			out = append(out, p)
		}
	}
	return titles(sortByTitle(out))
}

func sortByTitle(l []presSummary) []presSummary {
	out := append([]presSummary(nil), l...)
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j].Title < out[i].Title {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func TestFolders_SecurityOwnerOnly(t *testing.T) {
	e := newEnv(t)
	alice := e.user("alice@example.com", auth.RolePresenter)
	bob := e.user("bob@example.com", auth.RolePresenter)
	analyst := e.user("an@example.com", auth.RoleAnalyst)
	ap := alice.createPres(simpleDeck("Alice deck"))
	af := alice.mkFolder("Private")
	bf := bob.mkFolder("Bob's")

	// Bob can neither see, rename nor delete Alice's folder (404, not 403).
	var bobs []store.Folder
	bob.do("GET", "/api/v1/folders", nil).json(t, &bobs)
	if len(bobs) != 1 || bobs[0].ID != bf.ID {
		t.Fatalf("bob sees %+v", bobs)
	}
	if r := bob.do("PUT", "/api/v1/folders/"+af.ID, map[string]string{"name": "x"}); r.code != 404 {
		t.Fatalf("foreign rename: %d", r.code)
	}
	if r := bob.do("DELETE", "/api/v1/folders/"+af.ID, nil); r.code != 404 {
		t.Fatalf("foreign delete: %d", r.code)
	}
	// Bob cannot file or tag Alice's presentation.
	if r := bob.do("PUT", "/api/v1/presentations/"+ap.ID+"/folder", map[string]string{"folder_id": bf.ID}); r.code != 404 {
		t.Fatalf("foreign presentation move: %d", r.code)
	}
	if r := bob.do("PUT", "/api/v1/presentations/"+ap.ID+"/tags", map[string]any{"tags": []string{"x"}}); r.code != 404 {
		t.Fatalf("foreign tags: %d", r.code)
	}
	// Alice cannot file into Bob's folder.
	if r := alice.do("PUT", "/api/v1/presentations/"+ap.ID+"/folder", map[string]string{"folder_id": bf.ID}); r.code != 400 || r.errCode() != "invalid" {
		t.Fatalf("file into foreign folder: %d %s", r.code, r.body)
	}
	// Bob's tag list never includes Alice's tags.
	alice.do("PUT", "/api/v1/presentations/"+ap.ID+"/tags", map[string]any{"tags": []string{"secret"}})
	if r := bob.do("GET", "/api/v1/tags?scope=all", nil); strings.Contains(string(r.body), "secret") {
		t.Fatal("tag leaked to another presenter")
	}
	// Admins see every presentation (scope=all) and its tags, with their own folders only.
	adminList := e.admin.list("?scope=all&tag=secret")
	if len(adminList) != 1 || adminList[0].FolderID != "" {
		t.Fatalf("admin list = %+v", adminList)
	}
	adf := e.admin.mkFolder("Review")
	if r := e.admin.do("PUT", "/api/v1/presentations/"+ap.ID+"/folder", map[string]string{"folder_id": adf.ID}); r.code != 200 {
		t.Fatalf("admin files: %d", r.code)
	}
	if l := alice.list(""); l[0].FolderID != "" {
		t.Fatal("admin's filing changed alice's view")
	}
	// Analysts read any presentation: they may file it in their own folder but not tag it.
	anf := analyst.mkFolder("Reading")
	if r := analyst.do("PUT", "/api/v1/presentations/"+ap.ID+"/folder", map[string]string{"folder_id": anf.ID}); r.code != 200 {
		t.Fatalf("analyst files: %d", r.code)
	}
	if r := analyst.do("PUT", "/api/v1/presentations/"+ap.ID+"/tags", map[string]any{"tags": []string{"x"}}); r.code != 404 {
		t.Fatalf("analyst tags: %d", r.code)
	}
	// Anonymous and CSRF-less requests are refused.
	anon := e.client()
	for _, req := range []struct{ m, p string }{{"GET", "/api/v1/folders"}, {"POST", "/api/v1/folders"}, {"GET", "/api/v1/tags"},
		{"PUT", "/api/v1/folders/" + af.ID}, {"DELETE", "/api/v1/folders/" + af.ID}, {"PUT", "/api/v1/presentations/" + ap.ID + "/tags"}} {
		if r := anon.do(req.m, req.p, map[string]string{}); r.code != 401 {
			t.Errorf("anonymous %s %s: %d", req.m, req.p, r.code)
		}
	}
	noCSRF := *alice
	noCSRF.csrf = ""
	if r := noCSRF.do("POST", "/api/v1/folders", map[string]string{"name": "x"}); r.code != 403 {
		t.Fatalf("missing CSRF: %d", r.code)
	}
}

func TestFolders_NegativeValidation(t *testing.T) {
	e := newEnv(t)
	u := e.user("v@example.com", auth.RolePresenter)
	p := u.createPres(simpleDeck("Deck"))
	f := u.mkFolder("Möten")
	bad := []struct {
		method, path string
		body         any
		code         int
		errCode      string
	}{
		{"POST", "/api/v1/folders", map[string]string{"name": ""}, 400, "invalid"},
		{"POST", "/api/v1/folders", map[string]string{"name": " ​\t "}, 400, "invalid"},
		{"POST", "/api/v1/folders", map[string]string{"name": strings.Repeat("ä", model.MaxFolderNameRunes+1)}, 400, "invalid"},
		{"POST", "/api/v1/folders", map[string]string{"name": "MÖTEN"}, 409, "conflict"},
		{"POST", "/api/v1/folders", `{"name":`, 400, "bad_request"},
		{"POST", "/api/v1/folders", `{"name":"x","parent":"y"}`, 400, "bad_request"},
		{"POST", "/api/v1/folders", `{"name":42}`, 400, "bad_request"},
		{"POST", "/api/v1/folders", `{"name":"a"} {"name":"b"}`, 400, "bad_request"},
		{"POST", "/api/v1/folders", `{"name":"` + strings.Repeat("x", 5000) + `"}`, 413, "too_large"},
		{"PUT", "/api/v1/folders/" + f.ID, map[string]string{"name": ""}, 400, "invalid"},
		{"PUT", "/api/v1/folders/bad*id", map[string]string{"name": "x"}, 404, "not_found"},
		{"DELETE", "/api/v1/folders/" + model.NewID(), nil, 404, "not_found"},
		{"PUT", "/api/v1/presentations/" + p.ID + "/folder", map[string]string{"folder_id": "../etc"}, 400, "invalid"},
		{"PUT", "/api/v1/presentations/" + p.ID + "/folder", map[string]string{"folder_id": model.NewID()}, 400, "invalid"},
		{"PUT", "/api/v1/presentations/" + p.ID + "/folder", `{"folder_id":null,"x":1}`, 400, "bad_request"},
		{"PUT", "/api/v1/presentations/" + p.ID + "/tags", map[string]any{"tags": []string{"=cmd|calc"}}, 400, "invalid"},
		{"PUT", "/api/v1/presentations/" + p.ID + "/tags", map[string]any{"tags": []string{"a<script>b"}}, 400, "invalid"},
		{"PUT", "/api/v1/presentations/" + p.ID + "/tags", map[string]any{"tags": []string{"  "}}, 400, "invalid"},
		{"PUT", "/api/v1/presentations/" + p.ID + "/tags", map[string]any{"tags": []string{strings.Repeat("a", model.MaxTagRunes+1)}}, 400, "invalid"},
		{"PUT", "/api/v1/presentations/" + p.ID + "/tags", map[string]any{"tags": []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k"}}, 400, "invalid"},
		{"PUT", "/api/v1/presentations/" + p.ID + "/tags", `{"tags":"hr"}`, 400, "bad_request"},
		{"PUT", "/api/v1/presentations/" + model.NewID() + "/tags", map[string]any{"tags": []string{}}, 404, "not_found"},
	}
	for _, c := range bad {
		r := u.do(c.method, c.path, c.body)
		if r.code != c.code || r.errCode() != c.errCode {
			t.Errorf("%s %s %v: %d %s", c.method, c.path, c.body, r.code, r.body)
		}
	}
	for _, q := range []string{"?folder=bad*id", "?tag=" + url.QueryEscape("a<b>c"), "?tag=" + strings.Repeat("x", 40)} {
		if r := u.do("GET", "/api/v1/presentations"+q, nil); r.code != 400 {
			t.Errorf("list %s: %d", q, r.code)
		}
	}
}

func TestFolders_BoundaryLimits(t *testing.T) {
	e := newEnv(t)
	u := e.user("b@example.com", auth.RolePresenter)
	p := u.createPres(simpleDeck("Deck"))
	u.mkFolder(strings.Repeat("ö", model.MaxFolderNameRunes))
	for i := 1; i < model.MaxFolders; i++ {
		u.mkFolder(fmt.Sprintf("F%03d", i))
	}
	if r := u.do("POST", "/api/v1/folders", map[string]string{"name": "one too many"}); r.code != 409 || r.errCode() != "limit" {
		t.Fatalf("folder limit: %d %s", r.code, r.body)
	}
	ten := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"}
	if r := u.do("PUT", "/api/v1/presentations/"+p.ID+"/tags", map[string]any{"tags": append(ten, "A", "b ")}); r.code != 200 {
		t.Fatalf("10 tags (duplicates folded): %d %s", r.code, r.body)
	}
	if r := u.do("PUT", "/api/v1/presentations/"+p.ID+"/tags", map[string]any{"tags": []string{strings.Repeat("å", model.MaxTagRunes)}}); r.code != 200 {
		t.Fatalf("32-rune tag: %d %s", r.code, r.body)
	}
	if r := u.do("PUT", "/api/v1/presentations/"+p.ID+"/tags", map[string]any{"tags": []string{}}); r.code != 200 {
		t.Fatalf("clear tags: %d", r.code)
	}
}

func TestFolders_LogicDuplicateAndDeleteCascade(t *testing.T) {
	e := newEnv(t)
	u := e.user("d@example.com", auth.RolePresenter)
	p := u.createPres(simpleDeck("Original"))
	f := u.mkFolder("Team")
	u.do("PUT", "/api/v1/presentations/"+p.ID+"/folder", map[string]string{"folder_id": f.ID})
	u.do("PUT", "/api/v1/presentations/"+p.ID+"/tags", map[string]any{"tags": []string{"kick-off", "q1"}})
	var dup model.Presentation
	u.do("POST", "/api/v1/presentations/"+p.ID+"/duplicate", nil).json(t, &dup)
	l := u.list("?folder=" + f.ID + "&tag=q1")
	if len(l) != 2 {
		t.Fatalf("duplicate not filed and tagged: %s", titles(l))
	}
	u.do("DELETE", "/api/v1/presentations/"+p.ID, nil)
	var folders []store.Folder
	u.do("GET", "/api/v1/folders", nil).json(t, &folders)
	if folders[0].Count != 1 {
		t.Fatalf("count after delete = %d", folders[0].Count)
	}
}

func TestFolders_ConcurrencyTagAndMove(t *testing.T) {
	e := newEnv(t)
	u := e.user("c@example.com", auth.RolePresenter)
	p := u.createPres(simpleDeck("Deck"))
	f1, f2 := u.mkFolder("One"), u.mkFolder("Two")
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			fid := f1.ID
			if i%2 == 0 {
				fid = f2.ID
			}
			u.do("PUT", "/api/v1/presentations/"+p.ID+"/folder", map[string]string{"folder_id": fid})
			u.do("PUT", "/api/v1/presentations/"+p.ID+"/tags", map[string]any{"tags": []string{fmt.Sprintf("t%d", i%3), "common"}})
		}(i)
	}
	wg.Wait()
	l := u.list("")
	if len(l) != 1 || (l[0].FolderID != f1.ID && l[0].FolderID != f2.ID) || len(l[0].Tags) != 2 {
		t.Fatalf("after concurrent edits = %+v", l)
	}
}

func TestFolders_ResilienceDatabaseErrors(t *testing.T) {
	e := newEnv(t)
	u := e.user("r@example.com", auth.RolePresenter)
	p := u.createPres(simpleDeck("Deck"))
	f := u.mkFolder("F")
	e.sqlExec("DROP TABLE presentation_tags")
	for name, r := range map[string]resp{
		"list":      u.do("GET", "/api/v1/presentations", nil),
		"tags":      u.do("GET", "/api/v1/tags", nil),
		"set tags":  u.do("PUT", "/api/v1/presentations/"+p.ID+"/tags", map[string]any{"tags": []string{"x"}}),
		"duplicate": u.do("POST", "/api/v1/presentations/"+p.ID+"/duplicate", nil),
	} {
		expect5xx(t, name, r)
	}
	e.sqlExec("DROP TABLE presentation_folders")
	for name, r := range map[string]resp{
		"folders": u.do("GET", "/api/v1/folders", nil),
		"move":    u.do("PUT", "/api/v1/presentations/"+p.ID+"/folder", map[string]string{"folder_id": f.ID}),
		"delete":  u.do("DELETE", "/api/v1/folders/"+f.ID, nil),
	} {
		expect5xx(t, name, r)
	}
	e.sqlExec("DROP TABLE folders")
	for name, r := range map[string]resp{
		"create": u.do("POST", "/api/v1/folders", map[string]string{"name": "x"}),
		"rename": u.do("PUT", "/api/v1/folders/"+f.ID, map[string]string{"name": "y"}),
		"move":   u.do("PUT", "/api/v1/presentations/"+p.ID+"/folder", map[string]string{"folder_id": f.ID}),
	} {
		expect5xx(t, name, r)
	}
}
