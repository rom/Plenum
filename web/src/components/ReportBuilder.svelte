<script lang="ts">
  import { ask } from '../state/ask.svelte';
  // The report builder: pick sections, sessions, breakdowns and a format,
  // download the report, and save the choice as a named report definition
  // on the presentation. Every figure in a report comes from the same
  // suppressed aggregates the results page shows.
  import { api, parseResponse } from '../lib/api';
  import {
    defaultReportSpec,
    dispositionName,
    reportFormatsAll,
    reportSections,
    sessionName,
    specProblems,
    toggle,
    validSpec,
    type BreakdownOptions,
    type ReportFormat,
    type ReportSection,
    type ReportSpec,
    type SavedReport,
  } from '../lib/breakdown';
  import { formatDateTime } from '../lib/format';
  import { errorText, toast } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  // sessions presets the report's sessions (runs), e.g. from the Sessions
  // list or the run chosen on the results page.
  let { id, sessions: preset = [] }: { id: string; sessions?: string[] } = $props();
  const uid = 'rb-' + Math.random().toString(36).slice(2, 9);
  const base = () => `/api/v1/presentations/${encodeURIComponent(id)}`;

  type List = { reports: SavedReport[]; can_edit: boolean; sections: string[]; ai: boolean };
  let list = $state<List | null>(null);
  let opts = $state<BreakdownOptions | null>(null);
  let spec = $state<ReportSpec>(defaultReportSpec());
  $effect(() => {
    if (preset.length) spec.sessions = [...preset];
  });
  let name = $state('');
  let editing = $state('');
  let busy = $state(false);
  let error = $state('');

  async function load() {
    try {
      const [l, o] = await Promise.all([api.get<List>(`${base()}/reports`), api.get<BreakdownOptions>(`${base()}/breakdown/options`)]);
      list = l;
      opts = o;
    } catch (e) {
      error = errorText(e, t('common.error'));
    }
  }
  load();

  let sections = $derived(reportSections.filter((s) => s !== 'ai' || list?.ai));
  let problems = $derived(specProblems(spec));
  let charts = $derived(spec.format === 'pdf' || spec.format === 'pptx' || spec.format === 'md');

  const sectionName = (s: ReportSection) => t('report.section.' + s);
  const formatName = (f: ReportFormat) => t('report.format.' + f);

  function setSection(s: ReportSection, on: boolean) {
    spec.sections = toggle(spec.sections, s, on, reportSections);
    if (on && s === 'breakdowns' && !spec.breakdowns.length) addBreakdown();
  }
  function setSession(s: string, on: boolean) {
    const all = ['current', ...(opts?.sessions.map((x) => x.id) ?? [])];
    spec.sessions = toggle(spec.sessions, s, on, all);
  }
  function addBreakdown() {
    const src = opts?.sources[0]?.slide_id ?? '';
    const tgt = opts?.targets.find((x) => x.slide_id !== src)?.slide_id ?? '';
    spec.breakdowns = [...spec.breakdowns, { source: src, target: tgt }];
  }
  function statementsOf(target: string) {
    return opts?.targets.find((x) => x.slide_id === target)?.statements ?? [];
  }
  function fixStatement(i: number) {
    const b = spec.breakdowns[i];
    const st = statementsOf(b.target);
    b.statement = st.length ? (st.some((s) => s.id === b.statement) ? b.statement : st[0].id) : undefined;
  }

  async function download(path: string, init: RequestInit, fallback: string) {
    busy = true;
    error = '';
    try {
      const headers: Record<string, string> = { ...(init.headers as Record<string, string>) };
      if (init.method && init.method !== 'GET' && api.csrf) headers['X-CSRF-Token'] = api.csrf;
      const res = await fetch(path, { ...init, headers, credentials: 'same-origin' });
      if (!res.ok) await parseResponse(res);
      const blob = await res.blob();
      const a = document.createElement('a');
      a.href = URL.createObjectURL(blob);
      a.download = dispositionName(res.headers.get('Content-Disposition'), fallback);
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(a.href), 10_000);
    } catch (e) {
      error = errorText(e, t('common.error'));
    } finally {
      busy = false;
    }
  }

  function build() {
    download(`${base()}/reports/build`, { method: 'POST', body: JSON.stringify(spec), headers: { 'Content-Type': 'application/json' } }, `report.${spec.format}`);
  }

  async function save() {
    busy = true;
    try {
      const body = { name: name.trim(), spec };
      if (editing) await api.put(`${base()}/reports/${editing}`, body);
      else editing = (await api.post<SavedReport>(`${base()}/reports`, body)).id;
      toast(t('common.saved'));
      await load();
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    } finally {
      busy = false;
    }
  }

  function open(r: SavedReport) {
    editing = r.id;
    name = r.name;
    spec = { ...defaultReportSpec(), ...r.spec, breakdowns: r.spec.breakdowns ?? [] };
    document.getElementById(uid)?.focus();
  }

  function startNew() {
    editing = '';
    name = '';
    spec = defaultReportSpec();
  }

  async function remove(r: SavedReport) {
    if (!(await ask(t('report.deleteConfirm', { name: r.name }), { danger: true }))) return;
    try {
      await api.del(`${base()}/reports/${r.id}`);
      if (editing === r.id) startNew();
      toast(t('report.deleted'));
      await load();
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }
</script>

<section class="rb card" id="report" aria-labelledby={uid}>
  <h2 id={uid} tabindex="-1"><Icon name="file" size={22} /> {t('report.title')}</h2>
  <p class="hint">{t('report.intro')}</p>
  {#if !list || !opts}
    {#if error}<p class="error-text" role="alert">{error}</p>{:else}<span class="spinner" aria-hidden="true"></span>{/if}
  {:else}
    {#if list.reports.length}
      <h3>{t('report.saved')}</h3>
      <ul class="saved">
        {#each list.reports as r (r.id)}
          <li class:cur={editing === r.id}>
            <span class="nm"><strong>{r.name}</strong> <span class="muted">· {formatName(r.spec.format)} · {formatDateTime(r.updated_at, lang())}</span></span>
            <button class="btn sm" disabled={busy} onclick={() => download(`${base()}/reports/${r.id}/download`, { method: 'GET' }, `${r.name}.${r.spec.format}`)}>
              <Icon name="download" size={16} />{t('report.download')}<span class="sr-only"> {r.name}</span>
            </button>
            <button class="btn sm" onclick={() => open(r)}><Icon name="edit" size={16} />{t('report.open')}<span class="sr-only"> {r.name}</span></button>
            {#if list.can_edit}
              <button class="btn sm icon danger" aria-label={t('report.delete', { name: r.name })} onclick={() => remove(r)}><Icon name="trash" size={16} /></button>
            {/if}
          </li>
        {/each}
      </ul>
    {/if}

    <fieldset>
      <legend>{t('report.sections')}</legend>
      <div class="checks">
        {#each sections as s (s)}
          <label><input type="checkbox" checked={spec.sections.includes(s)} onchange={(e) => setSection(s, (e.currentTarget as HTMLInputElement).checked)} /> {sectionName(s)}</label>
        {/each}
      </div>
    </fieldset>

    <fieldset>
      <legend>{t('report.sessions')}</legend>
      <div class="checks">
        <label><input type="checkbox" checked={spec.sessions.includes('current')} onchange={(e) => setSession('current', (e.currentTarget as HTMLInputElement).checked)} /> {t('report.current')}</label>
        {#each opts.sessions as s (s.id)}
          <label><input type="checkbox" checked={spec.sessions.includes(s.id)} onchange={(e) => setSession(s.id, (e.currentTarget as HTMLInputElement).checked)} /> {sessionName(s)}</label>
        {/each}
      </div>
    </fieldset>

    {#if spec.sections.includes('breakdowns')}
      <fieldset>
        <legend>{t('report.breakdowns')}</legend>
        {#if !opts.sources.length || opts.targets.length < 2}
          <p class="muted">{t('breakdown.none')}</p>
        {:else}
          <ol class="pairs">
            {#each spec.breakdowns as b, i (i)}
              <li>
                <label class="field">
                  <span>{t('breakdown.by')}</span>
                  <select bind:value={b.source}>
                    {#each opts.sources as q (q.slide_id)}<option value={q.slide_id}>{q.number}. {q.title}</option>{/each}
                  </select>
                </label>
                <label class="field">
                  <span>{t('breakdown.question')}</span>
                  <select bind:value={b.target} onchange={() => fixStatement(i)}>
                    {#each opts.targets.filter((x) => x.slide_id !== b.source) as q (q.slide_id)}<option value={q.slide_id}>{q.number}. {q.title}</option>{/each}
                  </select>
                </label>
                {#if statementsOf(b.target).length}
                  <label class="field">
                    <span>{t('breakdown.statement')}</span>
                    <select bind:value={b.statement}>
                      {#each statementsOf(b.target) as st (st.id)}<option value={st.id}>{st.label}</option>{/each}
                    </select>
                  </label>
                {/if}
                <button class="btn sm icon" aria-label={t('report.removeBreakdown', { n: i + 1 })} onclick={() => (spec.breakdowns = spec.breakdowns.filter((_, j) => j !== i))}><Icon name="trash" size={16} /></button>
                {#if !validSpec(b)}<p class="error-text">{t('report.badBreakdown')}</p>{/if}
              </li>
            {/each}
          </ol>
          {#if spec.breakdowns.length < 10}
            <button class="btn sm" onclick={addBreakdown}><Icon name="plus" size={16} />{t('report.addBreakdown')}</button>
          {/if}
        {/if}
      </fieldset>
    {/if}

    <div class="controls">
      <label class="field">
        <span>{t('report.format')}</span>
        <select bind:value={spec.format} aria-describedby={spec.format === 'svg' || spec.format === 'jpg' ? 'report-images-hint' : undefined}>
          {#each reportFormatsAll as f (f)}<option value={f}>{formatName(f)}</option>{/each}
        </select>
      </label>
      {#if spec.format === 'svg' || spec.format === 'jpg'}<p class="muted" id="report-images-hint">{t('export.imagesHint')}</p>{/if}
      {#if charts}
        <label class="check"><input type="checkbox" bind:checked={spec.data_tables} /> {t('report.dataTables')}</label>
      {/if}
    </div>
    {#if spec.format === 'pdf'}<p class="hint">{t('report.pdfNote')}</p>{/if}

    {#if problems.length}
      <ul class="problems" aria-live="polite">
        {#each problems as p (p)}<li>{t(p)}</li>{/each}
      </ul>
    {/if}
    {#if error}<p class="error-text" role="alert">{error}</p>{/if}
    <div class="row">
      <button class="btn primary" disabled={busy || problems.length > 0} onclick={build}><Icon name="download" size={18} />{t('report.build')}</button>
    </div>

    {#if list.can_edit}
      <div class="save">
        <label class="field">
          <span>{t('report.name')}</span>
          <input maxlength="120" bind:value={name} />
        </label>
        <button class="btn" disabled={busy || !name.trim() || problems.length > 0} onclick={save}><Icon name="check" size={18} />{editing ? t('report.update') : t('report.save')}</button>
        {#if editing}<button class="btn" onclick={startNew}><Icon name="plus" size={18} />{t('report.new')}</button>{/if}
      </div>
    {/if}
    <p class="live sr-only" role="status" aria-live="polite">{busy ? t('report.working') : ''}</p>
  {/if}
</section>

<style>
  .rb { margin-bottom: 1rem; }
  h2 { font-size: 1.15rem; display: flex; gap: 0.4rem; align-items: center; margin: 0 0 0.4rem; }
  h3 { font-size: 1rem; margin: 0.75rem 0 0.4rem; }
  fieldset { border: 1px solid var(--border); border-radius: var(--radius-sm, 8px); padding: 0.5rem 0.9rem 0.75rem; margin: 0 0 1rem; }
  legend { font-weight: 650; padding: 0 0.3rem; }
  .checks { display: flex; flex-wrap: wrap; gap: 0 1.25rem; }
  .checks label, .check { display: inline-flex; gap: 0.4rem; align-items: center; min-height: 44px; }
  .saved { list-style: none; padding: 0; margin: 0 0 1rem; display: grid; gap: 0.4rem; }
  .saved li { display: flex; gap: 0.5rem; align-items: center; flex-wrap: wrap; padding: 0.3rem 0.5rem; border-radius: var(--radius-sm, 8px); }
  .saved li.cur { background: var(--surface-3); }
  .nm { flex: 1 1 16rem; }
  .pairs { margin: 0 0 0.5rem; padding-left: 1.2rem; display: grid; gap: 0.5rem; }
  .pairs li { display: flex; flex-wrap: wrap; gap: 0 0.75rem; align-items: flex-end; }
  .pairs .field { flex: 1 1 12rem; margin-bottom: 0.5rem; }
  .pairs .btn { margin-bottom: 0.5rem; }
  .pairs .error-text { flex-basis: 100%; margin: 0; }
  .controls, .save { display: flex; flex-wrap: wrap; gap: 0 1rem; align-items: flex-end; }
  .controls .field, .save .field { min-width: 12rem; flex: 0 1 18rem; }
  .save { margin-top: 1rem; padding-top: 1rem; border-top: 1px solid var(--border); }
  .save .btn { margin-bottom: 1rem; }
  .problems { color: var(--muted); margin: 0 0 0.5rem; padding-left: 1.2rem; }
  .row { display: flex; gap: 0.5rem; flex-wrap: wrap; }
</style>
