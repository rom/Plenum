import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { clampScale, scaleStyle, screenSettings, stepScale, SCALE_DEFAULT, SCALE_MAX, SCALE_MIN } from '../src/lib/projector';
import type { Settings } from '../src/lib/types';

describe('clampScale', () => {
  it('keeps values in range and rounds', () => {
    expect(clampScale(120)).toBe(120);
    expect(clampScale(119.6)).toBe(120);
    expect(clampScale('140')).toBe(140);
    expect(clampScale(SCALE_MIN)).toBe(50);
    expect(clampScale(SCALE_MAX)).toBe(300);
  });
  it('clamps out of range values', () => {
    expect(clampScale(49)).toBe(50);
    expect(clampScale(-5)).toBe(50);
    expect(clampScale(301)).toBe(300);
    expect(clampScale(1e9)).toBe(300);
  });
  it('falls back to the default for junk', () => {
    for (const v of [undefined, null, NaN, Infinity, '', ' ', 'big', {}, []]) expect(clampScale(v)).toBe(SCALE_DEFAULT);
  });
});

describe('stepScale', () => {
  it('walks the zoom steps', () => {
    expect(stepScale(100, 1)).toBe(110);
    expect(stepScale(100, -1)).toBe(90);
    expect(stepScale(110, 1)).toBe(125);
    expect(stepScale(200, 1)).toBe(250);
    expect(stepScale(67, -1)).toBe(50);
    expect(stepScale(undefined, 1)).toBe(110);
  });
  it('snaps values between steps (older settings) to the neighbour', () => {
    expect(stepScale(130, 1)).toBe(150);
    expect(stepScale(130, -1)).toBe(125);
    expect(stepScale(105, -1)).toBe(100);
  });
  it('stops at the bounds', () => {
    expect(stepScale(300, 1)).toBe(300);
    expect(stepScale(50, -1)).toBe(50);
    expect(stepScale(290, 1)).toBe(300);
    expect(stepScale(55, -1)).toBe(50);
  });
});

describe('scaleStyle', () => {
  it('renders the content and chrome factors', () => {
    expect(scaleStyle(100)).toBe('--ps: 1; --pc: 1');
    expect(scaleStyle(150)).toBe('--ps: 1.5; --pc: 1.225');
    expect(scaleStyle(300)).toBe('--ps: 3; --pc: 1.5');
    expect(scaleStyle(50)).toBe('--ps: 0.5; --pc: 0.8');
    expect(scaleStyle('junk')).toBe('--ps: 1; --pc: 1');
  });
});

describe('screenSettings', () => {
  const base = { theme: 'light', font: 'inter', frame: 'none', layout: 'classic', pace: 'presenter', results_on_phones: false, qa_enabled: false, language: 'en', nicknames: false, reactions: false, primary_color: '#123456', accent_color: '#654321', background: '/media/abc' } as Settings;
  it('is unchanged without projector mode', () => {
    expect(screenSettings(base)).toBe(base);
  });
  it('drops unchecked brand colours and backgrounds in projector mode', () => {
    const s = screenSettings({ ...base, projector_mode: true });
    expect(s.primary_color).toBe('');
    expect(s.accent_color).toBe('');
    expect(s.background).toBe('');
    expect(s.theme).toBe('light');
    expect(base.primary_color).toBe('#123456');
  });
});

describe('projector stylesheet', () => {
  const root = join(__dirname, '..');
  const rules = (file: string) =>
    [...readFileSync(join(root, file), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '').matchAll(/([^{}]+)\{([^{}]*)\}/g)].map((m) => ({ sel: m[1].trim(), body: m[2] }));
  const stage = rules('src/projector.css').filter((r) => r.sel.split(',').some((s) => /^\[data-projector\] \.stage(\[data-theme\])?$/.test(s.trim())));

  it('paints the stage with the solid boosted background', () => {
    // The stage's normal background is only an image (the theme gradient,
    // app.css): projector mode must replace it with a colour, or the black
    // screen behind shows through under the black text of light themes.
    expect(rules('src/app.css').find((r) => r.sel === '.stage')?.body).toMatch(/background:\s*var\(--bg-gradient/);
    expect(stage.length).toBeGreaterThan(0);
    for (const r of stage) {
      expect(r.body).toMatch(/background(-color)?:\s*var\(--bg\)/);
      expect(r.body).not.toMatch(/background(-color)?:\s*(none|transparent)/);
    }
  });
  it('wins over the views\' own stage backgrounds', () => {
    // Views style their stage with one class plus Svelte's scoping class.
    expect(stage.some((r) => r.sel.split(',').some((s) => s.trim() === '[data-projector] .stage[data-theme]'))).toBe(true);
  });
});
