<script lang="ts">
  import type { NumberResult } from '../lib/types';
  import { histogramShares } from '../lib/chart';
  import { binIndexOf, binLabel, formatValue, stepDecimals } from '../lib/interactive';
  import { audienceT } from '../state/audience.svelte';
  import Icon from './Icon.svelte';
  const ta = audienceT();

  let {
    result,
    unit = '',
    step = 1,
    lang = 'en',
    size = 'md',
    showCorrect = false,
  }: { result: NumberResult; unit?: string; step?: number; lang?: string; size?: string; showCorrect?: boolean } = $props();

  const dec = $derived(stepDecimals(step));
  const shares = $derived(histogramShares(result.bins.map((b) => b.count)));
  const correct = $derived(showCorrect ? result.correct : undefined);
  const hit = $derived(binIndexOf(result.bins, correct));
  const fmt = (v: number, extra = 0) => formatValue(v, lang, unit, dec + extra);
  // Label every bar when there are few, otherwise every other one.
  const every = $derived(result.bins.length > 10 ? 2 : 1);
</script>

<div class="num {size}">
  <dl class="stats">
    <div><dt>{ta('results.answers')}</dt><dd>{result.count}</dd></div>
    <div><dt>{ta('results.mean')}</dt><dd>{result.count ? fmt(result.mean, 1) : '–'}</dd></div>
    <div><dt>{ta('results.median')}</dt><dd>{result.count ? fmt(result.median, 1) : '–'}</dd></div>
    <div><dt>{ta('results.range')}</dt><dd>{result.count ? `${formatValue(result.min, lang, '', dec)}–${fmt(result.max)}` : '–'}</dd></div>
  </dl>
  {#if correct !== undefined}
    <p class="correct"><Icon name="check" size={20} />{ta('results.correctValue', { value: fmt(correct) })}</p>
  {/if}
  <div class="hist" aria-hidden="true">
    {#each result.bins as b, i (i)}
      <div class="col" class:hit={i === hit} class:dim={hit >= 0 && i !== hit}>
        <div class="area">
          <span class="bar" style:height="{Math.max(b.count ? 3 : 0, shares[i] * 85)}%"><span class="cnt">{b.count || ''}</span></span>
        </div>
        <span class="tick">{i % every === 0 ? binLabel(b, lang, dec) : ''}</span>
      </div>
    {/each}
  </div>
  <table class="sr-only">
    <caption>{ta('a11y.resultsTable')}</caption>
    <thead><tr><th>{ta('results.value')}</th><th>{ta('a11y.count')}</th></tr></thead>
    <tbody>{#each result.bins as b, i (i)}<tr><td>{binLabel(b, lang, dec)}</td><td>{b.count}</td></tr>{/each}</tbody>
  </table>
</div>

<style>
  .num { --fs: 1rem; font-size: var(--fs); width: 100%; display: grid; gap: 0.9em; }
  .num.lg { --fs: var(--stage-fs, clamp(1rem, 1.9vw, 2rem)); }
  .num.sm { --fs: 0.85rem; }
  .stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(8em, 1fr)); gap: 0.6em; margin: 0; }
  .stats div { background: var(--surface-2); border-radius: var(--radius-sm); padding: 0.45em 0.6em; min-width: 0; }
  dt { font-size: 0.72em; color: var(--muted); font-weight: 700; text-transform: uppercase; letter-spacing: 0.03em; }
  dd { margin: 0; font-weight: 820; font-size: 1.15em; font-variant-numeric: tabular-nums; overflow-wrap: break-word; }
  .correct { margin: 0; display: inline-flex; align-items: center; gap: 0.4em; justify-self: start; align-self: flex-start; padding: 0.3em 0.9em; border-radius: 999px; font-weight: 800;
    background: color-mix(in srgb, var(--success) 18%, var(--surface)); color: var(--text); border: 2px solid var(--success); animation: pop 0.5s var(--ease); }
  .num.lg { display: flex; flex-direction: column; height: 100%; min-height: 0; }
  .num.lg .stats { font-size: 0.75em; }
  .num.lg .stats dd { font-size: 1.3em; }
  .hist { display: flex; align-items: stretch; gap: 0.3em; height: 9em; }
  /* A small minimum so the plot shrinks instead of running into the vote count below it on the big screen. */
  .num.lg .hist { flex: 1; height: auto; min-height: 3.5em; }
  .col { flex: 1; min-width: 0; display: flex; flex-direction: column; text-align: center; transition: opacity 0.4s; }
  /* Dim the bars, not the axis labels, so the labels keep their contrast. */
  .col.dim .area { opacity: 0.7; filter: grayscale(0.85); }
  .area { flex: 1; position: relative; }
  .bar { position: absolute; left: 0; right: 0; bottom: 0; border-radius: 4px 4px 0 0; background: var(--chart-1); transition: height 0.8s var(--ease); }
  .cnt { position: absolute; left: 0; right: 0; bottom: 100%; font-size: 0.7em; font-weight: 750; color: var(--muted); font-variant-numeric: tabular-nums; }
  .col.hit .bar { background: var(--success); }
  .tick { font-size: 0.62em; color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-height: 1.3em; padding-top: 0.2em; }
</style>
