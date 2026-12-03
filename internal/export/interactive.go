package export

// Export of the points, number, matrix, pin and form slide types.

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/rom/plenum/internal/live"
	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

func withUnit(v float64, unit string) string {
	if unit == "" {
		return f1(v)
	}
	return f1(v) + " " + unit
}

// describeInteractive renders an answer to one of the newer types as text
// for the Responses sheet.
func describeInteractive(sl *model.Slide, a model.Answer) string {
	lb := labels(sl.Options)
	var out []string
	switch sl.Type {
	case model.Points:
		for _, o := range sl.Options {
			if v := a.Points[o.ID]; v > 0 {
				out = append(out, fmt.Sprintf("%s: %d", o.Label, v))
			}
		}
	case model.Number, model.Slider:
		if a.Number != nil {
			return withUnit(*a.Number, sl.Unit)
		}
	case model.Matrix:
		for _, o := range sl.Options {
			if p, ok := a.Positions[o.ID]; ok {
				out = append(out, fmt.Sprintf("%s: (%s, %s)", lb[o.ID], posText(p.X), posText(p.Y)))
			}
		}
	case model.Pin:
		for _, p := range a.Pins {
			out = append(out, fmt.Sprintf("(%s, %s)", f1(p.X), f1(p.Y)))
		}
	case model.Form:
		for i := range sl.Fields {
			fd := &sl.Fields[i]
			if v, ok := a.Fields[fd.ID]; ok {
				out = append(out, fd.Label+": "+fieldText(fd, v))
			}
		}
	}
	return strings.Join(out, "; ")
}

// fieldText renders a form value: option labels, yes/no, numbers or text.
func fieldText(fd *model.FormField, v model.FieldValue) string {
	switch {
	case v.Choices != nil:
		lb := labels(fd.Options)
		out := make([]string, len(v.Choices))
		for i, c := range v.Choices {
			out[i] = lb[c]
		}
		return strings.Join(out, "; ")
	case v.Bool != nil:
		if *v.Bool {
			return "yes"
		}
		return "no"
	case v.Number != nil:
		return f1(*v.Number)
	}
	return v.Text
}

// summaryInteractive returns Summary rows for the newer types, or false
// when r is not one of them.
func summaryInteractive(n string, sl *model.Slide, r *live.Results) ([][]string, bool) {
	t := string(sl.Type)
	row := func(item, count, avg, pct string) []string { return []string{n, t, sl.Title, item, count, avg, pct} }
	var rows [][]string
	switch {
	case r.Number != nil:
		nr := r.Number
		c := strconv.Itoa(nr.Count)
		rows = append(rows, row("Mean", c, withUnit(nr.Mean, sl.Unit), ""), row("Median", c, withUnit(nr.Median, sl.Unit), ""),
			row("Min", c, withUnit(nr.Min, sl.Unit), ""), row("Max", c, withUnit(nr.Max, sl.Unit), ""))
		if nr.Correct != nil {
			rows = append(rows, row(correctLabel(sl), "", withUnit(*nr.Correct, sl.Unit), ""))
		}
		rows = append(rows, sliderSummary(sl, nr, row)...)
	case len(r.Points) > 0:
		for _, p := range r.Points {
			rows = append(rows, row(p.Label, strconv.Itoa(p.Count), f1(p.Average), ""))
		}
	case len(r.Matrix) > 0:
		for _, m := range r.Matrix {
			rows = append(rows, row(m.Label, strconv.Itoa(m.Count), fmt.Sprintf("x %s, y %s", posText(m.X), posText(m.Y)), ""))
		}
		if r.Plane != nil && len(sl.Quadrants) == 4 {
			for i, q := range sl.Quadrants {
				if i < len(r.Plane.Quadrants) {
					rows = append(rows, row("Quadrant: "+q, strconv.Itoa(r.Plane.Quadrants[i]), "", ""))
				}
			}
		}
	case len(r.Fields) > 0:
		for _, fr := range r.Fields {
			switch {
			case len(fr.Options) > 0:
				for _, o := range fr.Options {
					avg := ""
					if fr.Stats != nil {
						avg = f1(fr.Stats.Average)
					}
					rows = append(rows, row(fr.Label+": "+o.Label, strconv.Itoa(o.Count), avg, f1(o.Percent)))
				}
			case fr.Stats != nil:
				rows = append(rows, row(fr.Label, strconv.Itoa(fr.Count), f1(fr.Stats.Average), ""))
			default:
				rows = append(rows, row(fr.Label, strconv.Itoa(fr.Count), "", ""))
			}
		}
	default:
		return nil, false
	}
	return rows, true
}

// formSheets builds one sheet per form slide with a column per field, so
// form submissions open as a ready-to-use table.
func formSheets(p *model.Presentation, res *store.Results, rounds map[string]int) []Sheet {
	var out []Sheet
	for i := range p.Slides {
		sl := &p.Slides[i]
		if sl.Type != model.Form {
			continue
		}
		head := []string{"Participant", "Round", "Time (UTC)"}
		for _, fd := range sl.Fields {
			head = append(head, fd.Label)
		}
		sh := Sheet{Name: fmt.Sprintf("Form %d", i+1), Rows: [][]string{head}}
		var rs []store.Response
		if res != nil {
			for _, r := range res.Responses {
				if r.SlideID == sl.ID && r.Round == rounds[sl.ID] {
					rs = append(rs, r)
				}
			}
		}
		sort.SliceStable(rs, func(a, b int) bool {
			if rs[a].CreatedAt != rs[b].CreatedAt {
				return rs[a].CreatedAt < rs[b].CreatedAt
			}
			return rs[a].ParticipantID < rs[b].ParticipantID
		})
		for _, r := range rs {
			row := []string{pseudonym(p.ID, r.ParticipantID), strconv.Itoa(r.Round), ts(r.CreatedAt)}
			for j := range sl.Fields {
				fd := &sl.Fields[j]
				cell := ""
				if v, ok := r.Answer.Fields[fd.ID]; ok {
					cell = fieldText(fd, v)
				}
				row = append(row, cell)
			}
			sh.Rows = append(sh.Rows, row)
		}
		out = append(out, sh)
	}
	return out
}
