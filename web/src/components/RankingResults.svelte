<script lang="ts">
  import { flip } from 'svelte/animate';
  import type { RankResult } from '../lib/types';
  import { barFraction } from '../lib/chart';
  import { formatNumber } from '../lib/format';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  let { ranking, lang = 'en', size = 'md' }: { ranking: RankResult[]; lang?: string; size?: string } = $props();
  const max = $derived(Math.max(0.0001, ...ranking.map((r) => r.score)));
</script>

<ol class="rank {size}">
  {#each ranking as r, i (r.id)}
    <li animate:flip={{ duration: 700 }}>
      <span class="pos">{i + 1}</span>
      <div class="body">
        <div class="lbl">{r.label}</div>
        <div class="track"><div class="fill" style:width="{barFraction(r.score, max) * 100}%" style:background="var(--chart-{(i % 6) + 1})"></div></div>
      </div>
      <span class="sc" title={ta('results.score')}>{formatNumber(r.score, lang, 1)}</span>
    </li>
  {/each}
</ol>

<style>
  .rank { --fs: 1rem; list-style: none; padding: 0; margin: 0; display: grid; gap: 0.8em; font-size: var(--fs); width: 100%; }
  .rank.lg { --fs: var(--stage-fs, clamp(1rem, 2vw, 2.1rem)); }
  li { display: grid; grid-template-columns: 2.2em 1fr auto; gap: 0.8em; align-items: center; }
  .pos { display: grid; place-items: center; width: 2em; height: 2em; border-radius: 50%; background: var(--primary); color: var(--on-primary); font-weight: 800; }
  .lbl { font-weight: 650; margin-bottom: 0.25em; }
  .track { height: 0.6em; background: var(--surface-3); border-radius: 999px; overflow: hidden; }
  .fill { height: 100%; border-radius: inherit; transition: width 0.8s var(--ease); }
  .sc { font-weight: 800; font-variant-numeric: tabular-nums; }
</style>
