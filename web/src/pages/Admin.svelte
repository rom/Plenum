<script lang="ts">
  import { onMount } from 'svelte';
  import Icon from '../components/Icon.svelte';
  import Modal from '../components/Modal.svelte';
  import { api, ApiError } from '../lib/api';
  import { t, fmtDate, fmtNumber } from '../lib/i18n.svelte';
  import { can, session } from '../lib/session.svelte';
  import { toast } from '../lib/toast.svelte';

  let tab = $state(can('user:manage') ? 'overview' : 'audit');
  let ov: any = $state(null);
  let users: any[] = $state([]);
  let audit: any[] = $state([]);
  let actionFilter = $state('');
  let verify: any = $state(null);
  let newOpen = $state(false);
  let nu = $state({ email: '', name: '', role: 'presenter', password: '' });

  async function loadOverview() { ov = await api.get('/api/v1/admin/overview').catch(() => null); }
  async function loadUsers() { if (can('user:manage')) users = await api.get('/api/v1/admin/users').catch(() => []); }
  async function loadAudit() { audit = await api.get('/api/v1/admin/audit?limit=300' + (actionFilter ? '&action=' + encodeURIComponent(actionFilter) : '')).catch(() => []); }
  onMount(() => { loadOverview(); loadUsers(); loadAudit(); });

  async function createUser() {
    try {
      await api.post('/api/v1/admin/users', nu);
      newOpen = false;
      nu = { email: '', name: '', role: 'presenter', password: '' };
      loadUsers();
    } catch (e) { toast((e as ApiError).message, 'error'); }
  }
  async function update(u: any, patch: any) {
    try { await api.put('/api/v1/admin/users/' + u.id, patch); loadUsers(); } catch (e) { toast((e as ApiError).message, 'error'); }
  }
  async function del(u: any) {
    if (!confirm(t('common.confirm_delete', { name: u.email }))) return;
    await api.del('/api/v1/admin/users/' + u.id).then(loadUsers).catch((e: ApiError) => toast(e.message, 'error'));
  }
  async function resetMFA(u: any) {
    await api.post(`/api/v1/admin/users/${u.id}/reset-mfa`).then(() => { toast(t('common.saved'), 'ok'); loadUsers(); }).catch((e: ApiError) => toast(e.message, 'error'));
  }
  async function doVerify() { verify = await api.get('/api/v1/admin/audit/verify').catch((e: ApiError) => (toast(e.message, 'error'), null)); }
  const uptime = (s: number) => `${Math.floor(s / 86400)}d ${Math.floor((s % 86400) / 3600)}h ${Math.floor((s % 3600) / 60)}m`;
  const tabs = $derived([
    can('system:read') && ['overview', 'admin.overview', 'activity'],
    can('user:manage') && ['users', 'admin.users', 'users'],
    can('audit:read') && ['audit', 'admin.audit', 'shield'],
  ].filter(Boolean) as string[][]);
</script>

<svelte:head><title>{t('admin.title')} · Plenum</title></svelte:head>
<h1>{t('admin.title')}</h1>
<div class="tabs" role="tablist">
  {#each tabs as [k, l, ic] (k)}
    <button role="tab" aria-selected={tab === k} class:on={tab === k} onclick={() => (tab = k)}><Icon name={ic} size={16} /> {t(l)}</button>
  {/each}
</div>

{#if tab === 'overview' && ov}
  <div class="kpis">
    <div class="card kpi"><span>{t('admin.uptime')}</span><strong>{uptime(ov.uptime_sec)}</strong><small>v{ov.version.version}</small></div>
    <div class="card kpi"><span>{t('admin.database')}</span><strong>{ov.database.driver}</strong><small class:bad={!ov.database.ok}>schema {ov.database.schema}/{ov.database.latest_schema} · {ov.database.ok ? 'OK' : 'DOWN'}</small></div>
    <div class="card kpi"><span>{t('admin.live_rooms')}</span><strong>{ov.live.rooms.length}</strong><small>{t('admin.streams')}: {ov.live.streams}</small></div>
    <div class="card kpi"><span>{t('admin.votes')}</span><strong>{fmtNumber(ov.counts.responses)}</strong><small>+{fmtNumber(ov.live.votes)} live</small></div>
    <div class="card kpi"><span>{t('admin.users')}</span><strong>{ov.counts.users}</strong><small>{ov.counts.presentations} {t('nav.presentations').toLowerCase()}</small></div>
  </div>
  {#if ov.live.rooms.length}
    <div class="card pad">
      <h2>{t('admin.live_rooms')}</h2>
      <table class="data"><thead><tr><th>{t('themes.name')}</th><th>{t('home.code_label')}</th><th>{t('results.participants')}</th><th>{t('admin.streams')}</th><th>{t('results.started')}</th></tr></thead>
        <tbody>{#each ov.live.rooms as r (r.id)}<tr><td>{r.title}</td><td>{r.code}</td><td>{r.participants}</td><td>{r.subscribers}</td><td>{fmtDate(r.started_at)}</td></tr>{/each}</tbody>
      </table>
    </div>
  {/if}
  <div class="card pad">
    <h2><Icon name="shield" size={18} /> {t('admin.hardening')}</h2>
    <dl class="hard">
      {#each Object.entries(ov.hardening || {}) as [k, v] (k)}
        <dt>{k}</dt><dd><code>{typeof v === 'object' ? JSON.stringify(v) : String(v)}</code></dd>
      {/each}
    </dl>
  </div>
{:else if tab === 'users'}
  <div class="row head"><span class="spacer"></span><button class="btn primary" onclick={() => (newOpen = true)}><Icon name="plus" /> {t('admin.new_user')}</button></div>
  <div class="card scroll">
    <table class="data">
      <thead><tr><th>{t('admin.email')}</th><th>{t('admin.name')}</th><th>{t('admin.role')}</th><th>{t('admin.mfa')}</th><th>{t('admin.last_login')}</th><th></th></tr></thead>
      <tbody>
        {#each users as u (u.id)}
          <tr class:dis={u.disabled}>
            <td>{u.email} {#if u.oidc_issuer}<span class="badge">SSO</span>{/if}</td>
            <td>{u.name}</td>
            <td>
              <select value={u.role} disabled={u.id === session.me?.user.id} onchange={(e) => update(u, { role: (e.currentTarget as HTMLSelectElement).value })} aria-label="{t('admin.role')}: {u.email}">
                {#each ['admin', 'presenter', 'auditor'] as r (r)}<option value={r}>{t('admin.role_' + r)}</option>{/each}
              </select>
            </td>
            <td>{#if u.mfa_enabled}<span class="badge ok">✓</span>{:else}<span class="badge">—</span>{/if}</td>
            <td>{u.last_login_at ? fmtDate(u.last_login_at) : t('admin.never')}</td>
            <td class="acts">
              {#if u.id !== session.me?.user.id}
                <button class="btn sm" onclick={() => update(u, { disabled: !u.disabled })}>{u.disabled ? t('admin.enable') : t('admin.disable')}</button>
                {#if u.mfa_enabled}<button class="btn sm" onclick={() => resetMFA(u)}>{t('admin.reset_mfa')}</button>{/if}
                <button class="btn sm ghost icon" onclick={() => del(u)} aria-label="{t('common.delete')}: {u.email}"><Icon name="trash" size={14} /></button>
              {/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{:else if tab === 'audit'}
  <div class="row head wrap">
    <input type="search" bind:value={actionFilter} placeholder={t('admin.filter_action')} aria-label={t('admin.filter_action')} onchange={loadAudit} style="max-width:280px" />
    <span class="spacer"></span>
    {#if verify}
      <span class="badge" class:ok={verify.ok} class:warn={!verify.ok} role="status">{verify.ok ? t('admin.verify_ok', { n: verify.checked }) : t('admin.verify_broken', { id: verify.broken_at, reason: verify.reason })}</span>
    {/if}
    <button class="btn" onclick={doVerify}><Icon name="shield" size={16} /> {t('admin.verify')}</button>
  </div>
  <div class="card scroll">
    <table class="data">
      <thead><tr><th>{t('admin.time')}</th><th>{t('admin.actor')}</th><th>{t('admin.action')}</th><th>{t('admin.target')}</th><th>{t('admin.outcome')}</th><th>{t('admin.ip')}</th></tr></thead>
      <tbody>
        {#each audit as a (a.id)}
          <tr>
            <td class="nw">{fmtDate(a.ts)}</td><td>{a.actor || '—'}</td><td><code>{a.action}</code></td>
            <td>{a.target_type}{a.target_id ? ':' + a.target_id.slice(0, 10) : ''}</td>
            <td><span class="badge" class:ok={a.outcome === 'success'} class:warn={a.outcome !== 'success'}>{a.outcome}</span></td><td>{a.ip}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}

<Modal bind:open={newOpen} title={t('admin.new_user')}>
  <label class="field"><span>{t('admin.email')}</span><input type="email" bind:value={nu.email} required /></label>
  <label class="field"><span>{t('admin.name')}</span><input bind:value={nu.name} /></label>
  <label class="field"><span>{t('admin.role')}</span><select bind:value={nu.role}>{#each ['presenter', 'admin', 'auditor'] as r (r)}<option value={r}>{t('admin.role_' + r)}</option>{/each}</select></label>
  <label class="field"><span>{t('admin.initial_password')}</span><input type="password" bind:value={nu.password} autocomplete="new-password" /></label>
  {#snippet footer()}
    <button class="btn" onclick={() => (newOpen = false)}>{t('common.cancel')}</button>
    <button class="btn primary" onclick={createUser} disabled={!nu.email}>{t('common.create')}</button>
  {/snippet}
</Modal>

<style>
  .tabs { display: flex; gap: 4px; margin: 8px 0 20px; border-bottom: 1px solid var(--line); }
  .tabs button { display: inline-flex; align-items: center; gap: 6px; padding: 10px 16px; border: 0; background: none; font: 600 15px var(--font); color: var(--ink-2); border-bottom: 3px solid transparent; cursor: pointer; min-height: 44px; }
  .tabs button.on { color: var(--brand); border-bottom-color: var(--brand); }
  .kpis { display: grid; grid-template-columns: repeat(auto-fill, minmax(190px, 1fr)); gap: 14px; margin-bottom: 18px; }
  .kpi { padding: 16px; display: flex; flex-direction: column; gap: 2px; }
  .kpi span { font-size: 13px; color: var(--ink-3); font-weight: 600; }
  .kpi strong { font-size: 26px; }
  .kpi small { color: var(--ink-3); }
  .kpi small.bad { color: var(--danger); font-weight: 700; }
  .pad { padding: 16px; margin-bottom: 16px; }
  .pad h2 { font-size: 17px; display: flex; gap: 8px; align-items: center; }
  .hard { display: grid; grid-template-columns: max-content 1fr; gap: 6px 16px; margin: 0; font-size: 14px; }
  .hard dt { font-weight: 700; }
  .hard dd { margin: 0; overflow-wrap: anywhere; }
  .head { margin-bottom: 12px; }
  .scroll { overflow-x: auto; }
  .acts { white-space: nowrap; text-align: right; }
  .nw { white-space: nowrap; }
  tr.dis { opacity: 0.55; }
  td select { width: auto; min-height: 36px; padding: 4px 28px 4px 8px; }
</style>
