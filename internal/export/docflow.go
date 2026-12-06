package export

// Flowing documents (DOCX, RTF): the report is flattened into a list of
// elements (headings, paragraphs, tables, bullet lists and pictures) that
// the format writers serialise. Charts become PNG pictures drawn by the
// page layout (blockPNG), each followed by its data as a table, so the
// figures stay readable and copyable.

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

type flowKind int

const (
	flowHeading flowKind = iota
	flowPara
	flowTable
	flowList
	flowImage
)

// flowElem is one element of a flowing document.
type flowElem struct {
	kind  flowKind
	level int // heading level (0 title, 1 section, 2 block title)
	text  string
	bold  bool
	muted bool
	head  []string
	rows  [][]string
	items []string
	// Pictures: PNG bytes, pixel size and size in points.
	png        []byte
	pxW, pxH   int
	ptW, ptH   float64
	alt        string
	keepHeader bool
}

// flowWidth is the text width of flowing documents in points (A4
// portrait with 2 cm margins).
const flowWidth = 481.0

// buildFlow turns a report into flowing elements.
func buildFlow(rep *Report) ([]flowElem, error) {
	l := rep.L
	out := []flowElem{{kind: flowHeading, level: 0, text: rep.Title}}
	sub := rep.subtitle() + " · " + rep.Date
	if !rep.HideParticipants {
		sub += " · " + l.Participants + ": " + strconv.Itoa(rep.Participants)
	}
	out = append(out, flowElem{kind: flowPara, text: sub, muted: true})
	for _, rs := range rep.sections() {
		title := rs.Title
		if rs.Number > 0 {
			title = strconv.Itoa(rs.Number) + ". " + title
		}
		out = append(out, flowElem{kind: flowHeading, level: 1, text: title})
		if rs.ShowCount {
			out = append(out, flowElem{kind: flowPara, text: l.Responses + ": " + strconv.Itoa(rs.Respondents), muted: true})
		}
		if len(rs.Blocks) == 0 {
			out = append(out, flowElem{kind: flowPara, text: l.None, muted: true})
		}
		for i := range rs.Blocks {
			els, err := flowBlock(rep, &rs.Blocks[i], title)
			if err != nil {
				return nil, err
			}
			out = append(out, els...)
		}
	}
	out = append(out, flowElem{kind: flowPara, text: l.Generated, muted: true})
	return out, nil
}

// isChart reports whether a block is drawn as a picture.
func isChart(b *Block) bool {
	switch b.Kind {
	case KindBars, KindColumns:
		return len(b.Bars) > 0
	case KindWords:
		return len(b.Words) > 0
	case KindPlot:
		return len(b.Points) > 0
	case KindBoxes:
		return len(b.Boxes) > 0
	}
	return false
}

func flowBlock(rep *Report, b *Block, slideTitle string) ([]flowElem, error) {
	var out []flowElem
	if b.Title != "" {
		out = append(out, flowElem{kind: flowHeading, level: 2, text: b.Title})
	}
	if isChart(b) {
		data, w, h, err := blockPNG(rep, b, flowWidth)
		if err != nil {
			return nil, err
		}
		alt := b.Title
		if alt == "" {
			alt = slideTitle
		}
		out = append(out, flowElem{kind: flowImage, png: data, pxW: int(math.Ceil(w * imageScale)), pxH: int(math.Ceil(h * imageScale)), ptW: w, ptH: h, alt: alt})
	}
	switch b.Kind {
	case KindList:
		if len(b.Items) > 0 {
			out = append(out, flowElem{kind: flowList, items: b.Items})
		}
	case KindStats:
		for _, r := range b.Rows {
			if len(r) >= 2 {
				out = append(out, flowElem{kind: flowPara, text: r[0] + ": " + r[1]})
			}
		}
	default:
		head, rows := blockTable(rep, b)
		if len(head) > 0 && len(rows) > 0 {
			out = append(out, flowElem{kind: flowTable, head: head, rows: rows, keepHeader: true})
		}
	}
	if b.More > 0 {
		out = append(out, flowElem{kind: flowPara, text: "+ " + fmt.Sprintf(rep.L.More, b.More), muted: true})
	}
	return out, nil
}

// blockTable returns the data of a block as a table: the same columns
// as the Markdown report.
func blockTable(rep *Report, b *Block) ([]string, [][]string) {
	l := rep.L
	switch b.Kind {
	case KindBars, KindColumns:
		head := []string{l.Option, l.Value}
		if len(b.Head) == 2 {
			head = b.Head
		}
		rows := make([][]string, len(b.Bars))
		for i, br := range b.Bars {
			label := br.Label
			if br.Highlight {
				label += " ✓"
			}
			rows[i] = []string{label, br.Display}
		}
		if len(b.Bars) > 0 && strings.HasSuffix(b.Bars[0].Display, "%)") {
			head = []string{l.Option, l.Count, l.Percent}
			for i, br := range b.Bars {
				cnt, p, _ := strings.Cut(br.Display, " (")
				rows[i] = []string{rows[i][0], cnt, strings.TrimSuffix(p, ")")}
			}
		}
		return head, rows
	case KindWords:
		rows := make([][]string, len(b.Words))
		for i, wd := range b.Words {
			rows[i] = []string{wd.Text, strconv.Itoa(wd.Count)}
		}
		return []string{l.Word, l.Count}, rows
	case KindTable:
		return b.Head, b.Rows
	case KindPlot:
		if len(b.Points) == 0 || b.Points[0].Label == "" {
			// Pins: a 3 × 3 grid of counts.
			var grid [3][3]int
			for _, p := range b.Points {
				c := min(2, max(0, int(p.X*3)))
				r := min(2, max(0, int((1-p.Y)*3)))
				grid[r][c]++
			}
			rows := make([][]string, 3)
			for r := range grid {
				for c := range grid[r] {
					rows[r] = append(rows[r], strconv.Itoa(grid[r][c]))
				}
			}
			return []string{"←", "·", "→"}, rows
		}
		x, y := b.XLabel, b.YLabel
		if x == "" {
			x = "X"
		}
		if y == "" {
			y = "Y"
		}
		rows := make([][]string, len(b.Points))
		for i, p := range b.Points {
			rows[i] = []string{p.Label, numText(math.Round(p.X*100) / 10), numText(math.Round(p.Y*100) / 10)}
		}
		return []string{l.Option, x, y}, rows
	}
	return nil, nil
}
