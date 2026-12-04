<script lang="ts">
  import { art } from '../lib/artimg';
  import type { Answer, Point, Slide } from '../lib/types';
  import { MATRIX_MAX, fractionToMatrix, matrixToPercent, nudge, pinFromClick } from '../lib/interactive';
  import { matrixStep, pos100, snapMatrix } from '../lib/exercises';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  // Two-axis positioning: tap-to-place on a board, keyboard-movable markers
  // and a slider pair per item. Positions are 0–10 on the wire and shown as
  // 0–100; with discrete steps they snap to the grid.
  let { slide, previous, busy = false, disabled = false, onsubmit }: { slide: Slide; previous?: Answer; busy?: boolean; disabled?: boolean; onsubmit: (a: Answer) => void } = $props();

  const items = $derived(slide.options ?? []);
  const xLabel = $derived(slide.x_label || 'X');
  const yLabel = $derived(slide.y_label || 'Y');
  const step = $derived(matrixStep(slide));
  // svelte-ignore state_referenced_locally
  let positions = $state<Record<string, Point>>({ ...(previous?.positions ?? {}) });
  // svelte-ignore state_referenced_locally
  let selected = $state<string>((slide.options ?? []).find((o) => !previous?.positions?.[o.id])?.id ?? slide.options?.[0]?.id ?? '');
  let board = $state<HTMLDivElement>();
  let dragging: string | null = null;
  const placed = $derived(items.filter((o) => positions[o.id]).length);
  const label = (id: string) => {
    const o = items.find((x) => x.id === id);
    return o?.label || o?.alt || '';
  };
  const ends = (v: number, lo?: string, hi?: string) => (v <= 2 && lo ? ` (${lo})` : v >= 8 && hi ? ` (${hi})` : '');
  const describe = (id: string) => {
    const p = positions[id];
    return p
      ? ta('part.matrixAt', { item: label(id), x: xLabel, xv: pos100(p.x) + ends(p.x, slide.x_min_label, slide.x_max_label), y: yLabel, yv: pos100(p.y) + ends(p.y, slide.y_min_label, slide.y_max_label) })
      : label(id);
  };

  function setPos(id: string, p: Point) {
    positions = { ...positions, [id]: { x: snapMatrix(slide, p.x), y: snapMatrix(slide, p.y) } };
  }
  function placeAt(id: string, e: PointerEvent) {
    if (!board) return;
    const f = pinFromClick(e.clientX, e.clientY, board.getBoundingClientRect());
    if (f) setPos(id, fractionToMatrix(f.x, f.y));
  }
  function down(e: PointerEvent) {
    if (disabled || !board) return;
    const hit = (e.target as HTMLElement).closest<HTMLElement>('[data-item]')?.dataset.item;
    const id = hit ?? selected;
    if (!id) return;
    e.preventDefault();
    dragging = id;
    board.setPointerCapture?.(e.pointerId);
    placeAt(id, e);
  }
  function move(e: PointerEvent) {
    if (dragging) placeAt(dragging, e);
  }
  function up() {
    if (dragging && dragging === selected) {
      // Move on to the next item that is not placed yet.
      const next = items.find((o) => !positions[o.id]);
      if (next) selected = next.id;
    }
    dragging = null;
  }
  function key(e: KeyboardEvent, id: string) {
    const d = e.shiftKey ? step * (slide.steps ? 2 : 4) : step;
    const moves: Record<string, [number, number]> = { ArrowLeft: [-d, 0], ArrowRight: [d, 0], ArrowUp: [0, d], ArrowDown: [0, -d] };
    if (moves[e.key]) {
      e.preventDefault();
      setPos(id, nudge(positions[id] ?? { x: MATRIX_MAX / 2, y: MATRIX_MAX / 2 }, ...moves[e.key]));
    } else if (e.key === 'Delete' || e.key === 'Backspace') {
      e.preventDefault();
      const rest = { ...positions };
      delete rest[id];
      positions = rest;
    }
  }
  const slider = (e: Event) => +(e.currentTarget as HTMLInputElement).value / 10;
</script>

<div class="matrix">
  <p class="hint">{ta('part.matrixHint')}</p>
  <div class="chips" role="group" aria-label={ta('part.matrixItems')}>
    {#each items as o, i (o.id)}
      <button type="button" class="chip" class:sel={selected === o.id} class:done={!!positions[o.id]} aria-pressed={selected === o.id} onclick={() => (selected = o.id)} {disabled}>
        <span class="n" style:background="var(--chart-{(i % 6) + 1})">{i + 1}</span>
        {#if o.image}<img use:art={o.image} alt={o.label ? '' : o.alt} />{/if}
        {#if o.label}<span>{o.label}</span>{/if}
      </button>
    {/each}
  </div>
  <div class="wrap">
    <span class="ylab"><span class="end">{slide.y_min_label ?? ''}</span><strong>{yLabel} ↑</strong><span class="end">{slide.y_max_label ?? ''}</span></span>
    <div
      class="board"
      class:grid={(slide.steps ?? 0) >= 2}
      style:--cells={Math.max(1, (slide.steps ?? 2) - 1)}
      bind:this={board}
      role="application"
      aria-label={ta('part.matrixBoard', { x: xLabel, y: yLabel })}
      aria-describedby="mx-keys-{slide.id}"
      onpointerdown={down}
      onpointermove={move}
      onpointerup={up}
      onpointercancel={up}
    >
      {#each [0, 1, 2, 3] as q (q)}<span class="q q{q}" aria-hidden="true">{slide.quadrants?.[q] ?? ''}</span>{/each}
      {#each items as o, i (o.id)}
        {@const p = positions[o.id]}
        {#if p}
          {@const pc = matrixToPercent(p)}
          <button type="button" class="mk" data-item={o.id} style:left="{pc.left}%" style:top="{pc.top}%" style:--c="var(--chart-{(i % 6) + 1})"
            aria-label="{i + 1}. {describe(o.id)}" onkeydown={(e) => key(e, o.id)} onfocus={() => (selected = o.id)} {disabled}>{i + 1}</button>
        {/if}
      {/each}
    </div>
    <span class="xlab"><span class="end">{slide.x_min_label ?? ''}</span><strong>{xLabel} →</strong><span class="end">{slide.x_max_label ?? ''}</span></span>
  </div>
  <p class="hint small" id="mx-keys-{slide.id}">{ta('part.matrixKeys')}</p>
  <details>
    <summary>{ta('part.useSliders')}</summary>
    {#each items as o (o.id)}
      {@const p = positions[o.id] ?? { x: MATRIX_MAX / 2, y: MATRIX_MAX / 2 }}
      <fieldset>
        <legend>{label(o.id)}</legend>
        <label>{xLabel} <input type="range" min="0" max="100" step={step * 10} value={p.x * 10} {disabled} aria-valuetext={String(pos100(p.x)) + ends(p.x, slide.x_min_label, slide.x_max_label)} oninput={(e) => setPos(o.id, { ...p, x: slider(e) })} /></label>
        <label>{yLabel} <input type="range" min="0" max="100" step={step * 10} value={p.y * 10} {disabled} aria-valuetext={String(pos100(p.y)) + ends(p.y, slide.y_min_label, slide.y_max_label)} oninput={(e) => setPos(o.id, { ...p, y: slider(e) })} /></label>
      </fieldset>
    {/each}
  </details>
  <p class="sr-only" aria-live="polite">{selected ? describe(selected) : ''}</p>
  <button class="btn primary xl" type="button" disabled={placed === 0 || busy || disabled} onclick={() => onsubmit({ positions })}>{busy ? ta('part.sending') : ta('part.submit')}</button>
</div>

<style>
  .matrix { display: grid; gap: 0.7rem; }
  .hint { color: var(--muted); margin: 0; font-size: 0.95rem; }
  .hint.small { font-size: 0.82rem; }
  .chips { display: flex; flex-wrap: wrap; gap: 0.4rem; }
  .chip { display: inline-flex; align-items: center; gap: 0.45rem; min-height: 44px; padding: 0.3rem 0.8rem 0.3rem 0.35rem; border-radius: 999px; border: 2px solid var(--border); background: var(--surface); color: var(--text); font: inherit; font-weight: 650; cursor: pointer; }
  .chip img { width: 32px; height: 32px; object-fit: cover; border-radius: 6px; }
  .chip.sel { border-color: var(--primary); background: var(--primary-soft); }
  .chip.done:not(.sel) { opacity: 0.75; }
  .n { width: 1.7rem; height: 1.7rem; border-radius: 50%; display: grid; place-items: center; color: #fff; font-weight: 800; font-size: 0.85rem; text-shadow: 0 1px 2px #0006; background: #444; }
  .wrap { display: grid; grid-template-columns: auto 1fr; grid-template-rows: 1fr auto; gap: 0.3rem; }
  .ylab { writing-mode: vertical-rl; transform: rotate(180deg); display: flex; justify-content: space-between; text-align: center; color: var(--muted); font-size: 0.85rem; }
  .xlab { grid-column: 2; display: flex; justify-content: space-between; gap: 0.5rem; color: var(--muted); font-size: 0.85rem; }
  .ylab strong, .xlab strong { color: var(--text); }
  .end { font-size: 0.78rem; }
  .board { position: relative; aspect-ratio: 1; border-radius: var(--radius); border: 2px solid var(--border); touch-action: none; cursor: crosshair; overflow: hidden;
    background: linear-gradient(var(--border), var(--border)) center / 2px 100% no-repeat, linear-gradient(var(--border), var(--border)) center / 100% 2px no-repeat, var(--surface); }
  .board.grid { background-image: linear-gradient(var(--border), var(--border)), linear-gradient(var(--border), var(--border)),
    repeating-linear-gradient(90deg, transparent 0 calc(100% / var(--cells) - 1px), color-mix(in srgb, var(--border) 60%, transparent) 0 calc(100% / var(--cells))),
    repeating-linear-gradient(0deg, transparent 0 calc(100% / var(--cells) - 1px), color-mix(in srgb, var(--border) 60%, transparent) 0 calc(100% / var(--cells)));
    background-size: 2px 100%, 100% 2px, 100% 100%, 100% 100%; background-position: center; background-repeat: no-repeat; }
  .q { position: absolute; width: 50%; height: 50%; display: grid; place-items: center; padding: 0.4rem; text-align: center; font-size: 0.78rem; font-weight: 700; color: var(--muted); pointer-events: none; }
  .q0 { left: 0; top: 0; } .q1 { right: 0; top: 0; } .q2 { left: 0; bottom: 0; } .q3 { right: 0; bottom: 0; }
  .mk { position: absolute; width: 44px; height: 44px; margin: -22px 0 0 -22px; border-radius: 50%; border: 3px solid var(--surface); background: var(--c); color: #fff; font: inherit; font-weight: 850; text-shadow: 0 1px 2px #0006; box-shadow: var(--shadow); cursor: grab; transition: left 0.12s, top 0.12s; }
  .mk:focus-visible { box-shadow: var(--focus); }
  details { border: 1px solid var(--border); border-radius: var(--radius-sm); padding: 0.4rem 0.7rem; }
  summary { min-height: 44px; display: flex; align-items: center; cursor: pointer; font-weight: 650; }
  fieldset { border: 0; padding: 0.4rem 0; margin: 0; display: grid; gap: 0.2rem; }
  legend { font-weight: 700; padding: 0; }
  fieldset label { display: grid; grid-template-columns: 6rem 1fr; align-items: center; gap: 0.5rem; font-size: 0.9rem; }
  fieldset input { min-height: 44px; accent-color: var(--primary); }
  @media (prefers-reduced-motion: reduce) { .mk { transition: none; } }
</style>
