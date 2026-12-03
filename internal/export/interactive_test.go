package export

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func fptr(v float64) *float64 { return &v }
func bptr(v bool) *bool       { return &v }

func interactiveDeck() *model.Presentation {
	opts := []model.Option{{ID: "a", Label: "Alpha"}, {ID: "b", Label: "Beta"}}
	return &model.Presentation{ID: "p1", Title: "New types", Slides: []model.Slide{
		{ID: "pt", Type: model.Points, Title: "Spend", Options: opts, Budget: 100},
		{ID: "nu", Type: model.Number, Title: "Guess", MinValue: 0, MaxValue: 100, Step: 1, Unit: "kg", CorrectValue: fptr(42)},
		{ID: "mx", Type: model.Matrix, Title: "Place", Options: opts},
		{ID: "pn", Type: model.Pin, Title: "Where", MaxPins: 2},
		{ID: "fm", Type: model.Form, Title: "Sign up", Fields: []model.FormField{
			{ID: "name", Label: "Name", Kind: model.ShortText},
			{ID: "team", Label: "Team", Kind: model.MultiChoice, Options: opts},
			{ID: "ok", Label: "Agree", Kind: model.Checkbox},
			{ID: "age", Label: "Age", Kind: model.NumberField},
			{ID: "mail", Label: "E-mail", Kind: model.Email},
		}},
	}}
}

func TestBuild_InteractiveTypes(t *testing.T) {
	p := interactiveDeck()
	res := &store.Results{Responses: []store.Response{
		{SlideID: "pt", ParticipantID: "u1", Answer: model.Answer{Points: map[string]int{"a": 70, "b": 30}}},
		{SlideID: "nu", ParticipantID: "u1", Answer: model.Answer{Number: fptr(41.5)}},
		{SlideID: "mx", ParticipantID: "u1", Answer: model.Answer{Positions: map[string]model.Point{"a": {X: 2, Y: 9.5}}}},
		{SlideID: "pn", ParticipantID: "u1", Answer: model.Answer{Pins: []model.Point{{X: 0.25, Y: 0.5}}}},
		{SlideID: "fm", ParticipantID: "u2", CreatedAt: 2000, Answer: model.Answer{Fields: map[string]model.FieldValue{
			"name": {Text: "=HYPERLINK(\"http://x\")"}, "team": {Choices: []string{"b", "a"}}, "ok": {Bool: bptr(true)}, "age": {Number: fptr(30)}, "mail": {Text: "x@y.se"}}}},
		{SlideID: "fm", ParticipantID: "u1", CreatedAt: 1000, Answer: model.Answer{Fields: map[string]model.FieldValue{"ok": {Bool: bptr(false)}}}},
		{SlideID: "fm", ParticipantID: "u3", Round: 1, Answer: model.Answer{Fields: map[string]model.FieldValue{"name": {Text: "old round"}}}},
	}}
	current := map[string]*live.Results{
		"pt": {Points: []live.PointsResult{{Label: "Alpha", Average: 70, Total: 70, Count: 1}}},
		"nu": {Number: &live.NumberResult{Count: 1, Mean: 41.5, Median: 41.5, Min: 41.5, Max: 41.5, Correct: fptr(42)}},
		"mx": {Matrix: []live.MatrixResult{{Label: "Alpha", X: 2, Y: 9.5, Count: 1}}},
		"pn": {Respondents: 1, Pins: []model.Point{{X: 0.25, Y: 0.5}}},
		"fm": {Respondents: 2, Fields: []live.FieldResult{
			{Label: "Team", Count: 1, Options: []live.OptionResult{{Label: "Alpha", Count: 1, Percent: 100}}},
			{Label: "Age", Count: 1, Stats: &live.NumberStats{Min: 30, Max: 30, Average: 30}},
			{Label: "Name", Count: 1},
		}},
	}
	sheets := Build(p, res, map[string]int{}, current)
	if len(sheets) != 5 || sheets[4].Name != "Form 5" {
		t.Fatalf("sheets %d", len(sheets))
	}
	join := func(s Sheet) string {
		var b strings.Builder
		for _, r := range s.Rows {
			b.WriteString(strings.Join(r, "|") + "\n")
		}
		return b.String()
	}
	sum, resp, form := join(sheets[0]), join(sheets[1]), join(sheets[4])
	for _, want := range []string{"1|points|Spend|Alpha|1|70|", "2|number|Guess|Mean|1|41.5 kg|", "Correct ✓||42 kg", "3|matrix|Place|Alpha|1|x 20, y 95|",
		"4|pin|Where||1||", "5|form|Sign up|Team: Alpha|1||100", "Age|1|30|", "Name|1||"} {
		if !strings.Contains(sum, want) {
			t.Errorf("summary missing %q:\n%s", want, sum)
		}
	}
	for _, want := range []string{"Alpha: 70; Beta: 30", "41.5 kg", "Alpha: (20, 95)", "(0.25, 0.5)", "Team: Beta; Alpha", "Agree: no", "Age: 30"} {
		if !strings.Contains(resp, want) {
			t.Errorf("responses missing %q:\n%s", want, resp)
		}
	}
	lines := strings.Split(strings.TrimSpace(form), "\n")
	if len(lines) != 3 || lines[0] != "Participant|Round|Time (UTC)|Name|Team|Agree|Age|E-mail" {
		t.Fatalf("form sheet:\n%s", form)
	}
	// Oldest first; the older round is not exported; e-mail is kept.
	if !strings.HasSuffix(lines[1], "|||no||") || !strings.Contains(lines[2], "Beta; Alpha|yes|30|x@y.se") || strings.Contains(form, "old round") {
		t.Errorf("form rows:\n%s", form)
	}
	// No form slides: no extra sheets; nil results still give headers.
	if s := Build(&model.Presentation{}, nil, nil, nil); len(s) != 4 {
		t.Fatal("extra sheets")
	}
	if s := Build(p, nil, nil, nil); len(s) != 5 || len(s[4].Rows) != 1 {
		t.Fatal("nil results form sheet")
	}
}

func TestFormSheet_Security(t *testing.T) {
	p := interactiveDeck()
	res := &store.Results{Responses: []store.Response{{SlideID: "fm", ParticipantID: "secret-pid", Answer: model.Answer{Fields: map[string]model.FieldValue{
		"name": {Text: "=1+cmd|' /C calc'!A0"}, "mail": {Text: "@evil"}}}}}}
	sheets := Build(p, res, nil, nil)
	var csv bytes.Buffer
	if err := WriteCSV(&csv, sheets); err != nil {
		t.Fatal(err)
	}
	out := csv.String()
	if strings.Contains(out, "secret-pid") || !strings.Contains(out, "'=1+cmd") || !strings.Contains(out, "'@evil") {
		t.Fatalf("csv not safe:\n%s", out)
	}
	var x bytes.Buffer
	if err := WriteXLSX(&x, sheets); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(x.Bytes()), int64(x.Len()))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range zr.File {
		if f.Name != "xl/worksheets/sheet5.xml" {
			continue
		}
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		found = strings.Contains(string(b), "&#39;=1+cmd") || strings.Contains(string(b), "'=1+cmd")
	}
	if !found {
		t.Fatal("xlsx form sheet missing or unsafe")
	}
}

func TestDescribeInteractive_Edge(t *testing.T) {
	p := interactiveDeck()
	for i := range p.Slides {
		if got := describe(&p.Slides[i], model.Answer{}); got != "" {
			t.Errorf("%s: empty answer gave %q", p.Slides[i].Type, got)
		}
	}
	nu := model.Slide{Type: model.Number}
	if describe(&nu, model.Answer{Number: fptr(-3.25)}) != "-3.25" {
		t.Error("number without unit")
	}
	fd := &model.FormField{Kind: model.Date}
	if fieldText(fd, model.FieldValue{Text: "2026-01-02"}) != "2026-01-02" {
		t.Error("date")
	}
	// Unknown result shape falls through to the generic summary row.
	if _, ok := summaryInteractive("1", &nu, &live.Results{}); ok {
		t.Error("empty results treated as interactive")
	}
	rows, ok := summaryInteractive("1", &nu, &live.Results{Fields: []live.FieldResult{{Label: "R", Count: 2, Options: []live.OptionResult{{Label: "5", Count: 2, Percent: 100}}, Stats: &live.NumberStats{Average: 5}}}})
	if !ok || rows[0][3] != "R: 5" || rows[0][5] != "5" {
		t.Fatalf("%v", rows)
	}
}
