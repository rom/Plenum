<script lang="ts">
  import { onMount } from 'svelte';
  import Icon from '../components/Icon.svelte';
  import { api, ApiError } from '../lib/api';
  import { link } from '../lib/router.svelte';
  import { t, fmtDate } from '../lib/i18n.svelte';
  import { can } from '../lib/session.svelte';
  import { toast } from '../lib/toast.svelte';

  let list: any[] = $state([]);
  let loading = $state(true);
  let all = $state(false);
  async function load() {
    loading = true;
    list = await api.get('/api/v1/sessions' + (all ? '?all=1' : '')).catch((e: ApiError) => (toast(e.message, 'error'), []));
    loading = false;
  }
  onMount(load);
</script>

<svelte:head><title>{t('results.sessions')} · Plenum</title></svelte:head>
<div class="row head">
  <h1>{t('results.sessions')}</h1>
  <span class="spacer"></span>
  {#if can('results:all')}<label class="switch"><input type="checkbox" bind:checked={all} onchange={load} /> {t('common.more')}</label>{/if}
</div>
<div class="card">
  <table class="data">
    <thead><tr><th>{t('themes.name')}</th><th>{t('home.code_label')}</th><th>{t('results.started')}</th><th>{t('results.participants')}</th><th></th></tr></thead>
    <tbody>
      {#each list as s (s.id)}
        <tr>
          <td><strong>{s.title}</strong></td>
          <td>{s.code}</td>
          <td>{fmtDate(s.started_at)} {#if s.status === 'active'}<span class="badge live">{t('results.active')}</span>{/if}</td>
          <td>{s.participants}</td>
          <td class="actions">
            {#if s.status === 'active'}<a class="btn sm primary" href="/app/present/{s.id}" use:link><Icon name="play" size={14} /> {t('dash.present')}</a>{/if}
            <a class="btn sm" href="/app/results/{s.id}" use:link><Icon name="poll" size={14} /> {t('results.open')}</a>
          </td>
        </tr>
      {:else}
        <tr><td colspan="5" class="muted">{loading ? t('common.loading') : t('dash.no_sessions')}</td></tr>
      {/each}
    </tbody>
  </table>
</div>

<style>
  .head { margin-bottom: 16px; }
  .head h1 { margin: 0; }
  .card { overflow-x: auto; }
  .actions { text-align: right; white-space: nowrap; }
</style>
