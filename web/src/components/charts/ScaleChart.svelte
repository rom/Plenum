<script lang="ts">
  import AnimatedNumber from './AnimatedNumber.svelte';
  import { t } from '../../lib/i18n.svelte';
  interface S { id: string; label: string; n: number; avg: number; dist: number[] }
  let { scales, min, max, minLabel = '', maxLabel = '' }: { scales: S[]; min: number; max: number; minLabel?: string; maxLabel?: string } = $props();
  const span = $derived(Math.max(1, max - min));
</script>

<div class="scales">
  <div class="axis" aria-hidden="true"><span>{minLabel || min}</span><span>{maxLabel || max}</span></div>
  {#each scales as s, i (s.id)}
    <div class="row">
      <div class="head">
        <span class="lab">{s.label || t('editor.statement_n', { n: i + 1 })}</span>
        <span class="avg"><AnimatedNumber value={s.avg} digits={1} /></span>
      </div>
      <div class="track">
        <div class="dist" aria-hidden="true">
          {#each s.dist as d, k (k)}
            {@const m = Math.max(1, ...s.dist)}
            <span class="col" style="height:{(d / m) * 100}%; background: var(--c{i % 8})"></span>
          {/each}
        </div>
        <div class="line"></div>
        <div class="marker" style="left: {s.n ? ((s.avg - min) / span) * 100 : 50}%; background: var(--c{i % 8}); opacity: {s.n ? 1 : 0.25}"></div>
      </div>
      <span class="sr-only">{s.label}: {t('results.avg', { n: s.avg })}, {t('results.n', { n: s.n })}</span>
    </div>
  {/each}
</div>

<style>
  .scales {
    width: 100%;
    display: flex;
    flex-direction: column;
    gap: clamp(14px, 3cqh, 34px);
    color: var(--t-text, inherit);
  }
  .axis {
    display: flex;
    justify-content: space-between;
    font-size: clamp(13px, 1.8cqh, 22px);
    opacity: 0.8;
    font-weight: 600;
  }
  .head {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    font-size: var(--chart-font, clamp(16px, 2.4cqh, 30px));
    font-weight: 650;
    margin-bottom: 6px;
  }
  .avg {
    font-weight: 800;
  }
  .track {
    position: relative;
    height: clamp(40px, 6cqh, 72px);
  }
  .dist {
    position: absolute;
    inset: 0 0 12px;
    display: flex;
    align-items: flex-end;
    gap: 3px;
    opacity: 0.35;
  }
  .col {
    flex: 1;
    border-radius: 4px 4px 0 0;
    transition: height 0.8s cubic-bezier(0.22, 1, 0.36, 1);
  }
  .line {
    position: absolute;
    left: 0;
    right: 0;
    bottom: 5px;
    height: 4px;
    border-radius: 2px;
    background: color-mix(in srgb, var(--t-text, #000) 25%, transparent);
  }
  .marker {
    position: absolute;
    bottom: -4px;
    width: 22px;
    height: 22px;
    border-radius: 50%;
    border: 3px solid var(--t-text, #fff);
    transform: translateX(-50%);
    transition: left 0.9s cubic-bezier(0.34, 1.3, 0.64, 1);
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.3);
  }
</style>
