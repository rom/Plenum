<script lang="ts">
  import type { Answer, Slide } from '../lib/types';
  import { clozeParts } from '../lib/slides';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  // Fill in the blanks: the cloze text with one labelled input per blank,
  // inline so the sentence reads naturally.
  let { slide, previous, busy = false, disabled = false, onsubmit }: { slide: Slide; previous?: Answer; busy?: boolean; disabled?: boolean; onsubmit: (a: Answer) => void } = $props();

  const parts = $derived(clozeParts(slide.cloze));
  const n = $derived(Math.max(0, parts.length - 1));
  const max = $derived(slide.max_length ?? 40);
  // svelte-ignore state_referenced_locally
  let blanks = $state<string[]>(Array.from({ length: Math.max(0, clozeParts(slide.cloze).length - 1) }, (_, i) => previous?.blanks?.[i] ?? ''));
  const filled = $derived(blanks.some((b) => b.trim() !== ''));

  function submit(e: SubmitEvent) {
    e.preventDefault();
    if (!filled) return;
    onsubmit({ blanks: blanks.slice(0, n).map((b) => b.trim()) });
  }
</script>

<form class="blanks" onsubmit={submit}>
  <p class="hint">{ta('part.blanksHint', { count: n })}</p>
  <p class="cloze">
    {#each parts as part, i (i)}
      <span>{part}</span>
      {#if i < n}
        <label class="sr-only" for="blank-{slide.id}-{i}">{ta('part.blankN', { n: i + 1 })}</label>
        <input id="blank-{slide.id}-{i}" class="blank" bind:value={blanks[i]} maxlength={max} autocomplete="off" size={Math.min(14, max)} {disabled} />
      {/if}
    {/each}
  </p>
  <button class="btn primary xl" type="submit" disabled={!filled || busy || disabled}>{busy ? ta('part.sending') : ta('part.submit')}</button>
</form>

<style>
  .blanks { display: grid; gap: 0.75rem; }
  .hint { color: var(--muted); margin: 0; font-size: 0.95rem; }
  .cloze { font-size: 1.2rem; line-height: 2.4; margin: 0; overflow-wrap: anywhere; }
  .blank { display: inline-block; width: auto; max-width: 100%; min-width: 6ch; font: inherit; font-weight: 700; padding: 0.15rem 0.5rem; margin: 0 0.2rem; border: 0; border-bottom: 3px solid var(--primary); border-radius: var(--radius-sm) var(--radius-sm) 0 0; background: var(--primary-soft); }
</style>
