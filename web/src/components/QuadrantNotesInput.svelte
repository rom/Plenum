<script lang="ts">
  import type { Answer, Slide } from '../lib/types';
  import { charCount } from '../lib/format';
  import { audienceT } from '../state/audience.svelte';
  import Icon from './Icon.svelte';
  const ta = audienceT();

  // Quadrant brainstorming: pick one of the four named areas and write a
  // note. Each note is sent as {area, text}; notes are moderated like
  // open-text answers.
  let { slide, remaining, busy = false, disabled = false, onsubmit }: { slide: Slide; remaining?: number; busy?: boolean; disabled?: boolean; onsubmit: (a: Answer) => void } = $props();

  const areas = $derived(slide.categories ?? []);
  let area = $state('');
  let text = $state('');
  const maxLen = $derived(slide.max_length ?? 140);
  const left = $derived(maxLen - charCount(text));

  function submit(e: SubmitEvent) {
    e.preventDefault();
    const v = text.trim();
    if (!v || !area || left < 0) return;
    onsubmit({ area, text: v });
    text = '';
  }
</script>

<form class="qn" onsubmit={submit}>
  <fieldset>
    <legend>{ta('part.chooseArea')}</legend>
    <div class="areas">
      {#each areas as a, i (a.id)}
        <label class="area a{i}" class:sel={area === a.id}>
          <input type="radio" name="area-{slide.id}" value={a.id} checked={area === a.id} onchange={() => (area = a.id)} {disabled} />
          <span>{a.label}</span>
        </label>
      {/each}
    </div>
  </fieldset>
  <label class="sr-only" for="qn-{slide.id}">{ta('part.yourNote')}</label>
  <textarea id="qn-{slide.id}" class="big-input" bind:value={text} rows="3" placeholder={ta('part.yourNote')} {disabled}></textarea>
  <div class="meta">
    <span class:over={left < 0} aria-live="polite">{ta('part.charsLeft', { count: left })}</span>
    {#if remaining !== undefined}<span>{ta('part.notesLeft', { count: remaining })}</span>{/if}
  </div>
  <button class="btn primary xl" type="submit" disabled={!text.trim() || !area || left < 0 || busy || disabled}><Icon name="send" />{busy ? ta('part.sending') : ta('part.submit')}</button>
</form>

<style>
  .qn { display: grid; gap: 0.75rem; }
  fieldset { border: 0; padding: 0; margin: 0; }
  legend { font-weight: 700; margin-bottom: 0.5rem; padding: 0; }
  .areas { display: grid; grid-template-columns: 1fr 1fr; gap: 0.5rem; }
  .area { position: relative; display: grid; place-items: center; min-height: 64px; padding: 0.6rem; text-align: center; font-weight: 700; border-radius: var(--radius); border: 2px solid var(--border); background: var(--surface); cursor: pointer; overflow-wrap: anywhere; }
  .area input { position: absolute; inset: 0; opacity: 0; margin: 0; cursor: pointer; }
  .area:focus-within { box-shadow: var(--focus); }
  .area.sel { border-color: var(--primary); background: var(--primary-soft); }
  .area.sel span::before { content: '✓ '; }
  .big-input { font-size: 1.15rem; border-radius: var(--radius); border-width: 2px; min-height: 100px; }
  .meta { display: flex; justify-content: space-between; color: var(--muted); font-size: 0.9rem; }
  .over { color: var(--danger); font-weight: 700; }
</style>
