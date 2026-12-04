<script lang="ts">
  import type { NonogramClues } from '../lib/types';

  // A read-only nonogram (editor preview, big screen): the clues around a
  // grid whose filled cells are dark, or in the picture's colours when
  // `colors` are given; fresh cells pop in (not with reduced motion) and
  // `stuck` cells (the editor's line-solver warning) are hatched. It is a
  // table with the clues as row and column headers, so screen readers can
  // read it cell by cell; `label` is its caption.
  let { grid, cells, colors, fresh, stuck, label, filledText, emptyText = '', stuckText = '' }: {
    grid: NonogramClues; cells?: string; colors?: string[]; fresh?: Set<number>; stuck?: Set<number>;
    label: string; filledText: string; emptyText?: string; stuckText?: string;
  } = $props();

  const shown = $derived(cells ?? grid.cells ?? '');
  const rows = $derived(Array.from({ length: grid.rows }, (_, r) => Array.from({ length: grid.cols }, (_, c) => r * grid.cols + c)));
  const clue = (c: number[] | undefined) => (c?.length ? c : [0]);
</script>

<table class="ngb" style:--cols={grid.cols}>
  <caption class="sr-only">{label}</caption>
  <thead>
    <tr>
      <td class="corner"></td>
      {#each grid.col_clues as c, k (k)}
        <th scope="col" class="cc">{#each clue(c) as v, j (j)}<span>{v}</span>{/each}</th>
      {/each}
    </tr>
  </thead>
  <tbody>
    {#each rows as row, r (r)}
      <tr>
        <th scope="row" class="rc">{clue(grid.row_clues[r]).join(' ')}</th>
        {#each row as i (i)}
          {@const on = shown[i] === '1'}
          <td class:on class:fresh={fresh?.has(i)} class:stuck={stuck?.has(i)} class:b5={i % grid.cols % 5 === 4 && i % grid.cols !== grid.cols - 1} class:r5={r % 5 === 4 && r !== grid.rows - 1}
            style:--color={on ? colors?.[i] || null : null}>
            <span class="sr-only">{on ? filledText : emptyText}{stuck?.has(i) ? ', ' + stuckText : ''}</span>
          </td>
        {/each}
      </tr>
    {/each}
  </tbody>
</table>

<style>
  .ngb { border-collapse: collapse; table-layout: fixed; width: 100%; font-variant-numeric: tabular-nums; }
  .corner { border: 0; }
  th { font-weight: 700; color: var(--text); padding: 0 0.25em; font-size: calc(min(1.1rem, 40vw / var(--cols))); }
  .cc { vertical-align: bottom; text-align: center; line-height: 1.15; }
  .cc span { display: block; }
  .rc { text-align: right; white-space: nowrap; width: 18%; }
  td { aspect-ratio: 1; padding: 0; border: 1px solid var(--border); background: var(--surface); }
  tbody tr:first-child td { border-top: 2px solid var(--text); }
  tbody tr:last-child td { border-bottom: 2px solid var(--text); }
  th + td { border-left: 2px solid var(--text); }
  td:last-child { border-right: 2px solid var(--text); }
  td.b5 { border-right: 2px solid var(--text); }
  td.r5 { border-bottom: 2px solid var(--text); }
  td.on { background: var(--color, var(--text)); }
  td.stuck { background-image: repeating-linear-gradient(45deg, transparent 0 3px, var(--warning, var(--danger)) 3px 5px); }
  td.fresh { animation: pop 0.5s ease-out; }
  @keyframes pop { from { background: var(--primary); } }
  @media (prefers-reduced-motion: reduce) { td.fresh { animation: none; } }
</style>
