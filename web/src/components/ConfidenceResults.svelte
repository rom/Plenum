<script lang="ts">
  import type { ConfidenceResult, OptionResult } from '../lib/types';
  import { formatNumber } from '../lib/format';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  // Confidence paired with the answer: correct/incorrect × confident/unsure
  // (once the answer is known) and the mean confidence per option.
  let { result, options = [], size = 'md', lang = 'en' }: { result: ConfidenceResult; options?: OptionResult[]; size?: string; lang?: string } = $props();

  const g = $derived(result.grid);
  const label = (id: string) => {
    const o = options.find((x) => x.id === id);
    return o ? o.label || o.alt || id : id;
  };
</script>

<div class="conf {size}">
  <p class="summary">{ta('results.confidenceRated', { count: result.rated })}</p>
  {#if g}
    <table class="grid">
      <caption>{ta('results.confidenceGrid')}</caption>
      <thead><tr><td></td><th scope="col">{ta('results.confident')}</th><th scope="col">{ta('results.unsure')}</th></tr></thead>
      <tbody>
        <tr><th scope="row">{ta('results.correct')}</th><td class="good">{g.confident_right}</td><td>{g.unsure_right}</td></tr>
        <tr><th scope="row">{ta('results.incorrect')}</th><td class="warn">{g.confident_wrong}</td><td>{g.unsure_wrong}</td></tr>
      </tbody>
    </table>
    {#if g.confident_wrong > 0}<p class="note">{ta('results.confidentWrongHint', { count: g.confident_wrong })}</p>{/if}
  {/if}
  {#if result.options?.length && size !== 'sm'}
    <table class="data">
      <caption>{ta('results.confidencePerOption')}</caption>
      <thead><tr><th scope="col">{ta('a11y.option')}</th><th scope="col" class="num">{ta('a11y.count')}</th><th scope="col" class="num">{ta('results.meanConfidence')}</th></tr></thead>
      <tbody>
        {#each result.options as o (o.id)}
          <tr><th scope="row">{label(o.id)}</th><td class="num">{o.count}</td><td class="num">{formatNumber(o.mean, lang, 1)} / 4</td></tr>
        {/each}
      </tbody>
    </table>
  {/if}
</div>

<style>
  .conf { display: grid; gap: 0.5em; margin-top: 0.8em; width: 100%; font-size: 0.95rem; }
  .conf.lg { font-size: var(--stage-fs, clamp(1rem, 1.3vw, 1.5rem)); }
  .summary { margin: 0; color: var(--muted); }
  table { border-collapse: collapse; }
  caption { text-align: start; font-weight: 700; padding-bottom: 0.3em; }
  th, td { padding: 0.3em 0.7em; border: 1px solid var(--border); text-align: center; }
  .data th, .data td { text-align: start; border-width: 0 0 1px; }
  .data .num { text-align: end; }
  .grid td { font-weight: 800; font-size: 1.2em; min-width: 4em; }
  .good { background: color-mix(in srgb, var(--chart-1) 18%, transparent); }
  .warn { background: color-mix(in srgb, var(--danger) 18%, transparent); }
  .note { margin: 0; font-size: 0.85em; color: var(--muted); }
</style>
