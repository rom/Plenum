// Links between presentations (see docs/USAGE.md#links-between-presentations).
//
// A slide can carry buttons that take the live session to another
// presentation, to its start or to one of its slides (by slide id, so
// reordering the target keeps the link). Following a link is two presenter
// requests: the target is entered first (it starts at the linked slide and
// keeps the way back), then the presentation being left hands its audience
// over (it stops, and its phones move on to the target's code). Each
// presentation keeps its own participants and results.

import { ApiError, type Api } from './api';

export interface SlideLink {
  id: string;
  /** Button text; empty shows the target's title. */
  label?: string;
  presentation: string;
  /** Target slide id; empty starts the target from its first slide. */
  slide?: string;
  /** What the target was called when the link was made (shown when it is broken). */
  title?: string;
  slide_title?: string;
}

/** How a presentation was entered: a slide link, the chained next presentation, or one started automatically. */
export type Via = 'link' | 'chain' | 'auto';

/** One step of the way back. */
export interface LinkFrame {
  id: string;
  slide?: string;
  title: string;
  via?: Via;
}

/** Where a presentation's audience went. */
export interface LinkTarget {
  id: string;
  title: string;
  code?: string;
  qr_only?: boolean;
  at: number;
}

/** Participant frames: the session continues in another presentation. */
export interface FollowView {
  code?: string;
  title: string;
  qr_only?: boolean;
}

export type LinkStatus = 'ok' | 'read_only' | 'archived' | 'slide_missing' | 'unavailable';

/** POST /api/v1/links/resolve: what a target is, for the caller. */
export interface LinkInfo {
  presentation: string;
  slide?: string;
  status: LinkStatus;
  title?: string;
  slide_title?: string;
  /** Position of the slide in the target (-1: start, or not found). */
  slide_index: number;
  slides?: number;
}

export interface LinkRef {
  presentation: string;
  slide?: string;
}

/** The server keeps at most this many steps of the way back. */
export const MAX_DEPTH = 16;
/** At most this many links per slide (the server refuses more). */
export const MAX_LINKS = 6;
export const MAX_LABEL = 80;

export const refKey = (r: LinkRef) => r.presentation + '/' + (r.slide ?? '');

/** Every distinct link target of a list of slides, for one resolve request. */
export function linkRefs(slides: { links?: SlideLink[] }[]): LinkRef[] {
  const seen = new Set<string>();
  const out: LinkRef[] = [];
  for (const s of slides) {
    for (const l of s.links ?? []) {
      const r: LinkRef = l.slide ? { presentation: l.presentation, slide: l.slide } : { presentation: l.presentation };
      const k = refKey(r);
      if (!seen.has(k)) {
        seen.add(k);
        out.push(r);
      }
    }
  }
  return out;
}

/** Resolves link targets for the signed-in user, keyed by refKey. */
export async function resolveLinks(api: Api, refs: LinkRef[]): Promise<Map<string, LinkInfo>> {
  const out = new Map<string, LinkInfo>();
  if (!refs.length) return out;
  const r = await api.post<{ links: LinkInfo[] }>('/api/v1/links/resolve', { refs });
  for (const li of r.links ?? []) out.set(refKey(li), li);
  return out;
}

/** A link the presenter cannot follow (gone, unshared, archived, slide removed). */
export function isBroken(info: LinkInfo | undefined): boolean {
  return !!info && info.status !== 'ok' && info.status !== 'read_only';
}

/** A link the presenter can follow now. */
export function canFollow(info: LinkInfo | undefined): boolean {
  return info?.status === 'ok';
}

/** The i18n key explaining why a link cannot be followed ('' when it can, or is not resolved yet). */
export function problemKey(info: LinkInfo | undefined): string {
  if (!info || info.status === 'ok') return '';
  return 'links.status.' + info.status;
}

/** The button text: the label, else the target's current title, else the title it had when linked. */
export function linkLabel(l: SlideLink, info?: LinkInfo): string {
  return l.label?.trim() || info?.title || l.title || '';
}

/** Where a link goes, for screen readers and the editor ("Deep dive, slide 3: Which part?"). */
export function targetText(l: SlideLink, info: LinkInfo | undefined, t: (k: string, p?: Record<string, string | number>) => string): string {
  const title = info?.title || l.title || t('links.unknown');
  if (!l.slide) return t('links.toStart', { title });
  const slide = info?.slide_title ?? l.slide_title ?? '';
  if (info && info.slide_index >= 0) return t('links.toSlide', { title, n: info.slide_index + 1, slide });
  return t('links.toSlideNoIndex', { title, slide: slide || '?' });
}

/** The way back after following a link from `from` (at slide `slide`): the current way back plus this step, newest last. */
export function pushStack(stack: LinkFrame[] | undefined, from: { id: string; slide?: string; title: string }, via: Via): LinkFrame[] {
  const next = [...(stack ?? []), { id: from.id, slide: from.slide, title: from.title, via }];
  return next.slice(-MAX_DEPTH);
}

/** The step back: where to return to and the way back from there. */
export function popStack(stack: LinkFrame[] | undefined): { to: LinkFrame; rest: LinkFrame[] } | null {
  if (!stack?.length) return null;
  return { to: stack[stack.length - 1], rest: stack.slice(0, -1) };
}

/** The participant page for a code (embedded pages stay embedded). */
export function followPath(code: string, path: string): string {
  return (path.startsWith('/embed/') ? '/embed/j/' : '/j/') + encodeURIComponent(code);
}

/** Minimal storage for the follow guard (sessionStorage, see lib/storage.ts). */
export interface KV {
  getItem(k: string): string | null;
  setItem(k: string, v: string): void;
}

/**
 * Phones move on by themselves when a session continues elsewhere. The
 * server's hand-overs never form a loop, but a phone guards anyway: at most
 * `max` automatic moves per `windowMs`; after that the participant taps.
 */
export function followAllowed(kv: KV, now: number, max = 8, windowMs = 60_000): boolean {
  let hops: number[] = [];
  try {
    const v = JSON.parse(kv.getItem('plenum-follow-hops') ?? '[]');
    if (Array.isArray(v)) hops = v.filter((x): x is number => typeof x === 'number' && now - x < windowMs && x <= now);
  } catch {
    hops = [];
  }
  if (hops.length >= max) return false;
  hops.push(now);
  try {
    kv.setItem('plenum-follow-hops', JSON.stringify(hops));
  } catch {
    /* storage full or blocked: allow */
  }
  return true;
}

export interface FollowRequest {
  /** The presentation being left and its current slide. */
  from: { id: string; slide?: string; title: string };
  /** Its way back. */
  stack?: LinkFrame[];
  to: string;
  slide?: string;
  via: Via;
}

/** Follows a link: enters the target, then hands the audience over. Resolves whether the linked slide was found. */
export async function followLink(api: Api, req: FollowRequest): Promise<{ slideFound: boolean }> {
  const base = (id: string) => '/api/v1/presentations/' + encodeURIComponent(id) + '/live/';
  const stack = pushStack(req.stack, req.from, req.via);
  const r = await api.post<{ slide_found: boolean }>(base(req.to) + 'enter', { slide: req.slide ?? '', via: req.via, stack: stack.map(({ id, slide, via }) => ({ id, slide: slide ?? '', via })) });
  await handOver(api, req.from.id, req.to, req.via);
  return { slideFound: r.slide_found };
}

/** Goes back one step: the previous presentation resumes where it was left, the current one hands over to it. */
export async function goBack(api: Api, currentId: string, stack: LinkFrame[] | undefined): Promise<LinkFrame | null> {
  const p = popStack(stack);
  if (!p) return null;
  await api.post('/api/v1/presentations/' + encodeURIComponent(p.to.id) + '/live/enter', {
    slide: p.to.slide ?? '',
    via: 'back',
    stack: p.rest.map(({ id, slide, via }) => ({ id, slide: slide ?? '', via: via ?? 'link' })),
  });
  await handOver(api, currentId, p.to.id, 'back');
  return p.to;
}

async function handOver(api: Api, from: string, to: string, via: string) {
  // The target is running already; a failed hand-over leaves the phones
  // behind, so try it again a few times before giving up.
  for (let i = 1; ; i++) {
    try {
      await api.post('/api/v1/presentations/' + encodeURIComponent(from) + '/live/leave', { to, via });
      return;
    } catch (e) {
      if (!(e instanceof ApiError) || !e.retryable || i >= 3) throw e;
      await new Promise((r) => setTimeout(r, 300 * i));
    }
  }
}

/** A presentation offered in the link picker. */
export interface PickItem {
  id: string;
  title: string;
  slides: number;
  archived?: boolean;
  /** How it is shared with the user (absent: their own). */
  access?: string;
}

const fold = (s: string) => s.normalize('NFKD').replace(/\p{M}/gu, '').toLowerCase();

/** The presentations the picker lists: not the one being edited, not archived, matching every word of the query, own first then by title. */
export function pickable(items: PickItem[], query: string, exclude: string): PickItem[] {
  const words = fold(query).split(/\s+/).filter(Boolean);
  const seen = new Set<string>();
  return items
    .filter((p) => {
      if (p.id === exclude || p.archived || seen.has(p.id)) return false;
      seen.add(p.id);
      const title = fold(p.title);
      return words.every((w) => title.includes(w));
    })
    .sort((a, b) => Number(!!a.access) - Number(!!b.access) || a.title.localeCompare(b.title));
}

/** Whether the user may present a listed presentation (own, editor or co-owner). */
export const mayPresent = (p: PickItem) => !p.access || p.access === 'editor' || p.access === 'co-owner';

/** What the link picker returns. */
export interface Picked {
  presentation: string;
  /** '' for the start of the presentation. */
  slide: string;
  title: string;
  slide_title: string;
}

/**
 * The presentation that follows this one (settings.next): when the
 * presenter passes the last slide or ends the session, the console offers
 * it, or starts it after `delay` seconds.
 */
export interface ChainNext {
  presentation: string;
  /** What it was called when chosen (shown when it is gone). */
  title?: string;
  /** '' (or absent): a button; 'auto': starts after `delay` seconds. */
  start?: '' | 'auto';
  delay?: number;
  /** The chain comes back to this presentation and the editor confirmed it. */
  allow_loop?: boolean;
}

export const MIN_DELAY = 3;
export const MAX_DELAY = 600;
export const DEFAULT_DELAY = 10;
/** Presentations that may start by themselves in a row before the presenter is asked (the server refuses more). */
export const MAX_AUTO_HOPS = 10;

/** A countdown in seconds within the allowed range. */
export function clampDelay(n: number): number {
  if (!Number.isFinite(n)) return DEFAULT_DELAY;
  return Math.min(MAX_DELAY, Math.max(MIN_DELAY, Math.round(n)));
}

/** How many presentations in a row were started automatically, at the end of a way back. */
export function autoHops(stack: LinkFrame[] | undefined): number {
  let n = 0;
  for (let i = (stack?.length ?? 0) - 1; i >= 0 && stack![i].via === 'auto'; i--) n++;
  return n;
}

/** Whether the next presentation may start by itself now. */
export function autoAllowed(next: ChainNext | undefined, stack: LinkFrame[] | undefined): boolean {
  return next?.start === 'auto' && autoHops(stack) < MAX_AUTO_HOPS;
}

/** POST /api/v1/links/chain: whether choosing `to` after `from` leads back to `from`, with the titles on the way. */
export function checkChain(api: Api, from: string, to: string): Promise<{ loop: boolean; path: string[] }> {
  return api.post('/api/v1/links/chain', { from, to });
}
