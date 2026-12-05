<script lang="ts">
  import { art } from '../lib/artimg';
  import type { Answer, BestWorstPick, Slide } from '../lib/types';
  import { bestWorstSets } from '../lib/exercises';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  // Best–worst choice: in each round the participant marks the most and
  // the least important of the items shown. The sets come from the shared
  // per-participant schedule (lib/exercises.ts), which the server checks.
  let { slide, previous, participant = '', busy = false, disabled = false, onsubmit }: {
    slide: Slide; previous?: Answer; participant?: string; busy?: boolean; disabled?: boolean; onsubmit: (a: Answer) => void;
  } = $props();

  const sets = $derived(bestWorstSets(slide, participant));
  // svelte-ignore state_referenced_locally
  let picks = $state<BestWorstPick[]>(previous?.picks ? previous.picks.map((p) => ({ ...p })) : []);
  let round = $state(0);
  let announce = $state('');
  const set = $derived(sets[round] ?? []);
  const pick = $derived(picks[round] ?? { best: '', worst: '' });
  const label = (id: string) => {
    const o = (slide.options ?? []).find((x) => x.id === id);
    return o ? o.label || o.alt || '' : '';
  };
  const image = (id: string) => (slide.options ?? []).find((x) => x.id === id);
  const most = $derived(slide.max_label || ta('bestWorst.most'));
  const least = $derived(slide.min_label || ta('bestWorst.least'));
  const complete = $derived(sets.length > 0 && sets.every((_, i) => picks[i]?.best && picks[i]?.worst && picks[i].best !== picks[i].worst));

  function choose(kind: 'best' | 'worst', id: string) {
    const p = { ...pick, [kind]: id };
    if (kind === 'best' && p.worst === id) p.worst = '';
    if (kind === 'worst' && p.best === id) p.best = '';
    const next = [...picks];
    next[round] = p;
    picks = next;
    announce = ta(kind === 'best' ? 'part.markedBest' : 'part.markedWorst', { item: label(id), label: kind === 'best' ? most : least });
  }
  function go(d: number) {
    round = Math.min(sets.length - 1, Math.max(0, round + d));
    announce = ta('part.roundOf', { n: round + 1, count: sets.length });
  }
</script>

{#if sets.length === 0}
  <p class="hint">{ta('part.notReady')}</p>
{:else}
  <div class="bw">
    <p class="progress">{ta('part.roundOf', { n: round + 1, count: sets.length })}</p>
    <p class="hint">{ta('part.bestWorstHint', { most, least })}</p>
    <table>
      <caption class="sr-only">{ta('part.roundOf', { n: round + 1, count: sets.length })}</caption>
      <thead><tr><th scope="col">{most}</th><th scope="col" class="item">{ta('editor.items')}</th><th scope="col">{least}</th></tr></thead>
      <tbody>
        {#each set as id (id)}
          {@const o = image(id)}
          <tr>
            <td><button type="button" class="mark best" class:on={pick.best === id} aria-pressed={pick.best === id} aria-label="{most}: {label(id)}" {disabled} onclick={() => choose('best', id)}>▲</button></td>
            <th scope="row" class="item">{#if o?.image}<img use:art={o.image} alt={o.label ? '' : o.alt} />{/if}{o?.label ?? ''}</th>
            <td><button type="button" class="mark worst" class:on={pick.worst === id} aria-pressed={pick.worst === id} aria-label="{least}: {label(id)}" {disabled} onclick={() => choose('worst', id)}>▼</button></td>
          </tr>
        {/each}
      </tbody>
    </table>
    <div class="row">
      <button class="btn" type="button" disabled={round === 0} onclick={() => go(-1)}>{ta('part.previousRound')}</button>
      {#if round < sets.length - 1}
        <button class="btn primary big spacer" type="button" disabled={!pick.best || !pick.worst} onclick={() => go(1)}>{ta('part.nextRound')}</button>
      {:else}
        <button class="btn primary big spacer" type="button" disabled={!complete || busy || disabled} onclick={() => onsubmit({ picks })}>{busy ? ta('part.sending') : ta('part.submit')}</button>
      {/if}
    </div>
    <p class="sr-only" aria-live="polite">{announce}</p>
  </div>
{/if}

<style>
  .bw { display: grid; gap: 0.7rem; }
  .progress { margin: 0; font-weight: 800; color: var(--primary); }
  .hint { color: var(--muted); margin: 0; }
  table { width: 100%; border-collapse: separate; border-spacing: 0 0.4rem; }
  th, td { text-align: center; padding: 0; }
  thead th { font-size: 0.85rem; color: var(--muted); font-weight: 700; }
  .item { text-align: start; padding: 0 0.6rem; font-weight: 650; overflow-wrap: anywhere; }
  tbody .item { background: var(--surface); border-top: 2px solid var(--border); border-bottom: 2px solid var(--border); }
  .item img { width: 40px; height: 40px; object-fit: cover; border-radius: 6px; vertical-align: middle; margin-inline-end: 0.4rem; }
  .mark { width: 52px; height: 52px; border-radius: var(--radius-sm); border: 2px solid var(--border); background: var(--surface); color: var(--muted); font-size: 1.2rem; cursor: pointer; }
  .mark.best.on { background: var(--success, #2f9e44); border-color: var(--success, #2f9e44); color: #fff; }
  .mark.worst.on { background: var(--danger); border-color: var(--danger); color: #fff; }
  .row { display: flex; gap: 0.5rem; }
  .spacer { flex: 1; }
</style>
