<script lang="ts">
  import type { Settings, Team } from '../lib/types';
  import { MAX_TEAMS, MAX_TEAM_NAME, MIN_TEAMS, enableTeams, resizeTeams, teamProblems } from '../lib/teams';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  // Team play settings: on/off, number of teams with names and colours, how
  // participants are assigned and how team scores are computed.
  let { settings, changed }: { settings: Settings; changed: () => void } = $props();

  const tr = (k: string, v?: Record<string, string | number>) => t(k, v);
  const ts = $derived(settings.teams);
  const on = $derived(!!ts?.enabled);
  const teams = $derived(ts?.teams ?? []);
  const problems = $derived(teamProblems(ts));

  function toggle(enabled: boolean) {
    settings.teams = enabled ? enableTeams(settings.teams, tr) : { ...settings.teams!, enabled: false };
    changed();
  }
  function count(n: number) {
    if (!settings.teams) return;
    settings.teams.teams = resizeTeams(teams, n, tr);
    changed();
  }
  function update(i: number, patch: Partial<Team>) {
    if (!settings.teams) return;
    settings.teams.teams = teams.map((x, k) => (k === i ? { ...x, ...patch } : x));
    changed();
  }
  function set<K extends 'assign' | 'scoring'>(k: K, v: NonNullable<Settings['teams']>[K]) {
    if (!settings.teams) return;
    settings.teams[k] = v;
    changed();
  }
  const val = (e: Event) => (e.currentTarget as HTMLInputElement).value;
</script>

<fieldset class="group teams">
  <legend>{t('teams.title')}</legend>
  <label class="check"><input type="checkbox" checked={on} onchange={(e) => toggle((e.currentTarget as HTMLInputElement).checked)} />{t('teams.enable')}</label>
  {#if on}
    <div class="count">
      <span class="label" id="team-count">{t('teams.count')}</span>
      <button class="btn sm icon" aria-label={t('teams.fewer')} disabled={teams.length <= MIN_TEAMS} onclick={() => count(teams.length - 1)}><Icon name="minus" size={16} /></button>
      <output aria-labelledby="team-count" aria-live="polite">{teams.length}</output>
      <button class="btn sm icon" aria-label={t('teams.more')} disabled={teams.length >= MAX_TEAMS} onclick={() => count(teams.length + 1)}><Icon name="plus" size={16} /></button>
    </div>
    <ol class="list">
      {#each teams as tm, i (tm.id)}
        <li>
          <label class="sr-only" for="team-color-{tm.id}">{t('teams.color', { n: i + 1 })}</label>
          <input id="team-color-{tm.id}" type="color" value={tm.color} oninput={(e) => update(i, { color: val(e).toUpperCase() })} />
          <label class="sr-only" for="team-name-{tm.id}">{t('teams.name', { n: i + 1 })}</label>
          <input id="team-name-{tm.id}" class="name" value={tm.name} maxlength={MAX_TEAM_NAME} oninput={(e) => update(i, { name: val(e) })} />
        </li>
      {/each}
    </ol>
    {#if problems.length}<ul class="problems" role="status">{#each problems as p (p)}<li>{t(p)}</li>{/each}</ul>{/if}
    <fieldset class="sub">
      <legend>{t('teams.assign')}</legend>
      <label class="check"><input type="radio" name="team-assign" checked={ts?.assign !== 'auto'} onchange={() => set('assign', 'choose')} />{t('teams.assign.choose')}</label>
      <label class="check"><input type="radio" name="team-assign" checked={ts?.assign === 'auto'} onchange={() => set('assign', 'auto')} />{t('teams.assign.auto')}</label>
    </fieldset>
    <fieldset class="sub">
      <legend>{t('teams.scoring')}</legend>
      <label class="check"><input type="radio" name="team-scoring" checked={ts?.scoring !== 'sum'} onchange={() => set('scoring', 'average')} />{t('teams.scoring.average')}</label>
      <label class="check"><input type="radio" name="team-scoring" checked={ts?.scoring === 'sum'} onchange={() => set('scoring', 'sum')} />{t('teams.scoring.sum')}</label>
    </fieldset>
    <p class="hint">{t('teams.hint')}</p>
  {/if}
</fieldset>

<style>
  .teams { display: grid; gap: 0.5rem; }
  .count { display: flex; align-items: center; gap: 0.5rem; }
  .count .label { font-weight: 650; font-size: 0.92rem; margin-right: auto; }
  .count .btn { min-width: 44px; min-height: 44px; }
  output { font-weight: 800; min-width: 1.6rem; text-align: center; font-variant-numeric: tabular-nums; }
  .list { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.3rem; }
  .list li { display: flex; gap: 0.4rem; align-items: center; }
  .list input[type='color'] { width: 44px; height: 44px; padding: 2px; flex: none; }
  .name { flex: 1; min-width: 0; min-height: 44px; }
  .sub { border: 0; padding: 0; margin: 0; }
  .sub legend { font-weight: 650; font-size: 0.9rem; padding: 0; }
  .problems { margin: 0; color: var(--danger); font-weight: 650; font-size: 0.88rem; }
</style>
