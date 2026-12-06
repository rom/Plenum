<script lang="ts">
  // Sessions: every run of the presentations whose results the user may
  // see. Select runs to download their results, build a report or open
  // their statistics (see lib/runs.ts and internal/server/runs.go).
  import { api } from '../lib/api';
  import { errorText, navigate } from '../state/app.svelte';
  import { t, lang } from '../state/i18n.svelte';
  import { formatDateTime, formatNumber } from '../lib/format';
  import { formatLabel } from '../lib/exportformats';
  import type { ReportFormat } from '../lib/wordgroups';
  import {
    defaultRunFilter,
    pageCount,
    runActions,
    runDuration,
    runExportURL,
    runName,
    runReportPath,
    runResultsPath,
    runSorts,
    runStatsPath,
    runsURL,
    type RunItem,
    type RunsPage,
  } from '../lib/runs';
  import Shell from '../components/Shell.svelte';
  import Modal from '../components/Modal.svelte';
  import Icon from '../components/Icon.svelte';

  let filter = $state(defaultRunFilter());
  let data = $state<RunsPage | null>(null);
  let error = $state('');
  // Selected runs, kept across pages and filters.
  let selected = $state<Record<string, RunItem>>({});
  let exportOpen = $state(false);
  let exportFormat = $state<ReportFormat>('pdf');
  let exportSpread = $state(false);
  const formats: ReportFormat[] = ['pdf', 'pptx', 'docx', 'rtf', 'md', 'csv', 'xlsx', 'svg', 'jpg'];

  let seq = 0;
  async function load() {
    const n = ++seq;
    error = '';
    try {
      const d = await api.get<RunsPage>(runsURL(filter));
      if (n === seq) data = d;
    } catch (e) {
      if (n === seq) error = errorText(e, t('common.error'));
    }
  }
  $effect(() => {
    runsURL(filter);
    load();
  });

  // Changing a filter goes back to the first page.
  function setFilter<K extends keyof typeof filter>(k: K, v: (typeof filter)[K]) {
    filter = { ...filter, [k]: v, page: k === 'page' ? (v as number) : 1 };
  }

  const sel = $derived(Object.values(selected));
  const acts = $derived(runActions(sel));
  const pages = $derived(data ? pageCount(data.total, data.limit) : 1);
  const allOnPage = $derived(!!data?.items.length && data.items.every((r) => selected[r.id]));
  const fullName = (r: RunItem) => `${r.presentation_title} ${runName(r)}`;

  function toggle(r: RunItem, on: boolean) {
    const next = { ...selected };
    if (on) next[r.id] = r;
    else delete next[r.id];
    selected = next;
  }
  function togglePage(on: boolean) {
    const next = { ...selected };
    for (const r of data?.items ?? []) {
      if (on) next[r.id] = r;
      else delete next[r.id];
    }
    selected = next;
  }
</script>

<Shell wide>
  <h1>{t('runs.title')}</h1>
  <p class="muted intro">{t('runs.intro')}</p>

  <form class="filters card" role="search" aria-label={t('runs.filters')} onsubmit={(e) => e.preventDefault()}>
    <label class="field grow"><span>{t('runs.search')}</span>
      <input type="search" value={filter.q} oninput={(e) => setFilter('q', e.currentTarget.value)} maxlength="200" />
    </label>
    <label class="field"><span>{t('runs.status')}</span>
      <select value={filter.status} onchange={(e) => setFilter('status', e.currentTarget.value as typeof filter.status)}>
        <option value="">{t('runs.statusAny')}</option>
        {#each ['live', 'ended', 'open'] as s (s)}<option value={s}>{t('runs.status.' + s)}</option>{/each}
      </select>
    </label>
    <label class="field"><span>{t('runs.sort')}</span>
      <select value={filter.sort} onchange={(e) => setFilter('sort', e.currentTarget.value as typeof filter.sort)}>
        {#each runSorts as s (s)}<option value={s}>{t('runs.sort.' + s)}</option>{/each}
      </select>
    </label>
    <label class="field"><span>{t('runs.from')}</span><input type="date" value={filter.from} onchange={(e) => setFilter('from', e.currentTarget.value)} /></label>
    <label class="field"><span>{t('runs.to')}</span><input type="date" value={filter.to} onchange={(e) => setFilter('to', e.currentTarget.value)} /></label>
    {#if data?.scope_all}
      <label class="check"><input type="checkbox" checked={filter.all} onchange={(e) => setFilter('all', e.currentTarget.checked)} />{t('runs.scopeAll')}</label>
    {/if}
  </form>

  <div class="selbar" role="group" aria-label={t('runs.actions')}>
    <span class="count" aria-live="polite">{t('runs.selected', { count: sel.length })}</span>
    <button class="btn sm" disabled={!acts.results} onclick={() => navigate(runResultsPath(sel[0]))}><Icon name="bars" size={16} />{t('runs.openResults')}</button>
    <button class="btn sm" disabled={!acts.export} onclick={() => (exportOpen = true)}><Icon name="download" size={16} />{t('runs.export')}</button>
    <button class="btn sm" disabled={!acts.report || !sel.length} onclick={() => navigate(runReportPath(sel))}><Icon name="list" size={16} />{t('runs.report')}</button>
    <button class="btn sm" disabled={!acts.stats} onclick={() => navigate(runStatsPath(sel))}><Icon name="activity" size={16} />{t('runs.stats')}</button>
    {#if sel.length}<button class="btn sm ghost" onclick={() => (selected = {})}><Icon name="x" size={16} />{t('runs.clear')}</button>{/if}
    <p class="hint">{t('runs.actionsHint')}</p>
  </div>

  {#if error}
    <p class="error-text" role="alert">{error}</p>
  {:else if !data}
    <div class="center pad"><span class="spinner"></span></div>
  {:else}
    <p class="sr-only" aria-live="polite">{t('runs.count', { count: data.total })}</p>
    {#if !data.items.length}
      <div class="empty card">
        <h2>{t('runs.empty')}</h2>
        <p class="muted">{t('runs.emptyHint')}</p>
      </div>
    {:else}
      <div class="tablewrap" role="region" aria-label={t('runs.title')}>
        <table class="data">
          <caption class="sr-only">{t('runs.count', { count: data.total })}</caption>
          <thead>
            <tr>
              <th scope="col"><input type="checkbox" class="box" checked={allOnPage} aria-label={t('runs.selectAll')} onchange={(e) => togglePage(e.currentTarget.checked)} /></th>
              <th scope="col">{t('runs.col.presentation')}</th>
              <th scope="col">{t('runs.col.session')}</th>
              <th scope="col">{t('runs.col.started')}</th>
              <th scope="col">{t('runs.col.duration')}</th>
              <th scope="col" class="num">{t('runs.col.participants')}</th>
              <th scope="col" class="num">{t('runs.col.responses')}</th>
              <th scope="col">{t('runs.col.status')}</th>
            </tr>
          </thead>
          <tbody>
            {#each data.items as r (r.id)}
              <tr class:sel={!!selected[r.id]}>
                <td><input type="checkbox" class="box" checked={!!selected[r.id]} aria-label={t('runs.select', { name: fullName(r) })} onchange={(e) => toggle(r, e.currentTarget.checked)} /></td>
                <th scope="row"><a href={runResultsPath(r)}>{r.presentation_title}</a>{#if r.access !== 'owner'} <span class="pill">{t('runs.access.' + (r.access === 'role' || r.access === 'unit' ? 'org' : 'shared'))}</span>{/if}</th>
                <td>{runName(r)}{#if r.cohort} <span class="muted small">· {r.cohort}</span>{/if}</td>
                <td>{formatDateTime(r.started_at, lang(), 'short')}</td>
                <td>{runDuration(r.duration_ms) || '–'}</td>
                <td class="num">{formatNumber(r.participants, lang())}</td>
                <td class="num">{formatNumber(r.responses, lang())}</td>
                <td><span class="pill" class:live={r.status === 'live'}>{t('runs.status.' + r.status)}</span></td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <nav class="pager" aria-label={t('runs.pages')}>
        <button class="btn sm" disabled={filter.page <= 1} onclick={() => setFilter('page', filter.page - 1)}><Icon name="chevron-left" size={16} />{t('runs.prev')}</button>
        <span>{t('runs.page', { page: filter.page, pages })}</span>
        <button class="btn sm" disabled={filter.page >= pages} onclick={() => setFilter('page', filter.page + 1)}>{t('runs.next')}<Icon name="chevron-right" size={16} /></button>
      </nav>
    {/if}
  {/if}
</Shell>

<Modal bind:open={exportOpen} title={t('runs.exportTitle', { count: sel.length })}>
  <label class="field"><span>{t('runs.format')}</span>
    <select bind:value={exportFormat}>
      {#each formats as f (f)}<option value={f}>{t(formatLabel(f))}</option>{/each}
    </select>
  </label>
  <label class="check"><input type="checkbox" bind:checked={exportSpread} />{t('spread.show')}</label>
  <ul class="dl">
    {#each sel as r (r.id)}
      <li><a class="btn sm" href={runExportURL(r.presentation_id, exportFormat, r.id, exportSpread)} download><Icon name="download" size={16} />{t('runs.download', { name: fullName(r) })}</a></li>
    {/each}
  </ul>
  {#snippet footer()}
    <button class="btn" onclick={() => (exportOpen = false)}>{t('common.close')}</button>
  {/snippet}
</Modal>

<style>
  h1 { margin: 0 0 0.3rem; }
  .intro { margin: 0 0 1rem; max-width: 70ch; }
  .filters { display: flex; flex-wrap: wrap; gap: 0 0.8rem; align-items: flex-end; padding: 0.9rem 1rem 0.2rem; margin-bottom: 1rem; }
  .filters .field { margin-bottom: 0.8rem; min-width: 10rem; }
  .filters .grow { flex: 1 1 16rem; }
  .filters .check { margin-bottom: 0.8rem; }
  .selbar { display: flex; flex-wrap: wrap; align-items: center; gap: 0.4rem; margin-bottom: 0.8rem; }
  .selbar .count { font-weight: 700; margin-inline-end: 0.4rem; }
  .selbar .btn.sm { min-height: 44px; }
  .selbar .hint { flex-basis: 100%; margin: 0.2rem 0 0; }
  .tablewrap { overflow-x: auto; background: var(--surface); border: 1px solid var(--border); border-radius: var(--radius); }
  table.data th[scope='row'] { font-size: inherit; text-transform: none; letter-spacing: 0; color: var(--text); font-weight: 650; }
  table.data th[scope='row'] a { color: var(--text); }
  .num { text-align: end; font-variant-numeric: tabular-nums; }
  table.data th.num { text-align: end; }
  tr.sel { background: var(--primary-soft); }
  .box { width: 1.5rem; height: 1.5rem; margin: 0.1rem; accent-color: var(--primary); }
  td:first-child, th:first-child { width: 2.6rem; }
  .pager { display: flex; align-items: center; justify-content: center; gap: 0.8rem; margin-top: 1rem; }
  .pager .btn.sm { min-height: 44px; }
  .empty { text-align: center; padding: 2.5rem 1rem; }
  .pad { padding: 3rem; }
  .small { font-size: 0.85rem; }
  .dl { list-style: none; padding: 0; margin: 0.6rem 0 0; display: grid; gap: 0.4rem; }
  .dl .btn { min-height: 44px; justify-content: flex-start; text-align: start; }
</style>
