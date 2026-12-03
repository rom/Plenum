package export

// Word (WordprocessingML) report: a dependency-free writer of the Office
// Open XML subset needed for headings, paragraphs, tables, bullet lists
// and PNG pictures, from the flowing elements of docflow.go. All text goes
// through xmlEscape; no fields, macros, hyperlinks or external
// relationships are written.

import (
	"archive/zip"
	"fmt"
	"io"
	"strings"
)

const (
	wNS = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" ` +
		`xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" ` +
		`xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"`
	docRelNS = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
	// twips of the text width (flowWidth points).
	docxTextTwips = int(flowWidth * 20)
)

// docxRun is a text run; line breaks inside s are dropped.
func docxRun(s string, bold bool, color string) string {
	var rpr strings.Builder
	if bold {
		rpr.WriteString(`<w:b/>`)
	}
	if color != "" {
		rpr.WriteString(`<w:color w:val="` + rgb(color) + `"/>`)
	}
	r := `<w:r>`
	if rpr.Len() > 0 {
		r += `<w:rPr>` + rpr.String() + `</w:rPr>`
	}
	return r + `<w:t xml:space="preserve">` + xmlEscape(strings.Join(strings.Fields(s), " ")) + `</w:t></w:r>`
}

func docxPara(style, body, jc string) string {
	ppr := ""
	if style != "" || jc != "" {
		ppr = `<w:pPr>`
		if style != "" {
			ppr += `<w:pStyle w:val="` + style + `"/>`
		}
		if jc != "" {
			ppr += `<w:jc w:val="` + jc + `"/>`
		}
		ppr += `</w:pPr>`
	}
	return `<w:p>` + ppr + body + `</w:p>`
}

func docxTable(head []string, rows [][]string, header bool) string {
	n := len(head)
	var b strings.Builder
	b.WriteString(`<w:tbl><w:tblPr><w:tblStyle w:val="PlenumTable"/><w:tblW w:w="5000" w:type="pct"/><w:tblLook w:val="04A0" w:firstRow="1" w:lastRow="0" w:firstColumn="1" w:lastColumn="0" w:noHBand="0" w:noVBand="1"/></w:tblPr><w:tblGrid>`)
	cw := docxTextTwips / max(1, n)
	for range n {
		fmt.Fprintf(&b, `<w:gridCol w:w="%d"/>`, cw)
	}
	b.WriteString(`</w:tblGrid>`)
	row := func(cells []string, bold, isHeader bool) {
		b.WriteString(`<w:tr>`)
		if isHeader {
			b.WriteString(`<w:trPr><w:tblHeader/></w:trPr>`)
		}
		for i := 0; i < n; i++ {
			v := ""
			if i < len(cells) {
				v = cells[i]
			}
			jc := ""
			if i > 0 {
				jc = "right"
			}
			shade := ""
			if isHeader {
				shade = `<w:shd w:val="clear" w:color="auto" w:fill="E7E7E7"/>`
			}
			fmt.Fprintf(&b, `<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/>%s</w:tcPr>%s</w:tc>`, cw, shade, docxPara("", docxRun(v, bold, ""), jc))
		}
		b.WriteString(`</w:tr>`)
	}
	row(head, true, header)
	for _, r := range rows {
		row(r, false, false)
	}
	b.WriteString(`</w:tbl>`)
	return b.String()
}

func docxImage(id int, rel string, e *flowElem) string {
	cx, cy := emu(e.ptW), emu(e.ptH)
	return fmt.Sprintf(`<w:p><w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="%d" cy="%d"/><wp:docPr id="%d" name="Chart %d" descr="%s"/>`+
		`<wp:cNvGraphicFramePr><a:graphicFrameLocks noChangeAspect="1"/></wp:cNvGraphicFramePr><a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture">`+
		`<pic:pic><pic:nvPicPr><pic:cNvPr id="%d" name="chart%d.png" descr="%s"/><pic:cNvPicPr/></pic:nvPicPr><pic:blipFill><a:blip r:embed="%s"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>`+
		`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`,
		cx, cy, id, id, xmlEscape(e.alt), id, id, xmlEscape(e.alt), rel, cx, cy)
}

func docxStyles(rep *Report) string {
	lang := xmlEscape(rep.Lang)
	text, muted, primary := rgb(rep.Colors.Text), rgb(rep.Colors.Muted), rgb(rep.Colors.Primary)
	// A dark theme's text colour is unreadable on white paper.
	if luminance(rep.Colors.BG) < 0.4 {
		text, muted, primary = "1F1F1F", "555555", "1F1F1F"
	}
	style := func(id, name, based, ppr, rpr string) string {
		s := `<w:style w:type="paragraph" w:styleId="` + id + `"><w:name w:val="` + name + `"/>`
		if based != "" {
			s += `<w:basedOn w:val="` + based + `"/><w:next w:val="Normal"/>`
		}
		return s + `<w:qFormat/><w:pPr>` + ppr + `</w:pPr><w:rPr>` + rpr + `</w:rPr></w:style>`
	}
	return xmlHd + `<w:styles ` + wNS + `><w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Arial" w:hAnsi="Arial" w:eastAsia="Arial" w:cs="Arial"/>` +
		`<w:sz w:val="21"/><w:szCs w:val="21"/><w:lang w:val="` + lang + `"/></w:rPr></w:rPrDefault><w:pPrDefault><w:pPr><w:spacing w:after="120" w:line="276" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>` +
		style("Normal", "Normal", "", "", `<w:color w:val="`+text+`"/>`) +
		style("Title", "Title", "Normal", `<w:spacing w:after="80"/><w:outlineLvl w:val="0"/>`, `<w:b/><w:color w:val="`+primary+`"/><w:sz w:val="44"/><w:szCs w:val="44"/>`) +
		style("Heading1", "heading 1", "Normal", `<w:keepNext/><w:spacing w:before="360" w:after="120"/><w:outlineLvl w:val="0"/>`, `<w:b/><w:color w:val="`+primary+`"/><w:sz w:val="32"/><w:szCs w:val="32"/>`) +
		style("Heading2", "heading 2", "Normal", `<w:keepNext/><w:spacing w:before="200" w:after="80"/><w:outlineLvl w:val="1"/>`, `<w:b/><w:sz w:val="24"/><w:szCs w:val="24"/>`) +
		style("Muted", "Subtle", "Normal", "", `<w:color w:val="`+muted+`"/>`) +
		style("ListBullet", "List Bullet", "Normal", `<w:spacing w:after="60"/><w:ind w:left="360" w:hanging="360"/>`, "") +
		`<w:style w:type="table" w:styleId="PlenumTable"><w:name w:val="Plenum Table"/><w:tblPr><w:tblBorders>` +
		`<w:top w:val="single" w:sz="4" w:space="0" w:color="BFBFBF"/><w:bottom w:val="single" w:sz="4" w:space="0" w:color="BFBFBF"/>` +
		`<w:insideH w:val="single" w:sz="4" w:space="0" w:color="BFBFBF"/></w:tblBorders><w:tblCellMar><w:left w:w="80" w:type="dxa"/><w:right w:w="80" w:type="dxa"/></w:tblCellMar></w:tblPr></w:style>` +
		`</w:styles>`
}

// luminance is the relative luminance of a hex colour (0 black, 1 white).
func luminance(hex string) float64 {
	c := hexColor(hex)
	return (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255
}

// WriteDOCX renders the report as a Word document (A4 portrait).
func WriteDOCX(w io.Writer, rep *Report) error {
	flow, err := buildFlow(rep)
	if err != nil {
		return err
	}
	var body strings.Builder
	var media [][]byte
	docRels := [][2]string{{docRelNS + "styles", "styles.xml"}}
	img := 0
	for i := range flow {
		e := &flow[i]
		switch e.kind {
		case flowHeading:
			style := []string{"Title", "Heading1", "Heading2"}[min(e.level, 2)]
			body.WriteString(docxPara(style, docxRun(e.text, false, ""), ""))
		case flowPara:
			style := ""
			if e.muted {
				style = "Muted"
			}
			body.WriteString(docxPara(style, docxRun(e.text, e.bold, ""), ""))
		case flowList:
			for _, it := range e.items {
				body.WriteString(docxPara("ListBullet", docxRun("• "+it, false, ""), ""))
			}
		case flowTable:
			body.WriteString(docxTable(e.head, e.rows, e.keepHeader))
			body.WriteString(docxPara("", "", ""))
		case flowImage:
			img++
			media = append(media, e.png)
			docRels = append(docRels, [2]string{docRelNS + "image", fmt.Sprintf("media/chart%d.png", img)})
			body.WriteString(docxImage(img, fmt.Sprintf("rId%d", len(docRels)), e))
		}
	}
	// A4 portrait, 2 cm margins.
	body.WriteString(`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1134" w:right="1134" w:bottom="1134" w:left="1134" w:header="567" w:footer="567" w:gutter="0"/></w:sectPr>`)
	created := rep.Created.UTC().Format("2006-01-02T15:04:05Z")
	files := []struct{ name, body string }{
		{"[Content_Types].xml", xmlHd + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>` +
			`<Default Extension="png" ContentType="image/png"/>` +
			`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
			`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>` +
			`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>` +
			`<Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/></Types>`},
		{"_rels/.rels", rels([2]string{docRelNS + "officeDocument", "word/document.xml"},
			[2]string{"http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties", "docProps/core.xml"},
			[2]string{docRelNS + "extended-properties", "docProps/app.xml"})},
		{"docProps/core.xml", xmlHd + `<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` +
			`<dc:title>` + xmlEscape(rep.Title+" – "+rep.subtitle()) + `</dc:title><dc:creator>Plenum</dc:creator><dc:language>` + xmlEscape(rep.Lang) + `</dc:language>` +
			`<dcterms:created xsi:type="dcterms:W3CDTF">` + created + `</dcterms:created><dcterms:modified xsi:type="dcterms:W3CDTF">` + created + `</dcterms:modified></cp:coreProperties>`},
		{"docProps/app.xml", xmlHd + `<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"><Application>Plenum</Application></Properties>`},
		{"word/document.xml", xmlHd + `<w:document ` + wNS + `><w:body>` + body.String() + `</w:body></w:document>`},
		{"word/_rels/document.xml.rels", rels(docRels...)},
		{"word/styles.xml", docxStyles(rep)},
	}
	z := zip.NewWriter(w)
	for _, f := range files {
		fw, err := z.Create(f.name)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(fw, f.body); err != nil {
			return err
		}
	}
	for i, m := range media {
		fw, err := z.Create(fmt.Sprintf("word/media/chart%d.png", i+1))
		if err != nil {
			return err
		}
		if _, err := fw.Write(m); err != nil {
			return err
		}
	}
	return z.Close()
}
