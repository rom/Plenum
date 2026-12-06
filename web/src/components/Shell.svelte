<script lang="ts">
  import type { Snippet } from 'svelte';
  import Icon from './Icon.svelte';
  import { app, can, errorText, navigate, setThemePref, toast, uiTheme } from '../state/app.svelte';
  import { nextPref, prefIcon, prefLabelKey } from '../lib/uitheme';
  import { api } from '../lib/api';
  import { t, lang, setLang } from '../state/i18n.svelte';
  import { languageNames, supported } from '../lib/i18n';
  import { initials } from '../lib/format';
  import { isHelpKey } from '../lib/help';
  import { help, openHelp, toggleHelp } from '../state/help.svelte';

  let { children, wide = false, actions }: { children: Snippet; wide?: boolean; actions?: Snippet } = $props();
  let menu = $state(false);

  async function logout() {
    try {
      await api.post('/api/v1/auth/logout');
    } finally {
      app.me = null;
      navigate('/login');
    }
  }
  // Quick switch light → dark → system; every theme is in Account → Appearance.
  const themeLabel = $derived(`${t('nav.theme')}: ${t(prefLabelKey(app.themePref))}`);
  // "?" opens the help anywhere in the signed-in app (not while typing).
  function onKey(e: KeyboardEvent) {
    if (e.key === 'Escape') menu = false;
    if (app.me && isHelpKey(e)) {
      e.preventDefault();
      menu = false;
      toggleHelp('app');
    }
  }
  function cycleTheme() {
    setThemePref(nextPref(app.themePref)).catch((e) => toast(errorText(e, t('common.error')), 'error'));
  }
</script>

<div class="shell" data-theme={uiTheme()}>
  <header class="top">
    <div class="bar" class:wide>
      <a href="/dashboard" class="brand" aria-label="{app.info?.product_name ?? 'Plenum'} – {t('nav.dashboard')}">
        <img src={app.info?.logo_url || '/logo-mark.svg'} alt="" width="30" height="30" />
        <span>{app.info?.product_name ?? 'Plenum'}</span>
      </a>
      <nav aria-label={t('nav.main')}>
        <a href="/dashboard" aria-current={app.route.name === 'dashboard' ? 'page' : undefined}>{t('nav.dashboard')}</a>
        {#if can('results.read.own') || can('results.read.any')}
          <a href="/sessions" aria-current={app.route.name === 'sessions' ? 'page' : undefined}>{t('nav.sessions')}</a>
        {/if}
        {#if can('presentation.create')}
          <a href="/catalogue" aria-current={app.route.name === 'catalogue' ? 'page' : undefined}>{t('nav.catalogue')}</a>
        {/if}
        {#if can('users.manage') || can('users.manage.unit') || can('audit.read')}
          <a href="/admin" data-tour="admin" aria-current={app.route.name === 'admin' ? 'page' : undefined}>{t('nav.admin')}</a>
        {/if}
      </nav>
      <div class="spacer"></div>
      {@render actions?.()}
      <label class="sr-only" for="lang-pick">{t('nav.language')}</label>
      <select id="lang-pick" class="lang" value={lang()} onchange={(e) => setLang((e.currentTarget as HTMLSelectElement).value)}>
        {#each supported as l (l)}<option value={l}>{languageNames[l]}</option>{/each}
      </select>
      {#if app.me}
        <button class="btn ghost icon" type="button" data-help-open aria-label={t('help.openWithKey')} title={t('help.openWithKey')} aria-haspopup="dialog" aria-keyshortcuts="?" onclick={() => openHelp()}>
          <Icon name="question" />
        </button>
      {/if}
      <button class="btn ghost icon" type="button" aria-label={themeLabel} title={themeLabel} onclick={cycleTheme}>
        <Icon name={prefIcon(app.themePref)} />
      </button>
      {#if app.me}
        <div class="user">
          <button class="avatar" type="button" data-tour="account" aria-haspopup="menu" aria-expanded={menu} aria-label="{initials(app.me.user.name || app.me.user.email)}: {app.me.user.email}" onclick={() => (menu = !menu)}>{initials(app.me.user.name || app.me.user.email)}</button>
          {#if menu}
            <div class="menu card" role="menu">
              <div class="who"><strong>{app.me.user.name || app.me.user.email}</strong><small>{app.me.user.email}</small></div>
              <a role="menuitem" href="/account" onclick={() => (menu = false)}><Icon name="user" size={18} />{t('nav.account')}</a>
              <button role="menuitem" type="button" aria-keyshortcuts="?" onclick={() => ((menu = false), openHelp())}><Icon name="question" size={18} />{t('help.menu')}<kbd class="hint" aria-hidden="true">?</kbd></button>
              <button role="menuitem" type="button" onclick={logout}><Icon name="logout" size={18} />{t('nav.logout')}</button>
            </div>
          {/if}
        </div>
      {/if}
    </div>
  </header>
  <main id="main" tabindex="-1" class:wide>
    {@render children()}
  </main>
</div>

{#if help.loaded}
  {#await import('./HelpDialog.svelte') then m}<m.default />{/await}
{/if}

<svelte:window onkeydown={onKey} />

<style>
  .shell { min-height: 100dvh; background: var(--bg); color: var(--text); }
  .top { position: sticky; top: 0; z-index: 30; background: color-mix(in srgb, var(--surface) 88%, transparent); backdrop-filter: blur(12px); border-bottom: 1px solid var(--border); }
  .bar { display: flex; align-items: center; gap: 0.6rem; width: min(1180px, 100% - 2rem); margin: 0 auto; min-height: 62px; }
  .bar.wide, main.wide { width: min(1600px, 100% - 2rem); }
  .brand { display: flex; align-items: center; gap: 0.55rem; font-weight: 850; font-size: 1.15rem; color: var(--text); text-decoration: none; letter-spacing: -0.02em; }
  nav { display: flex; gap: 0.2rem; margin-left: 1rem; }
  nav a { padding: 0.5rem 0.8rem; border-radius: 999px; color: var(--muted); font-weight: 650; text-decoration: none; }
  nav a:hover { color: var(--text); background: var(--surface-2); }
  nav a[aria-current='page'] { color: var(--text); background: var(--primary-soft); }
  .lang { width: auto; min-height: 40px; padding: 0.3rem 0.5rem; border-radius: 999px; }
  .user { position: relative; }
  .avatar { width: 40px; height: 40px; border-radius: 50%; border: 0; background: var(--primary); color: var(--on-primary); font-weight: 800; cursor: pointer; font: inherit; font-weight: 800; }
  .menu { position: absolute; right: 0; top: calc(100% + 8px); min-width: 230px; padding: 0.5rem; display: grid; }
  .menu .who { display: grid; padding: 0.5rem 0.6rem 0.7rem; border-bottom: 1px solid var(--border); margin-bottom: 0.3rem; }
  .menu a, .menu button { display: flex; gap: 0.6rem; align-items: center; padding: 0.6rem; border-radius: var(--radius-sm); color: var(--text); text-decoration: none; background: none; border: 0; font: inherit; cursor: pointer; text-align: start; }
  .menu a:hover, .menu button:hover { background: var(--surface-2); }
  .menu kbd.hint { margin-inline-start: auto; font: inherit; font-weight: 700; font-size: 0.85rem; padding: 0 0.4rem; border: 1px solid var(--border); border-bottom-width: 2px; border-radius: 6px; color: var(--text); }
  main { width: min(1180px, 100% - 2rem); margin: 0 auto; padding: 1.5rem 0 4rem; }
  @media (max-width: 720px) {
    nav { margin-left: 0; }
    .brand span { display: none; }
    .lang { max-width: 6.5rem; }
  }
</style>
