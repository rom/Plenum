<script lang="ts">
  import type { Slide } from '../lib/types';
  import { parseNumber } from '../lib/slides';
  import { sliderTolerance } from '../lib/media';
  import { t } from '../state/i18n.svelte';

  // Range, unit, end labels, hidden target and tolerance of a slider slide.
  let { slide, changed }: { slide: Slide; changed: () => void } = $props();

  const num = (e: Event) => parseNumber((e.currentTarget as HTMLInputElement).value);
  function set<K extends 'min_value' | 'max_value' | 'step' | 'correct_value' | 'tolerance'>(k: K, v: number | undefined) {
    if (v === undefined && (k === 'min_value' || k === 'max_value')) v = 0;
    slide[k] = v as Slide[K];
    changed();
  }
</script>

<div class="grid2">
  <label class="field"><span>{t('editor.minValue')}</span><input type="number" step="any" value={slide.min_value ?? 0} oninput={(e) => set('min_value', num(e))} /></label>
  <label class="field"><span>{t('editor.maxValue')}</span><input type="number" step="any" value={slide.max_value ?? 100} oninput={(e) => set('max_value', num(e))} /></label>
  <label class="field"><span>{t('editor.step')}</span><input type="number" step="any" min="0" value={slide.step ?? 1} oninput={(e) => set('step', num(e))} /></label>
  <label class="field"><span>{t('editor.unit')}</span><input bind:value={slide.unit} oninput={changed} maxlength="32" /></label>
  <label class="field"><span>{t('editor.minLabel')}</span><input bind:value={slide.min_label} oninput={changed} maxlength="200" /></label>
  <label class="field"><span>{t('editor.maxLabel')}</span><input bind:value={slide.max_label} oninput={changed} maxlength="200" /></label>
</div>
<fieldset class="group">
  <legend>{t('editor.target')} <small class="muted">({t('common.optional')})</small></legend>
  <div class="grid2">
    <label class="field"><span>{t('editor.targetValue')}</span><input type="number" step="any" value={slide.correct_value ?? ''} oninput={(e) => set('correct_value', num(e))} /></label>
    <label class="field"><span>{t('editor.tolerance')}</span>
      <input type="number" step="any" min="0" value={slide.tolerance ?? ''} placeholder={String(sliderTolerance(slide))} disabled={slide.correct_value === undefined} oninput={(e) => set('tolerance', num(e))} />
    </label>
  </div>
  <small class="hint">{t('editor.targetHint')}</small>
</fieldset>

<style>
  .grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 0 0.7rem; align-items: end; }
  .group { border: 0; padding: 0; margin: 0 0 0.6rem; }
  .group legend { font-weight: 650; padding: 0; margin-bottom: 0.35rem; }
  .hint { display: block; margin-top: -0.5rem; }
</style>
