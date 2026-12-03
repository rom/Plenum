<script lang="ts">
  import type { Answer, Slide } from '../lib/types';
  import { pointsTotal, setPoints } from '../lib/interactive';
  import { audienceT } from '../state/audience.svelte';
  import Icon from './Icon.svelte';
  const ta = audienceT();

  let { slide, previous, busy = false, disabled = false, onsubmit }: { slide: Slide; previous?: Answer; busy?: boolean; disabled?: boolean; onsubmit: (a: Answer) => void } = $props();

  const budget = $derived(slide.budget ?? 100);
  const opts = $derived(slide.options ?? []);
  const stepSize = $derived(Math.max(1, Math.round(budget / 20)));
  // svelte-ignore state_referenced_locally
  let points = $state<Record<string, number>>({ ...(previous?.points ?? {}) });
  const used = $derived(pointsTotal(points));
  const left = $derived(budget - used);

  function set(id: string, v: number) {
    if (disabled) return;
    points = setPoints(points, id, v, budget);
  }
</script>

<div class="points">
  <p class="hint">{ta('part.pointsHint', { budget })}</p>
  <div class="meter" aria-hidden="true"><span style:width="{(used / budget) * 100}%"></span></div>
  <p class="left" class:none={left === 0} aria-live="polite">{ta('part.pointsLeft', { count: left })}</p>
  {#each opts as o, i (o.id)}
    {@const v = points[o.id] ?? 0}
    <div class="item">
      <label for="pt-{o.id}" class="lbl"><span class="dot" style:background="var(--chart-{(i % 6) + 1})"></span>{o.label}</label>
      <div class="ctl">
        <button type="button" class="btn icon" aria-label={ta('part.pointsLess', { item: o.label })} disabled={disabled || v === 0} onclick={() => set(o.id, v - stepSize)}><Icon name="minus" /></button>
        <input id="pt-{o.id}" type="number" inputmode="numeric" min="0" max={budget} step="1" value={v} {disabled}
          oninput={(e) => set(o.id, parseInt((e.currentTarget as HTMLInputElement).value || '0', 10))} />
        <button type="button" class="btn icon" aria-label={ta('part.pointsMore', { item: o.label })} disabled={disabled || left === 0} onclick={() => set(o.id, v + stepSize)}><Icon name="plus" /></button>
      </div>
      <div class="bar" aria-hidden="true"><span style:width="{(v / budget) * 100}%" style:background="var(--chart-{(i % 6) + 1})"></span></div>
    </div>
  {/each}
  <button class="btn primary xl" type="button" disabled={used === 0 || busy || disabled} onclick={() => onsubmit({ points })}>{busy ? ta('part.sending') : ta('part.submit')}</button>
</div>

<style>
  .points { display: grid; gap: 0.75rem; }
  .hint { color: var(--muted); margin: 0; font-size: 0.95rem; }
  .meter { height: 0.6rem; border-radius: 999px; background: var(--surface-3); overflow: hidden; }
  .meter span { display: block; height: 100%; background: var(--primary); transition: width 0.3s var(--ease); }
  .left { margin: 0; font-weight: 750; font-variant-numeric: tabular-nums; }
  .left.none { color: var(--success); }
  .item { display: grid; grid-template-columns: 1fr auto; gap: 0.3rem 0.6rem; align-items: center; padding: 0.6rem 0; border-bottom: 1px solid var(--border); }
  .lbl { display: flex; align-items: center; gap: 0.5rem; font-weight: 650; overflow-wrap: anywhere; }
  .dot { width: 0.8rem; height: 0.8rem; border-radius: 50%; flex: none; }
  .ctl { display: flex; align-items: center; gap: 0.3rem; }
  .ctl input { width: 4.5rem; min-height: 44px; text-align: center; font-weight: 750; font-size: 1.1rem; }
  .bar { grid-column: 1 / -1; height: 0.4rem; border-radius: 999px; background: var(--surface-2); overflow: hidden; }
  .bar span { display: block; height: 100%; transition: width 0.3s var(--ease); }
</style>
