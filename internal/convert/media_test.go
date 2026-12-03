package convert

import (
	"strings"
	"testing"

	"github.com/rom/plenum/internal/model"
)

func TestImportQuestions_LogicSliderCSV(t *testing.T) {
	csv := "type,title,min,max,correct,unit,min_label,max_label\nslider,Hur varmt?,-10,40,21.5,°C,Kallt,Varmt\nSlider with target,Gissa,,,500,,,\n"
	res, err := ImportQuestions(FormatCSV, []byte(csv), "t", "sv")
	if err != nil {
		t.Fatal(err)
	}
	s := res.Presentation.Slides
	if len(s) != 2 || s[0].Type != model.Slider || s[0].MinValue != -10 || s[0].MaxValue != 40 || *s[0].CorrectValue != 21.5 || s[0].Unit != "°C" || s[0].MinLabel != "Kallt" {
		t.Fatalf("%+v", s)
	}
	// Without a range the default widens to include the target.
	if s[1].MaxValue != 1000 || *s[1].CorrectValue != 500 {
		t.Fatalf("%+v", s[1])
	}
}

func TestMarkdown_MalformedImageChoiceAlts(t *testing.T) {
	// Alt texts are matched to options by position; a wrong count is ignored
	// and normalisation then asks for the missing descriptions.
	doc := "## Logga?\n<!-- type: image_choice -->\n<!-- config: {\"option_alts\":[\"only one\"]} -->\n- ![A](/media/a)\n- ![B](/media/b)\n"
	p, err := ParseMarkdown(doc)
	if err != nil {
		t.Fatal(err)
	}
	if p.Slides[0].Options[0].Alt != "" {
		t.Fatalf("misaligned alt applied: %+v", p.Slides[0].Options)
	}
	if err := model.Normalize(p); err == nil || !strings.Contains(err.Error(), "alt") {
		t.Fatalf("missing alt accepted: %v", err)
	}
	ok := strings.Replace(doc, `["only one"]`, `["Röd logga","Blå logga"]`, 1)
	p, err = ParseMarkdown(ok)
	if err != nil || model.Normalize(p) != nil || p.Slides[0].Options[1].Alt != "Blå logga" {
		t.Fatalf("%v %+v", err, p)
	}
}
