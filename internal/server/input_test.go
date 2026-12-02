package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/rom/plenum/internal/config"
)

func readCorpus(t *testing.T, name string) []string {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if l := sc.Text(); l != "" && !strings.HasPrefix(l, "# ") {
			out = append(out, l)
		}
	}
	return out
}

// jsonEndpoints sets up one fixture and returns every JSON-accepting endpoint
// with the client that may call it.
type jsonEndpoint struct {
	name   string
	c      *client
	method string
	path   string
}

func jsonEndpoints(t *testing.T, e *env) []jsonEndpoint {
	t.Helper()
	p := e.presenter()
	admin := e.admin()
	pr := p.importDeck(t, deck("Inputs", mc("Q", "A", "B"), qa("Ask", false)))
	var th struct{ ID string }
	must(t, p.post("/api/v1/themes", obj{"config": obj{}}), http.StatusCreated).decode(t, &th)
	s := p.startSession(t, pr.ID)
	a := e.audience(t, s.Code, "")
	other := e.user("presenter")
	P := "/api/v1/presentations/" + pr.ID
	J := "/api/v1/join/" + s.Code
	return []jsonEndpoint{
		{"login", e.client(), "POST", "/api/v1/auth/login"},
		{"mfa verify", p, "POST", "/api/v1/auth/mfa/verify"},
		{"mfa enable", p, "POST", "/api/v1/auth/mfa/enable"},
		{"mfa disable", p, "POST", "/api/v1/auth/mfa/disable"},
		{"password", p, "POST", "/api/v1/auth/password"},
		{"create presentation", p, "POST", "/api/v1/presentations"},
		{"update presentation", p, "PUT", P},
		{"create slide", p, "POST", P + "/slides"},
		{"update slide", p, "PUT", P + "/slides/" + pr.Slides[0].ID},
		{"reorder", p, "PUT", P + "/order"},
		{"outline", p, "POST", "/api/v1/generate/outline"},
		{"conversation", p, "POST", "/api/v1/generate/conversation"},
		{"create theme", p, "POST", "/api/v1/themes"},
		{"update theme", p, "PUT", "/api/v1/themes/" + th.ID},
		{"control", p, "POST", "/api/v1/sessions/" + s.ID + "/control"},
		{"create user", admin, "POST", "/api/v1/admin/users"},
		{"update user", admin, "PUT", "/api/v1/admin/users/" + other.ID},
		{"join", e.client(), "POST", J},
		{"answer", a, "POST", J + "/answer"},
		{"ask", a, "POST", J + "/questions"},
		{"react", a, "POST", J + "/react"},
		{"nickname", a, "POST", J + "/nickname"},
	}
}

func TestMalformedInput_EveryJSONEndpoint(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *config.Config) { c.Server.MaxBodyBytes = 4096 })
	corpus := readCorpus(t, "malformed_json.txt")
	big := `{"title":"` + strings.Repeat("x", 5000) + `"}`
	for _, ep := range jsonEndpoints(t, e) {
		for _, ct := range []string{"text/plain", "", "application/x-www-form-urlencoded", "multipart/form-data; boundary=x", "application/jsonp"} {
			r := ep.c.do(ep.method, ep.path, "{}", withHeader("Content-Type", ct))
			if r.code != http.StatusUnsupportedMediaType {
				t.Errorf("%s with Content-Type %q: want 415, got %s", ep.name, ct, r)
			}
		}
		// JSON with parameters is fine.
		if r := ep.c.do(ep.method, ep.path, "{}", withHeader("Content-Type", "Application/JSON; charset=utf-8")); r.code == http.StatusUnsupportedMediaType || r.code >= 500 {
			t.Errorf("%s with JSON+charset: %s", ep.name, r)
		}
		if r := ep.c.do(ep.method, ep.path, big); r.code != http.StatusRequestEntityTooLarge {
			t.Errorf("%s oversized: want 413, got %s", ep.name, r)
		}
		if r := ep.c.do(ep.method, ep.path, ""); r.code != http.StatusBadRequest {
			t.Errorf("%s empty body: want 400, got %s", ep.name, r)
		}
		for _, body := range corpus {
			r := ep.c.do(ep.method, ep.path, body)
			if r.code != http.StatusBadRequest {
				t.Errorf("%s body %q: want 400, got %s", ep.name, body, r)
			}
			if r.code == http.StatusBadRequest && !strings.HasPrefix(r.hdr.Get("Content-Type"), "application/json") {
				t.Errorf("%s: error is not JSON", ep.name)
			}
		}
	}
}

func TestBoundaryValue_MaxBodyBytes(t *testing.T) {
	t.Parallel()
	const max = 4096
	e := newEnv(t, func(c *config.Config) { c.Server.MaxBodyBytes = max })
	c := e.presenter()
	mk := func(n int) string {
		pre, post := `{"title":"`, `"}`
		return pre + strings.Repeat("a", n-len(pre)-len(post)) + post
	}
	if b := mk(max); len(b) != max {
		t.Fatalf("fixture size %d", len(b))
	}
	expect(t, c.post("/api/v1/presentations", mk(max)), http.StatusCreated, "body at limit")
	expect(t, c.post("/api/v1/presentations", mk(max+1)), http.StatusRequestEntityTooLarge, "body limit+1")
	expect(t, c.post("/api/v1/presentations", mk(max)+"\n"), http.StatusRequestEntityTooLarge, "body at limit + newline")
	// Trailing whitespace inside the limit is allowed.
	expect(t, c.post("/api/v1/presentations", mk(max-3)+" \n\t"), http.StatusCreated, "trailing whitespace")
}

func TestUnexpectedData_WrongTypesAndShapes(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	pr := p.importDeck(t, deck("Types", mc("Q", "A", "B"), obj{"type": "scales", "title": "S", "statements": options("x")}, wordCloud("W")))
	s := p.startSession(t, pr.ID)
	a := e.audience(t, s.Code, "")
	P := "/api/v1/presentations/" + pr.ID
	for name, tc := range map[string]struct {
		c      *client
		method string
		path   string
		body   string
	}{
		"title number":       {p, "POST", "/api/v1/presentations", `{"title":123}`},
		"settings string":    {p, "POST", "/api/v1/presentations", `{"settings":"self_paced"}`},
		"settings array":     {p, "PUT", P, `{"settings":[1,2]}`},
		"position string":    {p, "POST", P + "/slides", `{"type":"content","position":"1"}`},
		"config array":       {p, "POST", P + "/slides", `{"type":"content","config":[]}`},
		"config wrong field": {p, "POST", P + "/slides", `{"type":"content","config":{"options":"x"}}`},
		"ids not array":      {p, "PUT", P + "/order", `{"ids":"a,b"}`},
		"index huge":         {p, "POST", "/api/v1/sessions/" + s.ID + "/control", `{"action":"goto","index":1e308}`},
		"index float":        {p, "POST", "/api/v1/sessions/" + s.ID + "/control", `{"action":"goto","index":1.5}`},
		"choices string":     {a, "POST", "/api/v1/join/" + s.Code + "/answer", `{"slide_id":"` + pr.Slides[0].ID + `","payload":{"choices":"a"}}`},
		"payload string":     {a, "POST", "/api/v1/join/" + s.Code + "/answer", `{"slide_id":"` + pr.Slides[0].ID + `","payload":"a"}`},
		"payload null":       {a, "POST", "/api/v1/join/" + s.Code + "/answer", `{"slide_id":"` + pr.Slides[0].ID + `","payload":null}`},
		"payload wrong kind": {a, "POST", "/api/v1/join/" + s.Code + "/answer", `{"slide_id":"` + pr.Slides[0].ID + `","payload":{"words":["x"]}}`},
		"duplicate choice":   {a, "POST", "/api/v1/join/" + s.Code + "/answer", `{"slide_id":"` + pr.Slides[0].ID + `","payload":{"choices":["a","a"]}}`},
		"deep nesting":       {a, "POST", "/api/v1/join/" + s.Code + "/answer", `{"slide_id":"` + pr.Slides[0].ID + `","payload":` + strings.Repeat("[", 5000) + strings.Repeat("]", 5000) + `}`},
		"emoji number":       {a, "POST", "/api/v1/join/" + s.Code + "/react", `{"emoji":1}`},
		"disabled string":    {e.admin(), "PUT", "/api/v1/admin/users/x", `{"disabled":"yes"}`},
	} {
		r := tc.c.do(tc.method, tc.path, tc.body)
		if r.code != http.StatusBadRequest && r.code != http.StatusNotFound {
			t.Errorf("%s: want 400, got %s", name, r)
		}
	}
	// Server-owned fields (quiz points) sent by a client are ignored.
	r := must(t, a.answer(s.Code, pr.Slides[0].ID, obj{"choices": []string{"a"}, "points": 9999, "correct": true}), http.StatusOK)
	if strings.Contains(string(r.body), "9999") || strings.Contains(string(r.body), "correct") {
		t.Errorf("client-supplied scoring stored: %s", r.body)
	}
	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	for _, bad := range []obj{{"ratings": obj{"a": 99}}, {"ratings": obj{"zz": 3}}, {"ratings": obj{}}} {
		expect(t, a.answer(s.Code, pr.Slides[1].ID, bad), http.StatusBadRequest, fmt.Sprint("scales ", bad))
	}
	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	for _, bad := range []obj{{"words": []string{}}, {"words": []string{"   "}}, {"words": []string{"one two three four"}}} {
		expect(t, a.answer(s.Code, pr.Slides[2].ID, bad), http.StatusBadRequest, fmt.Sprint("words ", bad))
	}
	// JSON null body decodes to an empty object: defaults apply, no crash.
	expect(t, p.post("/api/v1/presentations", "null"), http.StatusCreated, "null body")
}

func TestEncoding_NordicAndEmojiRoundTrip(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	titles := []string{"Räksmörgås på Åland", "Ærø Øl og Æbleskiver", "Hyvää päivää – ÄÖÅ", "Þórsmörk", "Kick-off 🎉🚀👍🏽", "家族 👨‍👩‍👧‍👦 🇳🇴"}
	for _, title := range titles {
		var pr presJSON
		must(t, p.post("/api/v1/presentations", obj{"title": title}), http.StatusCreated).decode(t, &pr)
		var got presJSON
		must(t, p.get("/api/v1/presentations/"+pr.ID), http.StatusOK).decode(t, &got)
		if got.Title != title {
			t.Errorf("title round trip: %q -> %q", title, got.Title)
		}
		// YAML export may escape astral-plane characters; it must round-trip exactly.
		r := must(t, p.get("/api/v1/presentations/"+pr.ID+"/export"), http.StatusOK)
		var back presJSON
		must(t, p.post("/api/v1/presentations/import", string(r.body)), http.StatusCreated).decode(t, &back)
		if back.Title != title {
			t.Errorf("YAML round trip: %q -> %q", title, back.Title)
		}
	}
	pr := p.importDeck(t, deck("Ünïcödé", mc("Vilken färg?", "Röd", "Grön", "Blå"), openEnded("Säg något 🙂"), wordCloud("Ord")))
	s := p.startSession(t, pr.ID)
	a := e.audience(t, s.Code, "Åsa 🦊")
	must(t, a.answer(s.Code, pr.Slides[0].ID, obj{"choices": []string{"c"}}), http.StatusOK)
	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	must(t, a.answer(s.Code, pr.Slides[1].ID, obj{"text": "Kiitos! Tusen takk 🙏 Ærligt"}), http.StatusOK)
	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	must(t, a.answer(s.Code, pr.Slides[2].ID, obj{"words": []string{"smörgåsbord", "🍕"}}), http.StatusOK)
	res := string(must(t, p.get("/api/v1/sessions/"+s.ID+"/results"), http.StatusOK).body)
	for _, want := range []string{"Blå", "Kiitos! Tusen takk 🙏 Ærligt", "smörgåsbord", "🍕", "Säg något 🙂"} {
		if !strings.Contains(res, want) {
			t.Errorf("results lost %q", want)
		}
	}
	var me struct{ Nickname string }
	must(t, a.get("/api/v1/join/"+s.Code+"/me"), http.StatusOK).decode(t, &me)
	if me.Nickname != "Åsa 🦊" {
		t.Errorf("nickname %q", me.Nickname)
	}
	// Invalid UTF-8 inside JSON strings never yields invalid UTF-8 output.
	r := p.post("/api/v1/presentations", rawBody("{\"title\":\"bad \xff\xfe bytes \xc3\"}"))
	if r.code != http.StatusCreated {
		t.Fatalf("invalid UTF-8 title: %s", r)
	}
	if !utf8.Valid(r.body) {
		t.Error("response contains invalid UTF-8")
	}
	expect(t, p.post("/api/v1/presentations/"+pr.ID+"/slides", rawBody("{\"type\":\"content\",\"config\":{\"title\":\"nul \\u0000 byte\"}}")), http.StatusBadRequest, "NUL in slide text")
	r = a.answer(s.Code, pr.Slides[2].ID, obj{"words": []string{"ok\u0000\u0007‮"}})
	if r.code == http.StatusOK && strings.ContainsAny(string(r.body), "\x00\x07") {
		t.Errorf("control characters stored: %q", r.body)
	}
}

func TestWhitespace_TrimmingAndCollapsing(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	var pr presJSON
	must(t, p.post("/api/v1/presentations", obj{"title": " \t Quarterly \n\n  review\r\n "}), http.StatusCreated).decode(t, &pr)
	if pr.Title != "Quarterly review" {
		t.Errorf("title %q", pr.Title)
	}
	must(t, p.post("/api/v1/presentations", obj{"title": "    "}), http.StatusCreated).decode(t, &pr)
	if pr.Title != "Untitled presentation" {
		t.Errorf("whitespace-only title -> %q", pr.Title)
	}
	d := p.importDeck(t, deck("WS", openEnded("Say"), qa("Ask", false)))
	s := p.startSession(t, d.ID)
	a := e.audience(t, s.Code, "   ")
	var me struct{ Nickname string }
	must(t, a.get("/api/v1/join/"+s.Code+"/me"), http.StatusOK).decode(t, &me)
	if me.Nickname != "" {
		t.Errorf("blank nickname -> %q", me.Nickname)
	}
	expect(t, a.answer(s.Code, d.Slides[0].ID, obj{"text": " \n\t "}), http.StatusBadRequest, "whitespace-only answer")
	must(t, a.answer(s.Code, d.Slides[0].ID, obj{"text": "  two   spaces\n\nand lines  "}), http.StatusOK)
	res := string(must(t, p.get("/api/v1/sessions/"+s.ID+"/results"), http.StatusOK).body)
	if !strings.Contains(res, `"two spaces and lines"`) {
		t.Errorf("answer not normalised: %s", truncate(res, 400))
	}
	// Email with padding works for admin user creation and login.
	admin := e.admin()
	must(t, admin.post("/api/v1/admin/users", obj{"email": "\t Padded@Example.com  ", "role": "presenter", "password": testPassword}), http.StatusCreated)
	_, r := e.login("padded@example.com  ", testPassword)
	expect(t, r, http.StatusOK, "login with padded email")
}

func TestTruncation_LimitsAreRuneSafe(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	var pr presJSON
	must(t, p.post("/api/v1/presentations", obj{"title": strings.Repeat("å", 250)}), http.StatusCreated).decode(t, &pr)
	if n := utf8.RuneCountInString(pr.Title); n != 200 || !utf8.ValidString(pr.Title) {
		t.Errorf("title truncated to %d runes", n)
	}
	var th struct{ Name string }
	must(t, p.post("/api/v1/themes", obj{"name": strings.Repeat("🎨", 100), "config": obj{}}), http.StatusCreated).decode(t, &th)
	if n := utf8.RuneCountInString(th.Name); n != 80 {
		t.Errorf("theme name %d runes", n)
	}
	// Slide text is validated, not silently cut.
	expect(t, p.post("/api/v1/presentations/"+pr.ID+"/slides", obj{"type": "content", "config": obj{"title": strings.Repeat("x", 301)}}), http.StatusBadRequest, "slide title 301")
	expect(t, p.post("/api/v1/presentations/"+pr.ID+"/slides", obj{"type": "content", "config": obj{"title": strings.Repeat("ø", 300)}}), http.StatusCreated, "slide title 300 runes")
	d := p.importDeck(t, deck("T", openEnded("Say"), qa("Ask", false)))
	s := p.startSession(t, d.ID)
	a := e.audience(t, s.Code, strings.Repeat("🦊", 40))
	var me struct{ Nickname string }
	must(t, a.get("/api/v1/join/"+s.Code+"/me"), http.StatusOK).decode(t, &me)
	if utf8.RuneCountInString(me.Nickname) != 24 || !utf8.ValidString(me.Nickname) {
		t.Errorf("nickname %q", me.Nickname)
	}
	must(t, a.answer(s.Code, d.Slides[0].ID, obj{"text": strings.Repeat("é", 500)}), http.StatusOK)
	must(t, p.control(t, s.ID, obj{"action": "next"}), http.StatusOK)
	var q struct{ Text string }
	must(t, a.post("/api/v1/join/"+s.Code+"/questions", obj{"slide_id": d.Slides[1].ID, "text": strings.Repeat("ü", 400)}), http.StatusCreated).decode(t, &q)
	if utf8.RuneCountInString(q.Text) != e.cfg.Live.MaxTextLength {
		t.Errorf("question %d runes", utf8.RuneCountInString(q.Text))
	}
	res := must(t, p.get("/api/v1/sessions/"+s.ID+"/results"), http.StatusOK).m(t)
	if txt := str(jget(res, "slides", 0, "results", "texts", 0, "text")); utf8.RuneCountInString(txt) != 280 {
		t.Errorf("open answer %d runes", utf8.RuneCountInString(txt))
	}
	// Truncated (cut-off) request bodies are rejected.
	full := `{"slide_id":"` + d.Slides[0].ID + `","payload":{"text":"hello"}}`
	for i := 1; i < len(full); i += 7 {
		if r := a.post("/api/v1/join/"+s.Code+"/answer", full[:i]); r.code != http.StatusBadRequest && r.code != http.StatusTooManyRequests {
			t.Errorf("truncated body %q: %s", full[:i], r)
		}
	}
	// Truncated multipart upload.
	body, ct := multipartBody("file", "a.png", tinyPNG(), nil)
	raw := make([]byte, 0)
	buf := make([]byte, 4096)
	n, _ := body.Read(buf)
	raw = append(raw, buf[:n]...)
	r := p.do("POST", "/api/v1/assets", strings.NewReader(string(raw[:len(raw)-20])), withHeader("Content-Type", ct))
	if r.code != http.StatusBadRequest {
		t.Errorf("truncated multipart: %s", r)
	}
}

func TestCorpus_HostileStringsAreInertAndPreserved(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *config.Config) { c.Live.ProfanityFilter = false })
	p := e.presenter()
	admin := e.admin()
	corpus := readCorpus(t, "hostile_strings.txt")
	d := p.importDeck(t, obj{"title": "Corpus", "settings": obj{"self_paced": true}, "slides": []any{openEnded("Say"), qa("Ask", false)}})
	s := p.startSession(t, d.ID)
	for i, h := range corpus {
		var pr presJSON
		r := p.post("/api/v1/presentations", obj{"title": h})
		if r.code != http.StatusCreated {
			t.Errorf("title %q: %s", h, r)
			continue
		}
		r.decode(t, &pr)
		if !utf8.ValidString(pr.Title) || strings.ContainsRune(pr.Title, 0) {
			t.Errorf("title %q stored as invalid text %q", h, pr.Title)
		}
		if strings.HasPrefix(h, "<script>") && pr.Title != h {
			t.Errorf("server mangled markup (escaping is the UI's job): %q", pr.Title)
		}
		for _, x := range []*resp{
			p.post("/api/v1/presentations/"+pr.ID+"/slides", obj{"type": "content", "config": obj{"title": h, "body": h}}),
			p.post("/api/v1/themes", obj{"name": h, "config": obj{}}),
			p.post("/api/v1/generate/outline?preview=1", obj{"title": h, "text": "# " + h + "\n- " + h}),
			p.post("/api/v1/generate/conversation?preview=1", obj{"title": h, "text": "A: " + h}),
			admin.post("/api/v1/admin/users", obj{"email": fmt.Sprintf("c%d@example.com", i), "name": h, "role": "presenter"}),
			e.client().get("/api/v1/join/" + urlPathEscape(h)),
			p.get("/api/v1/presentations/" + urlPathEscape(h)),
			p.get("/api/v1/admin/audit?action=" + urlQueryEscape(h)),
		} {
			if x.code >= 500 || x.code < 0 {
				t.Errorf("%q caused %s", h, x)
			}
		}
		a := e.audience(t, s.Code, h)
		for _, x := range []*resp{
			a.answer(s.Code, d.Slides[0].ID, obj{"text": h}),
			a.post("/api/v1/join/"+s.Code+"/questions", obj{"slide_id": d.Slides[1].ID, "text": h}),
			a.post("/api/v1/join/"+s.Code+"/nickname", obj{"nickname": h}),
			a.post("/api/v1/join/"+s.Code+"/react", obj{"emoji": h}),
		} {
			if x.code >= 500 || x.code < 0 {
				t.Errorf("audience %q caused %s", h, x)
			}
		}
	}
	// Login hashes (argon2id) even for unknown users, so only a sample goes through it.
	for _, h := range corpus[:3] {
		if r := e.client().post("/api/v1/auth/login", obj{"email": h, "password": h}); r.code != http.StatusUnauthorized {
			t.Errorf("login with %q: %s", h, r)
		}
	}
	for _, path := range []string{"/results", "/export", "/export?format=xlsx", "/export?kind=summary"} {
		r := must(t, p.get("/api/v1/sessions/"+s.ID+path), http.StatusOK)
		if strings.HasPrefix(r.hdr.Get("Content-Type"), "application/json") && !json.Valid(r.body) {
			t.Errorf("%s: invalid JSON", path)
		}
	}
	must(t, p.get("/api/v1/join/"+s.Code+"/state"), http.StatusOK)
}

func urlPathEscape(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func urlQueryEscape(s string) string { return urlPathEscape(s) }

func TestEdge_IDsAndPaths(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.presenter()
	for _, id := range []string{strings.Repeat("a", 10000), "%00", "%E2%80%AE", "' OR 1=1 --", "null"} {
		for _, path := range []string{"/api/v1/presentations/", "/api/v1/sessions/", "/api/v1/assets/"} {
			r := p.get(path + urlPathEscape(id))
			if r.code != http.StatusNotFound && r.code != http.StatusBadRequest {
				t.Errorf("GET %s<%s>: %s", path, truncate(id, 20), r)
			}
		}
	}
}
