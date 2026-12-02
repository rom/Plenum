<script lang="ts">
  // Floats emoji bubbles up the big screen when reaction counts arrive.
  let { counts }: { counts: Record<string, number> | undefined } = $props();
  const emoji: Record<string, string> = { like: '👍', love: '❤️', laugh: '😂', wow: '😮', clap: '👏' };
  type B = { id: number; e: string; x: number; d: number; s: number };
  let bubbles = $state<B[]>([]);
  let seq = 0;
  const reduce = typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-motion: reduce)').matches;

  $effect(() => {
    if (!counts || reduce) return;
    const add: B[] = [];
    for (const [k, n] of Object.entries(counts)) {
      const e = emoji[k];
      if (!e) continue;
      for (let i = 0; i < Math.min(n, 12); i++) {
        seq++;
        add.push({ id: seq, e, x: 70 + ((seq * 13) % 26), d: 2.8 + (seq % 5) * 0.35, s: 1.6 + (seq % 3) * 0.5 });
      }
    }
    if (!add.length) return;
    bubbles = [...bubbles.slice(-60), ...add];
    const ids = new Set(add.map((b) => b.id));
    setTimeout(() => (bubbles = bubbles.filter((b) => !ids.has(b.id))), 5000);
  });
</script>

<div class="reactions" aria-hidden="true">
  {#each bubbles as b (b.id)}
    <span style:left="{b.x}%" style:animation-duration="{b.d}s" style:font-size="{b.s}rem">{b.e}</span>
  {/each}
</div>

<style>
  .reactions { position: absolute; inset: 0; pointer-events: none; overflow: hidden; z-index: 20; }
  span { position: absolute; bottom: -3rem; animation: up ease-out forwards; filter: drop-shadow(0 4px 8px rgb(0 0 0 / 0.2)); }
  @keyframes up {
    0% { transform: translateY(0) scale(0.6); opacity: 0; }
    15% { opacity: 1; transform: translateY(-10vh) scale(1); }
    100% { transform: translateY(-85vh) translateX(-4vw) scale(1.1); opacity: 0; }
  }
</style>
