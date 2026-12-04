<script lang="ts">
  import type { ExerciseFormat, Option, Slide } from '../lib/types';
  import { localID, MAX_BW_ROUNDS, MAX_BW_SET, MAX_MATRIX_STEPS, MAX_PAIR_ROUNDS, parseNumber, quadrantAreas } from '../lib/slides';
  import { confidenceAllowed, matrixPresets, quadrantPresets } from '../lib/exercises';
  import { t, tIn } from '../state/i18n.svelte';
  import ImageField from './ImageField.svelte';

  // Settings of the exercise types (quadrant notes, prediction,
  // before/after, best–worst, pairwise), of two-axis positioning (matrix)
  // and the optional confidence rating of choice and quiz questions.
  let { slide, changed, lang = '' }: { slide: Slide; changed: () => void; lang?: string } = $props();
  // Default texts the editor fills in reach the audience, so they are in
  // the presentation's language (lang), not the interface language.
  const content = (k: string) => tIn(lang, k);

  const num = (e: Event) => parseNumber((e.currentTarget as HTMLInputElement).value);
  const val = (e: Event) => (e.currentTarget as HTMLInputElement | HTMLSelectElement).value;
  const checked = (e: Event) => (e.currentTarget as HTMLInputElement).checked;
  const n = $derived((slide.options ?? []).length);
  const pairs = $derived((n * (n - 1)) / 2);
  const itemImages = $derived(slide.type === 'matrix' || slide.type === 'best_worst' || slide.type === 'pairwise');

  function patchOption(i: number, patch: Partial<Option>) {
    slide.options = (slide.options ?? []).map((o, k) => (k === i ? { ...o, ...patch } : o));
    changed();
  }

  function setMatrixPreset(p: string) {
    slide.preset = p || undefined;
    if (p) {
      slide.x_label = t(`matrixPreset.${p}.x`);
      slide.y_label = t(`matrixPreset.${p}.y`);
      slide.x_min_label = slide.y_min_label = t('positioning.low');
      slide.x_max_label = slide.y_max_label = t('positioning.high');
    }
    changed();
  }

  function setQuadrantPreset(p: string) {
    slide.preset = p || undefined;
    slide.categories = quadrantAreas(p, content);
    changed();
  }

  function setFormat(f: ExerciseFormat) {
    if (slide.format === f) return;
    slide.format = f;
    const choice = f === 'choice';
    if (choice && (slide.options?.length ?? 0) < 2) {
      slide.options = [1, 2, 3].map((k) => ({ id: localID('o'), label: `${content('editor.option')} ${k}` }));
    }
    if (!choice) {
      slide.options = undefined;
      slide.correct = undefined;
    }
    if (slide.type === 'prediction') {
      if (choice) {
        slide.correct = [slide.options![0].id];
        slide.min_value = slide.max_value = slide.step = slide.correct_value = slide.tolerance = undefined;
        slide.unit = undefined;
      } else {
        Object.assign(slide, { min_value: 0, max_value: 100, step: 1, correct_value: 50 });
      }
    } else if (slide.type === 'before_after') {
      if (f === 'confidence') Object.assign(slide, { scale_min: 1, scale_max: 5, min_label: content('confidence.scaleLow'), max_label: content('confidence.scaleHigh') });
      else if (f === 'scale') Object.assign(slide, { scale_min: 1, scale_max: 5, min_label: '', max_label: '' });
      else Object.assign(slide, { scale_min: undefined, scale_max: undefined, min_label: undefined, max_label: undefined });
    }
    changed();
  }
</script>

{#if slide.type === 'matrix'}
  <label class="field"><span>{t('editor.positioningPreset')}</span>
    <select value={slide.preset ?? ''} onchange={(e) => setMatrixPreset(val(e))} aria-describedby="preset-hint-{slide.id}">
      <option value="">{t('editor.presetCustom')}</option>
      {#each matrixPresets as p (p)}<option value={p}>{t(`matrixPreset.${p}`)}</option>{/each}
    </select>
    <small class="hint" id="preset-hint-{slide.id}">{slide.preset ? t(`matrixPreset.${slide.preset}.use`) : t('editor.positioningHint')}</small>
  </label>
  <div class="grid2">
    <label class="field"><span>{t('editor.xMinLabel')}</span><input value={slide.x_min_label ?? ''} maxlength="200" oninput={(e) => { slide.x_min_label = val(e); changed(); }} /></label>
    <label class="field"><span>{t('editor.xMaxLabel')}</span><input value={slide.x_max_label ?? ''} maxlength="200" oninput={(e) => { slide.x_max_label = val(e); changed(); }} /></label>
    <label class="field"><span>{t('editor.yMinLabel')}</span><input value={slide.y_min_label ?? ''} maxlength="200" oninput={(e) => { slide.y_min_label = val(e); changed(); }} /></label>
    <label class="field"><span>{t('editor.yMaxLabel')}</span><input value={slide.y_max_label ?? ''} maxlength="200" oninput={(e) => { slide.y_max_label = val(e); changed(); }} /></label>
  </div>
  <label class="field small"><span>{t('editor.steps')}</span>
    <select value={String(slide.steps ?? 0)} onchange={(e) => { slide.steps = Number(val(e)) || undefined; changed(); }}>
      <option value="0">{t('editor.stepsContinuous')}</option>
      {#each Array.from({ length: MAX_MATRIX_STEPS - 1 }, (_, i) => i + 2) as k (k)}<option value={String(k)}>{t('editor.stepsN', { count: k })}</option>{/each}
    </select>
  </label>
{/if}

{#if slide.type === 'quadrant_notes'}
  <label class="field"><span>{t('editor.quadrantPreset')}</span>
    <select value={slide.preset ?? ''} onchange={(e) => setQuadrantPreset(val(e))}>
      <option value="">{t('editor.presetCustom')}</option>
      {#each quadrantPresets as p (p)}<option value={p}>{t(`quadrantPreset.${p}`)}</option>{/each}
    </select>
  </label>
  <fieldset class="group">
    <legend>{t('editor.areas')}</legend>
    <div class="grid2">
      {#each slide.categories ?? [] as c, i (c.id)}
        <label class="field"><span>{t('editor.quadrant.' + i)}</span>
          <input value={c.label} maxlength="200" oninput={(e) => { slide.categories = (slide.categories ?? []).map((x, k) => (k === i ? { ...x, label: val(e) } : x)); changed(); }} />
        </label>
      {/each}
    </div>
  </fieldset>
  <div class="grid2">
    <label class="field"><span>{t('editor.maxNotes')}</span><input type="number" min="1" max="20" value={slide.max_entries ?? 5} oninput={(e) => { slide.max_entries = num(e); changed(); }} /></label>
    <label class="field"><span>{t('editor.maxLength')}</span><input type="number" min="1" max="280" value={slide.max_length ?? 140} oninput={(e) => { slide.max_length = num(e); changed(); }} /></label>
  </div>
{/if}

{#if slide.type === 'prediction' || slide.type === 'before_after'}
  {@const formats: ExerciseFormat[] = slide.type === 'prediction' ? ['choice', 'number'] : ['confidence', 'scale', 'choice']}
  <div class="field"><span class="label" id="fmt-{slide.id}">{t('editor.answerFormat')}</span>
    <div class="seg-wrap" role="group" aria-labelledby="fmt-{slide.id}">
      {#each formats as f (f)}<button class="btn sm" class:on={slide.format === f} aria-pressed={slide.format === f} onclick={() => setFormat(f)}>{t('editor.format.' + f)}</button>{/each}
    </div>
  </div>
{/if}

{#if slide.type === 'prediction'}
  <p class="hint">{t(slide.format === 'number' ? 'editor.predictionNumberHint' : 'editor.predictionChoiceHint')}</p>
  {#if slide.format === 'number'}
    <div class="grid2">
      <label class="field"><span>{t('editor.minValue')}</span><input type="number" step="any" value={slide.min_value ?? 0} oninput={(e) => { slide.min_value = num(e) ?? 0; changed(); }} /></label>
      <label class="field"><span>{t('editor.maxValue')}</span><input type="number" step="any" value={slide.max_value ?? 100} oninput={(e) => { slide.max_value = num(e) ?? 0; changed(); }} /></label>
      <label class="field"><span>{t('editor.step')}</span><input type="number" step="any" min="0" value={slide.step ?? 1} oninput={(e) => { slide.step = num(e); changed(); }} /></label>
      <label class="field"><span>{t('editor.unit')}</span><input value={slide.unit ?? ''} oninput={(e) => { slide.unit = val(e); changed(); }} maxlength="32" /></label>
      <label class="field"><span>{t('editor.actualValue')}</span><input type="number" step="any" value={slide.correct_value ?? ''} oninput={(e) => { slide.correct_value = num(e); changed(); }} /></label>
      <label class="field"><span>{t('editor.tolerance')} <small class="muted">({t('common.optional')})</small></span><input type="number" step="any" min="0" value={slide.tolerance ?? ''} oninput={(e) => { slide.tolerance = num(e); changed(); }} /></label>
    </div>
  {/if}
  <label class="field"><span>{t('editor.revealText')} <small class="muted">({t('common.optional')})</small></span>
    <textarea rows="3" value={slide.explanation ?? ''} maxlength="1000" oninput={(e) => { slide.explanation = (e.currentTarget as HTMLTextAreaElement).value; changed(); }}></textarea>
  </label>
  <div class="grid2">
    <label class="field"><span>{t('editor.maxReflections')}</span><input type="number" min="1" max="3" value={slide.max_entries ?? 1} oninput={(e) => { slide.max_entries = num(e); changed(); }} /></label>
    <label class="field"><span>{t('editor.maxLength')}</span><input type="number" min="1" max="1000" value={slide.max_length ?? 280} oninput={(e) => { slide.max_length = num(e); changed(); }} /></label>
  </div>
{/if}

{#if slide.type === 'before_after'}
  <p class="hint">{t('editor.beforeAfterHint')}</p>
  {#if slide.format === 'scale'}
    <div class="grid2">
      <label class="field"><span>{t('editor.scaleMin')}</span><select value={String(slide.scale_min ?? 1)} onchange={(e) => { slide.scale_min = Number(val(e)); changed(); }}><option value="0">0</option><option value="1">1</option></select></label>
      <label class="field"><span>{t('editor.scaleMax')}</span><input type="number" min="2" max="10" value={slide.scale_max ?? 5} oninput={(e) => { slide.scale_max = num(e); changed(); }} /></label>
    </div>
  {/if}
  {#if slide.format !== 'choice'}
    <div class="grid2">
      <label class="field"><span>{t('editor.minLabel')}</span><input value={slide.min_label ?? ''} oninput={(e) => { slide.min_label = val(e); changed(); }} maxlength="200" /></label>
      <label class="field"><span>{t('editor.maxLabel')}</span><input value={slide.max_label ?? ''} oninput={(e) => { slide.max_label = val(e); changed(); }} maxlength="200" /></label>
    </div>
  {:else}
    <p class="hint">{t('editor.beforeAfterCorrectHint')}</p>
  {/if}
{/if}

{#if slide.type === 'best_worst'}
  <div class="grid2">
    <label class="field"><span>{t('editor.setSize')}</span><input type="number" min="3" max={Math.min(n, MAX_BW_SET)} value={slide.set_size ?? 3} oninput={(e) => { slide.set_size = num(e); changed(); }} /></label>
    <label class="field"><span>{t('editor.rounds')}</span><input type="number" min="1" max={MAX_BW_ROUNDS} value={slide.rounds ?? 1} oninput={(e) => { slide.rounds = num(e); changed(); }} /></label>
    <label class="field"><span>{t('editor.bestLabel')}</span><input value={slide.max_label ?? ''} oninput={(e) => { slide.max_label = val(e); changed(); }} maxlength="200" /></label>
    <label class="field"><span>{t('editor.worstLabel')}</span><input value={slide.min_label ?? ''} oninput={(e) => { slide.min_label = val(e); changed(); }} maxlength="200" /></label>
  </div>
  <p class="hint">{t('editor.bestWorstHint', { shown: Math.round(((slide.set_size ?? 3) * (slide.rounds ?? 1)) / Math.max(1, n) * 10) / 10 })}</p>
{/if}

{#if slide.type === 'pairwise'}
  <label class="field small"><span>{t('editor.rounds')}</span><input type="number" min="1" max={Math.min(pairs, MAX_PAIR_ROUNDS)} value={slide.rounds ?? 1} oninput={(e) => { slide.rounds = num(e); changed(); }} /></label>
  <p class="hint">{t('editor.pairwiseHint', { pairs })}</p>
{/if}

{#if itemImages && n > 0}
  <fieldset class="group">
    <legend>{t('editor.itemImages')} <small class="muted">({t('common.optional')})</small></legend>
    {#each slide.options ?? [] as o, i (o.id)}
      <div class="imgrow"><span class="nm">{o.label || o.alt || `${t('editor.item')} ${i + 1}`}</span>
        <ImageField id="oi-{o.id}" name={o.label || `${t('editor.item')} ${i + 1}`} image={o.image} alt={o.alt} onchange={(image, alt) => patchOption(i, { image, alt })} />
      </div>
    {/each}
  </fieldset>
{/if}

{#if confidenceAllowed(slide)}
  <label class="check"><input type="checkbox" checked={!!slide.confidence} onchange={(e) => { slide.confidence = checked(e) || undefined; changed(); }} />{t('editor.askConfidence')}</label>
  {#if slide.confidence}<small class="hint">{t('editor.askConfidenceHint')}</small>{/if}
{/if}

<style>
  .grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 0 0.7rem; align-items: end; }
  .group { border: 0; padding: 0; margin: 0 0 0.8rem; display: grid; gap: 0.4rem; }
  .group legend { font-weight: 650; padding: 0; margin-bottom: 0.35rem; }
  .hint { display: block; margin: 0 0 0.5rem; color: var(--muted); }
  .seg-wrap { display: flex; flex-wrap: wrap; gap: 0.35rem; }
  .btn.on { background: var(--primary); color: var(--on-primary); border-color: var(--primary); }
  .imgrow { display: grid; grid-template-columns: minmax(6rem, 30%) 1fr; gap: 0.4rem; align-items: center; }
  .nm { overflow-wrap: anywhere; font-weight: 600; }
</style>
