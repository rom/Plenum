import { describe, expect, it } from 'vitest';
import {
  canRemoveWhite, DEFAULT_LOGO_STYLE, LOGO_GRID, LOGO_POSITIONS, logoCanvasSize, logoPlace, logoShown, logoStyleOf, MAX_LOGO_SIDE, plateColor, removeWhite, withLogo,
  type LogoStyle,
} from '../src/lib/logo';
import { isOverridden, overriddenCount } from '../src/lib/scope';
import type { Slide } from '../src/lib/types';

describe('logo style', () => {
  it('fills in the defaults the way the server does', () => {
    expect(logoStyleOf(undefined)).toEqual(DEFAULT_LOGO_STYLE);
    expect(logoStyleOf({})).toEqual({ position: 'bottom_right', size: 'medium', opacity: 100, plate: 'surface' });
    expect(logoStyleOf({ position: 'nowhere' as never, size: 'xl' as never, plate: 'red' as never, opacity: 0 })).toEqual(DEFAULT_LOGO_STYLE);
    expect(logoStyleOf({ opacity: 3, plate_opacity: 140 })).toEqual({ ...DEFAULT_LOGO_STYLE, opacity: 10, plate_opacity: 100 });
    expect(logoStyleOf({ opacity: 250, plate_opacity: -4 })).toEqual({ ...DEFAULT_LOGO_STYLE, opacity: 100 });
    expect(logoStyleOf({ opacity: 55.4, plate_opacity: 0 })).toEqual({ ...DEFAULT_LOGO_STYLE, opacity: 55 });
    expect(logoStyleOf({ opacity: Number.NaN })).toEqual(DEFAULT_LOGO_STYLE);
    // No plate leaves plate_opacity out, as the server's JSON does.
    expect('plate_opacity' in logoStyleOf({ plate_opacity: 0 })).toBe(false);
  });

  it('changes one value at a time', () => {
    const s = withLogo(undefined, 'position', 'top_left');
    expect(s).toEqual({ ...DEFAULT_LOGO_STYLE, position: 'top_left' });
    expect(withLogo(s, 'plate_opacity', 40)).toEqual({ ...s, plate_opacity: 40 });
    expect(withLogo({ ...s, plate_opacity: 40 }, 'plate_opacity', 0)).toEqual(s);
  });

  it('has eight places in a 3 × 3 grid around the slide', () => {
    expect(LOGO_GRID).toHaveLength(9);
    expect(LOGO_GRID[4]).toBeNull();
    expect(LOGO_POSITIONS).toHaveLength(8);
    expect(logoPlace('top_center')).toEqual({ v: 'top', h: 'center' });
    expect(logoPlace('middle_left')).toEqual({ v: 'middle', h: 'left' });
    expect(logoPlace('bottom_right')).toEqual({ v: 'bottom', h: 'right' });
  });

  it('colours the plate', () => {
    const s = (plate: LogoStyle['plate'], plate_opacity?: number): LogoStyle => ({ ...DEFAULT_LOGO_STYLE, plate, plate_opacity });
    expect(plateColor(s('white'))).toBe('transparent');
    expect(plateColor(s('white', 50))).toBe('rgb(255 255 255 / 50%)');
    expect(plateColor(s('black', 100))).toBe('rgb(0 0 0 / 100%)');
    expect(plateColor(s('surface', 30))).toBe('color-mix(in srgb, var(--surface) 30%, transparent)');
  });

  it('is hidden on slides that say so, except under a screen shown over them', () => {
    expect(logoShown({}, undefined)).toBe(false);
    expect(logoShown({ logo: '/media/a' }, undefined)).toBe(true);
    expect(logoShown({ logo: '/media/a' }, { hide_logo: true })).toBe(false);
    expect(logoShown({ logo: '/media/a' }, { hide_logo: true }, true)).toBe(true);
    const slides = [{ id: 'a', type: 'content', title: '', hide_logo: true }, { id: 'b', type: 'content', title: '' }] as Slide[];
    expect(isOverridden(slides[0], 'logo')).toBe(true);
    expect(overriddenCount(slides, 'logo')).toBe(1);
  });

  it('only processes uploaded pictures', () => {
    expect(canRemoveWhite('/media/abc_D-1')).toBe(true);
    expect(canRemoveWhite('art:logo/x')).toBe(false);
    expect(canRemoveWhite('https://example.org/x.png')).toBe(false);
    expect(canRemoveWhite('/media/../x')).toBe(false);
    expect(canRemoveWhite(undefined)).toBe(false);
  });

  it('scales large pictures down', () => {
    expect(logoCanvasSize(400, 200)).toEqual({ w: 400, h: 200 });
    expect(logoCanvasSize(8192, 1024)).toEqual({ w: MAX_LOGO_SIDE, h: 256 });
    expect(logoCanvasSize(0, 0)).toEqual({ w: 1, h: 1 });
  });
});

/** An RGBA picture from rows of characters: W white, B blue, w light grey edge, T transparent. */
function picture(rows: string[]): { px: Uint8ClampedArray; w: number; h: number } {
  const h = rows.length;
  const w = rows[0].length;
  const px = new Uint8ClampedArray(w * h * 4);
  const colour: Record<string, number[]> = { W: [255, 255, 255, 255], B: [20, 40, 200, 255], w: [230, 232, 245, 255], T: [0, 0, 0, 0], G: [250, 250, 250, 255] };
  rows.forEach((r, y) => [...r].forEach((c, x) => px.set(colour[c], (y * w + x) * 4)));
  return { px, w, h };
}
const alpha = (p: { px: Uint8ClampedArray; w: number }, x: number, y: number) => p.px[(y * p.w + x) * 4 + 3];

describe('remove white background', () => {
  it('removes white connected to the edges and keeps white inside the logo', () => {
    const p = picture([
      'WWWWWWW',
      'WGBBBWW',
      'WWBWBWW',
      'WWBBBwW',
      'WWWWWWW',
    ]);
    const n = removeWhite(p.px, p.w, p.h);
    expect(n).toBe(35 - 8 - 1 - 1);
    expect(alpha(p, 0, 0)).toBe(0);
    expect(alpha(p, 1, 1)).toBe(0); // near white (250) counts as background
    expect(alpha(p, 3, 2)).toBe(255); // white enclosed by the logo stays
    expect(alpha(p, 2, 2)).toBe(255);
    // The light edge pixel becomes partly transparent and loses its white.
    const e = (3 * p.w + 5) * 4;
    expect(p.px[e + 3]).toBeGreaterThan(0);
    expect(p.px[e + 3]).toBeLessThan(255);
    expect(p.px[e + 2]).toBeGreaterThan(p.px[e]);
  });

  it('does nothing without a white background at the edges', () => {
    const p = picture(['BBB', 'BWB', 'BBB']);
    const before = p.px.slice();
    expect(removeWhite(p.px, p.w, p.h)).toBe(0);
    expect(p.px).toEqual(before);
    expect(removeWhite(new Uint8ClampedArray(4), 2, 2)).toBe(0);
    expect(removeWhite(new Uint8ClampedArray(0), 0, 0)).toBe(0);
  });

  it('leaves transparent pixels alone and respects the tolerance', () => {
    const p = picture(['TWT', 'WBW', 'TWT']);
    expect(removeWhite(p.px, p.w, p.h)).toBe(4);
    const q = picture(['GGG', 'GBG', 'GGG']);
    expect(removeWhite(q.px, q.w, q.h, 2)).toBe(0);
  });

  it('keeps edge pixels that are not light', () => {
    const p = picture(['WWW', 'WBW', 'WWW']);
    removeWhite(p.px, p.w, p.h);
    expect(Array.from(p.px.slice(16, 20))).toEqual([20, 40, 200, 255]);
  });
});
