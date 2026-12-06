<script lang="ts">
  import { flip } from 'svelte/animate';
  import type { LeaderEntry, TeamEntry } from '../lib/types';
  import { teamBars } from '../lib/teams';
  import { podiumOrder } from '../lib/chart';
  import { formatNumber } from '../lib/format';
  import { audienceT } from '../state/audience.svelte';
  import Confetti from './Confetti.svelte';
  import AvatarImg from './AvatarImg.svelte';
  const ta = audienceT();

  let {
    entries,
    teams = [],
    myTeam = '',
    lang = 'en',
    size = 'md',
    celebrate = false,
  }: { entries: LeaderEntry[]; teams?: TeamEntry[]; myTeam?: string; lang?: string; size?: string; celebrate?: boolean } = $props();
  const top = $derived(podiumOrder(entries.slice(0, 3)));
  const rest = $derived(entries.slice(3, size === 'lg' ? (teams.length ? 6 : 8) : 10));
  const bars = $derived(teamBars(teams));
  const uid = $props.id();
  // Bars grow from zero once shown, then follow score changes.
  let grown = $state(false);
  $effect(() => {
    const id = requestAnimationFrame(() => (grown = true));
    return () => cancelAnimationFrame(id);
  });
</script>

<div class="lbwrap {size}" class:with-teams={teams.length > 0}>
{#if teams.length}
  <section class="teams" aria-labelledby="{uid}-teams">
    <h3 id="{uid}-teams">{ta('teams.board')}</h3>
    <ol>
      {#each teams as tm, i (tm.id)}
        <li animate:flip={{ duration: 600 }} class:mine={tm.id === myTeam}>
          <span class="r">{tm.rank}</span>
          <span class="tname"><i class="sw" style:background={tm.color} aria-hidden="true"></i>{tm.name}{#if tm.id === myTeam}<small class="you">{ta('teams.yours')}</small>{/if}</span>
          <span class="track" aria-hidden="true"><span class="bar" style:width="{grown ? bars[i] : 0}%" style:background={tm.color}></span></span>
          <span class="s">{formatNumber(tm.score, lang)}<small class="m">{ta('teams.members', { count: tm.members })}</small></span>
        </li>
      {/each}
    </ol>
  </section>
{/if}
<div class="lb {size}">
  {#if celebrate && entries.length > 0}<Confetti />{/if}
  <div class="podium">
    {#each top as e (e.nickname + e.rank)}
      <div class="step r{e.rank}">
        {#if e.avatar}<AvatarImg id={e.avatar} size="2.6em" />{/if}
        <div class="name">{e.nickname}</div>
        <div class="score">{ta('screen.points', { score: formatNumber(e.score, lang) })}</div>
        <div class="block"><span>{e.rank}</span></div>
      </div>
    {/each}
  </div>
  {#if rest.length}
    <ol class="rest" start="4">
      {#each rest as e (e.nickname + e.rank)}
        <li animate:flip={{ duration: 600 }}><span class="r">{e.rank}</span><span class="n">{#if e.avatar}<AvatarImg id={e.avatar} size="1.4em" /> {/if}{e.nickname}</span><span class="s">{formatNumber(e.score, lang)}</span></li>
      {/each}
    </ol>
  {/if}
</div>
</div>

<style>
  .lbwrap { width: 100%; }
  .lbwrap.with-teams:not(.sm) { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 2em; align-items: center; }
  .lbwrap.with-teams.sm { display: grid; gap: 1.2em; }
  .lbwrap.lg { font-size: var(--stage-fs, clamp(1rem, 1.8vw, 2rem)); }
  .teams h3 { margin: 0 0 0.5em; font-size: 1em; text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); }
  .teams ol { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.45em; }
  .teams li { display: grid; grid-template-columns: 1.6em minmax(0, 1fr) auto; align-items: center; gap: 0.25em 0.6em; padding: 0.4em 0.7em; border-radius: var(--radius-sm); background: var(--surface-2); font-weight: 700; }
  .teams .track { grid-column: 2 / -1; grid-row: 2; }
  .teams li.mine { outline: 2px solid var(--primary); }
  .teams .r { font-weight: 900; text-align: center; grid-row: span 2; }
  .tname { display: flex; align-items: center; gap: 0.4em; overflow-wrap: anywhere; }
  .sw { width: 0.8em; height: 0.8em; border-radius: 50%; flex: none; }
  .you { font-size: 0.7em; font-weight: 700; color: var(--muted); }
  .track { height: 0.9em; border-radius: 999px; background: var(--surface-3); overflow: hidden; }
  .bar { display: block; height: 100%; border-radius: 999px; transition: width 1.1s var(--ease); }
  .teams .s { display: grid; justify-items: end; font-variant-numeric: tabular-nums; }
  .m { font-size: 0.65em; color: var(--muted); font-weight: 600; }
  @media (prefers-reduced-motion: reduce) { .bar { transition: none; } }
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
