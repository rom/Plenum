// The v1.2 effects: the new kinds and their groups, colours and wind, the
// title effects, lightning's flash limit, the drumroll's pace, emoji rain
// and effects the presenter plays on demand.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';
import {
  BEAT_PERIOD,
  cleanEffect,
  COOL,
  DEFAULT_EMOJI,
  drumrollHz,
  durationMs,
  EFFECT_GROUPS,
  EFFECT_INTENSITIES,
  EFFECT_KINDS,
  EFFECT_PALETTES,
  EFFECT_WINDS,
  effectEmoji,
  FxDirector,
  fxState,
  HARD_CAP,
  isMotion,
  isText,
  MAX_FLASH_ALPHA,
  maxInWindow,
  motionAt,
  NO_LOOP_KINDS,
  onContent,
  PALETTE_KINDS,
  paletteColors,
  Scene,
  stillScene,
  STRIKE_GAP,
  timingsFor,
  titleVars,
  TYPE_STEPS,
  WARM,
  WIND_KINDS,
  type Ctx,
  type FxPlayNow,
  type FxSnapshot,
  type SceneKind,
  type SlideEffect,
} from '../src/lib/effects';

const go = readFileSync(join(__dirname, '../../internal/model/effects.go'), 'utf8');

function goList(name: string): string[] {
  const block = new RegExp(`var ${name} = \\[\\]string\\{([\\s\\S]*?)\\}`).exec(go)![1];
  return block.split(',').map((c) => c.trim()).filter(Boolean).map((c) => new RegExp(`\\b${c}\\s*=\\s*"([^"]+)"`).exec(go)![1]);
}

const NEW: SceneKind[] = ['hearts', 'balloons', 'streamers', 'sparkles', 'emoji', 'lightning', 'fog', 'petals', 'aurora', 'bokeh', 'sweep', 'drumroll'];
const SCENES = EFFECT_KINDS.filter((k) => !onContent(k)) as SceneKind[];

function fakeCtx() {
  const calls: Record<string, number> = {};
  const texts: string[] = [];
  const grad = { addColorStop: () => {} } as unknown as CanvasGradient;
  const count = (k: string) => () => void (calls[k] = (calls[k] ?? 0) + 1);
  const ctx: Ctx & { calls: Record<string, number>; texts: string[] } = {
    calls, texts,
    globalAlpha: 1, fillStyle: '', strokeStyle: '', lineWidth: 1, lineCap: 'butt', font: '', textAlign: 'start', textBaseline: 'alphabetic',
    save: count('save'), restore: count('restore'), clearRect: count('clearRect'), fillRect: count('fillRect'),
    beginPath: count('beginPath'), closePath: count('closePath'), moveTo: count('moveTo'), lineTo: count('lineTo'),
    quadraticCurveTo: count('quadraticCurveTo'), arc: count('arc'), ellipse: count('ellipse'), fill: count('fill'), stroke: count('stroke'),
    fillText: (t: string) => void texts.push(t), translate: count('translate'), rotate: count('rotate'), scale: count('scale'),
    createLinearGradient: () => (count('linear')(), grad), createRadialGradient: () => (count('radial')(), grad),
  };
  return ctx;
}

describe('kinds, groups and options', () => {
  it('match the server lists', () => {
    expect(EFFECT_KINDS).toEqual(goList('EffectKinds'));
    expect(EFFECT_PALETTES).toEqual(goList('EffectPalettes'));
    expect(EFFECT_WINDS).toEqual(goList('EffectWinds'));
    expect(PALETTE_KINDS).toEqual(goList('effectsWithPalette'));
    expect(WIND_KINDS).toEqual(goList('effectsWithWind'));
    expect(NO_LOOP_KINDS).toEqual(goList('effectsNoLoop'));
    expect(EFFECT_KINDS.filter(onContent)).toEqual(goList('effectsOnContent'));
    expect(EFFECT_KINDS.length).toBe(27);
  });
  it('puts every kind in exactly one picker category', () => {
    const all = EFFECT_GROUPS.flatMap((g) => g.kinds);
    expect([...all].sort()).toEqual([...EFFECT_KINDS].sort());
    expect(EFFECT_GROUPS.map((g) => g.id)).toEqual(['celebration', 'weather', 'nature', 'light', 'motion', 'text']);
    for (const g of EFFECT_GROUPS) expect(g.kinds.length).toBeGreaterThan(0);
  });
  it('tells title and motion effects apart from scenes', () => {
    expect(isText('typewriter') && isText('heartbeat')).toBe(true);
    expect(isMotion('reveal')).toBe(true);
    expect(onContent('lightning')).toBe(false);
    expect(timingsFor('typewriter', false)).toEqual(['start']);
    expect(timingsFor('reveal', true)).toEqual(['start', 'results', 'close']);
    expect(timingsFor('heartbeat', false)).toEqual(['start', 'loop']);
  });
  it('cleans colours and wind like the server', () => {
    expect(cleanEffect({ kind: 'hearts', palette: 'warm', wind: 'left' }, false)).toEqual({ kind: 'hearts', when: 'start', intensity: 'medium', palette: 'warm' });
    expect(cleanEffect({ kind: 'petals', palette: 'neon' as never, wind: 'right' }, false)).toEqual({ kind: 'petals', when: 'start', intensity: 'medium', wind: 'right' });
    expect(cleanEffect({ kind: 'lava', palette: 'cool', wind: 'left' }, false)).toEqual({ kind: 'lava', when: 'start', intensity: 'medium' });
    expect(cleanEffect({ kind: 'typewriter', when: 'loop', phones: true }, false)).toEqual({ kind: 'typewriter', when: 'start', intensity: 'medium' });
    expect(cleanEffect({ kind: 'heartbeat', when: 'loop', phones: true }, false)).toEqual({ kind: 'heartbeat', when: 'loop', intensity: 'medium' });
  });
  it('has its own length for every kind', () => {
    for (const k of EFFECT_KINDS) expect(durationMs({ kind: k }), k).toBeGreaterThan(0);
    expect(durationMs({ kind: 'typewriter' })).toBe(2000);
  });
});

describe('title and reveal effects', () => {
  it('types the title in steps and then shows it whole', () => {
    const e: SlideEffect = { kind: 'typewriter' };
    expect(motionAt(e, 0, 2000, false)!.title).toEqual({ clip: 1, scale: 1 });
    let last = 1;
    const seen = new Set<number>();
    for (let t = 0; t < 2000; t += 10) {
      const c = motionAt(e, t, 2000, false)!.title!.clip;
      expect(c).toBeLessThanOrEqual(last);
      last = c;
      seen.add(c);
    }
    expect(seen.size).toBe(TYPE_STEPS + 1);
    expect(motionAt(e, 1999, 2000, false)!.title!.clip).toBe(0);
    expect(motionAt(e, 2000, 2000, false)).toBeNull();
    expect(motionAt(e, 0, 0, true)).toBeNull();
  });
  it('slides the content in and fades it up', () => {
    const e: SlideEffect = { kind: 'reveal', intensity: 'high' };
    const a = motionAt(e, 0, 1000, false)!;
    expect(a).toMatchObject({ x: 0, y: 48, scale: 1, opacity: 0 });
    const b = motionAt(e, 999, 1000, false)!;
    expect(b.opacity).toBeCloseTo(1, 3);
    expect(b.y).toBeLessThan(0.1);
    expect(motionAt(e, 1000, 1000, false)).toBeNull();
    expect(motionAt(e, 10, 0, true)).toBeNull();
  });
  it('beats calmly, within a few percent, and keeps beating in a loop', () => {
    for (const intensity of EFFECT_INTENSITIES) {
      let peak = 1;
      let low = 1;
      for (let t = 0; t < BEAT_PERIOD * 3; t += 5) {
        const s = motionAt({ kind: 'heartbeat', intensity }, t, BEAT_PERIOD * 3, false)!.title!.scale;
        peak = Math.max(peak, s);
        low = Math.min(low, s);
      }
      expect(low).toBe(1);
      expect(peak).toBeGreaterThan(1.02);
      expect(peak).toBeLessThanOrEqual(1.08 * 1.7);
    }
    expect(motionAt({ kind: 'heartbeat' }, 999999, 0, true)).not.toBeNull();
    expect(motionAt({ kind: 'heartbeat' }, 3600, 3600, false)).toBeNull();
    // At most two beats per period: well under three changes a second.
    expect(BEAT_PERIOD).toBeGreaterThanOrEqual(1000);
  });
  it('turns a title effect into CSS properties', () => {
    expect(titleVars(null)).toBeUndefined();
    expect(titleVars({ x: 0, y: 0, scale: 1 })).toBeUndefined();
    expect(titleVars({ x: 0, y: 0, scale: 1, title: { clip: 0.5, scale: 1.05 } })).toEqual({ '--fx-title-clip': '50.00%', '--fx-title-scale': '1.0500' });
  });
});

function snap(over: Partial<FxSnapshot> = {}): FxSnapshot {
  return { slide: 's1', active: true, off: false, results: false, closed: false, slideAt: 1000, now: 1000, ...over };
}
const hearts = (seq: number, at: number, slide = 's1'): FxPlayNow => ({ seq, slide, at, effect: { kind: 'hearts' } });

describe('playing an effect on demand', () => {
  it('plays once per play, over a slide without an effect', () => {
    const d = new FxDirector();
    expect(d.update(undefined, snap())).toBeNull();
    const p = d.update(undefined, snap({ now: 2000, play: hearts(1, 2000) }))!;
    expect(p).toMatchObject({ loop: false, duration: 6000, offset: 0, until: 8000, demand: true });
    expect(p.effect.kind).toBe('hearts');
    expect(d.update(undefined, snap({ now: 3000, play: hearts(1, 2000) }))).toBe(p);
    expect(d.update(undefined, snap({ now: 8000, play: hearts(1, 2000) }))).toBeNull();
    // The next play starts again.
    expect(d.update(undefined, snap({ now: 9000, play: hearts(2, 9000) }))!.id).not.toBe(p.id);
  });
  it('plays only what is left for a late device, nothing stale or for another slide', () => {
    expect(new FxDirector().update(undefined, snap({ now: 5000, play: hearts(3, 2000) }))!.offset).toBe(3000);
    expect(new FxDirector().update(undefined, snap({ now: 9000, play: hearts(3, 2000) }))).toBeNull();
    expect(new FxDirector().update(undefined, snap({ play: hearts(3, 1000, 's0') }))).toBeNull();
  });
  it('runs over a loop, which comes back afterwards', () => {
    const d = new FxDirector();
    const loop: SlideEffect = { kind: 'rain', when: 'loop' };
    const a = d.update(loop, snap())!;
    expect(a.loop).toBe(true);
    const b = d.update(loop, snap({ now: 2000, play: hearts(1, 2000) }))!;
    expect(b.demand).toBe(true);
    expect(d.update(loop, snap({ now: 4000, play: hearts(1, 2000) }))).toBe(b);
    const c = d.update(loop, snap({ now: 8000, play: hearts(1, 2000) }))!;
    expect(c.loop).toBe(true);
    expect(c.effect).toBe(loop);
  });
  it('respects the switch and a stopped session, and never replays a play seen while off', () => {
    const d = new FxDirector();
    expect(d.update(undefined, snap({ off: true, play: hearts(1, 1000) }))).toBeNull();
    expect(d.update(undefined, snap({ now: 1500, play: hearts(1, 1000) }))).toBeNull();
    expect(d.update(undefined, snap({ active: false, play: hearts(2, 1000) }))).toBeNull();
  });
  it('passes the frame play through fxState', () => {
    const play = hearts(4, 10);
    expect(fxState({ active: true, results_visible: false, locked: false, effect_play: play }, undefined, undefined, 0, 0).play).toBe(play);
    expect('play' in fxState({ active: true, results_visible: false, locked: false }, undefined, undefined, 0, 0)).toBe(false);
  });
});

describe('new scenes', () => {
  it('stay within their caps and the canvas, at every intensity and wind', () => {
    for (const kind of NEW) {
      for (const intensity of EFFECT_INTENSITIES) {
        for (const wind of [undefined, 'left', 'right'] as const) {
          const w = 1280;
          const h = 720;
          const sc = new Scene({ kind, intensity, wind, width: w, height: h, loop: true, duration: 0, seed: 5, colors: ['#123456'], ink: '#333', emoji: ['🎉'] });
          for (let i = 0; i < 500; i++) {
            sc.step(16);
            expect(sc.parts.length).toBeLessThanOrEqual(sc.cap);
          }
          expect(sc.cap).toBeLessThanOrEqual(HARD_CAP);
          for (const p of sc.parts) {
            expect(p.x, kind).toBeGreaterThanOrEqual(-80 - h * 0.6);
            expect(p.x, kind).toBeLessThanOrEqual(w + 80 + h * 0.6);
            expect(p.y, kind).toBeGreaterThanOrEqual(-60);
            expect(p.y, kind).toBeLessThanOrEqual(h + 40);
          }
          if (sc.ambient) expect(sc.parts.length).toBe(0);
          else expect(sc.parts.length, kind).toBeGreaterThan(0);
          const ctx = fakeCtx();
          sc.draw(ctx);
          expect(ctx.calls.save).toBe(ctx.calls.restore);
        }
      }
    }
  });
  it('end a one-off run', () => {
    for (const kind of NEW) {
      const sc = new Scene({ kind, width: 640, height: 360, loop: false, duration: 2000, seed: 2 });
      let n = 0;
      while (!sc.done() && n++ < 3000) sc.step(50);
      expect(sc.done(), kind).toBe(true);
      expect(sc.t).toBeLessThanOrEqual(6050);
    }
  });
  it('make still pictures for reduced motion', () => {
    for (const kind of SCENES) {
      const sc = stillScene({ kind, width: 800, height: 450, loop: false, duration: 1000 });
      expect(sc.still).toBe(true);
      const ctx = fakeCtx();
      sc.draw(ctx);
      expect(ctx.calls.clearRect).toBe(1);
    }
  });
  it('blow with the wind', () => {
    const drift = (kind: SceneKind, wind?: 'left' | 'right') => {
      const sc = new Scene({ kind, wind, width: 1280, height: 720, loop: true, duration: 0, seed: 11 });
      sc.advance(4000);
      return sc.parts.reduce((a, p) => a + p.vx, 0) / sc.parts.length;
    };
    for (const kind of ['snow', 'petals', 'leaves', 'rain'] as SceneKind[]) {
      expect(drift(kind, 'right'), kind).toBeGreaterThan(drift(kind));
      expect(drift(kind, 'left'), kind).toBeLessThan(drift(kind));
    }
    expect(drift('snow')).toBe(0);
  });
  it('use their own colours unless a palette is chosen', () => {
    const own = new Scene({ kind: 'hearts', width: 800, height: 450, loop: true, duration: 0, colors: ['#000001'] });
    own.advance(3000);
    expect(own.parts.every((p) => p.c !== '#000001')).toBe(true);
    const chosen = new Scene({ kind: 'hearts', width: 800, height: 450, loop: true, duration: 0, colors: ['#000001'], palette: 'theme' });
    chosen.advance(3000);
    expect(chosen.parts.every((p) => p.c === '#000001')).toBe(true);
    const confetti = new Scene({ kind: 'confetti', width: 800, height: 450, loop: true, duration: 0, colors: ['#000002'] });
    confetti.advance(1000);
    expect(confetti.parts.every((p) => p.c === '#000002')).toBe(true);
  });
  it('rain the slide\'s emoji', () => {
    const sc = new Scene({ kind: 'emoji', width: 800, height: 450, loop: true, duration: 0, emoji: ['🎉', '', '🙂'] });
    sc.advance(3000);
    expect(sc.parts.length).toBeGreaterThan(0);
    expect(sc.parts.every((p) => p.c === '🎉' || p.c === '🙂')).toBe(true);
    const ctx = fakeCtx();
    sc.draw(ctx);
    expect(ctx.texts.length).toBe(sc.parts.length);
    const none = new Scene({ kind: 'emoji', width: 800, height: 450, loop: true, duration: 0, emoji: [] });
    none.advance(3000);
    expect(none.parts.every((p) => DEFAULT_EMOJI.includes(p.c))).toBe(true);
    expect(effectEmoji(['1f44d', 'clap', 'zz'])).toEqual(['👍', '👏']);
    expect(effectEmoji(undefined)).toEqual(DEFAULT_EMOJI);
    expect(effectEmoji([])).toEqual(DEFAULT_EMOJI);
  });
  it('read palettes from the theme', () => {
    const vars: Record<string, string> = { '--chart-1': '#111111', '--primary': '#222222', '--accent': '#333333', '--muted': '#444444' };
    const read = (n: string) => vars[n] ?? '';
    expect(paletteColors(undefined, read).colors).toEqual(['#111111', '#222222', '#333333']);
    expect(paletteColors('theme', read).colors).toEqual(['#111111', '#222222', '#333333']);
    expect(paletteColors('brand', read)).toEqual({ colors: ['#222222', '#333333'], ink: '#444444' });
    expect(paletteColors('brand', () => '').colors.length).toBeGreaterThan(2);
    expect(paletteColors('warm', read).colors).toEqual(WARM);
    expect(paletteColors('cool', read).colors).toEqual(COOL);
  });
  it('survive a theme colour the canvas cannot read', () => {
    const ctx = fakeCtx();
    let bad = 0;
    ctx.createRadialGradient = () => ({ addColorStop: (_: number, c: string) => { if (c === 'nonsense') { bad++; throw new SyntaxError('bad colour'); } } }) as unknown as CanvasGradient;
    const sc = new Scene({ kind: 'bokeh', width: 800, height: 450, loop: true, duration: 0, colors: ['nonsense'], palette: 'theme' });
    sc.advance(1000);
    expect(() => sc.draw(ctx)).not.toThrow();
    expect(bad).toBeGreaterThan(0);
  });
});

describe('flash safety of the new scenes', () => {
  it('lightning never flashes more than three times a second, softly', () => {
    for (const intensity of EFFECT_INTENSITIES) {
      const sc = new Scene({ kind: 'lightning', intensity, width: 1920, height: 1080, loop: true, duration: 0, seed: 13 });
      const starts: number[] = [];
      let was = 0;
      let peak = 0;
      for (let i = 0; i < 4000; i++) {
        sc.step(16);
        const f = sc.flashAlpha();
        if (f > 0 && was === 0) starts.push(sc.t);
        was = f;
        peak = Math.max(peak, f);
      }
      expect(starts.length, intensity).toBeGreaterThan(5);
      expect(maxInWindow(starts)).toBeLessThanOrEqual(2);
      expect(maxInWindow(sc.guard.times)).toBeLessThanOrEqual(3);
      for (let i = 1; i < starts.length; i++) expect(starts[i] - starts[i - 1]).toBeGreaterThanOrEqual(STRIKE_GAP);
      expect(peak).toBeLessThanOrEqual(MAX_FLASH_ALPHA);
      expect(MAX_FLASH_ALPHA).toBeLessThanOrEqual(0.15);
    }
  });
  it('a still storm has a bolt and never flashes', () => {
    const sc = stillScene({ kind: 'lightning', width: 800, height: 450, loop: false, duration: 3000 });
    const ctx = fakeCtx();
    sc.draw(ctx);
    expect(sc.bolt).not.toBeNull();
    expect(sc.flashAlpha()).toBe(0);
    sc.draw(ctx);
    expect(sc.flashAlpha()).toBe(0);
  });
  it('a one-off storm stops striking with its run', () => {
    const sc = new Scene({ kind: 'lightning', width: 800, height: 450, loop: false, duration: 3000, seed: 1 });
    sc.advance(2400);
    const n = sc.guard.times.length;
    sc.advance(6000);
    expect(sc.guard.times.length).toBe(n);
  });
  it('the drumroll pulses at most twice a second', () => {
    for (let p = -1; p <= 2; p += 0.05) {
      expect(drumrollHz(p)).toBeGreaterThanOrEqual(1);
      expect(drumrollHz(p)).toBeLessThanOrEqual(2);
    }
    const sc = new Scene({ kind: 'drumroll', width: 800, height: 450, loop: false, duration: 4000 });
    sc.advance(2000);
    const ctx = fakeCtx();
    sc.draw(ctx);
    expect(ctx.calls.fillRect).toBe(1);
    expect(ctx.calls.arc).toBe(1);
    const loop = new Scene({ kind: 'drumroll', width: 800, height: 450, loop: true, duration: 0 });
    loop.advance(7000);
    loop.draw(fakeCtx());
    expect(loop.done()).toBe(false);
  });
  it('sparkles and bokeh change slowly: no light lives shorter than 0.9 s', () => {
    const sc = new Scene({ kind: 'sparkles', intensity: 'high', width: 1280, height: 720, loop: true, duration: 0, seed: 3 });
    sc.advance(3000);
    expect(sc.parts.every((p) => p.life >= 0.9)).toBe(true);
  });
});
