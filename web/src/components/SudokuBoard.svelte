<script lang="ts">
  import type { SudokuGrid } from '../lib/types';

  // A read-only sudoku grid (editor preview, big screen): givens in bold,
  // filled cells in the accent colour, popping in when fresh (not with
  // reduced motion). It is a table, so screen readers can read it cell by
  // cell; `label` is its caption. `digits` overrides the cells shown
  // (default: the puzzle).
  let { grid, digits, given, fresh, label, emptyText = '' }: {
    grid: SudokuGrid; digits?: string; given?: string; fresh?: Set<number>; label: string; emptyText?: string;
  } = $props();

  const n = $derived(grid.size);
  const shown = $derived(digits ?? grid.puzzle);
  const base = $derived(given ?? grid.puzzle);
  const rows = $derived(Array.from({ length: n }, (_, r) => Array.from({ length: n }, (_, c) => r * n + c)));
</script>

<table class="sdk" style:--n={n}>
  <caption class="sr-only">{label}</caption>
  <tbody>
    {#each rows as row, r (r)}
      <tr>
        {#each row as i (i)}
          {@const d = shown[i] ?? '0'}
          <td class:given={base[i] !== '0'} class:filled={base[i] === '0' && d !== '0'} class:fresh={fresh?.has(i)}
            class:bc={(i % n) % grid.box_cols === grid.box_cols - 1 && i % n !== n - 1} class:br={r % grid.box_rows === grid.box_rows - 1 && r !== n - 1}>
            {#if d !== '0'}{d}{:else}<span class="sr-only">{emptyText}</span>{/if}
          </td>
        {/each}
      </tr>
    {/each}
  </tbody>
</table>

<style>
  .sdk { border-collapse: collapse; width: 100%; table-layout: fixed; border: 3px solid var(--text); background: var(--surface); }
  td {
    aspect-ratio: 1; padding: 0; text-align: center; vertical-align: middle; border: 1px solid var(--border);
    font-size: calc(min(2.2rem, 60vw / var(--n))); font-weight: 600; color: var(--text); font-variant-numeric: tabular-nums;
  }
  td.bc { border-right: 3px solid var(--text); }
  td.br { border-bottom: 3px solid var(--text); }
  td.given { font-weight: 800; background: var(--surface-2, var(--surface)); }
  td.filled { color: var(--primary); }
  td.fresh { animation: pop 0.5s ease-out; }
  @keyframes pop { from { background: var(--primary-soft, var(--surface)); } }
  @media (prefers-reduced-motion: reduce) { td.fresh { animation: none; } }
</style>
