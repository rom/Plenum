<script lang="ts">
  import { api, ApiError } from '../lib/api';
  import { parseUnsubscribeHash } from '../lib/schedule';
  import { app, uiTheme } from '../state/app.svelte';
  import { loginTheme } from '../lib/uitheme';
  import { t } from '../state/i18n.svelte';

  // The unsubscribe link of schedule invitations and reminders. The token
  // is in the fragment (never sent in requests or Referer headers) and is
  // dropped from the address bar at once. Nothing happens until the
  // person presses the button, so link scanners in mail systems cannot
  // unsubscribe anyone.
  const token = parseUnsubscribeHash(location.hash);
  if (location.hash) history.replaceState(null, '', location.pathname);

  let view = $state<'ask' | 'done' | 'invalid'>(token ? 'ask' : 'invalid');
  let busy = $state(false);
  let error = $state('');

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = '';
    try {
      await api.post('/api/v1/schedule/unsubscribe', { token });
      view = 'done';
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) view = 'invalid';
      else if (err instanceof ApiError && err.status === 429) error = t('unsubscribe.wait');
      else error = t('common.error');
    } finally {
      busy = false;
    }
  }
</script>

<div class="login stage" data-theme={loginTheme(uiTheme())} data-decoration="aurora">
  <main id="main" tabindex="-1">
    <a class="brand" href="/"><img src={app.info?.logo_url || '/logo-mark.svg'} alt="" width="44" height="44" /><span>{app.info?.product_name ?? 'Plenum'}</span></a>
    <div class="card box">
      <h1>{t('unsubscribe.title')}</h1>
      {#if view === 'invalid'}
        <p role="alert">{t('unsubscribe.invalid')}</p>
      {:else if view === 'done'}
        <p role="status">{t('unsubscribe.done')}</p>
      {:else}
        <p class="muted">{t('unsubscribe.intro')}</p>
        <form onsubmit={submit}>
          {#if error}<p class="error-text" role="alert">{error}</p>{/if}
          <button class="btn primary big full" type="submit" disabled={busy} aria-busy={busy}>{t('unsubscribe.button')}</button>
        </form>
      {/if}
    </div>
    <a href="/" class="back">{t('unsubscribe.home')}</a>
  </main>
</div>

<style>
  .login { min-height: 100dvh; display: grid; place-items: center; background: var(--bg-gradient); padding: 1rem; }
  main { display: grid; justify-items: center; gap: 1.2rem; width: min(440px, 100%); }
  .brand { display: flex; align-items: center; gap: 0.6rem; font-weight: 850; font-size: 1.6rem; color: var(--text); text-decoration: none; }
  .box { width: 100%; padding: 2rem; border-radius: var(--radius-lg); box-shadow: var(--shadow-lg); }
  h1 { font-size: 1.6rem; }
  .full { width: 100%; }
  .back { color: var(--muted); }
</style>
