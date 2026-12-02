import { describe, it, expect } from 'vitest';
import { contrast, readableOn, luminance, backgroundCSS, fallbackTheme } from './theme';

describe('theme colour maths', () => {
  it('computes WCAG contrast', () => {
    expect(contrast('#000000', '#FFFFFF')).toBeCloseTo(21, 1);
    expect(contrast('#777777', '#777777')).toBeCloseTo(1, 5);
  });
  it('picks a readable foreground', () => {
    expect(readableOn('#FFFF00')).toBe('#0B0B14');
    expect(readableOn('#1B1446')).toBe('#FFFFFF');
  });
  it('luminance bounds', () => {
    expect(luminance('#000000')).toBe(0);
    expect(luminance('#FFFFFF')).toBeCloseTo(1, 5);
  });
  it('renders backgrounds deterministically', () => {
    expect(backgroundCSS(fallbackTheme)).toBe(backgroundCSS(fallbackTheme));
    expect(backgroundCSS({ ...fallbackTheme, background: { type: 'solid', color: '#123456' } })).toContain('#123456');
  });
});
