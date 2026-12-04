// Room for the big screen's overlay controls (lib/overlays.ts): the stage
// keeps a band at the bottom free for full screen, zoom, sound and the
// progress meter. The DOM side is checked in a real browser by
// a11y/run.mjs (overlap check with the corner controls).
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { controlsReserve, OVERLAY_CONTROLS, RESERVE_GAP, reserveControls, reserveStyle } from '../src/lib/overlays';

describe('controlsReserve', () => {
  it('reserves from the highest control to the bottom edge, plus a gap', () => {
    // Full screen and zoom at 1280×720: 54 px high, 16 px above the edge.
    expect(controlsReserve([{ top: 650, height: 54 }], 720)).toBe(70 + RESERVE_GAP);
    // The two-row sound controls are taller and win.
    expect(controlsReserve([{ top: 650, height: 54 }, { top: 610.4, height: 93.6 }], 720, 10)).toBe(120);
  });
  it('rounds up to whole pixels', () => {
    expect(controlsReserve([{ top: 650.5, height: 50 }], 720, 0)).toBe(70);
  });
  it('is 0 without controls or with hidden ones', () => {
    expect(controlsReserve([], 720)).toBe(0);
    expect(controlsReserve([{ top: 0, height: 0 }], 720)).toBe(0);
    expect(controlsReserve([{ top: 800, height: 40 }], 720)).toBe(0);
    expect(controlsReserve([{ top: NaN, height: 40 }], 720)).toBe(0);
  });
});

describe('reserveStyle', () => {
  it('writes the CSS variable in whole, non-negative pixels', () => {
    expect(reserveStyle(78)).toBe('--ctl-reserve: 78px');
    expect(reserveStyle(77.2)).toBe('--ctl-reserve: 78px');
    expect(reserveStyle(-5)).toBe('--ctl-reserve: 0px');
    expect(reserveStyle(NaN)).toBe('--ctl-reserve: 0px');
  });
});

describe('reserveControls', () => {
  // A screen root with fake children; the observers and animation frames
  // are stubbed so each change can be driven by hand.
  let frames: (() => void)[] = [];
  let ros: { cb: () => void; observed: unknown[]; disconnected: boolean }[] = [];
  let mos: { cb: () => void; opts: unknown; disconnected: boolean }[] = [];
  beforeEach(() => {
    frames = [];
    ros = [];
    mos = [];
    vi.stubGlobal('requestAnimationFrame', (f: () => void) => frames.push(f));
    vi.stubGlobal('cancelAnimationFrame', vi.fn());
    vi.stubGlobal('ResizeObserver', class {
      rec: (typeof ros)[number];
      constructor(cb: () => void) {
        this.rec = { cb, observed: [], disconnected: false };
        ros.push(this.rec);
      }
      observe(e: unknown) { this.rec.observed.push(e); }
      disconnect() { this.rec.observed = []; this.rec.disconnected = true; }
    });
    vi.stubGlobal('MutationObserver', class {
      rec: (typeof mos)[number];
      constructor(cb: () => void) {
        this.rec = { cb, opts: null, disconnected: false };
        mos.push(this.rec);
      }
      observe(_n: unknown, opts: unknown) { this.rec.opts = opts; }
      disconnect() { this.rec.disconnected = true; }
    });
  });
  afterEach(() => vi.unstubAllGlobals());
  const flush = () => {
    const f = frames;
    frames = [];
    f.forEach((x) => x());
  };
  function root(controls: { top: number; height: number }[]) {
    const kids = controls.map((b) => ({ getBoundingClientRect: () => b }));
    const node = {
      isConnected: true,
      kids,
      sel: '',
      querySelectorAll(sel: string) { node.sel = sel; return node.kids; },
      getBoundingClientRect: () => ({ bottom: 720 }),
    };
    return node;
  }

  it('reports the reserve once, and again only when it changes', () => {
    const node = root([{ top: 650, height: 54 }]);
    const got: number[] = [];
    const a = reserveControls(node as unknown as HTMLElement, (px) => got.push(px));
    expect(node.sel).toBe(OVERLAY_CONTROLS);
    expect(mos[0].opts).toEqual({ childList: true });
    expect(ros[0].observed).toEqual([node, ...node.kids]);
    flush();
    expect(got).toEqual([78]);
    // A resize with the same result is not reported again.
    ros[0].cb();
    flush();
    expect(got).toEqual([78]);
    // The sound controls appear: observed too, and the reserve grows.
    node.kids.push({ getBoundingClientRect: () => ({ top: 600, height: 104 }) });
    mos[0].cb();
    expect(ros[0].observed).toHaveLength(3);
    flush();
    expect(got).toEqual([78, 128]);
    // A new callback (the component updated) gets later reports.
    const later: number[] = [];
    a.update((px) => later.push(px));
    node.kids = [];
    mos[0].cb();
    flush();
    expect(later).toEqual([0]);
    a.destroy();
    expect(ros[0].disconnected).toBe(true);
    expect(mos[0].disconnected).toBe(true);
  });
  it('schedules one measurement per frame and skips a detached root', () => {
    const node = root([{ top: 650, height: 54 }]);
    const got: number[] = [];
    const a = reserveControls(node as unknown as HTMLElement, (px) => got.push(px));
    ros[0].cb();
    ros[0].cb();
    expect(frames).toHaveLength(1);
    node.isConnected = false;
    flush();
    expect(got).toEqual([]);
    ros[0].cb();
    a.destroy();
    expect(cancelAnimationFrame).toHaveBeenCalled();
  });
  it('works without the observers (older browsers)', () => {
    vi.stubGlobal('ResizeObserver', undefined);
    vi.stubGlobal('MutationObserver', undefined);
    const node = root([{ top: 650, height: 54 }]);
    const got: number[] = [];
    const a = reserveControls(node as unknown as HTMLElement, (px) => got.push(px));
    flush();
    expect(got).toEqual([78]);
    a.destroy();
  });
});
