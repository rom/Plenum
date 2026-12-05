package convert

import (
	"testing"

	"github.com/rom/plenum/internal/model"
)

func TestImportQuestions_SpecialCSV(t *testing.T) {
	csv := "type,title,body,options,break_minutes,break_sound,feedback_url,contact,show_summary\n" +
		"welcome,Välkommen!,Ta fram mobilen,Intro|Workshop|Lunch,,,,,\n" +
		"break,,Kaffe,,15 min,library:gong,,,\n" +
		"tauko,,,,lots,,,,\n" +
		"thanks,Tack!,,,,,https://example.org/f,Ann,ja\n" +
		"end,Bad,,,,,javascript:alert(1),,\n"
	res, err := ImportQuestions(FormatCSV, []byte(csv), "t", "sv")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Presentation.Slides) != 3 || len(res.Errors) != 2 {
		t.Fatalf("slides %+v errors %+v", res.Presentation.Slides, res.Errors)
	}
	st, br, en := res.Presentation.Slides[0], res.Presentation.Slides[1], res.Presentation.Slides[2]
	if st.Type != model.Start || len(st.Agenda) != 3 || st.Options != nil || st.Body != "Ta fram mobilen" {
		t.Fatalf("start %+v", st)
	}
	if br.Type != model.Pause || br.BreakMinutes != 15 || br.BreakSound != "library:gong" || br.Body != "Kaffe" {
		t.Fatalf("pause %+v", br)
	}
	if en.Type != model.End || en.FeedbackURL != "https://example.org/f" || en.Contact != "Ann" || !en.ShowSummary {
		t.Fatalf("end %+v", en)
	}
}
