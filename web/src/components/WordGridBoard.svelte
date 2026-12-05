<script lang="ts">
  import type { WordGrid, WordPlace } from '../lib/types';

  // A word search grid drawn as SVG (editor preview, big screen): the
  // letters, with a rounded band over each word in `places`. Words in
  // `fresh` are drawn in (not with reduced motion). The grid is a picture
  // of the word list next to it, which is what screen readers use: it
  // carries one summary label.
  let { grid, places = [], fresh, label }: { grid: WordGrid; places?: WordPlace[]; fresh?: Set<string>; label: string } = $props();

  const letters = $derived(grid.rows.map((r) => Array.from(r)));
  const colour = (i: number) => `var(--chart-${(i % 6) + 1})`;
</script>

<svg class="ws" viewBox="0 0 {grid.size} {grid.size}" role="img" aria-label={label}>
  <rect class="bg" x="0" y="0" width={grid.size} height={grid.size} rx="0.2" />
  {#each places as p, i (p.id)}
    <line class="band" class:fresh={fresh?.has(p.id)} x1={p.col + 0.5} y1={p.row + 0.5} x2={p.col2 + 0.5} y2={p.row2 + 0.5} style:stroke={colour(i)} />
  {/each}
  {#each letters as row, r (r)}
    {#each row as ch, c (c)}
      <text x={c + 0.5} y={r + 0.7}>{ch}</text>
    {/each}
  {/each}
</svg>

<style>
  .ws { width: 100%; height: auto; max-height: 100%; aspect-ratio: 1; display: block; font-family: var(--font-body, inherit); }
  .bg { fill: var(--surface); stroke: var(--border); stroke-width: 0.04; }
  text { font-size: 0.55px; font-weight: 700; text-anchor: middle; fill: var(--text); }
  .band { stroke-width: 0.78; stroke-linecap: round; opacity: 0.45; }
  .band.fresh { stroke-dasharray: 30; stroke-dashoffset: 30; animation: draw 0.8s ease-out forwards; }
  @keyframes draw { to { stroke-dashoffset: 0; } }
  @media (prefers-reduced-motion: reduce) { .band.fresh { animation: none; stroke-dashoffset: 0; } }
</style>
