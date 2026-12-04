<script lang="ts">
  import type { Answer, Slide } from '../lib/types';
  import { formatValue, snapToStep, stepDecimals } from '../lib/interactive';
  import { sliderStart } from '../lib/media';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  let { slide, previous, busy = false, disabled = false, lang = 'en', onsubmit }: { slide: Slide; previous?: Answer; busy?: boolean; disabled?: boolean; lang?: string; onsubmit: (a: Answer) => void } = $props();

  const min = $derived(slide.min_value ?? 0);
  const max = $derived(slide.max_value ?? 100);
  const step = $derived(slide.step ?? 1);
  // svelte-ignore state_referenced_locally
  let value = $state(previous?.number ?? sliderStart(slide.min_value ?? 0, slide.max_value ?? 100, slide.step ?? 1));
  // svelte-ignore state_referenced_locally
  let touched = $state(previous?.number !== undefined);
  const shown = $derived(formatValue(value, lang, slide.unit ?? '', stepDecimals(step)));

  function input(e: Event) {
    value = snapToStep(Number((e.currentTarget as HTMLInputElement).value), min, max, step);
    touched = true;
  }
  function submit(e: SubmitEvent) {
    e.preventDefault();
    if (!touched) return;
    onsubmit({ number: value });
  }
</script>

<form class="sl" onsubmit={submit}>
  <output class="value" class:untouched={!touched} for="sl-in" aria-live="off">{shown}</output>
  <label class="sr-only" for="sl-in">{slide.title}</label>
  <input
    id="sl-in"
    class="range"
    type="range"
    {min}
    {max}
    {step}
    {value}
    {disabled}
    aria-valuetext={shown}
    aria-describedby="sl-hint"
    oninput={input}
    onchange={input}
  />
  <div class="ends">
    <span><strong>{formatValue(min, lang, slide.unit ?? '')}</strong>{#if slide.min_label}<br />{slide.min_label}{/if}</span>
    <span><strong>{formatValue(max, lang, slide.unit ?? '')}</strong>{#if slide.max_label}<br />{slide.max_label}{/if}</span>
  </div>
  <p id="sl-hint" class="hint">{touched ? '' : ta('part.sliderHint')}</p>
  <button class="btn primary xl" type="submit" disabled={!touched || busy || disabled}>{busy ? ta('part.sending') : ta('part.submit')}</button>
</form>

<style>
  .sl { display: grid; gap: 0.6rem; }
  .value { justify-self: center; font-size: 2.4rem; font-weight: 850; font-variant-numeric: tabular-nums; line-height: 1.1; }
  .value.untouched { color: var(--muted); }
  .range { width: 100%; min-height: 48px; accent-color: var(--primary); }
  .ends { display: flex; justify-content: space-between; gap: 1rem; color: var(--muted); font-size: 0.9rem; }
  .ends span:last-child { text-align: end; }
  .ends strong { color: var(--text); }
  .hint { margin: 0; min-height: 1.2em; color: var(--muted); font-size: 0.9rem; text-align: center; }
</style>
