<script lang="ts">
  import { app, errorText, setThemePref, toast } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import { loadThemes, themes } from '../state/themes.svelte';
  import { BASIC_PREFS, SYSTEM, moreThemes, prefLabelKey } from '../lib/uitheme';
  import Icon from './Icon.svelte';

  // Account → Appearance: the colour theme of the application for this
  // user (lib/uitheme.ts). Every swatch is drawn by the theme itself (its
  // data-theme rule set from /theme.css), so no colour is repeated here.
  loadThemes();
  const others = $derived(moreThemes(themes.list.map((x) => x.name)));
  const org = $derived(app.info?.app_theme);
  let busy = false;

  async function choose(p: string) {
    const before = app.themePref;
    if (p === before) return;
    // Never disable the radios while saving: the focused one would lose focus.
    busy = true;
    try {
      await setThemePref(p);
      toast(t('account.appearanceSaved'));
    } catch (e) {
      await setThemePref(before).catch(() => {});
      toast(errorText(e, t('common.error')), 'error');
    } finally {
      busy = false;
    }
  }
  const pick = (p: string) => {
    if (!busy) choose(p);
  };
</script>

{#snippet sample(theme: string)}
  <span class="sample" data-theme={theme} aria-hidden="true">
    <span class="bar"><i></i><i></i></span>
    <span class="aa">Aa</span>
    <span class="pill"></span>
  </span>
{/snippet}

{#snippet option(p: string, hint?: string)}
  <label class="opt" class:on={app.themePref === p}>
    <span class="pick">
      <input type="radio" name="app-theme" value={p} checked={app.themePref === p} onchange={() => pick(p)} />
      <span class="name">{t(prefLabelKey(p))}</span>
    </span>
    {#if p === SYSTEM}
      <span class="samples">{@render sample('light')}{@render sample('dark')}</span>
    {:else}
      {@render sample(p)}
    {/if}
    {#if hint}<small class="hint">{hint}</small>{/if}
  </label>
{/snippet}

<section class="card appearance" id="appearance" aria-labelledby="appearance-h">
  <h2 id="appearance-h"><Icon name="palette" /> {t('account.appearance')}</h2>
  <p class="muted">{t('account.appearanceHint')}</p>
  {#if org}<p class="muted small">{t('apptheme.orgDefault', { theme: t(prefLabelKey(org)) })}</p>{/if}
  <fieldset>
    <legend class="sr-only">{t('account.appearance')}</legend>
    <div class="basic">
      {#each BASIC_PREFS as p (p)}{@render option(p, p === SYSTEM ? t('apptheme.systemHint') : undefined)}{/each}
    </div>
  </fieldset>
  {#if others.length}
    <fieldset>
      <legend>{t('account.appearanceThemes')}</legend>
      <div class="more">
        {#each others as p (p)}{@render option(p)}{/each}
      </div>
    </fieldset>
  {/if}
</section>

<style>
  .appearance { margin-top: 1.5rem; }
  h2 { display: flex; align-items: center; gap: 0.5rem; font-size: 1.15rem; }
  .small { font-size: 0.9rem; }
  fieldset { border: 0; margin: 0; padding: 0; }
  fieldset + fieldset { margin-top: 1.2rem; }
  legend { font-weight: 700; margin-bottom: 0.5rem; padding: 0; }
  .basic { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 12rem), 1fr)); gap: 0.6rem; }
  .more { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 8.5rem), 1fr)); gap: 0.5rem; }
  .opt { display: grid; gap: 0.4rem; align-content: start; padding: 0.55rem; border: 2px solid var(--border); border-radius: var(--radius-sm); background: var(--surface); color: var(--text); cursor: pointer; }
  .opt:hover { border-color: var(--muted); }
  .opt.on { border-color: var(--primary); box-shadow: 0 0 0 3px var(--primary-soft); }
  .opt:has(input:focus-visible) { box-shadow: var(--focus); }
  .pick { display: flex; align-items: center; gap: 0.45rem; font-weight: 650; min-width: 0; }
  .pick input { margin: 0; flex: none; accent-color: var(--primary); width: 1.1rem; height: 1.1rem; }
  .name { overflow-wrap: anywhere; }
  .hint { color: var(--muted); }
  .samples { display: grid; grid-template-columns: 1fr 1fr; gap: 0.3rem; }
  /* A small window in the theme's own colours (its tokens from /theme.css). */
  .sample { display: grid; grid-template-rows: auto 1fr auto; gap: 0.25rem; min-height: 4.2rem; padding: 0.35rem; border-radius: 6px; background: var(--bg-gradient, var(--bg)); color: var(--text); border: 1px solid var(--border); }
  .bar { display: flex; gap: 3px; padding: 3px; border-radius: 4px; background: var(--surface); }
  .bar i { display: block; height: 5px; flex: 1; border-radius: 2px; background: var(--muted); }
  .bar i:first-child { flex: 0 0 30%; background: var(--primary); }
  .aa { font-weight: 800; font-size: 1.05rem; line-height: 1; }
  .pill { justify-self: start; width: 2.4rem; height: 0.7rem; border-radius: 999px; background: var(--primary); }
</style>
