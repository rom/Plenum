<script lang="ts">
  // The editor's catalogue panel: search the catalogue, preview an item,
  // select several and insert them after the current slide. The server
  // returns the slides with fresh ids and their provenance; the editor
  // inserts them and saves as usual. Items that exist in several languages
  // are inserted in the presentation's language when it has a version.
  import Modal from './Modal.svelte';
  import CatalogueBrowser from './CatalogueBrowser.svelte';
  import CataloguePreview from './CataloguePreview.svelte';
  import { SvelteMap } from 'svelte/reactivity';
  import { api } from '../lib/api';
  import { insertIDs, otherLanguages, versionFor } from '../lib/catalogue';
  import { languageNames, supported } from '../lib/i18n';
  import type { CatalogueDetail, CatalogueItem, CatalogueList, Slide } from '../lib/types';
  import { errorText } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';

  let {
    open = $bindable(false),
    presentationId,
    position,
    language = '',
    oninsert,
  }: { open?: boolean; presentationId: string; position: number; language?: string; oninsert: (slides: Slide[]) => void } = $props();

  let selected = $state<string[]>([]);
  let list = $state<CatalogueList | null>(null);
  let focus = $state<CatalogueItem | null>(null);
  let detail = $state<CatalogueDetail | null>(null);
  let busy = $state(false);
  let error = $state('');
  let matchLanguage = $state(true);
  let seq = 0;
  // Every item seen in the results, so a selection on another page can
  // still be swapped for its version in the presentation's language.
  const known = new SvelteMap<string, CatalogueItem>();
  $effect(() => {
    for (const it of list?.items ?? []) known.set(it.id, it);
  });
  const prefer = $derived(matchLanguage ? language : '');
  const ids = $derived(insertIDs(selected, known, prefer));
  const langName = (l: string) => languageNames[l as 'en'] ?? l;

  $effect(() => {
    if (open) {
      selected = [];
      focus = null;
      detail = null;
      error = '';
    }
  });

  async function preview(it: CatalogueItem) {
    focus = it;
    const n = ++seq;
    try {
      const d = await api.get<CatalogueDetail>('/api/v1/catalogue/' + it.id);
      if (n === seq) detail = d;
    } catch (e) {
      if (n === seq) error = errorText(e, t('common.error'));
    }
  }

  async function insert() {
    if (!selected.length) return;
    busy = true;
    error = '';
    try {
      const r = await api.post<{ slides: Slide[] }>('/api/v1/presentations/' + presentationId + '/catalogue/insert', { items: ids.map((id) => ({ id })) });
      oninsert(r.slides);
      open = false;
    } catch (e) {
      error = errorText(e, t('common.error'));
    } finally {
      busy = false;
    }
  }
</script>

<Modal bind:open title={t('catalogue.insertTitle')} wide>
  <div class="split">
    <div>
      {#if list?.approved_only}<p class="note" role="note">{t('catalogue.approvedOnlyNote')}</p>{/if}
      {#if language}<label class="check match"><input type="checkbox" bind:checked={matchLanguage} />{t('catalogue.matchLanguage', { lang: langName(language) })}</label>{/if}
      <CatalogueBrowser kinds={['question', 'slide', 'quiz']} usable selectable bind:selected bind:list current={focus?.id ?? ''} onopen={preview} idPrefix="ins" initialLanguage={language} preferLanguage={prefer} />
    </div>
    <section class="pv" aria-labelledby="ins-pv-title" aria-live="polite">
      <h3 id="ins-pv-title">{t('catalogue.preview')}</h3>
      {#if detail?.doc && focus}
        <p class="muted small">{focus.title} · v{detail.item.visible_version}</p>
        {#if detail.item.translations?.length}
          <p class="muted small">{t('catalogue.alsoIn', { langs: otherLanguages(detail.item, supported).map(langName).join(', ') })}</p>
          {#if prefer && versionFor(detail.item, prefer) !== detail.item.id}<p class="note small" role="note">{t('catalogue.insertsVersionNote', { lang: langName(prefer) })}</p>{/if}
        {/if}
        <CataloguePreview slides={detail.doc.slides} headingLevel={4} />
      {:else}
        <p class="muted">{t('catalogue.previewHint')}</p>
      {/if}
    </section>
  </div>
  {#if error}<p class="error-text" role="alert">{error}</p>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (open = false)}>{t('common.cancel')}</button>
    <button class="btn primary" type="button" disabled={busy || !selected.length} onclick={insert}>{t('catalogue.insertN', { count: ids.length, n: position + 1 })}</button>
  {/snippet}
</Modal>

<style>
  .split { display: grid; grid-template-columns: minmax(0, 3fr) minmax(0, 2fr); gap: 1rem; align-items: start; }
  .pv { position: sticky; top: 0; border-inline-start: 1px solid var(--border); padding-inline-start: 1rem; }
  .pv h3 { margin: 0 0 0.4rem; font-size: 1rem; }
  .small { font-size: 0.85rem; }
  .match { margin: 0 0 0.6rem; }
  .note { font-size: 0.88rem; padding: 0.4rem 0.6rem; border-radius: var(--radius-sm); background: var(--surface-2); }
  @media (max-width: 760px) { .split { grid-template-columns: 1fr; } .pv { border: 0; padding: 0; position: static; } }
</style>
