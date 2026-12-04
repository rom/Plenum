<script lang="ts">
  // Search and filters over the content catalogue, shared by the catalogue
  // page and the editor's insert panel. Results are a list of items: with
  // `selectable` each has a checkbox (multi-select), and activating an item
  // calls `onopen` (preview or details). Items with versions in other
  // languages say so; with `preferLanguage` an item in another language
  // says when its version in that language will be inserted instead.
  import { untrack } from 'svelte';
  import { api } from '../lib/api';
  import type { CatalogueItem, CatalogueList } from '../lib/types';
  import { catalogueQuery, catalogueSorts, maxDifficulty, otherLanguages, pageSize, parseTags, versionFor, type CatalogueFilter } from '../lib/catalogue';
  import { languageNames, supported } from '../lib/i18n';
  import { errorText } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  let {
    kinds = ['question', 'slide', 'quiz', 'template'],
    usable = false,
    selectable = false,
    selected = $bindable([]),
    current = '',
    onopen,
    onstarter,
    list = $bindable(null),
    reload = 0,
    idPrefix = 'cat',
    initialLanguage = '',
    preferLanguage = '',
  }: {
    kinds?: string[];
    usable?: boolean;
    selectable?: boolean;
    selected?: string[];
    current?: string;
    onopen?: (it: CatalogueItem) => void;
    onstarter?: () => void;
    list?: CatalogueList | null;
    reload?: number;
    idPrefix?: string;
    /** The language filter to start with ("" for any). */
    initialLanguage?: string;
    /** The language whose versions are inserted ("" for none). */
    preferLanguage?: string;
  } = $props();

  let q = $state('');
  let kind = $state('');
  let slideType = $state('');
  let language = $state(untrack(() => initialLanguage));
  let difficulty = $state(0);
  let status = $state('');
  let scope = $state('');
  let tags = $state('');
  let mine = $state(false);
  let sort = $state('relevance');
  let offset = $state(0);
  let error = $state('');
  let loading = $state(false);
  let seq = 0;

  const filter = $derived<CatalogueFilter>({
    q, kind: kind || (kinds.length === 1 ? kinds[0] : ''), slideType, language, difficulty, status, scope, tags: parseTags(tags),
    owner: mine ? 'me' : '', sort: q.trim() || sort !== 'relevance' ? sort : 'recent', offset, limit: pageSize, usable,
  });

  async function load(f: CatalogueFilter) {
    const n = ++seq;
    loading = true;
    try {
      const r = await api.get<CatalogueList>('/api/v1/catalogue' + catalogueQuery(f));
      if (n !== seq) return;
      // The editor never lists what it cannot insert.
      if (kinds.length < 4 && !f.kind) r.items = r.items.filter((it) => kinds.includes(it.kind));
      list = r;
      error = '';
    } catch (e) {
      if (n === seq) error = errorText(e, t('common.error'));
    } finally {
      if (n === seq) loading = false;
    }
  }

  let timer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => {
    const f = filter;
    void reload;
    clearTimeout(timer);
    // untrack: reading list here would make every finished load start
    // the next one (a reload every 250 ms that never settles).
    timer = setTimeout(() => load(f), untrack(() => list) ? 250 : 0);
    return () => clearTimeout(timer);
  });

  // A new search starts at the first page.
  $effect(() => {
    void q, kind, slideType, language, difficulty, status, scope, tags, mine, sort;
    offset = 0;
  });

  // " (n)" after a filter value: how many visible items have it.
  function count(facet: 'kinds' | 'slide_types' | 'languages', v: string): string {
    const n = list?.facets?.[facet]?.[v];
    return n === undefined ? '' : ` (${n})`;
  }

  const filtered = $derived(!!(q.trim() || kind || slideType || language || difficulty || status || scope || tags.trim() || mine));

  function toggle(id: string) {
    selected = selected.includes(id) ? selected.filter((x) => x !== id) : [...selected, id];
  }

  const pages = $derived(list ? Math.max(1, Math.ceil(list.total / pageSize)) : 1);
  const page = $derived(Math.floor(offset / pageSize) + 1);
  const statusTone: Record<string, string> = { approved: 'ok', review: 'warn', draft: '', retired: 'off' };
  const langName = (l: string) => languageNames[l as 'en'] ?? l;
  const alsoIn = (it: CatalogueItem) => otherLanguages(it, supported).map(langName).join(', ');
</script>

<div class="browser">
  <div class="filters" role="search" aria-label={t('catalogue.search')}>
    <label class="search"><Icon name="search" size={18} /><span class="sr-only">{t('catalogue.search')}</span><input id="{idPrefix}-q" type="search" bind:value={q} placeholder={t('catalogue.searchHint')} maxlength="200" /></label>
    {#if kinds.length > 1}
      <label class="field"><span>{t('catalogue.kind')}</span>
        <select bind:value={kind}><option value="">{t('catalogue.any')}</option>{#each kinds as k (k)}<option value={k}>{t('catalogue.kind.' + k)}{count('kinds', k)}</option>{/each}</select>
      </label>
    {/if}
    <label class="field"><span>{t('catalogue.slideType')}</span>
      <select bind:value={slideType}><option value="">{t('catalogue.any')}</option>{#each list?.slide_types ?? [] as st (st)}<option value={st}>{t('type.' + st)}{count('slide_types', st)}</option>{/each}</select>
    </label>
    <label class="field"><span>{t('gallery.language')}</span>
      <select bind:value={language}><option value="">{t('catalogue.any')}</option>{#each list?.languages ?? [] as l (l)}<option value={l}>{languageNames[l as 'en'] ?? l}{count('languages', l)}</option>{/each}</select>
    </label>
    <label class="field"><span>{t('catalogue.difficulty')}</span>
      <select bind:value={difficulty}><option value={0}>{t('catalogue.any')}</option>{#each Array.from({ length: maxDifficulty }, (_, i) => i + 1) as d (d)}<option value={d}>{d}</option>{/each}</select>
    </label>
    {#if !usable}
      <label class="field"><span>{t('catalogue.status')}</span>
        <select bind:value={status}><option value="">{t('catalogue.any')}</option>{#each list?.statuses ?? [] as s (s)}<option value={s}>{t('catalogue.status.' + s)}</option>{/each}</select>
      </label>
    {/if}
    <label class="field"><span>{t('catalogue.scope')}</span>
      <select bind:value={scope}><option value="">{t('catalogue.any')}</option>{#each list?.scopes ?? [] as s (s)}<option value={s}>{t('catalogue.scope.' + s)}</option>{/each}</select>
    </label>
    <label class="field"><span>{t('catalogue.tags')}</span><input bind:value={tags} maxlength="200" placeholder={t('catalogue.tagsHint')} /></label>
    <label class="field"><span>{t('catalogue.sort')}</span>
      <select bind:value={sort}>{#each catalogueSorts as s (s)}<option value={s}>{t('catalogue.sort.' + s)}</option>{/each}</select>
    </label>
    <label class="check mine"><input type="checkbox" bind:checked={mine} />{t('catalogue.onlyMine')}</label>
  </div>

  {#if error}<p class="error-text" role="alert">{error}</p>{/if}
  <p class="count muted" aria-live="polite" aria-atomic="true">
    {#if list}{t('catalogue.found', { count: list.total })}{#if selectable && selected.length} · {t('catalogue.selected', { count: selected.length })}{/if}{/if}
    {#if loading}<span class="spinner sm" aria-hidden="true"></span>{/if}
  </p>
  {#if list}
    <ul class="results">
      {#each list.items as it (it.id)}
        <li class="item" class:current={current === it.id}>
          {#if selectable}
            <input type="checkbox" id="{idPrefix}-sel-{it.id}" checked={selected.includes(it.id)} disabled={!it.can_use} onchange={() => toggle(it.id)} aria-label={t('catalogue.select', { title: it.title })} />
          {/if}
          <button class="open" type="button" aria-current={current === it.id ? 'true' : undefined} onclick={() => onopen?.(it)}>
            <strong class="ttl">{it.title}</strong>
            <span class="meta">
              <span class="pill">{t('catalogue.kind.' + it.kind)}</span>
              {#if it.slide_type && it.kind === 'question'}<span>{t('type.' + it.slide_type)}</span>{/if}
              {#if it.kind !== 'question' && it.slides > 1}<span>{t('dash.slides', { count: it.slides })}</span>{/if}
              <span class="pill {statusTone[it.status]}">{t('catalogue.status.' + it.status)}{#if it.approved_version && it.status !== 'approved'} · v{it.approved_version} {t('catalogue.status.approved').toLowerCase()}{/if}</span>
              <span>{t('catalogue.scope.' + it.scope)}</span>
              {#if it.difficulty}<span>{t('catalogue.difficultyN', { n: it.difficulty })}</span>{/if}
              {#if it.language}<span>{languageNames[it.language as 'en'] ?? it.language}</span>{/if}
              <span>{t('catalogue.usedN', { count: it.uses })}</span>
            </span>
            {#if it.translations?.length}
              <span class="langs">
                {t('catalogue.alsoIn', { langs: alsoIn(it) })}
                {#if preferLanguage && versionFor(it, preferLanguage) !== it.id}<span class="pill ok">{t('catalogue.insertsVersion', { lang: langName(preferLanguage) })}</span>{/if}
              </span>
            {/if}
            {#if it.tags.length}<span class="tags">{#each it.tags as tg (tg)}<span class="tag">#{tg}</span>{/each}</span>{/if}
          </button>
        </li>
      {:else}
        <li class="muted empty">
          {#if filtered}
            {t('catalogue.emptyFiltered')}
          {:else}
            <p>{t('catalogue.emptyAll')}</p>
            {#if list.can.starter && onstarter}<button class="btn sm primary" type="button" onclick={onstarter}>{t('catalogue.addStarter')}</button>{/if}
          {/if}
        </li>
      {/each}
    </ul>
    {#if pages > 1}
      <nav class="pager" aria-label={t('catalogue.pages')}>
        <button class="btn sm" type="button" disabled={offset === 0} onclick={() => (offset = Math.max(0, offset - pageSize))}>{t('catalogue.prev')}</button>
        <span>{t('catalogue.page', { n: page, total: pages })}</span>
        <button class="btn sm" type="button" disabled={page >= pages} onclick={() => (offset += pageSize)}>{t('catalogue.next')}</button>
      </nav>
    {/if}
  {:else if !error}
    <div class="center"><span class="spinner"></span></div>
  {/if}
</div>

<style>
  .browser { display: grid; gap: 0.6rem; min-width: 0; }
  .filters { display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: 0.5rem 0.6rem; align-items: end; }
  .filters .field { margin: 0; font-size: 0.85rem; }
  .filters .field select, .filters .field input { min-height: 38px; }
  .search { grid-column: 1 / -1; display: flex; align-items: center; gap: 0.5rem; padding: 0 0.8rem; border: 1.5px solid var(--border); border-radius: 999px; background: var(--surface); color: var(--muted); }
  .search:focus-within { border-color: var(--primary); }
  .search input { border: 0; background: none; min-height: 42px; padding: 0; box-shadow: none; width: 100%; color: var(--text); }
  .mine { align-self: center; }
  .count { margin: 0; font-size: 0.85rem; display: flex; gap: 0.5rem; align-items: center; min-height: 1.4em; }
  .results { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.4rem; }
  .item { display: flex; gap: 0.6rem; align-items: flex-start; padding: 0.5rem 0.6rem; border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--surface); }
  .item.current { border-color: var(--primary); box-shadow: 0 0 0 1px var(--primary); }
  .item input[type='checkbox'] { margin-top: 0.3rem; width: 1.15rem; height: 1.15rem; flex: none; }
  .open { flex: 1; min-width: 0; display: grid; gap: 0.25rem; text-align: start; background: none; border: 0; padding: 0; color: var(--text); font: inherit; cursor: pointer; }
  .open:hover .ttl { text-decoration: underline; }
  .ttl { overflow-wrap: anywhere; }
  .meta { display: flex; flex-wrap: wrap; gap: 0.2rem 0.6rem; align-items: center; font-size: 0.8rem; color: var(--muted); }
  .pill.warn { background: color-mix(in srgb, var(--warning, #b45309) 12%, var(--surface)); }
  .pill.off { opacity: 0.85; text-decoration: line-through; }
  .langs { display: flex; flex-wrap: wrap; gap: 0.2rem 0.6rem; align-items: center; font-size: 0.8rem; color: var(--muted); }
  .tags { display: flex; flex-wrap: wrap; gap: 0.3rem; font-size: 0.78rem; color: var(--muted); }
  .empty { padding: 1rem 0; }
  .pager { display: flex; align-items: center; gap: 0.6rem; justify-content: center; }
</style>
