<script lang="ts">
  // Editor panel for a content slide's data chart: type picker, a small
  // spreadsheet-like grid, CSV/TSV paste and display options.
  import type { DataChart, Slide } from '../lib/types';
  import {
    addRow,
    addSeries,
    changeChartType,
    chartLimits,
    chartProblems,
    dataChartTypes,
    parseNumber,
    removeRow,
    removeSeries,
    sampleChart,
    tableFromPaste,
    toTSV,
    usesAllSeries,
    type DataChartType,
  } from '../lib/datachart';
  import { t } from '../state/i18n.svelte';
  import { toast } from '../state/app.svelte';
  import Icon from './Icon.svelte';

  let { slide = $bindable(), onchange }: { slide: Slide; onchange: () => void } = $props();

  const tr = (k: string) => t(k);
  const c = $derived(slide.data_chart);
  let drafts = $state<Record<string, string>>({});
  let pasteText = $state('');
  let pickerOpen = $state(false);

  function add(type: DataChartType) {
    slide.data_chart = sampleChart(type, tr);
    pickerOpen = false;
    drafts = {};
    onchange();
  }
  function setType(type: DataChartType) {
    if (!slide.data_chart) return add(type);
    slide.data_chart = changeChartType($state.snapshot(slide.data_chart) as DataChart, type, tr);
    onchange();
  }
  function remove() {
    slide.data_chart = undefined;
    drafts = {};
    onchange();
  }

  const cell = (r: number, col: number) => `dc-${slide.id}-${r}-${col}`;
  function focusCell(r: number, col: number) {
    queueMicrotask(() => (document.getElementById(cell(r, col)) as HTMLInputElement | null)?.select());
  }

  function setValue(r: number, k: number, text: string) {
    if (!slide.data_chart) return;
    const key = `${r}:${k}`;
    drafts[key] = text;
    const v = text.trim() === '' ? 0 : parseNumber(text);
    if (v === null || Math.abs(v) > chartLimits.value) return;
    slide.data_chart.series[k].values[r] = v;
    onchange();
  }

  function gridKey(e: KeyboardEvent, r: number, col: number) {
    if (!slide.data_chart) return;
    const rows = slide.data_chart.labels.length;
    if (e.key === 'Enter' || (e.key === 'ArrowDown' && !e.altKey)) {
      e.preventDefault();
      if (r === rows - 1 && e.key === 'Enter') {
        if (addRow(slide.data_chart, `${t('chart.row')} ${rows + 1}`)) onchange();
        else return;
      }
      focusCell(Math.min(r + 1, slide.data_chart.labels.length - 1), col);
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      focusCell(Math.max(0, r - 1), col);
    }
  }

  function applyPaste(text: string): boolean {
    const p = tableFromPaste(text, (i) => `${t('chart.series')} ${i + 1}`, (i) => `${t('chart.row')} ${i + 1}`);
    if (!p) {
      toast(t('chart.pasteEmpty'), 'error');
      return false;
    }
    const type = (slide.data_chart?.type ?? 'column') as DataChartType;
    const next: DataChart = { ...($state.snapshot(slide.data_chart) as DataChart | undefined), type, labels: p.labels, series: p.series };
    slide.data_chart = changeChartType(next, type, tr);
    drafts = {};
    onchange();
    toast(p.truncated ? t('chart.truncated') : t('chart.pasted', { rows: p.labels.length, series: p.series.length }));
    return true;
  }

  function onGridPaste(e: ClipboardEvent) {
    const text = e.clipboardData?.getData('text/plain') ?? '';
    if (!/[\t\n]/.test(text.trim())) return; // a single value: normal paste into the cell
    e.preventDefault();
    applyPaste(text);
  }

  async function copy() {
    if (!slide.data_chart) return;
    try {
      await navigator.clipboard.writeText(toTSV($state.snapshot(slide.data_chart) as DataChart));
      toast(t('chart.copied'));
    } catch {
      toast(t('common.error'), 'error');
    }
  }

  function optNumber(e: Event): number | undefined {
    const raw = (e.currentTarget as HTMLInputElement).value;
    if (raw.trim() === '') return undefined;
    const v = parseNumber(raw);
    return v === null ? undefined : v;
  }

  const axisTypes = ['column', 'bar', 'grouped_column', 'grouped_bar', 'stacked_column', 'stacked_bar', 'lollipop', 'dumbbell', 'line', 'area', 'stacked_area', 'scatter', 'bubble', 'radar', 'waterfall', 'box_plot'];
  /** Types with their own explanation of what the series mean. */
  const hints: Record<string, string> = {
    scatter: 'chart.scatterHint',
    gauge: 'chart.gaugeHint',
    waterfall: 'chart.waterfallHint',
    percent_bar: 'chart.percentHint',
    dumbbell: 'chart.dumbbellHint',
    bubble: 'chart.bubbleHint',
    heatmap: 'chart.heatmapHint',
    treemap: 'chart.treemapHint',
    histogram: 'chart.histogramHint',
    box_plot: 'chart.boxPlotHint',
  };
  const problems = $derived(c ? chartProblems(c) : []);
</script>

{#snippet typeIcon(ty: string)}
  <svg viewBox="0 0 32 24" width="32" height="24" aria-hidden="true" class="ticon-svg">
    {#if ty === 'column'}
      <rect x="4" y="12" width="6" height="10" rx="1" class="a" /><rect x="13" y="5" width="6" height="17" rx="1" class="b" /><rect x="22" y="9" width="6" height="13" rx="1" class="c" />
    {:else if ty === 'bar'}
      <rect x="3" y="3" width="18" height="5" rx="1" class="a" /><rect x="3" y="10" width="26" height="5" rx="1" class="b" /><rect x="3" y="17" width="12" height="5" rx="1" class="c" />
    {:else if ty === 'grouped_column'}
      <rect x="3" y="10" width="4" height="12" class="a" /><rect x="8" y="6" width="4" height="16" class="b" /><rect x="17" y="13" width="4" height="9" class="a" /><rect x="22" y="4" width="4" height="18" class="b" />
    {:else if ty === 'stacked_column'}
      <rect x="4" y="12" width="7" height="10" class="a" /><rect x="4" y="6" width="7" height="6" class="b" /><rect x="18" y="9" width="7" height="13" class="a" /><rect x="18" y="2" width="7" height="7" class="b" />
    {:else if ty === 'stacked_bar'}
      <rect x="3" y="4" width="14" height="6" class="a" /><rect x="17" y="4" width="8" height="6" class="b" /><rect x="3" y="14" width="9" height="6" class="a" /><rect x="12" y="14" width="16" height="6" class="b" />
    {:else if ty === 'line'}
      <polyline points="3,19 10,11 17,14 29,4" class="ln" /><circle cx="10" cy="11" r="2" class="b" /><circle cx="17" cy="14" r="2" class="b" />
    {:else if ty === 'area'}
      <path d="M3 20L10 10L17 14L29 5V22H3Z" class="a soft" /><polyline points="3,20 10,10 17,14 29,5" class="ln" />
    {:else if ty === 'stacked_area'}
      <path d="M3 22V14L12 9L20 12L29 6V22Z" class="b soft" /><path d="M3 22V18L12 15L20 17L29 13V22Z" class="a" />
    {:else if ty === 'pie'}
      <circle cx="16" cy="12" r="10" class="b" /><path d="M16 12V2A10 10 0 0 1 25.5 15Z" class="a" />
    {:else if ty === 'donut'}
      <circle cx="16" cy="12" r="8" class="ring b" /><path d="M16 4A8 8 0 0 1 23.6 14.5" class="ring a" />
    {:else if ty === 'scatter'}
      <circle cx="6" cy="18" r="2" class="a" /><circle cx="11" cy="14" r="2" class="b" /><circle cx="16" cy="15" r="2" class="a" /><circle cx="21" cy="8" r="2" class="b" /><circle cx="26" cy="5" r="2" class="a" />
    {:else if ty === 'radar'}
      <polygon points="16,2 26,9 22,21 10,21 6,9" class="grid" /><polygon points="16,6 23,10 19,18 12,17 9,10" class="a soft" />
    {:else if ty === 'funnel'}
      <rect x="3" y="2" width="26" height="5" rx="1" class="a" /><rect x="7" y="9" width="18" height="5" rx="1" class="b" /><rect x="11" y="16" width="10" height="5" rx="1" class="c" />
    {:else if ty === 'gauge'}
      <path d="M6 18A10 10 0 1 1 26 18" class="ring grid" /><path d="M6 18A10 10 0 0 1 21 5" class="ring a" />
    {:else if ty === 'waterfall'}
      <rect x="3" y="8" width="5" height="14" class="a" /><rect x="10" y="3" width="5" height="5" class="up" /><rect x="17" y="3" width="5" height="8" class="down" /><rect x="24" y="11" width="5" height="11" class="a" />
    {:else if ty === 'grouped_bar'}
      <rect x="3" y="2" width="16" height="4" class="a" /><rect x="3" y="6" width="22" height="4" class="b" /><rect x="3" y="13" width="24" height="4" class="a" /><rect x="3" y="17" width="12" height="4" class="b" />
    {:else if ty === 'percent_bar'}
      <rect x="3" y="3" width="17" height="6" class="a" /><rect x="20" y="3" width="9" height="6" class="b" /><rect x="3" y="14" width="10" height="6" class="a" /><rect x="13" y="14" width="16" height="6" class="b" />
    {:else if ty === 'lollipop'}
      <line x1="7" y1="22" x2="7" y2="11" class="ln" /><circle cx="7" cy="10" r="3" class="a" /><line x1="16" y1="22" x2="16" y2="5" class="ln" /><circle cx="16" cy="5" r="3" class="a" /><line x1="25" y1="22" x2="25" y2="14" class="ln" /><circle cx="25" cy="13" r="3" class="a" />
    {:else if ty === 'dumbbell'}
      <line x1="7" y1="5" x2="22" y2="5" class="ln" /><circle cx="7" cy="5" r="2.5" class="a" /><circle cx="22" cy="5" r="2.5" class="b" /><line x1="12" y1="12" x2="27" y2="12" class="ln" /><circle cx="12" cy="12" r="2.5" class="a" /><circle cx="27" cy="12" r="2.5" class="b" /><line x1="5" y1="19" x2="15" y2="19" class="ln" /><circle cx="5" cy="19" r="2.5" class="a" /><circle cx="15" cy="19" r="2.5" class="b" />
    {:else if ty === 'bubble'}
      <circle cx="8" cy="16" r="3" class="a soft" /><circle cx="17" cy="10" r="6" class="b soft" /><circle cx="26" cy="6" r="4" class="a soft" />
    {:else if ty === 'heatmap'}
      <rect x="3" y="3" width="8" height="6" class="a soft" /><rect x="12" y="3" width="8" height="6" class="a" /><rect x="21" y="3" width="8" height="6" class="a soft" /><rect x="3" y="10" width="8" height="6" class="a" /><rect x="12" y="10" width="8" height="6" class="a soft" /><rect x="21" y="10" width="8" height="6" class="a" /><rect x="3" y="17" width="8" height="5" class="a soft" /><rect x="12" y="17" width="8" height="5" class="a" /><rect x="21" y="17" width="8" height="5" class="a soft" />
    {:else if ty === 'treemap'}
      <rect x="3" y="2" width="15" height="20" class="a" /><rect x="19" y="2" width="10" height="11" class="b" /><rect x="19" y="14" width="5" height="8" class="c" /><rect x="25" y="14" width="4" height="8" class="a soft" />
    {:else if ty === 'histogram'}
      <rect x="3" y="16" width="5" height="6" class="a" /><rect x="8" y="9" width="5" height="13" class="a" /><rect x="13" y="4" width="5" height="18" class="a" /><rect x="18" y="8" width="5" height="14" class="a" /><rect x="23" y="15" width="5" height="7" class="a" />
    {:else if ty === 'box_plot'}
      <line x1="10" y1="2" x2="10" y2="22" class="ln" /><rect x="6" y="7" width="8" height="10" class="a" /><line x1="6" y1="12" x2="14" y2="12" class="ln" /><line x1="23" y1="4" x2="23" y2="20" class="ln" /><rect x="19" y="8" width="8" height="7" class="b" /><line x1="19" y1="11" x2="27" y2="11" class="ln" />
    {:else}
      <rect x="3" y="3" width="26" height="18" rx="2" class="grid" /><line x1="3" y1="9" x2="29" y2="9" class="ln thin" /><line x1="3" y1="15" x2="29" y2="15" class="ln thin" /><line x1="12" y1="3" x2="12" y2="21" class="ln thin" />
    {/if}
  </svg>
{/snippet}

{#snippet picker(current: string | undefined)}
  <div class="types" role="radiogroup" aria-label={t('chart.type')}>
    {#each dataChartTypes as ty (ty)}
      <button type="button" role="radio" aria-checked={current === ty} class="tbtn" class:on={current === ty} onclick={() => setType(ty)} title={t('chart.type.' + ty)}>
        {@render typeIcon(ty)}
        <span>{t('chart.type.' + ty)}</span>
      </button>
    {/each}
  </div>
{/snippet}

<section class="dce" aria-labelledby="dce-h-{slide.id}">
  <h3 id="dce-h-{slide.id}" class="dce-h"><Icon name="bars" size={16} />{t('chart.section')}</h3>
  {#if !c}
    <p class="hint">{t('chart.addHint')}</p>
    {#if pickerOpen}
      {@render picker(undefined)}
    {:else}
      <button type="button" class="btn sm" onclick={() => (pickerOpen = true)}><Icon name="plus" size={16} />{t('chart.add')}</button>
    {/if}
  {:else}
    {@render picker(c.type)}
    <div class="grid2">
      <label class="field"><span>{t('chart.title')}</span><input bind:value={c.title} oninput={onchange} maxlength="200" /></label>
      <label class="field"><span>{t('chart.unit')}</span><input bind:value={c.unit} oninput={onchange} maxlength="16" placeholder={t('chart.unitHint')} /></label>
    </div>

    {#if hints[c.type]}<p class="hint">{t(hints[c.type])}</p>{/if}
    {#if !usesAllSeries(c.type) && !(c.type in hints) && c.series.length > 1}<p class="hint">{t('chart.firstSeriesOnly')}</p>{/if}

    <div class="gridwrap">
      <table class="dgrid" onpaste={onGridPaste}>
        <caption class="sr-only">{t('chart.data')}</caption>
        <thead>
          <tr>
            <th scope="col"><span class="sr-only">{t('chart.label')}</span></th>
            {#each c.series as s, k (k)}
              <th scope="col">
                <div class="sh">
                  <span class="dot" style:background="var(--chart-{(k % 6) + 1})"></span>
                  <input aria-label="{t('chart.series')} {k + 1}" bind:value={s.name} oninput={onchange} maxlength="80" />
                  {#if c.series.length > 1}
                    <button type="button" class="btn sm ghost icon" aria-label={t('chart.removeSeries', { name: s.name })} onclick={() => { if (c && removeSeries(c, k)) { drafts = {}; onchange(); } }}><Icon name="x" size={14} /></button>
                  {/if}
                </div>
              </th>
            {/each}
            <td class="act"></td>
          </tr>
        </thead>
        <tbody>
          {#each c.labels as _, r (r)}
            <tr>
              <th scope="row"><input id={cell(r, 0)} aria-label="{t('chart.label')} {r + 1}" bind:value={c.labels[r]} oninput={onchange} onkeydown={(e) => gridKey(e, r, 0)} maxlength="80" /></th>
              {#each c.series as s, k (k)}
                <td>
                  <input
                    id={cell(r, k + 1)}
                    class="num"
                    inputmode="decimal"
                    aria-label={t('chart.cell', { label: c.labels[r], series: s.name })}
                    value={drafts[`${r}:${k}`] ?? String(s.values[r] ?? 0)}
                    oninput={(e) => setValue(r, k, (e.currentTarget as HTMLInputElement).value)}
                    onblur={() => delete drafts[`${r}:${k}`]}
                    onkeydown={(e) => gridKey(e, r, k + 1)}
                    aria-invalid={drafts[`${r}:${k}`] !== undefined && drafts[`${r}:${k}`].trim() !== '' && parseNumber(drafts[`${r}:${k}`]) === null}
                  />
                </td>
              {/each}
              <td class="act">
                {#if c.labels.length > 1}
                  <button type="button" class="btn sm ghost icon" aria-label={t('chart.removeRow', { n: r + 1 })} onclick={() => { if (c && removeRow(c, r)) { drafts = {}; onchange(); } }}><Icon name="x" size={14} /></button>
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <div class="row gridbar">
      <button type="button" class="btn sm" disabled={c.labels.length >= chartLimits.labels} onclick={() => { if (c && addRow(c, `${t('chart.row')} ${c.labels.length + 1}`)) { onchange(); focusCell(c.labels.length - 1, 0); } }}><Icon name="plus" size={16} />{t('chart.addRow')}</button>
      <button type="button" class="btn sm" disabled={c.series.length >= chartLimits.series} onclick={() => { if (c && addSeries(c, `${t('chart.series')} ${c.series.length + 1}`)) { onchange(); queueMicrotask(() => document.querySelector<HTMLInputElement>(`#dce-h-${slide.id} ~ .gridwrap thead th:nth-child(${c!.series.length + 1}) input`)?.select()); } }}><Icon name="plus" size={16} />{t('chart.addSeries')}</button>
      <button type="button" class="btn sm ghost" onclick={copy}><Icon name="copy" size={16} />{t('chart.copy')}</button>
    </div>
    <p class="hint">{t('chart.gridHint')}</p>

    <details class="paste">
      <summary>{t('chart.paste')}</summary>
      <p class="hint">{t('chart.pasteHint')}</p>
      <label class="sr-only" for="dce-paste-{slide.id}">{t('chart.paste')}</label>
      <textarea id="dce-paste-{slide.id}" rows="4" bind:value={pasteText} placeholder={'\tSales\tCosts\nQ1\t12,5\t8\nQ2\t19\t11'}></textarea>
      <button type="button" class="btn sm" disabled={!pasteText.trim()} onclick={() => { if (applyPaste(pasteText)) pasteText = ''; }}>{t('chart.pasteApply')}</button>
    </details>

    {#if axisTypes.includes(c.type) || c.type === 'gauge'}
      <div class="grid2">
        <label class="field"><span>{c.type === 'gauge' ? t('chart.gaugeMin') : t('chart.yMin')}</span>
          <input inputmode="decimal" value={c.y_min ?? ''} placeholder={t('chart.auto')} onchange={(e) => { if (c) { c.y_min = optNumber(e); onchange(); } }} />
        </label>
        <label class="field"><span>{c.type === 'gauge' ? t('chart.gaugeTarget') : t('chart.yMax')}</span>
          <input inputmode="decimal" value={c.y_max ?? ''} placeholder={t('chart.auto')} onchange={(e) => { if (c) { c.y_max = optNumber(e); onchange(); } }} />
        </label>
      </div>
    {/if}
    {#if c.type !== 'table'}
      <label class="check"><input type="checkbox" bind:checked={c.hide_values} onchange={onchange} />{t('chart.hideValues')}</label>
      <label class="check"><input type="checkbox" bind:checked={c.hide_legend} onchange={onchange} />{t('chart.hideLegend')}</label>
    {/if}
    {#if problems.length}<ul class="problems" role="status">{#each problems as p (p)}<li>{t(p)}</li>{/each}</ul>{/if}
    <button type="button" class="btn sm danger" onclick={remove}><Icon name="trash" size={16} />{t('chart.remove')}</button>
  {/if}
</section>

<style>
  .dce { border-top: 1px solid var(--border); border-bottom: 1px solid var(--border); padding: 0.8rem 0; margin: 0.4rem 0 1rem; display: grid; gap: 0.6rem; }
  .dce-h { display: flex; align-items: center; gap: 0.4rem; font-size: 0.95rem; margin: 0; }
  .hint { font-size: 0.8rem; color: var(--muted); margin: 0; }
  .types { display: grid; grid-template-columns: repeat(auto-fill, minmax(76px, 1fr)); gap: 0.35rem; }
  .tbtn { display: grid; justify-items: center; gap: 0.2rem; padding: 0.4rem 0.2rem; border: 1.5px solid var(--border); border-radius: var(--radius-sm); background: var(--surface); color: var(--text); font: inherit; font-size: 0.7rem; font-weight: 650; cursor: pointer; line-height: 1.15; text-align: center; }
  .tbtn:hover, .tbtn:focus-visible { border-color: var(--primary); }
  .tbtn.on { border-color: var(--primary); background: var(--primary-soft); box-shadow: 0 0 0 2px var(--primary-soft); }
  .ticon-svg .a { fill: var(--chart-1); }
  .ticon-svg .b { fill: var(--chart-2); }
  .ticon-svg .c { fill: var(--chart-3); }
  .ticon-svg .soft { opacity: 0.55; }
  .ticon-svg .up { fill: var(--success); }
  .ticon-svg .down { fill: var(--danger); }
  .ticon-svg .ln { fill: none; stroke: var(--chart-1); stroke-width: 2.2; stroke-linejoin: round; stroke-linecap: round; }
  .ticon-svg .ln.thin { stroke: var(--border); stroke-width: 1.2; }
  .ticon-svg .grid { fill: none; stroke: var(--border); stroke-width: 1.5; }
  .ticon-svg .ring { fill: none; stroke-width: 4; }
  .ticon-svg .ring.a { stroke: var(--chart-1); }
  .ticon-svg .ring.b { stroke: var(--chart-2); }
  .ticon-svg .ring.grid { stroke: var(--border); }
  .gridwrap { overflow: auto; max-height: 360px; border: 1px solid var(--border); border-radius: var(--radius-sm); }
  .dgrid { border-collapse: collapse; width: 100%; font-size: 0.85rem; }
  .dgrid th, .dgrid td { padding: 2px; border-bottom: 1px solid var(--border); }
  .dgrid thead th { position: sticky; top: 0; background: var(--surface); z-index: 1; }
  .dgrid input { width: 100%; min-width: 4.5rem; min-height: 32px; padding: 0.2rem 0.4rem; font-size: 0.85rem; }
  .dgrid th[scope='row'] input { min-width: 6rem; font-weight: 650; }
  .dgrid input.num { text-align: end; font-variant-numeric: tabular-nums; }
  .dgrid input[aria-invalid='true'] { border-color: var(--danger); }
  .sh { display: flex; align-items: center; gap: 2px; }
  .sh input { font-weight: 700; }
  .dot { width: 10px; height: 10px; border-radius: 50%; flex: none; }
  .act { width: 32px; text-align: center; }
  .gridbar { gap: 0.4rem; }
  .paste summary { cursor: pointer; font-weight: 650; font-size: 0.9rem; }
  .paste { display: grid; gap: 0.4rem; }
  .paste[open] { padding-bottom: 0.2rem; }
  .paste textarea { font-family: var(--font-mono); font-size: 0.8rem; width: 100%; margin: 0.4rem 0; }
  .grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 0 0.7rem; }
  .problems { color: var(--danger); font-weight: 600; font-size: 0.9rem; padding-left: 1.1rem; margin: 0; }
</style>
