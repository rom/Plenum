<script lang="ts">
  import { fly, scale } from 'svelte/transition';
  interface T { id: string; text: string; ts: number }
  let { texts, display = 'wall', limit = 30 }: { texts: T[]; display?: string; limit?: number } = $props();
  const shown = $derived([...texts].reverse().slice(0, limit));
</script>

<div class="wall {display}" aria-live="polite">
  {#each shown as x, i (x.id)}
    <div class="note" in:scale={{ start: 0.6, duration: 450 }} out:fly={{ y: -20, duration: 250 }} style="--c: var(--c{(+x.id) % 8})">
      {x.text}
    </div>
  {/each}
</div>

<style>
  .wall {
    width: 100%;
    height: 100%;
    overflow: hidden;
    columns: 3 260px;
    column-gap: clamp(10px, 1.5cqw, 20px);
  }
  .note {
    break-inside: avoid;
    margin-bottom: clamp(10px, 1.5cqw, 20px);
    padding: clamp(12px, 1.6cqh, 22px) clamp(14px, 1.4cqw, 22px);
    background: var(--t-card, rgba(255, 255, 255, 0.1));
    color: var(--t-text, inherit);
    border-left: 6px solid var(--c);
    border-radius: calc(var(--t-radius, 14px) * 0.7);
    font-size: var(--chart-font, clamp(15px, 2.1cqh, 26px));
    line-height: 1.35;
    font-weight: 550;
    box-shadow: 0 4px 16px rgba(0, 0, 0, 0.12);
    overflow-wrap: anywhere;
  }
  .list {
    columns: auto;
  }
  .ticker {
    columns: auto;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .ticker .note {
    margin: 0;
    font-size: clamp(18px, 3cqh, 38px);
  }
</style>
