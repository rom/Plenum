import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { fontById, fontCategories, fontIds, fonts, fontsByCategory, latinFaces } from '../src/lib/fonts';

const root = join(__dirname, '..');
const css = readFileSync(join(root, 'src/fonts.css'), 'utf8');

describe('font list', () => {
  it('matches model.Fonts in Go, in order', () => {
    const go = readFileSync(join(root, '../internal/model/model.go'), 'utf8');
    const m = /Fonts\s*=\s*\[\]string\{([^}]*)\}/.exec(go);
    expect(m).not.toBeNull();
    const ids = [...m![1].matchAll(/"([^"]+)"/g)].map((x) => x[1]);
    expect(fontIds).toEqual(ids);
  });
  it('keeps the original ids and covers every style', () => {
    for (const id of ['inter', 'atkinson', 'fraunces', 'space', 'system', 'mono']) expect(fontIds).toContain(id);
    expect(new Set(fontIds).size).toBe(fontIds.length);
    expect(fonts.length).toBeGreaterThanOrEqual(18);
    for (const c of fontCategories) expect(fonts.some((f) => f.category === c), c).toBe(true);
  });
  it('looks fonts up with an Inter fallback', () => {
    expect(fontById('lora').name).toBe('Lora');
    expect(fontById('nope').id).toBe('inter');
    expect(fontById(undefined).id).toBe('inter');
  });
  it('groups fonts by category in category order', () => {
    const g = fontsByCategory();
    expect(g.map((x) => x.category)).toEqual(fontCategories);
    expect(g.flatMap((x) => x.fonts).length).toBe(fonts.length);
    expect(fontsByCategory([fontById('caveat')])).toEqual([{ category: 'handwriting', fonts: [fontById('caveat')] }]);
  });
});

describe('generated fonts.css', () => {
  const faces = [...css.matchAll(/@font-face \{[^}]*\}/g)].map((m) => m[0]);
  it('has a [data-font] rule and a variable for every font', () => {
    for (const f of fonts) {
      expect(css).toContain(`[data-font='${f.id}'] { --font: var(--font-${f.id}); }`);
      expect(css).toContain(`--font-${f.id}: ${f.stack};`);
    }
  });
  it('self-hosts every packaged font from node_modules', () => {
    for (const f of fonts.filter((x) => x.pkg)) {
      const family = /^'([^']+)'/.exec(f.stack)![1];
      expect(faces.some((x) => x.includes(`font-family: '${family}'`) && x.includes(`../node_modules/${f.pkg}/files/`)), f.id).toBe(true);
    }
    expect(css).not.toMatch(/https?:\/\//);
  });
  it('contains only lazily loaded Latin and Latin Extended woff2 faces', () => {
    expect(faces.length).toBeGreaterThan(30);
    for (const f of faces) {
      expect(f).toMatch(/unicode-range: U\+/);
      expect(f).toMatch(/-latin(-ext)?-(wght|\d+)-normal\.woff2\)/);
      expect(f).not.toMatch(/cyrillic|greek|vietnamese|\.woff\)/);
    }
  });
});

describe('latinFaces', () => {
  const src = `/* x-cyrillic-400-normal */
@font-face {
  font-family: 'X';
  src: url(./files/x-cyrillic-400-normal.woff2) format('woff2');
  unicode-range: U+0400-045F;
}

/* x-latin-ext-400-normal */
@font-face {
  font-family: 'X';
  src: url(./files/x-latin-ext-400-normal.woff2) format('woff2'), url(./files/x-latin-ext-400-normal.woff) format('woff');
  unicode-range: U+0100-02BA;
}

/* x-latin-wght-normal */
@font-face {
  font-family: 'X';
  src: url(./files/x-latin-wght-normal.woff2) format('woff2-variations');
}`;
  it('keeps Latin faces with a unicode-range, drops woff and rewrites URLs', () => {
    const out = latinFaces(src, '../node_modules/x');
    expect(out).toEqual([
      "@font-face { font-family: 'X'; src: url(../node_modules/x/files/x-latin-ext-400-normal.woff2) format('woff2'); unicode-range: U+0100-02BA; }",
    ]);
  });
  it('returns nothing for unrelated CSS', () => {
    expect(latinFaces('body { color: red }', 'p')).toEqual([]);
  });
});
