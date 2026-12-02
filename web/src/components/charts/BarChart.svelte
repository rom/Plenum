<script lang="ts">
  import AnimatedNumber from './AnimatedNumber.svelte';
  import Icon from '../Icon.svelte';
  import { t } from '../../lib/i18n.svelte';
  interface Opt { id: string; label: string; count: number; correct?: boolean; image?: string }
  let { options, total, vertical = false, showValues = true, percent = true, revealCorrect = false }: {
    options: Opt[]; total: number; vertical?: boolean; showValues?: boolean; percent?: boolean; revealCorrect?: boolean;
  } = $props();
  const max = $derived(Math.max(1, ...options.map((o) => o.count)));
  const sum = $derived(Math.max(1, options.reduce((a, o) => a + o.count, 0)));
  function pct(o: Opt) {
    return Math.round((o.count / (total || sum)) * 100);
  }
</script>

<div class="chart" class:vertical role="list">
  {#each options as o, i (o.id)}
    <div class="item" role="listitem" class:correct={revealCorrect && o.correct} class:dim={revealCorrect && !o.correct}>
      <div class="track">
        <div class="bar" style="--v:{(o.count / max) * 100}%; --c: var(--c{i % 8})"></div>
      </div>
      <div class="meta">
        {#if o.image}<img src={o.image} alt="" class="thumb" />{/if}
        <span class="label">
          {#if revealCorrect && o.correct}<Icon name="check" size={22} stroke={3} />{/if}
          {o.label || t('editor.option_n', { n: i + 1 })}
        </span>
        {#if showValues}
          <span class="value">
            {#if percent}<AnimatedNumber value={pct(o)} suffix="%" />{:else}<AnimatedNumber value={o.count} />{/if}
          </span>
        {/if}
      </div>
      <span class="sr-only">{o.label}: {o.count} ({pct(o)}%)</span>
    </div>
  {/each}
</div>

<style>
  .chart {
    display: flex;
    flex-direction: column;
    gap: clamp(8px, 1.6cqh, 18px);
    width: 100%;
  }
  .item {
    position: relative;
    transition: opacity 0.4s;
  }
  .item.dim {
    opacity: 0.35;
  }
  .track {
    position: absolute;
    inset: 0;
    border-radius: calc(var(--t-radius, 14px) * 0.6);
    overflow: hidden;
    background: color-mix(in srgb, var(--t-text, #000) 7%, transparent);
  }
  .bar {
    height: 100%;
    width: var(--v);
    background: var(--c);
    border-radius: inherit;
    transition: width 0.9s cubic-bezier(0.34, 1.3, 0.64, 1);
    min-width: 6px;
  }
  .meta {
    position: relative;
    display: flex;
    align-items: center;
    gap: 12px;
    padding: clamp(8px, 1.4cqh, 16px) clamp(12px, 1.4cqw, 22px);
    min-height: clamp(44px, 6.5cqh, 76px);
  }
  .label {
    flex: 1;
    display: flex;
    align-items: center;
    gap: 8px;
    font-weight: 650;
    font-size: var(--chart-font, clamp(16px, 2.2cqh, 30px));
    color: var(--t-text, inherit);
    text-shadow: 0 1px 2px color-mix(in srgb, var(--t-bg-solid, #000) 0%, transparent);
  }
  .value {
    font-weight: 800;
    font-size: var(--chart-font, clamp(16px, 2.4cqh, 32px));
    color: var(--t-text, inherit);
  }
  .thumb {
    width: clamp(32px, 5cqh, 56px);
    height: clamp(32px, 5cqh, 56px);
    object-fit: cover;
    border-radius: 8px;
  }
  .correct .label {
    font-weight: 800;
  }
  /* Columns */
  .vertical {
    flex-direction: row;
    align-items: flex-end;
    height: 100%;
    min-height: 220px;
    gap: clamp(8px, 2cqw, 32px);
  }
  .vertical .item {
    flex: 1;
    height: 100%;
    display: flex;
    flex-direction: column-reverse;
  }
  .vertical .track {
    position: relative;
    flex: 1;
    display: flex;
    align-items: flex-end;
    background: transparent;
  }
  .vertical .bar {
    width: 100%;
    height: var(--v);
    min-height: 6px;
    transition: height 0.9s cubic-bezier(0.34, 1.3, 0.64, 1);
  }
  .vertical .meta {
    flex-direction: column-reverse;
    gap: 2px;
    padding: 8px 0 0;
    text-align: center;
    min-height: 0;
  }
  .vertical .label {
    justify-content: center;
    font-size: var(--chart-font, clamp(14px, 2cqh, 26px));
  }
</style>
