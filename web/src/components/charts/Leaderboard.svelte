<script lang="ts">
  import { flip } from 'svelte/animate';
  import AnimatedNumber from './AnimatedNumber.svelte';
  interface L { nickname: string; points: number; correct: number; rank: number }
  let { entries, limit = 10 }: { entries: L[]; limit?: number } = $props();
  const medals = ['🥇', '🥈', '🥉'];
</script>

<ol class="lb">
  {#each entries.slice(0, limit) as e, i (e.nickname)}
    <li animate:flip={{ duration: 800 }} class:top={e.rank <= 3} style="animation-delay:{i * 80}ms">
      <span class="rank">{e.rank <= 3 ? medals[e.rank - 1] : e.rank}</span>
      <span class="name">{e.nickname}</span>
      <span class="pts"><AnimatedNumber value={e.points} /></span>
    </li>
  {/each}
</ol>

<style>
  .lb {
    list-style: none;
    margin: 0 auto;
    padding: 0;
    width: min(100%, 900px);
    display: flex;
    flex-direction: column;
    gap: clamp(6px, 1.2cqh, 14px);
    color: var(--t-text, inherit);
  }
  li {
    display: flex;
    align-items: center;
    gap: 16px;
    padding: clamp(10px, 1.6cqh, 18px) clamp(16px, 2cqw, 28px);
    border-radius: calc(var(--t-radius, 14px) * 0.8);
    background: var(--t-card, rgba(255, 255, 255, 0.1));
    font-size: clamp(16px, 2.6cqh, 32px);
    animation: slide 0.6s cubic-bezier(0.22, 1, 0.36, 1) both;
  }
  li.top {
    font-size: clamp(18px, 3cqh, 38px);
    background: color-mix(in srgb, var(--t-primary, #888) 28%, transparent);
  }
  @keyframes slide {
    from {
      opacity: 0;
      transform: translateX(-30px);
    }
  }
  .rank {
    width: 2.2em;
    text-align: center;
    font-weight: 900;
  }
  .name {
    flex: 1;
    font-weight: 700;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .pts {
    font-weight: 900;
  }
</style>
