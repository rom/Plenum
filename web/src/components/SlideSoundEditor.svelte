<script lang="ts">
  // A slide's sound: the presentation's background track (inherited), or
  // overridden on this slide with an opening sound and a soundtrack (each on
  // the big screen, phones or both), or silence for the background track.
  import type { Settings, Slide } from '../lib/types';
  import type { SlideSound, Sound } from '../lib/sound';
  import type { AudioInfo } from '../lib/types';
  import { isOverridden, overriddenCount } from '../lib/scope';
  import { t } from '../state/i18n.svelte';
  import ScopeOverride from './ScopeOverride.svelte';
  import SoundField from './SoundField.svelte';

  let { slide, settings, changed, info, slides = [], disabled = false }: { slide: Slide; settings: Settings; changed: () => void; info?: AudioInfo | null; slides?: Slide[]; disabled?: boolean } = $props();

  // "Override for this slide" opens the fields before anything is chosen.
  let editing = $state(false);
  const own = $derived(editing || isOverridden(slide, 'sound'));
  const count = $derived(overriddenCount(slides, 'sound'));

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
  function reset() {
    editing = false;
    if (slide.sound) {
      slide.sound = undefined;
      changed();
    }
  }
</script>

<div class="snd-ed">
  <ScopeOverride label={t('sound.slideTitle')} overridden={own} inherited={t(settings.sound?.background ? 'scope.sound.track' : 'scope.sound.none')} override={() => (editing = true)} {reset} {count} {disabled}>
    <SoundField label={t('sound.open')} kind="cue" value={slide.sound?.open} onchange={(s) => setPart('open', s)} {info} {slide} />
    <SoundField label={t('sound.slideTrack')} kind="track" value={slide.sound?.track} onchange={(s) => setPart('track', s)} {info} hint={t('sound.slideTrackHint')} {slide} />
    {#if settings.sound?.background && !slide.sound?.track}
      <label class="check"><input type="checkbox" checked={!!slide.sound?.silence} onchange={(e) => setSilence((e.currentTarget as HTMLInputElement).checked)} />{t('sound.silence')}</label>
    {/if}
  </ScopeOverride>
</div>
