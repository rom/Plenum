<script lang="ts">
  import { estimateWidth, layoutCloud, type PlacedWord } from '../lib/wordcloud';
  import type { WordCount } from '../lib/types';
  import { audienceT } from '../state/audience.svelte';
  import { getContext } from 'svelte';
  import { ZOOM_CONTEXT } from '../lib/zoom';
  const ta = audienceT();

  let {
    words,
    onword,
    hidden = [],
    maxFont,
    layout = '',
    seed = '',
    label,
  }: {
    words: WordCount[];
    onword?: (w: string) => void;
    hidden?: string[];
    maxFont?: number;
    /** Word orientation: 'horizontal', '' (mixed) or 'vertical'. */
    layout?: string;
    /** Seeds the orientation of words (the slide id), as in the exports. */
    seed?: string;
    /** Caption of the accessible table (defaults to "Results table"). */
    label?: string;
  } = $props();

  // The big screen's zoom (Screen and Embed views set it; 1 elsewhere).
  const zoomOf = getContext<(() => number) | undefined>(ZOOM_CONTEXT);
  const scale = $derived(zoomOf?.() ?? 1);

  let w = $state(0);
  let h = $state(0);
  let el: HTMLDivElement | undefined = $state();
  let fontsReady = $state(0);
  if (typeof document !== 'undefined' && document.fonts) document.fonts.ready.then(() => fontsReady++);

  // Real text metrics from a canvas using the stage's font; falls back to
  // the estimator in tests or when canvas is unavailable.
  let ctx: CanvasRenderingContext2D | null = null;
  function measure(text: string, size: number): number {
    if (!el) return estimateWidth(text, size);
    ctx ??= document.createElement('canvas').getContext('2d');
    if (!ctx) return estimateWidth(text, size);
    ctx.font = `800 ${size}px ${getComputedStyle(el).fontFamily}`;
    return ctx.measureText(text).width * 1.02 - size * 0.02 * text.length;
  }
  // Previous positions make the cloud grow in place instead of reshuffling.
  let prev = new Map<string, PlacedWord>();
  let lastSize = '';

  const placed = $derived.by(() => {
    void fontsReady;
    const size = `${Math.round(w / 40)}x${Math.round(h / 40)}:${layout}:${seed}:${scale}`;
    if (size !== lastSize) {
      prev = new Map();
      lastSize = size;
    }
    const all = [...words, ...hidden.map((x) => ({ text: x, count: 0 }))];
    const l = layoutCloud(
      all.filter((x) => x.count > 0),
      { width: w, height: h, previous: prev, maxFont, layout, seed, measure, scale },
    );
    prev = new Map(l.words.map((p) => [p.text, p]));
    return l.words;
  });
</script>

<div class="cloud" bind:this={el} bind:clientWidth={w} bind:clientHeight={h}>
  {#each placed as p (p.text)}
    <!-- Outer element moves (CSS translate property), inner one is centred and pops in. -->
    <span class="slot" style:translate="{p.x}px {p.y}px">
      {#if onword}
        <button type="button" class="word" class:up={p.rotate === 90} style:font-size="{p.size}px" style:color="var(--chart-{p.color + 1})" title={p.text} onclick={() => onword?.(p.text)}>{p.text}</button>
      {:else}
        <span class="word" class:up={p.rotate === 90} style:font-size="{p.size}px" style:color="var(--chart-{p.color + 1})">{p.text}</span>
      {/if}
    </span>
  {/each}
  <table class="sr-only">
    <!-- The table stays horizontal whatever the cloud layout. -->
    <caption>{label ?? ta('a11y.resultsTable')}</caption>
    <thead><tr><th>{ta('a11y.word')}</th><th>{ta('a11y.count')}</th></tr></thead>
    <tbody>{#each words as x (x.text)}<tr><td>{x.text}</td><td>{x.count}</td></tr>{/each}</tbody>
  </table>
</div>

<style>
  .cloud { position: relative; width: 100%; height: 100%; min-height: 220px; overflow: hidden; }
  .slot { position: absolute; left: 0; top: 0; width: 0; height: 0; transition: translate 0.9s var(--ease); }
  .word {
    position: absolute; left: 0; top: 0; transform: translate(-50%, -50%); white-space: nowrap; line-height: 1; font-weight: 800; letter-spacing: -0.02em;
    transition: font-size 0.9s var(--ease), opacity 0.4s;
    animation: grow 0.6s var(--ease) both;
    font-family: inherit; background: none; border: 0; padding: 0; margin: 0; cursor: default;
  }
  @keyframes grow { 0% { scale: 0.4; opacity: 0; } 60% { scale: 1.08; opacity: 1; } 100% { scale: 1; opacity: 1; } }
  /* Vertical words read bottom to top, rotated about their centre. */
  .word.up { transform: translate(-50%, -50%) rotate(-90deg); }
  button.word { cursor: pointer; border-radius: 6px; }
  @media (prefers-reduced-motion: reduce) {
    .slot, .word { transition: none; animation: none; }
  }
  button.word:hover { text-decoration: line-through; opacity: 0.7; }
</style>
