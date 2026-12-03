<script lang="ts">
  import { api, ApiError } from '../lib/api';
  import { clampParticipants, consoleURL, MIN_PARTICIPANTS, screenURL, SKILLS, startErrorKey, type RehearsalRun, type RehearsalSettings } from '../lib/rehearsal';
  import type { RehearsalMode } from '../lib/types';
  import { errorText, navigate, toast } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';
  import Modal from './Modal.svelte';

  // "Rehearse with simulated audience": starts a private, unsaved copy of the
  // presentation with a simulated audience and opens the presenter console.
  let { open = $bindable(false), id }: { open?: boolean; id: string } = $props();

  const uid = 'rh-' + Math.random().toString(36).slice(2, 8);
  let cfg = $state<RehearsalSettings | null>(null);
  let loadErr = $state('');
  let mode = $state<RehearsalMode>('rehearsal');
  let participants = $state(30);
  let skill = $state(0.6);
  let allowJoin = $state(true);
  let openScreen = $state(true);
  let busy = $state(false);

  $effect(() => {
    if (open && !cfg) load();
  });

  async function load() {
    try {
      cfg = await api.get<RehearsalSettings>('/api/v1/rehearsal');
      participants = cfg.default_participants;
      skill = cfg.default_skill;
      if (!cfg.enabled) loadErr = t('rehearsal.disabled');
    } catch (e) {
      loadErr = errorText(e, t('common.error'));
    }
  }

  const max = $derived(cfg?.max_participants ?? 500);

  async function start(e: SubmitEvent) {
    e.preventDefault();
    if (busy || !cfg?.enabled) return;
    busy = true;
    // Open the big screen now (inside the click) so pop-up blockers allow it.
    const win = openScreen ? window.open('', 'plenum-rehearsal-screen', 'popup,width=1280,height=720') : null;
    try {
      const run = await api.post<RehearsalRun>(`/api/v1/presentations/${id}/rehearsals`, {
        mode,
        participants: clampParticipants(participants, max),
        skill,
        allow_join: allowJoin,
      });
      if (win) win.location.href = screenURL(run.id);
      open = false;
      navigate(consoleURL(run.id));
    } catch (err) {
      win?.close();
      const k = startErrorKey(err instanceof ApiError ? err.code : undefined);
      toast(k ? t(k) : errorText(err, t('common.error')), 'error');
    } finally {
      busy = false;
    }
  }
</script>

<Modal bind:open title={t('rehearsal.start')}>
  {#if loadErr}
    <p class="error-text" role="alert">{loadErr}</p>
  {:else if !cfg}
    <div class="center" aria-busy="true"><span class="spinner"></span><span class="sr-only">{t('common.loading')}</span></div>
  {:else}
    <form class="stack" onsubmit={start}>
      <p class="muted">{t('rehearsal.intro')}</p>
      {#if cfg.demo_enabled}
        <fieldset class="modes">
          <legend>{t('rehearsal.mode')}</legend>
          <label class="check"><input type="radio" name="{uid}-mode" value="rehearsal" bind:group={mode} /><span><b>{t('rehearsal.badge')}</b><br /><span class="muted">{t('rehearsal.modeRehearsal')}</span></span></label>
          <label class="check"><input type="radio" name="{uid}-mode" value="demo" bind:group={mode} /><span><b>{t('rehearsal.badgeDemo')}</b><br /><span class="muted">{t('rehearsal.modeDemo')}</span></span></label>
        </fieldset>
      {/if}
      <div class="field">
        <label for="{uid}-n">{t('rehearsal.participants')}</label>
        <input id="{uid}-n" type="number" min={MIN_PARTICIPANTS} {max} step="1" required bind:value={participants} aria-describedby="{uid}-nh" />
        <span id="{uid}-nh" class="hint">{t('rehearsal.participantsHint', { min: MIN_PARTICIPANTS, max })}</span>
      </div>
      <fieldset class="skills">
        <legend>{t('rehearsal.skill')}</legend>
        {#each SKILLS as s (s.key)}
          <label class="check"><input type="radio" name="{uid}-skill" value={s.value} bind:group={skill} />{t('rehearsal.skill.' + s.key)}</label>
        {/each}
      </fieldset>
      <label class="check"><input type="checkbox" bind:checked={allowJoin} /><span>{t('rehearsal.allowJoin')}<br /><span class="muted">{t('rehearsal.allowJoinHint')}</span></span></label>
      <label class="check"><input type="checkbox" bind:checked={openScreen} />{t('rehearsal.openScreen')}</label>
      <p class="note" role="note"><Icon name="shield" size={16} />{t('rehearsal.notKept')}</p>
      <div class="row end">
        <button class="btn" type="button" onclick={() => (open = false)}>{t('common.cancel')}</button>
        <button class="btn primary" type="submit" disabled={busy} aria-busy={busy}><Icon name="play" size={16} />{t('rehearsal.startButton')}</button>
      </div>
    </form>
  {/if}
</Modal>

<style>
  fieldset { border: 0; padding: 0; margin: 0; }
  legend { font-weight: 650; font-size: 0.92rem; margin-bottom: 0.2rem; }
  .skills { display: flex; gap: 1rem; flex-wrap: wrap; }
  .hint { color: var(--muted); font-size: 0.88rem; }
  .note { display: flex; gap: 0.4rem; align-items: center; font-size: 0.9rem; font-weight: 650; margin: 0; }
  .row.end { display: flex; justify-content: flex-end; gap: 0.6rem; }
  input[type='number'] { max-width: 8rem; }
</style>
