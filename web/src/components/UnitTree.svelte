<script lang="ts">
  import { tick } from 'svelte';
  import type { Unit } from '../lib/types';
  import { buildTree, treeKey, visibleNodes, type UnitNode } from '../lib/org';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  // Organisational units as a WAI-ARIA tree view: one tab stop (roving
  // tabindex), arrow keys move and expand/collapse, Enter or Space selects.
  let { units, selected = $bindable(''), label }: { units: Unit[]; selected?: string; label: string } = $props();

  let expanded = $state(new Set<string>());
  let focusIdx = $state(0);
  let list: HTMLUListElement | undefined = $state();

  const tree = $derived(buildTree(units));
  const nodes = $derived(visibleNodes(tree, expanded));
  const pos = $derived.by(() => {
    const m = new Map<string, { size: number; pos: number }>();
    const walk = (ns: UnitNode<Unit>[]) =>
      ns.forEach((n, i) => {
        m.set(n.unit.id, { size: ns.length, pos: i + 1 });
        walk(n.children);
      });
    walk(tree);
    return m;
  });
  // Expand roots initially so the first level below them is visible.
  $effect(() => {
    if (expanded.size === 0 && tree.length) expanded = new Set(tree.map((n) => n.unit.id));
  });

  function toggle(id: string) {
    const next = new Set(expanded);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    expanded = next;
  }

  async function onKey(e: KeyboardEvent, i: number) {
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      selected = nodes[i].unit.id;
      return;
    }
    const mv = treeKey(nodes, i, e.key, expanded);
    if (!mv) return;
    e.preventDefault();
    if (mv.expand || mv.collapse) toggle((mv.expand ?? mv.collapse)!);
    focusIdx = mv.focus;
    await tick();
    list?.querySelectorAll<HTMLElement>('[role="treeitem"]')[focusIdx]?.focus();
  }
</script>

{#if nodes.length}
  <ul class="tree" role="tree" aria-label={label} bind:this={list}>
    {#each nodes as n, i (n.unit.id)}
      {@const p = pos.get(n.unit.id)}
      <li
        role="treeitem"
        aria-level={n.level}
        aria-setsize={p?.size}
        aria-posinset={p?.pos}
        aria-expanded={n.children.length ? expanded.has(n.unit.id) : undefined}
        aria-selected={selected === n.unit.id}
        tabindex={i === Math.min(focusIdx, nodes.length - 1) ? 0 : -1}
        style="--level: {n.level - 1}"
        onclick={() => { selected = n.unit.id; focusIdx = i; }}
        onkeydown={(e) => onKey(e, i)}
      >
        {#if n.children.length}
          <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
          <span class="twisty" aria-hidden="true" onclick={(e) => { e.stopPropagation(); toggle(n.unit.id); }}><Icon name={expanded.has(n.unit.id) ? 'chevron-down' : 'chevron-right'} size={16} /></span>
        {:else}<span class="twisty" aria-hidden="true"></span>{/if}
        <span class="name">{n.unit.name}</span>
        {#if n.unit.users}<small class="muted">{t('org.members', { count: n.unit.users })}</small>{/if}
      </li>
    {/each}
  </ul>
{:else}
  <p class="muted">{t('org.noUnits')}</p>
{/if}

<style>
  .tree { list-style: none; margin: 0; padding: 0.2rem; display: grid; gap: 2px; }
  .tree li { display: flex; align-items: center; gap: 0.35rem; min-height: 44px; padding: 0 0.6rem 0 calc(0.4rem + var(--level) * 1.25rem); border-radius: var(--radius-sm); cursor: pointer; }
  .tree li:hover { background: var(--primary-soft); }
  .tree li[aria-selected='true'] { background: var(--primary-soft); font-weight: 700; box-shadow: inset 3px 0 0 var(--primary); }
  .tree li:focus-visible { outline: 3px solid var(--focus, var(--primary)); outline-offset: -3px; }
  .twisty { display: inline-flex; width: 1.4rem; justify-content: center; }
  .name { flex: 1; overflow-wrap: anywhere; }
</style>
