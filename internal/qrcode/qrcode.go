// Package qrcode renders join QR codes as compact, scalable SVG.
package qrcode

import (
	"errors"
	"fmt"
	"strings"

	"rsc.io/qr"
)

// MaxInput bounds the encoded text.
const MaxInput = 1024

// SVG returns an SVG document for text with a quiet zone of 4 modules. fg
// and bg are CSS colours (validated by the caller); empty values default to
// black on white, which scans best on projectors.
func SVG(text, fg, bg string) ([]byte, error) {
	if text == "" || len(text) > MaxInput {
		return nil, errors.New("qrcode: input must be 1-1024 bytes")
	}
	if fg == "" {
		fg = "#000000"
	}
	if bg == "" {
		bg = "#ffffff"
	}
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return nil, fmt.Errorf("qrcode: %w", err)
	}
	const quiet = 4
	n := code.Size + 2*quiet
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges" role="img" aria-label="QR code">`, n, n)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="%s"/><path fill="%s" d="`, n, n, bg, fg)
	for y := 0; y < code.Size; y++ {
		for x := 0; x < code.Size; {
			if !code.Black(x, y) {
				x++
				continue
			}
			start := x
			for x < code.Size && code.Black(x, y) {
				x++
			}
			fmt.Fprintf(&b, "M%d %dh%dv1h-%dz", start+quiet, y+quiet, x-start, x-start)
		}
	}
	b.WriteString(`"/></svg>`)
	return []byte(b.String()), nil
}
