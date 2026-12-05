<script lang="ts">
  import type { CrosswordGrid } from '../lib/types';
  import { crosswordCells } from '../lib/puzzles';

  // A crossword grid drawn as SVG so it scales from a phone to the big
  // screen. Letters come from the grid (words in `shown`, or all when it
  // is undefined) or from `typed` (a participant's own answers by word id).
  // The grid is a picture of the clue list, which is what screen readers
  // use: it carries one summary label.
  let {
    grid,
    shown,
    typed = {},
    solved,
    active = '',
    fresh,
    label,
  }: {
    grid: CrosswordGrid;
    shown?: Set<string>;
    typed?: Record<string, string>;
    solved?: Set<string>;
    /** The word being edited (highlighted). */
    active?: string;
    /** Words that just appeared (animated unless reduced motion is on). */
    fresh?: Set<string>;
    label: string;
  } = $props();

  const cells = $derived([...crosswordCells(grid, shown).values()]);
  // A participant's own letters, placed along their words.
  const own = $derived.by(() => {
    const m = new Map<string, string>();
    for (const e of grid.entries) {
      const letters = Array.from((typed[e.id] ?? '').normalize('NFC').toUpperCase().replace(/[^\p{L}]/gu, ''));
      letters.slice(0, e.length).forEach((ch, k) => m.set(e.down ? `${e.row + k},${e.col}` : `${e.row},${e.col + k}`, ch));
    }
    return m;
  });
</script>

<svg class="cw" viewBox="-0.05 -0.05 {grid.width + 0.1} {grid.height + 0.1}" role="img" aria-label={label} style:aspect-ratio="{grid.width} / {grid.height}">
  {#each cells as c (c.row + ',' + c.col)}
    {@const key = c.row + ',' + c.col}
    {@const letter = c.letter ?? own.get(key)}
    {@const isActive = !!active && c.words.includes(active)}
    {@const done = !!solved && c.words.some((w) => solved.has(w))}
    {@const isNew = !!fresh && c.words.some((w) => fresh.has(w)) && !!c.letter}
    <g class="cell" class:active={isActive} class:done class:fresh={isNew}>
      <rect x={c.col} y={c.row} width="1" height="1" />
      {#if c.number}<text class="num" x={c.col + 0.06} y={c.row + 0.3}>{c.number}</text>{/if}
      {#if letter}<text class="ltr" class:mine={!c.letter} x={c.col + 0.5} y={c.row + 0.78}>{letter}</text>{/if}
    </g>
  {/each}
</svg>

<style>
  .cw { width: 100%; height: auto; max-height: 100%; display: block; font-family: var(--font-body, inherit); }
  rect { fill: var(--surface); stroke: var(--text); stroke-width: 0.04; }
  .active rect { fill: color-mix(in srgb, var(--primary) 18%, var(--surface)); }
  .done rect { fill: color-mix(in srgb, var(--success, var(--primary)) 16%, var(--surface)); }
  .num { font-size: 0.26px; fill: var(--text); }
  .ltr { font-size: 0.62px; font-weight: 700; text-anchor: middle; fill: var(--text); }
  .ltr.mine { fill: var(--primary); }
  .fresh .ltr { animation: pop 0.6s ease-out; transform-box: fill-box; transform-origin: center; }
  @keyframes pop { from { opacity: 0; transform: scale(0.3); } to { opacity: 1; transform: scale(1); } }
  @media (prefers-reduced-motion: reduce) { .fresh .ltr { animation: none; } }
</style>
