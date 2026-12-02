import { describe, expect, it } from 'vitest';
import { brandingVars, contrast, luminance, parseHex, readableOn, styleString } from '../src/lib/color';

describe('color', () => {
  it('parses hex colours', () => {
    expect(parseHex('#FFFFFF')).toEqual([255, 255, 255]);
    expect(parseHex('#abc')).toEqual([170, 187, 204]);
    expect(parseHex(' #000000 ')).toEqual([0, 0, 0]);
    for (const bad of ['', 'red', '#12', '#GGGGGG', '#1234567', 'url(x)', undefined as never]) expect(parseHex(bad)).toBeNull();
  });
  it('computes WCAG luminance and contrast', () => {
    expect(luminance('#000000')).toBe(0);
    expect(luminance('#FFFFFF')).toBeCloseTo(1);
    expect(contrast('#000000', '#FFFFFF')).toBeCloseTo(21);
    expect(contrast('#FFFFFF', '#000000')).toBeCloseTo(21);
    expect(contrast('#777777', '#777777')).toBeCloseTo(1);
    expect(contrast('nope', '#fff')).toBeNull();
    expect(luminance('nope')).toBeNull();
  });
  it('picks readable text and always meets 4.5:1 for typical brand colours', () => {
    expect(readableOn('#FFFF00')).toBe('#000000');
    expect(readableOn('#1D1D8F')).toBe('#FFFFFF');
    for (const c of ['#5B5BF7', '#E8590C', '#0E8A7E', '#FFC300', '#2F9E44', '#808080']) {
      expect(contrast(c, readableOn(c))!).toBeGreaterThanOrEqual(4.5);
    }
  });
  it('builds branding variables and rejects injection', () => {
    expect(brandingVars()).toEqual({});
    expect(brandingVars('#112233', '#445566')).toEqual({ '--primary': '#112233', '--on-primary': '#FFFFFF', '--chart-1': '#112233', '--accent': '#445566', '--chart-2': '#445566' });
    expect(brandingVars('red;background:url(x)', 'javascript:1')).toEqual({});
    expect(styleString({ '--a': '1', '--b': '2' })).toBe('--a:1;--b:2');
  });
});
