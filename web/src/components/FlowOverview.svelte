<script lang="ts">
  import type { Slide } from '../lib/types';
  import { flowOverview } from '../lib/branching';
  import { t } from '../state/i18n.svelte';

  // A readable overview of a self-paced survey's flow: every question with
  // its "if … go to …" rules and where participants go otherwise.
  let { slides, onselect }: { slides: Slide[]; onselect?: (index: number) => void } = $props();
  const tr = (k: string, v?: Record<string, string | number>) => t(k, v);
  const steps = $derived(flowOverview(slides, tr));
</script>

<details class="flow" open>
  <summary>{t('branch.flow')}</summary>
  {#if steps.length === 0}
    <p class="hint">{t('branch.flowEmpty')}</p>
  {:else}
    <ol class="steps">
      {#each steps as s (s.slide.id)}
        <li>
          <button class="slide-link" type="button" onclick={() => onselect?.(s.index)}>
            <span class="num">{s.index + 1}</span><span class="ell">{s.slide.title || t('editor.untitled')}</span>
          </button>
          {#if s.unreachable}<p class="warn">{t('branch.unreachable')}</p>{/if}
          {#if s.rules.length}
            <ul class="rules">
              {#each s.rules as r, k (k)}<li>{t('branch.flowRule', { condition: r.condition, target: r.target })}</li>{/each}
              <li class="muted">{t('branch.flowOtherwise', { target: s.then })}</li>
            </ul>
          {:else if s.slide.branching?.otherwise}
            <ul class="rules"><li>{t('branch.flowThen', { target: s.then })}</li></ul>
          {/if}
        </li>
      {/each}
    </ol>
  {/if}
</details>

<style>
  .flow { border: 1.5px solid var(--border); border-radius: var(--radius); padding: 0.5rem 0.7rem; margin: 0.4rem 0 1rem; min-width: 0; }
  summary { font-weight: 650; cursor: pointer; min-height: 44px; display: flex; align-items: center; }
  .steps { margin: 0.3rem 0 0; padding: 0; list-style: none; display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.4rem; }
  /* Long titles are truncated (the full title is in the button text) and rules wrap, so nothing widens the card. */
  .steps > li { min-width: 0; }
  .slide-link { display: flex; gap: 0.5rem; align-items: center; min-height: 44px; width: 100%; border: 0; background: var(--surface-2); border-radius: var(--radius-sm); padding: 0.3rem 0.6rem; font: inherit; color: var(--text); text-align: start; cursor: pointer; }
  .slide-link:hover { background: var(--surface-3); }
  .num { font-weight: 800; color: var(--muted); min-width: 1.4rem; }
  .ell { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .warn { margin: 0.2rem 0 0 2.2rem; color: var(--danger); font-weight: 650; font-size: 0.86rem; }
  .rules { margin: 0.25rem 0 0 2.2rem; padding: 0; font-size: 0.86rem; display: grid; gap: 0.15rem; overflow-wrap: anywhere; }
</style>
