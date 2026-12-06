<script lang="ts">
  // The spread of the answers to one question: a box plot with a small
  // distribution per item (numeric answers) or each option's share with
  // its 95 % confidence interval (choices). The drawing is decorative for
  // assistive technology: the table carries every figure (visible in the
  // console and the results page, for screen readers only on the big
  // screen).
  import type { Slide } from '../lib/types';
  import { axisTicks, binFont, binHeights, binsText, boxMarks, fig, intervalText, itemLabel, numericCells, pos, type Spread } from '../lib/spread';
  import { formatNumber } from '../lib/format';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  let {
    spread,
    slide,
    lang = 'en',
    size = 'md',
    table = true,
    caption = '',
  }: {
    spread: Spread;
    slide?: Slide;
    lang?: string;
    size?: 'sm' | 'md' | 'lg';
    /** Show the table of figures (otherwise for screen readers only). */
    table?: boolean;
    /** Extra text for the caption (e.g. a group name). */
    caption?: string;
  } = $props();

  const W = 300;
  const axes = $derived({ x: slide?.x_label || ta('spread.x'), y: slide?.y_label || ta('spread.y') });
  const numeric = $derived(spread.kind === 'numeric');
  const withConsensus = $derived(spread.items.some((i) => i.consensus !== undefined));
  const ticks = $derived(numeric ? axisTicks(spread.lo, spread.hi) : [0, 50, 100]);
  const label = (i: number) => itemLabel(spread.items[i], axes, slide?.title ?? '');
  const pc = (v: number) => formatNumber(v, lang, 0) + (lang === 'en' ? '%' : ' %');
</script>

<figure class="spread {size}">
  <figcaption>
    <strong>{ta('spread.title')}</strong>{#if caption}<span> · {caption}</span>{/if}
    <span class="muted">· {ta('spread.answers', { count: spread.n })}</span>
  </figcaption>
  {#if spread.suppressed}
    <p class="note">{ta('spread.suppressed', { min: spread.min_group })}</p>
  {:else if spread.n === 0}
    <p class="muted">{ta('spread.noData')}</p>
  {:else}
    <div class="chart" aria-hidden="true">
      <ul>
        {#each spread.items as it, i (it.id + (it.axis ?? ''))}
          {@const color = `var(--chart-${(i % 6) + 1})`}
          <li>
            <span class="lbl">{label(i)}</span>
            {#if numeric && it.stats}
              {@const m = boxMarks(it.stats, spread.lo, spread.hi, W)}
              {@const hs = binHeights(it.bins)}
              <svg viewBox="0 -11 {W} 55" class="plot" focusable="false">
                {#each hs as h, k (k)}
                  {@const bw = W / hs.length}
                  {@const n = it.bins?.[k]?.count ?? 0}
                  <rect x={k * bw + 1} y={18 - h * 16} width={Math.max(bw - 2, 1)} height={Math.max(h * 16, h > 0 ? 1.5 : 0)} fill={color} opacity="0.55" />
                  {#if n > 0}<text x={k * bw + bw / 2} y={16 - h * 16} font-size={binFont(n, bw)} text-anchor="middle" class="binc">{n}</text>{/if}
                {/each}
                <line x1="0" y1="20" x2={W} y2="20" class="base" />
                <line x1={m.min} y1="32" x2={m.max} y2="32" class="ink" stroke-width="2" />
                <line x1={m.min} y1="26" x2={m.min} y2="38" class="ink" stroke-width="2" />
                <line x1={m.max} y1="26" x2={m.max} y2="38" class="ink" stroke-width="2" />
                <rect x={m.q1} y="25" width={Math.max(m.q3 - m.q1, 2)} height="14" fill={color} class="box" />
                <line x1={m.median} y1="23" x2={m.median} y2="41" class="ink" stroke-width="3.5" />
                <circle cx={m.mean} cy="32" r="3.5" class="mean" />
              </svg>
              <span class="val">{fig(it.stats.median, lang)}</span>
            {:else if !numeric && it.share !== undefined}
              <svg viewBox="0 0 {W} 24" class="plot ci" focusable="false">
                <line x1="0" y1="12" x2={W} y2="12" class="base" />
                <line x1={pos(it.low ?? 0, 0, 100) * W} y1="12" x2={pos(it.high ?? 0, 0, 100) * W} y2="12" class="ink" stroke-width="2.5" />
                <line x1={pos(it.low ?? 0, 0, 100) * W} y1="5" x2={pos(it.low ?? 0, 0, 100) * W} y2="19" class="ink" stroke-width="2" />
                <line x1={pos(it.high ?? 0, 0, 100) * W} y1="5" x2={pos(it.high ?? 0, 0, 100) * W} y2="19" class="ink" stroke-width="2" />
                <circle cx={pos(it.share, 0, 100) * W} cy="12" r="6" fill={color} class="dot" />
              </svg>
              <span class="val">{intervalText(it, lang)}<small class="cnt">{ta('spread.answers', { count: it.count ?? 0 })}</small></span>
            {:else}
              <span class="plot none">{it.suppressed ? ta('spread.itemSuppressed') : '–'}</span>
              <span class="val"></span>
            {/if}
          </li>
        {/each}
      </ul>
      <div class="axis">
        <span></span>
        <span class="ticks">{#each ticks as v (v)}<span style:left="{pos(v, numeric ? spread.lo : 0, numeric ? spread.hi : 100) * 100}%">{numeric ? fig(v, lang) : pc(v)}</span>{/each}</span>
        <span></span>
      </div>
    </div>
    <p class="legend">{numeric ? ta('spread.boxLegend') : ta('spread.intervalLegend')}{#if spread.lower} {ta('spread.lowerBetter')}{/if}</p>
    {#if spread.agreement !== undefined}
      <p class="agree"><strong>{ta('spread.agreement')}: {fig(spread.agreement, lang)}</strong> <span class="muted">({ta('spread.agreementHint')})</span></p>
    {/if}
    <!-- A visible table may scroll sideways, so it takes focus (keyboard scrolling); the hidden one must not scroll at all. -->
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div class={table ? 'tbl' : 'sr-only'} tabindex={table ? 0 : undefined} role={table ? 'region' : undefined} aria-label={table ? ta('spread.title') + (caption ? ' · ' + caption : '') : undefined}>
      <table class="data">
        <caption class="sr-only">{ta('spread.title')}{caption ? ' · ' + caption : ''}</caption>
        <thead>
          {#if numeric}
            <tr>
              <th scope="col">{slide?.type === 'ranking' ? ta('spread.position') : ta('spread.item')}</th>
              <th scope="col" class="num"><abbr title={ta('spread.nLong')}>{ta('spread.n')}</abbr></th>
              <th scope="col" class="num">{ta('spread.min')}</th>
              <th scope="col" class="num"><abbr title={ta('spread.q1Long')}>{ta('spread.q1')}</abbr></th>
              <th scope="col" class="num">{ta('spread.median')}</th>
              <th scope="col" class="num"><abbr title={ta('spread.q3Long')}>{ta('spread.q3')}</abbr></th>
              <th scope="col" class="num">{ta('spread.max')}</th>
              <th scope="col" class="num">{ta('spread.mean')}</th>
              <th scope="col" class="num"><abbr title={ta('spread.sdLong')}>{ta('spread.sd')}</abbr></th>
              {#if withConsensus}<th scope="col" class="num">{ta('spread.consensus')}</th>{/if}
              <th scope="col">{ta('spread.perValue')}</th>
            </tr>
          {:else}
            <tr>
              <th scope="col">{ta('spread.item')}</th>
              <th scope="col" class="num">{ta('spread.count')}</th>
              <th scope="col" class="num">{ta('spread.share')}</th>
              <th scope="col" class="num">{ta('spread.ci')}</th>
            </tr>
          {/if}
        </thead>
        <tbody>
          {#each spread.items as it, i (it.id + (it.axis ?? ''))}
            <tr>
              <th scope="row">{label(i)}</th>
              {#if numeric}
                {#if it.suppressed}
                  <td colspan={withConsensus ? 10 : 9}>{ta('spread.itemSuppressed')}</td>
                {:else}
                  {#each numericCells(it, lang) as c, k (k)}<td class="num">{c}</td>{/each}
                  {#if withConsensus}<td class="num">{fig(it.consensus, lang)}</td>{/if}
                  <td class="bins">{binsText(it.bins, lang)}</td>
                {/if}
              {:else}
                <td class="num">{it.count ?? 0}</td>
                <td class="num">{it.share !== undefined ? formatNumber(it.share, lang, 1) : '–'}</td>
                <td class="num">{it.low !== undefined ? `${formatNumber(it.low, lang, 1)}–${formatNumber(it.high ?? 0, lang, 1)}` : '–'}</td>
              {/if}
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    {#if withConsensus && table}<p class="legend">{ta('spread.consensusHint')}</p>{/if}
  {/if}
</figure>

<style>
  .spread { margin: 0.8em 0 0; font-size: 0.95rem; width: 100%; }
  .spread.lg { font-size: var(--stage-fs, clamp(0.9rem, 1.4vw, 1.4rem)); }
  .spread.sm { font-size: 0.85rem; }
  figcaption { margin-bottom: 0.4em; }
  .muted { color: var(--muted); }
  .note { margin: 0.3em 0; color: var(--muted); }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.35em; }
  li, .axis { display: grid; grid-template-columns: minmax(6em, 30%) 1fr minmax(4.5em, auto); align-items: center; gap: 0.6em; }
  .lbl { overflow-wrap: anywhere; font-weight: 600; }
  .plot { width: 100%; height: auto; display: block; overflow: visible; }
  .plot.none { color: var(--muted); font-size: 0.85em; }
  .val { font-variant-numeric: tabular-nums; font-weight: 650; white-space: nowrap; }
  .cnt { display: block; font-size: 0.8em; font-weight: 600; color: var(--muted); }
  .binc { fill: var(--text); font-weight: 700; font-variant-numeric: tabular-nums; }
  .bins { min-width: 10em; font-variant-numeric: tabular-nums; }
  .base { stroke: var(--border); stroke-width: 1; }
  .ink { stroke: var(--text); }
  .box { stroke: var(--text); stroke-width: 1.5; }
  .mean { fill: var(--surface); stroke: var(--text); stroke-width: 1.5; }
  .dot { stroke: var(--text); stroke-width: 2; }
  .ticks { position: relative; height: 1.3em; font-size: 0.8em; color: var(--muted); }
  .ticks span { position: absolute; transform: translateX(-50%); white-space: nowrap; }
  .legend { margin: 0.4em 0 0; font-size: 0.85em; color: var(--muted); }
  .agree { margin: 0.4em 0 0; }
  .tbl { overflow-x: auto; margin-top: 0.5em; }
  .tbl:focus-visible { outline: 2px solid var(--primary); outline-offset: 2px; }
  .tbl table { font-size: 0.9em; }
  .num { text-align: end; font-variant-numeric: tabular-nums; }
  abbr { text-decoration: none; }
</style>
