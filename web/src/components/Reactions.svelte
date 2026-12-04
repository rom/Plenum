<script lang="ts">
  // Floats emoji bubbles up the big screen when reactions arrive. Each frame
  // starts one burst (see lib/reactions.ts); the effect only depends on the
  // counts, so removing finished bubbles never starts the burst again.
  import { onDestroy, untrack } from 'svelte';
  import { Bubbles, BUBBLE_TTL_MS, type Bubble } from '../lib/reactions';

  let { counts }: { counts: Record<string, number> | undefined } = $props();
  const pool = new Bubbles();
  let bubbles = $state<Bubble[]>([]);
  const timers = new Set<ReturnType<typeof setTimeout>>();
  const reduce = typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-motion: reduce)').matches;

  $effect(() => {
    const c = counts;
    if (reduce) return;
    untrack(() => {
      const before = pool.list;
      const next = pool.add(c);
      if (next === before) return;
      const ids = new Set(next.filter((b) => !before.includes(b)).map((b) => b.id));
      bubbles = next;
      const timer = setTimeout(() => {
        timers.delete(timer);
        bubbles = pool.removeAll(ids);
      }, BUBBLE_TTL_MS);
      timers.add(timer);
    });
  });

  onDestroy(() => timers.forEach(clearTimeout));
</script>

<!-- The layer covers the whole stage: it is only there while bubbles fly,
     so contrast checkers see the stage behind the text otherwise. -->
{#if bubbles.length}
  <div class="reactions" aria-hidden="true">
    {#each bubbles as b (b.id)}
      <span
        style:left="{b.x}%"
        style:animation-duration="{b.d}s"
        style:animation-delay="{b.delay}s"
        style:font-size="{b.s}rem"
        onanimationend={() => (bubbles = pool.remove(b.id))}>{b.e}</span>
    {/each}
  </div>
{/if}

<style>
  .reactions { position: absolute; inset: 0; pointer-events: none; overflow: hidden; z-index: 20; }
  span { position: absolute; bottom: -3rem; opacity: 0; animation: up ease-out both; filter: drop-shadow(0 4px 8px rgb(0 0 0 / 0.2)); }
  @keyframes up {
    0% { transform: translateY(0) scale(0.6); opacity: 0; }
    15% { opacity: 1; transform: translateY(-10vh) scale(1); }
    100% { transform: translateY(-85vh) translateX(-4vw) scale(1.1); opacity: 0; }
  }
</style>
