<script lang="ts">
  import { art } from '../lib/artimg';
  import type { Answer, Slide } from '../lib/types';
  import { charCount } from '../lib/format';
  import { formatValue } from '../lib/interactive';
  import { audienceT } from '../state/audience.svelte';
  import Icon from './Icon.svelte';
  import NumberInput from './NumberInput.svelte';
  const ta = audienceT();

  // Prediction → reveal → reflection. Before the presenter reveals the
  // answer participants predict ({choices} or {number}); afterwards they
  // see the actual answer next to their prediction and write a reflection
  // ({text}), moderated like open text.
  let {
    slide,
    previous,
    remaining,
    lang = 'en',
    busy = false,
    disabled = false,
    onsubmit,
  }: { slide: Slide; previous?: Answer; remaining?: number; lang?: string; busy?: boolean; disabled?: boolean; onsubmit: (a: Answer) => void } = $props();

  const reflecting = $derived(slide.phase === 'reflect');
  const optLabel = (id?: string) => {
    const o = (slide.options ?? []).find((x) => x.id === id);
    return o ? o.label || o.alt || '' : '';
  };
  const fmt = (v: number) => formatValue(v, lang, slide.unit ?? '');
  const actual = $derived(slide.format === 'number' ? (slide.correct_value !== undefined ? fmt(slide.correct_value) : '') : optLabel(slide.correct?.[0]));
  const mine = $derived(previous?.number !== undefined ? fmt(previous.number) : optLabel(previous?.choices?.[0]));
  let text = $state('');
  const maxLen = $derived(slide.max_length ?? 280);
  const left = $derived(maxLen - charCount(text));

  function reflect(e: SubmitEvent) {
    e.preventDefault();
    const v = text.trim();
    if (!v || left < 0) return;
    onsubmit({ text: v });
    text = '';
  }
</script>

{#if !reflecting}
  <p class="phase"><Icon name="forecast" size={18} />{ta('part.predictHint')}</p>
  {#if slide.format === 'number'}
    <NumberInput {slide} {previous} {busy} {disabled} {onsubmit} />
  {:else}
    <div class="choices" role="group" aria-label={slide.title}>
      {#each slide.options ?? [] as o (o.id)}
        <button type="button" class="choice" class:sel={previous?.choices?.includes(o.id)} aria-pressed={!!previous?.choices?.includes(o.id)} disabled={disabled || busy} onclick={() => onsubmit({ choices: [o.id] })}>
          {#if o.image}<img use:art={o.image} alt={o.label ? '' : o.alt} />{/if}<span class="lbl">{o.label}</span>
        </button>
      {/each}
    </div>
  {/if}
{:else}
  <div class="reveal" role="status">
    <p><strong>{ta('part.actualAnswer')}</strong> {actual}</p>
    <p>{mine ? ta('part.yourPrediction', { answer: mine }) : ta('part.noPrediction')}</p>
    {#if slide.explanation}<p class="expl">{slide.explanation}</p>{/if}
  </div>
  <form class="textform" onsubmit={reflect}>
    <label for="refl-{slide.id}" class="hint">{ta('part.reflectHint')}</label>
    <textarea id="refl-{slide.id}" class="big-input" bind:value={text} rows="4" {disabled}></textarea>
    <div class="meta">
      <span class:over={left < 0} aria-live="polite">{ta('part.charsLeft', { count: left })}</span>
      {#if remaining !== undefined}<span>{ta('part.answersLeft', { count: remaining })}</span>{/if}
    </div>
    <button class="btn primary xl" type="submit" disabled={!text.trim() || left < 0 || busy || disabled}><Icon name="send" />{busy ? ta('part.sending') : ta('part.submit')}</button>
  </form>
{/if}

<style>
  .phase { display: flex; gap: 0.4rem; align-items: center; color: var(--muted); margin: 0 0 0.6rem; font-weight: 650; }
  .choices, .textform { display: grid; gap: 0.75rem; }
  .choice {
    display: flex; align-items: center; gap: 0.8rem; width: 100%; min-height: 64px; padding: 0.9rem 1.1rem; font: inherit; font-size: 1.12rem; font-weight: 650;
    text-align: start; color: var(--text); background: var(--surface); border: 2px solid var(--border); border-radius: var(--radius); cursor: pointer;
  }
  .choice:hover:not(:disabled) { border-color: var(--primary); }
  .choice.sel { border-color: var(--primary); background: var(--primary-soft); }
  .choice img { width: 56px; height: 56px; object-fit: cover; border-radius: var(--radius-sm); }
  .lbl { flex: 1; overflow-wrap: anywhere; }
  .reveal { padding: 0.9rem 1rem; border-radius: var(--radius); background: var(--primary-soft); border: 2px solid var(--primary); margin-bottom: 0.8rem; }
  .reveal p { margin: 0.2rem 0; }
  .expl { color: var(--muted); }
  .hint { color: var(--muted); font-size: 0.95rem; }
  .big-input { font-size: 1.15rem; border-radius: var(--radius); border-width: 2px; min-height: 120px; }
  .meta { display: flex; justify-content: space-between; color: var(--muted); font-size: 0.9rem; }
  .over { color: var(--danger); font-weight: 700; }
</style>
