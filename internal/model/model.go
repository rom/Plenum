// Package model defines Plenum's domain types and their validation rules.
//
// Validation both checks and normalises: user supplied text is cleaned, IDs
// are assigned where missing and numeric settings are given sensible
// defaults. A presentation that passes Normalize is safe to store and render.
package model

import (
	"crypto/rand"
	"encoding/base32"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/rom/plenum/internal/art"
	"github.com/rom/plenum/internal/textutil"
)

// SlideType enumerates the kinds of slides.
type SlideType string

// Slide types.
const (
	MultipleChoice SlideType = "multiple_choice"
	ImageChoice    SlideType = "image_choice"
	WordCloud      SlideType = "word_cloud"
	OpenText       SlideType = "open_text"
	Scale          SlideType = "scale"
	Ranking        SlideType = "ranking"
	Quiz           SlideType = "quiz"
	Leaderboard    SlideType = "leaderboard"
	QA             SlideType = "qa"
	Content        SlideType = "content"
	Points         SlideType = "points"
	Number         SlideType = "number"
	Slider         SlideType = "slider"
	Matrix         SlideType = "matrix"
	Pin            SlideType = "pin"
	Form           SlideType = "form"
	YesNo          SlideType = "yes_no"
	NPS            SlideType = "nps"
	FillBlanks     SlideType = "fill_blanks"
	Categorize     SlideType = "categorize"
)

// SlideTypes lists all slide types in display order.
// (The exercise types are declared in exercises.go, the puzzle types in
// puzzles.go.)
var SlideTypes = []SlideType{MultipleChoice, ImageChoice, YesNo, WordCloud, OpenText, FillBlanks, Scale, NPS, Ranking, Points, Number, Slider, Matrix, Categorize, Pin, Form,
	QuadrantNotes, Prediction, BeforeAfter, BestWorst, Pairwise, Crossword, Bingo, WordSearch, Jigsaw, Sudoku, Nonogram, Quiz, Leaderboard, QA, Content, Start, Pause, End}

// Interactive reports whether participants can answer the slide.
func (t SlideType) Interactive() bool {
	switch t {
	case MultipleChoice, WordCloud, OpenText, Scale, Ranking, Quiz, Points, Number, Matrix, Pin, Form, ImageChoice, Slider,
		YesNo, NPS, FillBlanks, Categorize, QuadrantNotes, Prediction, BeforeAfter, BestWorst, Pairwise:
		return true
	}
	return t.IsPuzzle()
}

// Valid reports whether t is a known slide type.
func (t SlideType) Valid() bool {
	for _, x := range SlideTypes {
		if x == t {
			return true
		}
	}
	return false
}

// Limits on presentation content.
const (
	MaxSlides       = 200
	MaxOptions      = 30
	MaxTitleRunes   = 300
	MaxBodyRunes    = 4000
	MaxLabelRunes   = 200
	MaxNotesRunes   = 8000
	MaxPresTitle    = 200
	MaxURLLength    = 2048
	MaxNicknameRune = 32
	MaxQuestionRune = 500
)

// Option is a choice in a multiple choice, ranking or quiz slide, or a
// statement in a scale slide.
type Option struct {
	ID    string `json:"id" yaml:"id,omitempty"`
	Label string `json:"label" yaml:"label"`
	Image string `json:"image,omitempty" yaml:"image,omitempty"`
	// Alt describes the image for screen readers (required on image
	// choice options).
	Alt string `json:"alt,omitempty" yaml:"alt,omitempty"`
	// Match is the right-hand text of a matching-pairs quiz item, or the
	// id of the correct category of a categorisation quiz item. Never
	// sent to participants before the reveal.
	Match string `json:"match,omitempty" yaml:"match,omitempty"`
	// MatchImage and MatchAlt are an optional image (and its text
	// alternative) on the right-hand side of a matching pair.
	MatchImage string `json:"match_image,omitempty" yaml:"match_image,omitempty"`
	MatchAlt   string `json:"match_alt,omitempty" yaml:"match_alt,omitempty"`
}

// Slide is one step of a presentation.
type Slide struct {
	ID          string    `json:"id" yaml:"id,omitempty"`
	Type        SlideType `json:"type" yaml:"type"`
	Title       string    `json:"title" yaml:"title"`
	Body        string    `json:"body,omitempty" yaml:"body,omitempty"`
	Image       string    `json:"image,omitempty" yaml:"image,omitempty"`
	Notes       string    `json:"notes,omitempty" yaml:"notes,omitempty"`
	Options     []Option  `json:"options,omitempty" yaml:"options,omitempty"`
	MultiSelect bool      `json:"multi_select,omitempty" yaml:"multi_select,omitempty"`
	MaxChoices  int       `json:"max_choices,omitempty" yaml:"max_choices,omitempty"`
	Correct     []string  `json:"correct,omitempty" yaml:"correct,omitempty"`
	TimeLimit   int       `json:"time_limit,omitempty" yaml:"time_limit,omitempty"`
	Points      int       `json:"points,omitempty" yaml:"points,omitempty"`
	ScaleMin    int       `json:"scale_min,omitempty" yaml:"scale_min,omitempty"`
	ScaleMax    int       `json:"scale_max,omitempty" yaml:"scale_max,omitempty"`
	MinLabel    string    `json:"min_label,omitempty" yaml:"min_label,omitempty"`
	MaxLabel    string    `json:"max_label,omitempty" yaml:"max_label,omitempty"`
	MaxEntries  int       `json:"max_entries,omitempty" yaml:"max_entries,omitempty"`
	MaxLength   int       `json:"max_length,omitempty" yaml:"max_length,omitempty"`
	Chart       string    `json:"chart,omitempty" yaml:"chart,omitempty"`
	Layout      string    `json:"layout,omitempty" yaml:"layout,omitempty"`
	// DataChart is an optional presenter-authored chart (content slides only).
	DataChart *DataChart `json:"data_chart,omitempty" yaml:"data_chart,omitempty"`
	// Background replaces the presentation background on this slide: a
	// background picture, an upload or URL, or "none" for the plain theme
	// (see background.go). Empty uses the presentation's.
	Background string `json:"background,omitempty" yaml:"background,omitempty"`
	// BackgroundFx is the transform of the slide's own Background and
	// ImageFx that of Image (see imagefx.go).
	BackgroundFx *ImageFx `json:"background_fx,omitempty" yaml:"background_fx,omitempty"`
	ImageFx      *ImageFx `json:"image_fx,omitempty" yaml:"image_fx,omitempty"`

	// Form: the fields participants fill in.
	Fields []FormField `json:"fields,omitempty" yaml:"fields,omitempty"`
	// Points: the budget each participant distributes over the options.
	Budget int `json:"budget,omitempty" yaml:"budget,omitempty"`
	// Number: the accepted range, the step, an optional correct value
	// (hidden from participants until revealed) and a unit.
	MinValue     float64  `json:"min_value,omitempty" yaml:"min_value,omitempty"`
	MaxValue     float64  `json:"max_value,omitempty" yaml:"max_value,omitempty"`
	Step         float64  `json:"step,omitempty" yaml:"step,omitempty"`
	CorrectValue *float64 `json:"correct_value,omitempty" yaml:"correct_value,omitempty"`
	Unit         string   `json:"unit,omitempty" yaml:"unit,omitempty"`
	// Matrix: axis labels and the four quadrant labels (top left, top
	// right, bottom left, bottom right).
	XLabel    string   `json:"x_label,omitempty" yaml:"x_label,omitempty"`
	YLabel    string   `json:"y_label,omitempty" yaml:"y_label,omitempty"`
	Quadrants []string `json:"quadrants,omitempty" yaml:"quadrants,omitempty"`
	// Pin: how many pins each participant may place on the image.
	MaxPins int `json:"max_pins,omitempty" yaml:"max_pins,omitempty"`
	// ImageAlt is the text alternative of Image (empty: decorative; a pin
	// quiz requires one). Areas are the correct areas of a pin quiz (see
	// pinquiz.go; never sent to participants before the reveal).
	ImageAlt string `json:"image_alt,omitempty" yaml:"image_alt,omitempty"`
	Areas    []Area `json:"areas,omitempty" yaml:"areas,omitempty"`
	// MergeWords (word clouds): merge similar entries ("Climate",
	// "climates") by default; the presenter can toggle it live.
	MergeWords bool `json:"merge_words,omitempty" yaml:"merge_words,omitempty"`
	// Branching is the skip logic used when participants answer at their
	// own pace (see branching.go).
	Branching *Branching `json:"branching,omitempty" yaml:"branching,omitempty"`

	// Hidden slides are skipped by next/previous and never offered to
	// participants in audience pace; the presenter can still jump to them.
	Hidden bool `json:"hidden,omitempty" yaml:"hidden,omitempty"`
	// Timer is an optional countdown in seconds (MinTimer–MaxTimer) on
	// any slide except a quiz question (see timer.go). TimerStart is
	// "auto" to start it when the slide opens (empty: the presenter starts
	// it); TimerEnd is "show" to only show the clock at zero (empty: lock
	// answers on questions); TimerShow is "screen" or "phones" to show it
	// in one place only (empty: both).
	Timer      int    `json:"timer,omitempty" yaml:"timer,omitempty"`
	TimerStart string `json:"timer_start,omitempty" yaml:"timer_start,omitempty"`
	TimerEnd   string `json:"timer_end,omitempty" yaml:"timer_end,omitempty"`
	TimerShow  string `json:"timer_show,omitempty" yaml:"timer_show,omitempty"`
	// Tolerance (sliders): how far from the target still counts as close;
	// nil means 5 % of the range (see media.go).
	Tolerance *float64 `json:"tolerance,omitempty" yaml:"tolerance,omitempty"`
	// Video is an optional uploaded or embedded video (see media.go).
	Video *Video `json:"video,omitempty" yaml:"video,omitempty"`
	// Sound is an optional soundtrack and opening sound (see sound.go).
	Sound *SlideSound `json:"sound,omitempty" yaml:"sound,omitempty"`
	// Effect is an optional visual effect such as confetti or rain (see
	// effects.go).
	Effect *SlideEffect `json:"effect,omitempty" yaml:"effect,omitempty"`

	// QuizKind selects the quiz variant (see quizkinds.go); empty means
	// the classic multiple choice quiz.
	QuizKind string `json:"quiz_kind,omitempty" yaml:"quiz_kind,omitempty"`
	// Accepted lists the answers a type-answer quiz accepts; Fuzzy also
	// accepts small typos.
	Accepted []string `json:"accepted,omitempty" yaml:"accepted,omitempty"`
	Fuzzy    bool     `json:"fuzzy,omitempty" yaml:"fuzzy,omitempty"`
	// PartialCredit (put-in-order quiz) gives points for every item in
	// its correct place instead of all or nothing.
	PartialCredit bool `json:"partial_credit,omitempty" yaml:"partial_credit,omitempty"`
	// Explanation (quizzes) is shown to participants after the reveal.
	Explanation string `json:"explanation,omitempty" yaml:"explanation,omitempty"`
	// Shuffle shows choice options to each participant in their own
	// order (answers still use the option ids).
	Shuffle bool `json:"shuffle,omitempty" yaml:"shuffle,omitempty"`
	// DontKnow adds a "don't know" answer to a yes/no question.
	DontKnow bool `json:"dont_know,omitempty" yaml:"dont_know,omitempty"`
	// Cloze is the text of a fill-in-the-blanks question; every run of
	// three or more underscores is a blank.
	Cloze string `json:"cloze,omitempty" yaml:"cloze,omitempty"`
	// Categories are the buckets of a categorise question.
	Categories []Option `json:"categories,omitempty" yaml:"categories,omitempty"`
	// CloudLayout (word clouds and fill in the blanks) is "horizontal",
	// "mixed" (default, stored as "") or "vertical".
	CloudLayout string `json:"cloud_layout,omitempty" yaml:"cloud_layout,omitempty"`
	// Source records the content catalogue item (and version) the slide
	// was inserted from (see catalogue.go).
	Source *SlideSource `json:"source,omitempty" yaml:"source,omitempty"`

	// Two-axis positioning (matrix, see positioning.go) and quadrant
	// brainstorming: the preset the axes or areas came from ("" custom);
	// the labels at both ends of each axis; Steps > 0 snaps positions to
	// that many values per axis.
	Preset    string `json:"preset,omitempty" yaml:"preset,omitempty"`
	XMinLabel string `json:"x_min_label,omitempty" yaml:"x_min_label,omitempty"`
	XMaxLabel string `json:"x_max_label,omitempty" yaml:"x_max_label,omitempty"`
	YMinLabel string `json:"y_min_label,omitempty" yaml:"y_min_label,omitempty"`
	YMaxLabel string `json:"y_max_label,omitempty" yaml:"y_max_label,omitempty"`
	Steps     int    `json:"steps,omitempty" yaml:"steps,omitempty"`
	// Format of a prediction ("choice" or "number") or before/after slide
	// ("scale", "choice" or "confidence"); see exercises.go.
	Format string `json:"format,omitempty" yaml:"format,omitempty"`
	// SetSize (best–worst) is how many items each round shows; Rounds
	// (best–worst and pairwise) how many rounds each participant answers.
	SetSize int `json:"set_size,omitempty" yaml:"set_size,omitempty"`
	Rounds  int `json:"rounds,omitempty" yaml:"rounds,omitempty"`
	// Confidence asks for a confidence rating (1–4) with the answer
	// (quizzes and choice questions).
	Confidence bool `json:"confidence,omitempty" yaml:"confidence,omitempty"`

	// Puzzle types (see puzzles.go). SolveShare (crossword) is the share
	// of players in percent who must solve a word before the big screen
	// fills it in (0: the first correct answer). Bingo: the card size
	// (3–5 squares per side), a free centre square, the variant ("classic"
	// or "buzzword") and what wins ("line" or "full"). PoolFrom takes the
	// terms from the answers to an earlier word cloud or open text slide.
	SolveShare int    `json:"solve_share,omitempty" yaml:"solve_share,omitempty"`
	CardSize   int    `json:"card_size,omitempty" yaml:"card_size,omitempty"`
	FreeCenter bool   `json:"free_center,omitempty" yaml:"free_center,omitempty"`
	BingoMode  string `json:"bingo_mode,omitempty" yaml:"bingo_mode,omitempty"`
	BingoWin   string `json:"bingo_win,omitempty" yaml:"bingo_win,omitempty"`
	PoolFrom   string `json:"pool_from,omitempty" yaml:"pool_from,omitempty"`
	// Crossword is the grid the server lays out from the clues on every
	// save (never imported or exported: it is rebuilt).
	Crossword *CrosswordGrid `json:"crossword,omitempty" yaml:"-"`
	// Word search (see wordsearch.go): the grid side in letters (6–16),
	// whether words may also run backwards, and the grid the server
	// generates on every save (never imported or exported).
	GridSize  int       `json:"grid_size,omitempty" yaml:"grid_size,omitempty"`
	Backwards bool      `json:"backwards,omitempty" yaml:"backwards,omitempty"`
	WordGrid  *WordGrid `json:"word_grid,omitempty" yaml:"-"`
	// Jigsaw (see jigsaw.go): pieces per side (3–6) of the slide image and
	// whether pieces start turned.
	JigsawSize int  `json:"jigsaw_size,omitempty" yaml:"jigsaw_size,omitempty"`
	Rotation   bool `json:"rotation,omitempty" yaml:"rotation,omitempty"`
	// Sudoku (see sudoku.go): 4, 6 or 9 cells per side; a generated
	// puzzle's difficulty and seed, or the presenter's own puzzle
	// (SudokuGivens); and the puzzle the server builds on every save
	// (never imported or exported).
	SudokuSize   int         `json:"sudoku_size,omitempty" yaml:"sudoku_size,omitempty"`
	Difficulty   string      `json:"difficulty,omitempty" yaml:"difficulty,omitempty"`
	SudokuSeed   uint32      `json:"sudoku_seed,omitempty" yaml:"sudoku_seed,omitempty"`
	SudokuGivens string      `json:"sudoku_givens,omitempty" yaml:"sudoku_givens,omitempty"`
	Sudoku       *SudokuGrid `json:"sudoku,omitempty" yaml:"-"`
	// Nonogram (see nonogram.go): the picture's size and cells ("1"
	// filled, "0" empty), the built-in picture it came from, the colour of
	// each cell and the image of a converted picture, whether players may
	// ask for an error check, and the clues the server computes on every
	// save (never imported or exported). The picture, its colours, name
	// and image stay on the server until the reveal.
	NonoRows    int            `json:"nono_rows,omitempty" yaml:"nono_rows,omitempty"`
	NonoCols    int            `json:"nono_cols,omitempty" yaml:"nono_cols,omitempty"`
	NonoCells   string         `json:"nono_cells,omitempty" yaml:"nono_cells,omitempty"`
	NonoPicture string         `json:"nono_picture,omitempty" yaml:"nono_picture,omitempty"`
	NonoColors  []string       `json:"nono_colors,omitempty" yaml:"nono_colors,omitempty"`
	NonoImage   string         `json:"nono_image,omitempty" yaml:"nono_image,omitempty"`
	NonoCheck   bool           `json:"nono_check,omitempty" yaml:"nono_check,omitempty"`
	Nonogram    *NonogramClues `json:"nonogram,omitempty" yaml:"-"`

	// Start, pause and end slides (see special.go): the start slide's
	// agenda; the length of a break in minutes and the sound that plays
	// on the big screen when it is over; the end slide's feedback link,
	// contact details and whether it shows a summary of the session.
	Agenda       []string `json:"agenda,omitempty" yaml:"agenda,omitempty"`
	BreakMinutes int      `json:"break_minutes,omitempty" yaml:"break_minutes,omitempty"`
	BreakSound   string   `json:"break_sound,omitempty" yaml:"break_sound,omitempty"`
	FeedbackURL  string   `json:"feedback_url,omitempty" yaml:"feedback_url,omitempty"`
	Contact      string   `json:"contact,omitempty" yaml:"contact,omitempty"`
	ShowSummary  bool     `json:"show_summary,omitempty" yaml:"show_summary,omitempty"`
	// Links are buttons that take the live session to another
	// presentation or one of its slides (see links.go). Presenter only.
	Links []SlideLink `json:"links,omitempty" yaml:"links,omitempty"`
	// ReactionMode is "custom" to use the slide's own ReactionSet or
	// "off" for no reactions on this slide; empty inherits the
	// presentation's set (see reactions.go).
	ReactionMode string   `json:"reaction_mode,omitempty" yaml:"reaction_mode,omitempty"`
	ReactionSet  []string `json:"reaction_set,omitempty" yaml:"reaction_set,omitempty"`

	// HideLogo hides the presentation logo on this slide (see logo.go).
	HideLogo bool `json:"hide_logo,omitempty" yaml:"hide_logo,omitempty"`
}

// Settings controls presentation behaviour and look.
type Settings struct {
	Theme           string `json:"theme" yaml:"theme,omitempty"`
	Font            string `json:"font" yaml:"font,omitempty"`
	Background      string `json:"background,omitempty" yaml:"background,omitempty"`
	Frame           string `json:"frame" yaml:"frame,omitempty"`
	Layout          string `json:"layout" yaml:"layout,omitempty"`
	Logo            string `json:"logo,omitempty" yaml:"logo,omitempty"`
	PrimaryColor    string `json:"primary_color,omitempty" yaml:"primary_color,omitempty"`
	AccentColor     string `json:"accent_color,omitempty" yaml:"accent_color,omitempty"`
	Pace            string `json:"pace" yaml:"pace,omitempty"`
	ResultsOnPhones bool   `json:"results_on_phones" yaml:"results_on_phones,omitempty"`
	HideResults     bool   `json:"hide_results" yaml:"hide_results,omitempty"`
	QAEnabled       bool   `json:"qa_enabled" yaml:"qa_enabled,omitempty"`
	QAModeration    bool   `json:"qa_moderation" yaml:"qa_moderation,omitempty"`
	// QAOpensAt and QAClosesAt are optional opening hours (RFC 3339, UTC)
	// for collecting questions independently of the live session;
	// QAPublishFollowup shows the follow-up list (status and published
	// answers) to participants after the event. See qa.go.
	QAOpensAt         string `json:"qa_opens_at,omitempty" yaml:"qa_opens_at,omitempty"`
	QAClosesAt        string `json:"qa_closes_at,omitempty" yaml:"qa_closes_at,omitempty"`
	QAPublishFollowup bool   `json:"qa_publish_followup,omitempty" yaml:"qa_publish_followup,omitempty"`
	TextModeration    bool   `json:"text_moderation" yaml:"text_moderation,omitempty"`
	Profanity         string `json:"profanity" yaml:"profanity,omitempty"`
	ShowJoinBar       bool   `json:"show_join_bar" yaml:"show_join_bar,omitempty"`
	Language          string `json:"language" yaml:"language,omitempty"`
	Nicknames         bool   `json:"nicknames" yaml:"nicknames,omitempty"`
	// Avatars asks quiz participants for an avatar of the picture library
	// besides their nickname (see avatars.go).
	Avatars   bool `json:"avatars,omitempty" yaml:"avatars,omitempty"`
	Reactions bool `json:"reactions" yaml:"reactions,omitempty"`
	// ReactionSet is the presentation's own set of reactions (emoji ids
	// of the library, see reactions.go); empty is the standard set.
	ReactionSet []string `json:"reaction_set,omitempty" yaml:"reaction_set,omitempty"`
	// Teams configures team play for quizzes (see teams.go).
	Teams *TeamSettings `json:"teams,omitempty" yaml:"teams,omitempty"`
	// ProjectorMode forces the high-contrast variant of the theme on the
	// big screen; ProjectorScale is the big screen's zoom (percent,
	// 50–300): it scales the slide text, charts and word clouds.
	ProjectorMode  bool `json:"projector_mode" yaml:"projector_mode,omitempty"`
	ProjectorScale int  `json:"projector_scale" yaml:"projector_scale,omitempty"`
	// AIOptOut keeps this presentation's answers away from AI features
	// even when the server has AI enabled.
	AIOptOut bool `json:"ai_opt_out,omitempty" yaml:"ai_opt_out,omitempty"`
	// DurableAnswers makes every answer receipt wait until the answer is
	// stored in the database, whatever live.durability says (binding
	// votes). Exam mode (ParticipantAccess "sso") implies it.
	DurableAnswers bool `json:"durable_answers,omitempty" yaml:"durable_answers,omitempty"`
	// ParticipantAccess is "open" (default, stored as "") or "sso" (exam
	// mode, see access.go) with optional allowed domains and IdP groups.
	ParticipantAccess string   `json:"participant_access,omitempty" yaml:"participant_access,omitempty"`
	AccessDomains     []string `json:"access_domains,omitempty" yaml:"access_domains,omitempty"`
	AccessGroups      []string `json:"access_groups,omitempty" yaml:"access_groups,omitempty"`
	// Draw adds questions drawn at random from the content catalogue to
	// every new session; ShuffleQuestions gives each participant their
	// own question order in self-paced mode (see catalogue.go).
	Draw             *Draw `json:"draw,omitempty" yaml:"draw,omitempty"`
	ShuffleQuestions bool  `json:"shuffle_questions,omitempty" yaml:"shuffle_questions,omitempty"`
	// BreakdownMinGroup raises the minimum group size of "Break down
	// by…" tables for this presentation (0: the organisation minimum,
	// which it can never lower).
	BreakdownMinGroup int `json:"breakdown_min_group,omitempty" yaml:"breakdown_min_group,omitempty"`
	// JoinQROnly admits participants only through the QR code / join link
	// (an unguessable token), not by typing the join code. JoinQRRotate
	// issues a new link every time a new session starts. See joincode.go.
	JoinQROnly   bool `json:"join_qr_only,omitempty" yaml:"join_qr_only,omitempty"`
	JoinQRRotate bool `json:"join_qr_rotate,omitempty" yaml:"join_qr_rotate,omitempty"`
	// Progress shows a progress meter on participant screens (see
	// progress.go).
	Progress *ProgressSettings `json:"progress,omitempty" yaml:"progress,omitempty"`
	// Sound is the background track and the live event sounds (see
	// sound.go); nil plays nothing.
	Sound *SoundSettings `json:"sound,omitempty" yaml:"sound,omitempty"`
	// EffectsOff starts every live session with the slides' visual
	// effects turned off (the presenter can turn them on from the
	// console); see effects.go.
	EffectsOff bool `json:"effects_off,omitempty" yaml:"effects_off,omitempty"`
	// Next is the presentation that follows this one (see links.go); nil
	// ends the session as before.
	Next *ChainNext `json:"next,omitempty" yaml:"next,omitempty"`

	// LogoStyle places the logo and sets its size, opacity and plate
	// (see logo.go); nil is the default look.
	LogoStyle *LogoStyle `json:"logo_style,omitempty" yaml:"logo_style,omitempty"`

	// HideStartOnPhones and HideEndOnPhones show the start and the end
	// screen only on the big screen: phones get the waiting or thank-you
	// screen instead, never the screen's content (see special.go).
	HideStartOnPhones bool `json:"hide_start_on_phones,omitempty" yaml:"hide_start_on_phones,omitempty"`
	HideEndOnPhones   bool `json:"hide_end_on_phones,omitempty" yaml:"hide_end_on_phones,omitempty"`

	// BackgroundFx is the transform of Background (see imagefx.go).
	BackgroundFx *ImageFx `json:"background_fx,omitempty" yaml:"background_fx,omitempty"`
}

// MaxBreakdownMinGroup bounds Settings.BreakdownMinGroup.
const MaxBreakdownMinGroup = 1000

// Presentation is an editable deck of slides.
type Presentation struct {
	ID        string   `json:"id" yaml:"-"`
	OwnerID   string   `json:"owner_id" yaml:"-"`
	Title     string   `json:"title" yaml:"title"`
	Code      string   `json:"code" yaml:"-"`
	Settings  Settings `json:"settings" yaml:"settings"`
	Slides    []Slide  `json:"slides" yaml:"slides"`
	CreatedAt int64    `json:"created_at" yaml:"-"`
	UpdatedAt int64    `json:"updated_at" yaml:"-"`
	Archived  bool     `json:"archived" yaml:"-"`
	// Revision increases with every saved change (collaborative editing).
	Revision int64 `json:"revision" yaml:"-"`
	// Collab records which revision last changed each part (see collab.go).
	Collab *CollabMeta `json:"collab,omitempty" yaml:"-"`
}

// SlideByID returns the slide with id and its index, or nil, -1.
func (p *Presentation) SlideByID(id string) (*Slide, int) {
	for i := range p.Slides {
		if p.Slides[i].ID == id {
			return &p.Slides[i], i
		}
	}
	return nil, -1
}

// Bounds of Settings.ProjectorScale (the big screen zoom, percent of the
// normal size).
const (
	ProjectorScaleMin     = 50
	ProjectorScaleMax     = 300
	ProjectorScaleDefault = 100
)

// Enumerations for settings.
var (
	Themes  = []string{"light", "dark", "spring", "summer", "autumn", "winter", "sky", "ocean", "forest", "rainbow", "camouflage", "sunset", "midnight", "nordic", "sakura", "desert", "aurora", "candy", "coffee", "contrast", "mono", "lavender", "professional", "executive", "corporate", "minimal", "academic", "technical", "artisan", "studio", "gallery", "playful", "bold", "elegant", "classic", "retro", "futuristic", "cinematic", "organic"}
	Fonts   = []string{"inter", "atkinson", "fraunces", "space", "system", "mono", "montserrat", "nunito", "raleway", "plex", "outfit", "worksans", "lora", "playfair", "sourceserif", "garamond", "oswald", "orbitron", "caveat", "plexmono", "lexend"}
	Frames  = []string{"none", "rounded", "card", "polaroid", "neon", "glass"}
	Layouts = []string{"classic", "split", "focus", "minimal"}
	Charts  = []string{"bars", "columns", "donut", "pie", "dots"}
	Paces   = []string{"presenter", "audience"}
	Langs   = []string{"en", "sv", "nb", "da", "fi"}
	Filters = []string{"inherit", "mask", "block", "off"}
)

func oneOf(v string, set []string) bool {
	for _, s := range set {
		if s == v {
			return true
		}
	}
	return false
}

// ValidationError describes an invalid field.
type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e *ValidationError) Error() string { return e.Field + ": " + e.Message }

func verr(field, format string, a ...any) error {
	return &ValidationError{Field: field, Message: fmt.Sprintf(format, a...)}
}

// IsValidation reports whether err is (or wraps) a ValidationError.
func IsValidation(err error) bool {
	var v *ValidationError
	return errors.As(err, &v)
}

var idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
var colorRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// ValidID reports whether s is acceptable as a client supplied identifier.
func ValidID(s string) bool { return idRe.MatchString(s) }

var idEnc = base32.NewEncoding("abcdefghijkmnpqrstuvwxyz23456789").WithPadding(base32.NoPadding)

// NewID returns a random 16 character identifier (80 bits of entropy).
func NewID() string {
	var b [10]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return idEnc.EncodeToString(b[:])
}

// ValidMediaRef reports whether s is an acceptable image reference: empty,
// a local media path (/media/<id>) or an absolute https URL.
func ValidMediaRef(s string) bool {
	if s == "" {
		return true
	}
	if len(s) > MaxURLLength || strings.ContainsAny(s, " \"'<>\\`\r\n\t") {
		return false
	}
	if strings.HasPrefix(s, "/media/") {
		return ValidID(strings.TrimPrefix(s, "/media/"))
	}
	if strings.HasPrefix(s, "/static/") {
		rest := strings.TrimPrefix(s, "/static/")
		return rest != "" && !strings.Contains(rest, "..")
	}
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}

// ValidImageRef reports whether s is an acceptable picture of a slide, an
// option or the logo: anything ValidMediaRef accepts or a reference to the
// built-in picture library ("icon:rocket", "clipart:team-highfive", see
// package art).
func ValidImageRef(s string) bool {
	if art.IsRef(s) {
		return art.ValidRef(s)
	}
	return ValidMediaRef(s)
}

// ValidImageRefIn is ValidImageRef for a picture used in place (art.Place…):
// animations only as a slide's picture, emoji nowhere they would have to be
// drawn without a browser (the logo in exports).
func ValidImageRefIn(s, place string) bool {
	if art.IsRef(s) {
		return art.ValidRefIn(s, place)
	}
	return ValidMediaRef(s)
}

// slidePicturePlace is where a slide's picture is used: the board of a pin
// slide, a pin quiz or a jigsaw (drawn behind pins or cut into pieces), or
// the slide itself.
func slidePicturePlace(s *Slide) string {
	if s.Type == Pin || s.Type == Jigsaw || (s.Type == Quiz && s.QuizKind == QuizPin) {
		return art.PlaceBoard
	}
	return art.PlaceSlide
}

const imageRefRule = "must be an uploaded image, an https URL or a picture from the library"

func clampDefault(v, lo, hi, def int) int {
	if v == 0 {
		return def
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// NormalizeSettings validates settings and applies defaults.
func NormalizeSettings(s *Settings) error {
	if s.Theme == "" {
		s.Theme = "light"
	}
	if !oneOf(s.Theme, Themes) {
		return verr("settings.theme", "unknown theme %q", s.Theme)
	}
	if s.Font == "" {
		s.Font = "inter"
	}
	if !oneOf(s.Font, Fonts) {
		return verr("settings.font", "unknown font %q", s.Font)
	}
	if s.Frame == "" {
		s.Frame = "none"
	}
	if !oneOf(s.Frame, Frames) {
		return verr("settings.frame", "unknown frame %q", s.Frame)
	}
	if s.Layout == "" {
		s.Layout = "classic"
	}
	if !oneOf(s.Layout, Layouts) {
		return verr("settings.layout", "unknown layout %q", s.Layout)
	}
	if s.Pace == "" {
		s.Pace = "presenter"
	}
	if !oneOf(s.Pace, Paces) {
		return verr("settings.pace", "must be presenter or audience")
	}
	if s.Language == "" {
		s.Language = "en"
	}
	if !oneOf(s.Language, Langs) {
		return verr("settings.language", "unsupported language %q", s.Language)
	}
	if s.Profanity == "" {
		s.Profanity = "inherit"
	}
	if !oneOf(s.Profanity, Filters) {
		return verr("settings.profanity", "must be inherit, mask, block or off")
	}
	for name, c := range map[string]string{"settings.primary_color": s.PrimaryColor, "settings.accent_color": s.AccentColor} {
		if c != "" && !colorRe.MatchString(c) {
			return verr(name, "must be #RRGGBB")
		}
	}
	if !ValidBackgroundRef(s.Background) {
		return verr("settings.background", backgroundRule)
	}
	if err := normalizeBackgroundFx(&s.BackgroundFx, s.Background, "settings.background_fx"); err != nil {
		return err
	}
	if !ValidImageRefIn(s.Logo, art.PlaceLogo) {
		return verr("settings.logo", imageRefRule)
	}
	if s.LogoStyle != nil {
		if err := normalizeLogoStyle(s.LogoStyle); err != nil {
			return err
		}
	}
	if s.Teams != nil {
		if err := normalizeTeams(s.Teams); err != nil {
			return err
		}
	}
	if s.ProjectorScale == 0 {
		s.ProjectorScale = ProjectorScaleDefault
	}
	if s.ProjectorScale < ProjectorScaleMin || s.ProjectorScale > ProjectorScaleMax {
		return verr("settings.projector_scale", "must be between %d and %d", ProjectorScaleMin, ProjectorScaleMax)
	}
	if err := normalizeQAWindow(s); err != nil {
		return err
	}
	if err := normalizeDraw(s); err != nil {
		return err
	}
	if err := normalizeSoundSettings(s); err != nil {
		return err
	}
	if s.BreakdownMinGroup < 0 || s.BreakdownMinGroup > MaxBreakdownMinGroup {
		return verr("settings.breakdown_min_group", "must be between 0 and %d", MaxBreakdownMinGroup)
	}
	if s.Progress != nil {
		if err := normalizeProgress(s.Progress); err != nil {
			return err
		}
	}
	if err := normalizeNext(s); err != nil {
		return err
	}
	if err := normalizeSettingsReactions(s); err != nil {
		return err
	}
	return normalizeAccess(s)
}

func normalizeOptions(field string, opts []Option, min, max int) ([]Option, error) {
	if len(opts) > max {
		return nil, verr(field, "at most %d items", max)
	}
	seen := map[string]bool{}
	out := make([]Option, 0, len(opts))
	for i, o := range opts {
		o.Label = textutil.Line(o.Label, MaxLabelRunes)
		o.Alt = textutil.Line(o.Alt, MaxAltRunes)
		o.Match = textutil.Line(o.Match, MaxLabelRunes)
		o.MatchAlt = textutil.Line(o.MatchAlt, MaxAltRunes)
		if !ValidImageRefIn(o.MatchImage, art.PlaceOption) {
			return nil, verr(fmt.Sprintf("%s[%d].match_image", field, i), "invalid image reference")
		}
		if o.ID == "" {
			o.ID = NewID()
		}
		if !ValidID(o.ID) {
			return nil, verr(fmt.Sprintf("%s[%d].id", field, i), "invalid id")
		}
		if seen[o.ID] {
			return nil, verr(fmt.Sprintf("%s[%d].id", field, i), "duplicate id")
		}
		if !ValidImageRefIn(o.Image, art.PlaceOption) {
			return nil, verr(fmt.Sprintf("%s[%d].image", field, i), "invalid image reference")
		}
		if o.Label == "" && o.Image == "" {
			return nil, verr(fmt.Sprintf("%s[%d].label", field, i), "label is required")
		}
		seen[o.ID] = true
		out = append(out, o)
	}
	if len(out) < min {
		return nil, verr(field, "at least %d items required", min)
	}
	return out, nil
}

// NormalizeSlide validates a slide in place. Index is used for error paths.
// Default labels (yes/no, true/false) are English; Normalize uses the
// presentation's language.
func NormalizeSlide(s *Slide, index int) error { return normalizeSlide(s, index, "en") }

// NormalizeSlideIn is NormalizeSlide with default labels in lang.
func NormalizeSlideIn(s *Slide, index int, lang string) error { return normalizeSlide(s, index, lang) }

func normalizeSlide(s *Slide, index int, lang string) error {
	f := func(name string) string { return fmt.Sprintf("slides[%d].%s", index, name) }
	if !s.Type.Valid() {
		return verr(f("type"), "unknown slide type %q", s.Type)
	}
	if s.ID == "" {
		s.ID = NewID()
	}
	if !ValidID(s.ID) {
		return verr(f("id"), "invalid id")
	}
	s.Title = textutil.Line(s.Title, MaxTitleRunes)
	s.Body = textutil.Block(s.Body, MaxBodyRunes)
	s.Notes = textutil.Block(s.Notes, MaxNotesRunes)
	s.MinLabel = textutil.Line(s.MinLabel, MaxLabelRunes)
	s.MaxLabel = textutil.Line(s.MaxLabel, MaxLabelRunes)
	if !ValidImageRefIn(s.Image, slidePicturePlace(s)) {
		return verr(f("image"), imageRefRule)
	}
	// The text alternative of the slide picture; empty marks it decorative
	// (a pin quiz requires one, see normalizePinQuiz).
	s.ImageAlt = textutil.Line(s.ImageAlt, MaxImageAltRunes)
	if s.Image == "" {
		s.ImageAlt = ""
	}
	if s.Background != BackgroundNone && !ValidBackgroundRef(s.Background) {
		return verr(f("background"), backgroundRule)
	}
	if err := normalizeSlideFx(s, f); err != nil {
		return err
	}
	if s.Chart != "" && !oneOf(s.Chart, Charts) {
		return verr(f("chart"), "unknown chart %q", s.Chart)
	}
	s.Layout = textutil.Line(s.Layout, 32)
	if err := normalizeSource(s, f); err != nil {
		return err
	}
	if err := normalizeLinks(s, f); err != nil {
		return err
	}
	if err := normalizeSlideReactions(s, f); err != nil {
		return err
	}
	var err error
	switch s.Type {
	case MultipleChoice:
		if s.Options, err = normalizeOptions(f("options"), s.Options, 1, MaxOptions); err != nil {
			return err
		}
		if s.Chart == "" {
			s.Chart = "bars"
		}
		if s.MultiSelect {
			s.MaxChoices = clampDefault(s.MaxChoices, 1, len(s.Options), len(s.Options))
		} else {
			s.MaxChoices = 1
		}
	case Quiz:
		if err := normalizeQuiz(s, f, lang); err != nil {
			return err
		}
	case Ranking:
		if s.Options, err = normalizeOptions(f("options"), s.Options, 2, 20); err != nil {
			return err
		}
	case Scale:
		if s.Options, err = normalizeOptions(f("options"), s.Options, 1, 20); err != nil {
			return err
		}
		if s.ScaleMin == 0 && s.ScaleMax == 0 {
			s.ScaleMin, s.ScaleMax = 1, 5
		}
		if s.ScaleMin < 0 || s.ScaleMin > 1 || s.ScaleMax < 2 || s.ScaleMax > 10 || s.ScaleMin >= s.ScaleMax {
			return verr(f("scale_max"), "scale must start at 0 or 1 and end between 2 and 10")
		}
	case WordCloud:
		s.MaxEntries = clampDefault(s.MaxEntries, 1, 10, 3)
		s.MaxLength = clampDefault(s.MaxLength, 1, 50, 25)
		s.Options = nil
		if err := normalizeCloudLayout(s, f); err != nil {
			return err
		}
	case OpenText:
		s.MaxEntries = clampDefault(s.MaxEntries, 1, 10, 3)
		s.MaxLength = clampDefault(s.MaxLength, 1, 1000, 280)
		s.Options = nil
	case Points, Number, Matrix, Pin, Form:
		if err := normalizeInteractive(s, f); err != nil {
			return err
		}
		if s.Type == Matrix {
			if err := normalizePositioning(s, f, lang); err != nil {
				return err
			}
		}
	case QuadrantNotes, Prediction, BeforeAfter, BestWorst, Pairwise:
		if err := normalizeExercise(s, f, lang); err != nil {
			return err
		}
	case Crossword, Bingo, WordSearch, Jigsaw, Sudoku, Nonogram:
		if err := normalizePuzzle(s, f, lang); err != nil {
			return err
		}
	case ImageChoice:
		if err := normalizeImageChoice(s, f); err != nil {
			return err
		}
	case Slider:
		if err := normalizeSlider(s, f); err != nil {
			return err
		}
	case YesNo, NPS, FillBlanks, Categorize:
		if err := normalizeQuestion(s, f, lang); err != nil {
			return err
		}
	default:
		s.Options = nil
	}
	if err := normalizeSpecial(s, f); err != nil {
		return err
	}
	clearInteractive(s)
	clearQuestion(s)
	clearPositioning(s)
	clearExercise(s)
	clearPuzzle(s)
	if s.Video != nil {
		if err := NormalizeVideo(s.Video, f("video")); err != nil {
			return err
		}
	}
	if err := normalizeSlideSound(s, f); err != nil {
		return err
	}
	if err := normalizeTimer(s, f); err != nil {
		return err
	}
	if !s.keepsCorrect() {
		s.Correct = nil
	}
	if s.Type != Quiz {
		s.TimeLimit = 0
	}
	if err := normalizeSoundStarts(s, f); err != nil {
		return err
	}
	if err := normalizeSlideEffect(s, f); err != nil {
		return err
	}
	if s.Type != Quiz && !s.Type.IsPuzzle() {
		s.Points = 0
	}
	clearQuiz(s)
	if s.Type != Scale && s.Type != BeforeAfter {
		s.ScaleMin, s.ScaleMax = 0, 0
	}
	if s.Type != Content {
		s.DataChart = nil
	} else if s.DataChart != nil {
		if err := NormalizeDataChart(s.DataChart, f("data_chart")); err != nil {
			return err
		}
	}
	if s.Type != MultipleChoice && s.Type != Quiz && s.Type != ImageChoice && s.Type != YesNo {
		s.MultiSelect = false
		s.MaxChoices = 0
	}
	if s.Title == "" && s.Type != Content && s.Type != Leaderboard && s.Type != QA && !s.Type.IsSpecial() {
		return verr(f("title"), "a question is required")
	}
	return nil
}

// normalizeChoiceQuiz validates the classic multiple choice quiz.
func normalizeChoiceQuiz(s *Slide, f func(string) string) error {
	var err error
	if s.Options, err = normalizeOptions(f("options"), s.Options, 2, 8); err != nil {
		return err
	}
	return checkCorrect(s, f)
}

// checkCorrect requires at least one known, distinct correct option.
func checkCorrect(s *Slide, f func(string) string) error {
	if len(s.Correct) == 0 {
		return verr(f("correct"), "mark at least one correct answer")
	}
	ids := optionSet(s.Options)
	seen := map[string]bool{}
	for _, c := range s.Correct {
		if !ids[c] || seen[c] {
			return verr(f("correct"), "unknown or duplicate option %q", c)
		}
		seen[c] = true
	}
	return nil
}

// Normalize validates and normalises a presentation in place.
func Normalize(p *Presentation) error {
	p.Title = textutil.Line(p.Title, MaxPresTitle)
	if p.Title == "" {
		return verr("title", "is required")
	}
	if err := NormalizeSettings(&p.Settings); err != nil {
		return err
	}
	if len(p.Slides) > MaxSlides {
		return verr("slides", "at most %d slides", MaxSlides)
	}
	seen := map[string]bool{}
	for i := range p.Slides {
		if err := normalizeSlide(&p.Slides[i], i, p.Settings.Language); err != nil {
			return err
		}
		if seen[p.Slides[i].ID] {
			return verr(fmt.Sprintf("slides[%d].id", i), "duplicate id")
		}
		seen[p.Slides[i].ID] = true
	}
	if err := normalizePools(p); err != nil {
		return err
	}
	return normalizeBranching(p)
}

// Answer is a participant's response to an interactive slide. Only the
// field relevant to the slide type is used.
type Answer struct {
	Choices   []string              `json:"choices,omitempty"`
	Words     []string              `json:"words,omitempty"`
	Text      string                `json:"text,omitempty"`
	Scores    map[string]int        `json:"scores,omitempty"`
	Order     []string              `json:"order,omitempty"`
	Points    map[string]int        `json:"points,omitempty"`
	Number    *float64              `json:"number,omitempty"`
	Positions map[string]Point      `json:"positions,omitempty"`
	Pins      []Point               `json:"pins,omitempty"`
	Fields    map[string]FieldValue `json:"fields,omitempty"`
	// Blanks are the answers to a fill-in-the-blanks question, one per
	// blank in order ("" for a blank left empty).
	Blanks []string `json:"blanks,omitempty"`
	// Buckets maps item ids to category ids (categorise questions and
	// quizzes) or left item ids to the ids of the items whose right-hand
	// text was matched to them (matching pairs).
	Buckets map[string]string `json:"buckets,omitempty"`
	// Grade is set by the server on graded free-text quiz answers (auto
	// accepted or graded by the presenter); clients cannot send it.
	Grade *Grade `json:"grade,omitempty"`
	// Area is the area id of a quadrant brainstorming note (with Text).
	Area string `json:"area,omitempty"`
	// Confidence is the optional confidence rating (1–4) given with an
	// answer to a slide with confidence on.
	Confidence int `json:"confidence,omitempty"`
	// Picks are the best and worst choices of a best–worst slide, one per
	// round; Pairs the choices of a pairwise comparison.
	Picks []BestWorstPick `json:"picks,omitempty"`
	Pairs []PairPick      `json:"pairs,omitempty"`
	// Before and After are a before/after answer's two phases. The server
	// fills them from "number" or "choices" in the current phase; clients
	// cannot send them.
	Before *BeforeAfterValue `json:"before,omitempty"`
	After  *BeforeAfterValue `json:"after,omitempty"`
	// Puzzles (see puzzles.go): Clues are a crossword's typed answers by
	// clue id; Marks the bingo terms marked on the card and Bingo the
	// claim (on stored answers: an accepted bingo). Solved (solved clues)
	// and DoneAt (when the crossword was completed or the bingo accepted,
	// Unix ms) are set by the server; clients cannot send them.
	Clues  map[string]string `json:"clues,omitempty"`
	Marks  []string          `json:"marks,omitempty"`
	Bingo  bool              `json:"bingo,omitempty"`
	Solved []string          `json:"solved,omitempty"`
	DoneAt int64             `json:"done_at,omitempty"`
	// StartAt is when the participant first answered a puzzle (Unix ms,
	// set by the server).
	StartAt int64 `json:"start_at,omitempty"`
	// Finds are word search finds; on stored answers the server keeps the
	// found words only (Word set, both end cells), and Solved their ids.
	Finds []GridFind `json:"finds,omitempty"`
	// Pieces and Turns are a jigsaw arrangement: the piece in each slot
	// and its quarter turns clockwise.
	Pieces []int `json:"pieces,omitempty"`
	Turns  []int `json:"turns,omitempty"`
	// Cells is a sudoku grid (a digit per cell row by row, 0 for empty)
	// or a nonogram grid (0 unknown, 1 filled, 2 marked empty).
	Cells []int `json:"cells,omitempty"`
	// Check asks for a nonogram error check; the server answers with the
	// rows and columns that hold a mistake (WrongRows, WrongCols, 0-based)
	// and counts the Checks used.
	Check     bool  `json:"check,omitempty"`
	WrongRows []int `json:"wrong_rows,omitempty"`
	WrongCols []int `json:"wrong_cols,omitempty"`
	Checks    int   `json:"checks,omitempty"`
	// Elapsed is set by the server on quiz answers: milliseconds from the
	// start of the question to the answer (catalogue statistics). Clients
	// cannot send it.
	Elapsed int64 `json:"elapsed_ms,omitempty"`
}

func optionSet(opts []Option) map[string]bool {
	m := make(map[string]bool, len(opts))
	for _, o := range opts {
		m[o.ID] = true
	}
	return m
}

func uniqueValid(field string, ids []string, valid map[string]bool, min, max int) ([]string, error) {
	if len(ids) < min {
		return nil, verr(field, "choose at least %d", min)
	}
	if len(ids) > max {
		return nil, verr(field, "choose at most %d", max)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if !valid[id] {
			return nil, verr(field, "unknown option")
		}
		if seen[id] {
			return nil, verr(field, "duplicate option")
		}
		seen[id] = true
	}
	return append([]string(nil), ids...), nil
}

// NormalizeAnswer validates a raw answer against a slide and returns a
// cleaned copy containing only the relevant field. Profanity filtering is
// applied separately by the caller.
func NormalizeAnswer(s *Slide, a Answer) (Answer, error) {
	out, err := normalizeAnswer(s, a)
	if err != nil {
		return Answer{}, err
	}
	if s.ConfidenceAllowed() {
		if err := normalizeConfidence(s, a, &out); err != nil {
			return Answer{}, err
		}
	}
	return out, nil
}

func normalizeAnswer(s *Slide, a Answer) (Answer, error) {
	var out Answer
	var err error
	switch s.Type {
	case MultipleChoice, ImageChoice, YesNo:
		out.Choices, err = uniqueValid("choices", a.Choices, optionSet(s.Options), 1, max(1, s.MaxChoices))
	case Quiz:
		return normalizeQuizAnswer(s, a)
	case NPS, FillBlanks, Categorize:
		return normalizeQuestionAnswer(s, a)
	case Ranking:
		out.Order, err = uniqueValid("order", a.Order, optionSet(s.Options), 1, len(s.Options))
	case Scale:
		if len(a.Scores) == 0 {
			return out, verr("scores", "rate at least one statement")
		}
		valid := optionSet(s.Options)
		out.Scores = make(map[string]int, len(a.Scores))
		for k, v := range a.Scores {
			if !valid[k] {
				return Answer{}, verr("scores", "unknown statement")
			}
			if v < s.ScaleMin || v > s.ScaleMax {
				return Answer{}, verr("scores", "value out of range %d-%d", s.ScaleMin, s.ScaleMax)
			}
			out.Scores[k] = v
		}
	case WordCloud:
		if len(a.Words) == 0 {
			return out, verr("words", "enter a word")
		}
		if len(a.Words) > s.MaxEntries {
			return out, verr("words", "at most %d words", s.MaxEntries)
		}
		seen := map[string]bool{}
		for _, w := range a.Words {
			if textutil.RuneLen(textutil.Line(w, 0)) > s.MaxLength {
				return Answer{}, verr("words", "a word is longer than %d characters", s.MaxLength)
			}
			n := textutil.NormalizeWord(w, s.MaxLength)
			if n == "" || seen[n] {
				continue
			}
			seen[n] = true
			out.Words = append(out.Words, n)
		}
		if len(out.Words) == 0 {
			return Answer{}, verr("words", "enter a word")
		}
	case OpenText:
		if textutil.RuneLen(a.Text) > s.MaxLength*4+64 {
			return out, verr("text", "too long")
		}
		out.Text = textutil.Block(a.Text, s.MaxLength)
		if out.Text == "" {
			return out, verr("text", "enter an answer")
		}
	case Points, Number, Matrix, Pin, Form, Slider:
		return normalizeInteractiveAnswer(s, a)
	case QuadrantNotes, Prediction, BeforeAfter, BestWorst, Pairwise:
		return normalizeExerciseAnswer(s, a)
	case Crossword, Bingo, WordSearch, Jigsaw, Sudoku, Nonogram:
		return normalizePuzzleAnswer(s, a)
	default:
		return out, verr("slide", "this slide does not accept answers")
	}
	return out, err
}
