<script lang="ts">
  import { flip } from 'svelte/animate';
  import type { PointsResult } from '../lib/types';
  import { barFraction } from '../lib/chart';
  import { formatNumber } from '../lib/format';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  let { points, budget = 100, lang = 'en', size = 'md' }: { points: PointsResult[]; budget?: number; lang?: string; size?: string } = $props();
  const max = $derived(Math.max(0.0001, ...points.map((p) => p.average)));
</script>

<div class="pts {size}">
  <ol>
    {#each points as p, i (p.id)}
      <li animate:flip={{ duration: 700 }}>
        <div class="head"><span class="lbl">{p.label}</span><strong>{formatNumber(p.average, lang, 1)}</strong></div>
        <div class="track"><div class="fill" style:width="{barFraction(p.average, max) * 100}%" style:background="var(--chart-{(i % 6) + 1})"></div></div>
      </li>
    {/each}
  </ol>
  <p class="note">{ta('results.pointsNote', { budget })}</p>
  <table class="sr-only">
    <caption>{ta('a11y.resultsTable')}</caption>
    <thead><tr><th>{ta('a11y.option')}</th><th>{ta('results.avgPoints')}</th><th>{ta('results.totalPoints')}</th></tr></thead>
    <tbody>{#each points as p (p.id)}<tr><td>{p.label}</td><td>{p.average}</td><td>{p.total}</td></tr>{/each}</tbody>
  </table>
</div>

<style>
  .pts { --fs: 1rem; font-size: var(--fs); width: 100%; }
  .pts.lg { --fs: var(--stage-fs, clamp(1rem, 2vw, 2.1rem)); }
  ol { list-style: none; padding: 0; margin: 0; display: grid; gap: 0.75em; }
  .head { display: flex; justify-content: space-between; gap: 1em; font-weight: 650; margin-bottom: 0.25em; }
  .head strong { font-variant-numeric: tabular-nums; font-size: 1.15em; }
  .lbl { overflow-wrap: anywhere; }
  .track { height: 0.8em; background: var(--surface-3); border-radius: 999px; overflow: hidden; }
  .fill { height: 100%; border-radius: inherit; transition: width 0.8s var(--ease); }
  .note { margin: 0.7em 0 0; color: var(--muted); font-size: 0.8em; text-align: end; }
</style>
