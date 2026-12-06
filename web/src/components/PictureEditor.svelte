<script lang="ts">
  // Picture tools for a background or a slide picture: turn, mirror, zoom
  // and move, crop, colours, blur, a colour tint and (backgrounds) the
  // readability overlay, with a live preview of the actual slide on the
  // big screen and on a phone and the text contrast that results. Nothing
  // changes the picture itself: the result is a transform (lib/imagefx.ts)
  // stored with the slide or the presentation. Changes apply with Apply.
  import { untrack } from 'svelte';
  import { art } from '../lib/artimg';
  import {
    CROP_ASPECTS,
    FX,
    cropForAspect,
    joinRotation,
    luminanceStats,
    normalizeFx,
    overlayOf,
    rotateQuarter,
    setCropField,
    splitRotation,
    textContrast,
    type CropAspect,
    type CropRect,
    type ImageFx,
    type PictureStats,
    type Size,
  } from '../lib/imagefx';
  import type { Settings, Slide } from '../lib/types';
  import { t } from '../state/i18n.svelte';
  import { themes, loadThemes } from '../state/themes.svelte';
  import CropBox from './CropBox.svelte';
  import Icon from './Icon.svelte';
  import Modal from './Modal.svelte';
  import SlideStage from './SlideStage.svelte';

  let {
    open = $bindable(false),
    src,
    fx,
    background = false,
    previewOf,
    onapply,
  }: {
    open?: boolean;
    /** The picture (library reference, upload or URL). */
    src: string;
    fx?: ImageFx;
    /** A background: cover the screen, with the readability overlay. */
    background?: boolean;
    /** The slide and settings with the picture and a transform, for the preview. */
    previewOf: (ref: string, fx?: ImageFx) => { slide?: Slide; settings: Settings; code?: string; title?: string };
    onapply: (fx: ImageFx | undefined) => void;
  } = $props();

  loadThemes();
  const uid = `pe${Math.random().toString(36).slice(2, 8)}`;
  // A deep copy: the crop is an object too.
  let draft = $state<ImageFx>(JSON.parse(JSON.stringify(untrack(() => fx) ?? {})));
  const shown = $derived(normalizeFx(draft, background));
  const pv = $derived(previewOf(src, shown));

  // The picture's size and brightness: from the library, else measured
  // from the picture once loaded (when the browser lets us read it).
  let size = $state<Size | null>(null);
  let libStats = $state<PictureStats | undefined>();
  let measured = $state<PictureStats | undefined>();
  $effect(() => {
    if (!src.startsWith('bg:')) return;
    import('../lib/bglib').then((m) => {
      const info = m.bgInfoOf(src);
      if (!info) return;
      size = { w: info.w, h: info.h };
      libStats = { lo: info.lo, hi: info.hi };
    });
  });
  function loaded(e: Event) {
    const img = e.currentTarget as HTMLImageElement;
    size ??= { w: img.naturalWidth || 300, h: img.naturalHeight || 300 };
    if (libStats) return;
    try {
      const c = document.createElement('canvas');
      c.width = 96;
      c.height = Math.max(1, Math.round((96 * (img.naturalHeight || 1)) / (img.naturalWidth || 1)));
      const ctx = c.getContext('2d');
      if (!ctx) return;
      ctx.drawImage(img, 0, 0, c.width, c.height);
      measured = luminanceStats(ctx.getImageData(0, 0, c.width, c.height).data);
    } catch {
      measured = undefined; // a picture from another site: not readable
    }
  }

  const theme = $derived(themes.list.find((th) => th.name === pv.settings.theme));
  const colours = $derived(theme ? { bg: theme.bg, text: theme.text } : undefined);
  // What the stage draws: automatic overlays use the library's numbers only.
  const overlay = $derived(overlayOf(shown, colours, libStats));
  const stats = $derived(libStats ?? measured);
  const contrast = $derived(background && colours && stats ? textContrast(colours, stats, shown, overlay) : null);
  const contrastText = $derived(contrast === null ? t('fx.contrastUnknown') : t(contrast >= FX.targetContrast ? 'fx.contrastOk' : 'fx.contrastLow', { ratio: (Math.floor(contrast * 10) / 10).toFixed(1) }));

  const rot = $derived(splitRotation(draft.rotate));
  const crop = $derived<CropRect>(draft.crop ?? { x: 0, y: 0, w: 1, h: 1 });
  const pct = (v: number) => Math.round(v * 1000) / 10;

  function set<K extends keyof ImageFx>(k: K, v: ImageFx[K]) {
    draft = { ...draft, [k]: v };
  }
  function setCrop(c: CropRect | undefined) {
    set('crop', c);
  }
  function setAspect(a: string) {
    if (!size) return;
    setCrop(a ? cropForAspect(size, a as CropAspect, draft.crop) : { ...crop, aspect: undefined });
  }
  function apply() {
    onapply(shown);
    open = false;
  }
</script>

{#snippet range(id: string, label: string, value: number, min: number, max: number, step: number, unit: string, onset: (v: number) => void)}
  <div class="rng">
    <label for="{uid}-{id}">{label}</label>
    <input id="{uid}-{id}" type="range" {min} {max} {step} {value} aria-valuetext="{value}{unit}" oninput={(e) => onset(Number((e.currentTarget as HTMLInputElement).value))} />
    <span class="numwrap"><input class="num" type="number" {min} {max} {step} {value} aria-label={t('fx.number', { label })} onchange={(e) => onset(Number((e.currentTarget as HTMLInputElement).value))} /><span aria-hidden="true">{unit}</span></span>
  </div>
{/snippet}

<Modal bind:open title={background ? t('fx.titleBg') : t('fx.title')} wide id="{uid}-title">
  <div class="pe" data-picture-editor>
    <img class="probe" use:art={src} alt="" onload={loaded} />
    <div class="pvcol">
    <figure class="stages">
      <div class="pv-screen" aria-hidden="true" inert><SlideStage slide={pv.slide} settings={pv.settings} code={pv.code ?? ''} title={pv.title ?? ''} preview active={!!pv.slide} /></div>
      <div class="pv-phone" aria-hidden="true" inert><SlideStage slide={pv.slide} settings={pv.settings} code={pv.code ?? ''} title={pv.title ?? ''} preview active={!!pv.slide} /></div>
      <figcaption>{t('fx.preview')}</figcaption>
    </figure>
    {#if background}<p class="contrast" class:low={contrast !== null && contrast < FX.targetContrast} role="status" data-contrast>{contrastText}</p>{/if}
    </div>

    <div class="tools">
      <fieldset>
        <legend>{t('fx.turn')}</legend>
        <div class="btns">
          <button class="btn sm" type="button" onclick={() => set('rotate', rotateQuarter(draft, -1))}><Icon name="undo" size={16} />{t('fx.rotateLeft')}</button>
          <button class="btn sm" type="button" onclick={() => set('rotate', rotateQuarter(draft, 1))}><Icon name="redo" size={16} />{t('fx.rotateRight')}</button>
          <button class="btn sm" type="button" aria-pressed={!!draft.flip_h} onclick={() => set('flip_h', !draft.flip_h)}>{t('fx.flipH')}</button>
          <button class="btn sm" type="button" aria-pressed={!!draft.flip_v} onclick={() => set('flip_v', !draft.flip_v)}>{t('fx.flipV')}</button>
        </div>
        {@render range('fine', t('fx.fine'), rot.fine, -FX.fineMax, FX.fineMax, 0.5, '°', (v) => set('rotate', joinRotation(rot.quarter, v)))}
      </fieldset>

      <fieldset>
        <legend>{t('fx.zoomPos')}</legend>
        {@render range('zoom', t('fx.zoom'), Math.round((draft.zoom ?? 1) * 100), 100, FX.zoomMax * 100, 5, ' %', (v) => set('zoom', v / 100))}
        {@render range('x', t('fx.x'), Math.round((draft.x ?? 0) * 100), -100, 100, 1, ' %', (v) => set('x', v / 100))}
        {@render range('y', t('fx.y'), Math.round((draft.y ?? 0) * 100), -100, 100, 1, ' %', (v) => set('y', v / 100))}
        <p class="hint">{t('fx.posHint')}</p>
      </fieldset>

      <fieldset>
        <legend>{t('fx.crop')}</legend>
        <label class="inline">{t('fx.aspect')}
          <select value={draft.crop?.aspect ?? ''} onchange={(e) => setAspect((e.currentTarget as HTMLSelectElement).value)} disabled={!size}>
            <option value="">{t('fx.free')}</option>
            {#each CROP_ASPECTS as a (a)}<option value={a}>{a}</option>{/each}
          </select>
        </label>
        {#if size}<CropBox {src} {size} {crop} onchange={setCrop} />{/if}
        <div class="cropnums">
          {#each [['x', 'fx.cropLeft'], ['y', 'fx.cropTop'], ['w', 'fx.cropWidth'], ['h', 'fx.cropHeight']] as const as [k, key] (k)}
            <label>{t(key)}<span class="numwrap"><input class="num" type="number" min="0" max="100" step="0.1" value={pct(crop[k])} disabled={!size} onchange={(e) => size && setCrop(setCropField(crop, k, Number((e.currentTarget as HTMLInputElement).value), size))} /><span aria-hidden="true">%</span></span></label>
          {/each}
        </div>
        <button class="btn sm" type="button" disabled={!draft.crop} onclick={() => setCrop(undefined)}>{t('fx.resetCrop')}</button>
      </fieldset>

      <fieldset>
        <legend>{t('fx.colours')}</legend>
        {@render range('brightness', t('fx.brightness'), draft.brightness ?? 0, -100, 100, 1, ' %', (v) => set('brightness', v))}
        {@render range('contrast', t('fx.contrast'), draft.contrast ?? 0, -100, 100, 1, ' %', (v) => set('contrast', v))}
        {@render range('saturate', t('fx.saturate'), draft.saturate ?? 0, -100, 100, 1, ' %', (v) => set('saturate', v))}
        {@render range('blur', t('fx.blur'), draft.blur ?? 0, 0, FX.blurMax, 0.5, ' px', (v) => set('blur', v))}
        <label class="check"><input type="checkbox" checked={!!draft.tint} onchange={(e) => (draft = (e.currentTarget as HTMLInputElement).checked ? { ...draft, tint: theme?.primary?.toLowerCase() ?? '#000000', tint_opacity: 0.3 } : { ...draft, tint: undefined, tint_opacity: undefined })} />{t('fx.tint')}</label>
        {#if draft.tint}
          <label class="inline">{t('fx.tintColour')}<input type="color" value={draft.tint} oninput={(e) => set('tint', (e.currentTarget as HTMLInputElement).value)} /></label>
          {@render range('tint', t('fx.tintOpacity'), Math.round((draft.tint_opacity ?? 0.3) * 100), FX.tintMin * 100, FX.tintMax * 100, 1, ' %', (v) => set('tint_opacity', v / 100))}
        {/if}
      </fieldset>

      {#if background}
        <fieldset>
          <legend>{t('fx.overlay')}</legend>
          <p class="hint">{t('fx.overlayHint')}</p>
          <label class="check"><input type="radio" name="{uid}-ov" checked={draft.overlay === undefined} onchange={() => set('overlay', undefined)} />{t('fx.overlayAuto', { value: Math.round(overlayOf(undefined, colours, libStats) * 100) })}</label>
          <label class="check"><input type="radio" name="{uid}-ov" checked={draft.overlay !== undefined} onchange={() => set('overlay', overlay)} />{t('fx.overlayCustom')}</label>
          {#if draft.overlay !== undefined}
            {@render range('overlay', t('fx.overlayAmount'), Math.round(draft.overlay * 100), 0, FX.overlayMax * 100, 1, ' %', (v) => set('overlay', v / 100))}
          {/if}
        </fieldset>
      {/if}
    </div>
  </div>
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (draft = {})}><Icon name="reset" size={16} />{t('fx.reset')}</button>
    <span class="spacer"></span>
    <button class="btn" type="button" onclick={() => (open = false)}>{t('common.cancel')}</button>
    <button class="btn primary" type="button" onclick={apply} data-fx-apply>{t('fx.apply')}</button>
  {/snippet}
</Modal>

<style>
  .pe { display: grid; grid-template-columns: minmax(0, 1.25fr) minmax(0, 1fr); gap: 1rem; align-items: start; }
  @media (max-width: 760px) { .pe { grid-template-columns: 1fr; } }
  .probe { position: absolute; width: 1px; height: 1px; opacity: 0; pointer-events: none; }
  .pvcol { display: grid; gap: 0.6rem; position: sticky; top: 0; }
  .stages { margin: 0; display: grid; grid-template-columns: 1fr 28%; gap: 0.6rem; }
  .pv-screen { aspect-ratio: 16 / 9; border-radius: var(--radius-sm); overflow: hidden; border: 1px solid var(--border); grid-column: 1 / -1; }
  .pv-phone { aspect-ratio: 9 / 19.5; border-radius: 14px; overflow: hidden; border: 4px solid #111; grid-column: 2; grid-row: 2; }
  figcaption { grid-column: 1; grid-row: 2; font-size: 0.85rem; color: var(--muted); align-self: start; }
  .contrast { margin: 0; font-size: 0.9rem; padding: 0.4rem 0.6rem; border-radius: var(--radius-sm); background: color-mix(in srgb, var(--success) 12%, var(--surface)); }
  .contrast.low { background: color-mix(in srgb, var(--danger) 12%, var(--surface)); }
  .tools { display: grid; gap: 0.6rem; }
  fieldset { border: 1px solid var(--border); border-radius: var(--radius-sm); padding: 0.5rem 0.75rem 0.7rem; margin: 0; display: grid; gap: 0.45rem; }
  legend { font-weight: 700; padding-inline: 0.3rem; }
  .btns { display: flex; flex-wrap: wrap; gap: 0.35rem; }
  .btns [aria-pressed='true'] { background: var(--primary); color: var(--on-primary); border-color: var(--primary); }
  .rng { display: grid; grid-template-columns: 9rem minmax(0, 1fr) auto; gap: 0.5rem; align-items: center; font-size: 0.9rem; }
  .numwrap { display: inline-flex; align-items: center; gap: 0.2rem; }
  .num { width: 4.8rem; }
  .inline { display: flex; align-items: center; gap: 0.5rem; font-size: 0.9rem; }
  .cropnums { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 0.4rem; font-size: 0.85rem; }
  .cropnums label { display: grid; gap: 0.15rem; }
  .check { display: flex; gap: 0.45rem; align-items: center; font-size: 0.9rem; }
  .hint { margin: 0; font-size: 0.82rem; color: var(--muted); }
  .spacer { flex: 1; }
</style>
