<script lang="ts">
  // Organisation usage: sessions, participants and active presenters per
  // unit and period. Aggregates only; unit admins see their own units (the
  // server enforces the scope and audits exports).
  import { api } from '../../lib/api';
  import { unitTotals, usageQuery, type UsageReport } from '../../lib/breakdown';
  import { formatNumber } from '../../lib/format';
  import { unitOptions } from '../../lib/org';
  import type { UnitsView } from '../../lib/types';
  import { errorText } from '../../state/app.svelte';
  import { lang, t } from '../../state/i18n.svelte';
  import Icon from '../Icon.svelte';
  import MoreFormats from '../MoreFormats.svelte';
  import { extraFormats } from '../../lib/exportformats';

  let from = $state('');
  let to = $state('');
  let interval = $state<'day' | 'week' | 'month'>('month');
  let unit = $state('');
  let data = $state<UsageReport | null>(null);
  let error = $state('');
  let units = $state<{ id: string; label: string }[]>([]);
  api.get<UnitsView>('/api/v1/admin/units').then(
    (v) => (units = unitOptions(v.units ?? [])),
    () => {},
  );

  async function load() {
    error = '';
    try {
      data = await api.get<UsageReport>('/api/v1/admin/usage?' + usageQuery(from, to, interval, unit));
      from = data.from;
      to = data.to;
    } catch (e) {
      error = errorText(e, t('common.error'));
    }
  }
  load();

  function submit(e: SubmitEvent) {
    e.preventDefault();
    load();
  }

  const n = (v: number) => formatNumber(v, lang());
  const unitName = (name: string, id: string) => name || (id ? id : t('usage.noUnit'));
  let byUnit = $derived(data ? unitTotals(data.rows) : []);
  const W = 640;
  const H = 160;
  let maxS = $derived(data ? Math.max(1, ...data.totals.map((r) => r.sessions)) : 1);
</script>

<section class="card" aria-labelledby="usage-h">
  <h2 id="usage-h"><Icon name="activity" /> {t('usage.title')}</h2>
  <p class="hint">{t('usage.intro')}</p>
  <form class="controls" onsubmit={submit}>
    <label class="field"><span>{t('usage.from')}</span><input type="date" bind:value={from} /></label>
    <label class="field"><span>{t('usage.to')}</span><input type="date" bind:value={to} /></label>
    <label class="field">
      <span>{t('usage.interval')}</span>
      <select bind:value={interval}>
        <option value="day">{t('usage.day')}</option>
        <option value="week">{t('usage.week')}</option>
        <option value="month">{t('usage.month')}</option>
      </select>
    </label>
    <label class="field">
      <span>{t('org.unit')}</span>
      <select bind:value={unit}>
        <option value="">{t('usage.allUnits')}</option>
        {#each units as u (u.id)}<option value={u.id}>{u.label}</option>{/each}
      </select>
    </label>
    <button class="btn primary" type="submit"><Icon name="reset" size={18} />{t('usage.update')}</button>
  </form>
  {#if error}
    <p class="error-text" role="alert">{error}</p>
  {:else if data}
    <div class="downloads" role="group" aria-label={t('results.downloads')}>
      <a class="btn" href={'/api/v1/admin/usage/export/csv?' + usageQuery(data.from, data.to, data.interval, unit)} download><Icon name="download" size={18} />{t('results.exportCSV')}</a>
      <a class="btn" href={'/api/v1/admin/usage/export/xlsx?' + usageQuery(data.from, data.to, data.interval, unit)} download><Icon name="download" size={18} />{t('results.exportXLSX')}</a>
      <MoreFormats formats={extraFormats} href={(f) => `/api/v1/admin/usage/export/${f}?` + usageQuery(data!.from, data!.to, data!.interval, unit)} />
    </div>
    {#if !data.rows.length}
      <p class="muted">{t('usage.none')}</p>
    {:else}
      {@const step = W / Math.max(1, data.totals.length)}
      <figure class="chart">
        <svg viewBox="-36 -12 {W + 48} {H + 40}" role="img" aria-labelledby="usage-cap">
          <line class="axis" x1="0" y1={H} x2={W} y2={H} />
          <text class="tick" x="-6" y="4" text-anchor="end">{maxS}</text>
          <text class="tick" x="-6" y={H} text-anchor="end">0</text>
          {#each data.totals as r, i (r.period)}
            <rect class="bar" x={i * step + step * 0.15} width={Math.max(1, step * 0.7)} y={H - (r.sessions / maxS) * H} height={(r.sessions / maxS) * H} />
          {/each}
          <text class="tick" x="0" y={H + 18}>{data.totals[0]?.period}</text>
          <text class="tick" x={W} y={H + 18} text-anchor="end">{data.totals[data.totals.length - 1]?.period}</text>
        </svg>
        <figcaption id="usage-cap">{t('usage.chart', { from: data.from, to: data.to })}</figcaption>
      </figure>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex (a scrollable table must be reachable by keyboard) -->
      <div class="scroll" tabindex="0" role="region" aria-label={t('common.scrollTable')}>
        <table class="data">
          <caption>{t('usage.perPeriod')}</caption>
          <thead>
            <tr>
              <th scope="col">{t('usage.period')}</th>
              <th scope="col" class="num">{t('usage.sessions')}</th>
              <th scope="col" class="num">{t('usage.participants')}</th>
              <th scope="col" class="num">{t('usage.presenters')}</th>
            </tr>
          </thead>
          <tbody>
            {#each data.totals as r (r.period)}
              <tr><th scope="row">{r.period}</th><td class="num">{n(r.sessions)}</td><td class="num">{n(r.participants)}</td><td class="num">{n(r.presenters)}</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex (a scrollable table must be reachable by keyboard) -->
      <div class="scroll" tabindex="0" role="region" aria-label={t('common.scrollTable')}>
        <table class="data">
          <caption>{t('usage.perUnit')}</caption>
          <thead>
            <tr>
              <th scope="col">{t('org.unit')}</th>
              <th scope="col" class="num">{t('usage.sessions')}</th>
              <th scope="col" class="num">{t('usage.participants')}</th>
            </tr>
          </thead>
          <tbody>
            {#each byUnit as r (r.unit_id)}
              <tr><th scope="row">{unitName(r.unit, r.unit_id)}</th><td class="num">{n(r.sessions)}</td><td class="num">{n(r.participants)}</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
      <details>
        <summary>{t('usage.detail')}</summary>
        <!-- svelte-ignore a11y_no_noninteractive_tabindex (a scrollable table must be reachable by keyboard) -->
        <div class="scroll" tabindex="0" role="region" aria-label={t('common.scrollTable')}>
          <table class="data">
            <caption class="sr-only">{t('usage.detail')}</caption>
            <thead>
              <tr>
                <th scope="col">{t('usage.period')}</th>
                <th scope="col">{t('org.unit')}</th>
                <th scope="col" class="num">{t('usage.sessions')}</th>
                <th scope="col" class="num">{t('usage.participants')}</th>
                <th scope="col" class="num">{t('usage.presenters')}</th>
              </tr>
            </thead>
            <tbody>
              {#each data.rows as r (r.period + r.unit_id)}
                <tr><th scope="row">{r.period}</th><td>{unitName(r.unit, r.unit_id)}</td><td class="num">{n(r.sessions)}</td><td class="num">{n(r.participants)}</td><td class="num">{n(r.presenters)}</td></tr>
              {/each}
            </tbody>
          </table>
        </div>
      </details>
      <p class="hint">{t('usage.note')}</p>
    {/if}
  {:else}
    <span class="spinner" aria-hidden="true"></span>
  {/if}
</section>

<style>
  h2 { font-size: 1.15rem; display: flex; gap: 0.4rem; align-items: center; margin: 0 0 0.5rem; }
  .controls { display: flex; flex-wrap: wrap; gap: 0 1rem; align-items: flex-end; }
  .controls .field { min-width: 10rem; flex: 0 1 14rem; }
  .controls .btn { margin-bottom: 1rem; }
  .downloads { display: flex; gap: 0.5rem; flex-wrap: wrap; margin-bottom: 1rem; }
  .scroll { overflow-x: auto; margin-bottom: 1rem; }
  table caption { text-align: start; font-weight: 650; padding: 0.3rem 0; }
  .num { text-align: end; font-variant-numeric: tabular-nums; }
  table.data th.num, table.data td.num { text-align: end; }
  table.data tbody th { text-transform: none; letter-spacing: normal; font-size: inherit; color: var(--text); font-weight: 650; }
  .chart { margin: 0.5rem 0 1rem; }
  .chart svg { width: 100%; max-width: 760px; height: auto; display: block; }
  .chart figcaption { font-weight: 650; margin-top: 0.3rem; }
  .axis { stroke: var(--muted); stroke-width: 1; }
  .tick { fill: var(--muted); font-size: 12px; }
  .bar { fill: var(--primary); }
  details summary { cursor: pointer; min-height: 44px; display: flex; align-items: center; font-weight: 650; }
</style>
