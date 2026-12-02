<script lang="ts">
  // One dot per vote (scaled down for large audiences) — makes small numbers feel personal.
  import AnimatedNumber from './AnimatedNumber.svelte';
  import { t } from '../../lib/i18n.svelte';
  interface Opt { id: string; label: string; count: number }
  let { options }: { options: Opt[] } = $props();
  const max = $derived(Math.max(1, ...options.map((o) => o.count)));
  const per = $derived(max > 60 ? Math.ceil(max / 60) : 1);
</script>

<div class="dots">
  {#each options as o, i (o.id)}
    <div class="row">
      <div class="lab">{o.label || t('editor.option_n', { n: i + 1 })} <strong><AnimatedNumber value={o.count} /></strong></div>
      <div class="field" aria-hidden="true">
        {#each Array(Math.ceil(o.count / per)) as _, k (k)}
          <span class="dot" style="background: var(--c{i % 8}); animation-delay: {Math.min(k, 30) * 12}ms"></span>
        {/each}
      </div>
    </div>
  {/each}
  {#if per > 1}<p class="note">● = {per}</p>{/if}
</div>

<style>
  .dots {
    width: 100%;
    display: flex;
    flex-direction: column;
    gap: clamp(10px, 2cqh, 24px);
    color: var(--t-text, inherit);
  }
  .lab {
    font-size: var(--chart-font, clamp(16px, 2.3cqh, 30px));
    font-weight: 650;
    margin-bottom: 6px;
  }
  .field {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .dot {
    width: clamp(12px, 1.8cqh, 22px);
    height: clamp(12px, 1.8cqh, 22px);
    border-radius: 50%;
    animation: pop 0.5s cubic-bezier(0.34, 1.56, 0.64, 1) both;
  }
  @keyframes pop {
    from {
      transform: scale(0);
      opacity: 0;
    }
  }
  .note {
    opacity: 0.7;
    margin: 0;
  }
</style>
