<script lang="ts">
  // Chooses a link target: a presentation the user can open (their own and
  // those shared with them, searchable), then its start or one of its
  // slides. Slides are chosen by id, so reordering the target keeps the
  // link working.
  import { api } from '../lib/api';
  import { mayPresent, pickable, type Picked, type PickItem } from '../lib/links';
  import type { Presentation, PresentationSummary } from '../lib/types';
  import { t } from '../state/i18n.svelte';
  import Modal from './Modal.svelte';
  import Icon from './Icon.svelte';

  let {
    open = $bindable(false),
    exclude,
    title,
    slides: withSlides = true,
    onpick,
  }: { open?: boolean; exclude: string; title: string; slides?: boolean; onpick: (p: Picked) => void } = $props();

  let items = $state<PickItem[] | null>(null);
  let failed = $state(false);
  let query = $state('');
  let chosen = $state<PickItem | null>(null);
  let deck = $state<Presentation | null>(null);
  let slideId = $state('');

  $effect(() => {
    if (!open) return;
    query = '';
    chosen = null;
    deck = null;
    slideId = '';
    failed = false;
    Promise.all([
      api.get<PresentationSummary[]>('/api/v1/presentations'),
      api.get<PresentationSummary[]>('/api/v1/presentations?scope=shared').catch(() => [] as PresentationSummary[]),
    ])
      .then(([own, shared]) => (items = [...own, ...shared]))
      .catch(() => {
        items = [];
        failed = true;
      });
  });
  const list = $derived(pickable(items ?? [], query, exclude));

  async function choose(p: PickItem) {
    chosen = p;
    slideId = '';
    deck = null;
    if (!withSlides) return;
    try {
      deck = await api.get<Presentation>('/api/v1/presentations/' + encodeURIComponent(p.id));
    } catch {
      failed = true;
    }
  }

  function confirm() {
    if (!chosen) return;
    const s = deck?.slides.find((x) => x.id === slideId);
    onpick({ presentation: chosen.id, slide: s ? s.id : '', title: deck?.title ?? chosen.title, slide_title: s?.title ?? '' });
    open = false;
  }
</script>

<Modal bind:open {title} id="link-picker-title" wide>
  <div class="picker">
    <div class="col">
      <label class="field"><span>{t('links.search')}</span><input type="search" bind:value={query} maxlength="100" aria-controls="link-picker-list" /></label>
      {#if items === null}
        <p class="muted" role="status"><span class="spinner" aria-hidden="true"></span>{t('common.loading')}</p>
      {:else}
        <p class="muted small" role="status">{t('links.found', { count: list.length })}</p>
        <ul id="link-picker-list" class="plist" aria-label={t('links.presentations')}>
          {#each list as p (p.id)}
            <li>
              <button type="button" class="pick" aria-pressed={chosen?.id === p.id} onclick={() => choose(p)}>
                <span class="pt">{p.title}</span>
                <small class="muted">{t('dash.slides', { count: p.slides })}{#if p.access} · {t('links.sharedWithYou')}{/if}</small>
                {#if !mayPresent(p)}<small class="warn"><Icon name="eye" size={14} />{t('links.status.read_only')}</small>{/if}
              </button>
            </li>
          {/each}
        </ul>
      {/if}
      {#if failed}<p class="error-text" role="alert">{t('common.error')}</p>{/if}
    </div>
    {#if chosen && withSlides}
      <fieldset class="col slides">
        <legend>{t('links.where', { title: chosen.title })}</legend>
        <label class="check"><input type="radio" name="link-slide" value="" bind:group={slideId} />{t('links.startOf')}</label>
        {#if deck}
          {#each deck.slides as s, i (s.id)}
            <label class="check"><input type="radio" name="link-slide" value={s.id} bind:group={slideId} /><span class="n">{i + 1}.</span>{s.title || t('links.untitled')}{#if s.hidden}<small class="muted"> ({t('editor.hiddenSlide')})</small>{/if}</label>
          {/each}
        {:else if !failed}
          <p class="muted"><span class="spinner" aria-hidden="true"></span>{t('common.loading')}</p>
        {/if}
      </fieldset>
    {/if}
  </div>
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (open = false)}>{t('common.cancel')}</button>
    <button class="btn primary" type="button" disabled={!chosen} onclick={confirm}>{t('links.choose')}</button>
  {/snippet}
</Modal>

<style>
  .picker { display: grid; grid-template-columns: repeat(auto-fit, minmax(260px, 1fr)); gap: 1rem; align-items: start; }
  .col { min-width: 0; }
  .plist { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.3rem; max-height: 50dvh; overflow: auto; }
  .pick { width: 100%; display: grid; gap: 0.1rem; text-align: start; min-height: 44px; padding: 0.45rem 0.7rem; border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--surface); color: var(--text); font: inherit; cursor: pointer; }
  .pick:hover { background: var(--surface-2); }
  .pick[aria-pressed='true'] { border-color: var(--primary); background: var(--primary-soft); border-width: 2px; }
  .pt { font-weight: 700; overflow-wrap: anywhere; }
  .warn { display: inline-flex; align-items: center; gap: 0.25rem; font-weight: 650; }
  .slides { display: grid; gap: 0.2rem; max-height: 58dvh; overflow: auto; border: 1px solid var(--border); border-radius: var(--radius-sm); padding: 0.5rem 0.8rem; margin: 0; }
  .slides .n { color: var(--muted); font-weight: 800; margin-inline-end: 0.3rem; }
  .small { font-size: 0.85rem; margin: 0.3rem 0; }
</style>
