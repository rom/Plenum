<script lang="ts">
  import type { EntryView, TextTheme } from '../lib/types';
  import { themeViews } from '../lib/wordgroups';
  import { t } from '../state/i18n.svelte';

  let { themes, entries, samples = 2 }: { themes: TextTheme[] | undefined; entries: EntryView[] | undefined; samples?: number } = $props();

  const v = $derived(themeViews(themes, entries, samples));
  const hid = 'themes-' + Math.random().toString(36).slice(2, 9);
</script>

{#if v.themes.length}
  <section class="themes" aria-labelledby={hid}>
    <h3 id={hid}>{t('results.themes')}</h3>
    <p class="hint">{t('results.themesHint')}</p>
    <ul>
      {#each v.themes as th, i (th.label + i)}
        <li>
          <div class="row">
            <span class="label">{th.label}</span>
            {#if th.keywords.length}<span class="kw">{th.keywords.join(', ')}</span>{/if}
            <span class="spacer"></span>
            <span class="pill">{t('results.themeCount', { count: th.count })}</span>
          </div>
          {#if th.samples.length}
            <ul class="samples">{#each th.samples as s, j (j)}<li>{s}</li>{/each}</ul>
          {/if}
        </li>
      {/each}
    </ul>
    {#if v.other}<p class="muted">{t('results.themeOther', { count: v.other })}</p>{/if}
  </section>
{/if}

<style>
  .themes { margin: 1rem 0; }
  h3 { font-size: 1rem; margin: 0 0 0.2rem; }
  .hint { margin: 0 0 0.6rem; }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.5rem; }
  li { border: 1px solid var(--border); border-radius: var(--radius-sm); padding: 0.5rem 0.75rem; }
  .row { display: flex; gap: 0.5rem; align-items: baseline; flex-wrap: wrap; }
  .label { font-weight: 800; }
  .kw { color: var(--muted); font-size: 0.9rem; }
  .spacer { flex: 1; }
  .samples { margin-top: 0.35rem; gap: 0.2rem; }
  .samples li { border: 0; padding: 0 0 0 0.75rem; position: relative; font-size: 0.92rem; overflow-wrap: anywhere; }
  .samples li::before { content: '•'; position: absolute; left: 0; color: var(--muted); }
  .muted { margin: 0.5rem 0 0; }
</style>
