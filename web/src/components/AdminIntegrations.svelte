<script lang="ts">
  import { api } from '../lib/api';
  import { registerWhere } from '../lib/embed';
  import { fixMessage, groupKey, testMessage, worst, type CheckResult, type CheckStatus, type ChecksReport } from '../lib/integrations';
  import type { IntegrationsOverview } from '../lib/types';
  import { errorText } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  // Admin, Integrations: status of each integration, downloads of the
  // packages and what to register with each vendor (docs/INTEGRATIONS.md).
  let data = $state<IntegrationsOverview | null>(null);
  let error = $state('');
  api
    .get<IntegrationsOverview>('/api/v1/admin/integrations')
    .then((d) => (data = d))
    .catch((e) => (error = errorText(e, t('common.error'))));

  // Set-up checks: run on the server without network calls; "Test" makes
  // one short outbound request that the administrator asked for.
  let checks = $state<ChecksReport | null>(null);
  let checksError = $state('');
  let checking = $state(false);
  let tests = $state<Record<string, { status: CheckStatus; detail?: string } | 'running'>>({});
  async function runChecks() {
    checking = true;
    checksError = '';
    try {
      checks = await api.get<ChecksReport>('/api/v1/admin/integrations/checks');
    } catch (e) {
      checksError = errorText(e, t('common.error'));
    } finally {
      checking = false;
    }
  }
  runChecks();

  async function runTest(c: CheckResult) {
    tests[c.id] = 'running';
    try {
      tests[c.id] = await api.post<{ status: CheckStatus; detail?: string }>('/api/v1/admin/integrations/checks/' + encodeURIComponent(c.id) + '/test', {});
    } catch (e) {
      tests[c.id] = { status: 'fail', detail: errorText(e, '') };
    }
  }
  const statusIcon: Record<CheckStatus, string> = { pass: 'check', warn: 'shield', fail: 'x' };
  const statusKey: Record<CheckStatus, string> = { pass: 'integrations.checkPass', warn: 'integrations.checkWarn', fail: 'integrations.checkFail' };
</script>

<section class="card checks" aria-labelledby="checks-title" aria-busy={checking}>
  <div class="checks-head">
    <h2 id="checks-title"><Icon name="check" /> {t('integrations.checks')}</h2>
    <button class="btn sm" type="button" onclick={runChecks} disabled={checking}><Icon name="reset" size={16} />{t('integrations.checksRun')}</button>
  </div>
  <p class="muted">{t('integrations.checksIntro')}</p>
  {#if checksError}<p class="error-text" role="alert">{checksError}</p>{/if}
  {#if checks}
    <p role="status" aria-live="polite" class="summary">{t('integrations.checksSummary', { pass: checks.summary.pass, warn: checks.summary.warn, fail: checks.summary.fail })}</p>
    {#each checks.groups as g (g.id)}
      {@const w = worst(g.checks)}
      <details class="group" open={w !== 'pass'}>
        <summary><span class="pill st-{w}"><Icon name={statusIcon[w]} size={14} />{t(statusKey[w])}</span> <strong>{t(groupKey(g.id))}</strong></summary>
        <ul class="checklist">
          {#each g.checks as c (c.id)}
            {@const tr = tests[c.id]}
            <li class="st-{c.status}">
              <span class="pill st-{c.status}"><Icon name={statusIcon[c.status]} size={14} />{t(statusKey[c.status])}</span>
              <div class="body">
                <strong>{t('check.' + c.id)}</strong>
                {#if c.status !== 'pass'}{@const fm = fixMessage(c)}<p class="fix">{t(fm.key, fm.params)}</p>{/if}
                <p class="links">
                  <a href={c.doc} target="_blank" rel="noopener noreferrer" aria-label={t('integrations.checkDocFor', { name: t('check.' + c.id) })}>{t('integrations.checkDoc')}</a>
                  {#if c.test}
                    <button class="btn sm ghost" type="button" disabled={tr === 'running'} onclick={() => runTest(c)} aria-label={t('integrations.checkTestFor', { name: t('check.' + c.id) })}>{t('integrations.checkTest')}</button>
                  {/if}
                </p>
                {#if c.test}
                  <p class="test" role="status" aria-live="polite">
                    {#if tr === 'running'}{t('integrations.checkTesting')}
                    {:else if tr}{@const m = testMessage(tr)}<span class="pill st-{tr.status}"><Icon name={statusIcon[tr.status]} size={14} />{t(statusKey[tr.status])}</span> {t(m.key, m.params)}{/if}
                  </p>
                {/if}
              </div>
            </li>
          {/each}
        </ul>
      </details>
    {/each}
  {:else if checking}
    <div class="center" aria-busy="true"><span class="spinner"></span><span class="sr-only">{t('common.loading')}</span></div>
  {/if}
</section>

{#if error}
  <p class="error-text" role="alert">{error}</p>
{:else if !data}
  <div class="center" aria-busy="true"><span class="spinner"></span><span class="sr-only">{t('common.loading')}</span></div>
{:else}
  {@const d = data}
  <section class="card">
    <h2><Icon name="globe" /> {t('integrations.host')}</h2>
    <dl class="kv">
      <dt>{t('integrations.publicURL')}</dt><dd><code>{d.public_url}</code></dd>
      <dt>{t('integrations.domain')}</dt><dd><code>{d.host}</code></dd>
      <dt>HTTPS</dt><dd>{d.https ? '✓' : '✗'}</dd>
      <dt>HSTS</dt><dd>{d.hsts ? '✓' : '✗'}</dd>
      <dt>{t('integrations.embed')}</dt><dd>{d.embed ? t('integrations.enabled') : t('integrations.disabled')} · {t('integrations.ttlDays', { count: Math.round(d.embed_ttl_hours / 24) })}</dd>
      <dt>{t('integrations.presentFrom')}</dt><dd>{d.present_from ? t('integrations.enabled') : t('integrations.disabled')}{#if d.present_from} · <code>{d.allowed_hosts.join(', ')}</code>{/if}</dd>
    </dl>
    {#if !d.https}<p class="warn" role="note"><Icon name="shield" size={16} /> {t('integrations.needsHttps')}</p>{/if}
    <details>
      <summary>{t('integrations.frameAncestors')}</summary>
      <p class="muted">{t('integrations.frameAncestorsHelp')}</p>
      <ul class="hosts">{#each d.frame_ancestors as h (h)}<li><code>{h}</code></li>{/each}</ul>
    </details>
  </section>
  <div class="table-wrap card">
    <table class="data">
      <caption class="sr-only">{t('integrations.title')}</caption>
      <thead><tr><th scope="col">{t('integrations.name')}</th><th scope="col">{t('admin.status')}</th><th scope="col">{t('integrations.downloads')}</th><th scope="col">{t('integrations.register')}</th></tr></thead>
      <tbody>
        {#each d.integrations as i (i.id)}
          <tr>
            <td><strong>{t('integrations.' + i.id)}</strong>{#if i.app_id}<br /><small class="muted">ID <code>{i.app_id}</code></small>{/if}</td>
            <td>
              {#if !i.enabled}<span class="pill">{t('integrations.disabled')}</span>
              {:else if i.valid}<span class="pill ok">{t('integrations.ready')}</span>
              {:else}<span class="pill live">{t('integrations.invalid')}</span><br /><small>{i.error}</small>{/if}
            </td>
            <td>
              {#if i.enabled}
                {#each i.files as f (f.url)}<a class="btn sm" href={f.url} download={f.name.endsWith('.html') ? undefined : f.name}><Icon name="download" size={16} />{f.name}</a> {/each}
              {/if}
            </td>
            <td><a href={registerWhere(i.id)} target="_blank" rel="noopener noreferrer">{registerWhere(i.id).replace('https://', '')}</a></td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
  <p class="muted">{t('integrations.guide')}</p>
{/if}

<style>
  h2 { display: flex; align-items: center; gap: 0.5rem; font-size: 1.1rem; }
  .kv { display: grid; grid-template-columns: auto 1fr; gap: 0.35rem 1rem; margin: 0 0 0.6rem; }
  .kv dt { color: var(--muted); }
  .kv dd { margin: 0; font-weight: 650; word-break: break-all; }
  .table-wrap { padding: 0; overflow: auto; }
  .hosts { columns: 2; margin: 0.4rem 0 0; }
  .warn { color: var(--danger); display: flex; align-items: center; gap: 0.4rem; }
  td .btn { margin: 0.15rem 0; }
  .checks-head { display: flex; align-items: center; justify-content: space-between; gap: 0.6rem; flex-wrap: wrap; }
  .checks-head h2 { margin: 0; }
  .summary { font-weight: 650; }
  .group { border-top: 1px solid var(--border); padding: 0.4rem 0; }
  .group summary { cursor: pointer; display: flex; gap: 0.5rem; align-items: center; padding: 0.3rem 0; }
  .checklist { list-style: none; margin: 0.3rem 0 0.4rem; padding: 0; display: grid; gap: 0.6rem; }
  .checklist li { display: grid; grid-template-columns: 7.5rem 1fr; gap: 0.6rem; align-items: start; }
  .checklist p { margin: 0.15rem 0 0; }
  .links { display: flex; gap: 0.6rem; align-items: center; flex-wrap: wrap; }
  .pill { display: inline-flex; gap: 0.3rem; align-items: center; }
  .pill.st-pass { background: color-mix(in srgb, var(--success) 10%, var(--surface)); color: color-mix(in srgb, var(--success) 80%, var(--text)); }
  .pill.st-warn { background: var(--surface-3); color: var(--text); outline: 1px dashed currentColor; }
  .pill.st-fail { background: color-mix(in srgb, var(--danger) 10%, var(--surface)); color: color-mix(in srgb, var(--danger) 85%, var(--text)); }
</style>
