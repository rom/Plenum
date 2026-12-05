<script lang="ts">
  import { app, navigate, uiTheme } from '../state/app.svelte';
  import { normalizeCode, sanitizeTyping } from '../lib/code';
  import { t, lang, setLang } from '../state/i18n.svelte';
  import { languageNames, supported } from '../lib/i18n';
  import Icon from '../components/Icon.svelte';
  import JoinScanner from '../components/JoinScanner.svelte';

  let code = $state('');
  let error = $state('');
  // Codes may have letters (presenters can choose their own): phones then
  // need the full keyboard instead of the number pad.
  let letters = $state(false);
  let input: HTMLInputElement | undefined = $state();
  let scanning = $state(false);

  $effect(() => {
    input?.focus();
  });

  function submit(e: SubmitEvent) {
    e.preventDefault();
    const c = normalizeCode(code);
    if (!c) {
      error = t('home.invalid');
      input?.focus();
      return;
    }
    navigate('/j/' + c);
  }
</script>

<div class="home stage" data-theme={uiTheme() === 'dark' ? 'aurora' : 'light'} data-decoration={uiTheme() === 'dark' ? 'aurora' : 'dots'}>
  <header class="top">
    <a class="brand" href="/"><img src="/logo-mark.svg" alt="" width="34" height="34" /><span>{app.info?.product_name ?? 'Plenum'}</span></a>
    <div class="spacer"></div>
    <label class="sr-only" for="home-lang">{t('nav.language')}</label>
    <select id="home-lang" value={lang()} onchange={(e) => setLang((e.currentTarget as HTMLSelectElement).value)}>
      {#each supported as l (l)}<option value={l}>{languageNames[l]}</option>{/each}
    </select>
  </header>
  <main id="main" tabindex="-1">
    <form class="join card" onsubmit={submit} novalidate>
      <h1>{t('home.title')}</h1>
      <p class="muted">{t('home.subtitle')}</p>
      <label for="code" class="label">{t('home.codeLabel')}</label>
      <input
        bind:this={input}
        id="code"
        class="code"
        inputmode={letters ? 'text' : 'numeric'}
        autocapitalize="characters"
        spellcheck="false"
        autocomplete="off"
        enterkeyhint="go"
        placeholder="123 456"
        maxlength="20"
        aria-invalid={error ? 'true' : undefined}
        aria-describedby={error ? 'code-err' : undefined}
        value={code}
        oninput={(e) => {
          code = sanitizeTyping((e.currentTarget as HTMLInputElement).value);
          (e.currentTarget as HTMLInputElement).value = code;
          error = '';
        }}
      />
      <button class="btn sm ghost letters" type="button" aria-pressed={letters} aria-controls="code" onclick={() => { letters = !letters; input?.blur(); input?.focus(); }}>{t('joincode.letters')}</button>
      {#if error}<p id="code-err" class="error-text" role="alert">{error}</p>{/if}
      <button class="btn primary xl" type="submit">{t('home.join')} <Icon name="arrow" /></button>
      <button class="btn ghost scan" type="button" aria-haspopup="dialog" onclick={() => (scanning = true)}><Icon name="qr" />{t('scan.open')}</button>
      <ul class="features">
        <li><Icon name="shield" size={18} />{t('home.feature1')}</li>
        <li><Icon name="monitor" size={18} />{t('home.feature2')}</li>
        <li><Icon name="globe" size={18} />{t('home.feature3')}</li>
      </ul>
    </form>
    <a class="presenter" href="/login">{t('home.presenter')} →</a>
  </main>
  <JoinScanner bind:open={scanning} />
</div>

<style>
  .home { min-height: 100dvh; display: grid; grid-template-rows: auto 1fr; background: var(--bg-gradient); }
  .top { display: flex; align-items: center; padding: 1rem clamp(1rem, 4vw, 2.5rem); gap: 1rem; }
  .brand { display: flex; align-items: center; gap: 0.6rem; font-weight: 850; font-size: 1.35rem; color: var(--text); text-decoration: none; letter-spacing: -0.02em; }
  .top select { width: auto; border-radius: 999px; }
  main { display: grid; place-content: center; justify-items: center; gap: 1.5rem; padding: 1rem 1rem 3rem; }
  .join { width: min(460px, calc(100vw - 2rem)); padding: clamp(1.4rem, 5vw, 2.4rem); display: grid; gap: 0.6rem; text-align: center; border-radius: var(--radius-lg); box-shadow: var(--shadow-lg); animation: rise 0.5s var(--ease); }
  .join h1 { font-size: clamp(1.7rem, 6vw, 2.3rem); margin: 0; }
  .label { margin-top: 0.6rem; }
  .code { font-size: clamp(2rem, 9vw, 2.8rem); text-align: center; letter-spacing: 0.12em; font-weight: 800; min-height: 76px; border-radius: var(--radius); font-variant-numeric: tabular-nums; border-width: 2px; }
  .code::placeholder { color: color-mix(in srgb, var(--muted) 45%, transparent); }
  .features { list-style: none; display: flex; flex-wrap: wrap; gap: 0.4rem 1rem; justify-content: center; padding: 0; margin: 0.8rem 0 0; color: var(--muted); font-size: 0.88rem; }
  .features li { display: flex; gap: 0.35rem; align-items: center; }
  .presenter { font-weight: 650; }
  .letters { justify-self: center; }
  .scan { justify-self: center; }
</style>
