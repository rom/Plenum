<script lang="ts">
  import type { MatrixResult } from '../lib/types';
  import { matrixToPercent } from '../lib/interactive';
  import { formatNumber } from '../lib/format';
  import { t } from '../state/i18n.svelte';

  let {
    items,
    xLabel = 'X',
    yLabel = 'Y',
    quadrants = [],
    lang = 'en',
    size = 'md',
  }: { items: MatrixResult[]; xLabel?: string; yLabel?: string; quadrants?: string[]; lang?: string; size?: string } = $props();

  const shown = $derived(items.map((it, i) => ({ it, i })).filter(({ it }) => it.count > 0));
</script>

<div class="mx {size}">
  <div class="wrap">
    <span class="ylab" aria-hidden="true">{yLabel} ↑</span>
    <div class="board">
      <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
        <line x1="50" y1="0" x2="50" y2="100" />
        <line x1="0" y1="50" x2="100" y2="50" />
      </svg>
      {#each [0, 1, 2, 3] as q (q)}<span class="q q{q}" aria-hidden="true">{quadrants[q] ?? ''}</span>{/each}
      {#each shown as { it, i } (it.id)}
        {@const pc = matrixToPercent(it)}
        <div class="dot" class:flip={pc.left > 60} style:left="{pc.left}%" style:top="{pc.top}%" style:--c="var(--chart-{(i % 6) + 1})">
          <span class="n">{i + 1}</span><span class="tag">{it.label}</span>
        </div>
      {/each}
    </div>
    <span class="xlab" aria-hidden="true">{xLabel} →</span>
  </div>
  <table class="sr-only">
    <caption>{t('a11y.resultsTable')}</caption>
    <thead><tr><th>{t('a11y.option')}</th><th>{xLabel}</th><th>{yLabel}</th><th>{t('a11y.count')}</th></tr></thead>
    <tbody>{#each items as it (it.id)}<tr><td>{it.label}</td><td>{formatNumber(it.x, lang, 1)}</td><td>{formatNumber(it.y, lang, 1)}</td><td>{it.count}</td></tr>{/each}</tbody>
  </table>
</div>

<style>
  .mx { --fs: 1rem; font-size: var(--fs); width: 100%; display: grid; justify-items: center; }
  .mx.lg { --fs: var(--stage-fs, clamp(1rem, 1.6vw, 1.8rem)); }
  .mx.sm { --fs: 0.8rem; }
  .wrap { display: grid; grid-template-columns: auto auto; grid-template-rows: auto auto; gap: 0.3em; max-width: 100%; }
  .mx.lg .board { width: min(54cqh, 46cqw); }
  .ylab { writing-mode: vertical-rl; transform: rotate(180deg); text-align: center; font-weight: 750; color: var(--muted); font-size: 0.85em; }
  .xlab { grid-column: 2; text-align: center; font-weight: 750; color: var(--muted); font-size: 0.85em; }
  .board { position: relative; width: min(30rem, 78vw); aspect-ratio: 1; border-radius: var(--radius); border: 2px solid var(--border); background: var(--surface); overflow: hidden; }
  svg { position: absolute; inset: 0; width: 100%; height: 100%; }
  line { stroke: var(--border); stroke-width: 0.6; vector-effect: non-scaling-stroke; }
  .q { position: absolute; width: 50%; height: 50%; display: grid; place-items: center; padding: 0.4em; text-align: center; font-size: 0.85em; font-weight: 750; color: var(--muted); opacity: 0.85; }
  .q0 { left: 0; top: 0; } .q1 { right: 0; top: 0; } .q2 { left: 0; bottom: 0; } .q3 { right: 0; bottom: 0; }
  .dot { position: absolute; display: flex; align-items: center; gap: 0.3em; transform: translate(-0.9em, -50%); transition: left 0.9s var(--ease), top 0.9s var(--ease); animation: pop 0.5s var(--ease); z-index: 1; }
  .n { width: 1.8em; height: 1.8em; flex: none; border-radius: 50%; display: grid; place-items: center; background: var(--c); color: #fff; font-weight: 850; font-size: 0.85em; text-shadow: 0 1px 2px #0006; border: 2px solid var(--surface); box-shadow: var(--shadow); }
  .dot.flip { flex-direction: row-reverse; transform: translate(calc(-100% + 0.9em), -50%); }
  .tag { font-size: 0.78em; font-weight: 700; background: color-mix(in srgb, var(--surface) 88%, transparent); padding: 0.05em 0.4em; border-radius: 6px; white-space: nowrap; max-width: 12em; overflow: hidden; text-overflow: ellipsis; }
</style>
