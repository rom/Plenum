<script lang="ts">
  import { untrack } from 'svelte';
  import AvatarImg from './AvatarImg.svelte';
  import type { PuzzleResult, Slide } from '../lib/types';
  import { clueOrder, duration, jigsawBackground } from '../lib/puzzles';
  import { formatNumber } from '../lib/format';
  import { audienceT } from '../state/audience.svelte';
  import Confetti from './Confetti.svelte';
  import CrosswordBoard from './CrosswordBoard.svelte';
  import WordGridBoard from './WordGridBoard.svelte';
  import SudokuBoard from './SudokuBoard.svelte';
  import NonogramBoard from './NonogramBoard.svelte';
  const ta = audienceT();

  // The shared board of a puzzle slide on the big screen: a crossword
  // that fills in as words are solved (by the first solver or a share of
  // the players), or a bingo board with how many marked each term (heat),
  // the called terms and the winners in order, a jigsaw whose picture
  // appears piece by piece, a sudoku whose cells fill in, or a nonogram
  // whose picture appears cell by cell (in colour when revealed, if it was
  // made from an image). Every
  // picture has a list, table or text equivalent for screen readers.
  let { slide, result, size = 'md', lang = 'en' }: { slide: Slide; result: PuzzleResult; size?: 'sm' | 'md' | 'lg'; lang?: string } = $props();

  const pct = (n: number) => formatNumber(result.players ? (100 * n) / result.players : 0, lang, 0) + (lang === 'en' ? '%' : ' %');
  const shown = $derived(new Set(result.parts.filter((p) => p.shown).map((p) => p.id)));
  // Words that appeared since the last update pop in (not with reduced motion).
  let seen: Set<string> | undefined;
  let fresh = $state(new Set<string>());
  $effect(() => {
    const now = shown;
    untrack(() => {
      fresh = seen ? new Set([...now].filter((id) => !seen!.has(id))) : new Set();
      seen = now;
    });
  });
  // A celebration when the first player finishes (or wins a bingo).
  let celebrate = $state(false);
  let before: number | undefined;
  $effect(() => {
    const c = result.completed;
    untrack(() => {
      if (before !== undefined && c > before && size === 'lg') {
        celebrate = false;
        queueMicrotask(() => (celebrate = true));
      }
      before = c;
    });
  });
  const order = $derived(clueOrder(result.crossword));
  const part = (id: string) => result.parts.find((p) => p.id === id);
  const finishers = $derived((result.finishers ?? []).slice(0, size === 'sm' ? 3 : 8));
  const maxMarks = $derived(Math.max(1, ...result.parts.map((p) => p.count)));
  const cols = $derived(Math.max(result.card_size ?? 4, Math.ceil(Math.sqrt(result.parts.length))));
  const called = $derived(new Set(result.called ?? []));
  const classic = $derived((result.mode ?? 'classic') === 'classic');
  const lastCalled = $derived(result.called?.at(-1));
  const label = (id: string) => result.parts.find((p) => p.id === id)?.label ?? '';
</script>

<div class="pz {size}">
  <p class="stats">
    <span><strong>{result.players}</strong> {ta('puzzle.players', { count: result.players })}</span>
    <span><strong>{result.completed}</strong> {slide.type === 'bingo' ? ta('bingo.bingos', { count: result.completed }) : ta('puzzle.completed', { count: result.completed })}</span>
    {#if slide.type === 'crossword' || slide.type === 'word_search'}<span><strong>{shown.size}</strong>/{result.parts.length} {ta('crossword.wordsShown')}</span>{/if}
    {#if slide.type === 'sudoku'}<span><strong>{shown.size}</strong>/{result.parts.length} {ta('sudoku.cellsShown')}</span>{/if}
    {#if slide.type === 'nonogram'}<span><strong>{shown.size}</strong>/{result.parts.length} {ta('nonogram.cellsShown')}</span>{/if}
    {#if slide.type === 'jigsaw'}<span><strong>{shown.size}</strong>/{result.parts.length} {ta('jigsaw.piecesShown')}</span>{/if}
    {#if slide.type === 'bingo' && classic}<span><strong>{called.size}</strong> {ta('bingo.calledN', { count: called.size })}</span>{/if}
  </p>

  {#if slide.type === 'crossword' && result.crossword}
    <div class="cw">
      <div class="board"><CrosswordBoard grid={result.crossword} {fresh} label={ta('crossword.boardLabel', { shown: shown.size, total: result.parts.length })} /></div>
      {#if size !== 'sm'}
        <div class="clues">
          {#each [{ dir: 'across', list: order.across }, { dir: 'down', list: order.down }] as { dir, list } (dir)}
            {#if list.length}
              <h3>{ta('crossword.' + dir)}</h3>
              <ol>
                {#each list as e (e.id)}
                  {@const p = part(e.id)}
                  <li class:shown={p?.shown}>
                    <span class="num">{e.number}</span>
                    <span class="txt">{p?.label}{#if p?.value}<strong class="val"> — {p.value}</strong>{/if}</span>
                    <span class="cnt" title={ta('crossword.solvedBy')}>{p?.count ?? 0} <small>({pct(p?.count ?? 0)})</small></span>
                  </li>
                {/each}
              </ol>
            {/if}
          {/each}
        </div>
      {/if}
    </div>
  {:else if slide.type === 'word_search' && result.word_grid}
    <div class="cw">
      <div class="board"><WordGridBoard grid={result.word_grid} places={result.word_grid.words ?? []} {fresh} label={ta('wordSearch.boardLabel', { shown: shown.size, total: result.parts.length })} /></div>
      <ul class="found-list">
        {#each result.parts as p (p.id)}
          <li class:shown={p.shown}>
            <span class="txt">{#if p.shown}<s>{p.label}</s>{:else}{p.label}{/if}</span>
            <span class="cnt">{p.count} <small>({pct(p.count)})</small><span class="sr-only"> {ta('wordSearch.foundBy', { count: p.count })}</span></span>
          </li>
        {/each}
      </ul>
    </div>
  {:else if slide.type === 'jigsaw' && slide.image}
    {@const k = result.size ?? slide.jigsaw_size ?? 4}
    <div class="jig" class:whole={result.revealed} role="img" style:--n={k}
      aria-label={ta('jigsaw.boardLabel', { shown: shown.size, total: result.parts.length, alt: slide.image_alt ?? '' })}>
      <img src={slide.image} alt="" class:sizer={!result.revealed} />
      {#if !result.revealed}
        <div class="cells">
          {#each result.parts as p, i (p.id)}
            {#if p.shown}
              <span class="jp" class:fresh={fresh.has(p.id)} style={jigsawBackground(slide.image, k, i)}></span>
            {:else}
              <span class="jp empty"><small>{p.count}</small></span>
            {/if}
          {/each}
        </div>
      {/if}
    </div>
  {:else if slide.type === 'sudoku' && result.sudoku}
    {@const g = result.sudoku}
    <div class="sdk-board">
      <SudokuBoard grid={g} given={slide.sudoku?.puzzle} fresh={new Set([...fresh].map(Number))} emptyText={ta('sudoku.empty')}
        label={ta('sudoku.boardLabel', { shown: shown.size, total: result.parts.length })} />
    </div>
  {:else if slide.type === 'nonogram' && result.nonogram}
    <div class="ngr-board">
      <NonogramBoard grid={result.nonogram} colors={result.nonogram.colors} fresh={new Set([...fresh].map(Number))} filledText={ta('nonogram.filled')} emptyText={ta('nonogram.empty')}
        label={ta('nonogram.boardLabel', { shown: shown.size, total: result.parts.length })} />
    </div>
  {:else if slide.type === 'bingo'}
    {#if classic && lastCalled}
      <p class="last" aria-live="polite"><span>{ta('bingo.lastCalled')}</span> <strong>{label(lastCalled)}</strong></p>
    {/if}
    <ul class="heat" style:--cols={cols} aria-label={ta('bingo.heatLabel')}>
      {#each result.parts as p (p.id)}
        <li class:called={called.has(p.id)} style:--h={p.count / maxMarks}>
          <span class="term">{p.label}</span>
          <span class="cnt">{p.count}<span class="sr-only"> {ta('bingo.markedBy', { count: p.count })}{called.has(p.id) ? ', ' + ta('bingo.called') : ''}</span></span>
        </li>
      {/each}
    </ul>
  {/if}

  {#if finishers.length}
    <section class="fin">
      <h3>{slide.type === 'bingo' ? ta('bingo.winners') : ta('puzzle.fastest')}</h3>
      <ol>
        {#each finishers as f, i (i)}
          <li><span class="pos">{i + 1}</span><span class="name">{#if f.avatar}<AvatarImg id={f.avatar} size="1.3em" /> {/if}{f.name}</span><span class="time">{duration(f.ms)}</span></li>
        {/each}
      </ol>
    </section>
  {/if}
  {#if celebrate}<Confetti />{/if}
</div>

<style>
  .pz { display: grid; gap: 0.8em; }
  .pz.lg { font-size: var(--stage-fs, clamp(1rem, 1.5vw, 1.5rem)); }
  .stats { display: flex; flex-wrap: wrap; gap: 0.4em 1.4em; margin: 0; color: var(--muted); }
  .stats strong { color: var(--text); font-size: 1.3em; }
  .cw { display: grid; grid-template-columns: minmax(0, 3fr) minmax(0, 2fr); gap: 1em; align-items: start; }
  .sm .cw { grid-template-columns: 1fr; }
  .board { max-height: 65vh; display: grid; }
  .clues h3 { margin: 0 0 0.3em; font-size: 1em; }
  .clues ol, .fin ol { list-style: none; padding: 0; margin: 0 0 0.6em; display: grid; gap: 0.25em; }
  .clues li { display: grid; grid-template-columns: auto 1fr auto; gap: 0.5em; align-items: baseline; font-size: 0.85em; }
  .clues li.shown .txt { color: var(--text); }
  .clues .txt { color: var(--muted); overflow-wrap: anywhere; }
  .val { color: var(--primary); letter-spacing: 0.06em; }
  .num { font-weight: 800; color: var(--primary); }
  .cnt small { color: var(--muted); }
  .found-list { list-style: none; padding: 0; margin: 0; display: grid; gap: 0.25em; align-content: start; }
  .found-list li { display: flex; justify-content: space-between; gap: 0.6em; font-weight: 650; }
  .found-list li:not(.shown) .txt { color: var(--muted); }
  .jig { position: relative; width: min(100%, 60vh); margin-inline: auto; border: 2px solid var(--border); border-radius: var(--radius-sm); overflow: hidden; }
  .jig img { display: block; width: 100%; max-height: 60vh; object-fit: contain; }
  .jig img.sizer { visibility: hidden; max-height: none; }
  .cells { position: absolute; inset: 0; display: grid; grid-template-columns: repeat(var(--n), minmax(0, 1fr)); grid-template-rows: repeat(var(--n), minmax(0, 1fr)); gap: 2px; background: var(--border); }
  .jp { background-repeat: no-repeat; background-color: var(--surface); }
  .jp.empty { display: grid; place-items: center; color: var(--muted); background: var(--surface-2, var(--surface)); }
  .jp.fresh { animation: pop 0.5s ease-out; }
  @keyframes pop { from { opacity: 0; transform: scale(0.6); } }
  .sdk-board { width: min(100%, 60vh); margin-inline: auto; }
  .ngr-board { width: min(100%, 70vh); margin-inline: auto; }
  .last { margin: 0; font-size: 1.3em; }
  .last span { color: var(--muted); }
  .heat { list-style: none; padding: 0; margin: 0; display: grid; grid-template-columns: repeat(var(--cols), minmax(0, 1fr)); gap: 0.3em; }
  .heat li {
    position: relative; display: grid; place-items: center; min-height: 3.2em; padding: 0.3em; text-align: center; overflow-wrap: anywhere;
    border: 2px solid var(--border); border-radius: var(--radius-sm); font-weight: 650; font-size: 0.85em;
    background: color-mix(in srgb, var(--primary) calc(var(--h) * 55%), var(--surface));
  }
  .heat li.called { border-color: var(--text); border-width: 3px; }
  .heat .cnt { position: absolute; top: 0.1em; right: 0.3em; font-size: 0.75em; font-weight: 800; }
  .fin h3 { margin: 0 0 0.3em; font-size: 1em; }
  .fin li { display: grid; grid-template-columns: 2em 1fr auto; gap: 0.5em; align-items: center; animation: slide 0.4s ease-out; }
  .pos { display: grid; place-items: center; width: 1.7em; height: 1.7em; border-radius: 50%; background: var(--primary); color: var(--on-primary); font-weight: 800; }
  .name { font-weight: 700; overflow-wrap: anywhere; }
  .time { color: var(--muted); font-variant-numeric: tabular-nums; }
  @keyframes slide { from { opacity: 0; transform: translateY(0.4em); } }
  @media (prefers-reduced-motion: reduce) { .fin li, .jp.fresh { animation: none; } }
  @media (max-width: 40rem) { .cw { grid-template-columns: 1fr; } }
</style>
