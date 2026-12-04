<script lang="ts">
  import { art } from '../lib/artimg';
  import type { Area, PinMark, QuizResult, Slide } from '../lib/types';
  import { pct } from '../lib/pinquiz';
  import { formatNumber } from '../lib/format';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  // The pin quiz on the big screen, the phones and the results page. While
  // the question runs the audience sees only the image: the server sends
  // the correct areas and the pins only after the reveal (presenters get
  // them all along). Verdicts are told apart by shape and symbol, not by
  // colour alone: a round tick inside an area, a diamond for close (partial
  // credit), a cross outside. A table repeats the counts for screen readers.
  let { slide, quiz, respondents = 0, size = 'md', lang = 'en' }: { slide: Slide; quiz?: QuizResult; respondents?: number; size?: 'sm' | 'md' | 'lg'; lang?: string } = $props();

  const areas = $derived<Area[]>(slide.areas ?? []);
  const pins = $derived<PinMark[]>(quiz?.pins ?? []);
  const hits = $derived(quiz?.area_hits ?? []);
  const shown = $derived(areas.length > 0 || pins.length > 0);
  const correct = $derived(quiz?.correct);
  const partial = $derived(quiz?.partial ?? 0);
  const outside = $derived(correct === undefined ? 0 : Math.max(0, respondents - correct - partial));
  const glyph: Record<PinMark['hit'], string> = { correct: '✓', partial: '~', wrong: '✕' };
  const n = (v: number) => formatNumber(v, lang, 1);
</script>

<div class="pq {size}">
  <div class="board" class:blank={!slide.image}>
    {#if slide.image}<img use:art={slide.image} alt={slide.image_alt || slide.title} draggable="false" />{/if}
    {#each areas as a, i (i)}
      <span class="area" class:circle={a.shape === 'circle'} style:left="{(a.x - a.w / 2) * 100}%" style:top="{(a.y - a.h / 2) * 100}%" style:width="{a.w * 100}%" style:height="{a.h * 100}%" aria-hidden="true"><b>{i + 1}</b></span>
    {/each}
    {#each pins as p, i (i)}
      <span class="mark {p.hit}" style:left="{p.x * 100}%" style:top="{p.y * 100}%" aria-hidden="true">{glyph[p.hit]}</span>
    {/each}
  </div>

  {#if shown && correct !== undefined}
    <ul class="legend" aria-hidden="true">
      <li><span class="mark correct">{glyph.correct}</span>{ta('results.pinCorrect', { count: correct })}</li>
      {#if partial > 0 || slide.partial_credit}<li><span class="mark partial">{glyph.partial}</span>{ta('results.pinPartial', { count: partial })}</li>{/if}
      <li><span class="mark wrong">{glyph.wrong}</span>{ta('results.pinWrong', { count: outside })}</li>
    </ul>
    <table class="sr-only">
      <caption>{ta('a11y.resultsTable')}</caption>
      <thead><tr><th scope="col">{ta('results.pinPlace')}</th><th scope="col">{ta('a11y.count')}</th></tr></thead>
      <tbody>
        {#each areas as a, i (i)}
          <tr><th scope="row">{ta(a.shape === 'rect' ? 'results.pinAreaRect' : 'results.pinAreaCircle', { n: i + 1, x: n(pct(a.x)), y: n(pct(a.y)) })}</th><td>{hits[i] ?? 0}</td></tr>
        {/each}
        {#if partial > 0}<tr><th scope="row">{ta('results.pinClose')}</th><td>{partial}</td></tr>{/if}
        <tr><th scope="row">{ta('results.pinOutside')}</th><td>{outside}</td></tr>
      </tbody>
    </table>
  {:else}
    <p class="sr-only">{ta('results.pinHidden')}</p>
  {/if}
</div>

<style>
  .pq { width: 100%; height: 100%; display: grid; place-items: center; align-content: center; gap: 0.6em; min-height: 0; }
  .board { position: relative; max-width: 100%; max-height: 100%; border-radius: var(--radius); overflow: hidden; border: 2px solid var(--border); }
  .pq.md .board, .pq.sm .board { width: min(100%, 40rem); }
  .board img { display: block; max-width: 100%; max-height: 100%; width: auto; height: auto; }
  .pq.lg .board img { max-height: 58cqh; }
  .pq.md .board img, .pq.sm .board img { width: 100%; }
  .board.blank { aspect-ratio: 4 / 3; width: 100%; background: var(--surface); }
  .area { position: absolute; box-sizing: border-box; border: 3px dashed var(--success); background: color-mix(in srgb, var(--success) 18%, transparent); box-shadow: 0 0 0 2px var(--surface); animation: show 0.5s var(--ease); }
  .area.circle { border-radius: 50%; }
  .area b { position: absolute; top: -0.2em; left: -0.2em; display: grid; place-items: center; width: 1.5em; height: 1.5em; border-radius: 50%; background: var(--success); color: var(--surface); font-size: 0.8em; }
  .mark { display: inline-grid; place-items: center; width: 1.3em; height: 1.3em; font-size: 0.9em; font-weight: 800; line-height: 1; border: 2px solid var(--surface); box-shadow: 0 1px 3px #0006; }
  .board .mark { position: absolute; margin: -0.65em 0 0 -0.65em; animation: show 0.4s var(--ease); }
  .mark.correct { border-radius: 50%; background: var(--success); color: var(--surface); }
  .mark.partial { width: 1.7em; height: 1.7em; border: 0; box-shadow: none; clip-path: polygon(50% 0, 100% 50%, 50% 100%, 0 50%); background: var(--text); color: var(--surface); }
  .board .mark.partial { margin: -0.85em 0 0 -0.85em; }
  .mark.wrong { background: var(--danger); color: var(--surface); border-radius: 3px; }
  .legend { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: 0.4em 1.2em; justify-content: center; font-weight: 650; }
  .legend li { display: inline-flex; gap: 0.4em; align-items: center; }
  .pq.lg .legend { font-size: var(--stage-fs, clamp(1rem, 1.6vw, 1.6rem)); }
  @keyframes show { from { opacity: 0; transform: scale(0.6); } }
  @media (prefers-reduced-motion: reduce) { .area, .board .mark { animation: none; } }
</style>
