<script lang="ts">
  // A breakdown shown on the big screen after the presenter chose to show
  // it. It is a snapshot of the same suppressed table the results page
  // shows (row percentages for choice questions, mean and median for
  // scales) and does not update by itself.
  import { cellText, mergedNames, rowLabel, type Breakdown } from '../lib/breakdown';
  import { formatNumber } from '../lib/format';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  let { bd, lang }: { bd: Breakdown; lang: string } = $props();
  const tx = () => ({ noAnswer: ta('breakdown.noAnswer'), other: ta('breakdown.other'), total: ta('breakdown.total') });
  let rows = $derived([...bd.rows, bd.total]);
  const num = (v: number | undefined) => (v === undefined || v === null ? '–' : formatNumber(v, lang, 1));
</script>

<div class="board">
  <h1>{ta('breakdown.caption', { target: bd.statement_label ? `${bd.target.title} – ${bd.statement_label}` : bd.target.title, source: bd.source.title })}</h1>
  {#if bd.suppressed}
    <p class="note">{ta('breakdown.suppressed', { min: bd.min_group })}</p>
  {:else}
    <table>
      <thead>
        <tr>
          <th scope="col">{ta('breakdown.group')}</th>
          {#each bd.columns as c (c.id)}<th scope="col" class="num">{c.label}</th>{/each}
          <th scope="col" class="num">{ta('breakdown.n')}</th>
          {#if bd.kind === 'scale'}
            <th scope="col" class="num">{ta('breakdown.mean')}</th>
            <th scope="col" class="num">{ta('breakdown.median')}</th>
          {/if}
        </tr>
      </thead>
      <tbody>
        {#each rows as r (r.key)}
          <tr class={r.kind}>
            <th scope="row">{rowLabel(r, tx())}{#if r.kind === 'other' && r.merged?.length}<span class="merged">{mergedNames(r, ta('breakdown.noAnswer'))}</span>{/if}</th>
            {#each bd.columns as c, j (c.id)}<td class="num">{cellText(r, j, bd.kind === 'scale' ? 'count' : 'row', lang)}</td>{/each}
            <td class="num">{formatNumber(r.n, lang)}</td>
            {#if bd.kind === 'scale'}
              <td class="num">{num(r.mean)}</td>
              <td class="num">{num(r.median)}</td>
            {/if}
          </tr>
        {/each}
      </tbody>
    </table>
    <p class="note">{bd.kind === 'scale' ? ta('breakdown.boardScale', { min: bd.min_group }) : ta('breakdown.boardChoice', { min: bd.min_group })}</p>
  {/if}
</div>

<style>
  .board { height: 100%; padding: 4vh 5vw max(4vh, var(--ctl-reserve, 0px)); display: grid; align-content: start; gap: 3vh; overflow: auto; background: var(--bg-gradient, var(--bg)); color: var(--text); }
  h1 { font-size: clamp(1.4rem, 3.2vw, 4rem); margin: 0; }
  table { border-collapse: collapse; font-size: clamp(1rem, 1.8vw, 2.4rem); width: 100%; }
  th, td { padding: 0.35em 0.6em; border-bottom: 1px solid color-mix(in srgb, var(--text) 25%, transparent); text-align: start; }
  .num { text-align: end; font-variant-numeric: tabular-nums; }
  tr.total th, tr.total td { font-weight: 800; border-top: 3px solid var(--text); }
  .merged { display: block; font-size: 0.6em; font-weight: 400; opacity: 0.85; }
  .note { font-size: clamp(0.9rem, 1.4vw, 1.8rem); margin: 0; opacity: 0.9; }
</style>
