import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';
import {
  BURST_GAP,
  cleanEffect,
  defaultSeconds,
  durationMs,
  EFFECT_INTENSITIES,
  EFFECT_KINDS,
  EFFECT_TIMINGS,
  FlashGuard,
  FxDirector,
  fxState,
  HARD_CAP,
  isMotion,
  isText,
  onContent,
  MAX_EARTHQUAKE_DURATION,
  MAX_EFFECT_DURATION,
  MAX_SHAKE_PX,
  maxDuration,
  maxInWindow,
  motionAt,
  particleCap,
  Scene,
  seeded,
  stillScene,
  themeColors,
  timingsFor,
  ZOOM_PERIOD,
  type Ctx,
  type FxSnapshot,
  type SceneKind,
  type SlideEffect,
} from '../src/lib/effects';

const go = readFileSync(join(__dirname, '../../internal/model/effects.go'), 'utf8');

/** The string values of the Go constants named in a `var X = []string{...}` list. */
function goList(name: string): string[] {
  const block = new RegExp(`var ${name} = \\[\\]string\\{([\\s\\S]*?)\\}`).exec(go)![1];
  return block.split(',').map((c) => c.trim()).filter(Boolean).map((c) => new RegExp(`\\b${c}\\s*=\\s*"([^"]+)"`).exec(go)![1]);
}

describe('model mirror', () => {
  it('matches the server lists and limits', () => {
    expect(EFFECT_KINDS).toEqual(goList('EffectKinds'));
    expect(EFFECT_TIMINGS).toEqual(goList('EffectTimings'));
    expect(EFFECT_INTENSITIES).toEqual(goList('EffectIntensities'));
    expect(go).toContain(`MaxEffectDuration     = ${MAX_EFFECT_DURATION}`);
    expect(go).toContain(`MaxEarthquakeDuration = ${MAX_EARTHQUAKE_DURATION}`);
  });
  it('offers results and close only on questions, and never a looping earthquake', () => {
    expect(timingsFor('rain', false)).toEqual(['start', 'loop']);
    expect(timingsFor('rain', true)).toEqual(EFFECT_TIMINGS);
    expect(timingsFor('earthquake', true)).toEqual(['start', 'results', 'close']);
    expect(isMotion('zoom_out')).toBe(true);
    expect(isMotion('lava')).toBe(false);
    expect(maxDuration('earthquake')).toBe(3);
    expect(maxDuration('rain')).toBe(20);
  });
  it('computes durations with caps', () => {
    expect(durationMs({ kind: 'confetti' })).toBe(5000);
    expect(durationMs({ kind: 'rain', duration: 3.7 })).toBe(3000);
    expect(durationMs({ kind: 'earthquake', duration: 99 })).toBe(3000);
    expect(durationMs({ kind: 'rain', duration: 99 })).toBe(20000);
    expect(defaultSeconds('earthquake')).toBe(1);
    expect(defaultSeconds('fireworks')).toBe(6);
  });
  it('cleans an effect like the server', () => {
    expect(cleanEffect(undefined, true)).toBeUndefined();
    expect(cleanEffect({ kind: 'strobe' as never }, true)).toBeUndefined();
    expect(cleanEffect({ kind: 'rain', when: 'results' }, false)).toEqual({ kind: 'rain', when: 'start', intensity: 'medium' });
    expect(cleanEffect({ kind: 'rain', when: 'loop', duration: 5, intensity: 'high', phones: true }, false)).toEqual({ kind: 'rain', when: 'loop', intensity: 'high', phones: true });
    expect(cleanEffect({ kind: 'earthquake', when: 'loop', duration: 9, phones: true, intensity: 'x' as never }, true)).toEqual({ kind: 'earthquake', when: 'start', intensity: 'medium', duration: 3 });
    expect(cleanEffect({ kind: 'snow', when: 'close', duration: 4 }, true)).toEqual({ kind: 'snow', when: 'close', intensity: 'medium', duration: 4 });
  });
});

function snap(over: Partial<FxSnapshot> = {}): FxSnapshot {
  return { slide: 's1', active: true, off: false, results: false, closed: false, slideAt: 1000, now: 1000, ...over };
}

describe('FxDirector timing', () => {
  it('plays a start effect once when the slide opens', () => {
    const d = new FxDirector();
    const e: SlideEffect = { kind: 'confetti' };
    const p = d.update(e, snap())!;
    expect(p).toMatchObject({ loop: false, duration: 5000, offset: 0, until: 6000 });
    expect(d.update(e, snap({ now: 3000 }))).toBe(p);
    expect(d.update(e, snap({ now: 6000 }))).toBeNull();
    expect(d.update(e, snap({ now: 7000 }))).toBeNull();
  });
  it('plays only the rest of a start effect for a late join, nothing when it is over', () => {
    const late = new FxDirector().update({ kind: 'confetti' }, snap({ now: 3000 }))!;
    expect(late.offset).toBe(2000);
    expect(late.until).toBe(6000);
    expect(new FxDirector().update({ kind: 'confetti' }, snap({ now: 9000 }))).toBeNull();
    // Without a known opening time it starts now.
    expect(new FxDirector().update({ kind: 'confetti' }, snap({ slideAt: undefined, now: 50 }))!.offset).toBe(0);
  });
  it('loops while the slide is shown and stops on slide change, stop or the switch', () => {
    const d = new FxDirector();
    const e: SlideEffect = { kind: 'rain', when: 'loop' };
    const p = d.update(e, snap())!;
    expect(p.loop).toBe(true);
    expect(d.update(e, snap({ now: 100000 }))).toBe(p);
    expect(d.update(e, snap({ off: true }))).toBeNull();
    const again = d.update(e, snap({ now: 200000 }))!;
    expect(again.loop).toBe(true);
    expect(again.id).not.toBe(p.id);
    expect(d.update(e, snap({ active: false }))).toBeNull();
    expect(d.update(undefined, snap({ slide: 's2' }))).toBeNull();
  });
  it('plays on the results being shown, not when they were already visible', () => {
    const d = new FxDirector();
    const e: SlideEffect = { kind: 'fireworks', when: 'results' };
    expect(d.update(e, snap({ results: true }))).toBeNull();
    expect(d.update(e, snap({ results: false, now: 2000 }))).toBeNull();
    const p = d.update(e, snap({ results: true, now: 3000 }))!;
    expect(p).toMatchObject({ offset: 0, until: 9000 });
    expect(d.update(e, snap({ results: true, now: 4000 }))).toBe(p);
  });
  it('plays when voting closes, and ignores edges while effects are off', () => {
    const d = new FxDirector();
    const e: SlideEffect = { kind: 'earthquake', when: 'close' };
    expect(d.update(e, snap())).toBeNull();
    expect(d.update(e, snap({ off: true, closed: true }))).toBeNull();
    expect(d.update(e, snap({ closed: true }))).toBeNull();
    expect(d.update(e, snap({ closed: false }))).toBeNull();
    expect(d.update(e, snap({ closed: true, now: 5000 }))!.duration).toBe(1200);
  });
  it('restarts when the effect is edited (editor preview)', () => {
    const d = new FxDirector();
    const a = d.update({ kind: 'snow' }, snap())!;
    const b = d.update({ kind: 'snow', intensity: 'high' }, snap())!;
    expect(b.id).not.toBe(a.id);
  });
});

describe('fxState', () => {
  const st = { active: true, results_visible: false, locked: false, slide_at: 5 };
  it('maps a frame to the effect state', () => {
    expect(fxState(st, undefined, undefined, 1500, 1000)).toEqual({ active: true, off: false, results: false, closed: false, slideAt: 5, skew: 500, deadline: undefined });
    expect(fxState({ ...st, effects_off: true, locked: true }, undefined, undefined, 0, 0)).toMatchObject({ off: true, closed: true });
    expect(fxState({ ...st, revealed: true }, { expired: true }, undefined, 0, 0)).toMatchObject({ results: true, closed: true });
    expect(fxState(st, undefined, { started_at: 0, deadline: 2000, revealed: true }, 0, 0)).toMatchObject({ results: true, deadline: 2000 });
    expect(fxState(st, undefined, { started_at: 9, deadline: 9, revealed: false }, 0, 0).deadline).toBeUndefined();
  });
});

describe('flash safety', () => {
  it('spaces bursts so no second holds more than three', () => {
    const g = new FlashGuard();
    let n = 0;
    for (let t = 0; t < 10000; t += 16) if (g.allow(t)) n++;
    expect(n).toBeGreaterThan(5);
    expect(maxInWindow(g.times)).toBeLessThanOrEqual(3);
    expect(BURST_GAP).toBeGreaterThanOrEqual(1000 / 3);
  });
  it('counts events in a window', () => {
    expect(maxInWindow([])).toBe(0);
    expect(maxInWindow([0, 100, 200, 1500, 1600])).toBe(3);
    expect(maxInWindow([5, 0, 2000], 10)).toBe(2);
  });
  it('fireworks never burst more than three times a second, at any intensity', () => {
    for (const intensity of EFFECT_INTENSITIES) {
      const sc = new Scene({ kind: 'fireworks', intensity, width: 1920, height: 1080, loop: true, duration: 0, seed: 7 });
      const bursts: number[] = [];
      let before = 0;
      for (let i = 0; i < 1200; i++) {
        sc.step(16);
        if (sc.guard.times.length !== before || sc.guard.times.length === 32) {
          const last = sc.guard.times[sc.guard.times.length - 1];
          if (bursts[bursts.length - 1] !== last) bursts.push(last);
          before = sc.guard.times.length;
        }
      }
      expect(bursts.length).toBeGreaterThan(3);
      expect(maxInWindow(bursts)).toBeLessThanOrEqual(3);
    }
  });
});

describe('motion', () => {
  it('shakes a few pixels, decaying to nothing', () => {
    let peak = 0;
    for (let t = 0; t < 3000; t += 10) {
      const m = motionAt({ kind: 'earthquake', intensity: 'high' }, t, 3000, false)!;
      peak = Math.max(peak, Math.abs(m.x), Math.abs(m.y));
      expect(m.scale).toBe(1);
    }
    expect(peak).toBeGreaterThan(2);
    expect(peak).toBeLessThanOrEqual(MAX_SHAKE_PX);
    expect(motionAt({ kind: 'earthquake' }, 1200, 1200, false)).toBeNull();
    const late = motionAt({ kind: 'earthquake' }, 1150, 1200, false)!;
    expect(Math.abs(late.x)).toBeLessThan(0.2);
  });
  it('zooms in from smaller at the start and settles at full size', () => {
    const e: SlideEffect = { kind: 'zoom_in' };
    expect(motionAt(e, 0, 1000, false)!.scale).toBeCloseTo(0.94);
    expect(motionAt(e, 999, 1000, false)!.scale).toBeCloseTo(1, 3);
    expect(motionAt({ kind: 'zoom_out', when: 'start', intensity: 'low' }, 0, 1000, false)!.scale).toBeCloseTo(1.03);
    expect(motionAt(e, 1000, 1000, false)).toBeNull();
  });
  it('pulses in or out and back on results', () => {
    expect(motionAt({ kind: 'zoom_in', when: 'results', intensity: 'high' }, 500, 1000, false)!.scale).toBeCloseTo(1.1);
    expect(motionAt({ kind: 'zoom_out', when: 'close' }, 500, 1000, false)!.scale).toBeCloseTo(0.94);
    expect(motionAt({ kind: 'zoom_in', when: 'close' }, 0, 1000, false)!.scale).toBe(1);
  });
  it('breathes slowly in a loop', () => {
    const e: SlideEffect = { kind: 'zoom_in', when: 'loop' };
    expect(motionAt(e, 0, 0, true)!.scale).toBe(1);
    expect(motionAt(e, ZOOM_PERIOD / 2, 0, true)!.scale).toBeCloseTo(1.06);
    expect(motionAt(e, 999999, 0, true)).not.toBeNull();
    expect(motionAt({ kind: 'rain' }, 0, 1000, false)).toBeNull();
  });
});

/** A canvas context that records the calls. */
function fakeCtx() {
  const calls: Record<string, number> = {};
  const grad = { addColorStop: () => {} } as unknown as CanvasGradient;
  const count = (k: string) => () => void (calls[k] = (calls[k] ?? 0) + 1);
  const ctx: Ctx & { calls: Record<string, number> } = {
    calls,
    globalAlpha: 1, fillStyle: '', strokeStyle: '', lineWidth: 1, lineCap: 'butt', font: '', textAlign: 'start', textBaseline: 'alphabetic',
    fillText: count('fillText'),
    save: count('save'), restore: count('restore'), clearRect: count('clearRect'), fillRect: count('fillRect'),
    beginPath: count('beginPath'), closePath: count('closePath'), moveTo: count('moveTo'), lineTo: count('lineTo'),
    quadraticCurveTo: count('quadraticCurveTo'), arc: count('arc'), ellipse: count('ellipse'), fill: count('fill'), stroke: count('stroke'),
    translate: count('translate'), rotate: count('rotate'), scale: count('scale'),
    createLinearGradient: () => (count('linear')(), grad), createRadialGradient: () => (count('radial')(), grad),
  };
  return ctx;
}

const SCENES = EFFECT_KINDS.filter((k) => !onContent(k)) as SceneKind[];

describe('scenes', () => {
  it('caps particles by kind, intensity and size', () => {
    expect(particleCap('confetti', 'medium', 1280, 720)).toBe(130);
    expect(particleCap('confetti', 'low', 1280, 720)).toBe(65);
    expect(particleCap('confetti', 'high', 7680, 4320)).toBe(312);
    expect(particleCap('confetti', 'low', 100, 100)).toBe(26);
    expect(particleCap('lava', 'high', 100, 100)).toBe(11);
    expect(particleCap('spotlights', 'low', 1920, 1080)).toBe(2);
    expect(particleCap('fireworks', 'high', 99999, 99999)).toBeLessThanOrEqual(HARD_CAP);
  });
  it('draws every kind and stays within its cap', () => {
    for (const kind of SCENES) {
      for (const intensity of EFFECT_INTENSITIES) {
        const sc = new Scene({ kind, intensity, width: 1280, height: 720, loop: true, duration: 0, seed: 3, colors: ['#123456'], ink: '#333' });
        let most = 0;
        for (let i = 0; i < 400; i++) {
          sc.step(16);
          most = Math.max(most, sc.parts.length);
        }
        expect(most).toBeLessThanOrEqual(sc.cap);
        const ctx = fakeCtx();
        sc.draw(ctx);
        expect(ctx.calls.clearRect).toBe(1);
        expect(ctx.calls.save).toBe(ctx.calls.restore);
        if (sc.ambient) expect(sc.parts.length).toBe(0);
        else expect(sc.parts.length, kind).toBeGreaterThan(0);
        expect(sc.done()).toBe(false);
      }
    }
  });
  it('ends a one-off run: emission stops and the last particles leave', () => {
    for (const kind of SCENES) {
      const sc = new Scene({ kind, width: 640, height: 360, loop: false, duration: 2000, seed: 9 });
      let frames = 0;
      while (!sc.done() && frames < 2000) {
        sc.step(50);
        frames++;
      }
      expect(sc.done(), kind).toBe(true);
      expect(sc.t).toBeLessThanOrEqual(6000 + 50);
      expect(sc.emitting).toBe(false);
    }
  });
  it('fades ambient one-off scenes in and out', () => {
    const sc = new Scene({ kind: 'sunshine', width: 800, height: 450, loop: false, duration: 3000 });
    expect(sc.envelope()).toBe(0);
    const ctx = fakeCtx();
    sc.draw(ctx);
    expect(ctx.calls.save).toBeUndefined();
    sc.advance(300);
    expect(sc.envelope()).toBeCloseTo(0.5);
    sc.advance(1500);
    expect(sc.envelope()).toBe(1);
    sc.advance(2600);
    expect(sc.envelope()).toBeCloseTo(0.4);
    sc.advance(3000);
    expect(sc.done()).toBe(true);
  });
  it('clamps long gaps (hidden tab) and negative steps', () => {
    const sc = new Scene({ kind: 'rain', width: 800, height: 450, loop: true, duration: 0 });
    sc.step(60000);
    expect(sc.t).toBe(50);
    sc.step(-5);
    expect(sc.t).toBe(50);
    sc.resize(1600, 900);
    expect(sc.o.width).toBe(1600);
    // advance never runs more than 8 s at once.
    sc.advance(1e9);
    expect(sc.t).toBeLessThanOrEqual(8050 + 50);
  });
  it('is the same for the same seed', () => {
    const a = new Scene({ kind: 'confetti', width: 800, height: 450, loop: true, duration: 0, seed: 42 });
    const b = new Scene({ kind: 'confetti', width: 800, height: 450, loop: true, duration: 0, seed: 42 });
    a.advance(1000);
    b.advance(1000);
    expect(a.parts.map((p) => p.x)).toEqual(b.parts.map((p) => p.x));
    const r = seeded(1);
    const v = r();
    expect(v).toBeGreaterThanOrEqual(0);
    expect(v).toBeLessThan(1);
  });
  it('makes still pictures for reduced motion', () => {
    for (const kind of SCENES) {
      const sc = stillScene({ kind, width: 800, height: 450, loop: false, duration: 1000 });
      expect(sc.o.loop).toBe(true);
      expect(sc.t).toBeGreaterThan(2000);
      if (!sc.ambient) expect(sc.parts.length, kind).toBeGreaterThan(0);
    }
  });
  it('reads theme colours with fallbacks', () => {
    expect(themeColors((n) => (n === '--chart-1' ? ' #111111 ' : n === '--muted' ? '#222' : ''))).toEqual({ colors: ['#111111'], ink: '#222' });
    const none = themeColors(() => '');
    expect(none.colors.length).toBeGreaterThan(3);
    expect(none.ink).toBe('#6e7191');
  });
});
