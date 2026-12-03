package export

import (
	"fmt"
	"strconv"

	"github.com/rom/plenum/internal/model"
)

// chartSheets returns one sheet per content slide with a presenter-authored
// data chart. Each sheet starts with a description row (slide number,
// slide title, chart title, chart type, unit) followed by the data table:
// a header of series names and one row per label. In CSV the sheets become
// "# Chart n" sections. Every cell passes through SafeCell in the writers,
// so labels such as "=HYPERLINK(...)" are neutralised.
func chartSheets(p *model.Presentation) []Sheet {
	var out []Sheet
	for i := range p.Slides {
		sl := &p.Slides[i]
		c := sl.DataChart
		if sl.Type != model.Content || c == nil {
			continue
		}
		n := strconv.Itoa(i + 1)
		rows := [][]string{
			{"#", "Slide", "Chart", "Type", "Unit"},
			{n, sl.Title, c.Title, c.Type, c.Unit},
			{},
		}
		head := []string{"Label"}
		for _, s := range c.Series {
			head = append(head, s.Name)
		}
		rows = append(rows, head)
		for r, label := range c.Labels {
			row := []string{label}
			for _, s := range c.Series {
				cell := ""
				if r < len(s.Values) {
					cell = f1(s.Values[r])
				}
				row = append(row, cell)
			}
			rows = append(rows, row)
		}
		out = append(out, Sheet{Name: fmt.Sprintf("Chart %d", i+1), Rows: rows})
	}
	return out
}
