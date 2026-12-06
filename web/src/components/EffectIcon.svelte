<script lang="ts">
  // A small picture of each visual effect for the effect picker: simple
  // hand-drawn shapes in the text colour with the theme's primary colour
  // as an accent. Decorative: the tile's text names the effect.
  import type { EffectKind } from '../lib/effects';

  let { kind, size = 32 }: { kind: EffectKind | ''; size?: number } = $props();
</script>

<svg class="fxi" width={size} height={size} viewBox="0 0 32 32" aria-hidden="true" focusable="false" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
  {#if kind === ''}
    <circle cx="16" cy="16" r="10" /><path d="M9 23 23 9" />
  {:else if kind === 'confetti'}
    <path d="M6 26 12 10l10 10z" /><path class="a" d="M17 6l2 2M24 9l3-1M22 14l3 1M15 4v2" />
  {:else if kind === 'fireworks'}
    <path class="a" d="M16 6v5M16 21v5M6 16h5M21 16h5M9 9l3.5 3.5M19.5 19.5 23 23M23 9l-3.5 3.5M12.5 19.5 9 23" /><circle cx="16" cy="16" r="1.6" fill="currentColor" />
  {:else if kind === 'rain'}
    <path d="M8 14a6 6 0 0 1 11-3 4.5 4.5 0 0 1 5 7H9a4 4 0 0 1-1-4z" /><path class="a" d="M11 22l-1 3M16 22l-1 3M21 22l-1 3" />
  {:else if kind === 'snow'}
    <path d="M16 5v22M6.5 10.5l19 11M6.5 21.5l19-11" /><path class="a" d="M13 7l3 3 3-3M13 25l3-3 3 3" />
  {:else if kind === 'bubbles'}
    <circle cx="12" cy="19" r="6" /><circle class="a" cx="22" cy="10" r="4" /><circle cx="23" cy="22" r="2" />
  {:else if kind === 'earthquake'}
    <path d="M4 16h5l2-6 4 12 3-9 2 3h8" /><path class="a" d="M7 25h18" />
  {:else if kind === 'lava'}
    <path d="M5 24c3-2 5 2 8 0s5-2 8 0 4 1 6 0" /><circle class="a" cx="12" cy="15" r="3.5" /><circle class="a" cx="21" cy="10" r="2.5" />
  {:else if kind === 'spotlights'}
    <path d="M9 27 13 6M23 27 19 6" /><path class="a" d="M11 6h4M17 6h4" />
  {:else if kind === 'sunshine'}
    <circle class="a" cx="10" cy="10" r="4" /><path d="M16 12l10 3M14 16l8 8M10 17l1 10M17 7l9-2" />
  {:else if kind === 'leaves'}
    <path d="M7 24C7 13 14 7 25 7c0 11-6 17-18 17z" /><path class="a" d="M7 24 18 13" />
  {:else if kind === 'zoom_in'}
    <rect x="9" y="9" width="14" height="14" rx="2" /><path class="a" d="M4 4l4 4M28 4l-4 4M4 28l4-4M28 28l-4-4" />
  {:else if kind === 'zoom_out'}
    <rect x="4" y="4" width="24" height="24" rx="2" /><path class="a" d="M10 10l3 3M22 10l-3 3M10 22l3-3M22 22l-3-3" />
  {:else if kind === 'hearts'}
    <path class="a" d="M16 26S5 19 5 12a5.5 5.5 0 0 1 11-1 5.5 5.5 0 0 1 11 1c0 7-11 14-11 14z" />
  {:else if kind === 'balloons'}
    <ellipse class="a" cx="13" cy="11" rx="5.5" ry="6.5" /><ellipse cx="21" cy="14" rx="4.5" ry="5.5" /><path d="M13 17.5c1 4-2 6 0 9M21 19.5c-1 3 1 4 0 7" />
  {:else if kind === 'streamers'}
    <path class="a" d="M6 5c4 3-2 6 2 9s-2 6 2 9" /><path d="M16 5c4 3-2 6 2 9s-2 6 2 9M25 7c3 3-2 5 1 8" />
  {:else if kind === 'sparkles'}
    <path class="a" d="M13 5l2 7 7 2-7 2-2 7-2-7-7-2 7-2z" /><path d="M24 19l1 3 3 1-3 1-1 3-1-3-3-1 3-1z" />
  {:else if kind === 'emoji'}
    <circle cx="16" cy="16" r="10" /><path class="a" d="M11.5 18.5a5.5 5.5 0 0 0 9 0" /><path d="M12.5 12.5v1M19.5 12.5v1" />
  {:else if kind === 'lightning'}
    <path d="M8 13a6 6 0 0 1 11-3 4.5 4.5 0 0 1 5 7" /><path class="a" d="M17 15l-4 6h5l-3 7" />
  {:else if kind === 'fog'}
    <path d="M5 11h16M9 16h18M5 21h14" /><path class="a" d="M23 11h4M21 21h6" />
  {:else if kind === 'petals'}
    <path class="a" d="M16 6c4 3 4 8 0 11-4-3-4-8 0-11z" /><path d="M8 18c4-1 7 1 8 5-4 1-7-1-8-5zM20 21c3 0 5 2 5 5-3 0-5-2-5-5z" />
  {:else if kind === 'aurora'}
    <path class="a" d="M4 12c5-6 9 2 14-3s8-2 10 0" /><path d="M4 18c5-5 9 2 14-2s8-2 10 0M7 24h18" />
  {:else if kind === 'bokeh'}
    <circle class="a" cx="11" cy="12" r="5" /><circle cx="22" cy="10" r="3" /><circle cx="20" cy="22" r="5.5" /><circle cx="9" cy="24" r="2" />
  {:else if kind === 'sweep'}
    <path d="M4 28 20 8M28 28 12 8" /><path class="a" d="M17 6l5 3M15 6l-5 3" />
  {:else if kind === 'drumroll'}
    <ellipse cx="16" cy="18" rx="10" ry="4" /><path d="M6 18v5c0 2 4.5 4 10 4s10-2 10-4v-5" /><path class="a" d="M10 4l4 10M22 4l-4 10" />
  {:else if kind === 'typewriter'}
    <path d="M6 9h12M12 9v14" /><path class="a" d="M22 9v14" />
  {:else if kind === 'reveal'}
    <rect x="9" y="7" width="18" height="12" rx="2" /><path class="a" d="M5 24h14M15 20l4 4-4 4" />
  {:else if kind === 'heartbeat'}
    <path d="M4 17h6l2-5 3 10 3-13 2 8h8" /><path class="a" d="M13 4a2.5 2.5 0 0 1 3 1 2.5 2.5 0 0 1 3-1" />
  {/if}
</svg>

<style>
  .fxi { flex: none; display: block; }
  .fxi .a { stroke: var(--primary); }
</style>
