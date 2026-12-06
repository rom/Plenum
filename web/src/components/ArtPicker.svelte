<script lang="ts">
  import { tick, untrack } from 'svelte';
  import { ART_SIZES, COLOR_TOKENS, bgURL, kindsFor, parseArtRef, type ArtKind, type ArtPlace, type ArtSize } from '../lib/artref';
  import type { Settings, Slide } from '../lib/types';
  import SlideStage from './SlideStage.svelte';
  import { artDataURL, artName, categoriesOf, iconColor, itemsOf, lookupArt, refFor, searchArt, type ArtItem, type ArtPalette } from '../lib/artlib';
  import { paletteAt, reducedMotion, toHex } from '../lib/artimg';
  import { gridColumns, gridMove } from '../lib/gridnav';
  import { nextTab } from '../lib/integrations';
  import { brandingVars, contrast, styleString } from '../lib/color';
  import { artContext } from '../state/artctx.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import Modal from './Modal.svelte';

  // The picture library: icons, clipart, animations, avatars and emoji
  // drawn in the presentation's theme. Picking one returns its reference
  // ("icon:rocket?size=l") and a text alternative, prefilled with the
  // item's name in the presentation's language; where a picture may be
  // decorative the alt text can be left out on purpose. `place` says where
  // the picture goes and so which kinds it may be (as the server checks).
  // With `previewOf` the picture is shown in place on the actual slide
  // (big screen and phone size) before it is used: backgrounds and the
  // slide picture.
  let {
    open = $bindable(false),
    value = '',
    alt = '',
    allowDecorative = false,
    withAlt = true,
    place = 'slide',
    title = '',
    insertLabel = '',
    previewOf,
    onpick,
  }: {
    open?: boolean;
    value?: string;
    alt?: string;
    allowDecorative?: boolean;
    withAlt?: boolean;
    place?: ArtPlace;
    /** The dialog title (default: the picture library). */
    title?: string;
    /** The label of the button that uses the picture (default: Insert). */
    insertLabel?: string;
    /** The slide and settings as they would be with a picture, for the live preview. */
    previewOf?: (ref: string) => { slide?: Slide; settings: Settings; code?: string; title?: string };
    onpick: (ref: string, alt: string) => void;
  } = $props();

  const uid = 'art' + Math.random().toString(36).slice(2, 8);
  const TABS = $derived(kindsFor(place));
  const TAB_LABEL: Record<ArtKind, string> = { icon: 'art.icons', clipart: 'art.clipart', anim: 'art.anims', avatar: 'art.avatars', emoji: 'art.emoji', bg: 'art.backgrounds' };
  const CAT_PREFIX: Record<ArtKind, string> = { icon: 'art.cat.', clipart: 'art.cat.', anim: 'art.animCat.', avatar: 'art.avatarCat.', emoji: 'art.emojiCat.', bg: 'art.bgCat.' };
  const HINT: Partial<Record<ArtKind, string>> = { anim: 'art.animHint', avatar: 'art.avatarHint', emoji: 'art.emojiHint', bg: 'art.bgHint' };

  // Emoji names are loaded the first time the Emoji tab is opened.
  let emoji = $state<ArtItem[] | null>(null);
  let emojiFailed = $state(false);
  function loadEmoji() {
    if (emoji || emojiFailed) return;
    import('../lib/emojilib').then(
      (m) => (emoji = m.EMOJI),
      () => (emojiFailed = true),
    );
  }
  // Background pictures (their names, and thumbnails from the server) are
  // loaded the first time the Backgrounds tab is opened.
  let bgs = $state<ArtItem[] | null>(null);
  let bgsFailed = $state(false);
  function loadBgs() {
    if (bgs || bgsFailed) return;
    import('../lib/bglib').then(
      (m) => (bgs = m.BACKGROUNDS),
      () => (bgsFailed = true),
    );
  }
  function loadKind(k: ArtKind) {
    if (k === 'emoji') loadEmoji();
    if (k === 'bg') loadBgs();
  }
  const reduce = reducedMotion();
  let replay = $state(0);

  let tab = $state<ArtKind>('icon');
  let query = $state('');
  let cat = $state('');
  let selId = $state('');
  let color = $state('primary');
  let custom = $state('#0a7c86');
  let size = $state<ArtSize>('m');
  let altText = $state('');
  let altEdited = $state(false);
  let decorative = $state(false);
  let themeEl: HTMLDivElement | undefined = $state();
  let gridEl: HTMLDivElement | undefined = $state();
  let palette = $state<ArtPalette>({ primary: '#3b5bdb', accent: '#e8590c', text: '#1f2330', muted: '#5c6370', surface: '#ffffff' });
  let bg = $state('#ffffff');

  const pool = $derived(tab === 'emoji' ? (emoji ?? []) : tab === 'bg' ? (bgs ?? []) : itemsOf(tab));
  const loading = $derived((tab === 'emoji' && !emoji) || (tab === 'bg' && !bgs));
  const loadFailed = $derived(tab === 'emoji' ? emojiFailed : bgsFailed);
  // Background pictures can also be filtered by group: "group:abstract", "group:photo".
  const groupFilter = $derived(cat.startsWith('group:') ? cat.slice(6) : '');
  const items = $derived(searchArt(groupFilter ? pool.filter((it) => it.bg?.group === groupFilter) : pool, query, lang(), groupFilter ? '' : cat));
  const selected = $derived<ArtItem | undefined>(selId ? (tab === 'emoji' ? emoji?.find((it) => it.id === selId) : tab === 'bg' ? bgs?.find((it) => it.id === selId) : lookupArt(tab, selId)) : undefined);
  const activeIdx = $derived(Math.max(0, items.findIndex((it) => it.id === selId)));
  const colorValue = $derived(color === 'custom' ? custom.toLowerCase().replace('#', '') : color);
  const shown = $derived(iconColor(colorValue, palette));
  const ratio = $derived(tab === 'icon' ? contrast(shown, bg) : null);
  const lowContrast = $derived(ratio !== null && ratio < 3);
  const themeStyle = $derived(styleString(brandingVars(artContext.primary, artContext.accent)));
  const cats = $derived(categoriesOf(tab));

  // Start from the current picture when the dialog opens.
  function init() {
    const r = parseArtRef(value);
    const ok = r && TABS.includes(r.kind);
    tab = ok ? r.kind : TABS[0];
    selId = ok ? r.id : '';
    loadKind(tab);
    size = r?.size ?? 'm';
    const c = r?.color ?? 'primary';
    if (/^[0-9a-f]{6}$/.test(c)) {
      color = 'custom';
      custom = '#' + c;
    } else color = c;
    query = '';
    cat = '';
    altText = r ? alt : '';
    altEdited = !!(r && alt);
    decorative = !!(r && allowDecorative && !alt);
  }
  init();
  $effect(() => {
    if (open) untrack(init);
  });

  // Read the theme's colours once the preview area exists, and whenever the
  // presentation's theme changes.
  $effect(() => {
    void [open, artContext.theme, artContext.primary, artContext.accent];
    tick().then(() => {
      if (!themeEl) return;
      palette = paletteAt(themeEl);
      bg = toHex(getComputedStyle(themeEl).getPropertyValue('--bg')) || palette.surface;
    });
  });

  function select(it: ArtItem) {
    if (selId !== it.id) replay = 0;
    selId = it.id;
    if (!altEdited) altText = artName(it, artContext.lang);
  }

  function setTab(k: ArtKind) {
    if (k === tab) return;
    tab = k;
    cat = '';
    selId = '';
    loadKind(k);
    if (!altEdited) altText = '';
  }

  function onTabKey(e: KeyboardEvent) {
    const n = nextTab(TABS, tab, e.key);
    if (!n) return;
    e.preventDefault();
    setTab(n);
    document.getElementById(`${uid}-tab-${n}`)?.focus();
  }

  function focusItem(i: number) {
    const it = items[i];
    if (!it) return;
    select(it);
    tick().then(() => document.getElementById(`${uid}-opt-${it.id}`)?.focus());
  }

  function onGridKey(e: KeyboardEvent) {
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      const it = items[activeIdx];
      if (it) select(it);
      return;
    }
    const cols = gridEl ? gridColumns(getComputedStyle(gridEl).gridTemplateColumns) : 1;
    const n = gridMove(activeIdx, e.key, cols, items.length);
    if (n === null) return;
    e.preventDefault();
    focusItem(n);
  }

  function onSearchKey(e: KeyboardEvent) {
    if (e.key === 'ArrowDown' && items.length) {
      e.preventDefault();
      focusItem(activeIdx);
    }
  }

  const canInsert = $derived(!!selected && (!withAlt || decorative || altText.trim() !== ''));

  function insert() {
    if (!selected || !canInsert) return;
    onpick(refFor(selected, colorValue, size), !withAlt || decorative ? '' : altText.trim());
    open = false;
  }

  // Thumbnails stand still; the preview plays an animation.
  const thumb = (it: ArtItem) => artDataURL({ kind: it.kind, id: it.id, color: colorValue, size: 'l' }, palette, { still: true }) ?? '';
  const BG_GROUP_CATS: Record<string, string[]> = { abstract: ['abstract-calm', 'abstract-vivid'], photo: categoriesOf('bg').filter((c) => !c.startsWith('abstract-')) };
  // The live preview of the slide with the selected picture.
  const candidate = $derived(selected ? refFor(selected, colorValue, size) : '');
  const pv = $derived(previewOf && candidate ? previewOf(candidate) : undefined);
</script>

<Modal bind:open title={title || t('art.title')} wide id="{uid}-title">
  <div class="picker" data-theme={artContext.theme} style={themeStyle} bind:this={themeEl}>
    <div class="tabs" role="tablist" aria-label={t('art.kinds')}>
      {#each TABS as k (k)}
        <button role="tab" type="button" id="{uid}-tab-{k}" aria-controls="{uid}-panel" aria-selected={tab === k} tabindex={tab === k ? 0 : -1} onkeydown={onTabKey} onclick={() => setTab(k)}>{t(TAB_LABEL[k])}</button>
      {/each}
    </div>
    <div class="panel" id="{uid}-panel" role="tabpanel" aria-labelledby="{uid}-tab-{tab}">
      <div class="filters">
        <label class="field grow"><span>{t('art.search')}</span>
          <input type="search" bind:value={query} placeholder={t('art.searchPlaceholder')} onkeydown={onSearchKey} aria-describedby="{uid}-count" />
        </label>
        <label class="field"><span>{t('art.category')}</span>
          <select bind:value={cat}>
            <option value="">{t('art.allCategories')}</option>
            {#if tab === 'bg'}
              {#each Object.entries(BG_GROUP_CATS) as [g, list] (g)}
                <optgroup label={t('art.bgGroup.' + g)}>
                  <option value="group:{g}">{t('art.bgGroupAll.' + g)}</option>
                  {#each list as c (c)}<option value={c}>{t(CAT_PREFIX.bg + c)}</option>{/each}
                </optgroup>
              {/each}
            {:else}
              {#each cats as c (c)}<option value={c}>{t(CAT_PREFIX[tab] + c)}</option>{/each}
            {/if}
          </select>
        </label>
      </div>
      {#if HINT[tab]}<p class="hint tabhint">{t(HINT[tab] ?? '')}</p>{/if}
      <p class="count" id="{uid}-count" role="status" aria-live="polite">{loading ? (loadFailed ? t('art.loadFailed') : t('art.loading')) : items.length ? t('art.count', { count: items.length }) : t('art.none')}</p>
      <div class="body" class:with-stage={!!previewOf}>
        <div class="grid" class:photos={tab === 'bg'} role="listbox" tabindex="-1" aria-label={t(TAB_LABEL[tab])} bind:this={gridEl} onkeydown={onGridKey}>
          {#each items as it, i (it.kind + it.id)}
            <div role="option" id="{uid}-opt-{it.id}" class="opt" aria-selected={it.id === selId} tabindex={i === activeIdx ? 0 : -1} onclick={() => select(it)} onkeydown={() => {}}>
              {#if it.char}<span class="emo" aria-hidden="true">{it.char}</span>{:else if it.kind === 'bg'}<img class="ph" src={bgURL(it.id, true)} alt="" width="160" height="90" loading="lazy" decoding="async" />{:else}<img src={thumb(it)} alt="" width="48" height="48" />{/if}
              <span>{artName(it, lang())}</span>
            </div>
          {/each}
        </div>
        <div class="side">
          {#if selected}
            {#if pv}
            <figure class="stages" data-art-stage>
              <div class="pv-screen" aria-hidden="true" inert><SlideStage slide={pv.slide} settings={pv.settings} code={pv.code ?? ''} title={pv.title ?? ''} preview active={!!pv.slide} /></div>
              <div class="pv-phone" aria-hidden="true" inert><SlideStage slide={pv.slide} settings={pv.settings} code={pv.code ?? ''} title={pv.title ?? ''} preview active={!!pv.slide} /></div>
              <figcaption class="hint">{t('art.stagePreview', { name: artName(selected, lang()) })}</figcaption>
            </figure>
            {:else}
            <div class="preview" class:photo={selected.kind === 'bg'} data-art-preview>
              {#if selected.kind === 'bg'}
                <img src={bgURL(selected.id)} alt="" />
              {:else}
                {#key replay}
                  <img src={artDataURL({ kind: selected.kind, id: selected.id, color: colorValue, size }, palette, { still: reduce }) ?? ''} alt="" />
                {/key}
              {/if}
            </div>
            {/if}
            <p class="name">{artName(selected, lang())}</p>
            {#if selected.kind === 'anim'}
              {#if reduce}
                <p class="hint">{t('art.reducedMotion')}</p>
              {:else}
                <button class="btn" type="button" onclick={() => replay++}>{t('art.replay')}</button>
              {/if}
            {/if}
            {#if place !== 'reaction' && selected.kind !== 'bg'}
            <fieldset>
              <legend>{t('art.size')}</legend>
              <div class="seg">
                {#each ART_SIZES as s (s)}
                  <label><input type="radio" name="{uid}-size" value={s} bind:group={size} />{t('art.size.' + s)}</label>
                {/each}
              </div>
            </fieldset>
            {/if}
            {#if selected.kind === 'icon'}
              <fieldset>
                <legend>{t('art.color')}</legend>
                <div class="seg">
                  {#each COLOR_TOKENS as c (c)}
                    <label><input type="radio" name="{uid}-color" value={c} bind:group={color} /><span class="sw" style:background={iconColor(c, palette)}></span>{t('art.color.' + c)}</label>
                  {/each}
                  <label><input type="radio" name="{uid}-color" value="custom" bind:group={color} />{t('art.color.custom')}</label>
                </div>
                {#if color === 'custom'}
                  <label class="custom"><span>{t('art.customColor')}</span><input type="color" bind:value={custom} /></label>
                {/if}
                {#if lowContrast}
                  <p class="warn" role="status"><strong>{t('art.lowContrast', { ratio: (ratio ?? 0).toFixed(1) })}</strong></p>
                {/if}
              </fieldset>
            {/if}
            {#if withAlt}
            <label class="field"><span>{t('editor.altText')}{#if !allowDecorative} <small class="req">*</small>{/if}</span>
              <input value={altText} maxlength="300" disabled={decorative} aria-invalid={!decorative && !altText.trim()} oninput={(e) => { altText = (e.currentTarget as HTMLInputElement).value; altEdited = true; }} />
            </label>
            {#if allowDecorative}
              <label class="check"><input type="checkbox" bind:checked={decorative} />{t('art.decorative')}</label>
              <p class="hint">{t('art.decorativeHint')}</p>
            {/if}
            {/if}
          {:else}
            <p class="hint">{t('art.chooseHint')}</p>
          {/if}
        </div>
      </div>
    </div>
  </div>
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (open = false)}>{t('common.cancel')}</button>
    <button class="btn primary" type="button" disabled={!canInsert} onclick={insert}>{insertLabel || t('art.insert')}</button>
  {/snippet}
</Modal>

<style>
  /* The picker is shown in the presentation's theme, like the slides. */
  .picker { background: var(--surface); color: var(--text); border-radius: var(--radius-sm); padding: 0.2rem; }
  .tabs { display: flex; flex-wrap: wrap; gap: 0.25rem; border-bottom: 1px solid var(--border); margin-bottom: 0.7rem; }
  .tabs button { border: 0; background: none; color: var(--text); font: inherit; font-weight: 650; padding: 0.5rem 0.7rem; min-height: 44px; border-bottom: 3px solid transparent; cursor: pointer; }
  .tabs button[aria-selected='true'] { border-bottom-color: var(--primary); }
  .filters { display: flex; flex-wrap: wrap; gap: 0.6rem; align-items: end; }
  .grow { flex: 1; min-width: 12rem; }
  .count { margin: 0.4rem 0; color: var(--muted); font-size: 0.85rem; }
  .body { display: grid; grid-template-columns: 1fr 15rem; gap: 1rem; align-items: start; }
  @media (max-width: 720px) { .body { grid-template-columns: 1fr; } }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(5.5rem, 1fr)); gap: 0.35rem; max-height: min(50dvh, 26rem); overflow: auto; padding: 0.3rem; background: var(--bg); border-radius: var(--radius-sm); border: 1px solid var(--border); }
  .opt { display: grid; justify-items: center; gap: 0.2rem; padding: 0.4rem 0.2rem; border-radius: var(--radius-sm); border: 2px solid transparent; cursor: pointer; text-align: center; color: var(--text); background: var(--surface); }
  .opt:hover { border-color: var(--border); }
  .opt[aria-selected='true'] { border-color: var(--primary); background: var(--primary-soft); }
  .opt img { width: 48px; height: 48px; }
  .opt .emo { font-size: 40px; line-height: 48px; height: 48px; font-family: 'Apple Color Emoji', 'Segoe UI Emoji', 'Noto Color Emoji', 'Twemoji Mozilla', sans-serif; }
  .tabhint { margin-top: 0.4rem; }
  .opt span { font-size: 0.75rem; line-height: 1.2; overflow-wrap: anywhere; }
  .side { display: grid; gap: 0.6rem; align-content: start; }
  .preview { aspect-ratio: 4 / 3; display: grid; place-items: center; background: var(--bg); border: 1px solid var(--border); border-radius: var(--radius-sm); }
  .preview img { width: 70%; height: 90%; object-fit: contain; }
  .preview.photo { aspect-ratio: 16 / 9; overflow: hidden; }
  .preview.photo img { width: 100%; height: 100%; object-fit: cover; }
  .grid.photos { grid-template-columns: repeat(auto-fill, minmax(8.5rem, 1fr)); }
  .opt img.ph { width: 100%; height: auto; aspect-ratio: 16 / 9; object-fit: cover; border-radius: calc(var(--radius-sm) - 2px); background: var(--surface-2); }
  .body.with-stage { grid-template-columns: 1fr 22rem; }
  @media (max-width: 860px) { .body.with-stage { grid-template-columns: 1fr; } }
  /* The slide as it will look: on the big screen (16:9) and on a phone held upright. */
  .stages { margin: 0; display: grid; grid-template-columns: 1fr 6.2rem; gap: 0.5rem; align-items: end; }
  .pv-screen { aspect-ratio: 16 / 9; border-radius: var(--radius-sm); overflow: hidden; border: 1px solid var(--border); grid-column: 1 / -1; }
  .pv-phone { aspect-ratio: 9 / 19.5; border-radius: 14px; overflow: hidden; border: 4px solid #111; grid-column: 2; grid-row: 2; }
  .stages figcaption { grid-column: 1; grid-row: 2; align-self: start; }
  .name { margin: 0; font-weight: 700; }
  fieldset { border: 0; padding: 0; margin: 0; display: grid; gap: 0.35rem; }
  legend { font-weight: 650; padding: 0; margin-bottom: 0.25rem; }
  .seg { display: flex; flex-wrap: wrap; gap: 0.3rem 0.8rem; }
  .seg label { display: inline-flex; align-items: center; gap: 0.3rem; min-height: 32px; }
  .sw { width: 1rem; height: 1rem; border-radius: 50%; border: 1px solid var(--border); }
  .custom { display: flex; align-items: center; gap: 0.5rem; }
  .warn { margin: 0; color: var(--danger); font-size: 0.85rem; }
  .hint { margin: 0; color: var(--muted); font-size: 0.85rem; }
  .req { color: var(--danger); }
</style>
