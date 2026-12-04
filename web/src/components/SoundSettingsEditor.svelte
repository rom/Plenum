<script lang="ts">
  // The presentation's sound: a background track that continues across
  // slides, and short sounds for live events, each on or off per target.
  import { onDestroy } from 'svelte';
  import { DEFAULT_EVENTS, EVENT_TARGETS, SOUND_EVENTS, SoundEngine, type SoundEvent, type SoundSettings, type Sound } from '../lib/sound';
  import type { AudioInfo, Settings } from '../lib/types';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';
  import SoundField from './SoundField.svelte';

  let { settings, changed, info }: { settings: Settings; changed: () => void; info?: AudioInfo | null } = $props();
  const uid = $props.id();

  const events = $derived(settings.sound?.events ?? {});
  const anyEvent = $derived(Object.keys(events).length > 0);

  function store(next: SoundSettings) {
    if (next.events && Object.keys(next.events).length === 0) delete next.events;
    settings.sound = next.background || next.events ? next : undefined;
    changed();
  }
  function setBackground(s: Sound | undefined) {
    const next: SoundSettings = { ...(settings.sound ?? {}), background: s };
    if (!s) delete next.background;
    store(next);
  }
  function setEvent(ev: SoundEvent, target: string) {
    const e = { ...(settings.sound?.events ?? {}) };
    if (target === 'off') delete e[ev];
    else e[ev] = target;
    store({ ...(settings.sound ?? {}), events: e });
  }
  function toggleEvents(on: boolean) {
    store({ ...(settings.sound ?? {}), events: on ? { ...DEFAULT_EVENTS } : {} });
  }

  let preview: SoundEngine | null = null;
  const effectOf: Record<SoundEvent, Parameters<SoundEngine['effect']>[0]> = {
    countdown: 'tick', time_up: 'gong', reveal: 'success', leaderboard: 'drumroll', qa_question: 'chime', answer: 'pop', reaction: 'pop',
  };
  function previewEvent(ev: SoundEvent) {
    preview ??= new SoundEngine({ enabled: true });
    void preview.unlock().then(() => preview?.effect(effectOf[ev]));
  }
  onDestroy(() => preview?.stop());
</script>

<fieldset class="group snd-set">
  <legend><Icon name="volume" size={18} />{t('sound.title')}</legend>
  <p class="hint">{t('sound.settingsHint')}</p>
  <SoundField label={t('sound.background')} kind="track" value={settings.sound?.background} onchange={setBackground} {info} hint={t('sound.backgroundHint')} />
  <label class="check"><input type="checkbox" checked={anyEvent} onchange={(e) => toggleEvents((e.currentTarget as HTMLInputElement).checked)} />{t('sound.events')}</label>
  {#if anyEvent}
    <table class="evts">
      <caption class="sr-only">{t('sound.events')}</caption>
      <thead><tr><th scope="col">{t('sound.event')}</th><th scope="col">{t('sound.playOn')}</th><th scope="col"><span class="sr-only">{t('sound.preview')}</span></th></tr></thead>
      <tbody>
        {#each SOUND_EVENTS as ev (ev)}
          <tr>
            <th scope="row" id="{uid}-{ev}">{t('sound.event.' + ev)}</th>
            <td>
              <select aria-labelledby="{uid}-{ev}" value={events[ev] ?? 'off'} onchange={(e) => setEvent(ev, (e.currentTarget as HTMLSelectElement).value)}>
                <option value="off">{t('sound.target.off')}</option>
                {#each EVENT_TARGETS[ev] as tg (tg)}<option value={tg}>{t('sound.target.' + tg)}</option>{/each}
              </select>
            </td>
            <td><button class="btn sm ghost icon" type="button" aria-label={t('sound.previewEvent', { event: t('sound.event.' + ev) })} title={t('sound.preview')} onclick={() => previewEvent(ev)}><Icon name="play" size={16} /></button></td>
          </tr>
        {/each}
      </tbody>
    </table>
    <p class="hint">{t('sound.eventsHint')}</p>
  {/if}
</fieldset>

<style>
  .snd-set legend { display: flex; align-items: center; gap: 0.4rem; }
  .evts { border-collapse: collapse; width: 100%; margin: 0.3rem 0; }
  .evts th, .evts td { text-align: left; padding: 0.25rem 0.4rem 0.25rem 0; font-weight: normal; }
  .evts thead th { font-weight: 650; font-size: 0.9rem; color: var(--muted); }
  .evts select { min-width: 9rem; }
</style>
