package server

import (
	"strings"
	"testing"
)

// The spread option of the results exports: an extra sheet and report
// section, suppressed below the breakdown minimum group size.
func TestResultsExport_Spread(t *testing.T) {
	e := newEnv(t, bdMin(3))
	e.lm.SetMinGroup(3) // as the app wires it from the configuration
	p := e.admin.createPres(breakdownDeck())
	mustControl(t, e.admin, p.ID, "start")
	answerAll(t, e, e.admin, p.ID, p.Code, map[string]int{"hr": 3, "it": 1})
	base := "/api/v1/presentations/" + p.ID + "/results/export/"

	r := e.admin.do("GET", base+"csv?spread=1", nil)
	if r.code != 200 {
		t.Fatalf("csv: %d %s", r.code, r.body)
	}
	csv := string(r.body)
	for _, want := range []string{"Median", "CI low", "Agreement", "multiple_choice,Department,HR,,,,,,,,,,,3,75,30.06,95.44,0.49,"} {
		if !strings.Contains(csv, want) {
			t.Fatalf("csv lacks %q", want)
		}
	}
	if r := e.admin.do("GET", base+"csv", nil); strings.Contains(string(r.body), "CI low") {
		t.Fatal("spread sheet without the option")
	}
	r = e.admin.do("GET", base+"md?spread=1", nil)
	if r.code != 200 || !strings.Contains(string(r.body), "Spread of the answers") || !strings.Contains(string(r.body), "| Item | n | Min |") {
		t.Fatalf("md: %d %s", r.code, r.body)
	}
	if r := e.admin.do("GET", base+"md", nil); strings.Contains(string(r.body), "Spread of the answers") {
		t.Fatal("spread section without the option")
	}
	checkExport(t, "spread", e.admin.do("GET", base+"pdf?spread=1", nil), "pdf", "-results-")
	checkExport(t, "spread", e.admin.do("GET", base+"pptx?spread=1", nil), "pptx", "-results-")

	// The presenter view carries the spread; the participant view does not.
	f := e.admin.do("GET", "/api/v1/presentations/"+p.ID+"/results", nil)
	if f.code != 200 || !strings.Contains(string(f.body), `"spread"`) {
		t.Fatalf("results: %d", f.code)
	}

	// Below the minimum group size the figures are withheld.
	q := e.admin.createPres(breakdownDeck())
	mustControl(t, e.admin, q.ID, "start")
	answerAll(t, e, e.admin, q.ID, q.Code, map[string]int{"hr": 2})
	r = e.admin.do("GET", "/api/v1/presentations/"+q.ID+"/results/export/csv?spread=1", nil)
	if !strings.Contains(string(r.body), "suppressed: fewer than 3 answers") || strings.Contains(string(r.body), "multiple_choice,Department,HR,,") {
		t.Fatalf("small group not suppressed:\n%s", r.body)
	}
}
