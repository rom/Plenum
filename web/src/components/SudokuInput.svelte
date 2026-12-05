<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import type { Answer, Slide } from '../lib/types';
  import { duration } from '../lib/puzzles';
  import { sudokuCells, sudokuConflicts } from '../lib/sudoku';
  import { audienceT } from '../state/audience.svelte';
  import Confetti from './Confetti.svelte';
  import Icon from './Icon.svelte';
  const ta = audienceT();

  // A sudoku on the phone: everyone gets the same puzzle. Tap a cell and a
  // digit on the number pad, or use the keyboard (arrow keys move, digits
  // fill in, Backspace clears, P switches pencil marks). Conflicts come
  // from the rules only: the solution stays on the server, which tells
  // when the grid is complete.
  let { slide, previous, busy = false, disabled = false, onsubmit }: {
    slide: Slide; previous?: Answer; busy?: boolean; disabled?: boolean; onsubmit: (a: Answer) => void;
  } = $props();

  // svelte-ignore state_referenced_locally
  const grid = slide.sudoku;
  const n = grid?.size ?? 9;
  const givens = sudokuCells(grid?.puzzle);
  // svelte-ignore state_referenced_locally
  const resumed = previous?.cells?.length === n * n ? previous.cells : undefined;
  let cells = $state<number[]>(resumed ? [...resumed] : [...givens]);
  let marks = $state<number[][]>(Array.from({ length: n * n }, () => []));
  let history = $state<{ cells: number[]; marks: number[][] }[]>([]);
  let sel = $state(Math.max(0, givens.indexOf(0)));
  let pencil = $state(false);
  let showConflicts = $state(true);
  let announce = $state('');

  const done = $derived(!!previous?.done_at);
  const revealed = $derived(!!slide.revealed && !!slide.sudoku?.solution);
  const locked = $derived(disabled || done || revealed);
  const view = $derived(revealed ? sudokuCells(slide.sudoku?.solution) : cells);
  const conflicts = $derived(showConflicts && !revealed ? sudokuConflicts(cells, n) : new Set<number>());
  const blanks = givens.filter((v) => v === 0).length;
  const filled = $derived(cells.filter((v, i) => v && !givens[i]).length);
  const rows = Array.from({ length: n }, (_, r) => Array.from({ length: n }, (_, c) => r * n + c));
  const br = grid?.box_rows ?? 3;
  const bc = grid?.box_cols ?? 3;

  let timer: ReturnType<typeof setTimeout> | undefined;
  onDestroy(() => clearTimeout(timer));
  function send(now = false) {
    clearTimeout(timer);
    const a = { cells: [...cells] };
    if (now) onsubmit(a);
    else timer = setTimeout(() => onsubmit(a), 1200);
  }
  // The empty grid goes to the server at once: it starts the clock.
  onMount(() => {
    if (!resumed && !locked && grid) onsubmit({ cells: [...cells] });
  });

  function label(i: number): string {
    const v = view[i];
    let s = ta('sudoku.cell', { row: Math.floor(i / n) + 1, col: (i % n) + 1 }) + ': ';
    if (v) s += givens[i] ? ta('sudoku.given', { digit: v }) : String(v);
    else if (marks[i].length) s += ta('sudoku.marks', { digits: marks[i].join(', ') });
    else s += ta('sudoku.empty');
    if (conflicts.has(i)) s += ', ' + ta('sudoku.conflict');
    return s;
  }
  function remember() {
    history = [...history.slice(-99), { cells: [...cells], marks: marks.map((m) => [...m]) }];
  }
  function put(d: number) {
    if (locked || givens[sel]) return;
    remember();
    if (pencil && d) {
      const m = marks[sel].includes(d) ? marks[sel].filter((x) => x !== d) : [...marks[sel], d].sort();
      marks = marks.map((x, i) => (i === sel ? m : x));
      announce = label(sel);
      return;
    }
    cells = cells.map((v, i) => (i === sel ? d : v));
    if (d) {
      // A placed digit clears the same pencil marks around it.
      const r = Math.floor(sel / n), c = sel % n;
      marks = marks.map((m, i) => {
        if (i === sel) return [];
        const ri = Math.floor(i / n), ci = i % n;
        const peer = ri === r || ci === c || (Math.floor(ri / br) === Math.floor(r / br) && Math.floor(ci / bc) === Math.floor(c / bc));
        return peer ? m.filter((x) => x !== d) : m;
      });
    }
    announce = label(sel);
    send(cells.every((v) => v !== 0));
  }
  function undo() {
    const last = history.at(-1);
    if (!last || locked) return;
    history = history.slice(0, -1);
    cells = last.cells;
    marks = last.marks;
    announce = ta('sudoku.undone');
    send();
  }
  function focusCell(i: number) {
    sel = i;
    (document.getElementById(`sdk-${slide.id}-${i}`) as HTMLElement | null)?.focus();
  }
  function key(e: KeyboardEvent, i: number) {
    const moves: Record<string, number> = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -n, ArrowDown: n };
    const d = moves[e.key];
    if (d !== undefined) {
      const j = i + d;
      if (j < 0 || j >= n * n || (Math.abs(d) === 1 && Math.floor(j / n) !== Math.floor(i / n))) return;
      e.preventDefault();
      focusCell(j);
    } else if (e.key === 'Home' || e.key === 'End') {
      e.preventDefault();
      const r = Math.floor(i / n) * n;
      focusCell(e.key === 'Home' ? r : r + n - 1);
    } else if (/^[1-9]$/.test(e.key) && Number(e.key) <= n) {
      e.preventDefault();
      put(Number(e.key));
    } else if (e.key === 'Backspace' || e.key === 'Delete' || e.key === '0') {
      e.preventDefault();
      put(0);
    } else if (e.key === 'p' || e.key === 'P') {
      e.preventDefault();
      pencil = !pencil;
      announce = pencil ? ta('sudoku.pencilOn') : ta('sudoku.pencilOff');
    } else if ((e.key === 'z' || e.key === 'Z') && (e.ctrlKey || e.metaKey)) {
      e.preventDefault();
      undo();
    }
  }
</script>

{#if !grid}
  <p class="hint">{ta('part.notReady')}</p>
{:else}
  <div class="sd">
    <p class="progress" aria-live="polite">{revealed ? ta('sudoku.revealed') : ta('sudoku.progress', { count: filled, total: blanks })}</p>
    {#if slide.puzzle_points && !revealed && !done}<p class="hint">{ta('puzzle.pointsUpTo', { points: slide.puzzle_points })}</p>{/if}
    <p class="hint" id="sdk-hint-{slide.id}">{ta('sudoku.hint', { max: n })}</p>
    <div class="wrap">
      <div class="grid" role="grid" aria-label={ta('sudoku.board', { size: n })} aria-describedby="sdk-hint-{slide.id}" aria-readonly={locked} style:--n={n}>
        {#each rows as row, r (r)}
          <div role="row" class="row">
            {#each row as i (i)}
              {@const v = view[i]}
              <div role="gridcell" id="sdk-{slide.id}-{i}" class="cell" tabindex={sel === i ? 0 : -1} aria-label={label(i)} aria-selected={sel === i}
                aria-readonly={!!givens[i] || locked} class:given={!!givens[i]} class:sel={sel === i} class:bad={conflicts.has(i)}
                class:bc={(i % n) % bc === bc - 1 && i % n !== n - 1} class:br={r % br === br - 1 && r !== n - 1}
                class:peer={sel !== i && v !== 0 && v === view[sel]}
                onclick={() => focusCell(i)} onkeydown={(e) => key(e, i)} onfocus={() => (sel = i)}>
                <!-- Pencil marks are separated by spaces (invisible in the grid) so their
                     visible text "2 3" is part of the cell's name, "pencil marks 2, 3" (WCAG 2.5.3). -->
                {#if v}<span class="v">{v}</span>{:else if marks[i].length}<span class="marks" style:--bc={bc} aria-hidden="true">{#each Array.from({ length: n }, (_, k) => k + 1) as d (d)}<i>{marks[i].includes(d) ? d : ''}</i>{' '}{/each}</span>{/if}
              </div>
            {/each}
          </div>
        {/each}
      </div>
    </div>
    {#if !locked}
      <div class="pad" role="group" aria-label={ta('sudoku.pad')}>
        {#each Array.from({ length: n }, (_, k) => k + 1) as d (d)}
          <button type="button" class="btn digit" disabled={!!givens[sel]} onclick={() => put(d)}>{d}</button>
        {/each}
        <button type="button" class="btn" disabled={!!givens[sel] || (!cells[sel] && !marks[sel].length)} onclick={() => { if (pencil) { remember(); marks = marks.map((m, i) => (i === sel ? [] : m)); } else put(0); }}><Icon name="x" size={18} />{ta('sudoku.clear')}</button>
      </div>
      <div class="tools">
        <button type="button" class="btn" class:on={pencil} aria-pressed={pencil} onclick={() => (pencil = !pencil)}><Icon name="edit" size={18} />{ta('sudoku.pencil')}</button>
        <button type="button" class="btn" disabled={history.length === 0} onclick={undo}><Icon name="undo" size={18} />{ta('sudoku.undo')}</button>
        <label class="check"><input type="checkbox" bind:checked={showConflicts} />{ta('sudoku.showConflicts')}</label>
      </div>
      {#if conflicts.size}<p class="hint bad-text" role="status">{ta('sudoku.conflicts', { count: conflicts.size })}</p>{/if}
    {/if}
    {#if done}
      <p class="done" role="status">{ta('sudoku.done', { time: duration((previous?.done_at ?? 0) - (previous?.start_at ?? 0)) })} 🎉</p>
      <Confetti />
    {:else if !revealed && filled === blanks && previous?.start_at && !busy}
      <p class="hint" role="status">{ta('sudoku.notYet')}</p>
    {/if}
    <p class="sr-only" aria-live="polite">{announce}</p>
  </div>
{/if}

<style>
  .sd { display: grid; gap: 0.7rem; }
  .progress { margin: 0; font-weight: 800; color: var(--primary); }
  .hint { color: var(--muted); margin: 0; }
  .wrap { overflow-x: auto; }
  .grid { display: grid; width: min(100%, 32rem); min-width: calc(var(--n) * 1.9rem); margin-inline: auto; border: 3px solid var(--text); background: var(--surface); user-select: none; }
  .row { display: grid; grid-template-columns: repeat(var(--n), minmax(0, 1fr)); }
  .cell {
    position: relative; display: grid; place-items: center; aspect-ratio: 1; border: 1px solid var(--border); cursor: pointer;
    font-size: clamp(1rem, calc(70vw / var(--n)), 1.8rem); font-weight: 600; color: var(--primary); font-variant-numeric: tabular-nums;
  }
  .cell.bc { border-right: 3px solid var(--text); }
  .cell.br { border-bottom: 3px solid var(--text); }
  .cell.given { color: var(--text); font-weight: 800; background: var(--surface-2, var(--surface)); }
  .cell.peer { background: var(--primary-soft, var(--surface-2)); }
  .cell.sel { outline: 3px solid var(--primary); outline-offset: -3px; z-index: 1; }
  .cell:focus-visible { outline: 3px solid var(--text); outline-offset: -3px; z-index: 2; }
  .cell.bad { color: var(--danger); text-decoration: underline wavy; }
  .marks { position: absolute; inset: 1px; display: grid; grid-template-columns: repeat(var(--bc), 1fr); font-size: 0.5em; line-height: 1; color: var(--muted); }
  .marks i { font-style: normal; display: grid; place-items: center; }
  .pad { display: flex; flex-wrap: wrap; gap: 0.35rem; justify-content: center; }
  .digit { min-width: 44px; min-height: 44px; font-size: 1.2rem; font-weight: 800; justify-content: center; }
  .tools { display: flex; flex-wrap: wrap; gap: 0.5rem; align-items: center; }
  .btn.on { background: var(--primary); color: var(--on-primary); border-color: var(--primary); }
  .check { display: flex; gap: 0.4rem; align-items: center; min-height: 44px; }
  .bad-text { color: var(--danger); font-weight: 650; }
  .done { margin: 0; font-weight: 800; font-size: 1.4rem; text-align: center; color: var(--primary); }
</style>
