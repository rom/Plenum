<script lang="ts">
  // Lightweight DOM confetti; disabled when the user prefers reduced motion.
  const reduce = typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-motion: reduce)').matches;
  const pieces = reduce
    ? []
    : Array.from({ length: 90 }, (_, i) => ({
        left: (i * 37) % 100,
        delay: (i % 15) * 0.12,
        dur: 2.6 + ((i * 7) % 10) / 6,
        color: `var(--chart-${(i % 6) + 1})`,
        rot: (i * 47) % 360,
        w: 6 + (i % 4) * 2,
      }));
</script>

<div class="confetti" aria-hidden="true">
  {#each pieces as p, i (i)}
    <span style:left="{p.left}%" style:background={p.color} style:animation-delay="{p.delay}s" style:animation-duration="{p.dur}s" style:width="{p.w}px" style:--r="{p.rot}deg"></span>
  {/each}
</div>

<style>
  .confetti { position: fixed; inset: 0; pointer-events: none; overflow: hidden; z-index: 50; }
  span { position: absolute; top: -20px; height: 14px; border-radius: 2px; animation: fall linear forwards; }
  @keyframes fall {
    from { transform: translateY(0) rotate(var(--r)); opacity: 1; }
    to { transform: translateY(110vh) rotate(calc(var(--r) + 720deg)); opacity: 0.9; }
  }
</style>
