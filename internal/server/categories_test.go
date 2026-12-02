package server

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/export"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/moderation"
	"github.com/rom/plenum/internal/textutil"
)

// ---- Regression: bugs found during development, pinned forever ----

// ServeMux panicked at startup because "GET /" conflicted with "/api/".
func TestRoutes_Regression_PatternConflict(t *testing.T) {
	e := newEnv(t)
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("routes() panicked: %v", r)
		}
	}()
	_ = e.srv.routes()
	if r := e.client().do("PUT", "/", "{}"); r.code != 405 {
		t.Fatal(r.code)
	}
}

// Importing or duplicating a deck dropped slide ids, so exported documents
// did not round-trip and live sessions lost track of slides.
func TestImport_Regression_SlideIDsKept(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	if p.Slides[0].ID != "mc" {
		t.Fatalf("slide id rewritten: %q", p.Slides[0].ID)
	}
	var dup model.Presentation
	e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/duplicate", nil).json(t, &dup)
	if dup.Slides[3].ID != "qz" {
		t.Fatal("duplicate changed slide ids")
	}
}

// Invisible characters in source were once written as literal bytes (a BOM
// mid-file broke the build); the classifier must still recognise them.
func TestInvisible_Regression(t *testing.T) {
	for _, r := range []rune{0xFEFF, 0x200B, 0x202E, 0x2066, 0x00AD, 0xE0041} {
		if !textutil.IsInvisible(r) {
			t.Errorf("U+%04X not invisible", r)
		}
	}
}

// "fuuuuuck" slipped through the filter before repeated letters were
// collapsed.
func TestModeration_Regression_StretchedWords(t *testing.T) {
	f := moderation.New(nil, nil)
	for _, s := range []string{"fuuuuuck", "SHIIIIT", "f.u.c.k"} {
		if !f.Contains(s) {
			t.Errorf("%q not flagged", s)
		}
	}
}

// "Password2024!" passed the policy.
func TestPasswordPolicy_Regression(t *testing.T) {
	for _, pw := range []string{"Password2024!", "password1234", "Lösenord2024"} {
		if auth.CheckPolicy(pw, 12) == nil {
			t.Errorf("%q accepted", pw)
		}
	}
}

// XLSX export turned "007" into the number 7.
func TestXLSX_Regression_LeadingZeros(t *testing.T) {
	var buf bytes.Buffer
	if err := export.WriteXLSX(&buf, []export.Sheet{{Name: "S", Rows: [][]string{{"h"}, {"007"}}}}); err != nil {
		t.Fatal(err)
	}
	zr, _ := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	for _, f := range zr.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			if !strings.Contains(string(b), ">007<") {
				t.Fatalf("leading zeros lost: %s", b)
			}
		}
	}
}

// Changing a quiz answer after the fact would let participants copy the
// revealed answer; only the first answer counts.
func TestQuiz_Regression_SingleAnswer(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	e.admin.control(p.ID, live.Control{Action: "goto", Index: 3})
	a := e.join(p.Code)
	a.respond("qz", model.Answer{Choices: []string{"b"}})
	if r := a.respond("qz", model.Answer{Choices: []string{"a"}}); r.errCode() != "already_answered" {
		t.Fatal(r.errCode())
	}
}

// ---- Unexpected data: well-formed but wrong ----

func TestRespond_UnexpectedData(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	a := e.join(p.Code)
	cases := []struct {
		name string
		body string
		code int
	}{
		{"words for a choice slide", `{"slide_id":"mc","answer":{"words":["x"]}}`, 400},
		{"text for a choice slide", `{"slide_id":"mc","answer":{"text":"x"}}`, 400},
		{"order for a choice slide", `{"slide_id":"mc","answer":{"order":["a"]}}`, 400},
		{"number instead of string", `{"slide_id":"mc","answer":{"choices":[1]}}`, 400},
		{"null choices", `{"slide_id":"mc","answer":{"choices":null}}`, 400},
		{"empty answer", `{"slide_id":"mc","answer":{}}`, 400},
		{"too many choices", `{"slide_id":"mc","answer":{"choices":["a","b"]}}`, 400},
		{"slide id of another type", `{"slide_id":"lb","answer":{"choices":["a"]}}`, 409},
		{"object as slide id", `{"slide_id":{"x":1},"answer":{}}`, 400},
		{"huge number", `{"slide_id":"mc","answer":{"scores":{"x":1e400}}}`, 400},
	}
	for _, c := range cases {
		if r := a.do("POST", "/api/v1/live/"+p.Code+"/respond", c.body); r.code != c.code {
			t.Errorf("%s: got %d want %d (%s)", c.name, r.code, c.code, r.body)
		}
	}
}

func TestImport_UnexpectedData(t *testing.T) {
	e := newEnv(t)
	docs := map[string]string{
		"duplicate option ids":   `{"title":"x","slides":[{"type":"multiple_choice","title":"q","options":[{"id":"a","label":"1"},{"id":"a","label":"2"}]}]}`,
		"duplicate slide ids":    `{"title":"x","slides":[{"id":"s","type":"content","title":"a"},{"id":"s","type":"content","title":"b"}]}`,
		"unknown slide type":     `{"title":"x","slides":[{"type":"poll","title":"q"}]}`,
		"quiz without correct":   `{"title":"x","slides":[{"type":"quiz","title":"q","options":[{"label":"a"},{"label":"b"}]}]}`,
		"correct not an option":  `{"title":"x","slides":[{"type":"quiz","title":"q","options":[{"id":"a","label":"a"},{"id":"b","label":"b"}],"correct":["z"]}]}`,
		"javascript image url":   `{"title":"x","slides":[{"type":"content","title":"q","image":"javascript:alert(1)"}]}`,
		"http (not https) image": `{"title":"x","slides":[{"type":"content","title":"q","image":"http://example.com/a.png"}]}`,
		"unknown theme":          `{"title":"x","settings":{"theme":"neon-pink"}}`,
		"bad colour":             `{"title":"x","settings":{"primary_color":"red; background:url(x)"}}`,
		"scale reversed":         `{"title":"x","slides":[{"type":"scale","title":"q","options":[{"label":"a"}],"scale_min":1,"scale_max":1}]}`,
	}
	for name, doc := range docs {
		r := e.admin.raw("POST", "/api/v1/presentations/import", strings.NewReader(doc), map[string]string{"Content-Type": "application/json"})
		if r.code != 400 {
			t.Errorf("%s: %d %s", name, r.code, r.body)
		}
	}
}

// ---- Whitespace ----

func TestParticipant_Whitespace(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	c := e.client()
	for _, code := range []string{" " + p.Code + " ", p.Code[:3] + " " + p.Code[3:], p.Code[:3] + "-" + p.Code[3:]} {
		if r := c.do("POST", "/api/v1/join", map[string]string{"code": code}); r.code != 200 && strings.TrimSpace(code) == code {
			t.Errorf("code %q: %d", code, r.code)
		}
	}
	a := e.join(p.Code)
	e.admin.control(p.ID, live.Control{Action: "next"})
	if r := a.respond("wc", model.Answer{Words: []string{"   ", "\t\n"}}); r.code != 400 {
		t.Fatal("whitespace-only words accepted")
	}
	a.respond("wc", model.Answer{Words: []string{"  Fika \t", "fika"}})
	var snap live.PresenterFrame
	e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/live", nil).json(t, &snap)
	if len(snap.Results.Words) != 1 || snap.Results.Words[0].Text != "fika" {
		t.Fatalf("%+v", snap.Results.Words)
	}
	e.admin.control(p.ID, live.Control{Action: "next"})
	a.respond("ot", model.Answer{Text: "  line one  \r\n\r\n\r\n\r\n  line two\t\t end  "})
	e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/live", nil).json(t, &snap)
	if got := snap.Results.Entries[0].Body; got != "line one\n\nline two end" {
		t.Fatalf("%q", got)
	}
	if r := a.do("POST", "/api/v1/live/"+p.Code+"/questions", map[string]any{"text": "    "}); r.code != 400 {
		t.Fatal("blank question with unicode spaces accepted")
	}
}

// ---- Edge ----

func TestPresent_EdgeEmptyDeck(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(&model.Presentation{Title: "Empty"})
	if r := e.admin.control(p.ID, live.Control{Action: "start"}); r.code != 200 {
		t.Fatal(r.code)
	}
	for _, a := range []string{"next", "prev", "reset", "reveal"} {
		if r := e.admin.control(p.ID, live.Control{Action: a}); r.code != 400 {
			t.Errorf("%s on empty deck: %d", a, r.code)
		}
	}
	part := e.join(p.Code)
	var st live.ParticipantFrame
	part.do("GET", "/api/v1/live/"+p.Code+"/state", nil).json(t, &st)
	if !st.Active || st.Slide != nil || st.SlideCount != 0 {
		t.Fatalf("%+v", st)
	}
	if r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results/export/csv", nil); r.code != 200 {
		t.Fatal("exporting an empty deck failed")
	}
}

func TestPresent_EdgeContentOnlyDeck(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(&model.Presentation{Title: "Talk", Slides: []model.Slide{{Type: model.Content, Title: "Welcome"}, {Type: model.QA, Title: "Questions"}}})
	e.admin.control(p.ID, live.Control{Action: "start"})
	a := e.join(p.Code)
	if r := a.respond(p.Slides[0].ID, model.Answer{Text: "x"}); r.errCode() != "not_current" {
		t.Fatal(r.errCode())
	}
	if r := e.admin.do("POST", "/api/v1/presentations/"+p.ID+"/recap", nil); r.code != 200 {
		t.Fatal("recap of a deck without answers")
	}
}

// ---- Security: tokens in query strings never reach the logs ----

func TestAccessLog_Security_NoTokens(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	a := e.join(p.Code)
	e.client().do("GET", "/api/v1/live/"+p.Code+"/state?t="+a.token, nil)
	mac := a.token[strings.LastIndexByte(a.token, '.')+1:]
	if strings.Contains(e.logText(), a.token) || strings.Contains(e.logText(), mac) {
		t.Fatal("participant token written to logs")
	}
	if !strings.Contains(e.logText(), "/api/v1/live/"+p.Code+"/state") {
		t.Fatal("request not logged at all")
	}
}
