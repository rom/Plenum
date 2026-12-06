<script lang="ts">
  import { art } from '../lib/artimg';
  import type { Option, Slide } from '../lib/types';
  import { api } from '../lib/api';
  import { localID, move } from '../lib/slides';
  import { MAX_IMAGE_OPTIONS } from '../lib/media';
  import { toast } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';
  import ArtPicker from './ArtPicker.svelte';

  // Editor for the pictures of an image choice slide: each option has an
  // uploaded image or a library picture, required alt text and an optional
  // label.
  let { slide, changed }: { slide: Slide; changed: () => void } = $props();

  const opts = $derived(slide.options ?? []);
  let busy = $state('');
  let artOpen = $state(false);
  let artIdx = $state(0);

  function update(i: number, patch: Partial<Option>) {
    slide.options = opts.map((o, k) => (k === i ? { ...o, ...patch } : o));
    changed();
  }
  function add() {
    slide.options = [...opts, { id: localID('o'), label: '', alt: '' }];
    changed();
  }
  function remove(i: number) {
    slide.options = opts.filter((_, k) => k !== i);
    changed();
  }
  function reorder(i: number, d: number) {
    slide.options = move(opts, i, i + d);
    changed();
  }
  async function upload(e: Event, i: number) {
    const input = e.currentTarget as HTMLInputElement;
    const f = input.files?.[0];
    if (!f) return;
    busy = opts[i].id;
    try {
      const r = await api.request<{ url: string }>('/api/v1/media', { method: 'POST', raw: f, contentType: f.type || 'application/octet-stream' });
      update(i, { image: r.url });
    } catch {
      toast(t('editor.uploadError'), 'error');
    } finally {
      busy = '';
      input.value = '';
    }
  }
</script>

<fieldset class="imgopts">
  <legend>{t('editor.images')}</legend>
  <p class="hint">{t('editor.imagesHint')}</p>
  {#each opts as o, i (o.id)}
    <div class="io">
      <div class="pic">
        {#if o.image}<img use:art={o.image} alt="" />{:else}<Icon name="image" size={28} />{/if}
        <label class="btn sm upload">
          <Icon name="upload" size={16} />{busy === o.id ? t('editor.uploading') : o.image ? t('editor.replaceImage') : t('editor.upload')}
          <input type="file" accept="image/png,image/jpeg,image/gif,image/webp" class="sr-only" aria-label="{t('editor.upload')} {t('editor.imageN', { n: i + 1 })}" onchange={(e) => upload(e, i)} />
        </label>
        <button class="btn sm lib" type="button" onclick={() => { artIdx = i; artOpen = true; }}><Icon name="palette" size={16} />{t('art.open')}<span class="sr-only">: {t('editor.imageN', { n: i + 1 })}</span></button>
      </div>
      <div class="texts">
        <label class="field"><span>{t('editor.altText')} <small class="req">*</small></span>
          <input value={o.alt ?? ''} maxlength="300" required aria-invalid={!(o.alt ?? '').trim()} oninput={(e) => update(i, { alt: (e.currentTarget as HTMLInputElement).value })} />
        </label>
        <label class="field"><span>{t('editor.imageLabel')} <small class="muted">({t('common.optional')})</small></span>
          <input value={o.label} maxlength="200" oninput={(e) => update(i, { label: (e.currentTarget as HTMLInputElement).value })} />
        </label>
      </div>
      <div class="acts">
        <button class="btn sm ghost icon" type="button" aria-label="{t('editor.moveUp')} {t('editor.imageN', { n: i + 1 })}" disabled={i === 0} onclick={() => reorder(i, -1)}><Icon name="chevron-up" size={16} /></button>
        <button class="btn sm ghost icon" type="button" aria-label="{t('editor.moveDown')} {t('editor.imageN', { n: i + 1 })}" disabled={i === opts.length - 1} onclick={() => reorder(i, 1)}><Icon name="chevron-down" size={16} /></button>
        <button class="btn sm ghost icon" type="button" aria-label="{t('editor.remove')} {t('editor.imageN', { n: i + 1 })}" onclick={() => remove(i)}><Icon name="x" size={16} /></button>
      </div>
    </div>
  {/each}
  <button class="btn sm" type="button" disabled={opts.length >= MAX_IMAGE_OPTIONS} onclick={add}><Icon name="plus" size={16} />{t('editor.addImage')}</button>
</fieldset>
{#if artOpen && opts[artIdx]}<ArtPicker bind:open={artOpen} place="option" value={opts[artIdx].image ?? ''} alt={opts[artIdx].alt ?? ''} onpick={(ref, alt) => update(artIdx, { image: ref, alt })} />{/if}

<style>
  .imgopts { border: 0; padding: 0; margin: 0; display: grid; gap: 0.7rem; }
  legend { font-weight: 700; padding: 0; margin-bottom: 0.3rem; }
  .hint { margin: 0; color: var(--muted); font-size: 0.85rem; }
  .io { display: grid; grid-template-columns: 6.5rem 1fr auto; gap: 0.6rem; align-items: start; padding: 0.6rem; border: 1px solid var(--border); border-radius: var(--radius-sm); }
  .pic { display: grid; gap: 0.35rem; justify-items: center; }
  /* Only the thumbnail and the empty-picture placeholder, not the icon in the upload button. */
  .pic > img, .pic > :global(svg) { width: 6.5rem; height: 4.9rem; object-fit: cover; border-radius: var(--radius-sm); background: var(--surface-2); }
  .pic > :global(svg) { padding: 1.4rem; color: var(--muted); }
  .upload, .lib { cursor: pointer; position: relative; max-width: 100%; white-space: normal; text-align: center; padding-inline: 0.5rem; }
  .upload:focus-within { box-shadow: var(--focus); }
  .texts { display: grid; gap: 0.4rem; min-width: 0; }
  .acts { display: grid; gap: 0.2rem; }
  .req { color: var(--danger); }
</style>
