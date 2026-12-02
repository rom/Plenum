<script lang="ts">
  import { flip } from 'svelte/animate';
  import { untrack } from 'svelte';
  import Icon from '../Icon.svelte';
  import { t } from '../../lib/i18n.svelte';
  let { items, busy = false, onsubmit }: { items: { id: string; label: string }[]; busy?: boolean; onsubmit: (p: any) => void } = $props();
  let order = $state(untrack(() => items.map((i) => i.id)));
  let live = $state('');
  const byId = $derived(Object.fromEntries(items.map((i) => [i.id, i])));
  function move(i: number, d: number) {
    const j = i + d;
    if (j < 0 || j >= order.length) return;
    const next = [...order];
    [next[i], next[j]] = [next[j], next[i]];
    order = next;
    live = `${byId[next[j]].label}: ${j + 1}`;
  }
  // Drag & drop (pointer) in addition to keyboard/button reordering.
  let dragging: number | null = $state(null);
  function onDrop(i: number) {
    if (dragging === null || dragging === i) return;
    const next = [...order];
    const [x] = next.splice(dragging, 1);
    next.splice(i, 0, x);
    order = next;
    dragging = null;
  }
</script>

<p class="hint">{t('aud.rank_hint')}</p>
<ol class="rank">
  {#each order as id, i (id)}
    <li animate:flip={{ duration: 250 }} draggable="true" ondragstart={() => (dragging = i)} ondragover={(e) => e.preventDefault()} ondrop={() => onDrop(i)} class:drag={dragging === i}>
      <span class="pos">{i + 1}</span>
      <span class="lab">{byId[id]?.label}</span>
      <button class="btn icon sm" aria-label="{t('editor.move_up')}: {byId[id]?.label}" disabled={i === 0 || busy} onclick={() => move(i, -1)}><Icon name="chevron-up" /></button>
      <button class="btn icon sm" aria-label="{t('editor.move_down')}: {byId[id]?.label}" disabled={i === order.length - 1 || busy} onclick={() => move(i, 1)}><Icon name="chevron-down" /></button>
    </li>
  {/each}
</ol>
<p class="sr-only" aria-live="polite">{live}</p>
<button class="btn primary lg submit" disabled={busy} onclick={() => onsubmit({ order })}>{busy ? t('aud.sending') : t('aud.submit')}</button>

<style>
  .hint { margin: 0 0 10px; color: var(--p-muted); font-size: 14px; }
  .rank { list-style: none; padding: 0; margin: 0; display: flex; flex-direction: column; gap: 8px; }
  li {
    display: flex; align-items: center; gap: 10px; padding: 8px 8px 8px 12px; border-radius: 14px;
    border: 2px solid var(--p-line); background: var(--p-card); cursor: grab;
  }
  li.drag { opacity: 0.5; }
  .pos { width: 30px; height: 30px; border-radius: 50%; display: grid; place-items: center; background: var(--t-primary); color: var(--t-on-primary); font-weight: 800; flex: none; }
  .lab { flex: 1; font-weight: 600; }
  .submit { width: 100%; margin-top: 16px; }
</style>
