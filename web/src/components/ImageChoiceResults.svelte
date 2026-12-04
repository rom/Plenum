<script lang="ts">
  import { art } from '../lib/artimg';
  import type { OptionResult } from '../lib/types';
  import { barFraction, roundPercents } from '../lib/chart';
  import AnimatedNumber from './AnimatedNumber.svelte';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  let { options, chart = 'bars', size = 'md', lang = 'en' }: { options: OptionResult[]; chart?: string; size?: 'sm' | 'md' | 'lg'; lang?: string } = $props();

  const counts = $derived(options.map((o) => o.count));
  const pcts = $derived(roundPercents(counts));
  const max = $derived(Math.max(1, ...counts));
  const color = (i: number) => `var(--chart-${(i % 6) + 1})`;
  // The visible name of an option: its label, else its alt text.
  const name = (o: OptionResult) => o.label || o.alt || '';
</script>

<div class="ic {size}">
  {#if chart === 'columns'}
    <div class="cols" style:--n={options.length} aria-hidden="true">
      {#each options as o, i (o.id)}
        <div class="col">
          <div class="val"><AnimatedNumber value={pcts[i]} {lang} suffix="%" /></div>
          <div class="track"><div class="fill" style:height="{barFraction(o.count, max) * 100}%" style:background={color(i)}></div></div>
          {#if o.image}<img use:art={o.image} alt="" class="thumb" />{/if}
          {#if o.label}<div class="lbl">{o.label}</div>{/if}
        </div>
      {/each}
    </div>
  {:else}
    <ul class="bars" aria-hidden="true">
      {#each options as o, i (o.id)}
        <li>
          {#if o.image}<img use:art={o.image} alt="" class="thumb" />{:else}<span class="thumb"></span>{/if}
          <div class="body">
            {#if o.label}<div class="lbl">{o.label}</div>{/if}
            <div class="track"><div class="fill" style:width="{barFraction(o.count, max) * 100}%" style:background={color(i)}></div></div>
          </div>
          <div class="val"><AnimatedNumber value={pcts[i]} {lang} suffix="%" /></div>
        </li>
      {/each}
    </ul>
  {/if}
  <table class="sr-only">
    <caption>{ta('a11y.resultsTable')}</caption>
    <thead><tr><th>{ta('a11y.option')}</th><th>{ta('a11y.votes')}</th><th>{ta('a11y.percent')}</th></tr></thead>
    <tbody>
      {#each options as o, i (o.id)}<tr><td>{name(o)}</td><td>{o.count}</td><td>{pcts[i]}%</td></tr>{/each}
    </tbody>
  </table>
</div>

<style>
  .ic { --fs: 1rem; font-size: var(--fs); width: 100%; }
  .ic.lg { --fs: var(--stage-fs, clamp(1rem, 2vw, 2.1rem)); height: 100%; }
  .ic.sm { --fs: 0.85rem; }
  .bars { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.6em; }
  .bars li { display: grid; grid-template-columns: auto 1fr 3.6em; gap: 0.8em; align-items: center; }
  .thumb { width: 3.2em; height: 3.2em; object-fit: cover; border-radius: var(--radius-sm); background: var(--surface-2); display: block; }
  .body { display: grid; gap: 0.25em; min-width: 0; }
  .lbl { font-weight: 650; overflow-wrap: anywhere; }
  .track { background: var(--surface-3); border-radius: 999px; overflow: hidden; }
  .bars .track { height: 1.4em; }
  .fill { height: 100%; border-radius: inherit; transition: width 0.8s var(--ease), height 0.8s var(--ease); }
  .val { font-weight: 800; text-align: end; font-variant-numeric: tabular-nums; }
  .cols { display: grid; grid-template-columns: repeat(var(--n), minmax(0, 1fr)); gap: 1em; align-items: end; height: 100%; min-height: 12em; }
  .col { display: grid; grid-template-rows: auto 1fr auto auto; gap: 0.4em; height: 100%; text-align: center; justify-items: center; }
  .col .track { width: 100%; border-radius: var(--radius-sm) var(--radius-sm) 4px 4px; display: flex; align-items: flex-end; min-height: 6em; }
  .col .fill { width: 100%; border-radius: inherit; }
  .col .val { text-align: center; font-size: 1.2em; }
  .col .thumb { width: min(100%, 5em); height: auto; aspect-ratio: 4 / 3; }
  @media (prefers-reduced-motion: reduce) { .fill { transition: none; } }
</style>
