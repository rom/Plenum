<script lang="ts">
  import type { WordCount } from '../lib/types';
  import { mergedGroups } from '../lib/wordgroups';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  let {
    words,
    enabled,
    unmerged = [],
    act,
  }: {
    words: WordCount[] | undefined;
    enabled: boolean;
    unmerged?: string[];
    act: (action: string, extra?: Record<string, unknown>) => unknown;
  } = $props();

  const groups = $derived(mergedGroups(words));
</script>

<div class="merge">
  <label class="check"><input type="checkbox" checked={enabled} onchange={(e) => act('merge_words', { status: (e.currentTarget as HTMLInputElement).checked ? 'on' : 'off' })} />{t('present.mergeWords')}</label>
  {#if enabled}
    <p class="hint">{t('present.mergeHint')}</p>
    <h3>{t('present.mergedWords')}</h3>
    {#if groups.length === 0}
      <p class="muted">{t('present.noMerges')}</p>
    {:else}
      <ul class="groups">
        {#each groups as g (g.text)}
          <li>
            <span class="word">{g.text} <span class="muted">{g.count}</span></span>
            <span aria-hidden="true" class="muted">←</span>
            {#each g.others as o (o.text)}
              <button type="button" class="chip" aria-label={t('present.keepSeparate', { word: o.text })} title={t('present.keepSeparate', { word: o.text })} onclick={() => act('split_word', { word: o.text })}>
                {o.text} <span class="muted">{o.count}</span> <Icon name="x" size={14} />
              </button>
            {/each}
          </li>
        {/each}
      </ul>
    {/if}
    {#if unmerged.length}
      <h3>{t('present.keptSeparate')}</h3>
      <div class="kept">
        {#each unmerged as w (w)}
          <button type="button" class="chip on" aria-label={t('present.mergeAgain', { word: w })} title={t('present.mergeAgain', { word: w })} onclick={() => act('join_word', { word: w })}>
            {w} <Icon name="reset" size={14} />
          </button>
        {/each}
      </div>
    {/if}
  {/if}
</div>

<style>
  .merge { border-top: 1px solid var(--border); margin-top: 0.75rem; padding-top: 0.75rem; }
  .check { min-height: 44px; display: flex; align-items: center; gap: 0.5rem; font-weight: 700; }
  h3 { font-size: 0.95rem; margin: 0.75rem 0 0.4rem; }
  .hint { margin: 0.25rem 0; }
  .groups { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.4rem; }
  .groups li, .kept { display: flex; flex-wrap: wrap; align-items: center; gap: 0.35rem; }
  .word { font-weight: 800; }
  .chip {
    min-height: 44px; min-width: 44px; padding: 0.3rem 0.7rem; border-radius: 999px; border: 1px solid var(--border);
    background: var(--surface); color: inherit; font: inherit; display: inline-flex; align-items: center; gap: 0.3rem; cursor: pointer;
  }
  .chip:hover { border-color: var(--primary); }
  .chip:focus-visible { outline: 3px solid var(--primary); outline-offset: 2px; }
  .chip.on { background: var(--surface-3); }
</style>
