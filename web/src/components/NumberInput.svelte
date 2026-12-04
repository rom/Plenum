<script lang="ts">
  import type { Answer, Slide } from '../lib/types';
  import { sliderUsable, snapToStep } from '../lib/interactive';
  import { parseNumber } from '../lib/slides';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  let { slide, previous, busy = false, disabled = false, onsubmit }: { slide: Slide; previous?: Answer; busy?: boolean; disabled?: boolean; onsubmit: (a: Answer) => void } = $props();

  const min = $derived(slide.min_value ?? 0);
  const max = $derived(slide.max_value ?? 100);
  const step = $derived(slide.step ?? 1);
  // svelte-ignore state_referenced_locally
  let raw = $state(previous?.number !== undefined ? String(previous.number) : '');
  const value = $derived(parseNumber(raw));
  const valid = $derived(value !== undefined && value >= min && value <= max && snapToStep(value, min, max, step) === value);

  function submit(e: SubmitEvent) {
    e.preventDefault();
    if (value === undefined || !valid) return;
    onsubmit({ number: value });
  }
  // Snapping on blur turns a near miss (437 with steps of 10) into a valid guess.
  function snap() {
    if (value !== undefined) raw = String(snapToStep(value, min, max, step));
  }
</script>

<form class="num" onsubmit={submit}>
  <label for="num-in" class="hint">{ta('part.numberHint', { min, max })}</label>
  <div class="row-in">
    <input
      id="num-in"
      class="big-input"
      type="number"
      inputmode="decimal"
      {min}
      {max}
      {step}
      value={raw}
      {disabled}
      autocomplete="off"
      aria-describedby="num-err"
      aria-invalid={raw.trim() !== '' && !valid}
      oninput={(e) => (raw = (e.currentTarget as HTMLInputElement).value)}
      onblur={snap}
    />
    {#if slide.unit}<span class="unit">{slide.unit}</span>{/if}
  </div>
  {#if sliderUsable(min, max, step)}
    <input class="slider" type="range" {min} {max} {step} value={value ?? (min + max) / 2} aria-label={ta('part.numberSlider')} {disabled}
      oninput={(e) => (raw = (e.currentTarget as HTMLInputElement).value)} />
    <div class="ends" aria-hidden="true"><span>{min}</span><span>{max}</span></div>
  {/if}
  <p id="num-err" class="err" aria-live="polite">{raw.trim() && !valid ? ta('part.numberInvalid', { min, max, step }) : ''}</p>
  <button class="btn primary xl" type="submit" disabled={!valid || busy || disabled}>{busy ? ta('part.sending') : ta('part.submit')}</button>
</form>

<style>
  .num { display: grid; gap: 0.6rem; }
  .hint { color: var(--muted); font-size: 0.95rem; }
  .row-in { display: flex; align-items: center; gap: 0.6rem; }
  .big-input { font-size: 1.6rem; font-weight: 800; min-height: 64px; border-radius: var(--radius); border-width: 2px; flex: 1; min-width: 0; font-variant-numeric: tabular-nums; }
  .unit { font-weight: 700; color: var(--muted); font-size: 1.1rem; }
  .slider { width: 100%; min-height: 44px; accent-color: var(--primary); }
  .ends { display: flex; justify-content: space-between; color: var(--muted); font-size: 0.85rem; margin-top: -0.4rem; }
  .err { margin: 0; min-height: 1.2em; color: var(--danger); font-weight: 600; font-size: 0.9rem; }
</style>
