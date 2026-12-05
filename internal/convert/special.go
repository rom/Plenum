package convert

// CSV import of start, pause and end slides (see docs/USAGE.md,
// "Importing questions"): a start slide's options are its agenda, a pause
// slide takes its length from break_minutes (or minutes, duration), and an
// end slide its feedback link and contact details.

import (
	"strings"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

// specialAliases maps CSV type names of the start, pause and end slides.
var specialAliases = map[string]model.SlideType{
	"start": model.Start, "welcome": model.Start, "start_slide": model.Start, "välkommen": model.Start, "velkommen": model.Start,
	"tervetuloa": model.Start,
	"pause":      model.Pause, "break": model.Pause, "pause_slide": model.Pause, "paus": model.Pause, "tauko": model.Pause,
	"end": model.End, "thank_you": model.End, "thanks": model.End, "end_slide": model.End, "slut": model.End, "slutt": model.End,
	"afslutning": model.End, "loppu": model.End,
}

// csvSpecial fills a start, pause or end slide from a CSV row. It reports
// false (after recording an error) when the row is unusable.
func csvSpecial(s *model.Slide, opts []string, get func(string) string, issue func(col, format string, a ...any)) bool {
	s.Options = nil
	switch s.Type {
	case model.Start:
		s.Agenda = opts
	case model.Pause:
		if v := get("break_minutes"); v != "" {
			// "15", "15 min" and "15 minutes" all mean 15.
			low := strings.ToLower(strings.TrimSpace(v))
			n, ok := parseInt(strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(low, "minutes"), "min")))
			if !ok {
				issue("break_minutes", "%q is not a whole number of minutes", textutil.Line(v, 40))
				return false
			}
			s.BreakMinutes = n
		}
		s.BreakSound = get("break_sound")
	case model.End:
		s.FeedbackURL = get("feedback_url")
		s.Contact = get("contact")
		s.ShowSummary = parseBool(get("show_summary"))
	}
	return true
}
