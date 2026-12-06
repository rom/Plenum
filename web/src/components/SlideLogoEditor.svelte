<script lang="ts">
  // "Logo on this slide" in the slide's settings: follows the presentation
  // (shown in its place) or hides the logo on this slide (lib/logo.ts).
  import { logoStyleOf } from '../lib/logo';
  import { overriddenCount } from '../lib/scope';
  import type { Settings, Slide } from '../lib/types';
  import { t } from '../state/i18n.svelte';
  import ScopeOverride from './ScopeOverride.svelte';

  let { slide, settings, changed, slides = [], disabled = false }: { slide: Slide; settings: Settings; changed: () => void; slides?: Slide[]; disabled?: boolean } = $props();

  const count = $derived(overriddenCount(slides, 'logo'));
  function setHidden(v: boolean) {
    slide.hide_logo = v || undefined;
    changed();
  }
</script>

<ScopeOverride label={t('logo.onSlide')} overridden={!!slide.hide_logo} inherited={t('logo.shownAt', { place: t('logo.pos.' + logoStyleOf(settings.logo_style).position) })} override={() => setHidden(true)} reset={() => setHidden(false)} {count} {disabled}>
  <p class="hint">{t('logo.hiddenHere')}</p>
</ScopeOverride>
