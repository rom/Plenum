<script lang="ts">
  import { ask } from '../state/ask.svelte';
  import RetentionCard from '../components/RetentionCard.svelte';
  import { deleteOutcome } from '../lib/compliance';
  import { tick, untrack } from 'svelte';
  import { api } from '../lib/api';
  import type { PresPermissions, Presentation, QuestionView, Results as R, Slide } from '../lib/types';
  import { errorText, navigate, toast } from '../state/app.svelte';
  import { t, lang } from '../state/i18n.svelte';
  import { isInteractive, typeIcon } from '../lib/slides';
  import Shell from '../components/Shell.svelte';
  import ResultsView from '../components/ResultsView.svelte';
  import DataChartView from '../components/DataChartView.svelte';
  import QAList from '../components/QAList.svelte';
  import Icon from '../components/Icon.svelte';
  import TextThemes from '../components/TextThemes.svelte';
  import AIInsights from '../components/AIInsights.svelte';
  import Breakdown from '../components/Breakdown.svelte';
  import ReportBuilder from '../components/ReportBuilder.svelte';
  import LtiGrades from '../components/LtiGrades.svelte';
  import ResultShares from '../components/ResultShares.svelte';
  import { mergedGroups, moreReportFormats, reportFormats, type ReportFormat } from '../lib/wordgroups';
  import MoreFormats from '../components/MoreFormats.svelte';
  import SpreadView from '../components/SpreadView.svelte';
  import { idsParam, runExportURL, runName } from '../lib/runs';
  import { formatDateTime } from '../lib/format';
  import type { AnalyticsOverview } from '../lib/analytics';

  let props: { id: string } = $props();
  const id = untrack(() => props.id);
  type RunRef = { id: string; seq: number; label: string; started_at: number; ended_at: number };
  type Data = { presentation: Presentation; slides: { slide: Slide; results: R | null }[]; questions: QuestionView[]; participants: number; run?: RunRef };
  let data = $state<Data | null>(null);
  let error = $state('');
  let busy = $state(false);
  // "Show spread": under every question and in the downloads.
  let withSpread = $state(false);

  // The session (run) shown: '' is the current (live) results; ?run=<id>
  // shows an earlier run, ?report=<ids> presets the report builder.
  const params = new URLSearchParams(location.search);
  let run = $state(idsParam(params.get('run'), 1)[0] ?? '');
  const reportPreset = idsParam(params.get('report'));
  let runs = $state<AnalyticsOverview['sessions']>([]);
  const newestFirst = $derived([...runs].sort((a, b) => b.seq - a.seq));

  async function load() {
    error = '';
    try {
      data = await api.get<Data>(`/api/v1/presentations/${id}/results` + (run ? '?run=' + encodeURIComponent(run) : ''));
    } catch (e) {
      error = errorText(e, t('common.error'));
    }
  }
  load().then(async () => {
    if (location.hash !== '#report') return;
    await tick();
    const h = document.querySelector<HTMLElement>('#report h2');
    h?.scrollIntoView({ block: 'start' });
    h?.focus();
  });
  api
    .get<AnalyticsOverview>(`/api/v1/presentations/${id}/analytics`)
    .then((a) => (runs = a.sessions))
    .catch(() => {});

  function chooseRun(v: string) {
    run = v;
    const q = new URLSearchParams(location.search);
    if (v) q.set('run', v);
    else q.delete('run');
    q.delete('report');
    const s = q.toString();
    history.replaceState(history.state, '', location.pathname + (s ? '?' + s : ''));
    load();
  }
  // Only people who may delete the presentation may erase its results;
  // sharing results outside needs the share_results action (not viewers
  // or moderators).
  let canErase = $state(false);
  let canShare = $state(false);
  api
    .get<PresPermissions>(`/api/v1/presentations/${id}/permissions`)
    .then((p) => {
      canErase = p.actions.delete;
      canShare = !!p.actions.share_results;
    })
    .catch(() => {});

  async function erase() {
    if (!(await ask(t('results.eraseConfirm'), { danger: true, confirm: t('results.erase') }))) return;
    try {
      const out = deleteOutcome(await api.del(`/api/v1/presentations/${id}/results`));
      toast(out.kind === 'pending' ? t('approvals.requested') : t('common.saved'));
      load();
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }

  async function recap() {
    busy = true;
    try {
      const r = await api.post<{ presentation: Presentation }>(`/api/v1/presentations/${id}/recap`);
      const p = await api.request<Presentation>('/api/v1/presentations/import', { method: 'POST', raw: JSON.stringify(r.presentation), contentType: 'application/json' });
      navigate('/edit/' + p.id);
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    } finally {
      busy = false;
    }
  }
</script>

<Shell>
  {#if error}
    <p class="error-text">{error}</p>
  {:else if !data}
    <div class="center pad"><span class="spinner"></span></div>
  {:else}
    {@const p = data.presentation}
    <div class="head">
      <div>
        <h1>{t('results.title')}: {p.title}</h1>
        <p class="muted">{t('results.participants', { count: data.participants })}</p>
        {#if data.run}<p class="runnote"><Icon name="timer" size={16} />{t('results.runShowing', { name: runName(data.run), when: formatDateTime(data.run.started_at, lang()) })}</p>{/if}
      </div>
      <span class="spacer"></span>
      <a class="btn" href="/analytics/{id}"><Icon name="activity" size={18} />{t('results.analytics')}</a>
      <div class="downloads" role="group" aria-label={t('results.downloads')}>
        {#each reportFormats as f, i (f.format)}
          <a class="btn" class:primary={i === 0} href={runExportURL(id, f.format, run, withSpread)} download><Icon name="download" size={18} />{t(f.label)}</a>
        {/each}
        <MoreFormats formats={moreReportFormats} href={(f) => runExportURL(id, f as ReportFormat, run, withSpread)} />
      </div>
    </div>
    {#if runs.length}
      <div class="runpick">
        <label class="field"><span>{t('results.run')}</span>
          <select value={run} onchange={(e) => chooseRun(e.currentTarget.value)} aria-describedby="run-hint">
            <option value="">{t('results.runCurrent')}</option>
            {#each newestFirst as s (s.id)}<option value={s.id}>{t('results.runOption', { name: runName(s), when: formatDateTime(s.started_at, lang()) })}</option>{/each}
          </select>
        </label>
        <p class="hint" id="run-hint">{t('results.runHint')}</p>
      </div>
    {/if}
    <div class="spreadopt">
      <label class="check"><input type="checkbox" bind:checked={withSpread} aria-describedby="spread-export-hint" />{t('spread.show')}</label>
      <span class="hint" id="spread-export-hint">{t('spread.exportHint')}</span>
    </div>
    {#if !run}
      <div class="card recap">
        <div><h2><Icon name="wand" /> {t('results.recap')}</h2><p class="muted">{t('results.recapHint')}</p></div>
        <button class="btn" disabled={busy} onclick={recap}>{t('dash.generate')}</button>
      </div>
      <AIInsights {id} optOut={!!p.settings.ai_opt_out} />
    {/if}
    <Breakdown {id} />
    <ReportBuilder {id} sessions={reportPreset.length ? reportPreset : run ? [run] : []} />
    {#if !run}<LtiGrades {id} />{/if}
    {#if canShare}<ResultShares {id} />{/if}
    <ol class="list">
      {#each data.slides as s, i (s.slide.id)}
        {#if isInteractive(s.slide.type) || s.slide.type === 'leaderboard'}
          <li class="card">
            <header>
              <span class="n">{i + 1}</span>
              <Icon name={typeIcon[s.slide.type]} />
              <h2>{s.slide.title}</h2>
              <span class="spacer"></span>
              {#if s.results && s.slide.type !== 'leaderboard'}<span class="pill">{t('screen.votes', { count: s.results.respondents })}</span>{/if}
            </header>
            {#if s.results && (s.results.respondents > 0 || s.slide.type === 'leaderboard')}
              <div class="res" class:cloud={s.slide.type === 'word_cloud'}>
                <ResultsView slide={s.slide} results={s.results} lang={lang()} revealed audience={false} />
              </div>
              {#if withSpread && s.results.spread}
                <SpreadView spread={s.results.spread} slide={s.slide} lang={lang()} />
              {/if}
              {#if s.slide.type === 'open_text'}
                <TextThemes themes={s.results.themes} entries={s.results.entries} />
              {:else if s.slide.type === 'word_cloud' && mergedGroups(s.results.words).length}
                <details class="merged">
                  <summary>{t('results.mergedFrom')}</summary>
                  <ul>
                    {#each mergedGroups(s.results.words) as g (g.text)}
                      <li><strong>{g.text}</strong> ← {g.others.map((o) => `${o.text} (${o.count})`).join(', ')}</li>
                    {/each}
                  </ul>
                </details>
              {/if}
            {:else}
              <p class="muted">{t('results.none')}</p>
            {/if}
          </li>
        {:else if s.slide.type === 'content' && s.slide.data_chart}
          <li class="card">
            <header>
              <span class="n">{i + 1}</span>
              <Icon name="bars" />
              <h2>{s.slide.title || s.slide.data_chart.title || t('results.chart')}</h2>
              <span class="spacer"></span>
              <span class="pill">{t('results.chart')}</span>
            </header>
            <div class="chart"><DataChartView chart={s.slide.data_chart} lang={p.settings.language || lang()} /></div>
          </li>
        {/if}
      {/each}
    </ol>
    {#if data.questions.length}
      <section class="card qa">
        <h2><Icon name="question" /> {t('type.qa')}</h2>
        <QAList questions={data.questions} />
      </section>
    {/if}
    {#if canErase}
      <div class="retention"><RetentionCard {id} /></div>
      <div class="danger-zone">
        <button class="btn danger" onclick={erase}><Icon name="trash" size={18} />{t('results.erase')}</button>
      </div>
    {/if}
  {/if}
</Shell>

<style>
  .pad { padding: 3rem; }
  .head { display: flex; align-items: flex-end; gap: 0.6rem; flex-wrap: wrap; margin-bottom: 1rem; }
  .head h1 { margin: 0 0 0.2rem; }
  .head p { margin: 0; }
  .recap { display: flex; align-items: center; gap: 1rem; justify-content: space-between; margin-bottom: 1rem; flex-wrap: wrap; }
  .recap h2 { font-size: 1.1rem; display: flex; gap: 0.4rem; align-items: center; margin: 0 0 0.2rem; }
  .recap p { margin: 0; }
  .list { list-style: none; padding: 0; margin: 0; display: grid; gap: 1rem; }
  .list header { display: flex; align-items: center; gap: 0.6rem; margin-bottom: 1rem; }
  .list h2 { font-size: 1.15rem; margin: 0; }
  .n { width: 1.8rem; height: 1.8rem; border-radius: 50%; display: grid; place-items: center; background: var(--surface-3); font-weight: 800; font-size: 0.85rem; }
  .res.cloud { height: 320px; }
  .downloads { display: flex; gap: 0.5rem; flex-wrap: wrap; }
  .runpick { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 0 1rem; margin-bottom: 0.4rem; }
  .runpick .field { margin-bottom: 0.4rem; min-width: min(26rem, 100%); }
  .runpick .hint { margin: 0 0 0.8rem; flex: 1 1 18rem; }
  .runnote { display: flex; align-items: center; gap: 0.35rem; font-weight: 650; margin-top: 0.2rem !important; }
  .spreadopt { display: flex; align-items: center; gap: 0.4rem 1rem; flex-wrap: wrap; margin-bottom: 1rem; }
  .spreadopt .hint { color: var(--muted); font-size: 0.9rem; }
  .merged { margin-top: 0.75rem; }
  .merged summary { cursor: pointer; min-height: 44px; display: flex; align-items: center; font-weight: 700; }
  .merged ul { margin: 0.25rem 0 0; padding-left: 1.2rem; }
  .chart { height: 360px; display: flex; }
  .qa { margin-top: 1rem; }
  .qa h2 { display: flex; gap: 0.4rem; align-items: center; font-size: 1.15rem; }
  .retention { margin-top: 1rem; }
  .danger-zone { margin-top: 2rem; padding-top: 1rem; border-top: 1px solid var(--border); }
</style>
