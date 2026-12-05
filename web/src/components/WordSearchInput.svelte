<script lang="ts">
  import { onDestroy } from 'svelte';
  import type { Answer, GridFind, Slide, WordPlace } from '../lib/types';
  import { lineCells, lineText, puzzleLetters, spelledWord } from '../lib/puzzles';
  import { audienceT } from '../state/audience.svelte';
  import Icon from './Icon.svelte';
  const ta = audienceT();

  // A word search on the phone. Mark a word by dragging from its first to
  // its last letter (touch or mouse), by tapping both ends, or with the
  // keyboard: arrow keys move, Enter or Space marks the first and then the
  // last letter, Escape starts over. Without the grid, type a word and
  // the row and column of its first or last letter. The phone checks that
  // a line spells a word on the list (the letters are public); the server
  // checks it against the grid and keeps the words found.
  let { slide, previous, busy = false, disabled = false, onsubmit }: {
    slide: Slide; previous?: Answer; busy?: boolean; disabled?: boolean; onsubmit: (a: Answer) => void;
  } = $props();

  const grid = $derived(slide.word_grid);
  const n = $derived(grid?.size ?? 0);
  const letters = $derived((grid?.rows ?? []).map((r) => Array.from(r)));
  const words = $derived(slide.options ?? []);
  const revealed = $derived(!!slide.revealed);
  const label = (id: string) => words.find((o) => o.id === id)?.label ?? '';

  // Found words only grow (an unsent answer in the queue carries none).
  let found = $state<Record<string, WordPlace>>({});
  let pending = $state('');
  let announce = $state('');
  let note = $state('');
  $effect(() => {
    const fs = previous?.finds ?? [];
    const add: Record<string, WordPlace> = {};
    for (const f of fs) if (f.word && !found[f.word] && f.r2 !== undefined && f.c2 !== undefined) add[f.word] = { id: f.word, row: f.r, col: f.c, row2: f.r2, col2: f.c2 };
    if (Object.keys(add).length) found = { ...found, ...add };
    // The server's answer (it sets start_at) settles a pending find.
    if (pending && previous?.start_at) {
      const ok = !!found[pending] || !!add[pending];
      announce = note = ok ? ta('wordSearch.found', { word: label(pending) }) : ta('wordSearch.notThere');
      pending = '';
    }
  });
  const shown = $derived<WordPlace[]>(revealed ? (grid?.words ?? []) : Object.values(found));
  const onLine = $derived.by(() => {
    const m = new Map<string, number>();
    shown.forEach((p, i) => (lineCells(p.row, p.col, p.row2, p.col2) ?? []).forEach(([r, c]) => m.set(r + ',' + c, i)));
    return m;
  });
  const count = $derived(Object.keys(found).length);

  // ---------- marking ----------
  let anchor = $state<[number, number] | null>(null);
  let over = $state<[number, number] | null>(null);
  let focus = $state<[number, number]>([0, 0]);
  const selection = $derived.by(() => {
    if (!anchor) return new Set<string>();
    const end = over ?? anchor;
    const cells = lineCells(anchor[0], anchor[1], end[0], end[1]) ?? [anchor];
    return new Set(cells.map(([r, c]) => r + ',' + c));
  });

  function attempt(r: number, c: number, r2: number, c2: number) {
    anchor = over = null;
    const text = lineText(grid?.rows ?? [], r, c, r2, c2);
    if (!text) {
      announce = note = ta('wordSearch.notLine');
      return;
    }
    const id = spelledWord(slide, text);
    if (!id) {
      announce = note = ta('wordSearch.noWord', { letters: text });
      return;
    }
    if (found[id]) {
      announce = note = ta('wordSearch.already', { word: label(id) });
      return;
    }
    send({ r, c, r2, c2 }, id);
  }
  function send(f: GridFind, id: string) {
    if (disabled || revealed) return;
    pending = id;
    note = '';
    announce = ta('wordSearch.checking', { word: label(id) });
    onsubmit({ finds: [f] });
  }
  function mark(r: number, c: number) {
    if (disabled || revealed) return;
    if (!anchor) {
      anchor = [r, c];
      over = null;
      announce = ta('wordSearch.startAt', { letter: letters[r][c], row: r + 1, col: c + 1 });
    } else if (anchor[0] === r && anchor[1] === c) {
      anchor = null;
      announce = ta('wordSearch.cleared');
    } else attempt(anchor[0], anchor[1], r, c);
  }

  // Pointer: a drag marks from the cell under the press to the cell under
  // the release; a press and release on one cell is a tap (first or last
  // letter).
  let dragFrom: [number, number] | null = null;
  const cellAt = (x: number, y: number): [number, number] | null => {
    const el = (document.elementFromPoint(x, y) as HTMLElement | null)?.closest<HTMLElement>('[data-r]');
    return el ? [Number(el.dataset.r), Number(el.dataset.c)] : null;
  };
  function down(e: PointerEvent, r: number, c: number) {
    if (disabled || revealed || e.button > 0) return;
    e.preventDefault();
    dragFrom = [r, c];
    if (!anchor) over = null;
    window.addEventListener('pointermove', move);
    window.addEventListener('pointerup', up, { once: true });
  }
  function move(e: PointerEvent) {
    if (!dragFrom) return;
    const at = cellAt(e.clientX, e.clientY);
    if (at && (at[0] !== dragFrom[0] || at[1] !== dragFrom[1])) {
      anchor = dragFrom;
      over = at;
    }
  }
  function up(e: PointerEvent) {
    window.removeEventListener('pointermove', move);
    const from = dragFrom;
    dragFrom = null;
    if (!from) return;
    const at = cellAt(e.clientX, e.clientY) ?? from;
    if (at[0] === from[0] && at[1] === from[1]) {
      if (anchor && over) anchor = over = null;
      mark(at[0], at[1]);
    } else attempt(from[0], from[1], at[0], at[1]);
  }
  onDestroy(() => window.removeEventListener('pointermove', move));

  function key(e: KeyboardEvent, r: number, c: number) {
    const moves: Record<string, [number, number]> = { ArrowUp: [-1, 0], ArrowDown: [1, 0], ArrowLeft: [0, -1], ArrowRight: [0, 1] };
    let next: [number, number] | null = null;
    if (moves[e.key]) next = [Math.min(n - 1, Math.max(0, r + moves[e.key][0])), Math.min(n - 1, Math.max(0, c + moves[e.key][1]))];
    else if (e.key === 'Home') next = [r, 0];
    else if (e.key === 'End') next = [r, n - 1];
    else if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      mark(r, c);
      return;
    } else if (e.key === 'Escape' && anchor) {
      e.preventDefault();
      anchor = over = null;
      announce = ta('wordSearch.cleared');
      return;
    }
    if (!next) return;
    e.preventDefault();
    focus = next;
    if (anchor) over = next;
    document.getElementById(`ws-${slide.id}-${next[0]}-${next[1]}`)?.focus();
  }
  const cellLabel = (r: number, c: number) => {
    const k = r + ',' + c;
    let s = ta('wordSearch.cell', { letter: letters[r][c], row: r + 1, col: c + 1 });
    if (onLine.has(k)) s += ', ' + ta('wordSearch.inFound');
    if (anchor && anchor[0] === r && anchor[1] === c) s += ', ' + ta('wordSearch.firstLetter');
    return s;
  };

  // ---------- typed alternative ----------
  let typedWord = $state('');
  let typedRow = $state<number | undefined>();
  let typedCol = $state<number | undefined>();
  function typed(e: SubmitEvent) {
    e.preventDefault();
    const w = puzzleLetters(typedWord);
    const o = words.find((x) => w && puzzleLetters(x.label) === w);
    if (!o) {
      announce = note = ta('wordSearch.notInList');
      return;
    }
    if (found[o.id]) {
      announce = note = ta('wordSearch.already', { word: o.label });
      return;
    }
    const r = (typedRow ?? 0) - 1;
    const c = (typedCol ?? 0) - 1;
    if (!(r >= 0 && r < n && c >= 0 && c < n)) {
      announce = note = ta('wordSearch.outside', { size: n });
      return;
    }
    send({ word: o.id, r, c }, o.id);
    typedWord = '';
  }
</script>

{#if !grid || n === 0}
  <p class="hint">{ta('part.notReady')}</p>
{:else}
  <div class="ws">
    <p class="progress" aria-live="polite">{revealed ? ta('crossword.revealed') : ta('wordSearch.progress', { count, total: words.length })}</p>
    <p class="hint">{ta('wordSearch.hint')}</p>
    <div class="scroll">
      <div class="grid" role="grid" aria-label={ta('wordSearch.gridLabel', { size: n })} aria-describedby="ws-keys-{slide.id}" style:--n={n}>
        {#each letters as row, r (r)}
          <div role="row" class="row">
            {#each row as ch, c (c)}
              {@const k = r + ',' + c}
              <div
                role="gridcell"
                id="ws-{slide.id}-{r}-{c}"
                class="cell"
                class:found={onLine.has(k)}
                class:sel={selection.has(k)}
                class:anchor={anchor && anchor[0] === r && anchor[1] === c}
                style:--band={onLine.has(k) ? `var(--chart-${(onLine.get(k)! % 6) + 1})` : undefined}
                tabindex={focus[0] === r && focus[1] === c ? 0 : -1}
                aria-label={cellLabel(r, c)}
                aria-selected={selection.has(k)}
                data-r={r}
                data-c={c}
                onpointerdown={(e) => down(e, r, c)}
                onkeydown={(e) => key(e, r, c)}
                onfocus={() => (focus = [r, c])}
              >{ch}</div>
            {/each}
          </div>
        {/each}
      </div>
    </div>
    <p class="hint small" id="ws-keys-{slide.id}">{ta('wordSearch.keys')}</p>
    {#if note}<p class="note" role="status">{note}</p>{/if}
    <section aria-labelledby="ws-list-{slide.id}">
      <h3 id="ws-list-{slide.id}" class="sub">{ta('wordSearch.list')}</h3>
      <ul class="words">
        {#each words as o (o.id)}
          {@const got = !!found[o.id]}
          <li class:got>
            {#if got}<Icon name="check" size={16} /><s>{o.label}</s><span class="sr-only"> ({ta('wordSearch.foundShort')})</span>{:else}{o.label}{/if}
          </li>
        {/each}
      </ul>
    </section>
    {#if !revealed}
      <details class="typed">
        <summary>{ta('wordSearch.typeTitle')}</summary>
        <form onsubmit={typed}>
          <label class="field"><span>{ta('wordSearch.typeWord')}</span><input bind:value={typedWord} autocomplete="off" spellcheck="false" maxlength="40" /></label>
          <div class="two">
            <label class="field"><span>{ta('wordSearch.typeRow')}</span><input type="number" min="1" max={n} bind:value={typedRow} /></label>
            <label class="field"><span>{ta('wordSearch.typeCol')}</span><input type="number" min="1" max={n} bind:value={typedCol} /></label>
          </div>
          <button class="btn primary" type="submit" disabled={disabled || busy || !typedWord.trim()}>{ta('crossword.check')}</button>
        </form>
      </details>
    {/if}
    {#if words.length > 0 && count === words.length}<p class="done" role="status">{ta('wordSearch.allFound')} 🎉</p>{/if}
    <p class="sr-only" aria-live="polite">{announce}</p>
  </div>
{/if}

<style>
  .ws { display: grid; gap: 0.7rem; }
  .progress { margin: 0; font-weight: 800; color: var(--primary); }
  .hint { color: var(--muted); margin: 0; }
  .small { font-size: 0.85rem; }
  .scroll { overflow-x: auto; }
  .grid { display: grid; gap: 2px; width: max-content; min-width: 100%; touch-action: none; user-select: none; -webkit-user-select: none; }
  .row { display: grid; grid-template-columns: repeat(var(--n), minmax(1.55rem, 1fr)); gap: 2px; }
  .cell {
    display: grid; place-items: center; aspect-ratio: 1; font-weight: 750; font-size: clamp(0.8rem, 4vw, 1.2rem);
    background: var(--surface); border: 1px solid var(--border); border-radius: 4px; cursor: pointer; color: var(--text);
  }
  .cell:focus-visible { outline: 3px solid var(--text); outline-offset: 1px; position: relative; z-index: 1; }
  .cell.found { background: color-mix(in srgb, var(--band, var(--primary)) 40%, var(--surface)); border-color: var(--band, var(--primary)); }
  .cell.sel { background: var(--primary); color: var(--on-primary); border-color: var(--primary); }
  .cell.anchor { box-shadow: 0 0 0 3px var(--text) inset; }
  .note { margin: 0; font-weight: 650; }
  .sub { margin: 0 0 0.3rem; font-size: 1rem; }
  .words { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: 0.35rem 0.9rem; }
  .words li { display: inline-flex; align-items: center; gap: 0.25rem; font-weight: 650; }
  .words li.got { color: var(--muted); }
  .typed summary { cursor: pointer; font-weight: 650; padding: 0.3rem 0; }
  .typed form { display: grid; gap: 0.3rem; margin-top: 0.4rem; }
  .two { display: grid; grid-template-columns: 1fr 1fr; gap: 0 0.6rem; }
  .done { margin: 0; font-weight: 800; font-size: 1.2rem; text-align: center; }
</style>
