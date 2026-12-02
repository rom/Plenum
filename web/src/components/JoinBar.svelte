<script lang="ts">
  import { displayHost, formatCode } from '../lib/code';
  import { t } from '../state/i18n.svelte';

  let { code, publicURL, qr = true, compact = false }: { code: string; publicURL: string; qr?: boolean; compact?: boolean } = $props();
</script>

<div class="joinbar" class:compact>
  <div class="txt">
    <span>{t('screen.joinAt')}</span>
    <strong class="host">{displayHost(publicURL)}</strong>
    <span>{t('screen.useCode')}</span>
    <strong class="code">{formatCode(code)}</strong>
  </div>
  {#if qr}
    <img class="qr" src="/api/v1/qr/{code}" alt="QR {formatCode(code)}" width="96" height="96" />
  {/if}
</div>

<style>
  .joinbar { display: flex; align-items: center; justify-content: space-between; gap: 1.5vw; padding: 0.9vh 1.6vw; background: var(--surface); color: var(--text); border-radius: 0 0 var(--radius) var(--radius); box-shadow: var(--shadow); font-size: clamp(0.9rem, 1.6vw, 2rem); }
  .txt { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0.4em; }
  .host { font-weight: 800; }
  .code { font-weight: 900; letter-spacing: 0.06em; font-size: 1.35em; background: var(--primary); color: var(--on-primary); padding: 0.05em 0.45em; border-radius: 0.3em; font-variant-numeric: tabular-nums; }
  .qr { width: clamp(64px, 8vw, 150px); height: auto; aspect-ratio: 1; border-radius: 8px; background: #fff; padding: 4px; }
  .compact { font-size: 0.8rem; padding: 0.4rem 0.7rem; }
  .compact .qr { width: 44px; }
</style>
