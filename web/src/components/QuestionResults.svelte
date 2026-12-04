<script lang="ts">
  import type { Results, Slide } from '../lib/types';
  import { barFraction } from '../lib/chart';
  import { formatNumber, formatPercent } from '../lib/format';
  import { audienceT } from '../state/audience.svelte';
  import WordCloud from './WordCloud.svelte';
  import NumberResults from './NumberResults.svelte';
  import PinQuizResults from './PinQuizResults.svelte';
  import Icon from './Icon.svelte';
  const ta = audienceT();

  // Results of NPS, fill-in-the-blanks and categorise slides and of the
  // quiz variants other than choice. Correct answers appear only once the
  // server sends them (after the reveal, or to presenters).
  let { slide, results, size = 'md', lang = 'en', revealed = false }: { slide: Slide; results: Results; size?: 'sm' | 'md' | 'lg'; lang?: string; revealed?: boolean } = $props();

  const kind = $derived(slide.type === 'quiz' ? (slide.quiz_kind ?? '') : '');
  const pct = (n: number, total: number) => (total > 0 ? (100 * n) / total : 0);
  const nps = $derived(results.nps);
  const cats = $derived(slide.categories ?? []);
  const catLabel = (id?: string) => cats.find((c) => c.id === id)?.label ?? '';
  const q = $derived(results.quiz);
  const groups = $derived(q?.answers ?? []);
  const groupMax = $derived(Math.max(1, ...groups.map((g) => g.count)));
  const blankParts = $derived((slide.cloze ?? '').split(/_{3,}/));
</script>

<div class="qr {size}">
  {#if slide.type === 'nps' && nps}
    <div class="nps">
      <div class="score" aria-label={ta('results.npsScore', { score: nps.score })}>
        <span class="big">{nps.score > 0 ? '+' : ''}{nps.score}</span>
        <span class="muted">{ta('results.nps')}</span>
      </div>
      <div class="split" role="img" aria-label={ta('results.npsSplit', { promoters: nps.promoters, passives: nps.passives, detractors: nps.detractors })}>
        {#each [['detractors', nps.detractors, 'var(--danger)'], ['passives', nps.passives, 'var(--surface-3)'], ['promoters', nps.promoters, 'var(--success)']] as [k, n, c] (k)}
          {#if (n as number) > 0}<span style:flex-grow={n} style:background={c as string}></span>{/if}
        {/each}
      </div>
      <dl class="legend">
        <div><dt>{ta('results.detractors')} (0–6)</dt><dd>{formatPercent(pct(nps.detractors, nps.count), lang)}</dd></div>
        <div><dt>{ta('results.passives')} (7–8)</dt><dd>{formatPercent(pct(nps.passives, nps.count), lang)}</dd></div>
        <div><dt>{ta('results.promoters')} (9–10)</dt><dd>{formatPercent(pct(nps.promoters, nps.count), lang)}</dd></div>
        <div><dt>{ta('results.mean')}</dt><dd>{formatNumber(nps.average, lang, 1)}</dd></div>
      </dl>
      <div class="hist" aria-hidden="true">
        {#each nps.histogram as h, i (i)}
          <div class="col"><div class="bar" class:det={i <= 6} class:pro={i >= 9} style:height="{barFraction(h, Math.max(1, ...nps.histogram)) * 100}%"></div><span>{i}</span></div>
        {/each}
      </div>
      <table class="sr-only">
        <caption>{ta('a11y.resultsTable')}</caption>
        <thead><tr><th>{ta('results.value')}</th><th>{ta('a11y.count')}</th></tr></thead>
        <tbody>{#each nps.histogram as h, i (i)}<tr><td>{i}</td><td>{h}</td></tr>{/each}</tbody>
      </table>
    </div>
  {:else if slide.type === 'fill_blanks'}
    <div class="blanks">
      {#each results.blanks ?? [] as b (b.index)}
        <section class="blank">
          <h3 class="bh"><span class="bn">{b.index + 1}</span> <span class="ctx">{blankParts[b.index]?.trim().split(/\s+/).slice(-3).join(' ')} ___ {blankParts[b.index + 1]?.trim().split(/\s+/).slice(0, 3).join(' ')}</span></h3>
          {#if b.words?.length}
            <div class="cloud"><WordCloud words={b.words} layout={slide.cloud_layout ?? ''} seed="{slide.id}/{b.index}" maxFont={size === 'lg' ? 64 : 34} label={ta('results.blankN', { n: b.index + 1 })} /></div>
          {:else}
            <p class="muted">{ta('results.noAnswers')}</p>
          {/if}
        </section>
      {/each}
    </div>
  {:else if (slide.type === 'categorize' || kind === 'categorize') && results.sorted}
    <table class="grid">
      <caption class="sr-only">{ta('a11y.resultsTable')}</caption>
      <thead><tr><th scope="col">{ta('editor.item')}</th>{#each cats as c (c.id)}<th scope="col">{c.label}</th>{/each}</tr></thead>
      <tbody>
        {#each results.sorted as it (it.id)}
          <tr>
            <th scope="row">{it.label}{#if it.match}<span class="sr-only"> ({ta('results.correctIs', { answer: catLabel(it.match) })})</span>{/if}</th>
            {#each cats as c, j (c.id)}
              {@const n = it.counts[j] ?? 0}
              <td class:right={it.match === c.id}>
                <span class="cell" style:--p="{pct(n, it.count)}%">{formatPercent(pct(n, it.count), lang)}</span>
                {#if it.match === c.id}<Icon name="check" size={14} />{/if}
              </td>
            {/each}
          </tr>
        {/each}
      </tbody>
    </table>
  {:else if kind === 'pin'}
    <PinQuizResults {slide} quiz={q} respondents={results.respondents} {size} {lang} />
  {:else if kind === 'number' && results.number}
    <NumberResults result={results.number} unit={slide.unit} step={slide.step} {lang} {size} showCorrect={revealed} />
  {:else if (kind === 'type_answer' || kind === 'graded') && q}
    {#if kind === 'graded' && q.pending}<p class="muted">{ta('results.pendingGrades', { count: q.pending })}</p>{/if}
    {#if groups.length}
      <ul class="groups">
        {#each groups as g (g.text)}
          <li class:right={g.correct}>
            <span class="gl">{#if g.correct}<Icon name="check" size={16} /><span class="sr-only">{ta('results.correctAnswer')}:</span>{/if}{g.text}</span>
            <span class="track"><span class="fill" style:width="{barFraction(g.count, groupMax) * 100}%"></span></span>
            <span class="n">{g.count}</span>
          </li>
        {/each}
      </ul>
    {:else if kind === 'graded' && !q.pending}
      <p class="muted">{ta('results.noAnswers')}</p>
    {:else if kind === 'type_answer'}
      <p class="muted">{ta('results.answersHidden')}</p>
    {/if}
    {#if revealed && slide.accepted?.length}<p class="accepted"><strong>{ta('results.accepted')}</strong> {slide.accepted.join(' · ')}</p>{/if}
  {:else if (kind === 'order' || kind === 'match') && q?.items}
    <ol class="items" class:numbered={kind === 'order' && revealed}>
      {#each q.items as it (it.id)}
        <li>
          <span class="il">{it.label}{#if it.match}<span class="arrow" aria-hidden="true"> ↔ </span><span class="sr-only"> – </span>{it.match}{/if}</span>
          {#if revealed}<span class="n">{ta('results.placedRight', { count: it.right, total: results.respondents })}</span>{/if}
          {#if kind === 'order' && it.avg_position}<span class="muted avg">{ta('results.avgPosition', { pos: formatNumber(it.avg_position, lang, 1) })}</span>{/if}
        </li>
      {/each}
    </ol>
  {/if}

  {#if slide.type === 'quiz' && q && q.correct !== undefined && kind !== 'pin'}
    <p class="summary">{ta('results.quizSummary', { correct: q.correct, partial: q.partial ?? 0, total: results.respondents })}</p>
  {/if}
</div>

<style>
  .qr { --fs: 1rem; font-size: var(--fs); width: 100%; display: grid; gap: 0.8em; }
  .qr.lg { --fs: var(--stage-fs, clamp(1rem, 2vw, 2.1rem)); }
  .muted { color: var(--muted); margin: 0; }
  .nps { display: grid; gap: 0.7em; }
  .score { display: flex; align-items: baseline; gap: 0.5em; }
  .big { font-size: 3em; font-weight: 800; font-variant-numeric: tabular-nums; line-height: 1; }
  .split { display: flex; height: 0.9em; border-radius: 999px; overflow: hidden; background: var(--surface-3); }
  .split span { flex-basis: 0; transition: flex-grow 0.8s var(--ease); }
  .legend { display: flex; flex-wrap: wrap; gap: 0.4em 1.4em; margin: 0; }
  .legend div { display: flex; gap: 0.4em; }
  .legend dt { color: var(--muted); }
  .legend dd { margin: 0; font-weight: 800; }
  .hist { display: grid; grid-template-columns: repeat(11, 1fr); gap: 0.25em; height: 5em; align-items: end; }
  .col { display: grid; grid-template-rows: 1fr auto; height: 100%; text-align: center; font-size: 0.75em; color: var(--muted); }
  .bar { align-self: end; background: var(--chart-1); border-radius: 4px 4px 0 0; min-height: 2px; transition: height 0.8s var(--ease); }
  .bar.det { background: var(--danger); }
  .bar.pro { background: var(--success); }
  .blanks { display: grid; gap: 0.8em; grid-template-columns: repeat(auto-fit, minmax(16em, 1fr)); }
  .blank { display: grid; gap: 0.3em; min-width: 0; }
  .bh { font-size: 1em; margin: 0; font-weight: 650; display: flex; gap: 0.4em; align-items: center; }
  .bn { display: grid; place-items: center; width: 1.6em; height: 1.6em; border-radius: 50%; background: var(--primary); color: var(--on-primary); font-size: 0.85em; flex: none; }
  .ctx { color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .cloud { height: 11em; }
  .grid { width: 100%; border-collapse: collapse; }
  .grid th, .grid td { padding: 0.35em 0.5em; border-bottom: 1px solid var(--border); text-align: start; }
  .grid td { font-variant-numeric: tabular-nums; }
  .cell { display: inline-block; min-width: 3.5em; padding: 0.1em 0.4em; border-radius: 6px; background: linear-gradient(90deg, var(--primary-soft) var(--p), transparent var(--p)); }
  td.right { font-weight: 800; }
  .groups, .items { list-style: none; padding: 0; margin: 0; display: grid; gap: 0.45em; }
  .groups li { display: grid; grid-template-columns: minmax(6em, 1.2fr) 2fr auto; gap: 0.6em; align-items: center; }
  .gl { font-weight: 650; overflow-wrap: anywhere; display: inline-flex; gap: 0.3em; align-items: center; }
  .right .gl { color: var(--success); }
  .track { height: 0.6em; background: var(--surface-3); border-radius: 999px; overflow: hidden; }
  .fill { display: block; height: 100%; background: var(--chart-1); border-radius: inherit; transition: width 0.8s var(--ease); }
  .right .fill { background: var(--success); }
  .n { font-weight: 800; font-variant-numeric: tabular-nums; }
  .items li { display: flex; flex-wrap: wrap; gap: 0.3em 0.8em; align-items: baseline; padding: 0.45em 0.7em; border-radius: var(--radius); border: 1px solid var(--border); background: var(--surface); }
  .items.numbered { counter-reset: n; }
  .items.numbered li::before { counter-increment: n; content: counter(n) '.'; font-weight: 800; }
  .il { font-weight: 650; flex: 1; overflow-wrap: anywhere; }
  .avg { font-size: 0.85em; }
  .accepted, .summary { margin: 0; }
  @media (prefers-reduced-motion: reduce) { .split span, .bar, .fill { transition: none; } }
</style>
