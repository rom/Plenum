// Collaborative editing on the client: slide-level patches, merging other
// editors' saved changes into the local copy, conflict resolution and
// presence helpers. Pure functions, so they are unit-tested; the editor
// view wires them to the API and the presence stream.
//
// The local copy is based on a server version (`Base`): for each part of
// the document (the settings part, every slide, the slide order) it keeps
// the JSON it was based on and the stamp revision the server gave that
// part. A save sends only the parts that differ from the base, each with
// its base revision; the server merges them (internal/collab).

import type { Settings, Slide } from './types';

export interface Stamp {
  rev: number;
  by?: string;
}

export interface CollabMeta {
  slides?: Record<string, Stamp>;
  settings: Stamp;
  order: Stamp;
}

/** The editable part of a presentation. */
export interface Doc {
  title: string;
  settings: Settings;
  archived: boolean;
  slides: Slide[];
}

/** A document as the server returns it (with revision and stamps). */
export interface ServerDoc extends Doc {
  revision?: number;
  collab?: CollabMeta;
}

export interface BasePart {
  json: string;
  rev: number;
}

export interface Base {
  revision: number;
  settings: BasePart;
  slides: Map<string, BasePart>;
  order: { ids: string[]; rev: number };
}

export interface Patch {
  revision: number;
  settings?: { base: number; title: string; settings: Settings; archived: boolean };
  slides?: { base: number; slide: Slide }[];
  deleted?: { id: string; base: number }[];
  order?: { base: number; ids: string[] };
}

export type ConflictReason = 'edited' | 'deleted' | 'edited_deleted';

export interface Conflict {
  kind: 'slide' | 'settings';
  slide_id?: string;
  reason: ConflictReason;
  by?: string;
  by_name?: string;
  rev: number;
  theirs?: Slide | null;
}

/** JSON with sorted keys and without undefined values, so equal content
 *  compares equal whatever the key order. */
export function canon(v: unknown): string {
  return JSON.stringify(sortKeys(v));
}

function sortKeys(v: unknown): unknown {
  if (Array.isArray(v)) return v.map(sortKeys);
  if (v && typeof v === 'object') {
    const out: Record<string, unknown> = {};
    for (const k of Object.keys(v as object).sort()) {
      const x = (v as Record<string, unknown>)[k];
      if (x !== undefined) out[k] = sortKeys(x);
    }
    return out;
  }
  return v;
}

export function settingsJSON(d: Doc): string {
  return canon({ title: d.title, settings: d.settings, archived: !!d.archived });
}

const ids = (slides: Slide[]) => slides.map((s) => s.id);

function sameIDs(a: string[], b: string[]): boolean {
  return a.length === b.length && a.every((x, i) => x === b[i]);
}

const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v)) as T;

/** The base of a document fresh from the server. */
export function baseFrom(d: ServerDoc): Base {
  const meta = d.collab;
  const slides = new Map<string, BasePart>();
  for (const s of d.slides) slides.set(s.id, { json: canon(s), rev: meta?.slides?.[s.id]?.rev ?? 0 });
  return {
    revision: d.revision ?? 0,
    settings: { json: settingsJSON(d), rev: meta?.settings?.rev ?? 0 },
    slides,
    order: { ids: ids(d.slides), rev: meta?.order?.rev ?? 0 },
  };
}

/** The base after sending `sent`: the old revisions with the sent content
 *  (used to merge the save's answer into what was typed meanwhile). */
export function sentBase(prev: Base, sent: Doc): Base {
  const slides = new Map<string, BasePart>();
  for (const s of sent.slides) slides.set(s.id, { json: canon(s), rev: prev.slides.get(s.id)?.rev ?? 0 });
  // Slides deleted locally stay in the base so a merge can tell "I
  // deleted it" from "somebody added it".
  for (const [id, part] of prev.slides) if (!slides.has(id)) slides.set(id, part);
  return { revision: prev.revision, settings: { json: settingsJSON(sent), rev: prev.settings.rev }, slides, order: { ids: ids(sent.slides), rev: prev.order.rev } };
}

/** What the local document changed relative to its base. */
export function makePatch(base: Base, local: Doc): Patch {
  const p: Patch = { revision: base.revision };
  if (settingsJSON(local) !== base.settings.json) {
    p.settings = { base: base.settings.rev, title: local.title, settings: clone(local.settings), archived: !!local.archived };
  }
  const present = new Set<string>();
  const changed: { base: number; slide: Slide }[] = [];
  for (const s of local.slides) {
    present.add(s.id);
    const b = base.slides.get(s.id);
    if (!b) changed.push({ base: 0, slide: clone(s) });
    else if (canon(s) !== b.json) changed.push({ base: b.rev, slide: clone(s) });
  }
  if (changed.length) p.slides = changed;
  const deleted = [...base.slides].filter(([id]) => !present.has(id)).map(([id, b]) => ({ id, base: b.rev }));
  if (deleted.length) p.deleted = deleted;
  const localIDs = ids(local.slides);
  if (!sameIDs(localIDs, base.order.ids)) p.order = { base: base.order.rev, ids: localIDs };
  return p;
}

/** True when the patch changes nothing. */
export function isEmpty(p: Patch): boolean {
  return !p.settings && !p.slides && !p.deleted && !p.order;
}

/** Slide ids whose local content differs from the base (dirty slides). */
export function dirtySlides(base: Base, local: Doc): Set<string> {
  const out = new Set<string>();
  for (const s of local.slides) {
    const b = base.slides.get(s.id);
    if (!b || canon(s) !== b.json) out.add(s.id);
  }
  return out;
}

export interface Rebased {
  doc: Doc;
  base: Base;
  /** Parts changed both locally and remotely (a save will conflict). */
  clashes: string[];
}

/** Inserts `id` into `list` after the nearest predecessor it had in `ref`. */
function insertAfterPredecessor(list: string[], id: string, ref: string[]) {
  const at = ref.indexOf(id);
  for (let j = at - 1; j >= 0; j--) {
    const k = list.indexOf(ref[j]);
    if (k >= 0) {
      list.splice(k + 1, 0, id);
      return;
    }
  }
  list.unshift(id);
}

/**
 * Merges a newer server document into the local one. Parts the local copy
 * did not change (relative to `base`) take the server's version; parts it
 * changed keep the local version. Their base moves to the server's version
 * when the server did not change them either, and stays put when it did,
 * so the next save reports the conflict. `pinned` maps part keys ("settings"
 * or a slide id) to a base to use regardless (conflict resolution).
 */
export function rebase(base: Base, local: Doc, remote: ServerDoc, pinned: Map<string, BasePart | null> = new Map()): Rebased {
  const rb = baseFrom(remote);
  const clashes: string[] = [];
  const out: Doc = { title: local.title, settings: local.settings, archived: local.archived, slides: [] };
  const nb: Base = { revision: rb.revision, settings: rb.settings, slides: new Map(), order: rb.order };

  // Settings.
  const localSet = settingsJSON(local);
  if (pinned.has('settings')) {
    nb.settings = pinned.get('settings') ?? rb.settings;
  } else if (localSet === base.settings.json || localSet === rb.settings.json) {
    out.title = remote.title;
    out.settings = clone(remote.settings);
    out.archived = remote.archived;
  } else if (rb.settings.json !== base.settings.json) {
    nb.settings = base.settings;
    clashes.push('settings');
  }

  // Slides.
  const remoteByID = new Map(remote.slides.map((s) => [s.id, s]));
  const localByID = new Map(local.slides.map((s) => [s.id, s]));
  const keep = new Map<string, Slide>();
  for (const s of local.slides) {
    const b = base.slides.get(s.id);
    const r = remoteByID.get(s.id);
    const rpart = rb.slides.get(s.id);
    const dirty = !b || canon(s) !== b.json;
    if (pinned.has(s.id)) {
      keep.set(s.id, s);
      const pin = pinned.get(s.id);
      if (pin) nb.slides.set(s.id, pin);
      continue;
    }
    if (!b) {
      // Added locally (not saved yet), or saved and now on the server.
      keep.set(s.id, r && rpart?.json === canon(s) ? clone(r) : s);
      if (r && rpart?.json === canon(s)) nb.slides.set(s.id, rpart);
      continue;
    }
    if (!r) {
      // Deleted remotely: drop it unless edited locally.
      if (dirty) {
        keep.set(s.id, s);
        nb.slides.set(s.id, b);
        clashes.push(s.id);
      }
      continue;
    }
    if (!dirty || canon(s) === rpart!.json) {
      keep.set(s.id, clone(r));
      nb.slides.set(s.id, rpart!);
    } else {
      keep.set(s.id, s);
      if (rpart!.json === b.json) nb.slides.set(s.id, rpart!);
      else {
        nb.slides.set(s.id, b);
        clashes.push(s.id);
      }
    }
  }
  // Slides deleted locally but still on the server.
  for (const [id, b] of base.slides) {
    if (localByID.has(id) || !remoteByID.has(id)) continue;
    if (pinned.has(id)) {
      const pin = pinned.get(id);
      if (pin) nb.slides.set(id, pin);
      continue;
    }
    if (rb.slides.get(id)!.json !== b.json) clashes.push(id);
    nb.slides.set(id, b);
  }
  // Slides added remotely.
  const added: string[] = [];
  for (const s of remote.slides) {
    if (!localByID.has(s.id) && !base.slides.has(s.id) && !pinned.has(s.id)) {
      keep.set(s.id, clone(s));
      nb.slides.set(s.id, rb.slides.get(s.id)!);
      added.push(s.id);
    }
  }

  // Order: the server's unless the local order changed.
  const localIDs = ids(local.slides);
  let order: string[];
  if (sameIDs(localIDs, base.order.ids)) {
    order = ids(remote.slides).filter((id) => keep.has(id));
    for (const id of localIDs) if (keep.has(id) && !order.includes(id)) insertAfterPredecessor(order, id, localIDs);
  } else {
    order = localIDs.filter((id) => keep.has(id));
    for (const id of added) insertAfterPredecessor(order, id, ids(remote.slides));
  }
  out.slides = order.map((id) => keep.get(id)!);
  return { doc: out, base: nb, clashes };
}

/** Pins for resolving a conflict: both choices base the part on the
 *  server's current version, so the next save either re-applies mine or
 *  finds nothing to send. */
export function conflictPin(c: Conflict, remote: ServerDoc): [string, BasePart | null] {
  if (c.kind === 'settings') return ['settings', { json: settingsJSON(remote), rev: c.rev }];
  const id = c.slide_id ?? '';
  const theirs = remote.slides.find((s) => s.id === id);
  // Deleted by them: no base, so "keep mine" re-adds the slide.
  if (!theirs) return [id, null];
  return [id, { json: canon(theirs), rev: c.rev }];
}

/** Applies "take theirs" for a conflict to a local document. */
export function takeTheirs(local: Doc, c: Conflict, remote: ServerDoc): Doc {
  const out: Doc = { ...local, slides: [...local.slides] };
  if (c.kind === 'settings') {
    out.title = remote.title;
    out.settings = clone(remote.settings);
    out.archived = remote.archived;
    return out;
  }
  const id = c.slide_id ?? '';
  const theirs = remote.slides.find((s) => s.id === id);
  const at = out.slides.findIndex((s) => s.id === id);
  if (!theirs) {
    if (at >= 0) out.slides.splice(at, 1);
    return out;
  }
  if (at >= 0) out.slides[at] = clone(theirs);
  else {
    const order = out.slides.map((s) => s.id);
    insertAfterPredecessor(order, id, remote.slides.map((s) => s.id));
    const byID = new Map(out.slides.map((s) => [s.id, s]));
    byID.set(id, clone(theirs));
    out.slides = order.map((x) => byID.get(x)!);
  }
  return out;
}

// ---------- presence ----------

export interface Member {
  id: string;
  user_id: string;
  name: string;
  initials: string;
  color: number;
  mode: 'edit' | 'view';
  slide?: string;
  since: number;
}

export interface Lease {
  slide_id: string;
  conn_id: string;
  user_id: string;
  name: string;
  expires: number;
}

export interface Update {
  revision: number;
  by: string;
  by_name: string;
  slides: string[];
  deleted: string[];
  settings: boolean;
  order: boolean;
  at: number;
  /** A slide inserted from the presenter console ("Ask follow-up"). */
  followup?: string;
}

export interface PresenceFrame {
  type: 'presence' | 'hello' | 'ping';
  you?: string;
  mode?: 'edit' | 'view';
  revision?: number;
  members?: Member[];
  leases?: Lease[];
  last?: Update;
}

/** Other people's members (not this connection), one entry per person and
 *  slide. */
export function others(members: Member[], me: string): Member[] {
  return members.filter((m) => m.id !== me);
}

/** The lease on a slide held by somebody else (another tab of mine counts). */
export function leaseOf(leases: Lease[], slideID: string, me: string, now: number): Lease | undefined {
  return leases.find((l) => l.slide_id === slideID && l.conn_id !== me && l.expires > now);
}

/** Who joined and who left between two member lists (names, for the
 *  polite screen-reader announcement). */
export function joinLeave(prev: Member[], next: Member[], me: string): { joined: string[]; left: string[] } {
  const p = new Map(prev.filter((m) => m.id !== me).map((m) => [m.id, m.name]));
  const n = new Map(next.filter((m) => m.id !== me).map((m) => [m.id, m.name]));
  return {
    joined: [...n].filter(([id]) => !p.has(id)).map(([, name]) => name),
    left: [...p].filter(([id]) => !n.has(id)).map(([, name]) => name),
  };
}

/** Slide position (1-based) of a member, or 0 when unknown. */
export function slideNumber(slides: { id: string }[], id?: string): number {
  if (!id) return 0;
  return slides.findIndex((s) => s.id === id) + 1;
}

/** Whether the user is actively editing: a change within `windowMs`. */
export function isEditing(lastEditAt: number, now: number, windowMs = 15000): boolean {
  return lastEditAt > 0 && now - lastEditAt < windowMs;
}

/**
 * The server document to merge into the editor's undo history. A follow-up
 * question the user inserted from the presenter console (and that this
 * copy did not have yet) is left out of the earlier steps, so it becomes
 * an undo step of its own; everything else, including other people's
 * inserts, is merged into every step so undo never reverts their work.
 */
export function historyRemote(remote: ServerDoc, ownFollowUp: string, localIDs: string[]): { remote: ServerDoc; undoable: boolean } {
  const undoable = !!ownFollowUp && !localIDs.includes(ownFollowUp) && remote.slides.some((s) => s.id === ownFollowUp);
  return { remote: undoable ? { ...remote, slides: remote.slides.filter((s) => s.id !== ownFollowUp) } : remote, undoable };
}
