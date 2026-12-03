<script lang="ts">
  import { app, linkHandler, loadInfo, loadMe, navigate } from './state/app.svelte';
  import { needsAuth } from './lib/router';
  import { t } from './state/i18n.svelte';
  import Home from './views/Home.svelte';
  import Participant from './views/Participant.svelte';
  import ConfirmHost from './components/ConfirmHost.svelte';

  loadInfo();

  // Operator views are code-split so the participant bundle stays tiny.
  const lazy: Record<string, () => Promise<{ default: any }>> = {
    login: () => import('./views/Login.svelte'),
    dashboard: () => import('./views/Dashboard.svelte'),
    edit: () => import('./views/Editor.svelte'),
    present: () => import('./views/Present.svelte'),
    screen: () => import('./views/Screen.svelte'),
    rehearse: () => import('./views/Present.svelte'),
    rehearsescreen: () => import('./views/Screen.svelte'),
    results: () => import('./views/Results.svelte'),
    moderate: () => import('./views/Moderate.svelte'),
    speaker: () => import('./views/Moderate.svelte'),
    analytics: () => import('./views/Analytics.svelte'),
    catalogue: () => import('./views/Catalogue.svelte'),
    admin: () => import('./views/Admin.svelte'),
    account: () => import('./views/Account.svelte'),
    reset: () => import('./views/ResetPassword.svelte'),
    remote: () => import('./views/Remote.svelte'),
    embed: () => import('./views/Embed.svelte'),
    lti: () => import('./views/LtiLaunch.svelte'),
    presentfrom: () => import('./views/PresentFrom.svelte'),
    googleimport: () => import('./views/GoogleImport.svelte'),
    sharedresults: () => import('./views/SharedResults.svelte'),
    qrjoin: () => import('./views/QRJoin.svelte'),
    unsubscribe: () => import('./views/Unsubscribe.svelte'),
  };

  let authChecked = $state(false);
  $effect(() => {
    const name = app.route.name;
    if (!needsAuth(name)) {
      authChecked = true;
      return;
    }
    authChecked = false;
    (async () => {
      const me = app.meLoaded && app.me ? app.me : await loadMe();
      if (!me) {
        navigate('/login?next=' + encodeURIComponent(location.pathname), true);
        return;
      }
      if (me.mfa_pending) {
        navigate('/login?next=' + encodeURIComponent(location.pathname), true);
        return;
      }
      authChecked = true;
    })();
  });
</script>

<svelte:document onclick={linkHandler} />

<a class="skip-link" href="#main" onclick={(e) => { e.preventDefault(); document.getElementById('main')?.focus(); }}>{t('nav.skip')}</a>

{#if app.route.name === 'home'}
  <Home />
{:else if app.route.name === 'join'}
  {#key app.route.params.code}<Participant code={app.route.params.code} />{/key}
{:else if lazy[app.route.name]}
  {#if !needsAuth(app.route.name) || authChecked}
    {#await lazy[app.route.name]()}
      <div class="center loading" aria-busy="true"><span class="spinner"></span><span class="sr-only">{t('common.loading')}</span></div>
    {:then mod}
      {#key app.route.name + JSON.stringify(app.route.params)}
        <mod.default {...app.route.params} />
      {/key}
    {:catch}
      <div class="center loading"><p>{t('common.error')}</p><button class="btn" onclick={() => location.reload()}>{t('common.retry')}</button></div>
    {/await}
  {:else}
    <div class="center loading" aria-busy="true"><span class="spinner"></span></div>
  {/if}
{:else}
  <main id="main" class="center loading" tabindex="-1">
    <div class="stack" style="text-align:center">
      <h1>404</h1>
      <p>{t('common.notFound')}</p>
      <a class="btn primary" href="/">{t('common.goHome')}</a>
    </div>
  </main>
{/if}

<ConfirmHost />

<div class="sr-only" aria-live="polite" aria-atomic="true">{app.announce}</div>
{#if app.toast}
  <div class="toast {app.toast.kind}" role="status">{app.toast.text}</div>
{/if}

<style>
  .loading { min-height: 100dvh; }
  .toast {
    position: fixed; left: 50%; bottom: max(1.2rem, env(safe-area-inset-bottom)); transform: translateX(-50%); z-index: 200;
    padding: 0.8rem 1.2rem; border-radius: 999px; background: var(--text); color: var(--bg); font-weight: 650; box-shadow: var(--shadow-lg);
    animation: rise 0.3s var(--ease); max-width: calc(100vw - 2rem);
  }
  .toast.error { background: var(--danger); color: #fff; }
</style>
