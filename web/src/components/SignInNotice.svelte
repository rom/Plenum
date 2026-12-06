<script lang="ts">
  // The notice after signing in: when and from where the account signed in
  // the time before, and failed attempts since then (lib/signin.ts). It
  // stays until dismissed (button or Escape) and is shown once per sign-in
  // on each device; screen readers hear it through the app's status region.
  import { api } from '../lib/api';
  import { formatDateTime } from '../lib/format';
  import { deviceText, SIGNIN_SEEN_KEY, type SignIns } from '../lib/signin';
  import { store } from '../lib/storage';
  import { app } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  let { onclose }: { onclose: () => void } = $props();
  let data = $state<SignIns | null>(null);
  const signedInAt = app.me?.signed_in_at ?? 0;

  // "Last signed in: <when, in this browser's language and time zone> from
  // <IP address> (<browser> on <system>)", or the first sign-in.
  const line = $derived.by(() => {
    const p = data?.previous;
    if (!p) return t('signin.first');
    return t('signin.last', { when: formatDateTime(p.at, lang()), place: t('signin.place', { ip: p.ip || '–', device: deviceText(p.ua, t) }) });
  });
  const failedText = $derived(data && data.failed_since > 0 ? t(data.previous ? 'signin.failed' : 'signin.failedBefore', { count: data.failed_since }) : '');

  (async () => {
    try {
      data = await api.get<SignIns>('/api/v1/auth/signins');
      app.announce = `${t(data.previous ? 'signin.titleBack' : 'signin.titleFirst')}. ${line} ${failedText}`.trim();
    } catch {
      onclose(); // nothing to show; it may come back on the next page
    }
  })();

  function dismiss() {
    store.set(SIGNIN_SEEN_KEY, String(signedInAt));
    onclose();
  }
</script>

{#if data}
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions (Escape inside the notice dismisses it, like its button) -->
  <aside class="signin card" aria-labelledby="signin-h" data-signin-notice onkeydown={(e) => e.key === 'Escape' && dismiss()}>
    <h2 id="signin-h"><Icon name="shield" size={20} />{t(data.previous ? 'signin.titleBack' : 'signin.titleFirst')}</h2>
    <p>{line}</p>
    {#if data.failed_since > 0}
      <p class="warn"><Icon name="lock" size={18} /><span><strong>{failedText}</strong> {t('signin.failedHint')}</span></p>
    {/if}
    <div class="actions">
      <a class="btn sm" href="/account#signins" onclick={dismiss}>{t('signin.recentLink')}</a>
      <button class="btn sm primary" type="button" onclick={dismiss}>{t('signin.dismiss')}</button>
    </div>
  </aside>
{/if}

<style>
  .signin {
    position: fixed; right: max(1rem, env(safe-area-inset-right)); bottom: max(1rem, env(safe-area-inset-bottom)); z-index: 150;
    width: min(25rem, 100vw - 2rem); max-height: min(60dvh, 30rem); overflow: auto; padding: 1rem 1.1rem;
    box-shadow: var(--shadow-lg); border: 2px solid var(--border); animation: rise 0.3s var(--ease);
  }
  h2 { display: flex; align-items: center; gap: 0.5rem; margin: 0 0 0.4rem; font-size: 1.1rem; }
  p { margin: 0 0 0.5rem; overflow-wrap: anywhere; }
  .warn { display: flex; gap: 0.5rem; align-items: flex-start; padding: 0.5rem 0.6rem; border-radius: var(--radius-sm); border: 1px solid var(--danger); }
  .actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 0.5rem; }
  @media (forced-colors: active) {
    .signin { border-color: CanvasText; }
  }
</style>
