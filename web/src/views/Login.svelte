<script lang="ts">
  import { api, ApiError } from '../lib/api';
  import type { Me } from '../lib/types';
  import { app, loadMe, navigate, uiTheme } from '../state/app.svelte';
  import { loginTheme } from '../lib/uitheme';
  import { t, lang } from '../state/i18n.svelte';
  import Icon from '../components/Icon.svelte';
  import { returnTarget, ssoStartURL } from '../lib/returnpath';

  const params = new URLSearchParams(location.search);
  // Path and query to return to (such as a Google Drive "Open with" link);
  // only same-origin paths are accepted (no open redirects).
  const next = returnTarget(params.get('next'));
  let step = $state<'password' | 'mfa' | 'enroll' | 'checking' | 'forgot' | 'sent'>('checking');
  let email = $state('');
  let password = $state('');
  let code = $state('');
  let error = $state(params.get('error') ? t('login.ssoError') : '');
  let busy = $state(false);
  let enrollment = $state<{ secret: string; qr_svg: string } | null>(null);
  let qrURL = $state('');

  function route(me: Me) {
    api.csrf = me.csrf;
    app.me = me;
    app.meLoaded = true;
    if (me.mfa_enrollment) {
      step = 'enroll';
      startEnroll();
    } else if (me.mfa_pending) step = 'mfa';
    else navigate(next, true);
  }

  (async () => {
    const me = await loadMe();
    if (app.route.name !== 'login') return; // signed in meanwhile and gone on
    if (me) route(me);
    else step = 'password';
  })();

  async function login(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = '';
    try {
      route(await api.post<Me>('/api/v1/auth/login', { email, password }));
    } catch (err) {
      error = err instanceof ApiError && err.status === 429 ? t('login.locked') : t('login.invalid');
    } finally {
      busy = false;
    }
  }

  async function verify(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = '';
    try {
      const path = step === 'enroll' ? '/api/v1/auth/mfa/enable' : '/api/v1/auth/mfa/verify';
      route(await api.post<Me>(path, { code: code.replace(/\s/g, '') }));
    } catch (err) {
      error = err instanceof ApiError && err.status === 429 ? t('login.locked') : (err as Error).message;
      code = '';
    } finally {
      busy = false;
    }
  }

  async function sendReset(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = '';
    try {
      await api.post('/api/v1/auth/password/forgot', { email: email.trim(), language: lang() });
      step = 'sent';
    } catch (err) {
      error = err instanceof ApiError && err.status === 429 ? t('login.locked') : err instanceof ApiError && err.status === 400 ? t('login.forgotInvalid') : t('common.error');
    } finally {
      busy = false;
    }
  }

  async function startEnroll() {
    try {
      enrollment = await api.post<{ secret: string; uri: string; qr_svg: string }>('/api/v1/auth/mfa/setup');
      qrURL = URL.createObjectURL(new Blob([enrollment.qr_svg], { type: 'image/svg+xml' }));
    } catch (err) {
      error = (err as Error).message;
    }
  }
</script>

<div class="login stage" data-theme={loginTheme(uiTheme())} data-decoration="aurora">
  <main id="main" tabindex="-1">
    <a class="brand" href="/"><img src={app.info?.logo_url || '/logo-mark.svg'} alt="" width="44" height="44" /><span>{app.info?.product_name ?? 'Plenum'}</span></a>
    <div class="card box">
      {#if step === 'checking'}
        <div class="center"><span class="spinner"></span></div>
      {:else if step === 'password'}
        <h1>{t('login.title')}</h1>
        {#if app.info?.oidc}
          <a class="btn big sso" href={ssoStartURL('/api/v1/auth/oidc/start', next)}><Icon name="shield" />{t('login.sso', { name: app.info.oidc })}</a>
          {#if app.info.local_login && !app.info.saml}<div class="or"><span>{t('login.or')}</span></div>{/if}
        {/if}
        {#if app.info?.saml}
          <a class="btn big sso" href={ssoStartURL('/api/v1/auth/saml/start', next)}><Icon name="shield" />{t('login.sso', { name: app.info.saml })}</a>
          {#if app.info.local_login}<div class="or"><span>{t('login.or')}</span></div>{/if}
        {/if}
        {#if app.info?.local_login !== false}
          <form onsubmit={login}>
            <label class="field"><span>{t('login.email')}</span><input type="email" bind:value={email} autocomplete="username" required /></label>
            <label class="field"><span>{t('login.password')}</span><input type="password" bind:value={password} autocomplete="current-password" required /></label>
            {#if error}<p class="error-text" role="alert">{error}</p>{/if}
            <button class="btn primary big full" type="submit" disabled={busy}>{busy ? t('common.loading') : t('login.submit')}</button>
          </form>
          {#if app.info?.password_reset}<button class="btn ghost linkish" type="button" onclick={() => { error = ''; step = 'forgot'; }}>{t('login.forgot')}</button>{/if}
        {:else if error}
          <p class="error-text" role="alert">{error}</p>
        {/if}
      {:else if step === 'forgot'}
        <h1>{t('login.forgotTitle')}</h1>
        <p class="muted">{t('login.forgotHint')}</p>
        <form onsubmit={sendReset}>
          <!-- svelte-ignore a11y_autofocus -->
          <label class="field"><span>{t('login.email')}</span><input type="email" bind:value={email} autocomplete="username" maxlength="320" required autofocus /></label>
          {#if error}<p class="error-text" role="alert">{error}</p>{/if}
          <button class="btn primary big full" type="submit" disabled={busy}>{busy ? t('common.loading') : t('login.forgotSubmit')}</button>
        </form>
        <button class="btn ghost linkish" type="button" onclick={() => { error = ''; step = 'password'; }}>{t('login.backToLogin')}</button>
      {:else if step === 'sent'}
        <h1>{t('login.forgotTitle')}</h1>
        <p role="status">{t('login.forgotSent', { email: email.trim() })}</p>
        <button class="btn primary big full" type="button" onclick={() => { password = ''; step = 'password'; }}>{t('login.backToLogin')}</button>
      {:else}
        <h1>{step === 'enroll' ? t('login.enrollTitle') : t('login.mfaTitle')}</h1>
        <p class="muted">{step === 'enroll' ? t('login.enrollHint') : t('login.mfaHint')}</p>
        {#if step === 'enroll' && enrollment}
          <img class="qr" src={qrURL} alt="QR" width="200" height="200" />
          <p class="hint">{t('login.secret')}<br /><code class="secret">{enrollment.secret.match(/.{1,4}/g)?.join(' ')}</code></p>
          <p class="hint">{t('login.secretDetails')}</p>
        {/if}
        <form onsubmit={verify}>
          <label class="field"><span>{t('login.code')}</span>
            <!-- svelte-ignore a11y_autofocus -->
            <input class="otp" bind:value={code} inputmode="numeric" autocomplete="one-time-code" maxlength="7" pattern="[0-9 ]*" required autofocus />
          </label>
          {#if error}<p class="error-text" role="alert">{error}</p>{/if}
          <button class="btn primary big full" type="submit" disabled={busy || code.replace(/\s/g, '').length !== 6}>{step === 'enroll' ? t('login.enable') : t('login.verify')}</button>
        </form>
      {/if}
    </div>
    <a href="/" class="back">← {t('nav.home')}</a>
  </main>
</div>

<style>
  .login { min-height: 100dvh; display: grid; place-items: center; background: var(--bg-gradient); padding: 1rem; }
  main { display: grid; justify-items: center; gap: 1.2rem; width: min(420px, 100%); }
  .brand { display: flex; align-items: center; gap: 0.6rem; font-weight: 850; font-size: 1.6rem; color: var(--text); text-decoration: none; }
  .box { width: 100%; padding: 2rem; border-radius: var(--radius-lg); box-shadow: var(--shadow-lg); animation: rise 0.4s var(--ease); }
  h1 { font-size: 1.6rem; }
  .full { width: 100%; }
  .sso { width: 100%; }
  .or { display: flex; align-items: center; gap: 0.8rem; color: var(--muted); margin: 1.2rem 0; font-size: 0.9rem; }
  .or::before, .or::after { content: ''; flex: 1; height: 1px; background: var(--border); }
  .qr { display: block; margin: 0.5rem auto; border-radius: var(--radius-sm); background: #fff; padding: 8px; }
  .secret { font-size: 1.05rem; letter-spacing: 0.08em; word-break: break-all; }
  .otp { font-size: 1.8rem; text-align: center; letter-spacing: 0.3em; font-weight: 800; font-variant-numeric: tabular-nums; }
  .back { color: var(--muted); }
  .linkish { width: 100%; margin-top: 0.6rem; min-height: 44px; }
</style>
