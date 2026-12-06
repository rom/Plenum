<script lang="ts">
  import { onDestroy } from 'svelte';
  import type { Slide } from '../lib/types';
  import { parseNumber } from '../lib/slides';
  import { imageToNonogram, MAX_NONO_SIDE, MIN_NONO_SIDE, NONO_PICTURES, NONO_PRESETS, nonoClues, nonoPicture, resizeNonogram } from '../lib/nonogram';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';
  import ImageField from './ImageField.svelte';

  // Settings of a nonogram slide: the picture, painted on a grid, picked
  // from the built-in pictures or converted from an uploaded image by a
  // brightness threshold (with the image's colours for the reveal), its
  // size, error checks and the big-screen share. The clues are worked out
  // here as you paint; on save the server checks the picture with a line
  // solver and the cells line logic cannot decide are hatched.
  let { slide, changed }: { slide: Slide; changed: () => void } = $props();
  const val = (e: Event) => (e.currentTarget as HTMLInputElement | HTMLSelectElement).value;
  const SIDES = Array.from({ length: MAX_NONO_SIDE - MIN_NONO_SIDE + 1 }, (_, i) => MIN_NONO_SIDE + i);

  // svelte-ignore state_referenced_locally
  let source = $state<'paint' | 'picture' | 'image'>(slide.nono_image ? 'image' : slide.nono_picture ? 'picture' : 'paint');
  let threshold = $state(128);
  let invert = $state(false);
  // svelte-ignore state_referenced_locally
  let useColors = $state(!!slide.nono_colors?.length);
  let sel = $state(0);

  const R = $derived(slide.nono_rows ?? 10);
  const C = $derived(slide.nono_cols ?? 10);
  const cells = $derived(slide.nono_cells ?? '');
  const clues = $derived(nonoClues(R, C, (i) => cells[i] === '1'));
  // The server's analysis, when it is for the picture as it is now.
  const checked = $derived(slide.nonogram && slide.nonogram.rows === R && slide.nonogram.cols === C && slide.nonogram.cells === cells ? slide.nonogram : undefined);
  const stuck = $derived(new Set(checked?.stuck ?? []));
  const filledCount = $derived([...cells].filter((v) => v === '1').length);

  function setCells(next: string, colors?: string[]) {
    slide.nono_cells = next;
    if (colors) slide.nono_colors = colors;
    else if (slide.nono_colors?.length) {
      // Painted cells keep the image's colours; new ones are dark.
      slide.nono_colors = [...next].map((v, i) => (v === '1' ? slide.nono_colors?.[i] || '#333333' : ''));
    }
    slide.nonogram = undefined;
    changed();
  }
  function setSize(rows: number, cols: number) {
    const next = resizeNonogram(cells, R, C, rows, cols);
    slide.nono_rows = rows;
    slide.nono_cols = cols;
    slide.nono_picture = undefined;
    slide.nono_colors = undefined;
    setCells(next);
    if (source === 'image') convert();
  }
  function pickPicture(name: string) {
    const p = nonoPicture(name);
    if (!p) return;
    slide.nono_picture = name;
    slide.nono_rows = p.rows;
    slide.nono_cols = p.cols;
    slide.nono_colors = undefined;
    slide.nono_image = undefined;
    setCells(p.cells);
  }
  function setSource(s: typeof source) {
    source = s;
    if (s !== 'image') {
      slide.nono_image = undefined;
      slide.nono_colors = undefined;
      useColors = false;
    }
    if (s === 'picture') pickPicture(slide.nono_picture && NONO_PICTURES[slide.nono_picture] ? slide.nono_picture : 'heart');
    else changed();
  }

  // ---------- painting ----------
  let paint: { value: string; id: number } | null = null;
  function paintCell(i: number, value: string) {
    if (cells[i] === value) return;
    slide.nono_picture = undefined;
    setCells(cells.slice(0, i) + value + cells.slice(i + 1));
  }
  function down(e: PointerEvent, i: number) {
    if (e.button > 0) return;
    e.preventDefault();
    sel = i;
    paint = { value: cells[i] === '1' ? '0' : '1', id: e.pointerId };
    paintCell(i, paint.value);
  }
  function move(e: PointerEvent) {
    if (!paint || e.pointerId !== paint.id) return;
    const el = document.elementFromPoint(e.clientX, e.clientY)?.closest('[data-paint]') as HTMLElement | null;
    if (el && el.dataset.slide === slide.id) paintCell(Number(el.dataset.paint), paint.value);
  }
  function up() {
    paint = null;
  }
  let pointed = false;
  function click(i: number) {
    if (pointed) {
      pointed = false;
      return;
    }
    paintCell(i, cells[i] === '1' ? '0' : '1');
  }
  function key(e: KeyboardEvent, i: number) {
    const moves: Record<string, number> = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -C, ArrowDown: C };
    const d = moves[e.key];
    if (d !== undefined) {
      const j = i + d;
      if (j < 0 || j >= R * C || (Math.abs(d) === 1 && Math.floor(j / C) !== Math.floor(i / C))) return;
      e.preventDefault();
      sel = j;
      (document.getElementById(`nne-${slide.id}-${j}`) as HTMLElement | null)?.focus();
    } else if (e.key === ' ' || e.key === 'Enter') {
      e.preventDefault();
      paintCell(i, cells[i] === '1' ? '0' : '1');
    }
  }
  const cellLabel = (i: number) =>
    `${t('nonogram.cellShort', { row: Math.floor(i / C) + 1, col: (i % C) + 1 })}: ${cells[i] === '1' ? t('nonogram.filled') : t('nonogram.empty')}${stuck.has(i) ? ', ' + t('nonogram.stuckCell') : ''}`;

  // ---------- image ----------
  let pixels: { data: Uint8ClampedArray; width: number; height: number; src: string } | null = null;
  let loading = $state(false);
  let failed = $state(false);
  let cancelled = false;
  onDestroy(() => (cancelled = true));
  async function load(src: string) {
    if (pixels?.src === src) return pixels;
    loading = true;
    failed = false;
    try {
      const img = new Image();
      img.src = src;
      await img.decode();
      const scale = Math.min(1, 300 / Math.max(img.naturalWidth, img.naturalHeight));
      const w = Math.max(1, Math.round(img.naturalWidth * scale)), h = Math.max(1, Math.round(img.naturalHeight * scale));
      const cv = document.createElement('canvas');
      cv.width = w;
      cv.height = h;
      const ctx = cv.getContext('2d')!;
      ctx.drawImage(img, 0, 0, w, h);
      pixels = { data: ctx.getImageData(0, 0, w, h).data, width: w, height: h, src };
      return pixels;
    } catch {
      failed = true;
      return null;
    } finally {
      loading = false;
    }
  }
  async function convert() {
    const src = slide.nono_image;
    if (!src) return;
    const p = await load(src);
    if (!p || cancelled || slide.nono_image !== src) return;
    const r = imageToNonogram(p.data, p.width, p.height, R, C, threshold, invert);
    slide.nono_picture = undefined;
    slide.nono_colors = undefined;
    setCells(r.cells, useColors ? r.colors : undefined);
  }
  /** Rows and columns that keep the image's proportions within the limits. */
  async function fitSize() {
    const p = slide.nono_image ? await load(slide.nono_image) : null;
    if (!p) return;
    const side = Math.max(R, C);
    const ratio = p.width / p.height;
    const clamp = (n: number) => Math.min(MAX_NONO_SIDE, Math.max(MIN_NONO_SIDE, Math.round(n)));
    setSize(clamp(ratio >= 1 ? side / ratio : side), clamp(ratio >= 1 ? side : side * ratio));
  }

  const share = (e: Event) => {
    const v = parseNumber(val(e));
    slide.solve_share = v === undefined ? 0 : Math.round(v);
    changed();
  };
  const clueText = (c: number[]) => (c.length ? c.join(' ') : '0');
</script>

<div class="field"><span class="label" id="nsrc-{slide.id}">{t('nonogram.source')}</span>
  <div class="seg-wrap" role="group" aria-labelledby="nsrc-{slide.id}">
    {#each ['paint', 'picture', 'image'] as s (s)}
      <button class="btn sm" type="button" class:on={source === s} aria-pressed={source === s} onclick={() => setSource(s as typeof source)}>{t('nonogram.source.' + s)}</button>
    {/each}
  </div>
</div>

{#if source === 'picture'}
  <label class="field"><span>{t('nonogram.picture')}</span>
    <select value={slide.nono_picture ?? ''} onchange={(e) => pickPicture(val(e))}>
      {#if !slide.nono_picture}<option value="">{t('nonogram.pictureEdited')}</option>{/if}
      {#each Object.keys(NONO_PICTURES) as name (name)}<option value={name}>{t('nonogram.pictureName.' + name)}</option>{/each}
    </select>
  </label>
{:else if source === 'image'}
  <div class="field"><span class="label">{t('nonogram.image')}</span>
    <ImageField id="nni-{slide.id}" name={t('nonogram.image')} image={slide.nono_image || undefined} noAlt uploadOnly
      onchange={(image) => { slide.nono_image = image; if (image) convert(); else changed(); }} />
    <small class="hint">{t('nonogram.imageHint')}</small>
  </div>
  {#if slide.nono_image}
    <div class="grid2">
      <label class="field"><span>{t('nonogram.threshold', { value: threshold })}</span>
        <input type="range" min="10" max="245" step="5" bind:value={threshold} onchange={convert} aria-describedby="nthr-{slide.id}" />
        <small class="hint" id="nthr-{slide.id}">{t('nonogram.thresholdHint')}</small>
      </label>
      <div class="field checks">
        <label class="check"><input type="checkbox" bind:checked={invert} onchange={convert} />{t('nonogram.invert')}</label>
        <label class="check"><input type="checkbox" bind:checked={useColors} onchange={convert} />{t('nonogram.useColors')}</label>
        <button class="btn sm" type="button" onclick={fitSize}><Icon name="image" size={16} />{t('nonogram.fitSize')}</button>
      </div>
    </div>
    {#if loading}<p class="hint" role="status">{t('nonogram.converting')}</p>{/if}
    {#if failed}<p class="hint bad" role="status">{t('nonogram.imageFailed')}</p>{/if}
  {/if}
{/if}

<div class="grid3">
  <label class="field"><span>{t('nonogram.rows')}</span>
    <select value={R} onchange={(e) => setSize(Number(val(e)), C)}>{#each SIDES as n (n)}<option value={n}>{n}</option>{/each}</select>
  </label>
  <label class="field"><span>{t('nonogram.cols')}</span>
    <select value={C} onchange={(e) => setSize(R, Number(val(e)))}>{#each SIDES as n (n)}<option value={n}>{n}</option>{/each}</select>
  </label>
  <label class="field"><span>{t('nonogram.solveShare')}</span>
    <input type="number" min="0" max="100" value={slide.solve_share ?? 0} oninput={share} aria-describedby="nshare-{slide.id}" />
  </label>
</div>
<small class="hint" id="nshare-{slide.id}">{t('nonogram.solveShareHint')}</small>
<div class="seg-wrap presets" role="group" aria-label={t('nonogram.presets')}>
  {#each NONO_PRESETS as n (n)}
    <button class="btn sm" type="button" class:on={R === n && C === n} aria-pressed={R === n && C === n} onclick={() => setSize(n, n)}>{n} × {n}</button>
  {/each}
  <button class="btn sm" type="button" onclick={() => { slide.nono_picture = undefined; setCells('0'.repeat(R * C)); }}><Icon name="trash" size={16} />{t('nonogram.clearPicture')}</button>
  <button class="btn sm" type="button" onclick={() => { slide.nono_picture = undefined; setCells([...cells].map((v) => (v === '1' ? '0' : '1')).join('')); }}>{t('nonogram.invertPicture')}</button>
</div>

<div class="field">
  <span class="label" id="npaint-{slide.id}">{t('nonogram.paint')}</span>
  <small class="hint" id="npainth-{slide.id}">{t('nonogram.paintHint')}</small>
  <div class="paint-wrap">
    <div class="paint" style:--cols={C}>
      <div class="pcc" aria-hidden="true"><span></span>{#each clues.colClues as c, k (k)}<span>{#each c.length ? c : [0] as v, j (j)}<b>{v}</b>{/each}</span>{/each}</div>
      <div role="grid" aria-labelledby="npaint-{slide.id}" aria-describedby="npainth-{slide.id}" tabindex="-1" onpointermove={move} onpointerup={() => { up(); pointed = true; }} onpointercancel={up} onpointerleave={up}>
        {#each Array.from({ length: R }, (_, r) => r) as r (r)}
          <div role="row" class="prow">
            <span class="prc" aria-hidden="true">{clueText(clues.rowClues[r])}</span>
            {#each Array.from({ length: C }, (_, c) => r * C + c) as i (i)}
              <div role="gridcell" id="nne-{slide.id}-{i}" data-paint={i} data-slide={slide.id} tabindex={sel === i ? 0 : -1}
                aria-label={cellLabel(i)} class="pc" class:on={cells[i] === '1'} class:stuck={stuck.has(i)}
                class:b5={(i % C) % 5 === 4 && i % C !== C - 1} class:r5={r % 5 === 4 && r !== R - 1}
                style:--color={cells[i] === '1' ? slide.nono_colors?.[i] || null : null}
                onpointerdown={(e) => down(e, i)} onclick={() => click(i)} onkeydown={(e) => key(e, i)} onfocus={() => (sel = i)}></div>
            {/each}
          </div>
        {/each}
      </div>
    </div>
  </div>
  <p class="hint" aria-live="polite">
    {t('nonogram.filledCount', { count: filledCount, total: R * C })}
    {#if filledCount === 0}<strong class="bad">{t('nonogram.emptyPicture')}</strong>
    {:else if !checked}{t('nonogram.checkPending')}
    {:else if checked.line_solvable}<span class="ok"><Icon name="check" size={14} />{t('nonogram.lineSolvable')}</span>
    {:else}<strong class="bad">{t(checked.solutions === 2 ? 'nonogram.manySolutions' : checked.solutions === 1 ? 'nonogram.notLineSolvable' : 'nonogram.unknownSolutions', { count: stuck.size })}</strong>{/if}
  </p>
</div>

<label class="check"><input type="checkbox" checked={!!slide.nono_check} onchange={(e) => { slide.nono_check = (e.currentTarget as HTMLInputElement).checked; changed(); }} aria-describedby="nchk-{slide.id}" />{t('nonogram.allowCheck')}</label>
<small class="hint" id="nchk-{slide.id}">{t('nonogram.allowCheckHint')}</small>

<style>
  .hint { display: block; margin: 0 0 0.5rem; color: var(--muted); }
  .seg-wrap { display: flex; flex-wrap: wrap; gap: 0.35rem; }
  .presets { margin: 0 0 0.8rem; }
  .btn.on { background: var(--primary); color: var(--on-primary); border-color: var(--primary); }
  .grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 0 0.7rem; align-items: start; }
  .grid3 { display: grid; grid-template-columns: 1fr 1fr 2fr; gap: 0 0.7rem; align-items: end; }
  .checks { display: grid; gap: 0.2rem; justify-items: start; }
  .bad { color: var(--danger); }
  .ok { color: var(--success, var(--primary)); font-weight: 650; display: inline-flex; gap: 0.2rem; align-items: center; }
  .paint-wrap { overflow-x: auto; touch-action: none; }
  .paint { width: max-content; user-select: none; -webkit-user-select: none; font-size: 0.75rem; font-variant-numeric: tabular-nums; }
  .pcc { display: flex; align-items: flex-end; }
  .pcc span { width: 1.6rem; display: flex; flex-direction: column; align-items: center; line-height: 1.1; }
  .pcc span:first-child { width: 4.5rem; }
  .prow { display: flex; }
  .prc { width: 4.5rem; text-align: right; padding-right: 0.3rem; align-self: center; white-space: nowrap; overflow: hidden; }
  .pc { width: 1.6rem; height: 1.6rem; box-sizing: border-box; border: 1px solid var(--border); background: var(--surface); cursor: pointer; }
  .prc + .pc { border-left: 2px solid var(--text); }
  .prow:first-child .pc { border-top: 2px solid var(--text); }
  .prow:last-child .pc { border-bottom: 2px solid var(--text); }
  .pc:last-child { border-right: 2px solid var(--text); }
  .pc.b5 { border-right: 2px solid var(--text); }
  .pc.r5 { border-bottom: 2px solid var(--text); }
  .pc.on { background: var(--color, var(--text)); }
  .pc.stuck { background-image: repeating-linear-gradient(45deg, transparent 0 3px, var(--danger) 3px 5px); }
  .pc:focus-visible { outline: 3px solid var(--primary); outline-offset: -3px; box-shadow: inset 0 0 0 5px var(--surface); }
  @media (max-width: 40rem) { .grid2, .grid3 { grid-template-columns: 1fr 1fr; } }
</style>
