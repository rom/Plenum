<script lang="ts">
  // Draws the blocks of a shared result (bars, columns, word cloud, list,
  // table, figures, points). Every figure is also text: bars carry their
  // value, the word cloud lists counts for screen readers, points are a
  // table. Works in print.
  import { barPercent, wordSize, type ShareBlock } from '../lib/resultshare';
  import { formatPercent } from '../lib/format';
  import { audienceLang, audienceT } from '../state/audience.svelte';
  import Icon from './Icon.svelte';
  const ta = audienceT();
  const alang = audienceLang();

  let { blocks }: { blocks: ShareBlock[] } = $props();
  const maxWord = (b: ShareBlock) => Math.max(1, ...(b.words ?? []).map((w) => w.count));
</script>

{#each blocks as b, i (i)}
  <div class="blk {b.kind}">
    {#if b.title}<h4>{b.title}</h4>{/if}
    {#if b.kind === 'bars' || b.kind === 'columns'}
      <ul class="bars" class:cols={b.kind === 'columns'}>
        {#each b.bars ?? [] as bar, j (j)}
          <li class:hl={bar.highlight}>
            <span class="lbl">
              {#if bar.highlight}<Icon name="check" size={16} /><span class="sr-only">{ta('rshare.correct')}: </span>{/if}{bar.label}
            </span>
            <span class="track" aria-hidden="true"><span class="fill" style:width="{barPercent(bar.value, b.max)}%"></span></span>
            <span class="val">{bar.display}</span>
          </li>
        {/each}
      </ul>
    {:else if b.kind === 'words'}
      <ul class="cloud">
        {#each b.words ?? [] as w (w.text)}
          <li style:font-size="{wordSize(w.count, maxWord(b))}rem">{w.text}<span class="sr-only"> ({w.count})</span></li>
        {/each}
      </ul>
    {:else if b.kind === 'list'}
      <ul class="items">
        {#each b.items ?? [] as it, j (j)}<li>{it}</li>{/each}
      </ul>
    {:else if b.kind === 'table'}
      <div class="tablewrap">
        <table>
          {#if b.head?.length}
            <thead><tr>{#each b.head as h, j (j)}<th scope="col">{h}</th>{/each}</tr></thead>
          {/if}
          <tbody>
            {#each b.rows ?? [] as row, j (j)}
              <tr>{#each row as c, k (k)}{#if k === 0}<th scope="row">{c}</th>{:else}<td>{c}</td>{/if}{/each}</tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else if b.kind === 'stats'}
      <dl class="stats">
        {#each b.rows ?? [] as row, j (j)}<div><dt>{row[0]}</dt><dd>{row[1]}</dd></div>{/each}
      </dl>
    {:else if b.kind === 'plot'}
      <div class="tablewrap">
        <table>
          <thead>
            <tr>
              <th scope="col">{ta('a11y.option')}</th>
              <th scope="col">{b.x_label || 'X'}</th>
              <th scope="col">{b.y_label || 'Y'}</th>
            </tr>
          </thead>
          <tbody>
            {#each b.points ?? [] as p, j (j)}
              <tr><th scope="row">{p.label || j + 1}</th><td>{formatPercent(p.x * 100, alang())}</td><td>{formatPercent(p.y * 100, alang())}</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
    {#if b.more}<p class="more">{ta('rshare.more', { count: b.more })}</p>{/if}
  </div>
{/each}

<style>
  .blk { margin: 0 0 1rem; break-inside: avoid; }
  h4 { margin: 0 0 0.4rem; font-size: 0.95rem; }
  /* One set of columns for all rows of a chart (subgrid): every track starts and ends at the same place, whatever the width of a row's label or value. */
  /* ul.bars: the block around it also has the class "bars" (its kind). */
  ul.bars { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: minmax(8rem, 2fr) 3fr minmax(6.5rem, auto); gap: 0.35rem 0.6rem; }
  ul.bars > li { grid-column: 1 / -1; display: grid; grid-template-columns: subgrid; align-items: center; }
  .lbl { display: inline-flex; gap: 0.3rem; align-items: center; overflow-wrap: anywhere; }
  .hl .lbl { font-weight: 700; }
  .track { height: 1rem; background: var(--surface-3); border-radius: 999px; overflow: hidden; print-color-adjust: exact; -webkit-print-color-adjust: exact; }
  .fill { display: block; height: 100%; background: var(--primary); border-radius: 999px; }
  .hl .fill { background: var(--success); }
  .val { font-variant-numeric: tabular-nums; text-align: right; }
  .cloud { list-style: none; margin: 0; padding: 0.5rem 0; display: flex; flex-wrap: wrap; gap: 0.2rem 0.9rem; align-items: baseline; line-height: 1.2; }
  .cloud li { font-weight: 700; color: var(--primary); }
  .items { margin: 0; padding-left: 1.2rem; display: grid; gap: 0.3rem; }
  .tablewrap { overflow-x: auto; }
  table { border-collapse: collapse; width: 100%; font-size: 0.92rem; }
  th, td { text-align: left; padding: 0.35rem 0.5rem; border-bottom: 1px solid var(--border); }
  tbody th { font-weight: 500; }
  .stats { display: flex; flex-wrap: wrap; gap: 0.5rem 1.5rem; margin: 0; }
  .stats div { display: grid; }
  .stats dt { font-size: 0.85rem; color: var(--muted); }
  .stats dd { margin: 0; font-weight: 700; font-size: 1.15rem; }
  .more { color: var(--muted); margin: 0.3rem 0 0; font-size: 0.9rem; }
</style>
