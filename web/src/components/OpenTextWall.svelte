<script lang="ts">
  import { fly } from 'svelte/transition';
  import type { EntryView } from '../lib/types';
  import { reducedMotion } from '../lib/artimg';
  import ReplyCount from './ReplyCount.svelte';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  let {
    entries,
    layout = 'cards',
    size = 'md',
    moderate,
    max = 60,
    offset = 0,
    onpick,
    picked = '',
  }: {
    entries: EntryView[];
    layout?: string;
    size?: string;
    moderate?: (id: string, status: string) => void;
    max?: number;
    /** The first answer shown (the presenter scrolled the big screen). */
    offset?: number;
    /** Makes each answer a button that zooms it on the big screen. */
    onpick?: (id: string, el: HTMLElement) => void;
    /** The answer zoomed now. */
    picked?: string;
  } = $props();
  const shown = $derived(entries.slice(offset, offset + max));
  const dur = reducedMotion() ? 0 : 400;
  const hint = 'wall-hint-' + Math.random().toString(36).slice(2, 9);
  // Space and Enter belong to the answer button, not to the slide shortcuts.
  const own = (e: KeyboardEvent) => (e.key === ' ' || e.key === 'Enter') && e.stopPropagation();
</script>

{#if onpick}<span id={hint} class="sr-only">{ta('replies.zoomHint')}</span>{/if}
<ul class="wall {layout === 'list' ? 'list' : 'cards'} {size}">
  {#each shown as e, i (e.id)}
    <li class:pending={e.status === 'pending'} class:hidden={e.status === 'hidden'} in:fly={{ y: 16, duration: dur }} style:--c="var(--chart-{((i + offset) % 6) + 1})">
      {#if onpick && (!e.status || e.status === 'visible')}
        <button type="button" class="pick" aria-describedby={hint} aria-pressed={picked === e.id} onkeydown={own} onclick={(ev) => onpick?.(e.id, ev.currentTarget)}>
          <span class="p">{e.body}<ReplyCount count={e.count} /></span>
        </button>
      {:else}
        <p>{e.body}<ReplyCount count={e.count} /></p>
      {/if}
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
  li p, li .p { display: block; margin: 0; font-weight: 600; overflow-wrap: anywhere; white-space: pre-line; }
  li.pending { opacity: 0.75; border-top-style: dashed; }
  li.hidden { opacity: 0.45; text-decoration: line-through; }
  /* A pickable answer looks the same; the whole card is the target. */
  .pick { all: unset; display: block; width: 100%; cursor: zoom-in; border-radius: var(--radius-sm); }
  .pick:focus-visible { outline: 3px solid var(--primary); outline-offset: 4px; }
  .pick[aria-pressed='true'] .p { text-decoration: underline; text-decoration-thickness: 2px; text-underline-offset: 0.2em; }
  .mod { display: flex; gap: 0.4em; justify-content: flex-end; margin-top: 0.5em; }
</style>
