<script lang="ts">
  import { onDestroy } from 'svelte';
  import type { Answer, Slide } from '../lib/types';
  import { bingoCard, bingoLineSquares, bingoWon } from '../lib/puzzles';
  import { audienceT } from '../state/audience.svelte';
  import Confetti from './Confetti.svelte';
  import Icon from './Icon.svelte';
  const ta = audienceT();

  // A bingo card on the phone: the participant's own shuffled card (the
  // same shuffle as on the server, which rejects marks that are not on
  // it). Tapping a square marks it; "Bingo!" claims a win, which the
  // server checks against the called terms in classic bingo.
  let { slide, previous, participant = '', busy = false, disabled = false, onsubmit }: {
    slide: Slide; previous?: Answer; participant?: string; busy?: boolean; disabled?: boolean; onsubmit: (a: Answer) => void;
  } = $props();

  const n = $derived(slide.card_size ?? 4);
  const card = $derived(bingoCard(slide, participant));
  const label = (id: string) => (slide.options ?? []).find((o) => o.id === id)?.label ?? '';
  const classic = $derived((slide.bingo_mode ?? 'classic') === 'classic');
  const called = $derived(new Set(slide.called ?? []));
  // svelte-ignore state_referenced_locally
  let marked = $state(new Set<string>(previous?.marks ?? []));
  let claimed = $state(false);
  let announce = $state('');
  // The server's answer (it sets start_at) says whether the claim stood.
  const won = $derived(!!previous?.bingo);
  const refused = $derived(claimed && !won && !!previous?.start_at && !busy);
  const lines = $derived(bingoLineSquares(slide, card, marked));
  const ready = $derived(bingoWon(slide, card, marked, called));

  let timer: ReturnType<typeof setTimeout> | undefined;
  onDestroy(() => clearTimeout(timer));
  const marks = () => card.filter((id) => id && marked.has(id));
  function toggle(id: string) {
    if (!id || disabled || won) return;
    const next = new Set(marked);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    marked = next;
    claimed = false;
    announce = ta(next.has(id) ? 'bingo.markedOn' : 'bingo.markedOff', { term: label(id) });
    clearTimeout(timer);
    timer = setTimeout(() => onsubmit({ marks: marks() }), 700);
  }
  function claim() {
    clearTimeout(timer);
    claimed = true;
    onsubmit({ marks: marks(), bingo: true });
  }
  function key(e: KeyboardEvent, i: number) {
    const moves: Record<string, number> = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -n, ArrowDown: n };
    const d = moves[e.key];
    if (d === undefined) return;
    const j = i + d;
    if (j < 0 || j >= card.length || (Math.abs(d) === 1 && Math.floor(j / n) !== Math.floor(i / n))) return;
    e.preventDefault();
    (document.getElementById(`bingo-${slide.id}-${j}`) as HTMLElement | null)?.focus();
  }
</script>

{#if card.length === 0}
  <p class="hint">{ta('part.notReady')}</p>
{:else}
  <div class="bingo">
    <p class="hint">{classic ? ta('bingo.hintClassic') : ta('bingo.hintBuzzword')}</p>
    <div class="card" role="group" aria-label={ta('bingo.card')} style:--n={n}>
      {#each card as id, i (i)}
        {#if id === ''}
          <div class="sq free" id="bingo-{slide.id}-{i}" tabindex="-1"><Icon name="sparkles" size={22} /><span>{ta('bingo.free')}</span></div>
        {:else}
          <button type="button" id="bingo-{slide.id}-{i}" class="sq" class:on={marked.has(id)} class:called={classic && called.has(id)} class:line={lines.has(i)}
            aria-pressed={marked.has(id)} aria-label="{label(id)}{classic && called.has(id) ? ', ' + ta('bingo.called') : ''}" disabled={disabled || won}
            onclick={() => toggle(id)} onkeydown={(e) => key(e, i)}>
            <span>{label(id)}</span>
            {#if classic && called.has(id)}<i class="dot" aria-hidden="true"></i>{/if}
          </button>
        {/if}
      {/each}
    </div>
    {#if classic}<p class="legend"><i class="dot" aria-hidden="true"></i>{ta('bingo.calledLegend', { count: called.size })}</p>{/if}
    {#if won}
      <p class="won" role="status">{ta('bingo.won')} 🎉</p>
      <Confetti />
    {:else}
      <button class="btn primary big" type="button" disabled={disabled || busy || lines.size === 0} onclick={claim}>{ta('bingo.claim')}</button>
      {#if refused}<p class="refused" role="alert">{classic ? ta('bingo.refusedClassic') : ta('bingo.refused')}</p>{:else if classic && lines.size > 0 && !ready}<p class="hint">{ta('bingo.notCalled')}</p>{/if}
    {/if}
    <p class="sr-only" aria-live="polite">{announce}</p>
  </div>
{/if}

<style>
  .bingo { display: grid; gap: 0.7rem; }
  .hint { color: var(--muted); margin: 0; }
  .card { display: grid; grid-template-columns: repeat(var(--n), minmax(0, 1fr)); gap: 0.3rem; }
  .sq {
    position: relative; display: grid; place-items: center; aspect-ratio: 1; min-height: 3.2rem; padding: 0.25rem;
    font: inherit; font-size: clamp(0.7rem, 3.2vw, 1rem); font-weight: 650; line-height: 1.15; text-align: center; overflow-wrap: anywhere; hyphens: auto;
    color: var(--text); background: var(--surface); border: 2px solid var(--border); border-radius: var(--radius-sm); cursor: pointer;
  }
  .sq span { overflow: hidden; max-height: 100%; }
  .sq:disabled { cursor: default; }
  .sq.called { border-color: var(--primary); }
  .sq.on { background: var(--primary); color: var(--on-primary); border-color: var(--primary); }
  .sq.line { box-shadow: 0 0 0 3px var(--text) inset; }
  .free { background: var(--primary-soft); color: var(--primary); font-weight: 800; gap: 0.1rem; }
  .dot { position: absolute; top: 0.25rem; right: 0.25rem; width: 0.55rem; height: 0.55rem; border-radius: 50%; background: var(--primary); border: 1px solid var(--surface); }
  .legend { position: relative; margin: 0; padding-inline-start: 1.1rem; color: var(--muted); font-size: 0.9rem; }
  .legend .dot { left: 0; top: 0.35rem; right: auto; }
  .won { margin: 0; font-weight: 800; font-size: 1.5rem; text-align: center; color: var(--primary); }
  .refused { margin: 0; color: var(--danger); font-weight: 700; }
</style>
