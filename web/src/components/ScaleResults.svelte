<script lang="ts">
  import type { StatementResult } from '../lib/types';
  import { histogramShares, scalePosition } from '../lib/chart';
  import { formatNumber } from '../lib/format';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  let {
    statements,
    min = 1,
    max = 5,
    minLabel = '',
    maxLabel = '',
    lang = 'en',
    size = 'md',
  }: { statements: StatementResult[]; min?: number; max?: number; minLabel?: string; maxLabel?: string; lang?: string; size?: string } = $props();
</script>

<div class="scale {size}">
  <div class="ends" aria-hidden="true"><span>{min} {minLabel}</span><span>{maxLabel} {max}</span></div>
  <ul>
    {#each statements as s, i (s.id)}
      <li>
        <div class="head"><span class="lbl">{s.label}</span><strong>{s.count ? formatNumber(s.average, lang, 1) : '–'}</strong></div>
        <div class="rail">
          <div class="hist" aria-hidden="true">
            {#each histogramShares(s.histogram) as share, k (k)}
              <span style:height="{Math.max(4, share * 100)}%" style:background="var(--chart-{(i % 6) + 1})" style:opacity={0.25 + share * 0.6}></span>
            {/each}
          </div>
          <div class="line"></div>
          {#if s.count}<div class="marker" style:left="{scalePosition(s.average, min, max) * 100}%" style:background="var(--chart-{(i % 6) + 1})"></div>{/if}
        </div>
      </li>
    {/each}
  </ul>
  <table class="sr-only">
    <caption>{ta('a11y.resultsTable')}</caption>
    <thead><tr><th>{ta('editor.statement')}</th><th>{ta('screen.average')}</th><th>{ta('a11y.count')}</th></tr></thead>
    <tbody>{#each statements as s (s.id)}<tr><td>{s.label}</td><td>{s.average}</td><td>{s.count}</td></tr>{/each}</tbody>
  </table>
</div>

<style>
  .scale { --fs: 1rem; font-size: var(--fs); width: 100%; }
  .scale.lg { --fs: var(--stage-fs, clamp(1rem, 1.9vw, 2rem)); }
  .ends { display: flex; justify-content: space-between; color: var(--muted); font-size: 0.85em; font-weight: 600; margin-bottom: 0.6em; }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 1.2em; }
  .head { display: flex; justify-content: space-between; gap: 1em; font-weight: 650; margin-bottom: 0.3em; }
  .head strong { font-size: 1.3em; font-variant-numeric: tabular-nums; }
  .rail { position: relative; height: 3.2em; }
  .hist { position: absolute; inset: 0 0 0.9em; display: flex; align-items: flex-end; gap: 4px; }
  .hist span { flex: 1; border-radius: 4px 4px 0 0; transition: height 0.8s var(--ease); }
  .line { position: absolute; left: 0; right: 0; bottom: 0.55em; height: 4px; border-radius: 4px; background: var(--surface-3); }
  .marker { position: absolute; bottom: 0; width: 1.3em; height: 1.3em; border-radius: 50%; transform: translateX(-50%); border: 3px solid var(--surface); box-shadow: var(--shadow); transition: left 0.9s var(--ease); }
</style>
