<script lang="ts">
  import { api } from '../lib/api';
  import { qrTokenFromHash } from '../lib/code';
  import { app, navigate, uiTheme } from '../state/app.svelte';
  import { audienceT } from '../state/audience.svelte';
  // The presentation is not known yet, so this is in the device's language.
  const ta = audienceT();

  // /q#<token>: the link in a QR-only presentation's QR code. The token is
  // in the fragment, so it never reaches a server log or a Referer header;
  // it is swapped for the session (and a short-lived join pass cookie) and
  // removed from the address bar at once.
  const token = qrTokenFromHash(location.hash);
  if (location.hash) history.replaceState(null, '', location.pathname);

  let invalid = $state(!token);

  $effect(() => {
    if (!token) return;
    api
      .post<{ code: string }>('/api/v1/join/qr', { token })
      .then((r) => navigate('/j/' + r.code, true))
      .catch(() => (invalid = true));
  });

  $effect(() => {
    document.title = `${invalid ? ta('joincode.invalidTitle') : ta('joincode.opening')} – ${app.info?.product_name ?? 'Plenum'}`;
  });
</script>

<div class="qrjoin stage" data-theme={uiTheme() === 'dark' ? 'aurora' : 'light'}>
  <main id="main" tabindex="-1">
    {#if invalid}
      <div class="card msg">
        <h1>{ta('joincode.invalidTitle')}</h1>
        <p>{ta('joincode.invalid')}</p>
        <a class="btn primary" href="/">{ta('joincode.goHome')}</a>
      </div>
    {:else}
      <div class="msg" aria-busy="true">
        <span class="spinner" aria-hidden="true"></span>
        <p role="status">{ta('joincode.opening')}</p>
      </div>
    {/if}
  </main>
</div>

<style>
  .qrjoin { min-height: 100dvh; background: var(--bg-gradient); color: var(--text); }
  main { min-height: 100dvh; display: grid; place-items: center; padding: 1rem; }
  .msg { display: grid; justify-items: center; gap: 0.8rem; text-align: center; max-width: 30rem; padding: 2rem; }
  .msg h1 { margin: 0; font-size: 1.5rem; }
  .msg p { margin: 0; }
</style>
