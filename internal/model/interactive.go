package model

// Validation for the points, number, matrix, pin and form slide types and
// their answers. Kept apart from model.go so each type's rules are easy to
// find; the entry points are called from NormalizeSlide and NormalizeAnswer.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"time"

	"github.com/rom/plenum/internal/textutil"
)

// Limits for the interactive slide types.
const (
	MaxFormFields   = 30
	MaxFieldOptions = 20
	MaxHelpRunes    = 300
	MaxUnitRunes    = 32
	MaxPointsItems  = 20
	MaxMatrixItems  = 20
	MaxPinsLimit    = 10
	MaxEmailRunes   = 254
	// MaxNumber bounds every number a slide or an answer may hold, so
	// aggregates stay exact enough and nothing overflows when exported.
	MaxNumber = 1e12
	// MaxNumberSteps bounds (max-min)/step so snapping to the step grid
	// stays precise.
	MaxNumberSteps = 1e7
	// MatrixMax is the upper end of both matrix axes (0..MatrixMax).
	MatrixMax = 10
	// RatingMax is the top of a form rating field (1..RatingMax).
	RatingMax = 5
)

// FieldKind is the input type of a form field.
type FieldKind string

// Form field kinds.
const (
	ShortText    FieldKind = "short_text"
	LongText     FieldKind = "long_text"
	NumberField  FieldKind = "number"
	Email        FieldKind = "email"
	SingleChoice FieldKind = "single_choice"
	MultiChoice  FieldKind = "multi_choice"
	Checkbox     FieldKind = "checkbox"
	Date         FieldKind = "date"
	Rating       FieldKind = "rating"
)

// FieldKinds lists the form field kinds in display order.
var FieldKinds = []FieldKind{ShortText, LongText, NumberField, Email, SingleChoice, MultiChoice, Checkbox, Date, Rating}

// Valid reports whether k is a known field kind.
func (k FieldKind) Valid() bool {
	for _, x := range FieldKinds {
		if x == k {
			return true
		}
	}
	return false
}

// Text reports whether answers to the field are free text that is shown in
// result lists (and therefore filtered and moderated).
func (k FieldKind) Text() bool { return k == ShortText || k == LongText }

// FormField is one input of a form slide.
type FormField struct {
	ID        string    `json:"id" yaml:"id,omitempty"`
	Label     string    `json:"label" yaml:"label"`
	Kind      FieldKind `json:"kind" yaml:"kind"`
	Required  bool      `json:"required,omitempty" yaml:"required,omitempty"`
	Help      string    `json:"help,omitempty" yaml:"help,omitempty"`
	Options   []Option  `json:"options,omitempty" yaml:"options,omitempty"`
	MaxLength int       `json:"max_length,omitempty" yaml:"max_length,omitempty"`
	Min       *float64  `json:"min,omitempty" yaml:"min,omitempty"`
	Max       *float64  `json:"max,omitempty" yaml:"max,omitempty"`
}

// Point is a position: 0..1 on a pin image, 0..10 on a matrix.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// FieldValue is the answer to one form field. In JSON it is the natural
// value: a string (text, e-mail, date, single choice), a number (number,
// rating), a boolean (checkbox) or an array of option ids (choices).
type FieldValue struct {
	Text    string
	Number  *float64
	Bool    *bool
	Choices []string
}

// MarshalJSON encodes the value as a plain JSON value.
func (v FieldValue) MarshalJSON() ([]byte, error) {
	switch {
	case v.Choices != nil:
		return json.Marshal(v.Choices)
	case v.Bool != nil:
		return json.Marshal(*v.Bool)
	case v.Number != nil:
		return json.Marshal(*v.Number)
	}
	return json.Marshal(v.Text)
}

var errFieldValue = errors.New("form values must be text, a number, true/false or a list of option ids")

// UnmarshalJSON accepts a string, number, boolean, array of strings or null.
func (v *FieldValue) UnmarshalJSON(b []byte) error {
	*v = FieldValue{}
	b = bytes.TrimSpace(b)
	if len(b) == 0 {
		return errFieldValue
	}
	switch b[0] {
	case 'n':
		return json.Unmarshal(b, new(any))
	case '"':
		return json.Unmarshal(b, &v.Text)
	case 't', 'f':
		var x bool
		if err := json.Unmarshal(b, &x); err != nil {
			return err
		}
		v.Bool = &x
	case '[':
		c := []string{}
		if err := json.Unmarshal(b, &c); err != nil {
			return errFieldValue
		}
		v.Choices = c
	case '{':
		return errFieldValue
	default:
		var f float64
		if err := json.Unmarshal(b, &f); err != nil {
			return err
		}
		v.Number = &f
	}
	return nil
}

func (v FieldValue) empty() bool {
	return v.Text == "" && v.Number == nil && v.Bool == nil && len(v.Choices) == 0
}

// cleanFloat rounds to 12 significant digits, removing binary noise such as
// 0.30000000000000004 after snapping to a step.
func cleanFloat(x float64) float64 {
	f, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'g', 12, 64), 64)
	return f
}

func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

func inNumberRange(x float64) bool { return finite(x) && math.Abs(x) <= MaxNumber }

// roundTo rounds x to 1/scale (scale 10 keeps one decimal).
func roundTo(x, scale float64) float64 { return math.Round(x*scale) / scale }

// normalizeInteractive validates the settings of the newer interactive
// types. f builds error paths.
func normalizeInteractive(s *Slide, f func(string) string) error {
	var err error
	switch s.Type {
	case Points:
		if s.Options, err = normalizeOptions(f("options"), s.Options, 2, MaxPointsItems); err != nil {
			return err
		}
		s.Budget = clampDefault(s.Budget, 10, 1000, 100)
	case Number:
		return normalizeNumberSlide(s, f)
	case Matrix:
		if s.Options, err = normalizeOptions(f("options"), s.Options, 1, MaxMatrixItems); err != nil {
			return err
		}
		s.XLabel = textutil.Line(s.XLabel, MaxLabelRunes)
		s.YLabel = textutil.Line(s.YLabel, MaxLabelRunes)
		if len(s.Quadrants) != 0 && len(s.Quadrants) != 4 {
			return verr(f("quadrants"), "give four quadrant labels or none")
		}
		blank := true
		for i := range s.Quadrants {
			s.Quadrants[i] = textutil.Line(s.Quadrants[i], MaxLabelRunes)
			blank = blank && s.Quadrants[i] == ""
		}
		if blank {
			s.Quadrants = nil
		}
	case Pin:
		s.Options = nil
		s.MaxPins = clampDefault(s.MaxPins, 1, MaxPinsLimit, 1)
	case Form:
		s.Options = nil
		if s.Fields, err = normalizeFields(f("fields"), s.Fields); err != nil {
			return err
		}
	}
	return nil
}

// clearInteractive drops settings that do not belong to the slide type.
func clearInteractive(s *Slide) {
	if s.Type != Form {
		s.Fields = nil
	}
	if s.Type != Points {
		s.Budget = 0
	}
	if !s.keepsNumberRange() {
		s.MinValue, s.MaxValue, s.Step, s.CorrectValue, s.Unit = 0, 0, 0, nil, ""
	}
	if s.Type != Slider && !s.IsQuiz(QuizNumber) && !(s.Type == Prediction && s.Format == FormatNumber) {
		s.Tolerance = nil
	}
	if s.Type != Matrix {
		s.XLabel, s.YLabel, s.Quadrants = "", "", nil
	}
	if s.Type != Pin {
		s.MaxPins = 0
	}
	if s.Type != WordCloud {
		s.MergeWords = false
	}
}

func normalizeNumberSlide(s *Slide, f func(string) string) error {
	s.Options = nil
	s.Unit = textutil.Line(s.Unit, MaxUnitRunes)
	if !inNumberRange(s.MinValue) || !inNumberRange(s.MaxValue) {
		return verr(f("min_value"), "numbers must be finite and within ±%g", MaxNumber)
	}
	if s.MinValue == 0 && s.MaxValue == 0 {
		s.MaxValue = 100
	}
	if s.MinValue >= s.MaxValue {
		return verr(f("max_value"), "the highest value must be greater than the lowest")
	}
	if s.Step == 0 {
		s.Step = 1
	}
	if !finite(s.Step) || s.Step <= 0 || s.Step > s.MaxValue-s.MinValue {
		return verr(f("step"), "step must be positive and at most the range")
	}
	if (s.MaxValue-s.MinValue)/s.Step > MaxNumberSteps {
		return verr(f("step"), "step is too small for the range")
	}
	if s.CorrectValue != nil {
		c := *s.CorrectValue
		if !finite(c) || c < s.MinValue || c > s.MaxValue {
			return verr(f("correct_value"), "the correct value must be within the range")
		}
		c = cleanFloat(c)
		s.CorrectValue = &c
	}
	return nil
}

func normalizeFields(field string, in []FormField) ([]FormField, error) {
	if len(in) == 0 {
		return nil, verr(field, "add at least one field")
	}
	if len(in) > MaxFormFields {
		return nil, verr(field, "at most %d fields", MaxFormFields)
	}
	seen := map[string]bool{}
	out := make([]FormField, 0, len(in))
	for i, fd := range in {
		p := func(name string) string { return fmt.Sprintf("%s[%d].%s", field, i, name) }
		if fd.ID == "" {
			fd.ID = NewID()
		}
		if !ValidID(fd.ID) {
			return nil, verr(p("id"), "invalid id")
		}
		if seen[fd.ID] {
			return nil, verr(p("id"), "duplicate id")
		}
		seen[fd.ID] = true
		fd.Label = textutil.Line(fd.Label, MaxLabelRunes)
		if fd.Label == "" {
			return nil, verr(p("label"), "label is required")
		}
		fd.Help = textutil.Line(fd.Help, MaxHelpRunes)
		if !fd.Kind.Valid() {
			return nil, verr(p("kind"), "unknown field kind %q", fd.Kind)
		}
		var err error
		switch fd.Kind {
		case SingleChoice, MultiChoice:
			if fd.Options, err = normalizeOptions(p("options"), fd.Options, 2, MaxFieldOptions); err != nil {
				return nil, err
			}
		default:
			fd.Options = nil
		}
		switch fd.Kind {
		case ShortText:
			fd.MaxLength = clampDefault(fd.MaxLength, 1, 500, 200)
		case LongText:
			fd.MaxLength = clampDefault(fd.MaxLength, 1, 2000, 1000)
		default:
			fd.MaxLength = 0
		}
		if fd.Kind == NumberField {
			if (fd.Min != nil && !inNumberRange(*fd.Min)) || (fd.Max != nil && !inNumberRange(*fd.Max)) {
				return nil, verr(p("min"), "numbers must be finite and within ±%g", MaxNumber)
			}
			if fd.Min != nil && fd.Max != nil && *fd.Min > *fd.Max {
				return nil, verr(p("max"), "max must not be below min")
			}
		} else {
			fd.Min, fd.Max = nil, nil
		}
		out = append(out, fd)
	}
	return out, nil
}

// normalizeInteractiveAnswer validates answers to the newer types.
func normalizeInteractiveAnswer(s *Slide, a Answer) (Answer, error) {
	switch s.Type {
	case Points:
		return normalizePointsAnswer(s, a)
	case Number, Slider:
		return normalizeNumberAnswer(s, a)
	case Matrix:
		return normalizeMatrixAnswer(s, a)
	case Pin:
		return normalizePinAnswer(s, a)
	}
	return normalizeFormAnswer(s, a)
}

// normalizePointsAnswer enforces the points rule: whole, non-negative
// points per option, at least one point given and at most the budget in
// total. Spending less than the budget is allowed.
func normalizePointsAnswer(s *Slide, a Answer) (Answer, error) {
	if len(a.Points) == 0 {
		return Answer{}, verr("points", "distribute your points")
	}
	valid := optionSet(s.Options)
	out := Answer{Points: map[string]int{}}
	total := 0
	for k, v := range a.Points {
		if !valid[k] {
			return Answer{}, verr("points", "unknown option")
		}
		if v < 0 || v > s.Budget {
			return Answer{}, verr("points", "points must be between 0 and %d", s.Budget)
		}
		total += v
		if v > 0 {
			out.Points[k] = v
		}
	}
	if total > s.Budget {
		return Answer{}, verr("points", "you can give at most %d points in total", s.Budget)
	}
	if total == 0 {
		return Answer{}, verr("points", "distribute your points")
	}
	return out, nil
}

func normalizeNumberAnswer(s *Slide, a Answer) (Answer, error) {
	if a.Number == nil {
		return Answer{}, verr("number", "enter a number")
	}
	v := *a.Number
	if !finite(v) || v < s.MinValue || v > s.MaxValue {
		return Answer{}, verr("number", "enter a number from %g to %g", s.MinValue, s.MaxValue)
	}
	k := (v - s.MinValue) / s.Step
	if math.Abs(k-math.Round(k)) > 1e-6 {
		return Answer{}, verr("number", "use steps of %g", s.Step)
	}
	v = cleanFloat(math.Min(s.MaxValue, s.MinValue+math.Round(k)*s.Step))
	return Answer{Number: &v}, nil
}

func normalizeMatrixAnswer(s *Slide, a Answer) (Answer, error) {
	if len(a.Positions) == 0 {
		return Answer{}, verr("positions", "place at least one item")
	}
	valid := optionSet(s.Options)
	out := Answer{Positions: make(map[string]Point, len(a.Positions))}
	for k, p := range a.Positions {
		if !valid[k] {
			return Answer{}, verr("positions", "unknown item")
		}
		if !finite(p.X) || !finite(p.Y) || p.X < 0 || p.Y < 0 || p.X > MatrixMax || p.Y > MatrixMax {
			return Answer{}, verr("positions", "positions must be from 0 to %d", MatrixMax)
		}
		out.Positions[k] = Point{X: s.SnapMatrix(p.X), Y: s.SnapMatrix(p.Y)}
	}
	return out, nil
}

func normalizePinAnswer(s *Slide, a Answer) (Answer, error) {
	if len(a.Pins) == 0 {
		return Answer{}, verr("pins", "place a pin")
	}
	if len(a.Pins) > s.MaxPins {
		return Answer{}, verr("pins", "at most %d pins", s.MaxPins)
	}
	out := Answer{Pins: make([]Point, 0, len(a.Pins))}
	for _, p := range a.Pins {
		if !finite(p.X) || !finite(p.Y) || p.X < 0 || p.Y < 0 || p.X > 1 || p.Y > 1 {
			return Answer{}, verr("pins", "pins must be inside the image")
		}
		out.Pins = append(out.Pins, Point{X: roundTo(p.X, 1e4), Y: roundTo(p.Y, 1e4)})
	}
	return out, nil
}

func normalizeFormAnswer(s *Slide, a Answer) (Answer, error) {
	byID := make(map[string]*FormField, len(s.Fields))
	for i := range s.Fields {
		byID[s.Fields[i].ID] = &s.Fields[i]
	}
	for k := range a.Fields {
		if byID[k] == nil {
			return Answer{}, verr("fields", "unknown field")
		}
	}
	out := Answer{Fields: map[string]FieldValue{}}
	for i := range s.Fields {
		fd := &s.Fields[i]
		v, err := normalizeFieldValue(fd, a.Fields[fd.ID])
		if err != nil {
			return Answer{}, err
		}
		if v.empty() {
			if fd.Required {
				return Answer{}, verr("fields."+fd.ID, "%s is required", fd.Label)
			}
			continue
		}
		out.Fields[fd.ID] = v
	}
	if len(out.Fields) == 0 {
		return Answer{}, verr("fields", "fill in the form")
	}
	return out, nil
}

var emailRe = regexp.MustCompile(`^[^@\s]{1,64}@[^@\s]+\.[^@\s.]{2,}$`)

// normalizeFieldValue validates one form value. An empty result means the
// field was left blank.
func normalizeFieldValue(fd *FormField, v FieldValue) (FieldValue, error) {
	if v.empty() {
		return FieldValue{}, nil
	}
	path := "fields." + fd.ID
	wrong := func() (FieldValue, error) { return FieldValue{}, verr(path, "wrong value type for %s", fd.Label) }
	textOnly := v.Number == nil && v.Bool == nil && v.Choices == nil
	switch fd.Kind {
	case ShortText, LongText, Email, Date:
		if !textOnly {
			return wrong()
		}
		var out string
		switch fd.Kind {
		case ShortText, LongText:
			if textutil.RuneLen(v.Text) > fd.MaxLength*4+64 {
				return FieldValue{}, verr(path, "%s is too long", fd.Label)
			}
			if fd.Kind == ShortText {
				out = textutil.Line(v.Text, fd.MaxLength)
			} else {
				out = textutil.Block(v.Text, fd.MaxLength)
			}
		case Email:
			out = textutil.Line(v.Text, MaxEmailRunes+1)
			if out != "" && (textutil.RuneLen(out) > MaxEmailRunes || !emailRe.MatchString(out)) {
				return FieldValue{}, verr(path, "enter a valid e-mail address")
			}
		case Date:
			out = textutil.Line(v.Text, 11)
			if _, err := time.Parse("2006-01-02", out); out != "" && err != nil {
				return FieldValue{}, verr(path, "enter a date as YYYY-MM-DD")
			}
		}
		return FieldValue{Text: out}, nil
	case NumberField, Rating:
		if v.Number == nil || v.Bool != nil || v.Choices != nil || v.Text != "" {
			return wrong()
		}
		n := *v.Number
		if fd.Kind == Rating {
			if n != math.Trunc(n) || n < 1 || n > RatingMax {
				return FieldValue{}, verr(path, "rate from 1 to %d", RatingMax)
			}
		} else if !inNumberRange(n) || (fd.Min != nil && n < *fd.Min) || (fd.Max != nil && n > *fd.Max) {
			return FieldValue{}, verr(path, "%s is out of range", fd.Label)
		}
		n = cleanFloat(n)
		return FieldValue{Number: &n}, nil
	case Checkbox:
		if v.Bool == nil || v.Number != nil || v.Choices != nil || v.Text != "" {
			return wrong()
		}
		if fd.Required && !*v.Bool {
			return FieldValue{}, verr(path, "%s must be checked", fd.Label)
		}
		b := *v.Bool
		return FieldValue{Bool: &b}, nil
	}
	// Choice fields: a single choice may be sent as a string.
	if v.Number != nil || v.Bool != nil {
		return wrong()
	}
	ids := v.Choices
	if v.Text != "" {
		if ids != nil {
			return wrong()
		}
		ids = []string{v.Text}
	}
	if len(ids) == 0 {
		return FieldValue{}, nil
	}
	maxN := 1
	if fd.Kind == MultiChoice {
		maxN = len(fd.Options)
	}
	out, err := uniqueValid(path, ids, optionSet(fd.Options), 1, maxN)
	if err != nil {
		return FieldValue{}, err
	}
	return FieldValue{Choices: out}, nil
}
