import { describe, expect, it } from 'vitest';
import {
  baseFrom,
  canon,
  conflictPin,
  dirtySlides,
  isEditing,
  isEmpty,
  joinLeave,
  leaseOf,
  makePatch,
  others,
  rebase,
  sentBase,
  slideNumber,
  takeTheirs,
  type Conflict,
  type Doc,
  type Member,
  type ServerDoc,
} from '../src/lib/collab';
import { History } from '../src/lib/history';
import { Api, ApiError } from '../src/lib/api';
import type { Settings, Slide } from '../src/lib/types';

const settings = { theme: 'aurora', language: 'en' } as unknown as Settings;
const sl = (id: string, title: string): Slide => ({ id, type: 'content', title }) as Slide;

function server(rev: number, slides: Slide[], extra: Partial<ServerDoc> = {}): ServerDoc {
  const stamps: Record<string, { rev: number }> = {};
  for (const s of slides) stamps[s.id] = { rev: 1 };
  return { title: 'Deck', settings, archived: false, slides, revision: rev, collab: { slides: stamps, settings: { rev: 1 }, order: { rev: 1 } }, ...extra };
}

const copy = <T>(v: T): T => JSON.parse(JSON.stringify(v));
const titles = (d: Doc) => d.slides.map((s) => s.title).join(',');

describe('canon', () => {
  it('ignores key order and undefined values', () => {
    expect(canon({ b: 1, a: [{ y: 2, x: undefined, z: 1 }] })).toBe(canon({ a: [{ z: 1, y: 2 }], b: 1 }));
    expect(canon(null)).toBe('null');
  });
});

describe('makePatch', () => {
  it('sends only changed parts with their base revisions', () => {
    const remote = server(3, [sl('a', 'A'), sl('b', 'B'), sl('c', 'C')]);
    remote.collab!.slides!.b = { rev: 2 };
    const base = baseFrom(remote);
    const local = copy(remote) as Doc;
    expect(isEmpty(makePatch(base, local))).toBe(true);
    local.slides[1].title = 'B!';
    local.slides.splice(2, 1);
    local.slides.push(sl('d', 'D'));
    local.title = 'New';
    const p = makePatch(base, local);
    expect(p.revision).toBe(3);
    expect(p.settings).toMatchObject({ base: 1, title: 'New' });
    expect(p.slides).toEqual([{ base: 2, slide: local.slides[1] }, { base: 0, slide: local.slides[2] }]);
    expect(p.deleted).toEqual([{ id: 'c', base: 1 }]);
    expect(p.order).toEqual({ base: 1, ids: ['a', 'b', 'd'] });
    expect([...dirtySlides(base, local)]).toEqual(['b', 'd']);
  });

  it('works for documents without stamps', () => {
    const b = baseFrom({ title: 'T', settings, archived: false, slides: [sl('a', 'A')] });
    expect(b.revision).toBe(0);
    expect(b.slides.get('a')?.rev).toBe(0);
    expect(b.order.rev).toBe(0);
  });
});

describe('rebase', () => {
  it('refreshes untouched slides and keeps dirty ones', () => {
    const v1 = server(1, [sl('a', 'A'), sl('b', 'B'), sl('c', 'C')]);
    const base = baseFrom(v1);
    const local = copy(v1) as Doc;
    local.slides[0].title = 'Mine'; // dirty, not changed remotely
    const v2 = copy(v1);
    v2.revision = 2;
    v2.slides[1].title = 'Theirs';
    v2.collab!.slides!.b = { rev: 2 };
    v2.slides.push(sl('d', 'D')); // added remotely
    v2.collab!.slides!.d = { rev: 2 };
    v2.title = 'Renamed';
    v2.collab!.settings = { rev: 2 };
    const r = rebase(base, local, v2);
    expect(titles(r.doc)).toBe('Mine,Theirs,C,D');
    expect(r.doc.title).toBe('Renamed');
    expect(r.clashes).toEqual([]);
    expect(r.base.slides.get('b')?.rev).toBe(2);
    expect(r.base.revision).toBe(2);
    // The next save sends only my slide.
    const p = makePatch(r.base, r.doc);
    expect(p.slides?.map((x) => x.slide.id)).toEqual(['a']);
    expect(p.settings).toBeUndefined();
    expect(p.order).toBeUndefined();
  });

  it('reports a clash when the same slide changed on both sides', () => {
    const v1 = server(1, [sl('a', 'A'), sl('b', 'B')]);
    const base = baseFrom(v1);
    const local = copy(v1) as Doc;
    local.slides[0].title = 'Mine';
    local.title = 'My title';
    const v2 = copy(v1);
    v2.slides[0].title = 'Theirs';
    v2.collab!.slides!.a = { rev: 2 };
    v2.title = 'Their title';
    v2.collab!.settings = { rev: 2 };
    const r = rebase(base, local, v2);
    expect(r.clashes.sort()).toEqual(['a', 'settings']);
    expect(r.doc.slides[0].title).toBe('Mine');
    // The base stays on the old revision so the server reports the conflict.
    expect(makePatch(r.base, r.doc).slides?.[0].base).toBe(1);
    expect(makePatch(r.base, r.doc).settings?.base).toBe(1);
  });

  it('handles deletions on both sides', () => {
    const v1 = server(1, [sl('a', 'A'), sl('b', 'B'), sl('c', 'C'), sl('d', 'D')]);
    const base = baseFrom(v1);
    const local = copy(v1) as Doc;
    local.slides[1].title = 'B edited'; // they delete b → clash
    local.slides.splice(2, 1); // I delete c, they edit c → clash
    local.slides.splice(2, 1); // I delete d, unchanged remotely
    const v2 = copy(v1);
    v2.slides = [v2.slides[0], { ...v2.slides[2], title: 'C theirs' }, v2.slides[3]];
    v2.collab!.slides!.c = { rev: 2 };
    delete v2.collab!.slides!.b;
    const r = rebase(base, local, v2);
    expect(titles(r.doc)).toBe('A,B edited');
    expect(r.clashes.sort()).toEqual(['b', 'c']);
    const p = makePatch(r.base, r.doc);
    expect(p.deleted?.map((d) => d.id).sort()).toEqual(['c', 'd']);
    // An unedited slide deleted remotely just disappears.
    const local2 = copy(v1) as Doc;
    const r2 = rebase(base, local2, v2);
    expect(titles(r2.doc)).toBe('A,C theirs,D');
    expect(r2.clashes).toEqual([]);
  });

  it('keeps a local order and places remote additions', () => {
    const v1 = server(1, [sl('a', 'A'), sl('b', 'B'), sl('c', 'C')]);
    const base = baseFrom(v1);
    const local = copy(v1) as Doc;
    local.slides.reverse(); // c,b,a
    local.slides.push(sl('n', 'New')); // unsaved local slide
    const v2 = copy(v1);
    v2.slides.splice(1, 0, sl('x', 'X')); // a,x,b,c
    v2.collab!.slides!.x = { rev: 2 };
    v2.collab!.order = { rev: 2 };
    const r = rebase(base, local, v2);
    expect(r.doc.slides.map((s) => s.id).join()).toBe('c,b,a,x,n');
    expect(makePatch(r.base, r.doc).slides?.map((s) => s.slide.id)).toEqual(['n']);
    // Unchanged local order follows the server's; a remote addition at the
    // start and a local one keep their places.
    const local2 = copy(v1) as Doc;
    local2.slides.splice(1, 0, sl('m', 'M'));
    const v3 = copy(v1);
    v3.slides.unshift(sl('y', 'Y'));
    const r2 = rebase(base, local2, v3);
    expect(r2.doc.slides.map((s) => s.id).join()).toBe('y,a,m,b,c');
    const local3 = copy(v1) as Doc;
    local3.slides.unshift(sl('z', 'Z'));
    const r3 = rebase(base, local3, v1);
    expect(r3.doc.slides.map((s) => s.id).join()).toBe('z,a,b,c');
  });

  it('merges a save answer with what was typed meanwhile', () => {
    const v1 = server(1, [sl('a', 'A'), sl('b', 'B')]);
    const base = baseFrom(v1);
    const sent = copy(v1) as Doc;
    sent.slides[0].title = 'Sent';
    sent.slides.push(sl('n', 'New'));
    const local = copy(sent);
    local.slides[1].title = 'Typed later';
    // The server merged someone else's change to a… no, to nothing: it
    // answers with my change and a normalised new slide.
    const v2 = copy(v1);
    v2.revision = 2;
    v2.slides[0].title = 'Sent';
    v2.slides.push({ ...sl('n', 'New'), hidden: false } as Slide);
    v2.collab!.slides!.a = { rev: 2 };
    v2.collab!.slides!.n = { rev: 2 };
    const r = rebase(sentBase(base, sent), local, v2);
    expect(titles(r.doc)).toBe('Sent,Typed later,New');
    const p = makePatch(r.base, r.doc);
    expect(p.slides?.map((s) => [s.slide.id, s.base])).toEqual([['b', 1]]);
    expect(p.order).toBeUndefined();
    // A locally deleted slide stays in the sent base.
    const sent2 = copy(v1) as Doc;
    sent2.slides.pop();
    expect(sentBase(base, sent2).slides.has('b')).toBe(true);
  });

  it('treats local content equal to the remote one as clean', () => {
    const v1 = server(1, [sl('a', 'A')]);
    const base = baseFrom(v1);
    const local = copy(v1) as Doc;
    local.slides[0].title = 'Same';
    local.title = 'Same title';
    const v2 = copy(v1);
    v2.slides[0].title = 'Same';
    v2.title = 'Same title';
    v2.collab!.slides!.a = { rev: 2 };
    v2.collab!.settings = { rev: 2 };
    const r = rebase(base, local, v2);
    expect(r.clashes).toEqual([]);
    expect(isEmpty(makePatch(r.base, r.doc))).toBe(true);
  });
});

describe('conflict resolution', () => {
  const v1 = server(1, [sl('a', 'A'), sl('b', 'B')]);
  const base = baseFrom(v1);

  it('keep mine re-sends with the conflict revision; take theirs adopts theirs', () => {
    const local = copy(v1) as Doc;
    local.slides[0].title = 'Mine';
    const remote = copy(v1);
    remote.slides[0].title = 'Theirs';
    remote.collab!.slides!.a = { rev: 4 };
    const c: Conflict = { kind: 'slide', slide_id: 'a', reason: 'edited', rev: 4, by_name: 'Bo', theirs: remote.slides[0] };
    const pin = new Map([conflictPin(c, remote)]);
    const r = rebase(base, local, remote, pin);
    expect(r.doc.slides[0].title).toBe('Mine');
    expect(makePatch(r.base, r.doc).slides).toEqual([{ base: 4, slide: r.doc.slides[0] }]);
    const theirs = takeTheirs(r.doc, c, remote);
    expect(theirs.slides[0].title).toBe('Theirs');
    expect(isEmpty(makePatch(r.base, theirs))).toBe(true);
  });

  it('handles slides they deleted and slides I deleted', () => {
    const remote = copy(v1);
    remote.slides = [remote.slides[1]]; // they deleted a
    const local = copy(v1) as Doc;
    local.slides[0].title = 'Mine';
    const c: Conflict = { kind: 'slide', slide_id: 'a', reason: 'deleted', rev: 0, theirs: null };
    expect(conflictPin(c, remote)).toEqual(['a', null]);
    const r = rebase(base, local, remote, new Map([conflictPin(c, remote)]));
    expect(titles(r.doc)).toBe('Mine,B');
    expect(makePatch(r.base, r.doc).slides?.[0].base).toBe(0); // keep mine re-adds
    expect(titles(takeTheirs(r.doc, c, remote))).toBe('B');

    // I deleted b, they edited it.
    const remote2 = copy(v1);
    remote2.slides[1].title = 'B theirs';
    remote2.collab!.slides!.b = { rev: 5 };
    const local2 = copy(v1) as Doc;
    local2.slides.pop();
    const c2: Conflict = { kind: 'slide', slide_id: 'b', reason: 'edited_deleted', rev: 5, theirs: remote2.slides[1] };
    const r2 = rebase(base, local2, remote2, new Map([conflictPin(c2, remote2)]));
    expect(titles(r2.doc)).toBe('A');
    expect(makePatch(r2.base, r2.doc).deleted).toEqual([{ id: 'b', base: 5 }]);
    expect(titles(takeTheirs(r2.doc, c2, remote2))).toBe('A,B theirs');
    expect(titles(takeTheirs({ ...r2.doc, slides: [] }, c2, remote2))).toBe('B theirs');
  });

  it('resolves settings conflicts', () => {
    const remote = copy(v1);
    remote.title = 'Theirs';
    const local = copy(v1) as Doc;
    local.title = 'Mine';
    const c: Conflict = { kind: 'settings', reason: 'edited', rev: 3 };
    const r = rebase(base, local, remote, new Map([conflictPin(c, remote)]));
    expect(r.doc.title).toBe('Mine');
    expect(makePatch(r.base, r.doc).settings?.base).toBe(3);
    expect(takeTheirs(r.doc, c, remote).title).toBe('Theirs');
    // A missing pin value falls back to the remote base.
    const r2 = rebase(base, local, remote, new Map([['settings', null]]));
    expect(r2.base.settings.json).toBe(baseFrom(remote).settings.json);
  });

  it('pins a slide deleted locally and missing ids', () => {
    const remote = copy(v1);
    const local = copy(v1) as Doc;
    local.slides.pop();
    const r = rebase(base, local, remote, new Map([['b', { json: canon(remote.slides[1]), rev: 9 }]]));
    expect(makePatch(r.base, r.doc).deleted).toEqual([{ id: 'b', base: 9 }]);
    const r2 = rebase(base, local, remote, new Map([['b', null]]));
    expect(makePatch(r2.base, r2.doc).deleted).toBeUndefined();
    const c: Conflict = { kind: 'slide', reason: 'deleted', rev: 0 };
    expect(conflictPin(c, remote)).toEqual(['', null]);
    expect(takeTheirs(local, c, remote).slides.length).toBe(1);
  });

  it('merges into every undo step', () => {
    const v2 = copy(v1);
    v2.slides[1].title = 'Theirs';
    const h = new History<Doc>(copy(v1) as Doc);
    const edited = copy(v1) as Doc;
    edited.slides[0].title = 'Mine';
    h.record(edited, 'edit');
    h.map((d) => rebase(base, d, v2).doc);
    expect(titles(h.present)).toBe('Mine,Theirs');
    const undone = h.undo()!;
    expect(titles(undone.state)).toBe('A,Theirs');
    expect(titles(h.redo()!.state)).toBe('Mine,Theirs');
  });
});

describe('presence helpers', () => {
  const m = (id: string, name: string, slide?: string): Member => ({ id, user_id: 'u' + id, name, initials: name[0], color: 1, mode: 'edit', slide, since: 1 });
  it('lists others, joins and leaves', () => {
    const a = [m('1', 'Me'), m('2', 'Anna')];
    const b = [m('1', 'Me'), m('3', 'Bo')];
    expect(others(a, '1').map((x) => x.name)).toEqual(['Anna']);
    expect(joinLeave(a, b, '1')).toEqual({ joined: ['Bo'], left: ['Anna'] });
  });
  it('finds leases held by somebody else', () => {
    const leases = [
      { slide_id: 's1', conn_id: '2', user_id: 'u2', name: 'Anna', expires: 2000 },
      { slide_id: 's2', conn_id: '1', user_id: 'u1', name: 'Me', expires: 2000 },
    ];
    expect(leaseOf(leases, 's1', '1', 1000)?.name).toBe('Anna');
    expect(leaseOf(leases, 's1', '1', 3000)).toBeUndefined();
    expect(leaseOf(leases, 's2', '1', 1000)).toBeUndefined();
  });
  it('numbers slides and detects editing', () => {
    expect(slideNumber([{ id: 'a' }, { id: 'b' }], 'b')).toBe(2);
    expect(slideNumber([{ id: 'a' }], 'x')).toBe(0);
    expect(slideNumber([{ id: 'a' }])).toBe(0);
    expect(isEditing(0, 1000)).toBe(false);
    expect(isEditing(1000, 5000)).toBe(true);
    expect(isEditing(1000, 20000)).toBe(false);
  });
});

describe('api for collaborative saves', () => {
  it('sends PATCH and keeps the error body', async () => {
    let method = '';
    const a = new Api(async (_u, init) => {
      method = init!.method!;
      return new Response(JSON.stringify({ error: { code: 'conflict', message: 'x' }, conflicts: [1] }), { status: 409, headers: { 'Content-Type': 'application/json' } });
    });
    const err = (await a.patch('/p', { revision: 1 }).catch((e) => e)) as ApiError;
    expect(method).toBe('PATCH');
    expect(err).toBeInstanceOf(ApiError);
    expect(err.code).toBe('conflict');
    expect((err.data as { conflicts: number[] }).conflicts).toEqual([1]);
  });
});
