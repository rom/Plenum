<script lang="ts">
  import { ask } from '../state/ask.svelte';
  import { api } from '../lib/api';
  import type { Group, GroupMember, UnitsView } from '../lib/types';
  import { unitOptions, unitPath } from '../lib/org';
  import { errorText, toast } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  // Groups tab: groups in the caller's units (and global groups for
  // administrators) and their members.
  let view = $state<UnitsView | null>(null);
  let groups = $state<Group[]>([]);
  let members = $state<GroupMember[]>([]);
  let open = $state('');
  let name = $state('');
  let unitId = $state('');
  let email = $state('');
  let status = $state('');

  const units = $derived(view?.units ?? []);
  const current = $derived(groups.find((g) => g.id === open));

  async function load() {
    try {
      view = await api.get<UnitsView>('/api/v1/admin/units');
      groups = await api.get<Group[]>('/api/v1/admin/groups');
      if (!view.global && !unitId && view.units.length) unitId = unitOptions(view.units)[0].id;
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }
  load();

  async function loadMembers(id: string) {
    open = id;
    members = await api.get<GroupMember[]>('/api/v1/admin/groups/' + id + '/members').catch(() => []);
  }

  async function run(fn: () => Promise<unknown>, done: string) {
    try {
      await fn();
      status = done;
      await load();
      if (open) await loadMembers(open);
    } catch (e) {
      status = errorText(e, t('common.error'));
      toast(status, 'error');
    }
  }
  function create(e: SubmitEvent) {
    e.preventDefault();
    const n = name.trim();
    run(() => api.post('/api/v1/admin/groups', { name: n, unit_id: unitId }), t('org.groupCreated', { name: n }));
    name = '';
  }
  async function remove(g: Group) {
    if (!(await ask(t('org.confirmDeleteGroup', { name: g.name }), { danger: true }))) return;
    if (open === g.id) open = '';
    run(() => api.del('/api/v1/admin/groups/' + g.id), t('org.groupDeleted', { name: g.name }));
  }
  function addMember(e: SubmitEvent) {
    e.preventDefault();
    const m = email.trim();
    run(() => api.post('/api/v1/admin/groups/' + open + '/members', { email: m }), t('org.memberAdded', { email: m }));
    email = '';
  }
  function removeMember(m: GroupMember) {
    run(() => api.del('/api/v1/admin/groups/' + open + '/members/' + m.user_id), t('org.memberRemoved', { email: m.email }));
  }
</script>

<section class="card">
  <form class="inline" onsubmit={create}>
    <label class="field"><span>{t('org.groupName')}</span><input bind:value={name} maxlength="120" required /></label>
    <label class="field"><span>{t('org.unit')}</span>
      <select bind:value={unitId}>
        {#if view?.global}<option value="">{t('org.globalGroup')}</option>{/if}
        {#each unitOptions(units) as o (o.id)}<option value={o.id}>{o.label}</option>{/each}
      </select>
    </label>
    <button class="btn primary" type="submit"><Icon name="plus" size={18} />{t('org.addGroup')}</button>
  </form>
</section>

<div class="table-wrap card">
  <table class="data">
    <thead><tr><th>{t('org.groupName')}</th><th>{t('org.unit')}</th><th>{t('org.memberCount')}</th><th><span class="sr-only">{t('admin.action')}</span></th></tr></thead>
    <tbody>
      {#each groups as g (g.id)}
        <tr>
          <td><strong>{g.name}</strong></td>
          <td>{g.unit_id ? unitPath(units, g.unit_id) : t('org.globalGroup')}</td>
          <td>{g.members}</td>
          <td class="acts">
            <button class="btn sm" type="button" aria-expanded={open === g.id} aria-controls="group-members" onclick={() => (open === g.id ? (open = '') : loadMembers(g.id))}><Icon name="users" size={16} />{t('org.membersButton')}</button>
            <button class="btn sm ghost icon" type="button" aria-label="{t('common.delete')} {g.name}" onclick={() => remove(g)}><Icon name="trash" size={16} /></button>
          </td>
        </tr>
      {:else}
        <tr><td colspan="4" class="muted">{t('org.noGroups')}</td></tr>
      {/each}
    </tbody>
  </table>
</div>

{#if current}
  <section class="card" id="group-members" aria-labelledby="gm-h">
    <h2 id="gm-h"><Icon name="users" />{t('org.membersOf', { name: current.name })}</h2>
    <ul class="plain">
      {#each members as m (m.user_id)}
        <li><span class="who">{m.name ? m.name + ' (' + m.email + ')' : m.email}{#if m.disabled} <small class="muted">{t('admin.disabled')}</small>{/if}</span>
          <button class="btn ghost icon" type="button" aria-label={t('org.removeMember', { email: m.email })} onclick={() => removeMember(m)}><Icon name="x" size={18} /></button></li>
      {:else}
        <li class="muted">{t('org.noMembers')}</li>
      {/each}
    </ul>
    <form class="inline" onsubmit={addMember}>
      <label class="field"><span>{t('org.addMember')}</span><input type="email" bind:value={email} maxlength="320" required /></label>
      <button class="btn" type="submit"><Icon name="plus" size={18} />{t('org.add')}</button>
    </form>
  </section>
{/if}
<p class="sr-only" role="status" aria-live="polite">{status}</p>

<style>
  h2 { display: flex; align-items: center; gap: 0.5rem; font-size: 1.1rem; margin-top: 0; }
  .inline { display: flex; gap: 0.5rem; align-items: flex-end; flex-wrap: wrap; }
  .inline .field { flex: 1; min-width: 12rem; margin: 0; }
  .inline .btn { min-height: 44px; }
  .table-wrap { padding: 0; overflow: auto; }
  .acts { display: flex; gap: 0.3rem; justify-content: flex-end; flex-wrap: wrap; }
  .plain { list-style: none; padding: 0; margin: 0 0 0.6rem; display: grid; gap: 0.2rem; }
  .plain li { display: flex; gap: 0.5rem; align-items: center; min-height: 44px; border-bottom: 1px solid var(--border); }
  .who { flex: 1; overflow-wrap: anywhere; }
</style>
