<script lang="ts">
  // The presentation's sound: a background track that continues across
  // slides, and short sounds for live events, each on or off per target and
  // with its default effect or one chosen from the sound library.
  import { onDestroy } from 'svelte';
  import { BUILTIN_PREFIX, DEFAULT_EVENTS, EVENT_EFFECT, EVENT_TARGETS, SOUND_EVENTS, type SoundEvent, type SoundSettings, type Sound } from '../lib/sound';
  import { EFFECT_CATEGORIES, LIBRARY, librarySrc, nameKey } from '../lib/soundlib/index';
  import { previewer } from '../lib/soundpreview';
  import type { AudioInfo, Settings } from '../lib/types';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';
  import SoundField from './SoundField.svelte';
  import SoundLibrary from './SoundLibrary.svelte';

  let { settings, changed, info }: { settings: Settings; changed: () => void; info?: AudioInfo | null } = $props();
  const uid = $props.id();

  const events = $derived(settings.sound?.events ?? {});
  const effects = $derived(settings.sound?.effects ?? {});
  const libEffects = EFFECT_CATEGORIES.map((c) => ({ c, items: LIBRARY.filter((x) => x.kind === 'effect' && x.category === c) }));
  const anyEvent = $derived(Object.keys(events).length > 0);
  // The event whose sound is being chosen in the sound library, if any.
  let browseEv = $state<SoundEvent | null>(null);

  function store(next: SoundSettings) {
    if (next.events && Object.keys(next.events).length === 0) delete next.events;
    if (next.effects && Object.keys(next.effects).length === 0) delete next.effects;
    settings.sound = next.background || next.events || next.effects ? next : undefined;
    changed();
  }
  function setEffect(ev: SoundEvent, src: string) {
    const fx = { ...(settings.sound?.effects ?? {}) };
    if (src) fx[ev] = src;
    else delete fx[ev];
    store({ ...(settings.sound ?? {}), effects: fx });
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
    store({ ...(settings.sound ?? {}), events: on ? { ...DEFAULT_EVENTS } : {}, effects: on ? settings.sound?.effects : {} });
  }

  const eventSrc = (ev: SoundEvent) => effects[ev] || BUILTIN_PREFIX + EVENT_EFFECT[ev];
  onDestroy(() => previewer.stop());
</script>

<fieldset class="group snd-set">
  <legend><Icon name="volume" size={18} />{t('sound.title')}</legend>
  <p class="hint">{t('sound.settingsHint')}</p>
  <SoundField label={t('sound.background')} kind="track" value={settings.sound?.background} onchange={setBackground} {info} hint={t('sound.backgroundHint')} />
  <label class="check"><input type="checkbox" checked={anyEvent} onchange={(e) => toggleEvents((e.currentTarget as HTMLInputElement).checked)} />{t('sound.events')}</label>
  {#if anyEvent}
    <table class="evts">
      <caption class="sr-only">{t('sound.events')}</caption>
      <thead><tr><th scope="col">{t('sound.event')}</th><th scope="col">{t('sound.playOn')}</th><th scope="col">{t('sound.eventSound')}</th><th scope="col"><span class="sr-only">{t('sound.preview')}</span></th></tr></thead>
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
            <td>
              <select aria-label={t('sound.eventSoundFor', { event: t('sound.event.' + ev) })} value={effects[ev] ?? ''} onchange={(e) => setEffect(ev, (e.currentTarget as HTMLSelectElement).value)}>
                <option value="">{t('sound.eventDefault', { name: t('sound.builtin.' + EVENT_EFFECT[ev]) })}</option>
                {#if effects[ev] && !effects[ev]?.startsWith('library:')}<option value={effects[ev]}>{t('sound.uploaded')}</option>{/if}
                {#each libEffects as g (g.c)}
                  <optgroup label={t('soundlib.cat.' + g.c)}>
                    {#each g.items as x (x.id)}<option value={librarySrc(x.id)}>{t(nameKey(x.id))}</option>{/each}
                  </optgroup>
                {/each}
              </select>
            </td>
            <td><div class="acts">
              <button class="btn sm ghost icon" type="button" aria-label={t('sound.previewEvent', { event: t('sound.event.' + ev) })} title={t('sound.preview')} onclick={() => previewer.play(eventSrc(ev))}><Icon name="play" size={16} /></button>
              <button class="btn sm ghost icon" type="button" aria-expanded={browseEv === ev} aria-controls="{uid}-evlib" aria-label={t('sound.browseEvent', { event: t('sound.event.' + ev) })} title={t('soundlib.browse')} onclick={() => (browseEv = browseEv === ev ? null : ev)}><Icon name="search" size={16} /></button>
            </div></td>
          </tr>
        {/each}
      </tbody>
    </table>
    <div id="{uid}-evlib" hidden={!browseEv}>
      {#if browseEv}
        {@const ev = browseEv}
        <p class="evlib-h"><strong>{t('sound.browsingEvent', { event: t('sound.event.' + ev) })}</strong>
          <button class="btn sm" type="button" onclick={() => (browseEv = null)}>{t('soundlib.close')}</button></p>
        <SoundLibrary kind="cue" org={info?.upload !== false} onpick={(snd) => { setEffect(ev, snd.src); browseEv = null; }} />
      {/if}
    </div>
    <p class="hint">{t('sound.eventsHint')}</p>
  {/if}
</fieldset>

<style>
  .snd-set legend { display: flex; align-items: center; gap: 0.4rem; }
  .evts { border-collapse: collapse; width: 100%; margin: 0.3rem 0; }
  .evts th, .evts td { text-align: left; padding: 0.25rem 0.4rem 0.25rem 0; font-weight: normal; }
  .evts thead th { font-weight: 650; font-size: 0.9rem; color: var(--muted); }
  .evts select { min-width: 9rem; max-width: 100%; }
  .snd-set { overflow-x: auto; }
  .acts { display: flex; gap: 0.2rem; }
  .evlib-h { display: flex; gap: 0.6rem; align-items: center; flex-wrap: wrap; justify-content: space-between; margin: 0.4rem 0; }
</style>
