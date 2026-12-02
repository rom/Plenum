<script lang="ts">
  import { onDestroy } from 'svelte';
  let { deadline, offset = 0, total = 0, big = false }: { deadline: number; offset?: number; total?: number; big?: boolean } = $props();
  let now = $state(Date.now());
  const timer = setInterval(() => (now = Date.now()), 200);
  onDestroy(() => clearInterval(timer));
  const left = $derived(Math.max(0, Math.ceil((deadline - (now + offset)) / 1000)));
  const frac = $derived(total > 0 ? Math.max(0, Math.min(1, (deadline - (now + offset)) / (total * 1000))) : 0);
</script>

<div class="cd" class:big class:urgent={left <= 5} role="timer" aria-live={left <= 5 ? 'assertive' : 'off'} aria-label="{left} s">
  <svg viewBox="0 0 36 36" aria-hidden="true">
    <circle cx="18" cy="18" r="15.5" class="bg" />
    <circle cx="18" cy="18" r="15.5" class="fg" style="stroke-dasharray:{frac * 97.4} 97.4" />
  </svg>
  <span>{left}</span>
</div>

<style>
  .cd {
    position: relative;
    width: 64px;
    height: 64px;
    display: grid;
    place-items: center;
    font-weight: 900;
    font-size: 22px;
    color: var(--t-text, inherit);
    font-variant-numeric: tabular-nums;
  }
  .cd.big {
    width: clamp(64px, 11cqh, 130px);
    height: clamp(64px, 11cqh, 130px);
    font-size: clamp(22px, 4.5cqh, 52px);
  }
  svg {
    position: absolute;
    inset: 0;
    transform: rotate(-90deg);
  }
  circle {
    fill: none;
    stroke-width: 3.2;
  }
  .bg {
    stroke: color-mix(in srgb, currentColor 18%, transparent);
  }
  .fg {
    stroke: var(--t-accent, #e0336e);
    stroke-linecap: round;
    transition: stroke-dasharray 0.2s linear;
  }
  .urgent span {
    animation: beat 1s infinite;
    color: var(--t-accent, #e0336e);
  }
  @keyframes beat {
    50% {
      transform: scale(1.18);
    }
  }
</style>
