<script lang="ts">
  import { art } from '../lib/artimg';
  import type { Area, Slide } from '../lib/types';
  import { parseNumber } from '../lib/slides';
  import { MAX_AREAS, areaKey, clampArea, maxCircleWidth, newArea, pct, resizeArea, roundHeight, setShape } from '../lib/pinquiz';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';
  import ImageField from './ImageField.svelte';

  // The image of a pin quiz (with its required text alternative) and its
  // correct areas. Every area can be edited three ways: drag it (or its
  // corner handle) on the image, use the keyboard on it (arrow keys move,
  // Ctrl or Alt with an arrow resizes, + and − grow and shrink, Delete
  // removes; Shift takes bigger steps), or type its position and size in
  // percent in the fields below the image.
  let { slide, changed }: { slide: Slide; changed: () => void } = $props();

  const areas = $derived<Area[]>(slide.areas ?? []);
  let aspect = $state(1);
  let selected = $state(0);
  let board = $state<HTMLDivElement>();
  let said = $state('');

  function setAreas(list: Area[], announce?: number) {
    slide.areas = list;
    if (announce !== undefined && list[announce]) said = describe(list[announce], announce);
    changed();
  }
  function patch(i: number, a: Area) {
    setAreas(areas.map((x, k) => (k === i ? a : x)), i);
  }
  function add(shape: Area['shape']) {
    if (areas.length >= MAX_AREAS) return;
    setAreas([...areas, newArea(shape, aspect)], areas.length);
    selected = areas.length - 1;
    focusArea(selected);
  }
  function remove(i: number) {
    setAreas(areas.filter((_, k) => k !== i));
    said = t('editor.areaRemoved', { n: i + 1 });
    selected = Math.max(0, Math.min(selected, areas.length - 1));
  }
  function focusArea(i: number) {
    queueMicrotask(() => board?.querySelectorAll<HTMLElement>('.area')[i]?.focus());
  }
  const describe = (a: Area, i: number) =>
    t(a.shape === 'rect' ? 'editor.areaRectAt' : 'editor.areaCircleAt', { n: i + 1, x: pct(a.x), y: pct(a.y), w: pct(a.w), h: pct(a.h) });

  function key(e: KeyboardEvent, i: number) {
    const r = areaKey(areas[i], e, aspect);
    if (r === null) return;
    e.preventDefault();
    if (r === 'delete') {
      remove(i);
      focusArea(Math.max(0, i - 1));
    } else patch(i, r);
  }

  // Number fields take percent of the image.
  function field(i: number, k: 'x' | 'y' | 'w' | 'h', e: Event) {
    const v = parseNumber((e.currentTarget as HTMLInputElement).value);
    if (v === undefined) return;
    const a = { ...areas[i], [k]: v / 100 };
    if (a.shape === 'circle' && k === 'w') {
      a.w = Math.min(a.w, maxCircleWidth(aspect));
      a.h = roundHeight(a.w, aspect);
    }
    patch(i, clampArea(a));
  }

  // Dragging: move the area, or resize it from its corner handle.
  let drag: { i: number; mode: 'move' | 'size'; x: number; y: number; start: Area } | null = null;
  function down(e: PointerEvent, i: number, mode: 'move' | 'size') {
    if (!board || e.button !== 0) return;
    e.preventDefault();
    e.stopPropagation();
    selected = i;
    drag = { i, mode, x: e.clientX, y: e.clientY, start: areas[i] };
    (e.currentTarget as HTMLElement).setPointerCapture?.(e.pointerId);
  }
  function moveDrag(e: PointerEvent) {
    if (!drag || !board) return;
    const box = board.getBoundingClientRect();
    if (!(box.width > 0 && box.height > 0)) return;
    const dx = (e.clientX - drag.x) / box.width;
    const dy = (e.clientY - drag.y) / box.height;
    const s = drag.start;
    const a = drag.mode === 'move' ? clampArea({ ...s, x: s.x + dx, y: s.y + dy }) : resizeArea(s, 2 * dx, 2 * dy, aspect);
    slide.areas = areas.map((x, k) => (k === drag!.i ? a : x));
  }
  function up() {
    if (!drag) return;
    const i = drag.i;
    drag = null;
    setAreas(areas, i);
  }
  function loaded(e: Event) {
    const img = e.currentTarget as HTMLImageElement;
    if (img.naturalWidth > 0 && img.naturalHeight > 0) aspect = img.naturalWidth / img.naturalHeight;
  }
</script>

<fieldset class="group pin-quiz">
  <legend>{t('editor.pinQuizImage')}</legend>
  <ImageField id="pinq-{slide.id}" name={t('editor.pinQuizImage')} image={slide.image} alt={slide.image_alt} onchange={(image, alt) => { slide.image = image ?? ''; slide.image_alt = alt ?? ''; changed(); }} />
  <small class="hint">{t('editor.pinQuizImageHint')}</small>
</fieldset>

<fieldset class="group">
  <legend>{t('editor.correctAreas')}</legend>
  {#if slide.image}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="board" bind:this={board} onpointermove={moveDrag} onpointerup={up} onpointercancel={up}>
      <img use:art={slide.image} alt={slide.image_alt ?? ''} draggable="false" onload={loaded} />
      {#each areas as a, i (i)}
        <button type="button" class="area" class:circle={a.shape === 'circle'} class:sel={selected === i}
          aria-label={describe(a, i)} aria-describedby="areakeys-{slide.id}"
          style:left="{(a.x - a.w / 2) * 100}%" style:top="{(a.y - a.h / 2) * 100}%" style:width="{a.w * 100}%" style:height="{a.h * 100}%"
          onkeydown={(e) => key(e, i)} onfocus={() => (selected = i)} onpointerdown={(e) => down(e, i, 'move')}>
          <span class="num" aria-hidden="true">{i + 1}</span>
          <!-- svelte-ignore a11y_no_static_element_interactions -->
          <span class="handle" aria-hidden="true" onpointerdown={(e) => down(e, i, 'size')}></span>
        </button>
      {/each}
    </div>
    <small class="hint" id="areakeys-{slide.id}">{t('editor.areaKeys')}</small>
  {:else}
    <p class="hint">{t('editor.pinQuizNoImage')}</p>
  {/if}
  <p class="sr-only" role="status" aria-live="polite">{said}</p>

  {#each areas as a, i (i)}
    <fieldset class="area-fields" class:sel={selected === i}>
      <legend>{t('editor.correctArea', { n: i + 1 })}</legend>
      <div class="grid">
        <label class="field"><span>{t('editor.areaShape')}</span>
          <select value={a.shape} onchange={(e) => patch(i, setShape(a, (e.currentTarget as HTMLSelectElement).value as Area['shape'], aspect))}>
            <option value="circle">{t('editor.areaShape.circle')}</option>
            <option value="rect">{t('editor.areaShape.rect')}</option>
          </select>
        </label>
        <label class="field"><span>{t('editor.areaX')}</span><input type="number" min="0" max="100" step="0.5" value={pct(a.x)} onchange={(e) => field(i, 'x', e)} /></label>
        <label class="field"><span>{t('editor.areaY')}</span><input type="number" min="0" max="100" step="0.5" value={pct(a.y)} onchange={(e) => field(i, 'y', e)} /></label>
        {#if a.shape === 'circle'}
          <label class="field"><span>{t('editor.areaDiameter')}</span><input type="number" min="1" max="100" step="0.5" value={pct(a.w)} onchange={(e) => field(i, 'w', e)} /></label>
        {:else}
          <label class="field"><span>{t('editor.areaWidth')}</span><input type="number" min="1" max="100" step="0.5" value={pct(a.w)} onchange={(e) => field(i, 'w', e)} /></label>
          <label class="field"><span>{t('editor.areaHeight')}</span><input type="number" min="1" max="100" step="0.5" value={pct(a.h)} onchange={(e) => field(i, 'h', e)} /></label>
        {/if}
      </div>
      <button class="btn sm ghost" type="button" onclick={() => remove(i)}><Icon name="trash" size={16} />{t('editor.removeArea', { n: i + 1 })}</button>
    </fieldset>
  {/each}
  <div class="row">
    <button class="btn sm" type="button" disabled={!slide.image || areas.length >= MAX_AREAS} onclick={() => add('circle')}><Icon name="plus" size={16} />{t('editor.addCircle')}</button>
    <button class="btn sm" type="button" disabled={!slide.image || areas.length >= MAX_AREAS} onclick={() => add('rect')}><Icon name="plus" size={16} />{t('editor.addRect')}</button>
  </div>
  <small class="hint">{t('editor.areasHint')}</small>
</fieldset>

<style>
  .group { border: 0; padding: 0; margin: 0 0 0.8rem; display: grid; gap: 0.4rem; }
  .group > legend { font-weight: 650; padding: 0; margin-bottom: 0.35rem; }
  .hint { display: block; margin: 0; color: var(--muted); }
  .board { position: relative; border-radius: var(--radius-sm); overflow: hidden; border: 1px solid var(--border); touch-action: none; user-select: none; -webkit-user-select: none; }
  .board img { display: block; width: 100%; height: auto; pointer-events: none; }
  .area { position: absolute; box-sizing: border-box; padding: 0; margin: 0; border: 2px dashed var(--success); background: color-mix(in srgb, var(--success) 20%, transparent); cursor: move; touch-action: none; }
  .area.circle { border-radius: 50%; }
  .area.sel { border-style: solid; border-width: 3px; }
  .area:focus-visible { outline: none; box-shadow: var(--focus); }
  .num { position: absolute; top: 50%; left: 50%; transform: translate(-50%, -50%); display: grid; place-items: center; width: 1.5rem; height: 1.5rem; border-radius: 50%; background: var(--success); color: var(--surface); font-weight: 800; font-size: 0.85rem; }
  .handle { position: absolute; right: -2px; bottom: -2px; width: 14px; height: 14px; background: var(--surface); border: 2px solid var(--success); border-radius: 3px; cursor: nwse-resize; }
  .area.circle .handle { right: 12%; bottom: 12%; }
  .area-fields { border: 1px solid var(--border); border-radius: var(--radius-sm); padding: 0.5rem 0.6rem; margin: 0; display: grid; gap: 0.3rem; }
  .area-fields.sel { border-color: var(--success); }
  .area-fields legend { font-weight: 650; padding: 0 0.2rem; }
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(6.5rem, 1fr)); gap: 0 0.5rem; align-items: end; }
  .row { display: flex; gap: 0.35rem; flex-wrap: wrap; }
</style>
