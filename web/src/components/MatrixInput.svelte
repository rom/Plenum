<script lang="ts">
  import type { Answer, Point, Slide } from '../lib/types';
  import { MATRIX_MAX, fractionToMatrix, matrixToPercent, nudge, pinFromClick } from '../lib/interactive';
  import { t } from '../state/i18n.svelte';

  // Tap-to-place on a 2×2 board, with keyboard-movable markers and a slider
  // pair per item as a fallback.
  let { slide, previous, busy = false, disabled = false, onsubmit }: { slide: Slide; previous?: Answer; busy?: boolean; disabled?: boolean; onsubmit: (a: Answer) => void } = $props();

  const items = $derived(slide.options ?? []);
  const xLabel = $derived(slide.x_label || 'X');
  const yLabel = $derived(slide.y_label || 'Y');
  // svelte-ignore state_referenced_locally
  let positions = $state<Record<string, Point>>({ ...(previous?.positions ?? {}) });
  // svelte-ignore state_referenced_locally
  let selected = $state<string>((slide.options ?? []).find((o) => !previous?.positions?.[o.id])?.id ?? slide.options?.[0]?.id ?? '');
  let board = $state<HTMLDivElement>();
  let dragging: string | null = null;
  const placed = $derived(items.filter((o) => positions[o.id]).length);
  const label = (id: string) => items.find((o) => o.id === id)?.label ?? '';
  const describe = (id: string) => {
    const p = positions[id];
    return p ? t('part.matrixAt', { item: label(id), x: xLabel, xv: p.x, y: yLabel, yv: p.y }) : label(id);
  };

  function setPos(id: string, p: Point) {
    positions = { ...positions, [id]: p };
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
    const d = e.shiftKey ? 2 : 0.5;
    const moves: Record<string, [number, number]> = { ArrowLeft: [-d, 0], ArrowRight: [d, 0], ArrowUp: [0, d], ArrowDown: [0, -d] };
    if (moves[e.key]) {
      e.preventDefault();
      setPos(id, nudge(positions[id] ?? { x: 5, y: 5 }, ...moves[e.key]));
    } else if (e.key === 'Delete' || e.key === 'Backspace') {
      e.preventDefault();
      const rest = { ...positions };
      delete rest[id];
      positions = rest;
    }
  }
</script>

<div class="matrix">
  <p class="hint">{t('part.matrixHint')}</p>
  <div class="chips" role="group" aria-label={t('part.matrixItems')}>
    {#each items as o, i (o.id)}
      <button type="button" class="chip" class:sel={selected === o.id} class:done={!!positions[o.id]} aria-pressed={selected === o.id} onclick={() => (selected = o.id)} {disabled}>
        <span class="n" style:background="var(--chart-{(i % 6) + 1})">{i + 1}</span>{o.label}
      </button>
    {/each}
  </div>
  <div class="wrap">
    <span class="ylab">{yLabel} ↑</span>
    <div
      class="board"
      bind:this={board}
      role="application"
      aria-label={t('part.matrixBoard', { x: xLabel, y: yLabel })}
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
            aria-label={describe(o.id)} onkeydown={(e) => key(e, o.id)} onfocus={() => (selected = o.id)} {disabled}>{i + 1}</button>
        {/if}
      {/each}
    </div>
    <span class="xlab">{xLabel} →</span>
  </div>
  <p class="hint small">{t('part.matrixKeys')}</p>
  <details>
    <summary>{t('part.useSliders')}</summary>
    {#each items as o (o.id)}
      {@const p = positions[o.id] ?? { x: MATRIX_MAX / 2, y: MATRIX_MAX / 2 }}
      <fieldset>
        <legend>{o.label}</legend>
        <label>{xLabel} <input type="range" min="0" max={MATRIX_MAX} step="0.5" value={p.x} {disabled} oninput={(e) => setPos(o.id, { ...p, x: +(e.currentTarget as HTMLInputElement).value })} /></label>
        <label>{yLabel} <input type="range" min="0" max={MATRIX_MAX} step="0.5" value={p.y} {disabled} oninput={(e) => setPos(o.id, { ...p, y: +(e.currentTarget as HTMLInputElement).value })} /></label>
      </fieldset>
    {/each}
  </details>
  <p class="sr-only" aria-live="polite">{selected ? describe(selected) : ''}</p>
  <button class="btn primary xl" type="button" disabled={placed === 0 || busy || disabled} onclick={() => onsubmit({ positions })}>{busy ? t('part.sending') : t('part.submit')}</button>
</div>

<style>
  .matrix { display: grid; gap: 0.7rem; }
  .hint { color: var(--muted); margin: 0; font-size: 0.95rem; }
  .hint.small { font-size: 0.82rem; }
  .chips { display: flex; flex-wrap: wrap; gap: 0.4rem; }
  .chip { display: inline-flex; align-items: center; gap: 0.45rem; min-height: 44px; padding: 0.3rem 0.8rem 0.3rem 0.35rem; border-radius: 999px; border: 2px solid var(--border); background: var(--surface); color: var(--text); font: inherit; font-weight: 650; cursor: pointer; }
  .chip.sel { border-color: var(--primary); background: var(--primary-soft); }
  .chip.done:not(.sel) { opacity: 0.75; }
  .n { width: 1.7rem; height: 1.7rem; border-radius: 50%; display: grid; place-items: center; color: #fff; font-weight: 800; font-size: 0.85rem; text-shadow: 0 1px 2px #0006; }
  .wrap { display: grid; grid-template-columns: auto 1fr; grid-template-rows: 1fr auto; gap: 0.3rem; }
  .ylab { writing-mode: vertical-rl; transform: rotate(180deg); text-align: center; font-weight: 700; color: var(--muted); font-size: 0.85rem; }
  .xlab { grid-column: 2; text-align: center; font-weight: 700; color: var(--muted); font-size: 0.85rem; }
  .board { position: relative; aspect-ratio: 1; border-radius: var(--radius); border: 2px solid var(--border); touch-action: none; cursor: crosshair; overflow: hidden;
    background: linear-gradient(var(--border), var(--border)) center / 2px 100% no-repeat, linear-gradient(var(--border), var(--border)) center / 100% 2px no-repeat, var(--surface); }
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
</style>
