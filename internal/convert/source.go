// Package convert turns existing material into interactive presentations:
// slides (PowerPoint .pptx or Markdown/plain outlines) into question drafts,
// and conversations (Q&A, open answers, meeting transcripts) into summary
// slides. All heuristics are deterministic and run locally; no data leaves
// the server.
package convert

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/rom/plenum/internal/textutil"
)

// SourceSlide is the text content of one slide.
type SourceSlide struct {
	Title   string   `json:"title"`
	Bullets []string `json:"bullets"`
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

var slideName = regexp.MustCompile(`^ppt/slides/slide(\d+)\.xml$`)

// ParsePPTX extracts titles and bullet text from a .pptx file.
func ParsePPTX(data []byte) ([]SourceSlide, error) {
	if len(data) > MaxPPTXBytes {
		return nil, fmt.Errorf("%w: file too large", ErrInvalid)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	type entry struct {
		n int
		f *zip.File
	}
	var files []entry
	for _, f := range zr.File {
		name := path.Clean(f.Name)
		m := slideName.FindStringSubmatch(name)
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || n > 10000 {
			continue
		}
		files = append(files, entry{n, f})
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%w: no slides found", ErrInvalid)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].n < files[j].n })
	if len(files) > MaxSourceSlides {
		files = files[:MaxSourceSlides]
	}
	var total int64
	out := make([]SourceSlide, 0, len(files))
	for _, e := range files {
		rc, err := e.f.Open()
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		// Bound decompressed size regardless of what the header claims.
		raw, err := io.ReadAll(io.LimitReader(rc, MaxSlideXMLBytes+1))
		rc.Close()
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		if len(raw) > MaxSlideXMLBytes {
			return nil, fmt.Errorf("%w: slide too large", ErrInvalid)
		}
		total += int64(len(raw))
		if total > MaxTotalXMLBytes {
			return nil, fmt.Errorf("%w: presentation too large", ErrInvalid)
		}
		s, err := parseSlideXML(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// parseSlideXML walks DrawingML: shapes (p:sp) contain paragraphs (a:p)
// which contain runs with text (a:t). The title placeholder is identified by
// <p:ph type="title|ctrTitle"/>.
func parseSlideXML(raw []byte) (SourceSlide, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = true
	var s SourceSlide
	var inShape, isTitle, inText bool
	var para strings.Builder
	var shapeParas []string
	depth := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return s, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth > 256 {
				return s, fmt.Errorf("%w: nesting too deep", ErrInvalid)
			}
			switch t.Name.Local {
			case "sp":
				inShape, isTitle, shapeParas = true, false, nil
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
	return s, nil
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
