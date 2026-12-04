<script lang="ts">
  import { tick } from 'svelte';
  import { api } from '../lib/api';
  import { displayURL } from '../lib/code';
  import { qrImage } from '../lib/joinqr';
  import { FOCUSABLE, opensZoom, trapTab, zoomTexts } from '../lib/qrzoom';
  import { audienceT } from '../state/audience.svelte';
  import { qrZoom } from '../state/qrzoom';
  import Icon from './Icon.svelte';
  const ta = audienceT();
  // Presenter and administrator views let the QR code be enlarged; the
  // participants' views do not (state/qrzoom.ts).
  const zoomLabels = qrZoom();

  // A join QR code. Always dark on white with a quiet zone, whatever the
  // theme (dark and projector themes included), so every phone can scan it.
  // `src` is an image the caller already has (the code's /api/v1/qr/<code>);
  // otherwise the server renders one for `url`. `code` is the session code
  // written under the enlarged QR code (none for QR-only links).
  let { url, size = 240, cls = '', src: given = '', code = '' }: { url: string; size?: number; cls?: string; src?: string; code?: string } = $props();

  let fetched = $state('');
  $effect(() => {
    const u = url;
    fetched = '';
    if (!u || given) return;
    let gone = false;
    qrImage(api, u)
      .then((s) => {
        if (!gone) fetched = s;
      })
      .catch(() => {});
    return () => {
      gone = true;
    };
  });
  const src = $derived(given || fetched);
  const alt = $derived(ta('joincode.qrAlt', { url: displayURL(url) }));

  // The enlarged view: a modal dialog in the top layer, so it covers the
  // whole window even from inside a scaled slide stage or another dialog.
  let open = $state(false);
  let opener: HTMLButtonElement | undefined = $state();
  let dlg: HTMLDialogElement | undefined = $state();
  const texts = $derived(zoomTexts(url, code));

  async function show() {
    open = true;
    await tick();
    if (dlg && !dlg.open) dlg.showModal();
    dlg?.querySelector<HTMLElement>('.qz-close')?.focus();
  }
  function hide() {
    if (dlg?.open) dlg.close();
    open = false;
    opener?.focus();
  }
  function openerKey(e: KeyboardEvent) {
    // The button opens on Enter and Space by itself; the presenter's
    // shortcuts (Space is "next slide") must not see the key.
    if (opensZoom(e.key)) e.stopPropagation();
  }
  function dialogKey(e: KeyboardEvent) {
    // While the enlarged QR code is shown, keys belong to it: no slide
    // changes behind it, and Esc only closes it.
    e.stopPropagation();
    if (e.key === 'Escape') {
      e.preventDefault();
      hide();
    } else if (e.key === 'Tab' && dlg) {
      const next = trapTab([...dlg.querySelectorAll<HTMLElement>(FOCUSABLE)], document.activeElement, e.shiftKey);
      if (next) {
        e.preventDefault();
        next.focus();
      }
    }
  }
</script>

{#snippet image(c: string, s: number)}
  {#if src}
    <img class="joinqr {c}" {src} {alt} width={s} height={s} />
  {:else}
    <span class="joinqr ph {c}" style:width="{s}px" style:height="{s}px" role="img" aria-label={alt}></span>
  {/if}
{/snippet}

{#if zoomLabels}
  {@const labels = zoomLabels()}
  <button bind:this={opener} type="button" class="qz-open" aria-label={labels.show} aria-haspopup="dialog" title={labels.show} onclick={show} onkeydown={openerKey}>
    {@render image(cls, size)}
    {#if size >= 80}<span class="qz-badge" aria-hidden="true"><Icon name="fullscreen" size={16} /></span>{/if}
  </button>
  {#if open}
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
    <dialog bind:this={dlg} class="qz" aria-label={labels.title} onclose={() => open && hide()} onkeydown={dialogKey} onclick={(e) => (e.target === dlg || (e.target as HTMLElement).classList?.contains('qz-body')) && hide()}>
      <button class="btn icon qz-close" type="button" aria-label={labels.close} title={labels.close} onclick={hide}><Icon name="x" /></button>
      <div class="qz-body">
        {@render image('qz-img', 1024)}
        <div class="qz-text">
          {#if texts.qrOnly}
            <p class="qz-line"><span>{ta('joincode.scan')}</span></p>
            <p class="qz-line"><span>{ta('joincode.orOpen')}</span> <strong class="qz-link">{texts.link}</strong></p>
          {:else}
            <p class="qz-line"><span>{ta('screen.joinAt')}</span> <strong class="qz-link">{texts.host}</strong></p>
            <p class="qz-line"><span>{ta('screen.useCode')}</span> <strong class="qz-code">{texts.code}</strong></p>
          {/if}
        </div>
      </div>
    </dialog>
  {/if}
{:else}
  {@render image(cls, size)}
{/if}

<style>
  .joinqr { display: block; background: #fff; padding: 4%; border-radius: 8px; box-sizing: border-box; aspect-ratio: 1; height: auto; max-width: 100%; }
  .ph { background: #fff; }

  .qz-open { position: relative; display: inline-block; padding: 0; margin: 0; border: 0; background: none; color: inherit; font: inherit; line-height: 0; cursor: zoom-in; border-radius: 8px; max-width: 100%; }
  .qz-badge { position: absolute; right: 4px; bottom: 4px; display: grid; place-items: center; width: 24px; height: 24px; border-radius: 6px; background: var(--surface); color: var(--text); box-shadow: var(--shadow); opacity: 0; line-height: 1; }
  .qz-open:hover .qz-badge, .qz-open:focus-visible .qz-badge { opacity: 1; }

  /* Full window, in the colours of the theme around the QR code (the
     presentation's on the stage, the app's elsewhere). */
  .qz { position: fixed; inset: 0; width: 100vw; height: 100dvh; max-width: none; max-height: none; margin: 0; padding: 0; border: 0; background: var(--bg); color: var(--text); overflow: auto; }
  .qz::backdrop { background: var(--bg); }
  .qz-close { position: absolute; top: max(0.75rem, env(safe-area-inset-top)); right: max(0.75rem, env(safe-area-inset-right)); z-index: 1; }
  .qz-body { min-height: 100%; box-sizing: border-box; display: grid; place-content: center; justify-items: center; gap: clamp(0.5rem, 2vh, 1.5rem); padding: 3.5rem 1rem 1rem; text-align: center; }
  /* As large as fits beside the text, never upscaled blurrily: the image is SVG, scaled without smoothing if it ever is not. */
  .qz-body :global(.qz-img) { width: max(10rem, min(calc(100vw - 2rem), calc(100dvh - 13rem))); height: auto; max-width: none; padding: 2%; border-radius: 12px; image-rendering: pixelated; }
  .qz-text { display: grid; gap: 0.3rem; max-width: min(60rem, 100%); }
  .qz-line { margin: 0; font-size: clamp(1.1rem, 3.2vmin, 2.4rem); line-height: 1.25; display: flex; flex-wrap: wrap; justify-content: center; align-items: baseline; gap: 0.4em; }
  .qz-link { font-weight: 800; font-family: var(--font-mono); overflow-wrap: anywhere; }
  .qz-code { font-weight: 900; letter-spacing: 0.06em; font-size: 1.5em; background: var(--primary); color: var(--on-primary); padding: 0.05em 0.45em; border-radius: 0.3em; font-variant-numeric: tabular-nums; }
  @media (prefers-reduced-motion: no-preference) {
    .qz[open] { animation: rise 0.2s var(--ease); }
  }
</style>
