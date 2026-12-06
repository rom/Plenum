<script lang="ts">
  import { ask } from '../state/ask.svelte';
  import { untrack } from 'svelte';
  import { api } from '../lib/api';
  import { errorText, toast } from '../state/app.svelte';
  import { t, lang } from '../state/i18n.svelte';
  import { formatDateTime } from '../lib/format';
  import Shell from '../components/Shell.svelte';
  import Icon from '../components/Icon.svelte';
  import MoreFormats from '../components/MoreFormats.svelte';
  import { extraFormats, type TableFormat } from '../lib/exportformats';
  import SessionInsights from '../components/SessionInsights.svelte';
  import SpreadView from '../components/SpreadView.svelte';
  import { occurrencePair } from '../lib/schedule';
  import {
    analyticsExportURL,
    arrows,
    bars,
    compareURL,
    defaultPair,
    direction,
    distributionText,
    figureRows,
    formatDelta,
    formatValue,
    refOptions,
    series,
    sessionLabel,
    trendMetrics,
    trendURL,
    type AnalyticsOverview,
    type Comparison,
    type Row,
    type Trend,
    type Value,
  } from '../lib/analytics';

  let props: { id: string } = $props();
  const id = untrack(() => props.id);

  let data = $state<AnalyticsOverview | null>(null);
  let error = $state('');
  let a = $state('');
  let b = $state('');
  let cmp = $state<Comparison | null>(null);
  let cmpError = $state('');
  let slide = $state('');
  let by = $state<'session' | 'cohort'>('session');
  let trend = $state<Trend | null>(null);
  let metric = $state('');
  let edits = $state<Record<string, { label: string; cohort: string }>>({});
  let busy = $state(false);
  // "Show spread" in the comparison: each group's spread side by side.
  let withSpread = $state(false);

  async function load() {
    try {
      const d = await api.get<AnalyticsOverview>(`/api/v1/presentations/${id}/analytics`);
      edits = Object.fromEntries(d.sessions.map((s) => [s.id, { label: s.label, cohort: s.cohort }]));
      const refs = new Set(refOptions(d.sessions, d.cohorts, () => '').map((o) => o.value));
      // ?session=<id> (a scheduled occurrence): compare it with the one before.
      const qs = new URLSearchParams(location.search);
      const asked = [qs.get('a') ?? '', qs.get('b') ?? ''];
      // ?a=&b= (two sessions picked in the Sessions list).
      const pair: [string, string] | null = !data && refs.has(asked[0]) && refs.has(asked[1]) ? [asked[0], asked[1]] : null;
      const focus = pair ?? (!data ? occurrencePair(d.sessions, qs.get('session') ?? '') : null);
      if (focus) [a, b] = focus;
      else if (!refs.has(a) || !refs.has(b)) {
        const pair = defaultPair(d.sessions);
        [a, b] = pair ?? ['', ''];
      }
      if (!d.questions.some((q) => q.slide_id === slide)) slide = d.questions[0]?.slide_id ?? '';
      data = d;
    } catch (e) {
      error = errorText(e, t('common.error'));
    }
  }
  load();

  $effect(() => {
    const [x, y] = [a, b];
    if (!data || !x || !y) return;
    cmpError = '';
    api.get<Comparison>(compareURL(id, x, y)).then(
      (c) => (cmp = c),
      (e) => (cmpError = errorText(e, t('common.error'))),
    );
  });

  $effect(() => {
    const [s, g] = [slide, by];
    if (!data || !s || !data.sessions.length) return;
    api.get<Trend>(trendURL(id, s, g)).then(
      (tr) => {
        trend = tr;
        const keys = trendMetrics(tr.points);
        if (!keys.some((k) => k.key === metric)) metric = keys.find((k) => !!k.item)?.key ?? keys.find((k) => k.key !== 'respondents')?.key ?? keys[0]?.key ?? '';
      },
      () => (trend = null),
    );
  });

  const metricNames = (): Record<string, string> => ({
    respondents: t('analytics.metric.respondents'),
    participation: t('analytics.metric.participation'),
    share: t('analytics.metric.share'),
    mean: t('analytics.metric.mean'),
    score: t('analytics.metric.score'),
    correct: t('analytics.metric.correct'),
    count: t('analytics.metric.count'),
    before_mean: t('analytics.metric.before_mean'),
    after_mean: t('analytics.metric.after_mean'),
    before_share: t('analytics.metric.before_share'),
    after_share: t('analytics.metric.after_share'),
    win_rate: t('analytics.metric.win_rate'),
    x_mean: t('analytics.metric.x_mean'),
    y_mean: t('analytics.metric.y_mean'),
    confident: t('analytics.metric.confident'),
  });
  function figureName(v: Pick<Value, 'item' | 'metric'>): string {
    const m = metricNames()[v.metric] ?? v.metric;
    return v.item ? `${v.item} — ${m}` : m;
  }
  const dirText = (r: Row) => ({ up: t('analytics.up'), down: t('analytics.down'), same: t('analytics.same'), none: '' })[direction(r.delta)];

  let options = $derived(data ? refOptions(data.sessions, data.cohorts, (s, k) => t('analytics.round', { session: s, round: k })) : []);
  let metrics = $derived(trend ? trendMetrics(trend.points) : []);
  let chosen = $derived(metrics.find((m) => m.key === metric));
  let points = $derived(trend && metric ? series(trend.points, metric) : []);
  const W = 640;
  const H = 220;
  let chart = $derived(bars(points, chosen?.metric ?? 'mean', W, H));
  let question = $derived(data?.questions.find((q) => q.slide_id === slide));

  async function save(sid: string) {
    try {
      await api.put(`/api/v1/presentations/${id}/sessions/${sid}`, edits[sid]);
      toast(t('common.saved'));
      await load();
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }

  async function newSession() {
    if (!(await ask(t('analytics.newSessionConfirm'), { confirm: t('analytics.newSession') }))) return;
    busy = true;
    try {
      await api.post(`/api/v1/presentations/${id}/sessions`, {});
      toast(t('common.saved'));
      a = '';
      await load();
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    } finally {
      busy = false;
    }
  }
</script>

<Shell wide>
  {#if error}
    <p class="error-text">{error}</p>
  {:else if !data}
    <div class="center pad" aria-busy="true"><span class="spinner"></span><span class="sr-only">{t('common.loading')}</span></div>
  {:else}
    <div class="head">
      <div>
        <h1>{t('analytics.title')}: {data.presentation.title}</h1>
        <p class="muted">{t('analytics.intro')}</p>
        <p class="muted"><Icon name="shield" size={16} /> {t('analytics.privacy', { min: data.min_group })}</p>
      </div>
      <span class="spacer"></span>
      <a class="btn" href="/results/{id}"><Icon name="bars" size={18} />{t('analytics.back')}</a>
    </div>

    <section class="card" aria-labelledby="h-sessions">
      <div class="sec-head">
        <h2 id="h-sessions"><Icon name="list" /> {t('analytics.sessions')}</h2>
        <span class="spacer"></span>
        {#if data.can_present}
          <button class="btn" disabled={busy} onclick={newSession}><Icon name="plus" size={18} />{t('analytics.newSession')}</button>
        {/if}
      </div>
      {#if !data.sessions.length}
        <p class="muted">{t('analytics.none')}</p>
      {:else}
        {#if data.can_edit}<p class="hint">{t('analytics.cohortHint')}</p>{/if}
        <div class="scroll">
          <table class="data">
            <caption class="sr-only">{t('analytics.sessions')}</caption>
            <thead>
              <tr>
                <th scope="col">{t('analytics.session')}</th>
                <th scope="col">{t('analytics.label')}</th>
                <th scope="col">{t('analytics.cohort')}</th>
                <th scope="col">{t('analytics.started')}</th>
                <th scope="col">{t('analytics.ended')}</th>
                <th scope="col" class="num">{t('analytics.participants')}</th>
                <th scope="col" class="num">{t('analytics.rounds')}</th>
                {#if data.can_edit}<th scope="col"><span class="sr-only">{t('common.save')}</span></th>{/if}
              </tr>
            </thead>
            <tbody>
              {#each data.sessions as s (s.id)}
                <tr>
                  <th scope="row">#{s.seq}</th>
                  {#if data.can_edit && edits[s.id]}
                    <td><input class="cell" maxlength="80" bind:value={edits[s.id].label} aria-label={t('analytics.labelFor', { session: s.seq })} /></td>
                    <td><input class="cell" maxlength="80" list="cohort-list" bind:value={edits[s.id].cohort} aria-label={t('analytics.cohortFor', { session: s.seq })} /></td>
                  {:else}
                    <td>{s.label || '–'}</td>
                    <td>{s.cohort || '–'}</td>
                  {/if}
                  <td>{formatDateTime(s.started_at, lang())}</td>
                  <td>{#if s.open}<span class="pill ok">{t('analytics.open')}</span>{:else}{formatDateTime(s.ended_at, lang())}{/if}</td>
                  <td class="num">{s.participants}{#if s.suppressed && s.participants > 0}<span class="pill small" title={t('analytics.hidden', { min: data.min_group })}>{t('analytics.small')}</span>{/if}</td>
                  <td class="num">{s.rounds}</td>
                  {#if data.can_edit}
                    <td><button class="btn" onclick={() => save(s.id)}>{t('common.save')}<span class="sr-only"> {t('analytics.session')} #{s.seq}</span></button></td>
                  {/if}
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
        <datalist id="cohort-list">
          {#each data.cohorts as c (c.label)}<option value={c.label}></option>{/each}
        </datalist>
        {#if data.cohorts.length}
          <h3 class="sub">{t('analytics.cohorts')}</h3>
          <ul class="cohorts">
            {#each data.cohorts as c (c.label)}
              <li><strong>{c.label}</strong>: {t('analytics.sessionsN', { count: c.sessions })}, {t('analytics.participantsN', { count: c.participants })}</li>
            {/each}
          </ul>
        {/if}
      {/if}
    </section>

    {#if data.sessions.length}
      <SessionInsights {id} sessions={data.sessions.map((s) => ({ id: s.id, seq: s.seq, label: s.label ? `#${s.seq} ${s.label}` : `#${s.seq}`, started_at: s.started_at }))} />

      <section class="card" aria-labelledby="h-compare">
        <h2 id="h-compare"><Icon name="activity" /> {t('analytics.compare')}</h2>
        <p class="hint">{t('analytics.compareHint')}</p>
        <div class="controls">
          {#each [{ label: t('analytics.groupA'), id: 'ref-a' }, { label: t('analytics.groupB'), id: 'ref-b' }] as sel, i (sel.id)}
            <label class="field">
              <span>{sel.label}</span>
              {#if i === 0}
                <select id={sel.id} bind:value={a}>{@render refs()}</select>
              {:else}
                <select id={sel.id} bind:value={b}>{@render refs()}</select>
              {/if}
            </label>
          {/each}
          <div class="downloads" role="group" aria-label={t('results.downloads')}>
            <a class="btn" href={analyticsExportURL(id, 'csv', a, b)} download><Icon name="download" size={18} />{t('results.exportCSV')}</a>
            <a class="btn" href={analyticsExportURL(id, 'xlsx', a, b)} download><Icon name="download" size={18} />{t('results.exportXLSX')}</a>
            <MoreFormats formats={extraFormats} href={(f) => analyticsExportURL(id, f as TableFormat, a, b)} />
          </div>
        </div>
        {#if cmpError}
          <p class="error-text">{cmpError}</p>
        {:else if cmp}
          <p class="groups">
            <span><strong>A</strong> {cmp.a.label} · {t('analytics.participantsN', { count: cmp.a.participants })}</span>
            <span><strong>B</strong> {cmp.b.label} · {t('analytics.participantsN', { count: cmp.b.participants })}</span>
          </p>
          <label class="check"><input type="checkbox" bind:checked={withSpread} />{t('spread.show')}</label>
          <ol class="qlist">
            {#each cmp.questions as q (q.slide_id)}
              <li class="q">
                <h3>{q.number}. {q.title}</h3>
                {#if q.a.suppressed || q.b.suppressed}
                  <p class="note"><Icon name="shield" size={16} /> {t('analytics.hidden', { min: data.min_group })}</p>
                {/if}
                <div class="scroll">
                  <table class="data cmp">
                    <caption class="sr-only">{q.number}. {q.title}</caption>
                    <thead>
                      <tr>
                        <th scope="col">{t('analytics.figure')}</th>
                        <th scope="col" class="num">A</th>
                        <th scope="col" class="num">B</th>
                        <th scope="col" class="num">{t('analytics.change')}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {#each figureRows(q.rows) as r (r.key)}
                        <tr>
                          <th scope="row">{figureName(r)}</th>
                          <td class="num">{formatValue(r.a, r.metric, lang())}</td>
                          <td class="num">{formatValue(r.b, r.metric, lang())}</td>
                          <td class="num delta {direction(r.delta)}">
                            <span aria-hidden="true">{arrows[direction(r.delta)]}</span>
                            {formatDelta(r.delta, r.metric, lang())}
                            {#if dirText(r)}<span class="sr-only">({dirText(r)})</span>{/if}
                          </td>
                        </tr>
                      {/each}
                    </tbody>
                  </table>
                </div>
                {#if withSpread && (q.a.spread || q.b.spread)}
                  <div class="spreads">
                    {#each [{ g: 'A', r: q.a, label: cmp.a.label }, { g: 'B', r: q.b, label: cmp.b.label }] as side (side.g)}
                      {#if side.r.spread}
                        <SpreadView spread={side.r.spread} lang={lang()} caption={side.g + ' · ' + side.label} />
                      {:else}
                        <p class="note">{side.g}: {t('analytics.hidden', { min: data.min_group })}</p>
                      {/if}
                    {/each}
                  </div>
                {/if}
                {#if q.a.statements?.length || q.b.statements?.length}
                  <dl class="dist">
                    {#each q.a.statements ?? q.b.statements ?? [] as st, i (st.id)}
                      <dt>{st.label} — {t('analytics.distribution')}</dt>
                      <dd>A: {distributionText(q.a.statements?.[i])}</dd>
                      <dd>B: {distributionText(q.b.statements?.[i])}</dd>
                    {/each}
                  </dl>
                {/if}
              </li>
            {/each}
          </ol>
        {/if}
      </section>

      <section class="card" aria-labelledby="h-trend">
        <h2 id="h-trend"><Icon name="bars" /> {t('analytics.trend')}</h2>
        <p class="hint">{t('analytics.trendHint')}</p>
        <div class="controls">
          <label class="field">
            <span>{t('analytics.question')}</span>
            <select bind:value={slide}>
              {#each data.questions as q (q.slide_id)}<option value={q.slide_id}>{q.number}. {q.title}</option>{/each}
            </select>
          </label>
          <label class="field">
            <span>{t('analytics.metric')}</span>
            <select bind:value={metric}>
              {#each metrics as m (m.key)}<option value={m.key}>{figureName(m)}</option>{/each}
            </select>
          </label>
          <label class="field">
            <span>{t('analytics.by')}</span>
            <select bind:value={by}>
              <option value="session">{t('analytics.bySession')}</option>
              <option value="cohort" disabled={!data.cohorts.length}>{t('analytics.byCohort')}</option>
            </select>
          </label>
        </div>
        {#if trend && chosen && points.length}
          {@const caption = t('analytics.chartLabel', { metric: figureName(chosen), question: question ? `${question.number}. ${question.title}` : '' })}
          <figure class="chart">
            <svg viewBox="-40 -24 {W + 60} {H + 64}" role="img" aria-labelledby="trend-cap">
              <line class="axis" x1="0" y1={H} x2={W} y2={H} />
              <line class="axis" x1="0" y1="0" x2="0" y2={H} />
              <text class="tick" x="-6" y="4" text-anchor="end">{formatValue(chart.max, chosen.metric, lang())}</text>
              <text class="tick" x="-6" y={H} text-anchor="end">0</text>
              {#each chart.bars as bar, i (i)}
                {#if points[i].value === null}
                  <rect class="gap" x={bar.x} y={H - 24} width={bar.width} height="24" />
                {:else}
                  <rect class="bar" x={bar.x} y={bar.y} width={bar.width} height={Math.max(1, bar.height)} />
                {/if}
                <text class="val" x={bar.x + bar.width / 2} y={(points[i].value === null ? H - 24 : bar.y) - 6} text-anchor="middle">{formatValue(bar.value, chosen.metric, lang())}</text>
                <text class="lbl" x={bar.x + bar.width / 2} y={H + 18} text-anchor="middle">{bar.label.length > 14 ? bar.label.slice(0, 13) + '…' : bar.label}</text>
              {/each}
            </svg>
            <figcaption id="trend-cap">{caption}</figcaption>
          </figure>
          <div class="scroll">
            <table class="data">
              <caption class="sr-only">{caption}</caption>
              <thead>
                <tr>
                  <th scope="col">{by === 'cohort' ? t('analytics.cohort') : t('analytics.session')}</th>
                  <th scope="col">{t('analytics.started')}</th>
                  <th scope="col" class="num">{t('analytics.participants')}</th>
                  <th scope="col" class="num">{figureName(chosen)}</th>
                </tr>
              </thead>
              <tbody>
                {#each points as p, i (i)}
                  <tr>
                    <th scope="row">{p.label}</th>
                    <td>{formatDateTime(p.startedAt ?? 0, lang())}</td>
                    <td class="num">{p.participants}</td>
                    <td class="num">{formatValue(p.value, chosen.metric, lang())}{#if p.suppressed}<span class="muted gapnote">({t('analytics.small')})</span>{/if}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {:else}
          <p class="muted">{t('analytics.noData')}</p>
        {/if}
      </section>
    {/if}
  {/if}
</Shell>

{#snippet refs()}
  <optgroup label={t('analytics.sessions')}>
    {#each options.filter((o) => o.kind === 'session') as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
  </optgroup>
  {#if options.some((o) => o.kind === 'round')}
    <optgroup label={t('analytics.rounds')}>
      {#each options.filter((o) => o.kind === 'round') as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
    </optgroup>
  {/if}
  {#if options.some((o) => o.kind === 'cohort')}
    <optgroup label={t('analytics.cohorts')}>
      {#each options.filter((o) => o.kind === 'cohort') as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
    </optgroup>
  {/if}
{/snippet}

<style>
  .pad { padding: 3rem; }
  .head { display: flex; align-items: flex-start; gap: 0.6rem; flex-wrap: wrap; margin-bottom: 1rem; }
  .head h1 { margin: 0 0 0.4rem; }
  .head p { margin: 0 0 0.3rem; max-width: 70ch; display: flex; gap: 0.35rem; align-items: center; }
  section.card { margin-bottom: 1rem; }
  h2 { font-size: 1.15rem; display: flex; gap: 0.4rem; align-items: center; margin: 0 0 0.5rem; }
  .sec-head { display: flex; align-items: center; gap: 0.6rem; flex-wrap: wrap; }
  .sec-head h2 { margin: 0; }
  .sub { font-size: 1rem; margin: 1rem 0 0.3rem; }
  .cohorts { margin: 0; padding-left: 1.2rem; }
  .scroll { overflow-x: auto; }
  .num { text-align: end; font-variant-numeric: tabular-nums; }
  table.data th.num, table.data td.num { text-align: end; }
  .pill.small, .gapnote { margin-inline-start: 0.4rem; }
  table.data tbody th { text-transform: none; letter-spacing: normal; font-size: inherit; color: var(--text); font-weight: 650; }
  .cell { min-height: 44px; min-width: 9rem; }
  .controls { display: flex; flex-wrap: wrap; gap: 0 1rem; align-items: flex-end; }
  .controls .field { min-width: 14rem; flex: 1 1 14rem; }
  .downloads { display: flex; gap: 0.5rem; flex-wrap: wrap; margin-bottom: 1rem; }
  .groups { display: flex; gap: 1.5rem; flex-wrap: wrap; }
  .qlist { list-style: none; padding: 0; margin: 0; display: grid; gap: 1.25rem; }
  .q h3 { font-size: 1.02rem; margin: 0 0 0.4rem; }
  .note { display: flex; gap: 0.35rem; align-items: center; color: var(--muted); margin: 0 0 0.4rem; }
  .delta { white-space: nowrap; font-weight: 650; }
  .dist { margin: 0.5rem 0 0; font-size: 0.9rem; }
  .dist dt { font-weight: 650; margin-top: 0.3rem; }
  .dist dd { margin: 0 0 0 1rem; font-variant-numeric: tabular-nums; }
  .chart { margin: 0.5rem 0 1rem; }
  .chart svg { width: 100%; max-width: 760px; height: auto; display: block; }
  .chart figcaption { font-weight: 650; margin-top: 0.3rem; }
  .axis { stroke: var(--muted); stroke-width: 1; }
  .bar { fill: var(--primary); }
  .gap { fill: none; stroke: var(--muted); stroke-dasharray: 4 3; stroke-width: 1.5; }
  .tick, .lbl { fill: var(--muted); font-size: 12px; }
  .val { fill: var(--text); font-size: 13px; font-weight: 700; }
  table caption { text-align: start; font-weight: 650; padding: 0.3rem 0; }
  .spreads { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 22rem), 1fr)); gap: 1rem; margin-top: 0.6rem; }
</style>
