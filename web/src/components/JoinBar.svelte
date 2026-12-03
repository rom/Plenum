<script lang="ts">
  import { displayHost, displayURL, formatCode } from '../lib/code';
  import type { JoinView } from '../lib/types';
  import { audienceT } from '../state/audience.svelte';
  import JoinQRImage from './JoinQRImage.svelte';
  const ta = audienceT();

  let { code, publicURL, qr = true, compact = false, join }: { code: string; publicURL: string; qr?: boolean; compact?: boolean; join?: JoinView } = $props();
  // QR-only presentations: no typeable code, the QR code and its link
  // (as text, for people who cannot scan) instead.
  const qrOnly = $derived(!!join?.qr_only && !!join.url);
</script>

<div class="joinbar" class:compact class:qronly={qrOnly}>
  {#if qrOnly}
    <div class="txt">
      <strong>{ta('joincode.scan')}</strong>
      <span>{ta('joincode.orOpen')}</span>
      <span class="link">{displayURL(join!.url!)}</span>
    </div>
    <JoinQRImage url={join!.url!} size={compact ? 44 : 150} cls="qr" />
  {:else}
    <div class="txt">
      <span>{ta('screen.joinAt')}</span>
      <strong class="host">{displayHost(publicURL)}</strong>
      <span>{ta('screen.useCode')}</span>
      <strong class="code">{formatCode(code)}</strong>
    </div>
    {#if qr}
      <img class="qr" src="/api/v1/qr/{code}" alt="QR {formatCode(code)}" width="96" height="96" />
    {/if}
  {/if}
</div>

<style>
  .joinbar { display: flex; align-items: center; justify-content: space-between; gap: 1.5vw; padding: 0.9vh 1.6vw; background: var(--surface); color: var(--text); border-radius: 0 0 var(--radius) var(--radius); box-shadow: var(--shadow); font-size: clamp(0.9rem, 1.6vw, 2rem); }
  .txt { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0.4em; }
  .host { font-weight: 800; }
  .code { font-weight: 900; letter-spacing: 0.06em; font-size: 1.35em; background: var(--primary); color: var(--on-primary); padding: 0.05em 0.45em; border-radius: 0.3em; font-variant-numeric: tabular-nums; }
  .link { font-weight: 800; font-family: var(--font-mono); overflow-wrap: anywhere; }
  .qr, .joinbar :global(.qr) { width: clamp(64px, 8vw, 150px); height: auto; aspect-ratio: 1; border-radius: 8px; background: #fff; padding: 4px; }
  .qronly :global(.qr) { width: clamp(96px, 11vw, 200px); }
  .compact { font-size: 0.8rem; padding: 0.4rem 0.7rem; }
  .compact .qr, .compact :global(.qr) { width: 44px; }
</style>
