<script lang="ts">
  import { ask } from '../state/ask.svelte';
  // Result sharing links of a presentation: create, list (who made it,
  // when, expiry, last view, views) and revoke. Revoking takes effect at
  // once. Shown on the results page to people who may share results.
  import { api } from '../lib/api';
  import { formatDateTime } from '../lib/format';
  import type { ResultLink, ResultLinkList } from '../lib/resultshare';
  import { errorText, toast } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';
  import ResultShareDialog from './ResultShareDialog.svelte';

  let { id }: { id: string } = $props();
  const base = () => `/api/v1/presentations/${encodeURIComponent(id)}/result-links`;
  let data = $state<ResultLinkList | null>(null);
  let error = $state('');
  let open = $state(false);
  let status = $state('');

  async function load() {
    try {
      data = await api.get<ResultLinkList>(base());
    } catch (e) {
      error = errorText(e, t('common.error'));
    }
  }
  load();

  async function revoke(l: ResultLink) {
    if (!(await ask(t('rshare.revokeConfirm', { label: l.label }), { danger: true, confirm: t('rshare.revoke') }))) return;
    try {
      await api.del(`${base()}/${l.id}`);
      status = t('rshare.revoked', { label: l.label });
      toast(status);
      await load();
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }

  const when = (ms?: number) => (ms ? formatDateTime(ms, lang()) : '—');
  const stateText = (l: ResultLink) => t('rshare.state.' + l.state);
  const modeText = (l: ResultLink) => (l.mode === 'frozen' ? t('rshare.frozen') : t('rshare.live'));
</script>

<section class="rs card" aria-labelledby="rs-title">
  <div class="top">
    <div>
      <h2 id="rs-title"><Icon name="link" size={22} /> {t('rshare.title')}</h2>
      <p class="hint">{t('rshare.intro')}</p>
    </div>
    <button class="btn" type="button" onclick={() => (open = true)} disabled={!data}><Icon name="plus" size={18} />{t('rshare.create')}</button>
  </div>
  {#if error}
    <p class="error-text" role="alert">{error}</p>
  {:else if !data}
    <span class="spinner" aria-hidden="true"></span>
  {:else if !data.links.length}
    <p class="muted">{t('rshare.none')}</p>
  {:else}
    <div class="tablewrap">
      <table>
        <caption class="sr-only">{t('rshare.title')}</caption>
        <thead>
          <tr>
            <th scope="col">{t('rshare.label')}</th>
            <th scope="col">{t('rshare.mode')}</th>
            <th scope="col">{t('rshare.createdBy')}</th>
            <th scope="col">{t('rshare.createdAt')}</th>
            <th scope="col">{t('rshare.expiry')}</th>
            <th scope="col">{t('rshare.lastViewed')}</th>
            <th scope="col">{t('rshare.views')}</th>
            <th scope="col">{t('rshare.status')}</th>
            <th scope="col"><span class="sr-only">{t('rshare.actions')}</span></th>
          </tr>
        </thead>
        <tbody>
          {#each data.links as l (l.id)}
            <tr class:inactive={l.state !== 'active'}>
              <th scope="row">{l.label}</th>
              <td>{modeText(l)}</td>
              <td>{l.created_by_name || '—'}</td>
              <td>{when(l.created_at)}</td>
              <td>{l.expires_at ? when(l.expires_at) : t('rshare.never')}</td>
              <td>{when(l.last_viewed_at)}</td>
              <td>{l.view_count}</td>
              <td><span class="pill {l.state}">{stateText(l)}</span></td>
              <td>
                {#if l.state !== 'revoked'}
                  <button class="btn sm danger" type="button" onclick={() => revoke(l)}>
                    <Icon name="x" size={16} />{t('rshare.revoke')}<span class="sr-only"> {l.label}</span>
                  </button>
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
  <p class="sr-only" role="status" aria-live="polite">{status}</p>
</section>

{#if data}
  <ResultShareDialog bind:open {id} embedEnabled={data.embed_enabled} minGroup={data.min_group} oncreated={load} />
{/if}

<style>
  .rs { margin-bottom: 1rem; }
  .top { display: flex; gap: 1rem; align-items: flex-start; justify-content: space-between; flex-wrap: wrap; }
  h2 { font-size: 1.15rem; display: flex; gap: 0.4rem; align-items: center; margin: 0 0 0.4rem; }
  .tablewrap { overflow-x: auto; }
  table { width: 100%; border-collapse: collapse; font-size: 0.92rem; }
  th, td { text-align: left; padding: 0.45rem 0.5rem; border-bottom: 1px solid var(--border); vertical-align: middle; }
  thead th { font-weight: 650; }
  tbody th { font-weight: 600; }
  tr.inactive th, tr.inactive td { color: var(--muted); }
  .pill.active { background: var(--surface-3); color: var(--text); }
</style>
