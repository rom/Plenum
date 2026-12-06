<script lang="ts">
  import { art } from '../lib/artimg';
  import { api } from '../lib/api';
  import { toast } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';
  import ArtPicker from './ArtPicker.svelte';

  // An optional picture with its required text alternative: used for the
  // right-hand side of matching pairs and for the items of positioning,
  // best–worst and pairwise slides. `noAlt` leaves out the text
  // alternative for a picture that is never shown (a nonogram's source);
  // `uploadOnly` leaves out the picture library where the server takes
  // only uploads (a nonogram's source picture).
  let {
    image,
    alt,
    name,
    id,
    noAlt = false,
    uploadOnly = false,
    onchange,
  }: { image?: string; alt?: string; name: string; id: string; noAlt?: boolean; uploadOnly?: boolean; onchange: (image: string | undefined, alt: string | undefined) => void } = $props();

  let busy = $state(false);
  let artOpen = $state(false);

  async function upload(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const f = input.files?.[0];
    if (!f) return;
    busy = true;
    try {
      const r = await api.request<{ url: string }>('/api/v1/media', { method: 'POST', raw: f, contentType: f.type || 'application/octet-stream' });
      onchange(r.url, alt);
    } catch {
      toast(t('editor.uploadError'), 'error');
    } finally {
      busy = false;
      input.value = '';
    }
  }
</script>

<div class="imgfield">
  {#if image}<img use:art={image} alt="" />{/if}
  <label class="btn sm upload">
    <Icon name="upload" size={16} />{busy ? t('editor.uploading') : image ? t('editor.replaceImage') : t('editor.addImage')}
    <input type="file" accept="image/png,image/jpeg,image/gif,image/webp" class="sr-only" aria-label="{t('editor.addImage')}: {name}" onchange={upload} />
  </label>
  {#if !uploadOnly}
    <button class="btn sm" type="button" onclick={() => (artOpen = true)}><Icon name="palette" size={16} />{t('art.open')}<span class="sr-only">: {name}</span></button>
  {/if}
  {#if image}
    {#if !noAlt}
      <label class="sr-only" for="alt-{id}">{t('editor.altFor', { item: name })}</label>
      <input id="alt-{id}" class="alt" value={alt ?? ''} maxlength="300" placeholder={t('editor.altPlaceholder')} oninput={(e) => onchange(image, (e.currentTarget as HTMLInputElement).value)} />
    {/if}
    <button class="btn sm ghost icon" type="button" aria-label="{t('editor.removeImage')}: {name}" onclick={() => onchange(undefined, undefined)}><Icon name="trash" size={16} /></button>
  {/if}
</div>
{#if artOpen && !uploadOnly}<ArtPicker bind:open={artOpen} place="option" value={image} {alt} onpick={(ref, a) => onchange(ref, a)} />{/if}

<style>
  .imgfield { display: flex; gap: 0.35rem; align-items: center; flex-wrap: wrap; }
  img { width: 40px; height: 40px; object-fit: cover; border-radius: var(--radius-sm); border: 1px solid var(--border); }
  .upload { cursor: pointer; position: relative; }
  .upload:focus-within { box-shadow: var(--focus); }
  .alt { flex: 1; min-width: 8rem; }
</style>
