<script lang="ts">
  import AnimatedNumber from './AnimatedNumber.svelte';
  import { t } from '../../lib/i18n.svelte';
  interface Opt { id: string; label: string; count: number }
  let { options, total, pie = false }: { options: Opt[]; total: number; pie?: boolean } = $props();
  const R = 40;
  const C = 2 * Math.PI * R;
  const sum = $derived(options.reduce((a, o) => a + o.count, 0));
  const segs = $derived.by(() => {
    let acc = 0;
    return options.map((o, i) => {
      const frac = sum ? o.count / sum : 0;
      const s = { o, i, frac, offset: acc };
      acc += frac;
      return s;
    });
  });
</script>

<div class="wrap">
  <svg viewBox="0 0 100 100" class="donut" role="img" aria-label={options.map((o) => `${o.label}: ${o.count}`).join(', ')}>
    <circle cx="50" cy="50" r={R} fill="none" stroke="color-mix(in srgb, var(--t-text,#000) 8%, transparent)" stroke-width={pie ? 80 : 16} />
    {#each segs as s (s.o.id)}
      <circle
        cx="50" cy="50" r={pie ? R / 2 : R}
        fill="none"
        stroke="var(--c{s.i % 8})"
        stroke-width={pie ? R : 16}
        stroke-dasharray="{s.frac * (pie ? C / 2 : C)} {pie ? C / 2 : C}"
        stroke-dashoffset={-s.offset * (pie ? C / 2 : C)}
        transform="rotate(-90 50 50)"
        class="seg"
      />
    {/each}
    {#if !pie}
      <text x="50" y="50" text-anchor="middle" dominant-baseline="central" class="total" fill="var(--t-text, currentColor)">{sum}</text>
    {/if}
  </svg>
  <ul class="legend">
    {#each options as o, i (o.id)}
      <li>
        <span class="sw" style="background: var(--c{i % 8})"></span>
        <span class="lab">{o.label || t('editor.option_n', { n: i + 1 })}</span>
        <strong><AnimatedNumber value={sum ? Math.round((o.count / sum) * 100) : 0} suffix="%" /></strong>
      </li>
    {/each}
  </ul>
</div>

<style>
  .wrap {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: clamp(16px, 4cqw, 64px);
    width: 100%;
    height: 100%;
    flex-wrap: wrap;
  }
  .donut {
    width: min(42cqh, 48%);
    min-width: 160px;
    aspect-ratio: 1;
  }
  .seg {
    transition: stroke-dasharray 0.9s cubic-bezier(0.22, 1, 0.36, 1), stroke-dashoffset 0.9s cubic-bezier(0.22, 1, 0.36, 1);
  }
  .total {
    font-size: 18px;
    font-weight: 800;
  }
  .legend {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: clamp(6px, 1.4cqh, 16px);
    font-size: var(--chart-font, clamp(16px, 2.4cqh, 30px));
    color: var(--t-text, inherit);
  }
  .legend li {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .sw {
    width: 0.9em;
    height: 0.9em;
    border-radius: 4px;
    flex: none;
  }
  .lab {
    font-weight: 600;
    min-width: 6em;
  }
</style>
