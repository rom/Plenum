<script lang="ts">
  import { art } from '../lib/artimg';
  import type { Point } from '../lib/types';
  import { heatCells } from '../lib/interactive';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  let { pins = [], heat, image = '', alt = '', size = 'md' }: { pins?: Point[]; heat?: number[]; image?: string; alt?: string; size?: string } = $props();
  const cells = $derived(heatCells(heat, 20));
  const uid = Math.random().toString(36).slice(2, 8);
</script>

<div class="pr {size}">
  <div class="board" class:blank={!image}>
    {#if image}<img use:art={image} {alt} draggable="false" />{/if}
    <svg viewBox="0 0 1 1" preserveAspectRatio="none" aria-hidden="true">
      <defs><filter id="blur-{uid}" x="-0.2" y="-0.2" width="1.4" height="1.4"><feGaussianBlur stdDeviation="0.025" /></filter></defs>
      <g filter="url(#blur-{uid})">
        {#each cells as c, i (i)}
          <rect x={c.x - c.size / 2} y={c.y - c.size / 2} width={c.size * 2} height={c.size * 2} fill="var(--accent)" style:opacity={0.15 + c.intensity * 0.6} />
        {/each}
      </g>
    </svg>
    {#each pins as p, i (i)}
      <span class="dot" style:left="{p.x * 100}%" style:top="{p.y * 100}%" aria-hidden="true"></span>
    {/each}
  </div>
  <p class="sr-only">{ta('results.pinsSummary', { count: pins.length })}</p>
</div>

<style>
  .pr { width: 100%; height: 100%; display: grid; place-items: center; min-height: 0; }
  .board { position: relative; max-width: 100%; max-height: 100%; border-radius: var(--radius); overflow: hidden; border: 2px solid var(--border); }
  .pr.md .board, .pr.sm .board { width: min(100%, 40rem); }
  .board img { display: block; max-width: 100%; max-height: 100%; width: auto; height: auto; }
  .pr.lg .board img { max-height: 62cqh; }
  .pr.md .board img, .pr.sm .board img { width: 100%; }
  .board.blank { aspect-ratio: 4 / 3; width: 100%; background: repeating-linear-gradient(0deg, var(--surface-2) 0 1px, transparent 1px 10%), repeating-linear-gradient(90deg, var(--surface-2) 0 1px, transparent 1px 10%), var(--surface); }
  .pr.lg .board.blank { width: auto; height: 62cqh; }
  svg { position: absolute; inset: 0; width: 100%; height: 100%; pointer-events: none; }
  rect { transition: opacity 0.8s var(--ease); }
  .dot { position: absolute; width: 0.7em; height: 0.7em; margin: -0.35em 0 0 -0.35em; border-radius: 50%; background: var(--accent); border: 2px solid var(--surface); box-shadow: 0 1px 3px #0006; animation: pop 0.4s var(--ease); }
</style>
