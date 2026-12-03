<script lang="ts">
  import { api } from '../lib/api';
  import { registerWhere } from '../lib/embed';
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
</script>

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
</style>
