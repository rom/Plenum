<script lang="ts">
  import { art } from '../lib/artimg';
  import type { Answer, BeforeAfterValue, Slide } from '../lib/types';
  import { scaleValues } from '../lib/exercises';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  // Before/after: the same question at two points in the session. The
  // phone sends {number} (scale, confidence) or {choices} (one option);
  // the server files it under the current phase.
  let { slide, previous, busy = false, disabled = false, onsubmit }: { slide: Slide; previous?: Answer; busy?: boolean; disabled?: boolean; onsubmit: (a: Answer) => void } = $props();

  const after = $derived(slide.phase === 'after');
  // A queued (unsent) answer still has the raw {number} / {choices} shape.
  const raw = $derived<BeforeAfterValue | undefined>(previous && (previous.number !== undefined || previous.choices) ? { number: previous.number, choice: previous.choices?.[0] } : undefined);
  const current = $derived<BeforeAfterValue | undefined>(raw ?? (after ? previous?.after : previous?.before));
  const values = $derived(scaleValues(slide));
  const optLabel = (id?: string) => (slide.options ?? []).find((o) => o.id === id)?.label ?? '';
  const beforeText = $derived(previous?.before ? (previous.before.choice ? optLabel(previous.before.choice) : String(previous.before.number ?? '')) : '');
</script>

<div class="ba">
  <p class="phase" class:after>{ta(after ? 'part.afterPhase' : 'part.beforePhase')}</p>
  {#if after && beforeText}<p class="hint">{ta('part.beforeYouSaid', { answer: beforeText })}</p>{/if}
  {#if slide.format === 'choice'}
    <div class="choices" role="group" aria-label={slide.title}>
      {#each slide.options ?? [] as o (o.id)}
        <button type="button" class="choice" class:sel={current?.choice === o.id} aria-pressed={current?.choice === o.id} disabled={disabled || busy} onclick={() => onsubmit({ choices: [o.id] })}>
          {#if o.image}<img use:art={o.image} alt={o.label ? '' : o.alt} />{/if}<span class="lbl">{o.label}</span>
        </button>
      {/each}
    </div>
  {:else}
    <fieldset>
      <legend class="sr-only">{slide.title}</legend>
      <div class="vals" style:--n={values.length}>
        {#each values as v (v)}
          <button type="button" class="val" class:sel={current?.number === v} aria-pressed={current?.number === v} disabled={disabled || busy} onclick={() => onsubmit({ number: v })}>{v}</button>
        {/each}
      </div>
      <div class="ends"><span>{slide.min_label}</span><span>{slide.max_label}</span></div>
    </fieldset>
  {/if}
</div>

<style>
  .ba { display: grid; gap: 0.7rem; }
  .phase { margin: 0; font-weight: 800; font-size: 0.95rem; text-transform: uppercase; letter-spacing: 0.05em; color: var(--muted); }
  .phase.after { color: var(--primary); }
  .hint { color: var(--muted); margin: 0; }
  .choices { display: grid; gap: 0.6rem; }
  .choice { display: flex; align-items: center; gap: 0.8rem; min-height: 64px; padding: 0.9rem 1.1rem; font: inherit; font-size: 1.12rem; font-weight: 650; text-align: start;
    color: var(--text); background: var(--surface); border: 2px solid var(--border); border-radius: var(--radius); cursor: pointer; }
  .choice.sel { border-color: var(--primary); background: var(--primary-soft); }
  .choice img { width: 56px; height: 56px; object-fit: cover; border-radius: var(--radius-sm); }
  .lbl { flex: 1; overflow-wrap: anywhere; }
  fieldset { border: 0; padding: 0; margin: 0; }
  .vals { display: grid; grid-template-columns: repeat(var(--n), minmax(0, 1fr)); gap: 0.35rem; }
  .val { min-height: 56px; border-radius: var(--radius-sm); border: 2px solid var(--border); background: var(--surface); color: var(--text); font: inherit; font-weight: 800; font-size: 1.15rem; cursor: pointer; }
  .val.sel { background: var(--primary); color: var(--on-primary); border-color: var(--primary); }
  .ends { display: flex; justify-content: space-between; gap: 1rem; font-size: 0.85rem; color: var(--muted); margin-top: 0.3rem; }
</style>
