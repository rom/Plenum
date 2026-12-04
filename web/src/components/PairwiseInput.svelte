<script lang="ts">
  import { art } from '../lib/artimg';
  import type { Answer, PairPick, Slide } from '../lib/types';
  import { pairwiseSchedule } from '../lib/exercises';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  // Pairwise comparison: one pair per round, the participant picks the one
  // they prefer. The pairs come from the shared per-participant schedule
  // (lib/exercises.ts), which the server checks.
  let { slide, previous, participant = '', busy = false, disabled = false, onsubmit }: {
    slide: Slide; previous?: Answer; participant?: string; busy?: boolean; disabled?: boolean; onsubmit: (a: Answer) => void;
  } = $props();

  const pairs = $derived(pairwiseSchedule(slide, participant));
  // svelte-ignore state_referenced_locally
  let winners = $state<string[]>(previous?.pairs ? previous.pairs.map((p) => p.winner) : []);
  // svelte-ignore state_referenced_locally
  let round = $state(previous?.pairs?.length ? Math.max(0, (previous.pairs.length ?? 1) - 1) : 0);
  let announce = $state('');
  const pair = $derived(pairs[round]);
  const opt = (id: string) => (slide.options ?? []).find((x) => x.id === id);
  const label = (id: string) => {
    const o = opt(id);
    return o ? o.label || o.alt || '' : '';
  };
  const complete = $derived(pairs.length > 0 && pairs.every((_, i) => !!winners[i]));

  function choose(id: string) {
    const next = [...winners];
    next[round] = id;
    winners = next;
    if (round < pairs.length - 1) {
      round++;
      announce = ta('part.chosePair', { item: label(id) }) + ' ' + ta('part.roundOf', { n: round + 1, count: pairs.length });
    } else announce = ta('part.chosePair', { item: label(id) });
  }
  function submit() {
    const out: PairPick[] = pairs.map(([a, b], i) => ({ a, b, winner: winners[i] }));
    onsubmit({ pairs: out });
  }
</script>

{#if !pair}
  <p class="hint">{ta('part.notReady')}</p>
{:else}
  <div class="pw">
    <p class="progress">{ta('part.roundOf', { n: round + 1, count: pairs.length })}</p>
    <p class="hint">{ta('part.pairwiseHint')}</p>
    <div class="pair" role="group" aria-label={ta('part.roundOf', { n: round + 1, count: pairs.length })}>
      {#each pair as id, k (id)}
        {@const o = opt(id)}
        {#if k === 1}<span class="vs" aria-hidden="true">{ta('part.versus')}</span>{/if}
        <button type="button" class="side" class:sel={winners[round] === id} aria-pressed={winners[round] === id} {disabled} onclick={() => choose(id)}>
          {#if o?.image}<img use:art={o.image} alt={o.label ? '' : o.alt} />{/if}
          {#if o?.label}<span>{o.label}</span>{/if}
        </button>
      {/each}
    </div>
    <div class="row">
      <button class="btn" type="button" disabled={round === 0} onclick={() => (round = round - 1)}>{ta('part.previousRound')}</button>
      {#if round < pairs.length - 1 && winners[round]}
        <button class="btn" type="button" onclick={() => (round = round + 1)}>{ta('part.nextRound')}</button>
      {/if}
      <button class="btn primary big spacer" type="button" disabled={!complete || busy || disabled} onclick={submit}>{busy ? ta('part.sending') : ta('part.submit')}</button>
    </div>
    <p class="sr-only" aria-live="polite">{announce}</p>
  </div>
{/if}

<style>
  .pw { display: grid; gap: 0.7rem; }
  .progress { margin: 0; font-weight: 800; color: var(--primary); }
  .hint { color: var(--muted); margin: 0; }
  .pair { display: grid; grid-template-columns: 1fr auto 1fr; gap: 0.5rem; align-items: stretch; }
  .vs { align-self: center; font-weight: 800; color: var(--muted); }
  .side { display: grid; place-items: center; gap: 0.4rem; min-height: 120px; padding: 0.8rem; font: inherit; font-size: 1.15rem; font-weight: 700; color: var(--text);
    background: var(--surface); border: 2px solid var(--border); border-radius: var(--radius); cursor: pointer; overflow-wrap: anywhere; }
  .side:hover:not(:disabled) { border-color: var(--primary); }
  .side.sel { border-color: var(--primary); background: var(--primary-soft); }
  .side img { max-width: 100%; max-height: 120px; object-fit: contain; border-radius: var(--radius-sm); }
  .row { display: flex; gap: 0.5rem; flex-wrap: wrap; }
  .spacer { flex: 1; }
</style>
