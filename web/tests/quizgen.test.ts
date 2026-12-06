import { describe, expect, it } from 'vitest';
import {
  aiBlocked,
  aiReasonKey,
  aiRequest,
  answerKey,
  bankRequest,
  buildQuestions,
  cleanOptions,
  defaultOptions,
  example,
  excludeList,
  issueText,
  kindOf,
  move,
  parseAccepted,
  parseQuizText,
  questionProblems,
  slideCount,
  toggleCorrect,
  MAX_AI_TOPIC,
  MAX_QUESTIONS,
  MAX_ISSUES,
  type GenQuestion,
} from '../src/lib/quizgen';
import type { Slide } from '../src/lib/types';

const tr = (k: string, p?: Record<string, string | number>) => k + (p ? JSON.stringify(p) : '');

describe('parseQuizText', () => {
  it('reads every form of the format (the same cases as the Go parser)', () => {
    const text = `# A comment
Q: What is the capital of Norway?
* Oslo
- Bergen
- Trondheim
> Oslo has been the capital
> since 1814.

q:   Name the largest planet.
= Jupiter
= jupiter planet

K: Put these in order, smallest first.
1. Mouse
2) Cat
3. Horse

S: The sun is a star.
* True
- False

F: Sant eller falskt?
- Sant
+ Falskt

Which ocean is the largest? | Pacific | Atlantic | Indian
Capital of Finland | Helsinki
Pipe \\| inside | yes | no
Q: Two correct
* A
* B
- C
`;
    const { questions, issues } = parseQuizText(text);
    expect(issues).toEqual([]);
    expect(questions.map((q) => q.line)).toEqual([2, 9, 13, 18, 22, 26, 27, 28, 29]);
    const [choice, typed, order, tf, sant, pipe, pipeTyped, escaped, two] = questions.map((q) => q.slide);
    expect(choice).toMatchObject({ type: 'quiz', title: 'What is the capital of Norway?', correct: ['a'], explanation: 'Oslo has been the capital since 1814.' });
    expect(choice.options?.map((o) => o.label)).toEqual(['Oslo', 'Bergen', 'Trondheim']);
    expect(typed).toMatchObject({ quiz_kind: 'type_answer', accepted: ['Jupiter', 'jupiter planet'], title: 'Name the largest planet.' });
    expect(order.quiz_kind).toBe('order');
    expect(order.options?.map((o) => o.label)).toEqual(['Mouse', 'Cat', 'Horse']);
    expect(tf).toMatchObject({ quiz_kind: 'true_false', correct: ['true'] });
    expect(sant).toMatchObject({ quiz_kind: 'true_false', correct: ['false'] });
    expect(pipe.options?.[0]).toEqual({ id: 'a', label: 'Pacific' });
    expect(pipe.correct).toEqual(['a']);
    expect(pipeTyped).toMatchObject({ quiz_kind: 'type_answer', accepted: ['Helsinki'] });
    expect(escaped.title).toBe('Pipe | inside');
    expect(two.correct).toEqual(['a', 'b']);
  });

  it.each([
    ['* Oslo', 1, 'noQuestion', undefined],
    ['Q:\n* a\n- b', 1, 'emptyQuestion', undefined],
    ['Q: x\n* a\nsomething', 3, 'unknownLine', undefined],
    ['Q: x\n*\n- b', 2, 'emptyField', undefined],
    ['Q: x\n=', 2, 'emptyField', undefined],
    ['Q: x\n1. ', 2, 'emptyField', undefined],
    ['x | | b', 1, 'emptyField', undefined],
    ['Q: x', 1, 'noAnswers', undefined],
    ['\n\nQ: x\n- a\n- b', 3, 'noCorrect', undefined],
    ['Q: x\n* a', 1, 'tooFewOptions', 2],
    ['Q: x\n* a\n- b\n- c\n- d\n- e\n- f\n- g\n- h\n- i', 1, 'tooManyOptions', 8],
    ['Q: x\n1. a', 1, 'tooFewItems', 2],
    ['Q: x\n' + Array.from({ length: 11 }, (_, i) => `${i + 1}. item ${i}`).join('\n'), 1, 'tooManyItems', 10],
    ['Q: x\n* a\n= b', 1, 'mixed', undefined],
    ['Q: ' + 'x'.repeat(301) + '\n* a\n- b', 1, 'titleTooLong', 300],
    ['Q: x\n* ' + 'y'.repeat(201) + '\n- b', 1, 'optionTooLong', 200],
    ['Q: x\n* Oslo\n- oslo!', 1, 'duplicateOption', undefined],
    ['Q: x\n' + Array.from({ length: 21 }, (_, i) => `= answer ${i}`).join('\n'), 1, 'tooManyAccepted', 20],
  ])('reports %j at line %i as %s', (text, line, code, n) => {
    const { issues } = parseQuizText(text);
    expect(issues).toEqual([n ? { line, code, n } : { line, code }]);
  });

  it('keeps good questions next to bad ones, and handles Windows line ends', () => {
    const { questions, issues } = parseQuizText('Q: good\r\n* a\r\n- b\r\n\r\nQ: bad\r\n- a\r\n- b\r\n\r\nanother | x | y');
    expect(questions).toHaveLength(2);
    expect(issues).toEqual([{ line: 5, code: 'noCorrect' }]);
  });

  it('reports the question limit once, and bounds the issues', () => {
    const many = Array.from({ length: MAX_QUESTIONS + 3 }, (_, i) => `Question ${i} | right | wrong`).join('\n');
    const r = parseQuizText(many);
    expect(r.questions).toHaveLength(MAX_QUESTIONS);
    expect(r.issues).toEqual([{ line: MAX_QUESTIONS + 1, code: 'tooMany', n: MAX_QUESTIONS }]);
    expect(parseQuizText('stray\n'.repeat(MAX_ISSUES + 10)).issues).toHaveLength(MAX_ISSUES);
  });

  it('treats markup as text and drops invisible characters', () => {
    const { questions } = parseQuizText('Q: <img src=x onerror=alert(1)>\u202e\n* <b>yes</b>\n- no');
    expect(questions[0].slide.title).toBe('<img src=x onerror=alert(1)>');
    expect(questions[0].slide.options?.[0].label).toBe('<b>yes</b>');
  });

  it('a pipe line ends an open question; markers keep pipes as text', () => {
    const { questions, issues } = parseQuizText('Q: First\n* a | b\n- c\nSecond | yes | no');
    expect(issues).toEqual([]);
    expect(questions[0].slide.options?.[0].label).toBe('a | b');
    expect(questions[1].slide.title).toBe('Second');
  });

  it('two options that are not both true and false stay a choice', () => {
    expect(parseQuizText('Q: x\n* True\n- Maybe').questions[0].slide.quiz_kind).toBeUndefined();
    expect(parseQuizText('Q: x\n* True\n- True!').issues[0].code).toBe('duplicateOption');
  });
});

describe('answerKey', () => {
  it('ignores case, accents and punctuation like the server', () => {
    expect(answerKey('  Ångström, ØRE!  ')).toBe('angstrom ore');
    expect(answerKey('Epätosi')).toBe('epatosi');
    expect(answerKey('a-b_c/d')).toBe('a b c d');
  });
});

describe('issueText and example', () => {
  it('translates codes and keeps server messages', () => {
    expect(issueText({ line: 3, code: 'noCorrect' }, tr)).toBe('quizgen.line{"line":3,"message":"quizgen.issue.noCorrect{\\"n\\":0}"}');
    expect(issueText({ code: 'notQuiz', message: 'One word' }, tr)).toBe('quizgen.issue.notQuiz{"n":0} (One word)');
    expect(issueText({ message: 'bad header' }, tr)).toBe('bad header');
    expect(issueText({}, tr)).toBe('');
    expect(example('csv', tr)).toBe('quizgen.exampleCsv');
    expect(example('text', tr)).toBe('quizgen.exampleText');
  });
});

const q = (key: string, slide: Partial<Slide>): GenQuestion => ({ key, slide: { id: key, type: 'quiz', title: key, ...slide } as Slide, origin: { kind: 'bank' } });

describe('requests', () => {
  it('builds the exclusion list from keys and titles', () => {
    expect(excludeList([q('a', { title: 'Alpha' })], [q('b', { title: '' })])).toEqual(['a', 'Alpha', 'b']);
  });

  it('clamps the bank request', () => {
    const r = bankRequest({ topics: Array(12).fill('x'), tags: [' a ', '', 'b'], language: 'sv', min_difficulty: 5, max_difficulty: 2, count: 99, kinds: ['choice'], shuffle: true, exclude: ['k'] });
    expect(r).toMatchObject({ source: 'bank', language: 'sv', min_difficulty: 2, max_difficulty: 5, count: 50, tags: ['a', 'b'], exclude: ['k'] });
    expect(r.topics).toHaveLength(10);
    const d = bankRequest({ topics: [], tags: [], language: 'en', min_difficulty: NaN, max_difficulty: NaN, count: NaN, kinds: [], shuffle: false });
    expect(d).toMatchObject({ min_difficulty: 1, max_difficulty: 5, count: 10 });
    expect('exclude' in d).toBe(false);
  });

  it('cleans the options and counts the slides', () => {
    expect(cleanOptions({ time_limit: 2, points: 50000, leaderboard_every: 0, teams: 1, title_slide: false, podium: true })).toEqual({
      time_limit: 0,
      points: 0,
      leaderboard_every: 0,
      teams: 0,
      title_slide: false,
      podium: true,
    });
    const o = defaultOptions();
    expect(cleanOptions(o)).toEqual(o);
    expect(slideCount(10, o)).toBe(10 + 1 + 1 + 1);
    expect(slideCount(11, o)).toBe(11 + 2 + 2);
    expect(slideCount(0, { ...o, title_slide: false, podium: false })).toBe(0);
  });
});

describe('editing the preview', () => {
  it('moves questions', () => {
    expect(move([1, 2, 3], 0, 1)).toEqual([2, 1, 3]);
    expect(move([1, 2, 3], 2, 1)).toEqual([1, 2, 3]);
    expect(move([1, 2, 3], 0, -1)).toEqual([1, 2, 3]);
  });

  it('finds problems the server would refuse', () => {
    const choice: Slide = { id: 'x', type: 'quiz', title: 'T', options: [{ id: 'a', label: 'A' }, { id: 'b', label: 'B' }], correct: ['a'] };
    expect(questionProblems(choice)).toEqual([]);
    expect(kindOf(choice)).toBe('choice');
    expect(questionProblems({ ...choice, title: ' ', correct: [] })).toEqual(['quizgen.problem.title', 'quizgen.problem.correct']);
    expect(questionProblems({ ...choice, options: [{ id: 'a', label: 'A' }, { id: 'b', label: ' ' }] })).toEqual(['quizgen.problem.emptyOption']);
    expect(questionProblems({ ...choice, quiz_kind: 'order', options: [{ id: 'a', label: 'A' }, { id: 'b', label: 'a.' }] })).toEqual(['quizgen.problem.duplicate']);
    expect(questionProblems({ id: 'y', type: 'quiz', title: 'T', quiz_kind: 'type_answer', accepted: [' '] })).toEqual(['quizgen.problem.accepted']);
    expect(questionProblems({ id: 'y', type: 'quiz', title: 'T', quiz_kind: 'true_false' })).toEqual([]);
  });

  it('toggles correct answers in option order', () => {
    const s: Slide = { id: 'x', type: 'quiz', title: 'T', options: [{ id: 'a', label: 'A' }, { id: 'b', label: 'B' }], correct: ['b'] };
    expect(toggleCorrect(s, 'a', true).correct).toEqual(['a', 'b']);
    expect(toggleCorrect(s, 'b', false).correct).toEqual([]);
    expect(toggleCorrect({ ...s, options: undefined, correct: undefined }, 'a', true).correct).toEqual([]);
  });

  it('reads accepted answers one per line', () => {
    expect(parseAccepted(' Oslo \n\nKristiania\n')).toEqual(['Oslo', 'Kristiania']);
    expect(parseAccepted(Array(30).fill('x').join('\n'))).toHaveLength(20);
  });

  it('sends slides with their origin', () => {
    expect(buildQuestions([q('a', {})])).toEqual([{ slide: q('a', {}).slide, origin: { kind: 'bank' } }]);
  });
});

describe('the AI source', () => {
  it('clamps the request to what the server takes', () => {
    const r = aiRequest({ topic: '  ' + 'x'.repeat(300), text: ' text \n', language: 'fi', count: 80, kinds: ['choice', 'pin', 'order'], difficulty: 9 });
    expect(r).toEqual({ source: 'ai', language: 'fi', topic: 'x'.repeat(MAX_AI_TOPIC), text: 'text', count: 50, kinds: ['choice', 'order'], difficulty: 5 });
    expect(aiRequest({ topic: 'Fjords', text: '', language: 'en', count: NaN, kinds: [], difficulty: NaN })).toMatchObject({ count: 10, difficulty: 0, kinds: [] });
  });

  it('says why the AI cannot be used', () => {
    expect(aiBlocked(false, false)).toBe('quizgen.ai.off');
    expect(aiBlocked(false, true)).toBe('quizgen.ai.off');
    expect(aiBlocked(true, true)).toBe('quizgen.ai.optedOut');
    expect(aiBlocked(true, false)).toBe('');
  });

  it('explains a result that could not be used', () => {
    expect(aiReasonKey({ source: 'fallback', reason: 'rate_limited' })).toBe('quizgen.ai.reason.rate_limited');
    expect(aiReasonKey(undefined)).toBe('quizgen.ai.reason.unavailable');
  });
});
