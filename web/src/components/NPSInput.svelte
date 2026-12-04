<script lang="ts">
  import type { Answer, Slide } from '../lib/types';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  // Net Promoter Score: one choice from 0 to 10, as a radio group so it
  // works with arrow keys and screen readers.
  let { slide, previous, busy = false, disabled = false, onsubmit }: { slide: Slide; previous?: Answer; busy?: boolean; disabled?: boolean; onsubmit: (a: Answer) => void } = $props();

  // svelte-ignore state_referenced_locally
  let value = $state<number | undefined>(previous?.number);
  const values = Array.from({ length: 11 }, (_, i) => i);
</script>

<fieldset class="nps">
  <legend class="sr-only">{slide.title}</legend>
  <p class="hint" id="nps-hint-{slide.id}">{ta('part.npsHint')}</p>
  <div class="vals" aria-describedby="nps-hint-{slide.id}">
    {#each values as v (v)}
      <label class="val" class:sel={value === v}>
        <input type="radio" name="nps-{slide.id}" value={v} checked={value === v} onchange={() => (value = v)} {disabled} />
        <span>{v}</span>
      </label>
    {/each}
  </div>
  <div class="ends"><span>0 · {slide.min_label}</span><span>{slide.max_label} · 10</span></div>
  <button class="btn primary xl" type="button" disabled={value === undefined || busy || disabled} onclick={() => value !== undefined && onsubmit({ number: value })}>{busy ? ta('part.sending') : ta('part.submit')}</button>
</fieldset>

<style>
  .nps { border: 0; padding: 0; margin: 0; display: grid; gap: 0.6rem; }
  .hint { color: var(--muted); margin: 0; font-size: 0.95rem; }
  .vals { display: grid; grid-template-columns: repeat(11, minmax(0, 1fr)); gap: 0.25rem; }
  .val { position: relative; display: grid; place-items: center; min-height: 52px; border-radius: var(--radius-sm); border: 2px solid var(--border); background: var(--surface); font-weight: 800; cursor: pointer; }
  .val input { position: absolute; opacity: 0; inset: 0; margin: 0; cursor: pointer; }
  .val:focus-within { box-shadow: var(--focus); }
  .val.sel { background: var(--primary); color: var(--on-primary); border-color: var(--primary); }
  .ends { display: flex; justify-content: space-between; gap: 1rem; font-size: 0.85rem; color: var(--muted); }
  @media (max-width: 420px) { .vals { grid-template-columns: repeat(6, minmax(0, 1fr)); } }
</style>
