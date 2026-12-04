<script lang="ts">
  import { ask } from '../state/ask.svelte';
  import { api } from '../lib/api';
  import type { AuditEvent, User, UnitsView } from '../lib/types';
  import { unitOptions } from '../lib/org';
  import { app, can, errorText, toast } from '../state/app.svelte';
  import { t, lang } from '../state/i18n.svelte';
  import { formatDateTime, formatNumber } from '../lib/format';
  import Shell from '../components/Shell.svelte';
  import Modal from '../components/Modal.svelte';
  import Icon from '../components/Icon.svelte';
  import AdminIntegrations from '../components/AdminIntegrations.svelte';
  import AdminLti from '../components/AdminLti.svelte';
  import AdminUnits from '../components/AdminUnits.svelte';
  import AdminGroups from '../components/AdminGroups.svelte';
  import HoldsPanel from '../components/admin/HoldsPanel.svelte';
  import TrashPanel from '../components/admin/TrashPanel.svelte';
  import ApprovalsPanel from '../components/admin/ApprovalsPanel.svelte';
  import IntegrityPanel from '../components/admin/IntegrityPanel.svelte';
  import SettingsPanel from '../components/admin/SettingsPanel.svelte';
  import UsagePanel from '../components/admin/UsagePanel.svelte';
  import RateLimitCard from '../components/admin/RateLimitCard.svelte';
  import { deleteOutcome, download } from '../lib/compliance';

  // Global admins have users.manage; unit admins users.manage.unit (their
  // units only, enforced by the server).
  const manages = can('users.manage') || can('users.manage.unit');
  let tab = $state<'users' | 'units' | 'groups' | 'audit' | 'overview' | 'integrations' | 'lms' | 'holds' | 'trash' | 'approvals' | 'integrity' | 'usage' | 'settings'>(manages ? 'users' : 'audit');
  let unitsView = $state<UnitsView | null>(null);
  const unitOpts = $derived(unitOptions(unitsView?.units ?? []));
  let users = $state<User[]>([]);
  let audit = $state<AuditEvent[]>([]);
  let actionFilter = $state('');
  let overview = $state<Record<string, any> | null>(null);
  let adding = $state(false);
  let form = $state({ email: '', name: '', role: 'presenter', password: '', invite: false, unit_id: '' });
  const canInvite = $derived(!!app.info?.mail && app.info?.local_login !== false);
  let formError = $state('');
  const roles = $derived(unitsView?.roles ?? ['admin', 'presenter', 'analyst']);

  async function loadUsers() {
    users = await api.get<User[]>('/api/v1/admin/users').catch(() => []);
    unitsView = await api.get<UnitsView>('/api/v1/admin/units').catch(() => null);
    if (!unitsView?.global && !form.unit_id && unitOpts.length) form.unit_id = unitOpts[0].id;
  }
  async function setUnit(u: User, unit: string) {
    try {
      await api.put('/api/v1/admin/users/' + u.id + '/unit', { unit_id: unit });
    } catch (err) {
      toast(errorText(err, t('common.error')), 'error');
    }
    loadUsers();
  }
  async function loadAudit(more = false) {
    const before = more && audit.length ? audit[audit.length - 1].ts : 0;
    const qs = new URLSearchParams({ limit: '100' });
    if (actionFilter) qs.set('action', actionFilter);
    if (before) qs.set('before', String(before));
    const evs = await api.get<AuditEvent[]>('/api/v1/admin/audit?' + qs).catch(() => []);
    audit = more ? [...audit, ...evs] : evs;
  }
  async function loadOverview() {
    overview = await api.get<Record<string, any>>('/api/v1/admin/overview').catch(() => null);
  }
  $effect(() => {
    if (tab === 'users') loadUsers();
    else if (tab === 'audit') loadAudit();
    else if (tab === 'overview') loadOverview();
  });

  async function addUser(e: SubmitEvent) {
    e.preventDefault();
    formError = '';
    try {
      const body = form.invite
        ? { email: form.email, name: form.name, role: form.role, invite: true, language: lang(), unit_id: form.unit_id }
        : { email: form.email, name: form.name, role: form.role, password: form.password, unit_id: form.unit_id };
      await api.post('/api/v1/admin/users', body);
      if (form.invite) toast(t('admin.inviteSent', { email: form.email }));
      adding = false;
      form = { email: '', name: '', role: 'presenter', password: '', invite: false, unit_id: form.unit_id };
      loadUsers();
    } catch (err) {
      formError = errorText(err, t('common.error'));
    }
  }
  async function update(u: User, patch: Partial<User>) {
    try {
      await api.put('/api/v1/admin/users/' + u.id, { name: u.name, role: patch.role ?? u.role, disabled: patch.disabled ?? u.disabled });
      loadUsers();
    } catch (err) {
      toast(errorText(err, t('common.error')), 'error');
      loadUsers();
    }
  }
  async function resetMFA(u: User) {
    if (!(await ask(t('admin.resetMfaConfirm', { email: u.email }), { confirm: t('admin.resetMfa') }))) return;
    await api.post('/api/v1/admin/users/' + u.id + '/reset-mfa').catch((err) => toast(errorText(err, t('common.error')), 'error'));
    loadUsers();
  }
  async function invite(u: User) {
    try {
      await api.post('/api/v1/admin/users/' + u.id + '/invite', { language: lang() });
      toast(t('admin.inviteSent', { email: u.email }));
    } catch (err) {
      toast(errorText(err, t('common.error')), 'error');
    }
  }
  async function remove(u: User) {
    if (!(await ask(t('admin.confirmDeleteUser', { email: u.email }), { danger: true }))) return;
    try {
      const out = deleteOutcome(await api.del('/api/v1/admin/users/' + u.id));
      if (out.kind === 'pending') toast(t('approvals.requested'));
      else if (out.kind === 'trashed') toast(t('trash.moved', { name: u.email }));
      loadUsers();
    } catch (err) {
      toast(errorText(err, t('common.error')), 'error');
    }
  }
  async function exportUser(u: User) {
    try {
      await download('/api/v1/admin/users/' + u.id + '/export', 'plenum-user-data.zip');
    } catch (err) {
      toast(errorText(err, t('common.error')), 'error');
    }
  }
  const uptime = (s: number) => {
    const d = Math.floor(s / 86400), h = Math.floor((s % 86400) / 3600), m = Math.floor((s % 3600) / 60);
    return (d ? d + 'd ' : '') + h + 'h ' + m + 'm';
  };
  const mb = (b: number) => formatNumber(b / 1048576, lang(), 1) + ' MB';
</script>

<Shell>
  <h1>{t('nav.admin')}</h1>
  <div class="tabs" role="tablist">
    {#if manages}
      <button role="tab" aria-selected={tab === 'users'} onclick={() => (tab = 'users')}><Icon name="users" size={18} />{t('admin.users')}</button>
      <button role="tab" aria-selected={tab === 'units'} onclick={() => (tab = 'units')}><Icon name="folder" size={18} />{t('org.units')}</button>
      <button role="tab" aria-selected={tab === 'groups'} onclick={() => (tab = 'groups')}><Icon name="users" size={18} />{t('org.groups')}</button>
      <button role="tab" aria-selected={tab === 'usage'} onclick={() => (tab = 'usage')}><Icon name="bars" size={18} />{t('usage.tab')}</button>
    {/if}
    {#if can('audit.read')}<button role="tab" aria-selected={tab === 'audit'} onclick={() => (tab = 'audit')}><Icon name="log" size={18} />{t('admin.audit')}</button>{/if}
    {#if can('system.overview')}<button role="tab" aria-selected={tab === 'overview'} onclick={() => (tab = 'overview')}><Icon name="activity" size={18} />{t('admin.overview')}</button>{/if}
    {#if can('system.overview')}<button role="tab" aria-selected={tab === 'integrations'} onclick={() => (tab = 'integrations')}><Icon name="link" size={18} />{t('integrations.title')}</button>{/if}
    {#if can('users.manage')}<button role="tab" aria-selected={tab === 'lms'} onclick={() => (tab = 'lms')}><Icon name="link" size={18} />{t('lti.admin.tab')}</button>{/if}
    {#if can('legal.hold')}<button role="tab" aria-selected={tab === 'holds'} onclick={() => (tab = 'holds')}><Icon name="lock" size={18} />{t('admin.holds')}</button>{/if}
    {#if can('users.manage')}<button role="tab" aria-selected={tab === 'trash'} onclick={() => (tab = 'trash')}><Icon name="trash" size={18} />{t('admin.trash')}</button>{/if}
    {#if can('users.manage')}<button role="tab" aria-selected={tab === 'approvals'} onclick={() => (tab = 'approvals')}><Icon name="check" size={18} />{t('admin.approvals')}</button>{/if}
    {#if can('system.settings')}<button role="tab" aria-selected={tab === 'settings'} onclick={() => (tab = 'settings')}><Icon name="settings" size={18} />{t('settings.tab')}</button>{/if}
    {#if can('audit.read')}<button role="tab" aria-selected={tab === 'integrity'} onclick={() => (tab = 'integrity')}><Icon name="shield" size={18} />{t('admin.integrity')}</button>{/if}
  </div>

  <div role="tabpanel" class="panel">
    {#if tab === 'users'}
      <div class="row"><span class="spacer"></span><button class="btn primary" onclick={() => (adding = true)}><Icon name="plus" size={18} />{t('admin.addUser')}</button></div>
      <div class="table-wrap card">
        <table class="data">
          <thead><tr><th>{t('login.email')}</th><th>{t('admin.name')}</th><th>{t('org.unit')}</th><th>{t('admin.role')}</th><th>{t('admin.mfa')}</th><th>{t('admin.lastLogin')}</th><th>{t('admin.status')}</th><th><span class="sr-only">{t('admin.action')}</span></th></tr></thead>
          <tbody>
            {#each users as u (u.id)}
              <tr>
                <td><strong>{u.email}</strong>{#if u.oidc_subject}<br /><small class="muted">SSO</small>{/if}</td>
                <td>{u.name}</td>
                <td>
                  <label class="sr-only" for="unit-{u.id}">{t('org.unit')} {u.email}</label>
                  <select id="unit-{u.id}" value={u.unit_id ?? ''} onchange={(e) => setUnit(u, (e.currentTarget as HTMLSelectElement).value)} disabled={u.id === app.me?.user.id}>
                    {#if unitsView?.global || !u.unit_id}<option value="">—</option>{/if}
                    {#each unitOpts as o (o.id)}<option value={o.id}>{o.label}</option>{/each}
                  </select>
                </td>
                <td>
                  <label class="sr-only" for="role-{u.id}">{t('admin.role')} {u.email}</label>
                  <select id="role-{u.id}" value={u.role} onchange={(e) => update(u, { role: (e.currentTarget as HTMLSelectElement).value })} disabled={u.id === app.me?.user.id}>
                    {#each roles as r (r)}<option value={r}>{t('admin.role.' + r)}</option>{/each}
                  </select>
                </td>
                <td>{#if u.mfa_enabled}<span class="pill ok">{t('account.mfaOn')}</span>{:else}<span class="pill">{t('account.mfaOff')}</span>{/if}</td>
                <td>{u.last_login ? formatDateTime(u.last_login, lang()) : t('admin.never')}</td>
                <td>{#if u.disabled}<span class="pill live">{t('admin.disabled')}</span>{:else}<span class="pill ok">{t('admin.active')}</span>{/if}</td>
                <td class="acts">
                  {#if u.id !== app.me?.user.id}
                    <button class="btn sm" onclick={() => update(u, { disabled: !u.disabled })}>{u.disabled ? t('admin.enable') : t('admin.disable')}</button>
                    {#if u.mfa_enabled}<button class="btn sm" onclick={() => resetMFA(u)}>{t('admin.resetMfa')}</button>{/if}
                    <button class="btn sm" onclick={() => exportUser(u)}><Icon name="download" size={16} />{t('dsar.exportUser')}<span class="sr-only"> {u.email}</span></button>
                    {#if canInvite && !u.disabled && !u.oidc_subject}<button class="btn sm" onclick={() => invite(u)}><Icon name="mail" size={16} />{t('admin.resendInvite')}</button>{/if}
                    {#if can('users.manage')}<button class="btn sm ghost icon" aria-label="{t('common.delete')} {u.email}" onclick={() => remove(u)}><Icon name="trash" size={16} /></button>{/if}
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else if tab === 'units'}
      <AdminUnits />
    {:else if tab === 'groups'}
      <AdminGroups />
    {:else if tab === 'audit'}
      <form class="row" onsubmit={(e) => { e.preventDefault(); loadAudit(); }}>
        <label class="sr-only" for="af">{t('admin.filterAction')}</label>
        <input id="af" bind:value={actionFilter} placeholder={t('admin.filterAction') + ' (auth.login, presentation.update…)'} style="max-width: 24rem" />
        <button class="btn" type="submit" aria-label={t('admin.filterAction')}><Icon name="search" size={18} /></button>
      </form>
      <div class="table-wrap card">
        <table class="data">
          <thead><tr><th>{t('admin.time')}</th><th>{t('admin.actor')}</th><th>{t('admin.action')}</th><th>{t('admin.target')}</th><th>{t('admin.outcome')}</th><th>{t('admin.ip')}</th><th>{t('admin.detail')}</th></tr></thead>
          <tbody>
            {#each audit as e (e.id)}
              <tr>
                <td class="nowrap">{formatDateTime(e.ts, lang())}</td>
                <td>{e.actor || '—'}</td>
                <td><code>{e.action}</code></td>
                <td><small>{e.target_type} {e.target_id}</small></td>
                <td><span class="pill" class:ok={e.outcome === 'success'} class:live={e.outcome === 'failure' || e.outcome === 'denied' || e.outcome === 'locked'}>{e.outcome}</span></td>
                <td><small>{e.ip}</small></td>
                <td><small class="detail">{e.detail}</small></td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      {#if audit.length >= 100}<button class="btn" onclick={() => loadAudit(true)}>{t('admin.loadMore')}</button>{/if}
    {:else if tab === 'integrations'}
      <AdminIntegrations />
    {:else if tab === 'lms'}
      <AdminLti />
    {:else if tab === 'holds'}
      <HoldsPanel />
    {:else if tab === 'trash'}
      <TrashPanel scope="all" />
    {:else if tab === 'approvals'}
      <ApprovalsPanel />
    {:else if tab === 'integrity'}
      <IntegrityPanel />
    {:else if tab === 'usage'}
      <UsagePanel />
    {:else if tab === 'settings'}
      <SettingsPanel />
    {:else if overview}
      {@const o = overview}
      <div class="tiles">
        <div class="tile card"><span>{t('admin.version')}</span><strong>{o.version}</strong><small>{o.go}</small></div>
        <div class="tile card"><span>{t('admin.uptime')}</span><strong>{uptime(o.uptime_seconds)}</strong></div>
        <div class="tile card"><span>{t('admin.sessions')}</span><strong>{o.live.active_sessions}</strong><small>{o.live.participants} {t('admin.participants').toLowerCase()}</small></div>
        <div class="tile card"><span>{t('admin.streams')}</span><strong>{o.streams}</strong></div>
        <div class="tile card"><span>{t('admin.memory')}</span><strong>{mb(o.memory_bytes)}</strong><small>{o.goroutines} goroutines</small></div>
        <div class="tile card"><span>{t('admin.database')}</span><strong>{o.database.driver}</strong><small>schema v{o.database.schema_version}</small></div>
        <div class="tile card"><span>{t('admin.region')}</span><strong>{o.config.data_region}</strong><small>{t('admin.retention')}: {t('admin.days', { count: o.config.retention_days })}</small></div>
        <div class="tile card"><span>{t('admin.responses')}</span><strong>{formatNumber(o.live.responses_total, lang())}</strong><small>{o.live.write_queue_depth} queued</small></div>
        <div class="tile card" data-testid="durability"><span>{t('admin.durability')}</span><strong>{o.live.durability === 'fast' ? 'fast' : 'durable'}</strong><small>{o.live.durability === 'fast' ? t('admin.durability.fast') : t('admin.durability.durable')}</small>{#if o.live.durability === 'fast' && o.live.durable_sessions}<small>{t('admin.durableSessions', { count: o.live.durable_sessions })}</small>{/if}</div>
        <RateLimitCard status={o.rate_limits} />
      </div>
      <div class="grid2">
        <section class="card">
          <h2><Icon name="shield" /> {t('admin.sandbox')}</h2>
          {#if o.hardening}
            <dl class="kv">
              <dt>Platform</dt><dd>{o.hardening.platform}</dd>
              <dt>no_new_privs</dt><dd>{o.hardening.no_new_privs ? '✓' : '✗'}</dd>
              <dt>Capabilities dropped</dt><dd>{o.hardening.capabilities_dropped ? '✓' : '✗'}</dd>
              <dt>Landlock</dt><dd>{o.hardening.landlock ? '✓ ABI ' + o.hardening.landlock_abi : '✗'}</dd>
              <dt>seccomp</dt><dd>{o.hardening.seccomp ? '✓ ' + o.hardening.seccomp_denied_syscalls + ' syscalls denied' : '✗'}</dd>
            </dl>
            {#if o.hardening.warnings?.length}<ul class="warn">{#each o.hardening.warnings as w (w)}<li>{w}</li>{/each}</ul>{/if}
          {:else}<p class="muted">—</p>{/if}
        </section>
        {#if o.sso}
          <section class="card">
            <h2><Icon name="shield" /> {t('admin.sso')}</h2>
            {#if o.sso.saml?.enabled}
              <dl class="kv">
                {#if o.sso.saml.entity_id}<dt>{t('admin.ssoEntityId')}</dt><dd class="detail">{o.sso.saml.entity_id}</dd>{/if}
                {#if o.sso.saml.acs_url}<dt>{t('admin.ssoAcs')}</dt><dd class="detail">{o.sso.saml.acs_url}</dd>{/if}
                {#if o.sso.saml.metadata_url}<dt>{t('admin.ssoMetadata')}</dt><dd class="detail"><a href={o.sso.saml.metadata_url}>{o.sso.saml.metadata_url}</a></dd>{/if}
                <dt>{t('admin.ssoIdp')}</dt><dd class="detail">{o.sso.saml.idp_entity_id || '—'}</dd>
                {#if o.sso.saml.metadata_refreshed}<dt>{t('admin.ssoRefreshed')}</dt><dd>{formatDateTime(o.sso.saml.metadata_refreshed, lang())}</dd>{/if}
              </dl>
              {#if o.sso.saml.last_error}<p class="error-text" role="status">{t('admin.ssoLastError')}: {o.sso.saml.last_error}</p>{/if}
            {:else}<p class="muted">{t('admin.ssoNotConfigured')}</p>{/if}
            <h3>{t('admin.scim')}</h3>
            {#if o.sso.scim?.enabled}
              <dl class="kv">
                <dt>{t('admin.scimBaseUrl')}</dt><dd class="detail">{o.sso.scim.base_url}</dd>
                <dt>{t('admin.scimTokens')}</dt><dd>{(o.sso.scim.tokens ?? []).join(', ')}</dd>
              </dl>
            {:else}<p class="muted">{t('admin.ssoNotConfigured')}</p>{/if}
          </section>
        {/if}
        <section class="card">
          <h2><Icon name="log" /> {t('admin.counts')}</h2>
          <dl class="kv">{#each Object.entries(o.counts) as [k, v] (k)}<dt>{k}</dt><dd>{formatNumber(v as number, lang())}</dd>{/each}</dl>
        </section>
      </div>
      {#if o.ai}
        <section class="card">
          <h2><Icon name="sparkles" /> {t('ai.admin.title')}</h2>
          <p class="muted">{t(o.ai.enabled ? 'ai.admin.enabled' : 'ai.admin.disabled')}</p>
          {#if o.ai.providers?.length}
            <table class="data">
              <thead><tr><th scope="col">Name</th><th scope="col">Kind</th><th scope="col">Model</th><th scope="col">Host</th><th scope="col">{t('admin.region')}</th></tr></thead>
              <tbody>{#each o.ai.providers as pv (pv.name)}<tr><td>{pv.name}</td><td>{pv.kind}</td><td>{pv.model}</td><td>{pv.host}</td><td>{pv.residency}</td></tr>{/each}</tbody>
            </table>
          {/if}
        </section>
      {/if}
      {#if o.sessions?.length}
        <section class="card">
          <h2>{t('admin.sessions')}</h2>
          <table class="data"><tbody>{#each o.sessions as s (s.presentation_id)}<tr><td>{s.title}</td><td>{s.code}</td><td>{s.active ? '●' : '○'}</td><td>{s.online} online</td><td>{s.participants}</td><td>{s.durability ?? ''}</td></tr>{/each}</tbody></table>
        </section>
      {/if}
    {:else}
      <div class="center"><span class="spinner"></span></div>
    {/if}
  </div>
</Shell>

<Modal bind:open={adding} title={t('admin.addUser')}>
  <form id="add-user" onsubmit={addUser}>
    <label class="field"><span>{t('login.email')}</span><input type="email" bind:value={form.email} required /></label>
    <label class="field"><span>{t('admin.name')}</span><input bind:value={form.name} /></label>
    <label class="field"><span>{t('admin.role')}</span><select bind:value={form.role}>{#each roles as r (r)}<option value={r}>{t('admin.role.' + r)}</option>{/each}</select></label>
    <label class="field"><span>{t('org.unit')}</span><select bind:value={form.unit_id}>
      {#if unitsView?.global}<option value="">—</option>{/if}
      {#each unitOpts as o (o.id)}<option value={o.id}>{o.label}</option>{/each}
    </select></label>
    {#if canInvite}<label class="check"><input type="checkbox" bind:checked={form.invite} />{t('admin.invite')}</label>{/if}
    {#if !form.invite}<label class="field"><span>{t('admin.initialPassword')}</span><input type="password" bind:value={form.password} autocomplete="new-password" /></label>{/if}
    {#if formError}<p class="error-text" role="alert">{formError}</p>{/if}
  </form>
  {#snippet footer()}
    <button class="btn" onclick={() => (adding = false)}>{t('common.cancel')}</button>
    <button class="btn primary" type="submit" form="add-user">{t('dash.create')}</button>
  {/snippet}
</Modal>

<style>
  /* Labels never break inside; when the tabs do not fit on one line they wrap as whole tabs. */
  .tabs { display: flex; flex-wrap: wrap; gap: 0 0.2rem; border-bottom: 1px solid var(--border); margin-bottom: 1rem; }
  .tabs button { display: flex; gap: 0.4rem; align-items: center; min-height: 46px; padding: 0 0.8rem; white-space: nowrap; border: 0; background: none; font: inherit; font-weight: 650; color: var(--muted); cursor: pointer; border-bottom: 3px solid transparent; }
  .tabs button[aria-selected='true'] { color: var(--text); border-bottom-color: var(--primary); }
  .panel { display: grid; gap: 1rem; }
  .table-wrap { padding: 0; overflow: auto; }
  .acts { display: flex; gap: 0.3rem; justify-content: flex-end; flex-wrap: wrap; }
  td select { min-height: 36px; padding: 0.2rem 0.4rem; }
  .nowrap { white-space: nowrap; }
  .detail { font-family: var(--font-mono); word-break: break-all; }
  .tiles { display: grid; grid-template-columns: repeat(auto-fill, minmax(190px, 1fr)); gap: 0.8rem; }
  .tile { display: grid; gap: 0.2rem; }
  .tile span { color: var(--muted); font-size: 0.8rem; font-weight: 700; text-transform: uppercase; letter-spacing: 0.05em; }
  .tile strong { font-size: 1.5rem; }
  .grid2 { display: grid; grid-template-columns: repeat(auto-fit, minmax(320px, 1fr)); gap: 1rem; }
  h2 { display: flex; align-items: center; gap: 0.5rem; font-size: 1.1rem; }
  .kv { display: grid; grid-template-columns: auto 1fr; gap: 0.35rem 1rem; margin: 0; }
  .kv dt { color: var(--muted); }
  .kv dd { margin: 0; font-weight: 650; }
  .warn { color: var(--danger); }
</style>
