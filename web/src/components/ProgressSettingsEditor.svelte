<script lang="ts">
  import type { Settings } from '../lib/types';
  import { PROGRESS_DESIGNS, SAMPLE, withDefaults, type ProgressSettings } from '../lib/progress';
  import { brandingVars, styleString } from '../lib/color';
  import { decorationOf } from '../state/themes.svelte';
  import { t } from '../state/i18n.svelte';
  import ProgressMeter from './ProgressMeter.svelte';

  // "Progress on participant screens": on/off, the design (each with a
  // small preview), what is counted, where it sits on phones, the big
  // screen and quiz countdowns. The larger preview uses the presentation's
  // theme and audience language.
  let { settings, changed, disabled = false }: { settings: Settings; changed: () => void; disabled?: boolean } = $props();

  const on = $derived(!!settings.progress?.enabled);
  const cur = $derived(withDefaults(settings.progress));
  const lang = $derived(settings.language || 'en');

  function toggle(enabled: boolean) {
    settings.progress = { ...cur, enabled };
    changed();
  }
  function set<K extends keyof ProgressSettings>(k: K, v: ProgressSettings[K]) {
    settings.progress = withDefaults({ ...cur, [k]: v });
    changed();
  }
</script>

<fieldset class="group progress-set" {disabled}>
  <legend>{t('editor.progress')}</legend>
  <label class="check"><input type="checkbox" checked={on} onchange={(e) => toggle((e.currentTarget as HTMLInputElement).checked)} />{t('editor.progress.enable')}</label>
  {#if on}
    <fieldset class="sub">
      <legend>{t('editor.progress.design')}</legend>
      <div class="designs">
        {#each PROGRESS_DESIGNS as d (d)}
          <label class="dcard" class:on={cur.design === d}>
            <input type="radio" name="progress-design" value={d} checked={cur.design === d} onchange={() => set('design', d)} />
            <span class="dname">{t('editor.progress.design.' + d)}</span>
            <span class="dprev"><ProgressMeter progress={SAMPLE} design={d} lang={lang} size="preview" decorative /></span>
          </label>
        {/each}
      </div>
    </fieldset>
    <div class="live" data-theme={settings.theme} data-font={settings.font} data-decoration={decorationOf(settings.theme)} style={styleString(brandingVars(settings.primary_color, settings.accent_color))}>
      <span class="live-label" id="progress-preview-label">{t('editor.progress.preview')}</span>
      <div class="phone" class:bottom={cur.position === 'bottom'} aria-labelledby="progress-preview-label" role="group">
        <ProgressMeter progress={SAMPLE} design={cur.design} lang={lang} />
        <span class="ph-lines" aria-hidden="true"><i></i><i></i><i></i></span>
      </div>
    </div>
    <fieldset class="sub inline">
      <legend>{t('editor.progress.count')}</legend>
      <label class="check"><input type="radio" name="progress-count" value="interactive" checked={cur.count === 'interactive'} onchange={() => set('count', 'interactive')} />{t('editor.progress.count.interactive')}</label>
      <label class="check"><input type="radio" name="progress-count" value="all" checked={cur.count === 'all'} onchange={() => set('count', 'all')} />{t('editor.progress.count.all')}</label>
    </fieldset>
    <fieldset class="sub inline">
      <legend>{t('editor.progress.position')}</legend>
      <label class="check"><input type="radio" name="progress-position" value="top" checked={cur.position === 'top'} onchange={() => set('position', 'top')} />{t('editor.progress.position.top')}</label>
      <label class="check"><input type="radio" name="progress-position" value="bottom" checked={cur.position === 'bottom'} onchange={() => set('position', 'bottom')} />{t('editor.progress.position.bottom')}</label>
    </fieldset>
    <label class="check"><input type="checkbox" checked={!!cur.on_screen} onchange={(e) => set('on_screen', (e.currentTarget as HTMLInputElement).checked)} />{t('editor.progress.onScreen')}</label>
    <label class="check"><input type="checkbox" checked={!!cur.hide_countdown} onchange={(e) => set('hide_countdown', (e.currentTarget as HTMLInputElement).checked)} />{t('editor.progress.hideCountdown')}</label>
    <p class="hint">{t('editor.progress.hint')}</p>
  {/if}
</fieldset>

<style>
  .progress-set { display: grid; gap: 0.5rem; }
  .sub { border: 0; padding: 0; margin: 0.3rem 0 0; min-width: 0; }
  .sub legend { font-weight: 650; font-size: 0.9rem; padding: 0; margin-bottom: 0.3rem; }
  .sub.inline { display: flex; flex-wrap: wrap; gap: 0.2rem 1rem; }
  .sub.inline legend { width: 100%; }
  .designs { display: grid; grid-template-columns: repeat(auto-fill, minmax(118px, 1fr)); gap: 0.4rem; }
  .dcard { position: relative; display: grid; gap: 0.35rem; padding: 0.5rem 0.6rem; border: 1.5px solid var(--border); border-radius: var(--radius-sm); background: var(--surface); cursor: pointer; min-width: 0; }
  .dcard.on { border-color: var(--primary); background: var(--primary-soft); }
  .dcard input { position: absolute; opacity: 0; inset: 0; margin: 0; cursor: pointer; }
  .dcard:has(input:focus-visible) { box-shadow: var(--focus); }
  .dname { font-weight: 650; font-size: 0.85rem; }
  .dcard.on .dname::after { content: ' ✓' / ''; }
  .dprev { min-height: 2.2rem; display: flex; align-items: center; }
  .live { display: grid; gap: 0.3rem; padding: 0.6rem; border-radius: var(--radius-sm); background: var(--bg-gradient, var(--bg)); color: var(--text); }
  .live-label { font-size: 0.8rem; font-weight: 650; }
  .phone { display: flex; flex-direction: column; gap: 0.6rem; width: min(100%, 260px); padding: 0.6rem 0.8rem; border-radius: 18px; background: var(--surface); border: 1px solid var(--border); }
  .phone.bottom { flex-direction: column-reverse; }
  .ph-lines { display: grid; gap: 5px; }
  .ph-lines i { display: block; height: 7px; border-radius: 4px; background: var(--surface-3); }
  .ph-lines i:nth-child(2) { width: 80%; }
  .ph-lines i:nth-child(3) { width: 55%; }
  .hint { font-size: 0.78rem; color: var(--muted); margin: 0.2rem 0 0; }
</style>
