<script lang="ts">
  // A slide's visual effect: the kind, when it plays, how strong and how
  // long, and whether phones show it too, with a preview that plays only
  // when asked (a still picture with reduced motion).
  import { onDestroy } from 'svelte';
  import type { Settings, Slide } from '../lib/types';
  import { cleanEffect, defaultSeconds, EFFECT_INTENSITIES, EFFECT_KINDS, isMotion, maxDuration, timingsFor, type EffectKind, type Motion, type SlideEffect } from '../lib/effects';
  import { isInteractive } from '../lib/slides';
  import { t } from '../state/i18n.svelte';
  import { decorationOf, loadThemes } from '../state/themes.svelte';
  import { brandingVars, styleString } from '../lib/color';
  import Icon from './Icon.svelte';
  import SlideEffects from './SlideEffects.svelte';

  let { slide, settings, changed }: { slide: Slide; settings: Settings; changed: () => void } = $props();

  loadThemes();
  const uid = `fx-${Math.random().toString(36).slice(2, 8)}`;
  const interactive = $derived(isInteractive(slide.type));
  const e = $derived(slide.effect);
  const reduce = typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;

  // A slide that stops taking answers (its type changed) cannot keep a
  // results or close timing: it falls back to the slide's start.
  $effect(() => {
    const cur = slide.effect;
    if (cur?.when && !timingsFor(cur.kind, interactive).includes(cur.when)) {
      slide.effect = cleanEffect(cur, interactive);
      changed();
    }
  });

  function set(next: Partial<SlideEffect> | null) {
    stopPreview();
    slide.effect = next === null ? undefined : cleanEffect({ ...(slide.effect ?? { kind: 'confetti' }), ...next } as SlideEffect, interactive);
    changed();
  }
  function setKind(v: string) {
    set(v ? { kind: v as EffectKind } : null);
  }
  function setDuration(v: string) {
    const n = parseInt(v, 10);
    set({ duration: Number.isFinite(n) && n > 0 ? n : undefined });
  }

  // The preview: a small stage in the presentation's theme. Playing it
  // mounts the effect on a fresh key and then raises the trigger it waits
  // for (results shown, voting closed); a loop plays for a few seconds.
  let run = $state(0);
  let playing = $state(false);
  let raised = $state(false);
  let motion = $state<Motion | null>(null);
  let stopTimer: ReturnType<typeof setTimeout> | undefined;
  let raiseTimer: ReturnType<typeof setTimeout> | undefined;
  function stopPreview() {
    clearTimeout(stopTimer);
    clearTimeout(raiseTimer);
    playing = false;
    raised = false;
    motion = null;
  }
  function play() {
    if (playing) return stopPreview();
    run++;
    playing = true;
    raised = false;
    raiseTimer = setTimeout(() => (raised = true), 30);
    const cur = slide.effect;
    const ms = cur?.when === 'loop' ? 6000 : (cur?.duration ?? defaultSeconds(cur?.kind ?? 'confetti')) * 1000 + 3000;
    stopTimer = setTimeout(stopPreview, ms);
  }
  onDestroy(stopPreview);
  const vars = $derived(styleString(brandingVars(settings.primary_color, settings.accent_color)));
</script>

<details class="fx-ed" open={!!e}>
  <summary>{t('effects.title')}</summary>
  <label class="field"><span>{t('effects.kind')}</span>
    <select value={e?.kind ?? ''} onchange={(ev) => setKind((ev.currentTarget as HTMLSelectElement).value)}>
      <option value="">{t('effects.none')}</option>
      {#each EFFECT_KINDS as k (k)}<option value={k}>{t('effects.kind.' + k)}</option>{/each}
    </select>
  </label>
  {#if e}
    <fieldset class="opts">
      <legend>{t('effects.when')}</legend>
      {#each timingsFor(e.kind, interactive) as w (w)}
        <label class="check"><input type="radio" name="{uid}-when" value={w} checked={(e.when ?? 'start') === w} onchange={() => set({ when: w })} />{t('effects.when.' + w)}</label>
      {/each}
    </fieldset>
    {#if e.when === 'results'}<p class="hint">{t('effects.resultsHint')}</p>{/if}
    <fieldset class="opts">
      <legend>{t('effects.intensity')}</legend>
      {#each EFFECT_INTENSITIES as i (i)}
        <label class="check"><input type="radio" name="{uid}-int" value={i} checked={(e.intensity ?? 'medium') === i} onchange={() => set({ intensity: i })} />{t('effects.intensity.' + i)}</label>
      {/each}
    </fieldset>
    {#if e.when !== 'loop'}
      <label class="field dur"><span>{t('effects.duration')}</span>
        <input type="number" inputmode="numeric" min="1" max={maxDuration(e.kind)} step="1" placeholder={String(defaultSeconds(e.kind))} value={e.duration ?? ''} aria-describedby="{uid}-dur" onchange={(ev) => setDuration((ev.currentTarget as HTMLInputElement).value)} />
      </label>
      <p class="hint" id="{uid}-dur">{t('effects.durationHint', { default: defaultSeconds(e.kind), max: maxDuration(e.kind) })}</p>
    {/if}
    {#if isMotion(e.kind)}
      <p class="hint">{t('effects.motionHint')}</p>
    {:else}
      <label class="check"><input type="checkbox" checked={!!e.phones} onchange={(ev) => set({ phones: (ev.currentTarget as HTMLInputElement).checked })} />{t('effects.phones')}</label>
    {/if}
    <div class="prev">
      <div class="fx-stage stage" data-theme={settings.theme} data-font={settings.font} data-decoration={decorationOf(settings.theme)} style={vars}>
        {#if playing}
          <SlideEffects effect={e} slide="{uid}-{run}" variant="preview" active={true} results={raised} closed={raised} onmotion={(m) => (motion = m)} />
        {/if}
        <div class="fx-card" style:translate={motion ? `${motion.x.toFixed(2)}px ${motion.y.toFixed(2)}px` : undefined} style:scale={motion ? motion.scale.toFixed(4) : undefined}>
          <strong>{slide.title || t('effects.previewTitle')}</strong>
        </div>
      </div>
      <button class="btn sm" type="button" aria-describedby={reduce ? `${uid}-rm` : undefined} onclick={play}>
        <Icon name={playing ? 'stop' : 'play'} size={16} />{playing ? t('effects.stop') : t('effects.play')}
      </button>
      {#if reduce}<p class="hint" id="{uid}-rm">{t(isMotion(e.kind) ? 'effects.reducedNone' : 'effects.reducedStill')}</p>{/if}
    </div>
  {/if}
</details>

<style>
  .fx-ed { margin: 0 0 1rem; }
  .fx-ed summary { cursor: pointer; font-weight: 650; margin-bottom: 0.5rem; }
  .opts { border: 0; padding: 0; margin: 0 0 0.6rem; display: flex; flex-wrap: wrap; gap: 0.2rem 1rem; }
  .opts legend { font-weight: 600; margin-bottom: 0.2rem; padding: 0; }
  .dur input { max-width: 8rem; }
  .prev { display: grid; gap: 0.5rem; justify-items: start; margin-top: 0.5rem; }
  .fx-stage { width: min(100%, 22rem); aspect-ratio: 16 / 9; border-radius: var(--radius-sm); border: 1px solid var(--border); display: grid; place-items: center; }
  .fx-card { padding: 0.6rem 1rem; border-radius: var(--radius-sm); background: var(--surface); color: var(--text); box-shadow: var(--shadow); max-width: 80%; text-align: center; overflow-wrap: anywhere; }
</style>
