<script lang="ts">
  // "Logo" in the presentation's settings: where the logo sits on the big
  // screen (eight places around the slide), its size and opacity, the plate
  // behind it, and "Remove white background" for uploaded pictures with a
  // white box. A small preview of the selected slide shows the result. The
  // logo itself is uploaded or picked in the Design tab.
  import { api } from '../lib/api';
  import {
    canRemoveWhite, LOGO_GRID, LOGO_MIN_OPACITY, LOGO_PLATES, LOGO_SIZES, logoCanvasSize, logoStyleOf, removeWhite, withLogo, type LogoStyle,
  } from '../lib/logo';
  import { overriddenCount } from '../lib/scope';
  import type { Settings, Slide } from '../lib/types';
  import { toast } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';
  import SlideStage from './SlideStage.svelte';

  let { settings, slide, slides = [], code = '', publicURL = '', title = '', changed, disabled = false, ondesign }: {
    settings: Settings;
    slide?: Slide;
    slides?: Slide[];
    code?: string;
    publicURL?: string;
    title?: string;
    changed: () => void;
    disabled?: boolean;
    /** Opens the Design tab, where the logo is uploaded. */
    ondesign?: () => void;
  } = $props();

  const cur = $derived(logoStyleOf(settings.logo_style));
  const hiddenOn = $derived(overriddenCount(slides, 'logo'));
  let busy = $state(false);
  let status = $state('');

  function set<K extends keyof LogoStyle>(k: K, v: LogoStyle[K]) {
    settings.logo_style = withLogo(settings.logo_style, k, v);
    changed();
  }
  const num = (e: Event) => Number((e.currentTarget as HTMLInputElement).value);

  // Draws the uploaded logo on a canvas, removes the white background
  // around it and uploads the result as a new PNG (the server checks it
  // like any picture). Undo brings the old logo back.
  async function removeBackground() {
    const src = settings.logo;
    if (!src || !canRemoveWhite(src) || busy) return;
    busy = true;
    status = t('logo.working');
    try {
      const res = await fetch(src, { credentials: 'same-origin' });
      if (!res.ok) throw new Error(String(res.status));
      const bmp = await createImageBitmap(await res.blob());
      const { w, h } = logoCanvasSize(bmp.width, bmp.height);
      const canvas = document.createElement('canvas');
      canvas.width = w;
      canvas.height = h;
      const ctx = canvas.getContext('2d', { willReadFrequently: true });
      if (!ctx) throw new Error('no canvas');
      ctx.drawImage(bmp, 0, 0, w, h);
      bmp.close();
      const img = ctx.getImageData(0, 0, w, h);
      if (!removeWhite(img.data, w, h)) {
        status = t('logo.removeWhiteNone');
        return;
      }
      ctx.putImageData(img, 0, 0);
      const blob = await new Promise<Blob | null>((ok) => canvas.toBlob(ok, 'image/png'));
      if (!blob) throw new Error('no png');
      const r = await api.request<{ url: string }>('/api/v1/media', { method: 'POST', raw: blob, contentType: 'image/png' });
      if (settings.logo !== src) return;
      settings.logo = r.url;
      changed();
      status = t('logo.removeWhiteDone');
    } catch {
      status = '';
      toast(t('logo.removeWhiteError'), 'error');
    } finally {
      busy = false;
    }
  }
</script>

<fieldset class="group logo-set" {disabled}>
  <legend>{t('logo.title')}</legend>
  {#if !settings.logo}
    <p class="hint">{t('logo.none')}</p>
    {#if ondesign}<button class="btn sm" type="button" onclick={ondesign}><Icon name="palette" size={16} />{t('logo.toDesign')}</button>{/if}
  {:else}
    <div class="preview" aria-hidden="true" inert>
      <SlideStage {slide} {settings} {code} {publicURL} {title} preview />
    </div>
    <p class="sr-only">{t('logo.previewLabel', { place: t('logo.pos.' + cur.position) })}</p>
    <fieldset class="sub">
      <legend>{t('logo.position')}</legend>
      <div class="places">
        {#each LOGO_GRID as p, i (i)}
          {#if p}
            <label class="place" class:on={cur.position === p} title={t('logo.pos.' + p)}>
              <input type="radio" name="logo-position" value={p} checked={cur.position === p} onchange={() => set('position', p)} />
              <span class="dot" aria-hidden="true"></span>
              <span class="sr-only">{t('logo.pos.' + p)}</span>
            </label>
          {:else}
            <span class="slide-cell" aria-hidden="true">{t('logo.slide')}</span>
          {/if}
        {/each}
      </div>
      <p class="cur">{t('logo.pos.' + cur.position)}</p>
      <p class="hint" id="logo-place-hint">{t('logo.positionHint')}</p>
    </fieldset>
    <fieldset class="sub inline">
      <legend>{t('logo.size')}</legend>
      {#each LOGO_SIZES as z (z)}
        <label class="check"><input type="radio" name="logo-size" value={z} checked={cur.size === z} onchange={() => set('size', z)} />{t('logo.size.' + z)}</label>
      {/each}
    </fieldset>
    <label class="field range"><span>{t('logo.opacity')} <output>{cur.opacity} %</output></span>
      <input type="range" min={LOGO_MIN_OPACITY} max="100" step="5" value={cur.opacity} oninput={(e) => set('opacity', num(e))} />
    </label>
    <fieldset class="sub">
      <legend>{t('logo.plate')}</legend>
      <label class="field range"><span>{t('logo.plateOpacity')} <output>{cur.plate_opacity ?? 0} %</output></span>
        <input type="range" min="0" max="100" step="5" value={cur.plate_opacity ?? 0} aria-describedby="logo-plate-hint" oninput={(e) => set('plate_opacity', num(e))} />
      </label>
      <div class="inline" role="radiogroup" aria-label={t('logo.plateColor')}>
        {#each LOGO_PLATES as c (c)}
          <label class="check"><input type="radio" name="logo-plate" value={c} checked={cur.plate === c} onchange={() => set('plate', c)} /><span class="sw {c}" aria-hidden="true"></span>{t('logo.plate.' + c)}</label>
        {/each}
      </div>
      <p class="hint" id="logo-plate-hint">{t('logo.plateHint')}</p>
    </fieldset>
    {#if canRemoveWhite(settings.logo)}
      <div class="rm">
        <button class="btn sm" type="button" disabled={busy} aria-describedby="logo-rm-hint" onclick={removeBackground}><Icon name="image" size={16} />{t('logo.removeWhite')}</button>
        <p class="hint" id="logo-rm-hint">{t('logo.removeWhiteHint')}</p>
        <p class="hint" role="status">{status}</p>
      </div>
    {/if}
    <p class="hint">{t('logo.phonesHint')}</p>
    {#if hiddenOn}<p class="hint scope-count">{t('scope.overriddenOn', { count: hiddenOn })}</p>{/if}
  {/if}
</fieldset>

<style>
  /* Block, not grid: a grid fieldset around the preview's size container stops Chrome from laying out what follows. */
  .logo-set > :global(* + *) { margin-top: 0.5rem; }
  .sub { border: 0; padding: 0; margin: 0.3rem 0 0; min-width: 0; }
  .sub legend { font-weight: 650; font-size: 0.9rem; padding: 0; margin-bottom: 0.3rem; }
  .sub.inline, .inline { display: flex; flex-wrap: wrap; gap: 0.2rem 1rem; }
  .sub.inline legend { width: 100%; }
  .preview { aspect-ratio: 16 / 9; width: 100%; max-width: 360px; border-radius: var(--radius-sm); overflow: hidden; box-shadow: var(--shadow); pointer-events: none; }
  .places { display: grid; grid-template-columns: repeat(3, 44px); grid-template-rows: repeat(3, 32px); gap: 4px; padding: 6px; width: max-content; border: 1.5px solid var(--border); border-radius: var(--radius-sm); background: var(--bg); }
  .place { position: relative; display: grid; place-items: center; border-radius: 6px; cursor: pointer; border: 1.5px solid transparent; }
  .place input { position: absolute; inset: 0; opacity: 0; margin: 0; cursor: pointer; }
  .place .dot { width: 14px; height: 14px; border-radius: 50%; border: 2px solid var(--muted); }
  .place.on { border-color: var(--primary); background: var(--primary-soft); }
  .place.on .dot { background: var(--primary); border-color: var(--primary); }
  .place:has(input:focus-visible) { box-shadow: var(--focus); }
  .slide-cell { display: grid; place-items: center; font-size: 0.7rem; color: var(--muted); border: 1px dashed var(--border); border-radius: 6px; }
  .range span { display: flex; justify-content: space-between; gap: 1rem; }
  .range input { width: 100%; max-width: 360px; }
  .sw { display: inline-block; width: 22px; height: 12px; border-radius: 3px; border: 1.5px solid var(--muted); margin-inline-end: 0.3rem; vertical-align: -3px; }
  .sw.surface { background: var(--surface); }
  .sw.white { background: #fff; }
  .sw.black { background: #000; }
  .cur { margin: 0.3rem 0 0; font-weight: 650; font-size: 0.88rem; }
  .rm { display: grid; gap: 0.2rem; justify-items: start; }
  .rm p { margin: 0; }
</style>
