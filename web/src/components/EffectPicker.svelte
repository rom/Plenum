<script lang="ts">
  // A slide's visual effect: the kind (tiles with a small picture, grouped
  // by category, one radio group for the keyboard), when it plays, how
  // strong and how long, its colours and wind where it has them, and
  // whether phones show it too, with a preview that plays only when asked
  // (a still picture with reduced motion).
  import { onDestroy } from 'svelte';
  import type { Settings, Slide } from '../lib/types';
  import { cleanEffect, defaultSeconds, EFFECT_GROUPS, EFFECT_INTENSITIES, EFFECT_PALETTES, EFFECT_WINDS, effectEmoji, isText, maxDuration, onContent, PALETTE_KINDS, timingsFor, titleVars, WIND_KINDS, type EffectKind, type EffectPalette, type EffectWind, type Motion, type SlideEffect } from '../lib/effects';
  import { reactionSetFor } from '../lib/reactions';
  import { isInteractive } from '../lib/slides';
  import { t } from '../state/i18n.svelte';
  import { decorationOf, loadThemes } from '../state/themes.svelte';
  import { brandingVars, styleString } from '../lib/color';
  import Icon from './Icon.svelte';
  import EffectIcon from './EffectIcon.svelte';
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
  const emoji = $derived(effectEmoji(reactionSetFor({ ...settings, reactions: true }, slide)));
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
  {#snippet tile(k: EffectKind | '')}
    <label class="tile" class:on={(e?.kind ?? '') === k}>
      <input type="radio" name="{uid}-kind" value={k} checked={(e?.kind ?? '') === k} onchange={() => setKind(k)} />
      <EffectIcon kind={k} size={28} />
      <span class="tn">{k ? t('effects.kind.' + k) : t('effects.none')}</span>
    </label>
  {/snippet}
  <div class="kinds" role="radiogroup" aria-labelledby="{uid}-kinds">
    <p class="kinds-h" id="{uid}-kinds">{t('effects.kind')}</p>
    <div class="tiles">{@render tile('')}</div>
    {#each EFFECT_GROUPS as g (g.id)}
      <div class="cat" role="group" aria-labelledby="{uid}-g-{g.id}">
        <p class="cat-h" id="{uid}-g-{g.id}">{t('effects.group.' + g.id)}</p>
        <div class="tiles">
          {#each g.kinds as k (k)}{@render tile(k)}{/each}
        </div>
      </div>
    {/each}
  </div>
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
    {#if PALETTE_KINDS.includes(e.kind)}
      <fieldset class="opts">
        <legend>{t('effects.palette')}</legend>
        <label class="check"><input type="radio" name="{uid}-pal" value="" checked={!e.palette} onchange={() => set({ palette: undefined })} />{t('effects.palette.own')}</label>
        {#each EFFECT_PALETTES as pl (pl)}
          <label class="check"><input type="radio" name="{uid}-pal" value={pl} checked={e.palette === pl} onchange={() => set({ palette: pl as EffectPalette })} />{t('effects.palette.' + pl)}</label>
        {/each}
      </fieldset>
    {/if}
    {#if WIND_KINDS.includes(e.kind)}
      <fieldset class="opts">
        <legend>{t('effects.wind')}</legend>
        <label class="check"><input type="radio" name="{uid}-wind" value="" checked={!e.wind} onchange={() => set({ wind: undefined })} />{t('effects.wind.calm')}</label>
        {#each EFFECT_WINDS as wd (wd)}
          <label class="check"><input type="radio" name="{uid}-wind" value={wd} checked={e.wind === wd} onchange={() => set({ wind: wd as EffectWind })} />{t('effects.wind.' + wd)}</label>
        {/each}
      </fieldset>
    {/if}
    {#if e.kind === 'emoji'}<p class="hint">{t('effects.emojiHint')}</p>{/if}
    {#if e.kind === 'lightning'}<p class="hint">{t('effects.lightningHint')}</p>{/if}
    {#if isText(e.kind)}
      <p class="hint">{t('effects.textHint')}</p>
    {:else if onContent(e.kind)}
      <p class="hint">{t('effects.motionHint')}</p>
    {:else}
      <label class="check"><input type="checkbox" checked={!!e.phones} onchange={(ev) => set({ phones: (ev.currentTarget as HTMLInputElement).checked })} />{t('effects.phones')}</label>
    {/if}
    <div class="prev">
      <div class="fx-stage stage" data-theme={settings.theme} data-font={settings.font} data-decoration={decorationOf(settings.theme)} style={vars}>
        {#if playing}
          <SlideEffects effect={e} slide="{uid}-{run}" variant="preview" active={true} results={raised} closed={raised} {emoji} onmotion={(m) => (motion = m)} />
        {/if}
        <div
          class="fx-card"
          class:fx-title={!!motion?.title}
          style={styleString(titleVars(motion) ?? {})}
          style:translate={motion ? `${motion.x.toFixed(2)}px ${motion.y.toFixed(2)}px` : undefined}
          style:scale={motion ? motion.scale.toFixed(4) : undefined}
          style:opacity={motion?.opacity !== undefined ? motion.opacity.toFixed(3) : undefined}
        >
          <strong class="title">{slide.title || t('effects.previewTitle')}</strong>
        </div>
      </div>
      <button class="btn sm" type="button" aria-describedby={reduce ? `${uid}-rm` : undefined} onclick={play}>
        <Icon name={playing ? 'stop' : 'play'} size={16} />{playing ? t('effects.stop') : t('effects.play')}
      </button>
      {#if reduce}<p class="hint" id="{uid}-rm">{t(onContent(e.kind) ? 'effects.reducedNone' : 'effects.reducedStill')}</p>{/if}
    </div>
  {/if}
</details>

<style>
  .fx-ed { margin: 0 0 1rem; }
  .fx-ed summary { cursor: pointer; font-weight: 650; margin-bottom: 0.5rem; }
  .kinds { display: grid; gap: 0.5rem; margin: 0 0 0.8rem; }
  .kinds-h { font-weight: 650; font-size: 0.92rem; margin: 0; }
  .cat { display: grid; gap: 0.3rem; }
  .cat-h { margin: 0; font-size: 0.85rem; font-weight: 600; color: var(--muted); }
  .tiles { display: grid; grid-template-columns: repeat(auto-fill, minmax(5.6rem, 1fr)); gap: 0.35rem; }
  .tile { position: relative; display: grid; justify-items: center; align-content: start; gap: 0.25rem; min-height: 4.2rem; padding: 0.4rem 0.3rem; border: 1.5px solid var(--border); border-radius: var(--radius-sm); background: var(--surface); color: var(--text); cursor: pointer; text-align: center; }
  .tile.on { border-color: var(--primary); border-width: 2.5px; background: var(--primary-soft); }
  .tile input { position: absolute; opacity: 0; inset: 0; margin: 0; cursor: pointer; }
  .tile:has(input:focus-visible) { box-shadow: var(--focus); }
  .tn { font-size: 0.8rem; line-height: 1.15; overflow-wrap: anywhere; }
  .tile.on .tn::after { content: ' ✓' / ''; }
  .fx-title :global(.title) { display: inline-block; clip-path: inset(0 var(--fx-title-clip, 0%) 0 0); scale: var(--fx-title-scale, 1); }
  .opts { border: 0; padding: 0; margin: 0 0 0.6rem; display: flex; flex-wrap: wrap; gap: 0.2rem 1rem; }
  .opts legend { font-weight: 600; margin-bottom: 0.2rem; padding: 0; }
  .dur input { max-width: 8rem; }
  .prev { display: grid; gap: 0.5rem; justify-items: start; margin-top: 0.5rem; }
  .fx-stage { width: min(100%, 22rem); aspect-ratio: 16 / 9; border-radius: var(--radius-sm); border: 1px solid var(--border); display: grid; place-items: center; }
  .fx-card { padding: 0.6rem 1rem; border-radius: var(--radius-sm); background: var(--surface); color: var(--text); box-shadow: var(--shadow); max-width: 80%; text-align: center; overflow-wrap: anywhere; }
</style>
