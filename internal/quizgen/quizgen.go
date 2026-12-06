// Package quizgen builds quizzes: it picks questions from the content
// catalogue and the built-in question bank (balanced across topics, no
// duplicates), parses quizzes written as plain text, and assembles the
// chosen questions into quiz slides with the common options (time limit,
// points, a leaderboard every few questions, a start screen, a final
// podium and team play). It has no I/O; the server gathers the candidate
// questions, checks access and stores the result.
package quizgen

import (
	"fmt"

	"github.com/rom/plenum/internal/model"
	"github.com/rom/plenum/internal/textutil"
)

// Limits of the generator.
const (
	// MaxQuestions is the most questions one generated quiz has.
	MaxQuestions = model.MaxQuizSetSlides
	// MaxTextBytes bounds pasted text (the plain text and CSV sources).
	MaxTextBytes = 64 << 10
	// MaxTopics is the most topics one request may choose.
	MaxTopics = 10
	// MaxExclude bounds the questions a swap request may exclude.
	MaxExclude = 200
	// MinTimeLimit and MaxTimeLimit bound the time limit per question
	// (seconds; 0 keeps each question's own).
	MinTimeLimit = 5
	MaxTimeLimit = 300
	// MinPoints and MaxPoints bound the points per question (0 keeps each
	// question's own).
	MinPoints = 10
	MaxPoints = 10000
)

// Origin kinds: where a generated question came from.
const (
	OriginCatalogue = "catalogue"
	OriginBank      = "bank"
	OriginText      = "text"
	OriginAI        = "ai"
)

// Origin records where a question of a generated quiz came from.
type Origin struct {
	Kind string `json:"kind"`
	// Item, Version and Index identify a catalogue question (Index is the
	// slide's position in a quiz set).
	Item    string `json:"item,omitempty"`
	Version int    `json:"version,omitempty"`
	Index   int    `json:"index,omitempty"`
	// Bank is the id of a question of the built-in question bank.
	Bank       string `json:"bank,omitempty"`
	Topic      string `json:"topic,omitempty"`
	Difficulty int    `json:"difficulty,omitempty"`
	// Line is the first line of a question written as text.
	Line int `json:"line,omitempty"`
}

// Options are the settings shared by every source.
type Options struct {
	// TimeLimit (seconds) and Points replace every question's own values
	// when they are not 0. The live session adds its speed bonus to the
	// points (faster answers score more).
	TimeLimit int `json:"time_limit"`
	Points    int `json:"points"`
	// LeaderboardEvery puts a leaderboard after every n questions (0:
	// none in between).
	LeaderboardEvery int `json:"leaderboard_every"`
	// Teams is the number of teams for team play (0: individual play).
	Teams int `json:"teams"`
	// TitleSlide starts the quiz with a start screen (join code, QR and
	// the quiz title); Podium ends it with the final leaderboard.
	TitleSlide bool `json:"title_slide"`
	Podium     bool `json:"podium"`
}

// Normalize checks the options.
func (o *Options) Normalize() error {
	switch {
	case o.TimeLimit != 0 && (o.TimeLimit < MinTimeLimit || o.TimeLimit > MaxTimeLimit):
		return verr("options.time_limit", "must be between %d and %d seconds", MinTimeLimit, MaxTimeLimit)
	case o.Points != 0 && (o.Points < MinPoints || o.Points > MaxPoints):
		return verr("options.points", "must be between %d and %d", MinPoints, MaxPoints)
	case o.LeaderboardEvery < 0 || o.LeaderboardEvery > MaxQuestions:
		return verr("options.leaderboard_every", "must be between 0 and %d", MaxQuestions)
	case o.Teams != 0 && (o.Teams < model.MinTeams || o.Teams > model.MaxTeams):
		return verr("options.teams", "must be 0 or between %d and %d", model.MinTeams, model.MaxTeams)
	}
	return nil
}

func verr(field, format string, a ...any) error {
	return &model.ValidationError{Field: field, Message: fmt.Sprintf(format, a...)}
}

// Texts of the slides the generator adds, per language.
var (
	standingsTitle = map[string]string{"en": "Standings", "sv": "Ställning", "nb": "Stillingen", "da": "Stillingen", "fi": "Tilanne"}
	finalTitle     = map[string]string{"en": "Final results", "sv": "Slutresultat", "nb": "Sluttresultat", "da": "Slutresultat", "fi": "Lopputulokset"}
	teamName       = map[string]string{"en": "Team %d", "sv": "Lag %d", "nb": "Lag %d", "da": "Hold %d", "fi": "Joukkue %d"}
	quizTitle      = map[string]string{"en": "Quiz", "sv": "Quiz", "nb": "Quiz", "da": "Quiz", "fi": "Tietovisa"}
)

func inLang(m map[string]string, lang string) string {
	if v, ok := m[lang]; ok {
		return v
	}
	return m["en"]
}

// DefaultTitle is the title of a generated quiz without one.
func DefaultTitle(lang string) string { return inLang(quizTitle, lang) }

// TeamSettings returns team play with n teams named "Team 1" … in lang
// (nil when n is 0).
func TeamSettings(n int, lang string) *model.TeamSettings {
	if n == 0 {
		return nil
	}
	ts := &model.TeamSettings{Enabled: true, Assign: model.TeamsChoose, Scoring: model.TeamAverage}
	for i := 0; i < n; i++ {
		ts.Teams = append(ts.Teams, model.Team{ID: model.NewID(), Name: fmt.Sprintf(inLang(teamName, lang), i+1), Color: model.TeamColors[i%len(model.TeamColors)]})
	}
	return ts
}

// Question prepares one question for a deck: a new id, no skip logic,
// visible, and the common time limit and points applied. The caller
// validates it.
func Question(s model.Slide, o Options) model.Slide {
	s.ID = model.NewID()
	s.Branching, s.Hidden, s.Source = nil, false, nil
	// A graded free-text question keeps its own (longer) time limit.
	if o.TimeLimit > 0 && s.QuizKind != model.QuizGraded {
		s.TimeLimit = o.TimeLimit
	}
	if o.Points > 0 {
		s.Points = o.Points
	}
	return s
}

// Assemble lays the prepared questions out as slides: the optional start
// screen titled title, the questions with a leaderboard after every
// LeaderboardEvery questions (not after the last one), and the optional
// final leaderboard (the podium).
func Assemble(title string, questions []model.Slide, o Options, lang string) []model.Slide {
	var out []model.Slide
	if o.TitleSlide {
		out = append(out, model.Slide{ID: model.NewID(), Type: model.Start, Title: textutil.Line(title, model.MaxTitleRunes)})
	}
	for i, q := range questions {
		out = append(out, q)
		if n := o.LeaderboardEvery; n > 0 && (i+1)%n == 0 && i+1 < len(questions) {
			out = append(out, model.Slide{ID: model.NewID(), Type: model.Leaderboard, Title: inLang(standingsTitle, lang)})
		}
	}
	if o.Podium {
		out = append(out, model.Slide{ID: model.NewID(), Type: model.Leaderboard, Title: inLang(finalTitle, lang)})
	}
	return out
}
