<script lang="ts">
  import { api, ApiError } from '../lib/api';
  import { parseResetHash } from '../lib/sharing';
  import { app, navigate, toast, uiTheme } from '../state/app.svelte';
  import { loginTheme } from '../lib/uitheme';
  import { t } from '../state/i18n.svelte';

  // The token travels in the URL fragment, which browsers never send to the
  // server or in Referer headers. Drop it from the address bar right away so
  // it does not linger in history.
  const link = parseResetHash(location.hash);
  if (location.hash) history.replaceState(null, '', location.pathname);

  let password = $state('');
  let confirm = $state('');
  let busy = $state(false);
  let error = $state('');
  let invalid = $state(!link);

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    if (password !== confirm) {
      error = t('reset.mismatch');
      return;
    }
    busy = true;
    try {
      await api.post('/api/v1/auth/password/reset', { token: link?.token, password });
      toast(t('reset.done'));
      navigate('/login', true);
    } catch (err) {
      if (err instanceof ApiError && err.code === 'invalid_token') invalid = true;
      else if (err instanceof ApiError && err.status === 429) error = t('login.locked');
      else error = err instanceof ApiError && err.status === 400 ? err.message : t('common.error');
    } finally {
      busy = false;
    }
  }
</script>

<div class="login stage" data-theme={loginTheme(uiTheme())} data-decoration="aurora">
  <main id="main" tabindex="-1">
    <a class="brand" href="/"><img src={app.info?.logo_url || '/logo-mark.svg'} alt="" width="44" height="44" /><span>{app.info?.product_name ?? 'Plenum'}</span></a>
    <div class="card box">
      {#if invalid}
        <h1>{t('reset.title')}</h1>
        <p role="alert">{t('reset.invalid')}</p>
        <a class="btn primary big full" href="/login">{t('reset.requestNew')}</a>
      {:else}
        <h1>{link?.invite ? t('reset.welcomeTitle') : t('reset.title')}</h1>
        <p class="muted" id="pw-hint">{t('account.passwordHint')}</p>
        <form onsubmit={submit}>
          <label class="field"><span>{t('account.new')}</span><input type="password" bind:value={password} autocomplete="new-password" aria-describedby="pw-hint" required minlength="8" maxlength="256" /></label>
          <label class="field"><span>{t('reset.confirm')}</span><input type="password" bind:value={confirm} autocomplete="new-password" required maxlength="256" /></label>
          {#if error}<p class="error-text" role="alert">{error}</p>{/if}
          <button class="btn primary big full" type="submit" disabled={busy || !password}>{busy ? t('common.loading') : t('reset.submit')}</button>
        </form>
      {/if}
    </div>
    <a href="/login" class="back">← {t('login.backToLogin')}</a>
  </main>
</div>

<style>
  .login { min-height: 100dvh; display: grid; place-items: center; background: var(--bg-gradient); padding: 1rem; }
  main { display: grid; justify-items: center; gap: 1.2rem; width: min(420px, 100%); }
  .brand { display: flex; align-items: center; gap: 0.6rem; font-weight: 850; font-size: 1.6rem; color: var(--text); text-decoration: none; }
  .box { width: 100%; padding: 2rem; border-radius: var(--radius-lg); box-shadow: var(--shadow-lg); }
  h1 { font-size: 1.6rem; }
  .full { width: 100%; }
  .back { color: var(--muted); }
</style>
