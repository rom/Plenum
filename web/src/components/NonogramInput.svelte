<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import type { Answer, Slide } from '../lib/types';
  import { duration } from '../lib/puzzles';
  import { lineDone, MAX_NONO_CHECKS, NONO_FILLED, NONO_MARKED, NONO_UNKNOWN, nonoMatches } from '../lib/nonogram';
  import { ask } from '../state/ask.svelte';
  import { audienceT } from '../state/audience.svelte';
  import Confetti from './Confetti.svelte';
  import Icon from './Icon.svelte';
  const ta = audienceT();

  // A nonogram on the phone: everyone rebuilds the same picture from the
  // clues. Tap fills a cell (or marks it empty in X mode), a long press
  // marks it, dragging paints several cells; keyboard: arrow keys move,
  // Space fills, X marks, Backspace clears. The picture stays on the
  // server, which tells when the grid matches the clues; an optional
  // error check names the rows and columns that hold a mistake.
  let { slide, previous, busy = false, disabled = false, onsubmit }: {
    slide: Slide; previous?: Answer; busy?: boolean; disabled?: boolean; onsubmit: (a: Answer) => void;
  } = $props();

  // svelte-ignore state_referenced_locally
  const g = slide.nonogram;
  const R = g?.rows ?? 0;
  const C = g?.cols ?? 0;
  const rowClues = g?.row_clues ?? [];
  const colClues = g?.col_clues ?? [];
  // svelte-ignore state_referenced_locally
  const resumed = previous?.cells?.length === R * C ? previous.cells : undefined;
  let cells = $state<number[]>(resumed ? [...resumed] : Array(R * C).fill(NONO_UNKNOWN));
  let history = $state<number[][]>([]);
  let sel = $state(0);
  let mode = $state<'fill' | 'mark' | 'move'>('fill');
  let zoom = $state(1);
  let announce = $state('');
  // The rows and columns the last error check found mistakes in (0-based).
  let wrong = $state<{ rows: number[]; cols: number[] } | null>(null);

  const done = $derived(!!previous?.done_at);
  const revealed = $derived(!!slide.revealed && !!slide.nonogram?.cells);
  const locked = $derived(disabled || done || revealed);
  const picture = $derived(slide.nonogram?.cells ?? '');
  const view = $derived(revealed ? [...picture].map((v) => (v === '1' ? NONO_FILLED : NONO_UNKNOWN)) : cells);
  const checksLeft = $derived(MAX_NONO_CHECKS - (previous?.checks ?? 0));
  const filled = $derived(cells.filter((v) => v === NONO_FILLED).length);
  const goal = rowClues.reduce((s, c) => s + c.reduce((a, b) => a + b, 0), 0);
  const matches = $derived(nonoMatches(rowClues, colClues, cells));
  const rowLine = (r: number) => cells.slice(r * C, r * C + C);
  const colLine = (c: number) => Array.from({ length: R }, (_, r) => cells[r * C + c]);
  const rowOk = $derived(Array.from({ length: R }, (_, r) => lineDone(rowClues[r], rowLine(r))));
  const colOk = $derived(Array.from({ length: C }, (_, c) => lineDone(colClues[c], colLine(c))));
  const big = R > 10 || C > 10;
  const rowClueLen = Math.max(1, ...rowClues.map((c) => c.length));
  const colClueLen = Math.max(1, ...colClues.map((c) => c.length));

  $effect(() => {
    const p = previous;
    if (p?.wrong_rows) wrong = { rows: p.wrong_rows, cols: p.wrong_cols ?? [] };
  });

  let timer: ReturnType<typeof setTimeout> | undefined;
  onDestroy(() => {
    clearTimeout(timer);
    clearTimeout(press);
  });
  function send(now = false) {
    clearTimeout(timer);
    const a = { cells: [...cells] };
    if (now) onsubmit(a);
    else timer = setTimeout(() => onsubmit(a), 1200);
  }
  // The empty grid goes to the server at once: it starts the clock.
  onMount(() => {
    if (!resumed && !locked && g) onsubmit({ cells: [...cells] });
  });

  const clueText = (c: number[]) => (c.length ? c.join(' ') : '0');
  function cellState(v: number): string {
    return v === NONO_FILLED ? ta('nonogram.filled') : v === NONO_MARKED ? ta('nonogram.marked') : ta('nonogram.empty');
  }
  function label(i: number): string {
    const r = Math.floor(i / C), c = i % C;
    let s = ta('nonogram.cell', { row: r + 1, col: c + 1, rowClue: clueText(rowClues[r]), colClue: clueText(colClues[c]) }) + ': ' + cellState(view[i]);
    if (wrong && (wrong.rows.includes(r) || wrong.cols.includes(c))) s += ', ' + ta('nonogram.checkLine');
    return s;
  }
  function remember() {
    history = [...history.slice(-99), [...cells]];
  }
  function set(i: number, v: number) {
    if (cells[i] !== v) cells = cells.map((x, k) => (k === i ? v : x));
  }
  /** What a tap does to a cell: the mode's state, or back to unknown when it already has it. */
  function toggled(i: number, target: number): number {
    return cells[i] === target ? NONO_UNKNOWN : target;
  }
  function changedCells(final = false) {
    announce = label(sel);
    send(final || nonoMatches(rowClues, colClues, cells));
  }
  function tap(i: number, target = mode === 'mark' ? NONO_MARKED : NONO_FILLED) {
    if (locked) return;
    sel = i;
    remember();
    set(i, toggled(i, target));
    changedCells();
  }
  function undo() {
    const last = history.at(-1);
    if (!last || locked) return;
    history = history.slice(0, -1);
    cells = last;
    announce = ta('nonogram.undone');
    send();
  }

  // ---------- touch and mouse: tap, long press, drag ----------
  let stroke: { start: number; value: number; moved: boolean; long: boolean; id: number } | null = null;
  let press: ReturnType<typeof setTimeout> | undefined;
  let pointed = false;
  function cellAt(x: number, y: number): number {
    const el = document.elementFromPoint(x, y)?.closest('[data-cell]') as HTMLElement | null;
    return el && el.dataset.slide === slide.id ? Number(el.dataset.cell) : -1;
  }
  function down(e: PointerEvent, i: number) {
    if (locked || mode === 'move' || e.button > 0) return;
    e.preventDefault();
    sel = i;
    stroke = { start: i, value: toggled(i, mode === 'mark' ? NONO_MARKED : NONO_FILLED), moved: false, long: false, id: e.pointerId };
    clearTimeout(press);
    press = setTimeout(() => {
      if (!stroke || stroke.moved) return;
      // A long press marks the cell empty (X), whatever the mode.
      stroke.long = true;
      remember();
      set(i, toggled(i, NONO_MARKED));
      changedCells();
    }, 450);
  }
  function move(e: PointerEvent) {
    if (!stroke || e.pointerId !== stroke.id || stroke.long) return;
    const i = cellAt(e.clientX, e.clientY);
    if (i < 0 || (i === stroke.start && !stroke.moved)) return;
    if (!stroke.moved) {
      clearTimeout(press);
      stroke.moved = true;
      remember();
      set(stroke.start, stroke.value);
    }
    // Drags run along the start cell's row or column.
    const r0 = Math.floor(stroke.start / C), c0 = stroke.start % C;
    const r = Math.floor(i / C), c = i % C;
    const j = Math.abs(r - r0) >= Math.abs(c - c0) ? r * C + c0 : r0 * C + c;
    sel = j;
    set(j, stroke.value);
  }
  function up(e: PointerEvent) {
    if (!stroke || e.pointerId !== stroke.id) return;
    clearTimeout(press);
    const s = stroke;
    stroke = null;
    pointed = true;
    if (s.long) return;
    if (s.moved) changedCells();
    else tap(s.start);
  }
  function click(i: number) {
    // Pointers are handled above; a click without one comes from a screen
    // reader or switch access.
    if (pointed) {
      pointed = false;
      return;
    }
    tap(i);
  }

  // ---------- keyboard ----------
  function focusCell(i: number) {
    sel = i;
    (document.getElementById(`nng-${slide.id}-${i}`) as HTMLElement | null)?.focus();
    if (!locked) announce = '';
  }
  function key(e: KeyboardEvent, i: number) {
    const moves: Record<string, number> = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -C, ArrowDown: C };
    const d = moves[e.key];
    if (d !== undefined) {
      const j = i + d;
      if (j < 0 || j >= R * C || (Math.abs(d) === 1 && Math.floor(j / C) !== Math.floor(i / C))) return;
      e.preventDefault();
      focusCell(j);
    } else if (e.key === 'Home' || e.key === 'End') {
      e.preventDefault();
      const r = Math.floor(i / C) * C;
      focusCell(e.key === 'Home' ? r : r + C - 1);
    } else if (e.key === ' ' || e.key === 'Enter') {
      e.preventDefault();
      tap(i, NONO_FILLED);
    } else if (e.key === 'x' || e.key === 'X') {
      e.preventDefault();
      tap(i, NONO_MARKED);
    } else if (e.key === 'Backspace' || e.key === 'Delete') {
      e.preventDefault();
      if (cells[i] !== NONO_UNKNOWN) tap(i, cells[i]);
    } else if ((e.key === 'z' || e.key === 'Z') && (e.ctrlKey || e.metaKey)) {
      e.preventDefault();
      undo();
    }
  }

  async function check() {
    if (locked || checksLeft <= 0) return;
    const ok = await ask(ta('nonogram.checkConfirm', { count: checksLeft }), { title: ta('nonogram.check'), confirm: ta('nonogram.checkGo') });
    if (!ok) return;
    clearTimeout(timer);
    onsubmit({ cells: [...cells], check: true });
  }
  const wrongText = $derived.by(() => {
    if (!wrong) return '';
    if (!wrong.rows.length && !wrong.cols.length) return ta('nonogram.checkClean');
    return ta('nonogram.checkFound', { rows: wrong.rows.map((r) => r + 1).join(', ') || '–', cols: wrong.cols.map((c) => c + 1).join(', ') || '–' });
  });
</script>

{#if !g}
  <p class="hint">{ta('part.notReady')}</p>
{:else}
  <div class="ng">
    <p class="progress" aria-live="polite">{revealed ? ta('nonogram.revealed') : ta('nonogram.progress', { count: filled, total: goal })}</p>
    {#if slide.puzzle_points && !revealed && !done}<p class="hint">{ta('puzzle.pointsUpTo', { points: slide.puzzle_points })}</p>{/if}
    <p class="hint" id="nng-hint-{slide.id}">{ta('nonogram.hint')}</p>
    {#if !locked}
      <div class="tools" role="group" aria-label={ta('nonogram.mode')}>
        <button type="button" class="btn" class:on={mode === 'fill'} aria-pressed={mode === 'fill'} onclick={() => (mode = 'fill')}><span class="sw fill" aria-hidden="true"></span>{ta('nonogram.modeFill')}</button>
        <button type="button" class="btn" class:on={mode === 'mark'} aria-pressed={mode === 'mark'} onclick={() => (mode = 'mark')}><Icon name="x" size={18} />{ta('nonogram.modeMark')}</button>
        {#if big}<button type="button" class="btn" class:on={mode === 'move'} aria-pressed={mode === 'move'} onclick={() => (mode = 'move')}><Icon name="move" size={18} />{ta('nonogram.modeMove')}</button>{/if}
        <button type="button" class="btn" disabled={history.length === 0} onclick={undo}><Icon name="undo" size={18} />{ta('nonogram.undo')}</button>
      </div>
    {/if}
    {#if big}
      <div class="tools" role="group" aria-label={ta('nonogram.zoom')}>
        <button type="button" class="btn" disabled={zoom <= 1} onclick={() => (zoom = Math.max(1, zoom - 0.5))} aria-label={ta('nonogram.zoomOut')}><Icon name="minus" size={18} /></button>
        <span class="muted" aria-live="polite">{Math.round(zoom * 100)} %</span>
        <button type="button" class="btn" disabled={zoom >= 2.5} onclick={() => (zoom = Math.min(2.5, zoom + 0.5))} aria-label={ta('nonogram.zoomIn')}><Icon name="plus" size={18} /></button>
      </div>
    {/if}
    <div class="wrap" class:pan={mode === 'move' || locked}>
      <div class="board" style:--cols={C} style:--rcl={rowClueLen} style:--ccl={colClueLen} style:--zoom={zoom}>
        <div class="colclues" aria-hidden="true">
          {#each colClues as clue, c (c)}
            <span class="cc" class:ok={colOk[c] && !revealed} class:bad={wrong?.cols.includes(c)}>{#each clue.length ? clue : [0] as v, k (k)}<b>{v}</b>{/each}</span>
          {/each}
        </div>
        <div class="grid" role="grid" aria-label={ta('nonogram.board', { rows: R, cols: C })} aria-describedby="nng-hint-{slide.id}" aria-readonly={locked} tabindex="-1"
          onpointermove={move} onpointerup={up} onpointercancel={up}>
          {#each Array.from({ length: R }, (_, r) => r) as r (r)}
            <div role="row" class="row">
              <span class="rc" aria-hidden="true" class:ok={rowOk[r] && !revealed} class:bad={wrong?.rows.includes(r)}>{#each rowClues[r].length ? rowClues[r] : [0] as v, k (k)}<b>{v}</b>{/each}</span>
              {#each Array.from({ length: C }, (_, c) => r * C + c) as i (i)}
                {@const v = view[i]}
                <div role="gridcell" id="nng-{slide.id}-{i}" data-cell={i} data-slide={slide.id} class="cell" tabindex={sel === i ? 0 : -1}
                  aria-label={label(i)} aria-selected={sel === i} aria-readonly={locked}
                  class:on={v === NONO_FILLED} class:x={v === NONO_MARKED} class:sel={sel === i && !locked}
                  class:b5={(i % C) % 5 === 4 && i % C !== C - 1} class:r5={r % 5 === 4 && r !== R - 1}
                  style:--color={revealed ? slide.nonogram?.colors?.[i] || null : null}
                  onpointerdown={(e) => down(e, i)} onclick={() => click(i)} onkeydown={(e) => key(e, i)} onfocus={() => (sel = i)}></div>
              {/each}
            </div>
          {/each}
        </div>
      </div>
    </div>
    {#if !locked && slide.nono_check}
      <div class="tools">
        <button type="button" class="btn" disabled={checksLeft <= 0 || busy} onclick={check}><Icon name="search" size={18} />{ta('nonogram.checkButton', { count: checksLeft })}</button>
      </div>
    {/if}
    {#if wrongText && !locked}<p class="hint" class:bad-text={!!wrong?.rows.length} role="status">{wrongText}</p>{/if}
    {#if done}
      <p class="done" role="status">{ta('nonogram.done', { time: duration((previous?.done_at ?? 0) - (previous?.start_at ?? 0)) })} 🎉</p>
      <Confetti />
    {:else if !revealed && matches && previous?.start_at && !busy}
      <p class="hint" role="status">{ta('nonogram.notYet')}</p>
    {/if}
    <p class="sr-only" aria-live="polite">{announce}</p>
  </div>
{/if}

<style>
  .ng { display: grid; gap: 0.7rem; }
  .progress { margin: 0; font-weight: 800; color: var(--primary); }
  .hint { color: var(--muted); margin: 0; }
  .muted { color: var(--muted); min-width: 3.5rem; text-align: center; }
  .tools { display: flex; flex-wrap: wrap; gap: 0.5rem; align-items: center; }
  .btn.on { background: var(--primary); color: var(--on-primary); border-color: var(--primary); }
  .sw { display: inline-block; width: 1rem; height: 1rem; border-radius: 2px; background: currentColor; }
  .wrap { overflow: auto; max-height: 75vh; touch-action: none; }
  .wrap.pan { touch-action: pan-x pan-y; }
  .board {
    --cs: calc(min(2.4rem, (min(100vw, 34rem) - 2.5rem) / (var(--cols) + var(--rcl) * 0.7)) * var(--zoom));
    width: max-content; margin-inline: auto; user-select: none; -webkit-user-select: none; font-variant-numeric: tabular-nums;
  }
  .colclues { display: flex; padding-left: calc(var(--rcl) * var(--cs) * 0.7); }
  .cc { width: var(--cs); display: flex; flex-direction: column; justify-content: flex-end; align-items: center; min-height: calc(var(--ccl) * 1.1em); font-size: calc(var(--cs) * 0.5); line-height: 1.1; }
  .rc { width: calc(var(--rcl) * var(--cs) * 0.7); display: flex; justify-content: flex-end; align-items: center; gap: 0.3em; padding-right: 0.3em; font-size: calc(var(--cs) * 0.5); }
  .cc b, .rc b { font-weight: 700; }
  .cc.ok, .rc.ok { color: var(--muted); text-decoration: line-through; }
  .cc.bad, .rc.bad { color: var(--danger); background: var(--danger-soft, transparent); outline: 2px solid var(--danger); outline-offset: -2px; }
  .grid { width: max-content; }
  .row { display: flex; }
  .rc + .cell { border-left: 2px solid var(--text); }
  .row:first-child .cell { border-top: 2px solid var(--text); }
  .row:last-child .cell { border-bottom: 2px solid var(--text); }
  .cell:last-child { border-right: 2px solid var(--text); }
  .cell { width: var(--cs); height: var(--cs); box-sizing: border-box; border: 1px solid var(--border); background: var(--surface); cursor: pointer; position: relative; }
  .cell.b5 { border-right: 2px solid var(--text); }
  .cell.r5 { border-bottom: 2px solid var(--text); }
  .cell.on { background: var(--color, var(--text)); }
  .cell.x::before, .cell.x::after { content: ''; position: absolute; inset: 45% 15%; background: var(--muted); transform: rotate(45deg); }
  .cell.x::after { transform: rotate(-45deg); }
  .cell.sel { outline: 3px solid var(--primary); outline-offset: -3px; z-index: 1; }
  .cell:focus-visible { outline: 3px solid var(--primary); outline-offset: -3px; z-index: 2; box-shadow: inset 0 0 0 5px var(--surface); }
  .bad-text { color: var(--danger); font-weight: 650; }
  .done { margin: 0; font-weight: 800; font-size: 1.4rem; text-align: center; color: var(--primary); }
</style>
