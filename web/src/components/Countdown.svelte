<script lang="ts">
  import { remainingSeconds } from '../lib/format';
  import type { QuizView } from '../lib/types';

  let { quiz, serverTime, limit, big = false }: { quiz: QuizView; serverTime: number; limit: number; big?: boolean } = $props();
  // Offset between server and client clocks, measured when the frame arrived.
  const clientAt = $derived.by(() => {
    void serverTime;
    return Date.now();
  });
  let now = $state(Date.now());
  $effect(() => {
    const id = setInterval(() => (now = Date.now()), 200);
    return () => clearInterval(id);
  });
  const left = $derived(quiz.revealed ? 0 : remainingSeconds(quiz.deadline, serverTime, clientAt, now));
  const frac = $derived(limit > 0 ? left / limit : 0);
</script>

<div class="cd" class:big class:low={left <= 5 && left > 0} role="timer" aria-live="off" aria-label="{left} s">
  <svg viewBox="0 0 40 40" aria-hidden="true">
    <circle cx="20" cy="20" r="17" class="bg" />
    <circle cx="20" cy="20" r="17" class="fg" stroke-dasharray="{frac * 106.8} 106.8" transform="rotate(-90 20 20)" />
  </svg>
  <span>{left}</span>
</div>

<style>
  .cd { position: relative; width: 3.2rem; height: 3.2rem; display: grid; place-items: center; font-weight: 900; font-variant-numeric: tabular-nums; }
  .cd.big { width: clamp(4rem, 9vw, 10rem); height: clamp(4rem, 9vw, 10rem); font-size: clamp(1.4rem, 3.4vw, 4rem); }
  svg { position: absolute; inset: 0; width: 100%; height: 100%; }
  circle { fill: none; stroke-width: 4; }
  .bg { stroke: var(--surface-3); }
  .fg { stroke: var(--primary); stroke-linecap: round; transition: stroke-dasharray 0.25s linear; }
  .low .fg { stroke: var(--danger); }
  .low span { color: var(--danger); animation: pulse 1s infinite; }
</style>
