<script lang="ts">
  // Per-session quality metrics for moderators: response rate and drop-off
  // per question, time to answer, quiz difficulty and discrimination, the
  // participation timeline and Q&A statistics. Figures for fewer than the
  // minimum group size arrive empty from the server and show as "–".
  import { api } from '../lib/api';
  import { discriminationLevel, insightsExportURL, insightsURL, timelinePath, type Insights, type SessionRef } from '../lib/breakdown';
  import { formatDateTime, formatNumber } from '../lib/format';
  import { errorText } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';
  import MoreFormats from './MoreFormats.svelte';
  import { extraFormats, type TableFormat } from '../lib/exportformats';

  let { id, sessions }: { id: string; sessions: SessionRef[] } = $props();
  const uid = 'si-' + Math.random().toString(36).slice(2, 9);
  let session = $state('');
  let data = $state<Insights | null>(null);
  let error = $state('');

  $effect(() => {
    const s = session;
    error = '';
    api.get<Insights>(insightsURL(id, s)).then(
      (d) => (data = d),
      (e) => {
        data = null;
        error = errorText(e, t('common.error'));
      },
    );
  });

  const pct = (v: number | undefined) => (v === undefined || v === null ? '–' : `${formatNumber(v, lang(), 1)} %`);
  const num = (v: number | undefined, d = 1) => (v === undefined || v === null ? '–' : formatNumber(v, lang(), d));
  const W = 640;
  const H = 160;
  let maxV = $derived(data ? Math.max(1, ...data.timeline.map((p) => Math.max(p.joins, p.answers))) : 1);
  let quiz = $derived(!!data?.questions.some((q) => q.difficulty !== undefined && q.difficulty !== null));
</script>

<section class="card si" aria-labelledby={uid}>
  <h2 id={uid}><Icon name="activity" /> {t('insights.title')}</h2>
  <p class="hint">{t('insights.intro')}</p>
  <div class="controls">
    <label class="field">
      <span>{t('analytics.session')}</span>
      <select bind:value={session}>
        <option value="">{t('breakdown.latest')}</option>
        {#each sessions as s (s.id)}<option value={s.id}>{s.label}</option>{/each}
      </select>
    </label>
    <div class="downloads" role="group" aria-label={t('results.downloads')}>
      <a class="btn" href={insightsExportURL(id, 'csv', session)} download><Icon name="download" size={18} />{t('results.exportCSV')}</a>
      <a class="btn" href={insightsExportURL(id, 'xlsx', session)} download><Icon name="download" size={18} />{t('results.exportXLSX')}</a>
      <MoreFormats formats={extraFormats} href={(f) => insightsExportURL(id, f as TableFormat, session)} />
    </div>
  </div>
  {#if error}
    <p class="error-text" role="alert">{error}</p>
  {:else if data}
    <p class="muted">{t('insights.summary', { joined: data.joined, participants: data.participants, session: data.session_label })}</p>
    {#if data.questions.length}
      <h3>{t('insights.quality')}</h3>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex (a scrollable table must be reachable by keyboard) -->
      <div class="scroll" tabindex="0" role="region" aria-label={t('common.scrollTable')}>
        <table class="data">
          <caption class="sr-only">{t('insights.quality')}</caption>
          <thead>
            <tr>
              <th scope="col">{t('analytics.question')}</th>
              <th scope="col" class="num">{t('insights.respondents')}</th>
              <th scope="col" class="num">{t('insights.responseRate')}</th>
              <th scope="col" class="num">{t('insights.retention')}</th>
              <th scope="col" class="num">{t('insights.dropOff')}</th>
              <th scope="col" class="num">{t('insights.medianTime')}</th>
              {#if quiz}
                <th scope="col" class="num">{t('insights.difficulty')}</th>
                <th scope="col" class="num">{t('insights.discrimination')}</th>
              {/if}
            </tr>
          </thead>
          <tbody>
            {#each data.questions as q (q.slide_id)}
              <tr>
                <th scope="row">{q.number}. {q.title}</th>
                <td class="num">{q.respondents}</td>
                <td class="num">
                  <span class="meter" aria-hidden="true"><span style:width="{Math.min(100, q.response_rate)}%"></span></span>
                  {pct(q.response_rate)}
                </td>
                <td class="num">{pct(q.retention)}</td>
                <td class="num">{q.drop_off ? pct(q.drop_off) : '–'}</td>
                <td class="num">{q.median_seconds === undefined || q.median_seconds === null ? '–' : t('insights.seconds', { n: num(q.median_seconds) })}</td>
                {#if quiz}
                  <td class="num">{q.difficulty === undefined || q.difficulty === null ? '–' : pct(q.difficulty)}</td>
                  <td class="num">
                    {num(q.discrimination, 2)}
                    {#if discriminationLevel(q.discrimination) !== 'none'}<span class="lvl {discriminationLevel(q.discrimination)}">{t('insights.disc.' + discriminationLevel(q.discrimination))}</span>{/if}
                  </td>
                {/if}
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <p class="hint">{t('insights.legend')}</p>
    {/if}

    {#if data.timeline.length > 1}
      {@const cap = t('insights.timelineCaption', { session: data.session_label })}
      <h3>{t('insights.timeline')}</h3>
      <figure class="chart">
        <svg viewBox="-36 -12 {W + 48} {H + 40}" role="img" aria-labelledby="{uid}-tl">
          <line class="axis" x1="0" y1={H} x2={W} y2={H} />
          <line class="axis" x1="0" y1="0" x2="0" y2={H} />
          <text class="tick" x="-6" y="4" text-anchor="end">{maxV}</text>
          <text class="tick" x="-6" y={H} text-anchor="end">0</text>
          <polyline class="answers" points={timelinePath(data.timeline, 'answers', W, H, maxV)} />
          <polyline class="joins" points={timelinePath(data.timeline, 'joins', W, H, maxV)} />
          <text class="tick" x="0" y={H + 18}>{formatDateTime(data.timeline[0].at, lang())}</text>
          <text class="tick" x={W} y={H + 18} text-anchor="end">{formatDateTime(data.timeline[data.timeline.length - 1].at, lang())}</text>
        </svg>
        <ul class="legend">
          <li><span class="sw answers"></span>{t('insights.answers')}</li>
          <li><span class="sw joins"></span>{t('insights.joins')}</li>
        </ul>
        <figcaption id="{uid}-tl">{cap}</figcaption>
      </figure>
      <details>
        <summary>{t('insights.timelineTable')}</summary>
        <!-- svelte-ignore a11y_no_noninteractive_tabindex (a scrollable table must be reachable by keyboard) -->
        <div class="scroll" tabindex="0" role="region" aria-label={t('common.scrollTable')}>
          <table class="data">
            <caption class="sr-only">{cap}</caption>
            <thead>
              <tr>
                <th scope="col">{t('insights.time')}</th>
                <th scope="col" class="num">{t('insights.joins')}</th>
                <th scope="col" class="num">{t('insights.answers')}</th>
              </tr>
            </thead>
            <tbody>
              {#each data.timeline as p (p.at)}
                <tr><th scope="row">{formatDateTime(p.at, lang())}</th><td class="num">{p.joins}</td><td class="num">{p.answers}</td></tr>
              {/each}
            </tbody>
          </table>
        </div>
      </details>
    {/if}

    <h3>{t('insights.qa')}</h3>
    {#if data.qa.questions}
      <dl class="stats">
        <div><dt>{t('insights.qaQuestions')}</dt><dd>{data.qa.questions}</dd></div>
        <div><dt>{t('insights.qaAnswered')}</dt><dd>{data.qa.answered} ({pct(data.qa.answered_rate)})</dd></div>
        <div><dt>{t('insights.qaPending')}</dt><dd>{data.qa.pending}</dd></div>
        <div><dt>{t('insights.qaHidden')}</dt><dd>{data.qa.hidden}</dd></div>
        <div><dt>{t('insights.qaUpvotes')}</dt><dd>{data.qa.upvotes} ({t('insights.qaMean', { n: num(data.qa.mean_upvotes) })})</dd></div>
        <div><dt>{t('insights.qaAskers')}</dt><dd>{data.qa.askers}</dd></div>
        <div><dt>{t('insights.qaVoters')}</dt><dd>{data.qa.voters}</dd></div>
      </dl>
      {#if data.qa.top.length}
        <h4>{t('insights.qaTop')}</h4>
        <ol class="top">
          {#each data.qa.top as q, i (i)}<li>{q.body} <span class="pill">{t('insights.votes', { count: q.votes })}</span></li>{/each}
        </ol>
      {/if}
    {:else}
      <p class="muted">{t('insights.qaNone')}</p>
    {/if}
  {:else}
    <span class="spinner" aria-hidden="true"></span>
  {/if}
</section>

<style>
  section.card { margin-bottom: 1rem; }
  h2 { font-size: 1.15rem; display: flex; gap: 0.4rem; align-items: center; margin: 0 0 0.5rem; }
  h3 { font-size: 1.02rem; margin: 1rem 0 0.4rem; }
  h4 { font-size: 0.95rem; margin: 0.75rem 0 0.3rem; }
  .controls { display: flex; flex-wrap: wrap; gap: 0 1rem; align-items: flex-end; }
  .controls .field { min-width: 14rem; flex: 0 1 20rem; }
  .downloads { display: flex; gap: 0.5rem; flex-wrap: wrap; margin-bottom: 1rem; }
  .scroll { overflow-x: auto; }
  .num { text-align: end; font-variant-numeric: tabular-nums; white-space: nowrap; }
  table.data th.num, table.data td.num { text-align: end; }
  table.data tbody th { text-transform: none; letter-spacing: normal; font-size: inherit; color: var(--text); font-weight: 650; }
  .meter { display: inline-block; width: 3.5rem; height: 0.5rem; background: var(--surface-3); border-radius: 999px; overflow: hidden; vertical-align: middle; margin-inline-end: 0.35rem; }
  .meter span { display: block; height: 100%; background: var(--primary); }
  .lvl { display: block; font-size: 0.8rem; color: var(--muted); }
  .lvl.negative { color: var(--danger); }
  .chart { margin: 0.5rem 0; }
  .chart svg { width: 100%; max-width: 760px; height: auto; display: block; }
  .chart figcaption { font-weight: 650; margin-top: 0.3rem; }
  .axis { stroke: var(--muted); stroke-width: 1; }
  .tick { fill: var(--muted); font-size: 12px; }
  polyline { fill: none; stroke-width: 2.5; }
  polyline.answers { stroke: var(--primary); }
  polyline.joins { stroke: var(--text); stroke-dasharray: 6 4; }
  .legend { list-style: none; display: flex; gap: 1rem; padding: 0; margin: 0.3rem 0 0; }
  .legend li { display: inline-flex; gap: 0.35rem; align-items: center; }
  .sw { width: 1.2rem; height: 0; border-top: 3px solid var(--primary); display: inline-block; }
  .sw.joins { border-top: 3px dashed var(--text); }
  details summary { cursor: pointer; min-height: 44px; display: flex; align-items: center; font-weight: 650; }
  .stats { display: grid; grid-template-columns: repeat(auto-fill, minmax(11rem, 1fr)); gap: 0.5rem 1rem; margin: 0; }
  .stats dt { color: var(--muted); font-size: 0.85rem; }
  .stats dd { margin: 0; font-weight: 700; font-variant-numeric: tabular-nums; }
  .top { margin: 0; padding-left: 1.2rem; }
  .top li { margin-bottom: 0.3rem; }
</style>
