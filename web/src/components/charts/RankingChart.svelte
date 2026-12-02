<script lang="ts">
  import { flip } from 'svelte/animate';
  import AnimatedNumber from './AnimatedNumber.svelte';
  interface R { id: string; label: string; score: number; avg_pos: number; firsts: number }
  let { ranking, itemsCount }: { ranking: R[]; itemsCount: number } = $props();
  const max = $derived(Math.max(1, itemsCount));
</script>

<ol class="rank">
  {#each ranking as r, i (r.id)}
    <li animate:flip={{ duration: 700 }}>
      <span class="pos">{i + 1}</span>
      <div class="body">
        <div class="lab">{r.label}</div>
        <div class="bar"><span style="width:{(r.score / max) * 100}%; background: var(--c{i % 8})"></span></div>
      </div>
      <span class="score"><AnimatedNumber value={r.score} digits={1} /></span>
    </li>
  {/each}
</ol>

<style>
  .rank {
    list-style: none;
    margin: 0;
    padding: 0;
    width: 100%;
    display: flex;
    flex-direction: column;
    gap: clamp(8px, 1.8cqh, 20px);
    color: var(--t-text, inherit);
  }
  li {
    display: flex;
    align-items: center;
    gap: clamp(10px, 1.5cqw, 24px);
  }
  .pos {
    width: clamp(36px, 5cqh, 60px);
    height: clamp(36px, 5cqh, 60px);
    border-radius: 50%;
    display: grid;
    place-items: center;
    font-weight: 900;
    font-size: clamp(16px, 2.6cqh, 30px);
    background: color-mix(in srgb, var(--t-text, #000) 12%, transparent);
    flex: none;
  }
  .body {
    flex: 1;
  }
  .lab {
    font-weight: 650;
    font-size: var(--chart-font, clamp(16px, 2.4cqh, 30px));
    margin-bottom: 4px;
  }
  .bar {
    height: clamp(8px, 1.2cqh, 14px);
    border-radius: 999px;
    background: color-mix(in srgb, var(--t-text, #000) 10%, transparent);
    overflow: hidden;
  }
  .bar span {
    display: block;
    height: 100%;
    border-radius: inherit;
    transition: width 0.9s cubic-bezier(0.22, 1, 0.36, 1);
  }
  .score {
    font-weight: 800;
    font-size: clamp(16px, 2.4cqh, 30px);
    min-width: 3ch;
    text-align: right;
  }
</style>
