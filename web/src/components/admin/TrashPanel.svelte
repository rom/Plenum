<script lang="ts">
  import { ask } from '../../state/ask.svelte';
  import { api } from '../../lib/api';
  import { daysUntil, type TrashItem } from '../../lib/compliance';
  import { errorText, toast } from '../../state/app.svelte';
  import { t, lang } from '../../state/i18n.svelte';
  import { formatDateTime } from '../../lib/format';
  import Icon from '../Icon.svelte';

  // scope "all" lists everything (admins); otherwise the caller's own
  // deleted presentations.
  let { scope = 'all' }: { scope?: 'all' | 'mine' } = $props();
  let items = $state<TrashItem[]>([]);
  let loaded = $state(false);

  async function load() {
    items = await api.get<TrashItem[]>('/api/v1/trash' + (scope === 'all' ? '?scope=all' : '')).catch(() => []);
    loaded = true;
  }
  load();

  async function restore(it: TrashItem) {
    try {
      await api.post(`/api/v1/trash/${it.target_id}/restore`);
      toast(t('trash.restored', { name: it.label }));
      load();
    } catch (err) {
      toast(errorText(err, t('common.error')), 'error');
    }
  }
  async function purge(it: TrashItem) {
    if (!(await ask(t('trash.confirmPurge', { name: it.label }), { danger: true }))) return;
    try {
      await api.del(`/api/v1/admin/trash/${it.target_id}`);
      load();
    } catch (err) {
      toast(errorText(err, t('common.error')), 'error');
    }
  }
</script>

{#if loaded && !items.length}
  <p class="muted">{t('trash.empty')}</p>
{:else if items.length}
  <div class="table-wrap card">
    <table class="data">
      <caption class="sr-only">{t('admin.trash')}</caption>
      <thead><tr><th>{t('trash.item')}</th><th>{t('trash.deleted')}</th><th>{t('trash.purgedIn')}</th><th><span class="sr-only">{t('admin.action')}</span></th></tr></thead>
      <tbody>
        {#each items as it (it.target_id)}
          <tr>
            <td><strong>{it.label}</strong><br /><small class="muted">{t('holds.type.' + it.target_type)}</small></td>
            <td class="nowrap">{formatDateTime(it.deleted_at, lang())}</td>
            <td>{t('admin.days', { count: daysUntil(it.purge_at) })}</td>
            <td class="acts">
              <button class="btn sm" onclick={() => restore(it)}><Icon name="undo" size={16} />{t('trash.restore')}<span class="sr-only"> {it.label}</span></button>
              {#if scope === 'all'}<button class="btn sm danger" onclick={() => purge(it)}><Icon name="trash" size={16} />{t('trash.purgeNow')}<span class="sr-only"> {it.label}</span></button>{/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}

<style>
  .table-wrap { padding: 0; overflow: auto; }
  .nowrap { white-space: nowrap; }
  .acts { display: flex; gap: 0.3rem; justify-content: flex-end; flex-wrap: wrap; }
</style>
