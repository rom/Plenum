<script lang="ts">
  import { art } from '../lib/artimg';
  import type { Answer, Option, Slide } from '../lib/types';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  // Sorting items into categories (categorise polls and quizzes) and
  // matching pairs: every left-hand item is a radio group of targets, which
  // works with arrow keys, screen readers and touch alike. For matching,
  // a target already used by another item is marked as such.
  let {
    slide,
    previous,
    busy = false,
    disabled = false,
    onsubmit,
    targets,
    matching = false,
  }: {
    slide: Slide;
    previous?: Answer;
    busy?: boolean;
    disabled?: boolean;
    onsubmit: (a: Answer) => void;
    targets: Option[];
    matching?: boolean;
  } = $props();

  // svelte-ignore state_referenced_locally
  // Stored matching answers use canonical ids, not the opaque ids shown
  // here, so a matching quiz starts empty.
  let buckets = $state<Record<string, string>>(matching ? {} : { ...(previous?.buckets ?? {}) });
  const items = $derived(slide.options ?? []);
  const done = $derived(items.filter((o) => buckets[o.id]).length);
  const usedBy = (target: string, item: string) => items.find((o) => o.id !== item && buckets[o.id] === target);

  function set(item: string, target: string) {
    const next = { ...buckets, [item]: target };
    // A matching target belongs to one item: picking it moves it.
    if (matching) for (const o of items) if (o.id !== item && next[o.id] === target) delete next[o.id];
    buckets = next;
  }
</script>

<div class="sort">
  <p class="hint">{ta(matching ? 'part.matchHint' : 'part.sortHint')}</p>
  {#each items as o (o.id)}
    <fieldset>
      <legend>{#if o.image}<img use:art={o.image} alt={o.label ? '' : o.alt} />{/if}{o.label}</legend>
      <div class="targets">
        {#each targets as c (c.id)}
          {@const other = matching ? usedBy(c.id, o.id) : undefined}
          <label class="target" class:sel={buckets[o.id] === c.id} class:taken={!!other}>
            <input type="radio" name="sort-{slide.id}-{o.id}" value={c.id} checked={buckets[o.id] === c.id} onchange={() => set(o.id, c.id)} {disabled} />
            {#if c.image}<img use:art={c.image} alt={c.label ? '' : c.alt} />{/if}
            {#if c.label}<span>{c.label}</span>{/if}
            {#if other}<span class="sr-only">({ta('part.matchTaken', { item: other.label || other.alt || '' })})</span>{/if}
          </label>
        {/each}
      </div>
    </fieldset>
  {/each}
  <p class="meta" aria-live="polite">{ta('part.sortProgress', { done, total: items.length })}</p>
  <button class="btn primary xl" type="button" disabled={done === 0 || busy || disabled} onclick={() => onsubmit({ buckets: { ...buckets } })}>{busy ? ta('part.sending') : ta('part.submit')}</button>
</div>

<style>
  .sort { display: grid; gap: 0.5rem; }
  .hint, .meta { color: var(--muted); margin: 0; font-size: 0.95rem; }
  fieldset { border: 0; padding: 0.6rem 0; margin: 0; border-bottom: 1px solid var(--border); }
  legend { font-weight: 700; font-size: 1.05rem; margin-bottom: 0.4rem; padding: 0; overflow-wrap: anywhere; }
  .targets { display: flex; flex-wrap: wrap; gap: 0.35rem; }
  .target { position: relative; display: inline-flex; align-items: center; min-height: 44px; padding: 0.35rem 0.8rem; border-radius: 999px; border: 2px solid var(--border); background: var(--surface); font-weight: 650; cursor: pointer; overflow-wrap: anywhere; }
  .target input { position: absolute; opacity: 0; inset: 0; margin: 0; cursor: pointer; }
  .target:focus-within { box-shadow: var(--focus); }
  .target.taken { border-style: dashed; color: var(--muted); }
  .target.sel { background: var(--primary); color: var(--on-primary); border-color: var(--primary); border-style: solid; }
  legend img, .target img { width: 48px; height: 48px; object-fit: cover; border-radius: 6px; vertical-align: middle; margin-inline-end: 0.4rem; }
</style>
