<script lang="ts">
  // A slide's background: the presentation's (inherited), or overridden on
  // this slide with its own picture or no picture at all.
  import { BG_NONE } from '../lib/background';
  import { isOverridden, overriddenCount } from '../lib/scope';
  import type { ImageFx } from '../lib/imagefx';
  import type { Settings, Slide } from '../lib/types';
  import { t } from '../state/i18n.svelte';
  import BackgroundField from './BackgroundField.svelte';
  import ScopeOverride from './ScopeOverride.svelte';

  let { slide, settings, changed, slides = [], code = '', title = '', disabled = false }: { slide: Slide; settings: Settings; changed: () => void; slides?: Slide[]; code?: string; title?: string; disabled?: boolean } = $props();

  // "Override for this slide" shows the field before anything is chosen.
  let editing = $state(false);
  const own = $derived(editing || isOverridden(slide, 'background'));
  const count = $derived(overriddenCount(slides, 'background'));

  function set(v: string) {
    if (v !== slide.background) delete slide.background_fx;
    if (v) slide.background = v;
    else delete slide.background;
    changed();
  }
  function setFx(fx: ImageFx | undefined) {
    if (fx) slide.background_fx = fx;
    else delete slide.background_fx;
    changed();
  }
  function reset() {
    editing = false;
    if (slide.background) set('');
  }
  const previewOf = (ref: string, fx?: ImageFx) => ({ slide: { ...slide, background: ref, background_fx: fx }, settings, code, title });
</script>

<ScopeOverride label={t('bg.slideTitle')} overridden={own} inherited={settings.background ? t('bg.deckPicture') : t('bg.nothing')} override={() => (editing = true)} {reset} {count} {disabled}>
  <BackgroundField value={slide.background ?? ''} fx={slide.background_fx} label={t('bg.slideTitle')} onchange={set} onfx={setFx} {previewOf} allowNone {disabled} />
  {#if slide.background === BG_NONE}<p class="hint">{t('bg.noneHint')}</p>{/if}
</ScopeOverride>
