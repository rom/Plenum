package pdf

import (
	"bytes"
	"strings"
	"testing"
)

func TestTextUp(t *testing.T) {
	d := New(200, 100)
	p := d.AddPage()
	p.TextUp(50, 90, Bold, 12, Hex("#112233"), "Up")
	p.TextUp(50, 90, Bold, 12, Hex("#112233"), "")
	out := p.buf.String()
	if !strings.Contains(out, "0 1 -1 0 50 10 Tm (Up) Tj") || strings.Count(out, "Tm") != 1 {
		t.Fatalf("rotated text operators: %q", out)
	}
	var buf bytes.Buffer
	if _, err := d.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
}
