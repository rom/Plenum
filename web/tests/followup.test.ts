import { describe, expect, it, vi } from 'vitest';
import { Api, ApiError } from '../src/lib/api';
import type { AIFollowUp } from '../src/lib/ai';
import {
  MAX_OPTIONS,
  consolePath,
  draftFromSuggestion,
  emptyDraft,
  isEdited,
  newRequestId,
  originFrom,
  remotePath,
  requestBody,
  resultMessage,
  sendFollowUp,
  usableSuggestions,
  validateDraft,
  type FollowUpResult,
} from '../src/lib/followup';
import type { Settings, Slide } from '../src/lib/types';
import { baseFrom, historyRemote, makePatch, rebase, type Doc, type ServerDoc } from '../src/lib/collab';
import { History } from '../src/lib/history';

const mc = (title: string, labels: string[], extra: Partial<Slide> = {}): AIFollowUp => ({
  slide: { id: 'x', type: 'multiple_choice', title, options: labels.map((label, i) => ({ id: 'o' + i, label })), ...extra } as Slide,
  rationale: 'why',
});

describe('follow-up draft validation', () => {
  it('starts as an empty multiple choice question that opens voting', () => {
    const d = emptyDraft();
    expect(d).toMatchObject({ type: 'multiple_choice', title: '', options: ['', ''], activate: true, multiSelect: false });
    expect(emptyDraft('open_text').type).toBe('open_text');
  });
  it('requires a title and 2–8 distinct, non-empty options', () => {
    const d = emptyDraft();
    expect(validateDraft(d).map((e) => e.field)).toEqual(['title', 'options.0', 'options.1']);
    d.title = '  Which first?  ';
    d.options = ['Docs', 'docs '];
    expect(validateDraft(d)).toEqual([{ field: 'options.1', key: 'followup.errDuplicate' }]);
    d.options = ['Docs'];
    expect(validateDraft(d)[0]).toEqual({ field: 'options', key: 'followup.errOptions' });
    d.options = Array.from({ length: MAX_OPTIONS + 1 }, (_, i) => 'O' + i);
    expect(validateDraft(d)[0].key).toBe('followup.errOptions');
    d.options = ['Docs', 'Mentors'];
    expect(validateDraft(d)).toEqual([]);
  });
  it('ignores options for open text', () => {
    const d = { ...emptyDraft('open_text'), title: 'Why?' };
    expect(validateDraft(d)).toEqual([]);
  });
});

describe('prefilling from suggestions', () => {
  it('copies a multiple choice suggestion, deduplicated and capped', () => {
    const many = Array.from({ length: 10 }, (_, i) => 'Opt ' + i);
    const d = draftFromSuggestion(mc('  Pick   one ', ['A', 'a', '', ...many], { multi_select: true }))!;
    expect(d.title).toBe('Pick one');
    expect(d.options).toHaveLength(MAX_OPTIONS);
    expect(d.options.slice(0, 2)).toEqual(['A', 'Opt 0']);
    expect(d.multiSelect).toBe(true);
    // Too few options are padded so the presenter can fill them in.
    expect(draftFromSuggestion(mc('Q', ['Only']))!.options).toEqual(['Only', '']);
  });
  it('keeps the presenter settings that a suggestion does not define', () => {
    const base = { ...emptyDraft(), activate: false, maxEntries: 5 };
    const d = draftFromSuggestion({ slide: { id: 'x', type: 'open_text', title: 'Why?' } as Slide, rationale: '' }, base)!;
    expect(d).toMatchObject({ type: 'open_text', title: 'Why?', activate: false, maxEntries: 5 });
  });
  it('drops types the dialog cannot ask', () => {
    const wc: AIFollowUp = { slide: { id: 'w', type: 'word_cloud', title: 'One word' } as Slide, rationale: '' };
    expect(draftFromSuggestion(wc)).toBeNull();
    expect(usableSuggestions([wc, mc('Q', ['A', 'B'])])).toHaveLength(1);
  });
  it('tells whether the presenter edited a suggestion', () => {
    const d = draftFromSuggestion(mc('Q', ['A', 'B']))!;
    const origin = originFrom({ source: 'ai', provider: 'lan', residency: 'local' }, d);
    expect(isEdited(d, origin)).toBe(false);
    // Settings that are not part of the question do not count.
    expect(isEdited({ ...d, activate: !d.activate }, origin)).toBe(false);
    expect(isEdited({ ...d, options: ['A', 'C'] }, origin)).toBe(true);
    expect(isEdited({ ...d, title: 'Q2' }, origin)).toBe(true);
    // The origin keeps its own copy of the options.
    d.options[0] = 'changed';
    expect(origin.draft.options[0]).toBe('A');
    expect(originFrom({ source: 'fallback', reason: 'timeout' }, d).source).toBe('fallback');
  });
});

describe('the insert request', () => {
  it('builds the body for multiple choice and open text', () => {
    const d = { ...emptyDraft(), title: ' Pick ', options: [' A ', 'B'], multiSelect: true };
    expect(requestBody(d, { requestId: 'r1', after: 's1', afterIndex: 0 })).toEqual({
      request_id: 'r1', after: 's1', after_index: 0, type: 'multiple_choice', title: 'Pick', options: ['A', 'B'], multi_select: true, activate: true,
    });
    const o = { ...emptyDraft('open_text'), title: 'Why?', maxEntries: 42, activate: false };
    expect(requestBody(o, { requestId: 'r2' })).toEqual({ request_id: 'r2', type: 'open_text', title: 'Why?', max_entries: 10, activate: false });
  });
  it('marks AI-assisted questions and whether they were edited', () => {
    const d = draftFromSuggestion(mc('Q', ['A', 'B']))!;
    const origin = originFrom({ source: 'ai', provider: 'lan' }, d);
    expect(requestBody(d, { requestId: 'r', origin }).ai).toEqual({ source: 'ai', provider: 'lan', edited: false });
    expect(requestBody({ ...d, title: 'Changed' }, { requestId: 'r', origin }).ai?.edited).toBe(true);
    expect(requestBody(d, { requestId: 'r' }).ai).toBeUndefined();
  });
  it('makes request ids the server accepts', () => {
    const id = newRequestId();
    expect(id).toMatch(/^[A-Za-z0-9_-]{1,32}$/);
    expect(newRequestId()).not.toBe(id);
    expect(newRequestId(() => 0.999999)).toMatch(/^fu9{20}$/);
  });
  it('has the console and remote endpoints', () => {
    expect(consolePath('a/b')).toBe('/api/v1/presentations/a%2Fb/live/followup');
    expect(remotePath).toBe('/api/v1/remote/followup');
  });
});

describe('sending', () => {
  const ok: FollowUpResult = { slide_id: 's', index: 1, anchor: 'found', replayed: false, activated: true, revision: 2 };

  it('retries a lost connection with the same request id', async () => {
    vi.useFakeTimers();
    const bodies: unknown[] = [];
    const api = { post: vi.fn(async (_p: string, b: unknown) => { bodies.push(b); if (bodies.length < 3) throw new ApiError(0, 'network', 'offline'); return ok; }) } as unknown as Api;
    const p = sendFollowUp(api, '/x', { request_id: 'same', type: 'open_text', title: 'Q', activate: false });
    await vi.runAllTimersAsync();
    expect(await p).toEqual(ok);
    expect(bodies).toHaveLength(3);
    expect(new Set(bodies.map((b) => (b as { request_id: string }).request_id))).toEqual(new Set(['same']));
    vi.useRealTimers();
  });
  it('does not retry a refused request', async () => {
    const api = { post: vi.fn(async () => { throw new ApiError(400, 'invalid', 'bad', 'title'); }) } as unknown as Api;
    await expect(sendFollowUp(api, '/x', { request_id: 'r', type: 'open_text', title: '', activate: false })).rejects.toThrow('bad');
    expect(api.post).toHaveBeenCalledTimes(1);
  });
  it('passes the remote token header', async () => {
    const api = { post: vi.fn(async () => ok) } as unknown as Api;
    await sendFollowUp(api, remotePath, { request_id: 'r', type: 'open_text', title: 'Q', activate: true }, { 'X-Remote-Token': 't' });
    expect(api.post).toHaveBeenCalledWith(remotePath, expect.anything(), { 'X-Remote-Token': 't' });
  });
});

describe('announcing the result', () => {
  const r = (x: Partial<FollowUpResult>): FollowUpResult => ({ slide_id: 's', index: 2, replayed: false, activated: false, revision: 3, ...x });
  it('says where the question went and whether voting is open', () => {
    expect(resultMessage(r({ anchor: 'found' }))).toEqual({ key: 'followup.inserted', params: { n: 3 } });
    expect(resultMessage(r({ anchor: 'found', activated: true })).key).toBe('followup.insertedActive');
    expect(resultMessage(r({ anchor: 'moved' })).key).toBe('followup.moved');
    expect(resultMessage(r({ anchor: 'missing', index: 7 }))).toEqual({ key: 'followup.missing', params: { n: 8 } });
    expect(resultMessage(r({ replayed: true })).key).toBe('followup.replayed');
    expect(resultMessage(r({ replayed: true, index: -1 })).key).toBe('followup.removed');
  });
});

describe('the editor receives a follow-up insert', () => {
  const settings = { theme: 'aurora', language: 'en' } as unknown as Settings;
  const sl = (id: string, title: string): Slide => ({ id, type: 'content', title }) as Slide;
  const server = (rev: number, slides: Slide[]): ServerDoc => ({
    title: 'Deck',
    settings,
    archived: false,
    slides,
    revision: rev,
    collab: { slides: Object.fromEntries(slides.map((s) => [s.id, { rev: 1 }])), settings: { rev: 1 }, order: { rev: 1 } },
  });
  const docOf = (d: ServerDoc): Doc => ({ title: d.title, settings: d.settings, archived: d.archived, slides: d.slides });
  const ids = (d: Doc) => d.slides.map((s) => s.id).join(',');

  // Merges `remote` into an editor with history [start, local] the way the
  // editor view does, then undoes once.
  function scenario(ownFollowUp: string) {
    const v1 = server(1, [sl('a', 'A'), sl('b', 'B')]);
    const start = docOf(v1);
    // The editor has an unsaved local edit of b.
    const local: Doc = { ...start, slides: [sl('a', 'A'), sl('b', 'B (mine)')] };
    const h = new History<string>(JSON.stringify(start));
    h.record(JSON.stringify(local), 'edit');
    // The presenter inserts n after a (revision 2).
    const v2 = server(2, [sl('a', 'A'), { ...sl('n', 'Follow-up'), type: 'open_text' } as Slide, sl('b', 'B')]);
    v2.collab!.slides!.n = { rev: 2 };
    const hist = historyRemote(v2, ownFollowUp, local.slides.map((s) => s.id));
    const merged = rebase(baseFrom(v1), local, v2);
    h.map((s) => JSON.stringify(rebase(baseFrom(v1), JSON.parse(s) as Doc, hist.remote).doc));
    if (hist.undoable) h.record(JSON.stringify(merged.doc), 'followUp');
    const step = h.undo()!;
    return { merged: merged.doc, hist, step, undone: JSON.parse(step.state) as Doc, base: merged.base };
  }

  it('keeps pending local edits and adds the slide live', () => {
    const { merged } = scenario('');
    expect(ids(merged)).toBe('a,n,b');
    expect(merged.slides[2].title).toBe('B (mine)');
  });
  it("makes the user's own insert one undo step that deletes it", () => {
    const { hist, step, undone, base } = scenario('n');
    expect(hist.undoable).toBe(true);
    expect(step.label).toBe('followUp');
    expect(ids(undone)).toBe('a,b');
    expect(undone.slides[1].title).toBe('B (mine)');
    expect(makePatch(base, undone).deleted).toEqual([{ id: 'n', base: 2 }]);
  });
  it("never lets undo revert somebody else's insert", () => {
    const { hist, step, undone } = scenario('');
    expect(hist.undoable).toBe(false);
    expect(step.label).toBe('edit');
    expect(ids(undone)).toBe('a,n,b');
    expect(undone.slides[2].title).toBe('B');
  });
  it('does not add a step for an insert the copy already had', () => {
    const v = server(2, [sl('a', 'A'), sl('n', 'N')]);
    expect(historyRemote(v, 'n', ['a', 'n']).undoable).toBe(false);
    expect(historyRemote(v, 'gone', ['a']).undoable).toBe(false);
    expect(historyRemote(v, 'n', ['a']).remote.slides.map((s) => s.id)).toEqual(['a']);
  });
});
