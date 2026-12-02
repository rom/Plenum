<script lang="ts">
  import QRCode from '../components/QRCode.svelte';
  import Icon from '../components/Icon.svelte';
  import LangPicker from '../components/LangPicker.svelte';
  import { api, ApiError } from '../lib/api';
  import { session, setMe } from '../lib/session.svelte';
  import { t } from '../lib/i18n.svelte';
  import { toast } from '../lib/toast.svelte';

  let cur = $state('');
  let nw = $state('');
  let enroll: any = $state(null);
  let code = $state('');
  let codes: string[] = $state([]);
  let disPw = $state('');
  let disCode = $state('');
  let reduce = $state(localStorage.getItem('plenum.reduceMotion') === '1');

  async function changePw(e: SubmitEvent) {
    e.preventDefault();
    try {
      setMe(await api.post('/api/v1/auth/password', { current: cur, new: nw }));
      cur = nw = '';
      toast(t('account.password_changed'), 'ok');
    } catch (err) { toast((err as ApiError).message, 'error'); }
  }
  async function startMFA() { enroll = await api.post('/api/v1/auth/mfa/setup').catch((e: ApiError) => (toast(e.message, 'error'), null)); }
  async function enable(e: SubmitEvent) {
    e.preventDefault();
    try {
      const r = await api.post('/api/v1/auth/mfa/enable', { code });
      codes = r.recovery_codes;
      setMe(r.me);
      enroll = null;
      code = '';
    } catch (err) { toast((err as ApiError).message, 'error'); }
  }
  async function disable(e: SubmitEvent) {
    e.preventDefault();
    try {
      setMe(await api.post('/api/v1/auth/mfa/disable', { password: disPw, code: disCode }));
      disPw = disCode = '';
    } catch (err) { toast((err as ApiError).message, 'error'); }
  }
  function setReduce() {
    localStorage.setItem('plenum.reduceMotion', reduce ? '1' : '0');
    document.documentElement.classList.toggle('reduce-motion', reduce);
  }
</script>

<svelte:head><title>{t('account.title')} · Plenum</title></svelte:head>
<h1>{t('account.title')}</h1>
<div class="cols">
  <section class="card pad">
    <h2>{t('account.profile')}</h2>
    <p><strong>{session.me?.user.name}</strong><br /><span class="muted">{session.me?.user.email} · {t('admin.role_' + session.me?.user.role)}</span></p>
    <h2>{t('account.preferences')}</h2>
    <LangPicker />
    <label class="switch"><input type="checkbox" bind:checked={reduce} onchange={setReduce} /> {t('account.reduce_motion')}</label>
  </section>
  <section class="card pad">
    <h2>{t('account.password')}</h2>
    <form onsubmit={changePw}>
      <input type="text" autocomplete="username" value={session.me?.user.email} hidden readonly />
      <label class="field"><span>{t('account.current_password')}</span><input type="password" bind:value={cur} autocomplete="current-password" /></label>
      <label class="field"><span>{t('account.new_password')}</span><input type="password" bind:value={nw} autocomplete="new-password" minlength="12" /></label>
      <button class="btn primary" disabled={!nw}>{t('common.save')}</button>
    </form>
  </section>
  <section class="card pad">
    <h2><Icon name="shield" size={18} /> {t('account.mfa')} — {session.me?.user.mfa_enabled ? t('account.mfa_on') : t('account.mfa_off')}</h2>
    {#if codes.length}
      <p class="muted">{t('login.recovery_lead')}</p>
      <ul class="codes">{#each codes as c (c)}<li><code>{c}</code></li>{/each}</ul>
      <button class="btn" onclick={() => (codes = [])}>{t('login.continue')}</button>
    {:else if session.me?.user.mfa_enabled}
      <form onsubmit={disable}>
        <label class="field"><span>{t('login.password')}</span><input type="password" bind:value={disPw} autocomplete="current-password" /></label>
        <label class="field"><span>{t('login.mfa_code')}</span><input bind:value={disCode} inputmode="numeric" maxlength="6" autocomplete="one-time-code" /></label>
        <button class="btn danger">{t('account.mfa_disable')}</button>
      </form>
    {:else if enroll}
      <p class="muted">{t('login.enroll_lead')}</p>
      <QRCode text={enroll.uri} size={180} label="otpauth" />
      <p class="muted small">{t('login.enroll_secret')}: <code>{enroll.secret}</code></p>
      <form onsubmit={enable}>
        <label class="field"><span>{t('login.mfa_code')}</span><input bind:value={code} inputmode="numeric" maxlength="6" autocomplete="one-time-code" /></label>
        <button class="btn primary" disabled={code.length < 6}>{t('login.mfa_verify')}</button>
      </form>
    {:else}
      <button class="btn primary" onclick={startMFA}>{t('account.mfa_enable')}</button>
    {/if}
  </section>
</div>

<style>
  .cols { display: grid; grid-template-columns: repeat(auto-fit, minmax(300px, 1fr)); gap: 16px; }
  .pad { padding: 20px; }
  h2 { font-size: 17px; display: flex; align-items: center; gap: 8px; margin-top: 8px; }
  .codes { columns: 2; padding-left: 1.2em; }
  .small { font-size: 13px; word-break: break-all; }
</style>
