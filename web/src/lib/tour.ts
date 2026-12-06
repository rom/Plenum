import { pickStorage, Store } from './storage';

// The welcome tour for people new to Plenum: which steps a user sees,
// when it starts, and where its step card goes next to the highlighted
// part of the page. The component is components/Tour.svelte.

/** One step: a title and text, and optionally the element it points at. */
export interface TourStep {
  id: string;
  /** Value of the data-tour attribute of the element to highlight. */
  target?: string;
  title: string;
  body: string;
}

/** Key (in sessionStorage) of "close for now": the tour waits for the next visit. */
export const TOUR_LATER_KEY = 'tour-later';

const any = (perms: readonly string[], ...want: string[]) => want.some((p) => perms.includes(p));

/**
 * The steps for a user with these permissions and role: presenters and
 * administrators meet creating, editing and presenting; analysts the
 * lists they can see and analytics; administrators also Admin.
 */
export function tourSteps(perms: readonly string[], role: string): TourStep[] {
  const s: TourStep[] = [{ id: 'welcome', title: 'tour.welcome.title', body: 'tour.welcome.body' }];
  const creates = perms.includes('presentation.create');
  if (creates) {
    s.push({ id: 'new', target: 'new', title: 'tour.new.title', body: 'tour.new.body' });
    s.push({ id: 'templates', target: 'templates', title: 'tour.templates.title', body: 'tour.templates.body' });
  } else {
    s.push({ id: 'lists', target: 'scope', title: 'tour.lists.title', body: 'tour.lists.body' });
  }
  s.push({ id: 'folders', target: 'folders', title: 'tour.folders.title', body: 'tour.folders.body' });
  if (any(perms, 'presentation.write.own', 'presentation.write.any')) {
    s.push({ id: 'editor', target: 'edit', title: 'tour.editor.title', body: 'tour.editor.body' });
  }
  if (any(perms, 'presentation.present.own', 'presentation.present.any')) {
    s.push({ id: 'present', target: 'present', title: 'tour.present.title', body: 'tour.present.body' });
  }
  if (any(perms, 'results.read.own', 'results.read.any')) {
    s.push({ id: 'results', target: 'results', title: 'tour.results.title', body: role === 'analyst' ? 'tour.results.analystBody' : 'tour.results.body' });
  }
  if (any(perms, 'users.manage', 'users.manage.unit', 'audit.read')) {
    s.push({ id: 'admin', target: 'admin', title: 'tour.admin.title', body: 'tour.admin.body' });
  }
  s.push({ id: 'account', target: 'account', title: 'tour.account.title', body: 'tour.account.body' });
  s.push({ id: 'done', title: 'tour.done.title', body: creates ? 'tour.done.body' : 'tour.done.viewerBody' });
  return s;
}

/** Whether the tour starts on its own: signed in fully, not done, not put off. */
export function tourDue(o: { signedIn: boolean; mfaPending: boolean; tourDone: number; later: boolean }): boolean {
  return o.signedIn && !o.mfaPending && !o.tourDone && !o.later;
}

/** What a key does in the tour; arrows only outside text fields and check boxes. */
export function tourKey(key: string, inField: boolean): 'next' | 'back' | null {
  if (inField) return null;
  if (key === 'ArrowRight' || key === 'PageDown') return 'next';
  if (key === 'ArrowLeft' || key === 'PageUp') return 'back';
  return null;
}

export interface Rect {
  top: number;
  left: number;
  width: number;
  height: number;
}

export interface Placement {
  /** center: no element; dock: a sheet at the bottom (phones, high zoom); float: next to the element. */
  mode: 'center' | 'dock' | 'float';
  top: number;
  left: number;
}

/** Below this width or height (CSS pixels) the card docks at the bottom. */
export const DOCK_WIDTH = 600;
export const DOCK_HEIGHT = 480;

/**
 * Places the step card (size card) next to target in a viewport of size
 * view, keeping a margin to every edge: below the element, else above it,
 * else docked at the bottom. Small viewports (phones, 400 % zoom) always
 * dock, so the card never covers the whole page.
 */
export function placeCard(target: Rect | null, card: { width: number; height: number }, view: { width: number; height: number }, gap = 14, margin = 12): Placement {
  if (!target) return { mode: 'center', top: 0, left: 0 };
  if (view.width < DOCK_WIDTH || view.height < DOCK_HEIGHT) return { mode: 'dock', top: 0, left: 0 };
  const maxLeft = Math.max(margin, view.width - card.width - margin);
  const left = Math.min(maxLeft, Math.max(margin, target.left + target.width / 2 - card.width / 2));
  const below = target.top + target.height + gap;
  if (below + card.height + margin <= view.height) return { mode: 'float', top: below, left };
  const above = target.top - gap - card.height;
  if (above >= margin) return { mode: 'float', top: above, left };
  return { mode: 'dock', top: 0, left: 0 };
}

/** The highlight ring around the element, grown by pad on each side. */
export function ring(r: Rect, pad = 6): Rect {
  return { top: r.top - pad, left: r.left - pad, width: r.width + 2 * pad, height: r.height + 2 * pad };
}

/** Whether an element's box is on screen at all (hidden or empty boxes are skipped). */
export function visibleRect(r: Rect | null | undefined): r is Rect {
  return !!r && r.width > 0 && r.height > 0;
}

/** This tab's storage for "close for now" (falls back to memory). */
export const tourSession = new Store(pickStorage(() => sessionStorage));
