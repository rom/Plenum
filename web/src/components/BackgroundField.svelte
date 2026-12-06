<script lang="ts">
  // A background: a picture of the library (chosen with a live preview of
  // the slide), an upload, or none. Used for the presentation background
  // and, inside SlideBackgroundEditor, for one slide's own background.
  // Edit picture opens the picture tools (crop, turn, colours, overlay);
  // choosing another picture drops the transform.
  import { api } from '../lib/api';
  import { bgURL, parseArtRef } from '../lib/artref';
  import { BG_NONE } from '../lib/background';
  import type { ImageFx } from '../lib/imagefx';
  import type { Settings, Slide } from '../lib/types';
  import { toast } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import ArtPicker from './ArtPicker.svelte';
  import Icon from './Icon.svelte';
  import PictureEditor from './PictureEditor.svelte';

  let {
    value = '',
    fx,
    label,
    onchange,
    onfx,
    previewOf,
    allowNone = false,
    disabled = false,
  }: {
    value?: string;
    /** The transform of the picture (lib/imagefx.ts). */
    fx?: ImageFx;
    label: string;
    /** A new picture (its transform is dropped by the caller). */
    onchange: (v: string) => void;
    /** A new transform from the picture tools; without it there are no tools. */
    onfx?: (fx: ImageFx | undefined) => void;
    /** The slide and settings as they would look with a background, for the previews. */
    previewOf?: (ref: string, fx?: ImageFx) => { slide?: Slide; settings: Settings; code?: string; title?: string };
    /** Offer "No picture" (a slide that hides the presentation background). */
    allowNone?: boolean;
    disabled?: boolean;
  } = $props();

  let open = $state(false);
  let tools = $state(false);
  let busy = $state(false);
  const ref = $derived(parseArtRef(value));
  const isNone = $derived(value === BG_NONE);
  const thumb = $derived(ref?.kind === 'bg' ? bgURL(ref.id, true) : value && !isNone ? value : '');
  let bgName = $state('');
  $effect(() => {
    const id = ref?.kind === 'bg' ? ref.id : '';
    const l = lang();
    bgName = '';
    if (!id) return;
    import('../lib/bglib').then((m) => {
      const it = m.BACKGROUNDS.find((x) => x.id === id);
      if (it) bgName = it.names[l] ?? it.names.en;
    });
  });
  const name = $derived(isNone ? t('bg.none') : ref?.kind === 'bg' ? bgName : value.startsWith('/media/') ? t('bg.uploaded') : value ? t('bg.url') : t('bg.empty'));

  async function upload(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const f = input.files?.[0];
    if (!f) return;
    busy = true;
    try {
      const r = await api.request<{ url: string }>('/api/v1/media', { method: 'POST', raw: f, contentType: f.type || 'application/octet-stream' });
      onchange(r.url);
    } catch {
      toast(t('editor.uploadError'), 'error');
    } finally {
      busy = false;
      input.value = '';
    }
  }
</script>

<div class="bgf" role="group" aria-label={label}>
  <div class="cur">
    {#if thumb}<img src={thumb} alt="" />{:else}<span class="empty" aria-hidden="true"><Icon name="image" size={18} /></span>{/if}
    <span class="nm">{name}{#if fx && value && !isNone}<span class="edited">{t('fx.edited')}</span>{/if}</span>
  </div>
  <div class="acts">
    <button class="btn sm" type="button" {disabled} onclick={() => (open = true)}><Icon name="palette" size={16} />{t('bg.choose')}<span class="sr-only">: {label}</span></button>
    <label class="btn sm upload" class:off={disabled}><Icon name="upload" size={16} />{busy ? t('editor.uploading') : t('editor.upload')}<input type="file" accept="image/png,image/jpeg,image/gif,image/webp" class="sr-only" {disabled} aria-label="{t('editor.upload')}: {label}" onchange={upload} /></label>
    {#if onfx && previewOf && value && !isNone}<button class="btn sm" type="button" {disabled} aria-haspopup="dialog" onclick={() => (tools = true)} data-fx-open><Icon name="sliders" size={16} />{t('fx.edit')}<span class="sr-only">: {label}</span></button>{/if}
    {#if allowNone && !isNone}<button class="btn sm" type="button" {disabled} onclick={() => onchange(BG_NONE)}><Icon name="eye-off" size={16} />{t('bg.setNone')}</button>{/if}
    {#if value && !isNone && !allowNone}<button class="btn sm danger" type="button" {disabled} onclick={() => onchange('')}><Icon name="trash" size={16} />{t('editor.remove')}<span class="sr-only">: {label}</span></button>{/if}
  </div>
</div>
{#if tools && onfx && previewOf}
  <PictureEditor bind:open={tools} src={value} {fx} background {previewOf} onapply={onfx} />
{/if}
{#if open}
  <ArtPicker bind:open place="background" value={ref?.kind === 'bg' ? value : ''} withAlt={false} title={t('bg.pickTitle')} insertLabel={t('bg.use')} {previewOf} onpick={(r) => onchange(r)} />
{/if}

<style>
  .bgf { display: grid; gap: 0.45rem; }
  .cur { display: flex; align-items: center; gap: 0.6rem; min-width: 0; }
  .cur img, .empty { width: 72px; aspect-ratio: 16 / 9; object-fit: cover; border-radius: var(--radius-sm); border: 1px solid var(--border); flex: none; }
  .empty { display: grid; place-items: center; color: var(--muted); background: var(--surface-2); }
  .nm { font-size: 0.9rem; overflow-wrap: anywhere; }
  .edited { margin-inline-start: 0.4rem; font-size: 0.75rem; font-weight: 700; padding: 0.05rem 0.4rem; border-radius: 999px; background: var(--surface-3); }
  .acts { display: flex; flex-wrap: wrap; gap: 0.35rem; }
  .upload { cursor: pointer; position: relative; }
  .upload:focus-within { box-shadow: var(--focus); }
  .upload.off { opacity: 0.6; pointer-events: none; }
</style>
