<script lang="ts">
  // The history of one slide, derived from the presentation's versions:
  // the versions in which it was added, changed or removed, a read-only
  // preview of each, and (for editors) "Restore this slide".
  import Modal from './Modal.svelte';
  import SlideStage from './SlideStage.svelte';
  import CataloguePreview from './CataloguePreview.svelte';
  import Icon from './Icon.svelte';
  import { api } from '../lib/api';
  import { formatDateTime } from '../lib/format';
  import type { Settings, Slide } from '../lib/types';
  import { reasonKey, slideChangeKey, type SlideChange, type SlideHistory, type VersionMeta } from '../lib/versions';
  import { errorText } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';

  let {
    open = $bindable(false),
    presentationId,
    slideId,
    slideTitle,
    settings,
    canWrite = false,
    onrestoreslide,
  }: {
    open?: boolean;
    presentationId: string;
    slideId: string;
    slideTitle: string;
    settings: Settings;
    canWrite?: boolean;
    /** Puts the slide back in the editor (one undoable edit). */
    onrestoreslide?: (slide: Slide, after: string, position: number) => void;
  } = $props();

  let hist = $state<SlideHistory | null>(null);
  let error = $state('');
  let shown = $state(-1);

  $effect(() => {
    if (open && slideId) load(slideId);
  });

  async function load(sid: string) {
    hist = null;
    error = '';
    shown = -1;
    try {
      hist = await api.get<SlideHistory>('/api/v1/presentations/' + presentationId + '/slides/' + sid + '/history');
      if (hist.changes.length) shown = 0;
    } catch (e) {
      error = errorText(e, t('common.error'));
    }
  }

  const vlabel = (v: VersionMeta) => v.name || t(reasonKey(v));

  function restore(c: SlideChange) {
    onrestoreslide?.(c.slide, c.after, c.position);
    open = false;
  }
</script>

<Modal bind:open title={t('versions.slideHistory', { title: slideTitle || t('editor.untitled') })} wide id="slide-history-title">
  {#if error}
    <p class="error-text" role="alert">{error}</p>
  {:else if !hist}
    <p><span class="spinner small"></span> {t('common.loading')}</p>
  {:else if !hist.changes.length}
    <p class="muted">{t('versions.slideNone')}</p>
  {:else}
    <p class="muted small">{hist.current ? t('versions.slideHint') : t('versions.slideGoneHint')}</p>
    <div class="hwrap">
      <ol class="changes">
        {#each hist.changes as c, i (c.version.id)}
          <li class:sel={shown === i}>
            <p class="kind"><strong>{t(slideChangeKey(c))}</strong> · {vlabel(c.version)}</p>
            <p class="meta">
              <time datetime={new Date(c.version.saved_at).toISOString()}>{formatDateTime(c.version.saved_at, lang())}</time>
              · {c.version.author || t('versions.unknownAuthor')}
              · {c.kind === 'removed' ? t('versions.pos.was', { n: c.position }) : t('versions.pos.at', { n: c.position })}
            </p>
            <div class="hact">
              <button class="btn sm" type="button" aria-pressed={shown === i} onclick={() => (shown = i)}><Icon name="eye" size={16} />{t('versions.preview')}<span class="sr-only">: {vlabel(c.version)}</span></button>
              {#if canWrite && onrestoreslide}
                <button class="btn sm" type="button" onclick={() => restore(c)}><Icon name="reset" size={16} />{t('versions.restoreSlide')}<span class="sr-only">: {vlabel(c.version)}</span></button>
              {/if}
            </div>
          </li>
        {/each}
      </ol>
      <section class="hdetail" aria-labelledby="slide-history-pv">
        {#if shown >= 0 && hist.changes[shown]}
          {@const c = hist.changes[shown]}
          <h3 id="slide-history-pv">{t('versions.slideIn', { name: vlabel(c.version) })}</h3>
          <div class="vstage" aria-hidden="true" inert>
            <SlideStage slide={c.slide} {settings} preview />
          </div>
          <CataloguePreview slides={[c.slide]} headingLevel={4} />
        {:else}
          <h3 id="slide-history-pv" class="sr-only">{t('versions.detail')}</h3>
        {/if}
      </section>
    </div>
  {/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (open = false)}>{t('common.close')}</button>
  {/snippet}
</Modal>

<style>
  .hwrap { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.2fr); gap: 1.2rem; align-items: start; }
  @media (max-width: 760px) { .hwrap { grid-template-columns: 1fr; } }
  .changes { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.6rem; }
  .changes li { border: 1px solid var(--border); border-radius: var(--radius); padding: 0.6rem 0.7rem; }
  .changes li.sel { border-color: var(--primary); box-shadow: 0 0 0 1px var(--primary); }
  .kind, .meta { margin: 0.15rem 0; overflow-wrap: anywhere; }
  .meta { font-size: 0.88rem; color: var(--muted); }
  .hact { display: flex; flex-wrap: wrap; gap: 0.35rem; margin-top: 0.4rem; }
  h3 { font-size: 1.05rem; margin: 0.2rem 0 0.6rem; }
  .vstage { aspect-ratio: 16 / 9; border: 1px solid var(--border); border-radius: var(--radius); overflow: hidden; margin-bottom: 0.8rem; }
  .small { font-size: 0.85rem; }
</style>
