<script lang="ts">
  // A slide's reactions: the presentation's set (inherited), or overridden
  // on this slide with its own set or no reactions.
  import type { Settings, Slide } from '../lib/types';
  import { DEFAULT_REACTIONS, reactionChar } from '../lib/reactions';
  import { overriddenCount } from '../lib/scope';
  import { t } from '../state/i18n.svelte';
  import ReactionSetEditor from './ReactionSetEditor.svelte';
  import ScopeOverride from './ScopeOverride.svelte';

  let { slide, settings, changed, slides = [], disabled = false }: { slide: Slide; settings: Settings; changed: () => void; slides?: Slide[]; disabled?: boolean } = $props();

  const uid = 'sr' + Math.random().toString(36).slice(2, 8);
  const inherited = $derived(settings.reaction_set?.length ? settings.reaction_set : DEFAULT_REACTIONS);
  const mode = $derived(slide.reaction_mode ?? 'inherit');
  const count = $derived(overriddenCount(slides, 'reactions'));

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

<div class="slide-reactions">
  <ScopeOverride label={t('reactions.slide')} overridden={mode !== 'inherit'} inherited={inherited.map(reactionChar).join(' ')} override={() => setMode('custom')} reset={() => setMode('inherit')} {count} {disabled}>
    <fieldset class="modes" {disabled}>
      <legend class="sr-only">{t('reactions.slide')}</legend>
      {#each ['custom', 'off'] as const as m (m)}
        <label class="check"><input type="radio" name="{uid}-mode" value={m} checked={mode === m} onchange={() => setMode(m)} />{t('reactions.mode.' + m)}</label>
      {/each}
    </fieldset>
    {#if mode === 'custom'}
      <ReactionSetEditor set={slide.reaction_set ?? []} legend={t('reactions.slideSet')} onchange={(s) => { slide.reaction_set = s; changed(); }} />
    {/if}
  </ScopeOverride>
</div>

<style>
  .modes { border: 0; padding: 0; margin: 0; display: grid; gap: 0.35rem; min-width: 0; }
</style>
