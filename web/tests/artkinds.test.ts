// Animations, avatars and emoji of the picture library: contents, the
// motion table and how they are drawn.
import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { supported, type Lang } from '../src/lib/i18n';
import {
  ANIMS, ANIM_CATEGORIES, AVATARS, AVATAR_CATEGORIES, EMOJI_CATEGORIES, ICONS, artDataURL, artSVG, categoriesOf, itemsOf, lookupArt, refFor, searchArt,
  type ArtItem, type ArtPalette,
} from '../src/lib/artlib';
import { emojiChars, kindsFor, parseArtRef } from '../src/lib/artref';
import { MOTIONS, animateSVG, playTime } from '../src/lib/artanim';
import en from '../src/i18n/en.json';

const light: ArtPalette = { primary: '#3b5bdb', accent: '#c2410c', text: '#1f2330', muted: '#5c6370', surface: '#ffffff' };
const goSrc = readFileSync(join(__dirname, '../../internal/art/art.go'), 'utf8');
const goList = (name: string) => {
  const m = new RegExp(`${name}\\s*=\\s*\\[\\]string\\{([^}]*)\\}`).exec(goSrc);
  return m ? [...m[1].matchAll(/"([^"]+)"/g)].map((x) => x[1]) : [];
};
const labels = en as Record<string, string>;

function wellNamed(items: ArtItem[]) {
  for (const it of items)
    for (const l of supported) {
      expect(it.names[l]?.trim(), `${it.id} ${l}`).toBeTruthy();
      expect(it.keywords[l]?.trim(), `${it.id} ${l} keywords`).toBeTruthy();
      expect(it.names[l]).not.toMatch(/[<>"]/);
    }
  const ids = items.map((it) => it.id);
  expect(new Set(ids).size).toBe(ids.length);
}

describe('motions', () => {
  it('are the motions the server accepts', () => {
    expect(Object.keys(MOTIONS).sort()).toEqual(goList('Motions').sort());
  });

  it('play at most five seconds and never flash', () => {
    for (const [name, m] of Object.entries(MOTIONS)) {
      expect(playTime(m, 3), name).toBeLessThanOrEqual(5);
      // Opacity changes at most once a second: far below three flashes a second.
      if (m.opacity && m.iter > 1) expect(m.dur, name).toBeGreaterThanOrEqual(1);
      if (/opacity/.test(m.frames)) expect(m.opacity, name).toBe(true);
      expect(m.frames, name).not.toMatch(/[<>"]/);
    }
    expect(playTime(MOTIONS.pulse)).toBeCloseTo(4.8);
    expect(playTime(MOTIONS['stagger-fade'], 3)).toBeCloseTo(5);
  });

  const still = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 120"><g><circle cx="20" cy="60" r="8"/></g><g><circle cx="60" cy="60" r="8"/></g></svg>';

  it('wraps the whole picture for whole-picture motions', () => {
    const svg = animateSVG(still, 120, 'bounce');
    expect(svg).toMatch(/^<svg[^>]*><style>@keyframes m\{/);
    expect(svg).toContain('translateY(-9.6px)'); // -8U of 120
    expect(svg).toContain('<g class="pa"><g>');
    expect(svg).toContain('.pa{animation:m 1s ease-in-out 4 both;transform-box:view-box;transform-origin:60px 60px}');
    expect(svg).toContain('@media (prefers-reduced-motion:reduce){*{animation:none!important}}');
    expect(svg.endsWith('</g></svg>')).toBe(true);
    expect(animateSVG(still, 120, 'swing')).toContain('transform-origin:60px 9.6px');
    expect(animateSVG(still, 24, 'bounce')).toContain('translateY(-1.92px)');
  });

  it('moves groups one after another and traces strokes', () => {
    const svg = animateSVG(still, 120, 'stagger-bounce');
    expect(svg).toContain('<g class="pp p0">');
    expect(svg).toContain('<g class="pp p1">');
    expect(svg).toContain('.p1{animation-delay:0.15s}');
    expect(svg).toContain('transform-box:fill-box');
    expect(svg).not.toContain('class="pa"');
    const grow = animateSVG(still, 120, 'stagger-grow');
    expect(grow).toContain('transform-origin:50% 100%');
    const ring = animateSVG(still, 120, 'ring');
    expect(ring).toContain('<circle pathLength="1" ');
    expect(ring).toContain('stroke-dasharray:1 1');
    expect(ring).toContain('.pp{transform:rotate(-90deg)');
    expect(ring).toContain('.p1 *{animation-delay:');
    const draw = animateSVG(still, 24, 'draw');
    expect(draw).toContain('.pa path,.pa circle');
    expect(draw).toContain('<g class="pa">');
  });

  it('leaves unknown motions and broken documents still', () => {
    expect(animateSVG(still, 120, 'teleport')).toBe(still);
    expect(animateSVG('<svg', 120, 'spin')).toBe('<svg');
    expect(animateSVG('no svg here', 120, 'spin')).toBe('no svg here');
  });
});

describe('animations', () => {
  it('are many, in their categories, named in every language', () => {
    expect(ANIMS.length).toBeGreaterThanOrEqual(30);
    expect([...ANIM_CATEGORIES]).toEqual(goList('AnimCategories'));
    expect(categoriesOf('anim')).toEqual([...ANIM_CATEGORIES]);
    for (const c of ANIM_CATEGORIES) {
      expect(ANIMS.filter((it) => it.cat === c).length, c).toBeGreaterThanOrEqual(3);
      expect(labels['art.animCat.' + c], c).toBeTruthy();
    }
    expect(ANIMS.filter((it) => it.cat === 'waiting').length).toBeGreaterThanOrEqual(5);
    wellNamed(ANIMS);
  });

  it('move a library picture or their own drawing with a known motion', () => {
    for (const it of ANIMS) {
      expect(MOTIONS[it.motion ?? ''], it.id).toBeDefined();
      if (it.base) {
        const b = parseArtRef(it.base);
        expect(b && b.kind !== 'anim' && b.kind !== 'emoji', it.id).toBe(true);
        expect(lookupArt(b!.kind, b!.id), it.id).toBeDefined();
        expect(it.svg).toBeUndefined();
      } else expect(it.svg, it.id).toMatch(/^<svg /);
      // Every animation rests within five seconds, counting its moving parts.
      const parts = (it.svg ?? '').split('<g>').length - 1;
      expect(playTime(MOTIONS[it.motion!], parts), it.id).toBeLessThanOrEqual(5);
      // Motions of parts need a drawing of its own with groups to move.
      if (MOTIONS[it.motion!].parts) expect(parts, it.id).toBeGreaterThanOrEqual(MOTIONS[it.motion!].dash ? 1 : 2);
      if (MOTIONS[it.motion!].dash) expect(it.base?.startsWith('icon:') || !it.base, it.id).toBe(true);
    }
  });

  it('draw moving, or still on request', () => {
    for (const it of ANIMS) {
      const moving = artSVG({ kind: 'anim', id: it.id, size: 'm' }, light)!;
      const still = artSVG({ kind: 'anim', id: it.id, size: 'm' }, light, { still: true })!;
      expect(moving, it.id).toContain('@keyframes m');
      expect(moving, it.id).toContain('prefers-reduced-motion');
      expect(still, it.id).not.toContain('<style');
      expect(still, it.id).not.toMatch(/var\(--/);
    }
    // An animation of an icon is drawn like the icon, at the reference's size.
    const hg = lookupArt('anim', 'hourglass-flip')!;
    expect(hg.base).toMatch(/^icon:/);
    expect(artSVG({ kind: 'anim', id: 'hourglass-flip', size: 'l' }, light, { still: true })).toBe(artSVG({ ...parseArtRef(hg.base)!, size: 'l' }, light));
    expect(artSVG({ kind: 'anim', id: 'no-such', size: 'm' }, light)).toBeNull();
    expect(artDataURL({ kind: 'anim', id: 'confetti', size: 'm' }, light, { still: true })).toMatch(/^data:image\/svg\+xml/);
    expect(refFor(hg, 'accent', 'l')).toBe('anim:hourglass-flip?size=l');
  });
});

describe('avatars', () => {
  it('are many and diverse, in their categories', () => {
    expect(AVATARS.length).toBeGreaterThanOrEqual(110);
    expect([...AVATAR_CATEGORIES]).toEqual(goList('AvatarCategories'));
    expect(categoriesOf('avatar')).toEqual([...AVATAR_CATEGORIES]);
    expect(AVATARS.filter((it) => it.cat === 'people').length).toBeGreaterThanOrEqual(60);
    // Disabilities and assistive devices, religious head coverings and professions are represented.
    for (const id of ['person-wheelchair', 'person-white-cane', 'person-cochlear-implant', 'person-hearing-aid', 'person-kippah', 'person-kufi', 'child-patka', 'person-hijab', 'person-turban', 'doctor', 'firefighter']) {
      expect(AVATARS.some((it) => it.id === id), id).toBe(true);
    }
    for (const c of AVATAR_CATEGORIES) expect(labels['art.avatarCat.' + c], c).toBeTruthy();
    // Several skin tones among the people.
    const skins = new Set(AVATARS.flatMap((it) => [...(it.svg ?? '').matchAll(/var\(--art-skin(?:-\d)?,(#[0-9a-f]{6})\)/g)].map((m) => m[1])));
    expect(skins.size).toBeGreaterThanOrEqual(5);
    wellNamed(AVATARS);
    for (const l of ['sv', 'nb', 'da', 'fi'] as Lang[]) expect(AVATARS.filter((it) => it.names[l] === it.names.en).length / AVATARS.length, l).toBeLessThan(0.15);
  });

  it('are drawn in the theme like clipart', () => {
    const svg = artSVG({ kind: 'avatar', id: AVATARS[0].id, size: 's' }, light)!;
    expect(svg).toContain('width="512"');
    expect(svg).toContain('viewBox="-60 -60 240 240"');
    expect(svg).not.toMatch(/var\(--/);
  });
});

describe('emoji', () => {
  it('are drawn as text in the emoji font, at the reference size', () => {
    const svg = artSVG({ kind: 'emoji', id: '2764-fe0f', size: 'l' }, light)!;
    expect(svg).toContain('>❤️</text>');
    expect(svg).toContain('viewBox="0 0 120 120"');
    expect(svg).toContain("Noto Color Emoji");
    expect(artSVG({ kind: 'emoji', id: '1f389', size: 's' }, light)).toContain('viewBox="-60 -60 240 240"');
    expect(artSVG({ kind: 'emoji', id: 'zz', size: 'm' }, light)).toBeNull();
    // Markup characters are never written into the document.
    expect(artSVG({ kind: 'emoji', id: '3c-26-3e', size: 'm' }, light)).toBeNull();
    expect(artSVG({ kind: 'emoji', id: '41-3c', size: 'm' }, light)).toContain('>A</text>');
  });

  it('decodes code point ids strictly', () => {
    expect(emojiChars('1f600')).toBe('\u{1f600}');
    expect(emojiChars('1f468-200d-1f4bb')).toBe('\u{1f468}‍\u{1f4bb}');
    for (const bad of ['', 'x', '1', '1F600', 'd800', '110000', '1f600-', '1234567']) expect(emojiChars(bad), bad).toBe('');
  });

  it('is a curated list named in every language, loaded on demand', async () => {
    expect(itemsOf('emoji')).toEqual([]);
    expect(lookupArt('emoji', '1f600')).toBeUndefined();
    const { EMOJI } = await import('../src/lib/emojilib');
    expect(EMOJI.length).toBeGreaterThanOrEqual(300);
    expect(EMOJI.length).toBeLessThanOrEqual(500);
    expect([...EMOJI_CATEGORIES]).toEqual(goList('EmojiCategories'));
    expect(categoriesOf('emoji')).toEqual([...EMOJI_CATEGORIES]);
    for (const c of EMOJI_CATEGORIES) {
      expect(EMOJI.filter((it) => it.cat === c).length, c).toBeGreaterThanOrEqual(15);
      expect(labels['art.emojiCat.' + c], c).toBeTruthy();
    }
    wellNamed(EMOJI);
    for (const it of EMOJI) {
      expect(it.char, it.id).toBe(emojiChars(it.id));
      expect(it.char, it.id).toBeTruthy();
      expect(lookupArt('emoji', it.id)).toBe(it);
    }
    for (const l of ['sv', 'nb', 'da', 'fi'] as Lang[]) expect(EMOJI.filter((it) => it.names[l] === it.names.en).length / EMOJI.length, l).toBeLessThan(0.15);
    // Searchable in every language, accents ignored.
    const ids = (q: string, l: Lang) => searchArt(EMOJI, q, l).map((it) => it.id);
    expect(ids('kaffe', 'sv')).toContain('2615');
    expect(ids('KAHVI', 'fi')).toContain('2615');
    expect(ids('coffee', 'da')).toContain('2615');
  });
});

describe('places', () => {
  it('offer the kinds the server accepts there', () => {
    expect(kindsFor('slide')).toEqual(['icon', 'clipart', 'anim', 'avatar', 'emoji', 'bg']);
    expect(kindsFor('board')).toEqual(['icon', 'clipart', 'avatar', 'emoji', 'bg']);
    expect(kindsFor('option')).toEqual(['icon', 'clipart', 'avatar', 'emoji', 'bg']);
    expect(kindsFor('logo')).toEqual(['icon', 'clipart', 'avatar']);
    expect(kindsFor('background')).toEqual(['bg']);
    expect(itemsOf('icon')).toBe(ICONS);
  });
});
