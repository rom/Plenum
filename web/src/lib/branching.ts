// Skip logic for self-paced surveys. Mirrors internal/model/branching.go:
// the server decides and enforces each participant's path; the phone runs
// the same walk so it can move on while offline, and the editor uses the
// helpers to build, describe and clean up rules.
import { END_SURVEY, type Answer, type BranchRule, type FormField, type Slide, type SlideType } from './types';

export { END_SURVEY };

/** Most rules per slide (model.MaxBranchRules). */
export const MAX_RULES = 20;

/** Slides participants answer at their own pace (quizzes need a shared timer). */
export function isSelfPaced(t: SlideType): boolean {
  return (
    t === 'multiple_choice' || t === 'image_choice' || t === 'word_cloud' || t === 'open_text' || t === 'scale' || t === 'ranking' || t === 'points' ||
    t === 'number' || t === 'slider' || t === 'matrix' || t === 'pin' || t === 'form' ||
    t === 'yes_no' || t === 'nps' || t === 'fill_blanks' || t === 'categorize'
  );
}

/** Slide types that can hold conditional rules. */
export function isBranchable(t: SlideType): boolean {
  return t === 'multiple_choice' || t === 'image_choice' || t === 'scale' || t === 'number' || t === 'slider' || t === 'form' || t === 'yes_no' || t === 'nps';
}

const inBounds = (x: number, r: BranchRule) => (r.min === undefined || x >= r.min) && (r.max === undefined || x <= r.max);
const fieldOf = (s: Slide, id: string | undefined): FormField | undefined => s.fields?.find((f) => f.id === id);

function fold(s: string): string {
  return s.trim().replace(/\s+/g, ' ').toLowerCase();
}

/** Whether answer a to slide s satisfies rule r. */
export function ruleMatches(s: Slide, r: BranchRule, a: Answer | undefined): boolean {
  if (!a) return false;
  switch (s.type) {
    case 'multiple_choice':
    case 'image_choice':
    case 'yes_no':
      return !!r.option && (a.choices ?? []).includes(r.option);
    case 'scale': {
      const v = r.option ? a.scores?.[r.option] : undefined;
      return v !== undefined && inBounds(v, r);
    }
    case 'number':
    case 'slider':
    case 'nps':
      return typeof a.number === 'number' && inBounds(a.number, r);
    case 'form': {
      const f = fieldOf(s, r.field);
      if (!f || !r.field) return false;
      const v = a.fields?.[r.field];
      switch (f.kind) {
        case 'single_choice':
        case 'multi_choice':
          return Array.isArray(v) ? v.includes(r.option ?? '') : typeof v === 'string' && v === r.option;
        case 'number':
        case 'rating':
          return typeof v === 'number' && inBounds(v, r);
        case 'checkbox':
          return (r.value === 'true') === (v === true);
        default:
          return typeof v === 'string' && v.trim() !== '' && fold(v) === fold(r.value ?? '');
      }
    }
  }
  return false;
}

/** Where a participant goes after slide s: a slide id, END_SURVEY or '' (next slide). */
export function branchTarget(s: Slide, a: Answer | undefined): string {
  if (!s.branching) return '';
  for (const r of s.branching.rules ?? []) if (ruleMatches(s, r, a)) return r.goto;
  return s.branching.otherwise ?? '';
}

function nextSelfPaced(slides: Slide[], after: number): number {
  for (let j = after + 1; j < slides.length; j++) if (isSelfPaced(slides[j].type)) return j;
  return -1;
}

/**
 * The ids of the self-paced slides a participant visits, in order. Unanswered
 * slides follow their "otherwise" target; invalid targets fall back to the
 * next slide. The walk only moves forward, so it always ends.
 */
export function surveyPath(slides: Slide[], answerOf: (id: string) => Answer | undefined): string[] {
  const path: string[] = [];
  let i = nextSelfPaced(slides, -1);
  while (i >= 0) {
    const s = slides[i];
    path.push(s.id);
    const t = branchTarget(s, answerOf(s.id));
    if (t === END_SURVEY) break;
    let next = nextSelfPaced(slides, i);
    if (t) {
      const j = slides.findIndex((x) => x.id === t);
      if (j > i && isSelfPaced(slides[j].type)) next = j;
    }
    i = next;
  }
  return path;
}

/** Valid jump targets from slide index i: later self-paced slides. */
export function targetsFrom(slides: Slide[], i: number): { id: string; index: number; slide: Slide }[] {
  const out: { id: string; index: number; slide: Slide }[] = [];
  for (let j = i + 1; j < slides.length; j++) if (isSelfPaced(slides[j].type)) out.push({ id: slides[j].id, index: j, slide: slides[j] });
  return out;
}

function validTarget(slides: Slide[], i: number, target: string | undefined): boolean {
  if (target === END_SURVEY) return true;
  const j = slides.findIndex((x) => x.id === target);
  return j > i && isSelfPaced(slides[j].type);
}

/** Whether the rule still refers to things that exist (option, statement, field). */
function conditionExists(s: Slide, r: BranchRule): boolean {
  switch (s.type) {
    case 'multiple_choice':
    case 'image_choice':
    case 'yes_no':
      return !!s.options?.some((o) => o.id === r.option);
    case 'scale':
      return !!s.options?.some((o) => o.id === r.option) || (!r.option && s.options?.length === 1);
    case 'number':
    case 'slider':
    case 'nps':
      return true;
    case 'form': {
      const f = fieldOf(s, r.field);
      if (!f) return false;
      if (f.kind === 'single_choice' || f.kind === 'multi_choice') return !!f.options?.some((o) => o.id === r.option);
      return true;
    }
  }
  return false;
}

/**
 * Removes rules that no longer make sense after slides, options or fields
 * were deleted, moved or changed type: unknown or backward targets, deleted
 * options and fields, rules on slides that cannot hold them. Value problems
 * (a missing number) are left for the editor to show. Returns new slides
 * and how many rules (or "otherwise" targets) were removed.
 */
export function pruneBranches(slides: Slide[]): { slides: Slide[]; removed: number } {
  let removed = 0;
  const out = slides.map((s, i) => {
    const b = s.branching;
    if (!b) return s;
    const rules = b.rules ?? [];
    if (!isSelfPaced(s.type)) {
      removed += rules.length + (b.otherwise ? 1 : 0);
      const { branching: _drop, ...rest } = s;
      return rest as Slide;
    }
    const kept = isBranchable(s.type) ? rules.filter((r) => validTarget(slides, i, r.goto) && conditionExists(s, r)) : [];
    removed += rules.length - kept.length;
    let otherwise = b.otherwise ?? '';
    if (otherwise && !validTarget(slides, i, otherwise)) {
      otherwise = '';
      removed++;
    }
    if (kept.length === rules.length && otherwise === (b.otherwise ?? '')) return s;
    if (!kept.length && !otherwise) {
      const { branching: _drop, ...rest } = s;
      return rest as Slide;
    }
    return { ...s, branching: { rules: kept, ...(otherwise ? { otherwise } : {}) } };
  });
  return { slides: out, removed };
}

const isInt = (x: number | undefined) => x === undefined || Number.isInteger(x);

/** An i18n key describing what is wrong with a rule's values, or ''. */
export function ruleProblem(s: Slide, r: BranchRule): string {
  if (s.type === 'nps') {
    if (r.min === undefined && r.max === undefined) return 'branch.problem.range';
    if (r.min !== undefined && r.max !== undefined && r.min > r.max) return 'branch.problem.order';
    const bad = (x?: number) => x !== undefined && (x < 0 || x > 10);
    if (!isInt(r.min) || !isInt(r.max) || bad(r.min) || bad(r.max)) return 'branch.problem.scale';
    return '';
  }
  const ranged = s.type === 'scale' || s.type === 'number' || (s.type === 'form' && ['number', 'rating'].includes(fieldOf(s, r.field)?.kind ?? ''));
  if (ranged) {
    if (r.min === undefined && r.max === undefined) return 'branch.problem.range';
    if (r.min !== undefined && r.max !== undefined && r.min > r.max) return 'branch.problem.order';
    if (s.type === 'scale') {
      const lo = s.scale_min ?? 1;
      const hi = s.scale_max ?? 5;
      const bad = (x?: number) => x !== undefined && (x < lo || x > hi);
      if (!isInt(r.min) || !isInt(r.max) || bad(r.min) || bad(r.max)) return 'branch.problem.scale';
    }
  }
  if (s.type === 'form') {
    const k = fieldOf(s, r.field)?.kind;
    if (k && !['single_choice', 'multi_choice', 'number', 'rating', 'checkbox'].includes(k) && !(r.value ?? '').trim()) return 'branch.problem.value';
  }
  return '';
}

/** A sensible first rule for a slide. */
export function newRule(slides: Slide[], i: number): BranchRule {
  const s = slides[i];
  const targets = targetsFrom(slides, i);
  const goto = targets[1]?.id ?? targets[0]?.id ?? END_SURVEY;
  switch (s.type) {
    case 'scale':
      return { option: s.options?.[0]?.id, min: s.scale_max ?? 5, goto };
    case 'number':
    case 'slider':
      return { min: s.min_value ?? 0, goto };
    case 'nps':
      return { max: 6, goto };
    case 'form': {
      const f = s.fields?.[0];
      return { field: f?.id, ...conditionDefaults(f), goto };
    }
    default:
      return { option: s.options?.[0]?.id, goto };
  }
}

/** The condition part of a rule for a form field of a given kind. */
export function conditionDefaults(f: FormField | undefined): Partial<BranchRule> {
  switch (f?.kind) {
    case 'single_choice':
    case 'multi_choice':
      return { option: f.options?.[0]?.id };
    case 'number':
      return { min: f.min ?? 0 };
    case 'rating':
      return { min: 4 };
    case 'checkbox':
      return { value: 'true' };
    default:
      return { value: '' };
  }
}

type T = (k: string, v?: Record<string, string | number>) => string;

const label = (list: { id: string; label: string; alt?: string }[] | undefined, id: string | undefined) => {
  const o = list?.find((x) => x.id === id);
  return o ? o.label || o.alt || '?' : '?';
};

function rangeText(r: BranchRule, t: T): string {
  if (r.min !== undefined && r.max !== undefined) return r.min === r.max ? t('branch.cond.equals', { a: r.min }) : t('branch.cond.between', { a: r.min, b: r.max });
  if (r.min !== undefined) return t('branch.cond.atLeast', { a: r.min });
  return t('branch.cond.atMost', { a: r.max ?? 0 });
}

/** The condition of a rule as a readable phrase ("answer is “Ops”"). */
export function conditionText(s: Slide, r: BranchRule, t: T): string {
  switch (s.type) {
    case 'multiple_choice':
    case 'image_choice':
    case 'yes_no':
      return t('branch.cond.choice', { option: label(s.options, r.option) });
    case 'scale':
      return t('branch.cond.statement', { item: label(s.options, r.option ?? s.options?.[0]?.id), range: rangeText(r, t) });
    case 'number':
    case 'slider':
    case 'nps':
      return t('branch.cond.number', { range: rangeText(r, t) });
    case 'form': {
      const f = fieldOf(s, r.field);
      if (!f) return '?';
      if (f.kind === 'single_choice' || f.kind === 'multi_choice') return t('branch.cond.field', { item: f.label, value: label(f.options, r.option) });
      if (f.kind === 'number' || f.kind === 'rating') return t('branch.cond.statement', { item: f.label, range: rangeText(r, t) });
      if (f.kind === 'checkbox') return t(r.value === 'true' ? 'branch.cond.checked' : 'branch.cond.unchecked', { item: f.label });
      return t('branch.cond.field', { item: f.label, value: r.value ?? '' });
    }
  }
  return '?';
}

/** "slide 4: Title", "the end of the survey" or "the next slide". */
export function targetText(slides: Slide[], target: string | undefined, t: T): string {
  if (!target) return t('branch.next');
  if (target === END_SURVEY) return t('branch.end');
  const j = slides.findIndex((s) => s.id === target);
  return j < 0 ? '?' : t('branch.slide', { n: j + 1, title: slides[j].title || t('editor.untitled') });
}

export interface FlowStep {
  index: number;
  slide: Slide;
  rules: { condition: string; target: string }[];
  then: string;
  /** No combination of answers leads here. */
  unreachable: boolean;
}

/** Ids of the self-paced slides some combination of answers leads to. */
export function reachable(slides: Slide[]): Set<string> {
  const seen = new Set<string>();
  const first = nextSelfPaced(slides, -1);
  const todo = first >= 0 ? [first] : [];
  const go = (i: number, target: string | undefined) => {
    if (target === END_SURVEY) return;
    let j = target ? slides.findIndex((x) => x.id === target) : -1;
    if (!(j > i && isSelfPaced(slides[j].type))) j = nextSelfPaced(slides, i);
    if (j >= 0) todo.push(j);
  };
  while (todo.length) {
    const i = todo.pop()!;
    const s = slides[i];
    if (seen.has(s.id)) continue;
    seen.add(s.id);
    for (const r of s.branching?.rules ?? []) go(i, r.goto);
    go(i, s.branching?.otherwise);
  }
  return seen;
}

/** The whole self-paced flow as readable steps, for the overview. */
export function flowOverview(slides: Slide[], t: T): FlowStep[] {
  const out: FlowStep[] = [];
  const live = reachable(slides);
  slides.forEach((s, index) => {
    if (!isSelfPaced(s.type)) return;
    const rules = (s.branching?.rules ?? []).map((r) => ({ condition: conditionText(s, r, t), target: targetText(slides, r.goto, t) }));
    out.push({ index, slide: s, rules, then: targetText(slides, s.branching?.otherwise, t), unreachable: !live.has(s.id) });
  });
  return out;
}

/** Whether any slide carries skip logic. */
export function hasBranching(slides: Slide[]): boolean {
  return slides.some((s) => !!s.branching);
}
