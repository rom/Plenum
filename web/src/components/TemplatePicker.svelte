<script lang="ts">
  import { ask } from '../state/ask.svelte';
  // The template picker's sources: the built-in templates (rendered by the
  // caller as `children`) and the organisation's gallery, with search and
  // filters by category and language. Administrators can feature and
  // unpublish templates; publishers can unpublish their own.
  import type { Snippet } from 'svelte';
  import { api } from '../lib/api';
  import type { GalleryList, GalleryTemplate, Presentation } from '../lib/types';
  import { galleryQuery, templateCategories } from '../lib/gallery';
  import { languageNames, supported } from '../lib/i18n';
  import { fontById } from '../lib/fonts';
  import { errorText, navigate, toast } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import { decorationOf } from '../state/themes.svelte';
  import Icon from './Icon.svelte';

  let { children }: { children: Snippet } = $props();

  let tab = $state<'builtin' | 'org'>('builtin');
  let query = $state('');
  let category = $state('');
  let language = $state('');
  let data = $state<GalleryList | null>(null);
  let error = $state('');
  let busy = $state(false);
  let seq = 0;

  async function load() {
    const n = ++seq;
    try {
      const r = await api.get<GalleryList>('/api/v1/gallery' + galleryQuery({ query, category, language }));
      if (n === seq) {
        data = r;
        error = '';
      }
    } catch (e) {
      if (n === seq) error = errorText(e, t('common.error'));
    }
  }

  let timer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => {
    if (tab !== 'org') return;
    void query;
    void category;
    void language;
    clearTimeout(timer);
    timer = setTimeout(load, data ? 250 : 0);
    return () => clearTimeout(timer);
  });

  async function use(tp: GalleryTemplate) {
    busy = true;
    try {
      const p = await api.post<Presentation>('/api/v1/gallery/' + tp.id + '/use', {});
      navigate('/edit/' + p.id);
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    } finally {
      busy = false;
    }
  }

  async function feature(tp: GalleryTemplate) {
    try {
      await api.put('/api/v1/gallery/' + tp.id, { featured: !tp.featured });
      await load();
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }

  async function unpublish(tp: GalleryTemplate) {
    if (!(await ask(t('gallery.unpublishConfirm', { title: tp.title }), { danger: true, confirm: t('gallery.unpublish') }))) return;
    try {
      await api.del('/api/v1/gallery/' + tp.id);
      toast(t('gallery.unpublished'));
      await load();
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }
</script>

<div class="seg src" role="group" aria-label={t('gallery.source')}>
  <button class="btn sm" class:on={tab === 'builtin'} aria-pressed={tab === 'builtin'} onclick={() => (tab = 'builtin')}>{t('gallery.builtIn')}</button>
  <button class="btn sm" class:on={tab === 'org'} aria-pressed={tab === 'org'} onclick={() => (tab = 'org')}><Icon name="users" size={16} />{t('gallery.org')}</button>
</div>

{#if tab === 'builtin'}
  {@render children()}
{:else}
  <div class="filters">
    <label class="search"><Icon name="search" size={18} /><span class="sr-only">{t('dash.searchTemplates')}</span><input type="search" bind:value={query} placeholder={t('dash.searchTemplates')} maxlength="100" /></label>
    <label class="field"><span class="sr-only">{t('gallery.category')}</span>
      <select bind:value={category}>
        <option value="">{t('gallery.allCategories')}</option>
        {#each templateCategories as c (c)}<option value={c}>{t('gallery.cat.' + c)}</option>{/each}
      </select>
    </label>
    <label class="field"><span class="sr-only">{t('gallery.language')}</span>
      <select bind:value={language}>
        <option value="">{t('gallery.allLanguages')}</option>
        {#each supported as l (l)}<option value={l}>{languageNames[l]}</option>{/each}
      </select>
    </label>
  </div>
  <p class="catlink"><a href="/catalogue"><Icon name="folder" size={16} />{t('catalogue.browseTemplates')}</a></p>
  {#if error}<p class="error-text" role="alert">{error}</p>{/if}
  {#if data === null && !error}
    <div class="center"><span class="spinner"></span></div>
  {:else if data}
    <ul class="templates" aria-live="polite">
      {#each data.templates as tp (tp.id)}
        <li class="item">
          <button class="tpl" onclick={() => use(tp)} disabled={busy}>
            <span class="tthumb stage" data-theme={tp.theme} data-font={tp.font} data-decoration={decorationOf(tp.theme)}><span>{tp.first_slide || tp.title}</span></span>
            <strong>{#if tp.featured}<span class="pill feat"><Icon name="sparkles" size={12} />{t('gallery.featured')}</span> {/if}{tp.title}</strong>
            {#if tp.description}<span class="desc">{tp.description}</span>{/if}
            <small class="muted">{t('gallery.cat.' + tp.category)} · {languageNames[tp.language as 'en'] ?? tp.language} · {t('dash.slides', { count: tp.slides })} · {fontById(tp.font).name}</small>
            <small class="muted">{t('gallery.by', { name: tp.publisher_name || t('collab.someone') })}</small>
          </button>
          {#if data.can_manage || (tp.mine && data.can_publish)}
            <div class="manage">
              {#if data.can_manage}<button class="btn sm ghost" aria-pressed={tp.featured} onclick={() => feature(tp)}><Icon name="sparkles" size={14} />{tp.featured ? t('gallery.unfeature') : t('gallery.feature')}<span class="sr-only">: {tp.title}</span></button>{/if}
              <button class="btn sm ghost" onclick={() => unpublish(tp)}><Icon name="trash" size={14} />{t('gallery.unpublish')}<span class="sr-only">: {tp.title}</span></button>
            </div>
          {/if}
        </li>
      {:else}
        <li class="muted">{query || category || language ? t('dash.noTemplates') : t('gallery.empty')}</li>
      {/each}
    </ul>
  {/if}
{/if}

<style>
  .src { margin-bottom: 0.8rem; display: inline-flex; gap: 0.3rem; }
  .catlink { margin: -0.4rem 0 0.8rem; font-size: 0.9rem; }
  .catlink a { display: inline-flex; gap: 0.3rem; align-items: center; }
  .filters { display: grid; grid-template-columns: 2fr 1fr 1fr; gap: 0.6rem; margin-bottom: 1rem; align-items: center; }
  .filters .field { margin: 0; }
  .search { display: flex; align-items: center; gap: 0.5rem; padding: 0 0.8rem; border: 1.5px solid var(--border); border-radius: 999px; background: var(--surface); color: var(--muted); }
  .search:focus-within { border-color: var(--primary); }
  .search input { border: 0; background: none; min-height: 42px; padding: 0; box-shadow: none; width: 100%; }
  .templates { list-style: none; padding: 0; margin: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); gap: 0.8rem; }
  .item { display: grid; gap: 0.3rem; align-content: start; }
  .tpl { width: 100%; display: grid; gap: 0.3rem; text-align: start; padding: 0.6rem; border-radius: var(--radius); border: 1px solid var(--border); background: var(--surface); color: var(--text); font: inherit; cursor: pointer; }
  .tpl:hover { border-color: var(--primary); }
  .tthumb { aspect-ratio: 16 / 9; border-radius: var(--radius-sm); display: grid; place-items: center; padding: 0.6rem; text-align: center; font-weight: 800; font-size: 1rem; line-height: 1.2; overflow: hidden; }
  .desc { font-size: 0.85rem; overflow-wrap: anywhere; display: -webkit-box; -webkit-line-clamp: 3; line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; }
  .feat { display: inline-flex; align-items: center; gap: 0.2rem; font-size: 0.72rem; }
  .manage { display: flex; gap: 0.2rem; flex-wrap: wrap; }
  @media (max-width: 640px) { .filters { grid-template-columns: 1fr; } }
</style>
