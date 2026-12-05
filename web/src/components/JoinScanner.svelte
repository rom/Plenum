<script lang="ts">
  // "Join with QR code": reads the join QR code on the big screen with the
  // phone's camera and opens that session. The camera is asked for only
  // after the button press that opened this dialog, and every track stops
  // when it closes, the page is hidden or a code is found. Typing the code
  // stays possible in the dialog itself.
  import Modal from './Modal.svelte';
  import Icon from './Icon.svelte';
  import { app, navigate } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import { normalizeCode, sanitizeTyping } from '../lib/code';
  import { QRScanner, bestDecoder, joinTargetOf, type ScanError } from '../lib/qrscan';

  let { open = $bindable(false) }: { open?: boolean } = $props();

  let video: HTMLVideoElement | undefined = $state();
  let ui = $state({ state: 'idle' as string, error: null as ScanError | null, rejected: '', torch: false, torchAvailable: false });
  let code = $state('');
  let codeError = $state('');

  const md = typeof navigator !== 'undefined' ? navigator.mediaDevices : undefined;
  const scanner = new QRScanner({
    secure: typeof window !== 'undefined' && window.isSecureContext,
    getUserMedia: md?.getUserMedia ? (c) => md.getUserMedia(c) : undefined,
    decoder: () => bestDecoder(),
    target: (text) => joinTargetOf(text, location.origin, app.info?.public_url),
  });
  scanner.onchange = () => {
    ui = { state: scanner.state, error: scanner.error, rejected: scanner.rejected, torch: scanner.torch, torchAvailable: scanner.torchAvailable };
    if (scanner.state === 'found' && scanner.found) {
      const to = scanner.found;
      open = false;
      navigate(to);
    }
  };

  // Opened by the button press: start once the video element exists.
  let started = false;
  $effect(() => {
    if (open && video && !started) {
      started = true;
      void scanner.start(video);
    }
    if (!open && started) {
      started = false;
      scanner.stop();
      code = '';
      codeError = '';
    }
  });

  $effect(() => {
    const vis = () => {
      if (document.visibilityState === 'hidden') scanner.pause();
    };
    const hide = () => scanner.stop();
    document.addEventListener('visibilitychange', vis);
    window.addEventListener('pagehide', hide);
    return () => {
      document.removeEventListener('visibilitychange', vis);
      window.removeEventListener('pagehide', hide);
      scanner.stop();
    };
  });

  const errorText: Record<ScanError, string> = {
    insecure: 'scan.err.insecure',
    unsupported: 'scan.err.unsupported',
    denied: 'scan.err.denied',
    nocamera: 'scan.err.nocamera',
    busy: 'scan.err.busy',
    failed: 'scan.err.failed',
  };

  function status(s: string): string {
    if (s === 'starting') return t('scan.starting');
    if (s === 'scanning') return t('scan.scanning');
    if (s === 'paused') return t('scan.paused');
    if (s === 'found') return t('scan.found');
    return '';
  }

  function submit(e: SubmitEvent) {
    e.preventDefault();
    const c = normalizeCode(code);
    if (!c) {
      codeError = t('home.invalid');
      return;
    }
    open = false;
    navigate('/j/' + c);
  }
</script>

<Modal bind:open title={t('scan.title')} id="scan-title">
  <div class="scan">
    <p class="muted">{t('scan.intro')}</p>
    <div class="viewer" class:live={ui.state === 'scanning'}>
      <!-- The picture only helps aiming; everything it tells is also said in text below. -->
      <video bind:this={video} muted playsinline autoplay aria-hidden="true"></video>
      {#if ui.state !== 'scanning' && ui.state !== 'starting'}
        <div class="placeholder" aria-hidden="true"><Icon name="qr" size={56} /></div>
      {/if}
      {#if ui.state === 'scanning'}<div class="frame" aria-hidden="true"></div>{/if}
    </div>
    <p class="status" role="status" aria-live="polite">{status(ui.state)}</p>
    {#if ui.state === 'error' && ui.error}
      <p class="error-text" role="alert">{t(errorText[ui.error])}</p>
    {/if}
    {#if ui.rejected}
      <div class="rejected" role="alert">
        <p>{t('scan.rejected')}</p>
        <code>{ui.rejected}</code>
      </div>
    {/if}
    <div class="actions">
      {#if ui.state === 'error' || ui.state === 'paused'}
        <button class="btn primary" type="button" onclick={() => video && scanner.start(video)}>{t('scan.retry')}</button>
      {/if}
      {#if ui.torchAvailable}
        <button class="btn ghost" type="button" aria-pressed={ui.torch} onclick={() => scanner.setTorch(!ui.torch)}><Icon name="sun" />{t('scan.torch')}</button>
      {/if}
    </div>
    <form class="manual" onsubmit={submit} novalidate>
      <label for="scan-code">{t('scan.manual')}</label>
      <div class="row">
        <input
          id="scan-code"
          inputmode="text"
          autocapitalize="characters"
          spellcheck="false"
          autocomplete="off"
          enterkeyhint="go"
          maxlength="20"
          placeholder="123 456"
          aria-invalid={codeError ? 'true' : undefined}
          aria-describedby={codeError ? 'scan-code-err' : undefined}
          value={code}
          oninput={(e) => {
            code = sanitizeTyping((e.currentTarget as HTMLInputElement).value);
            (e.currentTarget as HTMLInputElement).value = code;
            codeError = '';
          }}
        />
        <button class="btn" type="submit">{t('home.join')}</button>
      </div>
      {#if codeError}<p id="scan-code-err" class="error-text" role="alert">{codeError}</p>{/if}
    </form>
  </div>
</Modal>

<style>
  .scan { display: grid; gap: 0.7rem; }
  .scan p { margin: 0; }
  .viewer { position: relative; aspect-ratio: 4 / 3; max-height: 50dvh; border-radius: var(--radius); overflow: hidden; background: var(--surface-2, #111); border: 1px solid var(--border); display: grid; place-items: center; }
  video { width: 100%; height: 100%; object-fit: cover; grid-area: 1 / 1; }
  .placeholder { grid-area: 1 / 1; color: var(--muted); display: grid; place-items: center; }
  .frame { position: absolute; inset: 18%; border: 3px solid #fff; border-radius: 12px; box-shadow: 0 0 0 9999px rgb(0 0 0 / 0.25); pointer-events: none; }
  .status { font-weight: 650; min-height: 1.4em; }
  .rejected { display: grid; gap: 0.3rem; padding: 0.6rem 0.8rem; border-radius: var(--radius); border: 1px solid var(--border); background: var(--surface); }
  .rejected code { overflow-wrap: anywhere; white-space: pre-wrap; max-height: 6em; overflow: auto; font-size: 0.85rem; }
  .actions { display: flex; flex-wrap: wrap; gap: 0.5rem; }
  .actions:empty { display: none; }
  .manual { display: grid; gap: 0.35rem; border-top: 1px solid var(--border); padding-top: 0.8rem; }
  .manual label { font-weight: 650; }
  .row { display: flex; gap: 0.5rem; }
  .row input { flex: 1; min-width: 0; text-transform: uppercase; letter-spacing: 0.08em; }
</style>
