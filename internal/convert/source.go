// Package convert turns existing material into interactive presentations:
// slides (PowerPoint .pptx or Markdown/plain outlines) into question drafts,
// and conversations (Q&A, open answers, meeting transcripts) into summary
// slides. All heuristics are deterministic and run locally; no data leaves
// the server.
package convert

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/rom/plenum/internal/textutil"
)

// SourceSlide is the text content of one slide.
type SourceSlide struct {
	Title   string   `json:"title"`
	Bullets []string `json:"bullets"`
	// Notes are the slide's speaker notes (PowerPoint only).
	Notes string `json:"notes,omitempty"`
	// ImageData is the raw bytes of the slide's main picture (PowerPoint
	// only), unvalidated: callers must pass it through SanitizeImage before
	// storing it. Never serialised.
	ImageData []byte `json:"-"`
	// Image is the stored reference (/media/<id>) of the main picture, set
	// by the caller after it validated and stored ImageData.
	Image string `json:"image,omitempty"`
}

// Limits protecting against malicious archives.
const (
	MaxPPTXBytes     = 50 << 20
	MaxSlideXMLBytes = 4 << 20
	MaxTotalXMLBytes = 64 << 20
	MaxSourceSlides  = 200
	MaxBullets       = 12
	MaxOutlineBytes  = 512 << 10
)

// ErrInvalid is returned for unreadable input.
var ErrInvalid = errors.New("convert: unsupported or corrupt file")

// ParsePPTX extracts titles, bullet text, speaker notes and the main
// picture of every slide from a .pptx file. See pptx.go for the archive
// handling and its limits.
func ParsePPTX(data []byte) ([]SourceSlide, error) {
	return parsePPTX(data)
}

// picRef is a picture placed on a slide: its relationship id and its
// on-slide area (EMU²), used to choose the main picture.
type picRef struct {
	rid  string
	area float64
}

// parseSlideXML walks DrawingML: shapes (p:sp) contain paragraphs (a:p)
// which contain runs with text (a:t). The title placeholder is identified by
// <p:ph type="title|ctrTitle"/>. Pictures (p:pic) reference their image
// through <a:blip r:embed="rIdN"/> and are sized by <a:ext cx cy/>.
func parseSlideXML(raw []byte) (SourceSlide, []picRef, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = true
	var s SourceSlide
	var pics []picRef
	var inShape, isTitle, inText, inPic bool
	var para strings.Builder
	var shapeParas []string
	var cur picRef
	depth := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return s, nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth > 256 {
				return s, nil, fmt.Errorf("%w: nesting too deep", ErrInvalid)
			}
			switch t.Name.Local {
			case "sp":
				inShape, isTitle, shapeParas = true, false, nil
			case "pic":
				inPic, cur = true, picRef{}
			case "blip":
				if inPic {
					for _, a := range t.Attr {
						if a.Name.Local == "embed" {
							cur.rid = a.Value
						}
					}
				}
			case "ext":
				if inPic && cur.area == 0 {
					var cx, cy float64
					for _, a := range t.Attr {
						v, _ := strconv.ParseFloat(a.Value, 64)
						switch a.Name.Local {
						case "cx":
							cx = v
						case "cy":
							cy = v
						}
					}
					if cx > 0 && cy > 0 && cx < 1e12 && cy < 1e12 {
						cur.area = cx * cy
					}
				}
			case "ph":
				for _, a := range t.Attr {
					if a.Name.Local == "type" && (a.Value == "title" || a.Value == "ctrTitle") {
						isTitle = true
					}
				}
			case "p":
				para.Reset()
			case "t":
				inText = true
			case "br":
				para.WriteByte(' ')
			}
		case xml.EndElement:
			depth--
			switch t.Name.Local {
			case "t":
				inText = false
			case "pic":
				if inPic && cur.rid != "" && len(pics) < maxPicsPerSlide {
					pics = append(pics, cur)
				}
				inPic = false
			case "p":
				if inShape {
					if line := textutil.Line(para.String(), 300); line != "" {
						shapeParas = append(shapeParas, line)
					}
				}
			case "sp":
				if isTitle && s.Title == "" {
					s.Title = strings.Join(shapeParas, " ")
				} else {
					s.Bullets = append(s.Bullets, shapeParas...)
				}
				inShape = false
			}
		case xml.CharData:
			if inText {
				para.Write(t)
			}
		}
	}
	if s.Title == "" && len(s.Bullets) > 0 {
		s.Title, s.Bullets = s.Bullets[0], s.Bullets[1:]
	}
	if len(s.Bullets) > MaxBullets {
		s.Bullets = s.Bullets[:MaxBullets]
	}
	return s, pics, nil
}

var bulletRe = regexp.MustCompile(`^\s*(?:[-*•–+]|\d{1,3}[.)])\s+(.*)$`)

// ParseOutline reads a Markdown or plain-text outline. Headings ("# ...")
// and "---" separators start new slides; bullet lines become bullets; other
// lines become the title if the slide has none yet, else bullets.
func ParseOutline(text string) ([]SourceSlide, error) {
	if len(text) > MaxOutlineBytes {
		return nil, fmt.Errorf("%w: outline too large", ErrInvalid)
	}
	var out []SourceSlide
	var cur *SourceSlide
	flush := func() {
		if cur != nil && (cur.Title != "" || len(cur.Bullets) > 0) {
			if cur.Title == "" {
				cur.Title, cur.Bullets = cur.Bullets[0], cur.Bullets[1:]
			}
			if len(cur.Bullets) > MaxBullets {
				cur.Bullets = cur.Bullets[:MaxBullets]
			}
			out = append(out, *cur)
		}
		cur = nil
	}
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "---") || strings.HasPrefix(line, "==="):
			flush()
		case line == "" || strings.Trim(line, "-*•–+") == "":
			// Blank lines and empty bullet markers carry no content.
			continue
		case strings.HasPrefix(line, "#"):
			flush()
			cur = &SourceSlide{Title: textutil.Line(strings.TrimLeft(line, "# "), 300)}
		default:
			if cur == nil {
				cur = &SourceSlide{}
			}
			if m := bulletRe.FindStringSubmatch(line); m != nil {
				if b := textutil.Line(m[1], 300); b != "" {
					cur.Bullets = append(cur.Bullets, b)
				}
			} else if cur.Title == "" {
				cur.Title = textutil.Line(line, 300)
			} else {
				cur.Bullets = append(cur.Bullets, textutil.Line(line, 300))
			}
		}
		if len(out) >= MaxSourceSlides {
			break
		}
	}
	flush()
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: no content found", ErrInvalid)
	}
	if len(out) > MaxSourceSlides {
		out = out[:MaxSourceSlides]
	}
	return out, nil
}
