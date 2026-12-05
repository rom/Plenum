<script lang="ts">
  import { ask } from '../state/ask.svelte';
  // The templates dialog: the built-in templates and the organisation's
  // gallery in one list, with search, filters (purpose, content, length,
  // language, audience, source) and sorting. Filtering happens here, on the
  // facets the server derives from each template's slides; nothing is
  // remembered once the dialog closes. Administrators can feature and
  // unpublish organisation templates; publishers can unpublish their own.
  import { onMount } from 'svelte';
  import { api } from '../lib/api';
  import type { GalleryList, Presentation, Template } from '../lib/types';
  import { templateCategories } from '../lib/gallery';
  import { languageNames, supported } from '../lib/i18n';
  import { fontById } from '../lib/fonts';
  import {
    activeFilters,
    audienceFlags,
    contentGroups,
    contentOf,
    emptyFilters,
    filterCards,
    fromBuiltin,
    fromGallery,
    lengthBuckets,
    lengthOf,
    present,
    sortOrders,
    toggle,
    type TemplateCard,
    type TemplateFilters,
    type TemplateSource,
  } from '../lib/templatefilter';
  import { errorText, navigate, toast } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import { decorationOf } from '../state/themes.svelte';
  import Icon from './Icon.svelte';

  let { builtins, busy = false, oncreate }: { builtins: Template[]; busy?: boolean; oncreate: (id: string) => void } = $props();

  let f = $state<TemplateFilters>(emptyFilters());
  let gallery = $state<GalleryList | null>(null);
  let error = $state('');
  let using = $state(false);
  let filtersOpen = $state(false);

  async function load() {
    try {
      gallery = await api.get<GalleryList>('/api/v1/gallery');
      error = '';
    } catch (e) {
      error = errorText(e, t('common.error'));
    }
  }
  onMount(() => {
    // Wide screens show the filters straight away; phones keep them folded.
    filtersOpen = typeof matchMedia === 'function' && matchMedia('(min-width: 900px)').matches;
    load();
  });

  const cards = $derived<TemplateCard[]>([...builtins.map(fromBuiltin), ...(gallery?.templates ?? []).map(fromGallery)]);
  const labels = { category: (c: string) => t('gallery.cat.' + c), type: (x: string) => t('type.' + x), language: (l: string) => languageNames[l as 'en'] ?? l };
  const shown = $derived(filterCards(cards, f, labels, lang()));
  const active = $derived(activeFilters(f));
  const source = $derived<TemplateSource | ''>(f.sources.length === 1 ? f.sources[0] : '');
  const cats = $derived(present(templateCategories, cards, (c) => [c.category]));
  const contents = $derived(present(Object.keys(contentGroups), cards, (c) => contentOf(c.facets.types)));
  const langs = $derived(present(supported, cards, (c) => [c.language]));
  const lengths = $derived(present(lengthBuckets, cards, (c) => [lengthOf(c.facets.minutes)]));
  const audience = $derived(present(audienceFlags, cards, (c) => audienceFlags.filter((a) => c.facets[a])));
  const loading = $derived(!builtins.length && gallery === null && !error);

  function setSource(s: TemplateSource | '') {
    f.sources = s ? [s] : [];
  }
  function clearAll() {
    f = { ...emptyFilters(), sort: f.sort };
  }

  async function use(c: TemplateCard) {
    if (c.source === 'builtin') {
      oncreate(c.id);
      return;
    }
    using = true;
    try {
      const p = await api.post<Presentation>('/api/v1/gallery/' + c.id + '/use', {});
      navigate('/edit/' + p.id);
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    } finally {
      using = false;
    }
  }

  async function feature(c: TemplateCard) {
    try {
      await api.put('/api/v1/gallery/' + c.id, { featured: !c.featured });
      await load();
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }

  async function unpublish(c: TemplateCard) {
    if (!(await ask(t('gallery.unpublishConfirm', { title: c.title }), { danger: true, confirm: t('gallery.unpublish') }))) return;
    try {
      await api.del('/api/v1/gallery/' + c.id);
      toast(t('gallery.unpublished'));
      await load();
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }
</script>

{#snippet chips(name: string, all: readonly string[], chosen: string[], label: (x: string) => string, set: (v: string[]) => void)}
  {#if all.length}
    <fieldset class="facet">
      <legend>{t('tplf.legend.' + name)}</legend>
      <div class="chips">
        {#each all as x (x)}
          <button type="button" class="chip" aria-pressed={chosen.includes(x)} onclick={() => set(toggle(chosen, x))}>{#if chosen.includes(x)}<Icon name="check" size={14} />{/if}{label(x)}</button>
        {/each}
      </div>
    </fieldset>
  {/if}
{/snippet}

<div class="top">
  <div class="seg src" role="group" aria-label={t('gallery.source')}>
    <button type="button" class="btn sm" class:on={source === ''} aria-pressed={source === ''} onclick={() => setSource('')}>{t('tplf.allSources')}</button>
    <button type="button" class="btn sm" class:on={source === 'builtin'} aria-pressed={source === 'builtin'} onclick={() => setSource('builtin')}>{t('gallery.builtIn')}</button>
    <button type="button" class="btn sm" class:on={source === 'org'} aria-pressed={source === 'org'} onclick={() => setSource('org')}><Icon name="users" size={16} />{t('gallery.org')}</button>
  </div>
  <label class="search"><Icon name="search" size={18} /><span class="sr-only">{t('dash.searchTemplates')}</span><input type="search" bind:value={f.query} placeholder={t('dash.searchTemplates')} maxlength="100" /></label>
  <label class="field sort"><span>{t('tplf.sort')}</span>
    <select bind:value={f.sort}>{#each sortOrders as s (s)}<option value={s}>{t('tplf.sort.' + s)}</option>{/each}</select>
  </label>
</div>

<details class="filters" bind:open={filtersOpen}>
  <summary><Icon name="sliders" size={16} />{t('tplf.filters')}{#if active}<span class="pill">{active}</span><span class="sr-only">{t('tplf.activeCount', { count: active })}</span>{/if}</summary>
  <div class="fgrid">
    {@render chips('purpose', cats, f.categories, (c) => t('gallery.cat.' + c), (v) => (f.categories = v))}
    {@render chips('content', contents, f.content, (c) => t('tplf.content.' + c), (v) => (f.content = v))}
    {@render chips('length', lengths, f.lengths, (c) => t('tplf.length.' + c), (v) => (f.lengths = v as typeof f.lengths))}
    {@render chips('language', langs, f.languages, (c) => languageNames[c as 'en'] ?? c, (v) => (f.languages = v))}
    {@render chips('audience', audience, f.audience, (c) => t('tplf.audience.' + c), (v) => (f.audience = v as typeof f.audience))}
  </div>
</details>

<div class="resbar">
  <p role="status" class="count">{loading ? '' : t('tplf.count', { count: shown.length })}</p>
  {#if active || f.query}<button type="button" class="btn sm ghost" onclick={clearAll}><Icon name="x" size={14} />{t('tplf.clear')}</button>{/if}
  <a class="catlink" href="/catalogue"><Icon name="folder" size={16} />{t('catalogue.browseTemplates')}</a>
</div>
{#if error}<p class="error-text" role="alert">{error}</p>{/if}

{#if loading}
  <div class="center"><span class="spinner"></span></div>
{:else}
  <ul class="templates">
    {#each shown as c (c.key)}
      {@const types = c.facets.types.filter((x) => x !== 'content' && x !== 'leaderboard')}
      <li class="item">
        <button class="tpl" onclick={() => use(c)} disabled={busy || using}>
          <span class="tthumb stage" data-theme={c.theme} data-font={c.font} data-decoration={decorationOf(c.theme)}><span>{c.preview}</span></span>
          <strong>{#if c.featured}<span class="pill feat"><Icon name="sparkles" size={12} />{t('gallery.featured')}</span> {/if}{c.title}</strong>
          {#if c.description}<span class="desc">{c.description}</span>{/if}
          <small class="muted">{t('gallery.cat.' + c.category)} · {languageNames[c.language as 'en'] ?? c.language} · {t('dash.slides', { count: c.facets.slides })} · {t('tplf.minutes', { count: c.facets.minutes })}</small>
          {#if types.length}<span class="types">{types.slice(0, 4).map((x) => t('type.' + x)).join(' · ')}</span>{/if}
          <small class="muted">{c.source === 'org' ? t('gallery.by', { name: c.publisher || t('collab.someone') }) : t('gallery.builtIn')} · {fontById(c.font).name}</small>
        </button>
        {#if c.source === 'org' && gallery && (gallery.can_manage || (c.mine && gallery.can_publish))}
          <div class="manage">
            {#if gallery.can_manage}<button class="btn sm ghost" aria-pressed={c.featured} onclick={() => feature(c)}><Icon name="sparkles" size={14} />{c.featured ? t('gallery.unfeature') : t('gallery.feature')}<span class="sr-only">: {c.title}</span></button>{/if}
            <button class="btn sm ghost" onclick={() => unpublish(c)}><Icon name="trash" size={14} />{t('gallery.unpublish')}<span class="sr-only">: {c.title}</span></button>
          </div>
        {/if}
      </li>
    {:else}
      <li class="muted">{source === 'org' && !f.query && !active && !gallery?.templates.length ? t('gallery.empty') : t('dash.noTemplates')}</li>
    {/each}
  </ul>
{/if}

<style>
  .top { display: grid; grid-template-columns: auto 1fr auto; gap: 0.6rem; align-items: end; margin-bottom: 0.6rem; }
  .src { display: inline-flex; gap: 0.3rem; flex-wrap: wrap; }
  .sort { margin: 0; }
  .sort span { font-size: 0.8rem; }
  .search { display: flex; align-items: center; gap: 0.5rem; padding: 0 0.8rem; border: 1.5px solid var(--border); border-radius: 999px; background: var(--surface); color: var(--muted); }
  .search:focus-within { border-color: var(--primary); }
  .search input { border: 0; background: none; min-height: 42px; padding: 0; box-shadow: none; width: 100%; }
  .filters { border: 1px solid var(--border); border-radius: var(--radius); padding: 0.4rem 0.8rem; margin-bottom: 0.6rem; background: var(--surface); }
  .filters summary { cursor: pointer; font-weight: 650; display: flex; align-items: center; gap: 0.4rem; min-height: 32px; }
  .fgrid { display: grid; grid-template-columns: repeat(auto-fill, minmax(240px, 1fr)); gap: 0.6rem 1rem; padding: 0.4rem 0 0.4rem; }
  .facet { border: 0; padding: 0; margin: 0; min-width: 0; }
  .facet legend { font-weight: 650; font-size: 0.85rem; margin-bottom: 0.25rem; padding: 0; }
  .chips { display: flex; flex-wrap: wrap; gap: 0.3rem; }
  .chip { display: inline-flex; align-items: center; gap: 0.2rem; min-height: 28px; padding: 0.15rem 0.65rem; border-radius: 999px; border: 1.5px solid var(--border); background: var(--surface); color: var(--text); font: inherit; font-size: 0.85rem; cursor: pointer; }
  .chip:hover { border-color: var(--primary); }
  .chip[aria-pressed='true'] { background: var(--primary); border-color: var(--primary); color: var(--on-primary); }
  .resbar { display: flex; align-items: center; gap: 0.6rem; flex-wrap: wrap; margin-bottom: 0.8rem; }
  .count { margin: 0; font-weight: 650; min-height: 1.2em; }
  .catlink { margin-inline-start: auto; display: inline-flex; gap: 0.3rem; align-items: center; font-size: 0.9rem; }
  .templates { list-style: none; padding: 0; margin: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); gap: 0.8rem; }
  .item { display: grid; gap: 0.3rem; align-content: start; }
  .tpl { width: 100%; display: grid; gap: 0.3rem; text-align: start; padding: 0.6rem; border-radius: var(--radius); border: 1px solid var(--border); background: var(--surface); color: var(--text); font: inherit; cursor: pointer; }
  .tpl:hover { border-color: var(--primary); }
  .tthumb { aspect-ratio: 16 / 9; border-radius: var(--radius-sm); display: grid; place-items: center; padding: 0.6rem; text-align: center; font-weight: 800; font-size: 1rem; line-height: 1.2; overflow: hidden; }
  .desc { font-size: 0.85rem; overflow-wrap: anywhere; display: -webkit-box; -webkit-line-clamp: 3; line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; }
  .types { font-size: 0.78rem; color: var(--muted); }
  .feat { display: inline-flex; align-items: center; gap: 0.2rem; font-size: 0.72rem; }
  .manage { display: flex; gap: 0.2rem; flex-wrap: wrap; }
  @media (max-width: 720px) {
    .top { grid-template-columns: 1fr; }
    .catlink { margin-inline-start: 0; }
  }
</style>
