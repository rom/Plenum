package export

// PowerPoint (PresentationML) results report: a dependency-free writer of
// the Office Open XML subset needed for slides made of rectangles, ellipses,
// lines, text boxes and one picture. The package has a single blank layout,
// a master and a theme built from the presentation's colours.

import (
	"archive/zip"
	"fmt"
	"io"
	"math"
	"strings"
)

// Slide size: 16:9, 960 × 540 points.
const (
	pptxW     = 960.0
	pptxH     = 540.0
	emuPerPt  = 12700
	maxPPTXPg = 1000
)

func emu(pt float64) int64 {
	if math.IsNaN(pt) {
		return 0
	}
	return int64(math.Round(pt * emuPerPt))
}

func rgb(hex string) string {
	if !isHex(hex) {
		return "000000"
	}
	return strings.ToUpper(hex[1:])
}

type pptxPage struct {
	bg     string
	shapes strings.Builder
	nextID int
	logo   bool
}

type pptxCanvas struct {
	pages []*pptxPage
	cur   *pptxPage
	sink  pptxPage // receives drawing beyond maxPPTXPg
}

func (c *pptxCanvas) newPage(bg string) {
	if len(c.pages) >= maxPPTXPg {
		c.sink = pptxPage{}
		c.cur = &c.sink
		return
	}
	c.cur = &pptxPage{bg: bg, nextID: 2}
	c.pages = append(c.pages, c.cur)
}

func (c *pptxCanvas) id() int {
	c.cur.nextID++
	return c.cur.nextID - 1
}

func xfrm(x, y, w, h float64, attrs string) string {
	return fmt.Sprintf(`<a:xfrm%s><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm>`, attrs, emu(x), emu(y), emu(math.Max(0, w)), emu(math.Max(0, h)))
}

func (c *pptxCanvas) shape(geom string, x, y, w, h float64, color string) {
	if w <= 0 || h <= 0 {
		return
	}
	id := c.id()
	fmt.Fprintf(&c.cur.shapes, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Shape %d"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr>%s<a:prstGeom prst="%s"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="%s"/></a:solidFill><a:ln><a:noFill/></a:ln></p:spPr></p:sp>`,
		id, id, xfrm(x, y, w, h, ""), geom, rgb(color))
}

func (c *pptxCanvas) rect(x, y, w, h float64, color string) { c.shape("rect", x, y, w, h, color) }

func (c *pptxCanvas) circle(cx, cy, r float64, color string) {
	c.shape("ellipse", cx-r, cy-r, 2*r, 2*r, color)
}

func (c *pptxCanvas) line(x1, y1, x2, y2, width float64, color string) {
	flip := ""
	if x2 < x1 {
		flip += ` flipH="1"`
	}
	if y2 < y1 {
		flip += ` flipV="1"`
	}
	id := c.id()
	fmt.Fprintf(&c.cur.shapes, `<p:cxnSp><p:nvCxnSpPr><p:cNvPr id="%d" name="Line %d"/><p:cNvCxnSpPr/><p:nvPr/></p:nvCxnSpPr><p:spPr>%s<a:prstGeom prst="line"><a:avLst/></a:prstGeom><a:ln w="%d"><a:solidFill><a:srgbClr val="%s"/></a:solidFill></a:ln></p:spPr></p:cxnSp>`,
		id, id, xfrm(math.Min(x1, x2), math.Min(y1, y2), math.Abs(x2-x1), math.Abs(y2-y1), flip), emu(width), rgb(color))
}

func (c *pptxCanvas) textLines(x, y, w, size float64, bold bool, color string, lines []string, lineH float64, al align) {
	if len(lines) == 0 || (len(lines) == 1 && lines[0] == "") {
		return
	}
	algn := map[align]string{left: "l", right: "r", center: "ctr"}[al]
	b := "0"
	if bold {
		b = "1"
	}
	// Lines are wrapped already. Left-aligned text never wraps again, so
	// glyphs wider than Helvetica's (emoji) cannot push words onto a new
	// line.
	wrap := "square"
	if al == left {
		wrap = "none"
	}
	id := c.id()
	sb := &c.cur.shapes
	// A little slack so rounding never wraps a pre-measured line.
	fmt.Fprintf(sb, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Text %d"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr><p:spPr>%s<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/></p:spPr>`+
		`<p:txBody><a:bodyPr wrap="%s" lIns="0" tIns="0" rIns="0" bIns="0" anchor="t"><a:noAutofit/></a:bodyPr><a:lstStyle/>`,
		id, id, xfrm(x-1, y, w+4, lineH*float64(len(lines))+2, ""), wrap)
	sz := max(100, int(math.Round(size*100)))
	for _, l := range lines {
		fmt.Fprintf(sb, `<a:p><a:pPr algn="%s"><a:lnSpc><a:spcPts val="%d"/></a:lnSpc><a:spcBef><a:spcPts val="0"/></a:spcBef></a:pPr>`, algn, int(math.Round(lineH*100)))
		if l == "" {
			fmt.Fprintf(sb, `<a:endParaRPr lang="en-US" sz="%d"/></a:p>`, sz)
			continue
		}
		fmt.Fprintf(sb, `<a:r><a:rPr lang="en-US" sz="%d" b="%s" dirty="0"><a:solidFill><a:srgbClr val="%s"/></a:solidFill><a:latin typeface="Arial"/><a:cs typeface="Arial"/></a:rPr><a:t>%s</a:t></a:r></a:p>`,
			sz, b, rgb(color), xmlEscape(l))
	}
	sb.WriteString(`</p:txBody></p:sp>`)
}

func (c *pptxCanvas) textUp(x, y, w, h, size float64, color, text string) {
	if text == "" {
		return
	}
	// PowerPoint rotates a shape around its centre: describe the
	// unrotated (horizontal) box with the same centre and turn it by -90°.
	cx, cy := x+w/2, y+h/2
	id := c.id()
	sz := max(100, int(math.Round(size*100)))
	fmt.Fprintf(&c.cur.shapes, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Text %d"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr><p:spPr>%s<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/></p:spPr>`+
		`<p:txBody><a:bodyPr wrap="none" lIns="0" tIns="0" rIns="0" bIns="0" anchor="ctr"><a:noAutofit/></a:bodyPr><a:lstStyle/>`+
		`<a:p><a:pPr algn="ctr"/><a:r><a:rPr lang="en-US" sz="%d" b="1" dirty="0"><a:solidFill><a:srgbClr val="%s"/></a:solidFill><a:latin typeface="Arial"/><a:cs typeface="Arial"/></a:rPr><a:t>%s</a:t></a:r></a:p></p:txBody></p:sp>`,
		id, id, xfrm(cx-h/2-2, cy-w/2, h+4, w, ` rot="-5400000"`), sz, rgb(color), xmlEscape(text))
}

func (c *pptxCanvas) image(_ *Logo, x, y, w, h float64) {
	id := c.id()
	c.cur.logo = true
	fmt.Fprintf(&c.cur.shapes, `<p:pic><p:nvPicPr><p:cNvPr id="%d" name="Logo"/><p:cNvPicPr><a:picLocks noChangeAspect="1"/></p:cNvPicPr><p:nvPr/></p:nvPicPr><p:blipFill><a:blip r:embed="rId2"/><a:stretch><a:fillRect/></a:stretch></p:blipFill><p:spPr>%s<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>`,
		id, xfrm(x, y, w, h, ""))
}

const (
	nsA   = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"`
	nsR   = `xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	nsP   = `xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`
	xmlHd = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	relNS = `http://schemas.openxmlformats.org/officeDocument/2006/relationships/`
	ctPML = `application/vnd.openxmlformats-officedocument.presentationml.`
)

const emptyTree = `<p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>`

func rels(entries ...[2]string) string {
	var b strings.Builder
	b.WriteString(xmlHd + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i, e := range entries {
		fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="%s" Target="%s"/>`, i+1, e[0], e[1])
	}
	b.WriteString(`</Relationships>`)
	return b.String()
}

func themeXML(c Colors) string {
	var acc strings.Builder
	for i := 0; i < 6; i++ {
		col := c.Primary
		if len(c.Chart) > 0 {
			col = c.Chart[i%len(c.Chart)]
		}
		fmt.Fprintf(&acc, `<a:accent%d><a:srgbClr val="%s"/></a:accent%d>`, i+1, rgb(col), i+1)
	}
	solid := `<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>`
	ln := `<a:ln w="6350"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln>`
	eff := `<a:effectStyle><a:effectLst/></a:effectStyle>`
	font := `<a:latin typeface="Arial"/><a:ea typeface=""/><a:cs typeface=""/>`
	return xmlHd + `<a:theme ` + nsA + ` name="Plenum"><a:themeElements><a:clrScheme name="Plenum">` +
		`<a:dk1><a:srgbClr val="` + rgb(c.Text) + `"/></a:dk1><a:lt1><a:srgbClr val="FFFFFF"/></a:lt1>` +
		`<a:dk2><a:srgbClr val="` + rgb(c.Muted) + `"/></a:dk2><a:lt2><a:srgbClr val="` + rgb(c.BG) + `"/></a:lt2>` +
		acc.String() + `<a:hlink><a:srgbClr val="` + rgb(c.Primary) + `"/></a:hlink><a:folHlink><a:srgbClr val="` + rgb(c.Accent) + `"/></a:folHlink></a:clrScheme>` +
		`<a:fontScheme name="Plenum"><a:majorFont>` + font + `</a:majorFont><a:minorFont>` + font + `</a:minorFont></a:fontScheme>` +
		`<a:fmtScheme name="Plenum"><a:fillStyleLst>` + strings.Repeat(solid, 3) + `</a:fillStyleLst><a:lnStyleLst>` + strings.Repeat(ln, 3) +
		`</a:lnStyleLst><a:effectStyleLst>` + strings.Repeat(eff, 3) + `</a:effectStyleLst><a:bgFillStyleLst>` + strings.Repeat(solid, 3) +
		`</a:bgFillStyleLst></a:fmtScheme></a:themeElements></a:theme>`
}

// WritePPTX renders the report as a 16:9 PowerPoint presentation.
func WritePPTX(w io.Writer, rep *Report) error {
	cv := &pptxCanvas{}
	lo := &layout{c: cv, rep: rep, W: pptxW, H: pptxH, margin: 32}
	lo.logoW, lo.logoH = logoSize(rep.Logo)
	lo.render()

	logoName := ""
	if lo.logoW > 0 {
		logoName = "logo.png"
		if rep.Logo.MIME == "image/jpeg" {
			logoName = "logo.jpeg"
		}
	}
	z := zip.NewWriter(w)
	put := func(name, body string) error {
		f, err := z.Create(name)
		if err != nil {
			return err
		}
		_, err = io.WriteString(f, body)
		return err
	}
	var ct, sldIDs strings.Builder
	ct.WriteString(xmlHd + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/><Default Extension="jpeg" ContentType="image/jpeg"/>` +
		`<Override PartName="/ppt/presentation.xml" ContentType="` + ctPML + `presentation.main+xml"/>` +
		`<Override PartName="/ppt/slideMasters/slideMaster1.xml" ContentType="` + ctPML + `slideMaster+xml"/>` +
		`<Override PartName="/ppt/slideLayouts/slideLayout1.xml" ContentType="` + ctPML + `slideLayout+xml"/>` +
		`<Override PartName="/ppt/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>` +
		`<Override PartName="/ppt/presProps.xml" ContentType="` + ctPML + `presProps+xml"/>` +
		`<Override PartName="/ppt/viewProps.xml" ContentType="` + ctPML + `viewProps+xml"/>` +
		`<Override PartName="/ppt/tableStyles.xml" ContentType="` + ctPML + `tableStyles+xml"/>` +
		`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>` +
		`<Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/>`)
	presRels := [][2]string{{relNS + "slideMaster", "slideMasters/slideMaster1.xml"}, {relNS + "theme", "theme/theme1.xml"}}
	for i, pg := range cv.pages {
		n := i + 1
		fmt.Fprintf(&ct, `<Override PartName="/ppt/slides/slide%d.xml" ContentType="%sslide+xml"/>`, n, ctPML)
		presRels = append(presRels, [2]string{relNS + "slide", fmt.Sprintf("slides/slide%d.xml", n)})
		fmt.Fprintf(&sldIDs, `<p:sldId id="%d" r:id="rId%d"/>`, 255+n, len(presRels))
		body := xmlHd + `<p:sld ` + nsA + ` ` + nsR + ` ` + nsP + `><p:cSld><p:bg><p:bgPr><a:solidFill><a:srgbClr val="` + rgb(pg.bg) +
			`"/></a:solidFill><a:effectLst/></p:bgPr></p:bg>` + emptyTree + pg.shapes.String() + `</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>`
		if err := put(fmt.Sprintf("ppt/slides/slide%d.xml", n), body); err != nil {
			return err
		}
		sr := [][2]string{{relNS + "slideLayout", "../slideLayouts/slideLayout1.xml"}}
		if pg.logo && logoName != "" {
			sr = append(sr, [2]string{relNS + "image", "../media/" + logoName})
		}
		if err := put(fmt.Sprintf("ppt/slides/_rels/slide%d.xml.rels", n), rels(sr...)); err != nil {
			return err
		}
	}
	presRels = append(presRels, [2]string{relNS + "presProps", "presProps.xml"}, [2]string{relNS + "viewProps", "viewProps.xml"}, [2]string{relNS + "tableStyles", "tableStyles.xml"})
	ct.WriteString(`</Types>`)
	created := rep.Created.UTC().Format("2006-01-02T15:04:05Z")
	files := []struct{ name, body string }{
		{"[Content_Types].xml", ct.String()},
		{"_rels/.rels", rels([2]string{relNS + "officeDocument", "ppt/presentation.xml"},
			[2]string{"http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties", "docProps/core.xml"},
			[2]string{relNS + "extended-properties", "docProps/app.xml"})},
		{"docProps/core.xml", xmlHd + `<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` +
			`<dc:title>` + xmlEscape(rep.Title+" – "+rep.subtitle()) + `</dc:title><dc:creator>Plenum</dc:creator>` +
			`<dcterms:created xsi:type="dcterms:W3CDTF">` + created + `</dcterms:created><dcterms:modified xsi:type="dcterms:W3CDTF">` + created + `</dcterms:modified></cp:coreProperties>`},
		{"docProps/app.xml", xmlHd + `<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"><Application>Plenum</Application>` +
			fmt.Sprintf(`<Slides>%d</Slides>`, len(cv.pages)) + `</Properties>`},
		{"ppt/presentation.xml", xmlHd + `<p:presentation ` + nsA + ` ` + nsR + ` ` + nsP + `><p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst>` +
			`<p:sldIdLst>` + sldIDs.String() + `</p:sldIdLst><p:sldSz cx="12192000" cy="6858000"/><p:notesSz cx="6858000" cy="9144000"/></p:presentation>`},
		{"ppt/_rels/presentation.xml.rels", rels(presRels...)},
		{"ppt/slideMasters/slideMaster1.xml", xmlHd + `<p:sldMaster ` + nsA + ` ` + nsR + ` ` + nsP + `><p:cSld><p:bg><p:bgRef idx="1001"><a:schemeClr val="bg1"/></p:bgRef></p:bg>` + emptyTree + `</p:spTree></p:cSld>` +
			`<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>` +
			`<p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/></p:sldLayoutIdLst></p:sldMaster>`},
		{"ppt/slideMasters/_rels/slideMaster1.xml.rels", rels([2]string{relNS + "slideLayout", "../slideLayouts/slideLayout1.xml"}, [2]string{relNS + "theme", "../theme/theme1.xml"})},
		{"ppt/slideLayouts/slideLayout1.xml", xmlHd + `<p:sldLayout ` + nsA + ` ` + nsR + ` ` + nsP + ` type="blank" preserve="1"><p:cSld name="Blank">` + emptyTree + `</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>`},
		{"ppt/slideLayouts/_rels/slideLayout1.xml.rels", rels([2]string{relNS + "slideMaster", "../slideMasters/slideMaster1.xml"})},
		{"ppt/theme/theme1.xml", themeXML(rep.Colors)},
		{"ppt/presProps.xml", xmlHd + `<p:presentationPr ` + nsA + ` ` + nsR + ` ` + nsP + `/>`},
		{"ppt/viewProps.xml", xmlHd + `<p:viewPr ` + nsA + ` ` + nsR + ` ` + nsP + `><p:normalViewPr><p:restoredLeft sz="15620"/><p:restoredTop sz="94660"/></p:normalViewPr><p:gridSpacing cx="76200" cy="76200"/></p:viewPr>`},
		{"ppt/tableStyles.xml", xmlHd + `<a:tblStyleLst ` + nsA + ` def="{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}"/>`},
	}
	for _, f := range files {
		if err := put(f.name, f.body); err != nil {
			return err
		}
	}
	if logoName != "" {
		f, err := z.Create("ppt/media/" + logoName)
		if err != nil {
			return err
		}
		if _, err := f.Write(rep.Logo.Data); err != nil {
			return err
		}
	}
	return z.Close()
}
