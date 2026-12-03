package convert

import (
	"bytes"
	"errors"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
)

// Limits for pictures extracted from documents. Decoding needs about four
// bytes per pixel, so the pixel limit is stricter than for direct uploads
// (which are stored as uploaded, never decoded).
const (
	MaxImageSide   = 8192
	MaxImagePixels = 16_777_216 // 4096 × 4096
)

// ErrImage is returned for pictures that are not a safe raster image within
// the limits.
var ErrImage = errors.New("convert: unsupported or oversized image")

// SanitizeImage validates an untrusted picture and re-encodes it. Only PNG,
// JPEG and GIF are accepted (never SVG, EMF/WMF, TIFF or anything that can
// carry scripts); the dimensions are checked from the header before any
// pixel is decoded. Re-encoding drops all metadata (EXIF, GPS positions,
// comments, embedded profiles) and any trailing data. JPEG stays JPEG; PNG
// and GIF (first frame) become PNG.
func SanitizeImage(data []byte) (mime string, out []byte, err error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", nil, ErrImage
	}
	if format != "png" && format != "jpeg" && format != "gif" {
		return "", nil, ErrImage
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > MaxImageSide || cfg.Height > MaxImageSide || cfg.Width*cfg.Height > MaxImagePixels {
		return "", nil, ErrImage
	}
	var img image.Image
	switch format {
	case "png":
		img, err = png.Decode(bytes.NewReader(data))
	case "jpeg":
		img, err = jpeg.Decode(bytes.NewReader(data))
	default:
		img, err = gif.Decode(bytes.NewReader(data))
	}
	if err != nil {
		return "", nil, ErrImage
	}
	var buf bytes.Buffer
	if format == "jpeg" {
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88})
		mime = "image/jpeg"
	} else {
		err = png.Encode(&buf, img)
		mime = "image/png"
	}
	if err != nil {
		return "", nil, ErrImage
	}
	return mime, buf.Bytes(), nil
}
