<script lang="ts">
  import { untrack } from 'svelte';
  import { formatPercent, gauge, milestones, progressText, ring, shortText, steps, fraction, type Progress, type ProgressDesign } from '../lib/progress';
  import { tIn } from '../state/i18n.svelte';

  // The progress meter participants see (and the big screen, and the
  // settings previews). Every design carries the same progressbar semantics
  // and a visible figure, so the information is never in colour alone.
  // announceKey: a polite announcement is made once each time it changes
  // (a new slide), never on every update; decorative: a preview inside a
  // labelled control, hidden from assistive technology.
  let {
    progress,
    design,
    lang,
    size = 'phone',
    announceKey,
    decorative = false,
  }: {
    progress: Progress;
    design: ProgressDesign;
    lang: string;
    size?: 'phone' | 'screen' | 'preview';
    announceKey?: string;
    decorative?: boolean;
  } = $props();

  const tr = (k: string, p?: Record<string, string | number>) => tIn(lang, k, p);
  const text = $derived(progressText(progress, tr));
  const short = $derived(shortText(progress));
  const st = $derived(steps(progress));
  const ms = $derived(milestones(progress));
  const rg = $derived(ring(progress));
  const gg = $derived(gauge(progress));
  const fill = $derived(fraction(progress));

  let said = $state('');
  let lastKey: string | undefined;
  let first = true;
  $effect(() => {
    const k = announceKey;
    untrack(() => {
      if (first) {
        first = false;
        lastKey = k;
        return;
      }
      if (k !== lastKey) {
        lastKey = k;
        said = text;
      }
    });
  });
</script>

{#snippet bar()}
  <span class="track"><span class="fill" style:width="{fill * 100}%"></span></span>
{/snippet}

<div
  class="pm pm-{design} {size}"
  role={decorative ? undefined : 'progressbar'}
  aria-label={decorative ? undefined : tr('progress.label')}
  aria-valuemin={decorative ? undefined : 0}
  aria-valuemax={decorative ? undefined : progress.total}
  aria-valuenow={decorative ? undefined : progress.done}
  aria-valuetext={decorative ? undefined : text}
  aria-hidden={decorative ? 'true' : undefined}
  data-design={design}
>
  {#if design === 'numbers'}
    <span class="words">{text}</span>
  {:else if design === 'percent'}
    <span class="pct">{formatPercent(progress, lang)}</span>
    {@render bar()}
  {:else if design === 'steps' && st}
    <span class="segs">{#each st as s, i (i)}<i class={s}></i>{/each}</span>
    <span class="num">{short}</span>
  {:else if design === 'dots' && st}
    <span class="dotrow">{#each st as s, i (i)}<i class={s}></i>{/each}</span>
    <span class="num">{short}</span>
  {:else if design === 'ring'}
    <svg class="ring" viewBox="0 0 40 40" width="40" height="40" focusable="false" aria-hidden="true">
      <circle class="ring-track" cx="20" cy="20" r="16" />
      <circle class="ring-fill" cx="20" cy="20" r="16" stroke-dasharray={rg.circumference} stroke-dashoffset={rg.offset} transform="rotate(-90 20 20)" />
    </svg>
    <span class="num">{short}</span>
  {:else if design === 'road'}
    <span class="road">
      <span class="lane"><span class="lane-fill" style:width="{fill * 100}%"></span></span>
      {#if ms}
        {#each ms as m, i (i)}<i class="stone {m.state}" style:left="{m.at}%"></i>{/each}
      {:else}
        <i class="stone current" style:left="{fill * 100}%"></i>
      {/if}
      <svg class="flag" viewBox="0 0 12 14" width="12" height="14" focusable="false" aria-hidden="true"><path d="M1 0v14M1 1h9l-2 3 2 3H1" /></svg>
    </span>
    <span class="num">{short}</span>
  {:else if design === 'gauge'}
    <svg class="gauge" viewBox="-3 -3 106 61" width="76" height="44" focusable="false" aria-hidden="true">
      <path class="g-track" d="M10 50 A40 40 0 0 1 90 50" />
      {#if fill > 0}<path class="g-fill" d="M10 50 A40 40 0 0 1 {gg.x} {gg.y}" />{/if}
      {#each [0, 45, 90, 135, 180] as a (a)}
        <line class="g-tick" x1={50 - 46 * Math.cos((a * Math.PI) / 180)} y1={50 - 46 * Math.sin((a * Math.PI) / 180)} x2={50 - 51 * Math.cos((a * Math.PI) / 180)} y2={50 - 51 * Math.sin((a * Math.PI) / 180)} />
      {/each}
      <line class="g-needle" x1="50" y1="50" x2="50" y2="18" transform="rotate({gg.angle} 50 50)" />
      <circle class="g-hub" cx="50" cy="50" r="4" />
    </svg>
    <span class="num">{short}</span>
  {:else}
    {@render bar()}
    <span class="num">{short}</span>
  {/if}
</div>
{#if !decorative && announceKey !== undefined}<p class="sr-only" aria-live="polite">{said}</p>{/if}

<style>
  .pm {
    --pm-h: 8px;
    --pm-dot: 12px;
    --pm-fs: 0.85rem;
    display: flex; align-items: center; gap: 0.6rem; min-width: 0; width: 100%;
    color: var(--text); font-size: var(--pm-fs); font-weight: 700; line-height: 1.2;
  }
  .pm.screen { justify-content: center; }
  .pm.screen { --pm-h: clamp(8px, 1.1vh, 16px); --pm-dot: clamp(12px, 1.6vh, 24px); --pm-fs: clamp(0.9rem, 1.6vh, 1.6rem); }
  .pm.preview { --pm-h: 6px; --pm-dot: 9px; --pm-fs: 0.75rem; gap: 0.4rem; }
  .num { flex: none; font-variant-numeric: tabular-nums; }
  .track { flex: 1; min-width: 3rem; height: var(--pm-h); border-radius: 999px; background: var(--surface-3); box-shadow: inset 0 0 0 1px var(--muted); overflow: hidden; }
  .fill { display: block; height: 100%; background: var(--primary); border-radius: inherit; transition: width 0.4s var(--ease); }
  .words { font-size: calc(var(--pm-fs) * 1.05); }
  .pct { flex: none; font-size: calc(var(--pm-fs) * 1.15); font-variant-numeric: tabular-nums; }

  /* steps: filled = done, thick outline = now, thin outline = still to come */
  .segs { flex: 1; display: flex; gap: 3px; min-width: 3rem; }
  .segs i { flex: 1; height: var(--pm-h); border-radius: 3px; border: 1px solid var(--muted); background: transparent; }
  .segs i.done { background: var(--primary); border-color: var(--primary); }
  .segs i.current { border: 2px solid var(--primary); background: var(--primary-soft); }

  .dotrow { flex: 1; display: flex; flex-wrap: wrap; gap: 5px; align-items: center; }
  .dotrow i { width: var(--pm-dot); height: var(--pm-dot); border-radius: 50%; border: 1.5px solid var(--muted); }
  .dotrow i.done { background: var(--primary); border-color: var(--primary); }
  .dotrow i.current { border: 3px solid var(--primary); transform: scale(1.25); }

  .ring { flex: none; width: calc(var(--pm-fs) * 2.6); height: auto; }
  .ring-track { fill: none; stroke: color-mix(in srgb, var(--muted) 35%, var(--surface)); stroke-width: 5; }
  .ring-fill { fill: none; stroke: var(--primary); stroke-width: 5; stroke-linecap: round; transition: stroke-dashoffset 0.4s var(--ease); }

  .road { position: relative; flex: 1; min-width: 4rem; height: calc(var(--pm-dot) + 6px); display: flex; align-items: center; margin-inline: calc(var(--pm-dot) / 2) 16px; }
  .lane { position: absolute; inset-inline: 0; height: 4px; border-radius: 2px; background: repeating-linear-gradient(90deg, var(--muted) 0 6px, transparent 6px 10px); }
  .lane-fill { display: block; height: 100%; background: var(--primary); border-radius: inherit; transition: width 0.4s var(--ease); }
  .stone { position: absolute; top: 50%; width: var(--pm-dot); height: var(--pm-dot); border-radius: 50%; translate: -50% -50%; background: var(--surface); border: 2px solid var(--muted); }
  .stone.done { background: var(--primary); border-color: var(--primary); }
  .stone.current { width: calc(var(--pm-dot) * 1.4); height: calc(var(--pm-dot) * 1.4); border: 3px solid var(--primary); background: var(--surface); box-shadow: 0 0 0 2px var(--surface); }
  .flag { position: absolute; inset-inline-end: -16px; top: 50%; translate: 0 -100%; fill: var(--primary); stroke: var(--text); stroke-width: 1.2; }

  .gauge { flex: none; width: calc(var(--pm-fs) * 4.4); height: auto; }
  .g-track { fill: none; stroke: color-mix(in srgb, var(--muted) 35%, var(--surface)); stroke-width: 8; }
  .g-fill { fill: none; stroke: var(--primary); stroke-width: 8; }
  .g-tick { stroke: var(--muted); stroke-width: 2; }
  .g-needle { stroke: var(--text); stroke-width: 3; stroke-linecap: round; transition: transform 0.4s var(--ease); }
  .g-hub { fill: var(--text); }

  @media (prefers-reduced-motion: reduce) {
    .fill, .ring-fill, .lane-fill, .g-needle { transition: none; }
  }
  @media (forced-colors: active) {
    .track, .segs i, .dotrow i, .stone { border: 1px solid CanvasText; box-shadow: none; }
    .fill, .lane-fill, .segs i.done, .dotrow i.done, .stone.done { background: Highlight; forced-color-adjust: none; }
    .ring-fill, .g-fill { stroke: Highlight; }
    .g-needle, .flag { stroke: CanvasText; }
  }
</style>
