<script lang="ts">
  import type { NumberResult } from '../lib/types';
  import { histogramShares } from '../lib/chart';
  import { binLabel, formatValue, stepDecimals } from '../lib/interactive';
  import { sliderPercent } from '../lib/media';
  import { audienceT } from '../state/audience.svelte';
  import Icon from './Icon.svelte';
  const ta = audienceT();

  let {
    result,
    min = 0,
    max = 100,
    unit = '',
    step = 1,
    minLabel = '',
    maxLabel = '',
    lang = 'en',
    size = 'md',
    showCorrect = false,
  }: {
    result: NumberResult;
    min?: number;
    max?: number;
    unit?: string;
    step?: number;
    minLabel?: string;
    maxLabel?: string;
    lang?: string;
    size?: string;
    showCorrect?: boolean;
  } = $props();

  const dec = $derived(stepDecimals(step));
  const shares = $derived(histogramShares(result.bins.map((b) => b.count)));
  const target = $derived(showCorrect ? result.correct : undefined);
  const tol = $derived(result.tolerance ?? 0);
  const fmt = (v: number, extra = 0) => formatValue(v, lang, unit, dec + extra);
  const pct = (v: number) => sliderPercent(v, min, max);
  const every = $derived(result.bins.length > 11 ? Math.ceil(result.bins.length / 6) : 1);
  // When the mean and the target are close, their tags would overlap: lift the mean's tag one line.
  const stacked = $derived(target !== undefined && result.count > 0 && Math.abs(pct(target) - pct(result.mean)) < 14);
</script>

<div class="sr {size}">
  <dl class="stats">
    <div><dt>{ta('results.answers')}</dt><dd>{result.count}</dd></div>
    <div><dt>{ta('results.mean')}</dt><dd>{result.count ? fmt(result.mean, 1) : '–'}</dd></div>
    <div><dt>{ta('results.median')}</dt><dd>{result.count ? fmt(result.median, 1) : '–'}</dd></div>
    {#if target !== undefined}
      <div class="good"><dt>{ta('results.target')}</dt><dd>{fmt(target)}</dd></div>
      {#if result.mae !== undefined}<div><dt>{ta('results.mae')}</dt><dd>{fmt(result.mae, 1)}</dd></div>{/if}
      {#if result.within !== undefined}<div><dt>{ta('results.within', { value: fmt(tol) })}</dt><dd>{formatValue(result.within, lang, '', 1)}%</dd></div>{/if}
    {/if}
  </dl>
  {#if target !== undefined}
    <p class="correct"><Icon name="check" size={20} />{ta('results.targetWas', { value: fmt(target) })}</p>
  {/if}
  <div class="plot" aria-hidden="true">
    <div class="hist" class:stacked>
      {#each result.bins as b, i (i)}
        <div class="col"><span class="bar" style:height="{Math.max(b.count ? 3 : 0, shares[i] * 100)}%"></span></div>
      {/each}
      {#if target !== undefined}
        <span class="band" style:left="{pct(target - tol)}%" style:right="{100 - pct(target + tol)}%"></span>
        <span class="mark target" style:left="{pct(target)}%"><span class="tag">{ta('results.target')}</span></span>
      {/if}
      {#if result.count}
        <span class="mark mean" style:left="{pct(result.mean)}%"><span class="tag" class:lift={stacked}>{ta('results.mean')}</span></span>
        <span class="mark median" style:left="{pct(result.median)}%"></span>
      {/if}
    </div>
    <div class="axis">
      {#each result.bins as b, i (i)}<span class="tick">{i % every === 0 ? binLabel(b, lang, dec) : ''}</span>{/each}
    </div>
    {#if minLabel || maxLabel}<div class="ends"><span>{minLabel}</span><span>{maxLabel}</span></div>{/if}
  </div>
  <table class="sr-only">
    <caption>{ta('a11y.resultsTable')}</caption>
    <thead><tr><th>{ta('results.value')}</th><th>{ta('a11y.count')}</th></tr></thead>
    <tbody>{#each result.bins as b, i (i)}<tr><td>{binLabel(b, lang, dec)}</td><td>{b.count}</td></tr>{/each}</tbody>
  </table>
</div>

<style>
  .sr { --fs: 1rem; font-size: var(--fs); width: 100%; display: grid; gap: 0.9em; }
  .sr.lg { --fs: var(--stage-fs, clamp(1rem, 1.9vw, 2rem)); display: flex; flex-direction: column; height: 100%; min-height: 0; gap: 0.6em; }
  .sr.sm { --fs: 0.85rem; }
  .stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(7.5em, 1fr)); gap: 0.6em; margin: 0; }
  .sr.lg .stats { font-size: 0.75em; }
  .stats div { background: var(--surface-2); border-radius: var(--radius-sm); padding: 0.45em 0.6em; min-width: 0; }
  .stats .good { box-shadow: inset 0 0 0 2px var(--success); }
  dt { font-size: 0.72em; color: var(--muted); font-weight: 700; text-transform: uppercase; letter-spacing: 0.03em; }
  dd { margin: 0; font-weight: 820; font-size: 1.15em; font-variant-numeric: tabular-nums; overflow-wrap: break-word; }
  .correct { margin: 0; display: inline-flex; align-items: center; gap: 0.4em; justify-self: start; align-self: flex-start; padding: 0.3em 0.9em; border-radius: 999px; font-weight: 800;
    background: color-mix(in srgb, var(--success) 18%, var(--surface)); border: 2px solid var(--success); }
  .plot { display: flex; flex-direction: column; min-height: 0; }
  .sr.lg .plot { flex: 1; }
  .hist { position: relative; display: flex; align-items: flex-end; gap: 2px; height: 8em; border-bottom: 2px solid var(--border); margin-top: 1.4em; }
  .hist.stacked { margin-top: 2.6em; }
  /* A small minimum so the plot shrinks instead of running into the vote count below it on the big screen. */
  .sr.lg .hist { flex: 1; height: auto; min-height: 3em; }
  .col { flex: 1; height: 100%; display: flex; align-items: flex-end; }
  .bar { width: 100%; background: var(--chart-1); border-radius: 3px 3px 0 0; transition: height 0.8s var(--ease); }
  .band { position: absolute; top: 0; bottom: 0; background: color-mix(in srgb, var(--success) 22%, transparent); border-inline: 1px dashed var(--success); }
  .mark { position: absolute; top: 0; bottom: 0; width: 0; border-left: 3px solid var(--text); }
  .mark.target { border-color: var(--success); border-left-width: 4px; }
  .mark.median { border-left-style: dotted; opacity: 0.7; }
  .tag { position: absolute; bottom: 100%; transform: translateX(-50%); font-size: 0.65em; font-weight: 800; white-space: nowrap; background: var(--surface); padding: 0 0.3em; border-radius: 4px; }
  .mark.target .tag { color: var(--text); box-shadow: 0 0 0 2px var(--success); }
  .tag.lift { bottom: calc(100% + 1.4em); }
  .axis { display: flex; gap: 2px; }
  .tick { flex: 1; font-size: 0.62em; color: var(--muted); white-space: nowrap; overflow: visible; text-align: center; min-height: 1.3em; padding-top: 0.2em; }
  .ends { display: flex; justify-content: space-between; color: var(--muted); font-size: 0.75em; font-weight: 650; }
  @media (prefers-reduced-motion: reduce) { .bar { transition: none; } }
</style>
