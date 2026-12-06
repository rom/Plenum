<script lang="ts">
  // A slide's visual effect: a canvas behind the slide content (particles,
  // lava, light) or a motion of the slide itself (shake, zoom) reported to
  // the parent through onmotion. Decorative only: hidden from assistive
  // technology, never takes pointer events. With reduced motion a particle
  // effect is a still picture and a motion is not shown at all; hidden
  // tabs pause; leaving the slide stops it (lib/effects.ts decides when).
  import { onDestroy, untrack } from 'svelte';
  import { FxDirector, isMotion, motionAt, Scene, stillScene, themeColors, type FxPlay, type Motion, type SceneKind, type SlideEffect } from '../lib/effects';

  let {
    effect: fxEffect,
    slide,
    active = true,
    off = false,
    results = false,
    closed = false,
    slideAt,
    skew = 0,
    deadline,
    variant = 'screen',
    onmotion,
  }: {
    effect: SlideEffect | undefined;
    /** The slide's id (a new id starts afresh). */
    slide: string;
    active?: boolean;
    off?: boolean;
    results?: boolean;
    closed?: boolean;
    /** When the slide opened (server ms). */
    slideAt?: number;
    /** Server time minus this device's time. */
    skew?: number;
    /** A quiz question's end (server ms): voting closes then. */
    deadline?: number;
    /** screen: behind a stage; phone: fixed to the viewport. */
    variant?: 'screen' | 'phone' | 'preview';
    onmotion?: (m: Motion | null) => void;
  } = $props();

  let canvas = $state<HTMLCanvasElement | null>(null);
  const director = new FxDirector();
  const mq = typeof matchMedia === 'function' ? matchMedia('(prefers-reduced-motion: reduce)') : null;
  let reduce = $state(!!mq?.matches);
  const onReduce = () => (reduce = !!mq?.matches);
  mq?.addEventListener?.('change', onReduce);

  // The quiz time running out closes voting without a new frame: wake up then.
  let tick = $state(0);
  $effect(() => {
    if (!deadline) return;
    const left = deadline - (Date.now() + skew);
    if (left <= 0) return;
    const id = setTimeout(() => tick++, Math.min(left + 30, 2 ** 31 - 1));
    return () => clearTimeout(id);
  });

  let current: FxPlay | null = null;
  let raf = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let scene: Scene | null = null;
  let started = 0;
  let resize: ResizeObserver | null = null;
  let last = 0;

  function stop() {
    cancelAnimationFrame(raf);
    raf = 0;
    clearTimeout(timer);
    resize?.disconnect();
    resize = null;
    scene = null;
    current = null;
    const ctx = canvas?.getContext('2d');
    if (ctx && canvas) ctx.clearRect(0, 0, canvas.width, canvas.height);
    onmotion?.(null);
  }

  function size(): { w: number; h: number } {
    const c = canvas!;
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    const w = Math.max(1, Math.round(c.clientWidth * dpr));
    const h = Math.max(1, Math.round(c.clientHeight * dpr));
    if (c.width !== w || c.height !== h) {
      c.width = w;
      c.height = h;
    }
    return { w, h };
  }

  function frame(now: number) {
    raf = 0;
    if (document.hidden || !current) return;
    const p = current;
    const t = now - started + p.offset;
    if (isMotion(fxEffect!.kind)) {
      const m = motionAt(fxEffect!, t, p.duration, p.loop);
      onmotion?.(m);
      if (!m) return stop();
    } else if (scene && canvas) {
      scene.step(Math.min(now - last, 50));
      const ctx = canvas.getContext('2d');
      if (ctx) scene.draw(ctx);
      if (scene.done()) return stop();
    }
    last = now;
    raf = requestAnimationFrame(frame);
  }

  function onVisible() {
    if (document.hidden || !current || reduce) return;
    // Resume without a jump: the hidden time does not count.
    last = performance.now();
    if (!raf) raf = requestAnimationFrame(frame);
  }
  if (typeof document !== 'undefined') document.addEventListener('visibilitychange', onVisible);

  function run(p: FxPlay, e: SlideEffect) {
    stop();
    current = p;
    started = performance.now();
    last = started;
    if (isMotion(e.kind)) {
      if (!reduce) raf = requestAnimationFrame(frame);
      return;
    }
    if (!canvas) return;
    const { w, h } = size();
    const css = getComputedStyle(canvas);
    const { colors, ink } = themeColors((n) => css.getPropertyValue(n));
    const opts = { kind: e.kind as SceneKind, intensity: e.intensity, width: w, height: h, loop: p.loop, duration: p.duration, seed: p.id, colors, ink };
    resize = typeof ResizeObserver === 'function' ? new ResizeObserver(() => {
      if (!scene || !canvas) return;
      const s = size();
      scene.resize(s.w, s.h);
      if (reduce) scene.draw(canvas.getContext('2d')!);
    }) : null;
    resize?.observe(canvas);
    if (reduce) {
      // A still picture for as long as the effect lasts.
      scene = stillScene(opts);
      const ctx = canvas.getContext('2d');
      if (ctx) scene.draw(ctx);
      if (!p.loop) timer = setTimeout(stop, Math.max(0, p.duration - p.offset));
      return;
    }
    scene = new Scene(opts);
    if (p.offset > 0) scene.advance(p.offset);
    if (!document.hidden) raf = requestAnimationFrame(frame);
  }

  $effect(() => {
    void tick;
    const now = Date.now() + skew;
    const isClosed = closed || (!!deadline && now >= deadline);
    const p = director.update(fxEffect, { slide, active, off, results, closed: isClosed, slideAt, now });
    const e = fxEffect;
    if (!p || !e) {
      if (current) stop();
      return;
    }
    if (p !== current) run(p, e);
  });

  // A change of reduced motion restarts the current run in the new mode.
  $effect(() => {
    void reduce;
    untrack(() => {
      if (current && fxEffect) run(current, fxEffect);
    });
  });

  onDestroy(() => {
    stop();
    mq?.removeEventListener?.('change', onReduce);
    if (typeof document !== 'undefined') document.removeEventListener('visibilitychange', onVisible);
  });
</script>

{#if fxEffect && !isMotion(fxEffect.kind)}
  <canvas bind:this={canvas} class="fx {variant}" aria-hidden="true"></canvas>
{/if}

<style>
  /* Behind the slide content and above its background (the stage is an isolated stacking context). */
  .fx { position: absolute; inset: 0; width: 100%; height: 100%; z-index: -1; pointer-events: none; }
  .fx.phone { position: fixed; }
</style>
