<script lang="ts">
  import type { OptionResult } from '../lib/types';
  import { barFraction, dotUnit, roundPercents } from '../lib/chart';
  import AnimatedNumber from './AnimatedNumber.svelte';
  import Icon from './Icon.svelte';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  let {
    options,
    chart = 'bars',
    size = 'md',
    lang = 'en',
    showCorrect = false,
    showPercent = true,
  }: { options: OptionResult[]; chart?: string; size?: 'sm' | 'md' | 'lg'; lang?: string; showCorrect?: boolean; showPercent?: boolean } = $props();

  const counts = $derived(options.map((o) => o.count));
  const total = $derived(counts.reduce((a, b) => a + b, 0));
  const pcts = $derived(roundPercents(counts));
  const max = $derived(Math.max(1, ...counts));
  const unit = $derived(dotUnit(max, size === 'lg' ? 40 : 24));
  const R = 80;
  const C = 2 * Math.PI * R;
  const segs = $derived.by(() => {
    let acc = 0;
    return options.map((o, i) => {
      const frac = total ? o.count / total : 0;
      const s = { i, len: frac * C, offset: acc };
      acc += frac * C;
      return s;
    });
  });
  const color = (i: number) => `var(--chart-${(i % 6) + 1})`;
</script>

<div class="chart {chart} {size}" class:reveal={showCorrect}>
  {#if chart === 'donut' || chart === 'pie'}
    <div class="round">
      <svg viewBox="0 0 200 200" aria-hidden="true">
        <circle cx="100" cy="100" r={chart === 'pie' ? R / 2 : R} fill="none" stroke="var(--surface-3)" stroke-width={chart === 'pie' ? R : 34} />
        {#each segs as s (options[s.i].id)}
          <circle
            cx="100"
            cy="100"
            r={chart === 'pie' ? R / 2 : R}
            fill="none"
            stroke={color(s.i)}
            stroke-width={chart === 'pie' ? R : 34}
            stroke-dasharray="{chart === 'pie' ? s.len / 2 : s.len} {C}"
            stroke-dashoffset={chart === 'pie' ? -s.offset / 2 : -s.offset}
            transform="rotate(-90 100 100)"
            class:dim={showCorrect && !options[s.i].correct}
          />
        {/each}
        {#if chart === 'donut'}
          <text x="100" y="108" text-anchor="middle" class="center-num">{total}</text>
        {/if}
      </svg>
      <ul class="legend">
        {#each options as o, i (o.id)}
          <li class:dim={showCorrect && !o.correct}>
            <span class="sw" style:background={color(i)}></span>
            <span class="lbl">{o.label}</span>
            {#if showCorrect && o.correct}<Icon name="check" size={18} />{/if}
            <strong>{#if showPercent}<AnimatedNumber value={pcts[i]} {lang} suffix="%" />{:else}<AnimatedNumber value={o.count} {lang} />{/if}</strong>
          </li>
        {/each}
      </ul>
    </div>
  {:else if chart === 'columns'}
    <div class="cols" style:--n={options.length}>
      {#each options as o, i (o.id)}
        <div class="col" class:dim={showCorrect && !o.correct} class:correct={showCorrect && o.correct}>
          <div class="val"><AnimatedNumber value={showPercent ? pcts[i] : o.count} {lang} suffix={showPercent ? '%' : ''} /></div>
          <div class="track"><div class="fill" style:height="{barFraction(o.count, max) * 100}%" style:background={color(i)}></div></div>
          <div class="lbl">{#if showCorrect && o.correct}<Icon name="check" size={18} />{/if}{o.label}</div>
        </div>
      {/each}
    </div>
  {:else if chart === 'dots'}
    <ul class="dots">
      {#each options as o, i (o.id)}
        <li class:dim={showCorrect && !o.correct}>
          <div class="lbl">{#if showCorrect && o.correct}<Icon name="check" size={18} />{/if}{o.label} <span class="muted">· {o.count}</span></div>
          <div class="dotrow">
            {#each { length: Math.ceil(o.count / unit) } as _, k (k)}
              <span class="dot" style:background={color(i)} style:animation-delay="{Math.min(k, 30) * 18}ms"></span>
            {/each}
          </div>
        </li>
      {/each}
    </ul>
  {:else}
    <ul class="bars">
      {#each options as o, i (o.id)}
        <li class:dim={showCorrect && !o.correct} class:correct={showCorrect && o.correct}>
          <div class="lbl">
            {#if showCorrect && o.correct}<span class="tick"><Icon name="check" size={16} /></span>{/if}
            <span>{o.label}</span>
          </div>
          <div class="track">
            <div class="fill" style:width="{barFraction(o.count, max) * 100}%" style:background={color(i)}></div>
          </div>
          <div class="val"><AnimatedNumber value={showPercent ? pcts[i] : o.count} {lang} suffix={showPercent ? '%' : ''} /></div>
        </li>
      {/each}
    </ul>
  {/if}
  <table class="sr-only">
    <caption>{ta('a11y.resultsTable')}</caption>
    <thead><tr><th>{ta('a11y.option')}</th><th>{ta('a11y.votes')}</th><th>{ta('a11y.percent')}</th></tr></thead>
    <tbody>
      {#each options as o, i (o.id)}<tr><td>{o.label}{o.correct && showCorrect ? ' ✓' : ''}</td><td>{o.count}</td><td>{pcts[i]}%</td></tr>{/each}
    </tbody>
  </table>
</div>

<style>
  .chart { --fs: 1rem; width: 100%; }
  .chart.lg { --fs: var(--stage-fs, clamp(1rem, 2.1vw, 2.2rem)); }
  .chart.sm { --fs: 0.85rem; }
  /* Wrong answers fade but stay readable (WCAG 1.4.3). */
  .dim { opacity: 0.7; filter: grayscale(0.85); transition: opacity 0.6s, filter 0.6s; }
  .bars { list-style: none; margin: 0; padding: 0; display: grid; gap: calc(var(--fs) * 0.7); font-size: var(--fs); }
  .bars li { display: grid; grid-template-columns: minmax(6em, 32%) 1fr 3.6em; align-items: center; gap: 0.8em; }
  .bars .lbl { font-weight: 650; display: flex; gap: 0.4em; align-items: center; overflow-wrap: anywhere; }
  .track { background: var(--surface-3); border-radius: 999px; overflow: hidden; position: relative; }
  .bars .track { height: calc(var(--fs) * 1.6); }
  .fill { height: 100%; border-radius: inherit; transition: width 0.8s var(--ease), height 0.8s var(--ease); min-width: 0; }
  .val { font-weight: 800; text-align: end; font-variant-numeric: tabular-nums; }
  .tick { display: inline-grid; place-items: center; width: 1.4em; height: 1.4em; border-radius: 50%; background: var(--success); color: var(--surface); }
  .correct .lbl { color: var(--text); }
  .cols { display: grid; grid-template-columns: repeat(var(--n), minmax(0, 1fr)); gap: calc(var(--fs) * 1); align-items: end; height: 100%; min-height: 12em; font-size: var(--fs); }
  .col { display: grid; grid-template-rows: auto 1fr auto; gap: 0.4em; height: 100%; text-align: center; }
  .col .track { border-radius: var(--radius-sm) var(--radius-sm) 4px 4px; display: flex; align-items: flex-end; min-height: 8em; }
  .col .fill { width: 100%; border-radius: var(--radius-sm) var(--radius-sm) 4px 4px; }
  .col .val { text-align: center; font-size: 1.2em; }
  .col .lbl { font-weight: 650; overflow-wrap: anywhere; display: flex; gap: 0.3em; justify-content: center; align-items: center; }
  .round { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.2fr); gap: 2em; align-items: center; font-size: var(--fs); }
  .round svg { width: 100%; max-height: 60vh; }
  .round circle { transition: stroke-dasharray 0.9s var(--ease), stroke-dashoffset 0.9s var(--ease), opacity 0.6s; }
  .center-num { font-size: 34px; font-weight: 800; fill: var(--text); }
  .legend { list-style: none; padding: 0; margin: 0; display: grid; gap: 0.6em; }
  .legend li { display: flex; align-items: center; gap: 0.6em; font-weight: 600; }
  .legend .lbl { flex: 1; overflow-wrap: anywhere; }
  .sw { width: 1em; height: 1em; border-radius: 4px; flex: none; }
  .dots { list-style: none; padding: 0; margin: 0; display: grid; gap: 1em; font-size: var(--fs); }
  .dots .lbl { font-weight: 650; margin-bottom: 0.3em; display: flex; gap: 0.3em; align-items: center; }
  .dotrow { display: flex; flex-wrap: wrap; gap: 0.3em; }
  .dot { width: 0.9em; height: 0.9em; border-radius: 50%; animation: pop 0.45s var(--ease) both; }
  @media (max-width: 600px) {
    .round { grid-template-columns: 1fr; }
    .bars li { grid-template-columns: 1fr 3.2em; }
    .bars .lbl { grid-column: 1 / -1; }
  }
</style>
