<script lang="ts">
  import { api, ApiError } from '../lib/api';
  import type { Group, GroupGrant } from '../lib/types';
  import { groupShareRoles, type ShareRole } from '../lib/sharing';
  import { errorText } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  // Group part of the share dialog: search groups, share with one, change
  // or remove group access. Each member gets at most what their own role
  // allows (the server caps it).
  let { base, grants, reload }: { base: string; grants: GroupGrant[]; reload: () => Promise<void> } = $props();

  let q = $state('');
  let role = $state<ShareRole>('viewer');
  let found = $state<Group[]>([]);
  let searched = $state(false);
  let status = $state('');
  let timer: ReturnType<typeof setTimeout> | undefined;

  function onInput() {
    clearTimeout(timer);
    const v = q.trim();
    if ([...v].length < 2) {
      found = [];
      searched = false;
      return;
    }
    timer = setTimeout(async () => {
      found = await api.get<Group[]>('/api/v1/groups/search?q=' + encodeURIComponent(v)).catch(() => []);
      searched = true;
    }, 250);
  }

  function explain(e: unknown): string {
    if (e instanceof ApiError && e.code === 'no_group') return t('share.noGroup');
    return errorText(e, t('common.error'));
  }

  async function act(fn: () => Promise<unknown>, done: string) {
    try {
      await fn();
      status = done;
    } catch (e) {
      status = explain(e);
    }
    await reload();
  }
  const add = (g: Group) => act(() => api.post(base + '/groups', { group_id: g.id, role }), t('share.groupAdded', { name: g.name })).then(() => {
    q = '';
    found = [];
    searched = false;
  });
  const change = (g: GroupGrant, r: string) => act(() => api.put(base + '/groups/' + g.group_id, { role: r }), t('share.updated', { name: g.name }));
  const remove = (g: GroupGrant) => act(() => api.del(base + '/groups/' + g.group_id), t('share.removed', { name: g.name }));
</script>

<h3>{t('share.groups')}</h3>
<div class="row2">
  <label class="field"><span>{t('share.groupSearch')}</span><input type="search" bind:value={q} oninput={onInput} maxlength="120" autocomplete="off" /></label>
  <label class="field"><span>{t('share.role')}</span>
    <select bind:value={role}>{#each groupShareRoles as r (r)}<option value={r}>{t('share.role.' + r)}</option>{/each}</select>
  </label>
</div>
{#if found.length}
  <ul class="list" aria-label={t('share.suggestions')}>
    {#each found.filter((g) => !grants.some((x) => x.group_id === g.id)) as g (g.id)}
      <li><span class="who"><Icon name="users" size={18} />{g.name} <small class="muted">{t('org.members', { count: g.members })}</small></span>
        <button class="btn sm" type="button" onclick={() => add(g)}><Icon name="share" size={16} />{t('share.shareWith', { name: g.name })}</button></li>
    {/each}
  </ul>
{:else if searched}
  <p class="muted small">{t('share.noGroup')}</p>
{/if}
<p class="muted small">{t('share.groupHint')}</p>
<ul class="list">
  {#each grants as g (g.group_id)}
    <li>
      <span class="who"><Icon name="users" size={18} /><span>{g.name} <small class="muted">{t('org.members', { count: g.members })}</small></span></span>
      <label class="sr-only" for="grole-{g.group_id}">{t('share.accessFor', { name: g.name })}</label>
      <select id="grole-{g.group_id}" value={g.role} onchange={(e) => change(g, (e.currentTarget as HTMLSelectElement).value)}>
        {#each groupShareRoles as r (r)}<option value={r}>{t('share.role.' + r)}</option>{/each}
      </select>
      <button class="btn ghost icon" type="button" aria-label={t('share.remove', { name: g.name })} title={t('share.remove', { name: g.name })} onclick={() => remove(g)}><Icon name="x" size={18} /></button>
    </li>
  {:else}
    <li class="muted">{t('share.noGroups')}</li>
  {/each}
</ul>
<p class="sr-only" role="status" aria-live="polite">{status}</p>

<style>
  h3 { font-size: 1rem; margin: 0.9rem 0 0.4rem; }
  .small { font-size: 0.85rem; margin: 0.2rem 0; }
  .row2 { display: flex; gap: 0.6rem; align-items: flex-end; flex-wrap: wrap; }
  .row2 .field { flex: 1; min-width: 10rem; margin: 0; }
  .list { list-style: none; padding: 0; margin: 0.3rem 0; display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.3rem; }
  .list li { display: flex; align-items: center; gap: 0.5rem; padding: 0.35rem 0; border-bottom: 1px solid var(--border); min-height: 48px; flex-wrap: wrap; }
  /* break-word (not anywhere) keeps the name's min-content width, so it wraps between words and the role select moves to the next line instead. */
  .who { display: flex; align-items: center; gap: 0.5rem; flex: 1 1 14rem; min-width: 0; overflow-wrap: break-word; }
  .who > span { min-width: 0; }
  .list select { min-height: 44px; width: auto; max-width: 100%; }
</style>
