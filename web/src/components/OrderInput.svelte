<script lang="ts">
  import type { Answer, Slide } from '../lib/types';
  import { audienceT } from '../state/audience.svelte';
  import Icon from './Icon.svelte';
  const ta = audienceT();

  // Correct-order quiz: move items up and down with buttons (keyboard and
  // touch). The items arrive shuffled by the server; moves are announced.
  let { slide, previous, busy = false, disabled = false, onsubmit }: { slide: Slide; previous?: Answer; busy?: boolean; disabled?: boolean; onsubmit: (a: Answer) => void } = $props();

  const label = (id: string) => slide.options?.find((o) => o.id === id)?.label ?? '';
  // svelte-ignore state_referenced_locally
  let order = $state<string[]>(previous?.order?.length ? [...previous.order] : (slide.options ?? []).map((o) => o.id));
  let status = $state('');

  function moveItem(i: number, d: number) {
    const j = i + d;
    if (j < 0 || j >= order.length) return;
    const o = [...order];
    [o[i], o[j]] = [o[j], o[i]];
    order = o;
    status = ta('part.orderMoved', { item: label(o[j]), position: j + 1, total: o.length });
    // Keep focus on the moved item's matching button.
    requestAnimationFrame(() => document.getElementById(`ord-${slide.id}-${j}-${d < 0 ? 'up' : 'down'}`)?.focus());
  }
</script>

<div class="order">
  <p class="hint">{ta('part.orderHint')}</p>
  <ol>
    {#each order as id, i (id)}
      <li>
        <span class="n" aria-hidden="true">{i + 1}</span><span class="lbl">{label(id)}</span>
        <button id="ord-{slide.id}-{i}-up" class="btn sm icon ghost" type="button" aria-label={ta('part.rankMoveUp', { item: label(id) })} disabled={disabled || i === 0} onclick={() => moveItem(i, -1)}><Icon name="chevron-up" size={18} /></button>
        <button id="ord-{slide.id}-{i}-down" class="btn sm icon ghost" type="button" aria-label={ta('part.rankMoveDown', { item: label(id) })} disabled={disabled || i === order.length - 1} onclick={() => moveItem(i, 1)}><Icon name="chevron-down" size={18} /></button>
      </li>
    {/each}
  </ol>
  <p class="sr-only" aria-live="polite">{status}</p>
  <button class="btn primary xl" type="button" disabled={order.length === 0 || busy || disabled} onclick={() => onsubmit({ order: [...order] })}>{busy ? ta('part.sending') : ta('part.submit')}</button>
</div>

<style>
  .order { display: grid; gap: 0.6rem; }
  .hint { color: var(--muted); margin: 0; font-size: 0.95rem; }
  ol { list-style: none; padding: 0; margin: 0; display: grid; gap: 0.4rem; }
  li { display: flex; align-items: center; gap: 0.4rem; padding: 0.4rem 0.5rem 0.4rem 0.6rem; border-radius: var(--radius); background: var(--surface); border: 2px solid var(--border); font-weight: 650; }
  .n { width: 2rem; height: 2rem; border-radius: 50%; display: grid; place-items: center; background: var(--primary); color: var(--on-primary); font-weight: 800; flex: none; }
  .lbl { flex: 1; overflow-wrap: anywhere; }
</style>
