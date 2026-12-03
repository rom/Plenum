package collab

import "github.com/rom/plenum/internal/model"

// PruneBranches removes skip-logic jumps that a merge made invalid: jumps
// to slides that no longer exist or that now come before the slide (when
// two editors deleted or reordered slides at the same time). Each editor's
// client prunes its own view before saving; this covers the combination.
// It returns the number of removed jumps.
func PruneBranches(p *model.Presentation) int {
	pos := map[string]int{}
	for i, s := range p.Slides {
		pos[s.ID] = i
	}
	valid := func(from int, target string) bool {
		if target == model.EndSurvey {
			return true
		}
		j, ok := pos[target]
		return ok && j > from
	}
	removed := 0
	for i := range p.Slides {
		b := p.Slides[i].Branching
		if b == nil {
			continue
		}
		rules := b.Rules[:0]
		for _, r := range b.Rules {
			if valid(i, r.Goto) {
				rules = append(rules, r)
			} else {
				removed++
			}
		}
		b.Rules = rules
		if b.Otherwise != "" && !valid(i, b.Otherwise) {
			b.Otherwise = ""
			removed++
		}
	}
	return removed
}
