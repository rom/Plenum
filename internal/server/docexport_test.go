package server

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"image/jpeg"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/auth"
	"github.com/rom/plenum/internal/export"
	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
)

// checkExport verifies a document or image download: status, content
// type, attachment name and a parseable body.
func checkExport(t *testing.T, what string, r resp, format, nameHas string) {
	t.Helper()
	if r.code != 200 {
		t.Fatalf("%s %s: %d %s", what, format, r.code, r.body)
	}
	cd := r.header.Get("Content-Disposition")
	ct := r.header.Get("Content-Type")
	if !strings.HasPrefix(cd, `attachment; filename="`) || !strings.Contains(cd, nameHas) || strings.ContainsAny(strings.TrimSuffix(strings.TrimPrefix(cd, `attachment; filename="`), `"`), `"/\ `) {
		t.Fatalf("%s %s: disposition %q", what, format, cd)
	}
	if r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("%s %s: cache %q", what, format, r.header.Get("Cache-Control"))
	}
	zipped := strings.HasSuffix(cd, `-`+format+`.zip"`)
	if zipped {
		if ct != "application/zip" {
			t.Fatalf("%s %s: %s", what, format, ct)
		}
		zr, err := zip.NewReader(bytes.NewReader(r.body), int64(len(r.body)))
		if err != nil || len(zr.File) < 2 {
			t.Fatalf("%s %s: zip %v", what, format, err)
		}
		for _, f := range zr.File {
			if !strings.HasSuffix(f.Name, "."+format) || strings.ContainsAny(f.Name, `/\`) {
				t.Fatalf("%s: zip entry %q", what, f.Name)
			}
		}
		return
	}
	f, _ := export.LookupFormat(format)
	if ct != f.MIME || !strings.HasSuffix(cd, "."+format+`"`) {
		t.Fatalf("%s %s: %s %s", what, format, ct, cd)
	}
	switch format {
	case "pdf":
		if !bytes.HasPrefix(r.body, []byte("%PDF-")) {
			t.Fatalf("%s: not a PDF", what)
		}
	case "docx", "pptx":
		if _, err := zip.NewReader(bytes.NewReader(r.body), int64(len(r.body))); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	case "rtf":
		if !bytes.HasPrefix(r.body, []byte(`{\rtf1`)) {
			t.Fatalf("%s: not RTF", what)
		}
	case "jpg":
		if _, err := jpeg.Decode(bytes.NewReader(r.body)); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	case "svg":
		if err := xml.Unmarshal(r.body, new(struct{})); err != nil || bytes.Contains(r.body, []byte("<script")) {
			t.Fatalf("%s: svg %v", what, err)
		}
		if !strings.Contains(r.header.Get("Content-Security-Policy"), "sandbox") {
			t.Fatalf("%s: svg without sandbox CSP", what)
		}
	}
}

func TestDocExport_ResultsAllFormats(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	pt := e.join(p.Code)
	pt.do("POST", "/api/v1/live/"+p.Code+"/nickname", map[string]string{"nickname": "Real Person"})
	pt.respond("mc", model.Answer{Choices: []string{"a"}})
	base := "/api/v1/presentations/" + p.ID + "/results/export/"
	for _, f := range []string{"docx", "rtf", "svg", "jpg"} {
		r := e.admin.do("GET", base+f, nil)
		checkExport(t, "results", r, f, "-results-")
		if strings.Contains(string(r.body), "Real Person") || strings.Contains(string(r.body), pt.id) {
			t.Fatalf("%s leaks participant data", f)
		}
	}
	n := 0
	for _, a := range e.auditActions(p.ID) {
		if a == "results.export:success" {
			n++
		}
	}
	if n != 4 {
		t.Fatalf("audit %d", n)
	}
	other := e.user("other@example.com", auth.RolePresenter)
	anon := e.client()
	for _, f := range []string{"docx", "rtf", "svg", "jpg"} {
		if r := other.do("GET", base+f, nil); r.code != 404 && r.code != 403 {
			t.Errorf("%s by non-owner: %d", f, r.code)
		}
		if r := anon.do("GET", base+f, nil); r.code != 401 {
			t.Errorf("%s anonymous: %d", f, r.code)
		}
	}
	for _, bad := range []string{"DOCX", "svgz", "jpeg", "rtf%00", "html"} {
		if r := e.admin.do("GET", base+bad, nil); r.code != 404 {
			t.Errorf("format %q: %d", bad, r.code)
		}
	}
}

func TestDocExport_TablesAllFormats(t *testing.T) {
	e := newEnv(t, bdMin(2), minGroup(2))
	p := e.admin.createPres(breakdownDeck())
	base := "/api/v1/presentations/" + p.ID
	mustControl(t, e.admin, p.ID, "start")
	answerAll(t, e, e.admin, p.ID, p.Code, map[string]int{"hr": 3, "it": 2})
	pt := e.join(p.Code)
	pt.do("POST", "/api/v1/live/"+p.Code+"/questions", map[string]string{"body": "When is lunch?"})
	var sessions struct {
		Sessions []sessionRef `json:"sessions"`
	}
	e.admin.do("GET", base+"/breakdown/options", nil).json(t, &sessions)
	sid := sessions.Sessions[0].ID
	paths := map[string]string{
		"breakdown":  "/breakdown/export/%s?source=dept&target=pref",
		"insights":   "/insights/export/%s",
		"comparison": "/analytics/export/%s?a=session:" + sid + "&b=session:" + sid,
		"followup":   "/qa/followup/export/%s",
	}
	for kind, path := range paths {
		for _, f := range export.ExtraFormats {
			r := e.admin.do("GET", base+strings.Replace(path, "%s", f, 1), nil)
			checkExport(t, kind, r, f, "-"+kind+"-")
		}
		if r := e.admin.do("GET", base+strings.Replace(path, "%s", "pptx", 1), nil); r.code != 404 {
			t.Errorf("%s pptx: %d", kind, r.code)
		}
	}
	// The breakdown document carries the table.
	r := e.admin.do("GET", base+"/breakdown/export/docx?source=dept&target=pref", nil)
	zr, _ := zip.NewReader(bytes.NewReader(r.body), int64(len(r.body)))
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			rc, _ := f.Open()
			var b bytes.Buffer
			b.ReadFrom(rc)
			rc.Close()
			if !strings.Contains(b.String(), "HR") || !strings.Contains(b.String(), "Breakdown") {
				t.Fatalf("breakdown docx: %s", b.String())
			}
		}
	}
	if !has(e.auditActions(p.ID), "analytics.export:success") || !has(e.auditActions(p.ID), "qa.followup.export:success") {
		t.Fatal("audit")
	}
	// Same authorisation as the CSV export.
	other := e.user("other@example.com", auth.RolePresenter)
	for kind, path := range paths {
		if r := other.do("GET", base+strings.Replace(path, "%s", "pdf", 1), nil); r.code != 404 && r.code != 403 {
			t.Errorf("%s by non-owner: %d", kind, r.code)
		}
		if r := e.client().do("GET", base+strings.Replace(path, "%s", "svg", 1), nil); r.code != 401 {
			t.Errorf("%s anonymous: %d", kind, r.code)
		}
	}
	// Usage (admin) as a document; presenters have no access.
	checkExport(t, "usage", e.admin.do("GET", "/api/v1/admin/usage/export/pdf", nil), "pdf", "plenum-usage-")
	if r := other.do("GET", "/api/v1/admin/usage/export/pdf", nil); r.code != 403 {
		t.Errorf("usage by presenter: %d", r.code)
	}
}

func TestDocExport_ReportBuilderAllFormats(t *testing.T) {
	e := newEnv(t, bdMin(2), minGroup(2))
	p := e.admin.createPres(breakdownDeck())
	base := "/api/v1/presentations/" + p.ID
	mustControl(t, e.admin, p.ID, "start")
	answerAll(t, e, e.admin, p.ID, p.Code, map[string]int{"hr": 3, "it": 2})
	spec := map[string]any{"sections": []string{"summary", "questions", "breakdowns"}, "sessions": []string{"current"},
		"breakdowns": []map[string]string{{"source": "dept", "target": "pref"}}}
	for _, f := range []string{"docx", "rtf", "svg", "jpg"} {
		spec["format"] = f
		checkExport(t, "report", e.admin.do("POST", base+"/reports/build", spec), f, "-report-")
	}
	spec["format"] = "gif"
	if r := e.admin.do("POST", base+"/reports/build", spec); r.code != 400 {
		t.Fatalf("bad format: %d", r.code)
	}
	spec["format"] = "rtf"
	r := e.admin.do("POST", base+"/reports", map[string]any{"name": "RTF pack", "spec": spec})
	if r.code != 201 {
		t.Fatalf("save: %d %s", r.code, r.body)
	}
	var d reportDefView
	r.json(t, &d)
	checkExport(t, "saved report", e.admin.do("GET", base+"/reports/"+d.ID+"/download", nil), "rtf", "-report-")
}

func TestDocExport_ContentAndCatalogue(t *testing.T) {
	e := newEnv(t)
	pres := e.user("pres@x.se", auth.RolePresenter)
	d := quizDeck()
	d.Slides[0].Notes = "Remember the coffee"
	p := pres.createPres(d)
	for _, f := range []string{"pdf", "pptx", "docx", "rtf", "svg", "jpg"} {
		r := pres.do("GET", "/api/v1/presentations/"+p.ID+"/document?format="+f, nil)
		checkExport(t, "document", r, f, safeFilename(p.Title))
	}
	r := pres.do("GET", "/api/v1/presentations/"+p.ID+"/document?format=rtf", nil)
	if !strings.Contains(string(r.body), "Remember the coffee") {
		t.Fatal("notes missing from the content document")
	}
	other := e.user("other@x.se", auth.RolePresenter)
	if r := other.do("GET", "/api/v1/presentations/"+p.ID+"/document?format=pdf", nil); r.code != 404 && r.code != 403 {
		t.Fatalf("document by other: %d", r.code)
	}
	if r := e.client().do("GET", "/api/v1/presentations/"+p.ID+"/document?format=pdf", nil); r.code != 401 {
		t.Fatalf("document anonymous: %d", r.code)
	}

	it, r := pres.saveItem(p.ID, map[string]any{"slide_ids": []string{"qz"}})
	mustCode(t, r, 201, "save")
	it2, r := pres.saveItem(p.ID, map[string]any{"slide_ids": []string{"mc"}})
	mustCode(t, r, 201, "save 2")
	for _, f := range export.ExtraFormats {
		r := pres.do("GET", "/api/v1/catalogue/export?format="+f+"&ids="+it.ID, nil)
		checkExport(t, "catalogue", r, f, "")
	}
	r = pres.do("GET", "/api/v1/catalogue/export?format=docx&ids="+it.ID+","+it2.ID, nil)
	checkExport(t, "catalogue", r, "docx", "catalogue.docx")
	mustCode(t, other.do("GET", "/api/v1/catalogue/export?format=pdf&ids="+it.ID, nil), 404, "export unseen")
	if e.auditCount("catalogue.export") < 6 {
		t.Fatal("catalogue exports not audited")
	}
}

func TestDocExport_ParticipantAnswers(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	e.admin.control(p.ID, live.Control{Action: "start"})
	me := e.join(p.Code)
	them := e.join(p.Code)
	me.respond("mc", model.Answer{Choices: []string{"a"}})
	them.do("POST", "/api/v1/live/"+p.Code+"/questions", map[string]string{"text": "their question"})
	me.do("POST", "/api/v1/live/"+p.Code+"/questions", map[string]string{"text": "my question"})
	r := me.do("GET", "/api/v1/live/"+p.Code+"/export?format=rtf", nil)
	checkExport(t, "participant", r, "rtf", "plenum-my-answers-")
	if !strings.Contains(string(r.body), "my question") || strings.Contains(string(r.body), "their question") {
		t.Fatal("participant document")
	}
	if r := me.do("GET", "/api/v1/live/"+p.Code+"/export?format=exe", nil); r.code != 404 {
		t.Fatalf("bad format: %d", r.code)
	}
	if r := e.client().do("GET", "/api/v1/live/"+p.Code+"/export?format=pdf", nil); r.code != 401 {
		t.Fatalf("no token: %d", r.code)
	}
	if !has(e.auditActions(p.ID), "dsar.participant_export:success") {
		t.Fatal("audit")
	}
}

func TestDocExport_RenderBusy(t *testing.T) {
	e := newEnv(t)
	p := e.admin.createPres(quizDeck())
	old := renderWait
	renderWait = 0
	defer func() { renderWait = old }()
	for i := 0; i < cap(renderSlots); i++ {
		renderSlots <- struct{}{}
	}
	defer func() {
		for i := 0; i < cap(renderSlots); i++ {
			<-renderSlots
		}
	}()
	r := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results/export/jpg", nil)
	if r.code != 503 || r.header.Get("Retry-After") == "" {
		t.Fatalf("busy: %d", r.code)
	}
}
