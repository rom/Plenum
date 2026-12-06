<script lang="ts">
  // A slide's reactions: the presentation's set, the slide's own set or no
  // reactions on this slide.
  import type { Settings, Slide } from '../lib/types';
  import { DEFAULT_REACTIONS, reactionChar } from '../lib/reactions';
  import { t } from '../state/i18n.svelte';
  import ReactionSetEditor from './ReactionSetEditor.svelte';

  let { slide, settings, changed, disabled = false }: { slide: Slide; settings: Settings; changed: () => void; disabled?: boolean } = $props();

  const uid = 'sr' + Math.random().toString(36).slice(2, 8);
  const inherited = $derived(settings.reaction_set?.length ? settings.reaction_set : DEFAULT_REACTIONS);
  const mode = $derived(slide.reaction_mode ?? 'inherit');

  function setMode(m: 'inherit' | 'custom' | 'off') {
    if (m === 'inherit') {
      delete slide.reaction_mode;
      delete slide.reaction_set;
    } else if (m === 'off') {
      slide.reaction_mode = 'off';
      delete slide.reaction_set;
    } else {
      slide.reaction_mode = 'custom';
      if (!slide.reaction_set?.length) slide.reaction_set = [...inherited];
    }
    changed();
  }
</script>

<fieldset class="group slide-reactions" {disabled}>
  <legend>{t('reactions.slide')}</legend>
  {#each ['inherit', 'custom', 'off'] as const as m (m)}
    <label class="check"><input type="radio" name="{uid}-mode" value={m} checked={mode === m} onchange={() => setMode(m)} />{t('reactions.mode.' + m)}{#if m === 'inherit'} <span class="emo" aria-hidden="true">{inherited.map(reactionChar).join(' ')}</span>{/if}</label>
  {/each}
  {#if mode === 'custom'}
    <ReactionSetEditor set={slide.reaction_set ?? []} legend={t('reactions.slideSet')} onchange={(s) => { slide.reaction_set = s; changed(); }} />
  {/if}
</fieldset>

<style>
  .slide-reactions { display: grid; gap: 0.35rem; }
  .emo { font-family: 'Apple Color Emoji', 'Segoe UI Emoji', 'Noto Color Emoji', 'Twemoji Mozilla', sans-serif; margin-inline-start: 0.3rem; }
</style>
