<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import type { Answer, Slide } from '../lib/types';
  import { duration, jigsawBackground, jigsawPlaced, jigsawStart } from '../lib/puzzles';
  import { audienceT } from '../state/audience.svelte';
  import Confetti from './Confetti.svelte';
  import Icon from './Icon.svelte';
  const ta = audienceT();

  // A jigsaw on the phone: the slide's picture cut into n×n pieces in the
  // participant's own shuffle (the same as on the server). Tap or drag a
  // piece onto another slot to swap them; with the keyboard, arrow keys
  // move, Enter or Space picks a piece and then swaps it, R turns it.
  // The arrangement goes to the server, which decides when it is solved.
  let { slide, previous, participant = '', busy = false, disabled = false, onsubmit }: {
    slide: Slide; previous?: Answer; participant?: string; busy?: boolean; disabled?: boolean; onsubmit: (a: Answer) => void;
  } = $props();

  // svelte-ignore state_referenced_locally
  const n = slide.jigsaw_size ?? 4;
  const total = n * n;
  // svelte-ignore state_referenced_locally
  const start = jigsawStart(slide, participant);
  // svelte-ignore state_referenced_locally
  const resumed = previous?.pieces?.length === total ? previous : undefined;
  // svelte-ignore state_referenced_locally
  const rotation = !!slide.rotation;
  let pieces = $state<number[]>(resumed?.pieces ? [...resumed.pieces] : start.pieces);
  let turns = $state<number[] | undefined>(rotation ? (resumed?.turns?.length === total ? [...resumed.turns] : start.turns ?? Array(total).fill(0)) : undefined);
  let history = $state<{ pieces: number[]; turns?: number[] }[]>([]);
  let picked = $state(-1);
  let focus = $state(0);
  let numbers = $state(false);
  let announce = $state('');
  let ratio = $state(1);

  const placed = $derived(pieces.filter((_, i) => jigsawPlaced(pieces, turns, i)).length);
  const done = $derived(!!previous?.done_at);
  const revealed = $derived(!!slide.revealed);
  const locked = $derived(disabled || done || revealed);
  const rc = (i: number) => ({ row: Math.floor(i / n) + 1, col: (i % n) + 1 });

  let timer: ReturnType<typeof setTimeout> | undefined;
  onDestroy(() => clearTimeout(timer));
  const answer = (): Answer => (rotation ? { pieces: [...pieces], turns: [...(turns ?? [])] } : { pieces: [...pieces] });
  function send(now = false) {
    clearTimeout(timer);
    if (now) onsubmit(answer());
    else timer = setTimeout(() => onsubmit(answer()), 700);
  }
  // The starting arrangement goes to the server at once: it starts the
  // participant's clock.
  onMount(() => {
    if (!resumed && !locked && pieces.length) onsubmit(answer());
    const img = new Image();
    img.onload = () => {
      if (img.naturalWidth && img.naturalHeight) ratio = img.naturalWidth / img.naturalHeight;
    };
    if (slide.image) img.src = slide.image;
  });

  function status(i: number): string {
    return jigsawPlaced(pieces, turns, i) ? ta('jigsaw.correct') : ta('jigsaw.incorrect');
  }
  function label(i: number): string {
    const p = rc(i);
    let s = ta('jigsaw.slot', p);
    if (numbers) s += ', ' + ta('jigsaw.pieceNumber', { number: pieces[i] + 1 });
    if (turns?.[i]) s += ', ' + ta('jigsaw.turned', { degrees: turns[i] * 90 });
    return s + ', ' + status(i);
  }
  function remember() {
    history = [...history.slice(-49), { pieces: [...pieces], turns: turns ? [...turns] : undefined }];
  }
  function finish(i: number) {
    const p = rc(i);
    announce = ta('jigsaw.moved', { ...p, state: status(i) });
    send(placed === total);
  }
  function swap(a: number, b: number) {
    if (a === b || locked) return;
    remember();
    const next = [...pieces];
    [next[a], next[b]] = [next[b], next[a]];
    pieces = next;
    if (turns) {
      const t = [...turns];
      [t[a], t[b]] = [t[b], t[a]];
      turns = t;
    }
    picked = -1;
    finish(b);
  }
  function turn(i: number) {
    if (!turns || locked || i < 0) return;
    remember();
    turns = turns.map((t, k) => (k === i ? (t + 1) % 4 : t));
    finish(i);
  }
  function undo() {
    const last = history.at(-1);
    if (!last || locked) return;
    history = history.slice(0, -1);
    pieces = last.pieces;
    turns = last.turns;
    picked = -1;
    announce = ta('jigsaw.undone', { count: placed, total });
    send();
  }
  function tap(i: number) {
    if (locked) return;
    if (picked < 0) {
      picked = i;
      announce = ta('jigsaw.picked', rc(i));
    } else if (picked === i) {
      picked = -1;
      announce = ta('jigsaw.unpicked');
    } else swap(picked, i);
  }
  function key(e: KeyboardEvent, i: number) {
    const moves: Record<string, number> = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -n, ArrowDown: n };
    const d = moves[e.key];
    if (d !== undefined) {
      const j = i + d;
      if (j < 0 || j >= total || (Math.abs(d) === 1 && Math.floor(j / n) !== Math.floor(i / n))) return;
      e.preventDefault();
      focus = j;
      (document.getElementById(`jg-${slide.id}-${j}`) as HTMLElement | null)?.focus();
    } else if ((e.key === 'r' || e.key === 'R') && rotation) {
      e.preventDefault();
      turn(i);
    } else if (e.key === 'Escape' && picked >= 0) {
      e.preventDefault();
      picked = -1;
      announce = ta('jigsaw.unpicked');
    }
  }

  // Dragging: the piece under the finger when it lifts is swapped with
  // the one where the drag started. A drag that ends on its own piece is
  // a tap.
  let drag = $state<{ from: number; x: number; y: number; dx: number; dy: number; moved: boolean } | null>(null);
  function down(e: PointerEvent, i: number) {
    if (locked || e.button > 0) return;
    drag = { from: i, x: e.clientX, y: e.clientY, dx: 0, dy: 0, moved: false };
    (e.currentTarget as HTMLElement).setPointerCapture?.(e.pointerId);
  }
  function move(e: PointerEvent) {
    if (!drag) return;
    const dx = e.clientX - drag.x;
    const dy = e.clientY - drag.y;
    drag = { ...drag, dx, dy, moved: drag.moved || Math.hypot(dx, dy) > 8 };
  }
  function up(e: PointerEvent) {
    const d = drag;
    drag = null;
    if (!d) return;
    if (!d.moved) return tap(d.from);
    const el = document.elementFromPoint(e.clientX, e.clientY)?.closest('[data-slot]') as HTMLElement | null;
    const to = el ? Number(el.dataset.slot) : -1;
    if (to >= 0 && to !== d.from) swap(d.from, to);
  }
</script>

{#if pieces.length === 0 || !slide.image}
  <p class="hint">{ta('part.notReady')}</p>
{:else}
  <div class="jg">
    <p class="progress" aria-live="polite">{revealed ? ta('jigsaw.revealed') : ta('jigsaw.progress', { count: placed, total })}</p>
    {#if slide.puzzle_points && !revealed}<p class="hint">{ta('puzzle.pointsUpTo', { points: slide.puzzle_points })}</p>{/if}
    {#if revealed}
      <img class="whole" src={slide.image} alt={slide.image_alt ?? ''} />
    {:else}
      <p class="hint" id="jg-hint-{slide.id}">{ta('jigsaw.hint')} {ta(rotation ? 'jigsaw.keysRotate' : 'jigsaw.keys')}</p>
      <p class="sr-only">{ta('jigsaw.picture', { alt: slide.image_alt ?? '' })}</p>
      <div class="board" role="group" aria-label={ta('jigsaw.board', { size: n })} aria-describedby="jg-hint-{slide.id}" style:--n={n} style:--r={ratio} style:aspect-ratio={ratio}>
        {#each pieces as p, i (i)}
          {@const ok = jigsawPlaced(pieces, turns, i)}
          <button type="button" id="jg-{slide.id}-{i}" class="piece" data-slot={i} class:picked={picked === i} class:ok={ok && (done || numbers)}
            class:dragging={drag?.from === i && drag.moved} tabindex={focus === i ? 0 : -1} aria-pressed={picked === i} aria-label={label(i)} disabled={locked}
            style={jigsawBackground(slide.image, n, p)} style:--turn="{(turns?.[i] ?? 0) * 90}deg"
            style:--dx="{drag?.from === i ? drag.dx : 0}px" style:--dy="{drag?.from === i ? drag.dy : 0}px"
            onpointerdown={(e) => down(e, i)} onpointermove={move} onpointerup={up} onpointercancel={() => (drag = null)}
            onclick={(e) => { if (e.detail === 0) tap(i); }} onkeydown={(e) => key(e, i)} onfocus={() => (focus = i)}>
            {#if numbers}<span class="num" aria-hidden="true">{p + 1}</span>{/if}
          </button>
        {/each}
      </div>
      <div class="tools">
        <button class="btn" type="button" disabled={locked || history.length === 0} onclick={undo}><Icon name="undo" size={18} />{ta('jigsaw.undo')}</button>
        {#if rotation}
          <button class="btn" type="button" disabled={locked || picked < 0} onclick={() => turn(picked)}><Icon name="rotate" size={18} />{ta('jigsaw.turn')}</button>
        {/if}
        <label class="check"><input type="checkbox" bind:checked={numbers} />{ta('jigsaw.numbers')}</label>
      </div>
    {/if}
    {#if done}
      <p class="done" role="status">{ta('jigsaw.done', { time: duration((previous?.done_at ?? 0) - (previous?.start_at ?? 0)) })} 🎉</p>
      <Confetti />
    {:else if placed === total && !revealed && busy}
      <p class="hint" role="status">{ta('jigsaw.checking')}</p>
    {/if}
    <p class="sr-only" aria-live="polite">{announce}</p>
  </div>
{/if}

<style>
  .jg { display: grid; gap: 0.7rem; }
  .progress { margin: 0; font-weight: 800; color: var(--primary); }
  .hint { color: var(--muted); margin: 0; }
  .board {
    display: grid; grid-template-columns: repeat(var(--n), minmax(0, 1fr)); grid-template-rows: repeat(var(--n), minmax(0, 1fr));
    gap: 2px; width: 100%; max-width: min(100%, 32rem, calc(70vh * var(--r, 1))); max-height: 70vh; margin-inline: auto;
    background: var(--border); border: 2px solid var(--border); border-radius: var(--radius-sm); touch-action: none; user-select: none;
  }
  .piece {
    position: relative; min-width: 0; min-height: 0; padding: 0; border: 0; border-radius: 0; cursor: grab; background-repeat: no-repeat;
    background-color: var(--surface); transform: translate(var(--dx), var(--dy)) rotate(var(--turn)); transition: transform 0.15s ease-out;
    overflow: hidden;
  }
  .piece:disabled { cursor: default; opacity: 1; }
  .piece:focus-visible { outline: 3px solid var(--text); outline-offset: -3px; z-index: 2; }
  .piece.picked { outline: 4px solid var(--primary); outline-offset: -4px; z-index: 2; box-shadow: 0 0 0 3px var(--surface) inset; }
  .piece.dragging { z-index: 3; transition: none; box-shadow: 0 6px 16px rgb(0 0 0 / 0.35); cursor: grabbing; }
  .piece.ok::after { content: ''; position: absolute; inset: 0; box-shadow: 0 0 0 2px var(--success, var(--primary)) inset; }
  .num {
    position: absolute; top: 0.15rem; left: 0.15rem; min-width: 1.4rem; padding: 0 0.2rem; border-radius: 0.7rem; font-size: 0.8rem; font-weight: 800;
    background: var(--surface); color: var(--text); border: 1px solid var(--border); transform: rotate(calc(-1 * var(--turn)));
  }
  .tools { display: flex; flex-wrap: wrap; gap: 0.5rem; align-items: center; }
  .check { display: flex; gap: 0.4rem; align-items: center; min-height: 44px; }
  .whole { width: 100%; max-height: 70vh; object-fit: contain; border-radius: var(--radius-sm); }
  .done { margin: 0; font-weight: 800; font-size: 1.4rem; text-align: center; color: var(--primary); }
  @media (prefers-reduced-motion: reduce) { .piece { transition: none; } }
</style>
