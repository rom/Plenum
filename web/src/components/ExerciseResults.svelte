<script lang="ts">
  import { art } from '../lib/artimg';
  import type { EntryView, Results, Slide } from '../lib/types';
  import { scaleValues, scoreText } from '../lib/exercises';
  import { formatNumber } from '../lib/format';
  import { audienceT } from '../state/audience.svelte';
  import ChoiceChart from './ChoiceChart.svelte';
  import NumberResults from './NumberResults.svelte';
  import OpenTextWall from './OpenTextWall.svelte';
  import ReplyCount from './ReplyCount.svelte';
  const ta = audienceT();

  // Results of the exercise types: the quadrant board, prediction against
  // the actual answer with reflections, before/after shifts, best–worst
  // scores and pairwise rankings. Every chart has a text or table
  // equivalent for screen readers.
  let {
    slide,
    results,
    entries,
    size = 'md',
    lang = 'en',
    moderate,
    offset = 0,
    onpick,
    picked = '',
  }: {
    slide: Slide;
    results: Results;
    entries: EntryView[];
    size?: 'sm' | 'md' | 'lg';
    lang?: string;
    moderate?: (id: string, status: string) => void;
    /** The first reflection shown (the presenter scrolled the big screen). */
    offset?: number;
    /** Makes notes and reflections buttons that zoom them on the big screen. */
    onpick?: (id: string, el: HTMLElement) => void;
    picked?: string;
  } = $props();
  const zhint = 'notes-hint-' + Math.random().toString(36).slice(2, 9);
  const own = (e: KeyboardEvent) => (e.key === ' ' || e.key === 'Enter') && e.stopPropagation();

  const n1 = (v: number | undefined) => (v === undefined ? '–' : formatNumber(v, lang, 1));
  const pct = (v: number) => formatNumber(v, lang, 0) + (lang === 'en' ? '%' : ' %');
  const pred = $derived(results.prediction);
  const shift = $derived(results.shift);
  const revealed = $derived(pred?.phase === 'reflect');
  const max = $derived(size === 'sm' ? 4 : 40);
  const phaseLabels = $derived(
    slide.format === 'choice' ? (slide.options ?? []).map((o) => o.label || o.alt || '') : scaleValues(slide).map(String),
  );
  const maxCount = $derived(Math.max(1, ...(shift ? [...shift.before.counts, ...shift.after.counts] : [1])));
  const opt = (id: string) => (slide.options ?? []).find((o) => o.id === id);
</script>

{#if slide.type === 'quadrant_notes'}
  {#if onpick}<span id={zhint} class="sr-only">{ta('replies.zoomHint')}</span>{/if}
  <div class="board {size}" role="list" aria-label={slide.title}>
    {#each results.areas ?? [] as a (a.id)}
      {@const notes = entries.filter((e) => e.area === a.id)}
      <section class="area" role="listitem" aria-label="{a.label}: {ta('results.notesN', { count: a.count })}">
        <h3><span>{a.label}</span><span class="cnt">{a.count}</span></h3>
        <ul>
          {#each notes.slice(0, max) as e (e.id)}
            <li class:pending={e.status === 'pending'} class:hidden={e.status === 'hidden'}>
              {#if onpick && (!e.status || e.status === 'visible')}
                <button type="button" class="body pick" aria-pressed={picked === e.id} aria-describedby={zhint} onkeydown={own} onclick={(ev) => onpick?.(e.id, ev.currentTarget)}>{e.body}<ReplyCount count={e.count} /></button>
              {:else}
                <span class="body">{e.body}<ReplyCount count={e.count} /></span>
              {/if}
              {#if moderate}
                <span class="mod">
                  {#if e.status !== 'visible'}<button class="btn sm" onclick={() => moderate(e.id, 'visible')}>{ta('results.approve')}</button>{/if}
                  {#if e.status !== 'hidden'}<button class="btn sm ghost" onclick={() => moderate(e.id, 'hidden')}>{ta('results.hide')}</button>{/if}
                </span>
              {/if}
            </li>
          {/each}
          {#if notes.length > max}<li class="more">{ta('results.moreNotes', { count: notes.length - max })}</li>{/if}
        </ul>
      </section>
    {/each}
  </div>
{:else if slide.type === 'prediction' && pred}
  <div class="stack {size}">
    <p class="summary">
      {ta('results.predictions', { count: pred.count })}
      {#if revealed && pred.right !== undefined} · <strong>{ta('results.predictedRight', { count: pred.right, pct: pct(pred.count ? (100 * pred.right) / pred.count : 0) })}</strong>{/if}
    </p>
    {#if pred.options}
      <ChoiceChart options={pred.options} chart="bars" {size} {lang} showCorrect={revealed} />
    {:else if pred.number}
      <NumberResults result={pred.number} unit={slide.unit} step={slide.step} {lang} {size} showCorrect={revealed} />
    {/if}
    {#if revealed && slide.explanation}<aside class="explanation">{slide.explanation}</aside>{/if}
    {#if revealed && size !== 'sm'}
      <h3 class="sub">{ta('results.reflections', { count: pred.reflections })}</h3>
      <OpenTextWall {entries} layout="list" {size} {moderate} max={size === 'lg' ? 12 : 60} {offset} {onpick} {picked} />
    {/if}
  </div>
{:else if slide.type === 'before_after' && shift}
  <div class="stack {size}">
    <p class="summary">
      <span class="phase" class:on={shift.phase === 'before'}>{ta('results.before')}: {shift.before.count}</span>
      <span class="phase" class:on={shift.phase === 'after'}>{ta('results.after')}: {shift.after.count}</span>
      <span>{ta('results.paired', { count: shift.paired })}</span>
    </p>
    <table class="data ba">
      <caption class="sr-only">{slide.title}</caption>
      <thead><tr><th scope="col">{ta('results.answer')}</th><th scope="col">{ta('results.before')}</th><th scope="col">{ta('results.after')}</th></tr></thead>
      <tbody>
        {#each phaseLabels as l, i (i)}
          {@const b = shift.before.counts[i] ?? 0}
          {@const a = shift.after.counts[i] ?? 0}
          <tr>
            <th scope="row">{l}{#if slide.format === 'choice' && slide.correct?.includes(slide.options?.[i]?.id ?? '')} <span class="ok" aria-label={ta('results.correct')}>✓</span>{/if}</th>
            <td><span class="bar before" style:width="{(b / maxCount) * 100}%"></span><span class="v">{b}</span></td>
            <td><span class="bar after" style:width="{(a / maxCount) * 100}%"></span><span class="v">{a}</span></td>
          </tr>
        {/each}
      </tbody>
      {#if shift.before.mean !== undefined || shift.before.correct !== undefined}
        <tfoot>
          {#if shift.before.mean !== undefined}<tr><th scope="row">{ta('results.mean')}</th><td>{n1(shift.before.mean)}</td><td>{n1(shift.after.mean)}</td></tr>{/if}
          {#if shift.before.correct !== undefined}<tr><th scope="row">{ta('results.correct')}</th><td>{shift.before.correct}</td><td>{shift.after.correct ?? 0}</td></tr>{/if}
        </tfoot>
      {/if}
    </table>
    {#if shift.suppressed}
      <p class="note">{ta('results.shiftHidden', { min: shift.min_group })}</p>
    {:else if shift.changed !== undefined}
      <ul class="shift">
        {#if shift.mean_shift !== undefined}<li><strong>{(shift.mean_shift > 0 ? '+' : shift.mean_shift < 0 ? '−' : '±') + n1(Math.abs(shift.mean_shift))}</strong> {ta('results.meanShift')}</li>{/if}
        {#if shift.up !== undefined}<li><strong>{shift.up}</strong> {ta(slide.format === 'choice' ? 'results.becameRight' : 'results.wentUp')}</li>{/if}
        {#if shift.same !== undefined}<li><strong>{shift.same}</strong> {ta('results.unchanged')}</li>{/if}
        {#if shift.down !== undefined}<li><strong>{shift.down}</strong> {ta(slide.format === 'choice' ? 'results.becameWrong' : 'results.wentDown')}</li>{/if}
        <li><strong>{shift.changed}</strong> {ta('results.changedAnswer')}</li>
      </ul>
    {/if}
  </div>
{:else if slide.type === 'best_worst' && results.best_worst}
  <ol class="rank {size}">
    {#each results.best_worst as r (r.id)}
      {@const o = opt(r.id)}
      <li>
        <span class="lbl">{#if r.image ?? o?.image}<img use:art={r.image ?? o?.image} alt="" />{/if}{r.label || r.alt}</span>
        <span class="div" aria-hidden="true"><span class="neg" style:width="{Math.max(0, -r.score) * 50}%"></span><span class="pos" style:width="{Math.max(0, r.score) * 50}%"></span></span>
        <span class="v">{scoreText(r.score, lang)}</span>
        <span class="sr-only">{ta('results.bwRow', { best: r.best, worst: r.worst, shown: r.shown })}</span>
      </li>
    {/each}
  </ol>
  {#if size !== 'sm'}<p class="note">{ta('results.bwHint')}</p>{/if}
{:else if slide.type === 'pairwise' && results.pairwise}
  <table class="data rank-table {size}">
    <caption class="sr-only">{slide.title}</caption>
    <thead><tr><th scope="col">#</th><th scope="col">{ta('results.item')}</th><th scope="col">{ta('results.strength')}</th><th scope="col" class="num">{ta('results.winRate')}</th></tr></thead>
    <tbody>
      {#each results.pairwise as r, i (r.id)}
        <tr>
          <td>{i + 1}</td>
          <th scope="row">{#if r.image}<img use:art={r.image} alt="" />{/if}{r.label || r.alt}</th>
          <td><span class="bar strength" style:width="{Math.min(100, r.strength * 2)}%"></span><span class="v">{pct(r.strength)}</span></td>
          <td class="num">{pct(r.win_rate)} <small class="muted">({r.wins}/{r.comparisons})</small></td>
        </tr>
      {/each}
    </tbody>
  </table>
  {#if size !== 'sm'}<p class="note">{ta('results.pairwiseHint')}</p>{/if}
{/if}

<style>
  .board { display: grid; grid-template-columns: 1fr 1fr; gap: 0.5em; width: 100%; font-size: 1rem; }
  .board.lg { font-size: var(--stage-fs, clamp(1rem, 1.4vw, 1.6rem)); }
  .board.sm { font-size: 0.8rem; }
  .area { border: 2px solid var(--border); border-radius: var(--radius); padding: 0.5em 0.7em; background: var(--surface); min-height: 6em; }
  .area h3 { display: flex; justify-content: space-between; gap: 0.5em; margin: 0 0 0.4em; font-size: 1em; }
  .cnt { color: var(--muted); }
  .area ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.3em; }
  .area li { padding: 0.3em 0.5em; border-radius: var(--radius-sm); background: var(--primary-soft); font-size: 0.9em; overflow-wrap: anywhere; display: flex; gap: 0.4em; align-items: center; justify-content: space-between; }
  .area li.pending { outline: 2px dashed var(--border); background: transparent; }
  .area li.hidden { opacity: 0.5; text-decoration: line-through; }
  .area li.more { background: none; color: var(--muted); }
  .area .pick { all: unset; flex: 1; overflow-wrap: anywhere; cursor: zoom-in; border-radius: var(--radius-sm); min-height: 24px; }
  .area .pick:focus-visible { outline: 3px solid var(--primary); outline-offset: 2px; }
  .area .pick[aria-pressed='true'] { text-decoration: underline; text-decoration-thickness: 2px; }
  .mod { display: flex; gap: 0.2em; flex: none; }
  .stack { display: grid; gap: 0.6em; width: 100%; }
  .stack.lg { font-size: var(--stage-fs, clamp(1rem, 1.4vw, 1.6rem)); }
  .summary { margin: 0; display: flex; gap: 0.8em; flex-wrap: wrap; color: var(--muted); }
  .phase.on { color: var(--text); font-weight: 750; }
  .explanation { padding: 0.5em 0.8em; border-inline-start: 4px solid var(--primary); background: var(--primary-soft); border-radius: var(--radius-sm); }
  .sub { margin: 0.4em 0 0; font-size: 1em; }
  .data { border-collapse: collapse; width: 100%; }
  .data th, .data td { padding: 0.3em 0.5em; border-bottom: 1px solid var(--border); text-align: start; position: relative; }
  .data .num { text-align: end; }
  .data td .v { position: relative; font-weight: 700; }
  .bar { position: absolute; inset-block: 0.35em; inset-inline-start: 0; border-radius: 4px; opacity: 0.35; }
  .bar.before { background: var(--chart-2); }
  .bar.after { background: var(--chart-1); opacity: 0.55; }
  .bar.strength { background: var(--chart-1); }
  .ba td { width: 38%; }
  .ok { color: var(--success, #2f9e44); }
  .note { font-size: 0.85em; color: var(--muted); margin: 0.3em 0 0; }
  .shift { list-style: none; padding: 0; margin: 0; display: flex; flex-wrap: wrap; gap: 0.4em 1.2em; }
  .rank { list-style: none; padding: 0; margin: 0; display: grid; gap: 0.35em; width: 100%; counter-reset: r; }
  .rank.lg { font-size: var(--stage-fs, clamp(1rem, 1.4vw, 1.6rem)); }
  .rank li { display: grid; grid-template-columns: minmax(6em, 1fr) 2fr 3.5em; gap: 0.5em; align-items: center; }
  .lbl { display: flex; gap: 0.4em; align-items: center; font-weight: 650; overflow-wrap: anywhere; }
  .lbl img, .rank-table img { width: 1.8em; height: 1.8em; object-fit: cover; border-radius: 4px; vertical-align: middle; margin-inline-end: 0.3em; }
  .div { position: relative; height: 1.1em; background: linear-gradient(var(--border), var(--border)) center / 2px 100% no-repeat; }
  .neg, .pos { position: absolute; top: 0; bottom: 0; border-radius: 4px; }
  .neg { right: 50%; background: var(--danger); opacity: 0.7; }
  .pos { left: 50%; background: var(--chart-1); }
  .v { text-align: end; font-weight: 750; font-variant-numeric: tabular-nums; }
  .rank-table.lg { font-size: var(--stage-fs, clamp(1rem, 1.4vw, 1.6rem)); }
</style>
