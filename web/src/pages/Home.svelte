<script lang="ts">
  import Logo from '../components/Logo.svelte';
  import LangPicker from '../components/LangPicker.svelte';
  import Icon from '../components/Icon.svelte';
  import { navigate, link, route } from '../lib/router.svelte';
  import { api, ApiError } from '../lib/api';
  import { t } from '../lib/i18n.svelte';

  let code = $state(route.query.get('code') || '');
  let error = $state('');
  let busy = $state(false);

  function onInput(e: Event) {
    const digits = (e.currentTarget as HTMLInputElement).value.replace(/\D/g, '').slice(0, 10);
    code = digits.length > 3 ? digits.slice(0, 3) + ' ' + digits.slice(3) : digits;
    error = '';
  }

  async function join(e: SubmitEvent) {
    e.preventDefault();
    const c = code.replace(/\D/g, '');
    if (c.length < 6) {
      error = t('home.not_found');
      return;
    }
    busy = true;
    try {
      await api.get('/api/v1/join/' + c);
      navigate('/j/' + c);
    } catch (err) {
      error = (err as ApiError).status === 0 ? t('err.network') : t('home.not_found');
    } finally {
      busy = false;
    }
  }
</script>

<div class="home">
  <header>
    <Logo size={34} color="#fff" />
    <span class="spacer"></span>
    <LangPicker />
  </header>
  <main id="main">
    <form class="card join" onsubmit={join} novalidate>
      <h1>{t('home.title')}</h1>
      <p class="lead">{t('home.lead')}</p>
      <label for="code" class="sr-only">{t('home.code_label')}</label>
      <input
        id="code"
        class="code"
        inputmode="numeric"
        autocomplete="one-time-code"
        enterkeyhint="go"
        placeholder={t('home.code_placeholder')}
        value={code}
        oninput={onInput}
        aria-invalid={!!error}
        aria-describedby={error ? 'code-err' : undefined}
      />
      {#if error}<p id="code-err" class="error-text" role="alert">{error}</p>{/if}
      <button class="btn primary lg" type="submit" disabled={busy || code.replace(/\D/g, '').length < 6}>
        {t('home.join')} <Icon name="arrow-right" />
      </button>
      <p class="hint"><Icon name="shield" size={16} /> {t('home.no_app')}</p>
    </form>
    <a class="presenter" href="/login" use:link>{t('home.presenter')} →</a>
  </main>
</div>

<style>
  .home {
    min-height: 100vh;
    min-height: 100dvh;
    display: flex;
    flex-direction: column;
    color: #fff;
    background:
      radial-gradient(at 12% 18%, #7c3aed 0, transparent 50%),
      radial-gradient(at 88% 82%, #c2386b 0, transparent 50%),
      linear-gradient(140deg, #1b1446, #2a1a7a);
  }
  header {
    display: flex;
    align-items: center;
    padding: 18px clamp(16px, 4vw, 40px);
  }
  main {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 20px 16px 60px;
    gap: 24px;
  }
  .join {
    width: min(100%, 440px);
    padding: clamp(24px, 5vw, 40px);
    display: flex;
    flex-direction: column;
    gap: 14px;
    text-align: center;
    color: var(--ink);
    border: 0;
    box-shadow: 0 30px 80px rgba(10, 6, 40, 0.45);
    border-radius: 28px;
    animation: rise 0.6s var(--spring);
  }
  @keyframes rise {
    from {
      opacity: 0;
      transform: translateY(20px) scale(0.97);
    }
  }
  h1 {
    font-size: clamp(26px, 6vw, 34px);
    margin: 0;
  }
  .lead {
    margin: 0 0 6px;
    color: var(--ink-2);
  }
  .code {
    text-align: center;
    font-size: clamp(30px, 9vw, 42px);
    font-weight: 800;
    letter-spacing: 0.12em;
    min-height: 72px;
    border-radius: 18px;
    font-variant-numeric: tabular-nums;
  }
  .code::placeholder {
    color: #c5c3d8;
  }
  .hint {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
    margin: 4px 0 0;
    font-size: 14px;
    color: var(--ink-3);
  }
  .presenter {
    color: #e9e5ff;
    font-weight: 600;
    text-decoration: none;
    padding: 10px;
  }
  .presenter:hover {
    text-decoration: underline;
  }
</style>
