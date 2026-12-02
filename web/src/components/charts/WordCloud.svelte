<script lang="ts">
  import { layoutCloud, type Placed } from '../../lib/wordcloud';
  import AnimatedNumber from './AnimatedNumber.svelte';
  interface W { text: string; count: number }
  let { words, display = 'cloud', font = '' }: { words: W[]; display?: string; font?: string } = $props();

  let box: HTMLDivElement | undefined = $state();
  let w = $state(0);
  let h = $state(0);
  let ctx: CanvasRenderingContext2D | null = null;

  function measure(text: string, size: number) {
    if (!ctx) ctx = document.createElement('canvas').getContext('2d');
    if (!ctx) return text.length * size * 0.56;
    ctx.font = `800 ${size}px ${font || getComputedStyle(box!).fontFamily}`;
    return ctx.measureText(text).width;
  }

  const placed: Placed[] = $derived(display === 'cloud' && w > 0 ? layoutCloud(words.slice(0, 120), w, h, measure, { rotate: false }) : []);
  const max = $derived(Math.max(1, ...words.map((x) => x.count)));
</script>

<div class="cloud {display}" bind:this={box} bind:clientWidth={w} bind:clientHeight={h} aria-live="polite">
  <ol class="sr-only">
    {#each words.slice(0, 30) as x (x.text)}<li>{x.text}: {x.count}</li>{/each}
  </ol>
  {#if display === 'cloud'}
    {#each placed as p (p.text)}
      <span
        class="word"
        aria-hidden="true"
        style="transform: translate({p.x}px, {p.y}px); font-size:{p.size}px; color: var(--c{p.rank % 8}); line-height:{p.h}px; width:{p.w}px"
      >{p.text}</span>
    {/each}
  {:else if display === 'tags'}
    <div class="tags" aria-hidden="true">
      {#each words.slice(0, 80) as x, i (x.text)}
        <span class="tag" style="--c: var(--c{i % 8}); font-size: calc(var(--tag-base, 18px) * {0.85 + (x.count / max) * 1.1})">
          {x.text} <b><AnimatedNumber value={x.count} /></b>
        </span>
      {/each}
    </div>
  {:else}
    <div class="bubbles" aria-hidden="true">
      {#each words.slice(0, 40) as x, i (x.text)}
        <span class="bubble" style="--c: var(--c{i % 8}); --d: {40 + Math.sqrt(x.count / max) * 140}px">
          <span>{x.text}</span><b>{x.count}</b>
        </span>
      {/each}
    </div>
  {/if}
</div>

<style>
  .cloud {
    position: relative;
    width: 100%;
    height: 100%;
    min-height: 200px;
    font-family: var(--t-font-heading, inherit);
  }
  .word {
    position: absolute;
    left: 0;
    top: 0;
    font-weight: 800;
    white-space: nowrap;
    text-align: center;
    letter-spacing: -0.02em;
    transition: transform 0.9s cubic-bezier(0.22, 1, 0.36, 1), font-size 0.9s cubic-bezier(0.34, 1.4, 0.64, 1), color 0.6s;
    animation: grow 0.7s cubic-bezier(0.34, 1.56, 0.64, 1) both;
  }
  @keyframes grow {
    from {
      opacity: 0;
      scale: 0.2;
    }
  }
  .tags {
    display: flex;
    flex-wrap: wrap;
    gap: 12px;
    justify-content: center;
    align-content: center;
    height: 100%;
  }
  .tag {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    padding: 0.3em 0.8em;
    border-radius: 999px;
    background: color-mix(in srgb, var(--c) 22%, transparent);
    border: 2px solid var(--c);
    color: var(--t-text, inherit);
    font-weight: 700;
    animation: grow 0.6s cubic-bezier(0.34, 1.56, 0.64, 1) both;
    transition: font-size 0.6s cubic-bezier(0.34, 1.4, 0.64, 1);
  }
  .tag b {
    font-size: 0.75em;
    opacity: 0.8;
  }
  .bubbles {
    display: flex;
    flex-wrap: wrap;
    gap: 14px;
    justify-content: center;
    align-content: center;
    height: 100%;
  }
  .bubble {
    width: var(--d);
    height: var(--d);
    border-radius: 50%;
    background: var(--c);
    color: #fff;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    text-align: center;
    font-weight: 800;
    font-size: calc(var(--d) * 0.16);
    padding: 6px;
    overflow: hidden;
    transition: width 0.8s cubic-bezier(0.34, 1.4, 0.64, 1), height 0.8s cubic-bezier(0.34, 1.4, 0.64, 1);
    animation: grow 0.6s cubic-bezier(0.34, 1.56, 0.64, 1) both;
    text-shadow: 0 1px 2px rgba(0, 0, 0, 0.35);
  }
</style>
