<script lang="ts">
  import { flip } from 'svelte/animate';
  import type { LeaderEntry } from '../lib/types';
  import { podiumOrder } from '../lib/chart';
  import { formatNumber } from '../lib/format';
  import { t } from '../state/i18n.svelte';
  import Confetti from './Confetti.svelte';

  let { entries, lang = 'en', size = 'md', celebrate = false }: { entries: LeaderEntry[]; lang?: string; size?: string; celebrate?: boolean } = $props();
  const top = $derived(podiumOrder(entries.slice(0, 3)));
  const rest = $derived(entries.slice(3, size === 'lg' ? 8 : 10));
</script>

<div class="lb {size}">
  {#if celebrate && entries.length > 0}<Confetti />{/if}
  <div class="podium">
    {#each top as e (e.nickname + e.rank)}
      <div class="step r{e.rank}">
        <div class="name">{e.nickname}</div>
        <div class="score">{t('screen.points', { score: formatNumber(e.score, lang) })}</div>
        <div class="block"><span>{e.rank}</span></div>
      </div>
    {/each}
  </div>
  {#if rest.length}
    <ol class="rest" start="4">
      {#each rest as e (e.nickname + e.rank)}
        <li animate:flip={{ duration: 600 }}><span class="r">{e.rank}</span><span class="n">{e.nickname}</span><span class="s">{formatNumber(e.score, lang)}</span></li>
      {/each}
    </ol>
  {/if}
</div>

<style>
  .lb { --fs: 1rem; font-size: var(--fs); width: 100%; position: relative; }
  .lb.lg { --fs: var(--stage-fs, clamp(1rem, 1.8vw, 2rem)); }
  .podium { display: flex; justify-content: center; align-items: flex-end; gap: 1em; }
  .step { display: grid; justify-items: center; gap: 0.3em; width: min(12em, 30%); animation: rise 0.7s var(--ease) both; }
  .step.r1 { animation-delay: 0.5s; }
  .step.r2 { animation-delay: 0.25s; }
  .name { font-weight: 800; font-size: 1.15em; text-align: center; overflow-wrap: anywhere; }
  .score { color: var(--muted); font-weight: 700; font-variant-numeric: tabular-nums; }
  .block { width: 100%; display: grid; place-items: start center; padding-top: 0.3em; border-radius: var(--radius) var(--radius) 0 0; font-weight: 900; color: var(--on-primary); background: var(--primary); }
  .r1 .block { height: 5em; background: linear-gradient(180deg, #f5c84c, #d99a0b); color: #2b1d00; }
  .r2 .block { height: 3.6em; background: linear-gradient(180deg, #d9dde6, #9aa3b5); color: #1c2233; }
  .r3 .block { height: 2.6em; background: linear-gradient(180deg, #e3a36f, #b3683a); color: #2b1300; }
  .block span { font-size: 1.6em; }
  .rest { list-style: none; padding: 0; margin: 1em auto 0; font-size: 0.8em; max-width: 32em; display: grid; gap: 0.4em; }
  .rest li { display: grid; grid-template-columns: 2em 1fr auto; gap: 0.6em; padding: 0.3em 0.9em; border-radius: var(--radius-sm); background: var(--surface-2); font-weight: 650; }
  .s { font-variant-numeric: tabular-nums; }
</style>
