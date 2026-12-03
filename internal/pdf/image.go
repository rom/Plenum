package pdf

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
)

// MaxImagePixels bounds decoded image size (decompression bombs).
const MaxImagePixels = 4096 * 4096

// ErrImage is returned for unsupported or oversized images.
var ErrImage = errors.New("pdf: unsupported image")

// AddImage adds a JPEG or PNG image (detected from its bytes). JPEG data is
// embedded as is; PNG is decoded and re-compressed, keeping transparency.
func (d *Doc) AddImage(data []byte) (*Image, error) {
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8}):
		return d.addJPEG(data)
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return d.addPNG(data)
	}
	return nil, ErrImage
}

func (d *Doc) register(img *Image) *Image {
	img.id = len(d.images) + 1
	d.images = append(d.images, img)
	return img
}

func checkSize(w, h int) error {
	if w <= 0 || h <= 0 || w > 1<<14 || h > 1<<14 || w*h > MaxImagePixels {
		return ErrImage
	}
	return nil
}

func (d *Doc) addJPEG(data []byte) (*Image, error) {
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, ErrImage
	}
	if err := checkSize(cfg.Width, cfg.Height); err != nil {
		return nil, err
	}
	img := &Image{W: cfg.Width, H: cfg.Height, filter: "DCTDecode", data: append([]byte(nil), data...)}
	switch cfg.ColorModel {
	case color.GrayModel:
		img.color = "DeviceGray"
	case color.CMYKModel:
		// Adobe CMYK JPEGs store inverted values.
		img.color, img.decode = "DeviceCMYK", "[1 0 1 0 1 0 1 0]"
	default:
		img.color = "DeviceRGB"
	}
	return d.register(img), nil
}

func (d *Doc) addPNG(data []byte) (*Image, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, ErrImage
	}
	if err := checkSize(cfg.Width, cfg.Height); err != nil {
		return nil, err
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrImage
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	rgb := make([]byte, 0, w*h*3)
	alpha := make([]byte, 0, w*h)
	opaque := true
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(src.At(x, y)).(color.NRGBA)
			rgb = append(rgb, c.R, c.G, c.B)
			alpha = append(alpha, c.A)
			opaque = opaque && c.A == 0xFF
		}
	}
	img := &Image{W: w, H: h, filter: "FlateDecode", color: "DeviceRGB", data: deflate(rgb)}
	if !opaque {
		img.smask = deflate(alpha)
	}
	return d.register(img), nil
}

// ImageSize returns the pixel size of a JPEG or PNG without decoding it.
func ImageSize(data []byte) (w, h int, ok bool) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || checkSize(cfg.Width, cfg.Height) != nil {
		return 0, 0, false
	}
	return cfg.Width, cfg.Height, true
}
