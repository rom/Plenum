<script lang="ts">
  import { ask } from '../../state/ask.svelte';
  import { api } from '../../lib/api';
  import { canDecide, type DeletionRequest } from '../../lib/compliance';
  import { app, errorText, toast } from '../../state/app.svelte';
  import { t, lang } from '../../state/i18n.svelte';
  import { formatDateTime } from '../../lib/format';
  import Icon from '../Icon.svelte';

  let list = $state<DeletionRequest[]>([]);
  let showAll = $state(false);
  const me = $derived(app.me?.user.id ?? '');

  async function load() {
    list = await api.get<DeletionRequest[]>('/api/v1/admin/approvals' + (showAll ? '?all=1' : '')).catch(() => []);
  }
  $effect(() => {
    void showAll;
    load();
  });

  async function decide(r: DeletionRequest, verb: 'approve' | 'reject' | 'cancel') {
    if (verb === 'approve' && !(await ask(t('approvals.confirmApprove', { name: r.label }), { confirm: t('approvals.approve') }))) return;
    try {
      const path = verb === 'cancel' ? `/api/v1/approvals/${r.id}/cancel` : `/api/v1/admin/approvals/${r.id}/${verb}`;
      await api.post(path);
      toast(t('approvals.done.' + verb));
    } catch (err) {
      toast(errorText(err, t('common.error')), 'error');
    }
    load();
  }
</script>

<p class="muted">{t('approvals.intro')}</p>
<div class="row"><label class="check"><input type="checkbox" bind:checked={showAll} />{t('approvals.showDecided')}</label></div>
<div class="table-wrap card">
  <table class="data">
    <caption class="sr-only">{t('admin.approvals')}</caption>
    <thead><tr><th>{t('approvals.action')}</th><th>{t('holds.target')}</th><th>{t('holds.reason')}</th><th>{t('approvals.requestedOn')}</th><th>{t('approvals.expires')}</th><th>{t('admin.status')}</th><th><span class="sr-only">{t('admin.action')}</span></th></tr></thead>
    <tbody>
      {#each list as r (r.id)}
        <tr>
          <td>{t('approvals.kind.' + r.action.replace('.', '_'))}</td>
          <td><strong>{r.label}</strong></td>
          <td>{r.reason || '—'}</td>
          <td class="nowrap">{formatDateTime(r.requested_at, lang())}{#if r.requested_by === me}<br /><small class="muted">{t('approvals.byYou')}</small>{/if}</td>
          <td class="nowrap">{formatDateTime(r.expires_at, lang())}</td>
          <td><span class="pill" class:live={r.status === 'pending'} class:ok={r.status === 'approved'}>{t('approvals.status.' + r.status)}</span></td>
          <td class="acts">
            {#if canDecide(r, me)}
              <button class="btn sm primary" onclick={() => decide(r, 'approve')}><Icon name="check" size={16} />{t('approvals.approve')}<span class="sr-only"> {r.label}</span></button>
              <button class="btn sm" onclick={() => decide(r, 'reject')}><Icon name="x" size={16} />{t('approvals.reject')}<span class="sr-only"> {r.label}</span></button>
            {:else if r.status === 'pending' && r.requested_by === me}
              <small class="muted">{t('approvals.awaitingOther')}</small>
              <button class="btn sm" onclick={() => decide(r, 'cancel')}>{t('common.cancel')}<span class="sr-only"> {r.label}</span></button>
            {/if}
          </td>
        </tr>
      {:else}
        <tr><td colspan="7" class="muted">{t('approvals.none')}</td></tr>
      {/each}
    </tbody>
  </table>
</div>

<style>
  .table-wrap { padding: 0; overflow: auto; }
  .nowrap { white-space: nowrap; }
  .acts { display: flex; gap: 0.3rem; justify-content: flex-end; flex-wrap: wrap; align-items: center; }
</style>
