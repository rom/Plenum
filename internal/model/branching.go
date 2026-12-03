package model

// Branching (skip logic) for self-paced surveys.
//
// When a presentation runs at the audience's pace, every participant moves
// through the interactive slides on their own. A slide may carry branching
// rules: "if the answer is X, go to slide S (or end the survey)". Rules are
// evaluated in order, the first match wins; when none matches the
// participant goes to the "otherwise" target, which defaults to the next
// slide.
//
// Loops are impossible by construction: every target must come after the
// slide that holds the rule, so a participant's walk through the deck only
// ever moves forward and always ends. Going back to an earlier slide on the
// participant's own path is still allowed (that is navigation, not a jump).
//
// Rules are ignored when the presentation is run at the presenter's pace.

import (
	"fmt"
	"math"
	"strings"

	"github.com/rom/plenum/internal/textutil"
)

// EndSurvey is the branch target that ends a self-paced survey. It is not a
// valid slide id ('@' is outside the id alphabet), so it cannot collide.
const EndSurvey = "@end"

// MaxBranchRules bounds the rules on one slide.
const MaxBranchRules = 20

// BranchRule is one "if … go to …" rule. Which condition fields apply
// depends on the slide type:
//
//   - multiple choice: Option is chosen;
//   - scale: statement Option is rated within Min..Max;
//   - number: the answer is within Min..Max;
//   - form: field Field has the value: Option for choice fields, Min..Max
//     for number and rating fields, Value "true"/"false" for check boxes and
//     Value (case-insensitive) for text, e-mail and date fields.
//
// Either bound of a range may be left out.
type BranchRule struct {
	Field  string   `json:"field,omitempty" yaml:"field,omitempty"`
	Option string   `json:"option,omitempty" yaml:"option,omitempty"`
	Min    *float64 `json:"min,omitempty" yaml:"min,omitempty"`
	Max    *float64 `json:"max,omitempty" yaml:"max,omitempty"`
	Value  string   `json:"value,omitempty" yaml:"value,omitempty"`
	Goto   string   `json:"goto" yaml:"goto"`
}

// Branching is the skip logic of one slide.
type Branching struct {
	Rules []BranchRule `json:"rules,omitempty" yaml:"rules,omitempty"`
	// Otherwise is where participants go when no rule matches (or they
	// skipped the question): a slide id, EndSurvey, or empty for the next
	// slide.
	Otherwise string `json:"otherwise,omitempty" yaml:"otherwise,omitempty"`
}

// SelfPaced reports whether slides of type t are shown to participants in
// audience-paced mode (quizzes need a shared timer and are left out).
func (t SlideType) SelfPaced() bool { return t.Interactive() && t != Quiz }

// Branchable reports whether slides of type t can hold conditional rules.
func (t SlideType) Branchable() bool {
	return t == MultipleChoice || t == Scale || t == Number || t == Form || t == ImageChoice || t == Slider ||
		t == YesNo || t == NPS
}

// HasBranching reports whether any slide of p carries skip logic.
func (p *Presentation) HasBranching() bool {
	for i := range p.Slides {
		if p.Slides[i].Branching != nil {
			return true
		}
	}
	return false
}

// normalizeBranching validates every slide's skip logic against the whole
// deck. It runs after the slides themselves were normalised.
func normalizeBranching(p *Presentation) error {
	for i := range p.Slides {
		s := &p.Slides[i]
		b := s.Branching
		if b == nil {
			continue
		}
		f := func(name string) string { return fmt.Sprintf("slides[%d].branching.%s", i, name) }
		b.Otherwise = strings.TrimSpace(b.Otherwise)
		if len(b.Rules) == 0 && b.Otherwise == "" {
			s.Branching = nil
			continue
		}
		if !s.Type.SelfPaced() {
			return verr(f("rules"), "skip logic is only available on questions participants answer at their own pace")
		}
		if len(b.Rules) > 0 && !s.Type.Branchable() {
			return verr(f("rules"), "conditions are only available on multiple choice, scale, number and form slides")
		}
		if len(b.Rules) > MaxBranchRules {
			return verr(f("rules"), "at most %d rules", MaxBranchRules)
		}
		for k := range b.Rules {
			r := &b.Rules[k]
			rf := func(name string) string { return f(fmt.Sprintf("rules[%d].%s", k, name)) }
			r.Goto = strings.TrimSpace(r.Goto)
			if err := checkTarget(p, i, r.Goto, rf("goto")); err != nil {
				return err
			}
			if err := normalizeCondition(s, r, rf); err != nil {
				return err
			}
		}
		if b.Otherwise != "" {
			if err := checkTarget(p, i, b.Otherwise, f("otherwise")); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkTarget validates a jump from slide index from to target.
func checkTarget(p *Presentation, from int, target, field string) error {
	if target == EndSurvey {
		return nil
	}
	if target == "" {
		return verr(field, "choose where to go")
	}
	sl, j := p.SlideByID(target)
	if sl == nil {
		return verr(field, "unknown slide %q", textutil.Line(target, 40))
	}
	if j <= from {
		return verr(field, "can only jump forward, to a later slide")
	}
	if !sl.Type.SelfPaced() {
		return verr(field, "the target slide is not shown to participants at their own pace")
	}
	return nil
}

func validBound(x *float64) bool { return x == nil || inNumberRange(*x) }

// checkRange requires at least one bound and min <= max.
func checkRange(r *BranchRule, field string) error {
	if r.Min == nil && r.Max == nil {
		return verr(field, "give a minimum, a maximum or both")
	}
	if !validBound(r.Min) || !validBound(r.Max) {
		return verr(field, "number out of range")
	}
	if r.Min != nil && r.Max != nil && *r.Min > *r.Max {
		return verr(field, "the minimum is larger than the maximum")
	}
	return nil
}

func hasOption(opts []Option, id string) bool {
	for _, o := range opts {
		if o.ID == id {
			return true
		}
	}
	return false
}

// normalizeCondition validates a rule's condition for slide s and clears
// the fields that do not apply to its type.
func normalizeCondition(s *Slide, r *BranchRule, f func(string) string) error {
	keepField, keepOption, keepRange, keepValue := false, false, false, false
	switch s.Type {
	case MultipleChoice, ImageChoice, YesNo:
		keepOption = true
		if !hasOption(s.Options, r.Option) {
			return verr(f("option"), "unknown option")
		}
	case Scale:
		keepOption, keepRange = true, true
		if r.Option == "" && len(s.Options) == 1 {
			r.Option = s.Options[0].ID
		}
		if !hasOption(s.Options, r.Option) {
			return verr(f("option"), "unknown statement")
		}
		if err := checkRange(r, f("min")); err != nil {
			return err
		}
		for _, x := range []*float64{r.Min, r.Max} {
			if x != nil && (*x != math.Trunc(*x) || *x < float64(s.ScaleMin) || *x > float64(s.ScaleMax)) {
				return verr(f("min"), "use whole numbers from %d to %d", s.ScaleMin, s.ScaleMax)
			}
		}
	case Number, Slider, NPS:
		keepRange = true
		if err := checkRange(r, f("min")); err != nil {
			return err
		}
	case Form:
		keepField = true
		var fd *FormField
		for k := range s.Fields {
			if s.Fields[k].ID == r.Field {
				fd = &s.Fields[k]
			}
		}
		if fd == nil {
			return verr(f("field"), "unknown field")
		}
		switch fd.Kind {
		case SingleChoice, MultiChoice:
			keepOption = true
			if !hasOption(fd.Options, r.Option) {
				return verr(f("option"), "unknown option")
			}
		case NumberField, Rating:
			keepRange = true
			if err := checkRange(r, f("min")); err != nil {
				return err
			}
		case Checkbox:
			keepValue = true
			r.Value = strings.ToLower(strings.TrimSpace(r.Value))
			if r.Value != "true" && r.Value != "false" {
				return verr(f("value"), "must be true or false")
			}
		default:
			keepValue = true
			r.Value = textutil.Line(r.Value, MaxLabelRunes)
			if r.Value == "" {
				return verr(f("value"), "enter the answer to compare with")
			}
		}
	}
	if !keepField {
		r.Field = ""
	}
	if !keepOption {
		r.Option = ""
	}
	if !keepRange {
		r.Min, r.Max = nil, nil
	}
	if !keepValue {
		r.Value = ""
	}
	return nil
}

func inBounds(x float64, r *BranchRule) bool {
	return (r.Min == nil || x >= *r.Min) && (r.Max == nil || x <= *r.Max)
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// Matches reports whether answer a to slide s satisfies the rule.
func (r *BranchRule) Matches(s *Slide, a *Answer) bool {
	if a == nil {
		return false
	}
	switch s.Type {
	case MultipleChoice, ImageChoice, YesNo:
		return contains(a.Choices, r.Option)
	case Scale:
		v, ok := a.Scores[r.Option]
		return ok && inBounds(float64(v), r)
	case Number, Slider, NPS:
		return a.Number != nil && inBounds(*a.Number, r)
	case Form:
		v, answered := a.Fields[r.Field]
		for k := range s.Fields {
			fd := &s.Fields[k]
			if fd.ID != r.Field {
				continue
			}
			switch fd.Kind {
			case SingleChoice, MultiChoice:
				return contains(v.Choices, r.Option)
			case NumberField, Rating:
				return v.Number != nil && inBounds(*v.Number, r)
			case Checkbox:
				// An unchecked box is often not sent at all.
				return (r.Value == "true") == (v.Bool != nil && *v.Bool)
			default:
				return answered && v.Text != "" && strings.EqualFold(textutil.Line(v.Text, MaxLabelRunes), r.Value)
			}
		}
	}
	return false
}

// BranchTarget returns where a participant goes after slide s: a slide id,
// EndSurvey, or "" for the next slide. a is the participant's answer, nil
// when they did not answer.
func BranchTarget(s *Slide, a *Answer) string {
	if s.Branching == nil {
		return ""
	}
	for k := range s.Branching.Rules {
		if s.Branching.Rules[k].Matches(s, a) {
			return s.Branching.Rules[k].Goto
		}
	}
	return s.Branching.Otherwise
}

func nextSelfPaced(p *Presentation, after int) int {
	for j := after + 1; j < len(p.Slides); j++ {
		if p.Slides[j].Type.SelfPaced() {
			return j
		}
	}
	return -1
}

// SurveyPath returns the ids of the self-paced slides a participant visits,
// in order, given their answers (answer returns nil for an unanswered
// slide). Unanswered slides follow their "otherwise" target. The walk only
// moves forward, so it visits each slide at most once and always ends.
// Targets that are invalid at run time (the deck was edited) fall back to
// the next slide.
func SurveyPath(p *Presentation, answer func(slideID string) *Answer) []string {
	var path []string
	i := nextSelfPaced(p, -1)
	for i >= 0 {
		s := &p.Slides[i]
		path = append(path, s.ID)
		t := BranchTarget(s, answer(s.ID))
		if t == EndSurvey {
			break
		}
		next := nextSelfPaced(p, i)
		if t != "" {
			if sl, j := p.SlideByID(t); sl != nil && j > i && sl.Type.SelfPaced() {
				next = j
			}
		}
		i = next
	}
	return path
}
