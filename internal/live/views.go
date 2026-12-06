package live

import (
	"encoding/json"

	"github.com/rom/plenum/internal/model"
)

// PublicSlide is the participant-safe projection of a slide: no speaker
// notes and no correct answers until they are revealed.
type PublicSlide struct {
	ID          string          `json:"id"`
	Type        model.SlideType `json:"type"`
	Title       string          `json:"title"`
	Body        string          `json:"body,omitempty"`
	Image       string          `json:"image,omitempty"`
	Options     []model.Option  `json:"options,omitempty"`
	MultiSelect bool            `json:"multi_select,omitempty"`
	MaxChoices  int             `json:"max_choices,omitempty"`
	Correct     []string        `json:"correct,omitempty"`
	TimeLimit   int             `json:"time_limit,omitempty"`
	ScaleMin    int             `json:"scale_min,omitempty"`
	ScaleMax    int             `json:"scale_max,omitempty"`
	MinLabel    string          `json:"min_label,omitempty"`
	MaxLabel    string          `json:"max_label,omitempty"`
	MaxEntries  int             `json:"max_entries,omitempty"`
	MaxLength   int             `json:"max_length,omitempty"`
	Chart       string          `json:"chart,omitempty"`
	Layout      string          `json:"layout,omitempty"`
	Round       int             `json:"round"`

	// DataChart is the presenter-authored chart of a content slide.
	DataChart *model.DataChart `json:"data_chart,omitempty"`
	// BackgroundFx and ImageFx are the transforms of the slide's own
	// background and of its picture (model/imagefx.go).
	BackgroundFx *model.ImageFx `json:"background_fx,omitempty"`
	ImageFx      *model.ImageFx `json:"image_fx,omitempty"`
	// Background is the slide's own background (see model/background.go).
	Background   string            `json:"background,omitempty"`
	Fields       []model.FormField `json:"fields,omitempty"`
	Budget       int               `json:"budget,omitempty"`
	MinValue     float64           `json:"min_value,omitempty"`
	MaxValue     float64           `json:"max_value,omitempty"`
	Step         float64           `json:"step,omitempty"`
	CorrectValue *float64          `json:"correct_value,omitempty"`
	Unit         string            `json:"unit,omitempty"`
	XLabel       string            `json:"x_label,omitempty"`
	YLabel       string            `json:"y_label,omitempty"`
	Quadrants    []string          `json:"quadrants,omitempty"`
	MaxPins      int               `json:"max_pins,omitempty"`
	// ImageAlt describes the image of a pin quiz; Areas are its correct
	// areas, sent only once revealed.
	ImageAlt string       `json:"image_alt,omitempty"`
	Areas    []model.Area `json:"areas,omitempty"`
	// Branching is sent in self-paced mode so phones can follow the same
	// path offline; the server still checks every answer against it.
	Branching *model.Branching `json:"branching,omitempty"`
	// Timer is the countdown in seconds and its options (see
	// model/timer.go): when it starts, what happens at zero and where it
	// is shown.
	Timer      int    `json:"timer,omitempty"`
	TimerStart string `json:"timer_start,omitempty"`
	TimerEnd   string `json:"timer_end,omitempty"`
	TimerShow  string `json:"timer_show,omitempty"`
	// Tolerance is sent with a revealed slider target.
	Tolerance *float64 `json:"tolerance,omitempty"`
	// Video is only sent when the presenter offers it on phones.
	Video *model.Video `json:"video,omitempty"`
	// Sound is the part of the slide's sound that plays on phones.
	Sound *model.SlideSound `json:"sound,omitempty"`
	// Effect is the slide's visual effect when it also plays on phones.
	Effect *model.SlideEffect `json:"effect,omitempty"`

	// New question and quiz types. Accepted answers, the explanation and
	// correct pairs or categories are only sent once revealed; the items
	// of an order quiz are shuffled until then and the right-hand items of
	// a matching quiz carry opaque ids (Right).
	QuizKind      string         `json:"quiz_kind,omitempty"`
	Accepted      []string       `json:"accepted,omitempty"`
	PartialCredit bool           `json:"partial_credit,omitempty"`
	Explanation   string         `json:"explanation,omitempty"`
	Shuffle       bool           `json:"shuffle,omitempty"`
	Cloze         string         `json:"cloze,omitempty"`
	Categories    []model.Option `json:"categories,omitempty"`
	Right         []model.Option `json:"right,omitempty"`
	CloudLayout   string         `json:"cloud_layout,omitempty"`

	// Exercise types and two-axis positioning (see model/exercises.go).
	// Phase is the live phase of a prediction or before/after slide.
	Preset     string `json:"preset,omitempty"`
	XMinLabel  string `json:"x_min_label,omitempty"`
	XMaxLabel  string `json:"x_max_label,omitempty"`
	YMinLabel  string `json:"y_min_label,omitempty"`
	YMaxLabel  string `json:"y_max_label,omitempty"`
	Steps      int    `json:"steps,omitempty"`
	Format     string `json:"format,omitempty"`
	SetSize    int    `json:"set_size,omitempty"`
	Rounds     int    `json:"rounds,omitempty"`
	Confidence bool   `json:"confidence,omitempty"`
	Phase      string `json:"phase,omitempty"`

	// Puzzle types (see model/puzzles.go and puzzles.go). The crossword
	// grid comes without its letters until revealed; Called are the called
	// bingo terms; Revealed is set once the presenter shows the solution.
	Crossword  *model.CrosswordGrid `json:"crossword,omitempty"`
	SolveShare int                  `json:"solve_share,omitempty"`
	CardSize   int                  `json:"card_size,omitempty"`
	FreeCenter bool                 `json:"free_center,omitempty"`
	BingoMode  string               `json:"bingo_mode,omitempty"`
	BingoWin   string               `json:"bingo_win,omitempty"`
	PoolFrom   string               `json:"pool_from,omitempty"`
	Called     []string             `json:"called,omitempty"`
	Revealed   bool                 `json:"revealed,omitempty"`
	// Word search: the letter grid, without where the words lie until
	// revealed.
	GridSize  int             `json:"grid_size,omitempty"`
	Backwards bool            `json:"backwards,omitempty"`
	WordGrid  *model.WordGrid `json:"word_grid,omitempty"`
	// Jigsaw: pieces per side and whether pieces start turned. Points are
	// what finishing a puzzle is worth (0: none).
	JigsawSize   int  `json:"jigsaw_size,omitempty"`
	Rotation     bool `json:"rotation,omitempty"`
	PuzzlePoints int  `json:"puzzle_points,omitempty"`
	// Sudoku: the puzzle, without its solution until revealed.
	Sudoku *model.SudokuGrid `json:"sudoku,omitempty"`
	// Nonogram: the clues (the picture only once revealed) and whether
	// players may ask for an error check.
	Nonogram  *model.NonogramClues `json:"nonogram,omitempty"`
	NonoCheck bool                 `json:"nono_check,omitempty"`
}

// hideAnswers returns a copy of a slide without anything that gives the
// answer away before the reveal: correct options, values and accepted
// answers, explanations, correct pairs and categories, the correct areas
// of a pin quiz, and the stored
// (correct) order of an order quiz. seed keys the shuffled order and the
// opaque ids of matching items.
func hideAnswers(s *model.Slide, seed string) model.Slide {
	c := *s
	c.Correct, c.CorrectValue, c.Accepted, c.Explanation, c.Fuzzy = nil, nil, nil, "", false
	c.Tolerance, c.Areas = nil, nil
	if s.IsQuiz(model.QuizOrder) {
		c.Options = shuffled(seed, s.ID, s.Options)
	}
	if s.Crossword != nil {
		g := *s.Crossword
		g.Entries = make([]model.CrossEntry, len(s.Crossword.Entries))
		for i, e := range s.Crossword.Entries {
			e.Answer = ""
			g.Entries[i] = e
		}
		c.Crossword = &g
	}
	if s.WordGrid != nil {
		g := *s.WordGrid
		g.Words = nil
		c.WordGrid = &g
	}
	if s.Sudoku != nil {
		g := *s.Sudoku
		g.Solution = ""
		c.Sudoku = &g
		c.SudokuGivens = ""
	}
	if s.Nonogram != nil || s.NonoCells != "" {
		c.NonoCells, c.NonoColors, c.NonoImage, c.NonoPicture = "", nil, "", ""
		if s.Nonogram != nil {
			g := *s.Nonogram
			g.Cells, g.Colors, g.Stuck = "", nil, nil
			c.Nonogram = &g
		}
	}
	if s.IsQuiz(model.QuizMatch) || s.IsQuiz(model.QuizCategorize) || s.Type == model.Crossword {
		c.Options = make([]model.Option, len(s.Options))
		for i, o := range s.Options {
			o.Match, o.MatchImage, o.MatchAlt = "", "", ""
			c.Options[i] = o
		}
	}
	return c
}

func publicSlide(s *model.Slide, round int, revealed bool, seed string) PublicSlide {
	var right []model.Option
	if s.IsQuiz(model.QuizMatch) {
		right = matchRight(seed, s)
	}
	if !revealed {
		h := hideAnswers(s, seed)
		s = &h
	}
	p := PublicSlide{
		ID: s.ID, Type: s.Type, Title: s.Title, Body: s.Body, Image: s.Image, Options: s.Options,
		MultiSelect: s.MultiSelect, MaxChoices: s.MaxChoices, TimeLimit: s.TimeLimit,
		ScaleMin: s.ScaleMin, ScaleMax: s.ScaleMax, MinLabel: s.MinLabel, MaxLabel: s.MaxLabel,
		MaxEntries: s.MaxEntries, MaxLength: s.MaxLength, Chart: s.Chart, Layout: s.Layout, Round: round,
		DataChart: s.DataChart, Background: s.Background, BackgroundFx: s.BackgroundFx, ImageFx: s.ImageFx,
		Fields: s.Fields, Budget: s.Budget, MinValue: s.MinValue, MaxValue: s.MaxValue, Step: s.Step,
		Unit: s.Unit, XLabel: s.XLabel, YLabel: s.YLabel, Quadrants: s.Quadrants, MaxPins: s.MaxPins,
		ImageAlt: s.ImageAlt, Areas: s.Areas,
		Timer: s.Timer, TimerStart: s.TimerStart, TimerEnd: s.TimerEnd, TimerShow: s.TimerShow,
		QuizKind: s.QuizKind, Accepted: s.Accepted, PartialCredit: s.PartialCredit, Explanation: s.Explanation,
		Shuffle: s.Shuffle, Cloze: s.Cloze, Categories: s.Categories, Right: right, CloudLayout: s.CloudLayout,
		Preset: s.Preset, XMinLabel: s.XMinLabel, XMaxLabel: s.XMaxLabel, YMinLabel: s.YMinLabel, YMaxLabel: s.YMaxLabel,
		Steps: s.Steps, Format: s.Format, SetSize: s.SetSize, Rounds: s.Rounds, Confidence: s.Confidence,
		Crossword: s.Crossword, SolveShare: s.SolveShare, CardSize: s.CardSize, FreeCenter: s.FreeCenter,
		BingoMode: s.BingoMode, BingoWin: s.BingoWin, PoolFrom: s.PoolFrom,
		GridSize: s.GridSize, Backwards: s.Backwards, WordGrid: s.WordGrid,
		JigsawSize: s.JigsawSize, Rotation: s.Rotation, Sudoku: s.Sudoku, Nonogram: s.Nonogram, NonoCheck: s.NonoCheck,
	}
	if s.Type.IsPuzzle() {
		p.PuzzlePoints = s.Points
	}
	if revealed {
		p.Correct = s.Correct
		p.CorrectValue = s.CorrectValue
		p.Tolerance = s.Tolerance
	}
	if s.Video != nil && s.Video.OnPhones {
		p.Video = s.Video
	}
	p.Sound = s.Sound.ForPhones()
	p.Effect = s.Effect.ForPhones()
	return p
}

// PublicSettings are the presentation settings participants need.
type PublicSettings struct {
	Theme           string `json:"theme"`
	Font            string `json:"font"`
	Background      string `json:"background,omitempty"`
	Frame           string `json:"frame"`
	Layout          string `json:"layout"`
	Logo            string `json:"logo,omitempty"`
	PrimaryColor    string `json:"primary_color,omitempty"`
	AccentColor     string `json:"accent_color,omitempty"`
	Pace            string `json:"pace"`
	ResultsOnPhones bool   `json:"results_on_phones"`
	QAEnabled       bool   `json:"qa_enabled"`
	Language        string `json:"language"`
	Nicknames       bool   `json:"nicknames"`
	Avatars         bool   `json:"avatars,omitempty"`
	Reactions       bool   `json:"reactions"`
	// Teams is set when team play is on.
	Teams *model.TeamSettings `json:"teams,omitempty"`
	// Q&A opening hours (RFC 3339) and whether the follow-up list is
	// published; phones show "Questions open until …" from them.
	QAOpensAt         string `json:"qa_opens_at,omitempty"`
	QAClosesAt        string `json:"qa_closes_at,omitempty"`
	QAPublishFollowup bool   `json:"qa_publish_followup,omitempty"`
	// Progress configures the progress meter (only when it is on).
	Progress *model.ProgressSettings `json:"progress,omitempty"`
	// Sound is the background track and event sounds that play on phones.
	Sound *model.SoundSettings `json:"sound,omitempty"`

	// LogoStyle is the logo's look; phones use its opacity and plate.
	LogoStyle *model.LogoStyle `json:"logo_style,omitempty"`

	// BackgroundFx is the transform of Background.
	BackgroundFx *model.ImageFx `json:"background_fx,omitempty"`
}

// PublicSettingsOf projects settings for participants.
func PublicSettingsOf(s model.Settings) PublicSettings { return publicSettings(s) }

func publicSettings(s model.Settings) PublicSettings {
	return PublicSettings{Theme: s.Theme, Font: s.Font, Background: s.Background, Frame: s.Frame, Layout: s.Layout,
		Logo: s.Logo, PrimaryColor: s.PrimaryColor, AccentColor: s.AccentColor, Pace: s.Pace,
		ResultsOnPhones: s.ResultsOnPhones, QAEnabled: s.QAEnabled, Language: s.Language,
		Nicknames: s.Nicknames, Avatars: s.Avatars, Reactions: s.Reactions, Teams: publicTeams(s),
		QAOpensAt: s.QAOpensAt, QAClosesAt: s.QAClosesAt, QAPublishFollowup: s.QAPublishFollowup,
		Progress: publicProgress(s),
		Sound:    s.Sound.ForPhones(), LogoStyle: publicLogoStyle(s), BackgroundFx: s.BackgroundFx}
}

func publicProgress(s model.Settings) *model.ProgressSettings {
	if !s.ProgressOn() {
		return nil
	}
	p := *s.Progress
	return &p
}

// publicLogoStyle is the logo's look, only when there is a logo.
func publicLogoStyle(s model.Settings) *model.LogoStyle {
	if s.Logo == "" || s.LogoStyle == nil {
		return nil
	}
	l := *s.LogoStyle
	return &l
}

func publicTeams(s model.Settings) *model.TeamSettings {
	if !s.TeamsOn() {
		return nil
	}
	return s.Teams
}

// QuestionView is a Q&A question as shown in feeds.
type QuestionView struct {
	ID        string `json:"id"`
	Body      string `json:"body"`
	Nickname  string `json:"nickname,omitempty"`
	Status    string `json:"status"`
	Votes     int    `json:"votes"`
	CreatedAt int64  `json:"created_at"`
	// Followup is the follow-up status (moderators; participants only
	// once the follow-up list is published). Replies are the written
	// replies: public ones for participants, all for moderators.
	Followup string      `json:"followup,omitempty"`
	Replies  []ReplyView `json:"replies,omitempty"`
	// Pinned marks the question pinned to the top ("now answering").
	Pinned bool `json:"pinned,omitempty"`
	// Moderator view only (see qa.go).
	Labels   []string     `json:"labels,omitempty"`
	Assignee string       `json:"assignee,omitempty"`
	Merged   []MergedView `json:"merged,omitempty"`
}

// QuizView carries timer information for the current quiz slide.
type QuizView struct {
	StartedAt int64 `json:"started_at"`
	Deadline  int64 `json:"deadline"`
	Revealed  bool  `json:"revealed"`
}

// ParticipantFrame is broadcast to all participants.
type ParticipantFrame struct {
	Type       string         `json:"type"`
	Version    uint64         `json:"version"`
	ServerTime int64          `json:"server_time"`
	Title      string         `json:"title"`
	Code       string         `json:"code"`
	Settings   PublicSettings `json:"settings"`
	Active     bool           `json:"active"`
	SlideIndex int            `json:"slide_index"`
	SlideCount int            `json:"slide_count"`
	Slide      *PublicSlide   `json:"slide,omitempty"`
	// Deck is the revision of the self-paced questions (audience pace);
	// phones fetch their own read-ahead window when it changes (see
	// ahead.go). The questions themselves are never broadcast.
	Deck           string         `json:"deck,omitempty"`
	Locked         bool           `json:"locked"`
	ResultsVisible bool           `json:"results_visible"`
	Results        *Results       `json:"results,omitempty"`
	Quiz           *QuizView      `json:"quiz,omitempty"`
	Questions      []QuestionView `json:"questions,omitempty"`
	// TeamsLocked tells phones not to offer a team choice any more.
	TeamsLocked bool `json:"teams_locked,omitempty"`
	// Timer is the voting countdown of the current slide.
	Timer *TimerView `json:"timer,omitempty"`
	// Rehearsal is "rehearsal" or "demo" in a sandbox run: phones show
	// that answers are not kept.
	Rehearsal Mode `json:"rehearsal,omitempty"`
	// Progress is the presenter-paced position for the progress meter.
	Progress *ProgressView `json:"progress,omitempty"`
	// SoundMuted tells phones that the presenter muted sound on phones.
	SoundMuted bool `json:"sound_muted,omitempty"`
	// EffectsOff tells phones that the presenter turned visual effects off.
	EffectsOff bool `json:"effects_off,omitempty"`
	// EffectPlay is an effect the presenter played on demand, when the
	// current slide lets its effect play on phones (see effects.go).
	EffectPlay *EffectPlay `json:"effect_play,omitempty"`
	// Special is the start, pause or end screen shown now (special.go).
	Special *SpecialView `json:"special,omitempty"`
	// Calm is "start" or "end" while such a screen is shown on the big
	// screen only (Settings.HideStartOnPhones, HideEndOnPhones): phones
	// show their own waiting or thank-you screen, and the frame carries
	// neither the screen nor the slide behind it.
	Calm string `json:"calm,omitempty"`
	// SlideAt and RevealAt are when the current slide opened and its
	// answer was revealed (server Unix ms): phones schedule sound start
	// times on them (see State).
	SlideAt  int64 `json:"slide_at,omitempty"`
	RevealAt int64 `json:"reveal_at,omitempty"`
	// Follow is set when the session continues in another presentation:
	// phones move on to it (see links.go).
	Follow *FollowView `json:"follow,omitempty"`
	// ReactionSet is the emoji phones offer now (the current slide's set
	// in presenter pace, the presentation's in audience pace); empty when
	// reactions are off.
	ReactionSet []string `json:"reaction_set,omitempty"`
}

// PresenterFrame is broadcast to presenter consoles and big screens.
type PresenterFrame struct {
	Type         string         `json:"type"`
	Version      uint64         `json:"version"`
	ServerTime   int64          `json:"server_time"`
	ID           string         `json:"id"`
	Title        string         `json:"title"`
	Code         string         `json:"code"`
	Settings     model.Settings `json:"settings"`
	State        State          `json:"state"`
	SlideCount   int            `json:"slide_count"`
	Slide        *model.Slide   `json:"slide,omitempty"`
	Next         *model.Slide   `json:"next,omitempty"`
	Results      *Results       `json:"results,omitempty"`
	Respondents  map[string]int `json:"respondents"`
	Online       int            `json:"online"`
	Participants int            `json:"participants"`
	Questions    []QuestionView `json:"questions"`
	Quiz         *QuizView      `json:"quiz,omitempty"`
	Reactions    map[string]int `json:"reactions,omitempty"`
	// ReactionSet is the current slide's set of reactions (empty when
	// off) and ReactionTotals the running totals of this run's reactions
	// on the current slide, by emoji.
	ReactionSet    []string       `json:"reaction_set,omitempty"`
	ReactionTotals map[string]int `json:"reaction_totals,omitempty"`
	HiddenWords    []string       `json:"hidden_words,omitempty"`
	// MergeWords and UnmergedWords describe word merging on the current
	// word cloud slide.
	MergeWords    bool     `json:"merge_words,omitempty"`
	UnmergedWords []string `json:"unmerged_words,omitempty"`
	// TeamSizes counts the members of each team (team play).
	TeamSizes map[string]int `json:"team_sizes,omitempty"`
	// Timer is the voting countdown of the current slide.
	Timer *TimerView `json:"timer,omitempty"`
	// HiddenSlides are the indexes of slides skipped by next/previous.
	HiddenSlides []int `json:"hidden_slides,omitempty"`
	// Video is the big screen's playback of the current slide's video.
	Video *VideoView `json:"video,omitempty"`
	// Labels are the presentation's Q&A labels (moderators).
	Labels []LabelView `json:"labels,omitempty"`
	// Overlay is an aggregate the presenter explicitly shows on the big
	// screen over the current slide (a breakdown).
	Overlay *Overlay `json:"overlay,omitempty"`
	// Rehearsal describes a sandbox run (rehearsal or demo).
	Rehearsal *RehearsalView `json:"rehearsal,omitempty"`
	// Join tells the big screen how people join (QR-only presentations,
	// the QR join link); see joincode.go.
	Join *JoinView `json:"join,omitempty"`
	// Phase is the live phase of the current prediction or before/after
	// slide.
	Phase string `json:"phase,omitempty"`
	// Progress is the position for the progress meter (see progress.go).
	Progress *ProgressView `json:"progress,omitempty"`
	// Special is the start, pause or end screen shown now (special.go).
	Special *SpecialView `json:"special,omitempty"`
	// Replies is the big screen's scroll position in the current slide's
	// reply list and the reply zoomed on it (replyview.go).
	Replies *RepliesView `json:"replies,omitempty"`
	// Cohosts are the co-hosts with the console open now and
	// CohostActivity their recent actions, oldest first (cohost.go).
	// Presenter audience only.
	Cohosts        []CohostPresence `json:"cohosts,omitempty"`
	CohostActivity []CohostActivity `json:"cohost_activity,omitempty"`
}

// MaxQuestionsInFeed bounds Q&A items sent to participants.
const MaxQuestionsInFeed = 100

func (s *Session) quizView(cur *model.Slide) *QuizView {
	if cur == nil || cur.Type != model.Quiz || s.state.QuizSlide != cur.ID {
		return nil
	}
	return &QuizView{StartedAt: s.state.QuizStart, Deadline: s.state.QuizStart + int64(cur.TimeLimit)*1000, Revealed: s.state.Revealed}
}

// frame serializes the view for an audience. Caller holds s.mu.
func (s *Session) frame(a Audience) []byte {
	var v any
	switch a {
	case AudiencePresenter:
		v = s.presenterFrame()
	case AudienceScreen:
		v = s.screenFrame()
	default:
		v = s.participantFrame()
	}
	b, err := json.Marshal(v)
	if err != nil {
		s.m.log.Error("encoding frame failed", "err", err)
		return []byte(`{"type":"error"}`)
	}
	return b
}

func (s *Session) participantFrame() *ParticipantFrame {
	set := s.pres.Settings
	f := &ParticipantFrame{
		Type: "state", Version: s.version, ServerTime: s.m.now().UnixMilli(),
		Title: s.pres.Title, Code: s.pres.Code, Settings: publicSettings(set),
		Active: s.state.Active, SlideIndex: s.state.SlideIndex, SlideCount: len(s.pres.Slides),
		Locked: s.state.Locked, ResultsVisible: s.state.ResultsVisible, SoundMuted: s.state.PhonesMuted,
		EffectsOff: s.state.EffectsOff,
	}
	if s.state.Active {
		f.ReactionSet = set.ReactionSetFor(s.reactionSlide())
	}
	if s.rehearsal != nil {
		f.Rehearsal = s.rehearsal.Mode
	}
	if set.TeamsOn() {
		f.TeamsLocked = s.teamsLocked()
	}
	f.Special = s.specialView()
	if sp := f.Special; sp != nil && !set.SpecialOnPhones(model.SlideType(sp.Kind)) {
		f.Special, f.Calm = nil, sp.Kind
	}
	if !s.state.Active {
		f.Follow = s.followView()
		// Questions can be collected before and after the session within
		// the Q&A opening hours, and the follow-up list can be published.
		if s.qaOffline() {
			f.Questions = s.feedQuestions()
		}
		return f
	}
	if set.Pace == "audience" {
		// Frames go to everyone: no questions here, only their revision.
		// Each phone fetches its own window (Session.Ahead, ahead.go).
		f.Deck = s.deckRev()
	} else if cur := s.current(); cur != nil && f.Calm == "" {
		revealed := s.revealedState(cur)
		ps := publicSlide(cur, s.state.Rounds[cur.ID], revealed, s.state.QuizSeed)
		ps.Phase = s.phase(cur)
		s.publicPuzzle(cur, &ps)
		f.Slide = &ps
		f.Quiz = s.quizView(cur)
		f.EffectPlay = s.effectPlayForPhones(cur)
		f.SlideAt = s.state.SlideAt
		if revealed {
			f.RevealAt = s.state.RevealAt
		}
		if cur.TimerOnPhones() {
			f.Timer = s.timerView()
		}
		showResults := s.state.ResultsVisible && (set.ResultsOnPhones || revealed)
		if cur.Type == model.Leaderboard || showResults {
			f.Results = s.results(cur, true)
		}
		f.Progress = s.progressView()
	}
	if set.QAEnabled {
		f.Questions = s.feedQuestions()
	}
	return f
}

// feedQuestions is the bounded participant projection of the questions.
// Caller holds s.mu.
func (s *Session) feedQuestions() []QuestionView {
	qs := s.sortedQuestions(true)
	if len(qs) > MaxQuestionsInFeed {
		qs = qs[:MaxQuestionsInFeed]
	}
	return qs
}

func (s *Session) presenterFrame() *PresenterFrame {
	f := &PresenterFrame{
		Type: "presenter", Version: s.version, ServerTime: s.m.now().UnixMilli(),
		ID: s.pres.ID, Title: s.pres.Title, Code: s.pres.Code, Settings: s.pres.Settings,
		State: s.state, SlideCount: len(s.pres.Slides), Online: s.online + s.remoteOn, Participants: len(s.participants),
		Respondents: map[string]int{}, Questions: s.sortedQuestions(false), Labels: s.labelViews(),
	}
	f.State.Rounds, f.State.HiddenWords, f.State.Teams = nil, nil, nil
	f.State.MergeWords, f.State.Unmerged = nil, nil
	f.State.RemoteKey, f.State.EmbedKey, f.State.QuizSeed = "", "", ""
	f.State.Phases, f.State.Puzzles, f.State.Reactions = nil, nil, nil
	f.State.RepliesSlide, f.State.RepliesTop, f.State.RepliesZoom = "", 0, ""
	f.TeamSizes = s.teamSizes()
	for i := range s.pres.Slides {
		sl := &s.pres.Slides[i]
		if d, ok := s.slides[sl.ID]; ok && d.round == s.state.Rounds[sl.ID] {
			f.Respondents[sl.ID] = d.respondents()
		}
	}
	if cur := s.current(); cur != nil {
		c := *s.puzzleSlide(cur)
		f.Slide = &c
		f.Results = s.results(cur, false)
		f.Quiz = s.quizView(cur)
		f.Timer = s.timerView()
		f.Video = s.videoView()
		f.HiddenWords = s.state.HiddenWords[cur.ID]
		f.Phase = s.phase(cur)
		f.ReactionSet = s.pres.Settings.ReactionSetFor(cur)
		f.ReactionTotals = s.reactionTotals(cur.ID)
		if cur.Type == model.WordCloud {
			f.MergeWords = s.mergeEnabled(cur)
			f.UnmergedWords = s.state.Unmerged[cur.ID]
		}
		if j := s.visibleStep(s.state.SlideIndex, 1); j >= 0 {
			n := s.pres.Slides[j]
			f.Next = &n
		}
	}
	f.HiddenSlides = s.hiddenIndexes()
	f.Progress = s.progressView()
	f.Overlay = s.overlayView()
	f.Special = s.specialView()
	f.Replies = s.repliesView()
	f.Cohosts = s.cohostViews()
	if len(s.activity) > 0 {
		f.CohostActivity = append([]CohostActivity(nil), s.activity...)
	}
	if s.rehearsal != nil {
		v := *s.rehearsal
		f.Rehearsal = &v
	}
	f.Join = s.joinView()
	if len(s.reactions) > 0 {
		f.Reactions = make(map[string]int, len(s.reactions))
		for k, v := range s.reactions {
			f.Reactions[k] = v
		}
	}
	return f
}
