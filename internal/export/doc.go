package export

// Document and image exports from the shared report representation.
//
// Every export that produces a document or a picture goes through a
// *Report (see report.go): results reports, the report builder, tables
// (CSV/XLSX sheets turned into table pages by TableReport) and slide
// content (ContentReport). RenderDocument turns a Report into any of the
// formats below:
//
//   - pdf, pptx, svg, jpg: drawn page by page by the layout engine
//     (report_layout.go) through a canvas backend;
//   - docx, rtf, md: written as flowing documents from the same blocks
//     (headings, tables, lists), with charts embedded as PNG pictures
//     drawn by the same layout engine (blockPNG).
//
// A new slide type therefore only needs to produce Blocks (see
// RegisterBlocks in blocks.go) to appear in every format.

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
)

// Format describes an export format.
type Format struct {
	Name string // format value in URLs and specs
	Ext  string // file extension
	MIME string // content type
	// Image formats render one picture per page; several pages are sent
	// as a ZIP archive.
	Image bool
}

var formats = map[string]Format{
	"pdf":  {"pdf", "pdf", "application/pdf", false},
	"pptx": {"pptx", "pptx", "application/vnd.openxmlformats-officedocument.presentationml.presentation", false},
	"md":   {"md", "md", "text/markdown; charset=utf-8", false},
	"docx": {"docx", "docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", false},
	"rtf":  {"rtf", "rtf", "application/rtf", false},
	"svg":  {"svg", "svg", "image/svg+xml", true},
	"jpg":  {"jpg", "jpg", "image/jpeg", true},
}

// DocumentFormats are the formats RenderDocument writes, in menu order.
var DocumentFormats = []string{"pdf", "pptx", "docx", "rtf", "md", "svg", "jpg"}

// ExtraFormats are the document and image formats offered by every table
// export in addition to CSV and XLSX.
var ExtraFormats = []string{"pdf", "docx", "rtf", "svg", "jpg"}

// LookupFormat returns a document format by name.
func LookupFormat(name string) (Format, bool) {
	f, ok := formats[name]
	return f, ok
}

// IsDocumentFormat reports whether RenderDocument writes the format.
func IsDocumentFormat(name string) bool {
	_, ok := formats[name]
	return ok
}

// IsExtraFormat reports whether name is one of ExtraFormats.
func IsExtraFormat(name string) bool {
	for _, f := range ExtraFormats {
		if f == name {
			return true
		}
	}
	return false
}

// Limits of image exports (DoS safety): pages per export and pixels per
// page.
const (
	MaxImagePages = 60
	imageScale    = 2.0
)

// Rendered is a rendered export.
type Rendered struct {
	Data []byte
	MIME string
	// Ext is the file extension; "zip" for several pictures.
	Ext    string
	Format string
	// Truncated is set when pages were left out (image page limit).
	Truncated bool
}

// Filename returns the download name for a base name without extension:
// base.ext, or base-svg.zip for an archive of pictures.
func (r *Rendered) Filename(base string) string {
	if r.Ext == "zip" {
		return base + "-" + r.Format + ".zip"
	}
	return base + "." + r.Ext
}

// RenderDocument renders the report in a document or image format.
func RenderDocument(rep *Report, format string) (*Rendered, error) {
	f, ok := formats[format]
	if !ok {
		return nil, fmt.Errorf("export: unknown format %q", format)
	}
	var buf bytes.Buffer
	out := &Rendered{MIME: f.MIME, Ext: f.Ext, Format: f.Name}
	var err error
	switch format {
	case "pdf":
		err = WritePDF(&buf, rep)
	case "pptx":
		err = WritePPTX(&buf, rep)
	case "md":
		err = WriteMarkdown(&buf, rep)
	case "docx":
		err = WriteDOCX(&buf, rep)
	case "rtf":
		err = WriteRTF(&buf, rep)
	default:
		var pages []imagePage
		if format == "svg" {
			pages, out.Truncated = renderSVGPages(rep)
		} else {
			pages, out.Truncated, err = renderJPGPages(rep)
		}
		if err != nil {
			return nil, err
		}
		if len(pages) == 1 {
			out.Data = pages[0].data
			return out, nil
		}
		out.MIME, out.Ext = "application/zip", "zip"
		err = writeImageZip(&buf, pages, f.Ext)
	}
	if err != nil {
		return nil, err
	}
	out.Data = buf.Bytes()
	return out, nil
}

// imagePage is one rendered picture.
type imagePage struct {
	info pageInfo
	data []byte
}

// writeImageZip stores pictures as NN-title.ext, in page order.
func writeImageZip(buf *bytes.Buffer, pages []imagePage, ext string) error {
	z := zip.NewWriter(buf)
	for i, p := range pages {
		name := fmt.Sprintf("%02d", i+1)
		if s := Slug(p.info.Title); s != "" {
			name += "-" + s
		}
		f, err := z.Create(name + "." + ext)
		if err != nil {
			return err
		}
		if _, err := f.Write(p.data); err != nil {
			return err
		}
	}
	return z.Close()
}

// Slug returns a short ASCII file name part for a title (letters, digits
// and hyphens; Nordic letters are transliterated).
func Slug(title string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(title) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == 'å' || r == 'ä' || r == 'æ' || r == 'á' || r == 'à':
			b.WriteRune('a')
		case r == 'ö' || r == 'ø' || r == 'ó' || r == 'ò':
			b.WriteRune('o')
		case r == 'é' || r == 'è':
			b.WriteRune('e')
		case r == 'ü' || r == 'ú':
			b.WriteRune('u')
		default:
			if b.Len() > 0 && !strings.HasSuffix(b.String(), "-") {
				b.WriteByte('-')
			}
		}
		if b.Len() >= 40 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

// sections lists the pages of a report in order: the slides, then the Q&A
// list, the follow-up list and the trend tables.
func (rep *Report) sections() []*ReportSlide {
	out := make([]*ReportSlide, 0, len(rep.Slides)+3)
	for i := range rep.Slides {
		out = append(out, &rep.Slides[i])
	}
	if len(rep.Questions) > 0 {
		out = append(out, &ReportSlide{Title: rep.L.QA, Blocks: rep.Questions})
	}
	if len(rep.Followup) > 0 {
		out = append(out, &ReportSlide{Title: rep.L.Followup, Blocks: rep.Followup})
	}
	if rep.Trend != nil {
		out = append(out, trendSlide(rep))
	}
	return out
}

// trendSlide turns the trend section into table blocks.
func trendSlide(rep *Report) *ReportSlide {
	t, ok := trendText[rep.Lang]
	if !ok {
		t = trendText["en"]
	}
	tr := rep.Trend
	rs := &ReportSlide{Title: t.Title}
	rs.Blocks = append(rs.Blocks, Block{Kind: KindTable, Head: []string{t.Session, t.Started, t.Participants}, Rows: tr.Sessions})
	head := []string{t.Figure}
	for _, s := range tr.Sessions {
		head = append(head, s[0])
	}
	if len(head) > MaxReportCols {
		head = head[:MaxReportCols]
	}
	for _, tb := range tr.Tables {
		b := Block{Kind: KindTable, Title: tb.Title, Head: head}
		for _, r := range tb.Rows {
			if len(r) < 2 {
				continue
			}
			name := t.Metrics[r[1]]
			if name == "" {
				name = r[1]
			}
			if r[0] != "" {
				name = r[0] + ": " + name
			}
			row := append([]string{name}, r[2:]...)
			if len(row) > len(head) {
				row = row[:len(head)]
			}
			b.Rows = append(b.Rows, row)
		}
		rs.Blocks = append(rs.Blocks, b)
	}
	rs.Blocks = append(rs.Blocks, Block{Kind: KindList, Items: []string{fmt.Sprintf(t.Hidden, tr.MinGroup)}})
	return rs
}

// subtitle is the line under the report title.
func (rep *Report) subtitle() string {
	if rep.Subtitle != "" {
		return rep.Subtitle
	}
	return rep.L.Results
}
