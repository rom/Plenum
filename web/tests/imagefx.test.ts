import { describe, expect, it } from 'vitest';
import {
  FX,
  aspectRatio,
  autoOverlay,
  blurPx,
  clampCrop,
  cropForAspect,
  fxAspect,
  fxFilter,
  fxLayout,
  isIdentity,
  joinRotation,
  luminanceStats,
  moveCrop,
  normalizeFx,
  overlayOf,
  resizeCrop,
  rotateQuarter,
  setCropField,
  shownLuminance,
  splitRotation,
  textContrast,
  type FxLayout,
  type Size,
} from '../src/lib/imagefx';
import { effectiveBackgroundFx } from '../src/lib/background';

const close = (a: number, b: number, eps = 0.02) => Math.abs(a - b) <= eps;

// The screen-space corners of the crop window: the transform turned into
// numbers (rotate, translate and scale about the window's centre).
function corners(l: FxLayout): [number, number][] {
  const cx = l.win.left + l.win.width / 2;
  const cy = l.win.top + l.win.height / 2;
  let m = [1, 0, 0, 1, 0, 0]; // a b c d e f
  const mul = (n: number[]) => {
    const [a, b, c, d, e, f] = m;
    m = [a * n[0] + c * n[1], b * n[0] + d * n[1], a * n[2] + c * n[3], b * n[2] + d * n[3], a * n[4] + c * n[5] + e, b * n[4] + d * n[5] + f];
  };
  for (const [, fn, args] of l.win.transform.matchAll(/(\w+)\(([^)]*)\)/g)) {
    const v = args.split(',').map((x) => parseFloat(x));
    if (fn === 'rotate') {
      const r = (v[0] * Math.PI) / 180;
      mul([Math.cos(r), Math.sin(r), -Math.sin(r), Math.cos(r), 0, 0]);
    } else if (fn === 'translate') mul([1, 0, 0, 1, v[0], v[1]]);
    else if (fn === 'scale') mul([v[0], 0, 0, v[1] ?? v[0], 0, 0]);
  }
  const w = l.win.width / 2;
  const h = l.win.height / 2;
  return [[-w, -h], [w, -h], [w, h], [-w, h]].map(([x, y]) => [cx + m[0] * x + m[2] * y + m[4], cy + m[1] * x + m[3] * y + m[5]]);
}

// Whether a point lies inside the convex quadrilateral q.
function inside(q: [number, number][], [px, py]: [number, number]): boolean {
  let sign = 0;
  for (let i = 0; i < 4; i++) {
    const [x1, y1] = q[i];
    const [x2, y2] = q[(i + 1) % 4];
    // Signed distance from the edge; a point on the edge (0.05 px, rounding) counts as inside.
    const c = ((x2 - x1) * (py - y1) - (y2 - y1) * (px - x1)) / Math.hypot(x2 - x1, y2 - y1);
    if (Math.abs(c) < 0.05) continue;
    if (sign === 0) sign = Math.sign(c);
    else if (Math.sign(c) !== sign) return false;
  }
  return true;
}

describe('picture transforms: canonical form', () => {
  it('drops defaults, clamps and rounds like the server', () => {
    for (const fx of [undefined, null, {}, { zoom: 1 }, { crop: { x: 0, y: 0, w: 1, h: 1 } }, { tint: '#ff0000' }, { rotate: -0.01 }]) {
      expect(normalizeFx(fx)).toBeUndefined();
      expect(isIdentity(fx)).toBe(true);
    }
    expect(
      normalizeFx({ rotate: -180, zoom: 9, x: -2, y: 0.123456, brightness: 300, contrast: -20.4, saturate: -100, blur: 50, tint: '#FFAA00', tint_opacity: 2, overlay: 1, flip_h: true, crop: { x: 0.8, y: -1, w: 0.5, h: 0.01, aspect: '4:3' } }),
    ).toEqual({ rotate: 180, zoom: 5, x: -1, y: 0.1235, brightness: 100, contrast: -20, saturate: -100, blur: 20, tint: '#ffaa00', tint_opacity: 0.9, overlay: 0.95, flip_h: true, crop: { x: 0.5, y: 0, w: 0.5, h: 0.05, aspect: '4:3' } });
    // Not a number, and the overlay outside backgrounds, are dropped.
    expect(normalizeFx({ zoom: NaN, x: Infinity, overlay: 0.4 }, false)).toBeUndefined();
    expect(normalizeFx({ overlay: 0 })).toEqual({ overlay: 0 });
    expect(isIdentity({ flip_v: true })).toBe(false);
  });

  it('splits and joins rotations', () => {
    expect(splitRotation(0)).toEqual({ quarter: 0, fine: 0 });
    expect(splitRotation(100)).toEqual({ quarter: 1, fine: 10 });
    expect(splitRotation(-100)).toEqual({ quarter: 3, fine: -10 });
    expect(splitRotation(180)).toEqual({ quarter: 2, fine: 0 });
    expect(joinRotation(3, -10)).toBe(-100);
    expect(joinRotation(2, 30)).toBe(-150);
    expect(joinRotation(1, 99)).toBe(135);
    expect(rotateQuarter({ rotate: 10 }, 1)).toBe(100);
    expect(rotateQuarter({ rotate: 10 }, -1)).toBe(-80);
    expect(rotateQuarter(undefined, -1)).toBe(-90);
    expect(rotateQuarter({ rotate: 180 }, 1)).toBe(-90);
  });

  it('turns the colour tools and blur into a CSS filter scaled to the place', () => {
    expect(fxFilter(undefined, 1920)).toBe('');
    expect(fxFilter({ flip_h: true }, 1920)).toBe('');
    expect(fxFilter({ brightness: 20, contrast: -50, saturate: -100, blur: 10 }, 1920)).toBe('brightness(1.2) contrast(0.5) saturate(0) blur(10px)');
    // The same blur on a phone-sized place is smaller in pixels.
    expect(fxFilter({ blur: 10 }, 384)).toBe('blur(2px)');
    expect(blurPx({ blur: 4 }, 960)).toBe(2);
  });

  it('follows the background shown', () => {
    const deck = { background_fx: { zoom: 2 } };
    const own = { zoom: 3 };
    expect(effectiveBackgroundFx(deck, undefined)).toBe(deck.background_fx);
    expect(effectiveBackgroundFx(deck, {})).toBe(deck.background_fx);
    expect(effectiveBackgroundFx(deck, { background: 'none', background_fx: own })).toBeUndefined();
    expect(effectiveBackgroundFx(deck, { background: 'bg:x', background_fx: own })).toBe(own);
    expect(effectiveBackgroundFx(null, { background: 'bg:x' })).toBeUndefined();
  });
});

describe('picture transforms: layout', () => {
  const pic: Size = { w: 1920, h: 1080 };
  const screen: Size = { w: 1600, h: 900 };
  const phone: Size = { w: 390, h: 844 };

  it('covers the place without a transform like background-size: cover', () => {
    const l = fxLayout(pic, screen, undefined, 'cover');
    expect(l.win).toEqual({ left: 0, top: 0, width: 1600, height: 900, transform: 'rotate(0deg) translate(0px, 0px) rotate(0deg)' });
    expect(l.img).toEqual({ left: -0, top: -0, width: 1600, height: 900 });
    const p = fxLayout(pic, phone, undefined, 'cover');
    expect(p.win.height).toBeCloseTo(844);
    expect(p.win.width).toBeCloseTo(1500.44, 1);
    expect(p.win.left).toBeCloseTo((390 - 1500.44) / 2, 1);
  });

  it('shows the crop: the window is the crop, the picture moves behind it', () => {
    const l = fxLayout(pic, screen, { crop: { x: 0.25, y: 0.25, w: 0.5, h: 0.5 } }, 'cover');
    expect(l.scale).toBeCloseTo(1600 / 960);
    expect(l.win.width).toBeCloseTo(1600);
    expect(l.img.left).toBeCloseTo(-0.25 * 1920 * l.scale);
    expect(l.img.width).toBeCloseTo(1920 * l.scale);
  });

  it('keeps the place covered when turned, zoomed, moved or blurred, on every screen', () => {
    const cases = [
      { rotate: 90 },
      { rotate: -100, x: 1, y: -1 },
      { rotate: 33, zoom: 2.5, x: -1, y: 1 },
      { rotate: 180, flip_h: true, flip_v: true, crop: { x: 0.1, y: 0.2, w: 0.3, h: 0.7 } },
      { rotate: -45, crop: { x: 0, y: 0, w: 0.2, h: 1 }, blur: 20 },
      { zoom: 5, x: 1, y: 1 },
    ];
    for (const fx of cases) {
      for (const box of [screen, phone, { w: 300, h: 300 }]) {
        const q = corners(fxLayout(pic, box, fx, 'cover'));
        for (const pt of [[0, 0], [box.w, 0], [box.w, box.h], [0, box.h]] as [number, number][]) {
          expect(inside(q, pt), `${JSON.stringify(fx)} on ${box.w}×${box.h}: ${pt}`).toBe(true);
        }
      }
    }
  });

  it('moves the picture to its edges with the position', () => {
    const fx = { zoom: 2 };
    const left = corners(fxLayout(pic, screen, { ...fx, x: -1 }, 'cover'));
    const right = corners(fxLayout(pic, screen, { ...fx, x: 1 }, 'cover'));
    expect(close(left[0][0], 0)).toBe(true); // the picture's left edge on the screen's
    expect(close(right[1][0], screen.w)).toBe(true);
    const top = corners(fxLayout(pic, screen, { ...fx, y: -1 }, 'cover'));
    expect(close(top[0][1], 0)).toBe(true);
  });

  it('mirrors and turns the crop about its centre', () => {
    const l = fxLayout(pic, screen, { rotate: 90, flip_h: true }, 'cover');
    expect(l.win.transform).toBe('rotate(0deg) translate(0px, 0px) rotate(90deg) scale(-1, 1)');
    // Turned a quarter, the picture's height covers the screen's width.
    expect(l.win.height).toBeCloseTo(1600);
  });

  it('contains a slide picture whole, also turned', () => {
    const l = fxLayout({ w: 100, h: 100 }, { w: 200, h: 100 }, undefined, 'contain');
    expect(l.win).toMatchObject({ left: 50, top: 0, width: 100, height: 100 });
    const q = corners(fxLayout({ w: 400, h: 200 }, { w: 300, h: 300 }, { rotate: 30 }, 'contain'));
    for (const [x, y] of q) {
      expect(x).toBeGreaterThanOrEqual(-0.01);
      expect(x).toBeLessThanOrEqual(300.01);
      expect(y).toBeGreaterThanOrEqual(-0.01);
      expect(y).toBeLessThanOrEqual(300.01);
    }
    // Zoomed in, the position moves within the overflow, with flips.
    const z = fxLayout({ w: 100, h: 100 }, { w: 100, h: 100 }, { zoom: 2, x: 1, flip_v: true }, 'contain');
    expect(z.win.transform).toBe('translate(-50px, 0px) rotate(0deg) rotate(0deg) scale(1, -1)');
  });

  it('gives the shape of the transformed picture', () => {
    expect(fxAspect({ w: 1600, h: 900 }, undefined)).toBeCloseTo(16 / 9);
    expect(fxAspect({ w: 1600, h: 900 }, { rotate: 90 })).toBeCloseTo(9 / 16);
    expect(fxAspect({ w: 1000, h: 1000 }, { crop: { x: 0, y: 0, w: 0.5, h: 1 } })).toBeCloseTo(0.5);
    expect(fxAspect({ w: 100, h: 100 }, { rotate: 45 })).toBeCloseTo(1);
  });
});

describe('picture transforms: crop', () => {
  const pic: Size = { w: 2000, h: 1000 };

  it('keeps a crop inside the picture', () => {
    expect(clampCrop({ x: -0.2, y: 0.9, w: 2, h: 0.5 })).toEqual({ x: 0, y: 0.5, w: 1, h: 0.5 });
    expect(clampCrop({ x: 0.5, y: 0.5, w: 0, h: 0, aspect: '3:2' as never })).toEqual({ x: 0.5, y: 0.5, w: 0.05, h: 0.05 });
    expect(moveCrop({ x: 0.1, y: 0.1, w: 0.5, h: 0.5 }, 1, -1)).toEqual({ x: 0.5, y: 0, w: 0.5, h: 0.5 });
  });

  it('finds the largest crop of a shape', () => {
    expect(aspectRatio('16:9')).toBeCloseTo(16 / 9);
    const sq = cropForAspect(pic, '1:1');
    expect(sq).toEqual({ x: 0.25, y: 0, w: 0.5, h: 1, aspect: '1:1' });
    expect((sq.w * pic.w) / (sq.h * pic.h)).toBeCloseTo(1);
    const wide = cropForAspect({ w: 1000, h: 1000 }, '16:9');
    expect(wide.w).toBe(1);
    expect(wide.h).toBeCloseTo(0.5625);
    // Centred on the current crop, kept inside.
    expect(cropForAspect(pic, '4:3', { x: 0.8, y: 0, w: 0.2, h: 1 }).x).toBeCloseTo(1 - (4 / 3) * 0.5);
    expect(cropForAspect(pic, undefined, { x: 0.1, y: 0.2, w: 0.3, h: 0.4, aspect: '1:1' })).toEqual({ x: 0.1, y: 0.2, w: 0.3, h: 0.4 });
  });

  it('resizes from a corner, keeping the shape when one is chosen', () => {
    const free = resizeCrop({ x: 0.2, y: 0.2, w: 0.4, h: 0.4 }, 'se', 0.1, -0.1, pic);
    expect(free).toEqual({ x: 0.2, y: 0.2, w: 0.5, h: 0.3 });
    const nw = resizeCrop({ x: 0.2, y: 0.2, w: 0.4, h: 0.4 }, 'nw', -0.5, 0.39, pic);
    expect(nw).toEqual({ x: 0, y: 0.55, w: 0.6, h: 0.05 });
    const sq = resizeCrop({ x: 0.25, y: 0, w: 0.5, h: 1, aspect: '1:1' }, 'sw', 0.1, 0, pic);
    expect((sq.w * pic.w) / (sq.h * pic.h)).toBeCloseTo(1);
    expect(sq.x + sq.w).toBeCloseTo(0.75);
    // Growing past the picture stops at its edge, still square.
    const big = resizeCrop({ x: 0, y: 0.5, w: 0.2, h: 0.4, aspect: '1:1' }, 'ne', 0.5, -0.5, pic);
    expect((big.w * pic.w) / (big.h * pic.h)).toBeCloseTo(1);
    expect(big.y).toBeGreaterThanOrEqual(0);
    const tiny = resizeCrop({ x: 0, y: 0, w: 0.2, h: 0.4, aspect: '1:1' }, 'se', -0.5, 0, pic);
    // The smallest square: 5 % of the wide picture's width, 100 pixels each way.
    expect(tiny).toEqual({ x: 0, y: 0, w: 0.05, h: 0.1, aspect: '1:1' });
  });

  it('takes numeric fields in percent', () => {
    expect(setCropField({ x: 0, y: 0, w: 1, h: 1 }, 'w', 50, pic)).toEqual({ x: 0, y: 0, w: 0.5, h: 1 });
    expect(setCropField({ x: 0, y: 0, w: 0.5, h: 1 }, 'x', 80, pic)).toEqual({ x: 0.5, y: 0, w: 0.5, h: 1 });
    const sq = setCropField({ x: 0, y: 0, w: 0.5, h: 1, aspect: '1:1' }, 'w', 25, pic);
    expect(sq).toEqual({ x: 0, y: 0, w: 0.25, h: 0.5, aspect: '1:1' });
    expect(setCropField({ x: 0, y: 0, w: 0.5, h: 1, aspect: '1:1' }, 'h', 100, { w: 1000, h: 2000 })).toEqual({ x: 0, y: 0, w: 1, h: 0.5, aspect: '1:1' });
    expect(setCropField({ x: 0, y: 0, w: 0.5, h: 1, aspect: '1:1' }, 'w', 100, pic).h).toBe(1);
    expect(setCropField({ x: 0, y: 0, w: 1, h: 1 }, 'h', NaN, pic).h).toBe(0.05);
  });
});

describe('picture transforms: readability', () => {
  const dark = { bg: '#0b1020', text: '#ffffff' };
  const light = { bg: '#ffffff', text: '#111111' };
  const busy = { lo: 0.02, hi: 0.85 };

  it('measures the lowest text contrast on the picture', () => {
    expect(textContrast(dark, { lo: 0, hi: 0 }, undefined, 0)).toBeCloseTo(21, 0);
    expect(textContrast(dark, busy, undefined, 0)).toBeLessThan(1.5);
    expect(textContrast(dark, busy, undefined, 0.9)).toBeGreaterThan(4.5);
    // Darkening the picture helps white text.
    expect(textContrast(dark, busy, { brightness: -60 }, 0.3)).toBeGreaterThan(textContrast(dark, busy, undefined, 0.3));
    // A dark tint too.
    expect(textContrast(dark, busy, { tint: '#000000', tint_opacity: 0.6 }, 0.3)).toBeGreaterThan(textContrast(dark, busy, undefined, 0.3));
    expect(shownLuminance(0.5, { contrast: 100 }, 0, 0)).toBeGreaterThan(0.5);
  });

  it('chooses the lightest overlay that reaches 4.5:1', () => {
    for (const colours of [dark, light]) {
      const a = autoOverlay(colours, busy, undefined);
      expect(textContrast(colours, busy, undefined, a)).toBeGreaterThanOrEqual(FX.targetContrast);
      expect(textContrast(colours, busy, undefined, a - 0.01)).toBeLessThan(FX.targetContrast);
    }
    // A dark picture under white text needs only the minimum.
    expect(autoOverlay(dark, { lo: 0.001, hi: 0.05 }, undefined)).toBe(0.15);
    // Unknown pictures and themes get the classic overlay.
    expect(autoOverlay(undefined, busy, undefined)).toBe(FX.defaultOverlay);
    expect(autoOverlay(dark, undefined, undefined)).toBe(FX.defaultOverlay);
    // Impossible: grey text on a mid-grey theme.
    expect(autoOverlay({ bg: '#777777', text: '#888888' }, busy, undefined)).toBe(FX.overlayMax);
    expect(overlayOf({ overlay: 0.3 }, dark, busy)).toBe(0.3);
    expect(overlayOf(undefined, dark, busy)).toBe(autoOverlay(dark, busy, undefined));
  });

  it('measures the brightness of pixels like the generator', () => {
    const px: number[] = [];
    for (let i = 0; i < 100; i++) px.push(i * 2.55, i * 2.55, i * 2.55, 255);
    px.push(255, 255, 255, 0); // transparent: skipped
    const s = luminanceStats(px)!;
    expect(s.lo).toBeCloseTo(0.0033, 3);
    expect(s.hi).toBeGreaterThan(0.8);
    expect(luminanceStats([0, 0, 0, 0])).toBeUndefined();
  });
});
