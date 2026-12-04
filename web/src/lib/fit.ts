// Fit-to-space for the slide stage: the content area of a slide (results,
// walls, a content slide's text) gets the space between the title and the
// footer and must never draw over them, at any screen size or big-screen
// zoom. Lists (the open-text and Q&A walls) first drop their last items —
// the oldest answers, the least upvoted questions — and say how many are
// not shown; whatever still does not fit is scaled down with CSS zoom, so
// text reflows at a smaller size instead of overflowing. Below the
// smallest zoom the rest is clipped at the bottom.
//
// The measuring is separated from the DOM (FitTarget) so it can be tested.

/** The smallest zoom fit-to-space applies (smaller text is unreadable). */
export const MIN_FIT_ZOOM = 0.2;

/** Measurements in the box's own CSS pixels (at its current zoom). */
export interface FitBox {
  /** Height of the content. */
  content: number;
  /** Height available (clientHeight). */
  avail: number;
}

/** What fit-to-space does to one box; the DOM version is in fitAction. */
export interface FitTarget {
  /** Number of list items that may be dropped (0: not a list). */
  items(): number;
  /** Shows the first n items and hides the rest. */
  showItems(n: number): void;
  setZoom(z: number): void;
  measure(): FitBox;
}

/** Tolerance in pixels: sub-pixel rounding is not an overflow. */
const SLACK = 1;

export const overflows = (b: FitBox): boolean => b.content > b.avail + SLACK;

/**
 * The zoom at which content measured at zoom `current` should fit: the box's
 * visual height is avail × current, the content needs content × z. Rounded
 * down to 1/100 and kept within [min, 1].
 */
export function fitZoom(current: number, b: FitBox, min = MIN_FIT_ZOOM): number {
  if (!(b.content > 0) || !(b.avail > 0) || !(current > 0)) return 1;
  const z = Math.floor(((current * b.avail) / b.content) * 100) / 100;
  return Math.min(1, Math.max(min, z));
}

/**
 * The largest n in [lo, total] for which fits(n) holds, assuming that fewer
 * items never need more space (binary search). lo when nothing fits.
 */
export function largestFitting(total: number, fits: (n: number) => boolean, lo = 1): number {
  lo = Math.max(0, Math.min(lo, total));
  if (fits(total)) return total;
  let a = lo;
  let b = total - 1;
  let best = lo;
  while (a <= b) {
    const mid = (a + b) >> 1;
    if (fits(mid)) {
      best = mid;
      a = mid + 1;
    } else b = mid - 1;
  }
  return best;
}

export interface FitResult {
  /** Items shown (equal to the number of items when nothing was dropped). */
  shown: number;
  /** Items dropped. */
  hidden: number;
  zoom: number;
}

/**
 * Fits the content of a box: all items and zoom 1 when it fits; otherwise
 * as many leading items as fit (at least minItems), then the largest zoom
 * (down to minZoom) at which the rest fits.
 */
export function fitBox(t: FitTarget, opts: { minItems?: number; minZoom?: number } = {}): FitResult {
  const minZoom = opts.minZoom ?? MIN_FIT_ZOOM;
  const total = t.items();
  t.setZoom(1);
  t.showItems(total);
  let shown = total;
  if (total > 0 && overflows(t.measure())) {
    shown = largestFitting(total, (n) => {
      t.showItems(n);
      return !overflows(t.measure());
    }, Math.min(total, opts.minItems ?? 1));
    t.showItems(shown);
  }
  let zoom = 1;
  let b = t.measure();
  // Reflowing text changes the content height with the zoom, so a few rounds.
  for (let i = 0; i < 8 && overflows(b) && zoom > minZoom; i++) {
    const next = fitZoom(zoom, b, minZoom);
    zoom = next < zoom ? next : Math.max(minZoom, Math.round((zoom - 0.02) * 100) / 100);
    t.setZoom(zoom);
    b = t.measure();
  }
  return { shown, hidden: total - shown, zoom };
}

export interface FitOptions {
  /** Selector of the items that may be dropped (direct children of a list). */
  items?: string;
  /** At least this many items stay (default 1). */
  minItems?: number;
  minZoom?: number;
  /** Called with the number of dropped items after each fit. */
  onhidden?: (n: number) => void;
  /** Changes (e.g. the slide id) that start over from zoom 1. */
  key?: unknown;
  /** Off: no zoom, nothing dropped. */
  disabled?: boolean;
}

/** The DOM side of a box: CSS zoom on the box, display: none on dropped items. */
export function domTarget(node: HTMLElement, selector?: string): FitTarget {
  const list = () => (selector ? Array.from(node.querySelectorAll<HTMLElement>(selector)) : []);
  return {
    items: () => list().length,
    showItems(n) {
      list().forEach((el, i) => {
        if (i < n) {
          if (el.dataset.fitHidden !== undefined) {
            el.style.removeProperty('display');
            delete el.dataset.fitHidden;
          }
        } else if (el.dataset.fitHidden === undefined) {
          el.style.setProperty('display', 'none');
          el.dataset.fitHidden = '';
        }
      });
    },
    setZoom(z) {
      if (z >= 1) node.style.removeProperty('zoom');
      else node.style.setProperty('zoom', String(z));
    },
    measure: () => measureBox(node),
  };
}

/**
 * The height of the box's in-flow children with their margins, and the
 * height available, both in the box's own CSS pixels. Not scrollHeight:
 * that also counts absolutely positioned descendants such as the
 * screen-reader-only result tables, which take no space on the screen.
 */
export function measureBox(node: HTMLElement): FitBox {
  const avail = node.clientHeight;
  const outer = node.getBoundingClientRect().height;
  // Visual pixels per own pixel (CSS zoom on the box and its ancestors).
  const k = avail > 0 && outer > 0 ? outer / avail : 1;
  let top = Infinity;
  let bottom = -Infinity;
  for (const c of Array.from(node.children) as HTMLElement[]) {
    const cs = getComputedStyle(c);
    if (cs.display === 'none' || cs.position === 'absolute' || cs.position === 'fixed') continue;
    const r = c.getBoundingClientRect();
    top = Math.min(top, r.top - (parseFloat(cs.marginTop) || 0) * k);
    bottom = Math.max(bottom, r.bottom + (parseFloat(cs.marginBottom) || 0) * k);
  }
  return { content: bottom > top ? (bottom - top) / k : 0, avail };
}

/**
 * Svelte action: keeps the box's content within the box (see above). The
 * box must get its height from its parent and clip its overflow; it refits
 * when its size, its content or the images in it change.
 */
export function fit(node: HTMLElement, initial: FitOptions = {}) {
  let opts = initial;
  let frame = 0;
  let lastHidden = -1;
  const run = () => {
    frame = 0;
    if (!node.isConnected) return;
    const t = domTarget(node, opts.items);
    if (opts.disabled) {
      t.setZoom(1);
      t.showItems(t.items());
      return;
    }
    const r = fitBox(t, { minItems: opts.minItems, minZoom: opts.minZoom });
    node.dataset.fitZoom = String(r.zoom);
    if (r.hidden !== lastHidden) {
      lastHidden = r.hidden;
      opts.onhidden?.(r.hidden);
    }
  };
  const schedule = () => {
    if (!frame) frame = requestAnimationFrame(run);
  };
  const ro = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(schedule) : null;
  const observeChildren = () => {
    if (!ro) return;
    ro.disconnect();
    ro.observe(node);
    for (const c of Array.from(node.children)) ro.observe(c);
  };
  const mo = typeof MutationObserver !== 'undefined'
    ? new MutationObserver(() => {
        observeChildren();
        schedule();
      })
    : null;
  mo?.observe(node, { childList: true, subtree: true, characterData: true });
  observeChildren();
  node.addEventListener('load', schedule, true);
  schedule();
  return {
    update(next: FitOptions) {
      const changed = next.key !== opts.key || next.disabled !== opts.disabled || next.items !== opts.items;
      opts = next;
      if (changed) schedule();
    },
    destroy() {
      if (frame) cancelAnimationFrame(frame);
      ro?.disconnect();
      mo?.disconnect();
      node.removeEventListener('load', schedule, true);
    },
  };
}
