<script lang="ts">
  // The searchable FAQ: live filtering by text and by category; the number
  // of results is announced politely.
  import Markdown from './Markdown.svelte';
  import { searchFaq, type Faq } from '../lib/help';
  import type { DocId } from '../lib/markdown';
  import { t } from '../state/i18n.svelte';
  import { tick } from 'svelte';

  let { faq, anchor = '', ondoc }: { faq: Faq; anchor?: string; ondoc: (doc: DocId | null, anchor: string) => void } = $props();

  let query = $state('');
  let category = $state('');
  let opened: Record<string, boolean> = $state({});
  const results = $derived(searchFaq(faq.entries, query, category));
  const catTitle = $derived(Object.fromEntries(faq.categories.map((c) => [c.id, c.title])));
  // Grouped by category when not searching, a flat list of matches otherwise.
  const grouped = $derived(!query.trim());
  const groups = $derived(faq.categories.map((c) => ({ ...c, entries: results.filter((e) => e.category === c.id) })).filter((g) => g.entries.length));

  // The announcement waits for a pause in typing, so it is read once.
  let announced = $state('');
  let timer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => {
    const msg = results.length ? t('help.faq.count', { count: results.length }) : t('help.faq.none');
    clearTimeout(timer);
    timer = setTimeout(() => (announced = msg), 500);
    return () => clearTimeout(timer);
  });

  // A link to a question (FAQ.md#id) opens it.
  $effect(() => {
    const a = anchor;
    if (!a || !faq.entries.some((e) => e.id === a)) return;
    query = '';
    category = '';
    opened[a] = true;
    tick().then(() => {
      const el = document.getElementById('help-faq-' + a);
      el?.scrollIntoView({ block: 'start' });
      el?.querySelector('summary')?.focus();
    });
  });
</script>

<div class="faq">
  {#if faq.intro.length}<Markdown blocks={faq.intro} prefix="help-faq-intro-" {ondoc} />{/if}
  <div class="filters" role="search">
    <label class="field">
      <span>{t('help.faq.search')}</span>
      <input type="search" bind:value={query} aria-describedby="help-faq-count" autocomplete="off" spellcheck="false" />
    </label>
    <label class="field">
      <span>{t('help.faq.category')}</span>
      <select bind:value={category}>
        <option value="">{t('help.faq.all')}</option>
        {#each faq.categories as c (c.id)}<option value={c.id}>{c.title}</option>{/each}
      </select>
    </label>
  </div>
  <p id="help-faq-count" class="count">{results.length ? t('help.faq.count', { count: results.length }) : t('help.faq.none')}</p>
  <div class="sr-only" role="status" aria-live="polite">{announced}</div>

  {#snippet entry(e: (typeof results)[number], showCat: boolean)}
    <details id={'help-faq-' + e.id} bind:open={opened[e.id]}>
      <summary><span class="q">{e.q}</span>{#if showCat}<span class="cat">{catTitle[e.category]}</span>{/if}</summary>
      <div class="a"><Markdown blocks={e.a} prefix={'help-faq-' + e.id + '-'} shift={3} {ondoc} /></div>
    </details>
  {/snippet}

  {#if !results.length}
    <p class="none">{t('help.faq.noneHint')}</p>
    {#if query || category}<button class="btn" type="button" onclick={() => ((query = ''), (category = ''))}>{t('help.faq.clear')}</button>{/if}
  {:else if grouped}
    {#each groups as g (g.id)}
      <section aria-labelledby={'help-faqcat-' + g.id}>
        <h3 id={'help-faqcat-' + g.id}>{g.title}</h3>
        {#each g.entries as e (e.id)}{@render entry(e, false)}{/each}
      </section>
    {/each}
  {:else}
    <h3 class="sr-only">{t('help.faq.results')}</h3>
    {#each results as e (e.id)}{@render entry(e, true)}{/each}
  {/if}
</div>

<style>
  .filters { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 1fr); gap: 0.8rem; align-items: end; margin-top: 0.6rem; }
  .filters .field { margin: 0; }
  .count { color: var(--muted); margin: 0.6rem 0; }
  h3 { font-size: 1.1rem; margin: 1.2rem 0 0.4rem; }
  details { border: 1px solid var(--border); border-radius: var(--radius-sm); margin: 0.4rem 0; background: var(--surface); }
  summary { cursor: pointer; padding: 0.6rem 0.8rem; min-height: 24px; display: flex; flex-wrap: wrap; gap: 0.3rem 0.8rem; align-items: baseline; font-weight: 650; }
  summary .cat { font-weight: 500; font-size: 0.85rem; color: var(--muted); }
  details[open] summary { border-bottom: 1px solid var(--border); }
  .a { padding: 0 0.9rem 0.3rem; }
  .none { margin: 1rem 0 0.6rem; }
  @media (max-width: 560px) {
    .filters { grid-template-columns: 1fr; }
  }
</style>
