package live

import (
	"context"
	"testing"
)

// Regression: Q&A must honour the presentation's profanity_filter setting
// exactly like other text answers do.
func TestQA_ProfanitySettingHonoured(t *testing.T) {
	for _, tc := range []struct {
		settings string
		want     string
	}{
		{`{}`, "what the f*** happened"},
		{`{"profanity_filter":true}`, "what the f*** happened"},
		{`{"profanity_filter":false}`, "what the fuck happened"},
	} {
		f := newFixture(t)
		p, sl := f.deck(tc.settings, slideDef{"qa", `{"title":"Q"}`})
		r := f.start(p)
		part, _ := f.join(r)
		q, err := r.AskQuestion(context.Background(), sl[0].ID, part, "what the fuck happened")
		if err != nil {
			t.Fatal(err)
		}
		if q.Text != tc.want {
			t.Errorf("settings %s: got %q want %q", tc.settings, q.Text, tc.want)
		}
	}
}
