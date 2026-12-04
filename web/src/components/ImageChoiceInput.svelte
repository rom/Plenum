<script lang="ts">
  import { art } from '../lib/artimg';
  import { untrack } from 'svelte';
  import type { Answer, Slide } from '../lib/types';
  import { audienceT } from '../state/audience.svelte';
  import { optionsFor } from '../lib/slides';
  import Icon from './Icon.svelte';
  const ta = audienceT();

  let { slide, previous, busy = false, disabled = false, participant = '', onsubmit }: { slide: Slide; previous?: Answer; busy?: boolean; disabled?: boolean; participant?: string; onsubmit: (a: Answer) => void } = $props();

  // Shuffled per participant when the slide asks for it; ids stay canonical.
  const opts = $derived(optionsFor(slide, slide.options ?? [], participant));
  const multi = $derived(!!slide.multi_select && (slide.max_choices ?? 2) > 1);
  const limit = $derived(slide.max_choices ?? opts.length);
  let chosen = $state<string[]>([]);
  const prevKey = $derived(JSON.stringify(previous?.choices ?? null));
  $effect.pre(() => {
    void prevKey;
    untrack(() => (chosen = previous?.choices ? [...previous.choices] : []));
  });

  function pick(id: string) {
    if (disabled || busy) return;
    if (!multi) {
      onsubmit({ choices: [id] });
      return;
    }
    if (chosen.includes(id)) chosen = chosen.filter((c) => c !== id);
    else if (chosen.length < limit) chosen = [...chosen, id];
  }
  const selected = (id: string) => chosen.includes(id) || (!multi && !!previous?.choices?.includes(id));
</script>

<div class="imgchoice" role="group" aria-label={slide.title}>
  {#if multi}<p class="hint">{ta('part.chooseUpTo', { count: limit })}</p>{/if}
  <div class="grid" class:few={opts.length <= 2}>
    {#each opts as o (o.id)}
      <button type="button" class="pic" class:sel={selected(o.id)} aria-pressed={selected(o.id)} disabled={disabled || busy} onclick={() => pick(o.id)}>
        <span class="frame">
          {#if o.image}<img use:art={o.image} alt={o.alt ?? ''} loading="lazy" decoding="async" />{/if}
          {#if selected(o.id)}<span class="mark" aria-hidden="true"><Icon name="check" size={22} /></span>{/if}
        </span>
        {#if o.label}<span class="lbl">{o.label}</span>{/if}
      </button>
    {/each}
  </div>
  {#if multi}
    <button class="btn primary xl" type="button" disabled={chosen.length === 0 || busy || disabled} onclick={() => onsubmit({ choices: chosen })}>
      {busy ? ta('part.sending') : ta('part.submit')}
    </button>
  {/if}
</div>

<style>
  .imgchoice { display: grid; gap: 0.75rem; }
  .hint { color: var(--muted); margin: 0; font-size: 0.95rem; }
  .grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0.6rem; }
  @media (min-width: 640px) { .grid:not(.few) { grid-template-columns: repeat(3, minmax(0, 1fr)); } }
  /* Wide participant screens: as many columns as fit (the participant view's container). */
  @container pbody (min-width: 50rem) { .grid:not(.few) { grid-template-columns: repeat(auto-fill, minmax(13rem, 1fr)); } }
  .pic {
    display: grid; gap: 0.35rem; padding: 0.35rem; min-height: 44px; font: inherit; color: var(--text); text-align: center;
    background: var(--surface); border: 3px solid var(--border); border-radius: var(--radius); cursor: pointer;
    transition: transform 0.12s var(--ease), border-color 0.15s; -webkit-tap-highlight-color: transparent;
  }
  .pic:hover:not(:disabled) { border-color: var(--primary); }
  .pic:active:not(:disabled) { transform: scale(0.98); }
  .pic.sel { border-color: var(--primary); background: var(--primary-soft); }
  .pic:disabled { opacity: 0.6; cursor: default; }
  .frame { position: relative; display: block; aspect-ratio: 4 / 3; border-radius: var(--radius-sm); overflow: hidden; background: var(--surface-2); }
  .frame img { width: 100%; height: 100%; object-fit: cover; display: block; }
  .mark { position: absolute; top: 0.35rem; right: 0.35rem; width: 2rem; height: 2rem; border-radius: 50%; display: grid; place-items: center; background: var(--primary); color: var(--on-primary); }
  .lbl { font-weight: 700; overflow-wrap: anywhere; padding: 0 0.2rem 0.2rem; }
  @media (prefers-reduced-motion: reduce) { .pic { transition: none; } }
</style>
