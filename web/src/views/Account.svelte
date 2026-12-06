<script lang="ts">
  import { api } from '../lib/api';
  import type { Me } from '../lib/types';
  import { app, errorText, navigate, toast } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import Shell from '../components/Shell.svelte';
  import { openHelp } from '../state/help.svelte';
  import Icon from '../components/Icon.svelte';
  import TrashPanel from '../components/admin/TrashPanel.svelte';
  import AppearancePicker from '../components/AppearancePicker.svelte';
  import { download } from '../lib/compliance';
  import { tourSession, TOUR_LATER_KEY } from '../lib/tour';
  import { deviceText, type SignIns } from '../lib/signin';
  import { formatDateTime } from '../lib/format';
  import { onMount, tick } from 'svelte';

  let current = $state('');
  let next = $state('');
  let pwError = $state('');
  let enrolling = $state<{ secret: string; qr: string } | null>(null);
  let code = $state('');
  let disablePw = $state('');
  let mfaError = $state('');

  async function changePassword(e: SubmitEvent) {
    e.preventDefault();
    pwError = '';
    try {
      await api.post('/api/v1/auth/password', { current, new: next });
      current = next = '';
      toast(t('account.passwordChanged'));
    } catch (err) {
      pwError = errorText(err, t('common.error'));
    }
  }

  async function startMFA() {
    mfaError = '';
    try {
      const r = await api.post<{ secret: string; qr_svg: string }>('/api/v1/auth/mfa/setup');
      enrolling = { secret: r.secret, qr: URL.createObjectURL(new Blob([r.qr_svg], { type: 'image/svg+xml' })) };
    } catch (err) {
      mfaError = errorText(err, t('common.error'));
    }
  }
  async function enable(e: SubmitEvent) {
    e.preventDefault();
    try {
      app.me = await api.post<Me>('/api/v1/auth/mfa/enable', { code: code.replace(/\s/g, '') });
      enrolling = null;
      code = '';
      toast(t('account.mfaEnabled'));
    } catch (err) {
      mfaError = errorText(err, t('common.error'));
    }
  }
  let exporting = $state(false);
  async function exportMine() {
    exporting = true;
    try {
      await download('/api/v1/account/export', 'plenum-my-data.zip');
    } catch (err) {
      toast(errorText(err, t('common.error')), 'error');
    } finally {
      exporting = false;
    }
  }
  // Recent sign-ins (from the audit log); /account#signins scrolls here
  // from the notice after signing in.
  let signins = $state<SignIns | null>(null);
  let signinsError = $state(false);
  onMount(async () => {
    try {
      signins = await api.get<SignIns>('/api/v1/auth/signins');
    } catch {
      signinsError = true;
    }
    if (location.hash === '#signins') {
      await tick();
      const h = document.getElementById('signins-h');
      h?.scrollIntoView({ block: 'start' });
      h?.focus();
    }
  });

  // "Show the welcome tour again": the server forgets that it was done,
  // and the dashboard starts it.
  let touring = $state(false);
  async function tourAgain() {
    touring = true;
    try {
      await api.put('/api/v1/auth/tour', { done: false });
      if (app.me) app.me.user.tour_done = 0;
      tourSession.remove(TOUR_LATER_KEY);
      navigate('/dashboard');
    } catch (err) {
      toast(errorText(err, t('common.error')), 'error');
    } finally {
      touring = false;
    }
  }
  async function disable(e: SubmitEvent) {
    e.preventDefault();
    try {
      app.me = await api.post<Me>('/api/v1/auth/mfa/disable', { password: disablePw });
      disablePw = '';
    } catch (err) {
      mfaError = errorText(err, t('common.error'));
    }
  }
</script>

<Shell>
  <h1>{t('account.title')}</h1>
  {#if app.me}
    <p class="muted">{app.me.user.email} · {t('account.role', { role: t('admin.role.' + app.me.user.role) })}</p>
    <div class="grid">
      <section class="card">
        <h2><Icon name="lock" /> {t('account.changePassword')}</h2>
        <form onsubmit={changePassword}>
          <input type="text" autocomplete="username" value={app.me.user.email} hidden readonly />
          <label class="field"><span>{t('account.current')}</span><input type="password" bind:value={current} autocomplete="current-password" /></label>
          <label class="field"><span>{t('account.new')}</span><input type="password" bind:value={next} autocomplete="new-password" minlength="12" required aria-describedby="pw-hint" /><small id="pw-hint" class="hint">{t('account.passwordHint')}</small></label>
          {#if pwError}<p class="error-text" role="alert">{pwError}</p>{/if}
          <button class="btn primary" type="submit">{t('common.save')}</button>
        </form>
      </section>
      <section class="card">
        <h2><Icon name="shield" /> {t('account.mfa')} <span class="pill" class:ok={app.me.user.mfa_enabled}>{app.me.user.mfa_enabled ? t('account.mfaOn') : t('account.mfaOff')}</span></h2>
        {#if enrolling}
          <p class="muted">{t('login.enrollHint')}</p>
          <img class="qr" src={enrolling.qr} alt="QR" width="180" height="180" />
          <p class="hint">{t('login.secret')} <code>{enrolling.secret}</code></p>
          <p class="hint">{t('login.secretDetails')}</p>
          <form onsubmit={enable} class="row">
            <label class="sr-only" for="mfa-code">{t('login.code')}</label>
            <input id="mfa-code" bind:value={code} inputmode="numeric" autocomplete="one-time-code" maxlength="7" style="max-width: 10rem" />
            <button class="btn primary" type="submit">{t('login.enable')}</button>
          </form>
        {:else if app.me.user.mfa_enabled}
          {#if !app.me.mfa_required || !app.me.mfa_enrollment}
            <form onsubmit={disable}>
              <label class="field"><span>{t('login.password')}</span><input type="password" bind:value={disablePw} autocomplete="current-password" /></label>
              <button class="btn danger" type="submit">{t('account.disableMfa')}</button>
            </form>
          {/if}
        {:else}
          <button class="btn primary" onclick={startMFA}>{t('account.enableMfa')}</button>
        {/if}
        {#if mfaError}<p class="error-text" role="alert">{mfaError}</p>{/if}
      </section>
      <section class="card">
        <h2><Icon name="download" /> {t('dsar.title')}</h2>
        <p class="muted">{t('dsar.intro')}</p>
        <button class="btn primary" onclick={exportMine} disabled={exporting} aria-busy={exporting}><Icon name="download" size={18} />{t('dsar.download')}</button>
      </section>
      <section class="card" aria-labelledby="tour-h">
        <h2 id="tour-h"><Icon name="sparkles" /> {t('tour.accountTitle')}</h2>
        <p class="muted">{t('tour.accountHint')}</p>
        <button class="btn primary" type="button" onclick={tourAgain} disabled={touring} aria-busy={touring} data-tour-again><Icon name="play" size={18} />{t('tour.again')}</button>
      </section>
      <section class="card" aria-labelledby="help-h">
        <h2 id="help-h"><Icon name="question" /> {t('help.accountTitle')}</h2>
        <p class="muted">{t('help.accountHint')}</p>
        <div class="row">
          <button class="btn primary" type="button" aria-haspopup="dialog" data-help-account onclick={() => openHelp({ tab: 'tutorial' })}><Icon name="play" size={18} />{t('help.accountTutorial')}</button>
          <button class="btn" type="button" aria-haspopup="dialog" aria-keyshortcuts="?" onclick={() => openHelp({ tab: 'faq' })}>{t('help.accountFaq')}</button>
        </div>
      </section>
    </div>
    <section class="card signins" id="signins" aria-labelledby="signins-h">
      <h2 id="signins-h" tabindex="-1"><Icon name="shield" /> {t('signin.recentTitle')}</h2>
      <p class="muted">{t('signin.recentHint')}</p>
      {#if signinsError}
        <p class="error-text" role="alert">{t('common.error')}</p>
      {:else if !signins}
        <span class="spinner" aria-hidden="true"></span><span class="sr-only">{t('common.loading')}</span>
      {:else if signins.recent.length === 0}
        <p>{t('signin.none')}</p>
      {:else}
        <!-- svelte-ignore a11y_no_noninteractive_tabindex (a scrollable table must be reachable by keyboard) -->
        <div class="scroll" tabindex="0" role="region" aria-label={t('common.scrollTable')}>
          <table>
            <thead><tr><th scope="col">{t('signin.when')}</th><th scope="col">{t('signin.from')}</th><th scope="col">{t('signin.device')}</th><th scope="col">{t('signin.how')}</th></tr></thead>
            <tbody>
              {#each signins.recent as s, i (i)}
                <tr>
                  <td>{formatDateTime(s.at, lang())}{#if s.current} <span class="pill ok">{t('signin.thisSession')}</span>{/if}</td>
                  <td><code>{s.ip || '–'}</code></td>
                  <td>{deviceText(s.ua, t)}</td>
                  <td>{t('signin.method.' + (['password', 'oidc', 'saml', 'lti'].includes(s.method) ? s.method : 'other'))}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
        {#if signins.failed_since > 0}<p class="small">{t(signins.previous ? 'signin.failedBetween' : 'signin.failedBefore', { count: signins.failed_since })}</p>{/if}
      {/if}
    </section>
    <AppearancePicker />
    <section class="trash">
      <h2><Icon name="trash" /> {t('trash.mine')}</h2>
      <TrashPanel scope="mine" />
    </section>
  {/if}
</Shell>

<style>
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(320px, 1fr)); gap: 1rem; }
  h2 { display: flex; align-items: center; gap: 0.5rem; font-size: 1.15rem; }
  .trash { margin-top: 1.5rem; }
  .signins { margin-top: 1rem; }
  #signins-h { scroll-margin-top: 5rem; }
  .scroll { overflow-x: auto; }
  table { width: 100%; border-collapse: collapse; }
  th, td { text-align: start; padding: 0.45rem 0.6rem; border-bottom: 1px solid var(--border); vertical-align: top; }
  .qr { background: #fff; padding: 8px; border-radius: var(--radius-sm); }
</style>
