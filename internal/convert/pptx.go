package convert

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

// Further limits for PowerPoint archives. A .pptx is an untrusted zip
// archive: every part is read through a size-limited reader (the sizes the
// zip headers claim are never trusted), parts are only looked up by exact,
// cleaned names under ppt/, relationship targets that leave the package
// (absolute URLs, TargetMode="External", "../" escapes) are ignored, and
// encoding/xml never resolves external entities or DTDs.
const (
	// MaxZipEntries bounds the number of parts in the archive.
	MaxZipEntries = 5000
	// MaxRelsBytes bounds one relationships part.
	MaxRelsBytes = 1 << 20
	// MaxImagePartBytes bounds one picture read from ppt/media.
	MaxImagePartBytes = 16 << 20
	// MaxTotalImageBytes bounds all pictures read from one archive;
	// pictures past the budget are skipped, not fatal.
	MaxTotalImageBytes = 96 << 20
	maxPicsPerSlide    = 64
)

var slideName = regexp.MustCompile(`^ppt/slides/slide(\d+)\.xml$`)

// zipIndex maps cleaned part names to archive entries.
type zipIndex map[string]*zip.File

// indexZip lists the archive's parts, skipping names that are not already
// clean relative paths (backslashes, absolute paths, "..").
func indexZip(zr *zip.Reader) (zipIndex, error) {
	if len(zr.File) > MaxZipEntries {
		return nil, fmt.Errorf("%w: too many parts in the archive", ErrInvalid)
	}
	idx := make(zipIndex, len(zr.File))
	for _, f := range zr.File {
		n := f.Name
		if n == "" || strings.ContainsAny(n, "\\\x00") || strings.HasPrefix(n, "/") || path.Clean(n) != n || strings.HasPrefix(n, "..") {
			continue
		}
		if _, dup := idx[n]; !dup {
			idx[n] = f
		}
	}
	return idx, nil
}

// readPart reads at most limit bytes of f; ok is false when the part is
// larger than limit.
func readPart(f *zip.File, limit int64) (data []byte, ok bool, err error) {
	if f.UncompressedSize64 > uint64(limit) {
		return nil, false, nil
	}
	rc, err := f.Open()
	if err != nil {
		return nil, false, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	defer rc.Close()
	raw, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, false, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if int64(len(raw)) > limit {
		return nil, false, nil
	}
	return raw, true, nil
}

// relationship is one entry of an OPC .rels part.
type relationship struct {
	ID         string `xml:"Id,attr"`
	Type       string `xml:"Type,attr"`
	Target     string `xml:"Target,attr"`
	TargetMode string `xml:"TargetMode,attr"`
}

func parseRels(raw []byte) (map[string]relationship, error) {
	var doc struct {
		Rels []relationship `xml:"Relationship"`
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = true
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("%w: relationships: %v", ErrInvalid, err)
	}
	out := make(map[string]relationship, len(doc.Rels))
	for _, r := range doc.Rels {
		if r.ID != "" {
			out[r.ID] = r
		}
	}
	return out, nil
}

// resolveTarget resolves a relationship target relative to the directory
// of the source part and returns the part name, or "" when the target
// points outside the package or outside the required prefix.
func resolveTarget(baseDir string, r relationship, prefix string) string {
	t := r.Target
	if strings.EqualFold(r.TargetMode, "External") || t == "" || strings.ContainsAny(t, "\\\x00:?#") {
		return ""
	}
	var name string
	if strings.HasPrefix(t, "/") {
		name = path.Clean(strings.TrimPrefix(t, "/"))
	} else {
		name = path.Clean(path.Join(baseDir, t))
	}
	if name == ".." || strings.HasPrefix(name, "../") || strings.Contains(name, "/../") || !strings.HasPrefix(name, prefix) {
		return ""
	}
	return name
}

const (
	relNotes = "/notesSlide"
	relImage = "/image"
)

func parsePPTX(data []byte) ([]SourceSlide, error) {
	if len(data) > MaxPPTXBytes {
		return nil, fmt.Errorf("%w: file too large", ErrInvalid)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	idx, err := indexZip(zr)
	if err != nil {
		return nil, err
	}
	type entry struct {
		n    int
		name string
		f    *zip.File
	}
	var files []entry
	for name, f := range idx {
		m := slideName.FindStringSubmatch(name)
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || n > 10000 {
			continue
		}
		files = append(files, entry{n, name, f})
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%w: no slides found", ErrInvalid)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].n < files[j].n })
	if len(files) > MaxSourceSlides {
		files = files[:MaxSourceSlides]
	}
	var total, imgTotal int64
	images := map[string][]byte{} // part name -> bytes (pictures reused across slides)
	readXML := func(f *zip.File, limit int64, what string) ([]byte, error) {
		raw, ok, err := readPart(f, limit)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("%w: %s too large", ErrInvalid, what)
		}
		total += int64(len(raw))
		if total > MaxTotalXMLBytes {
			return nil, fmt.Errorf("%w: presentation too large", ErrInvalid)
		}
		return raw, nil
	}
	out := make([]SourceSlide, 0, len(files))
	for _, e := range files {
		raw, err := readXML(e.f, MaxSlideXMLBytes, "slide")
		if err != nil {
			return nil, err
		}
		s, pics, err := parseSlideXML(raw)
		if err != nil {
			return nil, err
		}
		// Relationships are optional: a slide without them has no notes
		// and no pictures.
		relName := "ppt/slides/_rels/" + path.Base(e.name) + ".rels"
		if rf := idx[relName]; rf != nil {
			rraw, err := readXML(rf, MaxRelsBytes, "relationships part")
			if err != nil {
				return nil, err
			}
			rels, err := parseRels(rraw)
			if err != nil {
				return nil, err
			}
			if err := attachNotes(&s, rels, idx, readXML); err != nil {
				return nil, err
			}
			s.ImageData = mainPicture(pics, rels, idx, images, &imgTotal)
		}
		out = append(out, s)
	}
	return out, nil
}

// attachNotes reads the slide's notes part, if any, into s.Notes.
func attachNotes(s *SourceSlide, rels map[string]relationship, idx zipIndex, readXML func(*zip.File, int64, string) ([]byte, error)) error {
	ids := make([]string, 0, len(rels))
	for id := range rels {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		r := rels[id]
		if !strings.HasSuffix(r.Type, relNotes) {
			continue
		}
		name := resolveTarget("ppt/slides", r, "ppt/notesSlides/")
		f := idx[name]
		if name == "" || f == nil {
			continue
		}
		raw, err := readXML(f, MaxSlideXMLBytes, "notes")
		if err != nil {
			return err
		}
		notes, err := parseNotesXML(raw)
		if err != nil {
			return err
		}
		s.Notes = notes
		return nil
	}
	return nil
}

// parseNotesXML returns the text of the body placeholder of a notes slide
// (the speaker notes), one paragraph per line. The slide thumbnail, slide
// number, header and footer placeholders are skipped.
func parseNotesXML(raw []byte) (string, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = true
	var lines []string
	var para strings.Builder
	var inShape, isBody, inText bool
	var shapeLines []string
	depth := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("%w: notes: %v", ErrInvalid, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth > 256 {
				return "", fmt.Errorf("%w: nesting too deep", ErrInvalid)
			}
			switch t.Name.Local {
			case "sp":
				inShape, isBody, shapeLines = true, false, nil
			case "ph":
				for _, a := range t.Attr {
					if a.Name.Local == "type" && a.Value == "body" {
						isBody = true
					}
				}
			case "p":
				para.Reset()
			case "t":
				inText = true
			case "br":
				para.WriteByte('\n')
			}
		case xml.EndElement:
			depth--
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				if inShape {
					shapeLines = append(shapeLines, para.String())
				}
			case "sp":
				if isBody {
					lines = append(lines, shapeLines...)
				}
				inShape = false
			}
		case xml.CharData:
			if inText {
				para.Write(t)
			}
		}
	}
	return textutil.Block(strings.Join(lines, "\n"), model.MaxNotesRunes), nil
}

// mainPicture returns the bytes of the largest picture on the slide that
// resolves to a part under ppt/media/ and fits the size limits, or nil.
// The bytes are not validated here (see SanitizeImage).
func mainPicture(pics []picRef, rels map[string]relationship, idx zipIndex, cache map[string][]byte, budget *int64) []byte {
	sort.SliceStable(pics, func(i, j int) bool { return pics[i].area > pics[j].area })
	for _, p := range pics {
		r, ok := rels[p.rid]
		if !ok || !strings.HasSuffix(r.Type, relImage) {
			continue
		}
		name := resolveTarget("ppt/slides", r, "ppt/media/")
		f := idx[name]
		if name == "" || f == nil {
			continue
		}
		if b, ok := cache[name]; ok {
			if b != nil {
				return b
			}
			continue
		}
		b, ok, err := readPart(f, MaxImagePartBytes)
		if err != nil || !ok || *budget+int64(len(b)) > MaxTotalImageBytes {
			cache[name] = nil
			continue
		}
		*budget += int64(len(b))
		cache[name] = b
		return b
	}
	return nil
}
