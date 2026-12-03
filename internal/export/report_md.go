package export

// Markdown results report. All user supplied text (titles, labels,
// participant answers) goes through mdText, which makes it inert: no
// links, images, HTML, emphasis or table breaks can be injected.

import (
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// mdSpecial are the characters escaped with a backslash anywhere (CommonMark
// treats a backslash before ASCII punctuation as a literal); block markers
// are escaped at the start of the text only.
const mdSpecial = "\\`*_{}[]<>|~&"

var reListStart = regexp.MustCompile(`^(\d{1,9})([.)])(\s|$)`)

var (
	// Defang anything GitHub-flavoured Markdown would auto-link.
	reWWW = regexp.MustCompile(`(?i)(www)\.`)
)

// mdText returns s as inline Markdown text that renders literally.
func mdText(s string) string {
	s = strings.Join(strings.Fields(s), " ") // no line breaks in a line
	s = strings.ReplaceAll(s, "://", "[:]//")
	s = reWWW.ReplaceAllString(s, "$1[.]")
	s = strings.ReplaceAll(s, "@", "[at]")
	var b strings.Builder
	if strings.IndexAny(s, "-+#=") == 0 {
		b.WriteByte('\\')
	}
	for _, r := range s {
		if r < 0x80 && strings.ContainsRune(mdSpecial, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return reListStart.ReplaceAllString(b.String(), `$1\$2$3`)
}

func mdTable(w *strings.Builder, head []string, rows [][]string, rightFrom int) {
	w.WriteString("|")
	for _, h := range head {
		w.WriteString(" " + mdText(h) + " |")
	}
	w.WriteString("\n|")
	for i := range head {
		if i >= rightFrom {
			w.WriteString(" ---: |")
		} else {
			w.WriteString(" --- |")
		}
	}
	w.WriteString("\n")
	for _, r := range rows {
		w.WriteString("|")
		for i := range head {
			v := ""
			if i < len(r) {
				v = r[i]
			}
			w.WriteString(" " + mdText(v) + " |")
		}
		w.WriteString("\n")
	}
}

func mdMore(w *strings.Builder, rep *Report, n int) {
	if n > 0 {
		fmt.Fprintf(w, "\n_%s_\n", mdText("+ "+fmt.Sprintf(rep.L.More, n)))
	}
}

func mdBlock(w *strings.Builder, rep *Report, b *Block) {
	l := rep.L
	if b.Title != "" {
		fmt.Fprintf(w, "**%s**\n\n", mdText(b.Title))
	}
	switch b.Kind {
	case KindBars, KindColumns:
		rows := make([][]string, len(b.Bars))
		head := []string{l.Option, l.Value}
		if len(b.Head) == 2 {
			head = b.Head
		}
		for i, br := range b.Bars {
			label := br.Label
			if br.Highlight {
				label += " ✓"
			}
			rows[i] = []string{label, br.Display}
		}
		// Choice results: separate count and percent columns.
		if len(b.Bars) > 0 && strings.HasSuffix(b.Bars[0].Display, "%)") {
			head = []string{l.Option, l.Count, l.Percent}
			for i, br := range b.Bars {
				cnt, p, _ := strings.Cut(br.Display, " (")
				rows[i] = []string{rows[i][0], cnt, strings.TrimSuffix(p, ")")}
			}
		}
		mdTable(w, head, rows, 1)
	case KindWords:
		rows := make([][]string, len(b.Words))
		for i, wd := range b.Words {
			rows[i] = []string{wd.Text, strconv.Itoa(wd.Count)}
		}
		mdTable(w, []string{l.Word, l.Count}, rows, 1)
	case KindList:
		for _, it := range b.Items {
			w.WriteString("- " + mdText(it) + "\n")
		}
	case KindStats:
		for _, r := range b.Rows {
			fmt.Fprintf(w, "- %s: **%s**\n", mdText(r[0]), mdText(r[1]))
		}
	case KindTable:
		mdTable(w, b.Head, b.Rows, 1)
	case KindPlot:
		mdPlot(w, rep, b)
	}
	mdMore(w, rep, b.More)
	w.WriteString("\n")
}

// mdPlot lists labelled points (matrix) or summarises unlabelled points
// (pins) in a 3 × 3 grid of counts.
func mdPlot(w *strings.Builder, rep *Report, b *Block) {
	labelled := len(b.Points) > 0 && b.Points[0].Label != ""
	if labelled {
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
		mdTable(w, []string{rep.L.Option, x, y}, rows, 1)
		if len(b.Quadrants) == 4 {
			fmt.Fprintf(w, "\n%s\n", mdText(strings.Join(b.Quadrants, " / ")))
		}
		return
	}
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
	mdTable(w, []string{"←", "·", "→"}, rows, 0)
}

// WriteMarkdown renders the report as GitHub-flavoured Markdown.
func WriteMarkdown(out io.Writer, rep *Report) error {
	var w strings.Builder
	l := rep.L
	fmt.Fprintf(&w, "# %s\n\n", mdText(rep.Title))
	if rep.HideParticipants {
		fmt.Fprintf(&w, "%s · %s\n\n", mdText(rep.subtitle()), rep.Date)
	} else {
		fmt.Fprintf(&w, "%s · %s · %s: %d\n\n", mdText(rep.subtitle()), rep.Date, mdText(l.Participants), rep.Participants)
	}
	for i := range rep.Slides {
		rs := &rep.Slides[i]
		if rs.Number > 0 {
			fmt.Fprintf(&w, "## %d\\. %s\n\n", rs.Number, mdText(rs.Title))
		} else {
			fmt.Fprintf(&w, "## %s\n\n", mdText(rs.Title))
		}
		if rs.ShowCount {
			fmt.Fprintf(&w, "%s: %d\n\n", mdText(l.Responses), rs.Respondents)
		}
		if len(rs.Blocks) == 0 {
			fmt.Fprintf(&w, "_%s_\n\n", mdText(l.None))
		}
		for j := range rs.Blocks {
			mdBlock(&w, rep, &rs.Blocks[j])
		}
	}
	if len(rep.Questions) > 0 {
		fmt.Fprintf(&w, "## %s\n\n", mdText(l.QA))
		for j := range rep.Questions {
			b := rep.Questions[j]
			b.Title = ""
			mdBlock(&w, rep, &b)
		}
	}
	if len(rep.Followup) > 0 {
		fmt.Fprintf(&w, "## %s\n\n", mdText(l.Followup))
		for j := range rep.Followup {
			mdBlock(&w, rep, &rep.Followup[j])
		}
	}
	if rep.Trend != nil {
		mdTrend(&w, rep)
	}
	fmt.Fprintf(&w, "---\n\n_%s_\n", mdText(l.Generated))
	_, err := io.WriteString(out, w.String())
	return err
}
