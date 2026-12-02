// Types mirroring the Go JSON API (internal/model, internal/live, internal/store).

export type SlideType =
  | 'multiple_choice'
  | 'word_cloud'
  | 'open_text'
  | 'scale'
  | 'ranking'
  | 'quiz'
  | 'leaderboard'
  | 'qa'
  | 'content';

export interface Option {
  id: string;
  label: string;
  image?: string;
}

export interface Slide {
  id: string;
  type: SlideType;
  title: string;
  body?: string;
  image?: string;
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
  data_chart?: DataChart;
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
  text_moderation?: boolean;
  profanity?: string;
  show_join_bar?: boolean;
  language: string;
  nicknames: boolean;
  reactions: boolean;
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
}

export interface OptionResult {
  id: string;
  label: string;
  image?: string;
  count: number;
  percent: number;
  correct?: boolean;
}
export interface WordCount {
  text: string;
  count: number;
}
export interface EntryView {
  id: string;
  body: string;
  status?: string;
  created_at: number;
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
export interface LeaderEntry {
  rank: number;
  nickname: string;
  score: number;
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
}

export interface QuestionView {
  id: string;
  body: string;
  nickname?: string;
  status: string;
  votes: number;
  created_at: number;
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
  slides?: Slide[];
  locked: boolean;
  results_visible: boolean;
  results?: Results;
  quiz?: QuizView;
  questions?: QuestionView[];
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
  hidden_words?: string[];
}

export type Frame = ParticipantFrame | PresenterFrame | { type: 'ping' } | { type: 'error' };

export interface Answer {
  choices?: string[];
  words?: string[];
  text?: string;
  scores?: Record<string, number>;
  order?: string[];
}

export interface MyAnswers {
  nickname: string;
  answers: Record<string, Answer>;
  entries: Record<string, number>;
  votes: string[];
  score: number;
}

export interface JoinResponse {
  token: string;
  participant: string;
  code: string;
  title: string;
  settings: Settings;
  mine: MyAnswers;
}

export interface Receipt {
  slide_id: string;
  round: number;
  remaining: number;
  pending?: boolean;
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
}

export interface Me {
  user: User;
  permissions: string[];
  csrf: string;
  mfa_required: boolean;
  mfa_pending: boolean;
  mfa_enrollment: boolean;
}

export interface Info {
  product_name: string;
  logo_url: string;
  primary_color: string;
  accent_color: string;
  default_theme: string;
  default_font: string;
  background_image: string;
  support_url: string;
  privacy_url: string;
  public_url: string;
  local_login: boolean;
  oidc: string;
  version: string;
  themes: string[];
  fonts: string[];
  frames: string[];
  layouts: string[];
  languages: string[];
  slide_types: SlideType[];
  data_region: string;
}

export interface Template {
  id: string;
  presentation: Presentation;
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
