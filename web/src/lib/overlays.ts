// Overlay controls on the big screen and the embedded view: full screen and
// zoom (bottom left), the sound controls (bottom right) and the progress
// meter (bottom centre) are fixed to the bottom edge of the window, on top
// of the slide stage. The stage keeps a band at its bottom free for them
// (the CSS variable --ctl-reserve), so they never cover a chart's axis
// labels or any other slide content. The controls keep their place (and
// the band its height) while they are faded out, so the slide does not
// jump when the mouse moves.
//
// The measuring is separated from the DOM so it can be tested.

/** A control's box, in the same coordinates as the bottom edge. */
export interface ControlBox {
  top: number;
  height: number;
}

/** Space in pixels between the reserved band and the slide content. */
export const RESERVE_GAP = 8;

/** The controls of a screen root (its direct children). */
export const OVERLAY_CONTROLS = ':scope > .tools, :scope > .snd, :scope > .smeter';

/**
 * Height in whole pixels to keep free at the bottom of a root whose bottom
 * edge is at `bottom`: from the top of the highest control to the bottom
 * edge, plus a gap. 0 without (visible) controls.
 */
export function controlsReserve(boxes: ControlBox[], bottom: number, gap = RESERVE_GAP): number {
  let r = 0;
  for (const b of boxes) {
    if (!(b.height > 0) || !(b.top < bottom)) continue;
    r = Math.max(r, bottom - b.top);
  }
  return r > 0 ? Math.ceil(r + gap) : 0;
}

/** The `style` value carrying a reserve. */
export const reserveStyle = (px: number): string => `--ctl-reserve: ${Math.max(0, Math.ceil(px) || 0)}px`;

/**
 * Svelte action for a screen root: measures its overlay controls (direct
 * children matching OVERLAY_CONTROLS) whenever they change size, appear or
 * disappear, or the root is resized (with the window), and reports the
 * reserve. The root puts it in its style with reserveStyle (an action must
 * not write the style itself: the root's own style attribute would
 * overwrite it).
 */
export function reserveControls(node: HTMLElement, onchange: (px: number) => void) {
  let report = onchange;
  let last = -1;
  let frame = 0;
  const run = () => {
    frame = 0;
    if (!node.isConnected) return;
    const els = Array.from(node.querySelectorAll<HTMLElement>(OVERLAY_CONTROLS));
    const r = controlsReserve(
      els.map((e) => e.getBoundingClientRect()),
      node.getBoundingClientRect().bottom,
    );
    if (r !== last) {
      last = r;
      report(r);
    }
  };
  const schedule = () => {
    if (!frame) frame = requestAnimationFrame(run);
  };
  const ro = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(schedule) : null;
  const observe = () => {
    if (!ro) return;
    ro.disconnect();
    ro.observe(node);
    for (const e of Array.from(node.querySelectorAll(OVERLAY_CONTROLS))) ro.observe(e);
  };
  const mo = typeof MutationObserver !== 'undefined'
    ? new MutationObserver(() => {
        observe();
        schedule();
      })
    : null;
  mo?.observe(node, { childList: true });
  observe();
  schedule();
  return {
    update(next: (px: number) => void) {
      report = next;
    },
    destroy() {
      if (frame) cancelAnimationFrame(frame);
      ro?.disconnect();
      mo?.disconnect();
    },
  };
}
