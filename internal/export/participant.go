package export

// A participant's own answers as tables, for the document and picture
// versions of the participant data export (the JSON file stays the
// complete, machine-readable copy).

import (
	"strconv"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/store"
)

type answerLabels struct{ Answers, Texts, Questions, Slide, Round, Answer, Score, Time, Text, Status, Question string }

var answerText = map[string]answerLabels{
	"en": {"Answers", "Texts", "Questions", "Slide", "Round", "Answer", "Score", "Time (UTC)", "Text", "Status", "Question"},
	"sv": {"Svar", "Texter", "Frågor", "Bild", "Omgång", "Svar", "Poäng", "Tid (UTC)", "Text", "Status", "Fråga"},
	"nb": {"Svar", "Tekster", "Spørsmål", "Lysbilde", "Runde", "Svar", "Poeng", "Tid (UTC)", "Tekst", "Status", "Spørsmål"},
	"da": {"Svar", "Tekster", "Spørgsmål", "Dias", "Runde", "Svar", "Point", "Tid (UTC)", "Tekst", "Status", "Spørgsmål"},
	"fi": {"Vastaukset", "Tekstit", "Kysymykset", "Dia", "Kierros", "Vastaus", "Pisteet", "Aika (UTC)", "Teksti", "Tila", "Kysymys"},
}

// ParticipantSheets lists one participant's answers, texts and questions
// in the presentation's language.
func ParticipantSheets(p *model.Presentation, d *store.ParticipantData) []Sheet {
	l, ok := answerText[p.Settings.Language]
	if !ok {
		l = answerText["en"]
	}
	slides := map[string]*model.Slide{}
	for i := range p.Slides {
		slides[p.Slides[i].ID] = &p.Slides[i]
	}
	title := func(id string) string {
		if sl, ok := slides[id]; ok {
			return sl.Title
		}
		return ""
	}
	ans := Sheet{Name: l.Answers, Rows: [][]string{{l.Slide, l.Round, l.Answer, l.Score, l.Time}}}
	for _, x := range d.Responses {
		a := ""
		if sl, ok := slides[x.SlideID]; ok {
			a = describe(sl, x.Answer)
		}
		ans.Rows = append(ans.Rows, []string{title(x.SlideID), strconv.Itoa(x.Round), a, strconv.Itoa(x.Score), ts(x.CreatedAt)})
	}
	texts := Sheet{Name: l.Texts, Rows: [][]string{{l.Slide, l.Round, l.Text, l.Status, l.Time}}}
	for _, x := range d.Entries {
		texts.Rows = append(texts.Rows, []string{title(x.SlideID), strconv.Itoa(x.Round), x.Body, x.Status, ts(x.CreatedAt)})
	}
	qs := Sheet{Name: l.Questions, Rows: [][]string{{l.Question, l.Status, l.Time}}}
	for _, x := range d.Questions {
		qs.Rows = append(qs.Rows, []string{x.Body, x.Status, ts(x.CreatedAt)})
	}
	return []Sheet{ans, texts, qs}
}
