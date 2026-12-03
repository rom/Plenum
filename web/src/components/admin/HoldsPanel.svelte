<script lang="ts">
  import { askText } from '../../state/ask.svelte';
  import { api } from '../../lib/api';
  import type { LegalHold } from '../../lib/compliance';
  import type { User } from '../../lib/types';
  import { errorText, toast } from '../../state/app.svelte';
  import { t, lang } from '../../state/i18n.svelte';
  import { formatDateTime } from '../../lib/format';
  import Icon from '../Icon.svelte';

  let holds = $state<LegalHold[]>([]);
  let users = $state<User[]>([]);
  let showAll = $state(false);
  let form = $state({ target_type: 'presentation' as 'presentation' | 'user', target_id: '', reason: '', case_ref: '' });
  let formError = $state('');

  async function load() {
    holds = await api.get<LegalHold[]>('/api/v1/admin/holds' + (showAll ? '?all=1' : '')).catch(() => []);
  }
  $effect(() => {
    void showAll;
    load();
  });
  api.get<User[]>('/api/v1/admin/users').then((u) => (users = u)).catch(() => {});

  async function place(e: SubmitEvent) {
    e.preventDefault();
    formError = '';
    try {
      await api.post('/api/v1/admin/holds', { ...form, target_id: form.target_id.trim() });
      toast(t('holds.placed'));
      form = { target_type: form.target_type, target_id: '', reason: '', case_ref: '' };
      load();
    } catch (err) {
      formError = errorText(err, t('common.error'));
    }
  }
  async function release(h: LegalHold) {
    const reason = await askText(t('holds.releaseReason'), { label: t('common.reason'), confirm: t('holds.release') });
    if (!reason) return;
    try {
      await api.post(`/api/v1/admin/holds/${h.id}/release`, { reason });
      toast(t('holds.released'));
      load();
    } catch (err) {
      toast(errorText(err, t('common.error')), 'error');
    }
  }
</script>

<section class="card" aria-labelledby="hold-new">
  <h2 id="hold-new"><Icon name="lock" /> {t('holds.place')}</h2>
  <p class="muted">{t('holds.intro')}</p>
  <form class="grid" onsubmit={place}>
    <label class="field"><span>{t('holds.targetType')}</span>
      <select bind:value={form.target_type} onchange={() => (form.target_id = '')}>
        <option value="presentation">{t('holds.type.presentation')}</option>
        <option value="user">{t('holds.type.user')}</option>
      </select>
    </label>
    {#if form.target_type === 'user'}
      <label class="field"><span>{t('holds.type.user')}</span>
        <select bind:value={form.target_id} required>
          <option value="" disabled>{t('holds.chooseUser')}</option>
          {#each users as u (u.id)}<option value={u.id}>{u.email}</option>{/each}
        </select>
      </label>
    {:else}
      <label class="field"><span>{t('holds.presentationId')}</span><input bind:value={form.target_id} required maxlength="64" aria-describedby="hold-id-hint" /><small id="hold-id-hint" class="hint">{t('holds.presentationIdHint')}</small></label>
    {/if}
    <label class="field"><span>{t('holds.reason')}</span><input bind:value={form.reason} required maxlength="500" /></label>
    <label class="field"><span>{t('holds.caseRef')}</span><input bind:value={form.case_ref} maxlength="120" /></label>
    {#if formError}<p class="error-text" role="alert">{formError}</p>{/if}
    <div><button class="btn primary" type="submit"><Icon name="lock" size={18} />{t('holds.place')}</button></div>
  </form>
</section>

<div class="row">
  <label class="check"><input type="checkbox" bind:checked={showAll} />{t('holds.showReleased')}</label>
</div>
<div class="table-wrap card">
  <table class="data">
    <caption class="sr-only">{t('admin.holds')}</caption>
    <thead><tr><th>{t('holds.target')}</th><th>{t('holds.reason')}</th><th>{t('holds.caseRef')}</th><th>{t('holds.since')}</th><th>{t('admin.status')}</th><th><span class="sr-only">{t('admin.action')}</span></th></tr></thead>
    <tbody>
      {#each holds as h (h.id)}
        <tr>
          <td><strong>{h.label || h.target_id}</strong><br /><small class="muted">{t('holds.type.' + h.target_type)} · <code>{h.target_id}</code></small></td>
          <td>{h.reason}</td>
          <td>{h.case_ref || '—'}</td>
          <td class="nowrap">{formatDateTime(h.created_at, lang())}</td>
          <td>{#if h.released_at}<span class="pill">{t('holds.releasedAt', { date: formatDateTime(h.released_at, lang()) })}</span>{:else}<span class="pill live">{t('holds.active')}</span>{/if}</td>
          <td>{#if !h.released_at}<button class="btn sm" onclick={() => release(h)}><Icon name="unlock" size={16} />{t('holds.release')}<span class="sr-only"> {h.label || h.target_id}</span></button>{/if}</td>
        </tr>
      {:else}
        <tr><td colspan="6" class="muted">{t('holds.none')}</td></tr>
      {/each}
    </tbody>
  </table>
</div>

<style>
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: 0.6rem 1rem; align-items: end; }
  h2 { display: flex; align-items: center; gap: 0.5rem; font-size: 1.1rem; }
  .table-wrap { padding: 0; overflow: auto; }
  .nowrap { white-space: nowrap; }
</style>
