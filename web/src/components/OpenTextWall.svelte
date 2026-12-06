<script lang="ts">
  import { fly } from 'svelte/transition';
  import type { EntryView } from '../lib/types';
  import ReplyCount from './ReplyCount.svelte';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  let {
    entries,
    layout = 'cards',
    size = 'md',
    moderate,
    max = 60,
  }: { entries: EntryView[]; layout?: string; size?: string; moderate?: (id: string, status: string) => void; max?: number } = $props();
  const shown = $derived(entries.slice(0, max));
</script>

<ul class="wall {layout === 'list' ? 'list' : 'cards'} {size}">
  {#each shown as e, i (e.id)}
    <li class:pending={e.status === 'pending'} class:hidden={e.status === 'hidden'} in:fly={{ y: 16, duration: 400 }} style:--c="var(--chart-{(i % 6) + 1})">
      <p>{e.body}<ReplyCount count={e.count} /></p>
      {#if moderate}
        <div class="mod">
          {#if e.status !== 'visible'}<button class="btn sm" type="button" aria-label={ta('results.approve')} title={ta('results.approve')} onclick={() => moderate?.(e.id, 'visible')}>✓</button>{/if}
          {#if e.status !== 'hidden'}<button class="btn sm danger" type="button" aria-label={ta('results.hide')} title={ta('results.hide')} onclick={() => moderate?.(e.id, 'hidden')}>✕</button>{/if}
        </div>
      {/if}
    </li>
  {/each}
</ul>

<style>
  .wall { --fs: 1rem; list-style: none; margin: 0; padding: 0; font-size: var(--fs); width: 100%; }
  .wall.lg { --fs: var(--stage-fs, clamp(1rem, 1.7vw, 1.8rem)); }
  .cards { columns: 3 15em; column-gap: 1em; }
  .cards li { break-inside: avoid; margin-bottom: 1em; }
  .list { display: grid; gap: 0.6em; }
  li { background: var(--surface); color: var(--text); border-radius: var(--radius); padding: 0.9em 1.1em; box-shadow: var(--shadow); border-top: 5px solid var(--c); }
  li p { margin: 0; font-weight: 600; overflow-wrap: anywhere; white-space: pre-line; }
  li.pending { opacity: 0.75; border-top-style: dashed; }
  li.hidden { opacity: 0.45; text-decoration: line-through; }
  .mod { display: flex; gap: 0.4em; justify-content: flex-end; margin-top: 0.5em; }
</style>
