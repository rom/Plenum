<script module lang="ts">
  let seq = 0;
</script>

<script lang="ts">
  // Renders a presenter-authored data chart (content slides) as responsive,
  // animated SVG in the theme's chart palette. The SVG is decorative for
  // assistive technology: a visually hidden table carries the data (and, for
  // histograms and box plots, the bins and figures drawn).
  import type { DataChart } from '../lib/types';
  import { arcPath, roundPercents, sliceLabelPoint, slices } from '../lib/chart';
  import {
    areaPath,
    binLabel,
    boxGroups,
    bubbleRadii,
    chartBins,
    columnPath,
    drawnSeries,
    formatValue,
    funnel,
    gaugeFraction,
    heatLevel,
    heatRange,
    labelEvery,
    linePath,
    markerPath,
    niceTicks,
    percentStack,
    radarPoint,
    rowPath,
    scaleLinear,
    scatterXAxis,
    stack,
    treemap,
    truncate,
    valueAxis,
    waterfall,
  } from '../lib/datachart';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  let { chart, size = 'md', lang = 'en' }: { chart: DataChart; size?: 'sm' | 'md' | 'lg'; lang?: string } = $props();

  const uid = `dc${++seq}`;
  const nbsp = String.fromCharCode(160);
  let w = $state(0);
  let h = $state(0);
  const W = $derived(Math.max(160, w || 800));
  const H = $derived(Math.max(120, h || 450));
  const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));
  // Font size in SVG user units (= CSS px, the viewBox matches the box).
  const compact = $derived(chart.type === 'pie' || chart.type === 'donut' || chart.type === 'radar' || chart.type === 'gauge');
  const fs = $derived(size === 'lg' ? clamp(Math.min(W / (compact ? 22 : 34), H / 16), 11, 42) : size === 'sm' ? clamp(W / 26, 10, 15) : clamp(W / (compact ? 30 : 44), 11, 18));
  const type = $derived(chart.type);
  const series = $derived(drawnSeries(chart));
  const labels = $derived(chart.labels);
  const unit = $derived(chart.unit ?? '');
  const fmt = (v: number) => formatValue(v, lang, unit);
  const color = (i: number) => `var(--chart-${(i % 6) + 1})`;
  const textW = (s: string) => Array.from(s).length * fs * 0.56;
  const showValues = $derived(!chart.hide_values);

  // ---------- vertical category charts (column, grouped, stacked, line, area, waterfall, scatter)
  const vertical = $derived(
    ['column', 'grouped_column', 'stacked_column', 'line', 'area', 'stacked_area', 'waterfall', 'scatter', 'bubble', 'lollipop', 'histogram', 'box_plot'].includes(type),
  );
  const horizontal = $derived(['bar', 'stacked_bar', 'grouped_bar', 'percent_bar', 'dumbbell'].includes(type));
  const axis = $derived(valueAxis(chart, size === 'sm' ? 4 : 5));
  const steps = $derived(type === 'waterfall' ? waterfall(series[0]?.values ?? []) : []);
  const bins = $derived(type === 'histogram' ? chartBins(chart) : []);
  const boxes = $derived(type === 'box_plot' ? boxGroups(chart) : []);
  const cats = $derived(
    type === 'waterfall'
      ? [...labels, ta('chart.total')]
      : type === 'histogram'
        ? bins.map((b) => binLabel(b, lang) + (unit && unit !== '%' && !['$', '€', '£', '¥', 'US$'].includes(unit) ? nbsp + unit : ''))
        : type === 'box_plot'
          ? series.map((s) => s.name)
          : labels,
  );
  const xAxis = $derived(type === 'scatter' || type === 'bubble' ? scatterXAxis(chart, size === 'sm' ? 4 : 5) : null);
  // Histogram heights are counts, not values in the chart's unit.
  const vfmt = (v: number) => (type === 'histogram' ? formatValue(v, lang) : fmt(v));

  const V = $derived.by(() => {
    const tickLabels = axis.ticks.map(vfmt);
    const padL = Math.max(...tickLabels.map(textW), fs) + fs * 0.7;
    const padB = fs * (type === 'scatter' || type === 'bubble' || type === 'histogram' ? 3.2 : 2);
    const x0 = padL;
    const x1 = W - fs * 1.2;
    const y0 = fs * 1.6;
    const y1 = H - padB;
    const n = Math.max(1, cats.length);
    const band = (x1 - x0) / n;
    const maxLabel = Math.max(...cats.map((c) => Math.min(Array.from(c).length, 16)), 1) * fs * 0.56 * 0.9;
    const every = labelEvery(n, band, maxLabel + fs * 0.4);
    const chars = Math.max(2, Math.floor((band * every) / (fs * 0.56 * 0.9)) - 1);
    return { x0, x1, y0, y1, band, every, chars, tickLabels, y: scaleLinear(axis.min, axis.max, y1, y0), cx: (i: number) => x0 + band * (i + 0.5) };
  });

  const stacked = $derived(
    type === 'percent_bar'
      ? percentStack(series.map((s) => s.values))
      : type === 'stacked_column' || type === 'stacked_area' || type === 'stacked_bar'
        ? stack(series.map((s) => s.values))
        : [],
  );
  const totals = $derived(labels.map((_, i) => series.reduce((a, s) => a + (Number.isFinite(s.values[i]) ? s.values[i] : 0), 0)));
  const pointCount = $derived(labels.length * series.length);

  // ---------- horizontal bars (also grouped, 100 % and dumbbell)
  const pct = (v: number) => formatValue(v, lang, '%');
  const hAxis = $derived(type === 'percent_bar' ? niceTicks(0, 100, size === 'sm' ? 4 : 5) : axis);
  const dumbText = (i: number) => `${fmt(series[0]?.values[i] ?? 0)} → ${fmt(series[1]?.values[i] ?? 0)}`;
  const Hz = $derived.by(() => {
    const maxLabel = Math.max(...labels.map(textW), fs);
    const padL = Math.min(maxLabel * 0.9, W * 0.32) + fs * 0.8;
    const ticks = hAxis.ticks.map(type === 'percent_bar' ? pct : fmt);
    const texts =
      type === 'stacked_bar'
        ? totals.map(fmt)
        : type === 'grouped_bar'
          ? series.flatMap((s) => s.values.map(fmt))
          : type === 'dumbbell'
            ? labels.map((_, i) => dumbText(i))
            : type === 'percent_bar'
              ? []
              : (series[0]?.values ?? [0]).map(fmt);
    const valW = showValues && texts.length ? Math.max(...texts.map(textW)) + fs * 0.6 : fs;
    const x0 = padL;
    const x1 = W - Math.max(valW, textW(ticks[ticks.length - 1] ?? '') / 2 + fs * 0.4);
    const y0 = fs * 0.4;
    const y1 = H - fs * 2;
    const band = (y1 - y0) / Math.max(1, labels.length);
    const chars = Math.max(3, Math.floor((padL - fs * 0.8) / (fs * 0.56 * 0.9)));
    return { x0, x1, y0, y1, band, ticks, chars, x: scaleLinear(hAxis.min, hAxis.max, x0, x1), cy: (i: number) => y0 + band * (i + 0.5) };
  });

  // ---------- bubble: x from the first series, y from the second, area from the third
  const Bub = $derived.by(() => {
    const maxR = Math.max(6, Math.min(W, H) * (size === 'sm' ? 0.07 : 0.085));
    return { maxR, radii: bubbleRadii(chart.series[2]?.values ?? [], maxR) };
  });

  // ---------- heatmap: labels are rows, series are columns, shade is the value
  const Heat = $derived.by(() => {
    const [lo, hi] = heatRange(chart);
    const padL = Math.min(Math.max(...labels.map(textW), fs), W * 0.3) + fs;
    const top = fs * 1.8;
    const legendH = fs * 2.6;
    const cw = (W - padL) / Math.max(1, series.length);
    const ch = Math.max(4, (H - top - legendH) / Math.max(1, labels.length));
    return {
      lo,
      hi,
      padL,
      top,
      cw,
      ch,
      legendY: top + ch * labels.length + fs * 0.8,
      rowChars: Math.max(3, Math.floor((padL - fs) / (fs * 0.56))),
      colChars: Math.max(3, Math.floor(cw / (fs * 0.56 * 0.9)) - 1),
    };
  });
  // Light to dark in the first chart colour; values are labelled on a halo.
  const heatFill = (v: number) => `color-mix(in srgb, var(--chart-1) ${Math.round(12 + heatLevel(v, Heat.lo, Heat.hi) * 88)}%, var(--surface))`;

  // ---------- treemap
  const tiles = $derived(type === 'treemap' ? treemap(series[0]?.values ?? [], W, H) : []);

  // ---------- pie / donut
  const R = $derived.by(() => {
    const vals = series[0]?.values ?? [];
    const sl = slices(vals);
    const pcts = roundPercents(vals);
    const r = Math.max(10, Math.min(W, H) / 2 - fs * 0.3);
    const inner = type === 'donut' ? r * 0.58 : 0;
    const total = vals.reduce((a, b) => a + (b > 0 ? b : 0), 0);
    const center = unit === '%' ? '' : fmt(total);
    const centerFs = Math.min(fs * 2.2, (inner * 1.7) / Math.max(3, Array.from(center).length) / 0.6);
    return { sl, pcts, r, cx: W / 2, cy: H / 2, inner, total, center, centerFs };
  });

  // ---------- radar
  const Rad = $derived.by(() => {
    const n = labels.length;
    const r = Math.max(10, Math.min(W / 2 - fs * 5, H / 2 - fs * 1.4));
    const top = Math.max(axis.max, 1e-9);
    // Ring values are labelled except the outermost (it would collide with the top axis label).
    const rings = axis.ticks.filter((v) => v > 0);
    return { n, r, cx: W / 2, cy: H / 2, top, rings, min: Math.min(0, axis.min) };
  });

  // ---------- funnel
  const Fun = $derived.by(() => {
    const stages = funnel(series[0]?.values ?? []);
    const padL = Math.min(Math.max(...labels.map(textW), fs), W * 0.3) + fs * 0.6;
    const padR = Math.max(...stages.map((s) => textW(`${fmt(s.value)} · 100%`)), fs) + fs * 0.4;
    const x0 = padL;
    const x1 = W - padR;
    const band = (H - fs * 0.4) / Math.max(1, stages.length);
    return { stages, x0, x1, mid: (x0 + x1) / 2, band, chars: Math.max(3, Math.round((padL - fs * 0.6) / (fs * 0.56))) };
  });

  // ---------- gauge: a 270° ring; its height is r (above centre) + r·cos45° + labels below.
  const G = $derived.by(() => {
    const v = series[0]?.values[0] ?? 0;
    const hasRing = chart.y_max !== undefined;
    const min = chart.y_min ?? 0;
    const max = chart.y_max ?? 1;
    const frac = hasRing ? gaugeFraction(v, min, max) : 0;
    const r = Math.max(10, Math.min(W / 2 - fs, (H - fs * 2) / 1.71));
    const start = -Math.PI * 0.75;
    return { v, hasRing, frac, min, max, r, cx: W / 2, cy: hasRing ? r + fs * 0.2 : H / 2, start, span: Math.PI * 1.5, thick: Math.max(8, r * 0.16) };
  });

  // One colour per category only while categories fit the palette; longer
  // single-series charts use one colour instead of cycling hues.
  const perCategory = $derived(series.length === 1 && labels.length <= 6);
  const catColor = (i: number) => (perCategory ? color(i) : color(0));

  const legendItems = $derived(
    type === 'pie' || type === 'donut' || type === 'treemap'
      ? labels.map((l, i) => ({ name: l, i, extra: unit === '%' ? fmt(series[0]?.values[i] ?? 0) : `${fmt(series[0]?.values[i] ?? 0)} · ${R.pcts[i]}%` }))
      : type === 'scatter'
        ? series.slice(1).map((s, i) => ({ name: s.name, i, extra: '' }))
        : series.map((s, i) => ({ name: s.name, i, extra: '' })),
  );
  const showLegend = $derived(
    !chart.hide_legend &&
      !['table', 'gauge', 'funnel', 'waterfall', 'heatmap', 'histogram', 'box_plot', 'bubble'].includes(type) &&
      (type === 'pie' || type === 'donut' || type === 'treemap' || legendItems.length > 1),
  );
  const markers = $derived(type === 'line' || type === 'scatter' || type === 'radar' || type === 'dumbbell');
  const lineish = $derived(type === 'line' || type === 'area' || type === 'stacked_area');
  const hatched = (i: number) => i >= 6;
</script>

{#snippet hatch(i: number, d: string)}
  {#if hatched(i)}<path {d} fill="url(#{uid}-hatch)" />{/if}
{/snippet}

<figure class="dchart {size}" role="group" aria-label="{ta('chart.type.' + type)}{chart.title ? ': ' + chart.title : ''}">
  {#if chart.title}<figcaption class="ctitle" aria-hidden="true">{chart.title}</figcaption>{/if}

  {#if type === 'table'}
    <div class="tablewrap">
      <table class="dtable">
        <thead><tr><th scope="col"><span class="sr-only">{ta('chart.label')}</span></th>{#each chart.series as s, k (k)}<th scope="col">{s.name}</th>{/each}</tr></thead>
        <tbody>
          {#each labels as l, i (i)}
            <tr><th scope="row">{l}</th>{#each chart.series as s, k (k)}<td>{fmt(s.values[i] ?? 0)}</td>{/each}</tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else}
    <div class="cbody" class:side={(type === 'pie' || type === 'donut') && showLegend && size !== 'sm'}>
    <div class="plot" bind:clientWidth={w} bind:clientHeight={h} aria-hidden="true">
      <svg viewBox="0 0 {W} {H}" width={W} height={H} style:font-size="{fs}px" focusable="false">
        <defs>
          <pattern id="{uid}-hatch" width="8" height="8" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
            <rect width="3" height="8" fill="var(--surface)" opacity="0.55" />
          </pattern>
          {#if vertical}<clipPath id="{uid}-clip"><rect x={V.x0} y={V.y0 - fs} width={V.x1 - V.x0} height={V.y1 - V.y0 + fs} /></clipPath>{/if}
        </defs>

        {#if vertical}
          <!-- grid and value axis -->
          <g class="grid">
            {#each axis.ticks as v, k (k)}
              <line x1={V.x0} x2={V.x1} y1={V.y(v)} y2={V.y(v)} class:zero={v === 0} />
              <text x={V.x0 - fs * 0.4} y={V.y(v)} dy="0.35em" text-anchor="end" class="tick">{V.tickLabels[k]}</text>
            {/each}
          </g>
          {#if type === 'scatter' && xAxis}
            {@const sx = scaleLinear(xAxis.min, xAxis.max, V.x0 + fs * 0.6, V.x1 - fs * 0.6)}
            <g class="grid">
              {#each xAxis.ticks as v, k (k)}
                <text x={sx(v)} y={V.y1 + fs * 1.2} text-anchor="middle" class="tick">{formatValue(v, lang)}</text>
              {/each}
            </g>
            <text x={(V.x0 + V.x1) / 2} y={H - fs * 0.3} text-anchor="middle" class="axis-title">{chart.series[0]?.name}</text>
            <g clip-path="url(#{uid}-clip)">
              {#each chart.series.slice(1) as s, k (k)}
                {#each labels as l, i (i)}
                  {@const px = sx(chart.series[0].values[i])}
                  {@const py = V.y(s.values[i])}
                  <path class="pop" style:animation-delay="{Math.min(i, 20) * 40}ms" style:transform-origin="{px}px {py}px" d={markerPath(k, px, py, Math.max(5, fs * 0.38))} fill={color(k)} stroke="var(--surface)" stroke-width="2"><title>{l}: {formatValue(chart.series[0].values[i], lang)}, {fmt(s.values[i])}</title></path>
                  {#if showValues && pointCount <= 16}
                    <text x={px} y={py - fs * 0.7} text-anchor="middle" class="val small">{truncate(l, 12)}</text>
                  {/if}
                {/each}
              {/each}
            </g>
          {:else if type === 'bubble' && xAxis}
            {@const sx = scaleLinear(xAxis.min, xAxis.max, V.x0 + Bub.maxR, V.x1 - Bub.maxR)}
            <g class="grid">
              {#each xAxis.ticks as v, k (k)}
                <text x={sx(v)} y={V.y1 + fs * 1.2} text-anchor="middle" class="tick">{formatValue(v, lang)}</text>
              {/each}
            </g>
            <text x={(V.x0 + V.x1) / 2} y={H - fs * 0.3} text-anchor="middle" class="axis-title">{chart.series[0]?.name} → · {chart.series[1]?.name} ↑ · ○ {chart.series[2]?.name}</text>
            <!-- largest bubbles first so small ones stay on top -->
            {#each labels.map((_, i) => i).sort((a, b) => Bub.radii[b] - Bub.radii[a] || a - b) as i (i)}
              {@const px = sx(chart.series[0]?.values[i] ?? 0)}
              {@const py = V.y(chart.series[1]?.values[i] ?? 0)}
              {@const r = Math.max(3, Bub.radii[i] ?? 0)}
              <g class="pop" style:animation-delay="{Math.min(i, 20) * 40}ms" style:transform-origin="{px}px {py}px">
                <circle cx={px} cy={py} {r} fill={catColor(i)} fill-opacity="0.55" stroke={catColor(i)} stroke-width="2"><title>{labels[i]}: {formatValue(chart.series[0]?.values[i] ?? 0, lang)}, {fmt(chart.series[1]?.values[i] ?? 0)}, {formatValue(chart.series[2]?.values[i] ?? 0, lang)}</title></circle>
              </g>
            {/each}
            {#if showValues && labels.length <= 16}
              {#each labels as l, i (i)}
                <text x={sx(chart.series[0]?.values[i] ?? 0)} y={V.y(chart.series[1]?.values[i] ?? 0)} dy="0.35em" text-anchor="middle" class="val small halo fade" style:animation-delay="500ms">{truncate(l, 12)}</text>
              {/each}
            {/if}
          {:else}
            <!-- category labels -->
            <g>
              {#each cats as c, i (i)}
                {#if i % V.every === 0}
                  <text x={V.cx(i)} y={V.y1 + fs * 1.25} text-anchor="middle" class="cat">{truncate(c, V.chars)}</text>
                {/if}
              {/each}
            </g>
            {#if type === 'histogram'}
              <text x={V.x0} y={fs * 0.8} class="axis-title">{ta('spread.count')}</text>
              <text x={(V.x0 + V.x1) / 2} y={H - fs * 0.3} text-anchor="middle" class="axis-title">{chart.series[0]?.name}</text>
            {/if}
            <g clip-path="url(#{uid}-clip)">
              {#if type === 'column'}
                {@const bw = Math.max(2, V.band * 0.68)}
                {#each series[0]?.values ?? [] as v, i (i)}
                  {@const base = V.y(Math.max(axis.min, Math.min(0, axis.max)))}
                  {@const d = columnPath(V.cx(i) - bw / 2, bw, base, V.y(v))}
                  <g class="grow-y" style:animation-delay="{Math.min(i, 20) * 50}ms" style:transform-origin="0 {base}px">
                    <path {d} fill={catColor(i)}><title>{labels[i]}: {fmt(v)}</title></path>
                    {#if perCategory}{@render hatch(i, d)}{/if}
                  </g>
                  {#if showValues && V.band > fs * 1.5}
                    <text x={V.cx(i)} y={V.y(v) + (v < 0 ? fs * 1.1 : -fs * 0.4)} text-anchor="middle" class="val">{fmt(v)}</text>
                  {/if}
                {/each}
              {:else if type === 'grouped_column'}
                {@const inner = (V.band * 0.8) / series.length}
                {@const base = V.y(Math.max(axis.min, Math.min(0, axis.max)))}
                {#each series as s, k (k)}
                  {#each s.values as v, i (i)}
                    {@const x = V.cx(i) - V.band * 0.4 + k * inner + 1}
                    {@const d = columnPath(x, Math.max(1, inner - 2), base, V.y(v))}
                    <g class="grow-y" style:animation-delay="{Math.min(i, 20) * 50 + k * 30}ms" style:transform-origin="0 {base}px">
                      <path {d} fill={color(k)}><title>{s.name}, {labels[i]}: {fmt(v)}</title></path>
                      {@render hatch(k, d)}
                    </g>
                    {#if showValues && inner > textW(fmt(v)) * 0.8}
                      <text x={x + inner / 2 - 1} y={V.y(v) + (v < 0 ? fs * 1.1 : -fs * 0.4)} text-anchor="middle" class="val small">{fmt(v)}</text>
                    {/if}
                  {/each}
                {/each}
              {:else if type === 'stacked_column'}
                {@const bw = Math.max(2, V.band * 0.68)}
                {#each stacked as bands, k (k)}
                  {#each bands as b, i (i)}
                    {@const d = columnPath(V.cx(i) - bw / 2, bw, V.y(b.y0), V.y(b.y1), k === series.length - 1 ? 4 : 0)}
                    <g class="grow-y" style:animation-delay="{Math.min(i, 20) * 50 + k * 120}ms" style:transform-origin="0 {V.y(b.y0)}px">
                      <path {d} fill={color(k)} stroke="var(--surface)" stroke-width="2" paint-order="stroke"><title>{series[k].name}, {labels[i]}: {fmt(series[k].values[i])}</title></path>
                      {@render hatch(k, d)}
                    </g>
                  {/each}
                {/each}
                {#if showValues && V.band > fs * 1.5}
                  {#each totals as v, i (i)}
                    <text x={V.cx(i)} y={V.y(Math.max(...stacked.map((b) => b[i].y1), 0)) - fs * 0.4} text-anchor="middle" class="val">{fmt(v)}</text>
                  {/each}
                {/if}
              {:else if type === 'lollipop'}
                {@const base = V.y(Math.max(axis.min, Math.min(0, axis.max)))}
                {@const dot = Math.max(5, Math.min(V.band * 0.3, fs * 0.55))}
                {#each series[0]?.values ?? [] as v, i (i)}
                  <g class="grow-y" style:animation-delay="{Math.min(i, 20) * 50}ms" style:transform-origin="0 {base}px">
                    <line x1={V.cx(i)} x2={V.cx(i)} y1={base} y2={V.y(v)} stroke={catColor(i)} stroke-width={Math.max(2, fs * 0.16)} />
                    <path d={markerPath(perCategory ? i : 0, V.cx(i), V.y(v), dot)} fill={catColor(i)} stroke="var(--surface)" stroke-width="2"><title>{labels[i]}: {fmt(v)}</title></path>
                  </g>
                  {#if showValues && V.band / 2 > dot + textW(fmt(v)) + fs * 0.4}
                    <!-- beside the dot, so the top value never leaves the plot -->
                    <text x={V.cx(i) + dot + fs * 0.3} y={V.y(v)} dy="0.35em" class="val halo">{fmt(v)}</text>
                  {/if}
                {/each}
              {:else if type === 'histogram'}
                {@const base = V.y(Math.max(axis.min, 0))}
                {#each bins as b, i (i)}
                  {@const d = columnPath(V.x0 + V.band * i + 1, Math.max(1, V.band - 2), base, V.y(b.count), 2)}
                  <g class="grow-y" style:animation-delay="{Math.min(i, 20) * 40}ms" style:transform-origin="0 {base}px">
                    <path {d} fill={color(0)}><title>{cats[i]}: {b.count}</title></path>
                  </g>
                  {#if showValues && b.count > 0 && V.band > textW(String(b.count)) + 2}
                    <text x={V.cx(i)} y={V.y(b.count) - fs * 0.4} text-anchor="middle" class="val small">{formatValue(b.count, lang)}</text>
                  {/if}
                {/each}
              {:else if type === 'box_plot'}
                {@const bw = Math.max(6, Math.min(V.band * 0.5, fs * 5))}
                {#each boxes as g, k (k)}
                  {#if g.stats}
                    {@const st = g.stats}
                    {@const x = V.cx(k)}
                    <g class="fade" style:animation-delay="{k * 90}ms">
                      <line x1={x} x2={x} y1={V.y(st.min)} y2={V.y(st.max)} class="ink" stroke-width="2" />
                      <line x1={x - bw / 4} x2={x + bw / 4} y1={V.y(st.min)} y2={V.y(st.min)} class="ink" stroke-width="2" />
                      <line x1={x - bw / 4} x2={x + bw / 4} y1={V.y(st.max)} y2={V.y(st.max)} class="ink" stroke-width="2" />
                      <rect x={x - bw / 2} y={V.y(st.q3)} width={bw} height={Math.max(2, V.y(st.q1) - V.y(st.q3))} fill={color(k)} class="box"><title>{g.name}: {st.min} – {st.q1} – {st.median} – {st.q3} – {st.max}</title></rect>
                      {@render hatch(k, `M${x - bw / 2} ${V.y(st.q3)}h${bw}v${Math.max(2, V.y(st.q1) - V.y(st.q3))}h${-bw}Z`)}
                      <line x1={x - bw / 2} x2={x + bw / 2} y1={V.y(st.median)} y2={V.y(st.median)} class="ink" stroke-width={Math.max(3, fs * 0.22)} />
                      <circle cx={x} cy={V.y(st.mean)} r={Math.max(3.5, fs * 0.25)} class="mean" />
                    </g>
                    {#if showValues && V.band > bw + textW(fmt(st.median)) * 2}
                      <text x={x + bw / 2 + fs * 0.35} y={V.y(st.median)} dy="0.35em" class="val small halo">{fmt(st.median)}</text>
                    {/if}
                  {/if}
                {/each}
              {:else if type === 'waterfall'}
                {@const bw = Math.max(2, V.band * 0.62)}
                {#each steps as s, i (i)}
                  {@const top = Math.max(s.start, s.end)}
                  {@const bottom = Math.min(s.start, s.end)}
                  {@const fill = s.kind === 'up' ? 'var(--success)' : s.kind === 'down' ? 'var(--danger)' : color(0)}
                  <g class="grow-y" style:animation-delay="{Math.min(i, 20) * 90}ms" style:transform-origin="0 {V.y(s.start)}px">
                    <path d={columnPath(V.cx(i) - bw / 2, bw, V.y(bottom), V.y(top), 3)} {fill}><title>{cats[i]}: {fmt(s.value)}</title></path>
                  </g>
                  {#if i < steps.length - 1}
                    <line class="connector" x1={V.cx(i) + bw / 2} x2={V.cx(i + 1) - bw / 2} y1={V.y(s.end)} y2={V.y(s.end)} />
                  {/if}
                  {#if showValues && V.band > fs * 1.5}
                    <text x={V.cx(i)} y={V.y(top) - fs * 0.4} text-anchor="middle" class="val">{s.kind === 'up' ? '+' : ''}{fmt(s.value)}</text>
                  {/if}
                {/each}
              {:else if lineish || type === 'line'}
                {@const base = V.y(Math.max(axis.min, Math.min(0, axis.max)))}
                {#each series as s, k (k)}
                  {@const top = s.values.map((v, i) => [V.cx(i), V.y(type === 'stacked_area' ? stacked[k][i].y1 : v)] as [number, number])}
                  {@const bottom = s.values.map((_, i) => [V.cx(i), type === 'stacked_area' ? V.y(stacked[k][i].y0) : base] as [number, number])}
                  {#if type !== 'line'}
                    <path class="fade" d={areaPath(top, bottom)} fill={color(k)} fill-opacity={type === 'stacked_area' ? 0.78 : 0.28} />
                    {@render hatch(k, areaPath(top, bottom))}
                  {/if}
                  <path class="draw" pathLength="1" d={linePath(top)} fill="none" stroke={color(k)} stroke-width={Math.max(2, fs * 0.16)} stroke-linejoin="round" stroke-linecap="round" />
                  {#if type === 'line'}
                    {#each top as [px, py], i (i)}
                      <path class="pop" style:animation-delay="{600 + Math.min(i, 20) * 30}ms" style:transform-origin="{px}px {py}px" d={markerPath(k, px, py, Math.max(4, fs * 0.3))} fill={color(k)} stroke="var(--surface)" stroke-width="2"><title>{s.name}, {labels[i]}: {fmt(s.values[i])}</title></path>
                    {/each}
                  {/if}
                {/each}
                {#if showValues}
                  <!-- labels in a second pass so later series never cover them -->
                  {#each series as s, k (k)}
                    {#each s.values as v, i (i)}
                      {#if pointCount <= 12 || (i === s.values.length - 1 && series.length <= 4)}
                        {@const py = V.y(type === 'stacked_area' ? stacked[k][i].y1 : v)}
                        <text x={V.cx(i)} y={py - fs * 0.6} text-anchor={i === s.values.length - 1 && s.values.length > 1 && pointCount > 12 ? 'end' : 'middle'} class="val small fade halo" style:animation-delay="900ms">{fmt(v)}</text>
                      {/if}
                    {/each}
                  {/each}
                {/if}
              {/if}
            </g>
          {/if}
        {:else if horizontal}
          <g class="grid">
            {#each hAxis.ticks as v, k (k)}
              <line x1={Hz.x(v)} x2={Hz.x(v)} y1={Hz.y0} y2={Hz.y1} class:zero={v === 0} />
              <text x={Hz.x(v)} y={Hz.y1 + fs * 1.2} text-anchor="middle" class="tick">{Hz.ticks[k]}</text>
            {/each}
          </g>
          {#each labels as l, i (i)}
            <text x={Hz.x0 - fs * 0.5} y={Hz.cy(i)} dy="0.35em" text-anchor="end" class="cat">{truncate(l, Hz.chars)}</text>
          {/each}
          {@const base = Hz.x(Math.max(hAxis.min, Math.min(0, hAxis.max)))}
          {@const bh = Math.max(2, Hz.band * 0.66)}
          {#if type === 'bar'}
            {#each series[0]?.values ?? [] as v, i (i)}
              {@const d = rowPath(Hz.cy(i) - bh / 2, bh, base, Hz.x(v))}
              <g class="grow-x" style:animation-delay="{Math.min(i, 20) * 50}ms" style:transform-origin="{base}px 0">
                <path {d} fill={catColor(i)}><title>{labels[i]}: {fmt(v)}</title></path>
                {#if perCategory}{@render hatch(i, d)}{/if}
              </g>
              {#if showValues && Hz.band > fs * 0.9}
                <text x={Hz.x(v) + (v < 0 ? -fs * 0.4 : fs * 0.4)} y={Hz.cy(i)} dy="0.35em" text-anchor={v < 0 ? 'end' : 'start'} class="val">{fmt(v)}</text>
              {/if}
            {/each}
          {:else if type === 'grouped_bar'}
            {@const inner = (Hz.band * 0.8) / Math.max(1, series.length)}
            {#each series as s, k (k)}
              {#each s.values as v, i (i)}
                {@const y = Hz.cy(i) - Hz.band * 0.4 + k * inner + 1}
                {@const d = rowPath(y, Math.max(1, inner - 2), base, Hz.x(v))}
                <g class="grow-x" style:animation-delay="{Math.min(i, 20) * 50 + k * 30}ms" style:transform-origin="{base}px 0">
                  <path {d} fill={color(k)}><title>{s.name}, {labels[i]}: {fmt(v)}</title></path>
                  {@render hatch(k, d)}
                </g>
                {#if showValues && inner > fs * 0.8}
                  <text x={Hz.x(v) + (v < 0 ? -fs * 0.4 : fs * 0.4)} y={y + inner / 2 - 1} dy="0.35em" text-anchor={v < 0 ? 'end' : 'start'} class="val small">{fmt(v)}</text>
                {/if}
              {/each}
            {/each}
          {:else if type === 'dumbbell'}
            {@const dot = Math.max(5, Math.min(Hz.band * 0.28, fs * 0.5))}
            {#each labels as l, i (i)}
              {@const a = Hz.x(series[0]?.values[i] ?? 0)}
              {@const b = Hz.x(series[1]?.values[i] ?? 0)}
              <g class="fade" style:animation-delay="{Math.min(i, 20) * 50}ms">
                <line x1={a} x2={b} y1={Hz.cy(i)} y2={Hz.cy(i)} stroke="var(--muted)" stroke-width={Math.max(2.5, fs * 0.2)} stroke-linecap="round" />
                <path d={markerPath(0, a, Hz.cy(i), dot)} fill={color(0)} stroke="var(--surface)" stroke-width="1.5"><title>{series[0]?.name}, {l}: {fmt(series[0]?.values[i] ?? 0)}</title></path>
                <path d={markerPath(1, b, Hz.cy(i), dot)} fill={color(1)} stroke="var(--surface)" stroke-width="1.5"><title>{series[1]?.name}, {l}: {fmt(series[1]?.values[i] ?? 0)}</title></path>
              </g>
              {#if showValues && Hz.band > fs * 0.9}
                <text x={Hz.x1 + fs * 0.6} y={Hz.cy(i)} dy="0.35em" class="val small">{dumbText(i)}</text>
              {/if}
            {/each}
          {:else}
            {#each stacked as bands, k (k)}
              {#each bands as b, i (i)}
                {@const d = rowPath(Hz.cy(i) - bh / 2, bh, Hz.x(b.y0), Hz.x(b.y1), k === series.length - 1 && type !== 'percent_bar' ? 4 : 0)}
                <g class="grow-x" style:animation-delay="{Math.min(i, 20) * 50 + k * 120}ms" style:transform-origin="{Hz.x(b.y0)}px 0">
                  <path {d} fill={color(k)} stroke="var(--surface)" stroke-width="2" paint-order="stroke"><title>{series[k].name}, {labels[i]}: {fmt(series[k].values[i])}</title></path>
                  {@render hatch(k, d)}
                </g>
              {/each}
            {/each}
            {#if type === 'percent_bar'}
              {#if showValues && bh > fs * 1.05}
                {#each stacked as bands, k (k)}
                  {#each bands as b, i (i)}
                    {@const t = pct(Math.round(b.y1 - b.y0))}
                    {#if Hz.x(b.y1) - Hz.x(b.y0) > textW(t) + fs * 0.5}
                      <text x={(Hz.x(b.y0) + Hz.x(b.y1)) / 2} y={Hz.cy(i)} dy="0.35em" text-anchor="middle" class="val small halo fade" style:animation-delay="700ms">{t}</text>
                    {/if}
                  {/each}
                {/each}
              {/if}
            {:else if showValues && Hz.band > fs * 0.9}
              {#each totals as v, i (i)}
                <text x={Hz.x(Math.max(...stacked.map((b) => b[i].y1), 0)) + fs * 0.4} y={Hz.cy(i)} dy="0.35em" class="val">{fmt(v)}</text>
              {/each}
            {/if}
          {/if}
        {:else if type === 'pie' || type === 'donut'}
          {#each R.sl as s, i (i)}
            {@const d = arcPath(R.cx, R.cy, R.r, R.inner, s.start, s.end)}
            <g class="pop" style:animation-delay="{Math.min(i, 20) * 70}ms" style:transform-origin="{R.cx}px {R.cy}px">
              <path {d} fill={color(i)} stroke="var(--surface)" stroke-width="2"><title>{labels[i]}: {fmt(s.value)} ({R.pcts[i]}%)</title></path>
              {@render hatch(i, d)}
            </g>
          {/each}
          {#if showValues}
            {#each R.sl as s, i (i)}
              {#if s.end - s.start > 0.32}
                {@const [lx, ly] = sliceLabelPoint(R.cx, R.cy, R.inner ? (R.r + R.inner) / 2 : R.r * 0.64, s)}
                <text x={lx} y={ly} dy="0.35em" text-anchor="middle" class="slice-label fade" style:animation-delay="700ms">{R.pcts[i]}%</text>
              {/if}
            {/each}
          {/if}
          {#if type === 'donut' && R.center}
            <text x={R.cx} y={R.cy} dy="0.35em" text-anchor="middle" class="center-num fade" style:font-size="{R.centerFs}px">{R.center}</text>
          {/if}
        {:else if type === 'treemap'}
          {#each tiles as tl, n (tl.i)}
            {@const d = `M${tl.x} ${tl.y}h${tl.w}v${tl.h}h${-tl.w}Z`}
            <g class="pop" style:animation-delay="{Math.min(n, 20) * 60}ms" style:transform-origin="{tl.x + tl.w / 2}px {tl.y + tl.h / 2}px">
              <path {d} fill={color(tl.i)} stroke="var(--surface)" stroke-width="2"><title>{labels[tl.i]}: {fmt(series[0]?.values[tl.i] ?? 0)} ({R.pcts[tl.i]}%)</title></path>
              {@render hatch(tl.i, d)}
            </g>
            {#if tl.w > fs * 2.5 && tl.h > fs * 1.6}
              {@const chars = Math.max(2, Math.floor((tl.w - fs * 0.6) / (fs * 0.56)))}
              <text x={tl.x + fs * 0.35} y={tl.y + fs * 1.1} class="cat halo fade" style:animation-delay="500ms">{truncate(labels[tl.i], chars)}</text>
              {#if showValues && tl.h > fs * 2.9 && tl.w > textW(fmt(series[0]?.values[tl.i] ?? 0)) + fs * 0.7}
                <text x={tl.x + fs * 0.35} y={tl.y + fs * 2.35} class="val small halo fade" style:animation-delay="600ms">{fmt(series[0]?.values[tl.i] ?? 0)}</text>
              {/if}
            {/if}
          {/each}
        {:else if type === 'heatmap'}
          {#each series as s, k (k)}
            <text x={Heat.padL + Heat.cw * (k + 0.5)} y={Heat.top - fs * 0.5} text-anchor="middle" class="cat">{truncate(s.name, Heat.colChars)}</text>
          {/each}
          {#each labels as l, i (i)}
            <text x={Heat.padL - fs * 0.5} y={Heat.top + Heat.ch * (i + 0.5)} dy="0.35em" text-anchor="end" class="cat">{truncate(l, Heat.rowChars)}</text>
            {#each series as s, k (k)}
              {@const v = s.values[i] ?? 0}
              <rect class="fade" style:animation-delay="{Math.min(i + k, 20) * 30}ms" x={Heat.padL + Heat.cw * k + 1} y={Heat.top + Heat.ch * i + 1} width={Math.max(1, Heat.cw - 2)} height={Math.max(1, Heat.ch - 2)} rx="3" fill={heatFill(v)}><title>{l}, {s.name}: {fmt(v)}</title></rect>
              {#if showValues && Heat.ch > fs * 1.1 && Heat.cw > textW(fmt(v)) + fs * 0.4}
                <text x={Heat.padL + Heat.cw * (k + 0.5)} y={Heat.top + Heat.ch * (i + 0.5)} dy="0.35em" text-anchor="middle" class="val small halo">{fmt(v)}</text>
              {/if}
            {/each}
          {/each}
          <!-- shade key: lowest to highest value -->
          <defs>
            <linearGradient id="{uid}-heat">
              <stop offset="0" stop-color={heatFill(Heat.lo)} />
              <stop offset="1" stop-color={heatFill(Heat.hi)} />
            </linearGradient>
          </defs>
          {@const kw = Math.min(W - Heat.padL, fs * 14)}
          <text x={Heat.padL - fs * 0.4} y={Heat.legendY + fs * 0.5} dy="0.35em" text-anchor="end" class="tick">{fmt(Heat.lo)}</text>
          <rect x={Heat.padL} y={Heat.legendY} width={kw} height={fs} rx="3" fill="url(#{uid}-heat)" stroke="var(--border)" />
          <text x={Heat.padL + kw + fs * 0.4} y={Heat.legendY + fs * 0.5} dy="0.35em" class="tick">{fmt(Heat.hi)}</text>
        {:else if type === 'radar'}
          <g class="grid">
            {#each Rad.rings as v, k (k)}
              <path d={linePath(Array.from({ length: Rad.n }, (_, i) => radarPoint(Rad.cx, Rad.cy, Rad.r, i, Rad.n, (v - Rad.min) / (Rad.top - Rad.min)))) + 'Z'} fill="none" />
              {#if k < Rad.rings.length - 1 && Rad.r > fs * 6}
                <text x={Rad.cx + fs * 0.25} y={Rad.cy - (Rad.r * (v - Rad.min)) / (Rad.top - Rad.min)} dy="-0.25em" class="tick small halo">{fmt(v)}</text>
              {/if}
            {/each}
            {#each labels as l, i (i)}
              {@const [ex, ey] = radarPoint(Rad.cx, Rad.cy, Rad.r, i, Rad.n, 1)}
              {@const [tx, ty] = radarPoint(Rad.cx, Rad.cy, Rad.r + fs * 0.9, i, Rad.n, 1)}
              <line x1={Rad.cx} y1={Rad.cy} x2={ex} y2={ey} />
              <text x={tx} y={ty} dy="0.35em" text-anchor={Math.abs(tx - Rad.cx) < fs ? 'middle' : tx > Rad.cx ? 'start' : 'end'} class="cat">{truncate(l, 14)}</text>
            {/each}
          </g>
          {#each series as s, k (k)}
            {@const pts = s.values.map((v, i) => radarPoint(Rad.cx, Rad.cy, Rad.r, i, Rad.n, (v - Rad.min) / (Rad.top - Rad.min)))}
            <g class="pop" style:animation-delay="{k * 150}ms" style:transform-origin="{Rad.cx}px {Rad.cy}px">
              <path d={linePath(pts) + 'Z'} fill={color(k)} fill-opacity="0.2" stroke={color(k)} stroke-width={Math.max(2, fs * 0.14)} stroke-linejoin="round" />
              {#each pts as [px, py], i (i)}
                <path d={markerPath(k, px, py, Math.max(4, fs * 0.28))} fill={color(k)} stroke="var(--surface)" stroke-width="1.5"><title>{s.name}, {labels[i]}: {fmt(s.values[i])}</title></path>
              {/each}
            </g>
          {/each}
        {:else if type === 'funnel'}
          {#each Fun.stages as s, i (i)}
            {@const bw = Math.max(2, (Fun.x1 - Fun.x0) * Math.max(0.02, s.width))}
            {@const y = i * Fun.band + fs * 0.2}
            <g class="grow-x" style:animation-delay="{i * 90}ms" style:transform-origin="{Fun.mid}px 0">
              <rect x={Fun.mid - bw / 2} {y} width={bw} height={Fun.band - 4} rx="4" fill={color(i)}><title>{labels[i]}: {fmt(s.value)}</title></rect>
              {@render hatch(i, `M${Fun.mid - bw / 2} ${y}h${bw}v${Fun.band - 4}h${-bw}Z`)}
            </g>
            <text x={Fun.x0 - fs * 0.5} y={y + (Fun.band - 4) / 2} dy="0.35em" text-anchor="end" class="cat">{truncate(labels[i], Fun.chars)}</text>
            {#if showValues}
              <text x={Fun.x1 + fs * 0.5} y={y + (Fun.band - 4) / 2} dy="0.35em" class="val">{fmt(s.value)}{#if i > 0}<tspan class="muted">{nbsp}· {Math.round(s.ofFirst * 100)}%</tspan>{/if}</text>
            {/if}
          {/each}
        {:else if type === 'gauge'}
          {#if G.hasRing}
            <path d={arcPath(G.cx, G.cy, G.r, G.r - G.thick, G.start, G.start + G.span)} fill="var(--surface-3, var(--border))" />
            {#if G.frac > 0}
              <path class="pop" style:transform-origin="{G.cx}px {G.cy}px" d={arcPath(G.cx, G.cy, G.r, G.r - G.thick, G.start, G.start + G.span * G.frac)} fill={color(0)} />
            {/if}
            <text x={G.cx - G.r * 0.62} y={G.cy + G.r * 0.71 + fs * 1.1} text-anchor="middle" class="tick">{fmt(G.min)}</text>
            <text x={G.cx + G.r * 0.62} y={G.cy + G.r * 0.71 + fs * 1.1} text-anchor="middle" class="tick">{fmt(G.max)}</text>
          {/if}
          <text x={G.cx} y={G.cy} dy="0.3em" text-anchor="middle" class="kpi fade" style:font-size="{Math.min(G.r * 0.55, fs * (G.hasRing ? 3.4 : 5))}px">{fmt(G.v)}</text>
          <text x={G.cx} y={G.cy + Math.min(G.r * 0.55, fs * 3.4) * 0.75 + fs * 0.4} text-anchor="middle" class="cat">{labels[0]}</text>
          {#if G.hasRing}
            <text x={G.cx} y={G.cy + Math.min(G.r * 0.55, fs * 3.4) * 0.75 + fs * 1.7} text-anchor="middle" class="tick">{ta('chart.ofTarget', { pct: Math.round(G.frac * 100), target: fmt(G.max) })}</text>
          {/if}
        {/if}
      </svg>
    </div>
    {#if showLegend}
      <ul class="legend" aria-hidden="true">
        {#each legendItems as it (it.i)}
          <li>
            <svg class="sw" viewBox="0 0 20 20" aria-hidden="true">
              {#if markers}
                <path d={markerPath(it.i, 10, 10, 7)} fill={color(it.i)} />
              {:else}
                <rect x="1" y="1" width="18" height="18" rx="4" fill={color(it.i)} />
                {#if hatched(it.i)}<rect x="1" y="1" width="18" height="18" rx="4" fill="url(#{uid}-hatch)" />{/if}
              {/if}
            </svg>
            <span class="lname">{it.name}</span>
            {#if it.extra}<strong class="lextra">{it.extra}</strong>{/if}
          </li>
        {/each}
      </ul>
    {/if}
    </div>
    <table class="sr-only">
      <caption>{chart.title || ta('chart.a11y.table')} ({ta('chart.type.' + type)})</caption>
      <thead><tr><th scope="col">{ta('chart.label')}</th>{#each chart.series as s, k (k)}<th scope="col">{s.name}</th>{/each}</tr></thead>
      <tbody>
        {#each labels as l, i (i)}<tr><th scope="row">{l}</th>{#each chart.series as s, k (k)}<td>{fmt(s.values[i] ?? 0)}</td>{/each}</tr>{/each}
      </tbody>
    </table>
    {#if type === 'histogram'}
      <table class="sr-only">
        <caption>{ta('chart.type.histogram')}: {chart.series[0]?.name}</caption>
        <thead><tr><th scope="col">{chart.series[0]?.name}</th><th scope="col">{ta('spread.count')}</th></tr></thead>
        <tbody>{#each bins as b, i (i)}<tr><th scope="row">{cats[i]}</th><td>{b.count}</td></tr>{/each}</tbody>
      </table>
    {:else if type === 'box_plot'}
      <table class="sr-only">
        <caption>{ta('chart.type.box_plot')}</caption>
        <thead>
          <tr>
            <th scope="col">{ta('chart.series')}</th>
            <th scope="col">{ta('spread.nLong')}</th>
            <th scope="col">{ta('spread.min')}</th>
            <th scope="col">{ta('spread.q1Long')}</th>
            <th scope="col">{ta('spread.median')}</th>
            <th scope="col">{ta('spread.q3Long')}</th>
            <th scope="col">{ta('spread.max')}</th>
            <th scope="col">{ta('spread.mean')}</th>
          </tr>
        </thead>
        <tbody>
          {#each boxes as g, k (k)}
            <tr><th scope="row">{g.name}</th>{#if g.stats}<td>{g.stats.n}</td>{#each [g.stats.min, g.stats.q1, g.stats.median, g.stats.q3, g.stats.max, g.stats.mean] as v, j (j)}<td>{fmt(v)}</td>{/each}{:else}<td colspan="7">–</td>{/if}</tr>
          {/each}
        </tbody>
      </table>
    {/if}
  {/if}
</figure>

<style>
  .dchart { margin: 0; width: 100%; height: 100%; min-height: 0; display: flex; flex-direction: column; gap: 0.4em; font-variant-numeric: tabular-nums; }
  .dchart.lg { font-size: var(--stage-fs, clamp(1rem, 2.1vw, 2.2rem)); }
  .dchart.sm { font-size: 0.9rem; }
  .ctitle { font-weight: 750; font-size: 1.05em; color: var(--text); }
  .cbody { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 0.4em; }
  .cbody.side { flex-direction: row; align-items: center; gap: 1.2em; }
  .cbody.side .plot { align-self: stretch; }
  .cbody.side .legend { flex: 0 1 45%; flex-direction: column; flex-wrap: nowrap; font-size: 0.95em; gap: 0.5em; }
  .plot { flex: 1; min-height: 8em; min-width: 0; position: relative; overflow: hidden; }
  .sm .plot { min-height: 12em; }
  .plot svg { position: absolute; inset: 0; width: 100%; height: 100%; overflow: visible; font-family: var(--font); }
  .grid line, .grid path { stroke: var(--border); stroke-width: 1; }
  .grid line.zero { stroke: var(--muted); stroke-width: 1.5; }
  .tick { fill: var(--muted); font-size: 0.82em; font-weight: 600; }
  .tick.small { font-size: 0.7em; }
  .axis-title { fill: var(--muted); font-size: 0.85em; font-weight: 700; }
  .cat { fill: var(--text); font-size: 0.9em; font-weight: 650; }
  .val { fill: var(--text); font-size: 0.95em; font-weight: 800; }
  .val.small { font-size: 0.78em; }
  .halo { paint-order: stroke; stroke: var(--surface); stroke-width: 4px; stroke-linejoin: round; }
  .val .muted { fill: var(--muted); font-weight: 650; }
  .slice-label { fill: #fff; font-weight: 850; font-size: 0.95em; paint-order: stroke; stroke: rgb(0 0 0 / 0.45); stroke-width: 3px; stroke-linejoin: round; }
  .center-num, .kpi { fill: var(--text); font-weight: 850; letter-spacing: -0.02em; }
  .ink { stroke: var(--text); }
  .box { stroke: var(--text); stroke-width: 1.5; }
  .mean { fill: var(--surface); stroke: var(--text); stroke-width: 1.5; }
  .connector { stroke: var(--muted); stroke-width: 1.5; stroke-dasharray: 4 3; }
  .legend { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: 0.3em 1.2em; font-size: 0.85em; font-weight: 650; color: var(--text); }
  .legend li { display: flex; align-items: center; gap: 0.4em; min-width: 0; }
  .sw { width: 1em; height: 1em; flex: none; }
  .lname { overflow-wrap: anywhere; }
  .lextra { color: var(--muted); font-weight: 700; }
  .tablewrap { flex: 1; min-height: 0; overflow: auto; }
  .dtable { width: 100%; border-collapse: collapse; font-size: 0.95em; }
  .dtable th, .dtable td { padding: 0.35em 0.7em; border-bottom: 1px solid var(--border); text-align: end; }
  .dtable th[scope='row'], .dtable thead th:first-child { text-align: start; }
  .dtable thead th { color: var(--muted); font-weight: 750; border-bottom: 2px solid var(--border); }
  .dtable tbody th { font-weight: 700; }
  .dtable td { font-weight: 650; }
  .dtable tbody tr:nth-child(even) { background: color-mix(in srgb, var(--surface) 60%, transparent); }

  .grow-y { animation: growY 0.8s var(--ease, ease-out) both; }
  .grow-x { animation: growX 0.8s var(--ease, ease-out) both; }
  .pop { animation: chartPop 0.6s var(--ease, ease-out) both; }
  .fade { animation: chartFade 0.6s ease-out both; }
  .draw { stroke-dasharray: 1; stroke-dashoffset: 1; animation: chartDraw 1.1s var(--ease, ease-out) forwards; }
  @keyframes growY { from { transform: scaleY(0); } to { transform: scaleY(1); } }
  @keyframes growX { from { transform: scaleX(0); } to { transform: scaleX(1); } }
  @keyframes chartPop { from { transform: scale(0.4); opacity: 0; } to { transform: scale(1); opacity: 1; } }
  @keyframes chartFade { from { opacity: 0; } to { opacity: 1; } }
  @keyframes chartDraw { to { stroke-dashoffset: 0; } }
  @media (prefers-reduced-motion: reduce) {
    .grow-y, .grow-x, .pop, .fade, .draw { animation: none; }
    .draw { stroke-dashoffset: 0; }
  }
  @media (forced-colors: active) {
    .plot path, .plot rect { forced-color-adjust: none; }
  }
</style>
