<script lang="ts">
  import Logo from '../components/Logo.svelte';
  import LangPicker from '../components/LangPicker.svelte';
  import QRCode from '../components/QRCode.svelte';
  import Icon from '../components/Icon.svelte';
  import { api, ApiError } from '../lib/api';
  import { session, setMe, fullyAuthed, type Me } from '../lib/session.svelte';
  import { navigate, route } from '../lib/router.svelte';
  import { t } from '../lib/i18n.svelte';

  let email = $state('');
  let password = $state('');
  let code = $state('');
  let recovery = $state('');
  let useRecovery = $state(false);
  let error = $state(route.query.get('error') === 'sso' ? t('login.sso_failed') : '');
  let busy = $state(false);
  let enroll: { secret: string; uri: string } | null = $state(null);
  let recoveryCodes: string[] = $state([]);

  const step = $derived(
    recoveryCodes.length ? 'codes' : !session.me ? 'password' : session.me.mfa_required ? 'mfa' : session.me.mfa_enrollment_required ? 'enroll' : 'done',
  );

  function done() {
    const next = route.query.get('next');
    navigate(next && next.startsWith('/app') ? next : '/app', true);
  }

  $effect(() => {
    if (session.loaded && step === 'done') done();
    if (step === 'enroll' && !enroll) startEnroll();
  });

  async function run(fn: () => Promise<void>) {
    busy = true;
    error = '';
    try {
      await fn();
    } catch (e) {
      const err = e as ApiError;
      error = err.status === 401 ? (step === 'password' ? t('login.failed') : err.message) : err.status === 429 ? t('err.rate') : err.status === 0 ? t('err.network') : err.message;
    } finally {
      busy = false;
    }
  }

  const login = (e: SubmitEvent) => {
    e.preventDefault();
    run(async () => setMe(await api.post<Me>('/api/v1/auth/login', { email, password })));
  };
  const verify = (e: SubmitEvent) => {
    e.preventDefault();
    run(async () => setMe(await api.post<Me>('/api/v1/auth/mfa/verify', useRecovery ? { recovery_code: recovery } : { code })));
  };
  async function startEnroll() {
    await run(async () => {
      enroll = await api.post('/api/v1/auth/mfa/setup');
    });
  }
  const confirmEnroll = (e: SubmitEvent) => {
    e.preventDefault();
    run(async () => {
      const res = await api.post('/api/v1/auth/mfa/enable', { code });
      recoveryCodes = res.recovery_codes;
      setMe(res.me);
    });
  };
</script>

<div class="login">
  <header><Logo size={32} /><span class="spacer"></span><LangPicker /></header>
  <main id="main">
    <div class="card box">
      {#if step === 'password'}
        <h1>{t('login.title')}</h1>
        {#if session.info?.oidc}
          <a class="btn lg full sso" href="/api/v1/auth/oidc/login"><Icon name="shield" /> {t('login.sso', { name: session.info.oidc_name })}</a>
          {#if session.info?.local_login}<div class="or"><span>{t('login.or')}</span></div>{/if}
        {/if}
        {#if session.info?.local_login !== false}
          <form onsubmit={login}>
            <label class="field"><span>{t('login.email')}</span><input type="email" bind:value={email} autocomplete="username" required /></label>
            <label class="field"><span>{t('login.password')}</span><input type="password" bind:value={password} autocomplete="current-password" required /></label>
            {#if error}<p class="error-text" role="alert">{error}</p>{/if}
            <button class="btn primary lg full" disabled={busy || !email || !password}>{t('login.submit')}</button>
          </form>
        {/if}
      {:else if step === 'mfa'}
        <h1>{t('login.mfa_title')}</h1>
        <p class="muted">{t('login.mfa_lead')}</p>
        <form onsubmit={verify}>
          {#if useRecovery}
            <label class="field"><span>{t('login.mfa_recovery')}</span><input bind:value={recovery} autocomplete="off" required /></label>
          {:else}
            <label class="field"><span>{t('login.mfa_code')}</span><input class="otp" bind:value={code} inputmode="numeric" autocomplete="one-time-code" maxlength="6" required /></label>
          {/if}
          {#if error}<p class="error-text" role="alert">{error}</p>{/if}
          <button class="btn primary lg full" disabled={busy}>{t('login.mfa_verify')}</button>
          <button type="button" class="btn ghost full" onclick={() => (useRecovery = !useRecovery)}>{useRecovery ? t('login.mfa_code') : t('login.mfa_use_recovery')}</button>
        </form>
      {:else if step === 'enroll'}
        <h1>{t('login.enroll_title')}</h1>
        <p class="muted">{t('login.enroll_lead')}</p>
        {#if enroll}
          <div class="qr"><QRCode text={enroll.uri} size={200} label="otpauth" /></div>
          <p class="secret-l">{t('login.enroll_secret')}</p>
          <code class="secret">{enroll.secret.replace(/(.{4})/g, '$1 ')}</code>
          <form onsubmit={confirmEnroll}>
            <label class="field"><span>{t('login.mfa_code')}</span><input class="otp" bind:value={code} inputmode="numeric" autocomplete="one-time-code" maxlength="6" required /></label>
            {#if error}<p class="error-text" role="alert">{error}</p>{/if}
            <button class="btn primary lg full" disabled={busy || code.length < 6}>{t('login.mfa_verify')}</button>
          </form>
        {/if}
      {:else if step === 'codes'}
        <h1>{t('login.recovery_codes')}</h1>
        <p class="muted">{t('login.recovery_lead')}</p>
        <ul class="codes">{#each recoveryCodes as c (c)}<li><code>{c}</code></li>{/each}</ul>
        <button class="btn primary lg full" onclick={() => { recoveryCodes = []; if (fullyAuthed()) done(); }}>{t('login.continue')}</button>
      {/if}
    </div>
  </main>
</div>

<style>
  .login {
    min-height: 100vh;
    display: flex;
    flex-direction: column;
    background: radial-gradient(at 10% 0%, #ece8ff, transparent 60%), var(--bg);
  }
  header {
    display: flex;
    align-items: center;
    padding: 16px clamp(16px, 4vw, 40px);
  }
  main {
    flex: 1;
    display: grid;
    place-items: center;
    padding: 20px 16px 60px;
  }
  .box {
    width: min(100%, 420px);
    padding: 32px 28px;
    border-radius: 24px;
    box-shadow: var(--shadow);
  }
  h1 {
    font-size: 26px;
  }
  .full {
    width: 100%;
    margin-top: 8px;
  }
  .or {
    text-align: center;
    margin: 16px 0;
    position: relative;
    color: var(--ink-3);
    font-size: 14px;
  }
  .or::before {
    content: '';
    position: absolute;
    left: 0;
    right: 0;
    top: 50%;
    border-top: 1px solid var(--line);
  }
  .or span {
    position: relative;
    background: var(--surface);
    padding: 0 10px;
  }
  .otp {
    font-size: 26px;
    letter-spacing: 0.3em;
    text-align: center;
    font-weight: 700;
  }
  .qr {
    display: grid;
    place-items: center;
    margin: 16px 0;
  }
  .secret-l {
    font-size: 13px;
    color: var(--ink-3);
    margin: 0;
  }
  .secret {
    display: block;
    font-size: 14px;
    word-break: break-all;
    padding: 10px;
    background: var(--surface-2);
    border-radius: 8px;
    margin: 6px 0 16px;
  }
  .codes {
    columns: 2;
    padding-left: 1.2em;
    font-size: 16px;
  }
</style>
