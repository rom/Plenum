<script lang="ts">
  import { art } from '../lib/artimg';
  import type { MatrixResult, PlaneResult, Slide } from '../lib/types';
  import { matrixToPercent } from '../lib/interactive';
  import { pos100 } from '../lib/exercises';
  import { formatNumber } from '../lib/format';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  // Two-axis positioning results: each item at its mean with a cross over
  // the middle half of the placements (interquartile range) on each axis,
  // optional individual placements, quadrant counts and a data table.
  let {
    items,
    plane,
    slide,
    lang = 'en',
    size = 'md',
    controls = true,
  }: {
    items: MatrixResult[];
    plane?: PlaneResult;
    slide: Pick<Slide, 'id' | 'x_label' | 'y_label' | 'quadrants' | 'x_min_label' | 'x_max_label' | 'y_min_label' | 'y_max_label'>;
    lang?: string;
    size?: string;
    /** The viewing options (each placement, table): presenter views only, not the audience's big screen. */
    controls?: boolean;
  } = $props();

  const xLabel = $derived(slide.x_label || 'X');
  const yLabel = $derived(slide.y_label || 'Y');
  const quadrants = $derived(slide.quadrants ?? []);
  const shown = $derived(items.map((it, i) => ({ it, i })).filter(({ it }) => it.count > 0));
  const index = $derived(new Map(items.map((it, i) => [it.id, i])));
  let dots = $state(false);
  let table = $state(false);
  const total = $derived((plane?.quadrants ?? []).reduce((a, b) => a + b, 0));
  const maxQ = $derived(Math.max(1, ...(plane?.quadrants ?? [0])));
  const f = (v: number | undefined) => (v === undefined ? '–' : formatNumber(pos100(v), lang, 0));
  const name = (it: MatrixResult) => it.label || it.alt || '';
</script>

<div class="mx {size}">
  {#if size !== 'sm' && controls}
    <div class="tools">
      {#if plane?.dots?.length}<label class="check"><input type="checkbox" bind:checked={dots} />{ta('results.showDots')}</label>{/if}
      <label class="check"><input type="checkbox" bind:checked={table} />{ta('results.showTable')}</label>
    </div>
  {/if}
  <div class="wrap">
    <span class="ylab" aria-hidden="true"><span class="end">{slide.y_min_label ?? ''}</span><strong>{yLabel} ↑</strong><span class="end">{slide.y_max_label ?? ''}</span></span>
    <div class="board">
      {#each [0, 1, 2, 3] as q (q)}
        {@const c = plane?.quadrants?.[q] ?? 0}
        <span class="q q{q}" style:--shade={total ? (0.06 + 0.22 * c) / maxQ : 0} aria-hidden="true">
          <span class="qn">{quadrants[q] ?? ''}</span>
          {#if plane && total}<span class="qc">{c}</span>{/if}
        </span>
      {/each}
      <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
        <line class="mid" x1="50" y1="0" x2="50" y2="100" />
        <line class="mid" x1="0" y1="50" x2="100" y2="50" />
        {#if dots}
          {#each plane?.dots ?? [] as d, k (k)}
            {@const p = matrixToPercent(d)}
            <circle cx={p.left} cy={p.top} r="0.9" style:fill="var(--chart-{((index.get(d.item) ?? 0) % 6) + 1})" />
          {/each}
        {/if}
        {#each shown as { it, i } (it.id)}
          {#if it.x_q1 !== undefined && it.x_q3 !== undefined && it.y_q1 !== undefined && it.y_q3 !== undefined}
            {@const a = matrixToPercent({ x: it.x_q1, y: it.y })}
            {@const b = matrixToPercent({ x: it.x_q3, y: it.y })}
            {@const c = matrixToPercent({ x: it.x, y: it.y_q1 })}
            {@const d = matrixToPercent({ x: it.x, y: it.y_q3 })}
            <g class="iqr" style:stroke="var(--chart-{(i % 6) + 1})">
              <line x1={a.left} y1={a.top} x2={b.left} y2={b.top} />
              <line x1={c.left} y1={c.top} x2={d.left} y2={d.top} />
            </g>
          {/if}
        {/each}
      </svg>
      {#each shown as { it, i } (it.id)}
        {@const pc = matrixToPercent(it)}
        <div class="dot" class:flip={pc.left > 60} style:left="{pc.left}%" style:top="{pc.top}%" style:--c="var(--chart-{(i % 6) + 1})">
          <span class="n">{i + 1}</span>
          <span class="tag">{#if it.image}<img use:art={it.image} alt="" />{/if}{name(it)}</span>
        </div>
      {/each}
    </div>
    <span class="xlab" aria-hidden="true"><span class="end">{slide.x_min_label ?? ''}</span><strong>{xLabel} →</strong><span class="end">{slide.x_max_label ?? ''}</span></span>
  </div>
  {#if plane?.more}<p class="note">{ta('results.moreDots', { count: plane.more })}</p>{/if}
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div class:sr-only={!table} class="tbl" tabindex={table ? 0 : undefined} role={table ? 'region' : undefined} aria-label={table ? ta('results.positionTable', { x: xLabel, y: yLabel }) : undefined}>
    <table class="data">
      <caption>{ta('results.positionTable', { x: xLabel, y: yLabel })}</caption>
      <thead><tr><th scope="col">{ta('a11y.option')}</th><th scope="col" class="num">{xLabel}</th><th scope="col" class="num">{ta('results.middleHalf')}</th><th scope="col" class="num">{yLabel}</th><th scope="col" class="num">{ta('results.middleHalf')}</th><th scope="col" class="num">{ta('a11y.count')}</th></tr></thead>
      <tbody>
        {#each items as it (it.id)}
          <tr><th scope="row">{name(it)}</th><td class="num">{it.count ? f(it.x) : '–'}</td><td class="num">{it.count ? `${f(it.x_q1)}–${f(it.x_q3)}` : '–'}</td><td class="num">{it.count ? f(it.y) : '–'}</td><td class="num">{it.count ? `${f(it.y_q1)}–${f(it.y_q3)}` : '–'}</td><td class="num">{it.count}</td></tr>
        {/each}
      </tbody>
    </table>
    {#if plane && total}
      <table class="data">
        <caption>{ta('results.quadrantCounts')}</caption>
        <tbody>{#each [0, 1, 2, 3] as q (q)}<tr><th scope="row">{quadrants[q] || ta('editor.quadrant.' + q)}</th><td class="num">{plane.quadrants[q] ?? 0}</td></tr>{/each}</tbody>
      </table>
    {/if}
  </div>
</div>

<style>
  .mx { --fs: 1rem; font-size: var(--fs); width: 100%; display: grid; justify-items: center; gap: 0.4em; }
  .mx.lg { --fs: var(--stage-fs, clamp(1rem, 1.6vw, 1.8rem)); }
  .mx.sm { --fs: 0.8rem; }
  .tools { display: flex; gap: 1em; flex-wrap: wrap; font-size: 0.85em; }
  .check { display: inline-flex; gap: 0.35em; align-items: center; min-height: 32px; }
  .wrap { display: grid; grid-template-columns: auto auto; grid-template-rows: auto auto; gap: 0.3em; max-width: 100%; }
  .mx.lg .board { width: min(54cqh, 46cqw); }
  .ylab { writing-mode: vertical-rl; transform: rotate(180deg); display: flex; justify-content: space-between; text-align: center; color: var(--muted); font-size: 0.85em; }
  .xlab { grid-column: 2; display: flex; justify-content: space-between; gap: 0.5em; color: var(--muted); font-size: 0.85em; }
  .ylab strong, .xlab strong { color: var(--text); font-weight: 750; }
  .end { font-size: 0.85em; }
  .board { position: relative; width: min(30rem, 78vw); aspect-ratio: 1; border-radius: var(--radius); border: 2px solid var(--border); background: var(--surface); overflow: hidden; }
  svg { position: absolute; inset: 0; width: 100%; height: 100%; }
  line.mid { stroke: var(--border); stroke-width: 0.6; vector-effect: non-scaling-stroke; }
  .iqr line { stroke-width: 3; stroke-linecap: round; vector-effect: non-scaling-stroke; opacity: 0.7; }
  circle { opacity: 0.55; }
  /* Quadrant name and count sit in the quadrant's outer corner, so the items (drawn above them) rarely cover them. */
  .q { position: absolute; width: 50%; height: 50%; display: flex; flex-direction: column; gap: 0.1em; padding: 0.4em 0.55em; font-size: 0.85em; font-weight: 750; color: var(--muted); line-height: 1.15;
    background: color-mix(in srgb, var(--primary) calc(var(--shade) * 100%), transparent); }
  .qc { font-size: 1.3em; color: var(--text); opacity: 0.8; }
  .q0 { left: 0; top: 0; } .q1 { right: 0; top: 0; align-items: flex-end; text-align: end; }
  .q2 { left: 0; bottom: 0; flex-direction: column-reverse; } .q3 { right: 0; bottom: 0; flex-direction: column-reverse; align-items: flex-end; text-align: end; }
  .dot { position: absolute; display: flex; align-items: center; gap: 0.3em; transform: translate(-0.9em, -50%); transition: left 0.9s var(--ease), top 0.9s var(--ease); animation: pop 0.5s var(--ease); z-index: 1; }
  .n { width: 1.8em; height: 1.8em; flex: none; border-radius: 50%; display: grid; place-items: center; background: var(--c); color: #fff; font-weight: 850; font-size: 0.85em; text-shadow: 0 1px 2px #0006; border: 2px solid var(--surface); box-shadow: var(--shadow); }
  .dot.flip { flex-direction: row-reverse; transform: translate(calc(-100% + 0.9em), -50%); }
  .tag { display: inline-flex; align-items: center; gap: 0.3em; font-size: 0.78em; font-weight: 700; background: color-mix(in srgb, var(--surface) 88%, transparent); padding: 0.05em 0.4em; border-radius: 6px; white-space: nowrap; max-width: 12em; overflow: hidden; text-overflow: ellipsis; }
  .tag img { width: 1.6em; height: 1.6em; object-fit: cover; border-radius: 4px; }
  .note { font-size: 0.8em; color: var(--muted); margin: 0; }
  .tbl { display: grid; gap: 0.6em; width: 100%; }
  .tbl:not(.sr-only) { overflow-x: auto; }
  .data { border-collapse: collapse; font-size: 0.85em; }
  .data th, .data td { padding: 0.25em 0.6em; border-bottom: 1px solid var(--border); text-align: start; }
  .data .num { text-align: end; }
  .data caption { text-align: start; font-weight: 700; }
  @media (prefers-reduced-motion: reduce) { .dot { transition: none; animation: none; } }
</style>
