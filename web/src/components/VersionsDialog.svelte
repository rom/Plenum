<script lang="ts">
  // The version history of a presentation: automatic and named versions,
  // a read-only preview of each, a comparison with the current document
  // and (for editors) saving, naming, deleting and restoring versions.
  import Modal from './Modal.svelte';
  import SlideStage from './SlideStage.svelte';
  import CataloguePreview from './CataloguePreview.svelte';
  import Icon from './Icon.svelte';
  import { api } from '../lib/api';
  import { formatDateTime } from '../lib/format';
  import type { Slide } from '../lib/types';
  import { afterOf, canSaveNamed, diffKey, formatSize, groupDiff, reasonKey, summaryParts, type Diff, type DiffKind, type VersionDoc, type VersionList, type VersionMeta } from '../lib/versions';
  import { errorText, toast } from '../state/app.svelte';
  import { ask, askText } from '../state/ask.svelte';
  import { lang, t } from '../state/i18n.svelte';

  let {
    open = $bindable(false),
    presentationId,
    canWrite = false,
    onrestore,
    onrestoreslide,
  }: {
    open?: boolean;
    presentationId: string;
    canWrite?: boolean;
    /** Restores a version in the editor; resolves true when it was restored. */
    onrestore?: (v: VersionMeta) => Promise<boolean>;
    /** Puts one slide of a version back in the editor (one undoable edit). */
    onrestoreslide?: (slide: Slide, after: string, position: number) => void;
  } = $props();

  let list = $state<VersionList | null>(null);
  let loading = $state(false);
  let error = $state('');
  let busy = $state('');
  let mode = $state<'preview' | 'compare' | ''>('');
  let current = $state<VersionMeta | null>(null);
  let doc = $state<VersionDoc | null>(null);
  let diff = $state<Diff | null>(null);
  let slideIdx = $state(0);
  let detailError = $state('');

  const base = $derived('/api/v1/presentations/' + presentationId + '/versions');
  const kinds: DiffKind[] = ['added', 'removed', 'changed', 'moved'];

  $effect(() => {
    if (open) load();
    else {
      mode = '';
      current = null;
      doc = null;
      diff = null;
    }
  });

  async function load() {
    loading = true;
    error = '';
    try {
      list = await api.get<VersionList>(base);
    } catch (e) {
      error = errorText(e, t('common.error'));
    } finally {
      loading = false;
    }
  }

  const label = (v: VersionMeta) => v.name || t(reasonKey(v));
  const summary = (v: VersionMeta) =>
    summaryParts(v.summary)
      .map((p) => t(p.key, p.count === undefined ? undefined : { count: p.count }))
      .join(', ');

  async function show(v: VersionMeta, m: 'preview' | 'compare') {
    current = v;
    mode = m;
    detailError = '';
    doc = null;
    diff = null;
    slideIdx = 0;
    try {
      if (m === 'preview') doc = await api.get<VersionDoc>(base + '/' + v.id);
      else diff = await api.get<Diff>(base + '/' + v.id + '/compare');
    } catch (e) {
      detailError = errorText(e, t('common.error'));
    }
    queueMicrotask(() => document.getElementById('ver-detail')?.focus());
  }

  async function saveNamed() {
    const name = await askText(t('versions.saveText'), { title: t('versions.save'), label: t('versions.name'), confirm: t('versions.saveButton') });
    if (!name) return;
    busy = 'save';
    try {
      await api.post(base, { name });
      toast(t('versions.saved', { name }));
      await load();
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    } finally {
      busy = '';
    }
  }

  async function rename(v: VersionMeta) {
    const name = await askText(v.kind === 'named' ? t('versions.renameText') : t('versions.nameText'), {
      title: v.kind === 'named' ? t('versions.rename') : t('versions.nameAuto'),
      label: t('versions.name'),
      value: v.name,
      confirm: t('common.save'),
    });
    if (!name) return;
    busy = v.id;
    try {
      await api.put(base + '/' + v.id, { name });
      toast(t('versions.renamed', { name }));
      await load();
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    } finally {
      busy = '';
    }
  }

  async function remove(v: VersionMeta) {
    if (!(await ask(t('versions.deleteText', { name: label(v) }), { title: t('versions.delete'), confirm: t('common.delete'), danger: true }))) return;
    busy = v.id;
    try {
      await api.del(base + '/' + v.id);
      if (current?.id === v.id) mode = '';
      toast(t('versions.deleted', { name: label(v) }));
      await load();
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    } finally {
      busy = '';
    }
  }

  async function restore(v: VersionMeta) {
    if (!onrestore) return;
    busy = v.id;
    try {
      if (await onrestore(v)) {
        open = false;
        return;
      }
    } finally {
      busy = '';
    }
    await load();
  }

  // Puts one slide of the shown version back (from the preview, or a
  // changed or removed slide of the comparison).
  async function restoreSlide(id: string) {
    if (!onrestoreslide || !current) return;
    try {
      const d = doc && doc.version.id === current.id ? doc : await api.get<VersionDoc>(base + '/' + current.id);
      const slides = d.presentation.slides;
      const i = slides.findIndex((s) => s.id === id);
      if (i < 0) return;
      onrestoreslide(slides[i], afterOf(slides, id), i + 1);
      open = false;
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }

  const docSlide = $derived(doc ? doc.presentation.slides[Math.min(slideIdx, doc.presentation.slides.length - 1)] : undefined);
</script>

<Modal bind:open title={t('versions.title')} wide id="versions-title">
  <div class="vwrap">
    <section class="vlist" aria-labelledby="ver-list-h">
      <div class="vlist-head">
        <h3 id="ver-list-h">{t('versions.listTitle')}</h3>
        {#if canWrite && list?.limits.enabled}
          <button class="btn sm primary" type="button" disabled={busy === 'save' || !canSaveNamed(list)} onclick={saveNamed}><Icon name="plus" size={16} />{t('versions.save')}</button>
        {/if}
      </div>
      {#if list && !list.limits.enabled}<p class="muted small">{t('versions.disabled')}</p>{/if}
      {#if canWrite && list && list.limits.enabled && !canSaveNamed(list)}<p class="muted small">{t('versions.namedFull', { count: list.limits.max_named })}</p>{/if}
      {#if loading && !list}
        <p><span class="spinner small"></span> {t('common.loading')}</p>
      {:else if error}
        <p class="error-text" role="alert">{error}</p>
      {:else if list && !list.versions.length}
        <p class="muted">{t('versions.none')}</p>
      {:else if list}
        <ol class="versions">
          {#each list.versions as v (v.id)}
            <li class:sel={current?.id === v.id}>
              <div class="vh">
                <strong class="vname">{label(v)}</strong>
                <span class="pill">{v.kind === 'named' ? t('versions.kind.named') : t('versions.kind.auto')}</span>
              </div>
              <p class="meta">
                <time datetime={new Date(v.saved_at).toISOString()}>{formatDateTime(v.saved_at, lang())}</time>
                · {v.author || t('versions.unknownAuthor')}
                · {t('versions.slideCount', { count: v.slides })}
                · <span title={t('versions.size')}>{formatSize(v.size, lang())}</span>
              </p>
              {#if v.name}<p class="meta">{t(reasonKey(v))}</p>{/if}
              <p class="sum">{summary(v) || t('versions.sum.none')}</p>
              <div class="vact">
                <button class="btn sm" type="button" aria-pressed={current?.id === v.id && mode === 'preview'} onclick={() => show(v, 'preview')}><Icon name="eye" size={16} />{t('versions.preview')}<span class="sr-only">: {label(v)}</span></button>
                <button class="btn sm" type="button" aria-pressed={current?.id === v.id && mode === 'compare'} onclick={() => show(v, 'compare')}><Icon name="versus" size={16} />{t('versions.compare')}<span class="sr-only">: {label(v)}</span></button>
                {#if canWrite}
                  {#if onrestore}<button class="btn sm" type="button" disabled={!!busy} onclick={() => restore(v)}><Icon name="reset" size={16} />{t('versions.restore')}<span class="sr-only">: {label(v)}</span></button>{/if}
                  <button class="btn sm ghost" type="button" disabled={!!busy || (v.kind !== 'named' && !canSaveNamed(list))} onclick={() => rename(v)}><Icon name="edit" size={16} />{v.kind === 'named' ? t('versions.rename') : t('versions.nameAuto')}<span class="sr-only">: {label(v)}</span></button>
                  {#if v.kind === 'named'}<button class="btn sm ghost" type="button" disabled={!!busy} onclick={() => remove(v)}><Icon name="trash" size={16} />{t('common.delete')}<span class="sr-only">: {label(v)}</span></button>{/if}
                {/if}
              </div>
            </li>
          {/each}
        </ol>
      {/if}
    </section>

    <section class="vdetail" id="ver-detail" tabindex="-1" aria-labelledby="ver-detail-h">
      {#if !current || !mode}
        <h3 id="ver-detail-h" class="sr-only">{t('versions.detail')}</h3>
        <p class="muted">{t('versions.pick')}</p>
      {:else if mode === 'preview'}
        <h3 id="ver-detail-h">{t('versions.previewOf', { name: label(current) })}</h3>
        {#if detailError}<p class="error-text" role="alert">{detailError}</p>
        {:else if !doc}<p><span class="spinner small"></span> {t('common.loading')}</p>
        {:else}
          <p class="meta">{doc.presentation.title}</p>
          {#if docSlide}
            <div class="pvnav" role="group" aria-label={t('versions.slideNav')}>
              <button class="btn sm ghost icon" type="button" disabled={slideIdx === 0} aria-label={t('versions.prevSlide')} onclick={() => (slideIdx = Math.max(0, slideIdx - 1))}><Icon name="chevron-left" /></button>
              <span aria-live="polite">{t('versions.slideOf', { n: slideIdx + 1, total: doc.presentation.slides.length })}</span>
              <button class="btn sm ghost icon" type="button" disabled={slideIdx >= doc.presentation.slides.length - 1} aria-label={t('versions.nextSlide')} onclick={() => (slideIdx = Math.min(doc!.presentation.slides.length - 1, slideIdx + 1))}><Icon name="chevron-right" /></button>
            </div>
            <div class="vstage" aria-hidden="true" inert>
              <SlideStage slide={docSlide} settings={doc.presentation.settings} preview title={doc.presentation.title} />
            </div>
            {#if canWrite && onrestoreslide}
              <button class="btn sm" type="button" onclick={() => restoreSlide(docSlide.id)}><Icon name="reset" size={16} />{t('versions.restoreSlide')}<span class="sr-only">: {docSlide.title || t('editor.untitled')}</span></button>
            {/if}
          {/if}
          <h4 class="outline-h">{t('versions.outline')}</h4>
          {#if doc.presentation.slides.length}<CataloguePreview slides={doc.presentation.slides} headingLevel={5} />{:else}<p class="muted">{t('versions.noSlides')}</p>{/if}
        {/if}
      {:else}
        <h3 id="ver-detail-h">{t('versions.compareOf', { name: label(current) })}</h3>
        {#if detailError}<p class="error-text" role="alert">{detailError}</p>
        {:else if !diff}<p><span class="spinner small"></span> {t('common.loading')}</p>
        {:else}
          {@const groups = groupDiff(diff)}
          <p class="muted small">{t('versions.compareHint')}</p>
          {#if !diff.slides.length && !diff.summary.title && !diff.summary.settings}
            <p>{t('versions.same')}</p>
          {/if}
          {#if diff.summary.title}
            <p><strong>{t('versions.sum.title')}:</strong> <span class="old">{diff.old_title}</span> → <span>{diff.new_title}</span></p>
          {/if}
          {#if diff.summary.settings}
            <p><strong>{t('versions.sum.settings')}:</strong> {#each diff.setting_keys as k, i (k)}{#if i}, {/if}<code>{k}</code>{/each}</p>
          {/if}
          {#each kinds as k (k)}
            {#if groups[k].length}
              <h4 class="dk {k}"><Icon name={k === 'added' ? 'plus' : k === 'removed' ? 'minus' : k === 'moved' ? 'updown' : 'edit'} size={16} />{t(diffKey({ kind: k }))} ({groups[k].length})</h4>
              <ul class="diff">
                {#each groups[k] as d (d.id)}
                  <li>
                    <span class="muted">{t('type.' + d.type)}</span>
                    {d.title || t('editor.untitled')}
                    <span class="pos">
                      {#if k === 'added'}{t('versions.pos.at', { n: d.to })}
                      {:else if k === 'removed'}{t('versions.pos.was', { n: d.from })}
                      {:else if d.from !== d.to}{t('versions.pos.moved', { from: d.from, to: d.to })}
                      {:else}{t('versions.pos.at', { n: d.to })}{/if}
                    </span>
                    {#if canWrite && onrestoreslide && (k === 'removed' || k === 'changed')}
                      <button class="btn sm ghost" type="button" onclick={() => restoreSlide(d.id)}><Icon name="reset" size={16} />{t('versions.restoreSlide')}<span class="sr-only">: {d.title || t('editor.untitled')}</span></button>
                    {/if}
                  </li>
                {/each}
              </ul>
            {/if}
          {/each}
        {/if}
      {/if}
    </section>
  </div>
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (open = false)}>{t('common.close')}</button>
  {/snippet}
</Modal>

<style>
  .vwrap { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.2fr); gap: 1.2rem; align-items: start; }
  @media (max-width: 760px) { .vwrap { grid-template-columns: 1fr; } }
  .vlist-head { display: flex; align-items: center; justify-content: space-between; gap: 0.6rem; flex-wrap: wrap; }
  h3 { font-size: 1.05rem; margin: 0.2rem 0 0.6rem; }
  h4 { font-size: 0.95rem; margin: 0.9rem 0 0.3rem; }
  .versions { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.6rem; }
  .versions li { border: 1px solid var(--border); border-radius: var(--radius); padding: 0.6rem 0.7rem; }
  .versions li.sel { border-color: var(--primary); box-shadow: 0 0 0 1px var(--primary); }
  .vh { display: flex; align-items: center; gap: 0.5rem; flex-wrap: wrap; }
  .vname { overflow-wrap: anywhere; }
  .pill { font-size: 0.75rem; padding: 0.05rem 0.5rem; border-radius: 999px; border: 1px solid var(--border); }
  .meta, .sum { margin: 0.2rem 0; font-size: 0.88rem; }
  .meta { color: var(--muted); }
  .vact { display: flex; flex-wrap: wrap; gap: 0.35rem; margin-top: 0.4rem; }
  .vdetail { min-width: 0; outline: none; }
  .vdetail:focus-visible { outline: 2px solid var(--primary); outline-offset: 4px; }
  .pvnav { display: flex; align-items: center; gap: 0.5rem; margin: 0.4rem 0; }
  .vstage { aspect-ratio: 16 / 9; border: 1px solid var(--border); border-radius: var(--radius); overflow: hidden; }
  .outline-h { margin-top: 1rem; }
  .diff { margin: 0; padding-inline-start: 1.2rem; display: grid; gap: 0.35rem; }
  .diff .btn { margin-inline-start: 0.4rem; }
  .diff .muted { font-size: 0.8rem; margin-inline-end: 0.3rem; }
  .pos { font-size: 0.85rem; color: var(--muted); margin-inline-start: 0.3rem; }
  .dk { display: flex; align-items: center; gap: 0.35rem; }
  .old { text-decoration: line-through; }
  .small { font-size: 0.85rem; }
</style>
