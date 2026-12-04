<script lang="ts">
  // "Break down by…": answers to one question split by the answer to a
  // single-choice question. The server joins answers per participant and
  // merges small groups into "Other (small groups)"; this view only renders
  // what it is sent. Compact mode (presenter console) drops the chart and
  // the session picker and can put a snapshot on the big screen.
  import { api } from '../lib/api';
  import {
    breakdownExportURL,
    breakdownURL,
    sessionName,
    cellText,
    defaultSpec,
    groupedBars,
    mergedNames,
    rowLabel,
    validSpec,
    type Breakdown,
    type BreakdownOptions,
    type BreakdownRow,
    type BreakdownSpec,
    type Measure,
  } from '../lib/breakdown';
  import { formatNumber, formatPercent } from '../lib/format';
  import { errorText, toast } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';
  import MoreFormats from './MoreFormats.svelte';
  import { extraFormats, type TableFormat } from '../lib/exportformats';

  let {
    id,
    compact = false,
    onScreen = false,
    onchange,
  }: { id: string; compact?: boolean; onScreen?: boolean; onchange?: () => void } = $props();

  const uid = 'bd-' + Math.random().toString(36).slice(2, 9);
  let opts = $state<BreakdownOptions | null>(null);
  let spec = $state<BreakdownSpec>({ source: '', target: '' });
  let session = $state('');
  let measure = $state<Measure>('row');
  let bd = $state<Breakdown | null>(null);
  let error = $state('');
  let loading = $state(false);
  let busy = $state(false);
  let tick = $state(0);

  export async function reload() {
    try {
      const o = await api.get<BreakdownOptions>(`/api/v1/presentations/${encodeURIComponent(id)}/breakdown/options`);
      if (!o.sources.some((s) => s.slide_id === spec.source) || !o.targets.some((s) => s.slide_id === spec.target)) {
        spec = defaultSpec(o) ?? { source: '', target: '' };
      }
      if (session && !o.sessions.some((s) => s.id === session)) session = '';
      opts = o;
    } catch (e) {
      error = errorText(e, t('common.error'));
    }
  }
  reload();

  let target = $derived(opts?.targets.find((x) => x.slide_id === spec.target));
  let targets = $derived(opts?.targets.filter((x) => x.slide_id !== spec.source) ?? []);

  $effect(() => {
    // Statements belong to the chosen target.
    const st = target?.statements;
    if (st?.length && !st.some((s) => s.id === spec.statement)) spec.statement = st[0].id;
    if (!st?.length && spec.statement) spec.statement = undefined;
  });

  $effect(() => {
    const s = { ...spec };
    const sess = session;
    void tick;
    if (!opts || !validSpec(s)) {
      bd = null;
      return;
    }
    loading = true;
    error = '';
    api.get<Breakdown>(breakdownURL(id, s, sess)).then(
      (b) => {
        bd = b;
        loading = false;
      },
      (e) => {
        bd = null;
        loading = false;
        error = errorText(e, t('common.error'));
      },
    );
  });

  function pickSource(v: string) {
    spec.source = v;
    if (spec.target === v) spec.target = opts?.targets.find((x) => x.slide_id !== v)?.slide_id ?? '';
  }

  const tx = () => ({ noAnswer: t('breakdown.noAnswer'), other: t('breakdown.other'), total: t('breakdown.total') });
  let rows = $derived(bd ? [...bd.rows, bd.total] : []);
  let chartRows = $derived(bd ? bd.rows : []);
  const W = 640;
  const H = 200;
  let chart = $derived(bd ? groupedBars(chartRows, bd.columns.length, W, H) : null);
  const fallback = ['#2563EB', '#DC2626', '#059669', '#D97706', '#7C3AED', '#DB2777'];
  const color = (i: number) => `var(--chart-${(i % 6) + 1}, ${fallback[i % 6]})`;
  const short = (s: string) => (s.length > 14 ? s.slice(0, 13) + '…' : s);
  const num = (v: number | undefined, d = 1) => (v === undefined || v === null ? '–' : formatNumber(v, lang(), d));
  const merged = (r: BreakdownRow) => (r.kind === 'other' ? mergedNames(r, t('breakdown.noAnswer')) : '');

  async function screen(show: boolean) {
    busy = true;
    try {
      const path = `/api/v1/presentations/${encodeURIComponent(id)}/live/breakdown`;
      if (show) await api.post(path, { ...spec });
      else await api.del(path);
      toast(show ? t('breakdown.shown') : t('breakdown.hidden'));
      onchange?.();
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    } finally {
      busy = false;
    }
  }
</script>

<section class="bd card" class:compact aria-labelledby={uid} aria-busy={loading}>
  <h2 id={uid}><Icon name="bars" size={compact ? 18 : 22} /> {t('breakdown.title')}</h2>
  {#if !compact}<p class="hint">{t('breakdown.intro')}</p>{/if}
  {#if !opts}
    {#if error}<p class="error-text" role="alert">{error}</p>{:else}<span class="spinner" aria-hidden="true"></span>{/if}
  {:else if !opts.sources.length || opts.targets.length < 2}
    <p class="muted">{t('breakdown.none')}</p>
  {:else}
    <p class="hint privacy"><Icon name="shield" size={16} /> {t('breakdown.privacy', { min: opts.min_group })}</p>
    <div class="controls">
      <label class="field">
        <span>{t('breakdown.by')}</span>
        <select value={spec.source} onchange={(e) => pickSource((e.currentTarget as HTMLSelectElement).value)}>
          {#each opts.sources as q (q.slide_id)}<option value={q.slide_id}>{q.number}. {q.title}</option>{/each}
        </select>
      </label>
      <label class="field">
        <span>{t('breakdown.question')}</span>
        <select bind:value={spec.target}>
          {#each targets as q (q.slide_id)}<option value={q.slide_id}>{q.number}. {q.title}</option>{/each}
        </select>
      </label>
      {#if target?.statements?.length}
        <label class="field">
          <span>{t('breakdown.statement')}</span>
          <select bind:value={spec.statement}>
            {#each target.statements as st (st.id)}<option value={st.id}>{st.label}</option>{/each}
          </select>
        </label>
      {/if}
      {#if !compact && opts.sessions.length > 1}
        <label class="field">
          <span>{t('breakdown.session')}</span>
          <select bind:value={session}>
            <option value="">{t('breakdown.latest')}</option>
            {#each opts.sessions as s (s.id)}<option value={s.id}>{sessionName(s)}</option>{/each}
          </select>
        </label>
      {/if}
      {#if bd?.kind === 'choice'}
        <fieldset class="measure">
          <legend>{t('breakdown.measure')}</legend>
          {#each [['count', 'breakdown.count'], ['row', 'breakdown.rowPct'], ['col', 'breakdown.colPct']] as [m, k] (m)}
            <label><input type="radio" name="{uid}-m" value={m} bind:group={measure} /> {t(k)}</label>
          {/each}
        </fieldset>
      {/if}
    </div>

    {#if error}
      <p class="error-text" role="alert">{error}</p>
    {:else if bd}
      {@const caption = t('breakdown.caption', { target: bd.statement_label ? `${bd.target.title} – ${bd.statement_label}` : bd.target.title, source: bd.source.title })}
      {#if bd.suppressed}
        <p class="note"><Icon name="shield" size={16} /> {t('breakdown.suppressed', { min: bd.min_group })}</p>
      {:else}
        <!-- svelte-ignore a11y_no_noninteractive_tabindex (a scrollable table must be reachable by keyboard) -->
        <div class="scroll" tabindex="0" role="region" aria-label={t('common.scrollTable')}>
          <table class="data">
            <caption>{caption}{#if bd.session_label && !compact}<span class="muted"> · {bd.session_label}</span>{/if}</caption>
            <thead>
              <tr>
                <th scope="col">{t('breakdown.group')}</th>
                {#each bd.columns as c (c.id)}
                  <th scope="col" class="num">{c.label}{#if c.correct}<span class="sr-only"> ({t('breakdown.correct')})</span><span aria-hidden="true"> ✓</span>{/if}</th>
                {/each}
                <th scope="col" class="num">{t('breakdown.n')}</th>
                {#if bd.kind === 'scale'}
                  <th scope="col" class="num">{t('breakdown.mean')}</th>
                  <th scope="col" class="num">{t('breakdown.median')}</th>
                  {#if bd.total.nps !== undefined}<th scope="col" class="num">{t('breakdown.nps')}</th>{/if}
                {/if}
              </tr>
            </thead>
            <tbody>
              {#each rows as r (r.key)}
                <tr class={r.kind}>
                  <th scope="row">
                    {rowLabel(r, tx())}
                    {#if merged(r)}<span class="merged">{t('breakdown.merged', { names: merged(r) })}</span>{/if}
                  </th>
                  {#each bd.columns as c, j (c.id)}
                    <td class="num">{cellText(r, j, bd.kind === 'scale' ? 'count' : measure, lang())}</td>
                  {/each}
                  <td class="num">{formatNumber(r.n, lang())}</td>
                  {#if bd.kind === 'scale'}
                    <td class="num">{num(r.mean)}</td>
                    <td class="num">{num(r.median)}</td>
                    {#if bd.total.nps !== undefined}<td class="num">{num(r.nps, 0)}</td>{/if}
                  {/if}
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
        {#if !compact && chart && chartRows.length && bd.columns.length}
          <figure class="chart">
            <!-- Room on the left for the y-axis label ("100 %" in 12 px text is about 44 units wide). -->
            <svg viewBox="-60 -16 {W + 72} {H + 48}" role="img" aria-labelledby="{uid}-cap">
              <line class="axis" x1="0" y1={H} x2={W} y2={H} />
              <line class="axis" x1="0" y1="0" x2="0" y2={H} />
              <text class="tick" x="-6" y="4" text-anchor="end">{formatPercent(100, lang())}</text>
              <text class="tick" x="-6" y={H} text-anchor="end">0</text>
              {#each chart.bars as b, i (i)}
                <rect x={b.x} y={b.y} width={b.width} height={Math.max(b.value > 0 ? 1 : 0, b.height)} fill={color(b.series)} />
              {/each}
              {#each chartRows as r, g (r.key)}
                <text class="lbl" x={g * chart.groupWidth + chart.groupWidth / 2} y={H + 18} text-anchor="middle">{short(rowLabel(r, tx()))}</text>
              {/each}
            </svg>
            <ul class="legend" aria-label={t('breakdown.legend')}>
              {#each bd.columns as c, j (c.id)}<li><span class="sw" style:background={color(j)}></span>{c.label}</li>{/each}
            </ul>
            <figcaption id="{uid}-cap">{t('breakdown.chart', { caption })}</figcaption>
          </figure>
        {/if}
      {/if}
      <ul class="notes">
        {#if bd.source_only}<li>{t('breakdown.sourceOnly', { count: bd.source_only })}</li>{/if}
        {#if bd.target_only}<li>{t('breakdown.targetOnly', { count: bd.target_only })}</li>{/if}
      </ul>
      {#if compact}
        <div class="row">
          <button class="btn sm" disabled={loading} onclick={() => tick++}><Icon name="reset" size={16} />{t('breakdown.refresh')}</button>
        </div>
        {#if opts.can_present && !bd.suppressed}
          <div class="row">
            {#if onScreen}
              <span class="pill ok">{t('breakdown.onScreen')}</span>
              <button class="btn sm" disabled={busy} onclick={() => screen(false)}><Icon name="x" size={16} />{t('breakdown.hideScreen')}</button>
            {:else}
              <button class="btn sm" disabled={busy} onclick={() => screen(true)}><Icon name="monitor" size={16} />{t('breakdown.showScreen')}</button>
            {/if}
          </div>
          <p class="hint">{t('breakdown.screenHint')}</p>
        {/if}
      {:else}
        <div class="downloads" role="group" aria-label={t('results.downloads')}>
          <a class="btn" href={breakdownExportURL(id, 'csv', spec, session)} download><Icon name="download" size={18} />{t('results.exportCSV')}</a>
          <a class="btn" href={breakdownExportURL(id, 'xlsx', spec, session)} download><Icon name="download" size={18} />{t('results.exportXLSX')}</a>
          <MoreFormats formats={extraFormats} href={(f) => breakdownExportURL(id, f as TableFormat, spec, session)} />
        </div>
      {/if}
    {:else if loading}
      <span class="spinner" aria-hidden="true"></span>
    {/if}
  {/if}
</section>

<style>
  .bd { margin-bottom: 1rem; }
  h2 { font-size: 1.15rem; display: flex; gap: 0.4rem; align-items: center; margin: 0 0 0.4rem; }
  .compact h2 { font-size: 1rem; }
  .privacy, .note { display: flex; gap: 0.35rem; align-items: center; }
  .note { color: var(--muted); }
  .controls { display: flex; flex-wrap: wrap; gap: 0 1rem; align-items: flex-end; }
  .controls .field { min-width: 12rem; flex: 1 1 12rem; }
  .compact .controls .field { min-width: 0; flex-basis: 100%; }
  .measure { border: 0; padding: 0; margin: 0 0 1rem; display: flex; gap: 0.75rem; flex-wrap: wrap; align-items: center; }
  .measure legend { font-weight: 650; padding: 0; margin-bottom: 0.25rem; }
  .measure label { display: inline-flex; gap: 0.3rem; align-items: center; min-height: 44px; }
  .scroll { overflow-x: auto; }
  table caption { text-align: start; font-weight: 650; padding: 0.3rem 0; }
  .num { text-align: end; font-variant-numeric: tabular-nums; }
  table.data th.num, table.data td.num { text-align: end; }
  table.data tbody th { text-transform: none; letter-spacing: normal; font-size: inherit; color: var(--text); font-weight: 650; }
  tr.total th, tr.total td { border-top: 2px solid var(--border); font-weight: 750; }
  tr.other th, tr.no_answer th { font-style: italic; }
  .merged { display: block; font-weight: 400; font-size: 0.85rem; color: var(--muted); font-style: normal; }
  .chart { margin: 0.75rem 0; }
  .chart svg { width: 100%; max-width: 760px; height: auto; display: block; }
  .chart figcaption { font-weight: 650; margin-top: 0.3rem; }
  .axis { stroke: var(--muted); stroke-width: 1; }
  .tick, .lbl { fill: var(--muted); font-size: 12px; }
  .legend { list-style: none; display: flex; flex-wrap: wrap; gap: 0.3rem 1rem; padding: 0; margin: 0.4rem 0 0; }
  .legend li { display: inline-flex; gap: 0.35rem; align-items: center; }
  .sw { width: 0.9rem; height: 0.9rem; border-radius: 3px; display: inline-block; }
  .notes { margin: 0.4rem 0; padding-left: 1.2rem; color: var(--muted); }
  .notes:empty { display: none; }
  .row { display: flex; gap: 0.5rem; align-items: center; flex-wrap: wrap; }
  .downloads { display: flex; gap: 0.5rem; flex-wrap: wrap; }
  .compact table.data { font-size: 0.85rem; }
</style>
