<script lang="ts">
  // A slide's sound: an opening sound and a soundtrack (each on the big
  // screen, phones or both), or silence for the presentation's background
  // track on this slide.
  import type { Settings, Slide } from '../lib/types';
  import type { SlideSound, Sound } from '../lib/sound';
  import type { AudioInfo } from '../lib/types';
  import { t } from '../state/i18n.svelte';
  import SoundField from './SoundField.svelte';

  let { slide, settings, changed, info }: { slide: Slide; settings: Settings; changed: () => void; info?: AudioInfo | null } = $props();

  function setPart(part: 'open' | 'track', s: Sound | undefined) {
    const next: SlideSound = { ...(slide.sound ?? {}), [part]: s };
    if (!s) delete next[part];
    slide.sound = next.open || next.track || next.silence ? next : undefined;
    changed();
  }
  function setSilence(on: boolean) {
    const next: SlideSound = { ...(slide.sound ?? {}), silence: on || undefined };
    slide.sound = next.open || next.track || next.silence ? next : undefined;
    changed();
  }
</script>

<details class="snd-ed" open={!!slide.sound}>
  <summary>{t('sound.slideTitle')}</summary>
  <SoundField label={t('sound.open')} kind="cue" value={slide.sound?.open} onchange={(s) => setPart('open', s)} {info} {slide} />
  <SoundField label={t('sound.slideTrack')} kind="track" value={slide.sound?.track} onchange={(s) => setPart('track', s)} {info} hint={t('sound.slideTrackHint')} {slide} />
  {#if settings.sound?.background && !slide.sound?.track}
    <label class="check"><input type="checkbox" checked={!!slide.sound?.silence} onchange={(e) => setSilence((e.currentTarget as HTMLInputElement).checked)} />{t('sound.silence')}</label>
  {/if}
</details>

<style>
  .snd-ed { margin: 0 0 1rem; }
  .snd-ed summary { cursor: pointer; font-weight: 650; margin-bottom: 0.5rem; }
</style>
