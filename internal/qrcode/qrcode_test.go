package qrcode

import (
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

func TestSVG_Valid(t *testing.T) {
	svg, err := SVG("https://plenum.example/j/123456", "", "")
	if err != nil {
		t.Fatal(err)
	}
	s := string(svg)
	if !strings.HasPrefix(s, "<svg") || !strings.Contains(s, `fill="#000000"`) || !strings.Contains(s, `fill="#ffffff"`) || !strings.Contains(s, "M") {
		t.Fatalf("unexpected svg %s", s[:80])
	}
	dec := xml.NewDecoder(bytes.NewReader(svg))
	for {
		if _, err := dec.Token(); err == io.EOF {
			break
		} else if err != nil {
			t.Fatalf("invalid XML: %v", err)
		}
	}
	if strings.Contains(s, "<script") {
		t.Fatal("script in svg")
	}
}

func TestSVG_Colours(t *testing.T) {
	svg, _ := SVG("x", "#112233", "#445566")
	if !strings.Contains(string(svg), "#112233") || !strings.Contains(string(svg), "#445566") {
		t.Fatal("colours ignored")
	}
}

func TestSVG_BoundaryValue(t *testing.T) {
	if _, err := SVG("", "", ""); err == nil {
		t.Fatal("empty accepted")
	}
	if _, err := SVG(strings.Repeat("a", MaxInput+1), "", ""); err == nil {
		t.Fatal("too long accepted")
	}
	if _, err := SVG(strings.Repeat("a", MaxInput), "", ""); err != nil {
		t.Fatalf("max length rejected: %v", err)
	}
}

func TestSVG_Determinism(t *testing.T) {
	a, _ := SVG("https://x/j/1", "", "")
	b, _ := SVG("https://x/j/1", "", "")
	if !bytes.Equal(a, b) {
		t.Fatal("non-deterministic")
	}
}

func TestSVG_Encoding(t *testing.T) {
	if _, err := SVG("https://röst.se/j/1 – åäö 😀", "", ""); err != nil {
		t.Fatal(err)
	}
}
