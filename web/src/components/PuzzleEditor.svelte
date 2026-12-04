<script lang="ts">
  import type { BingoMode, BingoWin, Slide } from '../lib/types';
  import { localID, parseNumber } from '../lib/slides';
  import { BINGO_SIZES, bingoCells, JIGSAW_SIZES, MAX_PUZZLE_POINTS, MAX_BINGO_RUNES, MAX_BINGO_TERMS, MAX_CROSSWORD_WORDS, MAX_SEARCH_WORDS, MAX_WORD_GRID, MIN_WORD_GRID, puzzleLetters } from '../lib/puzzles';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';
  import CrosswordBoard from './CrosswordBoard.svelte';
  import WordGridBoard from './WordGridBoard.svelte';
  import ImageField from './ImageField.svelte';
  import SudokuBoard from './SudokuBoard.svelte';
  import NonogramEditor from './NonogramEditor.svelte';
  import { checkSudoku, newSudokuSeed, SUDOKU_LEVELS, SUDOKU_SIZES, sudokuFits } from '../lib/sudoku';

  // Settings of the puzzle types: a crossword's clues and answers (with a
  // preview of the grid the server laid out), a bingo's terms, card and
  // variant, a jigsaw's picture and pieces, a sudoku, a nonogram (in
  // NonogramEditor), and for every puzzle the
  // points it gives (faster finishers get more). `slides` are the presentation's slides (answer pools come
  // from an earlier word cloud or open text slide).
  let { slide, changed, slides = [] }: { slide: Slide; changed: () => void; slides?: Slide[] } = $props();
  const val = (e: Event) => (e.currentTarget as HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement).value;

  // ---------- crossword ----------
  function patchClue(i: number, patch: { label?: string; match?: string }) {
    slide.options = (slide.options ?? []).map((o, k) => (k === i ? { ...o, ...patch } : o));
    changed();
  }
  function addClue() {
    slide.options = [...(slide.options ?? []), { id: localID('o'), label: '', match: '' }];
    changed();
  }
  function removeClue(i: number) {
    slide.options = (slide.options ?? []).filter((_, k) => k !== i);
    changed();
  }
  const letterCount = (s: string | undefined) => {
    const w = puzzleLetters(s ?? '');
    return w === null ? -1 : [...w].length;
  };
  // The grid comes from the server: shown when it matches the clues.
  const gridFresh = $derived.by(() => {
    const g = slide.crossword;
    const opts = slide.options ?? [];
    if (!g || g.entries.length !== opts.length) return false;
    return opts.every((o) => g.entries.some((e) => e.id === o.id && e.answer === puzzleLetters(o.match ?? '')));
  });

  // ---------- bingo ----------
  // Terms are edited as lines; existing ids stay with their line.
  // svelte-ignore state_referenced_locally
  let termText = $state((slide.options ?? []).map((o) => o.label).join('\n'));
  function setTerms(text: string) {
    termText = text;
    const lines = text.split('\n').map((l) => l.trim()).filter((l) => l).slice(0, slide.type === 'word_search' ? MAX_SEARCH_WORDS : MAX_BINGO_TERMS);
    const old = slide.options ?? [];
    slide.options = lines.map((label, i) => ({ id: old[i]?.id ?? localID('o'), label: label.slice(0, MAX_BINGO_RUNES) }));
    changed();
  }
  const termCount = $derived((slide.options ?? []).length);
  const need = $derived(bingoCells(slide));
  const pools = $derived.by(() => {
    const i = slides.findIndex((s) => s.id === slide.id);
    return slides.slice(0, Math.max(0, i)).filter((s) => s.type === 'word_cloud' || s.type === 'open_text');
  });
  function setSize(n: number) {
    slide.card_size = n;
    if (n % 2 === 0) slide.free_center = false;
    changed();
  }
  // ---------- word search ----------
  const wordGridFresh = $derived.by(() => {
    const g = slide.word_grid;
    const opts = slide.options ?? [];
    if (!g || g.size !== (slide.grid_size ?? 10) || (g.words ?? []).length !== opts.length) return false;
    return opts.every((o) => (g.words ?? []).some((w) => w.id === o.id));
  });
  const setGrid = (e: Event) => {
    const v = parseNumber(val(e));
    slide.grid_size = v === undefined ? undefined : Math.round(v);
    changed();
  };
  // ---------- sudoku ----------
  // The server builds the puzzle on save; a local change drops the old
  // preview until then.
  // svelte-ignore state_referenced_locally
  let ownSudoku = $state(!!slide.sudoku_givens);
  // svelte-ignore state_referenced_locally
  let givensText = $state(slide.sudoku_givens ? layout(slide.sudoku_givens, slide.sudoku_size ?? 9) : '');
  function layout(digits: string, n: number): string {
    const out: string[] = [];
    for (let r = 0; r < n; r++) out.push([...digits.slice(r * n, r * n + n)].map((d) => (d === '0' ? '.' : d)).join(''));
    return out.join('\n');
  }
  function sudokuChanged() {
    slide.sudoku = undefined;
    changed();
  }
  function setOwn(on: boolean) {
    ownSudoku = on;
    if (on) {
      const n = slide.sudoku_size ?? 9;
      givensText = sudokuFits(slide.sudoku, n) ? layout(slide.sudoku.puzzle, n) : '';
      slide.sudoku_givens = givensText;
    } else {
      slide.sudoku_givens = undefined;
      slide.difficulty ||= 'medium';
      slide.sudoku_seed ||= newSudokuSeed();
    }
    sudokuChanged();
  }
  const sudokuCheck = $derived(ownSudoku && givensText.trim() ? checkSudoku(slide.sudoku_size ?? 9, givensText) : null);
  const setPoints = (e: Event) => {
    const v = parseNumber(val(e));
    slide.points = v === undefined ? 0 : Math.round(v);
    changed();
  };
  const share = (e: Event) => {
    const v = parseNumber(val(e));
    slide.solve_share = v === undefined ? 0 : Math.round(v);
    changed();
  };
</script>

{#if slide.type === 'crossword'}
  <fieldset class="group">
    <legend>{t('crossword.clues')}</legend>
    <p class="hint">{t('crossword.cluesHint')}</p>
    {#each slide.options ?? [] as o, i (o.id)}
      {@const n = letterCount(o.match)}
      <div class="clue">
        <label class="field"><span>{t('crossword.clue')} {i + 1}</span><input value={o.label} maxlength="200" oninput={(e) => patchClue(i, { label: val(e) })} /></label>
        <label class="field"><span>{t('crossword.answer')}</span>
          <input value={o.match ?? ''} maxlength="40" autocomplete="off" spellcheck="false" aria-invalid={n < 2 || n > 20} aria-describedby="len-{o.id}" oninput={(e) => patchClue(i, { match: val(e) })} />
        </label>
        <small class="len" id="len-{o.id}" class:bad={n < 2 || n > 20}>{n < 0 ? t('crossword.lettersOnly') : t('crossword.letters', { count: n })}</small>
        <button class="btn sm ghost icon" type="button" aria-label="{t('editor.remove')} {o.label || t('crossword.clue') + ' ' + (i + 1)}" disabled={(slide.options?.length ?? 0) <= 2} onclick={() => removeClue(i)}><Icon name="x" size={16} /></button>
      </div>
    {/each}
    <button class="btn sm" type="button" disabled={(slide.options?.length ?? 0) >= MAX_CROSSWORD_WORDS} onclick={addClue}><Icon name="plus" size={16} />{t('crossword.addClue')}</button>
  </fieldset>
  <label class="check"><input type="checkbox" checked={!!slide.fuzzy} onchange={(e) => { slide.fuzzy = (e.currentTarget as HTMLInputElement).checked; changed(); }} />{t('crossword.fuzzy')}</label>
  <label class="field small"><span>{t('puzzle.solveShare')}</span>
    <input type="number" min="0" max="100" value={slide.solve_share ?? 0} oninput={share} aria-describedby="share-{slide.id}" />
    <small class="hint" id="share-{slide.id}">{t('puzzle.solveShareHint')}</small>
  </label>
  <div class="preview">
    <span class="label">{t('crossword.preview')}</span>
    {#if slide.crossword && gridFresh}
      <div class="board"><CrosswordBoard grid={slide.crossword} label={t('crossword.gridLabel', { across: slide.crossword.width, down: slide.crossword.height })} /></div>
    {:else}
      <p class="hint">{t('crossword.previewPending')}</p>
    {/if}
  </div>
{:else if slide.type === 'word_search'}
  <label class="field"><span>{t('wordSearch.pool')}</span>
    <select value={slide.pool_from ?? ''} onchange={(e) => { slide.pool_from = val(e) || undefined; changed(); }} aria-describedby="wpool-{slide.id}">
      <option value="">{t('wordSearch.poolOwn')}</option>
      {#each pools as p (p.id)}<option value={p.id}>{t('bingo.poolFrom', { title: p.title || t('type.' + p.type) })}</option>{/each}
    </select>
    <small class="hint" id="wpool-{slide.id}">{pools.length ? t('wordSearch.poolHint') : t('bingo.poolNone')}</small>
  </label>
  <label class="field"><span>{slide.pool_from ? t('wordSearch.wordsExtra') : t('wordSearch.words')}</span>
    <textarea rows="7" value={termText} oninput={(e) => setTerms(val(e))} aria-describedby="words-{slide.id}"></textarea>
    <small class="hint" id="words-{slide.id}">{t('wordSearch.wordsHint', { count: termCount, max: MAX_SEARCH_WORDS })}</small>
  </label>
  <div class="grid2">
    <label class="field"><span>{t('wordSearch.gridSize')}</span>
      <input type="number" min={MIN_WORD_GRID} max={MAX_WORD_GRID} value={slide.grid_size ?? 10} oninput={setGrid} aria-describedby="gs-{slide.id}" />
      <small class="hint" id="gs-{slide.id}">{t('wordSearch.gridSizeHint', { min: MIN_WORD_GRID, max: MAX_WORD_GRID })}</small>
    </label>
    <label class="field"><span>{t('puzzle.solveShare')}</span>
      <input type="number" min="0" max="100" value={slide.solve_share ?? 0} oninput={share} aria-describedby="wshare-{slide.id}" />
      <small class="hint" id="wshare-{slide.id}">{t('wordSearch.solveShareHint')}</small>
    </label>
  </div>
  <label class="check"><input type="checkbox" checked={!!slide.backwards} onchange={(e) => { slide.backwards = (e.currentTarget as HTMLInputElement).checked; changed(); }} />{t('wordSearch.backwards')}</label>
  <div class="preview">
    <span class="label">{t('crossword.preview')}</span>
    {#if slide.word_grid && wordGridFresh}
      <div class="board"><WordGridBoard grid={slide.word_grid} places={slide.word_grid.words} label={t('wordSearch.gridLabel', { size: slide.word_grid.size })} /></div>
    {:else}
      <p class="hint">{slide.pool_from && !(slide.options ?? []).length ? t('wordSearch.previewPool') : t('crossword.previewPending')}</p>
    {/if}
  </div>
{:else if slide.type === 'jigsaw'}
  <div class="field"><span class="label">{t('jigsaw.image')}</span>
    <ImageField id="jgi-{slide.id}" name={t('jigsaw.image')} image={slide.image || undefined} alt={slide.image_alt} onchange={(image, alt) => { slide.image = image ?? ''; slide.image_alt = alt ?? ''; changed(); }} />
    <small class="hint">{t('jigsaw.imageHint')}</small>
  </div>
  <div class="grid2">
    <label class="field"><span>{t('jigsaw.size')}</span>
      <select value={slide.jigsaw_size ?? 4} onchange={(e) => { slide.jigsaw_size = Number(val(e)); changed(); }}>
        {#each JIGSAW_SIZES as n (n)}<option value={n}>{t('jigsaw.sizeOption', { size: n, count: n * n })}</option>{/each}
      </select>
    </label>
    <label class="field"><span>{t('jigsaw.solveShare')}</span>
      <input type="number" min="0" max="100" value={slide.solve_share ?? 0} oninput={share} aria-describedby="jshare-{slide.id}" />
      <small class="hint" id="jshare-{slide.id}">{t('jigsaw.solveShareHint')}</small>
    </label>
  </div>
  <label class="check"><input type="checkbox" checked={!!slide.rotation} onchange={(e) => { slide.rotation = (e.currentTarget as HTMLInputElement).checked; changed(); }} />{t('jigsaw.rotation')}</label>
  {#if slide.image}
    <div class="preview">
      <span class="label">{t('crossword.preview')}</span>
      <div class="cut" style:--n={slide.jigsaw_size ?? 4}><img src={slide.image} alt={slide.image_alt ?? ''} /><span class="lines" aria-hidden="true"></span></div>
    </div>
  {/if}
{:else if slide.type === 'sudoku'}
  {@const n = slide.sudoku_size ?? 9}
  <div class="grid2">
    <label class="field"><span>{t('sudoku.size')}</span>
      <select value={n} onchange={(e) => { slide.sudoku_size = Number(val(e)); if (ownSudoku) { givensText = ''; slide.sudoku_givens = ''; } sudokuChanged(); }}>
        {#each SUDOKU_SIZES as k (k)}<option value={k}>{t('sudoku.sizeOption', { size: k })}</option>{/each}
      </select>
    </label>
    <label class="field"><span>{t('sudoku.solveShare')}</span>
      <input type="number" min="0" max="100" value={slide.solve_share ?? 0} oninput={share} aria-describedby="sshare-{slide.id}" />
      <small class="hint" id="sshare-{slide.id}">{t('sudoku.solveShareHint')}</small>
    </label>
  </div>
  <div class="field"><span class="label" id="smode-{slide.id}">{t('sudoku.source')}</span>
    <div class="seg-wrap" role="group" aria-labelledby="smode-{slide.id}">
      <button class="btn sm" type="button" class:on={!ownSudoku} aria-pressed={!ownSudoku} onclick={() => setOwn(false)}>{t('sudoku.generated')}</button>
      <button class="btn sm" type="button" class:on={ownSudoku} aria-pressed={ownSudoku} onclick={() => setOwn(true)}>{t('sudoku.own')}</button>
    </div>
  </div>
  {#if !ownSudoku}
    <div class="field"><span class="label" id="slevel-{slide.id}">{t('sudoku.difficulty')}</span>
      <div class="seg-wrap" role="group" aria-labelledby="slevel-{slide.id}">
        {#each SUDOKU_LEVELS as lv (lv)}
          <button class="btn sm" type="button" class:on={(slide.difficulty || 'medium') === lv} aria-pressed={(slide.difficulty || 'medium') === lv} onclick={() => { slide.difficulty = lv; sudokuChanged(); }}>{t('sudoku.level.' + lv)}</button>
        {/each}
        <button class="btn sm" type="button" onclick={() => { slide.sudoku_seed = newSudokuSeed(); sudokuChanged(); }}><Icon name="dice" size={16} />{t('sudoku.newPuzzle')}</button>
      </div>
      <small class="hint">{t('sudoku.levelHint.' + (slide.difficulty || 'medium'))}</small>
    </div>
  {:else}
    <label class="field"><span>{t('sudoku.givens')}</span>
      <textarea class="mono" rows={n + 1} value={givensText} spellcheck="false" autocomplete="off" aria-describedby="sgiv-{slide.id}" aria-invalid={!!sudokuCheck?.problem}
        oninput={(e) => { givensText = val(e); slide.sudoku_givens = givensText; sudokuChanged(); }}></textarea>
      <small class="hint" id="sgiv-{slide.id}" aria-live="polite" class:bad={!!sudokuCheck?.problem}>
        {#if sudokuCheck?.problem}{t(sudokuCheck.problem.key, sudokuCheck.problem.params)}{:else if sudokuCheck}{t('sudoku.valid', { count: sudokuCheck.cells.filter((v) => v).length })}{:else}{t('sudoku.givensHint', { size: n })}{/if}
      </small>
    </label>
  {/if}
  <div class="preview">
    <span class="label">{t('crossword.preview')}</span>
    {#if sudokuFits(slide.sudoku, n)}
      <div class="board"><SudokuBoard grid={slide.sudoku} label={t('sudoku.previewLabel', { size: n })} emptyText={t('sudoku.emptyCell')} /></div>
      <p class="hint">{t('sudoku.stats', { count: slide.sudoku.givens })} {#if slide.sudoku.technique}{t('sudoku.technique.' + slide.sudoku.technique)}{/if}</p>
    {:else}
      <p class="hint">{t('sudoku.previewPending')}</p>
    {/if}
  </div>
{:else if slide.type === 'nonogram'}
  <NonogramEditor {slide} {changed} />
{:else if slide.type === 'bingo'}
  <div class="field"><span class="label" id="mode-{slide.id}">{t('bingo.mode')}</span>
    <div class="seg-wrap" role="group" aria-labelledby="mode-{slide.id}">
      {#each ['classic', 'buzzword'] as m (m)}
        <button class="btn sm" type="button" class:on={(slide.bingo_mode ?? 'classic') === m} aria-pressed={(slide.bingo_mode ?? 'classic') === m} onclick={() => { slide.bingo_mode = m as BingoMode; changed(); }}>{t('bingo.mode.' + m)}</button>
      {/each}
    </div>
    <small class="hint">{t('bingo.modeHint.' + (slide.bingo_mode ?? 'classic'))}</small>
  </div>
  <div class="grid2">
    <label class="field"><span>{t('bingo.cardSize')}</span>
      <select value={slide.card_size ?? 4} onchange={(e) => setSize(Number(val(e)))}>
        {#each BINGO_SIZES as n (n)}<option value={n}>{n} × {n}</option>{/each}
      </select>
    </label>
    <label class="field"><span>{t('bingo.win')}</span>
      <select value={slide.bingo_win ?? 'line'} onchange={(e) => { slide.bingo_win = val(e) as BingoWin; changed(); }}>
        <option value="line">{t('bingo.win.line')}</option>
        <option value="full">{t('bingo.win.full')}</option>
      </select>
    </label>
  </div>
  {#if (slide.card_size ?? 4) % 2 === 1}
    <label class="check"><input type="checkbox" checked={!!slide.free_center} onchange={(e) => { slide.free_center = (e.currentTarget as HTMLInputElement).checked; changed(); }} />{t('bingo.freeCenter')}</label>
  {/if}
  <label class="field"><span>{t('bingo.pool')}</span>
    <select value={slide.pool_from ?? ''} onchange={(e) => { slide.pool_from = val(e) || undefined; changed(); }} aria-describedby="pool-{slide.id}">
      <option value="">{t('bingo.poolOwn')}</option>
      {#each pools as p (p.id)}<option value={p.id}>{t('bingo.poolFrom', { title: p.title || t('type.' + p.type) })}</option>{/each}
    </select>
    <small class="hint" id="pool-{slide.id}">{pools.length ? t('bingo.poolHint') : t('bingo.poolNone')}</small>
  </label>
  <label class="field"><span>{slide.pool_from ? t('bingo.termsExtra') : t('bingo.terms')}</span>
    <textarea rows="8" value={termText} oninput={(e) => setTerms(val(e))} aria-describedby="terms-{slide.id}"></textarea>
    <small class="hint" id="terms-{slide.id}" class:bad={!slide.pool_from && termCount < need}>{t('bingo.termsCount', { count: termCount, need })}</small>
  </label>
{/if}
{#if slide.type === 'crossword' || slide.type === 'word_search' || slide.type === 'jigsaw' || slide.type === 'sudoku' || slide.type === 'nonogram' || slide.type === 'bingo'}
  <label class="field small"><span>{t('puzzle.points')}</span>
    <input type="number" min="0" max={MAX_PUZZLE_POINTS} step="10" value={slide.points ?? 0} oninput={setPoints} aria-describedby="pts-{slide.id}" />
    <small class="hint" id="pts-{slide.id}">{t(slide.type === 'bingo' ? 'puzzle.pointsHintBingo' : 'puzzle.pointsHint')}</small>
  </label>
{/if}

<style>
  .group { border: 0; padding: 0; margin: 0 0 0.8rem; display: grid; gap: 0.4rem; }
  .group legend { font-weight: 650; padding: 0; margin-bottom: 0.35rem; }
  .grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 0 0.7rem; align-items: end; }
  .hint { display: block; margin: 0 0 0.5rem; color: var(--muted); }
  .seg-wrap { display: flex; flex-wrap: wrap; gap: 0.35rem; }
  .btn.on { background: var(--primary); color: var(--on-primary); border-color: var(--primary); }
  .clue { display: grid; grid-template-columns: 1.6fr 1fr auto; gap: 0 0.5rem; align-items: end; }
  .clue .len { grid-column: 2; margin-top: -0.5rem; margin-bottom: 0.4rem; color: var(--muted); }
  .clue button { grid-column: 3; grid-row: 1; margin-bottom: 0.8rem; }
  .bad { color: var(--danger) !important; }
  .preview { margin: 0.5rem 0 1rem; }
  .preview .label { font-weight: 600; display: block; margin-bottom: 0.3rem; }
  .board { max-width: 22rem; }
  .mono { font-family: ui-monospace, monospace; letter-spacing: 0.3em; }
  .cut { position: relative; max-width: 22rem; }
  .cut img { display: block; width: 100%; border-radius: var(--radius-sm); }
  .lines {
    position: absolute; inset: 0; pointer-events: none;
    background-image: linear-gradient(to right, var(--surface) 2px, transparent 2px), linear-gradient(to bottom, var(--surface) 2px, transparent 2px);
    background-size: calc(100% / var(--n)) calc(100% / var(--n));
  }
  @media (max-width: 40rem) { .clue { grid-template-columns: 1fr auto; } .clue .len { grid-column: 1; } .clue button { grid-column: 2; } }
</style>
