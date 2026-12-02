package examples

import "testing"

func TestLoad_ChartExampleShowsSeveralTypes(t *testing.T) {
	ex, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	types := map[string]bool{}
	for _, e := range ex {
		for _, s := range e.Presentation.Slides {
			if s.DataChart != nil {
				types[s.DataChart.Type] = true
			}
		}
	}
	if len(types) < 6 {
		t.Fatalf("examples should demonstrate several chart types, got %v", types)
	}
}
