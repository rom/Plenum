<script lang="ts">
  import type { Answer, Point, Slide } from '../lib/types';
  import { nudge, pinFromClick } from '../lib/interactive';
  import { audienceT } from '../state/audience.svelte';
  import Icon from './Icon.svelte';
  const ta = audienceT();

  // Tap on the image to drop a pin. Pins are buttons: arrow keys move them,
  // Delete removes them; "Add pin" drops one in the centre for keyboard use.
  let { slide, previous, busy = false, disabled = false, onsubmit }: { slide: Slide; previous?: Answer; busy?: boolean; disabled?: boolean; onsubmit: (a: Answer) => void } = $props();

  const maxPins = $derived(slide.max_pins ?? 1);
  // svelte-ignore state_referenced_locally
  let pins = $state<Point[]>([...(previous?.pins ?? [])]);
  let board = $state<HTMLDivElement>();
  let focusIndex = $state<number | null>(null);
  const pct = (v: number) => Math.round(v * 100);

  function add(p: Point) {
    if (disabled) return;
    pins = maxPins === 1 ? [p] : pins.length < maxPins ? [...pins, p] : pins;
  }
  function tap(e: MouseEvent) {
    if (!board || (e.target as HTMLElement).closest('.pin')) return;
    const p = pinFromClick(e.clientX, e.clientY, board.getBoundingClientRect());
    if (p) add(p);
  }
  function key(e: KeyboardEvent, i: number) {
    const d = e.shiftKey ? 0.05 : 0.01;
    const moves: Record<string, [number, number]> = { ArrowLeft: [-d, 0], ArrowRight: [d, 0], ArrowUp: [0, -d], ArrowDown: [0, d] };
    if (moves[e.key]) {
      e.preventDefault();
      pins = pins.map((p, k) => (k === i ? nudge(p, moves[e.key][0], moves[e.key][1], 1) : p));
    } else if (e.key === 'Delete' || e.key === 'Backspace') {
      e.preventDefault();
      pins = pins.filter((_, k) => k !== i);
    }
  }
  function addCentre() {
    add({ x: 0.5, y: 0.5 });
    focusIndex = pins.length - 1;
  }
  $effect(() => {
    if (focusIndex === null || !board) return;
    board.querySelectorAll<HTMLButtonElement>('.pin')[focusIndex]?.focus();
    focusIndex = null;
  });
</script>

<div class="pinput">
  <p class="hint">{maxPins === 1 ? ta('part.pinHint') : ta('part.pinHintMany', { count: maxPins })}</p>
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="board" class:blank={!slide.image} bind:this={board} onclick={tap}>
    {#if slide.image}<img src={slide.image} alt={slide.title} draggable="false" />{/if}
    {#each pins as p, i (i)}
      <button type="button" class="pin" style:left="{p.x * 100}%" style:top="{p.y * 100}%" aria-label={ta('part.pinAt', { n: i + 1, x: pct(p.x), y: pct(p.y) })}
        onkeydown={(e) => key(e, i)} {disabled}><Icon name="pin" size={30} /></button>
    {/each}
  </div>
  <p class="hint small">{ta('part.pinKeys')}</p>
  <div class="row">
    <button type="button" class="btn" onclick={addCentre} disabled={disabled || (maxPins > 1 && pins.length >= maxPins)}><Icon name="plus" />{ta('part.pinAdd')}</button>
    {#if pins.length}<button type="button" class="btn ghost" onclick={() => (pins = [])} {disabled}><Icon name="reset" />{ta('part.rankReset')}</button>{/if}
    <span class="count" aria-live="polite">{ta('part.pinsPlaced', { count: pins.length, max: maxPins })}</span>
  </div>
  <button class="btn primary xl" type="button" disabled={pins.length === 0 || busy || disabled} onclick={() => onsubmit({ pins })}>{busy ? ta('part.sending') : ta('part.submit')}</button>
</div>

<style>
  .pinput { display: grid; gap: 0.7rem; }
  .hint { color: var(--muted); margin: 0; font-size: 0.95rem; }
  .hint.small { font-size: 0.82rem; }
  .board { position: relative; border-radius: var(--radius); overflow: hidden; border: 2px solid var(--border); cursor: crosshair; touch-action: manipulation; user-select: none; -webkit-user-select: none; }
  .board img { display: block; width: 100%; height: auto; pointer-events: none; }
  .board.blank { aspect-ratio: 4 / 3; background: repeating-linear-gradient(0deg, var(--surface-2) 0 1px, transparent 1px 10%), repeating-linear-gradient(90deg, var(--surface-2) 0 1px, transparent 1px 10%), var(--surface); }
  .pin { position: absolute; width: 44px; height: 44px; margin: -40px 0 0 -22px; display: grid; place-items: end center; padding: 0; border: 0; background: none; color: var(--accent); cursor: pointer; filter: drop-shadow(0 2px 2px #0007); animation: drop 0.3s var(--ease); }
  .pin :global(svg) { fill: var(--accent); stroke: var(--surface); }
  .pin:focus-visible { box-shadow: var(--focus); border-radius: 50%; }
  .count { margin-left: auto; font-weight: 650; color: var(--muted); font-size: 0.9rem; }
  @keyframes drop { from { transform: translateY(-14px); opacity: 0; } }
</style>
