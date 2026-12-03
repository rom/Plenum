<script lang="ts">
  import { ask } from '../state/ask.svelte';
  import { api } from '../lib/api';
  import type { UnitAdmin, UnitsView } from '../lib/types';
  import { subtreeIds, unitOptions, unitPath } from '../lib/org';
  import { errorText, toast } from '../state/app.svelte';
  import { t, lang } from '../state/i18n.svelte';
  import { formatDateTime } from '../lib/format';
  import UnitTree from './UnitTree.svelte';
  import Icon from './Icon.svelte';

  // Units tab of the administration page: the unit tree, the selected
  // unit's details, its unit admins and the presentations owned there.
  let view = $state<UnitsView | null>(null);
  let admins = $state<UnitAdmin[]>([]);
  let pres = $state<{ id: string; title: string; owner_email: string; updated_at: number }[]>([]);
  let selected = $state('');
  let newName = $state('');
  let childName = $state('');
  let rename = $state('');
  let parent = $state('');
  let adminEmail = $state('');
  let status = $state('');

  const units = $derived(view?.units ?? []);
  const unit = $derived(units.find((u) => u.id === selected));
  const global = $derived(!!view?.global);
  const moveTargets = $derived.by(() => {
    if (!unit) return [];
    const below = subtreeIds(units, unit.id);
    return unitOptions(units).filter((o) => !below.has(o.id));
  });

  async function load() {
    try {
      view = await api.get<UnitsView>('/api/v1/admin/units');
      admins = await api.get<UnitAdmin[]>('/api/v1/admin/unit-admins');
      if (!selected && view.units.length) selected = view.units.find((u) => !u.parent_id)?.id ?? view.units[0].id;
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }
  load();

  $effect(() => {
    const id = selected;
    if (!id) return;
    const u = units.find((x) => x.id === id);
    rename = u?.name ?? '';
    parent = u?.parent_id ?? '';
    api
      .get<typeof pres>('/api/v1/admin/presentations?unit=' + encodeURIComponent(id))
      .then((l) => (pres = l))
      .catch(() => (pres = []));
  });

  async function run(fn: () => Promise<unknown>, done: string) {
    try {
      await fn();
      status = done;
      await load();
    } catch (e) {
      status = errorText(e, t('common.error'));
      toast(status, 'error');
    }
  }
  const create = (name: string, parentId: string) =>
    run(() => api.post('/api/v1/admin/units', { name, parent_id: parentId }), t('org.unitCreated', { name }));

  function addRoot(e: SubmitEvent) {
    e.preventDefault();
    create(newName.trim(), '');
    newName = '';
  }
  function addChild(e: SubmitEvent) {
    e.preventDefault();
    create(childName.trim(), selected);
    childName = '';
  }
  function save(e: SubmitEvent) {
    e.preventDefault();
    run(() => api.put('/api/v1/admin/units/' + selected, { name: rename.trim(), parent_id: parent }), t('org.saved'));
  }
  async function remove() {
    const u = unit;
    if (!u || !(await ask(t('org.confirmDeleteUnit', { name: u.name }), { danger: true }))) return;
    run(() => api.del('/api/v1/admin/units/' + u.id), t('org.unitDeleted', { name: u.name })).then(() => (selected = ''));
  }
  function addAdmin(e: SubmitEvent) {
    e.preventDefault();
    run(() => api.post('/api/v1/admin/unit-admins', { unit_id: selected, email: adminEmail.trim() }), t('org.adminAdded', { email: adminEmail.trim() }));
    adminEmail = '';
  }
  function removeAdmin(a: UnitAdmin) {
    run(() => api.del('/api/v1/admin/units/' + a.unit_id + '/admins/' + a.user_id), t('org.adminRemoved', { email: a.email }));
  }
</script>

<div class="org">
  <section class="card" aria-labelledby="units-h">
    <h2 id="units-h"><Icon name="folder" />{t('org.units')}</h2>
    {#if view}
      <UnitTree {units} bind:selected label={t('org.units')} />
      {#if global}
        <form class="inline" onsubmit={addRoot}>
          <label class="field"><span>{t('org.newTopUnit')}</span><input bind:value={newName} maxlength="120" required /></label>
          <button class="btn" type="submit"><Icon name="plus" size={18} />{t('org.add')}</button>
        </form>
      {:else}
        <p class="muted small">{t('org.scopedHint')}</p>
      {/if}
    {:else}
      <div class="center"><span class="spinner"></span><span class="sr-only">{t('common.loading')}</span></div>
    {/if}
  </section>

  {#if unit}
    <section class="card" aria-labelledby="unit-h">
      <h2 id="unit-h">{unit.name}</h2>
      <p class="muted small">{unitPath(units, unit.id)}</p>
      {#if global}
        <form class="grid" onsubmit={save}>
          <label class="field"><span>{t('admin.name')}</span><input bind:value={rename} maxlength="120" required /></label>
          <label class="field"><span>{t('org.parent')}</span>
            <select bind:value={parent}>
              <option value="">{t('org.topLevel')}</option>
              {#each moveTargets as o (o.id)}<option value={o.id}>{o.label}</option>{/each}
            </select>
          </label>
          <div class="row"><button class="btn primary" type="submit">{t('common.save')}</button>
            <button class="btn danger" type="button" onclick={remove}><Icon name="trash" size={16} />{t('org.deleteUnit')}</button></div>
        </form>
        {#if (unit.depth ?? 1) < (view?.max_depth ?? 5)}
          <form class="inline" onsubmit={addChild}>
            <label class="field"><span>{t('org.newSubUnit')}</span><input bind:value={childName} maxlength="120" required /></label>
            <button class="btn" type="submit"><Icon name="plus" size={18} />{t('org.add')}</button>
          </form>
        {/if}
      {/if}

      <h3>{t('org.unitAdmins')}</h3>
      <ul class="plain">
        {#each admins.filter((a) => a.unit_id === unit.id) as a (a.user_id)}
          <li><Icon name="shield" size={16} /><span class="who">{a.name ? a.name + ' (' + a.email + ')' : a.email}</span>
            {#if global}<button class="btn ghost icon" type="button" aria-label={t('org.removeAdmin', { email: a.email })} onclick={() => removeAdmin(a)}><Icon name="x" size={18} /></button>{/if}</li>
        {:else}
          <li class="muted">{t('org.noAdmins')}</li>
        {/each}
      </ul>
      {#if global}
        <form class="inline" onsubmit={addAdmin}>
          <label class="field"><span>{t('org.addAdmin')}</span><input type="email" bind:value={adminEmail} maxlength="320" required /></label>
          <button class="btn" type="submit"><Icon name="plus" size={18} />{t('org.add')}</button>
        </form>
      {/if}

      <h3>{t('org.presentations')}</h3>
      <ul class="plain">
        {#each pres as p (p.id)}
          <li><a href="/results/{p.id}">{p.title}</a><small class="muted">{p.owner_email} · {formatDateTime(p.updated_at, lang())}</small></li>
        {:else}
          <li class="muted">{t('org.noPresentations')}</li>
        {/each}
      </ul>
    </section>
  {/if}
</div>
<p class="sr-only" role="status" aria-live="polite">{status}</p>

<style>
  .org { display: grid; grid-template-columns: minmax(260px, 1fr) 2fr; gap: 1rem; align-items: start; }
  @media (max-width: 800px) { .org { grid-template-columns: 1fr; } }
  h2 { display: flex; align-items: center; gap: 0.5rem; font-size: 1.1rem; margin-top: 0; }
  h3 { font-size: 1rem; margin: 1rem 0 0.4rem; }
  .small { font-size: 0.85rem; }
  .inline { display: flex; gap: 0.5rem; align-items: flex-end; flex-wrap: wrap; margin-top: 0.6rem; }
  .inline .field { flex: 1; min-width: 12rem; margin: 0; }
  .inline .btn { min-height: 44px; }
  .grid { display: grid; gap: 0.5rem; }
  .plain { list-style: none; padding: 0; margin: 0; display: grid; gap: 0.2rem; }
  .plain li { display: flex; gap: 0.5rem; align-items: center; min-height: 40px; flex-wrap: wrap; border-bottom: 1px solid var(--border); }
  .who { flex: 1; overflow-wrap: anywhere; }
</style>
