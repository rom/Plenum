package qrcode

import (
	"errors"
	"fmt"

	"rsc.io/qr"
)

// PNG returns a black on white PNG image of text (8 pixels per module, with
// the quiet zone), for tools that cannot insert SVG such as Google Slides.
func PNG(text string) ([]byte, error) {
	if text == "" || len(text) > MaxInput {
		return nil, errors.New("qrcode: input must be 1-1024 bytes")
	}
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return nil, fmt.Errorf("qrcode: %w", err)
	}
	code.Scale = 8
	return code.PNG(), nil
}
