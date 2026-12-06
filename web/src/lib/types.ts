// Types mirroring the Go JSON API (internal/model, internal/live, internal/store).

export type SlideType =
  | 'multiple_choice'
  | 'image_choice'
  | 'word_cloud'
  | 'open_text'
  | 'scale'
  | 'ranking'
  | 'points'
  | 'number'
  | 'slider'
  | 'matrix'
  | 'pin'
  | 'form'
  | 'yes_no'
  | 'nps'
  | 'fill_blanks'
  | 'categorize'
  | 'quadrant_notes'
  | 'prediction'
  | 'before_after'
  | 'best_worst'
  | 'pairwise'
  | 'crossword'
  | 'bingo'
  | 'word_search'
  | 'jigsaw'
  | 'sudoku'
  | 'nonogram'
  | 'quiz'
  | 'leaderboard'
  | 'qa'
  | 'content'
  | 'start'
  | 'pause'
  | 'end';

export interface Option {
  id: string;
  label: string;
  image?: string;
  /** Describes the image for screen readers (required on image choice). */
  alt?: string;
  /** Matching quiz: the right-hand text; categorisation quiz: the correct category id. */
  match?: string;
  /** Matching quiz: an image for the right-hand side (with its description). */
  match_image?: string;
  match_alt?: string;
}

/** Format of a prediction or before/after slide. */
export type ExerciseFormat = 'choice' | 'number' | 'scale' | 'confidence';
/** Live phase of a prediction ("predict" → "reflect") or before/after ("before" → "after") slide. */
export type Phase = 'predict' | 'reflect' | 'before' | 'after';

/** Quiz variants (internal/model/quizkinds.go); "" is the classic choice quiz. */
export type QuizKind = '' | 'true_false' | 'type_answer' | 'order' | 'number' | 'match' | 'categorize' | 'graded' | 'pin';

/** Orientation of words in a word cloud; "" means mixed. */
export type CloudLayout = '' | 'horizontal' | 'mixed' | 'vertical';

/** The presenter's verdict on a graded free-text answer. */
export interface Grade {
  status: 'correct' | 'incorrect' | 'partial';
  points: number;
  comment?: string;
  auto?: boolean;
}

/** A video on a slide (internal/model/media.go). */
export type VideoKind = 'file' | 'youtube' | 'vimeo' | 'peertube';
export interface Video {
  kind: VideoKind;
  /** "/media/<id>" for files, the provider's video id for embeds. */
  src: string;
  host?: string;
  captions?: string;
  captions_lang?: string;
  title?: string;
  on_phones?: boolean;
}

/** Big screen playback of the current slide's video (presenter frames). */
export interface VideoView {
  playing: boolean;
  /** Seconds, as of the frame's server_time. */
  position: number;
  seq: number;
}

export type FieldKind = 'short_text' | 'long_text' | 'number' | 'email' | 'single_choice' | 'multi_choice' | 'checkbox' | 'date' | 'rating';

export interface FormField {
  id: string;
  label: string;
  kind: FieldKind;
  required?: boolean;
  help?: string;
  options?: Option[];
  max_length?: number;
  min?: number;
  max?: number;
}

/** A position: 0..1 on a pin image, 0..10 on a matrix. */
export interface Point {
  x: number;
  y: number;
}

/**
 * A correct area of a pin quiz: a rectangle or a circle (an ellipse that
 * fills the w × h box) centred on x, y. All values are shares (0..1) of the
 * image's width (x, w) and height (y, h).
 */
export interface Area {
  shape: 'circle' | 'rect';
  x: number;
  y: number;
  w: number;
  h: number;
}

/** A form answer value: text, number, yes/no or option ids. */
export type FieldValue = string | number | boolean | string[];

export interface Slide {
  id: string;
  type: SlideType;
  title: string;
  /** Buttons that take the live session to another presentation (lib/links.ts). Presenter only. */
  links?: import('./links').SlideLink[];
  body?: string;
  image?: string;
  /** The slide's own background (a library picture, upload or URL, or "none"); empty uses the presentation's (lib/background.ts). */
  background?: string;
  /** The transform of the slide's own background and of its picture (lib/imagefx.ts). */
  background_fx?: import('./imagefx').ImageFx;
  image_fx?: import('./imagefx').ImageFx;
  notes?: string;
  options?: Option[];
  multi_select?: boolean;
  max_choices?: number;
  correct?: string[];
  time_limit?: number;
  points?: number;
  scale_min?: number;
  scale_max?: number;
  min_label?: string;
  max_label?: string;
  max_entries?: number;
  max_length?: number;
  chart?: string;
  layout?: string;
  round?: number;
  fields?: FormField[];
  budget?: number;
  min_value?: number;
  max_value?: number;
  step?: number;
  correct_value?: number;
  unit?: string;
  x_label?: string;
  y_label?: string;
  quadrants?: string[];
  max_pins?: number;
  /** Text alternative of the slide picture (empty: decorative; required on a pin quiz). */
  image_alt?: string;
  /** Pin quiz: the correct areas (sent to phones only after the reveal). */
  areas?: Area[];
  data_chart?: DataChart;
  merge_words?: boolean;
  branching?: Branching;
  /** Skipped by next/previous and not offered in audience pace. */
  hidden?: boolean;
  /** Countdown in seconds (any slide except a quiz question, see lib/timer.ts). */
  timer?: number;
  /** When the countdown starts: absent = the presenter starts it. */
  timer_start?: 'auto';
  /** What happens at zero: absent = lock answers on questions, show the clock on content slides. */
  timer_end?: 'show';
  /** Where the countdown is shown: absent = big screen and phones. */
  timer_show?: 'screen' | 'phones';
  /** Reactions on this slide: inherit the presentation's set (absent), its own set, or none. */
  reaction_mode?: 'custom' | 'off';
  /** The slide's own reactions (emoji ids of the library) when reaction_mode is custom. */
  reaction_set?: string[];
  /** The presentation logo is not shown on this slide (lib/logo.ts). */
  hide_logo?: boolean;
  /** Slider: distance from the target that counts as close (default 5 % of the range). */
  tolerance?: number;
  video?: Video;
  /** Soundtrack and opening sound (lib/sound.ts). */
  sound?: import('./sound').SlideSound;
  /** Optional visual effect (confetti, rain, …); see lib/effects.ts. */
  effect?: import('./effects').SlideEffect;
  quiz_kind?: QuizKind;
  /** Type-answer and graded quizzes: accepted answers (sent to phones after the reveal). */
  accepted?: string[];
  /** Accept small typos in typed answers. */
  fuzzy?: boolean;
  partial_credit?: boolean;
  /** Quizzes: shown after the reveal. */
  explanation?: string;
  /** Choice slides: each participant sees the options in their own order. */
  shuffle?: boolean;
  dont_know?: boolean;
  /** Fill in the blanks: text with ___ for each blank. */
  cloze?: string;
  categories?: Option[];
  /** Matching quizzes on phones: the right-hand items with opaque ids. */
  right?: Option[];
  cloud_layout?: CloudLayout;
  /** Content catalogue provenance. */
  source?: SlideSource;
  /** Two-axis positioning preset or quadrant brainstorm preset. */
  preset?: string;
  x_min_label?: string;
  x_max_label?: string;
  y_min_label?: string;
  y_max_label?: string;
  /** Positioning: 0 = continuous, 2–11 = discrete steps per axis. */
  steps?: number;
  format?: ExerciseFormat;
  /** Best–worst: items shown per round. */
  set_size?: number;
  /** Best–worst and pairwise: rounds per participant. */
  rounds?: number;
  /** Quiz and choice slides: ask how confident the participant is (1–4). */
  confidence?: boolean;
  /** Live phase (participant frames). */
  phase?: Phase;
  /** Puzzles: share of players (%) who must solve a part before the big screen shows it (0: the first). */
  solve_share?: number;
  /** Crossword: the grid the server lays out (letters only for presenters and once revealed). */
  crossword?: CrosswordGrid;
  /** Bingo: squares per side (3–5), free centre, variant and what wins. */
  card_size?: number;
  free_center?: boolean;
  bingo_mode?: BingoMode;
  bingo_win?: BingoWin;
  /** Bingo: take the terms from the answers to an earlier word cloud or open text slide. */
  pool_from?: string;
  /** Live (participant frames): the called bingo terms and whether the solution is revealed. */
  called?: string[];
  revealed?: boolean;
  /** Word search: grid side (6–16), words may run backwards, and the server's grid (word places only for presenters or after the reveal). */
  grid_size?: number;
  backwards?: boolean;
  word_grid?: WordGrid;
  /** Jigsaw: pieces per side (3–6) and whether pieces start turned. */
  jigsaw_size?: number;
  rotation?: boolean;
  /** Live (participant frames): the most points a puzzle gives (faster finishers get more). */
  puzzle_points?: number;
  /** Sudoku: 4, 6 or 9 per side; a generated puzzle's difficulty and seed, or the presenter's own puzzle; the server's grid (no solution on phones before the reveal). */
  sudoku_size?: number;
  difficulty?: 'easy' | 'medium' | 'hard' | '';
  sudoku_seed?: number;
  sudoku_givens?: string;
  sudoku?: SudokuGrid;
  /** Nonogram: the picture's size and cells ("1" filled, row by row), a built-in picture's name, colours from a converted image, the source image, whether players may ask for error checks; the server's clues (cells only for presenters or after the reveal). */
  nono_rows?: number;
  nono_cols?: number;
  nono_cells?: string;
  nono_picture?: string;
  nono_colors?: string[];
  nono_image?: string;
  nono_check?: boolean;
  nonogram?: NonogramClues;
  /** Start slide: the agenda. */
  agenda?: string[];
  /** Pause slide: the break in minutes and the sound when it is over. */
  break_minutes?: number;
  break_sound?: string;
  /** End slide: feedback link, contact details and a session summary. */
  feedback_url?: string;
  contact?: string;
  show_summary?: boolean;
}

/** Clues the server computed from a nonogram picture (internal/model/nonogram.go). */
export interface NonogramClues {
  rows: number;
  cols: number;
  row_clues: number[][];
  col_clues: number[][];
  /** The picture ("1"/"0"), or on the shared board the cells shown so far. */
  cells?: string;
  colors?: string[];
  line_solvable?: boolean;
  /** 1 = one solution, 2 = more than one, 0 = not known (search budget). */
  solutions?: number;
  /** Cells line logic cannot decide (editor warning). */
  stuck?: number[];
}

/** A sudoku the server generated or checked (internal/model/sudoku.go): one digit per cell, "0" for empty. */
export interface SudokuGrid {
  size: number;
  box_rows: number;
  box_cols: number;
  puzzle: string;
  solution?: string;
  givens: number;
  technique?: string;
}

export type BingoMode = 'classic' | 'buzzword';
export type BingoWin = 'line' | 'full';

/** One answer in a crossword grid (internal/model/puzzles.go). */
export interface CrossEntry {
  id: string;
  number: number;
  down?: boolean;
  row: number;
  col: number;
  length: number;
  /** Grid letters: presenters, solved words on the big screen, everyone after the reveal. */
  answer?: string;
}
export interface WordPlace {
  id: string;
  row: number;
  col: number;
  row2: number;
  col2: number;
}
export interface WordGrid {
  size: number;
  rows: string[];
  words?: WordPlace[];
}
/** A word marked in a word search: both end cells, or a word id and one end cell (typed). */
export interface GridFind {
  r: number;
  c: number;
  r2?: number;
  c2?: number;
  word?: string;
}
export interface CrosswordGrid {
  width: number;
  height: number;
  entries: CrossEntry[];
}

/** One part of a puzzle's shared board (internal/live/puzzles.go). */
export interface PuzzlePart {
  id: string;
  label: string;
  count: number;
  shown?: boolean;
  called?: boolean;
  value?: string;
}
export interface Finisher {
  name: string;
  /** The player's library avatar id ("Ask for an avatar"). */
  avatar?: string;
  at: number;
  ms: number;
}
export interface PuzzleResult {
  players: number;
  need: number;
  revealed?: boolean;
  completed: number;
  parts: PuzzlePart[];
  finishers?: Finisher[];
  crossword?: CrosswordGrid;
  card_size?: number;
  free_center?: boolean;
  mode?: BingoMode;
  win?: BingoWin;
  called?: string[];
  word_grid?: WordGrid;
  /** Jigsaw: pieces per side (parts are the slots, row by row). */
  size?: number;
  /** Sudoku: the puzzle with the shown cells filled in (parts are the empty cells). */
  sudoku?: SudokuGrid;
  /** Nonogram: the clues with the cells shown so far (parts are the filled cells). */
  nonogram?: NonogramClues;
}

/** Target that ends a self-paced survey (internal/model/branching.go). */
export const END_SURVEY = '@end';

/** One "if … go to …" rule of a slide's skip logic. */
export interface BranchRule {
  field?: string;
  option?: string;
  min?: number;
  max?: number;
  value?: string;
  goto: string;
}

export interface Branching {
  rules?: BranchRule[];
  /** Where to go when no rule matches; empty = the next slide. */
  otherwise?: string;
}

export interface Team {
  id: string;
  name: string;
  color: string;
}

export interface TeamSettings {
  enabled: boolean;
  assign: 'choose' | 'auto';
  scoring: 'average' | 'sum';
  teams?: Team[];
}

/** A presenter-authored chart on a content slide (see internal/model/datachart.go). */
export interface DataChart {
  type: string;
  title?: string;
  unit?: string;
  labels: string[];
  series: ChartSeries[];
  y_min?: number;
  y_max?: number;
  hide_values?: boolean;
  hide_legend?: boolean;
}

export interface ChartSeries {
  name: string;
  values: number[];
}

export interface Settings {
  theme: string;
  font: string;
  background?: string;
  /** The transform of the background (lib/imagefx.ts). */
  background_fx?: import('./imagefx').ImageFx;
  frame: string;
  layout: string;
  logo?: string;
  primary_color?: string;
  accent_color?: string;
  pace: string;
  results_on_phones: boolean;
  hide_results?: boolean;
  qa_enabled: boolean;
  qa_moderation?: boolean;
  /** Q&A opening hours (RFC 3339, UTC), independent of the live session. */
  qa_opens_at?: string;
  qa_closes_at?: string;
  /** Show the follow-up list (status and answers) to participants after the event. */
  qa_publish_followup?: boolean;
  text_moderation?: boolean;
  profanity?: string;
  show_join_bar?: boolean;
  language: string;
  nicknames: boolean;
  /** Quiz participants pick an avatar of the picture library. */
  avatars?: boolean;
  reactions: boolean;
  /** The presentation's reactions (emoji ids of the library); absent: the standard set. */
  reaction_set?: string[];
  teams?: TeamSettings;
  projector_mode?: boolean;
  projector_scale?: number;
  /** Keep this presentation's answers away from AI features. */
  ai_opt_out?: boolean;
  /** Smallest group a breakdown shows on its own; can only raise the organisation's minimum (0: use it). */
  breakdown_min_group?: number;
  /** Participants join only through the QR code / join link, not by typing the code. */
  join_qr_only?: boolean;
  /** A new QR join link for every new session. */
  join_qr_rotate?: boolean;
  /** Exam mode: "sso" requires participant sign-in ("open"/absent: no login). */
  participant_access?: 'open' | 'sso' | 'lti' | '';
  access_domains?: string[];
  access_groups?: string[];
  /** Answer receipts wait until the answer is stored (binding votes; implied by exam mode). */
  durable_answers?: boolean;
  /** Random questions from the content catalogue for every session. */
  draw?: DrawSettings;
  /** Self-paced: each participant gets the questions in their own order. */
  shuffle_questions?: boolean;
  /** Progress meter on participant screens. */
  progress?: import('./progress').ProgressSettings;
  /** Background track and live event sounds (lib/sound.ts). */
  sound?: import('./sound').SoundSettings;
  /** Live sessions start with the slides' visual effects off. */
  effects_off?: boolean;
  /** The presentation that follows this one (lib/links.ts). */
  next?: import('./links').ChainNext;
  /** Placement, size, opacity and plate of the logo (lib/logo.ts). */
  logo_style?: import('./logo').LogoStyle;
  /** Phones show the plain waiting screen instead of the start screen. */
  hide_start_on_phones?: boolean;
  /** Phones show a plain thank-you instead of the end screen. */
  hide_end_on_phones?: boolean;
}

export interface Presentation {
  id: string;
  owner_id: string;
  title: string;
  code: string;
  settings: Settings;
  slides: Slide[];
  created_at: number;
  updated_at: number;
  archived: boolean;
  /** Increases with every saved change (collaborative editing). */
  revision?: number;
  collab?: import('./collab').CollabMeta;
}

export interface PresentationSummary {
  id: string;
  title: string;
  code: string;
  owner_id: string;
  slides: number;
  theme: string;
  updated_at: number;
  created_at: number;
  archived: boolean;
  live: boolean;
  online: number;
  /** Set for presentations shared with you (scope=shared). */
  access?: 'viewer' | 'editor' | 'co-owner';
  owner_email?: string;
  owner_name?: string;
  /** The caller's folder for this presentation (absent = unfiled). */
  folder_id?: string;
  tags?: string[];
  /** The next scheduled start (or the open occurrence). */
  next?: import('./schedule').NextStart;
  /** Live runs (sessions) of the presentation; rehearsals are not counted. */
  runs?: number;
  /** People and groups it is shared with (lists of your own presentations). */
  shared_users?: number;
  shared_groups?: number;
}

/** A personal dashboard folder. */
export interface Folder {
  id: string;
  owner_id: string;
  name: string;
  /** A folderColors name, or '' for none. */
  color?: string;
  created_at: number;
  count: number;
}

/** Countdown of the current slide (see internal/live/timer.go). */
export interface TimerView {
  duration: number;
  running: boolean;
  deadline?: number;
  /** Milliseconds left as of the frame's server_time. */
  remaining: number;
  expired?: boolean;
  /** Started by itself when the slide opened. */
  auto?: boolean;
  /** Answers lock at zero (otherwise the clock is only shown). */
  lock?: boolean;
  /** Shown in one place only. */
  show?: 'screen' | 'phones';
}

/** A participant's own countdown on a self-paced slide (server Unix ms). */
export interface CountdownView {
  slide_id: string;
  duration: number;
  started_at: number;
  deadline: number;
  server_time: number;
  lock?: boolean;
}

export interface OptionResult {
  id: string;
  label: string;
  image?: string;
  alt?: string;
  count: number;
  percent: number;
  correct?: boolean;
}
export interface WordVariant {
  text: string;
  count: number;
}
export interface WordCount {
  text: string;
  count: number;
  /** Spellings merged into this word (presenter views, merging on). */
  variants?: WordVariant[];
}
export interface TextTheme {
  label: string;
  keywords?: string[];
  count: number;
  ids: string[];
}
export interface EntryView {
  id: string;
  body: string;
  status?: string;
  created_at: number;
  /** Quadrant brainstorm: the area id. */
  area?: string;
  /** How many identical replies this one stands for (grouped by the server; missing = 1). */
  count?: number;
}
export interface StatementResult {
  id: string;
  label: string;
  count: number;
  average: number;
  histogram: number[];
}
export interface RankResult {
  id: string;
  label: string;
  score: number;
  avg_position: number;
  count: number;
}
export interface PointsResult {
  id: string;
  label: string;
  average: number;
  total: number;
  count: number;
}
export interface Bin {
  from: number;
  to: number;
  count: number;
}
export interface NumberResult {
  count: number;
  mean: number;
  median: number;
  min: number;
  max: number;
  bins: Bin[];
  correct?: number;
  /** Sliders with the target shown. */
  tolerance?: number;
  mae?: number;
  within?: number;
}
export interface MatrixResult {
  id: string;
  label: string;
  image?: string;
  alt?: string;
  x: number;
  y: number;
  count: number;
  /** Middle half (interquartile range) on each axis. */
  x_q1?: number;
  x_q3?: number;
  y_q1?: number;
  y_q3?: number;
}
export interface PlaneDot {
  item: string;
  x: number;
  y: number;
}
export interface PlaneResult {
  dots: PlaneDot[];
  more?: number;
  /** Placements per quadrant: top left, top right, bottom left, bottom right. */
  quadrants: number[];
}
export interface AreaCount {
  id: string;
  label: string;
  count: number;
}
export interface PredictionResult {
  format: 'choice' | 'number';
  phase: Phase;
  count: number;
  options?: OptionResult[];
  number?: NumberResult;
  right?: number;
  reflections: number;
}
export interface PhaseDist {
  count: number;
  counts: number[];
  mean?: number;
  correct?: number;
}
export interface ShiftResult {
  format: ExerciseFormat;
  phase: Phase;
  before: PhaseDist;
  after: PhaseDist;
  paired: number;
  min_group: number;
  suppressed?: boolean;
  changed?: number;
  up?: number;
  same?: number;
  down?: number;
  mean_shift?: number;
  /** before → after counts; -1 = hidden (small group). */
  transitions?: number[][];
}
export interface BWResult {
  id: string;
  label: string;
  image?: string;
  alt?: string;
  shown: number;
  best: number;
  worst: number;
  /** (best − worst) / shown, −1..1. */
  score: number;
}
export interface PairResult {
  id: string;
  label: string;
  image?: string;
  alt?: string;
  wins: number;
  comparisons: number;
  win_rate: number;
  /** Bradley–Terry strength as % of all items' strength. */
  strength: number;
}
export interface OptionConfidence {
  id: string;
  count: number;
  mean: number;
}
export interface ConfidenceGrid {
  confident_right: number;
  confident_wrong: number;
  unsure_right: number;
  unsure_wrong: number;
}
export interface ConfidenceResult {
  rated: number;
  /** Answers per level 1–4. */
  levels: number[];
  options?: OptionConfidence[];
  grid?: ConfidenceGrid;
}
export interface FieldResult {
  id: string;
  label: string;
  kind: FieldKind;
  count: number;
  options?: OptionResult[];
  stats?: { min: number; max: number; average: number };
  texts?: string[];
  hidden?: boolean;
}
export interface LeaderEntry {
  rank: number;
  nickname: string;
  score: number;
  /** The participant's library avatar id ("Ask for an avatar"). */
  avatar?: string;
}
export interface TeamEntry {
  rank: number;
  id: string;
  name: string;
  color: string;
  score: number;
  total: number;
  members: number;
}
export interface NPSResult {
  count: number;
  score: number;
  promoters: number;
  passives: number;
  detractors: number;
  average: number;
  histogram: number[];
}
export interface BlankResult {
  index: number;
  count: number;
  words?: WordCount[];
}
export interface SortResult {
  id: string;
  label: string;
  count: number;
  counts: number[];
  match?: string;
  right?: number;
}
export interface AnswerGroup {
  text: string;
  count: number;
  correct?: boolean;
}
export interface ItemResult {
  id: string;
  label: string;
  match?: string;
  right: number;
  avg_position?: number;
}
export interface GradeItem {
  key: string;
  text: string;
  grade?: Grade;
  at: number;
}
/** One pin of a pin quiz with its verdict. */
export interface PinMark {
  x: number;
  y: number;
  hit: 'correct' | 'partial' | 'wrong';
}
export interface QuizResult {
  kind: QuizKind;
  correct?: number;
  partial?: number;
  answers?: AnswerGroup[];
  items?: ItemResult[];
  pending?: number;
  grading?: GradeItem[];
  /** Pin quiz: the pins and the pins per correct area (presenters, and everyone after the reveal). */
  pins?: PinMark[];
  area_hits?: number[];
}
export interface Results {
  slide_id: string;
  type: SlideType;
  round: number;
  respondents: number;
  options?: OptionResult[];
  words?: WordCount[];
  entries?: EntryView[];
  statements?: StatementResult[];
  ranking?: RankResult[];
  leaderboard?: LeaderEntry[];
  points?: PointsResult[];
  number?: NumberResult;
  matrix?: MatrixResult[];
  pins?: Point[];
  heat?: number[];
  fields?: FieldResult[];
  moderated?: boolean;
  merged?: boolean;
  themes?: TextTheme[];
  teams?: TeamEntry[];
  nps?: NPSResult;
  blanks?: BlankResult[];
  sorted?: SortResult[];
  quiz?: QuizResult;
  plane?: PlaneResult;
  areas?: AreaCount[];
  prediction?: PredictionResult;
  shift?: ShiftResult;
  best_worst?: BWResult[];
  pairwise?: PairResult[];
  confidence?: ConfidenceResult;
  puzzle?: PuzzleResult;
  /** How the answers are spread out (presenter views only, see lib/spread.ts). */
  spread?: import('./spread').Spread;
}

export type FollowStatus = 'open' | 'in_progress' | 'answered' | 'wont_answer';

/** A written reply: public answers reach participants, private notes never do. */
export interface ReplyView {
  id: string;
  body: string;
  /** Moderator view only. */
  visibility?: 'public' | 'private';
  author_id?: string;
  author_name?: string;
  created_at: number;
  updated_at?: number;
}

/** A question merged into a primary one (moderator view). */
export interface MergedView {
  id: string;
  body: string;
  nickname?: string;
  status: string;
  votes: number;
  created_at: number;
  merged_at: number;
  replies?: ReplyView[];
}

export interface LabelView {
  id: string;
  name: string;
  color: string;
  bg: string;
  fg: string;
}

export interface QuestionView {
  id: string;
  body: string;
  nickname?: string;
  status: string;
  votes: number;
  created_at: number;
  followup?: FollowStatus;
  replies?: ReplyView[];
  /** Pinned to the top ("now answering"). */
  pinned?: boolean;
  /** Moderator view only. */
  labels?: string[];
  assignee?: string;
  merged?: MergedView[];
}

export interface QuizView {
  started_at: number;
  deadline: number;
  revealed: boolean;
}

export interface ParticipantFrame {
  type: 'state';
  version: number;
  server_time: number;
  title: string;
  code: string;
  settings: Settings;
  active: boolean;
  slide_index: number;
  slide_count: number;
  slide?: Slide;
  /** Self-paced: revision of the questions; each phone fetches its own window (see lib/readahead.ts). */
  deck?: string;
  locked: boolean;
  results_visible: boolean;
  results?: Results;
  quiz?: QuizView;
  questions?: QuestionView[];
  teams_locked?: boolean;
  timer?: TimerView;
  /** Set in a rehearsal or demo run: answers are not kept. */
  rehearsal?: RehearsalMode;
  /** Presenter-paced position for the progress meter (when it is on). */
  progress?: import('./progress').ProgressView;
  /** The presenter muted sound on phones. */
  sound_muted?: boolean;
  /** The presenter turned visual effects off. */
  effects_off?: boolean;
  /** An effect the presenter played on demand (only when the slide's effect plays on phones). */
  effect_play?: import('./effects').FxPlayNow;
  /** A start, pause or end screen shown now. */
  special?: SpecialView;
  /** The start or end screen is on, but kept off phones: show the plain waiting or thank-you screen. */
  calm?: 'start' | 'end';
  /** When the current slide opened and its answer was revealed (server ms): sound start times are scheduled on them. */
  slide_at?: number;
  reveal_at?: number;
  /** The session continues in another presentation: the phone moves on (lib/links.ts). */
  follow?: import('./links').FollowView;
  /** The reactions phones offer now (emoji ids); absent when reactions are off. */
  reaction_set?: string[];
}

export type SpecialKind = 'start' | 'pause' | 'end';

/** A start, pause or end screen (a slide of that type, or shown by the presenter over the deck). */
export interface SpecialView {
  kind: SpecialKind;
  /** Shown over the deck by the presenter, not a slide. */
  overlay: boolean;
  slide_id?: string;
  title?: string;
  body?: string;
  image?: string;
  image_alt?: string;
  image_fx?: import('./imagefx').ImageFx;
  agenda?: string[];
  /** Pause: server time (ms) the break ends. */
  until?: number;
  minutes?: number;
  break_sound?: string;
  feedback_url?: string;
  contact?: string;
  summary?: { participants: number; top?: LeaderEntry[] };
}

/** A start, pause or end screen over the deck (live state). */
export interface Interstitial {
  kind: SpecialKind;
  slide?: string;
  since: number;
  until?: number;
}

export interface LiveState {
  active: boolean;
  slide_index: number;
  results_visible: boolean;
  locked: boolean;
  revealed: boolean;
  quiz_slide?: string;
  quiz_start?: number;
  started_at?: number;
  /** When the current slide opened and its answer was revealed (server ms). */
  slide_at?: number;
  reveal_at?: number;
  /** The join QR code is shown full screen on the big screen. */
  join_qr?: boolean;
  /** The spread of the answers is also shown on the big screen. */
  spread_screen?: boolean;
  /** The presenter muted the big screen / told phones to mute. */
  sound_muted?: boolean;
  phones_muted?: boolean;
  /** The slides' visual effects are turned off. */
  effects_off?: boolean;
  /** The effect the presenter last played on demand. */
  effect_play?: import('./effects').FxPlayNow;
  /** A start, pause or end screen the presenter shows over the deck. */
  interstitial?: Interstitial;
  /** The break of the current pause slide. */
  break_slide?: string;
  break_until?: number;
  /** Where this presentation's audience went after a link (lib/links.ts). */
  forward?: import('./links').LinkTarget;
  /** The way back to the presentations the presenter came from. */
  link_stack?: import('./links').LinkFrame[];
}

/** How people join, as the big screen shows it. */
export interface JoinView {
  /** Only the QR code / link admits participants: the code is not shown. */
  qr_only?: boolean;
  /** What the QR code encodes (the QR join link, or the code's join URL). */
  url?: string;
}

/** GET /api/v1/presentations/{id}/join. */
export interface JoinInfo {
  code: string;
  code_url: string;
  qr_only: boolean;
  qr_rotate: boolean;
  qr_url?: string;
  custom_codes: boolean;
  code_length: number;
}

export interface PresenterFrame {
  type: 'presenter';
  version: number;
  server_time: number;
  id: string;
  title: string;
  code: string;
  settings: Settings;
  state: LiveState;
  slide_count: number;
  slide?: Slide;
  next?: Slide;
  results?: Results;
  respondents: Record<string, number>;
  online: number;
  participants: number;
  questions: QuestionView[];
  quiz?: QuizView;
  reactions?: Record<string, number>;
  /** The current slide's reactions (emoji ids) and this run's running totals on it. */
  reaction_set?: string[];
  reaction_totals?: Record<string, number>;
  hidden_words?: string[];
  merge_words?: boolean;
  unmerged_words?: string[];
  team_sizes?: Record<string, number>;
  timer?: TimerView;
  /** Indexes of hidden slides (skipped by next/previous). */
  hidden_slides?: number[];
  /** Q&A labels of the presentation (moderators). */
  labels?: LabelView[];
  video?: VideoView;
  /** A snapshot the presenter chose to show over the current slide on the big screen. */
  overlay?: { kind: 'breakdown'; slide: number; data: unknown };
  /** Live phase of the current prediction or before/after slide. */
  phase?: Phase;
  /** How people join (QR-only presentations, the QR join link). */
  join?: JoinView;
  /** Set in a rehearsal or demo run (simulated audience, nothing kept). */
  rehearsal?: RehearsalView;
  /** Position for the progress meter (when it is on). */
  progress?: import('./progress').ProgressView;
  /** A start, pause or end screen shown now. */
  special?: SpecialView;
  /** The big screen's scroll position in the reply list and the zoomed reply (lib/replynav.ts). */
  replies?: import('./replynav').RepliesView;
  /** Co-hosts with the co-host console open now (longest present first). */
  cohosts?: CohostPresence[];
  /** What co-hosts did recently, newest last. */
  cohost_activity?: CohostActivity[];
}

export interface CohostPresence {
  id: string;
  name: string;
  since: number;
}

export interface CohostActivity {
  user_id: string;
  name: string;
  kind: string;
  count: number;
  at: number;
}

/** GET /api/v1/presentations/{id}/cohost: the co-host console. */
export interface CohostConsole {
  presentation_id: string;
  access: string;
  can: CohostCan;
  can_present: boolean;
  can_edit: boolean;
  slides: { id: string; type: SlideType; title: string; hidden?: boolean }[];
  live: PresenterFrame;
}

export type RehearsalMode = 'rehearsal' | 'demo';

export interface RehearsalView {
  mode: RehearsalMode;
  id: string;
  synthetic: number;
  joined: number;
  paused: boolean;
  speed: number;
  skill: number;
  allow_join: boolean;
  expires_at: number;
  presentation_id?: string;
}

export type Frame = ParticipantFrame | PresenterFrame | { type: 'ping' } | { type: 'error' };

export interface Answer {
  choices?: string[];
  words?: string[];
  text?: string;
  scores?: Record<string, number>;
  order?: string[];
  points?: Record<string, number>;
  number?: number;
  positions?: Record<string, Point>;
  pins?: Point[];
  fields?: Record<string, FieldValue>;
  /** Fill in the blanks: one answer per blank. */
  blanks?: string[];
  /** Categorise: item id → category id; matching: left id → right id. */
  buckets?: Record<string, string>;
  /** Set by the server on graded answers. */
  grade?: Grade;
  /** Quadrant brainstorm: the area id of a note (with text). */
  area?: string;
  /** Quiz and choice slides with confidence: 1 (guessing) – 4 (certain). */
  confidence?: number;
  /** Best–worst: one pick per round of the participant's schedule. */
  picks?: BestWorstPick[];
  /** Pairwise: one pick per round of the participant's schedule. */
  pairs?: PairPick[];
  /** Before/after: kept by the server from the "number" or "choices" sent in each phase. */
  before?: BeforeAfterValue;
  after?: BeforeAfterValue;
  /** Crossword: typed answers by clue id (merged by the server). */
  clues?: Record<string, string>;
  /** Bingo: marked term ids and the claim (stored answers: an accepted bingo). */
  marks?: string[];
  bingo?: boolean;
  /** Set by the server: solved clues, when the puzzle was completed (or the bingo accepted). */
  solved?: string[];
  done_at?: number;
  start_at?: number;
  finds?: GridFind[];
  /** Jigsaw: the piece in each slot (row by row) and its quarter turns clockwise. */
  pieces?: number[];
  turns?: number[];
  /** Sudoku: a digit per cell, row by row (0 for empty). Nonogram: 0 unknown, 1 filled, 2 marked empty. */
  cells?: number[];
  /** Nonogram: ask for an error check; the server answers with the rows and columns holding a mistake and the checks used. */
  check?: boolean;
  wrong_rows?: number[];
  wrong_cols?: number[];
  checks?: number;
}

export interface BestWorstPick {
  best: string;
  worst: string;
}
export interface PairPick {
  a: string;
  b: string;
  winner: string;
}
export interface BeforeAfterValue {
  number?: number;
  choice?: string;
}

export interface MyAnswers {
  nickname: string;
  /** The participant's avatar (picked or default) when the presentation asks for avatars. */
  avatar?: string;
  avatar_picked?: boolean;
  answers: Record<string, Answer>;
  entries: Record<string, number>;
  votes: string[];
  score: number;
  /** Self-paced surveys: the participant's path, decided by the server. */
  path?: string[];
  team?: string;
  /** Receipt mode of the session; unsaved lists slides whose answer is not stored yet. */
  durability?: Durability;
  unsaved?: string[];
  /** How the participant did on each quiz question, once revealed. */
  quiz?: Record<string, QuizOutcome>;
  /** Self-paced surveys: the participant's own countdowns by slide id. */
  countdowns?: Record<string, CountdownView>;
}

export interface QuizOutcome {
  score: number;
  correct?: boolean;
  partial?: boolean;
}

export interface JoinResponse {
  token: string;
  participant: string;
  code: string;
  title: string;
  settings: Settings;
  mine: MyAnswers;
  rehearsal?: RehearsalMode;
  /** The current or next scheduled start (absent: none). */
  schedule?: import('./schedule').ParticipantSchedule;
}

export interface Receipt {
  slide_id: string;
  round: number;
  remaining: number;
  pending?: boolean;
  next?: string;
  /** "durable": saved tells whether the answer is stored; "fast": accepted only. */
  durability?: Durability;
  saved?: boolean;
  /** Puzzles: the stored answer as the server decided it. */
  answer?: Answer;
}

export interface User {
  id: string;
  email: string;
  name: string;
  role: string;
  mfa_enabled: boolean;
  oidc_subject?: string;
  disabled: boolean;
  created_at: number;
  last_login: number;
  /** Appearance of the application chosen by the user ("" or absent: the organisation default). */
  ui_theme?: string;
  /** When the user finished or skipped the welcome tour (Unix ms); 0 shows it. */
  tour_done?: number;
  /** Home unit (administration lists only). */
  unit_id?: string;
  admin_units?: string[];
}

export interface Me {
  user: User;
  permissions: string[];
  csrf: string;
  mfa_required: boolean;
  mfa_pending: boolean;
  mfa_enrollment: boolean;
  /** When this session signed in (Unix ms). */
  signed_in_at?: number;
  /** Whether that was recent enough for the "last signed in" notice. */
  fresh_sign_in?: boolean;
}

export interface Info {
  product_name: string;
  logo_url: string;
  primary_color: string;
  accent_color: string;
  default_theme: string;
  default_font: string;
  /** Organisation default appearance of the application ("system" or a theme name). */
  app_theme?: string;
  background_image: string;
  support_url: string;
  privacy_url: string;
  public_url: string;
  local_login: boolean;
  oidc: string;
  /** Login button label of SAML single sign-on ("" when not configured). */
  saml?: string;
  version: string;
  themes: string[];
  fonts: string[];
  frames: string[];
  layouts: string[];
  languages: string[];
  slide_types: SlideType[];
  data_region: string;
  /** E-mail is configured (invitations, share notifications). */
  mail?: boolean;
  /** "Forgot password?" is available on the login page. */
  password_reset?: boolean;
  realtime?: { websocket: boolean; prefer: 'sse' | 'websocket' };
  video?: VideoInfo;
  audio?: AudioInfo;
  /** Embed links are enabled (integrations.embed). */
  embed?: boolean;
  /** Server-wide answer receipt mode (live.durability). */
  answer_durability?: Durability;
  /** LMS integration (LTI 1.3) is enabled. */
  lti?: boolean;
  /** Which integrations are on (add-ins, apps, Google import). */
  integrations?: import('./integrations').IntegrationFlags;
}

/** Answer receipt mode: "durable" receipts say "saved" only after the database commit. */
export type Durability = 'durable' | 'fast';

/** What video features the server offers (config media.video). */
export interface VideoInfo {
  upload: boolean;
  max_bytes: number;
  caption_max_bytes: number;
  embeds: { youtube: boolean; vimeo: boolean; peertube: string[] };
}

/** What audio features the server offers (config media.audio). */
export interface AudioInfo {
  upload: boolean;
  max_bytes: number;
  max_seconds: number;
  builtin: string[];
}

/** POST /api/v1/presentations/{id}/embed */
export interface EmbedLink {
  url: string;
  token: string;
  expires_at: number;
  code: string;
  participant_url: string;
}

/** GET /api/v1/admin/integrations */
export interface IntegrationInfo {
  id: string;
  enabled: boolean;
  valid: boolean;
  error?: string;
  app_id?: string;
  files: { name: string; url: string }[];
}

export interface IntegrationsOverview {
  public_url: string;
  host: string;
  https: boolean;
  hsts: boolean;
  embed: boolean;
  embed_ttl_hours: number;
  frame_ancestors: string[];
  present_from: boolean;
  allowed_hosts: string[];
  integrations: IntegrationInfo[];
}

/** Facets the server derives from a template's slides (templates dialog filters). */
export interface TemplateFacets {
  types: string[];
  slides: number;
  /** Estimated running time in minutes (or the template's declared time). */
  minutes: number;
  scored: boolean;
  anonymous: boolean;
  self_paced: boolean;
  teams: boolean;
}

export interface TemplateMeta {
  category: string;
  tags: string[];
  minutes?: number;
}

export interface Template {
  id: string;
  presentation: Presentation;
  meta?: TemplateMeta;
  facets?: TemplateFacets;
}

export interface AuditEvent {
  id: string;
  ts: number;
  actor_id: string;
  actor: string;
  action: string;
  target_type: string;
  target_id: string;
  ip: string;
  outcome: string;
  detail: string;
}

export interface ThemeDef {
  name: string;
  dark: boolean;
  bg: string;
  gradient: string[];
  surface: string;
  text: string;
  muted: string;
  primary: string;
  on_primary: string;
  accent: string;
  border: string;
  chart: string[];
  decoration?: string;
  /** Suggested font, frame and layout applied when the theme is picked. */
  font?: string;
  frame?: string;
  layout?: string;
}

export interface ShareGrant {
  presentation_id: string;
  user_id: string;
  role: 'viewer' | 'co-host' | 'moderator' | 'editor' | 'co-owner';
  /** Co-host capabilities (role co-host only). */
  caps?: Array<'replies' | 'qa' | 'followup' | 'slides'>;
  created_at: number;
  granted_by: string;
  email: string;
  name: string;
  disabled: boolean;
}

export interface AccessList {
  owner: { id: string; email: string; name: string };
  grants: ShareGrant[];
  groups?: GroupGrant[];
  roles: string[];
  group_roles?: string[];
  caps?: string[];
  default_caps?: string[];
  notify: boolean;
  user_search: 'prefix' | 'exact';
}

export interface PresPermissions {
  presentation_id: string;
  access: 'owner' | 'role' | 'unit' | 'viewer' | 'co-host' | 'moderator' | 'editor' | 'co-owner';
  actions: Record<'read' | 'write' | 'present' | 'results' | 'delete' | 'share', boolean> &
    Partial<Record<'moderate' | 'share_results' | 'moderate_replies' | 'followup' | 'navigate' | 'cohost', boolean>>;
  /** The co-host console's panels for the caller. */
  cohost?: CohostCan;
}

/** What someone may do in the co-host console. */
export interface CohostCan {
  replies: boolean;
  qa: boolean;
  followup: boolean;
  slides: boolean;
}

export interface UserMatch {
  id: string;
  email: string;
  name: string;
}

/** A template in the organisation's gallery (GET /api/v1/gallery). */
export interface GalleryTemplate {
  id: string;
  title: string;
  description: string;
  category: string;
  language: string;
  featured: boolean;
  publisher_name: string;
  mine: boolean;
  created_at: number;
  slides: number;
  theme: string;
  font: string;
  first_slide: string;
  types: SlideType[];
  tags?: string[];
  facets?: TemplateFacets;
}

export interface GalleryList {
  templates: GalleryTemplate[];
  categories: string[];
  languages: string[];
  can_publish: boolean;
  can_manage: boolean;
}

export interface Unit {
  id: string;
  parent_id: string;
  name: string;
  created_at: number;
  depth?: number;
  users?: number;
}

export interface UnitsView {
  units: Unit[];
  global: boolean;
  admin_units: string[];
  roles: string[];
  max_depth: number;
}

export interface Group {
  id: string;
  unit_id: string;
  name: string;
  created_at: number;
  members: number;
}

export interface GroupMember {
  user_id: string;
  email: string;
  name: string;
  disabled: boolean;
}

export interface UnitAdmin {
  user_id: string;
  unit_id: string;
  created_at: number;
  granted_by: string;
  email: string;
  name: string;
}

export interface GroupGrant {
  presentation_id: string;
  group_id: string;
  role: 'viewer' | 'editor' | 'co-owner';
  name: string;
  unit_id: string;
  members: number;
}

/** What the join page shows before a participant signs in (exam mode). */
export interface ParticipantAccessInfo {
  participant_access: 'open' | 'sso' | 'lti';
  title?: string;
  provider?: string;
  available: boolean;
  domains: string[];
  groups_required: boolean;
  signed_in: boolean;
  privacy_url?: string;
}

// ---------- content catalogue (internal/store/catalogue.go) ----------

/** Where a slide came from in the content catalogue. */
export interface SlideSource {
  item: string;
  version: number;
  index?: number;
  /** Added by the random draw at session start. */
  draw?: boolean;
}

/** Random questions from the catalogue, drawn for every new session. */
export interface DrawSettings {
  enabled: boolean;
  source?: string;
  tags?: string[];
  difficulty?: number;
  quiz_only?: boolean;
  count: number;
}

export type CatalogueKind = 'question' | 'slide' | 'quiz' | 'template';
export type CatalogueStatus = 'draft' | 'review' | 'approved' | 'retired';
export type CatalogueScope = 'personal' | 'unit' | 'org';

export interface CatalogueItem {
  id: string;
  kind: CatalogueKind;
  scope: CatalogueScope;
  unit_id: string;
  owner_id: string;
  owner_name: string;
  status: CatalogueStatus;
  version: number;
  approved_version: number;
  title: string;
  description: string;
  slide_type: string;
  quiz_kind: string;
  language: string;
  category: string;
  topic: string;
  objective: string;
  difficulty: number;
  tags: string[];
  featured: boolean;
  uses: number;
  slides: number;
  created_at: number;
  updated_at: number;
  mine: boolean;
  can_manage: boolean;
  can_review: boolean;
  can_use: boolean;
  visible_version: number;
  /** Links the language versions of the same content (starter question bank). */
  translation_group?: string;
  /** The other language versions the caller can see. */
  translations?: CatalogueTranslation[];
}

/** Another language version of a catalogue item. */
export interface CatalogueTranslation {
  id: string;
  language: string;
  title: string;
  can_use: boolean;
}

export interface CatalogueList {
  items: CatalogueItem[];
  total: number;
  limit: number;
  offset: number;
  approved_only: boolean;
  kinds: CatalogueKind[];
  statuses: CatalogueStatus[];
  scopes: CatalogueScope[];
  slide_types: SlideType[];
  quiz_kinds: string[];
  languages: string[];
  categories: string[];
  can: { publish_org: boolean; review: boolean; units: Unit[]; settings: boolean; starter?: boolean };
  /** Item counts the viewer can see, by kind, slide type and language. */
  facets?: { kinds: Record<string, number>; slide_types: Record<string, number>; languages: Record<string, number> };
}

export interface CatalogueDoc {
  title: string;
  settings: Settings;
  slides: Slide[];
}

export interface CatalogueVersion {
  version: number;
  status: CatalogueStatus;
  note: string;
  created_by: string;
  created_at: number;
  reviewed_by: string;
  reviewed_at: number;
  created_by_name: string;
  reviewed_by_name: string;
}

export interface CatalogueDetail {
  item: CatalogueItem;
  doc?: CatalogueDoc;
  versions: CatalogueVersion[];
  unit_name?: string;
}

export interface CatalogueOptionStat {
  id: string;
  label: string;
  count: number;
  share: number;
  correct?: boolean;
  upper: number;
}

export interface CatalogueStats {
  uses: number;
  responses: number;
  correct_share?: number;
  avg_time_ms?: number;
  discrimination?: number;
  upper_share?: number;
  lower_share?: number;
  options: CatalogueOptionStat[];
  flags: string[];
  suppressed?: boolean;
  min_responses: number;
}

export interface CatalogueUpdate {
  slide_id: string;
  item_id: string;
  title: string;
  index: number;
  version: number;
  approved_version: number;
}

export interface DrawnItem {
  item_id: string;
  version: number;
  index: number;
  slide_id: string;
  title: string;
}

export interface CatalogueDraw {
  id: string;
  run_id: string;
  items: DrawnItem[];
  created_at: number;
}
